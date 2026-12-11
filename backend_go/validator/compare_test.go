package validator

import (
	"os"
	"path/filepath"
	"testing"

	simio "generative_agents/backend_go/io"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/persona"
)

func TestSummarizeComparisonReportAggregatesFieldsAndPersonas(t *testing.T) {
	report := &ComparisonReport{
		Mismatches: []MovementMismatch{
			{Persona: "Maria", Field: "movement"},
			{Persona: "Maria", Field: "description"},
			{Persona: "Klaus", Field: "movement"},
		},
		StateMismatches: []PersonaStateMismatch{
			{Persona: "Maria", Field: "currently"},
			{Persona: "Klaus", Field: "daily_schedule_signature"},
			{Persona: "Klaus", Field: "daily_schedule_signature"},
		},
	}

	summary := summarizeComparisonReport(report)
	if summary.MovementMismatchCount != 3 || summary.StateMismatchCount != 3 {
		t.Fatalf("unexpected mismatch counts: %#v", summary)
	}
	if summary.MovementByField["movement"] != 2 {
		t.Fatalf("expected movement field count 2, got %#v", summary.MovementByField)
	}
	if summary.StateByField["daily_schedule_signature"] != 2 {
		t.Fatalf("expected state field count 2, got %#v", summary.StateByField)
	}
	if len(summary.PersonaTotals) != 2 || summary.PersonaTotals[0].Persona != "Klaus" || summary.PersonaTotals[0].Count != 3 {
		t.Fatalf("unexpected persona totals: %#v", summary.PersonaTotals)
	}
}

func TestScheduleSignatureIncludesLeadingScheduleShape(t *testing.T) {
	p := persona.New("Maria")
	p.Scratch.FDailySchedule = []model.ScheduleEntry{
		{Task: "sleeping", Duration: 480},
		{Task: "studying at Oak Hill College", Duration: 180},
		{Task: "have lunch", Duration: 60},
	}

	got := p.StateSummary().DailyScheduleSignature
	want := "sleeping(480) | studying at Oak Hill College(180) | have lunch(60)"
	if got != want {
		t.Fatalf("unexpected signature:\nwant: %s\ngot:  %s", want, got)
	}
}

func TestStateHeadsAlignedRequiresSameStepAndTime(t *testing.T) {
	pyMeta := simio.SimulationMeta{Step: 10, CurrTime: "February 13, 2023, 07:25:40"}
	goMeta := simio.SimulationMeta{Step: 10, CurrTime: "February 13, 2023, 07:25:40"}
	if !stateHeadsAligned(pyMeta, goMeta) {
		t.Fatalf("expected aligned heads")
	}

	goMeta.Step = 11
	if stateHeadsAligned(pyMeta, goMeta) {
		t.Fatalf("expected different steps to be unaligned")
	}

	goMeta.Step = 10
	goMeta.CurrTime = "February 13, 2023, 07:26:30"
	if stateHeadsAligned(pyMeta, goMeta) {
		t.Fatalf("expected different times to be unaligned")
	}
}

func TestStateStepForComparisonUsesLowerHeadStep(t *testing.T) {
	pyMeta := simio.SimulationMeta{Step: 2674}
	goMeta := simio.SimulationMeta{Step: 2679}
	if got := stateStepForComparison(pyMeta, goMeta); got != 2674 {
		t.Fatalf("expected lower head step 2674, got %d", got)
	}
}

func TestStateStepsForComparisonUsesCommonSnapshotsAndHeads(t *testing.T) {
	root := t.TempDir()
	pyStateDir := filepath.Join(root, "python-sim", "state")
	goStateDir := filepath.Join(root, "go-sim", "state")
	if err := os.MkdirAll(pyStateDir, 0o755); err != nil {
		t.Fatalf("mkdir python state: %v", err)
	}
	if err := os.MkdirAll(goStateDir, 0o755); err != nil {
		t.Fatalf("mkdir go state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pyStateDir, "3.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write python state 3: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pyStateDir, "4.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write python state 4: %v", err)
	}
	if err := os.WriteFile(filepath.Join(goStateDir, "4.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write go state 4: %v", err)
	}

	pyMeta := simio.SimulationMeta{Step: 5}
	goMeta := simio.SimulationMeta{Step: 6}
	got, err := stateStepsForComparison(root, "python-sim", "go-sim", pyMeta, goMeta)
	if err != nil {
		t.Fatalf("stateStepsForComparison: %v", err)
	}
	want := []int{4}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("unexpected state steps: want %v got %v", want, got)
	}
}
