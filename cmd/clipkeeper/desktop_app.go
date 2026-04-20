package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	appcfg "clipkeeper/internal/app"
	"clipkeeper/internal/autostart"
	"clipkeeper/internal/clipboard"
	"clipkeeper/internal/store"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type DesktopApp struct {
	cfg         appcfg.Config
	logger      *log.Logger
	store       *store.Store
	exePath     string
	ctx         context.Context
	tray        trayController
	mu          sync.Mutex
	paused      bool
	allowQuit   bool
	ignoreHash  string
	ignoreUntil time.Time
	lastHash    string
	cancelWatch context.CancelFunc
	stopCapture func()
}

type UIState struct {
	Entries           []HistoryEntry `json:"entries"`
	Search            string         `json:"search"`
	WithinDays        int            `json:"withinDays"`
	DataDir           string         `json:"dataDir"`
	AutoStartEnabled  bool           `json:"autoStartEnabled"`
	DataDirOverridden bool           `json:"dataDirOverridden"`
	Paused            bool           `json:"paused"`
	Status            string         `json:"status"`
}

type HistoryEntry struct {
	ID         string `json:"id"`
	Preview    string `json:"preview"`
	Content    string `json:"content"`
	CapturedAt string `json:"capturedAt"`
	Source     string `json:"source"`
}

func NewDesktopApp(cfg appcfg.Config, logger *log.Logger) (*DesktopApp, error) {
	storeHandle, err := store.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	exePath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}

	return &DesktopApp{
		cfg:      cfg,
		logger:   logger,
		store:    storeHandle,
		exePath:  exePath,
		lastHash: "",
		paused:   false,
	}, nil
}

func (a *DesktopApp) startup(ctx context.Context) {
	a.ctx = ctx
	watchCtx, cancel := context.WithCancel(ctx)
	a.cancelWatch = cancel
	a.stopCapture = startClipboardCapture(watchCtx, a.captureClipboard)
	go a.runPruneLoop(watchCtx)
	go a.watchWindowState(watchCtx)
}

func (a *DesktopApp) shutdown(context.Context) {
	if a.cancelWatch != nil {
		a.cancelWatch()
	}
	if a.stopCapture != nil {
		a.stopCapture()
	}
	if a.tray != nil {
		a.tray.shutdown()
	}
}

func (a *DesktopApp) Bootstrap() UIState {
	return a.buildState("", 365, "> system ready")
}

func (a *DesktopApp) QueryHistory(search string, withinDays int) UIState {
	return a.buildState(search, normalizeWithinDays(withinDays), "")
}

func (a *DesktopApp) TogglePaused() UIState {
	a.mu.Lock()
	a.paused = !a.paused
	paused := a.paused
	a.mu.Unlock()
	if a.tray != nil {
		a.tray.updatePaused(paused)
	}
	status := "> capture paused"
	if !paused {
		status = "> capture online"
	}
	state := a.buildState("", 365, status)
	a.emitState(state)
	return state
}

func (a *DesktopApp) ToggleAutoStart() (UIState, error) {
	current := a.store.Settings().AutoStartEnabled
	target := !current
	if err := autostart.SetEnabled(a.exePath, target); err != nil {
		return UIState{}, err
	}
	if _, err := a.store.UpdateSettings(func(settings *store.Settings) {
		settings.AutoStartEnabled = target
	}); err != nil {
		return UIState{}, err
	}
	status := "> autostart disabled"
	if target {
		status = "> autostart enabled"
	}
	state := a.buildState("", 365, status)
	a.emitState(state)
	return state, nil
}

func (a *DesktopApp) CopyEntry(id string) (UIState, error) {
	entry, ok := a.findEntry(id)
	if !ok {
		return UIState{}, fmt.Errorf("entry not found")
	}
	a.mu.Lock()
	a.ignoreHash = entry.ContentHash
	a.ignoreUntil = time.Now().Add(3 * time.Second)
	a.mu.Unlock()
	if err := clipboard.WriteText(entry.Content); err != nil {
		return UIState{}, err
	}
	state := a.buildState("", 365, "> copied to clipboard")
	a.emitState(state)
	return state, nil
}

func (a *DesktopApp) DeleteEntry(id string) (UIState, error) {
	if err := a.store.Delete(id); err != nil {
		return UIState{}, err
	}
	state := a.buildState("", 365, "> entry deleted")
	a.emitState(state)
	return state, nil
}

func (a *DesktopApp) ClearEntries() (UIState, error) {
	if err := a.store.Clear(); err != nil {
		return UIState{}, err
	}
	state := a.buildState("", 365, "> history cleared")
	a.emitState(state)
	return state, nil
}

func (a *DesktopApp) UpdateDataDir(targetDir string) (UIState, error) {
	if a.cfg.DataDirOverridden {
		return UIState{}, fmt.Errorf("current path is controlled by CLIPKEEPER_DATA_DIR")
	}

	trimmed := strings.TrimSpace(targetDir)
	if trimmed == "" {
		return UIState{}, fmt.Errorf("target directory is required")
	}

	absTarget, err := filepath.Abs(trimmed)
	if err != nil {
		return UIState{}, fmt.Errorf("resolve data dir: %w", err)
	}
	if samePath(absTarget, a.cfg.DataDir) {
		return a.buildState("", 365, "> data path unchanged"), nil
	}

	newStore, err := store.Open(absTarget)
	if err != nil {
		return UIState{}, err
	}

	currentEntries, currentSettings := a.store.Snapshot()
	targetEntries, _ := newStore.Snapshot()
	merged := mergeEntries(currentEntries, targetEntries)
	if err := newStore.Replace(merged, currentSettings); err != nil {
		return UIState{}, err
	}
	if err := appcfg.PersistDataDir(a.cfg.ConfigPath, absTarget); err != nil {
		return UIState{}, err
	}

	a.store = newStore
	a.cfg.DataDir = absTarget
	state := a.buildState("", 365, "> data path updated")
	a.emitState(state)
	return state, nil
}

func (a *DesktopApp) OpenDataDir() error {
	if a.ctx == nil {
		return nil
	}
	wruntime.BrowserOpenURL(a.ctx, "file:///"+filepath.ToSlash(a.cfg.DataDir))
	return nil
}

func (a *DesktopApp) buildState(search string, withinDays int, status string) UIState {
	query := store.Query{Search: search, WithinDays: normalizeWithinDays(withinDays)}
	entries := a.store.List(query)
	mapped := make([]HistoryEntry, 0, len(entries))
	for _, entry := range entries {
		mapped = append(mapped, mapEntry(entry))
	}

	settings := a.store.Settings()
	state := UIState{
		Entries:           mapped,
		Search:            search,
		WithinDays:        query.WithinDays,
		DataDir:           a.cfg.DataDir,
		AutoStartEnabled:  settings.AutoStartEnabled,
		DataDirOverridden: a.cfg.DataDirOverridden,
		Paused:            a.isPaused(),
		Status:            status,
	}
	if state.Status == "" {
		state.Status = fmt.Sprintf("> %d records loaded", len(mapped))
	}
	return state
}

func (a *DesktopApp) emitState(state UIState) {
	if a.ctx == nil {
		return
	}
	wruntime.EventsEmit(a.ctx, "history:state", state)
}

func (a *DesktopApp) beforeClose(ctx context.Context) bool {
	a.mu.Lock()
	allowQuit := a.allowQuit
	a.mu.Unlock()
	if allowQuit {
		return false
	}
	wruntime.WindowHide(ctx)
	return true
}

func (a *DesktopApp) runPruneLoop(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if removed, err := a.store.Prune(time.Now()); err != nil {
				a.logger.Printf("prune history: %v", err)
			} else if removed > 0 {
				a.emitState(a.buildState("", 365, "> old records pruned"))
			}
		}
	}
}

func (a *DesktopApp) watchWindowState(ctx context.Context) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	wasMinimised := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.ctx == nil {
				continue
			}
			minimised := wruntime.WindowIsMinimised(a.ctx)
			if minimised && !wasMinimised {
				wruntime.WindowHide(a.ctx)
			}
			wasMinimised = minimised
		}
	}
}

func (a *DesktopApp) ShowFromTray() {
	if a.ctx == nil {
		return
	}
	wruntime.WindowUnminimise(a.ctx)
	wruntime.WindowShow(a.ctx)
}

func (a *DesktopApp) QuitFromTray() {
	a.mu.Lock()
	a.allowQuit = true
	a.mu.Unlock()
	if a.tray != nil {
		a.tray.shutdown()
	}
	if a.ctx != nil {
		wruntime.Quit(a.ctx)
	}
}

func (a *DesktopApp) captureClipboard() {
	if a.isPaused() {
		return
	}

	text, err := clipboard.ReadText()
	if err != nil {
		return
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return
	}

	hash := store.HashContent(text)
	a.mu.Lock()
	if hash == a.lastHash {
		a.mu.Unlock()
		return
	}
	if a.ignoreHash == hash && time.Now().Before(a.ignoreUntil) {
		a.lastHash = hash
		a.ignoreHash = ""
		a.mu.Unlock()
		return
	}
	a.lastHash = hash
	a.mu.Unlock()

	if _, inserted, err := a.store.Add(text, time.Now()); err != nil {
		a.logger.Printf("store clipboard text: %v", err)
	} else if inserted {
		a.emitState(a.buildState("", 365, "> clipboard captured"))
	}
}

func (a *DesktopApp) isPaused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.paused
}

func (a *DesktopApp) findEntry(id string) (store.Entry, bool) {
	entries := a.store.List(store.Query{WithinDays: 0, IncludeEmpty: false})
	for _, entry := range entries {
		if entry.ID == id {
			return entry, true
		}
	}
	return store.Entry{}, false
}

func mapEntry(entry store.Entry) HistoryEntry {
	singleLine := strings.ReplaceAll(entry.Content, "\n", " ")
	runes := []rune(singleLine)
	if len(runes) > 64 {
		singleLine = string(runes[:64]) + "..."
	}
	return HistoryEntry{
		ID:         entry.ID,
		Preview:    singleLine,
		Content:    entry.Content,
		CapturedAt: entry.CapturedAt.Local().Format("2006-01-02 15:04:05"),
		Source:     entry.Source,
	}
}

func normalizeWithinDays(withinDays int) int {
	switch withinDays {
	case 0, 7, 30, 365:
		return withinDays
	default:
		return 365
	}
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func mergeEntries(primary, secondary []store.Entry) []store.Entry {
	merged := make([]store.Entry, 0, len(primary)+len(secondary))
	seen := make(map[string]struct{}, len(primary)+len(secondary))
	for _, group := range [][]store.Entry{primary, secondary} {
		for _, entry := range group {
			key := entry.ID
			if key == "" {
				key = fmt.Sprintf("%s|%s|%d", entry.ContentHash, entry.Content, entry.CapturedAt.UnixNano())
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, entry)
		}
	}
	slices.SortStableFunc(merged, func(a, b store.Entry) int {
		return b.CapturedAt.Compare(a.CapturedAt)
	})
	return merged
}
