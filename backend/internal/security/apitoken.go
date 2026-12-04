package security

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const apiTokenFileName = "api-token"

// LoadOrCreateAPIToken prefers SHAREME_API_TOKEN and otherwise reads or
// creates a persisted token under dataDir with restrictive permissions.
func LoadOrCreateAPIToken(dataDir string) (string, error) {
	if value := strings.TrimSpace(os.Getenv("SHAREME_API_TOKEN")); value != "" {
		return value, nil
	}
	if strings.TrimSpace(dataDir) == "" {
		return "", fmt.Errorf("data dir is required to load api token")
	}

	path := filepath.Join(dataDir, apiTokenFileName)
	content, err := os.ReadFile(path)
	if err == nil {
		if token := strings.TrimSpace(string(content)); token != "" {
			return token, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("read api token: %w", err)
	}

	token, err := generateAPIToken()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		return "", fmt.Errorf("write api token: %w", err)
	}
	return token, nil
}

func generateAPIToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate api token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
