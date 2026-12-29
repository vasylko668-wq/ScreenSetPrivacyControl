package privacy

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"screensetprivacycontrol/internal/brightness"
	"screensetprivacycontrol/internal/config"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procShowWindow          = user32.NewProc("ShowWindow")
	procIsWindow            = user32.NewProc("IsWindow")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsIconic            = user32.NewProc("IsIconic")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procGetWindow           = user32.NewProc("GetWindow")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procSetLayeredWinAttr   = user32.NewProc("SetLayeredWindowAttributes")
	procInvalidateRect      = user32.NewProc("InvalidateRect")
	procBeginPaint          = user32.NewProc("BeginPaint")
	procEndPaint            = user32.NewProc("EndPaint")
	procFillRect            = user32.NewProc("FillRect")
	procSetTimer            = user32.NewProc("SetTimer")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetDpiForWindow     = user32.NewProc("GetDpiForWindow")

	gdi32               = syscall.NewLazyDLL("gdi32.dll")
	procCreateSolidBr   = gdi32.NewProc("CreateSolidBrush")
	procCreatePen       = gdi32.NewProc("CreatePen")
	procSelectObject    = gdi32.NewProc("SelectObject")
	procDeleteObject    = gdi32.NewProc("DeleteObject")
	procRoundRect       = gdi32.NewProc("RoundRect")
	procGetStockObject  = gdi32.NewProc("GetStockObject")

	dwmapi               = syscall.NewLazyDLL("dwmapi.dll")
	procDwmGetWindowAttr = dwmapi.NewProc("DwmGetWindowAttribute")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")

	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
)

const (
	wsPopup              = 0x80000000
	wsExToolWindow       = 0x00000080
	wsExLayered          = 0x00080000
	wsExTransparent      = 0x00000020
	wsExNoActivate       = 0x08000000
	lwaAlpha             = 0x00000002
	swHide               = 0
	swpNoActivate        = 0x0010
	swpShowWindow        = 0x0040
	swpNoMove            = 0x0002
	swpNoSize            = 0x0001
	gwHwndPrev           = 3
	gaRoot               = 2
	monitorDefaultToNull = 0
	dwmwaExtendedBounds  = 9
	dwmwaCornerPref      = 33
	dwmwcpRound          = 2
	wmPaint              = 0x000F
	wmTimer              = 0x0113
	wmAppToggle          = 0x8001
	wmAppRefresh         = 0x8002
	timerSyncID          = 1
	nullBrush            = 5
)

type rect struct{ Left, Top, Right, Bottom int32 }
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

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type Manager struct {
	cfg           *config.Store
	onStateChange func(active bool)

	mu            sync.RWMutex
	threadID      uint32
	overlayHwnd   uintptr
	targetHwnd    uintptr
	anchorMonitor uintptr
	visible       bool
	lastRect      rect
	lastAlpha     byte
}

var activeMgr *Manager

func NewManager(cfg *config.Store, onStateChange func(active bool)) *Manager {
	m := &Manager{
		cfg:           cfg,
		onStateChange: onStateChange,
	}
	activeMgr = m
	return m
}

func (m *Manager) Run() {
	runtime.LockOSThread()
	tid, _, _ := procGetCurrentThreadId.Call()
	m.mu.Lock()
	m.threadID = uint32(tid)
	m.mu.Unlock()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("ScreenSetPrivacyOverlayClass")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(overlayWndProc),
		HInstance:     hInst,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		wsExToolWindow|wsExLayered|wsExTransparent|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		wsPopup,
		0, 0, 100, 100,
		0, 0, hInst, 0,
	)
	m.mu.Lock()
	m.overlayHwnd = hwnd
	m.mu.Unlock()

	cornerPref := uint32(dwmwcpRound)
	procDwmSetWindowAttr.Call(hwnd, dwmwaCornerPref, uintptr(unsafe.Pointer(&cornerPref)), unsafe.Sizeof(cornerPref))

	procSetTimer.Call(hwnd, timerSyncID, 35, 0)

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		switch msg.Message {
		case wmAppToggle:
			m.toggleOnThread()
		case wmAppRefresh:
			m.applyAlphaAndSync()
		default:
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func (m *Manager) Toggle() {
	m.mu.RLock()
	tid := m.threadID
	m.mu.RUnlock()
	if tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmAppToggle, 0, 0)
	}
}

func (m *Manager) RefreshDimLevel() {
	m.mu.RLock()
	tid := m.threadID
	m.mu.RUnlock()
	if tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmAppRefresh, 0, 0)
	}
}

func (m *Manager) IsActive() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.targetHwnd != 0
}

func (m *Manager) AnchorMonitor() uintptr {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.anchorMonitor
}

func overlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTimer:
		if wParam == timerSyncID && activeMgr != nil {
			activeMgr.syncOverlay()
		}
		return 0
	case wmPaint:
		if activeMgr != nil {
			activeMgr.paint(hwnd)
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (m *Manager) toggleOnThread() {
	m.mu.RLock()
	curTarget := m.targetHwnd
	m.mu.RUnlock()

	// Single-window lock: pressing the hotkey again anywhere exits Privacy Mode.
	if curTarget != 0 {
		m.disengage()
		return
	}

	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 || fg == m.overlayHwnd {
		return
	}
	root, _, _ := procGetAncestor.Call(fg, gaRoot)
	if root != 0 {
		fg = root
	}
	if fg == 0 || fg == m.overlayHwnd {
		return
	}

	mon, _, _ := procMonitorFromWindow.Call(fg, monitorDefaultToNull)
	if mon == 0 {
		return
	}

	m.mu.Lock()
	m.targetHwnd = fg
	m.anchorMonitor = mon
	m.lastRect = rect{}
	m.lastAlpha = 0
	m.mu.Unlock()

	m.applyAlphaAndSync()
	if m.onStateChange != nil {
		m.onStateChange(true)
	}
}

func (m *Manager) disengage() {
	m.mu.Lock()
	wasActive := m.targetHwnd != 0
	m.targetHwnd = 0
	m.anchorMonitor = 0
	m.lastRect = rect{}
	m.lastAlpha = 0
	if m.visible && m.overlayHwnd != 0 {
		procShowWindow.Call(m.overlayHwnd, swHide)
		m.visible = false
	}
	m.mu.Unlock()

	if wasActive && m.onStateChange != nil {
		m.onStateChange(false)
	}
}

func (m *Manager) applyAlphaAndSync() {
	m.mu.RLock()
	target := m.targetHwnd
	mon := m.anchorMonitor
	hwnd := m.overlayHwnd
	m.mu.RUnlock()

	if target == 0 || hwnd == 0 {
		return
	}

	// Enforce brightness-aware cap so dimmed window never goes pitch-black
	curBright := brightness.CurrentPercent(mon)
	_, _, _, maxSafe := brightness.AllowedDimLevels(curBright)
	desired := m.cfg.Get().DimPercent
	if desired > maxSafe {
		desired = maxSafe
		m.cfg.SetDimPercent(desired)
	}

	alpha := byte((desired * 255) / 100)
	if alpha != m.lastAlpha {
		procSetLayeredWinAttr.Call(hwnd, 0, uintptr(alpha), lwaAlpha)
		m.lastAlpha = alpha
	}
	m.syncOverlay()
}

func (m *Manager) syncOverlay() {
	m.mu.RLock()
	target := m.targetHwnd
	anchorMon := m.anchorMonitor
	hwnd := m.overlayHwnd
	m.mu.RUnlock()

	if target == 0 || hwnd == 0 {
		return
	}

	// If window was closed, exit Privacy Mode completely
	exists, _, _ := procIsWindow.Call(target)
	if exists == 0 {
		m.disengage()
		return
	}

	// If minimized to taskbar, keep armed in memory but hide overlay until restored
	iconic, _, _ := procIsIconic.Call(target)
	vis, _, _ := procIsWindowVisible.Call(target)
	if iconic != 0 || vis == 0 {
		if m.visible {
			procShowWindow.Call(hwnd, swHide)
			m.visible = false
			m.lastRect = rect{}
		}
		return
	}

	// v1.0.0 rule: if moved to a different monitor, Privacy Mode disengages
	curMon, _, _ := procMonitorFromWindow.Call(target, monitorDefaultToNull)
	if curMon != 0 && curMon != anchorMon {
		m.disengage()
		return
	}

	bounds, ok := extendedWindowBounds(target)
	if !ok {
		return
	}
	w := bounds.Right - bounds.Left
	h := bounds.Bottom - bounds.Top
	if w <= 0 || h <= 0 {
		return
	}

	// Place overlay immediately above targetHwnd in Z-order (never HWND_TOPMOST over unrelated apps)
	insertAfter := uintptr(0) // HWND_TOP if target is already top-most in normal band
	prev, _, _ := procGetWindow.Call(target, gwHwndPrev)
	if prev != 0 && prev != hwnd {
		insertAfter = prev
	}

	flags := uintptr(swpNoActivate)
	if !m.visible {
		flags |= swpShowWindow
	}
	if bounds == m.lastRect && m.visible {
		flags |= swpNoMove | swpNoSize
	}

	procSetWindowPos.Call(
		hwnd,
		insertAfter,
		uintptr(bounds.Left), uintptr(bounds.Top), uintptr(w), uintptr(h),
		flags,
	)

	if !m.visible || bounds != m.lastRect {
		m.visible = true
		m.lastRect = bounds
		procInvalidateRect.Call(hwnd, 0, 1)
	}
}

func extendedWindowBounds(hwnd uintptr) (rect, bool) {
	var r rect
	hr, _, _ := procDwmGetWindowAttr.Call(hwnd, dwmwaExtendedBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))
	if hr == 0 && (r.Right-r.Left) > 0 && (r.Bottom-r.Top) > 0 {
		return r, true
	}
	ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ret != 0
}

func (m *Manager) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))

	// Pitch-black interior fill
	blackBrush, _, _ := procCreateSolidBr.Call(0x00000000)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), blackBrush)
	procDeleteObject.Call(blackBrush)

	// 4px subtle rounded slate-charcoal perimeter border (#32363F -> BGR 0x003F3632)
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	borderPx := int32((4 * dpi) / 96)
	if borderPx < 3 {
		borderPx = 3
	}
	cornerRadius := int32((10 * dpi) / 96)

	pen, _, _ := procCreatePen.Call(0, uintptr(borderPx), 0x003F3632)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	hollow, _, _ := procGetStockObject.Call(nullBrush)
	oldBrush, _, _ := procSelectObject.Call(hdc, hollow)

	half := borderPx / 2
	procRoundRect.Call(
		hdc,
		uintptr(rc.Left+half),
		uintptr(rc.Top+half),
		uintptr(rc.Right-half),
		uintptr(rc.Bottom-half),
		uintptr(cornerRadius),
		uintptr(cornerRadius),
	)

	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(pen)
}