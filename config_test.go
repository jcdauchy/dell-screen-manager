package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestParseHotkey(t *testing.T) {
	good := map[string]string{
		"ctrl+alt+1":       "Ctrl+Alt+1",
		"Alt + Shift + f5": "Alt+Shift+F5",
		"Win+Ctrl+Left":    "Ctrl+Win+Left",
		"Ctrl+Alt+Num3":    "Ctrl+Alt+Num3",
		"Ctrl+Alt+a":       "Ctrl+Alt+A",
		"Shift+Ctrl+Space": "Ctrl+Shift+Space",
	}
	for in, want := range good {
		hk, err := parseHotkey(in)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", in, err)
			continue
		}
		if got := hk.String(); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "A", "Ctrl", "Ctrl+", "Ctrl+Alt+Foo", "Ctrl+A+B", "F5"} {
		if _, err := parseHotkey(in); err == nil {
			t.Errorf("%q: an error was expected", in)
		}
	}
}

func TestParseVCP(t *testing.T) {
	for in, want := range map[string]byte{"E9": 0xE9, "0xe7": 0xE7, "60": 0x60, " 10 ": 0x10} {
		got, err := parseVCP(in)
		if err != nil || got != want {
			t.Errorf("%q: got %v/%v, want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "GG", "1FF"} {
		if _, err := parseVCP(in); err == nil {
			t.Errorf("%q: an error was expected", in)
		}
	}
}

func TestValidateModes(t *testing.T) {
	c := defaultConfig("en")
	ok, err := validateModes(c.Modes, c.Computers)
	if err != nil || len(ok) != 5 {
		t.Fatalf("the default configuration must be valid: %v", err)
	}

	dup := defaultConfig("en")
	dup.Modes[1].Hotkey = dup.Modes[0].Hotkey
	if _, err := validateModes(dup.Modes, dup.Computers); err == nil {
		t.Error("two modes with the same hotkey must be rejected")
	}

	bad := defaultConfig("en")
	bad.Modes = append(bad.Modes, Mode{ID: "x", Name: "X", Kind: KindCustom, Steps: []Step{{VCP: "ZZ", Value: 1}}})
	if _, err := validateModes(bad.Modes, bad.Computers); err == nil {
		t.Error("an invalid VCP code must be rejected")
	}

	noName := defaultConfig("en")
	noName.Modes[0].Name = "  "
	if _, err := validateModes(noName.Modes, noName.Computers); err == nil {
		t.Error("an empty name must be rejected")
	}

	orphan := defaultConfig("en")
	orphan.Modes[0].Target = "unknown"
	if _, err := validateModes(orphan.Modes, orphan.Computers); err == nil {
		t.Error("a mode targeting a missing computer must be rejected")
	}

	kind := defaultConfig("en")
	kind.Modes[0].Kind = "weird"
	if _, err := validateModes(kind.Modes, kind.Computers); err == nil {
		t.Error("an unknown mode type must be rejected")
	}
}

func TestValidateComputers(t *testing.T) {
	c := defaultConfig("en")
	if _, err := validateComputers(c.Computers); err != nil {
		t.Fatalf("the default computers must be valid: %v", err)
	}
	same := []Computer{{ID: "a", Name: "PC"}, {ID: "b", Name: "pc"}}
	if _, err := validateComputers(same); err == nil {
		t.Error("two computers with the same name must be rejected")
	}
	if _, err := validateComputers([]Computer{{ID: "a", Name: "PC", Video: 300}}); err == nil {
		t.Error("a video input out of range must be rejected")
	}
	if _, err := validateComputers([]Computer{{ID: "a", Name: "PC", USB: intPtr(70000)}}); err == nil {
		t.Error("a USB value out of range must be rejected")
	}
}

// The example configuration shipped in the repository must stay valid: new users copy it.
func TestExampleConfig(t *testing.T) {
	b, err := os.ReadFile("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("config.example.json is unreadable: %v", err)
	}
	if c.Version != configVersion {
		t.Errorf("version = %d, want %d (update the example together with the configuration)", c.Version, configVersion)
	}
	comps, err := validateComputers(c.Computers)
	if err != nil {
		t.Fatalf("invalid computers in the example: %v", err)
	}
	if _, err := validateModes(c.Modes, comps); err != nil {
		t.Fatalf("invalid modes in the example: %v", err)
	}
	for _, m := range c.Modes {
		if _, err := c.resolve(m); err != nil {
			t.Errorf("the example mode %q cannot be computed: %v", m.ID, err)
		}
	}
	if c.migrate() {
		t.Error("the example must be at the current version, with no migration")
	}
}

func TestResolve(t *testing.T) {
	c := defaultConfig("en")
	byID := map[string]Mode{}
	for _, m := range c.Modes {
		byID[m.ID] = m
	}

	steps, err := c.resolve(byID["desktop-full"])
	if err != nil || len(steps) != 2 || steps[0].VCP != "60" || steps[0].Value != 17 || !steps[0].Verify ||
		steps[1].VCP != "E9" || steps[1].Value != 0 {
		t.Errorf("desktop full screen: %+v, %v", steps, err)
	}
	steps, err = c.resolve(byID["two-pcs"])
	if err != nil || len(steps) != 2 || steps[0].Value != 27 || steps[1].Value != pbpSideBySide {
		t.Errorf("two PCs side by side: %+v, %v", steps, err)
	}
	steps, err = c.resolve(byID["usb-laptop"])
	if err != nil || len(steps) != 1 || steps[0].VCP != "E7" || steps[0].Value != 1 {
		t.Errorf("USB to the laptop: %+v, %v", steps, err)
	}

	// A computer without a video input or USB port makes the mode incomplete, not wrong.
	c.Computers[0].Video = 0
	c.Computers[1].USB = nil
	if _, err := c.resolve(byID["desktop-full"]); err == nil {
		t.Error("a full-screen mode without a video input must be reported")
	}
	if _, err := c.resolve(byID["usb-laptop"]); err == nil {
		t.Error("a USB mode without a USB port must be reported")
	}

	custom := Mode{ID: "c", Name: "C", Kind: KindCustom, Steps: []Step{{VCP: "10", Value: 50}}}
	if s, err := c.resolve(custom); err != nil || len(s) != 1 {
		t.Errorf("custom mode: %+v, %v", s, err)
	}
}
