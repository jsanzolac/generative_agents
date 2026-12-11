package world

import (
	"time"

	"generative_agents/backend_go/model"
)

func BuildSnapshot(step int, currTime time.Time, maze model.MazeSnapshot, agents map[string]model.AgentPublicState) *model.WorldSnapshot {
	return &model.WorldSnapshot{
		Step:     step,
		CurrTime: currTime,
		Maze:     maze,
		Agents:   agents,
	}
}
