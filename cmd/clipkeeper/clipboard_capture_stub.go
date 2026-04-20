//go:build !windows

package main

import "context"

func startClipboardCapture(ctx context.Context, onUpdate func()) func() {
	_ = ctx
	_ = onUpdate
	return func() {}
}
