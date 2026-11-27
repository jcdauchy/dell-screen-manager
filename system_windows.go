//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "DellScreenManager"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW         = kernel32.NewProc("CreateMutexW")
	procAttachConsole        = kernel32.NewProc("AttachConsole")
	procGetUserDefaultUILang = kernel32.NewProc("GetUserDefaultUILanguage")
)

// systemLang returns "fr" if the Windows display language is French, "en" otherwise.
func systemLang() string {
	id, _, _ := procGetUserDefaultUILang.Call()
	if id&0x3FF == 0x0C { // primary language identifier of French
		return "fr"
	}
	return "en"
}

// acquireSingleInstance returns false if another instance is already running.
func acquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString("Local\\DellScreenManager")
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	_ = h
	return err != syscall.Errno(183) // ERROR_ALREADY_EXISTS
}

// attachConsole connects the text output to the parent terminal (the exe uses the Windows GUI subsystem).
func attachConsole() {
	// Output already redirected (file, pipe): keep it as it is.
	if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != syscall.InvalidHandle {
		return
	}
	const attachParent = ^uintptr(0) // (DWORD)-1
	if r, _, _ := procAttachConsole.Call(attachParent); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

// redirectStderr also sends Go runtime crashes (which write straight to the standard error handle)
// to the log file.
func redirectStderr(f *os.File) {
	if f == nil {
		return
	}
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
	os.Stderr = f
}

// pinTrayIcon asks Windows 11 to always show the icon in the notification area (otherwise it goes
// under the "^" arrow). It returns false until Windows has registered the icon.
func pinTrayIcon() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	const base = `Control Panel\NotifyIconSettings`
	root, err := registry.OpenKey(registry.CURRENT_USER, base, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer root.Close()
	names, _ := root.ReadSubKeyNames(-1)
	found := false
	for _, n := range names {
		k, err := registry.OpenKey(registry.CURRENT_USER, base+`\`+n, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			continue
		}
		if p, _, _ := k.GetStringValue("ExecutablePath"); strings.EqualFold(p, exe) {
			if k.SetDWordValue("IsPromoted", 1) == nil {
				found = true
			}
		}
		k.Close()
	}
	return found
}

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValueName)
	return err == nil
}

func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runValueName); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValueName, `"`+exe+`" --background`)
}

// openURL opens the UI in an Edge/Chrome application window, or in the default browser.
func openURL(url string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if exec.Command(c, "--app="+url, "--window-size=620,760").Start() == nil {
				return
			}
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
