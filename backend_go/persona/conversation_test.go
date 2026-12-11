package persona

import (
	"strings"
	"testing"
	"time"

	"generative_agents/backend_go/model"
)

func TestGenerateConversationUsesSharedMemoryInSummary(t *testing.T) {
	initiator := New("Maria Lopez")
	initiator.Scratch.FirstName = "Maria"
	initiator.Scratch.ActDescription = "studying coursework"
	initiator.Scratch.Currently = "Maria is trying to stay on top of physics."

	target := New("Klaus Mueller")
	target.Scratch.FirstName = "Klaus"
	target.Scratch.ActDescription = "reviewing physics notes"
	target.Scratch.Currently = "Klaus is preparing for a study session."

	shared := "Maria and Klaus keep thinking about the upcoming physics study group."
	now := time.Date(2023, 2, 13, 10, 0, 0, 0, time.UTC)
	initiator.AMem.AddThought(now, nil, "Maria Lopez", "remember", "Klaus Mueller", shared, []string{"physics", "study group"}, 5, shared, initiator.AMem.EnsureEmbedding(shared), nil)
	target.AMem.AddThought(now, nil, "Klaus Mueller", "remember", "Maria Lopez", shared, []string{"physics", "study group"}, 5, shared, target.AMem.EnsureEmbedding(shared), nil)

	result := initiator.GenerateConversation(target, "Maria saw Klaus working in the library")

	if len(result.Chat) < 4 {
		t.Fatalf("expected a multi-line chat, got %#v", result.Chat)
	}
	if !strings.Contains(result.Summary, "shared memory") {
		t.Fatalf("expected summary to reflect shared memory, got %q", result.Summary)
	}
}

func TestEstimateConversationDurationBounds(t *testing.T) {
	short := estimateConversationDuration([]model.ChatMessage{
		{Speaker: "Maria", Text: "Hi."},
		{Speaker: "Klaus", Text: "Hey."},
	})
	if short != 4 {
		t.Fatalf("expected minimum duration 4, got %d", short)
	}

	longText := strings.Repeat("conversation ", 120)
	long := estimateConversationDuration([]model.ChatMessage{
		{Speaker: "Maria", Text: longText},
		{Speaker: "Klaus", Text: longText},
	})
	if long != 13 {
		t.Fatalf("expected long duration 13, got %d", long)
	}
}

func TestEstimateConversationDurationExtendsForFollowUpContext(t *testing.T) {
	chat := []model.ChatMessage{
		{Speaker: "Maria", Text: "We should compare our coursework notes later."},
		{Speaker: "Klaus", Text: "Yes, I still remember that study group plan."},
		{Speaker: "Maria", Text: "Let's pick it up after class."},
		{Speaker: "Klaus", Text: "That works for me."},
	}
	base := estimateConversationDuration(chat)
	withFollowUp := estimateConversationDuration(chat, conversationPrep{
		Relationship:      "familiar",
		FollowUpIdeas:     []string{"follow up with Klaus about physics coursework"},
		InitiatorPressure: "medium",
		TargetPressure:    "medium",
	})
	if withFollowUp <= base {
		t.Fatalf("expected follow-up context to extend duration, base=%d followUp=%d", base, withFollowUp)
	}
}

func TestReflectConversationAddsFollowUpThoughts(t *testing.T) {
	p := New("Maria Lopez")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 15, 0, 0, 0, time.UTC)
	p.RecentConversationWith = "Klaus Mueller"
	p.RecentConversation = []model.ChatMessage{
		{Speaker: "Maria Lopez", Text: "We should compare our physics notes later."},
		{Speaker: "Klaus Mueller", Text: "Yes, the coursework is getting dense."},
	}

	chatSummary := "chatting with Klaus Mueller about physics coursework"
	p.AMem.AddChat(
		p.Scratch.CurrTime,
		nil,
		"Maria Lopez",
		"chat with",
		"Klaus Mueller",
		chatSummary,
		[]string{"physics", "coursework", "klaus mueller"},
		5,
		chatSummary,
		p.AMem.EnsureEmbedding(chatSummary),
		nil,
	)

	before := len(p.AMem.SeqThought)
	p.reflectConversation()
	after := len(p.AMem.SeqThought)

	if after != before+2 {
		t.Fatalf("expected 2 new reflection thoughts, before=%d after=%d", before, after)
	}
	if !strings.Contains(strings.ToLower(p.AMem.SeqThought[0].EmbeddingKey), "physics") {
		t.Fatalf("expected latest reflection thought to reference the chat topic, got %q", p.AMem.SeqThought[0].EmbeddingKey)
	}
}

func TestCounterpartConversationSummaryUsesFollowUpContext(t *testing.T) {
	p := New("Klaus Mueller")
	p.Scratch.ActDescription = "reviewing notes"
	now := time.Date(2023, 2, 13, 15, 0, 0, 0, time.UTC)
	text := "For Klaus's planning: follow up with Maria Lopez about physics coursework when there is time."
	p.AMem.AddThought(
		now,
		nil,
		"Klaus Mueller",
		"plan after chat",
		"Maria Lopez",
		text,
		[]string{"klaus", "maria lopez", "physics coursework"},
		5,
		text,
		p.AMem.EnsureEmbedding(text),
		nil,
	)

	summary := p.CounterpartConversationSummary("Maria Lopez", "physics coursework", []model.ChatMessage{
		{Speaker: "Maria Lopez", Text: "We should follow up on the coursework later."},
		{Speaker: "Klaus Mueller", Text: "Yes, let's do that."},
	})
	if !strings.Contains(strings.ToLower(summary), "follow") {
		t.Fatalf("expected follow-up oriented summary, got %q", summary)
	}
}

func TestParseConversationModelResponseAcceptsConversationAliasAndStringDuration(t *testing.T) {
	text := `{
		"topic": "physics coursework",
		"summary": "Maria and Klaus compare notes.",
		"duration": "7",
		"conversation": [
			{"name": "Maria Lopez", "message": "I wanted to compare our notes before class."},
			{"participant": "Klaus Mueller", "utterance": "That works, I was reviewing the same material."}
		]
	}`

	result, err := parseConversationModelResponse(text, "Maria Lopez", "Klaus Mueller")
	if err != nil {
		t.Fatalf("parseConversationModelResponse: %v", err)
	}
	if result.Duration != 7 {
		t.Fatalf("expected parsed duration 7, got %d", result.Duration)
	}
	if len(result.Chat) != 2 {
		t.Fatalf("expected two chat lines, got %#v", result.Chat)
	}
	if result.Chat[0].Speaker != "Maria Lopez" || result.Chat[1].Speaker != "Klaus Mueller" {
		t.Fatalf("unexpected chat speakers: %#v", result.Chat)
	}
}

func TestParseConversationModelResponseAcceptsDialogueStrings(t *testing.T) {
	text := `{
		"subject": "physics coursework",
		"description": "Quick study check-in",
		"minutes": 6,
		"dialogue": [
			"Initiator: We should compare our lab notes later.",
			"Target: Yes, I still have questions about the assignment."
		]
	}`

	result, err := parseConversationModelResponse(text, "Maria Lopez", "Klaus Mueller")
	if err != nil {
		t.Fatalf("parseConversationModelResponse: %v", err)
	}
	if result.Topic != "physics coursework" {
		t.Fatalf("expected subject alias to populate topic, got %q", result.Topic)
	}
	if result.Summary != "Quick study check-in" {
		t.Fatalf("expected description alias to populate summary, got %q", result.Summary)
	}
	if len(result.Chat) != 2 {
		t.Fatalf("expected two chat lines, got %#v", result.Chat)
	}
	if result.Chat[0].Speaker != "Maria Lopez" || result.Chat[1].Speaker != "Klaus Mueller" {
		t.Fatalf("expected role aliases to map to personas, got %#v", result.Chat)
	}
}
