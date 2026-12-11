package validator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"generative_agents/backend_go/bridge"
	simio "generative_agents/backend_go/io"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/orchestrator"
)

type ComparisonReport struct {
	PythonSimCode      string                 `json:"python_sim_code"`
	GoSimCode          string                 `json:"go_sim_code"`
	StepsCompared      int                    `json:"steps_compared"`
	PythonHeadStep     int                    `json:"python_head_step"`
	GoHeadStep         int                    `json:"go_head_step"`
	PythonHeadTime     string                 `json:"python_head_time"`
	GoHeadTime         string                 `json:"go_head_time"`
	StateComparedStep  int                    `json:"state_compared_step"`
	StateStepsCompared []int                  `json:"state_steps_compared"`
	StateStatus        string                 `json:"state_comparison_status"`
	Mismatches         []MovementMismatch     `json:"mismatches"`
	StateMismatches    []PersonaStateMismatch `json:"state_mismatches"`
	Summary            ComparisonSummary      `json:"summary"`
}

type MovementMismatch struct {
	Step    int    `json:"step"`
	Persona string `json:"persona"`
	Field   string `json:"field"`
	Python  string `json:"python"`
	Go      string `json:"go"`
}

type PersonaStateMismatch struct {
	Step    int    `json:"step"`
	Persona string `json:"persona"`
	Field   string `json:"field"`
	Python  string `json:"python"`
	Go      string `json:"go"`
}

type ComparisonSummary struct {
	MovementMismatchCount int               `json:"movement_mismatch_count"`
	StateMismatchCount    int               `json:"state_mismatch_count"`
	MovementByField       map[string]int    `json:"movement_by_field"`
	StateByField          map[string]int    `json:"state_by_field"`
	PersonaTotals         []PersonaMismatch `json:"persona_totals"`
}

type PersonaMismatch struct {
	Persona string `json:"persona"`
	Count   int    `json:"count"`
}

func RunEngineComparison(repoRoot, storageRoot, tempRoot, pythonBin, forkSimCode, simCode string, steps int, options orchestrator.ServerOptions) (*ComparisonReport, error) {
	pySim := simCode + "-python"
	goSim := simCode + "-go"

	if err := bridge.RunPythonSimulation(repoRoot, pythonBin, forkSimCode, pySim, steps); err != nil {
		return nil, fmt.Errorf("python comparison run: %w", err)
	}

	server, err := orchestrator.NewServerWithOptions(storageRoot, tempRoot, forkSimCode, goSim, options)
	if err != nil {
		return nil, fmt.Errorf("go comparison run: %w", err)
	}
	if err := server.RunSteps(steps); err != nil {
		return nil, fmt.Errorf("go comparison run: %w", err)
	}

	return CompareExistingSimulationRuns(storageRoot, pySim, goSim)
}

func CompareExistingSimulationRuns(storageRoot, pySim, goSim string) (*ComparisonReport, error) {
	report := &ComparisonReport{
		PythonSimCode: pySim,
		GoSimCode:     goSim,
	}
	pyMeta, err := simio.LoadMeta(filepath.Join(storageRoot, pySim))
	if err != nil {
		return nil, err
	}
	goMeta, err := simio.LoadMeta(filepath.Join(storageRoot, goSim))
	if err != nil {
		return nil, err
	}
	report.PythonHeadStep = pyMeta.Step
	report.GoHeadStep = goMeta.Step
	report.PythonHeadTime = pyMeta.CurrTime
	report.GoHeadTime = goMeta.CurrTime

	mismatches, compared, err := compareMovementDirs(filepath.Join(storageRoot, pySim, "movement"), filepath.Join(storageRoot, goSim, "movement"))
	if err != nil {
		return nil, err
	}
	report.StepsCompared = compared
	report.Mismatches = mismatches
	stateMismatches, comparedSteps, status, err := comparePersonaState(storageRoot, pySim, goSim, pyMeta, goMeta)
	if err != nil {
		return nil, err
	}
	report.StateStepsCompared = comparedSteps
	if len(comparedSteps) > 0 {
		report.StateComparedStep = comparedSteps[len(comparedSteps)-1]
	} else {
		report.StateComparedStep = -1
	}
	report.StateStatus = status
	report.StateMismatches = stateMismatches
	report.Summary = summarizeComparisonReport(report)
	return report, nil
}

func compareMovementDirs(pyDir, goDir string) ([]MovementMismatch, int, error) {
	pyFiles, err := movementSteps(pyDir)
	if err != nil {
		return nil, 0, err
	}
	goFiles, err := movementSteps(goDir)
	if err != nil {
		return nil, 0, err
	}
	steps := intersectSteps(pyFiles, goFiles)
	mismatches := []MovementMismatch{}
	for _, step := range steps {
		pyPayload, err := loadMovement(filepath.Join(pyDir, fmt.Sprintf("%d.json", step)))
		if err != nil {
			return nil, 0, err
		}
		goPayload, err := loadMovement(filepath.Join(goDir, fmt.Sprintf("%d.json", step)))
		if err != nil {
			return nil, 0, err
		}
		for personaName, pyPersona := range pyPayload.Persona {
			goPersona, ok := goPayload.Persona[personaName]
			if !ok {
				mismatches = append(mismatches, MovementMismatch{Step: step, Persona: personaName, Field: "missing", Python: "present", Go: "missing"})
				continue
			}
			if pyPersona.Description != goPersona.Description {
				mismatches = append(mismatches, MovementMismatch{Step: step, Persona: personaName, Field: "description", Python: pyPersona.Description, Go: goPersona.Description})
			}
			if pyPersona.Pronunciatio != goPersona.Pronunciatio {
				mismatches = append(mismatches, MovementMismatch{Step: step, Persona: personaName, Field: "pronunciatio", Python: pyPersona.Pronunciatio, Go: goPersona.Pronunciatio})
			}
			if pyPersona.Movement != goPersona.Movement {
				mismatches = append(mismatches, MovementMismatch{
					Step:    step,
					Persona: personaName,
					Field:   "movement",
					Python:  fmt.Sprintf("%v", pyPersona.Movement),
					Go:      fmt.Sprintf("%v", goPersona.Movement),
				})
			}
			if len(pyPersona.Chat) != len(goPersona.Chat) {
				mismatches = append(mismatches, MovementMismatch{
					Step:    step,
					Persona: personaName,
					Field:   "chat_length",
					Python:  fmt.Sprintf("%d", len(pyPersona.Chat)),
					Go:      fmt.Sprintf("%d", len(goPersona.Chat)),
				})
			} else if pyChat := flattenChatRows(pyPersona.Chat); pyChat != flattenChatRows(goPersona.Chat) {
				mismatches = append(mismatches, MovementMismatch{
					Step:    step,
					Persona: personaName,
					Field:   "chat_transcript",
					Python:  pyChat,
					Go:      flattenChatRows(goPersona.Chat),
				})
			}
		}
	}
	return mismatches, len(steps), nil
}

func flattenChatRows(rows [][]string) string {
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) >= 2 {
			parts = append(parts, row[0]+": "+row[1])
		}
	}
	return strings.Join(parts, " | ")
}

func movementSteps(dir string) ([]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	steps := make([]int, 0, len(entries))
	for _, entry := range entries {
		var step int
		if _, err := fmt.Sscanf(entry.Name(), "%d.json", &step); err == nil {
			steps = append(steps, step)
		}
	}
	sort.Ints(steps)
	return steps, nil
}

func intersectSteps(a, b []int) []int {
	seen := map[int]bool{}
	for _, value := range a {
		seen[value] = true
	}
	out := []int{}
	for _, value := range b {
		if seen[value] {
			out = append(out, value)
		}
	}
	sort.Ints(out)
	return out
}

func loadMovement(path string) (model.MovementPayload, error) {
	var payload model.MovementPayload
	data, err := os.ReadFile(path)
	if err != nil {
		return payload, err
	}
	err = json.Unmarshal(data, &payload)
	return payload, err
}

func SaveReport(path string, report *ComparisonReport) error {
	return simio.WriteJSON(path, report)
}

func comparePersonaState(storageRoot, pySim, goSim string, pyMeta, goMeta simio.SimulationMeta) ([]PersonaStateMismatch, []int, string, error) {
	steps, err := stateStepsForComparison(storageRoot, pySim, goSim, pyMeta, goMeta)
	if err != nil {
		return nil, nil, "", err
	}
	if len(steps) == 0 {
		return nil, nil, "snapshot_missing", nil
	}

	personaNames := unionNames(pyMeta.PersonaNames, goMeta.PersonaNames)
	mismatches := []PersonaStateMismatch{}
	for _, step := range steps {
		pyState, ok, err := loadStateSnapshotAtStep(storageRoot, pySim, pyMeta, step)
		if err != nil {
			return nil, steps, "", err
		}
		if !ok {
			return nil, steps, "snapshot_missing", nil
		}
		goState, ok, err := loadStateSnapshotAtStep(storageRoot, goSim, goMeta, step)
		if err != nil {
			return nil, steps, "", err
		}
		if !ok {
			return nil, steps, "snapshot_missing", nil
		}

		for _, name := range personaNames {
			pyPersona := pyState.Personas[name]
			goPersona := goState.Personas[name]

			compareField := func(field, pyValue, goValue string) {
				if pyValue != goValue {
					mismatches = append(mismatches, PersonaStateMismatch{
						Step:    step,
						Persona: name,
						Field:   field,
						Python:  pyValue,
						Go:      goValue,
					})
				}
			}

			compareField("act_address", pyPersona.ActAddress, goPersona.ActAddress)
			compareField("act_description", pyPersona.ActDescription, goPersona.ActDescription)
			compareField("act_duration", fmt.Sprintf("%d", pyPersona.ActDuration), fmt.Sprintf("%d", goPersona.ActDuration))
			compareField("currently", pyPersona.Currently, goPersona.Currently)
			compareField("daily_plan_req", pyPersona.DailyPlanReq, goPersona.DailyPlanReq)
			compareField("chatting_with", pyPersona.ChattingWith, goPersona.ChattingWith)
			compareField("chat_length", fmt.Sprintf("%d", pyPersona.ChatLength), fmt.Sprintf("%d", goPersona.ChatLength))
			compareField("planned_path_len", fmt.Sprintf("%d", pyPersona.PlannedPathLen), fmt.Sprintf("%d", goPersona.PlannedPathLen))
			compareField("daily_schedule_len", fmt.Sprintf("%d", pyPersona.DailyScheduleLen), fmt.Sprintf("%d", goPersona.DailyScheduleLen))
			compareField("daily_schedule_signature", pyPersona.DailyScheduleSignature, goPersona.DailyScheduleSignature)
			compareField("act_event", fmt.Sprintf("%v", pyPersona.ActEvent), fmt.Sprintf("%v", goPersona.ActEvent))
			compareField("seq_event_len", fmt.Sprintf("%d", pyPersona.SeqEventLen), fmt.Sprintf("%d", goPersona.SeqEventLen))
			compareField("seq_thought_len", fmt.Sprintf("%d", pyPersona.SeqThoughtLen), fmt.Sprintf("%d", goPersona.SeqThoughtLen))
			compareField("seq_chat_len", fmt.Sprintf("%d", pyPersona.SeqChatLen), fmt.Sprintf("%d", goPersona.SeqChatLen))
			compareField("schedule_current_task", pyPersona.ScheduleCurrentTask, goPersona.ScheduleCurrentTask)
		}
	}

	return mismatches, steps, "compared", nil
}

func stateHeadsAligned(pyMeta, goMeta simio.SimulationMeta) bool {
	return pyMeta.Step == goMeta.Step && strings.TrimSpace(pyMeta.CurrTime) == strings.TrimSpace(goMeta.CurrTime)
}

func stateStepForComparison(pyMeta, goMeta simio.SimulationMeta) int {
	if pyMeta.Step < goMeta.Step {
		return pyMeta.Step
	}
	return goMeta.Step
}

func stateStepsForComparison(storageRoot, pySim, goSim string, pyMeta, goMeta simio.SimulationMeta) ([]int, error) {
	pySteps, err := stateSteps(filepath.Join(storageRoot, pySim, "state"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	goSteps, err := stateSteps(filepath.Join(storageRoot, goSim, "state"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	pySteps = appendStateStep(pySteps, pyMeta.Step)
	goSteps = appendStateStep(goSteps, goMeta.Step)
	return intersectSteps(pySteps, goSteps), nil
}

func stateSteps(dir string) ([]int, error) {
	return movementSteps(dir)
}

func appendStateStep(steps []int, step int) []int {
	for _, existing := range steps {
		if existing == step {
			return steps
		}
	}
	steps = append(steps, step)
	sort.Ints(steps)
	return steps
}

func loadStateSnapshotAtStep(storageRoot, simCode string, meta simio.SimulationMeta, step int) (model.StateSnapshot, bool, error) {
	statePath := filepath.Join(storageRoot, simCode, "state", fmt.Sprintf("%d.json", step))
	if snapshot, err := simio.LoadStateSnapshot(statePath); err == nil {
		return snapshot, true, nil
	} else if !os.IsNotExist(err) {
		return model.StateSnapshot{}, false, err
	}
	if step != meta.Step {
		return model.StateSnapshot{}, false, nil
	}

	snapshot := model.StateSnapshot{
		Step:     meta.Step,
		CurrTime: meta.CurrTime,
		Personas: make(map[string]model.PersonaStateSummary, len(meta.PersonaNames)),
	}
	for _, name := range meta.PersonaNames {
		p, err := simio.LoadPersona(filepath.Join(storageRoot, simCode, "personas", name), name)
		if err != nil {
			return model.StateSnapshot{}, false, err
		}
		snapshot.Personas[name] = p.StateSummary()
	}
	return snapshot, true, nil
}

func summarizeComparisonReport(report *ComparisonReport) ComparisonSummary {
	summary := ComparisonSummary{
		MovementMismatchCount: len(report.Mismatches),
		StateMismatchCount:    len(report.StateMismatches),
		MovementByField:       map[string]int{},
		StateByField:          map[string]int{},
	}

	personaTotals := map[string]int{}
	for _, mismatch := range report.Mismatches {
		summary.MovementByField[mismatch.Field]++
		personaTotals[mismatch.Persona]++
	}
	for _, mismatch := range report.StateMismatches {
		summary.StateByField[mismatch.Field]++
		personaTotals[mismatch.Persona]++
	}

	summary.PersonaTotals = make([]PersonaMismatch, 0, len(personaTotals))
	for personaName, count := range personaTotals {
		summary.PersonaTotals = append(summary.PersonaTotals, PersonaMismatch{
			Persona: personaName,
			Count:   count,
		})
	}
	sort.Slice(summary.PersonaTotals, func(i, j int) bool {
		if summary.PersonaTotals[i].Count == summary.PersonaTotals[j].Count {
			return summary.PersonaTotals[i].Persona < summary.PersonaTotals[j].Persona
		}
		return summary.PersonaTotals[i].Count > summary.PersonaTotals[j].Count
	})
	return summary
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func unionNames(groups ...[]string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, group := range groups {
		for _, name := range group {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
