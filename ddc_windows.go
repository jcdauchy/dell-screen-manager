//go:build windows

package main

import (
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// DDC/CI (VESA MCCS) access through the Windows "Monitor Configuration" API (dxva2).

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

// physicalMonitor mirrors PHYSICAL_MONITOR (8 + 256 bytes on 64-bit).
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

// openMonitors opens the physical handles; close them with closeMonitors. Handles are never kept:
// changing the PBP mode changes the display topology and invalidates them.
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

// withMonitor opens monitor number idx for the duration of fn.
func withMonitor(idx int, fn func(h uintptr) error) error {
	ms := openMonitors()
	defer closeMonitors(ms)
	if len(ms) == 0 {
		return Errf("no DDC/CI-capable monitor detected")
	}
	if idx < 0 || idx >= len(ms) {
		return Errf("monitor #%d not found (%d detected)", idx, len(ms))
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
	return 0, 0, Errf("cannot read command %02X: %v", code, err)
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
	return Errf("cannot write command %02X=%d: %v", code, value, err)
}

// ReadVCP reads the current value of a command on monitor number idx.
func ReadVCP(idx int, code byte) (uint32, error) {
	var v uint32
	err := withMonitor(idx, func(h uintptr) error {
		var e error
		v, _, e = getVCP(h, code)
		return e
	})
	return v, err
}

// ReadCapabilities asks the monitor for its capabilities string (the commands it supports and their
// allowed values). The exchange is slow: several seconds.
func ReadCapabilities(idx int) (string, error) {
	var out string
	err := withMonitor(idx, func(h uintptr) error {
		var n uint32
		if r, _, e := procCapLen.Call(h, uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
			return Errf("cannot read the capabilities length: %v", e)
		}
		buf := make([]byte, n)
		if r, _, e := procCapReq.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(n)); r == 0 {
			return Errf("cannot read the capabilities: %v", e)
		}
		out = strings.TrimRight(string(buf), "\x00")
		return nil
	})
	return out, err
}

// WriteVCP writes a value on monitor number idx.
func WriteVCP(idx int, code byte, value uint32) error {
	return withMonitor(idx, func(h uintptr) error { return setVCP(h, code, value) })
}
