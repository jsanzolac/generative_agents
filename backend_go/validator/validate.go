package validator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	simio "generative_agents/backend_go/io"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/orchestrator"
)

type ValidationCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Details string `json:"details"`
}

type ValidationReport struct {
	SimCode              string                  `json:"sim_code"`
	ForkSimCode          string                  `json:"fork_sim_code"`
	Steps                int                     `json:"steps"`
	RunMode              string                  `json:"run_mode"`
	ContinuousSimCode    string                  `json:"continuous_sim_code"`
	RestartSimCode       string                  `json:"restart_sim_code"`
	ReferencePythonSim   string                  `json:"reference_python_sim,omitempty"`
	ContinuousModelUsage model.ModelUsageSummary `json:"continuous_model_usage"`
	RestartModelUsage    model.ModelUsageSummary `json:"restart_model_usage"`
	Checks               []ValidationCheck       `json:"checks"`
	RestartCompare       *ComparisonReport       `json:"restart_compare,omitempty"`
	ReferenceCompare     *ComparisonReport       `json:"reference_compare,omitempty"`
	OverallStatus        string                  `json:"overall_status"`
}

func RunValidationSuite(storageRoot, tempRoot, forkSimCode, simCode, referencePythonSim string, steps int, options orchestrator.ServerOptions) (*ValidationReport, error) {
	if forkSimCode == "" {
		return nil, fmt.Errorf("validation requires -fork so fresh native runs can be created")
	}
	if steps <= 0 {
		return nil, fmt.Errorf("validation requires steps > 0")
	}

	continuousSim := simCode + "-continuous"
	restartSim := simCode + "-restart"
	for _, code := range []string{continuousSim, restartSim} {
		if err := ensureSimulationAbsent(storageRoot, code); err != nil {
			return nil, err
		}
	}

	report := &ValidationReport{
		SimCode:            simCode,
		ForkSimCode:        forkSimCode,
		Steps:              steps,
		RunMode:            model.NormalizeRunMode(options.RunMode),
		ContinuousSimCode:  continuousSim,
		RestartSimCode:     restartSim,
		ReferencePythonSim: referencePythonSim,
	}
	options = withValidationModelCacheNamespace(options, simCode)

	continuousUsage, err := runNativeValidationSim(storageRoot, tempRoot, forkSimCode, continuousSim, steps, options)
	if err != nil {
		return nil, err
	}
	report.ContinuousModelUsage = continuousUsage
	report.Checks = append(report.Checks, ValidationCheck{
		Name:    "continuous_native_run",
		Status:  "pass",
		Details: fmt.Sprintf("native backend completed %d step(s) into %s", steps, continuousSim),
	})

	split := steps / 2
	if split <= 0 {
		split = 1
	}
	if split >= steps {
		split = steps - 1
	}
	if split <= 0 {
		split = 1
	}
	if _, err := runNativeValidationSim(storageRoot, tempRoot, forkSimCode, restartSim, split, options); err != nil {
		return nil, err
	}
	restartUsage, err := runNativeValidationSim(storageRoot, tempRoot, "", restartSim, steps-split, options)
	if err != nil {
		return nil, err
	}
	report.RestartModelUsage = restartUsage
	report.Checks = append(report.Checks, ValidationCheck{
		Name:    "restart_native_run",
		Status:  "pass",
		Details: fmt.Sprintf("native backend completed %d+%d step(s) into %s", split, steps-split, restartSim),
	})

	restartCompare, err := CompareExistingSimulationRuns(storageRoot, continuousSim, restartSim)
	if err != nil {
		return nil, err
	}
	report.RestartCompare = restartCompare
	report.Checks = append(report.Checks, compareCheck(
		"restart_equivalence",
		restartCompare,
		fmt.Sprintf("continuous=%s restart=%s", continuousSim, restartSim),
	))

	if referencePythonSim != "" {
		referenceCompare, err := CompareExistingSimulationRuns(storageRoot, referencePythonSim, continuousSim)
		if err != nil {
			return nil, err
		}
		report.ReferenceCompare = referenceCompare
		report.Checks = append(report.Checks, compareCheck(
			"reference_compare",
			referenceCompare,
			fmt.Sprintf("reference=%s go=%s", referencePythonSim, continuousSim),
		))
	}

	report.OverallStatus = validationOverallStatus(report.Checks)
	return report, nil
}

func withValidationModelCacheNamespace(options orchestrator.ServerOptions, simCode string) orchestrator.ServerOptions {
	if strings.EqualFold(strings.TrimSpace(options.ModelConfig.Provider), "local") {
		return options
	}
	if strings.TrimSpace(options.ModelConfig.CacheNamespace) != "" {
		return options
	}
	options.ModelConfig.CacheNamespace = strings.TrimSpace(simCode)
	return options
}

func runNativeValidationSim(storageRoot, tempRoot, forkSimCode, simCode string, steps int, options orchestrator.ServerOptions) (model.ModelUsageSummary, error) {
	server, err := orchestrator.NewServerWithOptions(
		filepath.Clean(storageRoot),
		filepath.Clean(tempRoot),
		forkSimCode,
		simCode,
		options,
	)
	if err != nil {
		return model.ModelUsageSummary{}, err
	}
	if err := server.RunSteps(steps); err != nil {
		return model.ModelUsageSummary{}, err
	}
	return server.ModelUsageSummary(), nil
}

func ensureSimulationAbsent(storageRoot, simCode string) error {
	simFolder := filepath.Join(storageRoot, simCode)
	if _, err := os.Stat(simFolder); err == nil {
		return fmt.Errorf("validation target simulation %q already exists; choose a new -sim code", simCode)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func compareCheck(name string, report *ComparisonReport, details string) ValidationCheck {
	status := "pass"
	if report == nil {
		return ValidationCheck{Name: name, Status: "fail", Details: details + "; missing comparison report"}
	}
	if len(report.Mismatches) > 0 || len(report.StateMismatches) > 0 {
		status = "fail"
	}
	if report.StateStatus != "compared" && report.StateStatus != "snapshot_missing" {
		status = "fail"
	}
	return ValidationCheck{
		Name:   name,
		Status: status,
		Details: fmt.Sprintf(
			"%s; movement_mismatches=%d state_mismatches=%d state_steps=%d state_status=%s",
			details,
			len(report.Mismatches),
			len(report.StateMismatches),
			len(report.StateStepsCompared),
			report.StateStatus,
		),
	}
}

func validationOverallStatus(checks []ValidationCheck) string {
	for _, check := range checks {
		if check.Status != "pass" {
			return "fail"
		}
	}
	if len(checks) == 0 {
		return "unknown"
	}
	return "pass"
}

func SaveValidationReport(path string, report *ValidationReport) error {
	return simio.WriteJSON(path, report)
}
