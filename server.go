package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

//go:embed ui/index.html
var uiFS embed.FS

// runInfo is written to the configuration folder so that a second instance can find the UI of the
// first one.
type runInfo struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func runInfoPath() string { return filepath.Join(configDir(), "run.json") }

func readRunInfo() (runInfo, error) {
	var ri runInfo
	b, err := os.ReadFile(runInfoPath())
	if err != nil {
		return ri, err
	}
	return ri, json.Unmarshal(b, &ri)
}

func (a *App) uiURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/?t=%s", a.port, a.token)
}

// startServer listens on 127.0.0.1 only, on a random port. Every request must carry the per-run
// token and the right Host header (protection against third-party web pages and DNS rebinding).
func (a *App) startServer() error {
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		return err
	}
	a.token = hex.EncodeToString(tok)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	a.port = ln.Addr().(*net.TCPAddr).Port

	_ = os.MkdirAll(configDir(), 0o755)
	b, _ := json.Marshal(runInfo{Port: a.port, Token: a.token, PID: os.Getpid()})
	_ = os.WriteFile(runInfoPath(), b, 0o600)

	mux := http.NewServeMux()
	mux.HandleFunc("/", a.guard(a.handleIndex, false))
	mux.HandleFunc("/api/state", a.guard(a.handleState, true))
	mux.HandleFunc("/api/status", a.guard(a.handleStatus, true))
	mux.HandleFunc("/api/apply", a.guard(a.handleApply, true))
	mux.HandleFunc("/api/capabilities", a.guard(a.handleCapabilities, true))
	mux.HandleFunc("/api/probe", a.guard(a.handleProbe, true))
	mux.HandleFunc("/api/monitors", a.guard(a.handleMonitors, true))
	mux.HandleFunc("/api/monitor", a.guard(a.handleMonitor, true))
	mux.HandleFunc("/api/config", a.guard(a.handleConfig, true))
	mux.HandleFunc("/api/language", a.guard(a.handleLanguage, true))
	mux.HandleFunc("/api/autostart", a.guard(a.handleAutostart, true))
	mux.HandleFunc("/api/quit", a.guard(a.handleQuit, true))

	go http.Serve(ln, mux)
	return nil
}

func (a *App) guard(h http.HandlerFunc, api bool) http.HandlerFunc {
	want := net.JoinHostPort("127.0.0.1", strconv.Itoa(a.port))
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != want {
			http.Error(w, T("host refused"), http.StatusForbidden)
			return
		}
		if api {
			if r.Header.Get("X-Token") != a.token {
				http.Error(w, T("invalid token"), http.StatusForbidden)
				return
			}
		} else if r.URL.Query().Get("t") != a.token {
			http.Error(w, T("invalid token: open the interface from the notification-area icon"), http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func badRequest(w http.ResponseWriter) {
	http.Error(w, T("invalid request"), http.StatusBadRequest)
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, _ := uiFS.ReadFile("ui/index.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
	w.Write(b)
}

var hotkeyErrs struct {
	sync.Mutex
	m map[string]string
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	cfg := a.Config()
	lang := cfg.Language
	if lang == "" {
		lang = "auto"
	}
	st := State{
		Monitors:     monitorDescriptions(),
		MonitorIndex: a.cachedMonitorIndex(),
		Computers:    cfg.Computers,
		Modes:        modeViews(cfg),
		Autostart:    autostartEnabled(),
		Language:     lang,
		LangResolved: curLang(),
		Version:      shortVersion(),
		Build:        versionString(),
		Status:       a.Status(),
	}
	if a.opMu.TryLock() { // do not read the monitor during a mode change
		idx := a.monitorIndex()
		st.MonitorIndex = idx
		st.Values = a.ReadValues(idx)
		a.opMu.Unlock()
	}
	hotkeyErrs.Lock()
	st.HotkeyErrors = hotkeyErrs.m
	hotkeyErrs.Unlock()
	writeJSON(w, st)
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.Status())
}

func (a *App) handleApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil {
		badRequest(w)
		return
	}
	if err := a.Apply(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, map[string]bool{"started": true})
}

func (a *App) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.Capabilities())
}

func (a *App) handleProbe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind    string `json:"kind"`
		Value   int    `json:"value"`
		Seconds int    `json:"seconds"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req) != nil || req.Value < 0 {
		badRequest(w)
		return
	}
	if err := a.Probe(req.Kind, uint32(req.Value), req.Seconds); err != nil {
		code := http.StatusBadRequest
		if isBusy(err) {
			code = http.StatusConflict
		}
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]bool{"started": true})
}

// handleMonitors lists the monitors, each with a DDC/CI test, and the index of the one in use.
func (a *App) handleMonitors(w http.ResponseWriter, r *http.Request) {
	mons, idx, err := a.MonitorList()
	if err != nil {
		code := http.StatusInternalServerError
		if isBusy(err) {
			code = http.StatusConflict
		}
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]any{"monitors": mons, "selected": idx})
}

// handleMonitor chooses the monitor to drive.
func (a *App) handleMonitor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Index int `json:"index"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req) != nil {
		badRequest(w)
		return
	}
	if err := a.SetMonitor(req.Index); err != nil {
		code := http.StatusBadRequest
		if isBusy(err) {
			code = http.StatusConflict
		}
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]int{"selected": req.Index})
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Computers []Computer `json:"computers"`
		Modes     []Mode     `json:"modes"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req) != nil {
		badRequest(w)
		return
	}
	errs, err := a.SetConfig(req.Computers, req.Modes)
	if err != nil && errs == nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	hotkeyErrs.Lock()
	hotkeyErrs.m = errs
	hotkeyErrs.Unlock()
	resp := map[string]any{"hotkeyErrors": errs}
	if err != nil {
		resp["saveError"] = err.Error()
	}
	writeJSON(w, resp)
}

func (a *App) handleLanguage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Language string `json:"language"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req) != nil {
		badRequest(w)
		return
	}
	if err := a.SetLanguage(req.Language); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]string{"language": req.Language, "langResolved": curLang()})
}

func (a *App) handleAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req) != nil {
		badRequest(w)
		return
	}
	if err := setAutostart(req.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"enabled": autostartEnabled()})
}

func (a *App) handleQuit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]bool{"quitting": true})
	if a.quit != nil {
		go a.quit()
	}
}
