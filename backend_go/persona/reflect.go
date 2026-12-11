package persona

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"generative_agents/backend_go/memory"
)

func (p *Persona) reflectImportantMemories() {
	nodes := p.recentMeaningfulNodes()
	if len(nodes) == 0 {
		return
	}

	focalPoints := p.focalPoints(nodes, 3)
	if modeled, ok := p.focalPointsWithModel(nodes, 3); ok && len(modeled) > 0 {
		focalPoints = modeled
	}

	for _, focal := range focalPoints {
		relevant := p.nodesForFocalPoint(nodes, focal, 4)
		if len(relevant) == 0 {
			continue
		}

		evidence := make([]string, 0, len(relevant))
		summaries := make([]string, 0, len(relevant))
		for _, node := range relevant {
			evidence = append(evidence, node.NodeID)
			summaries = append(summaries, node.EmbeddingKey)
		}

		thought := fmt.Sprintf("%s keeps noticing a pattern around %s: %s.", p.Name, focal, strings.Join(summaries[:minInt(3, len(summaries))], "; "))
		if modeledThought, ok := p.insightWithModel(focal, relevant); ok && strings.TrimSpace(modeledThought) != "" {
			thought = modeledThought
		}
		expiration := p.Scratch.CurrTime.Add(30 * 24 * time.Hour)
		embedding := p.embeddingFor(thought)
		p.AMem.AddThought(
			p.Scratch.CurrTime,
			&expiration,
			p.Name,
			"reflect",
			focal,
			thought,
			[]string{"reflection", p.Name, focal},
			4+len(relevant),
			thought,
			embedding,
			evidence,
		)
	}
}

func (p *Persona) reflectConversation() {
	if len(p.RecentConversation) == 0 || p.RecentConversationWith == "" {
		return
	}

	lastLines := make([]string, 0, len(p.RecentConversation))
	for _, row := range p.RecentConversation {
		lastLines = append(lastLines, row.Speaker+": "+row.Text)
	}
	evidence := []string{}
	if chat := p.AMem.GetLastChat(p.RecentConversationWith); chat != nil {
		evidence = append(evidence, chat.NodeID)
	}
	topic := p.conversationReflectionTopic(lastLines, evidence)

	expiration := p.Scratch.CurrTime.Add(30 * 24 * time.Hour)
	planningThought := fmt.Sprintf("For %s's planning: follow up with %s about %s when there is time.", p.Name, p.RecentConversationWith, topic)
	if modeled, ok := p.conversationFollowUpThoughtWithModel(topic, lastLines); ok {
		planningThought = modeled
	}
	p.AMem.AddThought(
		p.Scratch.CurrTime,
		&expiration,
		p.Name,
		"plan after chat",
		p.RecentConversationWith,
		planningThought,
		[]string{p.Name, p.RecentConversationWith, "conversation", topic},
		5,
		planningThought,
		p.embeddingFor(planningThought),
		evidence,
	)

	memoThought := fmt.Sprintf("%s remembers that the conversation with %s centered on %s.", p.Name, p.RecentConversationWith, topic)
	if modeled, ok := p.conversationMemoryThoughtWithModel(topic, lastLines); ok {
		memoThought = modeled
	}
	p.AMem.AddThought(
		p.Scratch.CurrTime,
		&expiration,
		p.Name,
		"remember",
		"conversation",
		memoThought,
		[]string{p.Name, "memory", p.RecentConversationWith, topic},
		5,
		memoThought,
		p.embeddingFor(memoThought),
		evidence,
	)
}

func (p *Persona) conversationReflectionTopic(lines []string, evidence []string) string {
	if topic, ok := p.conversationTopicWithModel(lines); ok {
		return topic
	}
	if len(evidence) > 0 {
		if chat := p.AMem.GetLastChat(p.RecentConversationWith); chat != nil && strings.TrimSpace(chat.Description) != "" {
			return inferConversationTopic(chat.Description, strings.Join(lines, " "))
		}
	}
	return inferConversationTopic(strings.Join(lines, " "))
}

func (p *Persona) conversationTopicWithModel(lines []string) (string, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nRecent conversation with %s:\n- %s\nReturn one short topic phrase only.",
		p.Name,
		p.RecentConversationWith,
		strings.Join(lines, "\n- "),
	)
	text, ok := p.generateWithModel(
		"conversation_topic",
		"You extract one concise topic phrase from a conversation. Output plain text only.",
		prompt,
		0.2,
	)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(strings.Trim(text, "\""))
	if text == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "conversation_topic", "schema_mismatch")
	}
	return text, text != ""
}

func (p *Persona) conversationFollowUpThoughtWithModel(topic string, lines []string) (string, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nConversation partner: %s\nTopic: %s\nConversation lines:\n- %s\nWrite one planning-oriented follow-up thought sentence.",
		p.Name,
		p.RecentConversationWith,
		topic,
		strings.Join(lines, "\n- "),
	)
	text, ok := p.generateWithModel(
		"conversation_follow_up_thought",
		"You write one planning follow-up thought after a conversation. Output plain text only.",
		prompt,
		0.3,
	)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "conversation_follow_up_thought", "schema_mismatch")
	}
	return text, text != ""
}

func (p *Persona) conversationMemoryThoughtWithModel(topic string, lines []string) (string, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nConversation partner: %s\nTopic: %s\nConversation lines:\n- %s\nWrite one memory-oriented reflection sentence.",
		p.Name,
		p.RecentConversationWith,
		topic,
		strings.Join(lines, "\n- "),
	)
	text, ok := p.generateWithModel(
		"conversation_memory_thought",
		"You write one memory reflection sentence after a conversation. Output plain text only.",
		prompt,
		0.3,
	)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "conversation_memory_thought", "schema_mismatch")
	}
	return text, text != ""
}

func (p *Persona) recentMeaningfulNodes() []*memory.ConceptNode {
	nodes := append([]*memory.ConceptNode{}, p.AMem.SeqEvent...)
	nodes = append(nodes, p.AMem.SeqThought...)
	filtered := make([]*memory.ConceptNode, 0, len(nodes))
	for _, node := range nodes {
		if strings.Contains(strings.ToLower(node.EmbeddingKey), "idle") {
			continue
		}
		filtered = append(filtered, node)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Created.Equal(filtered[j].Created) {
			return filtered[i].Poignancy > filtered[j].Poignancy
		}
		return filtered[i].Created.After(filtered[j].Created)
	})
	limit := p.Scratch.ImportanceEleN
	if limit <= 0 || limit > len(filtered) {
		limit = len(filtered)
	}
	return filtered[:limit]
}

func (p *Persona) applyReflectionCarryover() {
	candidates := p.reflectionCarryoverCandidates(4)
	if len(candidates) == 0 {
		return
	}

	primary := candidates[0]
	if cue := strings.TrimSpace(primary.Cue); cue != "" && shouldCarryReflectionIntoCurrently(p.Scratch.Currently, primary) {
		currentlyLower := strings.ToLower(p.Scratch.Currently)
		cueLower := strings.ToLower(cue)
		if !strings.Contains(currentlyLower, cueLower) {
			if strings.TrimSpace(p.Scratch.Currently) == "" {
				p.Scratch.Currently = fmt.Sprintf("%s is focused on %s.", p.Name, cue)
			} else {
				p.Scratch.Currently = strings.TrimSpace(strings.TrimSuffix(p.Scratch.Currently, ".")) + ". Current focus: " + cue + "."
			}
		}
	}

	for _, candidate := range candidates {
		if candidate.PlanningCue == "" || !shouldCarryReflectionIntoDailyPlan(p.Scratch.DailyPlanReq, candidate) {
			continue
		}
		planLower := strings.ToLower(p.Scratch.DailyPlanReq)
		cueLower := strings.ToLower(candidate.PlanningCue)
		if !strings.Contains(planLower, cueLower) {
			if strings.TrimSpace(p.Scratch.DailyPlanReq) == "" {
				p.Scratch.DailyPlanReq = candidate.PlanningCue
			} else {
				p.Scratch.DailyPlanReq = strings.TrimSpace(strings.TrimSuffix(p.Scratch.DailyPlanReq, ".")) + "; " + candidate.PlanningCue
			}
			break
		}
	}
}

type reflectionCarryover struct {
	Cue         string
	PlanningCue string
	Score       int
	Predicate   string
}

func (p *Persona) reflectionCarryoverCandidates(limit int) []reflectionCarryover {
	out := []reflectionCarryover{}
	seen := map[string]bool{}
	for _, node := range p.AMem.SeqThought {
		if node == nil {
			continue
		}
		candidate, ok := p.reflectionCarryoverFromNode(node)
		if !ok || strings.TrimSpace(candidate.Cue) == "" {
			continue
		}
		key := strings.ToLower(candidate.Cue + "|" + candidate.PlanningCue)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, candidate)
		if len(out) >= limit*3 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].Cue < out[j].Cue
		}
		return out[i].Score > out[j].Score
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (p *Persona) reflectionCarryoverFromNode(node *memory.ConceptNode) (reflectionCarryover, bool) {
	predicate := strings.ToLower(strings.TrimSpace(node.Predicate))
	text := strings.TrimSpace(node.EmbeddingKey)
	object := strings.TrimSpace(node.Object)
	score := maxInt(1, node.Poignancy)

	switch predicate {
	case "plan after chat":
		planningCue := summarizePlanningCue(text)
		cue := planningCue
		if cue == "" {
			cue = object
		}
		if cue == "" {
			cue = text
		}
		if planningCue == "" && object != "" {
			planningCue = fmt.Sprintf("follow up with %s", object)
		}
		return reflectionCarryover{
			Cue:         summarizeCueText(cue, text),
			PlanningCue: planningCue,
			Score:       score + 5,
			Predicate:   predicate,
		}, true
	case "reflect":
		cue := object
		if cue == "" {
			cue = text
		}
		return reflectionCarryover{
			Cue:         summarizeCueText(cue, text),
			PlanningCue: summarizePlanningCue(text),
			Score:       score + 3,
			Predicate:   predicate,
		}, true
	case "remember":
		return reflectionCarryover{
			Cue:         summarizeCueText(object, text),
			PlanningCue: summarizePlanningCue(text),
			Score:       score + 1,
			Predicate:   predicate,
		}, true
	default:
		return reflectionCarryover{}, false
	}
}

func shouldCarryReflectionIntoCurrently(existing string, candidate reflectionCarryover) bool {
	cue := strings.TrimSpace(candidate.Cue)
	if cue == "" || carryoverLooksRoutine(cue) || carryoverLooksAbstract(cue) {
		return false
	}
	if candidate.Predicate == "plan after chat" && strings.Contains(strings.ToLower(candidate.PlanningCue), "follow up with") {
		return true
	}
	if candidate.Score < 8 {
		return false
	}
	if wordCount(existing) >= 20 && candidate.Score < 10 {
		return false
	}
	return true
}

func shouldCarryReflectionIntoDailyPlan(existing string, candidate reflectionCarryover) bool {
	cue := strings.TrimSpace(candidate.PlanningCue)
	if cue == "" || carryoverLooksRoutine(cue) || carryoverLooksAbstract(cue) {
		return false
	}
	if candidate.Predicate == "plan after chat" && strings.Contains(strings.ToLower(cue), "follow up with") {
		return true
	}
	if strings.TrimSpace(existing) == "" {
		return candidate.Score >= 8
	}
	return candidate.Score >= 9
}

func carryoverLooksRoutine(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	return containsAny(
		lower,
		"have breakfast",
		"eat breakfast",
		"have lunch",
		"eat lunch",
		"have dinner",
		"eat dinner",
		"morning routine",
		"wake up",
		"waking up",
		"getting dressed",
		"brush teeth",
		"take a shower",
		"go to sleep",
		"sleep ",
	)
}

func carryoverLooksAbstract(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	return containsAny(
		lower,
		"embrace new perspectives",
		"be open to trying new things",
		"be open to new things",
		"incorporate more creativity",
		"more creativity into",
		"new perspectives",
	)
}

func wordCount(text string) int {
	return len(strings.Fields(strings.TrimSpace(text)))
}

func summarizePlanningCue(text string) string {
	text = strings.TrimSpace(strings.TrimSuffix(text, "."))
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "follow up with"):
		idx := strings.Index(lower, "follow up with")
		return strings.TrimSpace(text[idx:])
	case strings.Contains(lower, "focused on"):
		idx := strings.Index(lower, "focused on")
		return strings.TrimSpace(text[idx:])
	case strings.Contains(lower, "pattern around"):
		idx := strings.Index(lower, "pattern around")
		rest := strings.TrimSpace(text[idx+len("pattern around"):])
		if colon := strings.Index(rest, ":"); colon >= 0 {
			rest = strings.TrimSpace(rest[:colon])
		}
		return "pay attention to " + rest
	default:
		return summarizeCueText("", text)
	}
}

func summarizeCueText(primary, fallback string) string {
	primary = strings.TrimSpace(strings.TrimSuffix(primary, "."))
	if primary != "" {
		return primary
	}
	fallback = strings.TrimSpace(strings.TrimSuffix(fallback, "."))
	if fallback == "" {
		return ""
	}
	if idx := strings.Index(fallback, ":"); idx >= 0 && idx < len(fallback)-1 {
		return strings.TrimSpace(fallback[idx+1:])
	}
	return fallback
}

func (p *Persona) focalPoints(nodes []*memory.ConceptNode, limit int) []string {
	type bucket struct {
		keyword string
		score   int
	}
	scores := map[string]int{}
	skip := map[string]struct{}{
		"": {}, "is": {}, "plan": {}, "reflect": {}, "conversation": {}, "memory": {},
		strings.ToLower(p.Name):              {},
		strings.ToLower(p.Scratch.FirstName): {},
	}
	for _, node := range nodes {
		for _, keyword := range node.Keywords {
			if _, ok := skip[keyword]; ok {
				continue
			}
			scores[keyword] += maxInt(1, node.Poignancy)
		}
	}
	buckets := make([]bucket, 0, len(scores))
	for keyword, score := range scores {
		buckets = append(buckets, bucket{keyword: keyword, score: score})
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].score == buckets[j].score {
			return buckets[i].keyword < buckets[j].keyword
		}
		return buckets[i].score > buckets[j].score
	})
	if len(buckets) < limit {
		limit = len(buckets)
	}
	out := make([]string, 0, limit)
	for _, bucket := range buckets[:limit] {
		out = append(out, bucket.keyword)
	}
	return out
}

func (p *Persona) focalPointsWithModel(nodes []*memory.ConceptNode, limit int) ([]string, bool) {
	statements := make([]string, 0, len(nodes))
	for _, node := range nodes[:minInt(len(nodes), 12)] {
		statements = append(statements, node.EmbeddingKey)
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nRecent memory stream:\n- %s\nReturn a JSON array with up to %d short focal points for reflection.",
		p.Name,
		strings.Join(statements, "\n- "),
		limit,
	)
	text, ok := p.generateWithModel(
		"reflection_focal_points",
		"You select reflection focal points for a simulation character. Output only valid JSON.",
		prompt,
		0.2,
	)
	if !ok {
		return nil, false
	}
	var focals []string
	if err := decodeReflectArray(text, &focals); err != nil || len(focals) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "reflection_focal_points", "invalid_json")
		}
		return nil, false
	}
	return focals, true
}

func (p *Persona) insightWithModel(focal string, nodes []*memory.ConceptNode) (string, bool) {
	statements := make([]string, 0, len(nodes))
	for _, node := range nodes {
		statements = append(statements, node.EmbeddingKey)
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nFocal point: %s\nEvidence:\n- %s\nWrite one reflective insight sentence from a third-person narrator perspective.",
		p.Name,
		focal,
		strings.Join(statements, "\n- "),
	)
	text, ok := p.generateWithModel(
		"reflection_insight",
		"You write one reflection insight sentence for a simulation character. Output plain text only.",
		prompt,
		0.4,
	)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "reflection_insight", "schema_mismatch")
	}
	return text, text != ""
}

func (p *Persona) nodesForFocalPoint(nodes []*memory.ConceptNode, focal string, limit int) []*memory.ConceptNode {
	type scoredEvidence struct {
		node  *memory.ConceptNode
		score int
	}

	focalLower := strings.ToLower(strings.TrimSpace(focal))
	if focalLower == "" {
		return nil
	}

	scored := make([]scoredEvidence, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		score := node.Poignancy
		text := strings.ToLower(node.EmbeddingKey + " " + node.Description)
		if strings.Contains(text, focalLower) {
			score += 6
		}
		if strings.Contains(strings.ToLower(node.Subject), focalLower) || strings.Contains(strings.ToLower(node.Object), focalLower) {
			score += 4
		}
		for _, keyword := range node.Keywords {
			if strings.Contains(focalLower, keyword) || strings.Contains(keyword, focalLower) {
				score += 3
			}
		}
		if score <= node.Poignancy {
			continue
		}
		scored = append(scored, scoredEvidence{node: node, score: score})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			if scored[i].node.Created.Equal(scored[j].node.Created) {
				return scored[i].node.NodeID < scored[j].node.NodeID
			}
			return scored[i].node.Created.After(scored[j].node.Created)
		}
		return scored[i].score > scored[j].score
	})

	if len(scored) > limit {
		scored = scored[:limit]
	}
	out := make([]*memory.ConceptNode, 0, len(scored))
	for _, item := range scored {
		out = append(out, item.node)
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func decodeReflectArray[T any](text string, out *T) error {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "[")
	end := strings.LastIndex(text, "]")
	if start >= 0 && end >= start {
		text = text[start : end+1]
	}
	return json.Unmarshal([]byte(text), out)
}
