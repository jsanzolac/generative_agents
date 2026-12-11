package persona

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/modelclient"
	"generative_agents/backend_go/world"
)

type Persona struct {
	Name string
	SMem *memory.SpatialMemory
	AMem *memory.AssociativeMemory

	Scratch *memory.Scratch

	Models *modelclient.Client

	RecentConversationWith string
	RecentConversation     []model.ChatMessage
	RecentConversationEnd  time.Time
}

func New(name string) *Persona {
	return &Persona{
		Name:    name,
		SMem:    &memory.SpatialMemory{Tree: map[string]map[string]map[string][]string{}},
		AMem:    memory.NewAssociativeMemory(),
		Scratch: memory.NewScratch(name),
	}
}

func (p *Persona) embeddingFor(text string) []float64 {
	if text == "" {
		return nil
	}
	if embedding, ok := p.AMem.LookupEmbedding(text); ok {
		return embedding
	}
	if p.Models != nil && p.Models.Enabled() {
		ctx, cancel := context.WithTimeout(context.Background(), p.Models.RequestBudget())
		defer cancel()
		if embedding, err := p.Models.Embed(ctx, text); err == nil && len(embedding) > 0 {
			if p.Models.UsesDeterministicEmbeddings() {
				p.Models.RecordFallbackEvent(p.Name, "embedding", "deterministic_embedding")
			}
			p.AMem.StoreEmbedding(text, embedding)
			return embedding
		} else if err != nil {
			p.Models.RecordFallbackEvent(p.Name, "embedding", modelclient.ClassifyError(err))
			p.Models.RecordFallbackEvent(p.Name, "embedding", "deterministic_embedding_fallback")
		}
	}
	return p.AMem.EnsureEmbedding(text)
}

func (p *Persona) generateWithModel(component, systemPrompt, userPrompt string, temperature float64) (string, bool) {
	if p.Models == nil || !p.Models.Enabled() {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, component, "provider_unavailable")
		}
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.Models.RequestBudget())
	defer cancel()
	text, err := p.Models.Generate(ctx, modelclient.TextRequest{
		System:      systemPrompt,
		User:        userPrompt,
		Temperature: temperature,
	})
	if err != nil {
		p.Models.RecordFallbackEvent(p.Name, component, modelclient.ClassifyError(err))
		return "", false
	}
	if strings.TrimSpace(text) == "" {
		p.Models.RecordFallbackEvent(p.Name, component, "empty_response")
		return "", false
	}
	return text, true
}

func (p *Persona) Reflect() error {
	if p.Scratch.ImportanceTriggerCurr <= 0 && (len(p.AMem.SeqEvent)+len(p.AMem.SeqThought) > 0) {
		p.reflectImportantMemories()
		p.Scratch.ImportanceTriggerCurr = p.Scratch.ImportanceTriggerMax
		p.Scratch.ImportanceEleN = 0
	}
	if !p.RecentConversationEnd.IsZero() && p.RecentConversationEnd.Format("15:04:05") == p.Scratch.CurrTime.Format("15:04:05") {
		p.reflectConversation()
		p.RecentConversationWith = ""
		p.RecentConversation = nil
		p.RecentConversationEnd = time.Time{}
	}
	p.applyReflectionCarryover()
	return nil
}

func (p *Persona) RunCognition(snapshot *model.WorldSnapshot, maze *world.Maze) (model.TentativeAction, error) {
	perceived := p.Perceive(maze)
	retrieved := p.Retrieve(perceived)

	newDay := ""
	if p.Scratch.CurrTime.IsZero() {
		newDay = "First day"
	} else if p.Scratch.CurrTime.Format("Monday January 02") != snapshot.CurrTime.Format("Monday January 02") {
		newDay = "New day"
	}

	if p.Scratch.ChattingWith != "" && !p.Scratch.ChattingEndTime.IsZero() &&
		p.Scratch.ChattingEndTime.Format("15:04:05") == snapshot.CurrTime.Format("15:04:05") {
		p.RecentConversationWith = p.Scratch.ChattingWith
		p.RecentConversation = append([]model.ChatMessage(nil), p.Scratch.Chat...)
		p.RecentConversationEnd = p.Scratch.ChattingEndTime
	}
	p.Scratch.CurrTime = snapshot.CurrTime

	return p.BuildTentativeAction(snapshot, maze, PlanningState{
		NewDay:    newDay,
		Perceived: perceived,
		Retrieved: retrieved,
	}), nil
}

func (p *Persona) Execute(maze *world.Maze, personas map[string]*Persona, plan string) (model.TileCoord, string, string) {
	if strings.Contains(plan, "<random>") && len(p.Scratch.PlannedPath) == 0 {
		p.Scratch.ActPathSet = false
	}

	if maze != nil && !p.Scratch.ActPathSet {
		targetTiles := p.targetTilesForPlan(maze, personas, plan)
		targetTiles = p.filterOccupiedTargets(maze, personas, targetTiles)
		if len(targetTiles) > 4 {
			sort.Slice(targetTiles, func(i, j int) bool {
				left := tilePreferenceOrder(p.Scratch.CurrTile, targetTiles[i])
				right := tilePreferenceOrder(p.Scratch.CurrTile, targetTiles[j])
				switch {
				case left != right:
					return left < right
				case targetTiles[i].X != targetTiles[j].X:
					return targetTiles[i].X < targetTiles[j].X
				default:
					return targetTiles[i].Y < targetTiles[j].Y
				}
			})
			targetTiles = targetTiles[:4]
		}

		if len(targetTiles) > 0 && p.Scratch.CurrTile != nil {
			bestPath := []model.TileCoord(nil)
			for _, target := range targetTiles {
				path := maze.FindPath(*p.Scratch.CurrTile, target)
				if len(bestPath) == 0 || len(path) < len(bestPath) {
					bestPath = path
				}
			}
			if len(bestPath) > 1 {
				p.Scratch.PlannedPath = append([]model.TileCoord(nil), bestPath[1:]...)
			} else {
				p.Scratch.PlannedPath = nil
			}
			p.Scratch.ActPathSet = true
		}
	}

	if p.Scratch.CurrTile == nil {
		return model.TileCoord{}, p.Scratch.ActPronunciatio, p.Scratch.ActDescription
	}

	ret := *p.Scratch.CurrTile
	if len(p.Scratch.PlannedPath) > 0 {
		ret = p.Scratch.PlannedPath[0]
		p.Scratch.PlannedPath = p.Scratch.PlannedPath[1:]
	}

	desc := p.Scratch.ActDescription
	if desc == "" {
		desc = "idle"
	}
	if p.Scratch.ActAddress != "" {
		desc += " @ " + p.Scratch.ActAddress
	}
	return ret, p.Scratch.ActPronunciatio, desc
}

func (p *Persona) targetTilesForPlan(maze *world.Maze, personas map[string]*Persona, plan string) []model.TileCoord {
	if p.Scratch.CurrTile == nil {
		return nil
	}

	switch {
	case strings.Contains(plan, "<persona>"):
		targetName := strings.TrimSpace(strings.Split(plan, "<persona>")[1])
		targetPersona, ok := personas[targetName]
		if !ok || targetPersona.Scratch.CurrTile == nil {
			return []model.TileCoord{*p.Scratch.CurrTile}
		}
		potentialPath := maze.FindPath(*p.Scratch.CurrTile, *targetPersona.Scratch.CurrTile)
		switch len(potentialPath) {
		case 0:
			return []model.TileCoord{*p.Scratch.CurrTile}
		case 1, 2:
			return []model.TileCoord{potentialPath[0]}
		default:
			mid := len(potentialPath) / 2
			a := potentialPath[mid]
			bIndex := mid + 1
			if bIndex >= len(potentialPath) {
				bIndex = len(potentialPath) - 1
			}
			b := potentialPath[bIndex]
			pathA := maze.FindPath(*p.Scratch.CurrTile, a)
			pathB := maze.FindPath(*p.Scratch.CurrTile, b)
			if len(pathA) <= len(pathB) {
				return []model.TileCoord{a}
			}
			return []model.TileCoord{b}
		}
	case strings.Contains(plan, "<waiting>"):
		parts := strings.Fields(plan)
		if len(parts) >= 3 {
			x, errX := strconv.Atoi(parts[1])
			y, errY := strconv.Atoi(parts[2])
			if errX == nil && errY == nil {
				return []model.TileCoord{{X: x, Y: y}}
			}
		}
	case strings.Contains(plan, "<random>"):
		base := strings.TrimSuffix(plan, ":<random>")
		if tiles := resolveAddressTiles(maze, base); len(tiles) > 0 {
			return tiles
		}
	default:
		if tiles := resolveAddressTiles(maze, plan); len(tiles) > 0 {
			return tiles
		}
	}

	return []model.TileCoord{*p.Scratch.CurrTile}
}

func (p *Persona) filterOccupiedTargets(maze *world.Maze, personas map[string]*Persona, targets []model.TileCoord) []model.TileCoord {
	personaNames := map[string]struct{}{}
	for name := range personas {
		personaNames[name] = struct{}{}
	}

	filtered := make([]model.TileCoord, 0, len(targets))
	for _, target := range targets {
		occupied := false
		for event := range maze.AccessTile(target).Events {
			if _, ok := personaNames[event.Subject]; ok {
				occupied = true
				break
			}
		}
		if !occupied {
			filtered = append(filtered, target)
		}
	}
	if len(filtered) == 0 {
		return targets
	}
	return filtered
}

func resolveAddressTiles(maze *world.Maze, plan string) []model.TileCoord {
	if tiles, ok := maze.AddressTiles[plan]; ok {
		return append([]model.TileCoord(nil), tiles...)
	}
	planLower := strings.ToLower(plan)
	matches := make([]string, 0, len(maze.AddressTiles))
	for key, tiles := range maze.AddressTiles {
		keyLower := strings.ToLower(key)
		if strings.Contains(planLower, keyLower) || strings.Contains(keyLower, planLower) {
			_ = tiles
			matches = append(matches, key)
		}
	}
	sort.Strings(matches)
	if len(matches) > 0 {
		return append([]model.TileCoord(nil), maze.AddressTiles[matches[0]]...)
	}
	return nil
}

func tilePreferenceOrder(curr *model.TileCoord, target model.TileCoord) int {
	if curr == nil {
		return 0
	}
	dx := curr.X - target.X
	if dx < 0 {
		dx = -dx
	}
	dy := curr.Y - target.Y
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}
