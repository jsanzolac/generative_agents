package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"generative_agents/backend_go/bridge"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/modelclient"
	"generative_agents/backend_go/orchestrator"
	"generative_agents/backend_go/validator"
)

func main() {
	var (
		forkSimCode                 = flag.String("fork", "", "simulation code to fork from if the target sim does not exist")
		simCode                     = flag.String("sim", "", "simulation code to run or create")
		steps                       = flag.Int("steps", 1, "number of steps to run")
		storageRoot                 = flag.String("storage", "../environment/frontend_server/storage", "path to simulation storage root")
		tempRoot                    = flag.String("temp", "../environment/frontend_server/temp_storage", "path to frontend temp storage")
		engine                      = flag.String("engine", "native", "simulation engine to use: native, python, or compare")
		pythonBin                   = flag.String("python-bin", "", "python interpreter for the python compatibility engine")
		comparePythonSim            = flag.String("compare-python-sim", "", "existing Python simulation code to compare without rerunning Python")
		compareGoSim                = flag.String("compare-go-sim", "", "existing Go simulation code to compare without rerunning Go")
		validatePythonSim           = flag.String("validate-python-sim", "", "existing Python simulation code to compare during validate mode")
		validatePlan                = flag.String("validate-plan", "", "path to a JSON validation plan for validate mode")
		listValidationPlans         = flag.Bool("list-validation-plans", false, "list built-in validation plans and exit")
		validationStrict            = flag.Bool("validation-strict", true, "exit non-zero when validate mode reports failure or not-ready status")
		requireModelBacked          = flag.Bool("require-model-backed", false, "exit non-zero when native runs use deterministic embeddings or heuristic model fallbacks")
		runMode                     = flag.String("run-mode", model.RunModeStandard, "runtime policy mode: standard or research")
		allowDeprecatedPythonBridge = flag.Bool("allow-deprecated-python-bridge", false, "allow use of the deprecated Python bridge")
		workers                     = flag.Int("cognition-workers", 0, "max concurrent cognition workers; 0 means all personas")
		modelProvider               = flag.String("model-provider", "", "model provider: local or openai-compatible")
		modelBaseURL                = flag.String("model-base-url", "", "base URL for the configured model provider")
		modelAPIKey                 = flag.String("model-api-key", "", "API key for the configured model provider")
		chatModel                   = flag.String("chat-model", "", "chat/completion model name")
		embedModel                  = flag.String("embed-model", "", "embedding model name")
		modelTimeout                = flag.Duration("model-timeout", 45*time.Second, "timeout for model requests")
		modelRetries                = flag.Int("model-retries", 2, "retry count for model requests")
		modelRPM                    = flag.Int("model-rpm", 120, "rate limit for model requests per minute")
	)
	flag.Parse()

	if *listValidationPlans {
		plans, err := validator.ListValidationPlans()
		if err != nil {
			fmt.Fprintf(os.Stderr, "list validation plans: %v\n", err)
			os.Exit(1)
		}
		for _, name := range plans {
			fmt.Println(name)
		}
		return
	}

	if *simCode == "" {
		fmt.Fprintln(os.Stderr, "missing required -sim flag")
		os.Exit(2)
	}

	repoRoot, err := filepath.Abs("..")
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve repo root: %v\n", err)
		os.Exit(1)
	}

	modelCfg := modelclient.ConfigFromEnv()
	if *modelProvider != "" {
		modelCfg.Provider = *modelProvider
	}
	if *modelBaseURL != "" {
		modelCfg.BaseURL = *modelBaseURL
	}
	if *modelAPIKey != "" {
		modelCfg.APIKey = *modelAPIKey
	}
	if *chatModel != "" {
		modelCfg.ChatModel = *chatModel
	}
	if *embedModel != "" {
		modelCfg.EmbeddingModel = *embedModel
	}
	modelCfg.Timeout = *modelTimeout
	modelCfg.MaxRetries = *modelRetries
	modelCfg.RequestsPerMin = *modelRPM

	options := orchestrator.ServerOptions{
		MaxCognitionWorkers: *workers,
		ModelConfig:         modelCfg,
		RunMode:             model.NormalizeRunMode(*runMode),
	}

	switch *engine {
	case "python":
		if !*allowDeprecatedPythonBridge {
			fmt.Fprintln(os.Stderr, "the python bridge is deprecated; rerun with -allow-deprecated-python-bridge to use it explicitly")
			os.Exit(2)
		}
		if err := bridge.RunPythonSimulation(repoRoot, *pythonBin, *forkSimCode, *simCode, *steps); err != nil {
			fmt.Fprintf(os.Stderr, "run python simulation: %v\n", err)
			os.Exit(1)
		}
	case "native":
		server, err := orchestrator.NewServerWithOptions(
			filepath.Clean(*storageRoot),
			filepath.Clean(*tempRoot),
			*forkSimCode,
			*simCode,
			options,
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "create server: %v\n", err)
			os.Exit(1)
		}

		if err := server.RunSteps(*steps); err != nil {
			fmt.Fprintf(os.Stderr, "run native steps: %v\n", err)
			os.Exit(1)
		}

		usage := server.ModelUsageSummary()
		fmt.Printf(
			"native engine ran %d step(s) for simulation %s; current step=%d run_mode=%s provider=%s degraded=%t embedding_mode=%s generate_success=%d generate_failures=%d generate_unsupported=%d embedding_provider=%d embedding_deterministic=%d fallback_events=%d\n",
			*steps,
			*simCode,
			server.Step,
			server.RunMode,
			usage.Provider,
			usage.Degraded,
			usage.EmbeddingMode,
			usage.GenerateSuccesses,
			usage.GenerateFailures,
			usage.GenerateUnsupported,
			usage.EmbeddingProviderResponses,
			usage.EmbeddingDeterministicResponses,
			fallbackEventCount(usage),
		)
		if *requireModelBacked && usage.Degraded {
			fmt.Fprintf(os.Stderr, "native run used degraded model behavior: %s\n", strings.Join(usage.DegradationReasons, ", "))
			os.Exit(1)
		}
	case "compare":
		var report *validator.ComparisonReport
		var err error
		if *comparePythonSim != "" || *compareGoSim != "" {
			pySim := *comparePythonSim
			goSim := *compareGoSim
			if pySim == "" {
				fmt.Fprintln(os.Stderr, "compare mode with existing runs requires -compare-python-sim")
				os.Exit(2)
			}
			if goSim == "" {
				goSim = *simCode
			}
			report, err = validator.CompareExistingSimulationRuns(
				filepath.Clean(*storageRoot),
				pySim,
				goSim,
			)
		} else {
			if !*allowDeprecatedPythonBridge {
				fmt.Fprintln(os.Stderr, "compare mode without -compare-python-sim uses the deprecated python bridge; rerun with -allow-deprecated-python-bridge or compare existing runs")
				os.Exit(2)
			}
			report, err = validator.RunEngineComparison(
				repoRoot,
				filepath.Clean(*storageRoot),
				filepath.Clean(*tempRoot),
				*pythonBin,
				*forkSimCode,
				*simCode,
				*steps,
				options,
			)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "compare engines: %v\n", err)
			os.Exit(1)
		}
		reportBase := *simCode
		if *comparePythonSim != "" || *compareGoSim != "" {
			reportBase = report.GoSimCode + "-vs-" + report.PythonSimCode
		}
		reportPath := filepath.Join(filepath.Clean(*storageRoot), reportBase+"-comparison-report.json")
		if err := validator.SaveReport(reportPath, report); err != nil {
			fmt.Fprintf(os.Stderr, "save comparison report: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf(
			"comparison complete; steps=%d state_steps=%d state_step=%d state_status=%s movement_mismatches=%d state_mismatches=%d top_movement_field=%s top_state_field=%s top_persona=%s report=%s\n",
			report.StepsCompared,
			len(report.StateStepsCompared),
			report.StateComparedStep,
			report.StateStatus,
			len(report.Mismatches),
			len(report.StateMismatches),
			topSummaryField(report.Summary.MovementByField),
			topSummaryField(report.Summary.StateByField),
			topSummaryPersona(report.Summary.PersonaTotals),
			reportPath,
		)
	case "validate":
		if *validatePlan != "" {
			plan, err := validator.LoadValidationPlan(*validatePlan)
			if err != nil {
				fmt.Fprintf(os.Stderr, "load validation plan: %v\n", err)
				os.Exit(1)
			}
			report, err := validator.RunValidationPlan(
				filepath.Clean(*storageRoot),
				filepath.Clean(*tempRoot),
				plan,
				*simCode,
				options,
			)
			if err != nil {
				fmt.Fprintf(os.Stderr, "run validation plan: %v\n", err)
				os.Exit(1)
			}
			reportPath := filepath.Join(filepath.Clean(*storageRoot), *simCode+"-validation-plan-report.json")
			if err := validator.SaveValidationPlanReport(reportPath, report); err != nil {
				fmt.Fprintf(os.Stderr, "save validation plan report: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf(
				"validation plan complete; overall=%s ready_for_cutover=%t scenarios=%d research_scenarios=%d degraded_scenarios=%d report=%s\n",
				report.OverallStatus,
				report.Summary.ReadyForCutover,
				report.ScenarioCount,
				report.Summary.ResearchScenarios,
				report.Summary.DegradedScenarios,
				reportPath,
			)
			if *requireModelBacked && report.Summary.DegradedScenarios > 0 {
				fmt.Fprintf(os.Stderr, "validation plan used degraded model behavior in scenarios: %s\n", strings.Join(report.Summary.DegradedNames, ", "))
				os.Exit(1)
			}
			if *validationStrict && (!report.Summary.ReadyForCutover || report.OverallStatus != "pass") {
				os.Exit(1)
			}
			break
		}

		report, err := validator.RunValidationSuite(
			filepath.Clean(*storageRoot),
			filepath.Clean(*tempRoot),
			*forkSimCode,
			*simCode,
			*validatePythonSim,
			*steps,
			options,
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "run validation suite: %v\n", err)
			os.Exit(1)
		}
		reportPath := filepath.Join(filepath.Clean(*storageRoot), *simCode+"-validation-report.json")
		if err := validator.SaveValidationReport(reportPath, report); err != nil {
			fmt.Fprintf(os.Stderr, "save validation report: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf(
			"validation complete; overall=%s run_mode=%s continuous=%s restart=%s checks=%d continuous_degraded=%t restart_degraded=%t continuous_embedding_mode=%s restart_embedding_mode=%s report=%s\n",
			report.OverallStatus,
			report.RunMode,
			report.ContinuousSimCode,
			report.RestartSimCode,
			len(report.Checks),
			report.ContinuousModelUsage.Degraded,
			report.RestartModelUsage.Degraded,
			report.ContinuousModelUsage.EmbeddingMode,
			report.RestartModelUsage.EmbeddingMode,
			reportPath,
		)
		if *requireModelBacked && (report.ContinuousModelUsage.Degraded || report.RestartModelUsage.Degraded) {
			fmt.Fprintln(os.Stderr, "validation suite used degraded model behavior")
			os.Exit(1)
		}
		if *validationStrict && report.OverallStatus != "pass" {
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported -engine %q; expected python, native, compare, or validate\n", *engine)
		os.Exit(2)
	}
}

func fallbackEventCount(summary model.ModelUsageSummary) int {
	total := 0
	for _, item := range summary.Fallbacks {
		total += item.Count
	}
	return total
}

func topSummaryField(values map[string]int) string {
	bestName := "none"
	bestCount := -1
	for name, count := range values {
		if count > bestCount || (count == bestCount && name < bestName) {
			bestName = name
			bestCount = count
		}
	}
	return bestName
}

func topSummaryPersona(values []validator.PersonaMismatch) string {
	if len(values) == 0 {
		return "none"
	}
	return values[0].Persona
}
