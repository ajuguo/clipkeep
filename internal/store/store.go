package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const defaultRetentionDays = 365

var ErrEntryNotFound = errors.New("entry not found")

type Entry struct {
	ID          string    `json:"id"`
	Content     string    `json:"content"`
	ContentHash string    `json:"contentHash"`
	Source      string    `json:"source"`
	CapturedAt  time.Time `json:"capturedAt"`
}

type Settings struct {
	AutoStartEnabled bool `json:"autoStartEnabled"`
	StartMinimized   bool `json:"startMinimized"`
	RetentionDays    int  `json:"retentionDays"`
}

type Query struct {
	Search       string
	WithinDays   int
	Limit        int
	IncludeEmpty bool
}

type Store struct {
	mu       sync.RWMutex
	dataPath string
	entries  []Entry
	settings Settings
}

type diskState struct {
	Entries  []Entry  `json:"entries"`
	Settings Settings `json:"settings"`
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	s := &Store{dataPath: filepath.Join(dataDir, "history.json")}
	s.settings = defaultSettings()
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func defaultSettings() Settings {
	return Settings{
		StartMinimized: false,
		RetentionDays:  defaultRetentionDays,
	}
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.dataPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.saveLocked()
		}
		return fmt.Errorf("read store: %w", err)
	}
	if len(data) == 0 {
		return nil
	}

	var state diskState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("decode store: %w", err)
	}

	if state.Settings.RetentionDays <= 0 {
		state.Settings.RetentionDays = defaultSettings().RetentionDays
	}

	s.entries = normalizeEntries(state.Entries)
	s.settings = state.Settings
	return nil
}

func normalizeEntries(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		entry.Content = strings.ReplaceAll(entry.Content, "\r\n", "\n")
		entry.Content = strings.TrimSpace(entry.Content)
		if entry.Content == "" || entry.CapturedAt.IsZero() {
			continue
		}
		if entry.ContentHash == "" {
			entry.ContentHash = HashContent(entry.Content)
		}
		if entry.Source == "" {
			entry.Source = "clipboard"
		}
		if entry.ID == "" {
			entry.ID = makeEntryID(entry.CapturedAt, entry.ContentHash)
		}
		out = append(out, entry)
	}
	slices.SortStableFunc(out, func(a, b Entry) int {
		return b.CapturedAt.Compare(a.CapturedAt)
	})
	return out
}

func HashContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func makeEntryID(at time.Time, hash string) string {
	if len(hash) > 12 {
		hash = hash[:12]
	}
	return fmt.Sprintf("%d-%s", at.UTC().UnixNano(), hash)
}

func (s *Store) saveLocked() error {
	state := diskState{
		Entries:  s.entries,
		Settings: s.settings,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}

	tmpPath := s.dataPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temp store: %w", err)
	}
	if err := os.Rename(tmpPath, s.dataPath); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

func (s *Store) List(q Query) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return filterEntries(s.entries, q)
}

func filterEntries(entries []Entry, q Query) []Entry {
	search := strings.ToLower(strings.TrimSpace(q.Search))
	var cutoff time.Time
	if q.WithinDays > 0 {
		cutoff = time.Now().Add(-time.Duration(q.WithinDays) * 24 * time.Hour)
	}

	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if !cutoff.IsZero() && entry.CapturedAt.Before(cutoff) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(entry.Content), search) {
			continue
		}
		if !q.IncludeEmpty && strings.TrimSpace(entry.Content) == "" {
			continue
		}
		out = append(out, entry)
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
	}
	return out
}

func (s *Store) Add(content string, capturedAt time.Time) (Entry, bool, error) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.TrimSpace(content)
	if content == "" {
		return Entry{}, false, nil
	}
	if capturedAt.IsZero() {
		capturedAt = time.Now()
	}

	entry := Entry{
		Content:     content,
		ContentHash: HashContent(content),
		Source:      "clipboard",
		CapturedAt:  capturedAt.UTC(),
	}
	entry.ID = makeEntryID(entry.CapturedAt, entry.ContentHash)

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.entries) > 0 && s.entries[0].ContentHash == entry.ContentHash && s.entries[0].Content == entry.Content {
		return s.entries[0], false, nil
	}

	s.entries = append([]Entry{entry}, s.entries...)
	if _, err := pruneLocked(&s.entries, s.retentionDaysLocked(), time.Now()); err != nil {
		return Entry{}, false, err
	}
	if err := s.saveLocked(); err != nil {
		return Entry{}, false, err
	}
	return entry, true, nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := slices.IndexFunc(s.entries, func(entry Entry) bool { return entry.ID == id })
	if index < 0 {
		return ErrEntryNotFound
	}

	s.entries = append(s.entries[:index], s.entries[index+1:]...)
	return s.saveLocked()
}

func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries = nil
	return s.saveLocked()
}

func (s *Store) Prune(now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	removed, err := pruneLocked(&s.entries, s.retentionDaysLocked(), now)
	if err != nil {
		return 0, err
	}
	if removed == 0 {
		return 0, nil
	}
	if err := s.saveLocked(); err != nil {
		return 0, err
	}
	return removed, nil
}

func pruneLocked(entries *[]Entry, retentionDays int, now time.Time) (int, error) {
	if retentionDays <= 0 {
		retentionDays = defaultRetentionDays
	}
	if now.IsZero() {
		now = time.Now()
	}

	cutoff := now.Add(-time.Duration(retentionDays) * 24 * time.Hour)
	filtered := (*entries)[:0]
	removed := 0
	for _, entry := range *entries {
		if entry.CapturedAt.Before(cutoff) {
			removed++
			continue
		}
		filtered = append(filtered, entry)
	}
	*entries = filtered
	return removed, nil
}

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.settings
}

func (s *Store) UpdateSettings(fn func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	fn(&s.settings)
	if s.settings.RetentionDays <= 0 {
		s.settings.RetentionDays = defaultRetentionDays
	}
	if err := s.saveLocked(); err != nil {
		return Settings{}, err
	}
	return s.settings, nil
}

func (s *Store) Snapshot() ([]Entry, Settings) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries := append([]Entry(nil), s.entries...)
	return entries, s.settings
}

func (s *Store) Replace(entries []Entry, settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries = normalizeEntries(entries)
	if settings.RetentionDays <= 0 {
		settings.RetentionDays = defaultRetentionDays
	}
	s.settings = settings
	return s.saveLocked()
}

func (s *Store) retentionDaysLocked() int {
	if s.settings.RetentionDays > 0 {
		return s.settings.RetentionDays
	}
	return defaultRetentionDays
}
