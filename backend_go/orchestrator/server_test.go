package orchestrator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"generative_agents/backend_go/model"
)

func TestServerRunSingleStepWritesMovementAndAdvancesState(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "associative_memory"), 0o755); err != nil {
		t.Fatalf("mkdir persona: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Maria"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)

	env := map[string]map[string]any{
		"Maria": {
			"maze": "the Ville:home:room:desk",
			"x":    10,
			"y":    11,
		},
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), env)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "spatial_memory.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "associative_memory", "embeddings.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "associative_memory", "nodes.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "associative_memory", "kw_strength.json"), map[string]any{
		"kw_strength_event":   map[string]int{},
		"kw_strength_thought": map[string]int{},
	})
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "personas", "Maria", "bootstrap_memory", "scratch.json"), map[string]any{
		"vision_r":                    8,
		"att_bandwidth":               8,
		"retention":                   8,
		"curr_time":                   "February 13, 2023, 00:00:00",
		"curr_tile":                   []int{10, 11},
		"daily_plan_req":              "open the cafe",
		"name":                        "Maria",
		"first_name":                  "Maria",
		"last_name":                   "Lopez",
		"age":                         25,
		"innate":                      "kind",
		"learned":                     "helpful",
		"currently":                   "working",
		"lifestyle":                   "normal",
		"living_area":                 "the Ville:home:room",
		"concept_forget":              100,
		"daily_reflection_time":       180,
		"daily_reflection_size":       5,
		"overlap_reflect_th":          4,
		"kw_strg_event_reflect_th":    10,
		"kw_strg_thought_reflect_th":  9,
		"recency_w":                   1,
		"relevance_w":                 1,
		"importance_w":                1,
		"recency_decay":               0.995,
		"importance_trigger_max":      250,
		"importance_trigger_curr":     250,
		"importance_ele_n":            0,
		"thought_count":               5,
		"daily_req":                   []string{},
		"f_daily_schedule":            [][]any{},
		"f_daily_schedule_hourly_org": [][]any{},
		"act_address":                 "the Ville:home:room:desk",
		"act_start_time":              "February 13, 2023, 00:00:00",
		"act_duration":                10,
		"act_description":             "working",
		"act_pronunciatio":            "💻",
		"act_event":                   []string{"Maria", "work on", "laptop"},
		"act_obj_description":         "desk work",
		"act_obj_pronunciatio":        "💻",
		"act_obj_event":               []string{"desk", "use", "Maria"},
		"chatting_with":               nil,
		"chat":                        nil,
		"chatting_with_buffer":        map[string]int{},
		"chatting_end_time":           nil,
		"act_path_set":                false,
		"planned_path":                [][]int{},
	})

	server, err := NewServer(storageRoot, tempRoot, "base-sim", "go-sim")
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := server.RunSingleStep(); err != nil {
		t.Fatalf("run single step: %v", err)
	}

	if server.Step != 1 {
		t.Fatalf("expected step to advance to 1, got %d", server.Step)
	}

	movementPath := filepath.Join(storageRoot, "go-sim", "movement", "0.json")
	data, err := os.ReadFile(movementPath)
	if err != nil {
		t.Fatalf("read movement output: %v", err)
	}

	var payload model.MovementPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode movement output: %v", err)
	}

	if payload.Persona["Maria"].Description != "working @ the Ville:home:room:desk" {
		t.Fatalf("unexpected movement description: %#v", payload.Persona["Maria"])
	}
	if payload.Persona["Maria"].Movement != [2]int{10, 11} {
		t.Fatalf("unexpected movement tile: %#v", payload.Persona["Maria"].Movement)
	}

	if _, err := os.Stat(filepath.Join(storageRoot, "go-sim", "environment", "1.json")); err != nil {
		t.Fatalf("expected next environment file to be written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(storageRoot, "go-sim", "state", "0.json")); err != nil {
		t.Fatalf("expected state snapshot file to be written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(storageRoot, "go-sim", "diagnostics", "model", "0.json")); err != nil {
		t.Fatalf("expected model diagnostics file to be written: %v", err)
	}

	var updatedMeta map[string]any
	metaData, err := os.ReadFile(filepath.Join(storageRoot, "go-sim", "reverie", "meta.json"))
	if err != nil {
		t.Fatalf("read updated meta: %v", err)
	}
	if err := json.Unmarshal(metaData, &updatedMeta); err != nil {
		t.Fatalf("decode updated meta: %v", err)
	}
	if int(updatedMeta["step"].(float64)) != 1 {
		t.Fatalf("expected persisted meta step 1, got %#v", updatedMeta["step"])
	}
}

func TestPhaseCognitionPreservesPersonaOrderingWithWorkers(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Beta", "Alpha"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), map[string]map[string]any{
		"Alpha": {"maze": "the Ville:home:room:desk", "x": 10, "y": 11},
		"Beta":  {"maze": "the Ville:home:room:desk", "x": 11, "y": 11},
	})

	for _, name := range []string{"Alpha", "Beta"} {
		writePersonaFixture(t, storageRoot, "base-sim", name)
	}

	server, err := NewServerWithOptions(storageRoot, tempRoot, "base-sim", "go-sim-workers", ServerOptions{
		MaxCognitionWorkers: 2,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	snapshot, err := server.PhaseFreeze()
	if err != nil {
		t.Fatalf("phase freeze: %v", err)
	}
	tentatives, err := server.PhaseCognition(snapshot)
	if err != nil {
		t.Fatalf("phase cognition: %v", err)
	}

	got := make([]string, 0, len(tentatives))
	for _, tentative := range tentatives {
		got = append(got, tentative.PersonaName)
	}
	want := []string{"Beta", "Alpha"}
	if !slices.Equal(got, want) {
		t.Fatalf("expected deterministic persona ordering %v, got %v", want, got)
	}
}

func TestServerRestartProducesSameArtifactsAsContinuousRun(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Maria"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), map[string]map[string]any{
		"Maria": {"maze": "the Ville:home:room:desk", "x": 10, "y": 11},
	})
	writePersonaFixture(t, storageRoot, "base-sim", "Maria")

	continuous, err := NewServer(storageRoot, tempRoot, "base-sim", "continuous-sim")
	if err != nil {
		t.Fatalf("new continuous server: %v", err)
	}
	if err := continuous.RunSteps(2); err != nil {
		t.Fatalf("run continuous steps: %v", err)
	}

	resumable, err := NewServer(storageRoot, tempRoot, "base-sim", "resumable-sim")
	if err != nil {
		t.Fatalf("new resumable server: %v", err)
	}
	if err := resumable.RunSteps(1); err != nil {
		t.Fatalf("run first resumable step: %v", err)
	}

	resumed, err := NewServer(storageRoot, tempRoot, "", "resumable-sim")
	if err != nil {
		t.Fatalf("new resumed server: %v", err)
	}
	if err := resumed.RunSteps(1); err != nil {
		t.Fatalf("run resumed step: %v", err)
	}

	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "movement", "0.json"),
		filepath.Join(storageRoot, "resumable-sim", "movement", "0.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "movement", "1.json"),
		filepath.Join(storageRoot, "resumable-sim", "movement", "1.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "state", "0.json"),
		filepath.Join(storageRoot, "resumable-sim", "state", "0.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "state", "1.json"),
		filepath.Join(storageRoot, "resumable-sim", "state", "1.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "environment", "1.json"),
		filepath.Join(storageRoot, "resumable-sim", "environment", "1.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "environment", "2.json"),
		filepath.Join(storageRoot, "resumable-sim", "environment", "2.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "reverie", "meta.json"),
		filepath.Join(storageRoot, "resumable-sim", "reverie", "meta.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "diagnostics", "model", "0.json"),
		filepath.Join(storageRoot, "resumable-sim", "diagnostics", "model", "0.json"),
	)
	assertFileEqual(t,
		filepath.Join(storageRoot, "continuous-sim", "diagnostics", "model", "1.json"),
		filepath.Join(storageRoot, "resumable-sim", "diagnostics", "model", "1.json"),
	)
}

func TestWriteStateSnapshotIncludesModelUsageSummary(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Maria"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), map[string]map[string]any{
		"Maria": {"maze": "the Ville:home:room:desk", "x": 10, "y": 11},
	})
	writePersonaFixture(t, storageRoot, "base-sim", "Maria")

	server, err := NewServer(storageRoot, tempRoot, "base-sim", "go-sim-diagnostics")
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	server.Models.RecordFallbackEvent("Maria", "daily_requirements", "invalid_json")

	if err := server.writeStateSnapshot(); err != nil {
		t.Fatalf("writeStateSnapshot: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(storageRoot, "go-sim-diagnostics", "state", "0.json"))
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var snapshot model.StateSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if !snapshot.ModelUsage.Degraded {
		t.Fatalf("expected degraded model usage in snapshot, got %#v", snapshot.ModelUsage)
	}
	if len(snapshot.ModelUsage.Fallbacks) != 1 {
		t.Fatalf("expected one fallback in snapshot, got %#v", snapshot.ModelUsage)
	}
	if snapshot.ModelUsage.Fallbacks[0].Component != "daily_requirements" {
		t.Fatalf("unexpected snapshot fallback: %#v", snapshot.ModelUsage.Fallbacks)
	}
}

func TestWriteStepModelDiagnosticsPersistsPersonaFallbackEvents(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Maria"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), map[string]map[string]any{
		"Maria": {"maze": "the Ville:home:room:desk", "x": 10, "y": 11},
	})
	writePersonaFixture(t, storageRoot, "base-sim", "Maria")

	server, err := NewServer(storageRoot, tempRoot, "base-sim", "go-sim-step-diagnostics")
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	server.Models.RecordFallbackEvent("Maria", "hourly_schedule", "schema_mismatch")
	server.Models.RecordFallbackEvent("Maria", "daily_requirements", "invalid_json")

	if _, err := server.writeStepModelDiagnostics(); err != nil {
		t.Fatalf("writeStepModelDiagnostics: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(storageRoot, "go-sim-step-diagnostics", "diagnostics", "model", "0.json"))
	if err != nil {
		t.Fatalf("read diagnostics: %v", err)
	}
	var diagnostics model.StepModelDiagnostics
	if err := json.Unmarshal(data, &diagnostics); err != nil {
		t.Fatalf("decode diagnostics: %v", err)
	}
	if diagnostics.Step != 0 || diagnostics.CurrTime != "February 13, 2023, 00:00:00" {
		t.Fatalf("unexpected diagnostics header: %#v", diagnostics)
	}
	if len(diagnostics.Events) != 2 {
		t.Fatalf("expected two diagnostics events, got %#v", diagnostics.Events)
	}
	if diagnostics.Events[0].Persona != "Maria" || diagnostics.Events[0].Component != "daily_requirements" || diagnostics.Events[0].Reason != "invalid_json" {
		t.Fatalf("unexpected first diagnostics event: %#v", diagnostics.Events[0])
	}
	if diagnostics.Events[1].Persona != "Maria" || diagnostics.Events[1].Component != "hourly_schedule" || diagnostics.Events[1].Reason != "schema_mismatch" {
		t.Fatalf("unexpected second diagnostics event: %#v", diagnostics.Events[1])
	}
	if !diagnostics.CumulativeUsage.Degraded {
		t.Fatalf("expected degraded cumulative usage, got %#v", diagnostics.CumulativeUsage)
	}
	if pending := server.Models.DrainFallbackEvents(); len(pending) != 0 {
		t.Fatalf("expected diagnostics drain to clear pending events, got %#v", pending)
	}
}

func TestRunSingleStepResearchModeRejectsAndPersistsStatus(t *testing.T) {
	root := t.TempDir()
	storageRoot := filepath.Join(root, "storage")
	tempRoot := filepath.Join(root, "temp_storage")

	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "reverie"), 0o755); err != nil {
		t.Fatalf("mkdir reverie: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(storageRoot, "base-sim", "environment"), 0o755); err != nil {
		t.Fatalf("mkdir environment: %v", err)
	}
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}

	meta := map[string]any{
		"fork_sim_code": "base-sim",
		"start_date":    "February 13, 2023",
		"curr_time":     "February 13, 2023, 00:00:00",
		"sec_per_step":  10,
		"maze_name":     "the_ville",
		"persona_names": []string{"Maria"},
		"step":          0,
	}
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "reverie", "meta.json"), meta)
	writeFixtureJSON(t, filepath.Join(storageRoot, "base-sim", "environment", "0.json"), map[string]map[string]any{
		"Maria": {"maze": "the Ville:home:room:desk", "x": 10, "y": 11},
	})
	writePersonaFixture(t, storageRoot, "base-sim", "Maria")

	server, err := NewServerWithOptions(storageRoot, tempRoot, "base-sim", "research-sim", ServerOptions{
		RunMode: model.RunModeResearch,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	server.Models.RecordFallbackEvent("Maria", "daily_requirements", "invalid_json")

	err = server.RunSingleStep()
	violation, ok := err.(*model.RunPolicyViolation)
	if !ok {
		t.Fatalf("expected run policy violation, got %v", err)
	}
	if violation.Mode != model.RunModeResearch {
		t.Fatalf("unexpected violation mode: %#v", violation)
	}
	if server.Step != 1 {
		t.Fatalf("expected rejected run to persist completed step 1, got %d", server.Step)
	}

	metaData, err := os.ReadFile(filepath.Join(storageRoot, "research-sim", "reverie", "meta.json"))
	if err != nil {
		t.Fatalf("read updated meta: %v", err)
	}
	var updatedMeta map[string]any
	if err := json.Unmarshal(metaData, &updatedMeta); err != nil {
		t.Fatalf("decode updated meta: %v", err)
	}
	if updatedMeta["run_mode"] != model.RunModeResearch {
		t.Fatalf("expected research run mode in meta, got %#v", updatedMeta["run_mode"])
	}
	if updatedMeta["run_status"] != model.RunStatusDegradedRejected {
		t.Fatalf("expected degraded rejection status in meta, got %#v", updatedMeta["run_status"])
	}
	if updatedMeta["run_status_reason"] == "" {
		t.Fatalf("expected rejection reason in meta, got %#v", updatedMeta["run_status_reason"])
	}
	if _, err := os.Stat(filepath.Join(storageRoot, "research-sim", "diagnostics", "model", "0.json")); err != nil {
		t.Fatalf("expected diagnostics for rejected step: %v", err)
	}
}

func writePersonaFixture(t *testing.T, storageRoot, simCode, name string) {
	t.Helper()
	base := filepath.Join(storageRoot, simCode, "personas", name, "bootstrap_memory")
	if err := os.MkdirAll(filepath.Join(base, "associative_memory"), 0o755); err != nil {
		t.Fatalf("mkdir persona %s: %v", name, err)
	}
	writeFixtureJSON(t, filepath.Join(base, "spatial_memory.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(base, "associative_memory", "embeddings.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(base, "associative_memory", "nodes.json"), map[string]any{})
	writeFixtureJSON(t, filepath.Join(base, "associative_memory", "kw_strength.json"), map[string]any{
		"kw_strength_event":   map[string]int{},
		"kw_strength_thought": map[string]int{},
	})
	writeFixtureJSON(t, filepath.Join(base, "scratch.json"), map[string]any{
		"vision_r":                    8,
		"att_bandwidth":               8,
		"retention":                   8,
		"curr_time":                   "February 13, 2023, 00:00:00",
		"curr_tile":                   []int{10, 11},
		"daily_plan_req":              "open the cafe",
		"name":                        name,
		"first_name":                  name,
		"last_name":                   "Test",
		"age":                         25,
		"innate":                      "kind",
		"learned":                     "helpful",
		"currently":                   "working",
		"lifestyle":                   "normal",
		"living_area":                 "the Ville:home:room",
		"concept_forget":              100,
		"daily_reflection_time":       180,
		"daily_reflection_size":       5,
		"overlap_reflect_th":          4,
		"kw_strg_event_reflect_th":    10,
		"kw_strg_thought_reflect_th":  9,
		"recency_w":                   1,
		"relevance_w":                 1,
		"importance_w":                1,
		"recency_decay":               0.995,
		"importance_trigger_max":      250,
		"importance_trigger_curr":     250,
		"importance_ele_n":            0,
		"thought_count":               5,
		"daily_req":                   []string{},
		"f_daily_schedule":            [][]any{},
		"f_daily_schedule_hourly_org": [][]any{},
		"act_address":                 "the Ville:home:room:desk",
		"act_start_time":              "February 13, 2023, 00:00:00",
		"act_duration":                10,
		"act_description":             "working",
		"act_pronunciatio":            "💻",
		"act_event":                   []string{name, "work on", "laptop"},
		"act_obj_description":         "desk work",
		"act_obj_pronunciatio":        "💻",
		"act_obj_event":               []string{"desk", "use", name},
		"chatting_with":               nil,
		"chat":                        nil,
		"chatting_with_buffer":        map[string]int{},
		"chatting_end_time":           nil,
		"act_path_set":                false,
		"planned_path":                [][]int{},
	})
}

func writeFixtureJSON(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir fixture dir: %v", err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func assertFileEqual(t *testing.T, left, right string) {
	t.Helper()
	leftData, err := os.ReadFile(left)
	if err != nil {
		t.Fatalf("read %s: %v", left, err)
	}
	rightData, err := os.ReadFile(right)
	if err != nil {
		t.Fatalf("read %s: %v", right, err)
	}
	if string(leftData) != string(rightData) {
		t.Fatalf("files differ:\nleft=%s\nright=%s", left, right)
	}
}
