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
			t.Errorf("%q: erreur inattendue: %v", in, err)
			continue
		}
		if got := hk.String(); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "A", "Ctrl", "Ctrl+", "Ctrl+Alt+Foo", "Ctrl+A+B", "F5"} {
		if _, err := parseHotkey(in); err == nil {
			t.Errorf("%q: une erreur était attendue", in)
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
			t.Errorf("%q: une erreur était attendue", in)
		}
	}
}

func TestValidateModes(t *testing.T) {
	c := defaultConfig()
	ok, err := validateModes(c.Modes, c.Computers)
	if err != nil || len(ok) != 5 {
		t.Fatalf("la configuration par défaut doit être valide: %v", err)
	}

	dup := defaultConfig()
	dup.Modes[1].Hotkey = dup.Modes[0].Hotkey
	if _, err := validateModes(dup.Modes, dup.Computers); err == nil {
		t.Error("deux modes avec le même raccourci doivent être refusés")
	}

	bad := defaultConfig()
	bad.Modes = append(bad.Modes, Mode{ID: "x", Name: "X", Kind: KindCustom, Steps: []Step{{VCP: "ZZ", Value: 1}}})
	if _, err := validateModes(bad.Modes, bad.Computers); err == nil {
		t.Error("un code VCP invalide doit être refusé")
	}

	noName := defaultConfig()
	noName.Modes[0].Name = "  "
	if _, err := validateModes(noName.Modes, noName.Computers); err == nil {
		t.Error("un nom vide doit être refusé")
	}

	orphan := defaultConfig()
	orphan.Modes[0].Target = "inconnu"
	if _, err := validateModes(orphan.Modes, orphan.Computers); err == nil {
		t.Error("un mode qui cible un ordinateur inexistant doit être refusé")
	}

	kind := defaultConfig()
	kind.Modes[0].Kind = "bizarre"
	if _, err := validateModes(kind.Modes, kind.Computers); err == nil {
		t.Error("un type de mode inconnu doit être refusé")
	}
}

func TestValidateComputers(t *testing.T) {
	c := defaultConfig()
	if _, err := validateComputers(c.Computers); err != nil {
		t.Fatalf("les ordinateurs par défaut doivent être valides: %v", err)
	}
	same := []Computer{{ID: "a", Name: "PC"}, {ID: "b", Name: "pc"}}
	if _, err := validateComputers(same); err == nil {
		t.Error("deux ordinateurs de même nom doivent être refusés")
	}
	if _, err := validateComputers([]Computer{{ID: "a", Name: "PC", Video: 300}}); err == nil {
		t.Error("une entrée vidéo hors limites doit être refusée")
	}
	if _, err := validateComputers([]Computer{{ID: "a", Name: "PC", USB: intPtr(70000)}}); err == nil {
		t.Error("une valeur USB hors limites doit être refusée")
	}
}

// L'exemple de configuration fourni dans le dépôt doit rester valide : c'est ce que les
// nouveaux utilisateurs copieront.
func TestExampleConfig(t *testing.T) {
	b, err := os.ReadFile("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("config.example.json illisible : %v", err)
	}
	if c.Version != configVersion {
		t.Errorf("version = %d, attendu %d (mettre l'exemple à jour avec la configuration)", c.Version, configVersion)
	}
	comps, err := validateComputers(c.Computers)
	if err != nil {
		t.Fatalf("ordinateurs de l'exemple invalides : %v", err)
	}
	if _, err := validateModes(c.Modes, comps); err != nil {
		t.Fatalf("modes de l'exemple invalides : %v", err)
	}
	for _, m := range c.Modes {
		if _, err := c.resolve(m); err != nil {
			t.Errorf("le mode %q de l'exemple ne peut pas être calculé : %v", m.ID, err)
		}
	}
	if c.migrate() {
		t.Error("l'exemple doit être à la version courante, sans migration")
	}
}

func TestResolve(t *testing.T) {
	c := defaultConfig()
	byID := map[string]Mode{}
	for _, m := range c.Modes {
		byID[m.ID] = m
	}

	steps, err := c.resolve(byID["desktop-plein"])
	if err != nil || len(steps) != 2 || steps[0].VCP != "60" || steps[0].Value != 17 || !steps[0].Verify ||
		steps[1].VCP != "E9" || steps[1].Value != 0 {
		t.Errorf("plein écran desktop : %+v, %v", steps, err)
	}
	steps, err = c.resolve(byID["deux-pc"])
	if err != nil || len(steps) != 2 || steps[0].Value != 27 || steps[1].Value != pbpSideBySide {
		t.Errorf("deux PC côte à côte : %+v, %v", steps, err)
	}
	steps, err = c.resolve(byID["usb-portable"])
	if err != nil || len(steps) != 1 || steps[0].VCP != "E7" || steps[0].Value != 1 {
		t.Errorf("USB portable : %+v, %v", steps, err)
	}

	// Un ordinateur sans entrée vidéo ou sans USB rend le mode incomplet, pas faux.
	c.Computers[0].Video = 0
	c.Computers[1].USB = nil
	if _, err := c.resolve(byID["desktop-plein"]); err == nil {
		t.Error("un mode plein écran sans entrée vidéo doit être signalé")
	}
	if _, err := c.resolve(byID["usb-portable"]); err == nil {
		t.Error("un mode USB sans port USB doit être signalé")
	}

	custom := Mode{ID: "c", Name: "C", Kind: KindCustom, Steps: []Step{{VCP: "10", Value: 50}}}
	if s, err := c.resolve(custom); err != nil || len(s) != 1 {
		t.Errorf("mode libre : %+v, %v", s, err)
	}
}
