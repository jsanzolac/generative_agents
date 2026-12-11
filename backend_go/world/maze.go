package world

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"generative_agents/backend_go/model"
)

const collisionBlockID = 32125

type Tile struct {
	World            string
	Sector           string
	Arena            string
	GameObject       string
	SpawningLocation string
	Collision        bool
	Events           map[model.Event]struct{}
}

type Maze struct {
	Name              string
	Width             int
	Height            int
	SquareTileSize    int
	SpecialConstraint string
	CollisionMaze     [][]int
	Tiles             [][]Tile
	AddressTiles      map[string][]model.TileCoord
}

type mazeMeta struct {
	MazeWidth         int    `json:"maze_width"`
	MazeHeight        int    `json:"maze_height"`
	SqTileSize        int    `json:"sq_tile_size"`
	SpecialConstraint string `json:"special_constraint"`
}

func LoadMaze(assetsRoot, mazeName string) (*Maze, error) {
	matrixRoot := filepath.Join(assetsRoot, mazeName, "matrix")

	metaFile, err := os.ReadFile(filepath.Join(matrixRoot, "maze_meta_info.json"))
	if err != nil {
		return nil, err
	}
	var meta mazeMeta
	if err := json.Unmarshal(metaFile, &meta); err != nil {
		return nil, err
	}

	worldRows, err := readCSVRows(filepath.Join(matrixRoot, "special_blocks", "world_blocks.csv"))
	if err != nil {
		return nil, err
	}
	if len(worldRows) == 0 || len(worldRows[0]) == 0 {
		return nil, fmt.Errorf("world blocks csv is empty")
	}
	worldName := worldRows[0][len(worldRows[0])-1]

	sectorBlocks, err := loadBlockMap(filepath.Join(matrixRoot, "special_blocks", "sector_blocks.csv"))
	if err != nil {
		return nil, err
	}
	arenaBlocks, err := loadBlockMap(filepath.Join(matrixRoot, "special_blocks", "arena_blocks.csv"))
	if err != nil {
		return nil, err
	}
	gameObjectBlocks, err := loadBlockMap(filepath.Join(matrixRoot, "special_blocks", "game_object_blocks.csv"))
	if err != nil {
		return nil, err
	}
	spawnBlocks, err := loadBlockMap(filepath.Join(matrixRoot, "special_blocks", "spawning_location_blocks.csv"))
	if err != nil {
		return nil, err
	}

	collisionRaw, err := readFlatCSV(filepath.Join(matrixRoot, "maze", "collision_maze.csv"))
	if err != nil {
		return nil, err
	}
	sectorRaw, err := readFlatCSV(filepath.Join(matrixRoot, "maze", "sector_maze.csv"))
	if err != nil {
		return nil, err
	}
	arenaRaw, err := readFlatCSV(filepath.Join(matrixRoot, "maze", "arena_maze.csv"))
	if err != nil {
		return nil, err
	}
	gameObjectRaw, err := readFlatCSV(filepath.Join(matrixRoot, "maze", "game_object_maze.csv"))
	if err != nil {
		return nil, err
	}
	spawnRaw, err := readFlatCSV(filepath.Join(matrixRoot, "maze", "spawning_location_maze.csv"))
	if err != nil {
		return nil, err
	}

	collisionMaze := chunkInts(collisionRaw, meta.MazeWidth)
	sectorMaze := chunkInts(sectorRaw, meta.MazeWidth)
	arenaMaze := chunkInts(arenaRaw, meta.MazeWidth)
	gameObjectMaze := chunkInts(gameObjectRaw, meta.MazeWidth)
	spawnMaze := chunkInts(spawnRaw, meta.MazeWidth)

	maze := &Maze{
		Name:              mazeName,
		Width:             meta.MazeWidth,
		Height:            meta.MazeHeight,
		SquareTileSize:    meta.SqTileSize,
		SpecialConstraint: meta.SpecialConstraint,
		CollisionMaze:     collisionMaze,
		Tiles:             make([][]Tile, meta.MazeHeight),
	}

	addressSets := map[string]map[model.TileCoord]struct{}{}
	for y := 0; y < meta.MazeHeight; y++ {
		row := make([]Tile, meta.MazeWidth)
		for x := 0; x < meta.MazeWidth; x++ {
			tile := Tile{
				World:            worldName,
				Sector:           sectorBlocks[sectorMaze[y][x]],
				Arena:            arenaBlocks[arenaMaze[y][x]],
				GameObject:       gameObjectBlocks[gameObjectMaze[y][x]],
				SpawningLocation: spawnBlocks[spawnMaze[y][x]],
				Collision:        collisionMaze[y][x] != 0,
				Events:           map[model.Event]struct{}{},
			}

			if tile.GameObject != "" {
				objName := strings.Join([]string{tile.World, tile.Sector, tile.Arena, tile.GameObject}, ":")
				tile.Events[model.Event{Subject: objName}] = struct{}{}
			}

			row[x] = tile

			addresses := make([]string, 0, 4)
			if tile.Sector != "" {
				addresses = append(addresses, fmt.Sprintf("%s:%s", tile.World, tile.Sector))
			}
			if tile.Arena != "" {
				addresses = append(addresses, fmt.Sprintf("%s:%s:%s", tile.World, tile.Sector, tile.Arena))
			}
			if tile.GameObject != "" {
				addresses = append(addresses, fmt.Sprintf("%s:%s:%s:%s", tile.World, tile.Sector, tile.Arena, tile.GameObject))
			}
			if tile.SpawningLocation != "" {
				addresses = append(addresses, "<spawn_loc>"+tile.SpawningLocation)
			}
			coord := model.TileCoord{X: x, Y: y}
			for _, address := range addresses {
				if _, ok := addressSets[address]; !ok {
					addressSets[address] = map[model.TileCoord]struct{}{}
				}
				addressSets[address][coord] = struct{}{}
			}
		}
		maze.Tiles[y] = row
	}

	maze.AddressTiles = make(map[string][]model.TileCoord, len(addressSets))
	for address, coords := range addressSets {
		tiles := make([]model.TileCoord, 0, len(coords))
		for coord := range coords {
			tiles = append(tiles, coord)
		}
		sortTileCoords(tiles)
		maze.AddressTiles[address] = tiles
	}

	return maze, nil
}

func (m *Maze) AccessTile(tile model.TileCoord) *Tile {
	return &m.Tiles[tile.Y][tile.X]
}

func (m *Maze) GetTilePath(tile model.TileCoord, level string) string {
	t := m.AccessTile(tile)
	path := t.World
	if level == "world" {
		return path
	}
	path += ":" + t.Sector
	if level == "sector" {
		return path
	}
	path += ":" + t.Arena
	if level == "arena" {
		return path
	}
	path += ":" + t.GameObject
	return path
}

func (m *Maze) GetNearbyTiles(tile model.TileCoord, visionR int) []model.TileCoord {
	left := 0
	if tile.X-visionR > left {
		left = tile.X - visionR
	}
	right := m.Width - 1
	if tile.X+visionR+1 < right {
		right = tile.X + visionR + 1
	}
	bottom := m.Height - 1
	if tile.Y+visionR+1 < bottom {
		bottom = tile.Y + visionR + 1
	}
	top := 0
	if tile.Y-visionR > top {
		top = tile.Y - visionR
	}

	tiles := make([]model.TileCoord, 0, (right-left)*(bottom-top))
	for x := left; x < right; x++ {
		for y := top; y < bottom; y++ {
			tiles = append(tiles, model.TileCoord{X: x, Y: y})
		}
	}
	return tiles
}

func (m *Maze) AddEvent(event model.Event, tile model.TileCoord) {
	m.AccessTile(tile).Events[event] = struct{}{}
}

func (m *Maze) RemoveEvent(event model.Event, tile model.TileCoord) {
	delete(m.AccessTile(tile).Events, event)
}

func (m *Maze) TurnEventIdle(event model.Event, tile model.TileCoord) {
	events := m.AccessTile(tile).Events
	delete(events, event)
	events[model.Event{Subject: event.Subject}] = struct{}{}
}

func (m *Maze) RemoveSubjectEvents(subject string, tile model.TileCoord) {
	events := m.AccessTile(tile).Events
	for event := range events {
		if event.Subject == subject {
			delete(events, event)
		}
	}
}

func (m *Maze) FindPath(start, end model.TileCoord) []model.TileCoord {
	if start == end {
		return []model.TileCoord{start}
	}

	queue := []model.TileCoord{start}
	visited := map[model.TileCoord]bool{start: true}
	prev := map[model.TileCoord]model.TileCoord{}

	directions := []model.TileCoord{
		{X: 0, Y: -1},
		{X: -1, Y: 0},
		{X: 0, Y: 1},
		{X: 1, Y: 0},
	}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, dir := range directions {
			next := model.TileCoord{X: current.X + dir.X, Y: current.Y + dir.Y}
			if !m.inBounds(next) {
				continue
			}
			if visited[next] {
				continue
			}
			if m.CollisionMaze[next.Y][next.X] == collisionBlockID {
				continue
			}
			visited[next] = true
			prev[next] = current
			if next == end {
				return buildPath(prev, start, end)
			}
			queue = append(queue, next)
		}
	}

	return []model.TileCoord{start}
}

func (m *Maze) Snapshot() model.MazeSnapshot {
	tileEvents := map[model.TileCoord][]model.Event{}
	for y, row := range m.Tiles {
		for x, tile := range row {
			if len(tile.Events) == 0 {
				continue
			}
			coord := model.TileCoord{X: x, Y: y}
			events := make([]model.Event, 0, len(tile.Events))
			for event := range tile.Events {
				events = append(events, event)
			}
			sortEvents(events)
			tileEvents[coord] = events
		}
	}

	addressTiles := make(map[string][]model.TileCoord, len(m.AddressTiles))
	for address, tiles := range m.AddressTiles {
		cp := make([]model.TileCoord, len(tiles))
		copy(cp, tiles)
		sortTileCoords(cp)
		addressTiles[address] = cp
	}

	collision := make([][]int, len(m.CollisionMaze))
	for i, row := range m.CollisionMaze {
		cp := make([]int, len(row))
		copy(cp, row)
		collision[i] = cp
	}

	return model.MazeSnapshot{
		TileEvents:    tileEvents,
		CollisionMaze: collision,
		AddressTiles:  addressTiles,
	}
}

func (m *Maze) inBounds(tile model.TileCoord) bool {
	return tile.X >= 0 && tile.X < m.Width && tile.Y >= 0 && tile.Y < m.Height
}

func buildPath(prev map[model.TileCoord]model.TileCoord, start, end model.TileCoord) []model.TileCoord {
	path := []model.TileCoord{end}
	for current := end; current != start; {
		parent, ok := prev[current]
		if !ok {
			return []model.TileCoord{start}
		}
		path = append(path, parent)
		current = parent
	}

	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

func sortTileCoords(tiles []model.TileCoord) {
	sort.Slice(tiles, func(i, j int) bool {
		switch {
		case tiles[i].X != tiles[j].X:
			return tiles[i].X < tiles[j].X
		default:
			return tiles[i].Y < tiles[j].Y
		}
	})
}

func sortEvents(events []model.Event) {
	sort.Slice(events, func(i, j int) bool {
		left := events[i]
		right := events[j]
		switch {
		case left.Subject != right.Subject:
			return left.Subject < right.Subject
		case left.Predicate != right.Predicate:
			return left.Predicate < right.Predicate
		case left.Object != right.Object:
			return left.Object < right.Object
		default:
			return left.Desc < right.Desc
		}
	})
}

func loadBlockMap(path string) (map[int]string, error) {
	rows, err := readCSVRows(path)
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		id, err := strconv.Atoi(strings.TrimSpace(row[0]))
		if err != nil {
			return nil, err
		}
		out[id] = strings.TrimSpace(row[len(row)-1])
	}
	return out, nil
}

func readFlatCSV(path string) ([]int, error) {
	rows, err := readCSVRows(path)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("csv %s is empty", path)
	}

	out := make([]int, 0, len(rows[0]))
	for _, field := range rows[0] {
		value, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func readCSVRows(path string) ([][]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	for i := range rows {
		for j := range rows[i] {
			rows[i][j] = strings.TrimSpace(rows[i][j])
		}
	}
	return rows, nil
}

func chunkInts(values []int, width int) [][]int {
	rows := make([][]int, 0, len(values)/width)
	for i := 0; i < len(values); i += width {
		row := make([]int, width)
		copy(row, values[i:i+width])
		rows = append(rows, row)
	}
	return rows
}
