//go:build !windows

package clipboard

import "fmt"

func ReadText() (string, error) {
	return "", fmt.Errorf("clipboard access is only supported on Windows")
}

func WriteText(text string) error {
	_ = text
	return fmt.Errorf("clipboard access is only supported on Windows")
}
