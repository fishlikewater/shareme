package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const stateFileName = "update-state.json"

type state struct {
	LastCheckAt     time.Time `json:"lastCheckAt"`
	ETag            string    `json:"etag"`
	LatestVersion   string    `json:"latestVersion"`
	NotifiedVersion string    `json:"notifiedVersion"`
}

func loadState(path string) (state, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return state{}, nil
		}
		return state{}, fmt.Errorf("读取更新状态失败: %w", err)
	}
	var saved state
	if err := json.Unmarshal(content, &saved); err != nil {
		return state{}, fmt.Errorf("解析更新状态失败: %w", err)
	}
	return saved, nil
}

func saveState(path string, saved state) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建更新状态目录失败: %w", err)
	}
	content, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return fmt.Errorf("编码更新状态失败: %w", err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("写入更新状态失败: %w", err)
	}
	return nil
}
