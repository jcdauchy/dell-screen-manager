package main

import (
	"sort"
	"strconv"
	"strings"
)

// Hotkeys are written as "Ctrl+Alt+1", "Shift+F5"... A hotkey needs at least one modifier.

const (
	modAlt   = 0x1
	modCtrl  = 0x2
	modShift = 0x4
	modWin   = 0x8
)

type hotkey struct {
	Mods uint32
	VK   uint32 // Windows virtual-key code
	Key  string // canonical name of the key
}

var namedKeys = map[string]uint32{
	"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
	"Home": 0x24, "End": 0x23, "PageUp": 0x21, "PageDown": 0x22,
	"Insert": 0x2D, "Delete": 0x2E, "Space": 0x20,
}

func parseHotkey(s string) (hotkey, error) {
	var hk hotkey
	parts := strings.Split(strings.ReplaceAll(s, " ", ""), "+")
	for i, p := range parts {
		last := i == len(parts)-1
		switch strings.ToLower(p) {
		case "ctrl", "control":
			hk.Mods |= modCtrl
		case "alt":
			hk.Mods |= modAlt
		case "shift":
			hk.Mods |= modShift
		case "win", "meta":
			hk.Mods |= modWin
		default:
			if !last || hk.VK != 0 {
				return hk, Errf("invalid shortcut %q", s)
			}
			vk, key, ok := parseKey(p)
			if !ok {
				return hk, Errf("unsupported key %q", p)
			}
			hk.VK, hk.Key = vk, key
		}
	}
	if hk.VK == 0 {
		return hk, Errf("shortcut %q has no key", s)
	}
	if hk.Mods == 0 {
		return hk, Errf("a shortcut must include Ctrl, Alt, Shift or Win")
	}
	return hk, nil
}

func parseKey(p string) (vk uint32, key string, ok bool) {
	u := strings.ToUpper(p)
	switch {
	case len(u) == 1 && u[0] >= 'A' && u[0] <= 'Z':
		return uint32(u[0]), u, true
	case len(u) == 1 && u[0] >= '0' && u[0] <= '9':
		return uint32(u[0]), u, true
	case strings.HasPrefix(u, "NUM") && len(u) == 4 && u[3] >= '0' && u[3] <= '9':
		return 0x60 + uint32(u[3]-'0'), "Num" + u[3:], true
	case strings.HasPrefix(u, "F"):
		n, err := strconv.Atoi(u[1:])
		if err == nil && n >= 1 && n <= 24 {
			return 0x70 + uint32(n-1), "F" + strconv.Itoa(n), true
		}
	}
	names := make([]string, 0, len(namedKeys))
	for k := range namedKeys {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if strings.EqualFold(k, p) {
			return namedKeys[k], k, true
		}
	}
	return 0, "", false
}

// String returns the canonical form: Ctrl+Alt+Shift+Win+Key.
func (h hotkey) String() string {
	var parts []string
	if h.Mods&modCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if h.Mods&modAlt != 0 {
		parts = append(parts, "Alt")
	}
	if h.Mods&modShift != 0 {
		parts = append(parts, "Shift")
	}
	if h.Mods&modWin != 0 {
		parts = append(parts, "Win")
	}
	parts = append(parts, h.Key)
	return strings.Join(parts, "+")
}
