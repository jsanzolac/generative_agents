package persona

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/world"
)

type RetrievedContext struct {
	CurrEvent *memory.ConceptNode
	Events    []*memory.ConceptNode
	Thoughts  []*memory.ConceptNode
}

func (p *Persona) Perceive(maze *world.Maze) []*memory.ConceptNode {
	if maze == nil || p.Scratch.CurrTile == nil {
		return nil
	}

	nearbyTiles := maze.GetNearbyTiles(*p.Scratch.CurrTile, p.Scratch.VisionR)
	for _, coord := range nearbyTiles {
		tile := maze.AccessTile(coord)
		p.SMem.Remember(tile.World, tile.Sector, tile.Arena, tile.GameObject)
	}

	currArenaPath := maze.GetTilePath(*p.Scratch.CurrTile, "arena")
	type distEvent struct {
		Dist  float64
		Event model.Event
	}
	seenEvents := map[model.Event]bool{}
	candidates := make([]distEvent, 0)
	for _, coord := range nearbyTiles {
		tile := maze.AccessTile(coord)
		if len(tile.Events) == 0 {
			continue
		}
		if maze.GetTilePath(coord, "arena") != currArenaPath {
			continue
		}
		dist := math.Hypot(float64(coord.X-p.Scratch.CurrTile.X), float64(coord.Y-p.Scratch.CurrTile.Y))
		for event := range tile.Events {
			if seenEvents[event] {
				continue
			}
			seenEvents[event] = true
			candidates = append(candidates, distEvent{Dist: dist, Event: event})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Dist == candidates[j].Dist {
			return eventSortKey(candidates[i].Event) < eventSortKey(candidates[j].Event)
		}
		return candidates[i].Dist < candidates[j].Dist
	})

	limit := p.Scratch.AttBandwidth
	if limit <= 0 || limit > len(candidates) {
		limit = len(candidates)
	}
	latestEvents := p.AMem.GetSummarizedLatestEvents(p.Scratch.Retention)
	retEvents := make([]*memory.ConceptNode, 0, limit)
	for _, candidate := range candidates[:limit] {
		node := p.observeEvent(candidate.Event, latestEvents)
		if node != nil {
			retEvents = append(retEvents, node)
		}
	}

	return retEvents
}

func (p *Persona) Retrieve(perceived []*memory.ConceptNode) map[string]RetrievedContext {
	retrieved := make(map[string]RetrievedContext, len(perceived))
	for _, event := range perceived {
		focal := event.Description
		eventCandidates, thoughtCandidates := p.retrievalCandidates(event, focal)
		retrieved[event.Description] = RetrievedContext{
			CurrEvent: event,
			Events:    p.rankRelevantNodes(eventCandidates, focal, 8),
			Thoughts:  p.rankRelevantNodes(thoughtCandidates, focal, 8),
		}
	}
	return retrieved
}

func (p *Persona) retrievalCandidates(event *memory.ConceptNode, focal string) ([]*memory.ConceptNode, []*memory.ConceptNode) {
	keywordEvents := p.AMem.RetrieveRelevantEvents(event.Subject, event.Predicate, event.Object)
	keywordThoughts := p.AMem.RetrieveRelevantThoughts(event.Subject, event.Predicate, event.Object)

	semanticEvents := p.semanticCandidates(p.AMem.SeqEvent, focal, 12)
	semanticThoughts := p.semanticCandidates(p.AMem.SeqThought, focal, 12)

	return mergeNodeSets(keywordEvents, semanticEvents), mergeNodeSets(keywordThoughts, semanticThoughts)
}

func (p *Persona) rankRelevantNodes(nodes []*memory.ConceptNode, focal string, limit int) []*memory.ConceptNode {
	if len(nodes) == 0 {
		return nil
	}

	scored := p.scoreNodes(nodes, focal)
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score == scored[j].Score {
			return scored[i].Node.Created.After(scored[j].Node.Created)
		}
		return scored[i].Score > scored[j].Score
	})

	if limit > 0 && len(scored) > limit {
		scored = scored[:limit]
	}
	out := make([]*memory.ConceptNode, 0, len(scored))
	for _, item := range scored {
		item.Node.LastAccessed = p.Scratch.CurrTime
		out = append(out, item.Node)
	}
	return out
}

type scoredNode struct {
	Node  *memory.ConceptNode
	Score float64
}

func (p *Persona) scoreNodes(nodes []*memory.ConceptNode, focal string) []scoredNode {
	sortedByAccess := append([]*memory.ConceptNode(nil), nodes...)
	sort.SliceStable(sortedByAccess, func(i, j int) bool {
		return sortedByAccess[i].LastAccessed.Before(sortedByAccess[j].LastAccessed)
	})

	recency := map[string]float64{}
	for idx, node := range sortedByAccess {
		recency[node.NodeID] = math.Pow(p.Scratch.RecencyDecay, float64(idx+1))
	}
	normalizeScores(recency)

	importance := map[string]float64{}
	for _, node := range nodes {
		importance[node.NodeID] = float64(node.Poignancy)
	}
	normalizeScores(importance)

	focalEmbedding := p.embeddingFor(focal)
	relevance := map[string]float64{}
	for _, node := range nodes {
		relevance[node.NodeID] = cosineSimilarity(p.embeddingFor(node.EmbeddingKey), focalEmbedding)
	}
	normalizeScores(relevance)

	out := make([]scoredNode, 0, len(nodes))
	for _, node := range nodes {
		score := p.Scratch.RecencyW*recency[node.NodeID]*0.5 +
			p.Scratch.RelevanceW*relevance[node.NodeID]*3.0 +
			p.Scratch.ImportanceW*importance[node.NodeID]*2.0
		out = append(out, scoredNode{Node: node, Score: score})
	}
	return out
}

func (p *Persona) semanticCandidates(nodes []*memory.ConceptNode, focal string, limit int) []*memory.ConceptNode {
	if len(nodes) == 0 || limit <= 0 {
		return nil
	}
	focalEmbedding := p.embeddingFor(focal)
	if len(focalEmbedding) == 0 {
		return nil
	}

	scored := make([]scoredNode, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || strings.Contains(strings.ToLower(node.EmbeddingKey), "idle") {
			continue
		}
		score := cosineSimilarity(p.embeddingFor(node.EmbeddingKey), focalEmbedding)
		scored = append(scored, scoredNode{Node: node, Score: score})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score == scored[j].Score {
			return scored[i].Node.Created.After(scored[j].Node.Created)
		}
		return scored[i].Score > scored[j].Score
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	out := make([]*memory.ConceptNode, 0, len(scored))
	for _, item := range scored {
		out = append(out, item.Node)
	}
	return out
}

func mergeNodeSets(groups ...[]*memory.ConceptNode) []*memory.ConceptNode {
	seen := map[string]bool{}
	out := []*memory.ConceptNode{}
	for _, group := range groups {
		for _, node := range group {
			if node == nil || seen[node.NodeID] {
				continue
			}
			seen[node.NodeID] = true
			out = append(out, node)
		}
	}
	return out
}

func normalizeScores(values map[string]float64) {
	if len(values) == 0 {
		return
	}

	minValue := math.Inf(1)
	maxValue := math.Inf(-1)
	for _, value := range values {
		if value < minValue {
			minValue = value
		}
		if value > maxValue {
			maxValue = value
		}
	}

	if maxValue == minValue {
		for key := range values {
			values[key] = 0.5
		}
		return
	}

	span := maxValue - minValue
	for key, value := range values {
		values[key] = (value - minValue) / span
	}
}

func cosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	length := len(a)
	if len(b) < length {
		length = len(b)
	}
	if length == 0 {
		return 0
	}

	var dot, normA, normB float64
	for idx := 0; idx < length; idx++ {
		dot += a[idx] * b[idx]
		normA += a[idx] * a[idx]
		normB += b[idx] * b[idx]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func eventSortKey(event model.Event) string {
	return event.Subject + "\x00" + event.Predicate + "\x00" + event.Object + "\x00" + event.Desc
}

func (p *Persona) observeEvent(event model.Event, latestEvents map[model.EventTriple]struct{}) *memory.ConceptNode {
	s, pred, obj, desc := event.Subject, event.Predicate, event.Object, event.Desc
	if pred == "" {
		pred = "is"
		obj = "idle"
		desc = "idle"
	}

	description := fmt.Sprintf("%s is %s", lastPathSegment(s), desc)
	eventTriple := model.EventTriple{Subject: s, Predicate: pred, Object: obj}
	if _, seen := latestEvents[eventTriple]; seen {
		return nil
	}

	keywords := []string{lastPathSegment(s), lastPathSegment(obj)}
	embeddingKey := embeddingInput(description)
	embedding := p.embeddingFor(embeddingKey)
	poignancy := generatePoignancy("event", embeddingKey, p.Scratch.ActDescription)

	chatNodeIDs := []string{}
	if s == p.Name && pred == "chat with" {
		chatKey := p.Scratch.ActDescription
		chatEmbedding := p.embeddingFor(chatKey)
		chatNode := p.AMem.AddChat(
			p.Scratch.CurrTime,
			nil,
			p.Scratch.ActEvent.Subject,
			p.Scratch.ActEvent.Predicate,
			p.Scratch.ActEvent.Object,
			p.Scratch.ActDescription,
			keywords,
			generatePoignancy("chat", p.Scratch.ActDescription, p.Scratch.ActDescription),
			chatKey,
			chatEmbedding,
			model.ChatRows(p.Scratch.Chat),
		)
		chatNodeIDs = []string{chatNode.NodeID}
	}

	node := p.AMem.AddEvent(
		p.Scratch.CurrTime,
		nil,
		s,
		pred,
		obj,
		description,
		keywords,
		poignancy,
		embeddingKey,
		embedding,
		chatNodeIDs,
	)
	latestEvents[eventTriple] = struct{}{}
	p.Scratch.ImportanceTriggerCurr -= poignancy
	p.Scratch.ImportanceEleN++
	return node
}

func generatePoignancy(eventType, description, actDescription string) int {
	if strings.Contains(description, "is idle") {
		return 1
	}
	switch eventType {
	case "chat":
		return clamp(4+len(strings.Fields(actDescription))/6, 2, 10)
	default:
		return clamp(3+len(strings.Fields(description))/5, 1, 10)
	}
}

func embeddingInput(description string) string {
	if start := strings.Index(description, "("); start >= 0 {
		if end := strings.Index(description[start:], ")"); end > 1 {
			return strings.TrimSpace(description[start+1 : start+end])
		}
	}
	return description
}

func lastPathSegment(value string) string {
	if value == "" {
		return ""
	}
	parts := strings.Split(value, ":")
	return strings.TrimSpace(parts[len(parts)-1])
}

func clamp(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
