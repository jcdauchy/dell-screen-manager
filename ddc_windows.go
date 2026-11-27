//go:build windows

package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Accès DDC/CI (VESA MCCS) via l'API Windows "Monitor Configuration" (dxva2).

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	dxva2                   = syscall.NewLazyDLL("dxva2.dll")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetNumPhys          = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	procGetPhys             = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	procDestroyPhys         = dxva2.NewProc("DestroyPhysicalMonitors")
	procGetVCP              = dxva2.NewProc("GetVCPFeatureAndVCPFeatureReply")
	procSetVCP              = dxva2.NewProc("SetVCPFeature")
	procCapLen              = dxva2.NewProc("GetCapabilitiesStringLength")
	procCapReq              = dxva2.NewProc("CapabilitiesRequestAndCapabilitiesReply")
)

// physicalMonitor reproduit PHYSICAL_MONITOR (8 + 256 octets en 64 bits).
type physicalMonitor struct {
	Handle uintptr
	Desc   [128]uint16
}

var (
	enumMu   sync.Mutex
	enumList []uintptr
	enumCB   = syscall.NewCallback(func(hMon, hdc, rect, data uintptr) uintptr {
		enumList = append(enumList, hMon)
		return 1
	})
)

func enumHMonitors() []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumList = nil
	procEnumDisplayMonitors.Call(0, 0, enumCB, 0)
	return append([]uintptr(nil), enumList...)
}

// openMonitors ouvre les poignées physiques. À refermer avec closeMonitors.
// Les poignées ne sont jamais conservées : un changement de mode (PBP) modifie
// la topologie de l'affichage et les invalide.
func openMonitors() []physicalMonitor {
	var out []physicalMonitor
	for _, hm := range enumHMonitors() {
		var n uint32
		r, _, _ := procGetNumPhys.Call(hm, uintptr(unsafe.Pointer(&n)))
		if r == 0 || n == 0 {
			continue
		}
		arr := make([]physicalMonitor, n)
		r, _, _ = procGetPhys.Call(hm, uintptr(n), uintptr(unsafe.Pointer(&arr[0])))
		if r == 0 {
			continue
		}
		out = append(out, arr...)
	}
	return out
}

func closeMonitors(ms []physicalMonitor) {
	if len(ms) == 0 {
		return
	}
	procDestroyPhys.Call(uintptr(len(ms)), uintptr(unsafe.Pointer(&ms[0])))
}

func monitorDescriptions() []string {
	ms := openMonitors()
	defer closeMonitors(ms)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, syscall.UTF16ToString(m.Desc[:]))
	}
	return out
}

// withMonitor ouvre l'écran n°idx le temps de l'appel de fn.
func withMonitor(idx int, fn func(h uintptr) error) error {
	ms := openMonitors()
	defer closeMonitors(ms)
	if len(ms) == 0 {
		return errors.New("aucun écran compatible DDC/CI détecté")
	}
	if idx < 0 || idx >= len(ms) {
		return fmt.Errorf("écran n°%d introuvable (%d détecté(s))", idx, len(ms))
	}
	return fn(ms[idx].Handle)
}

func getVCP(h uintptr, code byte) (cur, max uint32, err error) {
	for try := 0; try < 3; try++ {
		var vct uint32
		r, _, e := procGetVCP.Call(h, uintptr(code),
			uintptr(unsafe.Pointer(&vct)), uintptr(unsafe.Pointer(&cur)), uintptr(unsafe.Pointer(&max)))
		if r != 0 {
			return cur, max, nil
		}
		err = e
		time.Sleep(300 * time.Millisecond)
	}
	return 0, 0, fmt.Errorf("lecture de la commande %02X impossible: %v", code, err)
}

func setVCP(h uintptr, code byte, value uint32) error {
	var err error
	for try := 0; try < 5; try++ {
		r, _, e := procSetVCP.Call(h, uintptr(code), uintptr(value))
		if r != 0 {
			return nil
		}
		err = e
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("écriture de la commande %02X=%d impossible: %v", code, value, err)
}

// ReadVCP lit la valeur courante d'une commande sur l'écran n°idx.
func ReadVCP(idx int, code byte) (uint32, error) {
	var v uint32
	err := withMonitor(idx, func(h uintptr) error {
		var e error
		v, _, e = getVCP(h, code)
		return e
	})
	return v, err
}

// ReadCapabilities demande à l'écran sa chaîne de capacités (liste des commandes et de leurs
// valeurs permises). L'échange est lent : plusieurs secondes.
func ReadCapabilities(idx int) (string, error) {
	var out string
	err := withMonitor(idx, func(h uintptr) error {
		var n uint32
		if r, _, e := procCapLen.Call(h, uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
			return fmt.Errorf("longueur des capacités illisible : %v", e)
		}
		buf := make([]byte, n)
		if r, _, e := procCapReq.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(n)); r == 0 {
			return fmt.Errorf("capacités illisibles : %v", e)
		}
		out = strings.TrimRight(string(buf), "\x00")
		return nil
	})
	return out, err
}

// WriteVCP écrit une valeur sur l'écran n°idx.
func WriteVCP(idx int, code byte, value uint32) error {
	return withMonitor(idx, func(h uintptr) error { return setVCP(h, code, value) })
}
