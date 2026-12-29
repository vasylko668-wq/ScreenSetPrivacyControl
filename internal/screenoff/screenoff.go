package screenoff

import (
	"runtime"
	"sync"
	"syscall"
	"unicode"
	"unsafe"
)

var (
	user32                    = syscall.NewLazyDLL("user32.dll")
	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procEnumDisplayMonitors   = user32.NewProc("EnumDisplayMonitors")
	procSetWindowsHookExW     = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx   = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx        = user32.NewProc("CallNextHookEx")
	procShowCursor            = user32.NewProc("ShowCursor")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procMapVirtualKeyW        = user32.NewProc("MapVirtualKeyW")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW    = user32.NewProc("PostThreadMessageW")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procFillRect              = user32.NewProc("FillRect")
	procGetClientRect         = user32.NewProc("GetClientRect")

	gdi32             = syscall.NewLazyDLL("gdi32.dll")
	procCreateSolidBr = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject  = gdi32.NewProc("DeleteObject")

	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId   = kernel32.NewProc("GetCurrentThreadId")
	procSetThreadExecState   = kernel32.NewProc("SetThreadExecutionState")
)

const (
	wsPopup           = 0x80000000
	wsVisible         = 0x10000000
	wsExTopmost       = 0x00000008
	wsExToolWindow    = 0x00000080
	whKeyboardLL      = 13
	whMouseLL         = 14
	wmKeyDown         = 0x0100
	wmSysKeyDown      = 0x0104
	wmPaint           = 0x000F
	wmAppActivate     = 0x8010
	wmAppDeactivate   = 0x8011
	mapvkVkToChar     = 2
	esContinuous      = 0x80000000
	esSystemRequired  = 0x00000001
	esDisplayRequired = 0x00000002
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

type kbdLLHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type Controller struct {
	mu       sync.Mutex
	threadID uint32
	hInst    uintptr
	clsName  *uint16
	active   bool
	windows  []uintptr
	kbHook   uintptr
	msHook   uintptr
	kbProc   uintptr
	msProc   uintptr
}

var activeCtrl *Controller

func NewController() *Controller {
	c := &Controller{}
	c.kbProc = syscall.NewCallback(c.lowLevelKeyboardProc)
	c.msProc = syscall.NewCallback(c.lowLevelMouseProc)
	activeCtrl = c
	return c
}

func (c *Controller) Run() {
	runtime.LockOSThread()
	tid, _, _ := procGetCurrentThreadId.Call()
	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName, _ := syscall.UTF16PtrFromString("ScreenSetBlackoutClass")

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(blackoutWndProc),
		HInstance:     hInst,
		LpszClassName: clsName,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	c.mu.Lock()
	c.threadID = uint32(tid)
	c.hInst = hInst
	c.clsName = clsName
	c.mu.Unlock()

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		switch msg.Message {
		case wmAppActivate:
			c.activateOnThread()
		case wmAppDeactivate:
			c.deactivateOnThread()
		default:
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func (c *Controller) Activate() {
	c.mu.Lock()
	tid := c.threadID
	c.mu.Unlock()
	if tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmAppActivate, 0, 0)
	}
}

func (c *Controller) activateOnThread() {
	c.mu.Lock()
	if c.active {
		c.mu.Unlock()
		return
	}
	c.active = true
	hInst := c.hInst
	clsName := c.clsName
	c.mu.Unlock()

	// Prevent Modern Standby S0 sleep while screen is blacked out
	procSetThreadExecState.Call(esContinuous | esSystemRequired | esDisplayRequired)

	var monRects []rect
	enumCb := syscall.NewCallback(func(hMon, hdcMon uintptr, lprc *rect, dwData uintptr) uintptr {
		if lprc != nil {
			monRects = append(monRects, *lprc)
		}
		return 1
	})
	procEnumDisplayMonitors.Call(0, 0, enumCb, 0)

	var created []uintptr
	for _, r := range monRects {
		w := r.Right - r.Left
		h := r.Bottom - r.Top
		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow,
			uintptr(unsafe.Pointer(clsName)),
			0,
			wsPopup|wsVisible,
			uintptr(r.Left), uintptr(r.Top), uintptr(w), uintptr(h),
			0, 0, hInst, 0,
		)
		if hwnd != 0 {
			procSetForegroundWindow.Call(hwnd)
			created = append(created, hwnd)
		}
	}

	// Hide cursor globally while blackout is active
	for {
		cnt, _, _ := procShowCursor.Call(0)
		if int32(cnt) < 0 {
			break
		}
	}

	kbHook, _, _ := procSetWindowsHookExW.Call(whKeyboardLL, c.kbProc, hInst, 0)
	msHook, _, _ := procSetWindowsHookExW.Call(whMouseLL, c.msProc, hInst, 0)

	c.mu.Lock()
	c.windows = created
	c.kbHook = kbHook
	c.msHook = msHook
	c.mu.Unlock()
}

func (c *Controller) deactivateOnThread() {
	c.mu.Lock()
	if !c.active {
		c.mu.Unlock()
		return
	}
	c.active = false
	wins := c.windows
	c.windows = nil
	kbHook := c.kbHook
	msHook := c.msHook
	c.kbHook = 0
	c.msHook = 0
	c.mu.Unlock()

	if kbHook != 0 {
		procUnhookWindowsHookEx.Call(kbHook)
	}
	if msHook != 0 {
		procUnhookWindowsHookEx.Call(msHook)
	}
	for _, w := range wins {
		procDestroyWindow.Call(w)
	}

	// Restore cursor visibility and normal power state
	for {
		cnt, _, _ := procShowCursor.Call(1)
		if int32(cnt) >= 0 {
			break
		}
	}
	procSetThreadExecState.Call(esContinuous)
}

func (c *Controller) lowLevelMouseProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && c.active {
		// Absorb all mouse & touchpad movements, clicks, and scrolls without waking
		return 1
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func (c *Controller) lowLevelKeyboardProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && c.active {
		if wParam == wmKeyDown || wParam == wmSysKeyDown {
			kb := (*kbdLLHookStruct)(unsafe.Pointer(lParam))
			if isLetterKey(kb.VkCode) {
				procPostThreadMessageW.Call(uintptr(c.threadID), wmAppDeactivate, 0, 0)
				// Absorb the wake keystroke so it doesn't type into underlying apps
				return 1
			}
		}
		// Swallow non-letter keys while screen is off
		return 1
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func isLetterKey(vk uint32) bool {
	if vk >= 0x41 && vk <= 0x5A {
		return true
	}
	ch, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkVkToChar)
	r := rune(ch & 0xFFFF)
	return r != 0 && unicode.IsLetter(r)
}

func blackoutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == wmPaint {
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc rect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		br, _, _ := procCreateSolidBr.Call(0x00000000)
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
		procDeleteObject.Call(br)
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}