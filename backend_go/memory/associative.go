package memory

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"generative_agents/backend_go/model"
)

const nodeTimeLayout = "2006-01-02 15:04:05"

type ConceptNode struct {
	NodeID       string
	NodeCount    int
	TypeCount    int
	Type         string
	Depth        int
	Created      time.Time
	Expiration   *time.Time
	LastAccessed time.Time
	Subject      string
	Predicate    string
	Object       string
	Description  string
	EmbeddingKey string
	Poignancy    int
	Keywords     []string
	Filling      any
}

func (n *ConceptNode) SPOSummary() model.EventTriple {
	return model.EventTriple{Subject: n.Subject, Predicate: n.Predicate, Object: n.Object}
}

type AssociativeMemory struct {
	IDToNode          map[string]*ConceptNode
	SeqEvent          []*ConceptNode
	SeqThought        []*ConceptNode
	SeqChat           []*ConceptNode
	KWToEvent         map[string][]*ConceptNode
	KWToThought       map[string][]*ConceptNode
	KWToChat          map[string][]*ConceptNode
	KWStrengthEvent   map[string]int
	KWStrengthThought map[string]int
	Embeddings        map[string][]float64
}

type nodeDisk struct {
	NodeCount    int      `json:"node_count"`
	TypeCount    int      `json:"type_count"`
	Type         string   `json:"type"`
	Depth        int      `json:"depth"`
	Created      string   `json:"created"`
	Expiration   *string  `json:"expiration"`
	Subject      string   `json:"subject"`
	Predicate    string   `json:"predicate"`
	Object       string   `json:"object"`
	Description  string   `json:"description"`
	EmbeddingKey string   `json:"embedding_key"`
	Poignancy    int      `json:"poignancy"`
	Keywords     []string `json:"keywords"`
	Filling      any      `json:"filling"`
}

func NewAssociativeMemory() *AssociativeMemory {
	return &AssociativeMemory{
		IDToNode:          map[string]*ConceptNode{},
		SeqEvent:          []*ConceptNode{},
		SeqThought:        []*ConceptNode{},
		SeqChat:           []*ConceptNode{},
		KWToEvent:         map[string][]*ConceptNode{},
		KWToThought:       map[string][]*ConceptNode{},
		KWToChat:          map[string][]*ConceptNode{},
		KWStrengthEvent:   map[string]int{},
		KWStrengthThought: map[string]int{},
		Embeddings:        map[string][]float64{},
	}
}

func LoadAssociativeMemory(dir string) (*AssociativeMemory, error) {
	mem := NewAssociativeMemory()

	if err := loadEmbeddings(filepath.Join(dir, "embeddings.json"), &mem.Embeddings); err != nil {
		return nil, err
	}

	var nodes map[string]nodeDisk
	if err := loadJSON(filepath.Join(dir, "nodes.json"), &nodes); err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return nodeNumericID(ids[i]) < nodeNumericID(ids[j])
	})

	for _, id := range ids {
		disk := nodes[id]
		created, err := time.Parse(nodeTimeLayout, disk.Created)
		if err != nil {
			return nil, err
		}
		var expiration *time.Time
		if disk.Expiration != nil && *disk.Expiration != "" {
			value, err := time.Parse(nodeTimeLayout, *disk.Expiration)
			if err != nil {
				return nil, err
			}
			expiration = &value
		}
		embedding := mem.EnsureEmbedding(disk.EmbeddingKey)
		switch disk.Type {
		case "event":
			mem.AddEvent(created, expiration, disk.Subject, disk.Predicate, disk.Object, disk.Description, disk.Keywords, disk.Poignancy, disk.EmbeddingKey, embedding, disk.Filling)
		case "thought":
			mem.AddThought(created, expiration, disk.Subject, disk.Predicate, disk.Object, disk.Description, disk.Keywords, disk.Poignancy, disk.EmbeddingKey, embedding, disk.Filling)
		case "chat":
			mem.AddChat(created, expiration, disk.Subject, disk.Predicate, disk.Object, disk.Description, disk.Keywords, disk.Poignancy, disk.EmbeddingKey, embedding, disk.Filling)
		}
	}

	var strengths struct {
		Event   map[string]int `json:"kw_strength_event"`
		Thought map[string]int `json:"kw_strength_thought"`
	}
	if err := loadJSON(filepath.Join(dir, "kw_strength.json"), &strengths); err != nil {
		return nil, err
	}
	if strengths.Event != nil {
		mem.KWStrengthEvent = strengths.Event
	}
	if strengths.Thought != nil {
		mem.KWStrengthThought = strengths.Thought
	}

	return mem, nil
}

func (m *AssociativeMemory) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "embeddings.json"), m.Embeddings); err != nil {
		return err
	}

	nodes := map[string]nodeDisk{}
	for i := 1; i <= len(m.IDToNode); i++ {
		nodeID := fmt.Sprintf("node_%d", i)
		node, ok := m.IDToNode[nodeID]
		if !ok {
			continue
		}
		var expiration *string
		if node.Expiration != nil {
			value := node.Expiration.Format(nodeTimeLayout)
			expiration = &value
		}
		nodes[nodeID] = nodeDisk{
			NodeCount:    node.NodeCount,
			TypeCount:    node.TypeCount,
			Type:         node.Type,
			Depth:        node.Depth,
			Created:      node.Created.Format(nodeTimeLayout),
			Expiration:   expiration,
			Subject:      node.Subject,
			Predicate:    node.Predicate,
			Object:       node.Object,
			Description:  node.Description,
			EmbeddingKey: node.EmbeddingKey,
			Poignancy:    node.Poignancy,
			Keywords:     append([]string(nil), node.Keywords...),
			Filling:      node.Filling,
		}
	}
	if err := writeJSON(filepath.Join(dir, "nodes.json"), nodes); err != nil {
		return err
	}

	return writeJSON(filepath.Join(dir, "kw_strength.json"), map[string]any{
		"kw_strength_event":   m.KWStrengthEvent,
		"kw_strength_thought": m.KWStrengthThought,
	})
}

func (m *AssociativeMemory) AddEvent(created time.Time, expiration *time.Time, s, p, o, description string, keywords []string, poignancy int, embeddingKey string, embedding []float64, filling any) *ConceptNode {
	nodeCount := len(m.IDToNode) + 1
	typeCount := len(m.SeqEvent) + 1
	if strings.Contains(description, "(") {
		parts := strings.Fields(description)
		if len(parts) >= 3 {
			description = strings.Join(parts[:3], " ") + " " + strings.TrimSuffix(strings.Split(description, "(")[1], ")")
		}
	}
	node := &ConceptNode{
		NodeID:       fmt.Sprintf("node_%d", nodeCount),
		NodeCount:    nodeCount,
		TypeCount:    typeCount,
		Type:         "event",
		Depth:        0,
		Created:      created,
		Expiration:   expiration,
		LastAccessed: created,
		Subject:      s,
		Predicate:    p,
		Object:       o,
		Description:  description,
		EmbeddingKey: embeddingKey,
		Poignancy:    poignancy,
		Keywords:     normalizeKeywords(keywords),
		Filling:      filling,
	}
	m.SeqEvent = prependNode(m.SeqEvent, node)
	m.IDToNode[node.NodeID] = node
	m.addKeywords(m.KWToEvent, node.Keywords, node)
	if fmt.Sprintf("%s %s", p, o) != "is idle" {
		for _, kw := range node.Keywords {
			m.KWStrengthEvent[kw]++
		}
	}
	if embeddingKey != "" {
		m.Embeddings[embeddingKey] = embedding
	}
	return node
}

func (m *AssociativeMemory) AddThought(created time.Time, expiration *time.Time, s, p, o, description string, keywords []string, poignancy int, embeddingKey string, embedding []float64, filling any) *ConceptNode {
	nodeCount := len(m.IDToNode) + 1
	typeCount := len(m.SeqThought) + 1
	depth := 1
	if ids, ok := filling.([]string); ok && len(ids) > 0 {
		maxDepth := 0
		for _, id := range ids {
			if node, exists := m.IDToNode[id]; exists && node.Depth > maxDepth {
				maxDepth = node.Depth
			}
		}
		depth += maxDepth
	}
	node := &ConceptNode{
		NodeID:       fmt.Sprintf("node_%d", nodeCount),
		NodeCount:    nodeCount,
		TypeCount:    typeCount,
		Type:         "thought",
		Depth:        depth,
		Created:      created,
		Expiration:   expiration,
		LastAccessed: created,
		Subject:      s,
		Predicate:    p,
		Object:       o,
		Description:  description,
		EmbeddingKey: embeddingKey,
		Poignancy:    poignancy,
		Keywords:     normalizeKeywords(keywords),
		Filling:      filling,
	}
	m.SeqThought = prependNode(m.SeqThought, node)
	m.IDToNode[node.NodeID] = node
	m.addKeywords(m.KWToThought, node.Keywords, node)
	if fmt.Sprintf("%s %s", p, o) != "is idle" {
		for _, kw := range node.Keywords {
			m.KWStrengthThought[kw]++
		}
	}
	if embeddingKey != "" {
		m.Embeddings[embeddingKey] = embedding
	}
	return node
}

func (m *AssociativeMemory) AddChat(created time.Time, expiration *time.Time, s, p, o, description string, keywords []string, poignancy int, embeddingKey string, embedding []float64, filling any) *ConceptNode {
	nodeCount := len(m.IDToNode) + 1
	typeCount := len(m.SeqChat) + 1
	node := &ConceptNode{
		NodeID:       fmt.Sprintf("node_%d", nodeCount),
		NodeCount:    nodeCount,
		TypeCount:    typeCount,
		Type:         "chat",
		Depth:        0,
		Created:      created,
		Expiration:   expiration,
		LastAccessed: created,
		Subject:      s,
		Predicate:    p,
		Object:       o,
		Description:  description,
		EmbeddingKey: embeddingKey,
		Poignancy:    poignancy,
		Keywords:     normalizeKeywords(keywords),
		Filling:      filling,
	}
	m.SeqChat = prependNode(m.SeqChat, node)
	m.IDToNode[node.NodeID] = node
	m.addKeywords(m.KWToChat, node.Keywords, node)
	if embeddingKey != "" {
		m.Embeddings[embeddingKey] = embedding
	}
	return node
}

func (m *AssociativeMemory) GetSummarizedLatestEvents(retention int) map[model.EventTriple]struct{} {
	out := map[model.EventTriple]struct{}{}
	if retention > len(m.SeqEvent) {
		retention = len(m.SeqEvent)
	}
	for _, node := range m.SeqEvent[:retention] {
		out[node.SPOSummary()] = struct{}{}
	}
	return out
}

func (m *AssociativeMemory) RetrieveRelevantThoughts(s, p, o string) []*ConceptNode {
	return m.retrieveByKeywords(m.KWToThought, s, p, o)
}

func (m *AssociativeMemory) RetrieveRelevantEvents(s, p, o string) []*ConceptNode {
	return m.retrieveByKeywords(m.KWToEvent, s, p, o)
}

func (m *AssociativeMemory) GetLastChat(targetPersonaName string) *ConceptNode {
	nodes := m.KWToChat[strings.ToLower(targetPersonaName)]
	if len(nodes) == 0 {
		return nil
	}
	return nodes[0]
}

func (m *AssociativeMemory) EnsureEmbedding(key string) []float64 {
	if key == "" {
		return nil
	}
	if embedding, ok := m.Embeddings[key]; ok {
		return embedding
	}
	embedding := deterministicEmbedding(key)
	m.Embeddings[key] = embedding
	return embedding
}

func (m *AssociativeMemory) LookupEmbedding(key string) ([]float64, bool) {
	embedding, ok := m.Embeddings[key]
	return embedding, ok
}

func (m *AssociativeMemory) StoreEmbedding(key string, embedding []float64) {
	if key == "" || embedding == nil {
		return
	}
	m.Embeddings[key] = embedding
}

func (m *AssociativeMemory) HasDeterministicEmbeddings() bool {
	for key, embedding := range m.Embeddings {
		if len(embedding) != 16 {
			continue
		}
		expected := deterministicEmbedding(key)
		if embeddingsEqual(embedding, expected) {
			return true
		}
	}
	return false
}

func (m *AssociativeMemory) addKeywords(target map[string][]*ConceptNode, keywords []string, node *ConceptNode) {
	for _, kw := range keywords {
		target[kw] = prependNode(target[kw], node)
	}
}

func (m *AssociativeMemory) retrieveByKeywords(index map[string][]*ConceptNode, contents ...string) []*ConceptNode {
	seen := map[string]bool{}
	out := []*ConceptNode{}
	for _, content := range contents {
		key := strings.ToLower(content)
		for _, node := range index[key] {
			if seen[node.NodeID] {
				continue
			}
			seen[node.NodeID] = true
			out = append(out, node)
		}
	}
	return out
}

func prependNode(nodes []*ConceptNode, node *ConceptNode) []*ConceptNode {
	nodes = append(nodes, nil)
	copy(nodes[1:], nodes[:len(nodes)-1])
	nodes[0] = node
	return nodes
}

func normalizeKeywords(keywords []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(keywords))
	for _, kw := range keywords {
		kw = strings.ToLower(strings.TrimSpace(kw))
		if kw == "" || seen[kw] {
			continue
		}
		seen[kw] = true
		out = append(out, kw)
	}
	return out
}

func nodeNumericID(id string) int {
	parts := strings.Split(id, "_")
	if len(parts) == 0 {
		return 0
	}
	value, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0
	}
	return value
}

func loadEmbeddings(path string, target *map[string][]float64) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var raw map[string][]float64
	if err := json.Unmarshal(data, &raw); err == nil {
		*target = raw
		return nil
	}

	var generic map[string][]any
	if err := json.Unmarshal(data, &generic); err != nil {
		return err
	}
	out := map[string][]float64{}
	for key, values := range generic {
		out[key] = make([]float64, 0, len(values))
		for _, value := range values {
			switch typed := value.(type) {
			case float64:
				out[key] = append(out[key], typed)
			case int:
				out[key] = append(out[key], float64(typed))
			}
		}
	}
	*target = out
	return nil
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

func embeddingsEqual(left, right []float64) bool {
	if len(left) != len(right) {
		return false
	}
	for idx := range left {
		if left[idx] != right[idx] {
			return false
		}
	}
	return true
}
