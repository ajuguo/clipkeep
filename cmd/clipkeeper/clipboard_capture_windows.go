//go:build windows

package main

import (
	"context"
	"time"
)

func startClipboardCapture(ctx context.Context, onUpdate func()) func() {
	ticker := time.NewTicker(1500 * time.Millisecond)

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				onUpdate()
			}
		}
	}()

	return func() {
		ticker.Stop()
	}
}
