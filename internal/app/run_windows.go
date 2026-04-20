//go:build windows

package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"clipkeeper/internal/autostart"
	"clipkeeper/internal/clipboard"
	"clipkeeper/internal/store"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsTabStop          = 0x00010000

	cbsDropdownList = 0x0003
	lbsNotify       = 0x0001
	lbsNoIntegral   = 0x0100
	esAutoHScroll   = 0x0080
	esMultiline     = 0x0004
	esAutoVScroll   = 0x0040
	esReadOnly      = 0x0800

	swHide       = 0
	swShow       = 5
	swRestore    = 9
	swShowNormal = 1

	wmCreate          = 0x0001
	wmDestroy         = 0x0002
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmEraseBkgnd      = 0x0014
	wmCommand         = 0x0111
	wmSize            = 0x0005
	wmSetFont         = 0x0030
	wmGetText         = 0x000D
	wmGetTextLength   = 0x000E
	wmTimer           = 0x0113
	wmCtlColorBtn     = 0x0135
	wmCtlColorStatic  = 0x0138
	wmCtlColorEdit    = 0x0133
	wmCtlColorListBox = 0x0134
	wmApp             = 0x8000
	wmAppTray         = wmApp + 1
	wmClipboardUpdate = 0x031D
	wmLeftButtonUp    = 0x0202
	wmRightButtonUp   = 0x0205

	lbAddString   = 0x0180
	lbReset       = 0x0184
	lbSetCurSel   = 0x0186
	lbGetCurSel   = 0x0188
	cbAddString   = 0x0143
	cbSetCurSel   = 0x014E
	cbGetCurSel   = 0x0147
	emSetReadOnly = 0x00CF

	bnClicked     = 0
	enChange      = 0x0300
	selChanged    = 1
	sizeMinimized = 1
	mfString      = 0x0000
	mfSeparator   = 0x0800
	mfChecked     = 0x0008
	mfUnchecked   = 0x0000

	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	idiApplication = 32512
	colorWindow    = 5
	defaultGUIFont = 17
	idcArrow       = 32512
	fwBold         = 700
	transparentBk  = 1

	controlSearch    = 1001
	controlFilter    = 1002
	controlList      = 1003
	controlPreview   = 1004
	controlCopy      = 1005
	controlDelete    = 1006
	controlClear     = 1007
	controlAutoStart = 1008
	controlStatus    = 1009
	controlPathLabel = 1010
	controlPathEdit  = 1011
	controlPathApply = 1012
	controlTitle     = 1013
	controlMeta      = 1014
	controlSearchHdr = 1015
	controlPreviewHd = 1016

	menuOpen      = 2001
	menuPause     = 2002
	menuAutoStart = 2003
	menuExit      = 2004

	timerPrune = 1
)

var (
	user32                      = syscall.NewLazyDLL("user32.dll")
	shell32                     = syscall.NewLazyDLL("shell32.dll")
	gdi32                       = syscall.NewLazyDLL("gdi32.dll")
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassEx         = user32.NewProc("RegisterClassExW")
	procCreateWindowEx          = user32.NewProc("CreateWindowExW")
	procDefWindowProc           = user32.NewProc("DefWindowProcW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procDispatchMessage         = user32.NewProc("DispatchMessageW")
	procGetMessage              = user32.NewProc("GetMessageW")
	procPostQuitMessage         = user32.NewProc("PostQuitMessage")
	procTranslateMessage        = user32.NewProc("TranslateMessage")
	procShowWindow              = user32.NewProc("ShowWindow")
	procUpdateWindow            = user32.NewProc("UpdateWindow")
	procSetWindowText           = user32.NewProc("SetWindowTextW")
	procSendMessage             = user32.NewProc("SendMessageW")
	procEnableWindow            = user32.NewProc("EnableWindow")
	procLoadCursor              = user32.NewProc("LoadCursorW")
	procLoadIcon                = user32.NewProc("LoadIconW")
	procCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	procAppendMenu              = user32.NewProc("AppendMenuW")
	procTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procGetWindowRect           = user32.NewProc("GetWindowRect")
	procGetClientRect           = user32.NewProc("GetClientRect")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procMoveWindow              = user32.NewProc("MoveWindow")
	procBeginPaint              = user32.NewProc("BeginPaint")
	procEndPaint                = user32.NewProc("EndPaint")
	procFillRect                = user32.NewProc("FillRect")
	procAddClipboardListener    = user32.NewProc("AddClipboardFormatListener")
	procRemoveClipboardListener = user32.NewProc("RemoveClipboardFormatListener")
	procSetTimer                = user32.NewProc("SetTimer")
	procKillTimer               = user32.NewProc("KillTimer")
	procShellNotifyIcon         = shell32.NewProc("Shell_NotifyIconW")
	procMessageBox              = user32.NewProc("MessageBoxW")
	procGetStockObject          = gdi32.NewProc("GetStockObject")
	procCreateFont              = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush        = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject            = gdi32.NewProc("DeleteObject")
	procSetTextColor            = gdi32.NewProc("SetTextColor")
	procSetBkColor              = gdi32.NewProc("SetBkColor")
	procSetBkMode               = gdi32.NewProc("SetBkMode")
	procCreateMutex             = kernel32.NewProc("CreateMutexW")
	procCloseHandle             = kernel32.NewProc("CloseHandle")
	procGetModuleHandle         = kernel32.NewProc("GetModuleHandleW")
	procDestroyMenu             = user32.NewProc("DestroyMenu")
)

var currentWindowsApp *windowsApp

type windowsApp struct {
	cfg             Config
	logger          *log.Logger
	store           *store.Store
	exePath         string
	mutexHandle     uintptr
	mainWnd         uintptr
	hiddenWnd       uintptr
	iconHandle      uintptr
	defaultFont     uintptr
	titleFont       uintptr
	uiFont          uintptr
	backgroundBrush uintptr
	panelBrush      uintptr
	buttonBrush     uintptr
	titleLabel      uintptr
	metaLabel       uintptr
	searchHeader    uintptr
	previewHeader   uintptr
	searchEdit      uintptr
	filterCombo     uintptr
	listBox         uintptr
	previewEdit     uintptr
	copyButton      uintptr
	deleteButton    uintptr
	clearButton     uintptr
	autoStartButton uintptr
	statusLabel     uintptr
	pathLabel       uintptr
	pathEdit        uintptr
	pathApplyButton uintptr
	visibleEntries  []store.Entry
	paused          bool
	exiting         bool
	ignoreHash      string
	ignoreUntil     time.Time
	prunePrimed     bool
}

type point struct {
	X int32
	Y int32
}

type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type paintStruct struct {
	Hdc         uintptr
	Erase       int32
	Paint       rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeoutOrVer    uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

func Run(cfg Config, logger *log.Logger) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}

	storeHandle, err := store.Open(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}

	app := &windowsApp{
		cfg:     cfg,
		logger:  logger,
		store:   storeHandle,
		exePath: exePath,
	}

	if err := app.ensureSingleInstance(); err != nil {
		return err
	}
	defer app.releaseSingleInstance()

	currentWindowsApp = app
	defer func() { currentWindowsApp = nil }()

	if err := app.createWindows(); err != nil {
		return err
	}
	defer app.cleanup()

	if cfg.ShowUI || !cfg.Background {
		app.showMainWindow()
	} else {
		hideWindow(app.mainWnd)
	}

	return app.messageLoop()
}

func (a *windowsApp) ensureSingleInstance() error {
	name := syscall.StringToUTF16Ptr("ClipKeeperSingletonMutex")
	handle, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return fmt.Errorf("create process mutex: %w", err)
	}
	a.mutexHandle = handle
	const errorAlreadyExists = 183
	if errors.Is(err, syscall.Errno(errorAlreadyExists)) {
		procCloseHandle.Call(handle)
		a.mutexHandle = 0
		return fmt.Errorf("ClipKeeper is already running")
	}
	return nil
}

func (a *windowsApp) releaseSingleInstance() {
	if a.mutexHandle != 0 {
		procCloseHandle.Call(a.mutexHandle)
		a.mutexHandle = 0
	}
}

func (a *windowsApp) createWindows() error {
	instance, _, _ := procGetModuleHandle.Call(0)
	a.defaultFont, _, _ = procGetStockObject.Call(defaultGUIFont)
	a.iconHandle, _, _ = procLoadIcon.Call(0, idiApplication)

	callback := syscall.NewCallback(windowProc)

	if err := registerWindowClass(instance, "ClipKeeperMessageWindow", callback, a.iconHandle); err != nil {
		return err
	}
	if err := registerWindowClass(instance, "ClipKeeperMainWindow", callback, a.iconHandle); err != nil {
		return err
	}

	hidden, err := createWindow(instance, "ClipKeeperMessageWindow", "ClipKeeper", 0, 0, 0, 0, 0, 0)
	if err != nil {
		return err
	}
	a.hiddenWnd = hidden

	main, err := createWindow(instance, "ClipKeeperMainWindow", "ClipKeeper", wsOverlappedWindow, 120, 120, 980, 680, 0)
	if err != nil {
		return err
	}
	a.mainWnd = main
	if err := a.initMainControls(); err != nil {
		return err
	}

	if result, _, err := procAddClipboardListener.Call(a.hiddenWnd); result == 0 {
		a.logger.Printf("add clipboard listener: %v", err)
	}
	if result, _, err := procSetTimer.Call(a.hiddenWnd, timerPrune, 3000, 0); result == 0 {
		a.logger.Printf("set prune timer: %v", err)
	}

	if err := a.addTrayIcon(); err != nil {
		return err
	}

	a.refreshList(false)
	return nil
}

func (a *windowsApp) messageLoop() error {
	var message msg
	for {
		result, _, err := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		switch int32(result) {
		case -1:
			return fmt.Errorf("get message: %w", err)
		case 0:
			return nil
		default:
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
		}
	}
}

func (a *windowsApp) cleanup() {
	if a.hiddenWnd != 0 {
		procRemoveClipboardListener.Call(a.hiddenWnd)
	}
	for _, handle := range []uintptr{a.titleFont, a.uiFont, a.backgroundBrush, a.panelBrush, a.buttonBrush} {
		if handle != 0 {
			procDeleteObject.Call(handle)
		}
	}
	a.removeTrayIcon()
}

func (a *windowsApp) showMainWindow() {
	if a.mainWnd == 0 {
		return
	}
	procShowWindow.Call(a.mainWnd, swRestore)
	procShowWindow.Call(a.mainWnd, swShow)
	procUpdateWindow.Call(a.mainWnd)
	procSetForegroundWindow.Call(a.mainWnd)
}

func (a *windowsApp) hideToTray() {
	hideWindow(a.mainWnd)
}

func (a *windowsApp) onClipboardUpdate() {
	if a.paused {
		return
	}

	text, err := clipboard.ReadText()
	if err != nil {
		a.logger.Printf("read clipboard: %v", err)
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}

	hash := store.HashContent(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")))
	if a.ignoreHash == hash && time.Now().Before(a.ignoreUntil) {
		a.ignoreHash = ""
		return
	}

	if _, inserted, err := a.store.Add(text, time.Now()); err != nil {
		a.logger.Printf("store clipboard text: %v", err)
	} else if inserted {
		a.refreshList(true)
	}
}

func (a *windowsApp) togglePaused() {
	a.paused = !a.paused
	if a.paused {
		a.setStatusText("监听已暂停")
	} else {
		a.setStatusText("监听中")
	}
	if err := a.updateTrayIcon(); err != nil {
		a.logger.Printf("update tray icon: %v", err)
	}
}

func (a *windowsApp) toggleAutoStart() {
	settings := a.store.Settings()
	target := !settings.AutoStartEnabled
	if err := autostart.SetEnabled(a.exePath, target); err != nil {
		a.messageBox("开机自启", "更新开机自启失败:\n"+err.Error(), 0x00000010)
		return
	}
	if _, err := a.store.UpdateSettings(func(settings *store.Settings) {
		settings.AutoStartEnabled = target
	}); err != nil {
		a.messageBox("开机自启", "保存设置失败:\n"+err.Error(), 0x00000010)
		return
	}
	a.updateAutoStartButton()
	if err := a.updateTrayIcon(); err != nil {
		a.logger.Printf("update tray icon: %v", err)
	}
}

func (a *windowsApp) applyDataDirChange() {
	if a.cfg.DataDirOverridden {
		a.messageBox("历史路径", "当前路径由环境变量 CLIPKEEPER_DATA_DIR 控制，不能在程序内修改。", 0x00000040)
		return
	}

	targetDir := strings.TrimSpace(a.getControlText(a.pathEdit))
	if targetDir == "" {
		a.messageBox("历史路径", "请输入新的历史目录。", 0x00000010)
		return
	}

	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		a.messageBox("历史路径", "解析目录失败:\n"+err.Error(), 0x00000010)
		return
	}
	if samePath(absTarget, a.cfg.DataDir) {
		a.setStatusText("历史目录未变化")
		return
	}

	newStore, err := store.Open(absTarget)
	if err != nil {
		a.messageBox("历史路径", "打开目标目录失败:\n"+err.Error(), 0x00000010)
		return
	}

	currentEntries, currentSettings := a.store.Snapshot()
	targetEntries, _ := newStore.Snapshot()
	merged := mergeEntries(currentEntries, targetEntries)
	if err := newStore.Replace(merged, currentSettings); err != nil {
		a.messageBox("历史路径", "写入目标目录失败:\n"+err.Error(), 0x00000010)
		return
	}
	if err := PersistDataDir(a.cfg.ConfigPath, absTarget); err != nil {
		a.messageBox("历史路径", "保存配置失败:\n"+err.Error(), 0x00000010)
		return
	}

	a.store = newStore
	a.cfg.DataDir = absTarget
	setWindowText(a.pathEdit, absTarget)
	a.refreshList(true)
	a.setStatusText("历史目录已切换")
}

func (a *windowsApp) copySelected() {
	entry, ok := a.selectedEntry()
	if !ok {
		return
	}
	a.ignoreHash = entry.ContentHash
	a.ignoreUntil = time.Now().Add(3 * time.Second)
	if err := clipboard.WriteText(entry.Content); err != nil {
		a.messageBox("复制失败", err.Error(), 0x00000010)
		return
	}
	a.setStatusText("已复制到剪切板")
}

func (a *windowsApp) deleteSelected() {
	entry, ok := a.selectedEntry()
	if !ok {
		return
	}
	if result := a.messageBox("删除记录", "确定删除当前剪切板记录？", 0x00000024); result != 6 {
		return
	}
	if err := a.store.Delete(entry.ID); err != nil {
		a.messageBox("删除失败", err.Error(), 0x00000010)
		return
	}
	a.refreshList(true)
}

func (a *windowsApp) clearAll() {
	if result := a.messageBox("清空记录", "确定清空一年内的全部剪切板记录？", 0x00000024); result != 6 {
		return
	}
	if err := a.store.Clear(); err != nil {
		a.messageBox("清空失败", err.Error(), 0x00000010)
		return
	}
	a.refreshList(true)
}

func (a *windowsApp) selectedEntry() (store.Entry, bool) {
	index := int(sendMessage(a.listBox, lbGetCurSel, 0, 0))
	if index < 0 || index >= len(a.visibleEntries) {
		return store.Entry{}, false
	}
	return a.visibleEntries[index], true
}

func (a *windowsApp) refreshList(keepSelection bool) {
	if a.listBox == 0 {
		return
	}

	selectedID := ""
	if keepSelection {
		if entry, ok := a.selectedEntry(); ok {
			selectedID = entry.ID
		}
	}

	query := store.Query{
		Search:     a.getControlText(a.searchEdit),
		WithinDays: a.currentFilterDays(),
	}
	a.visibleEntries = a.store.List(query)

	sendMessage(a.listBox, lbReset, 0, 0)
	selectedIndex := -1
	for i, entry := range a.visibleEntries {
		if selectedID != "" && entry.ID == selectedID {
			selectedIndex = i
		}
		sendMessage(a.listBox, lbAddString, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(formatEntryLabel(entry)))))
	}

	if selectedIndex == -1 && len(a.visibleEntries) > 0 {
		selectedIndex = 0
	}
	if selectedIndex >= 0 {
		sendMessage(a.listBox, lbSetCurSel, uintptr(selectedIndex), 0)
	}
	a.updatePreview()
	a.updateAutoStartButton()
}

func (a *windowsApp) updatePreview() {
	entry, ok := a.selectedEntry()
	if !ok {
		setWindowText(a.previewEdit, "")
		enableWindow(a.copyButton, false)
		enableWindow(a.deleteButton, false)
		a.setStatusText(fmt.Sprintf("> %d 条记录在线", len(a.visibleEntries)))
		return
	}

	preview := fmt.Sprintf("时间: %s\r\n\r\n%s", entry.CapturedAt.Local().Format("2006-01-02 15:04:05"), entry.Content)
	setWindowText(a.previewEdit, preview)
	enableWindow(a.copyButton, true)
	enableWindow(a.deleteButton, true)
	a.setStatusText(fmt.Sprintf("> %d 条记录，焦点 %s", len(a.visibleEntries), entry.CapturedAt.Local().Format("2006-01-02 15:04")))
}

func (a *windowsApp) updateAutoStartButton() {
	if a.autoStartButton == 0 {
		return
	}
	label := "启用开机自启"
	if a.store.Settings().AutoStartEnabled {
		label = "自启: 开"
	} else {
		label = "自启: 关"
	}
	setWindowText(a.autoStartButton, label)
}

func (a *windowsApp) currentFilterDays() int {
	if a.filterCombo == 0 {
		return 365
	}
	switch int(sendMessage(a.filterCombo, cbGetCurSel, 0, 0)) {
	case 0:
		return 7
	case 1:
		return 30
	case 2:
		return 365
	default:
		return 0
	}
}

func (a *windowsApp) getControlText(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	length := int(sendMessage(hwnd, wmGetTextLength, 0, 0))
	if length <= 0 {
		return ""
	}
	buffer := make([]uint16, length+1)
	sendMessage(hwnd, wmGetText, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])))
	return syscall.UTF16ToString(buffer)
}

func (a *windowsApp) setStatusText(text string) {
	setWindowText(a.statusLabel, text)
}

func (a *windowsApp) addTrayIcon() error {
	nid := a.trayData()
	if result, _, err := procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); result == 0 {
		return fmt.Errorf("add tray icon: %w", err)
	}
	return nil
}

func (a *windowsApp) updateTrayIcon() error {
	nid := a.trayData()
	if result, _, err := procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&nid))); result == 0 {
		return fmt.Errorf("modify tray icon: %w", err)
	}
	return nil
}

func (a *windowsApp) removeTrayIcon() {
	nid := a.trayData()
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (a *windowsApp) trayData() notifyIconData {
	nid := notifyIconData{
		CbSize:           uint32(unsafe.Sizeof(notifyIconData{})),
		HWnd:             a.hiddenWnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmAppTray,
		HIcon:            a.iconHandle,
	}

	tip := "ClipKeeper 监听中"
	if a.paused {
		tip = "ClipKeeper 已暂停"
	}
	copy(nid.SzTip[:], syscall.StringToUTF16(tip))
	return nid
}

func (a *windowsApp) showTrayMenu() {
	menu, _, err := procCreatePopupMenu.Call()
	if menu == 0 {
		a.logger.Printf("create popup menu: %v", err)
		return
	}

	procAppendMenu.Call(menu, mfString, menuOpen, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("打开历史"))))
	pauseLabel := "暂停监听"
	if a.paused {
		pauseLabel = "恢复监听"
	}
	procAppendMenu.Call(menu, mfString, menuPause, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(pauseLabel))))

	flags := uintptr(mfString | mfUnchecked)
	if a.store.Settings().AutoStartEnabled {
		flags = uintptr(mfString | mfChecked)
	}
	procAppendMenu.Call(menu, flags, menuAutoStart, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("开机自启"))))
	procAppendMenu.Call(menu, mfSeparator, 0, 0)
	procAppendMenu.Call(menu, mfString, menuExit, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("退出"))))

	defer procDestroyMenu.Call(menu)

	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	procSetForegroundWindow.Call(a.hiddenWnd)
	command, _, _ := procTrackPopupMenu.Call(menu, 0x0102, uintptr(cursor.X), uintptr(cursor.Y), 0, a.hiddenWnd, 0)
	if command != 0 {
		a.handleTrayCommand(uint16(command))
	}
}

func (a *windowsApp) exit() {
	a.exiting = true
	if a.mainWnd != 0 {
		procDestroyWindow.Call(a.mainWnd)
		a.mainWnd = 0
	}
	if a.hiddenWnd != 0 {
		procDestroyWindow.Call(a.hiddenWnd)
		a.hiddenWnd = 0
	}
}

func (a *windowsApp) messageBox(title, text string, flags uintptr) int {
	result, _, _ := procMessageBox.Call(a.mainWnd, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))), uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))), flags)
	return int(result)
}

func (a *windowsApp) onTimer(id uintptr) {
	if id != timerPrune {
		return
	}
	if !a.prunePrimed {
		a.prunePrimed = true
		procSetTimer.Call(a.hiddenWnd, timerPrune, 24*60*60*1000, 0)
	}
	removed, err := a.store.Prune(time.Now())
	if err != nil {
		a.logger.Printf("prune history: %v", err)
		return
	}
	if removed > 0 {
		a.refreshList(true)
	}
}

func (a *windowsApp) initMainControls() error {
	a.titleLabel = mustCreateChild(a.mainWnd, "STATIC", "CLIPKEEPER", wsChild|wsVisible, controlTitle)
	a.metaLabel = mustCreateChild(a.mainWnd, "STATIC", "PIXEL CLIPBOARD ARCHIVE", wsChild|wsVisible, controlMeta)
	a.searchHeader = mustCreateChild(a.mainWnd, "STATIC", "检索记录", wsChild|wsVisible, controlSearchHdr)
	a.previewHeader = mustCreateChild(a.mainWnd, "STATIC", "预览与操作", wsChild|wsVisible, controlPreviewHd)
	a.searchEdit = mustCreateChild(a.mainWnd, "EDIT", "", wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll, controlSearch)
	a.filterCombo = mustCreateChild(a.mainWnd, "COMBOBOX", "", wsChild|wsVisible|wsTabStop|wsVScroll|cbsDropdownList, controlFilter)
	a.listBox = mustCreateChild(a.mainWnd, "LISTBOX", "", wsChild|wsVisible|wsBorder|wsVScroll|lbsNotify|lbsNoIntegral|wsTabStop, controlList)
	a.pathLabel = mustCreateChild(a.mainWnd, "STATIC", "历史目录", wsChild|wsVisible, controlPathLabel)
	a.pathEdit = mustCreateChild(a.mainWnd, "EDIT", "", wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll, controlPathEdit)
	a.pathApplyButton = mustCreateChild(a.mainWnd, "BUTTON", "应用路径", wsChild|wsVisible|wsTabStop, controlPathApply)
	a.previewEdit = mustCreateChild(a.mainWnd, "EDIT", "", wsChild|wsVisible|wsBorder|wsVScroll|esMultiline|esAutoVScroll|esReadOnly, controlPreview)
	a.copyButton = mustCreateChild(a.mainWnd, "BUTTON", "复制到剪切板", wsChild|wsVisible|wsTabStop, controlCopy)
	a.deleteButton = mustCreateChild(a.mainWnd, "BUTTON", "删除记录", wsChild|wsVisible|wsTabStop, controlDelete)
	a.clearButton = mustCreateChild(a.mainWnd, "BUTTON", "清空历史", wsChild|wsVisible|wsTabStop, controlClear)
	a.autoStartButton = mustCreateChild(a.mainWnd, "BUTTON", "", wsChild|wsVisible|wsTabStop, controlAutoStart)
	a.statusLabel = mustCreateChild(a.mainWnd, "STATIC", "> SYSTEM READY", wsChild|wsVisible, controlStatus)

	if err := a.initThemeAssets(); err != nil {
		return err
	}

	for _, hwnd := range []uintptr{a.metaLabel, a.searchHeader, a.previewHeader, a.searchEdit, a.filterCombo, a.listBox, a.pathLabel, a.pathEdit, a.pathApplyButton, a.previewEdit, a.copyButton, a.deleteButton, a.clearButton, a.autoStartButton, a.statusLabel} {
		sendMessage(hwnd, wmSetFont, a.uiFont, 1)
	}
	sendMessage(a.titleLabel, wmSetFont, a.titleFont, 1)
	sendMessage(a.previewEdit, emSetReadOnly, 1, 0)
	setWindowText(a.pathEdit, a.cfg.DataDir)

	for _, label := range []string{"最近 7 天", "最近 30 天", "最近 365 天", "全部"} {
		sendMessage(a.filterCombo, cbAddString, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(label))))
	}
	sendMessage(a.filterCombo, cbSetCurSel, 2, 0)
	if a.cfg.DataDirOverridden {
		enableWindow(a.pathEdit, false)
		enableWindow(a.pathApplyButton, false)
	}
	a.updateAutoStartButton()
	a.layoutMainWindow()
	a.refreshList(false)
	return nil
}

func (a *windowsApp) layoutMainWindow() {
	if a.mainWnd == 0 {
		return
	}

	var bounds rect
	if result, _, _ := procGetClientRect.Call(a.mainWnd, uintptr(unsafe.Pointer(&bounds))); result == 0 {
		return
	}

	width := int(bounds.Right - bounds.Left)
	height := int(bounds.Bottom - bounds.Top)
	if width <= 0 || height <= 0 {
		width = 980
		height = 680
	}

	padding := 18
	topInset := 18
	titleHeight := 34
	metaHeight := 18
	headerHeight := 22
	searchHeight := 32
	labelHeight := 20
	pathHeight := 30
	filterWidth := 154
	buttonWidth := 112
	buttonHeight := 32
	statusHeight := 24

	clientWidth := width
	clientHeight := height
	leftWidth := clientWidth/2 - padding*2
	rightLeft := padding + leftWidth + padding
	rightWidth := clientWidth - rightLeft - padding
	contentTop := topInset + titleHeight + 4 + metaHeight + 18
	searchTop := contentTop + headerHeight + 8
	listTop := searchTop + searchHeight + 10
	listHeight := clientHeight - listTop - padding - statusHeight
	buttonTop := clientHeight - padding - statusHeight - buttonHeight
	pathLabelTop := searchTop + 2
	pathEditTop := pathLabelTop + labelHeight + 4
	previewTop := pathEditTop + pathHeight + 12
	previewHeight := buttonTop - previewTop - padding
	pathButtonWidth := 92
	pathEditWidth := rightWidth - pathButtonWidth - 8

	moveWindow(a.titleLabel, padding, topInset, leftWidth, titleHeight)
	moveWindow(a.metaLabel, padding, topInset+titleHeight+4, leftWidth, metaHeight)
	moveWindow(a.searchHeader, padding, contentTop, leftWidth, headerHeight)
	moveWindow(a.previewHeader, rightLeft, contentTop, rightWidth, headerHeight)

	moveWindow(a.searchEdit, padding, searchTop, leftWidth-filterWidth-8, searchHeight)
	moveWindow(a.filterCombo, padding+leftWidth-filterWidth, searchTop, filterWidth, searchHeight+220)
	moveWindow(a.listBox, padding, listTop, leftWidth, listHeight)

	moveWindow(a.pathLabel, rightLeft, pathLabelTop, rightWidth, labelHeight)
	moveWindow(a.pathEdit, rightLeft, pathEditTop, pathEditWidth, pathHeight)
	moveWindow(a.pathApplyButton, rightLeft+pathEditWidth+8, pathEditTop, pathButtonWidth, pathHeight)
	moveWindow(a.previewEdit, rightLeft, previewTop, rightWidth, previewHeight)
	moveWindow(a.copyButton, rightLeft, buttonTop, buttonWidth, buttonHeight)
	moveWindow(a.deleteButton, rightLeft+buttonWidth+8, buttonTop, buttonWidth, buttonHeight)
	moveWindow(a.clearButton, rightLeft+buttonWidth*2+16, buttonTop, buttonWidth, buttonHeight)
	moveWindow(a.autoStartButton, rightLeft, buttonTop-buttonHeight-10, buttonWidth, buttonHeight)
	moveWindow(a.statusLabel, padding, clientHeight-statusHeight, clientWidth-padding*2, statusHeight)
}

func windowProc(hwnd, msgValue, wParam, lParam uintptr) uintptr {
	app := currentWindowsApp
	if app == nil {
		return defWindowProc(hwnd, uint32(msgValue), wParam, lParam)
	}

	switch hwnd {
	case app.mainWnd:
		return app.mainWindowProc(hwnd, uint32(msgValue), wParam, lParam)
	case app.hiddenWnd:
		return app.hiddenWindowProc(hwnd, uint32(msgValue), wParam, lParam)
	default:
		return defWindowProc(hwnd, uint32(msgValue), wParam, lParam)
	}
}

func (a *windowsApp) mainWindowProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmSize:
		if uint32(wParam) == sizeMinimized && !a.exiting {
			a.hideToTray()
			return 0
		}
		a.layoutMainWindow()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		a.paintMainWindow(hwnd)
		return 0
	case wmCtlColorStatic, wmCtlColorEdit, wmCtlColorListBox, wmCtlColorBtn:
		return a.handleCtlColor(message, wParam, lParam)
	case wmCommand:
		a.handleMainCommand(loword(wParam), hiword(wParam))
		return 0
	case wmClose:
		if a.exiting {
			procDestroyWindow.Call(hwnd)
		} else {
			a.hideToTray()
		}
		return 0
	case wmDestroy:
		a.mainWnd = 0
		return 0
	default:
		return defWindowProc(hwnd, message, wParam, lParam)
	}
}

func (a *windowsApp) hiddenWindowProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCommand:
		a.handleTrayCommand(loword(wParam))
		return 0
	case wmClipboardUpdate:
		a.onClipboardUpdate()
		return 0
	case wmTimer:
		a.onTimer(wParam)
		return 0
	case wmAppTray:
		switch uint32(lParam) {
		case wmLeftButtonUp:
			a.showMainWindow()
		case wmRightButtonUp:
			a.showTrayMenu()
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	default:
		return defWindowProc(hwnd, message, wParam, lParam)
	}
}

func (a *windowsApp) handleMainCommand(controlID, code uint16) {
	switch controlID {
	case controlSearch:
		if code == enChange {
			a.refreshList(true)
		}
	case controlFilter:
		if code == selChanged {
			a.refreshList(true)
		}
	case controlList:
		if code == selChanged {
			a.updatePreview()
		}
	case controlCopy:
		if code == bnClicked {
			a.copySelected()
		}
	case controlDelete:
		if code == bnClicked {
			a.deleteSelected()
		}
	case controlClear:
		if code == bnClicked {
			a.clearAll()
		}
	case controlAutoStart:
		if code == bnClicked {
			a.toggleAutoStart()
		}
	case controlPathApply:
		if code == bnClicked {
			a.applyDataDirChange()
		}
	}
}

func (a *windowsApp) handleTrayCommand(commandID uint16) {
	switch commandID {
	case menuOpen:
		a.showMainWindow()
	case menuPause:
		a.togglePaused()
	case menuAutoStart:
		a.toggleAutoStart()
	case menuExit:
		a.exit()
	}
}

func registerWindowClass(instance uintptr, className string, callback uintptr, icon uintptr) error {
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    callback,
		Instance:   instance,
		Icon:       icon,
		Cursor:     cursor,
		Background: 0,
		ClassName:  syscall.StringToUTF16Ptr(className),
		IconSm:     icon,
	}
	if atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		const errorClassAlreadyExists = 1410
		if !errors.Is(err, syscall.Errno(errorClassAlreadyExists)) {
			return fmt.Errorf("register class %s: %w", className, err)
		}
	}
	return nil
}

func createWindow(instance uintptr, className, title string, style uintptr, x, y, width, height int, parent uintptr) (uintptr, error) {
	hwnd, _, err := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(className))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		style,
		uintptr(x),
		uintptr(y),
		uintptr(width),
		uintptr(height),
		parent,
		0,
		instance,
		0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("create window %s: %w", className, err)
	}
	return hwnd, nil
}

func mustCreateChild(parent uintptr, className, title string, style uintptr, id uintptr) uintptr {
	instance, _, _ := procGetModuleHandle.Call(0)
	hwnd, _, err := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(className))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		style,
		0,
		0,
		100,
		24,
		parent,
		id,
		instance,
		0,
	)
	if hwnd == 0 {
		panic(fmt.Errorf("create child %s: %w", className, err))
	}
	return hwnd
}

func formatEntryLabel(entry store.Entry) string {
	singleLine := strings.ReplaceAll(entry.Content, "\n", " ")
	if len([]rune(singleLine)) > 42 {
		singleLine = string([]rune(singleLine)[:42]) + "..."
	}
	return entry.CapturedAt.Local().Format("01-02 15:04") + "  " + singleLine
}

func moveWindow(hwnd uintptr, x, y, width, height int) {
	procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 1)
}

func hideWindow(hwnd uintptr) {
	procShowWindow.Call(hwnd, swHide)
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

func setWindowText(hwnd uintptr, text string) {
	procSetWindowText.Call(hwnd, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))))
}

func enableWindow(hwnd uintptr, enabled bool) {
	var value uintptr
	if enabled {
		value = 1
	}
	procEnableWindow.Call(hwnd, value)
}

func sendMessage(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	result, _, _ := procSendMessage.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func defWindowProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	result, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func (a *windowsApp) initThemeAssets() error {
	if a.uiFont == 0 {
		a.uiFont = createFontHandle(-18, 0, "NSimSun")
	}
	if a.titleFont == 0 {
		a.titleFont = createFontHandle(-26, fwBold, "Terminal")
	}
	if a.uiFont == 0 || a.titleFont == 0 {
		return fmt.Errorf("create UI fonts")
	}
	if a.backgroundBrush == 0 {
		a.backgroundBrush = createSolidBrush(20, 24, 15)
	}
	if a.panelBrush == 0 {
		a.panelBrush = createSolidBrush(34, 41, 26)
	}
	if a.buttonBrush == 0 {
		a.buttonBrush = createSolidBrush(58, 70, 40)
	}
	if a.backgroundBrush == 0 || a.panelBrush == 0 || a.buttonBrush == 0 {
		return fmt.Errorf("create UI brushes")
	}
	return nil
}

func (a *windowsApp) paintMainWindow(hwnd uintptr) {
	if a.backgroundBrush == 0 {
		return
	}
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.Paint)), a.backgroundBrush)
	procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (a *windowsApp) handleCtlColor(message uint32, wParam, lParam uintptr) uintptr {
	hdc := wParam
	child := lParam

	switch child {
	case a.titleLabel:
		procSetBkMode.Call(hdc, transparentBk)
		procSetTextColor.Call(hdc, rgb(166, 255, 96))
		return a.backgroundBrush
	case a.metaLabel, a.searchHeader, a.previewHeader:
		procSetBkMode.Call(hdc, transparentBk)
		procSetTextColor.Call(hdc, rgb(120, 150, 88))
		return a.backgroundBrush
	case a.pathLabel, a.statusLabel:
		procSetBkMode.Call(hdc, transparentBk)
		procSetTextColor.Call(hdc, rgb(220, 245, 186))
		return a.backgroundBrush
	case a.searchEdit, a.pathEdit, a.previewEdit, a.filterCombo:
		procSetTextColor.Call(hdc, rgb(232, 255, 214))
		procSetBkColor.Call(hdc, rgb(34, 41, 26))
		return a.panelBrush
	case a.listBox:
		procSetTextColor.Call(hdc, rgb(210, 245, 168))
		procSetBkColor.Call(hdc, rgb(34, 41, 26))
		return a.panelBrush
	case a.copyButton, a.deleteButton, a.clearButton, a.autoStartButton, a.pathApplyButton:
		procSetTextColor.Call(hdc, rgb(232, 255, 214))
		procSetBkColor.Call(hdc, rgb(58, 70, 40))
		return a.buttonBrush
	default:
		if message == wmCtlColorStatic {
			procSetBkMode.Call(hdc, transparentBk)
			procSetTextColor.Call(hdc, rgb(220, 245, 186))
			return a.backgroundBrush
		}
		return a.panelBrush
	}
}

func createFontHandle(height int32, weight int32, face string) uintptr {
	handle, _, _ := procCreateFont.Call(
		uintptr(int(height)),
		0,
		0,
		0,
		uintptr(int(weight)),
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(face))),
	)
	return handle
}

func createSolidBrush(r, g, b byte) uintptr {
	handle, _, _ := procCreateSolidBrush.Call(rgb(r, g, b))
	return handle
}

func rgb(r, g, b byte) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func loword(value uintptr) uint16 {
	return uint16(value & 0xffff)
}

func hiword(value uintptr) uint16 {
	return uint16((value >> 16) & 0xffff)
}
