//go:build windows

package main

import (
	"runtime"
	"time"
	"unsafe"
)

var (
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procPeekMessage      = user32.NewProc("PeekMessageW")
)

const (
	wmHotkey     = 0x0312
	pmRemove     = 0x0001
	modNoRepeat  = 0x4000
	hotkeyPollMs = 25
)

type point struct{ X, Y int32 }

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type hkRequest struct {
	modes []Mode
	reply chan map[string]string
}

var hkReload = make(chan hkRequest)

// startHotkeys lance la boucle de messages qui reçoit les raccourcis globaux.
// RegisterHotKey est lié au thread appelant : tout se passe donc sur un thread dédié.
func startHotkeys(trigger func(modeID string)) {
	go func() {
		runtime.LockOSThread()
		registered := map[int]string{}
		for {
			var m winMsg
			for {
				r, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
				if r == 0 {
					break
				}
				if m.Message == wmHotkey {
					if id, ok := registered[int(m.WParam)]; ok {
						go trigger(id)
					}
				}
			}
			select {
			case req := <-hkReload:
				for n := range registered {
					procUnregisterHotKey.Call(0, uintptr(n))
				}
				registered = map[int]string{}
				errs := map[string]string{}
				for i, md := range req.modes {
					if md.Hotkey == "" {
						continue
					}
					hk, err := parseHotkey(md.Hotkey)
					if err != nil {
						errs[md.ID] = err.Error()
						continue
					}
					n := i + 1
					r, _, _ := procRegisterHotKey.Call(0, uintptr(n), uintptr(hk.Mods|modNoRepeat), uintptr(hk.VK))
					if r == 0 {
						errs[md.ID] = "raccourci déjà utilisé par Windows ou une autre application"
						continue
					}
					registered[n] = md.ID
				}
				req.reply <- errs
			case <-time.After(hotkeyPollMs * time.Millisecond):
			}
		}
	}()
}

// setHotkeys enregistre les raccourcis des modes et renvoie les erreurs par identifiant de mode.
func setHotkeys(modes []Mode) map[string]string {
	req := hkRequest{modes: modes, reply: make(chan map[string]string, 1)}
	hkReload <- req
	return <-req.reply
}
