package modelclient

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"generative_agents/backend_go/model"
)

var ErrUnsupported = errors.New("model operation unsupported by provider")

var textResponseCache = struct {
	mu      sync.Mutex
	entries map[string]string
}{
	entries: map[string]string{},
}

type Config struct {
	Provider       string
	BaseURL        string
	APIKey         string
	ChatModel      string
	EmbeddingModel string
	CacheNamespace string
	Timeout        time.Duration
	MaxRetries     int
	RequestsPerMin int
}

func ConfigFromEnv() Config {
	cfg := Config{
		Provider:       os.Getenv("GA_MODEL_PROVIDER"),
		BaseURL:        os.Getenv("GA_MODEL_BASE_URL"),
		APIKey:         os.Getenv("GA_MODEL_API_KEY"),
		ChatModel:      os.Getenv("GA_MODEL_CHAT_MODEL"),
		EmbeddingModel: os.Getenv("GA_MODEL_EMBED_MODEL"),
		CacheNamespace: os.Getenv("GA_MODEL_CACHE_NAMESPACE"),
		Timeout:        45 * time.Second,
		MaxRetries:     2,
		RequestsPerMin: 120,
	}
	if cfg.Provider == "" {
		cfg.Provider = "local"
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.ChatModel == "" {
		cfg.ChatModel = "gpt-4.1-mini"
	}
	if cfg.EmbeddingModel == "" {
		cfg.EmbeddingModel = "text-embedding-3-small"
	}
	return cfg
}

type Client struct {
	config   Config
	provider provider

	httpClient *http.Client
	ticker     *time.Ticker
	tickMu     sync.Mutex

	statsMu sync.Mutex
	stats   usageStats
}

type usageStats struct {
	GenerateRequests                int
	GenerateSuccesses               int
	GenerateFailures                int
	GenerateUnsupported             int
	EmbeddingRequests               int
	EmbeddingProviderResponses      int
	EmbeddingDeterministicResponses int
	EmbeddingFailures               int
	Fallbacks                       map[string]int
	PendingEvents                   []model.ModelFallbackEvent
}

type provider interface {
	Embed(ctx context.Context, client *Client, text string) ([]float64, error)
	Generate(ctx context.Context, client *Client, req TextRequest) (string, error)
}

type TextRequest struct {
	System      string
	User        string
	Temperature float64
}

func (c *Client) RequestTimeout() time.Duration {
	if c == nil || c.config.Timeout <= 0 {
		return 45 * time.Second
	}
	return c.config.Timeout
}

func (c *Client) RequestBudget() time.Duration {
	timeout := c.RequestTimeout()
	attempts := 1
	if c != nil && c.config.MaxRetries > 0 {
		attempts += c.config.MaxRetries
	}

	backoff := time.Duration(0)
	if attempts > 1 {
		retries := attempts - 1
		backoff = 250 * time.Millisecond * time.Duration(retries*(retries+1)/2)
	}
	return timeout*time.Duration(attempts) + backoff
}

func New(cfg Config) (*Client, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 45 * time.Second
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.RequestsPerMin <= 0 {
		cfg.RequestsPerMin = 120
	}

	c := &Client{
		config: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
	interval := time.Minute / time.Duration(cfg.RequestsPerMin)
	if interval <= 0 {
		interval = time.Second
	}
	c.ticker = time.NewTicker(interval)

	switch strings.ToLower(cfg.Provider) {
	case "", "local":
		c.provider = localProvider{}
	case "openai", "openai-compatible", "http":
		c.provider = openAICompatibleProvider{}
	default:
		return nil, fmt.Errorf("unsupported model provider %q", cfg.Provider)
	}
	return c, nil
}

func (c *Client) Enabled() bool {
	return c != nil && c.provider != nil
}

func (c *Client) Embed(ctx context.Context, text string) ([]float64, error) {
	if !c.Enabled() {
		c.recordEmbeddingResult(false, true, nil)
		return deterministicEmbedding(text), nil
	}
	embedding, err := c.withRetries(ctx, func(ctx context.Context) ([]float64, error) {
		return c.provider.Embed(ctx, c, text)
	})
	c.recordEmbeddingResult(err == nil, c.usesDeterministicEmbeddings(), err)
	return embedding, err
}

func (c *Client) Generate(ctx context.Context, req TextRequest) (string, error) {
	if !c.Enabled() {
		c.recordGenerateResult("", ErrUnsupported)
		return "", ErrUnsupported
	}
	if cached, ok := c.cachedTextResponse(req); ok {
		c.recordGenerateResult(cached, nil)
		return cached, nil
	}
	text, err := c.withRetriesText(ctx, func(ctx context.Context) (string, error) {
		return c.provider.Generate(ctx, c, req)
	})
	if err == nil {
		c.storeCachedTextResponse(req, text)
	}
	c.recordGenerateResult(text, err)
	return text, err
}

func (c *Client) waitRateLimit(ctx context.Context) error {
	c.tickMu.Lock()
	ticker := c.ticker
	c.tickMu.Unlock()
	if ticker == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ticker.C:
		return nil
	}
}

func (c *Client) doJSON(ctx context.Context, method, url string, body any, out any) error {
	if err := c.waitRateLimit(ctx); err != nil {
		return err
	}

	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.config.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("model API %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (c *Client) withRetries(ctx context.Context, fn func(context.Context) ([]float64, error)) ([]float64, error) {
	var lastErr error
	for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 250 * time.Millisecond):
			}
		}
		value, err := fn(ctx)
		if err == nil {
			return value, nil
		}
		lastErr = err
		if errors.Is(err, ErrUnsupported) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) withRetriesText(ctx context.Context, fn func(context.Context) (string, error)) (string, error) {
	var lastErr error
	for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 250 * time.Millisecond):
			}
		}
		value, err := fn(ctx)
		if err == nil {
			return value, nil
		}
		lastErr = err
		if errors.Is(err, ErrUnsupported) {
			return "", err
		}
	}
	return "", lastErr
}

type localProvider struct{}

func (localProvider) Embed(_ context.Context, _ *Client, text string) ([]float64, error) {
	return deterministicEmbedding(text), nil
}

func (localProvider) Generate(_ context.Context, _ *Client, _ TextRequest) (string, error) {
	return "", ErrUnsupported
}

type openAICompatibleProvider struct{}

func (openAICompatibleProvider) Embed(ctx context.Context, client *Client, text string) ([]float64, error) {
	var response struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	err := client.doJSON(ctx, http.MethodPost, strings.TrimRight(client.config.BaseURL, "/")+"/embeddings", map[string]any{
		"model": client.config.EmbeddingModel,
		"input": text,
	}, &response)
	if err != nil {
		return nil, err
	}
	if len(response.Data) == 0 {
		return nil, fmt.Errorf("embedding response missing data")
	}
	return response.Data[0].Embedding, nil
}

func (openAICompatibleProvider) Generate(ctx context.Context, client *Client, req TextRequest) (string, error) {
	var response struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	err := client.doJSON(ctx, http.MethodPost, strings.TrimRight(client.config.BaseURL, "/")+"/chat/completions", map[string]any{
		"model": client.config.ChatModel,
		"messages": []map[string]string{
			{"role": "system", "content": req.System},
			{"role": "user", "content": req.User},
		},
		"temperature": req.Temperature,
	}, &response)
	if err != nil {
		return "", err
	}
	if len(response.Choices) == 0 {
		return "", fmt.Errorf("chat response missing choices")
	}
	return strings.TrimSpace(response.Choices[0].Message.Content), nil
}

func deterministicEmbedding(text string) []float64 {
	sum := sha1.Sum([]byte(text))
	embedding := make([]float64, 16)
	for i := 0; i < len(embedding); i++ {
		b := sum[i]
		embedding[i] = (float64(b)/255.0)*2.0 - 1.0
	}
	return normalizeVector(embedding)
}

func normalizeVector(values []float64) []float64 {
	var total float64
	for _, value := range values {
		total += value * value
	}
	if total == 0 {
		return values
	}
	norm := math.Sqrt(total)
	out := make([]float64, len(values))
	for i, value := range values {
		out[i] = value / norm
	}
	return out
}

func (c *Client) RecordFallback(component, reason string) {
	c.RecordFallbackEvent("", component, reason)
}

func (c *Client) RecordFallbackEvent(persona, component, reason string) {
	if c == nil {
		return
	}
	persona = strings.TrimSpace(persona)
	component = strings.TrimSpace(component)
	reason = strings.TrimSpace(reason)
	if component == "" || reason == "" {
		return
	}
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	if c.stats.Fallbacks == nil {
		c.stats.Fallbacks = map[string]int{}
	}
	c.stats.Fallbacks[component+"|"+reason]++
	c.stats.PendingEvents = append(c.stats.PendingEvents, model.ModelFallbackEvent{
		Persona:   persona,
		Component: component,
		Reason:    reason,
	})
}

func (c *Client) DrainFallbackEvents() []model.ModelFallbackEvent {
	if c == nil {
		return nil
	}

	c.statsMu.Lock()
	events := append([]model.ModelFallbackEvent(nil), c.stats.PendingEvents...)
	c.stats.PendingEvents = nil
	c.statsMu.Unlock()

	sort.Slice(events, func(i, j int) bool {
		left := events[i]
		right := events[j]
		switch {
		case left.Persona != right.Persona:
			return left.Persona < right.Persona
		case left.Component != right.Component:
			return left.Component < right.Component
		default:
			return left.Reason < right.Reason
		}
	})
	return events
}

func (c *Client) Summary() model.ModelUsageSummary {
	if c == nil {
		return model.ModelUsageSummary{}
	}

	c.statsMu.Lock()
	stats := c.stats
	fallbacks := make(map[string]int, len(c.stats.Fallbacks))
	for key, count := range c.stats.Fallbacks {
		fallbacks[key] = count
	}
	c.statsMu.Unlock()

	summary := model.ModelUsageSummary{
		Provider:                        c.config.Provider,
		ChatModel:                       c.config.ChatModel,
		EmbeddingModel:                  c.config.EmbeddingModel,
		EmbeddingMode:                   embeddingMode(stats.EmbeddingProviderResponses, stats.EmbeddingDeterministicResponses),
		GenerateRequests:                stats.GenerateRequests,
		GenerateSuccesses:               stats.GenerateSuccesses,
		GenerateFailures:                stats.GenerateFailures,
		GenerateUnsupported:             stats.GenerateUnsupported,
		EmbeddingRequests:               stats.EmbeddingRequests,
		EmbeddingProviderResponses:      stats.EmbeddingProviderResponses,
		EmbeddingDeterministicResponses: stats.EmbeddingDeterministicResponses,
		EmbeddingFailures:               stats.EmbeddingFailures,
	}

	keys := make([]string, 0, len(fallbacks))
	for key := range fallbacks {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		component, reason, _ := strings.Cut(key, "|")
		summary.Fallbacks = append(summary.Fallbacks, model.ModelFallbackSummary{
			Component: component,
			Reason:    reason,
			Count:     fallbacks[key],
		})
	}

	reasons := []string{}
	seen := map[string]bool{}
	addReason := func(reason string) {
		if reason == "" || seen[reason] {
			return
		}
		seen[reason] = true
		reasons = append(reasons, reason)
	}
	if summary.GenerateFailures > 0 {
		addReason("model_generation_failed")
	}
	if summary.GenerateUnsupported > 0 {
		addReason("model_generation_unavailable")
	}
	if summary.EmbeddingDeterministicResponses > 0 {
		addReason("deterministic_embeddings_active")
	}
	if summary.EmbeddingFailures > 0 {
		addReason("embedding_provider_failed")
	}
	if len(summary.Fallbacks) > 0 {
		addReason("heuristic_fallback_triggered")
	}
	summary.DegradationReasons = reasons
	summary.Degraded = len(reasons) > 0
	return summary
}

func (c *Client) LoadSummary(summary model.ModelUsageSummary) {
	if c == nil {
		return
	}

	fallbacks := map[string]int{}
	for _, item := range summary.Fallbacks {
		if item.Component == "" || item.Reason == "" || item.Count <= 0 {
			continue
		}
		fallbacks[item.Component+"|"+item.Reason] = item.Count
	}

	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	c.stats = usageStats{
		GenerateRequests:                summary.GenerateRequests,
		GenerateSuccesses:               summary.GenerateSuccesses,
		GenerateFailures:                summary.GenerateFailures,
		GenerateUnsupported:             summary.GenerateUnsupported,
		EmbeddingRequests:               summary.EmbeddingRequests,
		EmbeddingProviderResponses:      summary.EmbeddingProviderResponses,
		EmbeddingDeterministicResponses: summary.EmbeddingDeterministicResponses,
		EmbeddingFailures:               summary.EmbeddingFailures,
		Fallbacks:                       fallbacks,
	}
}

func (c *Client) UsesDeterministicEmbeddings() bool {
	return c.usesDeterministicEmbeddings()
}

func ClassifyError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUnsupported):
		return "provider_unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "429"), strings.Contains(lower, "rate limit"), strings.Contains(lower, "too many requests"):
		return "rate_limited"
	default:
		return "provider_error"
	}
}

func (c *Client) recordGenerateResult(text string, err error) {
	if c == nil {
		return
	}
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	c.stats.GenerateRequests++
	switch {
	case err == nil:
		c.stats.GenerateSuccesses++
	case errors.Is(err, ErrUnsupported):
		c.stats.GenerateUnsupported++
	default:
		c.stats.GenerateFailures++
	}
}

func (c *Client) recordEmbeddingResult(success bool, deterministic bool, err error) {
	if c == nil {
		return
	}
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	c.stats.EmbeddingRequests++
	switch {
	case success && deterministic:
		c.stats.EmbeddingDeterministicResponses++
	case success:
		c.stats.EmbeddingProviderResponses++
	default:
		c.stats.EmbeddingFailures++
	}
}

func (c *Client) usesDeterministicEmbeddings() bool {
	if c == nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(c.config.Provider), "local")
}

func embeddingMode(providerResponses, deterministicResponses int) string {
	switch {
	case providerResponses > 0 && deterministicResponses > 0:
		return "mixed"
	case deterministicResponses > 0:
		return "deterministic"
	case providerResponses > 0:
		return "provider"
	default:
		return "none"
	}
}

func (c *Client) cacheNamespace() string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.config.CacheNamespace)
}

func (c *Client) cachedTextResponse(req TextRequest) (string, bool) {
	key, ok := c.textResponseCacheKey(req)
	if !ok {
		return "", false
	}
	textResponseCache.mu.Lock()
	value, hit := textResponseCache.entries[key]
	textResponseCache.mu.Unlock()
	return value, hit
}

func (c *Client) storeCachedTextResponse(req TextRequest, text string) {
	key, ok := c.textResponseCacheKey(req)
	if !ok {
		return
	}
	textResponseCache.mu.Lock()
	textResponseCache.entries[key] = text
	textResponseCache.mu.Unlock()
}

func (c *Client) textResponseCacheKey(req TextRequest) (string, bool) {
	namespace := c.cacheNamespace()
	if namespace == "" {
		return "", false
	}
	sum := sha1.Sum([]byte(strings.Join([]string{
		namespace,
		strings.TrimSpace(c.config.Provider),
		strings.TrimSpace(c.config.BaseURL),
		strings.TrimSpace(c.config.ChatModel),
		fmt.Sprintf("%.4f", req.Temperature),
		req.System,
		req.User,
	}, "\x00")))
	return fmt.Sprintf("%s:%x", namespace, sum), true
}
