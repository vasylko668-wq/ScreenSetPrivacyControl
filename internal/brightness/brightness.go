package brightness

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	dxva2                     = syscall.NewLazyDLL("dxva2.dll")
	procGetNumberOfPhysMon    = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	procGetPhysMonFromHMon    = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	procGetMonitorBrightness  = dxva2.NewProc("GetMonitorBrightness")
	procDestroyPhysMonitors   = dxva2.NewProc("DestroyPhysicalMonitors")
)

type physicalMonitor struct {
	hPhysicalMonitor uintptr
	szPhysicalMon    [128]uint16
}

// CurrentPercent returns the active monitor brightness (0..100).
// Defaults to 100 on desktop monitors that do not expose DDC/CI or WMI brightness.
func CurrentPercent(hMonitor uintptr) int {
	if pct, ok := queryWMI(); ok {
		return pct
	}
	if hMonitor != 0 {
		if pct, ok := queryDXVA2(hMonitor); ok {
			return pct
		}
	}
	return 100
}

// AllowedDimLevels returns which of 40, 60, 80 are strictly below current brightness,
// plus the highest safe dim level if the current setting exceeds brightness.
func AllowedDimLevels(brightnessPct int) (allow40, allow60, allow80 bool, maxSafe int) {
	allow40 = brightnessPct > 40
	allow60 = brightnessPct > 60
	allow80 = brightnessPct > 80

	switch {
	case allow80:
		maxSafe = 80
	case allow60:
		maxSafe = 60
	default:
		maxSafe = 40
	}
	return
}

func queryWMI() (int, bool) {
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
		"(Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness -ErrorAction SilentlyContinue | Select-Object -First 1).CurrentBrightness")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return 0, false
	}
	txt := strings.TrimSpace(string(out))
	if txt == "" {
		return 0, false
	}
	v, err := strconv.Atoi(txt)
	if err != nil || v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

func queryDXVA2(hMonitor uintptr) (int, bool) {
	if procGetNumberOfPhysMon.Find() != nil {
		return 0, false
	}
	var count uint32
	r, _, _ := procGetNumberOfPhysMon.Call(hMonitor, uintptr(unsafe.Pointer(&count)))
	if r == 0 || count == 0 {
		return 0, false
	}
	mons := make([]physicalMonitor, count)
	r, _, _ = procGetPhysMonFromHMon.Call(hMonitor, uintptr(count), uintptr(unsafe.Pointer(&mons[0])))
	if r == 0 {
		return 0, false
	}
	defer procDestroyPhysMonitors.Call(uintptr(count), uintptr(unsafe.Pointer(&mons[0])))

	var minB, curB, maxB uint32
	r, _, _ = procGetMonitorBrightness.Call(mons[0].hPhysicalMonitor,
		uintptr(unsafe.Pointer(&minB)),
		uintptr(unsafe.Pointer(&curB)),
		uintptr(unsafe.Pointer(&maxB)))
	if r == 0 || maxB <= minB {
		return 0, false
	}
	pct := int(((curB - minB) * 100) / (maxB - minB))
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct, true
}