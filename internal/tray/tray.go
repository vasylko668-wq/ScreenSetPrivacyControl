package tray

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"screensetprivacycontrol/internal/brightness"
	"screensetprivacycontrol/internal/config"
	"screensetprivacycontrol/internal/privacy"
	"screensetprivacycontrol/internal/screenoff"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procShowWindow          = user32.NewProc("ShowWindow")
	procUpdateWindow        = user32.NewProc("UpdateWindow")
	procLoadIconW           = user32.NewProc("LoadIconW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx    = user32.NewProc("TrackPopupMenuEx")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procRegisterHotKey      = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey    = user32.NewProc("UnregisterHotKey")
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procSetWindowTextW      = user32.NewProc("SetWindowTextW")
	procGetKeyState         = user32.NewProc("GetKeyState")
	procSetFocus            = user32.NewProc("SetFocus")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procPostMessageW        = user32.NewProc("PostMessageW")

	gdi32              = syscall.NewLazyDLL("gdi32.dll")
	procCreateFontW    = gdi32.NewProc("CreateFontW")
	procGetStockObject = gdi32.NewProc("GetStockObject")

	shell32              = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueW  = advapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")

	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy        = 0x0002
	wmCommand        = 0x0111
	wmHotKey         = 0x0312
	wmKeyDown        = 0x0100
	wmSysKeyDown     = 0x0104
	wmSetFont        = 0x0030
	wmAppTray        = 0x8001
	wmAppStatus      = 0x8020
	wmRButtonUp      = 0x0205
	wmLButtonDblClk  = 0x0203
	nimAdd           = 0x00000000
	nimModify        = 0x00000001
	nimDelete        = 0x00000002
	nifMessage       = 0x00000001
	nifIcon          = 0x00000002
	nifTip           = 0x00000004
	mfString         = 0x00000000
	mfPopup          = 0x00000010
	mfSeparator      = 0x00000800
	mfChecked        = 0x00000008
	mfGrayed         = 0x00000001
	tpmReturnCmd     = 0x0100
	tpmNonotify      = 0x0080
	modNoRepeat      = 0x4000
	hkScreenOffID    = 1
	hkPrivacyID      = 2
	cmdScreenOff     = 101
	cmdPrivacy       = 102
	cmdHotkeyCfg     = 103
	cmdDim40         = 140
	cmdDim60         = 160
	cmdDim80         = 180
	cmdAutostart     = 104
	cmdExit          = 105
	hkcuRunKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	appRegName       = "ScreenSetPrivacyControl"
	wsOverlapped     = 0x00000000
	wsCaption        = 0x00C00000
	wsSysMenu        = 0x00080000
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsBorder         = 0x00800000
	wsTabStop        = 0x00010000
	bsDefPushButton  = 0x00000001
	bsPushButton     = 0x00000000
	ssCenter         = 0x00000001
	ssNotify         = 0x00000100
	swShow           = 5
)

type point struct{ X, Y int32 }
type msgStruct struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconDataW struct {
	CbSize           uint32
	Hwnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
}

type Controller struct {
	cfg        *config.Store
	priv       *privacy.Manager
	scrOff     *screenoff.Controller
	hwnd       uintptr
	hInst      uintptr
	icon       uintptr
	privActive bool
}

var activeTray *Controller

func NewController(cfg *config.Store, priv *privacy.Manager, scrOff *screenoff.Controller) *Controller {
	c := &Controller{
		cfg:    cfg,
		priv:   priv,
		scrOff: scrOff,
	}
	activeTray = c
	return c
}

func (c *Controller) NotifyPrivacyState(active bool) {
	if c.hwnd != 0 {
		val := uintptr(0)
		if active {
			val = 1
		}
		procPostMessageW.Call(c.hwnd, wmAppStatus, val, 0)
	}
}

func (c *Controller) Run() {
	runtime.LockOSThread()
	hInst, _, _ := procGetModuleHandleW.Call(0)
	c.hInst = hInst

	className, _ := syscall.UTF16PtrFromString("ScreenSetPrivacyTrayClass")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hInst,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	c.hwnd = hwnd

	icon, _, _ := procLoadIconW.Call(hInst, 1)
	if icon == 0 {
		icon, _, _ = procLoadIconW.Call(0, 32512) // IDI_APPLICATION fallback
	}
	c.icon = icon

	nid := c.buildNID(nimAdd)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	defer func() {
		del := c.buildNID(nimDelete)
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&del)))
	}()

	c.registerConfiguredHotkeys(true)
	defer func() {
		procUnregisterHotKey.Call(hwnd, hkScreenOffID)
		procUnregisterHotKey.Call(hwnd, hkPrivacyID)
	}()

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (c *Controller) buildNID(action uint32) notifyIconDataW {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = c.hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmAppTray
	nid.HIcon = c.icon

	tip := "ScreenSetPrivacyControl"
	if c.privActive {
		tip = "ScreenSetPrivacyControl — Private Window Active"
	}
	u16, _ := syscall.UTF16FromString(tip)
	copy(nid.SzTip[:], u16)
	return nid
}

func (c *Controller) registerConfiguredHotkeys(warnOnConflict bool) {
	procUnregisterHotKey.Call(c.hwnd, hkScreenOffID)
	procUnregisterHotKey.Call(c.hwnd, hkPrivacyID)

	d := c.cfg.Get()
	var conflicts []string

	r1, _, _ := procRegisterHotKey.Call(c.hwnd, hkScreenOffID, uintptr(d.ScreenOffHotkey.Modifiers|modNoRepeat), uintptr(d.ScreenOffHotkey.VK))
	if r1 == 0 {
		conflicts = append(conflicts, fmt.Sprintf("Screen Off (%s)", d.ScreenOffHotkey))
	}

	r2, _, _ := procRegisterHotKey.Call(c.hwnd, hkPrivacyID, uintptr(d.PrivacyHotkey.Modifiers|modNoRepeat), uintptr(d.PrivacyHotkey.VK))
	if r2 == 0 {
		conflicts = append(conflicts, fmt.Sprintf("Private Window (%s)", d.PrivacyHotkey))
	}

	if warnOnConflict && len(conflicts) > 0 {
		msg := "The following hotkey is already reserved by Windows or another app:\n\n"
		for _, item := range conflicts {
			msg += "• " + item + "\n"
		}
		msg += "\nOpen Tray → Settings → Hotkey Configuration to assign a free combination."
		showMsgBox(c.hwnd, "ScreenSetPrivacyControl — Hotkey Conflict", msg, 0x30)
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	c := activeTray
	if c == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}

	switch msg {
	case wmAppStatus:
		c.privActive = wParam != 0
		nid := c.buildNID(nimModify)
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
		return 0

	case wmHotKey:
		if wParam == hkScreenOffID {
			c.scrOff.Activate()
		} else if wParam == hkPrivacyID {
			c.priv.Toggle()
		}
		return 0

	case wmAppTray:
		if lParam == wmRButtonUp {
			c.showContextMenu()
		} else if lParam == wmLButtonDblClk {
			c.priv.Toggle()
		}
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (c *Controller) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	d := c.cfg.Get()

	scrTxt, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Screen Off (%s)", d.ScreenOffHotkey))
	procAppendMenuW.Call(hMenu, mfString, cmdScreenOff, uintptr(unsafe.Pointer(scrTxt)))

	privLabel := fmt.Sprintf("Toggle Private Window (%s)", d.PrivacyHotkey)
	privFlags := uintptr(mfString)
	if c.priv.IsActive() {
		privFlags |= mfChecked
	}
	privTxt, _ := syscall.UTF16PtrFromString(privLabel)
	procAppendMenuW.Call(hMenu, privFlags, cmdPrivacy, uintptr(unsafe.Pointer(privTxt)))

	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	// Settings submenu
	settingsMenu, _, _ := procCreatePopupMenu.Call()
	hkTxt, _ := syscall.UTF16PtrFromString("Hotkey Configuration...")
	procAppendMenuW.Call(settingsMenu, mfString, cmdHotkeyCfg, uintptr(unsafe.Pointer(hkTxt)))

	// Dim Level submenu gated by live monitor brightness
	dimMenu, _, _ := procCreatePopupMenu.Call()
	curBright := brightness.CurrentPercent(c.priv.AnchorMonitor())
	allow40, allow60, allow80, maxSafe := brightness.AllowedDimLevels(curBright)
	activeDim := d.DimPercent
	if activeDim > maxSafe {
		activeDim = maxSafe
		c.cfg.SetDimPercent(activeDim)
	}

	addDimOption(dimMenu, "40%", cmdDim40, activeDim == 40, allow40)
	addDimOption(dimMenu, "60%", cmdDim60, activeDim == 60, allow60)
	addDimOption(dimMenu, "80%", cmdDim80, activeDim == 80, allow80)

	dimSubTxt, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Dim Level (Brightness: %d%%)", curBright))
	procAppendMenuW.Call(settingsMenu, mfPopup, dimMenu, uintptr(unsafe.Pointer(dimSubTxt)))

	settingsTxt, _ := syscall.UTF16PtrFromString("Settings")
	procAppendMenuW.Call(hMenu, mfPopup, settingsMenu, uintptr(unsafe.Pointer(settingsTxt)))

	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	autoFlags := uintptr(mfString)
	if isAutostartEnabled() {
		autoFlags |= mfChecked
	}
	autoTxt, _ := syscall.UTF16PtrFromString("Start with Windows")
	procAppendMenuW.Call(hMenu, autoFlags, cmdAutostart, uintptr(unsafe.Pointer(autoTxt)))

	exitTxt, _ := syscall.UTF16PtrFromString("Exit")
	procAppendMenuW.Call(hMenu, mfString, cmdExit, uintptr(unsafe.Pointer(exitTxt)))

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(c.hwnd)

	cmdID, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		tpmReturnCmd|tpmNonotify,
		uintptr(pt.X), uintptr(pt.Y),
		c.hwnd,
		0,
	)

	switch cmdID {
	case cmdScreenOff:
		c.scrOff.Activate()
	case cmdPrivacy:
		c.priv.Toggle()
	case cmdHotkeyCfg:
		c.openHotkeyDialog()
	case cmdDim40:
		c.cfg.SetDimPercent(40)
		c.priv.RefreshDimLevel()
	case cmdDim60:
		c.cfg.SetDimPercent(60)
		c.priv.RefreshDimLevel()
	case cmdDim80:
		c.cfg.SetDimPercent(80)
		c.priv.RefreshDimLevel()
	case cmdAutostart:
		setAutostart(!isAutostartEnabled())
	case cmdExit:
		procDestroyWindow.Call(c.hwnd)
	}
}

func addDimOption(menu uintptr, label string, id uintptr, checked, enabled bool) {
	flags := uintptr(mfString)
	if checked {
		flags |= mfChecked
	}
	if !enabled {
		flags |= mfGrayed
	}
	txt, _ := syscall.UTF16PtrFromString(label)
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(txt)))
}

// --- Native Win32 Hotkey Configuration Dialog ---

type hkDialogState struct {
	dlgHwnd     uintptr
	boxScrOff   uintptr
	boxPrivacy  uintptr
	activeField int // 1 = ScreenOff, 2 = Privacy
	scrOffSpec  config.HotkeySpec
	privSpec    config.HotkeySpec
	saved       bool
}

var activeDlg *hkDialogState

func (c *Controller) openHotkeyDialog() {
	if activeDlg != nil && activeDlg.dlgHwnd != 0 {
		procSetForegroundWindow.Call(activeDlg.dlgHwnd)
		return
	}

	d := c.cfg.Get()
	st := &hkDialogState{
		activeField: 1,
		scrOffSpec:  d.ScreenOffHotkey,
		privSpec:    d.PrivacyHotkey,
	}
	activeDlg = st
	defer func() { activeDlg = nil }()

	clsName, _ := syscall.UTF16PtrFromString("ScreenSetHotkeyDlgClass")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(hotkeyDlgProc),
		HInstance:     c.hInst,
		HbrBackground: 6, // COLOR_WINDOW + 1
		LpszClassName: clsName,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	scrW, _, _ := procGetSystemMetrics.Call(0)
	scrH, _, _ := procGetSystemMetrics.Call(1)
	w, h := int32(390), int32(220)
	x := (int32(scrW) - w) / 2
	y := (int32(scrH) - h) / 2

	title, _ := syscall.UTF16PtrFromString("ScreenSetPrivacyControl — Hotkey Configuration")
	dlg, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsName)),
		uintptr(unsafe.Pointer(title)),
		wsOverlapped|wsCaption|wsSysMenu,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		c.hwnd, 0, c.hInst, 0,
	)
	st.dlgHwnd = dlg

	fontName, _ := syscall.UTF16PtrFromString("Segoe UI")
	hFont, _, _ := procCreateFontW.Call(uintptr(^uint32(13)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))
	if hFont == 0 {
		hFont, _, _ = procGetStockObject.Call(17)
	}

	addCtrl := func(cls, text string, style uint32, cx, cy, cw, ch int32, id uintptr) uintptr {
		pCls, _ := syscall.UTF16PtrFromString(cls)
		pTxt, _ := syscall.UTF16PtrFromString(text)
		ctrl, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(pCls)), uintptr(unsafe.Pointer(pTxt)),
			uintptr(wsChild|wsVisible|style), uintptr(cx), uintptr(cy), uintptr(cw), uintptr(ch), dlg, id, c.hInst, 0)
		procPostMessageW.Call(ctrl, wmSetFont, hFont, 1)
		return ctrl
	}

	addCtrl("STATIC", "Click a box below and press your desired key combination:", 0, 16, 14, 345, 22, 0)
	addCtrl("STATIC", "Screen Off:", 0, 16, 48, 120, 24, 0)
	st.boxScrOff = addCtrl("STATIC", st.scrOffSpec.String(), wsBorder|ssCenter|ssNotify, 145, 44, 215, 26, 201)

	addCtrl("STATIC", "Private Window:", 0, 16, 86, 120, 24, 0)
	st.boxPrivacy = addCtrl("STATIC", st.privSpec.String(), wsBorder|ssCenter|ssNotify, 145, 82, 215, 26, 202)

	addCtrl("BUTTON", "Save", bsDefPushButton|wsTabStop, 185, 134, 82, 30, 1)
	addCtrl("BUTTON", "Cancel", bsPushButton|wsTabStop, 278, 134, 82, 30, 2)

	procShowWindow.Call(dlg, swShow)
	procUpdateWindow.Call(dlg)
	procSetFocus.Call(dlg)

	var msg msgStruct
	for st.dlgHwnd != 0 {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if msg.Message == wmKeyDown || msg.Message == wmSysKeyDown {
			handleHotkeyCapture(st, uint32(msg.WParam))
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if st.saved {
		c.cfg.SetHotkeys(st.scrOffSpec, st.privSpec)
		c.registerConfiguredHotkeys(true)
	}
}

func handleHotkeyCapture(st *hkDialogState, vk uint32) {
	// Ignore standalone modifier key presses
	if vk == 0x10 || vk == 0x11 || vk == 0x12 || vk == 0x5B || vk == 0x5C ||
		vk == 0xA0 || vk == 0xA1 || vk == 0xA2 || vk == 0xA3 || vk == 0xA4 || vk == 0xA5 {
		return
	}
	var mods uint32
	if isKeyDown(0x11) {
		mods |= config.ModControl
	}
	if isKeyDown(0x12) {
		mods |= config.ModAlt
	}
	if isKeyDown(0x10) {
		mods |= config.ModShift
	}
	if isKeyDown(0x5B) || isKeyDown(0x5C) {
		mods |= config.ModWin
	}
	if mods == 0 {
		return // Require at least one modifier key for global safety
	}

	spec := config.HotkeySpec{Modifiers: mods, VK: vk}
	if st.activeField == 1 {
		st.scrOffSpec = spec
		setControlText(st.boxScrOff, spec.String())
	} else {
		st.privSpec = spec
		setControlText(st.boxPrivacy, spec.String())
	}
}

func isKeyDown(vk int) bool {
	s, _, _ := procGetKeyState.Call(uintptr(vk))
	return (uint16(s) & 0x8000) != 0
}

func setControlText(hwnd uintptr, txt string) {
	p, _ := syscall.UTF16PtrFromString(txt)
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func hotkeyDlgProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeDlg
	switch msg {
	case wmCommand:
		id := uint16(wParam & 0xFFFF)
		if st != nil {
			switch id {
			case 201:
				st.activeField = 1
				setControlText(st.boxScrOff, "[Press keys...] "+st.scrOffSpec.String())
				setControlText(st.boxPrivacy, st.privSpec.String())
				procSetFocus.Call(hwnd)
			case 202:
				st.activeField = 2
				setControlText(st.boxPrivacy, "[Press keys...] "+st.privSpec.String())
				setControlText(st.boxScrOff, st.scrOffSpec.String())
				procSetFocus.Call(hwnd)
			case 1:
				if st.scrOffSpec == st.privSpec {
					showMsgBox(hwnd, "Duplicate Hotkey", "Screen Off and Private Window must use different hotkeys.", 0x30)
					return 0
				}
				st.saved = true
				procDestroyWindow.Call(hwnd)
				st.dlgHwnd = 0
			case 2:
				procDestroyWindow.Call(hwnd)
				st.dlgHwnd = 0
			}
		}
		return 0
	case wmDestroy:
		if st != nil {
			st.dlgHwnd = 0
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func showMsgBox(owner uintptr, title, text string, flags uint32) {
	pTitle, _ := syscall.UTF16PtrFromString(title)
	pText, _ := syscall.UTF16PtrFromString(text)
	procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(pText)), uintptr(unsafe.Pointer(pTitle)), uintptr(flags))
}

func isAutostartEnabled() bool {
	var hKey uintptr
	sub, _ := syscall.UTF16PtrFromString(hkcuRunKey)
	if r, _, _ := procRegOpenKeyExW.Call(0x80000001, uintptr(unsafe.Pointer(sub)), 0, 0x20019, uintptr(unsafe.Pointer(&hKey))); r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)
	valName, _ := syscall.UTF16PtrFromString(appRegName)
	r, _, _ := procRegQueryValueW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, 0, 0, 0)
	return r == 0
}

func setAutostart(enable bool) {
	var hKey uintptr
	sub, _ := syscall.UTF16PtrFromString(hkcuRunKey)
	if r, _, _ := procRegOpenKeyExW.Call(0x80000001, uintptr(unsafe.Pointer(sub)), 0, 0x20006, uintptr(unsafe.Pointer(&hKey))); r != 0 {
		return
	}
	defer procRegCloseKey.Call(hKey)
	valName, _ := syscall.UTF16PtrFromString(appRegName)
	if !enable {
		procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmdStr, _ := syscall.UTF16FromString(`"` + exe + `"`)
	procRegSetValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, 1, uintptr(unsafe.Pointer(&cmdStr[0])), uintptr(len(cmdStr)*2))
}