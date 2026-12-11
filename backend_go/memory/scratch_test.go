package memory

import (
	"reflect"
	"testing"
	"time"

	"generative_agents/backend_go/model"
)

func TestApplyFinalActionCommitsFieldsAndSchedulePatch(t *testing.T) {
	scratch := NewScratch("Maria")
	scratch.CurrTime = time.Date(2023, 2, 13, 7, 25, 30, 0, time.UTC)
	scratch.FDailySchedule = []model.ScheduleEntry{
		{Task: "breakfast", Duration: 60},
		{Task: "work", Duration: 120},
		{Task: "rest", Duration: 60},
	}

	final := model.FinalAction{
		PersonaName: "Maria",
		Action: model.ActionFields{
			Address:         "<persona> Klaus Mueller",
			Duration:        15,
			Description:     "chatting about research",
			Pronunciatio:    "💬",
			Event:           model.EventTriple{Subject: "Maria", Predicate: "chat with", Object: "Klaus Mueller"},
			ObjDescription:  "",
			ObjPronunciatio: "",
			ObjEvent:        model.EventTriple{},
			ChattingWith:    "Klaus Mueller",
			Chat: []model.ChatMessage{
				{Speaker: "Maria", Text: "Hi Klaus"},
				{Speaker: "Klaus Mueller", Text: "Hi Maria"},
			},
			ChatEndTime: time.Date(2023, 2, 13, 7, 41, 0, 0, time.UTC),
		},
		SchedulePatch: &model.SchedulePatch{
			StartIndex: 1,
			EndIndex:   2,
			NewEntries: []model.ScheduleEntry{
				{Task: "chat", Duration: 15},
			},
		},
		ChatBufferUpdates: map[string]int{
			"Klaus Mueller": 800,
		},
	}

	scratch.ApplyFinalAction(final)

	if scratch.ActAddress != "<persona> Klaus Mueller" {
		t.Fatalf("unexpected act address: %q", scratch.ActAddress)
	}
	if scratch.ChattingWith != "Klaus Mueller" {
		t.Fatalf("unexpected chatting_with: %q", scratch.ChattingWith)
	}
	if scratch.ChattingWithBuffer["Klaus Mueller"] != 800 {
		t.Fatalf("expected chat buffer update to be applied")
	}
	if !scratch.ActStartTime.Equal(scratch.CurrTime) {
		t.Fatalf("expected act start time to match current time")
	}

	expectedSchedule := []model.ScheduleEntry{
		{Task: "breakfast", Duration: 60},
		{Task: "chat", Duration: 15},
		{Task: "rest", Duration: 60},
	}
	if !reflect.DeepEqual(scratch.FDailySchedule, expectedSchedule) {
		t.Fatalf("unexpected schedule patch result: %#v", scratch.FDailySchedule)
	}
}

func TestClearChatStateIfNotChatting(t *testing.T) {
	scratch := NewScratch("Maria")
	scratch.ActEvent = model.EventTriple{Subject: "Maria", Predicate: "working", Object: "desk"}
	scratch.ChattingWith = "Klaus Mueller"
	scratch.Chat = []model.ChatMessage{{Speaker: "Maria", Text: "hello"}}
	scratch.ChattingEndTime = time.Now()

	scratch.ClearChatStateIfNotChatting()

	if scratch.ChattingWith != "" {
		t.Fatalf("expected chatting_with to be cleared")
	}
	if scratch.Chat != nil {
		t.Fatalf("expected chat transcript to be cleared")
	}
	if !scratch.ChattingEndTime.IsZero() {
		t.Fatalf("expected chatting end time to be cleared")
	}
}

func TestScratchSaveLoadCompatibility(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/scratch.json"
	currTile := model.TileCoord{X: 119, Y: 49}

	scratch := NewScratch("Klaus Mueller")
	scratch.CurrTime = time.Date(2023, 2, 13, 7, 14, 0, 0, time.UTC)
	scratch.CurrTile = &currTile
	scratch.DailyPlanReq = "go to the library"
	scratch.FirstName = "Klaus"
	scratch.LastName = "Mueller"
	scratch.Age = 20
	scratch.Innate = "kind"
	scratch.Learned = "student"
	scratch.Currently = "writing"
	scratch.Lifestyle = "sleeps at 11"
	scratch.LivingArea = "the Ville:Dorm for Oak Hill College:Klaus Mueller's room"
	scratch.FDailySchedule = []model.ScheduleEntry{{Task: "sleeping", Duration: 420}, {Task: "working", Duration: 60}}
	scratch.FDailyScheduleHourlyOrg = []model.ScheduleEntry{{Task: "sleeping", Duration: 420}}
	scratch.ActAddress = "the Ville:Dorm for Oak Hill College:common room:common room table"
	scratch.ActStartTime = time.Date(2023, 2, 13, 7, 13, 0, 0, time.UTC)
	scratch.ActDuration = 5
	scratch.ActDescription = "working"
	scratch.ActPronunciatio = "📚"
	scratch.ActEvent = model.EventTriple{Subject: "Klaus Mueller", Predicate: "converse", Object: "research topics"}
	scratch.ActObjDescription = "table use"
	scratch.ActObjPronunciatio = "🧠"
	scratch.ActObjEvent = model.EventTriple{Subject: "common room table", Predicate: "use", Object: "Klaus Mueller"}
	scratch.ChattingWithBuffer["Ayesha Khan"] = 793
	scratch.ActPathSet = true

	if err := scratch.Save(path); err != nil {
		t.Fatalf("save scratch: %v", err)
	}

	loaded, err := LoadScratch(path)
	if err != nil {
		t.Fatalf("load scratch: %v", err)
	}

	if loaded.CurrTile == nil || *loaded.CurrTile != currTile {
		t.Fatalf("unexpected curr tile after roundtrip: %#v", loaded.CurrTile)
	}
	if len(loaded.FDailySchedule) != 2 || loaded.FDailySchedule[0].Task != "sleeping" {
		t.Fatalf("unexpected schedule roundtrip: %#v", loaded.FDailySchedule)
	}
	if loaded.ChattingWithBuffer["Ayesha Khan"] != 793 {
		t.Fatalf("unexpected chat buffer roundtrip")
	}
	if loaded.ActEvent.Predicate != "converse" {
		t.Fatalf("unexpected act event roundtrip: %#v", loaded.ActEvent)
	}
}

func TestScheduleIndexesAndActionFinished(t *testing.T) {
	scratch := NewScratch("Maria")
	scratch.CurrTime = time.Date(2023, 2, 13, 9, 36, 0, 0, time.UTC)
	scratch.FDailySchedule = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "breakfast", Duration: 30},
		{Task: "study", Duration: 120},
	}
	scratch.FDailyScheduleHourlyOrg = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "breakfast", Duration: 60},
	}

	if got := scratch.DailyScheduleIndex(0); got != 2 {
		t.Fatalf("unexpected daily schedule index: got %d", got)
	}
	if got := scratch.HourlyScheduleIndex(0); got != 1 {
		t.Fatalf("unexpected hourly schedule index: got %d", got)
	}

	scratch.ActAddress = "the Ville:park"
	scratch.ActStartTime = time.Date(2023, 2, 13, 9, 0, 30, 0, time.UTC)
	scratch.ActDuration = 35
	if !scratch.ActionFinished() {
		t.Fatalf("expected action to be finished")
	}

	scratch.ChattingWith = "Klaus"
	scratch.ChattingEndTime = scratch.CurrTime
	if !scratch.ActionFinished() {
		t.Fatalf("expected chat action to be finished")
	}
}

func TestApplyFinalActionPreservesOngoingActionStartTime(t *testing.T) {
	scratch := NewScratch("Maria")
	scratch.CurrTime = time.Date(2023, 2, 13, 0, 0, 10, 0, time.UTC)
	scratch.ActAddress = "the Ville:Dorm for Oak Hill College:Maria Lopez's room:bed"
	scratch.ActDescription = "sleeping"
	scratch.ActDuration = 540
	scratch.ActEvent = model.EventTriple{Subject: "Maria", Predicate: "is", Object: "sleeping"}
	scratch.ActObjEvent = model.EventTriple{Subject: "bed", Predicate: "use", Object: "Maria"}
	originalStart := time.Date(2023, 2, 13, 0, 0, 0, 0, time.UTC)
	scratch.ActStartTime = originalStart
	scratch.ActPathSet = true
	scratch.PlannedPath = []model.TileCoord{{X: 1, Y: 1}}

	scratch.ApplyFinalAction(model.FinalAction{
		PersonaName: "Maria",
		Action: model.ActionFields{
			Address:         scratch.ActAddress,
			Duration:        scratch.ActDuration,
			Description:     scratch.ActDescription,
			Event:           scratch.ActEvent,
			ObjEvent:        scratch.ActObjEvent,
			ObjDescription:  "resting on the bed",
			ObjPronunciatio: "💤",
		},
	})

	if !scratch.ActStartTime.Equal(originalStart) {
		t.Fatalf("expected start time to be preserved, got %v", scratch.ActStartTime)
	}
	if !scratch.ActPathSet {
		t.Fatalf("expected existing path state to be preserved")
	}
	if len(scratch.PlannedPath) != 1 || scratch.PlannedPath[0] != (model.TileCoord{X: 1, Y: 1}) {
		t.Fatalf("expected planned path to be preserved, got %#v", scratch.PlannedPath)
	}
}

func TestBuildInsertedActionPatchPreservesReactionWindow(t *testing.T) {
	scratch := NewScratch("Maria")
	scratch.CurrTime = time.Date(2023, 2, 13, 9, 30, 0, 0, time.UTC)
	scratch.FDailySchedule = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "studying coursework", Duration: 60},
		{Task: "having lunch", Duration: 60},
		{Task: "afternoon study", Duration: 120},
	}
	scratch.FDailyScheduleHourlyOrg = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "study block", Duration: 60},
		{Task: "midday block", Duration: 60},
	}

	patch := scratch.BuildInsertedActionPatch("chatting with Klaus", 15, "studying coursework", 60)
	if patch == nil {
		t.Fatalf("expected a schedule patch")
	}
	if patch.StartIndex != 1 || patch.EndIndex != 3 {
		t.Fatalf("unexpected patch window: %#v", patch)
	}

	expected := []model.ScheduleEntry{
		{Task: "chatting with Klaus", Duration: 15},
		{Task: "studying coursework", Duration: 105},
	}
	if !reflect.DeepEqual(patch.NewEntries, expected) {
		t.Fatalf("unexpected patch entries: %#v", patch.NewEntries)
	}
}
