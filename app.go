package main

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Status décrit l'opération en cours ou la dernière terminée (interrogé par l'interface).
type Status struct {
	Running bool   `json:"running"`
	Mode    string `json:"mode"`
	Step    int    `json:"step"`
	Total   int    `json:"total"`
	Detail  string `json:"detail"` // précision affichée pendant l'opération (ex. compte à rebours)
	Message string `json:"message"`
	Error   string `json:"error"`
	Seq     int    `json:"seq"` // augmente à chaque opération terminée
}

// monitorCodes sont les commandes affichées dans l'en-tête de l'interface.
var monitorCodes = []byte{0x60, 0xE9, 0xE7}

var errBusy = errors.New("une opération est déjà en cours")

type App struct {
	mu     sync.Mutex
	cfg    Config
	status Status
	opMu   sync.Mutex // une seule opération DDC/CI à la fois

	capMu sync.Mutex
	caps  *Capabilities // lues une fois sur l'écran, puis conservées

	port  int
	token string

	onModesChanged func() // appelé après changement de configuration (menu de la zone de notification)
	onStatus       func(string)
	quit           func()
}

func NewApp() *App {
	return &App{cfg: loadConfig()}
}

func (a *App) Config() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.cfg
	c.Modes = append([]Mode(nil), a.cfg.Modes...)
	c.Computers = append([]Computer(nil), a.cfg.Computers...)
	return c
}

func (a *App) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status
}

func (a *App) setStatus(f func(s *Status)) {
	a.mu.Lock()
	f(&a.status)
	s := a.status
	a.mu.Unlock()
	if a.onStatus != nil {
		a.onStatus(statusText(s))
	}
}

func statusText(s Status) string {
	switch {
	case s.Running && s.Detail != "":
		return fmt.Sprintf("%s : %s", s.Mode, s.Detail)
	case s.Running:
		return fmt.Sprintf("%s : étape %d/%d", s.Mode, s.Step, s.Total)
	case s.Error != "":
		return "Erreur : " + s.Error
	case s.Message != "":
		return s.Message
	}
	return "Dell Screen Manager"
}

// finish enregistre la fin d'une opération.
func (a *App) finish(okMessage string, err error) {
	a.setStatus(func(s *Status) {
		s.Running, s.Detail = false, ""
		s.Seq++
		if err != nil {
			s.Error, s.Message = err.Error(), ""
		} else {
			s.Error, s.Message = "", okMessage
		}
	})
}

// Apply lance un mode en arrière-plan. Renvoie une erreur si le mode est incomplet
// ou si une autre opération est en cours.
func (a *App) Apply(key string) error {
	cfg := a.Config()
	mode, ok := cfg.findMode(key)
	if !ok {
		return fmt.Errorf("mode %q introuvable", key)
	}
	steps, err := cfg.resolve(mode)
	if err != nil {
		return err
	}
	if !a.opMu.TryLock() {
		return errBusy
	}
	go func() {
		defer a.opMu.Unlock()
		err := a.runSteps(cfg.MonitorIndex, mode.Name, steps)
		a.finish(mode.Name+" : terminé", err)
	}()
	return nil
}

// RunSync exécute un mode et attend la fin (ligne de commande).
func (a *App) RunSync(key string) error {
	cfg := a.Config()
	mode, ok := cfg.findMode(key)
	if !ok {
		return fmt.Errorf("mode %q introuvable", key)
	}
	steps, err := cfg.resolve(mode)
	if err != nil {
		return err
	}
	return a.runSteps(cfg.MonitorIndex, mode.Name, steps)
}

func (a *App) runSteps(monitor int, name string, steps []Step) error {
	a.setStatus(func(s *Status) {
		*s = Status{Running: true, Mode: name, Step: 0, Total: len(steps), Seq: s.Seq}
	})
	for i, st := range steps {
		a.setStatus(func(s *Status) { s.Step = i + 1 })
		code, err := parseVCP(st.VCP)
		if err != nil {
			return err
		}
		logf("mode %q étape %d/%d : %s=%d (vérification : %v)", name, i+1, len(steps), st.VCP, st.Value, st.Verify)
		if err := writeStep(monitor, code, st); err != nil {
			logf("  échec : %v", err)
			return fmt.Errorf("étape %d (%s=%d) : %w", i+1, st.VCP, st.Value, err)
		}
		if st.DelayMs > 0 && i < len(steps)-1 {
			time.Sleep(time.Duration(st.DelayMs) * time.Millisecond)
		}
	}
	logf("mode %q terminé", name)
	return nil
}

const (
	verifyTries  = 8
	verifySettle = 1500 * time.Millisecond
)

// sameValue compare la valeur lue à celle demandée. Pour l'entrée vidéo (60), l'octet haut
// de la valeur lue n'est pas significatif.
func sameValue(code byte, got, want uint32) bool {
	if code == 0x60 {
		return got&0xFF == want&0xFF
	}
	return got == want
}

// writeStep écrit une valeur et, si demandé, la relit jusqu'à ce que l'écran l'ait prise.
func writeStep(monitor int, code byte, st Step) error {
	if err := WriteVCP(monitor, code, st.Value); err != nil {
		return err
	}
	if !st.Verify {
		return nil
	}
	for try := 1; try <= verifyTries; try++ {
		time.Sleep(verifySettle)
		got, err := ReadVCP(monitor, code)
		logf("  relecture %d/%d : %d (attendu %d) %v", try, verifyTries, got, st.Value, err)
		if err == nil && sameValue(code, got, st.Value) {
			return nil
		}
		if try < verifyTries {
			logf("  réécriture")
			if werr := WriteVCP(monitor, code, st.Value); werr != nil {
				logf("  réécriture impossible : %v", werr)
			}
		}
	}
	return fmt.Errorf("l'écran n'a pas pris la valeur %d pour la commande %02X après %d essais", st.Value, code, verifyTries)
}

// ---- Tests avec retour automatique (assistant) ----

const (
	probeMinSeconds = 3
	probeMaxSeconds = 30
)

// Probe envoie temporairement une entrée vidéo ou un port USB à l'écran, attend, puis rétablit
// l'état d'origine tout seul. Ainsi, même si l'image ou le clavier disparaissent, tout revient.
// Pour la vidéo, l'écran passe d'abord en plein écran pour voir l'entrée testée sur toute la dalle.
func (a *App) Probe(kind string, value uint32, seconds int) error {
	switch kind {
	case "video":
		if value > 255 {
			return fmt.Errorf("entrée vidéo hors limites : %d", value)
		}
	case "usb":
		if value > 65535 {
			return fmt.Errorf("valeur USB hors limites : %d", value)
		}
	default:
		return fmt.Errorf("type de test inconnu : %q", kind)
	}
	if seconds < probeMinSeconds {
		seconds = probeMinSeconds
	}
	if seconds > probeMaxSeconds {
		seconds = probeMaxSeconds
	}
	idx := a.Config().MonitorIndex
	if !a.opMu.TryLock() {
		return errBusy
	}
	name := fmt.Sprintf("Test de l'entrée vidéo %d", value)
	if kind == "usb" {
		name = fmt.Sprintf("Test du port USB %d", value)
	}
	// Posé avant de rendre la main : l'interface interroge l'état juste après.
	a.setStatus(func(s *Status) {
		*s = Status{Running: true, Mode: name, Total: seconds, Detail: "préparation…", Seq: s.Seq}
	})
	go func() {
		defer a.opMu.Unlock()
		logf("%s pendant %d s", name, seconds)
		var err error
		if kind == "video" {
			err = a.probeVideo(idx, value, seconds)
		} else {
			err = a.probeUSB(idx, value, seconds)
		}
		if err != nil {
			logf("%s : échec : %v", name, err)
		}
		a.finish(name+" : terminé, état d'origine rétabli", err)
	}()
	return nil
}

// hold attend en mettant à jour le compte à rebours affiché.
func (a *App) hold(seconds int) {
	for i := 1; i <= seconds; i++ {
		time.Sleep(time.Second)
		left := seconds - i
		a.setStatus(func(s *Status) {
			s.Step = i
			s.Detail = fmt.Sprintf("retour automatique dans %d s", left)
		})
	}
	a.setStatus(func(s *Status) { s.Detail = "rétablissement de l'état d'origine…" })
}

func (a *App) probeVideo(idx int, value uint32, seconds int) error {
	origIn, err := ReadVCP(idx, 0x60)
	if err != nil {
		return fmt.Errorf("lecture de l'entrée actuelle impossible : %w", err)
	}
	origPBP, err := ReadVCP(idx, 0xE9)
	if err != nil {
		return fmt.Errorf("lecture du mode actuel impossible : %w", err)
	}
	restore := func() error {
		e := writeStep(idx, 0x60, Step{VCP: "60", Value: origIn & 0xFF, Verify: true})
		if origPBP != 0 {
			if e2 := writeStep(idx, 0xE9, Step{VCP: "E9", Value: origPBP, Verify: true}); e == nil {
				e = e2
			}
		}
		return e
	}
	if origPBP != 0 {
		if err := writeStep(idx, 0xE9, Step{VCP: "E9", Value: 0, Verify: true}); err != nil {
			_ = restore()
			return err
		}
	}
	if err := WriteVCP(idx, 0x60, value); err != nil {
		_ = restore()
		return err
	}
	a.hold(seconds)
	return restore()
}

func (a *App) probeUSB(idx int, value uint32, seconds int) error {
	orig, err := ReadVCP(idx, 0xE7)
	if err != nil {
		return fmt.Errorf("lecture du port USB actuel impossible : %w", err)
	}
	if err := WriteVCP(idx, 0xE7, value); err != nil {
		_ = WriteVCP(idx, 0xE7, orig)
		return err
	}
	a.hold(seconds)
	return WriteVCP(idx, 0xE7, orig)
}

// ---- Capacités de l'écran ----

// InputOption est une entrée vidéo proposée par l'écran.
type InputOption struct {
	Value uint32 `json:"value"`
	Label string `json:"label"`
}

// Capabilities regroupe ce que l'écran annonce pour l'entrée vidéo (60) et le KVM USB (E7).
type Capabilities struct {
	Inputs      []InputOption `json:"inputs"`
	USB         []uint32      `json:"usb"`
	FromMonitor bool          `json:"fromMonitor"`
	Note        string        `json:"note,omitempty"`
}

var inputNames = map[uint32]string{
	1: "VGA 1", 2: "VGA 2", 3: "DVI 1", 4: "DVI 2",
	15: "DisplayPort 1", 16: "DisplayPort 2", 17: "HDMI 1", 18: "HDMI 2", 27: "USB-C",
}

func inputOption(v uint32) InputOption {
	if n, ok := inputNames[v]; ok {
		return InputOption{Value: v, Label: fmt.Sprintf("%s (valeur %d)", n, v)}
	}
	return InputOption{Value: v, Label: fmt.Sprintf("Entrée %d", v)}
}

func fallbackCapabilities(note string) Capabilities {
	c := Capabilities{USB: []uint32{0, 1, 2, 3}, Note: note}
	for _, v := range []uint32{15, 17, 18, 19, 27} { // valeurs du U4323QE
		c.Inputs = append(c.Inputs, inputOption(v))
	}
	return c
}

func capabilitiesFromString(s string) (Capabilities, bool) {
	vals := capabilityValues(s, 0x60)
	if len(vals) == 0 {
		return Capabilities{}, false
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
	c := Capabilities{FromMonitor: true, USB: capabilityValues(s, 0xE7)}
	for _, v := range vals {
		c.Inputs = append(c.Inputs, inputOption(v))
	}
	sort.Slice(c.USB, func(i, j int) bool { return c.USB[i] < c.USB[j] })
	return c, true
}

// Capabilities lit une fois les entrées et ports USB annoncés par l'écran (quelques secondes),
// puis les conserve. Si l'écran est occupé ou ne répond pas, une liste de repli est renvoyée.
func (a *App) Capabilities() Capabilities {
	a.capMu.Lock()
	if a.caps != nil {
		c := *a.caps
		a.capMu.Unlock()
		return c
	}
	a.capMu.Unlock()

	if !a.opMu.TryLock() {
		return fallbackCapabilities("écran occupé : liste par défaut")
	}
	defer a.opMu.Unlock()

	type result struct {
		s   string
		err error
	}
	ch := make(chan result, 1)
	idx := a.Config().MonitorIndex
	go func() {
		s, err := ReadCapabilities(idx)
		ch <- result{s, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			logf("capacités illisibles : %v", r.err)
			return fallbackCapabilities("capacités illisibles : liste par défaut")
		}
		c, ok := capabilitiesFromString(r.s)
		if !ok {
			logf("capacités sans entrée vidéo : %q", r.s)
			return fallbackCapabilities("l'écran n'annonce pas ses entrées : liste par défaut")
		}
		a.capMu.Lock()
		a.caps = &c
		a.capMu.Unlock()
		return c
	case <-time.After(20 * time.Second):
		logf("lecture des capacités : délai dépassé")
		return fallbackCapabilities("l'écran ne répond pas : liste par défaut")
	}
}

// ---- Icône de la zone de notification ----

// pinIconOnce épingle l'icône dans la zone de notification, une seule fois : si l'utilisateur la
// masque ensuite lui-même, on ne la remet pas.
func (a *App) pinIconOnce() {
	a.mu.Lock()
	done := a.cfg.IconPinned
	a.mu.Unlock()
	if done {
		return
	}
	for i := 0; i < 30; i++ {
		time.Sleep(time.Second)
		if pinTrayIcon() {
			a.mu.Lock()
			a.cfg.IconPinned = true
			cfg := a.cfg
			a.mu.Unlock()
			_ = saveConfig(cfg)
			logf("icône épinglée dans la zone de notification")
			return
		}
	}
	logf("icône : entrée Windows introuvable, non épinglée")
}

// ---- État pour l'interface ----

// ModeView ajoute à un mode les étapes calculées, ou la raison pour laquelle il est incomplet.
type ModeView struct {
	Mode
	Resolved []Step `json:"resolved"`
	Problem  string `json:"problem,omitempty"`
}

// State est l'instantané envoyé à l'interface.
type State struct {
	Monitors     []string          `json:"monitors"`
	MonitorIndex int               `json:"monitorIndex"`
	Values       map[string]int64  `json:"values"` // -1 si illisible
	Computers    []Computer        `json:"computers"`
	Modes        []ModeView        `json:"modes"`
	Autostart    bool              `json:"autostart"`
	Status       Status            `json:"status"`
	HotkeyErrors map[string]string `json:"hotkeyErrors"`
}

func modeViews(cfg Config) []ModeView {
	out := make([]ModeView, 0, len(cfg.Modes))
	for _, m := range cfg.Modes {
		v := ModeView{Mode: m}
		steps, err := cfg.resolve(m)
		if err != nil {
			v.Problem = err.Error()
		}
		v.Resolved = steps
		out = append(out, v)
	}
	return out
}

func (a *App) ReadValues(monitor int) map[string]int64 {
	vals := map[string]int64{}
	for _, c := range monitorCodes {
		v, err := ReadVCP(monitor, c)
		key := fmt.Sprintf("%02X", c)
		if err != nil {
			vals[key] = -1
			continue
		}
		vals[key] = int64(v)
	}
	return vals
}

// SetConfig valide, enregistre les raccourcis puis sauvegarde. Les erreurs de raccourci sont renvoyées par mode.
func (a *App) SetConfig(monitor int, computers []Computer, modes []Mode) (map[string]string, error) {
	comps, err := validateComputers(computers)
	if err != nil {
		return nil, err
	}
	valid, err := validateModes(modes, comps)
	if err != nil {
		return nil, err
	}
	hkErrs := setHotkeys(valid)
	a.mu.Lock()
	a.cfg.MonitorIndex, a.cfg.Computers, a.cfg.Modes = monitor, comps, valid
	cfg := a.cfg
	a.mu.Unlock()
	if err := saveConfig(cfg); err != nil {
		return hkErrs, err
	}
	if a.onModesChanged != nil {
		a.onModesChanged()
	}
	return hkErrs, nil
}
