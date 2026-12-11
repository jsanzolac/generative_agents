package model

import (
	"encoding/json"
	"fmt"
	"time"
)

type TileCoord struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (t TileCoord) ToArray() [2]int {
	return [2]int{t.X, t.Y}
}

func (t TileCoord) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]int{t.X, t.Y})
}

func (t *TileCoord) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*t = TileCoord{}
		return nil
	}

	var pair [2]int
	if err := json.Unmarshal(data, &pair); err == nil {
		t.X = pair[0]
		t.Y = pair[1]
		return nil
	}

	var obj struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("tile coord: %w", err)
	}
	t.X = obj.X
	t.Y = obj.Y
	return nil
}

type Event struct {
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Object    string `json:"object"`
	Desc      string `json:"desc"`
}

type EventTriple struct {
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Object    string `json:"object"`
}

func (e EventTriple) MarshalJSON() ([]byte, error) {
	return json.Marshal([3]string{e.Subject, e.Predicate, e.Object})
}

func (e *EventTriple) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*e = EventTriple{}
		return nil
	}

	var triple [3]*string
	if err := json.Unmarshal(data, &triple); err == nil {
		if triple[0] != nil {
			e.Subject = *triple[0]
		}
		if triple[1] != nil {
			e.Predicate = *triple[1]
		}
		if triple[2] != nil {
			e.Object = *triple[2]
		}
		return nil
	}

	var obj struct {
		Subject   string `json:"subject"`
		Predicate string `json:"predicate"`
		Object    string `json:"object"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("event triple: %w", err)
	}
	e.Subject = obj.Subject
	e.Predicate = obj.Predicate
	e.Object = obj.Object
	return nil
}

type MazeSnapshot struct {
	TileEvents    map[TileCoord][]Event  `json:"tile_events"`
	CollisionMaze [][]int                `json:"collision_maze"`
	AddressTiles  map[string][]TileCoord `json:"address_tiles"`
}

type AgentPublicState struct {
	CurrTile           TileCoord      `json:"curr_tile"`
	ActAddress         string         `json:"act_address"`
	ActDescription     string         `json:"act_description"`
	ActStartTime       time.Time      `json:"act_start_time"`
	ActDuration        int            `json:"act_duration"`
	ActEvent           EventTriple    `json:"act_event"`
	ChattingWith       string         `json:"chatting_with"`
	ChattingWithBuffer map[string]int `json:"chatting_with_buffer"`
	PlannedPath        []TileCoord    `json:"planned_path"`
}

type WorldSnapshot struct {
	Step     int                         `json:"step"`
	CurrTime time.Time                   `json:"curr_time"`
	Maze     MazeSnapshot                `json:"maze"`
	Agents   map[string]AgentPublicState `json:"agents"`
}

type EnvironmentPosition struct {
	Maze string `json:"maze"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}
