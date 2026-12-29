package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

const (
	ModAlt     uint32 = 0x0001
	ModControl uint32 = 0x0002
	ModShift   uint32 = 0x0004
	ModWin     uint32 = 0x0008
)

type HotkeySpec struct {
	Modifiers uint32 `yaml:"modifiers"`
	VK        uint32 `yaml:"vk"`
}

func (h HotkeySpec) String() string {
	if h.VK == 0 {
		return "None"
	}
	var parts []string
	if h.Modifiers&ModControl != 0 {
		parts = append(parts, "Ctrl")
	}
	if h.Modifiers&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if h.Modifiers&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if h.Modifiers&ModWin != 0 {
		parts = append(parts, "Win")
	}
	parts = append(parts, vkName(h.VK))
	return strings.Join(parts, " + ")
}

type Data struct {
	ScreenOffHotkey HotkeySpec `yaml:"screen_off_hotkey"`
	PrivacyHotkey   HotkeySpec `yaml:"privacy_hotkey"`
	DimPercent      int        `yaml:"dim_percent"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	data Data
}

func DefaultPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.yml"
	}
	return filepath.Join(filepath.Dir(exe), "config.yml")
}

func Load(path string) *Store {
	s := &Store{
		path: path,
		data: Data{
			ScreenOffHotkey: HotkeySpec{Modifiers: ModControl | ModAlt | ModShift, VK: 0x53}, // Ctrl+Alt+Shift+S
			PrivacyHotkey:   HotkeySpec{Modifiers: ModControl | ModAlt | ModShift, VK: 0x50}, // Ctrl+Alt+Shift+P
			DimPercent:      60,
		},
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = yaml.Unmarshal(raw, &s.data)
	}
	if s.data.DimPercent != 40 && s.data.DimPercent != 60 && s.data.DimPercent != 80 {
		s.data.DimPercent = 60
	}
	if s.data.ScreenOffHotkey.VK == 0 {
		s.data.ScreenOffHotkey = HotkeySpec{Modifiers: ModControl | ModAlt | ModShift, VK: 0x53}
	}
	if s.data.PrivacyHotkey.VK == 0 {
		s.data.PrivacyHotkey = HotkeySpec{Modifiers: ModControl | ModAlt | ModShift, VK: 0x50}
	}
	_ = s.Save()
	return s
}

func (s *Store) Save() error {
	s.mu.RLock()
	out, err := yaml.Marshal(s.data)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, out, 0644)
}

func (s *Store) Get() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data
}

func (s *Store) SetDimPercent(pct int) {
	if pct != 40 && pct != 60 && pct != 80 {
		return
	}
	s.mu.Lock()
	s.data.DimPercent = pct
	s.mu.Unlock()
	_ = s.Save()
}

func (s *Store) SetHotkeys(screenOff, privacy HotkeySpec) {
	s.mu.Lock()
	s.data.ScreenOffHotkey = screenOff
	s.data.PrivacyHotkey = privacy
	s.mu.Unlock()
	_ = s.Save()
}

func vkName(vk uint32) string {
	switch {
	case vk >= 0x30 && vk <= 0x39:
		return fmt.Sprintf("%c", rune(vk))
	case vk >= 0x41 && vk <= 0x5A:
		return fmt.Sprintf("%c", rune(vk))
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x70+1)
	}
	names := map[uint32]string{
		0x08: "Backspace", 0x09: "Tab", 0x0D: "Enter", 0x1B: "Esc",
		0x20: "Space", 0x21: "PageUp", 0x22: "PageDown", 0x23: "End",
		0x24: "Home", 0x25: "Left", 0x26: "Up", 0x27: "Right", 0x28: "Down",
		0x2D: "Insert", 0x2E: "Delete", 0xBA: ";", 0xBB: "=", 0xBC: ",",
		0xBD: "-", 0xBE: ".", 0xBF: "/", 0xC0: "`", 0xDB: "[", 0xDC: "\\",
		0xDD: "]", 0xDE: "'",
	}
	if n, ok := names[vk]; ok {
		return n
	}
	return fmt.Sprintf("0x%X", vk)
}