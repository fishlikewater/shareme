package desktopapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const floatballStateFile = "ui-state.json"

type floatballState struct {
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Mode string `json:"mode,omitempty"`
}

func loadFloatballState(path string) (floatballState, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return floatballState{}, false, nil
	}
	if err != nil {
		return floatballState{}, false, err
	}

	var state floatballState
	if err := json.Unmarshal(data, &state); err != nil {
		return floatballState{}, false, err
	}
	state.Mode = string(normalizeFloatballEdge(state.Mode))
	return state, true, nil
}

func saveFloatballState(path string, state floatballState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
