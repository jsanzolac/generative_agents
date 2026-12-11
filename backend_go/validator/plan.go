package validator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	simio "generative_agents/backend_go/io"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/orchestrator"
)

type ValidationScenario struct {
	Name               string `json:"name"`
	ForkSimCode        string `json:"fork_sim_code"`
	Steps              int    `json:"steps"`
	ReferencePythonSim string `json:"reference_python_sim,omitempty"`
	CognitionWorkers   int    `json:"cognition_workers,omitempty"`
	RunMode            string `json:"run_mode,omitempty"`
}

type ValidationPlan struct {
	Name      string               `json:"name"`
	Scenarios []ValidationScenario `json:"scenarios"`
}

type ValidationPlanReport struct {
	Name          string                `json:"name"`
	ScenarioCount int                   `json:"scenario_count"`
	Reports       []ValidationReport    `json:"reports"`
	Summary       ValidationPlanSummary `json:"summary"`
	OverallStatus string                `json:"overall_status"`
}

type ValidationPlanSummary struct {
	PassedScenarios            int      `json:"passed_scenarios"`
	FailedScenarios            int      `json:"failed_scenarios"`
	FailedNames                []string `json:"failed_names"`
	DegradedScenarios          int      `json:"degraded_scenarios"`
	DegradedNames              []string `json:"degraded_names"`
	ResearchScenarios          int      `json:"research_scenarios"`
	TotalMovementMismatches    int      `json:"total_movement_mismatches"`
	TotalStateMismatches       int      `json:"total_state_mismatches"`
	RestartComparedScenarios   int      `json:"restart_compared_scenarios"`
	ReferenceComparedScenarios int      `json:"reference_compared_scenarios"`
	TotalStateStepsCompared    int      `json:"total_state_steps_compared"`
	ReadyForCutover            bool     `json:"ready_for_cutover"`
	UnmetCriteria              []string `json:"unmet_criteria"`
}

const builtInValidationPlanDir = "plans"

func LoadValidationPlan(path string) (ValidationPlan, error) {
	var plan ValidationPlan
	resolved, err := resolveValidationPlanPath(path)
	if err != nil {
		return plan, err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return plan, err
	}
	err = json.Unmarshal(data, &plan)
	return plan, err
}

func RunValidationPlan(storageRoot, tempRoot string, plan ValidationPlan, simCodePrefix string, baseOptions orchestrator.ServerOptions) (*ValidationPlanReport, error) {
	planName := strings.TrimSpace(plan.Name)
	if planName == "" {
		planName = "validation-plan"
	}
	if strings.TrimSpace(simCodePrefix) == "" {
		simCodePrefix = planName
	}
	if len(plan.Scenarios) == 0 {
		return nil, fmt.Errorf("validation plan %q has no scenarios", planName)
	}

	report := &ValidationPlanReport{
		Name:          planName,
		ScenarioCount: len(plan.Scenarios),
		Reports:       make([]ValidationReport, 0, len(plan.Scenarios)),
	}

	for idx, scenario := range plan.Scenarios {
		scenarioName := sanitizeScenarioName(scenario.Name)
		if scenarioName == "" {
			scenarioName = fmt.Sprintf("scenario-%d", idx+1)
		}
		options := baseOptions
		if scenario.CognitionWorkers > 0 {
			options.MaxCognitionWorkers = scenario.CognitionWorkers
		}
		if strings.TrimSpace(scenario.RunMode) != "" {
			options.RunMode = scenario.RunMode
		}
		suiteReport, err := RunValidationSuite(
			filepath.Clean(storageRoot),
			filepath.Clean(tempRoot),
			scenario.ForkSimCode,
			simCodePrefix+"-"+scenarioName,
			scenario.ReferencePythonSim,
			scenario.Steps,
			options,
		)
		if err != nil {
			return nil, fmt.Errorf("validation scenario %q: %w", scenarioName, err)
		}
		report.Reports = append(report.Reports, *suiteReport)
	}

	report.Summary = summarizeValidationPlan(report.Reports)
	report.OverallStatus = validationPlanOverallStatus(report.Reports)
	return report, nil
}

func SaveValidationPlanReport(path string, report *ValidationPlanReport) error {
	return simio.WriteJSON(path, report)
}

func ListValidationPlans() ([]string, error) {
	dir, err := builtInValidationPlanPath()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		names = append(names, strings.TrimSuffix(name, ".json"))
	}
	sort.Strings(names)
	return names, nil
}

func validationPlanOverallStatus(reports []ValidationReport) string {
	if len(reports) == 0 {
		return "unknown"
	}
	for _, report := range reports {
		if report.OverallStatus != "pass" {
			return "fail"
		}
	}
	return "pass"
}

func summarizeValidationPlan(reports []ValidationReport) ValidationPlanSummary {
	summary := ValidationPlanSummary{}
	for _, report := range reports {
		if report.OverallStatus == "pass" {
			summary.PassedScenarios++
		} else {
			summary.FailedScenarios++
			summary.FailedNames = append(summary.FailedNames, report.SimCode)
		}
		if report.ContinuousModelUsage.Degraded || report.RestartModelUsage.Degraded {
			summary.DegradedScenarios++
			summary.DegradedNames = append(summary.DegradedNames, report.SimCode)
		}
		if model.NormalizeRunMode(report.RunMode) == model.RunModeResearch {
			summary.ResearchScenarios++
		}
		if report.RestartCompare != nil {
			summary.RestartComparedScenarios++
			summary.TotalMovementMismatches += len(report.RestartCompare.Mismatches)
			summary.TotalStateMismatches += len(report.RestartCompare.StateMismatches)
			summary.TotalStateStepsCompared += len(report.RestartCompare.StateStepsCompared)
		}
		if report.ReferenceCompare != nil {
			summary.ReferenceComparedScenarios++
			summary.TotalMovementMismatches += len(report.ReferenceCompare.Mismatches)
			summary.TotalStateMismatches += len(report.ReferenceCompare.StateMismatches)
			summary.TotalStateStepsCompared += len(report.ReferenceCompare.StateStepsCompared)
		}
	}
	summary.UnmetCriteria = cutoverCriteria(summary)
	summary.ReadyForCutover = len(summary.UnmetCriteria) == 0
	return summary
}

func cutoverCriteria(summary ValidationPlanSummary) []string {
	unmet := []string{}
	if summary.FailedScenarios > 0 {
		unmet = append(unmet, "one or more validation scenarios failed")
	}
	if summary.DegradedScenarios > 0 {
		unmet = append(unmet, "one or more validation scenarios used degraded model behavior")
	}
	if summary.ResearchScenarios == 0 {
		unmet = append(unmet, "no research-mode validation scenario was included")
	}
	if summary.RestartComparedScenarios == 0 {
		unmet = append(unmet, "no restart-equivalence scenario was compared")
	}
	if summary.ReferenceComparedScenarios == 0 {
		unmet = append(unmet, "no Python reference-comparison scenario was included")
	}
	if summary.TotalMovementMismatches > 0 || summary.TotalStateMismatches > 0 {
		unmet = append(unmet, "one or more comparison reports contain mismatches")
	}
	if summary.TotalStateStepsCompared == 0 {
		unmet = append(unmet, "no aligned state snapshots were compared")
	}
	return unmet
}

func sanitizeScenarioName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, " ", "-")
	name = strings.ReplaceAll(name, "_", "-")
	builder := strings.Builder{}
	for _, ch := range name {
		switch {
		case ch >= 'a' && ch <= 'z':
			builder.WriteRune(ch)
		case ch >= '0' && ch <= '9':
			builder.WriteRune(ch)
		case ch == '-':
			builder.WriteRune(ch)
		}
	}
	return strings.Trim(builder.String(), "-")
}

func resolveValidationPlanPath(path string) (string, error) {
	candidates := []string{path}
	if dir, err := builtInValidationPlanPath(); err == nil {
		candidates = append(candidates,
			filepath.Join(dir, path),
			filepath.Join(dir, path+".json"),
		)
	}
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("validation plan %q not found; tried direct path and bundled plans", path)
}

func builtInValidationPlanPath() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("unable to resolve validator source path")
	}
	return filepath.Join(filepath.Dir(file), builtInValidationPlanDir), nil
}
