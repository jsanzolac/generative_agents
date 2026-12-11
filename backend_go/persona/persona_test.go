package persona

import (
	"testing"

	"generative_agents/backend_go/model"
	"generative_agents/backend_go/world"
)

func TestExecuteSelectsNearestTargetsDeterministicallyWhenManyTilesMatch(t *testing.T) {
	p := New("Maria")
	p.Scratch.CurrTile = &model.TileCoord{X: 0, Y: 0}
	p.Scratch.ActDescription = "walking"

	row := make([]world.Tile, 10)
	for i := range row {
		row[i] = world.Tile{World: "the Ville", Sector: "park", Arena: "square", Events: map[model.Event]struct{}{}}
	}
	maze := &world.Maze{
		Width:         10,
		Height:        1,
		Tiles:         [][]world.Tile{row},
		CollisionMaze: [][]int{{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		AddressTiles: map[string][]model.TileCoord{
			"target": {
				{X: 9, Y: 0},
				{X: 4, Y: 0},
				{X: 2, Y: 0},
				{X: 7, Y: 0},
				{X: 1, Y: 0},
				{X: 3, Y: 0},
			},
		},
	}

	nextTile, _, _ := p.Execute(maze, nil, "target")
	if nextTile != (model.TileCoord{X: 1, Y: 0}) {
		t.Fatalf("expected nearest deterministic tile, got %#v", nextTile)
	}
	if len(p.Scratch.PlannedPath) != 0 {
		t.Fatalf("expected one-step path to be consumed, got %#v", p.Scratch.PlannedPath)
	}
}
