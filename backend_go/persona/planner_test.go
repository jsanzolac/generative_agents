package persona

import (
	"strings"
	"testing"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/modelclient"
	"generative_agents/backend_go/world"
)

func TestInferWakeHourReadsWakeTimeNotDinnerPM(t *testing.T) {
	p := New("Maria")
	p.Scratch.Lifestyle = "Maria Lopez goes to bed around 2am, awakes up around 9am, eats dinner around 6pm."

	if got := p.inferWakeHour(); got != 9 {
		t.Fatalf("expected wake hour 9, got %d", got)
	}
}

func TestGenerateDailyRequirementsProduceTimedPlan(t *testing.T) {
	p := New("Maria")
	p.Scratch.Currently = "Maria is focused on physics coursework."
	p.Scratch.DailyPlanReq = "make progress on physics coursework"
	reqs := p.generateDailyRequirements(9)

	if len(reqs) < 6 {
		t.Fatalf("expected a richer timed plan, got %#v", reqs)
	}
	if reqs[0] != "sleeping from 12:00 am to 9:00 am" {
		t.Fatalf("unexpected first daily requirement: %q", reqs[0])
	}
	foundRange := false
	for _, req := range reqs {
		if strings.Contains(req, "from") && strings.Contains(req, "to") {
			foundRange = true
			break
		}
	}
	if !foundRange {
		t.Fatalf("expected timed range requirements, got %#v", reqs)
	}
}

func TestGenerateHourlyScheduleFollowsTimedRequirements(t *testing.T) {
	p := New("Maria")
	p.Scratch.DailyReq = []string{
		"sleeping from 12:00 am to 8:00 am",
		"wake up and complete the morning routine from 8:00 am to 9:00 am",
		"have breakfast at 9:00 am",
		"studying at Oak Hill College from 9:30 am to 12:00 pm",
		"have lunch at 12:00 pm",
		"studying at Hobbs Cafe from 1:00 pm to 5:00 pm",
		"have dinner at 6:00 pm",
		"relaxing at home from 7:00 pm to 11:00 pm",
	}

	schedule := p.generateHourlySchedule(8)
	if len(schedule) == 0 {
		t.Fatalf("expected generated schedule")
	}
	total := 0
	for _, entry := range schedule {
		total += entry.Duration
	}
	if total != 1440 {
		t.Fatalf("expected schedule to total 1440, got %d", total)
	}
	if schedule[0].Task != "sleeping" || schedule[0].Duration != 480 {
		t.Fatalf("unexpected initial sleeping block: %#v", schedule[0])
	}
	foundCollege := false
	foundCafe := false
	for _, entry := range schedule {
		if entry.Task == "studying at Oak Hill College" {
			foundCollege = true
		}
		if entry.Task == "studying at Hobbs Cafe" {
			foundCafe = true
		}
	}
	if !foundCollege || !foundCafe {
		t.Fatalf("expected schedule to preserve study blocks, got %#v", schedule)
	}
}

func TestNormalizeRequirementListFallsBackToPersonaProfile(t *testing.T) {
	p := New("Maria")
	p.Scratch.Currently = "Maria is focused on physics coursework."
	p.Scratch.DailyPlanReq = "make progress on physics coursework"

	reqs := p.normalizeRequirementList(9, []string{
		"study physics",
		"grab lunch later",
	})
	if len(reqs) < 6 {
		t.Fatalf("expected fallback timed requirements, got %#v", reqs)
	}
	if reqs[0] != "sleeping from 12:00 am to 9:00 am" {
		t.Fatalf("unexpected fallback first requirement: %q", reqs[0])
	}
}

func TestNormalizeScheduleEntriesMergesAndRescales(t *testing.T) {
	entries := normalizeEntriesToDuration([]model.ScheduleEntry{
		{Task: "study", Duration: 30},
		{Task: "study", Duration: 30},
		{Task: "lunch", Duration: 20},
	}, 100, "sleeping")

	if len(entries) != 2 {
		t.Fatalf("expected merged entries, got %#v", entries)
	}
	total := 0
	for _, entry := range entries {
		total += entry.Duration
	}
	if total != 100 {
		t.Fatalf("expected normalized total 100, got %d", total)
	}
	if entries[0].Task != "study" || entries[1].Task != "lunch" {
		t.Fatalf("unexpected normalized entries: %#v", entries)
	}
}

func TestPrimaryActivitiesUseReflectionHighlights(t *testing.T) {
	p := New("Maria")
	now := time.Date(2023, 2, 14, 8, 0, 0, 0, time.UTC)
	p.AMem.AddThought(
		now,
		nil,
		"Maria",
		"reflect",
		"physics coursework",
		"Maria keeps thinking about physics coursework and the study group at Oak Hill College.",
		[]string{"physics", "coursework", "study group"},
		6,
		"Maria keeps thinking about physics coursework and the study group at Oak Hill College.",
		p.AMem.EnsureEmbedding("Maria keeps thinking about physics coursework and the study group at Oak Hill College."),
		nil,
	)

	primary, secondary := p.primaryActivities()
	if !strings.Contains(strings.ToLower(primary), "study") && !strings.Contains(strings.ToLower(primary), "college") {
		t.Fatalf("expected reflection highlight to steer primary activity toward study, got %q", primary)
	}
	if !strings.Contains(strings.ToLower(secondary), "study") && !strings.Contains(strings.ToLower(secondary), "cafe") {
		t.Fatalf("expected reflection highlight to steer secondary activity toward study, got %q", secondary)
	}
}

func TestGenerateConversationUsesContextualTopic(t *testing.T) {
	initiator := New("Maria Lopez")
	initiator.Scratch.FirstName = "Maria"
	initiator.Scratch.ActDescription = "studying coursework"
	target := New("Klaus Mueller")
	target.Scratch.FirstName = "Klaus"
	target.Scratch.ActDescription = "reviewing physics notes"

	result := initiator.GenerateConversation(target, "Klaus is studying physics in the library")

	if result.Topic != "physics coursework" {
		t.Fatalf("expected coursework topic, got %q", result.Topic)
	}
	if len(result.Chat) < 4 {
		t.Fatalf("expected a multi-line chat, got %#v", result.Chat)
	}
	if result.Duration < 4 {
		t.Fatalf("expected non-trivial duration, got %d", result.Duration)
	}
}

func TestMatchOptionAcceptsJSONWrappedSelection(t *testing.T) {
	options := []string{"Hobbs Cafe", "Oak Hill College", "Dorm for Oak Hill College"}
	raw := `{"sector":"Oak Hill College"}`

	if got := matchOption(raw, options); got != "Oak Hill College" {
		t.Fatalf("expected JSON-wrapped option match, got %q", got)
	}
}

func TestMatchOptionAcceptsCodeFenceAndLabel(t *testing.T) {
	options := []string{"Hobbs Cafe", "Oak Hill College", "Dorm for Oak Hill College"}
	raw := "```json\n{\"choice\":\"Hobbs Cafe\"}\n```"

	if got := matchOption(raw, options); got != "Hobbs Cafe" {
		t.Fatalf("expected fenced JSON option match, got %q", got)
	}
}

func TestMatchOptionAcceptsLooseTextContainingAllOptionTokens(t *testing.T) {
	options := []string{"Oak Hill College", "Hobbs Cafe"}
	raw := "I would choose the Oak Hill College sector for this activity."

	if got := matchOption(raw, options); got != "Oak Hill College" {
		t.Fatalf("expected loose text option match, got %q", got)
	}
}

func TestChooseWaitReactionBuildsWaitingActionAndPatch(t *testing.T) {
	p := New("Maria")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 9, 0, 0, 0, time.UTC)
	p.Scratch.CurrTile = &model.TileCoord{X: 10, Y: 10}
	p.Scratch.ActAddress = "the Ville:Hobbs Cafe:cafe:cafe customer seating"
	p.Scratch.ActDescription = "studying coursework"
	p.Scratch.ActDuration = 60
	p.Scratch.PlannedPath = []model.TileCoord{{X: 11, Y: 10}}
	p.Scratch.FDailySchedule = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "studying coursework", Duration: 60},
		{Task: "having lunch", Duration: 60},
	}
	p.Scratch.FDailyScheduleHourlyOrg = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 540},
		{Task: "study block", Duration: 60},
		{Task: "midday block", Duration: 60},
	}

	snapshot := &model.WorldSnapshot{
		CurrTime: p.Scratch.CurrTime,
		Agents: map[string]model.AgentPublicState{
			"Klaus": {
				CurrTile:       model.TileCoord{X: 10, Y: 11},
				ActAddress:     p.Scratch.ActAddress,
				ActDescription: "working on coursework",
				ActStartTime:   p.Scratch.CurrTime.Add(-10 * time.Minute),
				ActDuration:    30,
			},
		},
	}
	focused := RetrievedContext{
		CurrEvent: &memory.ConceptNode{
			Subject:     "Klaus",
			Description: "Klaus is working on coursework",
		},
	}

	action, patch := p.chooseWaitReaction(snapshot, focused, true)
	if action == nil || patch == nil {
		t.Fatalf("expected wait reaction action and patch")
	}
	if action.Address != "<waiting> 10 10" {
		t.Fatalf("unexpected wait address: %#v", action)
	}
	if action.Pronunciatio != "⌛" {
		t.Fatalf("unexpected wait pronunciatio: %#v", action)
	}
	if action.Duration != 20 {
		t.Fatalf("expected wait duration 20, got %d", action.Duration)
	}
	if patch.StartIndex != 1 || patch.EndIndex != 3 {
		t.Fatalf("unexpected patch window: %#v", patch)
	}
	if len(patch.NewEntries) != 2 || patch.NewEntries[0].Task != "waiting to start studying coursework" {
		t.Fatalf("unexpected patch entries: %#v", patch.NewEntries)
	}
}

func TestChooseTalkIntentUsesFollowUpReflectionContext(t *testing.T) {
	p := New("Maria")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 9, 0, 0, 0, time.UTC)
	p.Scratch.CurrTile = &model.TileCoord{X: 10, Y: 10}
	p.Scratch.ActAddress = "the Ville:Hobbs Cafe:cafe:cafe customer seating"
	p.Scratch.ActDescription = "having coffee"
	p.AMem.AddThought(
		p.Scratch.CurrTime.Add(-10*time.Minute),
		nil,
		"Maria",
		"plan after chat",
		"Klaus",
		"For Maria's planning: follow up with Klaus about physics coursework when there is time.",
		[]string{"maria", "klaus", "physics coursework", "conversation"},
		5,
		"For Maria's planning: follow up with Klaus about physics coursework when there is time.",
		p.AMem.EnsureEmbedding("For Maria's planning: follow up with Klaus about physics coursework when there is time."),
		nil,
	)

	snapshot := &model.WorldSnapshot{
		CurrTime: p.Scratch.CurrTime,
		Agents: map[string]model.AgentPublicState{
			"Klaus": {
				CurrTile:       model.TileCoord{X: 10, Y: 11},
				ActAddress:     "the Ville:Hobbs Cafe:cafe:cafe customer seating",
				ActDescription: "reviewing notes",
			},
		},
	}
	focused := RetrievedContext{
		CurrEvent: &memory.ConceptNode{
			NodeID:       "node_focus",
			Subject:      "Klaus",
			Description:  "Klaus is reviewing notes at the cafe",
			EmbeddingKey: "Klaus is reviewing notes at the cafe",
		},
	}

	intent := p.chooseTalkIntent(snapshot, focused, true)
	if intent == nil {
		t.Fatalf("expected talk intent")
	}
	if !strings.Contains(strings.ToLower(intent.Context), "follow-up") {
		t.Fatalf("expected follow-up context in talk intent, got %q", intent.Context)
	}
	if !strings.Contains(strings.ToLower(intent.Context), "physics coursework") {
		t.Fatalf("expected reflected topic in talk intent context, got %q", intent.Context)
	}
	if intent.Priority <= 0.7 {
		t.Fatalf("expected follow-up context to boost priority, got %f", intent.Priority)
	}
}

func TestReviseIdentityFallsBackToRecentMemory(t *testing.T) {
	p := New("Maria")
	p.Scratch.Currently = "Maria is settling into a new routine."
	now := time.Date(2023, 2, 14, 8, 0, 0, 0, time.UTC)
	p.AMem.AddThought(
		now,
		nil,
		"Maria",
		"reflect",
		"deadline",
		"Maria is worried about finishing physics coursework before the study group meets.",
		[]string{"physics", "coursework", "study group"},
		5,
		"Maria is worried about finishing physics coursework before the study group meets.",
		p.AMem.EnsureEmbedding("Maria is worried about finishing physics coursework before the study group meets."),
		nil,
	)

	p.reviseIdentity()

	if p.Scratch.Currently == "Maria is settling into a new routine." {
		t.Fatalf("expected currently to be revised from recent memory")
	}
	if p.Scratch.DailyPlanReq == "" {
		t.Fatalf("expected daily plan req to be seeded from recent memory")
	}
	if p.Scratch.Currently == "" {
		t.Fatalf("expected currently to stay non-empty")
	}
}

func TestAddressForTaskChoosesStudyLocationFromStructuredMemory(t *testing.T) {
	p := New("Maria")
	p.Scratch.LivingArea = "the Ville:Dorm for Oak Hill College:Maria Lopez's room"
	p.SMem.Remember("the Ville", "Dorm for Oak Hill College", "Maria Lopez's room", "desk")
	p.SMem.Remember("the Ville", "Oak Hill College", "library", "library table")
	p.SMem.Remember("the Ville", "Oak Hill College", "library", "bookshelf")

	maze := &world.Maze{
		AddressTiles: map[string][]model.TileCoord{
			"the Ville:Oak Hill College:library":                          {{X: 1, Y: 1}},
			"the Ville:Oak Hill College:library:library table":            {{X: 1, Y: 1}},
			"the Ville:Oak Hill College:library:bookshelf":                {{X: 2, Y: 1}},
			"the Ville:Dorm for Oak Hill College:Maria Lopez's room:desk": {{X: 0, Y: 0}},
		},
	}

	address, objectName := p.addressForTask(maze, "studying coursework")
	if address != "the Ville:Oak Hill College:library:library table" {
		t.Fatalf("expected study task to prefer library table, got %q", address)
	}
	if objectName != "library table" {
		t.Fatalf("expected study object to be library table, got %q", objectName)
	}
}

func TestAddressForTaskChoosesMealLocationFromStructuredMemory(t *testing.T) {
	p := New("Maria")
	p.Scratch.LivingArea = "the Ville:Dorm for Oak Hill College:Maria Lopez's room"
	p.SMem.Remember("the Ville", "Hobbs Cafe", "cafe", "cafe customer seating")
	p.SMem.Remember("the Ville", "Dorm for Oak Hill College", "kitchen", "refrigerator")

	maze := &world.Maze{
		AddressTiles: map[string][]model.TileCoord{
			"the Ville:Hobbs Cafe:cafe":                                {{X: 4, Y: 4}},
			"the Ville:Hobbs Cafe:cafe:cafe customer seating":          {{X: 4, Y: 4}},
			"the Ville:Dorm for Oak Hill College:kitchen:refrigerator": {{X: 0, Y: 1}},
		},
	}

	address, objectName := p.addressForTask(maze, "having lunch")
	if address != "the Ville:Hobbs Cafe:cafe:cafe customer seating" {
		t.Fatalf("expected meal task to prefer cafe seating, got %q", address)
	}
	if objectName != "cafe customer seating" {
		t.Fatalf("expected meal object to be cafe customer seating, got %q", objectName)
	}
}

func TestLongTermPlanningWithLocalProviderRecordsModelFallbacks(t *testing.T) {
	p := New("Maria")
	p.Scratch.CurrTime = time.Date(2023, 2, 13, 8, 0, 0, 0, time.UTC)
	p.Scratch.Currently = "Maria is focused on physics coursework."
	p.Scratch.DailyPlanReq = "make progress on physics coursework"
	p.Scratch.Lifestyle = "Maria Lopez goes to bed around 11pm, awakes up around 8am."

	models, err := modelclient.New(modelclient.Config{Provider: "local"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	p.Models = models

	p.longTermPlanning("")

	summary := p.Models.Summary()
	if summary.GenerateUnsupported < 2 {
		t.Fatalf("expected planner generation attempts to hit unsupported local provider, got %#v", summary)
	}
	if summary.EmbeddingDeterministicResponses == 0 {
		t.Fatalf("expected deterministic embeddings from local provider, got %#v", summary)
	}
	foundDailyReq := false
	foundHourlySchedule := false
	for _, fallback := range summary.Fallbacks {
		if fallback.Component == "daily_requirements" && fallback.Reason == "provider_unavailable" {
			foundDailyReq = true
		}
		if fallback.Component == "hourly_schedule" && fallback.Reason == "provider_unavailable" {
			foundHourlySchedule = true
		}
	}
	if !foundDailyReq || !foundHourlySchedule {
		t.Fatalf("expected planner fallback records for daily requirements and hourly schedule, got %#v", summary.Fallbacks)
	}
}
