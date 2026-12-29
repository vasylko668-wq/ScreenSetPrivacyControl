# ScreenSetPrivacyControl

A lightweight, zero-dependency Windows 11 2-in-1 Go utility combining a **Modern Standby–safe Screen Off** mode and an **active-window Privacy Dimmer**, controlled via customizable global hotkeys and the system tray.

## Why It Exists (Tested on Lenovo ThinkBook)

Traditional screen-off utilities (such as HotkeyP) broadcast the legacy `SC_MONITORPOWER` command. On modern laptops using **Modern Standby (S0 Low Power Idle)**—like the Lenovo ThinkBook—Windows treats that command as a full system idle trigger and puts the laptop to **sleep or hibernate** instead of simply turning the screen off.

**ScreenSetPrivacyControl** solves this at the Windows API level by using `SetThreadExecutionState` alongside a borderless multi-monitor blackout overlay. It keeps the core system, downloads, and remote sessions alive with the display completely dark, ignoring accidental mouse or touchpad input until you press a letter key on the keyboard.

> **Verified:** Tested directly on a Lenovo ThinkBook—the only utility in daily use that blacks out all displays without triggering Modern Standby sleep or hibernate.

---

## Features

### 1. Screen Off (Modern Standby Safe)
* Blacks out **all connected monitors** simultaneously.
* Keeps the system awake via `SetThreadExecutionState` (no unexpected sleep or hibernate).
* **Keyboard-letter wake only:** Ignores all mouse movement, clicks, and touchpad gestures via low-level hooks (`WH_MOUSE_LL`). Wakes strictly when a **letter key** is pressed on the keyboard (`WH_KEYBOARD_LL`), absorbing the wake keystroke so it never types into underlying apps.
* Default hotkey: **`Ctrl + Alt + Shift + S`** (customizable).

### 2. Private Window (Active-Window Dimmer)
* Dims **only the currently focused window** using a click-through (`WS_EX_LAYERED | WS_EX_TRANSPARENT`) overlay with a subtle **4px rounded slate-charcoal border (`#32363F`)** so you can still see and drag window edges without catching a bystander's eye.
* **Single-window lock:** Pressing the hotkey again—whether focused on the dimmed window or any other window—exits Privacy Mode.
* **Taskbar & Z-order aware:** Sits strictly above the target window (leaving unrelated popups/Alt-Tab menus clear), stays armed while minimized to the taskbar, and disengages automatically if the window is closed or moved to another monitor.
* **Brightness-aware dim levels (`40%`, `60%`, `80%`):** Reads live monitor brightness (WMI / DXVA2) and automatically grays out any dim level equal to or higher than the current screen brightness so the window never turns completely unreadable.
* Default hotkey: **`Ctrl + Alt + Shift + P`** (customizable).

### 3. System Tray & Settings
* **Tray right-click menu:**
  * `Screen Off (<Hotkey>)`
  * `Toggle Private Window (<Hotkey>)`
  * `Settings` → `Hotkey Configuration...` (native Win32 hotkey recorder with `RegisterHotKey` conflict detection)
  * `Settings` → `Dim Level` (`40%`, `60%`, `80%`)
  * `Start with Windows`
  * `Exit`
* Automatically saves configuration to `config.yml` in the same folder as `screensetprivacycontrol.exe`.
* Uses Windows' native dark monitor icon from `C:\Windows\System32\imageres.dll` (zero external icon assets needed).

---

## Installation & Usage

1. Download **`screensetprivacycontrol.exe`** from the [Releases](https://github.com/vasylko668-wq/screensetprivacycontrol/releases/latest) page.
2. Run `screensetprivacycontrol.exe`. *(Since the binary is not code-signed, Windows SmartScreen may show an "Unknown publisher" prompt on first launch—click **More info → Run anyway**.)*
3. Right-click the monitor icon in the system tray to customize hotkeys, select your dim level, or enable **Start with Windows**.

> On a new PC, `config.yml` is automatically created with default hotkeys on first launch.

---

## Build from Source

Requires Go (Windows 64-bit, zero CGO):

```cmd
go build -ldflags="-s -w -H=windowsgui" -o screensetprivacycontrol.exe ./cmd/screensetprivacycontrol

---

### 4. Push to GitHub & Publish Release `v1.0.0`

1. Create an empty public repository named **`screensetprivacycontrol`** on GitHub (`[https://github.com/new](https://github.com/new)` under **`vasylko668-wq`**). Leave *README*, *.gitignore*, and *License* **unchecked**.
2. In `cmd.exe`, run:
   ```cmd
   cd /d "E:\GitHub repos\screensetprivacycontrol"
   git init
   git branch -M main
   git add .
   git commit -m "Initial release v1.0.0: ScreenSetPrivacyControl for Windows 11"
   git remote add origin https://github.com/vasylko668-wq/screensetprivacycontrol.git
   git push -u origin main