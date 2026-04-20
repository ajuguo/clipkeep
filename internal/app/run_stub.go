//go:build !windows

package app

import (
	"fmt"
	"log"
)

func Run(cfg Config, logger *log.Logger) error {
	_ = cfg
	_ = logger
	return fmt.Errorf("clipkeeper is only supported on Windows amd64")
}
