package simio

import (
	"encoding/json"
	"os"

	"generative_agents/backend_go/model"
)

func SaveStateSnapshot(path string, snapshot model.StateSnapshot) error {
	return writeJSON(path, snapshot)
}

func LoadStateSnapshot(path string) (model.StateSnapshot, error) {
	var snapshot model.StateSnapshot
	data, err := os.ReadFile(path)
	if err != nil {
		return snapshot, err
	}
	err = json.Unmarshal(data, &snapshot)
	return snapshot, err
}
