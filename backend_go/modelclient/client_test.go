package modelclient

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type stubProvider struct {
	generatedText string
	generateCalls int
}

func (s *stubProvider) Embed(_ context.Context, _ *Client, _ string) ([]float64, error) {
	return nil, ErrUnsupported
}

func (s *stubProvider) Generate(_ context.Context, _ *Client, _ TextRequest) (string, error) {
	s.generateCalls++
	return s.generatedText, nil
}

func TestLocalProviderSummaryTracksDeterministicEmbeddingsAndUnsupportedGeneration(t *testing.T) {
	client, err := New(Config{Provider: "local"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := client.Embed(context.Background(), "physics coursework"); err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if _, err := client.Generate(context.Background(), TextRequest{System: "x", User: "y", Temperature: 0.1}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
	client.RecordFallback("daily_requirements", "invalid_json")

	summary := client.Summary()
	if !summary.Degraded {
		t.Fatalf("expected degraded summary, got %#v", summary)
	}
	if summary.EmbeddingDeterministicResponses != 1 {
		t.Fatalf("expected one deterministic embedding response, got %#v", summary)
	}
	if summary.EmbeddingMode != "deterministic" {
		t.Fatalf("expected deterministic embedding mode, got %#v", summary)
	}
	if summary.GenerateUnsupported != 1 {
		t.Fatalf("expected one unsupported generation call, got %#v", summary)
	}
	if len(summary.Fallbacks) != 1 {
		t.Fatalf("expected one fallback record, got %#v", summary.Fallbacks)
	}
	if summary.Fallbacks[0].Component != "daily_requirements" || summary.Fallbacks[0].Reason != "invalid_json" {
		t.Fatalf("unexpected fallback summary: %#v", summary.Fallbacks)
	}
	for _, reason := range []string{"deterministic_embeddings_active", "model_generation_unavailable", "heuristic_fallback_triggered"} {
		if !slices.Contains(summary.DegradationReasons, reason) {
			t.Fatalf("expected degradation reason %q in %#v", reason, summary.DegradationReasons)
		}
	}
}

func TestClassifyErrorMapsUnsupportedAndTimeout(t *testing.T) {
	if got := ClassifyError(ErrUnsupported); got != "provider_unavailable" {
		t.Fatalf("unexpected unsupported classification: %q", got)
	}
	if got := ClassifyError(context.DeadlineExceeded); got != "timeout" {
		t.Fatalf("unexpected timeout classification: %q", got)
	}
}

func TestDrainFallbackEventsSortsAndClearsPendingEvents(t *testing.T) {
	client, err := New(Config{Provider: "local"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	client.RecordFallbackEvent("Zed", "talk_decision", "schema_mismatch")
	client.RecordFallbackEvent("Amy", "daily_requirements", "invalid_json")
	client.RecordFallbackEvent("Amy", "action_object", "invalid_option_selected")

	events := client.DrainFallbackEvents()
	if len(events) != 3 {
		t.Fatalf("expected three events, got %#v", events)
	}
	if events[0].Persona != "Amy" || events[0].Component != "action_object" {
		t.Fatalf("unexpected first event ordering: %#v", events)
	}
	if events[1].Persona != "Amy" || events[1].Component != "daily_requirements" {
		t.Fatalf("unexpected second event ordering: %#v", events)
	}
	if events[2].Persona != "Zed" || events[2].Component != "talk_decision" {
		t.Fatalf("unexpected third event ordering: %#v", events)
	}
	if pending := client.DrainFallbackEvents(); len(pending) != 0 {
		t.Fatalf("expected pending events to be cleared, got %#v", pending)
	}
}

func TestGenerateUsesSharedCacheNamespaceAcrossClients(t *testing.T) {
	textResponseCache.mu.Lock()
	textResponseCache.entries = map[string]string{}
	textResponseCache.mu.Unlock()

	firstProvider := &stubProvider{generatedText: "cached result"}
	firstClient := &Client{
		config: Config{
			Provider:       "openai-compatible",
			ChatModel:      "gpt-4.1-mini",
			CacheNamespace: "validation-suite",
		},
		provider: firstProvider,
	}

	secondProvider := &stubProvider{generatedText: "different result"}
	secondClient := &Client{
		config: Config{
			Provider:       "openai-compatible",
			ChatModel:      "gpt-4.1-mini",
			CacheNamespace: "validation-suite",
		},
		provider: secondProvider,
	}

	req := TextRequest{System: "system", User: "user", Temperature: 0.2}
	firstText, err := firstClient.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("first Generate: %v", err)
	}
	secondText, err := secondClient.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("second Generate: %v", err)
	}

	if firstText != "cached result" || secondText != "cached result" {
		t.Fatalf("expected shared cached text, got %q and %q", firstText, secondText)
	}
	if firstProvider.generateCalls != 1 {
		t.Fatalf("expected first provider to generate once, got %d", firstProvider.generateCalls)
	}
	if secondProvider.generateCalls != 0 {
		t.Fatalf("expected second provider cache hit, got %d provider calls", secondProvider.generateCalls)
	}
}

func TestRequestBudgetIncludesAllAttemptsAndBackoff(t *testing.T) {
	client, err := New(Config{
		Provider:   "openai-compatible",
		Timeout:    12 * time.Second,
		MaxRetries: 3,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got, want := client.RequestTimeout(), 12*time.Second; got != want {
		t.Fatalf("RequestTimeout = %v, want %v", got, want)
	}

	wantBudget := 12*time.Second*4 + (250*time.Millisecond + 500*time.Millisecond + 750*time.Millisecond)
	if got := client.RequestBudget(); got != wantBudget {
		t.Fatalf("RequestBudget = %v, want %v", got, wantBudget)
	}
}
