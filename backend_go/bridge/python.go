package bridge

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func DefaultPythonBinary(repoRoot string) string {
	venvPython := filepath.Join(repoRoot, ".venv", "bin", "python")
	if _, err := os.Stat(venvPython); err == nil {
		return venvPython
	}
	return "python3"
}

func RunPythonSimulation(repoRoot, pythonBin, forkSimCode, simCode string, steps int) error {
	if pythonBin == "" {
		pythonBin = DefaultPythonBinary(repoRoot)
	}
	if err := CheckPythonEnvironment(pythonBin); err != nil {
		return err
	}

	script := filepath.Join(repoRoot, "backend_go", "pybridge", "run_simulation.py")
	backendServerDir := filepath.Join(repoRoot, "reverie", "backend_server")

	args := []string{script, "--sim", simCode, "--steps", fmt.Sprintf("%d", steps)}
	if forkSimCode != "" {
		args = append(args, "--fork", forkSimCode)
	}

	cmd := exec.Command(pythonBin, args...)
	cmd.Dir = backendServerDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func CheckPythonEnvironment(pythonBin string) error {
	cmd := exec.Command(pythonBin, "-c", "import numpy")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "No module named 'numpy'") || strings.Contains(stderr.String(), "No module named \"numpy\"") {
			return fmt.Errorf("python interpreter %q is missing required dependency numpy; use -python-bin with the backend environment or install the Python backend dependencies", pythonBin)
		}
		return fmt.Errorf("python interpreter %q failed environment check: %w", pythonBin, err)
	}
	return nil
}
