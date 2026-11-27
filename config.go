package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Step is one DDC/CI write: the VCP command (hexadecimal), its value, then a pause.
// With Verify, the value is read back after writing and rewritten until the monitor has taken it
// (a monitor may ignore a write made right after an input change).
type Step struct {
	VCP     string `json:"vcp"`
	Value   uint32 `json:"value"`
	DelayMs int    `json:"delayMs"`
	Verify  bool   `json:"verify"`
}

// Computer is a computer plugged into the monitor: its video input and its USB upstream port.
// The "full screen", "USB" and "side by side" modes are computed from it.
type Computer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Video int    `json:"video"` // value of VCP command 60, input select (0 = not set)
	USB   *int   `json:"usb"`   // value of VCP command E7, USB KVM (nil = not set)
}

// Kinds of modes.
const (
	KindCustom = "custom" // free-form list of steps (default)
	KindFull   = "full"   // one computer alone, full screen
	KindUSB    = "usb"    // keyboard and mouse to one computer
	KindPBP    = "pbp"    // two computers side by side; the target is on the main input
)

// Mode can be run from the UI, the tray menu or a global hotkey. A custom mode carries its own
// steps; the other kinds are computed from the target computer.
type Mode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Hotkey string `json:"hotkey"`
	Kind   string `json:"kind"`
	Target string `json:"target"` // ID of the target computer (non-custom modes)
	Steps  []Step `json:"steps"`  // custom modes only
}

const (
	configVersion = 3
	// pbpSideBySide is the value of VCP command E9 (Dell, observed on a U4323QE) for "two sources
	// side by side"; 0 means a single source in full screen.
	pbpSideBySide = 36
)

type Config struct {
	Version      int        `json:"version"`
	Language     string     `json:"language"`     // "auto" (or empty), "en" or "fr"
	MonitorID    string     `json:"monitorId"`    // monitor to drive, e.g. "DEL429C"; empty = detect the one that answers DDC/CI
	MonitorIndex int        `json:"monitorIndex"` // index at the time it was chosen; used only if MonitorID is empty
	IconPinned   bool       `json:"iconPinned"`   // the tray icon was already pinned once
	Computers    []Computer `json:"computers"`
	Modes        []Mode     `json:"modes"`
}

func intPtr(v int) *int { return &v }

// defaultNames holds the names given to the default computers and modes, per language.
type defaultNames struct {
	desktop, laptop                                        string
	twoPCs, desktopFull, laptopFull, usbDesktop, usbLaptop string
}

var (
	namesEN = defaultNames{"Desktop", "Laptop",
		"Two PCs side by side", "Desktop full screen", "Laptop full screen",
		"Keyboard/mouse to the desktop", "Keyboard/mouse to the laptop"}
	namesFR = defaultNames{"Desktop", "Portable",
		"Deux PC côte à côte", "Desktop en plein écran", "Portable en plein écran",
		"Clavier/souris vers le desktop", "Clavier/souris vers le portable"}
)

// defaultConfig is the configuration of a first run. The values (HDMI 1 for the desktop, USB-C for the
// laptop, USB ports 5440 and 1) are the ones observed on a Dell U4323QE; the detection assistant
// finds the right ones on another monitor.
func defaultConfig(lang string) Config {
	n := namesEN
	if lang == "fr" {
		n = namesFR
	}
	return Config{
		Version:  configVersion,
		Language: "auto",
		Computers: []Computer{
			{ID: "desktop", Name: n.desktop, Video: 17, USB: intPtr(5440)},
			{ID: "laptop", Name: n.laptop, Video: 27, USB: intPtr(1)},
		},
		Modes: []Mode{
			{ID: "two-pcs", Name: n.twoPCs, Hotkey: "Ctrl+Alt+1", Kind: KindPBP, Target: "laptop"},
			{ID: "desktop-full", Name: n.desktopFull, Hotkey: "Ctrl+Alt+2", Kind: KindFull, Target: "desktop"},
			{ID: "laptop-full", Name: n.laptopFull, Hotkey: "Ctrl+Alt+3", Kind: KindFull, Target: "laptop"},
			{ID: "usb-desktop", Name: n.usbDesktop, Hotkey: "Ctrl+Alt+4", Kind: KindUSB, Target: "desktop"},
			{ID: "usb-laptop", Name: n.usbLaptop, Hotkey: "Ctrl+Alt+5", Kind: KindUSB, Target: "laptop"},
		},
	}
}

// Defaults shipped before configuration version 3 (French identifiers), used only to migrate the
// configurations written by those versions.
func legacyComputers() []Computer {
	return []Computer{
		{ID: "desktop", Name: "Desktop", Video: 17, USB: intPtr(5440)},
		{ID: "portable", Name: "Portable", Video: 27, USB: intPtr(1)},
	}
}

func legacyModes() []Mode {
	return []Mode{
		{ID: "deux-pc", Name: "Deux PC côte à côte", Hotkey: "Ctrl+Alt+1", Kind: KindPBP, Target: "portable"},
		{ID: "desktop-plein", Name: "Desktop en plein écran", Hotkey: "Ctrl+Alt+2", Kind: KindFull, Target: "desktop"},
		{ID: "portable-plein", Name: "Portable en plein écran", Hotkey: "Ctrl+Alt+5", Kind: KindFull, Target: "portable"},
		{ID: "usb-desktop", Name: "Clavier/souris vers le desktop", Hotkey: "Ctrl+Alt+3", Kind: KindUSB, Target: "desktop"},
		{ID: "usb-portable", Name: "Clavier/souris vers le portable", Hotkey: "Ctrl+Alt+4", Kind: KindUSB, Target: "portable"},
	}
}

// migrate upgrades a configuration written by an earlier version: the shipped computers are created,
// the shipped modes become modes computed from them, and missing ones are added. Modes created by the
// user are left alone. It reports whether anything changed.
func (c *Config) migrate() bool {
	if c.Version >= configVersion {
		return false
	}
	if len(c.Computers) == 0 {
		c.Computers = legacyComputers()
	}
	byID := map[string]int{}
	used := map[string]bool{}
	for i, m := range c.Modes {
		byID[m.ID] = i
		used[m.Hotkey] = true
		if m.Kind == "" {
			c.Modes[i].Kind = KindCustom
		}
	}
	for _, d := range legacyModes() {
		if i, ok := byID[d.ID]; ok {
			c.Modes[i].Kind, c.Modes[i].Target, c.Modes[i].Steps = d.Kind, d.Target, nil
			continue
		}
		if used[d.Hotkey] {
			d.Hotkey = ""
		}
		c.Modes = append(c.Modes, d)
	}
	if c.Language == "" {
		c.Language = "auto"
	}
	c.Version = configVersion
	return true
}

func (c Config) computer(id string) (Computer, bool) {
	for _, comp := range c.Computers {
		if comp.ID == id {
			return comp, true
		}
	}
	return Computer{}, false
}

// resolve computes the steps of a mode. Custom modes return their own steps; the others are built
// from the target computer.
func (c Config) resolve(m Mode) ([]Step, error) {
	switch m.Kind {
	case "", KindCustom:
		return m.Steps, nil
	case KindFull, KindPBP:
		comp, ok := c.computer(m.Target)
		if !ok {
			return nil, Errf("the mode %q targets a computer that no longer exists", m.Name)
		}
		if comp.Video == 0 {
			return nil, Errf("the computer %q has no video input set", comp.Name)
		}
		var pbp uint32
		if m.Kind == KindPBP {
			pbp = pbpSideBySide
		}
		return []Step{
			{VCP: "60", Value: uint32(comp.Video), DelayMs: 1500, Verify: true},
			{VCP: "E9", Value: pbp, Verify: true},
		}, nil
	case KindUSB:
		comp, ok := c.computer(m.Target)
		if !ok {
			return nil, Errf("the mode %q targets a computer that no longer exists", m.Name)
		}
		if comp.USB == nil {
			return nil, Errf("the computer %q has no USB port set", comp.Name)
		}
		return []Step{{VCP: "E7", Value: uint32(*comp.USB)}}, nil
	}
	return nil, Errf("unknown mode type: %q", m.Kind)
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "DellScreenManager")
}

func configPath() string { return filepath.Join(configDir(), "config.json") }

// loadConfig reads the configuration, creating the default one on a first run and migrating older
// versions.
func loadConfig() Config {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return defaultConfig(resolveLang("auto"))
	}
	var c Config
	if json.Unmarshal(b, &c) != nil || len(c.Modes) == 0 {
		return defaultConfig(resolveLang("auto"))
	}
	if c.migrate() {
		_ = saveConfig(c)
	}
	return c
}

func saveConfig(c Config) error {
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

func (c Config) findMode(key string) (Mode, bool) {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, m := range c.Modes {
		if strings.ToLower(m.ID) == k || strings.ToLower(m.Name) == k {
			return m, true
		}
	}
	return Mode{}, false
}

func parseVCP(s string) (byte, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(s), "0x"))
	n, err := strconv.ParseUint(s, 16, 8)
	if err != nil {
		return 0, Errf("invalid VCP code %q (hexadecimal expected, e.g. E9)", s)
	}
	return byte(n), nil
}

// validateComputers cleans up and checks the computers sent by the UI.
func validateComputers(in []Computer) ([]Computer, error) {
	seen := map[string]bool{}
	names := map[string]bool{}
	out := make([]Computer, 0, len(in))
	for i, c := range in {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" {
			return nil, Errf("computer #%d has no name", i+1)
		}
		if c.ID == "" || seen[c.ID] {
			return nil, Errf("duplicate or empty identifier for the computer %q", c.Name)
		}
		if names[strings.ToLower(c.Name)] {
			return nil, Errf("two computers are named %q", c.Name)
		}
		seen[c.ID], names[strings.ToLower(c.Name)] = true, true
		if c.Video < 0 || c.Video > 255 {
			return nil, Errf("%s: video input out of range (0 to 255)", c.Name)
		}
		if c.USB != nil && (*c.USB < 0 || *c.USB > 65535) {
			return nil, Errf("%s: USB value out of range (0 to 65535)", c.Name)
		}
		out = append(out, c)
	}
	return out, nil
}

// validateModes cleans up and checks the modes sent by the UI.
func validateModes(modes []Mode, computers []Computer) ([]Mode, error) {
	known := map[string]bool{}
	for _, c := range computers {
		known[c.ID] = true
	}
	seen := map[string]bool{}
	out := make([]Mode, 0, len(modes))
	for i, m := range modes {
		m.Name = strings.TrimSpace(m.Name)
		if m.Name == "" {
			return nil, Errf("mode #%d has no name", i+1)
		}
		if m.ID == "" || seen[m.ID] {
			return nil, Errf("duplicate or empty identifier for the mode %q", m.Name)
		}
		seen[m.ID] = true
		switch m.Kind {
		case "", KindCustom:
			m.Kind, m.Target = KindCustom, ""
		case KindFull, KindPBP, KindUSB:
			if !known[m.Target] {
				return nil, Errf("%s: target computer not found", m.Name)
			}
			m.Steps = nil
		default:
			return nil, Errf("%s: unknown mode type %q", m.Name, m.Kind)
		}
		for j := range m.Steps {
			if _, err := parseVCP(m.Steps[j].VCP); err != nil {
				return nil, Errf("%s, step %d: %v", m.Name, j+1, err)
			}
			m.Steps[j].VCP = strings.ToUpper(strings.TrimSpace(m.Steps[j].VCP))
			if m.Steps[j].DelayMs < 0 || m.Steps[j].DelayMs > 60000 {
				return nil, Errf("%s, step %d: pause out of range (0 to 60000 ms)", m.Name, j+1)
			}
		}
		if m.Hotkey != "" {
			hk, err := parseHotkey(m.Hotkey)
			if err != nil {
				return nil, Errf("%s: %v", m.Name, err)
			}
			m.Hotkey = hk.String()
		}
		out = append(out, m)
	}
	// Two modes cannot share a hotkey.
	used := map[string]string{}
	for _, m := range out {
		if m.Hotkey == "" {
			continue
		}
		if other, ok := used[m.Hotkey]; ok {
			return nil, Errf("the shortcut %s is used by %q and %q", m.Hotkey, other, m.Name)
		}
		used[m.Hotkey] = m.Name
	}
	return out, nil
}
