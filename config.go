package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Step est une écriture DDC/CI : la commande VCP (hexadécimal), sa valeur, puis une pause.
// Avec Verify, la valeur est relue après l'écriture et réécrite tant que l'écran ne l'a pas prise
// (certains écrans ignorent une écriture faite juste après un changement d'entrée).
type Step struct {
	VCP     string `json:"vcp"`
	Value   uint32 `json:"value"`
	DelayMs int    `json:"delayMs"`
	Verify  bool   `json:"verify"`
}

// Computer décrit un ordinateur branché sur l'écran : sur quelle entrée vidéo et sur quel
// câble USB amont. Les modes « plein écran », « USB » et « côte à côte » s'appuient dessus.
type Computer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Video int    `json:"video"` // valeur de la commande 60 (0 = non définie)
	USB   *int   `json:"usb"`   // valeur de la commande E7 (nil = non définie)
}

// Types de modes.
const (
	KindCustom = "custom" // suite d'étapes libres (valeur par défaut)
	KindFull   = "full"   // un seul ordinateur en plein écran
	KindUSB    = "usb"    // clavier/souris vers un ordinateur
	KindPBP    = "pbp"    // deux ordinateurs côte à côte, l'ordinateur ciblé sur l'entrée principale
)

// Mode peut être lancé depuis l'interface ou un raccourci clavier. Un mode libre (« custom »)
// porte ses propres étapes ; les autres sont calculés à partir de l'ordinateur ciblé.
type Mode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Hotkey string `json:"hotkey"`
	Kind   string `json:"kind"`
	Target string `json:"target"` // identifiant de l'ordinateur ciblé (modes non libres)
	Steps  []Step `json:"steps"`  // modes libres uniquement
}

const (
	configVersion = 3
	// pbpSideBySide est la valeur de la commande E9 du U4323QE pour « deux sources côte à côte » ;
	// 0 = une seule source en plein écran.
	pbpSideBySide = 36
)

type Config struct {
	Version      int        `json:"version"`
	MonitorIndex int        `json:"monitorIndex"`
	IconPinned   bool       `json:"iconPinned"` // l'icône a déjà été épinglée une fois dans la zone de notification
	Computers    []Computer `json:"computers"`
	Modes        []Mode     `json:"modes"`
}

func intPtr(v int) *int { return &v }

// Valeurs observées sur un Dell U4323QE (voir README).
func defaultComputers() []Computer {
	return []Computer{
		{ID: "desktop", Name: "Desktop", Video: 17, USB: intPtr(5440)},
		{ID: "portable", Name: "Portable", Video: 27, USB: intPtr(1)},
	}
}

func defaultModes() []Mode {
	return []Mode{
		{ID: "deux-pc", Name: "Deux PC côte à côte", Hotkey: "Ctrl+Alt+1", Kind: KindPBP, Target: "portable"},
		{ID: "desktop-plein", Name: "Desktop en plein écran", Hotkey: "Ctrl+Alt+2", Kind: KindFull, Target: "desktop"},
		{ID: "portable-plein", Name: "Portable en plein écran", Hotkey: "Ctrl+Alt+5", Kind: KindFull, Target: "portable"},
		{ID: "usb-desktop", Name: "Clavier/souris vers le desktop", Hotkey: "Ctrl+Alt+3", Kind: KindUSB, Target: "desktop"},
		{ID: "usb-portable", Name: "Clavier/souris vers le portable", Hotkey: "Ctrl+Alt+4", Kind: KindUSB, Target: "portable"},
	}
}

func defaultConfig() Config {
	return Config{Version: configVersion, Computers: defaultComputers(), Modes: defaultModes()}
}

// migrate met à niveau une configuration enregistrée par une version précédente : les ordinateurs
// par défaut sont créés, les modes par défaut deviennent des modes calculés à partir d'eux, et ceux
// qui manquent sont ajoutés. Les modes créés par l'utilisateur ne sont pas touchés.
func (c *Config) migrate() bool {
	if c.Version >= configVersion {
		return false
	}
	if len(c.Computers) == 0 {
		c.Computers = defaultComputers()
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
	for _, d := range defaultModes() {
		if i, ok := byID[d.ID]; ok {
			c.Modes[i].Kind, c.Modes[i].Target, c.Modes[i].Steps = d.Kind, d.Target, nil
			continue
		}
		if used[d.Hotkey] {
			d.Hotkey = ""
		}
		c.Modes = append(c.Modes, d)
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

// resolve calcule les étapes d'un mode. Les modes libres renvoient leurs propres étapes ; les
// autres sont construits à partir de l'ordinateur ciblé.
func (c Config) resolve(m Mode) ([]Step, error) {
	switch m.Kind {
	case "", KindCustom:
		return m.Steps, nil
	case KindFull, KindPBP:
		comp, ok := c.computer(m.Target)
		if !ok {
			return nil, fmt.Errorf("le mode %q cible un ordinateur qui n'existe plus", m.Name)
		}
		if comp.Video == 0 {
			return nil, fmt.Errorf("l'ordinateur %q n'a pas d'entrée vidéo définie", comp.Name)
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
			return nil, fmt.Errorf("le mode %q cible un ordinateur qui n'existe plus", m.Name)
		}
		if comp.USB == nil {
			return nil, fmt.Errorf("l'ordinateur %q n'a pas de port USB défini", comp.Name)
		}
		return []Step{{VCP: "E7", Value: uint32(*comp.USB)}}, nil
	}
	return nil, fmt.Errorf("type de mode inconnu : %q", m.Kind)
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "DellScreenManager")
}

func configPath() string { return filepath.Join(configDir(), "config.json") }

func loadConfig() Config {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return defaultConfig()
	}
	var c Config
	if json.Unmarshal(b, &c) != nil || len(c.Modes) == 0 {
		return defaultConfig()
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
		return 0, fmt.Errorf("code VCP %q invalide (hexadécimal attendu, ex. E9)", s)
	}
	return byte(n), nil
}

// validateComputers nettoie et vérifie les ordinateurs envoyés par l'interface.
func validateComputers(in []Computer) ([]Computer, error) {
	seen := map[string]bool{}
	names := map[string]bool{}
	out := make([]Computer, 0, len(in))
	for i, c := range in {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" {
			return nil, fmt.Errorf("l'ordinateur n°%d n'a pas de nom", i+1)
		}
		if c.ID == "" || seen[c.ID] {
			return nil, fmt.Errorf("identifiant en double ou vide pour l'ordinateur %q", c.Name)
		}
		if names[strings.ToLower(c.Name)] {
			return nil, fmt.Errorf("deux ordinateurs s'appellent %q", c.Name)
		}
		seen[c.ID], names[strings.ToLower(c.Name)] = true, true
		if c.Video < 0 || c.Video > 255 {
			return nil, fmt.Errorf("%s : entrée vidéo hors limites (0 à 255)", c.Name)
		}
		if c.USB != nil && (*c.USB < 0 || *c.USB > 65535) {
			return nil, fmt.Errorf("%s : valeur USB hors limites (0 à 65535)", c.Name)
		}
		out = append(out, c)
	}
	return out, nil
}

// validateModes nettoie et vérifie les modes envoyés par l'interface.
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
			return nil, fmt.Errorf("le mode n°%d n'a pas de nom", i+1)
		}
		if m.ID == "" || seen[m.ID] {
			return nil, fmt.Errorf("identifiant en double ou vide pour %q", m.Name)
		}
		seen[m.ID] = true
		switch m.Kind {
		case "", KindCustom:
			m.Kind, m.Target = KindCustom, ""
		case KindFull, KindPBP, KindUSB:
			if !known[m.Target] {
				return nil, fmt.Errorf("%s : ordinateur ciblé introuvable", m.Name)
			}
			m.Steps = nil
		default:
			return nil, fmt.Errorf("%s : type de mode inconnu %q", m.Name, m.Kind)
		}
		for j := range m.Steps {
			if _, err := parseVCP(m.Steps[j].VCP); err != nil {
				return nil, fmt.Errorf("%s, étape %d: %v", m.Name, j+1, err)
			}
			m.Steps[j].VCP = strings.ToUpper(strings.TrimSpace(m.Steps[j].VCP))
			if m.Steps[j].DelayMs < 0 || m.Steps[j].DelayMs > 60000 {
				return nil, fmt.Errorf("%s, étape %d: pause hors limites (0 à 60000 ms)", m.Name, j+1)
			}
		}
		if m.Hotkey != "" {
			hk, err := parseHotkey(m.Hotkey)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", m.Name, err)
			}
			m.Hotkey = hk.String()
		}
		out = append(out, m)
	}
	// Deux modes ne peuvent pas partager le même raccourci.
	used := map[string]string{}
	for _, m := range out {
		if m.Hotkey == "" {
			continue
		}
		if other, ok := used[m.Hotkey]; ok {
			return nil, fmt.Errorf("le raccourci %s est utilisé par %q et %q", m.Hotkey, other, m.Name)
		}
		used[m.Hotkey] = m.Name
	}
	return out, nil
}

// ---- Raccourcis clavier ----

const (
	modAlt   = 0x1
	modCtrl  = 0x2
	modShift = 0x4
	modWin   = 0x8
)

type hotkey struct {
	Mods uint32
	VK   uint32
	Key  string // nom canonique de la touche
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
				return hk, fmt.Errorf("raccourci %q invalide", s)
			}
			vk, key, ok := parseKey(p)
			if !ok {
				return hk, fmt.Errorf("touche %q non prise en charge", p)
			}
			hk.VK, hk.Key = vk, key
		}
	}
	if hk.VK == 0 {
		return hk, fmt.Errorf("raccourci %q sans touche", s)
	}
	if hk.Mods == 0 {
		return hk, errors.New("un raccourci doit contenir Ctrl, Alt, Maj ou Win")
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

// String renvoie la forme canonique : Ctrl+Alt+Shift+Win+Touche.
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
