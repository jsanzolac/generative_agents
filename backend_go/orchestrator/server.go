package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	simio "generative_agents/backend_go/io"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/modelclient"
	"generative_agents/backend_go/persona"
	"generative_agents/backend_go/world"
)

type ServerOptions struct {
	MaxCognitionWorkers int
	ModelConfig         modelclient.Config
	RunMode             string
}

func DefaultServerOptions() ServerOptions {
	return ServerOptions{
		MaxCognitionWorkers: 0,
		ModelConfig:         modelclient.ConfigFromEnv(),
		RunMode:             model.RunModeStandard,
	}
}

type Server struct {
	StorageRoot string
	TempRoot    string
	SimCode     string
	ForkSimCode string
	SimFolder   string

	StartTime       time.Time
	CurrTime        time.Time
	SecPerStep      int
	MazeName        string
	Step            int
	RunMode         string
	RunStatus       string
	RunStatusReason string

	PersonaNames        []string
	Personas            map[string]*persona.Persona
	PersonasTile        map[string]model.TileCoord
	Maze                *world.Maze
	GameObjCleanup      map[model.Event]model.TileCoord
	MaxCognitionWorkers int
	Models              *modelclient.Client

	Frontend simio.FrontendClient
}

func NewServer(storageRoot, tempRoot, forkSimCode, simCode string) (*Server, error) {
	return NewServerWithOptions(storageRoot, tempRoot, forkSimCode, simCode, DefaultServerOptions())
}

func NewServerWithOptions(storageRoot, tempRoot, forkSimCode, simCode string, options ServerOptions) (*Server, error) {
	simFolder, err := simio.EnsureSimulationFork(storageRoot, forkSimCode, simCode)
	if err != nil {
		return nil, err
	}

	meta, err := simio.LoadMeta(simFolder)
	if err != nil {
		return nil, err
	}
	startTime, err := meta.ParsedStartDate()
	if err != nil {
		return nil, err
	}
	currTime, err := meta.ParsedCurrTime()
	if err != nil {
		return nil, err
	}
	maze, err := world.LoadMaze(resolveAssetsRoot(storageRoot), meta.MazeName)
	if err != nil {
		return nil, err
	}
	models, err := modelclient.New(options.ModelConfig)
	if err != nil {
		return nil, err
	}
	models.LoadSummary(meta.ModelUsage)
	runMode := options.RunMode
	if strings.TrimSpace(runMode) == "" {
		runMode = meta.RunMode
	}
	cacheFallbackRecorded := summaryHasFallback(meta.ModelUsage, "embedding", "deterministic_embedding_cache")
	cacheFallbackEligible := !summaryHasModelActivity(meta.ModelUsage)

	envPath := filepath.Join(simFolder, "environment", fmt.Sprintf("%d.json", meta.Step))
	frontend := simio.NewFrontendClient()
	envState, err := frontend.ReadEnvironment(envPath)
	if err != nil {
		if os.IsNotExist(err) && meta.Step > 0 {
			envPath = filepath.Join(simFolder, "environment", fmt.Sprintf("%d.json", meta.Step-1))
			envState, err = frontend.ReadEnvironment(envPath)
		}
		if err != nil {
			return nil, err
		}
	}

	personas := make(map[string]*persona.Persona, len(meta.PersonaNames))
	personasTile := make(map[string]model.TileCoord, len(meta.PersonaNames))
	for _, name := range meta.PersonaNames {
		p, err := simio.LoadPersona(filepath.Join(simFolder, "personas", name), name)
		if err != nil {
			return nil, err
		}

		if pos, ok := envState[name]; ok {
			tile := model.TileCoord{X: pos.X, Y: pos.Y}
			p.Scratch.CurrTile = &tile
			personasTile[name] = tile
			maze.AddEvent(p.Scratch.CurrentEventAndDesc(), tile)
		}
		p.Models = models
		if cacheFallbackEligible && !cacheFallbackRecorded && p.AMem != nil && p.AMem.HasDeterministicEmbeddings() {
			models.RecordFallbackEvent(name, "embedding", "deterministic_embedding_cache")
		}
		personas[name] = p
	}

	server := &Server{
		StorageRoot:         storageRoot,
		TempRoot:            tempRoot,
		SimCode:             simCode,
		ForkSimCode:         meta.ForkSimCode,
		SimFolder:           simFolder,
		StartTime:           startTime,
		CurrTime:            currTime,
		SecPerStep:          meta.SecPerStep,
		MazeName:            meta.MazeName,
		Step:                meta.Step,
		RunMode:             model.NormalizeRunMode(runMode),
		RunStatus:           meta.RunStatus,
		RunStatusReason:     meta.RunStatusReason,
		PersonaNames:        meta.PersonaNames,
		Personas:            personas,
		PersonasTile:        personasTile,
		Maze:                maze,
		GameObjCleanup:      map[model.Event]model.TileCoord{},
		MaxCognitionWorkers: options.MaxCognitionWorkers,
		Models:              models,
		Frontend:            frontend,
	}
	if server.RunStatus == "" {
		server.RunStatus = model.RunStatusReady
	}

	if err := server.signalFrontend(); err != nil {
		return nil, err
	}
	return server, nil
}

func (s *Server) RunSteps(steps int) error {
	for i := 0; i < steps; i++ {
		if err := s.RunSingleStep(); err != nil {
			return err
		}
	}
	return s.Save()
}

func (s *Server) RunSingleStep() error {
	snapshot, err := s.PhaseFreeze()
	if err != nil {
		return err
	}
	tentatives, err := s.PhaseCognition(snapshot)
	if err != nil {
		return err
	}
	if err := s.PhaseFinalize(snapshot, tentatives); err != nil {
		return err
	}
	diagnostics, err := s.writeStepModelDiagnostics()
	if err != nil {
		return err
	}

	s.Step++
	s.CurrTime = s.CurrTime.Add(time.Duration(s.SecPerStep) * time.Second)
	if reasons := s.researchPolicyViolationReasons(diagnostics); len(reasons) > 0 {
		s.RunStatus = model.RunStatusDegradedRejected
		s.RunStatusReason = strings.Join(reasons, "; ")
		if err := s.Save(); err != nil {
			return err
		}
		if err := s.signalFrontend(); err != nil {
			return err
		}
		return &model.RunPolicyViolation{
			Mode:    s.RunMode,
			Step:    s.Step,
			Reasons: reasons,
		}
	}

	s.RunStatus = model.RunStatusReady
	s.RunStatusReason = ""
	if err := s.Save(); err != nil {
		return err
	}
	return s.signalFrontend()
}

func (s *Server) PhaseFreeze() (*model.WorldSnapshot, error) {
	envPath := filepath.Join(s.SimFolder, "environment", fmt.Sprintf("%d.json", s.Step))
	envState, err := s.Frontend.ReadEnvironment(envPath)
	if err != nil {
		if os.IsNotExist(err) {
			envState = s.syntheticEnvironmentState()
		} else {
			return nil, err
		}
	}

	for event, tile := range s.GameObjCleanup {
		s.Maze.TurnEventIdle(event, tile)
	}
	s.GameObjCleanup = map[model.Event]model.TileCoord{}

	for _, name := range s.PersonaNames {
		if pos, ok := envState[name]; ok {
			currTile := s.PersonasTile[name]
			tile := model.TileCoord{X: pos.X, Y: pos.Y}
			s.PersonasTile[name] = tile
			s.Personas[name].Scratch.CurrTile = &tile
			s.Maze.RemoveSubjectEvents(s.Personas[name].Name, currTile)
			s.Maze.AddEvent(s.Personas[name].Scratch.CurrentEventAndDesc(), tile)
			if len(s.Personas[name].Scratch.PlannedPath) == 0 {
				currObj := s.Personas[name].Scratch.CurrentObjectEventAndDesc()
				if currObj.Subject != "" {
					s.GameObjCleanup[currObj] = tile
					s.Maze.AddEvent(currObj, tile)
					s.Maze.RemoveEvent(model.Event{Subject: currObj.Subject}, tile)
				}
			}
		}
	}

	for _, p := range s.Personas {
		for target, count := range p.Scratch.ChattingWithBuffer {
			if target != p.Scratch.ChattingWith {
				p.Scratch.ChattingWithBuffer[target] = count - 1
			}
		}
	}

	agents := make(map[string]model.AgentPublicState, len(s.Personas))
	for name, p := range s.Personas {
		agents[name] = p.Scratch.Snapshot()
	}

	return world.BuildSnapshot(s.Step, s.CurrTime, s.Maze.Snapshot(), agents), nil
}

func (s *Server) PhaseCognition(snapshot *model.WorldSnapshot) ([]model.TentativeAction, error) {
	results := make([]model.TentativeAction, len(s.PersonaNames))
	errs := make([]error, len(s.PersonaNames))

	workerCount := s.MaxCognitionWorkers
	if workerCount <= 0 || workerCount > len(s.PersonaNames) {
		workerCount = len(s.PersonaNames)
	}
	sem := make(chan struct{}, workerCount)
	var wg sync.WaitGroup
	wg.Add(len(s.PersonaNames))
	for idx, name := range s.PersonaNames {
		idx := idx
		name := name
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			tentative, err := s.Personas[name].RunCognition(snapshot, s.Maze)
			if err != nil {
				errs[idx] = err
				return
			}
			results[idx] = tentative
		}()
	}
	wg.Wait()

	for idx, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("phase cognition persona %q: %w", s.PersonaNames[idx], err)
		}
	}
	return results, nil
}

func (s *Server) PhaseFinalize(snapshot *model.WorldSnapshot, tentatives []model.TentativeAction) error {
	orc := New(s.Personas)
	pairs := orc.ResolveConversations(snapshot, tentatives)
	overrides := orc.BuildChatOverrides(snapshot, pairs)
	finals := orc.ChooseFinalActions(tentatives, overrides)
	if err := orc.CommitFinalActions(finals); err != nil {
		return err
	}

	for _, name := range s.PersonaNames {
		if err := s.Personas[name].Reflect(); err != nil {
			return err
		}
	}
	orc.CleanupNonChatAgents()
	if err := s.writeStateSnapshot(); err != nil {
		return err
	}

	payload := model.MovementPayload{
		Persona: make(map[string]model.PersonaMovement, len(s.Personas)),
		Meta: model.MetaInfo{
			CurrTime: s.CurrTime.Format("January 02, 2006, 15:04:05"),
		},
	}
	nextEnvironment := make(map[string]model.EnvironmentPosition, len(s.Personas))
	for _, name := range s.sortedPersonaNames() {
		tile, emoji, desc := s.Personas[name].Execute(s.Maze, s.Personas, s.Personas[name].Scratch.ActAddress)
		payload.Persona[name] = model.NewPersonaMovement(tile, emoji, desc, s.Personas[name].Scratch.Chat)
		nextEnvironment[name] = model.EnvironmentPosition{
			Maze: s.MazeName,
			X:    tile.X,
			Y:    tile.Y,
		}
	}

	movementPath := filepath.Join(s.SimFolder, "movement", fmt.Sprintf("%d.json", s.Step))
	if err := s.Frontend.WriteMovement(movementPath, payload); err != nil {
		return err
	}
	nextEnvPath := filepath.Join(s.SimFolder, "environment", fmt.Sprintf("%d.json", s.Step+1))
	return s.Frontend.WriteEnvironment(nextEnvPath, nextEnvironment)
}

func (s *Server) writeStateSnapshot() error {
	snapshot := model.StateSnapshot{
		Step:       s.Step,
		CurrTime:   s.CurrTime.Format("January 02, 2006, 15:04:05"),
		Personas:   make(map[string]model.PersonaStateSummary, len(s.Personas)),
		ModelUsage: s.ModelUsageSummary(),
	}
	for _, name := range s.sortedPersonaNames() {
		snapshot.Personas[name] = s.Personas[name].StateSummary()
	}
	path := filepath.Join(s.SimFolder, "state", fmt.Sprintf("%d.json", s.Step))
	return simio.SaveStateSnapshot(path, snapshot)
}

func (s *Server) writeStepModelDiagnostics() (model.StepModelDiagnostics, error) {
	diagnostics := model.StepModelDiagnostics{
		Step:            s.Step,
		CurrTime:        s.CurrTime.Format("January 02, 2006, 15:04:05"),
		Events:          nil,
		CumulativeUsage: s.ModelUsageSummary(),
	}
	if s.Models != nil {
		events := s.Models.DrainFallbackEvents()
		for idx := range events {
			events[idx].Step = s.Step
			events[idx].CurrTime = diagnostics.CurrTime
		}
		diagnostics.Events = events
	}
	path := filepath.Join(s.SimFolder, "diagnostics", "model", fmt.Sprintf("%d.json", s.Step))
	return diagnostics, simio.WriteJSON(path, diagnostics)
}

func (s *Server) researchPolicyViolationReasons(diagnostics model.StepModelDiagnostics) []string {
	if model.NormalizeRunMode(s.RunMode) != model.RunModeResearch {
		return nil
	}

	reasons := []string{}
	seen := map[string]bool{}
	addReason := func(reason string) {
		if reason == "" || seen[reason] {
			return
		}
		seen[reason] = true
		reasons = append(reasons, reason)
	}

	for _, event := range diagnostics.Events {
		switch {
		case model.IsPlannerCriticalComponent(event.Component):
			addReason(fmt.Sprintf("planner fallback %s/%s/%s", event.Persona, event.Component, event.Reason))
		case event.Component == "embedding" && strings.HasPrefix(event.Reason, "deterministic_"):
			addReason(fmt.Sprintf("deterministic embeddings active for %s", event.Persona))
		}
	}

	if diagnostics.CumulativeUsage.EmbeddingMode == "deterministic" || diagnostics.CumulativeUsage.EmbeddingMode == "mixed" {
		addReason(fmt.Sprintf("embedding mode is %s", diagnostics.CumulativeUsage.EmbeddingMode))
	}

	return reasons
}

func (s *Server) ModelUsageSummary() model.ModelUsageSummary {
	if s == nil || s.Models == nil {
		return model.ModelUsageSummary{}
	}
	return s.Models.Summary()
}

func (s *Server) Save() error {
	meta := simio.SimulationMeta{
		ForkSimCode:     s.ForkSimCode,
		StartDate:       s.StartTime.Format("January 02, 2006"),
		CurrTime:        s.CurrTime.Format("January 02, 2006, 15:04:05"),
		SecPerStep:      s.SecPerStep,
		MazeName:        s.MazeName,
		PersonaNames:    s.PersonaNames,
		Step:            s.Step,
		RunMode:         s.RunMode,
		RunStatus:       s.RunStatus,
		RunStatusReason: s.RunStatusReason,
		ModelUsage:      s.ModelUsageSummary(),
	}
	if err := simio.SaveMeta(s.SimFolder, meta); err != nil {
		return err
	}
	for _, name := range s.PersonaNames {
		if err := simio.SavePersona(filepath.Join(s.SimFolder, "personas", name), s.Personas[name]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) signalFrontend() error {
	if err := s.Frontend.WriteCurrentSimCode(filepath.Join(s.TempRoot, "curr_sim_code.json"), s.SimCode); err != nil {
		return err
	}
	return s.Frontend.WriteCurrentStep(filepath.Join(s.TempRoot, "curr_step.json"), s.Step)
}

func (s *Server) sortedPersonaNames() []string {
	names := append([]string(nil), s.PersonaNames...)
	sort.Strings(names)
	return names
}

func (s *Server) syntheticEnvironmentState() map[string]model.EnvironmentPosition {
	positions := make(map[string]model.EnvironmentPosition, len(s.PersonasTile))
	for name, tile := range s.PersonasTile {
		positions[name] = model.EnvironmentPosition{
			Maze: s.MazeName,
			X:    tile.X,
			Y:    tile.Y,
		}
	}
	return positions
}

func resolveAssetsRoot(storageRoot string) string {
	candidate := filepath.Join(filepath.Dir(storageRoot), "static_dirs", "assets")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}

	cwd, err := os.Getwd()
	if err == nil {
		for dir := cwd; ; dir = filepath.Dir(dir) {
			fallback := filepath.Join(dir, "environment", "frontend_server", "static_dirs", "assets")
			if _, statErr := os.Stat(fallback); statErr == nil {
				return fallback
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return candidate
}

func summaryHasFallback(summary model.ModelUsageSummary, component, reason string) bool {
	for _, item := range summary.Fallbacks {
		if item.Component == component && item.Reason == reason && item.Count > 0 {
			return true
		}
	}
	return false
}

func summaryHasModelActivity(summary model.ModelUsageSummary) bool {
	if summary.GenerateRequests > 0 || summary.EmbeddingRequests > 0 {
		return true
	}
	for _, item := range summary.Fallbacks {
		if item.Count > 0 {
			return true
		}
	}
	return false
}
