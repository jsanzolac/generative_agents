package simio

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/persona"
)

const pythonDateLayout = "January 02, 2006"
const pythonDateTimeLayout = "January 02, 2006, 15:04:05"

type SimulationMeta struct {
	ForkSimCode     string                  `json:"fork_sim_code"`
	StartDate       string                  `json:"start_date"`
	CurrTime        string                  `json:"curr_time"`
	SecPerStep      int                     `json:"sec_per_step"`
	MazeName        string                  `json:"maze_name"`
	PersonaNames    []string                `json:"persona_names"`
	Step            int                     `json:"step"`
	RunMode         string                  `json:"run_mode,omitempty"`
	RunStatus       string                  `json:"run_status,omitempty"`
	RunStatusReason string                  `json:"run_status_reason,omitempty"`
	ModelUsage      model.ModelUsageSummary `json:"model_usage"`
}

func (m SimulationMeta) ParsedStartDate() (time.Time, error) {
	return time.Parse(pythonDateLayout, m.StartDate)
}

func (m SimulationMeta) ParsedCurrTime() (time.Time, error) {
	return time.Parse(pythonDateTimeLayout, m.CurrTime)
}

func LoadMeta(simFolder string) (SimulationMeta, error) {
	var meta SimulationMeta
	data, err := os.ReadFile(filepath.Join(simFolder, "reverie", "meta.json"))
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal(data, &meta)
	return meta, err
}

func SaveMeta(simFolder string, meta SimulationMeta) error {
	return writeJSON(filepath.Join(simFolder, "reverie", "meta.json"), meta)
}

func LoadPersona(personaFolder string, personaName string) (*persona.Persona, error) {
	p := persona.New(personaName)

	sMem, err := memory.LoadSpatialMemory(filepath.Join(personaFolder, "bootstrap_memory", "spatial_memory.json"))
	if err != nil {
		return nil, err
	}
	aMem, err := memory.LoadAssociativeMemory(filepath.Join(personaFolder, "bootstrap_memory", "associative_memory"))
	if err != nil {
		return nil, err
	}
	scratch, err := memory.LoadScratch(filepath.Join(personaFolder, "bootstrap_memory", "scratch.json"))
	if err != nil {
		return nil, err
	}

	p.SMem = sMem
	p.AMem = aMem
	p.Scratch = scratch
	return p, nil
}

func SavePersona(personaFolder string, p *persona.Persona) error {
	bootstrap := filepath.Join(personaFolder, "bootstrap_memory")
	if err := os.MkdirAll(filepath.Join(bootstrap, "associative_memory"), 0o755); err != nil {
		return err
	}
	if err := p.SMem.Save(filepath.Join(bootstrap, "spatial_memory.json")); err != nil {
		return err
	}
	if err := p.AMem.Save(filepath.Join(bootstrap, "associative_memory")); err != nil {
		return err
	}
	return p.Scratch.Save(filepath.Join(bootstrap, "scratch.json"))
}

func EnsureSimulationFork(storageRoot, forkSimCode, simCode string) (string, error) {
	simFolder := filepath.Join(storageRoot, simCode)
	if _, err := os.Stat(simFolder); err == nil {
		return simFolder, nil
	}

	if forkSimCode == "" {
		return "", fmt.Errorf("simulation %q does not exist and no fork_sim_code was provided", simCode)
	}

	forkFolder := filepath.Join(storageRoot, forkSimCode)
	if _, err := os.Stat(forkFolder); err != nil {
		return "", fmt.Errorf("fork simulation %q not found: %w", forkSimCode, err)
	}

	if err := copyDir(forkFolder, simFolder); err != nil {
		return "", err
	}

	meta, err := LoadMeta(simFolder)
	if err != nil {
		return "", err
	}
	meta.ForkSimCode = forkSimCode
	if err := SaveMeta(simFolder, meta); err != nil {
		return "", err
	}

	return simFolder, nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}

		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()

		if _, err := io.Copy(out, in); err != nil {
			return err
		}
		return out.Chmod(info.Mode())
	})
}
