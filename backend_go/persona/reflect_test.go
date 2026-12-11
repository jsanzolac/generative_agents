package persona

import (
	"strings"
	"testing"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
)

func TestNodesForFocalPointUsesKeywordsAndObjectMatches(t *testing.T) {
	p := New("Maria Lopez")
	now := time.Date(2023, 2, 13, 14, 0, 0, 0, time.UTC)

	relevant := p.AMem.AddThought(
		now,
		nil,
		"Maria Lopez",
		"remember",
		"physics coursework",
		"Maria is worried about finishing the physics coursework before class.",
		[]string{"physics", "coursework", "class"},
		5,
		"deadline pressure before class",
		p.AMem.EnsureEmbedding("deadline pressure before class"),
		nil,
	)
	irrelevant := p.AMem.AddThought(
		now.Add(5*time.Minute),
		nil,
		"Maria Lopez",
		"remember",
		"breakfast",
		"Maria is thinking about breakfast.",
		[]string{"breakfast"},
		8,
		"breakfast memory",
		p.AMem.EnsureEmbedding("breakfast memory"),
		nil,
	)

	result := p.nodesForFocalPoint([]*memory.ConceptNode{irrelevant, relevant}, "physics coursework", 2)
	if len(result) == 0 {
		t.Fatalf("expected focal evidence")
	}
	if result[0].NodeID != relevant.NodeID {
		t.Fatalf("expected relevant node first, got %s", result[0].NodeID)
	}
}

func TestReflectAppliesConversationCarryoverToScratch(t *testing.T) {
	p := New("Maria Lopez")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 15, 0, 0, 0, time.UTC)
	p.Scratch.Currently = "Maria Lopez is trying to keep the afternoon moving."
	p.Scratch.DailyPlanReq = "finish the day cleanly"
	p.RecentConversationWith = "Klaus Mueller"
	p.RecentConversation = []model.ChatMessage{
		{Speaker: "Maria Lopez", Text: "We should follow up on the physics coursework later."},
		{Speaker: "Klaus Mueller", Text: "Yes, let's compare notes after class."},
	}
	p.RecentConversationEnd = p.Scratch.CurrTime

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

	if err := p.Reflect(); err != nil {
		t.Fatalf("reflect: %v", err)
	}
	if !strings.Contains(strings.ToLower(p.Scratch.Currently), "follow up") {
		t.Fatalf("expected currently to include reflection carryover, got %q", p.Scratch.Currently)
	}
	if !strings.Contains(strings.ToLower(p.Scratch.DailyPlanReq), "follow up with klaus mueller") {
		t.Fatalf("expected daily plan req to include follow-up cue, got %q", p.Scratch.DailyPlanReq)
	}
}

func TestReflectImportantMemoriesUpdatesPlanningContext(t *testing.T) {
	p := New("Maria Lopez")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 18, 0, 0, 0, time.UTC)
	p.Scratch.Currently = "Maria Lopez is winding down."
	p.Scratch.ImportanceTriggerCurr = 0

	text := "Maria Lopez notices recurring pressure around physics coursework and tomorrow's class."
	p.AMem.AddThought(
		p.Scratch.CurrTime.Add(-time.Hour),
		nil,
		"Maria Lopez",
		"remember",
		"physics coursework",
		text,
		[]string{"physics", "coursework", "class"},
		6,
		text,
		p.AMem.EnsureEmbedding(text),
		nil,
	)

	if err := p.Reflect(); err != nil {
		t.Fatalf("reflect: %v", err)
	}
	if !strings.Contains(strings.ToLower(p.Scratch.Currently), "current focus") {
		t.Fatalf("expected reflection carryover to update currently, got %q", p.Scratch.Currently)
	}
	if !strings.Contains(strings.ToLower(p.Scratch.DailyPlanReq), "pay attention to") {
		t.Fatalf("expected daily plan req to incorporate reflected focal point, got %q", p.Scratch.DailyPlanReq)
	}
}

func TestApplyReflectionCarryoverSkipsRoutineDinnerCue(t *testing.T) {
	p := New("Jennifer Moore")
	p.Scratch.Currently = "Jennifer Moore lives with her husband of 40 years, Sam Moore, and is preparing for an exhibition of her work. She is also mentoring younger artists to help them find their own creative voice."

	text := "needs to remember to have dinner at 5:30 pm"
	p.AMem.AddThought(
		time.Date(2023, 2, 13, 17, 0, 0, 0, time.UTC),
		nil,
		"Jennifer Moore",
		"remember",
		"dinner",
		text,
		[]string{"dinner"},
		6,
		text,
		p.AMem.EnsureEmbedding(text),
		nil,
	)

	p.applyReflectionCarryover()

	if strings.Contains(strings.ToLower(p.Scratch.Currently), "current focus") {
		t.Fatalf("expected routine cue not to change currently, got %q", p.Scratch.Currently)
	}
	if strings.TrimSpace(p.Scratch.DailyPlanReq) != "" {
		t.Fatalf("expected routine cue not to change daily plan req, got %q", p.Scratch.DailyPlanReq)
	}
}

func TestApplyReflectionCarryoverSkipsAbstractCue(t *testing.T) {
	p := New("Sam Moore")
	p.Scratch.Currently = "Sam Moore lives with his wife of 40 years, Jennifer Moore, and spends his free time tending the park and is an avid reader."
	p.Scratch.DailyPlanReq = "Sam Moore likes to talk a walk around Johnson Park, and sit at Hobbs cafe reading."

	text := "Sam Moore should remember to embrace new perspectives and be open to trying new things in order to incorporate more creativity into her daily life and potential mayoral campaign."
	p.AMem.AddThought(
		time.Date(2023, 2, 13, 17, 30, 0, 0, time.UTC),
		nil,
		"Sam Moore",
		"reflect",
		"campaign creativity",
		text,
		[]string{"campaign", "creativity"},
		6,
		text,
		p.AMem.EnsureEmbedding(text),
		nil,
	)

	p.applyReflectionCarryover()

	if strings.Contains(strings.ToLower(p.Scratch.Currently), "new perspectives") {
		t.Fatalf("expected abstract cue not to change currently, got %q", p.Scratch.Currently)
	}
	if strings.Contains(strings.ToLower(p.Scratch.DailyPlanReq), "new perspectives") {
		t.Fatalf("expected abstract cue not to change daily plan req, got %q", p.Scratch.DailyPlanReq)
	}
}
