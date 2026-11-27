package main

import "testing"

// Configuration written by the first versions: no version number, no computers, modes described by
// raw steps, French identifiers.
func oldConfig() Config {
	return Config{Modes: []Mode{
		{ID: "deux-pc", Name: "Deux PC côte à côte", Hotkey: "Ctrl+Alt+1", Steps: []Step{{VCP: "60", Value: 27, DelayMs: 4000}, {VCP: "E9", Value: 36}}},
		{ID: "desktop-plein", Name: "Desktop en plein écran", Hotkey: "Ctrl+Alt+2", Steps: []Step{
			{VCP: "60", Value: 17, DelayMs: 4000}, {VCP: "E9", Value: 0, DelayMs: 4000}, {VCP: "E9", Value: 0}}},
		{ID: "perso", Name: "Mon mode", Hotkey: "Ctrl+Alt+5", Steps: []Step{{VCP: "10", Value: 50}}},
	}}
}

func TestMigrate(t *testing.T) {
	c := oldConfig()
	if !c.migrate() {
		t.Fatal("an old configuration must be migrated")
	}
	if c.Version != configVersion {
		t.Errorf("version = %d", c.Version)
	}
	if c.Language != "auto" {
		t.Errorf("language = %q, want auto", c.Language)
	}
	if len(c.Computers) != 2 {
		t.Fatalf("the shipped computers must be created: %+v", c.Computers)
	}
	byID := map[string]Mode{}
	for _, m := range c.Modes {
		byID[m.ID] = m
	}
	// The shipped modes become modes computed from the computers.
	if d := byID["desktop-plein"]; d.Kind != KindFull || d.Target != "desktop" || d.Steps != nil {
		t.Errorf("desktop-plein badly migrated: %+v", d)
	}
	if d := byID["deux-pc"]; d.Kind != KindPBP || d.Target != "portable" {
		t.Errorf("deux-pc badly migrated: %+v", d)
	}
	// The user's own mode is kept as it was, with an explicit type.
	if p := byID["perso"]; p.Kind != KindCustom || len(p.Steps) != 1 || p.Steps[0].Verify || p.Hotkey != "Ctrl+Alt+5" {
		t.Errorf("the user's mode was modified: %+v", p)
	}
	// Missing shipped modes are added, without taking a hotkey that is already used.
	if byID["portable-plein"].ID == "" || byID["usb-desktop"].ID == "" || byID["usb-portable"].ID == "" {
		t.Fatal("the missing shipped modes must be added")
	}
	if byID["portable-plein"].Hotkey != "" {
		t.Errorf("Ctrl+Alt+5 is already taken, the hotkey must stay empty: %q", byID["portable-plein"].Hotkey)
	}
	if _, err := validateComputers(c.Computers); err != nil {
		t.Errorf("the migrated computers must be valid: %v", err)
	}
	if _, err := validateModes(c.Modes, c.Computers); err != nil {
		t.Errorf("the migrated configuration must be valid: %v", err)
	}
	for _, m := range c.Modes {
		if _, err := c.resolve(m); err != nil {
			t.Errorf("the mode %q must be computable: %v", m.ID, err)
		}
	}
	if c.migrate() {
		t.Error("the migration must apply only once")
	}
}

func TestMigrateKeepsExistingComputers(t *testing.T) {
	c := oldConfig()
	c.Computers = []Computer{{ID: "desktop", Name: "My PC", Video: 18}}
	c.migrate()
	if len(c.Computers) != 1 || c.Computers[0].Video != 18 {
		t.Errorf("computers that are already defined must not be replaced: %+v", c.Computers)
	}
}

func TestSameValue(t *testing.T) {
	if !sameValue(0x60, 4379, 27) || sameValue(0x60, 4367, 27) {
		t.Error("the video input is compared on its low byte")
	}
	if !sameValue(0xE9, 36, 36) || sameValue(0xE9, 0, 36) {
		t.Error("other commands are compared in full")
	}
}
