package main

import "testing"

// Configuration enregistrée par la première version : pas de numéro de version, pas
// d'ordinateurs, des modes décrits par des étapes brutes.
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
		t.Fatal("une ancienne configuration doit être migrée")
	}
	if c.Version != configVersion {
		t.Errorf("version = %d", c.Version)
	}
	if len(c.Computers) != 2 {
		t.Fatalf("les ordinateurs par défaut doivent être créés : %+v", c.Computers)
	}
	byID := map[string]Mode{}
	for _, m := range c.Modes {
		byID[m.ID] = m
	}
	// Les modes par défaut deviennent des modes calculés à partir des ordinateurs.
	if d := byID["desktop-plein"]; d.Kind != KindFull || d.Target != "desktop" || d.Steps != nil {
		t.Errorf("desktop-plein mal migré : %+v", d)
	}
	if d := byID["deux-pc"]; d.Kind != KindPBP || d.Target != "portable" {
		t.Errorf("deux-pc mal migré : %+v", d)
	}
	// Le mode de l'utilisateur est conservé tel quel, avec son type explicite.
	if p := byID["perso"]; p.Kind != KindCustom || len(p.Steps) != 1 || p.Steps[0].Verify || p.Hotkey != "Ctrl+Alt+5" {
		t.Errorf("le mode utilisateur a été modifié : %+v", p)
	}
	// Les modes manquants sont ajoutés, sans reprendre un raccourci déjà pris.
	if byID["portable-plein"].ID == "" || byID["usb-desktop"].ID == "" || byID["usb-portable"].ID == "" {
		t.Fatal("les modes par défaut manquants doivent être ajoutés")
	}
	if byID["portable-plein"].Hotkey != "" {
		t.Errorf("le raccourci Ctrl+Alt+5 est déjà pris, il doit rester vide : %q", byID["portable-plein"].Hotkey)
	}
	if _, err := validateComputers(c.Computers); err != nil {
		t.Errorf("les ordinateurs migrés doivent être valides : %v", err)
	}
	if _, err := validateModes(c.Modes, c.Computers); err != nil {
		t.Errorf("la configuration migrée doit être valide : %v", err)
	}
	for _, m := range c.Modes {
		if _, err := c.resolve(m); err != nil {
			t.Errorf("le mode %q doit pouvoir être calculé : %v", m.ID, err)
		}
	}
	if c.migrate() {
		t.Error("la migration ne doit s'appliquer qu'une fois")
	}
}

func TestMigrateKeepsExistingComputers(t *testing.T) {
	c := oldConfig()
	c.Computers = []Computer{{ID: "desktop", Name: "Mon PC", Video: 18}}
	c.migrate()
	if len(c.Computers) != 1 || c.Computers[0].Video != 18 {
		t.Errorf("des ordinateurs déjà définis ne doivent pas être remplacés : %+v", c.Computers)
	}
}

func TestSameValue(t *testing.T) {
	if !sameValue(0x60, 4379, 27) || sameValue(0x60, 4367, 27) {
		t.Error("l'entrée vidéo se compare sur l'octet bas")
	}
	if !sameValue(0xE9, 36, 36) || sameValue(0xE9, 0, 36) {
		t.Error("les autres commandes se comparent en entier")
	}
}
