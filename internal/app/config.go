package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	BaseDir           string
	ConfigPath        string
	DataDir           string
	ShowUI            bool
	Background        bool
	DataDirOverridden bool
}

func LoadConfig() (Config, error) {
	base, err := appBaseDir()
	if err != nil {
		return Config{}, err
	}

	configPath := filepath.Join(base, "app.json")
	dataDir := strings.TrimSpace(os.Getenv("CLIPKEEPER_DATA_DIR"))
	dataDirOverridden := dataDir != ""
	if dataDir == "" {
		saved, err := loadPersistedDataDir(configPath)
		if err != nil {
			return Config{}, err
		}
		if saved != "" {
			dataDir = saved
		} else {
			dataDir = base
		}
	}

	absDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Config{}, fmt.Errorf("resolve data dir: %w", err)
	}

	return Config{
		BaseDir:           base,
		ConfigPath:        configPath,
		DataDir:           absDataDir,
		ShowUI:            hasFlag(os.Args[1:], "--show"),
		Background:        hasFlag(os.Args[1:], "--background"),
		DataDirOverridden: dataDirOverridden,
	}, nil
}

type persistedConfig struct {
	DataDir string `json:"dataDir"`
}

func PersistDataDir(configPath, dataDir string) error {
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	payload := persistedConfig{DataDir: strings.TrimSpace(dataDir)}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("encode app config: %w", err)
	}

	tmpPath := configPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp app config: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("replace app config: %w", err)
	}
	return nil
}

func appBaseDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "ClipKeeper"), nil
}

func loadPersistedDataDir(configPath string) (string, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read app config: %w", err)
	}
	if len(data) == 0 {
		return "", nil
	}

	var cfg persistedConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", fmt.Errorf("decode app config: %w", err)
	}
	return strings.TrimSpace(cfg.DataDir), nil
}

func hasFlag(args []string, wanted string) bool {
	for _, arg := range args {
		if arg == wanted {
			return true
		}
	}
	return false
}
