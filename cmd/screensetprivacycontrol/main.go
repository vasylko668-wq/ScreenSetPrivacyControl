package main

import (
	"syscall"
	"unsafe"

	"screensetprivacycontrol/internal/config"
	"screensetprivacycontrol/internal/privacy"
	"screensetprivacycontrol/internal/screenoff"
	"screensetprivacycontrol/internal/tray"
)

var (
	user32                     = syscall.NewLazyDLL("user32.dll")
	procSetProcessDpiAwareness = user32.NewProc("SetProcessDpiAwarenessContext")

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procGetLastError = kernel32.NewProc("GetLastError")
)

const errorAlreadyExists = 183

func main() {
	if procSetProcessDpiAwareness.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
		procSetProcessDpiAwareness.Call(^uintptr(3))
	}

	mutexName, _ := syscall.UTF16PtrFromString("Global\\ScreenSetPrivacyControlSingleInstance")
	hMutex, _, _ := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	if hMutex != 0 {
		lastErr, _, _ := procGetLastError.Call()
		if lastErr == errorAlreadyExists {
			return
		}
	}

	cfg := config.Load(config.DefaultPath())
	scrOff := screenoff.NewController()

	var trayCtrl *tray.Controller
	privMgr := privacy.NewManager(cfg, func(active bool) {
		if trayCtrl != nil {
			trayCtrl.NotifyPrivacyState(active)
		}
	})
	trayCtrl = tray.NewController(cfg, privMgr, scrOff)

	go privMgr.Run()
	go scrOff.Run()

	trayCtrl.Run()
}