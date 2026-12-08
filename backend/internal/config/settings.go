package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strings"
)

type Settings struct {
	DeviceName          string `json:"deviceName"`
	DownloadDir         string `json:"downloadDir,omitempty"`
	MaxAutoAcceptFileMB int64  `json:"maxAutoAcceptFileMB"`
}

func LoadSettings(rootDir string) (Settings, error) {
	layout := ResolveLayout(rootDir)
	defaults := defaultSettings()

	if err := ensureLayout(layout); err != nil {
		return Settings{}, fmt.Errorf("create settings layout: %w", err)
	}

	content, err := os.ReadFile(layout.ConfigFilePath)
	if errors.Is(err, os.ErrNotExist) {
		firstBoot := firstBootSettings()
		if err := writeSettings(layout.ConfigFilePath, firstBoot); err != nil {
			return Settings{}, err
		}
		return firstBoot, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read settings file: %w", err)
	}

	settings, normalized, changed, err := normalizeSettings(content, defaults)
	if err != nil {
		return Settings{}, err
	}
	if changed {
		if err := os.WriteFile(layout.ConfigFilePath, normalized, 0o600); err != nil {
			return Settings{}, fmt.Errorf("write settings file: %w", err)
		}
	}

	return settings, nil
}

func SaveSettings(rootDir string, settings Settings) error {
	layout := ResolveLayout(rootDir)
	if err := ensureLayout(layout); err != nil {
		return fmt.Errorf("create settings layout: %w", err)
	}

	rawSettings := make(map[string]json.RawMessage)
	content, err := os.ReadFile(layout.ConfigFilePath)
	if errors.Is(err, os.ErrNotExist) {
		// 首次保存时从空配置开始合并，确保默认值与单项更新都能保留。
	} else if err != nil {
		return fmt.Errorf("read settings file: %w", err)
	} else {
		rawSettings, err = parseRawSettings(content)
		if err != nil {
			return err
		}
	}

	if err := mergeSettings(rawSettings, settings, defaultSettings()); err != nil {
		return err
	}
	return writeRawSettings(layout.ConfigFilePath, rawSettings)
}

func defaultSettings() Settings {
	return Settings{
		DeviceName:          "本机设备",
		MaxAutoAcceptFileMB: 512,
	}
}

// firstBootSettings 为新安装生成默认配置：设备名采用「账户名-短码」，
// 避免所有设备同名；存量配置不经过此路径，保持原名（含旧默认名）。
func firstBootSettings() Settings {
	settings := defaultSettings()
	settings.DeviceName = generateDefaultDeviceName()
	return settings
}

func generateDefaultDeviceName() string {
	account := deviceAccountName()
	suffix := make([]byte, 2)
	if _, err := rand.Read(suffix); err != nil {
		return account
	}
	return account + "-" + hex.EncodeToString(suffix)
}

// deviceAccountName 依次尝试系统账户名与主机名短名，最终回退 shareme。
var (
	currentUsername = func() (string, error) {
		current, err := user.Current()
		if err != nil {
			return "", err
		}
		return current.Username, nil
	}
	hostnameLookup = os.Hostname
)

func deviceAccountName() string {
	if username, err := currentUsername(); err == nil {
		if name := sanitizeAccountName(username); name != "" {
			return name
		}
	}
	if hostname, err := hostnameLookup(); err == nil {
		if name := sanitizeAccountName(strings.SplitN(hostname, ".", 2)[0]); name != "" {
			return name
		}
	}
	return "shareme"
}

// sanitizeAccountName 去掉域前缀与非 [A-Za-z0-9._@] 字符；账户名内的连字符
// 统一映射为下划线，保证最终名「前缀-短码」里的分隔连字符唯一。
func sanitizeAccountName(name string) string {
	name = strings.TrimSpace(name)
	if index := strings.LastIndexAny(name, `\/`); index >= 0 {
		name = name[index+1:]
	}
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '_', r == '.', r == '@':
			return r
		case r == '-':
			return '_'
		}
		return -1
	}, name)
	return strings.Trim(cleaned, "-._@")
}

func writeSettings(configPath string, settings Settings) error {
	rawSettings := make(map[string]json.RawMessage)
	if err := setSetting(rawSettings, "deviceName", settings.DeviceName); err != nil {
		return err
	}
	if settings.DownloadDir != "" {
		if err := setSetting(rawSettings, "downloadDir", settings.DownloadDir); err != nil {
			return err
		}
	}
	if err := setSetting(rawSettings, "maxAutoAcceptFileMB", settings.MaxAutoAcceptFileMB); err != nil {
		return err
	}
	return writeRawSettings(configPath, rawSettings)
}

func normalizeSettings(content []byte, defaults Settings) (Settings, []byte, bool, error) {
	rawSettings, err := parseRawSettings(content)
	if err != nil {
		return Settings{}, nil, false, err
	}

	changed, err := mergeMissingSetting(rawSettings, "deviceName", defaults.DeviceName)
	if err != nil {
		return Settings{}, nil, false, err
	}

	mergedMaxAutoAccept, err := mergeMissingSetting(rawSettings, "maxAutoAcceptFileMB", defaults.MaxAutoAcceptFileMB)
	if err != nil {
		return Settings{}, nil, false, err
	}
	changed = changed || mergedMaxAutoAccept

	normalized, err := marshalRawSettings(rawSettings)
	if err != nil {
		return Settings{}, nil, false, err
	}

	settings, err := decodeSettings(rawSettings)
	if err != nil {
		return Settings{}, nil, false, err
	}
	return settings, normalized, changed, nil
}

func parseRawSettings(content []byte) (map[string]json.RawMessage, error) {
	rawSettings := make(map[string]json.RawMessage)
	if trimmed := bytes.TrimSpace(content); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &rawSettings); err != nil {
			return nil, fmt.Errorf("unmarshal settings file: %w", err)
		}
	}
	return rawSettings, nil
}

func writeRawSettings(configPath string, rawSettings map[string]json.RawMessage) error {
	content, err := marshalRawSettings(rawSettings)
	if err != nil {
		return err
	}
	if err := os.WriteFile(configPath, content, 0o600); err != nil {
		return fmt.Errorf("write settings file: %w", err)
	}
	return nil
}

func marshalRawSettings(rawSettings map[string]json.RawMessage) ([]byte, error) {
	content, err := json.MarshalIndent(rawSettings, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal normalized settings: %w", err)
	}
	content = append(content, '\n')
	return content, nil
}

func decodeSettings(rawSettings map[string]json.RawMessage) (Settings, error) {
	content, err := marshalRawSettings(rawSettings)
	if err != nil {
		return Settings{}, err
	}

	var settings Settings
	if err := json.Unmarshal(content, &settings); err != nil {
		return Settings{}, fmt.Errorf("decode normalized settings: %w", err)
	}
	return settings, nil
}

func mergeSettings(rawSettings map[string]json.RawMessage, settings Settings, defaults Settings) error {
	if err := mergeStringSetting(rawSettings, "deviceName", settings.DeviceName, defaults.DeviceName); err != nil {
		return err
	}
	if settings.DownloadDir != "" {
		if err := setSetting(rawSettings, "downloadDir", settings.DownloadDir); err != nil {
			return err
		}
	}
	if err := mergeInt64Setting(rawSettings, "maxAutoAcceptFileMB", settings.MaxAutoAcceptFileMB, defaults.MaxAutoAcceptFileMB); err != nil {
		return err
	}
	return nil
}

func mergeStringSetting(rawSettings map[string]json.RawMessage, key string, provided string, fallback string) error {
	if provided != "" {
		return setSetting(rawSettings, key, provided)
	}
	if _, exists := rawSettings[key]; exists {
		return nil
	}
	return setSetting(rawSettings, key, fallback)
}

func mergeInt64Setting(rawSettings map[string]json.RawMessage, key string, provided int64, fallback int64) error {
	if provided != 0 {
		return setSetting(rawSettings, key, provided)
	}
	if _, exists := rawSettings[key]; exists {
		return nil
	}
	return setSetting(rawSettings, key, fallback)
}

func setSetting(rawSettings map[string]json.RawMessage, key string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal setting %q: %w", key, err)
	}
	rawSettings[key] = content
	return nil
}

func mergeMissingSetting(rawSettings map[string]json.RawMessage, key string, value any) (bool, error) {
	if _, exists := rawSettings[key]; exists {
		return false, nil
	}

	content, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("marshal default setting %q: %w", key, err)
	}
	rawSettings[key] = content
	return true, nil
}
