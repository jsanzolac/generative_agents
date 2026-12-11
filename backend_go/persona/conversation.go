package persona

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
)

type ConversationResult struct {
	Chat     []model.ChatMessage
	Summary  string
	Duration int
	Topic    string
}

type conversationPrep struct {
	Relationship      string
	InitiatorIdeas    []string
	TargetIdeas       []string
	SharedMemories    []string
	FollowUpIdeas     []string
	LastChatSummary   string
	InitiatorPressure string
	TargetPressure    string
	InitiatorSummary  string
	TargetSummary     string
}

func (p *Persona) GenerateConversation(target *Persona, context string) ConversationResult {
	prep := p.prepareConversation(target, context)
	if result, ok := p.generateConversationWithModel(target, context, prep); ok {
		if result.Duration <= 0 {
			result.Duration = estimateConversationDuration(result.Chat, prep)
		}
		if result.Duration > 15 {
			result.Duration = 15
		}
		if strings.TrimSpace(result.Summary) == "" {
			result.Summary = p.summarizeConversation(target, result.Topic, prep, result.Chat)
		}
		return result
	}

	topic := inferConversationTopic(
		context,
		prep.InitiatorSummary,
		prep.TargetSummary,
		p.Scratch.ActDescription,
		target.Scratch.ActDescription,
		p.Scratch.Currently,
		target.Scratch.Currently,
	)
	relationship := prep.Relationship

	chat := []model.ChatMessage{
		{Speaker: p.Name, Text: p.conversationOpener(target, topic, relationship, prep)},
		{Speaker: target.Name, Text: target.conversationResponse(p, topic, relationship, prep)},
		{Speaker: p.Name, Text: p.conversationFollowUp(target, topic, prep)},
		{Speaker: target.Name, Text: target.conversationClose(p, topic, prep)},
	}

	if strings.Contains(topic, "coursework") || strings.Contains(topic, "project") {
		chat = append(chat, model.ChatMessage{
			Speaker: p.Name,
			Text:    fmt.Sprintf("I should get back to %s soon, but let's compare notes later.", shortActivity(p.Scratch.ActDescription)),
		})
	}
	if len(prep.FollowUpIdeas) > 0 {
		chat = append(chat, model.ChatMessage{
			Speaker: target.Name,
			Text:    fmt.Sprintf("Right, and I still remember %s.", summarizeIdeaText(prep.FollowUpIdeas)),
		})
	}

	duration := estimateConversationDuration(chat, prep)
	summary := p.summarizeConversation(target, topic, prep, chat)
	return ConversationResult{
		Chat:     chat,
		Summary:  summary,
		Duration: duration,
		Topic:    topic,
	}
}

func (p *Persona) generateConversationWithModel(target *Persona, context string, prep conversationPrep) (ConversationResult, bool) {
	prompt := fmt.Sprintf(
		"Initiator: %s\nTarget: %s\nRelationship: %s\nInitiator action: %s\nTarget action: %s\nObserved context: %s\nInitiator memory summary: %s\nTarget memory summary: %s\nShared memories: %s\nFollow-up context: %s\nPrevious chat summary: %s\nInitiator urgency: %s\nTarget urgency: %s\nReturn JSON with keys topic, summary, duration, chat. chat must be an array of objects with speaker and text.",
		p.Name,
		target.Name,
		prep.Relationship,
		p.Scratch.ActDescription,
		target.Scratch.ActDescription,
		context,
		prep.InitiatorSummary,
		prep.TargetSummary,
		strings.Join(prep.SharedMemories, " | "),
		strings.Join(prep.FollowUpIdeas, " | "),
		prep.LastChatSummary,
		prep.InitiatorPressure,
		prep.TargetPressure,
	)
	text, ok := p.generateWithModel(
		"conversation_generation",
		"You generate a short believable social conversation for a simulation. Output exactly one JSON object with keys topic, summary, duration, and chat. Do not use markdown or code fences.",
		prompt,
		0.2,
	)
	if !ok {
		return ConversationResult{}, false
	}

	result, err := parseConversationModelResponse(text, p.Name, target.Name)
	if err != nil || len(result.Chat) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "conversation_generation", "invalid_json")
		}
		return ConversationResult{}, false
	}
	if result.Duration <= 0 {
		result.Duration = estimateConversationDuration(result.Chat, prep)
	}
	if result.Duration > 15 {
		result.Duration = 15
	}
	if strings.TrimSpace(result.Topic) == "" {
		result.Topic = inferConversationTopic(context, prep.InitiatorSummary, prep.TargetSummary, p.Scratch.ActDescription, target.Scratch.ActDescription)
	}
	if strings.TrimSpace(result.Summary) == "" {
		result.Summary = p.summarizeConversation(target, result.Topic, prep, result.Chat)
	}
	return result, true
}

func (p *Persona) prepareConversation(target *Persona, context string) conversationPrep {
	relationship := p.relationshipDescriptor(target)
	initNodes := p.conversationMemoryNodes(target)
	targetNodes := target.conversationMemoryNodes(p)
	shared := sharedConversationMemories(initNodes, targetNodes, 6)
	followUp := p.conversationFollowUpIdeas(target.Name)
	lastChatSummary := ""
	if last := p.AMem.GetLastChat(target.Name); last != nil {
		lastChatSummary = strings.TrimSpace(last.Description)
	}

	prep := conversationPrep{
		Relationship:      relationship,
		InitiatorIdeas:    summarizeConversationNodes(initNodes, 4),
		TargetIdeas:       summarizeConversationNodes(targetNodes, 4),
		SharedMemories:    shared,
		FollowUpIdeas:     followUp,
		LastChatSummary:   lastChatSummary,
		InitiatorPressure: p.conversationPressureHint(),
		TargetPressure:    target.conversationPressureHint(),
	}
	prep.InitiatorSummary = summarizeIdeaText(prep.InitiatorIdeas, context, p.Scratch.ActDescription)
	prep.TargetSummary = summarizeIdeaText(prep.TargetIdeas, context, target.Scratch.ActDescription)
	return prep
}

func (p *Persona) conversationFollowUpIdeas(targetName string) []string {
	targetLower := strings.ToLower(strings.TrimSpace(targetName))
	if targetLower == "" {
		return nil
	}
	out := []string{}
	seen := map[string]bool{}
	for _, node := range p.AMem.SeqThought {
		if node == nil {
			continue
		}
		predicate := strings.ToLower(strings.TrimSpace(node.Predicate))
		if predicate != "plan after chat" && predicate != "remember" && predicate != "reflect" {
			continue
		}
		text := strings.TrimSpace(node.EmbeddingKey)
		if text == "" {
			continue
		}
		textLower := strings.ToLower(text)
		if strings.Contains(strings.ToLower(node.Object), targetLower) || strings.Contains(textLower, targetLower) {
			if seen[textLower] {
				continue
			}
			seen[textLower] = true
			out = append(out, text)
			if len(out) == 4 {
				break
			}
		}
	}
	return out
}

func (p *Persona) conversationPressureHint() string {
	act := strings.ToLower(strings.TrimSpace(p.Scratch.ActDescription))
	switch {
	case act == "":
		return "low"
	case containsAny(act, "study", "coursework", "work", "review", "prepare", "class"):
		return "high"
	case containsAny(act, "breakfast", "lunch", "dinner", "meal", "coffee", "relax", "social", "chat"):
		return "medium"
	default:
		return "medium"
	}
}

func (p *Persona) relationshipDescriptor(target *Persona) string {
	if last := p.AMem.GetLastChat(target.Name); last != nil {
		return "familiar"
	}

	related := len(p.AMem.RetrieveRelevantEvents(target.Name, target.Scratch.ActEvent.Predicate, target.Scratch.ActEvent.Object))
	related += len(p.AMem.RetrieveRelevantThoughts(target.Name, target.Scratch.ActEvent.Predicate, target.Scratch.ActEvent.Object))
	if related > 0 {
		return "acquainted"
	}
	return "new"
}

func (p *Persona) conversationOpener(target *Persona, topic, relationship string, prep conversationPrep) string {
	switch relationship {
	case "familiar":
		if prep.TargetSummary != "" {
			return fmt.Sprintf("Hey %s, I was just thinking about %s. How is %s going?", target.Scratch.FirstName, prep.TargetSummary, topic)
		}
		return fmt.Sprintf("Hey %s, how is %s going?", target.Scratch.FirstName, topic)
	case "acquainted":
		if prep.SharedMemories != nil && len(prep.SharedMemories) > 0 {
			return fmt.Sprintf("Hi %s, I noticed you were busy with %s. It reminded me of %s.", target.Scratch.FirstName, shortActivity(target.Scratch.ActDescription), prep.SharedMemories[0])
		}
		return fmt.Sprintf("Hi %s, I noticed you were busy with %s.", target.Scratch.FirstName, shortActivity(target.Scratch.ActDescription))
	default:
		return fmt.Sprintf("Hi %s, do you have a minute to talk about %s?", target.Scratch.FirstName, topic)
	}
}

func (p *Persona) conversationResponse(other *Persona, topic, relationship string, prep conversationPrep) string {
	switch {
	case strings.Contains(topic, "coursework"):
		if prep.TargetSummary != "" {
			return fmt.Sprintf("A little busy, but %s is on my mind too while I'm %s. %s keeps coming up for me.", topic, shortActivity(p.Scratch.ActDescription), prep.TargetSummary)
		}
		return fmt.Sprintf("A little busy, but %s is on my mind too while I'm %s.", topic, shortActivity(p.Scratch.ActDescription))
	case strings.Contains(topic, "streaming"), strings.Contains(topic, "games"):
		return fmt.Sprintf("Honestly, I've been thinking about %s while %s.", topic, shortActivity(p.Scratch.ActDescription))
	case strings.Contains(topic, "food"), strings.Contains(topic, "cafe"):
		return fmt.Sprintf("Perfect timing. %s sounds better when someone's willing to talk over it.", topic)
	default:
		return fmt.Sprintf("Sure. I'm %s, so a quick chat about %s is fine.", shortActivity(p.Scratch.ActDescription), topic)
	}
}

func (p *Persona) conversationFollowUp(target *Persona, topic string, prep conversationPrep) string {
	switch {
	case strings.Contains(topic, "coursework"):
		if prep.InitiatorSummary != "" {
			return fmt.Sprintf("I'm trying to keep momentum on it too. %s. Maybe we can sync after %s.", prep.InitiatorSummary, shortActivity(target.Scratch.ActDescription))
		}
		return fmt.Sprintf("I'm trying to keep momentum on it too. Maybe we can sync after %s.", shortActivity(target.Scratch.ActDescription))
	case strings.Contains(topic, "streaming"), strings.Contains(topic, "games"):
		return "That makes sense. I keep thinking about what would make the next stream feel more alive."
	case strings.Contains(topic, "food"), strings.Contains(topic, "cafe"):
		return "A short break helps. The whole town seems to end up talking over food anyway."
	case strings.Contains(topic, "pub"):
		return "The pub always turns small conversations into long ones."
	default:
		return fmt.Sprintf("I mostly wanted to check in because you looked focused on %s.", shortActivity(target.Scratch.ActDescription))
	}
}

func (p *Persona) conversationClose(other *Persona, topic string, prep conversationPrep) string {
	switch {
	case strings.Contains(topic, "coursework"):
		return fmt.Sprintf("Let's do that. If we both survive today's workload, we can follow up later.")
	case strings.Contains(topic, "streaming"), strings.Contains(topic, "games"):
		return "Definitely. Let me know how it goes once you get back to it."
	case prep.Relationship == "familiar":
		return fmt.Sprintf("Sounds good. I should get back to %s, but let's catch up again soon.", shortActivity(p.Scratch.ActDescription))
	default:
		return fmt.Sprintf("Sounds good. I should get back to %s, but this was nice.", shortActivity(p.Scratch.ActDescription))
	}
}

func (p *Persona) conversationMemoryNodes(target *Persona) []*memory.ConceptNode {
	nodes := []*memory.ConceptNode{}
	nodes = append(nodes, p.AMem.RetrieveRelevantThoughts(target.Name, target.Scratch.ActEvent.Predicate, target.Scratch.ActEvent.Object)...)
	nodes = append(nodes, p.AMem.RetrieveRelevantEvents(target.Name, target.Scratch.ActEvent.Predicate, target.Scratch.ActEvent.Object)...)
	nodes = append(nodes, p.nodesMentioningPersona(target.Name)...)
	if last := p.AMem.GetLastChat(target.Name); last != nil {
		nodes = append(nodes, last)
	}
	return dedupeConversationNodes(nodes)
}

func (p *Persona) nodesMentioningPersona(name string) []*memory.ConceptNode {
	nameLower := strings.ToLower(strings.TrimSpace(name))
	if nameLower == "" {
		return nil
	}
	out := []*memory.ConceptNode{}
	for _, node := range append(append([]*memory.ConceptNode{}, p.AMem.SeqThought...), p.AMem.SeqEvent...) {
		if node == nil {
			continue
		}
		if strings.Contains(strings.ToLower(node.Subject), nameLower) ||
			strings.Contains(strings.ToLower(node.Object), nameLower) ||
			strings.Contains(strings.ToLower(node.EmbeddingKey), nameLower) {
			out = append(out, node)
		}
	}
	return out
}

func dedupeConversationNodes(nodes []*memory.ConceptNode) []*memory.ConceptNode {
	seen := map[string]bool{}
	out := make([]*memory.ConceptNode, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || seen[node.NodeID] {
			continue
		}
		seen[node.NodeID] = true
		out = append(out, node)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Created.Equal(out[j].Created) {
			return out[i].Poignancy > out[j].Poignancy
		}
		return out[i].Created.After(out[j].Created)
	})
	return out
}

func summarizeConversationNodes(nodes []*memory.ConceptNode, limit int) []string {
	out := make([]string, 0, minInt(limit, len(nodes)))
	for _, node := range nodes {
		text := strings.TrimSpace(node.EmbeddingKey)
		if text == "" {
			continue
		}
		out = append(out, text)
		if len(out) == limit {
			break
		}
	}
	return out
}

func sharedConversationMemories(a, b []*memory.ConceptNode, limit int) []string {
	shared := []string{}
	seen := map[string]bool{}
	bKeys := map[string]bool{}
	for _, node := range b {
		if node == nil {
			continue
		}
		bKeys[strings.ToLower(strings.TrimSpace(node.EmbeddingKey))] = true
	}
	for _, node := range a {
		if node == nil {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(node.EmbeddingKey))
		if key == "" || !bKeys[key] || seen[key] {
			continue
		}
		seen[key] = true
		shared = append(shared, node.EmbeddingKey)
		if len(shared) == limit {
			break
		}
	}
	return shared
}

func summarizeIdeaText(ideas []string, fallback ...string) string {
	if len(ideas) > 0 {
		return ideas[0]
	}
	for _, item := range fallback {
		item = strings.TrimSpace(item)
		if item != "" {
			return item
		}
	}
	return ""
}

func estimateConversationDuration(chat []model.ChatMessage, prep ...conversationPrep) int {
	totalWords := 0
	totalChars := 0
	for _, row := range chat {
		totalWords += len(strings.Fields(row.Text))
		totalChars += len(row.Text)
	}
	byWords := int(math.Ceil(float64(totalWords) / 22.0))
	byChars := int(math.Ceil(float64(totalChars) / 240.0))
	duration := maxInt(byWords, byChars)
	if len(chat) >= 6 {
		duration++
	}
	if len(prep) > 0 {
		ctx := prep[0]
		if len(ctx.SharedMemories) > 0 || len(ctx.FollowUpIdeas) > 0 {
			duration += 2
		}
		if ctx.Relationship == "familiar" {
			duration++
		}
		if ctx.InitiatorPressure == "high" && ctx.TargetPressure == "high" {
			duration--
		}
	}
	if duration < 4 {
		duration = 4
	}
	if duration > 15 {
		duration = 15
	}
	return duration
}

func (p *Persona) summarizeConversation(target *Persona, topic string, prep conversationPrep, chat []model.ChatMessage) string {
	if target != nil {
		if summary, ok := p.summaryWithModel(target.Name, topic, prep, chat); ok {
			return summary
		}
		return counterpartConversationSummary(target.Name, topic, prep, chat)
	}
	if summary, ok := p.summaryWithModel("someone", topic, prep, chat); ok {
		return summary
	}
	return counterpartConversationSummary("someone", topic, prep, chat)
}

func (p *Persona) CounterpartConversationSummary(otherName, topic string, chat []model.ChatMessage) string {
	prep := conversationPrep{
		Relationship:      "acquainted",
		FollowUpIdeas:     p.conversationFollowUpIdeas(otherName),
		LastChatSummary:   "",
		InitiatorPressure: p.conversationPressureHint(),
		TargetPressure:    "medium",
	}
	if last := p.AMem.GetLastChat(otherName); last != nil {
		prep.Relationship = "familiar"
		prep.LastChatSummary = strings.TrimSpace(last.Description)
	}
	if summary, ok := p.summaryWithModel(otherName, topic, prep, chat); ok {
		return summary
	}
	return counterpartConversationSummary(otherName, topic, prep, chat)
}

func (p *Persona) summaryWithModel(otherName, topic string, prep conversationPrep, chat []model.ChatMessage) (string, bool) {
	if p == nil {
		return "", false
	}
	system := "You summarize a short conversation for a simulation state field. Output one short plain-text phrase only."
	prompt := fmt.Sprintf(
		"Persona: %s\nOther participant: %s\nTopic: %s\nRelationship: %s\nShared memories: %s\nFollow-up context: %s\nChat lines:\n- %s\nWrite one concise state summary phrase in present participle style.",
		p.Name,
		otherName,
		topic,
		prep.Relationship,
		strings.Join(prep.SharedMemories, " | "),
		strings.Join(prep.FollowUpIdeas, " | "),
		strings.Join(chatLines(chat), "\n- "),
	)
	text, ok := p.generateWithModel("conversation_summary", system, prompt, 0.2)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "conversation_summary", "schema_mismatch")
	}
	return text, text != ""
}

func counterpartConversationSummary(otherName, topic string, prep conversationPrep, chat []model.ChatMessage) string {
	if len(prep.SharedMemories) > 0 {
		return fmt.Sprintf("chatting with %s about %s and a shared memory", otherName, topic)
	}
	if len(prep.FollowUpIdeas) > 0 {
		return fmt.Sprintf("following up with %s about %s", otherName, topic)
	}
	if prep.Relationship == "familiar" {
		return fmt.Sprintf("catching up with %s about %s", otherName, topic)
	}
	if prep.LastChatSummary != "" {
		return fmt.Sprintf("continuing a conversation with %s about %s", otherName, topic)
	}
	if len(chat) >= 6 {
		return fmt.Sprintf("having a longer conversation with %s about %s", otherName, topic)
	}
	return fmt.Sprintf("chatting with %s about %s", otherName, topic)
}

func chatLines(chat []model.ChatMessage) []string {
	out := make([]string, 0, len(chat))
	for _, row := range chat {
		out = append(out, row.Speaker+": "+row.Text)
	}
	return out
}

func inferConversationTopic(values ...string) string {
	joined := strings.ToLower(strings.Join(values, " "))
	switch {
	case containsAny(joined, "physics", "study", "coursework", "class", "library", "college", "homework"):
		return "physics coursework"
	case containsAny(joined, "stream", "twitch", "game", "gaming", "viewer"):
		return "streaming and games"
	case containsAny(joined, "paint", "sketch", "art", "creative"):
		return "creative work"
	case containsAny(joined, "breakfast", "lunch", "dinner", "cafe", "coffee", "meal", "food"):
		return "food at Hobbs Cafe"
	case containsAny(joined, "pub", "bar", "drink", "music"):
		return "the pub"
	case containsAny(joined, "sleep", "tired", "rest"):
		return "rest and the day ahead"
	default:
		return "their day"
	}
}

func shortActivity(activity string) string {
	activity = strings.TrimSpace(strings.ToLower(activity))
	if activity == "" {
		return "taking care of things"
	}
	return activity
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func decodeJSONObject[T any](text string, out *T) error {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end >= start {
		text = text[start : end+1]
	}
	return json.Unmarshal([]byte(text), out)
}

func parseConversationModelResponse(text, initiatorName, targetName string) (ConversationResult, error) {
	var payload map[string]any
	if err := decodeJSONObject(text, &payload); err != nil {
		return ConversationResult{}, err
	}

	chat := extractConversationChat(payload, initiatorName, targetName)
	if len(chat) == 0 {
		return ConversationResult{}, fmt.Errorf("conversation payload missing chat")
	}

	return ConversationResult{
		Topic:    firstNonEmptyString(payload, "topic", "subject"),
		Summary:  firstNonEmptyString(payload, "summary", "description"),
		Duration: firstIntValue(payload, "duration", "duration_minutes", "minutes"),
		Chat:     chat,
	}, nil
}

func extractConversationChat(payload map[string]any, initiatorName, targetName string) []model.ChatMessage {
	keys := []string{"chat", "conversation", "dialogue", "messages", "lines"}
	for _, key := range keys {
		if value, ok := payload[key]; ok {
			if chat := normalizeConversationChat(value, initiatorName, targetName); len(chat) > 0 {
				return chat
			}
		}
	}
	for _, value := range payload {
		nested, ok := value.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range keys {
			if nestedValue, ok := nested[key]; ok {
				if chat := normalizeConversationChat(nestedValue, initiatorName, targetName); len(chat) > 0 {
					return chat
				}
			}
		}
	}
	return nil
}

func normalizeConversationChat(value any, initiatorName, targetName string) []model.ChatMessage {
	switch typed := value.(type) {
	case []any:
		out := make([]model.ChatMessage, 0, len(typed))
		for idx, item := range typed {
			if row, ok := normalizeConversationRow(item, idx, initiatorName, targetName); ok {
				out = append(out, row)
			}
		}
		return out
	case string:
		lines := strings.Split(typed, "\n")
		out := make([]model.ChatMessage, 0, len(lines))
		for idx, line := range lines {
			if row, ok := normalizeConversationRow(line, idx, initiatorName, targetName); ok {
				out = append(out, row)
			}
		}
		return out
	default:
		return nil
	}
}

func normalizeConversationRow(value any, idx int, initiatorName, targetName string) (model.ChatMessage, bool) {
	switch typed := value.(type) {
	case map[string]any:
		speaker := firstNonEmptyValueString(typed, "speaker", "name", "person", "participant", "role")
		text := firstNonEmptyValueString(typed, "text", "content", "message", "utterance", "line", "dialogue")
		if text == "" {
			return model.ChatMessage{}, false
		}
		speaker = normalizeConversationSpeaker(speaker, idx, initiatorName, targetName)
		if speaker == "" {
			return model.ChatMessage{}, false
		}
		return model.ChatMessage{Speaker: speaker, Text: text}, true
	case string:
		line := strings.TrimSpace(typed)
		if line == "" {
			return model.ChatMessage{}, false
		}
		if speaker, text, ok := strings.Cut(line, ":"); ok {
			speaker = normalizeConversationSpeaker(speaker, idx, initiatorName, targetName)
			text = strings.TrimSpace(text)
			if speaker != "" && text != "" {
				return model.ChatMessage{Speaker: speaker, Text: text}, true
			}
		}
		speaker := normalizeConversationSpeaker("", idx, initiatorName, targetName)
		if speaker == "" {
			return model.ChatMessage{}, false
		}
		return model.ChatMessage{Speaker: speaker, Text: line}, true
	default:
		return model.ChatMessage{}, false
	}
}

func normalizeConversationSpeaker(raw string, idx int, initiatorName, targetName string) string {
	value := strings.TrimSpace(raw)
	switch strings.ToLower(value) {
	case "", "speaker":
		if idx%2 == 0 {
			return initiatorName
		}
		return targetName
	case "initiator", "starter", "user":
		return initiatorName
	case "target", "other", "assistant":
		return targetName
	default:
		return value
	}
}

func firstNonEmptyString(payload map[string]any, keys ...string) string {
	return firstNonEmptyValueString(payload, keys...)
}

func firstNonEmptyValueString(payload map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := payload[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func firstIntValue(payload map[string]any, keys ...string) int {
	for _, key := range keys {
		value, ok := payload[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(math.Round(typed))
		case int:
			return typed
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
				return parsed
			}
		}
	}
	return 0
}
