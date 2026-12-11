package persona

import (
	"testing"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/world"
)

func TestRunCognitionPerceivesAndStoresNewEvent(t *testing.T) {
	p := New("Maria")
	now := time.Date(2023, 2, 13, 9, 0, 0, 0, time.UTC)
	tile := model.TileCoord{X: 0, Y: 0}
	p.Scratch.CurrTile = &tile
	p.Scratch.CurrTime = now
	p.Scratch.VisionR = 4
	p.Scratch.AttBandwidth = 3
	p.Scratch.Retention = 5

	maze := &world.Maze{
		Width:  2,
		Height: 2,
		Tiles: [][]world.Tile{{
			{
				World:      "the Ville",
				Sector:     "park",
				Arena:      "square",
				GameObject: "bench",
				Events: map[model.Event]struct{}{
					{Subject: "the Ville:park:square:bench", Predicate: "is", Object: "occupied", Desc: "occupied"}: {},
				},
			},
			{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
		}, {
			{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
			{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
		}},
		AddressTiles:  map[string][]model.TileCoord{},
		CollisionMaze: [][]int{{0, 0}, {0, 0}},
	}

	tentative, err := p.RunCognition(&model.WorldSnapshot{CurrTime: now}, maze)
	if err != nil {
		t.Fatalf("run cognition: %v", err)
	}

	if len(p.AMem.SeqEvent) != 1 {
		t.Fatalf("expected 1 stored event, got %d", len(p.AMem.SeqEvent))
	}
	if got := p.AMem.SeqEvent[0].Description; got != "bench is occupied" {
		t.Fatalf("unexpected event description: %q", got)
	}
	if len(p.SMem.Tree["the Ville"]["park"]["square"]) != 1 {
		t.Fatalf("expected spatial memory to remember bench, got %#v", p.SMem.Tree)
	}
	if tentative.PersonaName != "Maria" {
		t.Fatalf("unexpected tentative action: %#v", tentative)
	}
}

func TestRankRelevantNodesPrioritizesRelevanceImportanceAndRecency(t *testing.T) {
	p := New("Maria")
	now := time.Date(2023, 2, 13, 9, 0, 0, 0, time.UTC)
	p.Scratch.CurrTime = now
	p.Scratch.RecencyW = 1
	p.Scratch.RelevanceW = 1
	p.Scratch.ImportanceW = 1

	focal := "physics coursework"
	match := p.AMem.AddThought(
		now.Add(-2*time.Hour),
		nil,
		"Maria",
		"study",
		"coursework",
		"Maria is thinking about physics coursework",
		[]string{"maria", "physics", "coursework"},
		5,
		focal,
		p.AMem.EnsureEmbedding(focal),
		nil,
	)
	weaker := p.AMem.AddThought(
		now.Add(-time.Hour),
		nil,
		"Maria",
		"remember",
		"breakfast",
		"Maria is remembering breakfast",
		[]string{"maria", "breakfast"},
		10,
		"breakfast",
		p.AMem.EnsureEmbedding("breakfast"),
		nil,
	)
	recent := p.AMem.AddThought(
		now.Add(-30*time.Minute),
		nil,
		"Maria",
		"remember",
		"walk",
		"Maria is remembering a walk",
		[]string{"maria", "walk"},
		2,
		"walk in town",
		p.AMem.EnsureEmbedding("walk in town"),
		nil,
	)

	match.LastAccessed = now.Add(-3 * time.Hour)
	weaker.LastAccessed = now.Add(-10 * time.Minute)
	recent.LastAccessed = now.Add(-5 * time.Minute)

	ranked := p.rankRelevantNodes([]*memory.ConceptNode{recent, weaker, match}, focal, 3)
	if len(ranked) != 3 {
		t.Fatalf("expected 3 ranked nodes, got %d", len(ranked))
	}
	if ranked[0].NodeID != match.NodeID {
		t.Fatalf("expected most relevant node first, got %s", ranked[0].NodeID)
	}
	if !ranked[0].LastAccessed.Equal(now) {
		t.Fatalf("expected ranked node last_accessed to update to current time")
	}
}

func TestPerceiveUsesDeterministicEventTieBreaks(t *testing.T) {
	p := New("Maria")
	now := time.Date(2023, 2, 13, 9, 0, 0, 0, time.UTC)
	tile := model.TileCoord{X: 1, Y: 1}
	p.Scratch.CurrTile = &tile
	p.Scratch.CurrTime = now
	p.Scratch.VisionR = 2
	p.Scratch.AttBandwidth = 1
	p.Scratch.Retention = 5

	maze := &world.Maze{
		Width:  3,
		Height: 3,
		Tiles: [][]world.Tile{
			{
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{
					{Subject: "alpha bench", Predicate: "is", Object: "occupied", Desc: "occupied"}: {},
				}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
			},
			{
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{
					{Subject: "beta bench", Predicate: "is", Object: "occupied", Desc: "occupied"}: {},
				}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
			},
			{
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
				{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}},
			},
		},
		AddressTiles:  map[string][]model.TileCoord{},
		CollisionMaze: [][]int{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}},
	}

	perceived := p.Perceive(maze)
	if len(perceived) != 1 {
		t.Fatalf("expected one perceived event, got %#v", perceived)
	}
	if perceived[0].Subject != "alpha bench" {
		t.Fatalf("expected lexical tie-break to prefer alpha bench, got %#v", perceived[0])
	}
}
