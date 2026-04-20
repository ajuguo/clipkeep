package app

import (
	"path/filepath"
	"testing"
)

func TestPersistDataDir(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "app.json")
	want := filepath.Join("C:", "ClipData")

	if err := PersistDataDir(configPath, want); err != nil {
		t.Fatalf("persist data dir: %v", err)
	}

	got, err := loadPersistedDataDir(configPath)
	if err != nil {
		t.Fatalf("load data dir: %v", err)
	}
	if got != want {
		t.Fatalf("data dir = %q, want %q", got, want)
	}
}
