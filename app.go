package main

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Status describes the running operation or the last finished one (polled by the UI).
type Status struct {
	Running bool   `json:"running"`
	Mode    string `json:"mode"`
	Step    int    `json:"step"`
	Total   int    `json:"total"`
	Detail  string `json:"detail"` // extra text shown while running (e.g. a countdown)
	Message string `json:"message"`
	Error   string `json:"error"`
	Seq     int    `json:"seq"` // increases each time an operation finishes
}

// monitorCodes are the VCP commands shown in the header of the UI.
var monitorCodes = []byte{0x60, 0xE9, 0xE7}

// busyErr means another DDC/CI operation is running. Its message is translated when displayed.
type busyErr struct{}

func (busyErr) Error() string { return T("an operation is already in progress") }

func busyError() error { return busyErr{} }

func isBusy(err error) bool {
	var b busyErr
	return errors.As(err, &b)
}

type App struct {
	mu     sync.Mutex
	cfg    Config
	status Status
	opMu   sync.Mutex // one DDC/CI operation at a time

	capMu sync.Mutex
	caps  *capData // read once from the monitor, then kept

	monMu    sync.Mutex
	monIdx   int  // index of the monitor in use, chosen on first use (see monitorIndex)
	monValid bool // false: choose again next time (after a failure, or when the selection changed)

	port  int
	token string

	onModesChanged func() // called after the configuration or language changed (refreshes the tray menu)
	onStatus       func(string)
	quit           func()
}

func NewApp() *App {
	a := &App{cfg: loadConfig()}
	setLang(resolveLang(a.cfg.Language))
	return a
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
		return fmt.Sprintf("%s: %s", s.Mode, s.Detail)
	case s.Running:
		return T("%s: step %d/%d", s.Mode, s.Step, s.Total)
	case s.Error != "":
		return T("Error: %s", s.Error)
	case s.Message != "":
		return s.Message
	}
	return appTitle()
}

// finish records the end of an operation.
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
	if err != nil {
		a.forgetMonitor() // the monitor may have changed: choose it again next time
	}
}

// Apply starts a mode in the background. It fails if the mode is incomplete or if another
// operation is running.
func (a *App) Apply(key string) error {
	cfg := a.Config()
	mode, ok := cfg.findMode(key)
	if !ok {
		return Errf("mode %q not found", key)
	}
	steps, err := cfg.resolve(mode)
	if err != nil {
		return err
	}
	if !a.opMu.TryLock() {
		return busyError()
	}
	go func() {
		defer a.opMu.Unlock()
		err := a.runSteps(a.monitorIndex(), mode.Name, steps)
		a.finish(T("%s: done", mode.Name), err)
	}()
	return nil
}

// RunSync runs a mode and waits for it to finish (command line).
func (a *App) RunSync(key string) error {
	cfg := a.Config()
	mode, ok := cfg.findMode(key)
	if !ok {
		return Errf("mode %q not found", key)
	}
	steps, err := cfg.resolve(mode)
	if err != nil {
		return err
	}
	return a.runSteps(a.monitorIndex(), mode.Name, steps)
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
		logf("mode %q step %d/%d: %s=%d (verify: %v)", name, i+1, len(steps), st.VCP, st.Value, st.Verify)
		if err := writeStep(monitor, code, st); err != nil {
			logf("  failed: %v", err)
			return Errf("step %d (%s=%d): %w", i+1, st.VCP, st.Value, err)
		}
		if st.DelayMs > 0 && i < len(steps)-1 {
			time.Sleep(time.Duration(st.DelayMs) * time.Millisecond)
		}
	}
	logf("mode %q done", name)
	return nil
}

const (
	verifyTries  = 8
	verifySettle = 1500 * time.Millisecond
)

// sameValue compares the value read back with the requested one. For the video input (60) the high
// byte of the value read is not significant.
func sameValue(code byte, got, want uint32) bool {
	if code == 0x60 {
		return got&0xFF == want&0xFF
	}
	return got == want
}

// writeStep writes a value and, if requested, reads it back until the monitor has taken it.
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
		logf("  read-back %d/%d: %d (expected %d) %v", try, verifyTries, got, st.Value, err)
		if err == nil && sameValue(code, got, st.Value) {
			return nil
		}
		if try < verifyTries {
			logf("  rewriting")
			if werr := WriteVCP(monitor, code, st.Value); werr != nil {
				logf("  rewrite failed: %v", werr)
			}
		}
	}
	return Errf("the monitor did not take the value %d for command %02X after %d tries", st.Value, code, verifyTries)
}

// ---- Tests with automatic return (detection assistant) ----

const (
	probeMinSeconds = 3
	probeMaxSeconds = 30
)

// Probe temporarily sends a video input or a USB port to the monitor, waits, then restores the
// original state by itself, so everything comes back even if the picture or the keyboard vanish.
// For video, the monitor first goes to full screen so the tested input is visible on the whole panel.
func (a *App) Probe(kind string, value uint32, seconds int) error {
	switch kind {
	case "video":
		if value > 255 {
			return Errf("video input out of range: %d", value)
		}
	case "usb":
		if value > 65535 {
			return Errf("USB value out of range: %d", value)
		}
	default:
		return Errf("unknown test type: %q", kind)
	}
	if seconds < probeMinSeconds {
		seconds = probeMinSeconds
	}
	if seconds > probeMaxSeconds {
		seconds = probeMaxSeconds
	}
	if !a.opMu.TryLock() {
		return busyError()
	}
	name := T("Testing video input %d", value)
	if kind == "usb" {
		name = T("Testing USB port %d", value)
	}
	// Set before returning: the UI polls the status right after this call.
	a.setStatus(func(s *Status) {
		*s = Status{Running: true, Mode: name, Total: seconds, Detail: T("preparing…"), Seq: s.Seq}
	})
	go func() {
		defer a.opMu.Unlock()
		logf("%s for %d s", name, seconds)
		idx := a.monitorIndex()
		var err error
		if kind == "video" {
			err = a.probeVideo(idx, value, seconds)
		} else {
			err = a.probeUSB(idx, value, seconds)
		}
		if err != nil {
			logf("%s: failed: %v", name, err)
		}
		a.finish(T("%s: done, original state restored", name), err)
	}()
	return nil
}

// hold waits while updating the countdown shown to the user.
func (a *App) hold(seconds int) {
	for i := 1; i <= seconds; i++ {
		time.Sleep(time.Second)
		left := seconds - i
		a.setStatus(func(s *Status) {
			s.Step = i
			s.Detail = T("automatic return in %d s", left)
		})
	}
	a.setStatus(func(s *Status) { s.Detail = T("restoring the original state…") })
}

func (a *App) probeVideo(idx int, value uint32, seconds int) error {
	origIn, err := ReadVCP(idx, 0x60)
	if err != nil {
		return Errf("cannot read the current input: %w", err)
	}
	origPBP, err := ReadVCP(idx, 0xE9)
	if err != nil {
		return Errf("cannot read the current mode: %w", err)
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
		return Errf("cannot read the current USB port: %w", err)
	}
	if err := WriteVCP(idx, 0xE7, value); err != nil {
		_ = WriteVCP(idx, 0xE7, orig)
		return err
	}
	a.hold(seconds)
	return WriteVCP(idx, 0xE7, orig)
}

// ---- Monitor capabilities ----

// InputOption is a video input offered by the monitor.
type InputOption struct {
	Value uint32 `json:"value"`
	Label string `json:"label"`
}

// Capabilities is what the monitor announces for the video input (60) and the USB KVM (E7).
type Capabilities struct {
	Inputs      []InputOption `json:"inputs"`
	USB         []uint32      `json:"usb"`
	FromMonitor bool          `json:"fromMonitor"`
	Note        string        `json:"note,omitempty"`
}

// capData is the language-independent part of the capabilities, cached after the first read.
type capData struct {
	inputs, usb []uint32
}

var inputNames = map[uint32]string{
	1: "VGA 1", 2: "VGA 2", 3: "DVI 1", 4: "DVI 2",
	15: "DisplayPort 1", 16: "DisplayPort 2", 17: "HDMI 1", 18: "HDMI 2", 27: "USB-C",
}

func inputOption(v uint32) InputOption {
	if n, ok := inputNames[v]; ok {
		return InputOption{Value: v, Label: T("%s (value %d)", n, v)}
	}
	return InputOption{Value: v, Label: T("Input %d", v)}
}

// buildCapabilities turns raw values into labelled options, in the current language.
func buildCapabilities(d capData, fromMonitor bool, note string) Capabilities {
	c := Capabilities{USB: d.usb, FromMonitor: fromMonitor, Note: note}
	for _, v := range d.inputs {
		c.Inputs = append(c.Inputs, inputOption(v))
	}
	return c
}

// Default lists, observed on a Dell U4323QE, used when the monitor does not announce its own.
func fallbackCapabilities(note string) Capabilities {
	return buildCapabilities(capData{inputs: []uint32{15, 17, 18, 19, 27}, usb: []uint32{0, 1, 2, 3}}, false, note)
}

func capDataFromString(s string) (capData, bool) {
	inputs := capabilityValues(s, 0x60)
	if len(inputs) == 0 {
		return capData{}, false
	}
	usb := capabilityValues(s, 0xE7)
	sort.Slice(inputs, func(i, j int) bool { return inputs[i] < inputs[j] })
	sort.Slice(usb, func(i, j int) bool { return usb[i] < usb[j] })
	return capData{inputs: inputs, usb: usb}, true
}

// Capabilities reads once the inputs and USB ports announced by the monitor (a few seconds), then
// keeps them. If the monitor is busy or silent, a default list is returned.
func (a *App) Capabilities() Capabilities {
	a.capMu.Lock()
	cached := a.caps
	a.capMu.Unlock()
	if cached != nil {
		return buildCapabilities(*cached, true, "")
	}

	if !a.opMu.TryLock() {
		return fallbackCapabilities(T("monitor busy: default list"))
	}
	defer a.opMu.Unlock()

	type result struct {
		s   string
		err error
	}
	ch := make(chan result, 1)
	idx := a.monitorIndex()
	go func() {
		s, err := ReadCapabilities(idx)
		ch <- result{s, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			logf("capabilities unreadable: %v", r.err)
			return fallbackCapabilities(T("capabilities unreadable: default list"))
		}
		d, ok := capDataFromString(r.s)
		if !ok {
			logf("capabilities without video inputs: %q", r.s)
			return fallbackCapabilities(T("the monitor does not announce its inputs: default list"))
		}
		a.capMu.Lock()
		a.caps = &d
		a.capMu.Unlock()
		return buildCapabilities(d, true, "")
	case <-time.After(20 * time.Second):
		logf("reading capabilities: timed out")
		return fallbackCapabilities(T("the monitor does not answer: default list"))
	}
}

// ---- Tray icon ----

// pinIconOnce pins the icon in the notification area, once: if the user hides it afterwards,
// it is not put back.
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
			logf("tray icon pinned")
			return
		}
	}
	logf("tray icon: no Windows entry found, not pinned")
}

// ---- State for the UI ----

// ModeView adds to a mode its computed steps, or the reason why it is incomplete.
type ModeView struct {
	Mode
	Resolved []Step `json:"resolved"`
	Problem  string `json:"problem,omitempty"`
}

// State is the snapshot sent to the UI.
type State struct {
	Monitors     []string          `json:"monitors"`
	MonitorIndex int               `json:"monitorIndex"`
	Values       map[string]int64  `json:"values"` // -1 if unreadable
	Computers    []Computer        `json:"computers"`
	Modes        []ModeView        `json:"modes"`
	Autostart    bool              `json:"autostart"`
	Language     string            `json:"language"`     // setting: auto, en or fr
	LangResolved string            `json:"langResolved"` // language in use: en or fr
	Version      string            `json:"version"`      // "v1.2.3" or "dev"
	Build        string            `json:"build"`        // "1.2.3 (abc1234, 2026-11-27)"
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

// SetConfig validates, registers the hotkeys, then saves. Hotkey errors are returned per mode.
func (a *App) SetConfig(computers []Computer, modes []Mode) (map[string]string, error) {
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
	a.cfg.Computers, a.cfg.Modes = comps, valid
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

// ---- Choice of the monitor ----

// monitorIndex returns the index of the monitor to drive. On first use (and again after a failure) it
// lists the monitors and picks one: the one named in the configuration, else the one that answers
// DDC/CI, preferring a Dell. A laptop reports its own panel too, which does not answer DDC/CI.
// Call it with the DDC/CI lock held (opMu) or from the command line.
func (a *App) monitorIndex() int {
	a.monMu.Lock()
	defer a.monMu.Unlock()
	if a.monValid {
		return a.monIdx
	}
	cfg := a.Config()
	mons := ListMonitors()
	a.monIdx = pickMonitor(mons, cfg.MonitorID, cfg.MonitorIndex)
	a.monValid = true
	if a.monIdx < len(mons) {
		m := mons[a.monIdx]
		logf("monitor in use: #%d %s (%s), DDC/CI: %v, %d monitor(s) detected", m.Index, m.Name, m.ID, m.DDC, len(mons))
	} else {
		logf("no monitor detected")
	}
	return a.monIdx
}

// cachedMonitorIndex is the monitor in use if one was already chosen, else the configured index.
// It never talks to a monitor.
func (a *App) cachedMonitorIndex() int {
	a.monMu.Lock()
	defer a.monMu.Unlock()
	if a.monValid {
		return a.monIdx
	}
	return a.Config().MonitorIndex
}

// forgetMonitor makes the next operation choose the monitor again.
func (a *App) forgetMonitor() {
	a.monMu.Lock()
	a.monValid = false
	a.monMu.Unlock()
}

// MonitorList lists the monitors with a DDC/CI test each, and the index of the one in use. It
// refreshes the choice, so it is also what the "Re-read the monitor" button uses.
func (a *App) MonitorList() ([]MonitorInfo, int, error) {
	if !a.opMu.TryLock() {
		return nil, 0, busyError()
	}
	defer a.opMu.Unlock()
	mons := ListMonitors()
	cfg := a.Config()
	idx := pickMonitor(mons, cfg.MonitorID, cfg.MonitorIndex)
	a.monMu.Lock()
	a.monIdx, a.monValid = idx, true
	a.monMu.Unlock()
	return mons, idx, nil
}

// SetMonitor chooses the monitor to drive by its index in the list. It is remembered by its ID, which
// stays the same when a second screen or a dock changes the numbering.
func (a *App) SetMonitor(index int) error {
	if !a.opMu.TryLock() {
		return busyError()
	}
	defer a.opMu.Unlock()
	mons := ListMonitors()
	if index < 0 || index >= len(mons) {
		return Errf("monitor #%d not found (%d detected)", index, len(mons))
	}
	a.mu.Lock()
	a.cfg.MonitorIndex, a.cfg.MonitorID = index, mons[index].ID
	cfg := a.cfg
	a.mu.Unlock()
	a.forgetMonitor()
	a.capMu.Lock()
	a.caps = nil // the capabilities belong to the monitor
	a.capMu.Unlock()
	logf("monitor chosen by the user: #%d %s (%s)", index, mons[index].Name, mons[index].ID)
	return saveConfig(cfg)
}

// SetLanguage changes the language of the UI, the tray menu and the messages ("auto", "en" or "fr").
func (a *App) SetLanguage(l string) error {
	switch l {
	case "auto", "en", "fr":
	default:
		return Errf("unknown language %q", l)
	}
	a.mu.Lock()
	a.cfg.Language = l
	cfg := a.cfg
	a.mu.Unlock()
	setLang(resolveLang(l))
	if a.onModesChanged != nil {
		a.onModesChanged()
	}
	return saveConfig(cfg)
}
