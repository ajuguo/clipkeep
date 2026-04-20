package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAddSkipsConsecutiveDuplicate(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	first, inserted, err := s.Add("hello", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil || !inserted {
		t.Fatalf("first add = inserted:%v err:%v", inserted, err)
	}

	second, inserted, err := s.Add("hello", time.Date(2026, 1, 2, 3, 5, 5, 0, time.UTC))
	if err != nil {
		t.Fatalf("second add err: %v", err)
	}
	if inserted {
		t.Fatal("expected consecutive duplicate to be skipped")
	}
	if second.ID != first.ID {
		t.Fatalf("expected existing entry to be returned, got %q want %q", second.ID, first.ID)
	}
}

func TestPruneRemovesExpiredEntries(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	if _, err := s.UpdateSettings(func(settings *Settings) {
		settings.RetentionDays = 1000
	}); err != nil {
		t.Fatalf("set long retention: %v", err)
	}

	_, _, _ = s.Add("old", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	_, _, _ = s.Add("new", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	if _, err := s.UpdateSettings(func(settings *Settings) {
		settings.RetentionDays = 365
	}); err != nil {
		t.Fatalf("set retention: %v", err)
	}

	removed, err := s.Prune(time.Date(2026, 4, 20, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}

	entries := s.List(Query{})
	if len(entries) != 1 || entries[0].Content != "new" {
		t.Fatalf("entries after prune = %+v", entries)
	}
}

func TestSearchAndWithinDaysFilter(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	now := time.Now()
	_, _, _ = s.Add("deploy token", now.Add(-2*24*time.Hour))
	_, _, _ = s.Add("meeting notes", now.Add(-10*24*time.Hour))

	entries := s.List(Query{Search: "deploy", WithinDays: 7})
	if len(entries) != 1 || entries[0].Content != "deploy token" {
		t.Fatalf("filtered entries = %+v", entries)
	}
}

func TestSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	if _, err := s.UpdateSettings(func(settings *Settings) {
		settings.AutoStartEnabled = true
		settings.RetentionDays = 180
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}

	again, err := Open(filepath.Clean(dir))
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}

	got := again.Settings()
	if !got.AutoStartEnabled || got.RetentionDays != 180 {
		t.Fatalf("settings = %+v", got)
	}
}
