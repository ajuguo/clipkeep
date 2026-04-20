//go:build !windows

package autostart

import "fmt"

func IsEnabled(appPath string) (bool, error) {
	_ = appPath
	return false, fmt.Errorf("autostart is only supported on Windows")
}

func SetEnabled(appPath string, enabled bool) error {
	_ = appPath
	_ = enabled
	return fmt.Errorf("autostart is only supported on Windows")
}
