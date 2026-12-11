package validator

import (
	"slices"
	"testing"

	"generative_agents/backend_go/model"
)

func TestValidationPlanOverallStatusFailsIfAnyScenarioFails(t *testing.T) {
	reports := []ValidationReport{
		{OverallStatus: "pass"},
		{OverallStatus: "fail"},
	}
	if got := validationPlanOverallStatus(reports); got != "fail" {
		t.Fatalf("expected fail overall status, got %q", got)
	}
}

func TestValidationPlanOverallStatusPassesWhenAllScenariosPass(t *testing.T) {
	reports := []ValidationReport{
		{OverallStatus: "pass"},
		{OverallStatus: "pass"},
	}
	if got := validationPlanOverallStatus(reports); got != "pass" {
		t.Fatalf("expected pass overall status, got %q", got)
	}
}

func TestSanitizeScenarioName(t *testing.T) {
	got := sanitizeScenarioName("  Oak Hill Morning_Stress  ")
	want := "oak-hill-morning-stress"
	if got != want {
		t.Fatalf("unexpected sanitized scenario name: want %q got %q", want, got)
	}
}

func TestSummarizeValidationPlanCountsPassedAndFailedScenarios(t *testing.T) {
	reports := []ValidationReport{
		{
			SimCode:       "scenario-a",
			RunMode:       model.RunModeResearch,
			OverallStatus: "pass",
			ContinuousModelUsage: model.ModelUsageSummary{
				Degraded: true,
			},
			RestartCompare: &ComparisonReport{
				StateStepsCompared: []int{1, 2},
			},
			ReferenceCompare: &ComparisonReport{
				StateStepsCompared: []int{1},
			},
		},
		{
			SimCode:       "scenario-b",
			OverallStatus: "fail",
			RestartCompare: &ComparisonReport{
				Mismatches:      []MovementMismatch{{Persona: "Maria", Field: "movement"}},
				StateMismatches: []PersonaStateMismatch{{Step: 1, Persona: "Maria", Field: "currently"}},
			},
		},
	}
	summary := summarizeValidationPlan(reports)
	if summary.PassedScenarios != 1 || summary.FailedScenarios != 1 {
		t.Fatalf("unexpected summary counts: %#v", summary)
	}
	if summary.DegradedScenarios != 1 || len(summary.DegradedNames) != 1 || summary.DegradedNames[0] != "scenario-a" {
		t.Fatalf("unexpected degraded scenario counts: %#v", summary)
	}
	if summary.ResearchScenarios != 1 {
		t.Fatalf("unexpected research scenario counts: %#v", summary)
	}
	if len(summary.FailedNames) != 1 || summary.FailedNames[0] != "scenario-b" {
		t.Fatalf("unexpected failed names: %#v", summary.FailedNames)
	}
	if summary.TotalMovementMismatches != 1 || summary.TotalStateMismatches != 1 {
		t.Fatalf("unexpected mismatch totals: %#v", summary)
	}
	if summary.RestartComparedScenarios != 2 || summary.ReferenceComparedScenarios != 1 {
		t.Fatalf("unexpected comparison counts: %#v", summary)
	}
	if summary.TotalStateStepsCompared != 3 {
		t.Fatalf("unexpected state step total: %#v", summary)
	}
	if summary.ReadyForCutover {
		t.Fatalf("expected summary not to be cutover-ready")
	}
}

func TestSummarizeValidationPlanMarksCutoverReadyWhenCriteriaAreMet(t *testing.T) {
	summary := summarizeValidationPlan([]ValidationReport{
		{
			SimCode:       "scenario-a",
			RunMode:       model.RunModeResearch,
			OverallStatus: "pass",
			RestartCompare: &ComparisonReport{
				StateStepsCompared: []int{1, 2},
			},
			ReferenceCompare: &ComparisonReport{
				StateStepsCompared: []int{1},
			},
		},
	})
	if !summary.ReadyForCutover {
		t.Fatalf("expected cutover-ready summary, got %#v", summary)
	}
	if len(summary.UnmetCriteria) != 0 {
		t.Fatalf("expected no unmet criteria, got %#v", summary.UnmetCriteria)
	}
}

func TestCutoverCriteriaRequireResearchModeAndNoDegradedRuns(t *testing.T) {
	unmet := cutoverCriteria(ValidationPlanSummary{
		DegradedScenarios:          1,
		RestartComparedScenarios:   1,
		ReferenceComparedScenarios: 1,
		TotalStateStepsCompared:    1,
	})
	if !slices.Contains(unmet, "one or more validation scenarios used degraded model behavior") {
		t.Fatalf("expected degraded unmet criterion, got %#v", unmet)
	}
	if !slices.Contains(unmet, "no research-mode validation scenario was included") {
		t.Fatalf("expected research unmet criterion, got %#v", unmet)
	}
}

func TestListValidationPlansIncludesBuiltIns(t *testing.T) {
	plans, err := ListValidationPlans()
	if err != nil {
		t.Fatalf("ListValidationPlans: %v", err)
	}
	for _, expected := range []string{"cutover-gate", "cutover-smoke", "representative-native", "representative-research"} {
		if !slices.Contains(plans, expected) {
			t.Fatalf("expected built-in plan %q in %v", expected, plans)
		}
	}
}
