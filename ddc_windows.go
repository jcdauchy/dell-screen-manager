//go:build windows

package main

import (
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// DDC/CI (VESA MCCS) access through the Windows "Monitor Configuration" API (dxva2).

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	dxva2                   = syscall.NewLazyDLL("dxva2.dll")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procEnumDisplayDevicesW = user32.NewProc("EnumDisplayDevicesW")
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

// monitorInfoEx mirrors MONITORINFOEXW (104 bytes).
type monitorInfoEx struct {
	Size    uint32
	Monitor [4]int32
	Work    [4]int32
	Flags   uint32
	Device  [32]uint16
}

// displayDevice mirrors DISPLAY_DEVICEW (840 bytes).
type displayDevice struct {
	Size         uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

// monitorHandle is a physical monitor with what Windows knows about it.
type monitorHandle struct {
	phys     physicalMonitor
	deviceID string // "MONITOR\DEL429C\{4d36e96e-...}\0010"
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

// deviceIDOf returns the Windows device ID of the monitor attached to an HMONITOR.
func deviceIDOf(hm uintptr) string {
	mi := monitorInfoEx{Size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
	if r, _, _ := procGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return ""
	}
	dd := displayDevice{Size: uint32(unsafe.Sizeof(displayDevice{}))}
	if r, _, _ := procEnumDisplayDevicesW.Call(uintptr(unsafe.Pointer(&mi.Device[0])), 0, uintptr(unsafe.Pointer(&dd)), 0); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(dd.DeviceID[:])
}

// openMonitors opens the physical handles; close them with closeMonitors. Handles are never kept:
// changing the PBP mode changes the display topology and invalidates them.
func openMonitors() []monitorHandle {
	var out []monitorHandle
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
		id := deviceIDOf(hm)
		for _, p := range arr {
			out = append(out, monitorHandle{phys: p, deviceID: id})
		}
	}
	return out
}

func closeMonitors(ms []monitorHandle) {
	if len(ms) == 0 {
		return
	}
	phys := make([]physicalMonitor, len(ms))
	for i, m := range ms {
		phys[i] = m.phys
	}
	procDestroyPhys.Call(uintptr(len(phys)), uintptr(unsafe.Pointer(&phys[0])))
}

// monitorIDFromDeviceID extracts "DEL429C" from "MONITOR\DEL429C\{guid}\0010".
func monitorIDFromDeviceID(deviceID string) string {
	parts := strings.Split(deviceID, `\`)
	if len(parts) >= 2 {
		return parts[1]
	}
	return ""
}

// registryEDIDName reads the EDID Windows stored for a monitor and returns its name ("" if unknown).
func registryEDIDName(deviceID string) string {
	parts := strings.Split(deviceID, `\`)
	if len(parts) < 4 {
		return ""
	}
	driver := parts[2] + `\` + parts[3] // "{4d36e96e-...}\0010", the value named "Driver" of the instance key
	base := `SYSTEM\CurrentControlSet\Enum\DISPLAY\` + parts[1]
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, base, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	defer root.Close()
	instances, _ := root.ReadSubKeyNames(-1)
	for _, inst := range instances {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+inst, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		drv, _, _ := k.GetStringValue("Driver")
		k.Close()
		if !strings.EqualFold(drv, driver) {
			continue
		}
		p, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+inst+`\Device Parameters`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		edid, _, _ := p.GetBinaryValue("EDID")
		p.Close()
		if n := edidName(edid); n != "" {
			return n
		}
	}
	return ""
}

func monitorDescriptions() []string {
	ms := openMonitors()
	defer closeMonitors(ms)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, syscall.UTF16ToString(m.phys.Desc[:]))
	}
	return out
}

// ListMonitors lists the monitors Windows can talk to and tests each one with a single DDC/CI read of
// the input select command (60), so that the one that answers can be told from the laptop's own panel.
func ListMonitors() []MonitorInfo {
	ms := openMonitors()
	defer closeMonitors(ms)
	out := make([]MonitorInfo, 0, len(ms))
	for i, m := range ms {
		desc := syscall.UTF16ToString(m.phys.Desc[:])
		info := MonitorInfo{Index: i, ID: monitorIDFromDeviceID(m.deviceID), Description: desc, Name: desc, Input: -1}
		if n := registryEDIDName(m.deviceID); n != "" {
			info.Name = n
		}
		if cur, _, err := getVCPOnce(m.phys.Handle, 0x60); err == nil {
			info.DDC, info.Input = true, int(cur&0xFF)
		}
		out = append(out, info)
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
	return fn(ms[idx].phys.Handle)
}

// getVCPOnce reads a command with a single attempt (used to probe a monitor quickly).
func getVCPOnce(h uintptr, code byte) (cur, max uint32, err error) {
	var vct uint32
	r, _, e := procGetVCP.Call(h, uintptr(code),
		uintptr(unsafe.Pointer(&vct)), uintptr(unsafe.Pointer(&cur)), uintptr(unsafe.Pointer(&max)))
	if r == 0 {
		return 0, 0, e
	}
	return cur, max, nil
}

func getVCP(h uintptr, code byte) (cur, max uint32, err error) {
	for try := 0; try < 3; try++ {
		var e error
		if cur, max, e = getVCPOnce(h, code); e == nil {
			return cur, max, nil
		}
		err = e
		time.Sleep(300 * time.Millisecond)
	}
	return 0, 0, Errf("cannot read command %02X: %v (is it the right monitor in the Monitor list? is DDC/CI enabled in its menu?)", code, err)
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
