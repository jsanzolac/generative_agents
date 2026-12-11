package simio

import (
	"encoding/json"
	"os"
	"path/filepath"

	"generative_agents/backend_go/model"
)

type FrontendClient struct{}

func NewFrontendClient() FrontendClient {
	return FrontendClient{}
}

func (FrontendClient) ReadEnvironment(path string) (map[string]model.EnvironmentPosition, error) {
	var positions map[string]model.EnvironmentPosition

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &positions); err != nil {
		return nil, err
	}
	return positions, nil
}

func (FrontendClient) WriteEnvironment(path string, positions map[string]model.EnvironmentPosition) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(positions)
}

func (FrontendClient) WriteMovement(path string, payload model.MovementPayload) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}

func (FrontendClient) WriteCurrentSimCode(path, simCode string) error {
	return writeJSON(path, map[string]string{"sim_code": simCode})
}

func (FrontendClient) WriteCurrentStep(path string, step int) error {
	return writeJSON(path, map[string]int{"step": step})
}
