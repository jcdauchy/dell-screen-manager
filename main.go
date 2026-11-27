//go:build windows

// Dell Screen Manager: a lightweight alternative to Dell Display Manager to switch the mode
// (PBP / full screen), the video input and the USB KVM of a Dell monitor through DDC/CI.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"fyne.io/systray"
)

const maxTrayModes = 10

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "--background" && args[0] != "ui" {
		attachConsole()
		logEcho = true
		initLog()
		os.Exit(runCLI(args))
	}
	background := len(args) > 0 && args[0] == "--background"
	initLog()
	redirectStderr(logFile)
	logf("starting version %s (pid %d, arguments %v)", versionString(), os.Getpid(), args)

	if !acquireSingleInstance() {
		// Already running: just reopen the UI of the existing instance.
		logf("already running: opening the existing UI")
		if ri, err := readRunInfo(); err == nil {
			openURL(fmt.Sprintf("http://127.0.0.1:%d/?t=%s", ri.Port, ri.Token))
		}
		return
	}

	app := NewApp()
	if err := app.startServer(); err != nil {
		logf("cannot start: %v", err)
		fmt.Fprintln(os.Stderr, T("cannot start: %v", err))
		os.Exit(1)
	}
	startHotkeys(func(id string) {
		if err := app.Apply(id); err != nil {
			app.setStatus(func(s *Status) { s.Error = err.Error(); s.Seq++ })
		}
	})
	hotkeyErrs.Lock()
	hotkeyErrs.m = setHotkeys(app.Config().Modes)
	hotkeyErrs.Unlock()

	app.quit = systray.Quit
	systray.Run(func() { onReady(app, !background) }, func() {
		logf("stopping")
		os.Remove(runInfoPath())
	})
	logf("normal exit")
}

func onReady(app *App, showUI bool) {
	logf("notification-area icon ready")
	go app.pinIconOnce()
	systray.SetIcon(trayIcon())
	systray.SetTooltip(appTitle())
	systray.SetOnTapped(func() { openURL(app.uiURL()) })

	open := systray.AddMenuItem(T("Open window"), "")
	systray.AddSeparator()
	items := make([]*systray.MenuItem, maxTrayModes)
	for i := range items {
		it := systray.AddMenuItem("", "")
		it.Hide()
		items[i] = it
		go func(idx int) {
			for range it.ClickedCh {
				if modes := app.Config().Modes; idx < len(modes) {
					if err := app.Apply(modes[idx].ID); err != nil {
						app.setStatus(func(s *Status) { s.Error = err.Error(); s.Seq++ })
					}
				}
			}
		}(i)
	}
	systray.AddSeparator()
	quit := systray.AddMenuItem(T("Quit"), "")

	// refresh rewrites the menu titles: called at start, and after the modes or the language change.
	refresh := func() {
		open.SetTitle(T("Open window"))
		quit.SetTitle(T("Quit"))
		modes := app.Config().Modes
		for i, it := range items {
			if i >= len(modes) {
				it.Hide()
				continue
			}
			title := modes[i].Name
			if modes[i].Hotkey != "" {
				title += "   (" + modes[i].Hotkey + ")"
			}
			it.SetTitle(title)
			it.Show()
		}
	}
	refresh()
	app.onModesChanged = refresh
	app.onStatus = func(text string) {
		if len(text) > 120 {
			text = text[:120]
		}
		systray.SetTooltip(text)
	}

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				openURL(app.uiURL())
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()

	if showUI {
		openURL(app.uiURL())
	}
}

const helpEN = `Dell Screen Manager

  dell-screen-manager.exe              tray icon + UI window
  dell-screen-manager.exe list         list the modes and their hotkeys
  dell-screen-manager.exe monitors     list the monitors and which one answers DDC/CI
  dell-screen-manager.exe read         show the current values (60, E9, E7)
  dell-screen-manager.exe apply <mode> apply a mode (identifier or name)
  dell-screen-manager.exe set <vcp> <value>   write a DDC/CI command (VCP code in hexadecimal)
  dell-screen-manager.exe icon <file.ico>     write the program icon to a file
  dell-screen-manager.exe version      show the version (also --version)`

const helpFR = `Dell Screen Manager

  dell-screen-manager.exe              icône dans la zone de notification + fenêtre
  dell-screen-manager.exe list         liste les modes et leurs raccourcis
  dell-screen-manager.exe monitors     liste les écrans et celui qui répond en DDC/CI
  dell-screen-manager.exe read         affiche les valeurs actuelles (60, E9, E7)
  dell-screen-manager.exe apply <mode> applique un mode (identifiant ou nom)
  dell-screen-manager.exe set <vcp> <valeur>  écrit une commande DDC/CI (code VCP en hexadécimal)
  dell-screen-manager.exe icon <fichier.ico>  écrit l'icône du programme dans un fichier
  dell-screen-manager.exe version      affiche la version (aussi --version)`

// runCLI lets scripts use the program without the UI.
func runCLI(args []string) int {
	app := NewApp()
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println(appName, versionString())
	case "list":
		cfg := app.Config()
		for _, m := range cfg.Modes {
			hk := m.Hotkey
			if hk == "" {
				hk = "-"
			}
			fmt.Printf("%-16s %-14s %s\n", m.ID, hk, m.Name)
		}
	case "monitors":
		// Which monitors does Windows see, and which one answers DDC/CI? '*' marks the one that is driven.
		mons := ListMonitors()
		cfg := app.Config()
		used := pickMonitor(mons, cfg.MonitorID, cfg.MonitorIndex)
		for _, m := range mons {
			mark, ddc := " ", T("no")
			if m.Index == used {
				mark = "*"
			}
			if m.DDC {
				ddc = T("yes")
			}
			fmt.Printf("%s #%d  %-8s  DDC/CI: %-4s  %s\n", mark, m.Index, m.ID, ddc, m.Name)
		}
		if len(mons) == 0 {
			fmt.Println(T("no DDC/CI-capable monitor detected"))
		}
	case "read":
		vals := app.ReadValues(app.monitorIndex())
		for _, c := range monitorCodes {
			k := fmt.Sprintf("%02X", c)
			fmt.Printf("%s = %d\n", k, vals[k])
		}
	case "apply":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, T("usage: apply <mode>"))
			return 2
		}
		if err := app.RunSync(strings.Join(args[1:], " ")); err != nil {
			fmt.Fprintln(os.Stderr, T("error: %s", err))
			return 1
		}
		fmt.Println(T("done"))
	case "set":
		if len(args) != 3 {
			fmt.Fprintln(os.Stderr, T("usage: set <VCP code in hexadecimal> <value>"))
			return 2
		}
		code, err := parseVCP(args[1])
		val, err2 := strconv.ParseUint(args[2], 10, 32)
		if err != nil || err2 != nil {
			fmt.Fprintln(os.Stderr, T("invalid code or value"))
			return 2
		}
		if err := WriteVCP(app.monitorIndex(), code, uint32(val)); err != nil {
			fmt.Fprintln(os.Stderr, T("error: %s", err))
			return 1
		}
		fmt.Println(T("done"))
	case "icon":
		// Used by install.ps1 to give the shortcut an icon.
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, T("usage: icon <file.ico>"))
			return 2
		}
		if err := os.WriteFile(args[1], trayIcon(), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, T("error: %s", err))
			return 1
		}
		fmt.Println(T("done"))
	default:
		if curLang() == "fr" {
			fmt.Println(helpFR)
		} else {
			fmt.Println(helpEN)
		}
	}
	return 0
}
