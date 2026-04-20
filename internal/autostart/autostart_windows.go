//go:build windows

package autostart

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "ClipKeeper"
)

func IsEnabled(appPath string) (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("open autostart key: %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(valueName)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("read autostart value: %w", err)
	}

	expected := `"` + appPath + `" --background`
	return strings.EqualFold(strings.TrimSpace(value), expected), nil
}

func SetEnabled(appPath string, enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open autostart key: %w", err)
	}
	defer key.Close()

	if enabled {
		value := `"` + appPath + `" --background`
		if err := key.SetStringValue(valueName, value); err != nil {
			return fmt.Errorf("set autostart value: %w", err)
		}
		return nil
	}

	err = key.DeleteValue(valueName)
	if err != nil && err != registry.ErrNotExist {
		return fmt.Errorf("delete autostart value: %w", err)
	}
	return nil
}
