package world

import (
	"os"
	"path/filepath"
	"testing"

	"generative_agents/backend_go/model"
)

func TestLoadMazeAndFindPath(t *testing.T) {
	assetsRoot, err := findAssetsRoot()
	if err != nil {
		t.Fatalf("resolve assets root: %v", err)
	}

	maze, err := LoadMaze(assetsRoot, "the_ville")
	if err != nil {
		t.Fatalf("load maze: %v", err)
	}

	if maze.Width == 0 || maze.Height == 0 {
		t.Fatalf("unexpected empty maze dimensions: %dx%d", maze.Width, maze.Height)
	}

	start := model.TileCoord{X: 10, Y: 10}
	end := model.TileCoord{X: 11, Y: 10}
	path := maze.FindPath(start, end)
	if len(path) == 0 {
		t.Fatalf("expected a path from %#v to %#v", start, end)
	}
	if path[0] != start || path[len(path)-1] != end {
		t.Fatalf("unexpected path endpoints: %#v", path)
	}
}

func findAssetsRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "environment", "frontend_server", "static_dirs", "assets")
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", os.ErrNotExist
}
