package orchestrator

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"generative_agents/backend_go/model"
	"generative_agents/backend_go/persona"
)

func TestResolveConversationsSelectsHighestPriorityPerTarget(t *testing.T) {
	snapshot := &model.WorldSnapshot{
		Agents: map[string]model.AgentPublicState{
			"Klaus": {ChattingWith: ""},
			"Maria": {ChattingWith: ""},
			"Tom":   {ChattingWith: ""},
		},
	}

	tentatives := []model.TentativeAction{
		{
			PersonaName: "Maria",
			TalkIntent: &model.TalkIntent{
				TargetName: "Klaus",
				Priority:   0.9,
			},
		},
		{
			PersonaName: "Tom",
			TalkIntent: &model.TalkIntent{
				TargetName: "Klaus",
				Priority:   0.4,
			},
		},
	}

	got := New(nil).ResolveConversations(snapshot, tentatives)
	want := []model.ConversationPair{{Initiator: "Maria", Target: "Klaus"}}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected pairs: %#v", got)
	}
}

func TestResolveConversationsSkipsTargetAlreadyChatting(t *testing.T) {
	snapshot := &model.WorldSnapshot{
		Agents: map[string]model.AgentPublicState{
			"Klaus": {ChattingWith: "Existing"},
		},
	}

	tentatives := []model.TentativeAction{
		{
			PersonaName: "Maria",
			TalkIntent: &model.TalkIntent{
				TargetName: "Klaus",
				Priority:   0.9,
			},
		},
	}

	got := New(nil).ResolveConversations(snapshot, tentatives)
	if len(got) != 0 {
		t.Fatalf("expected no pairs, got %#v", got)
	}
}

func TestChooseFinalActionsUsesOverrides(t *testing.T) {
	tentatives := []model.TentativeAction{
		{
			PersonaName: "Maria",
			Action: model.ActionFields{
				Description: "working",
			},
		},
		{
			PersonaName: "Klaus",
			Action: model.ActionFields{
				Description: "reading",
			},
		},
	}

	overrides := map[string]model.FinalAction{
		"Klaus": {
			PersonaName: "Klaus",
			Action: model.ActionFields{
				Description: "chatting",
			},
		},
	}

	finals := New(nil).ChooseFinalActions(tentatives, overrides)
	if finals[0].Action.Description != "working" {
		t.Fatalf("unexpected final for Maria: %#v", finals[0])
	}
	if finals[1].Action.Description != "chatting" {
		t.Fatalf("expected override for Klaus, got %#v", finals[1])
	}
}

func TestBuildChatOverridesCreatesBilateralOverrides(t *testing.T) {
	personas := map[string]*persona.Persona{
		"Maria": persona.New("Maria"),
		"Klaus": persona.New("Klaus"),
	}
	personas["Maria"].Scratch.ActDuration = 12
	personas["Klaus"].Scratch.ActDuration = 7
	personas["Maria"].Scratch.FDailySchedule = []model.ScheduleEntry{{Task: "working", Duration: 12}}
	personas["Klaus"].Scratch.FDailySchedule = []model.ScheduleEntry{{Task: "reading", Duration: 7}}
	personas["Maria"].Scratch.ActDescription = "working"
	personas["Klaus"].Scratch.ActDescription = "reading"

	snapshot := &model.WorldSnapshot{
		CurrTime: time.Date(2023, 2, 13, 9, 15, 0, 0, time.UTC),
	}

	overrides := New(personas).BuildChatOverrides(snapshot, []model.ConversationPair{
		{Initiator: "Maria", Target: "Klaus"},
	})

	if len(overrides) != 2 {
		t.Fatalf("expected 2 overrides, got %#v", overrides)
	}
	if overrides["Maria"].Action.ChattingWith != "Klaus" {
		t.Fatalf("unexpected Maria override: %#v", overrides["Maria"])
	}
	if overrides["Klaus"].Action.ChattingWith != "Maria" {
		t.Fatalf("unexpected Klaus override: %#v", overrides["Klaus"])
	}
	if overrides["Maria"].SchedulePatch == nil || !strings.Contains(overrides["Maria"].SchedulePatch.NewEntries[0].Task, "chatting with Klaus") {
		t.Fatalf("unexpected Maria schedule patch: %#v", overrides["Maria"].SchedulePatch)
	}
	if overrides["Klaus"].SchedulePatch == nil || !strings.Contains(overrides["Klaus"].SchedulePatch.NewEntries[0].Task, "chatting with Maria") {
		t.Fatalf("unexpected Klaus schedule patch: %#v", overrides["Klaus"].SchedulePatch)
	}
}

func TestCommitAndCleanup(t *testing.T) {
	personas := map[string]*persona.Persona{
		"Maria": persona.New("Maria"),
		"Klaus": persona.New("Klaus"),
	}
	personas["Maria"].Scratch.CurrTime = time.Date(2023, 2, 13, 7, 25, 30, 0, time.UTC)
	personas["Klaus"].Scratch.CurrTime = personas["Maria"].Scratch.CurrTime

	o := New(personas)
	err := o.CommitFinalActions([]model.FinalAction{
		BuildChatFinalAction(
			"Maria",
			"Klaus",
			"chatting about research",
			[]model.ChatMessage{{Speaker: "Maria", Text: "Hi"}},
			10,
			nil,
			personas["Maria"].Scratch.CurrTime,
		),
		{
			PersonaName: "Klaus",
			Action: model.ActionFields{
				Description:  "working",
				Event:        model.EventTriple{Subject: "Klaus", Predicate: "work on", Object: "paper"},
				ChattingWith: "Maria",
				Chat:         []model.ChatMessage{{Speaker: "Maria", Text: "Hi"}},
				ChatEndTime:  time.Now(),
			},
		},
	})
	if err != nil {
		t.Fatalf("commit final actions: %v", err)
	}

	o.CleanupNonChatAgents()

	if personas["Maria"].Scratch.ChattingWith != "Klaus" {
		t.Fatalf("expected Maria to remain chatting")
	}
	if personas["Klaus"].Scratch.ChattingWith != "" {
		t.Fatalf("expected Klaus chat state to be cleared")
	}
}
