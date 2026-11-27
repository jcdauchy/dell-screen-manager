//go:build windows

// Dell Screen Manager : alternative légère à Dell Display Manager pour changer de mode
// (PBP / plein écran), d'entrée vidéo et de KVM USB d'un écran Dell via DDC/CI.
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
	logf("démarrage (pid %d, arguments %v)", os.Getpid(), args)

	if !acquireSingleInstance() {
		// Déjà lancé : on rouvre simplement l'interface de l'instance existante.
		logf("déjà lancé : ouverture de l'interface existante")
		if ri, err := readRunInfo(); err == nil {
			openURL(fmt.Sprintf("http://127.0.0.1:%d/?t=%s", ri.Port, ri.Token))
		}
		return
	}

	app := NewApp()
	if err := app.startServer(); err != nil {
		logf("démarrage impossible : %v", err)
		fmt.Fprintln(os.Stderr, "démarrage impossible:", err)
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
		logf("arrêt")
		os.Remove(runInfoPath())
	})
	logf("sortie normale")
}

func onReady(app *App, showUI bool) {
	logf("icône de la zone de notification prête")
	go app.pinIconOnce()
	systray.SetIcon(trayIcon())
	systray.SetTooltip("Dell Screen Manager")
	systray.SetOnTapped(func() { openURL(app.uiURL()) })

	open := systray.AddMenuItem("Ouvrir la fenêtre", "")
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
	quit := systray.AddMenuItem("Quitter", "")

	refresh := func() {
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

// runCLI permet d'utiliser le programme dans un script sans interface.
func runCLI(args []string) int {
	app := NewApp()
	switch args[0] {
	case "list":
		cfg := app.Config()
		for _, m := range cfg.Modes {
			hk := m.Hotkey
			if hk == "" {
				hk = "-"
			}
			fmt.Printf("%-16s %-28s %s\n", m.ID, hk, m.Name)
		}
	case "read":
		vals := app.ReadValues(app.Config().MonitorIndex)
		for _, c := range monitorCodes {
			k := fmt.Sprintf("%02X", c)
			fmt.Printf("%s = %d\n", k, vals[k])
		}
	case "apply":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage : apply <mode>")
			return 2
		}
		if err := app.RunSync(strings.Join(args[1:], " ")); err != nil {
			fmt.Fprintln(os.Stderr, "erreur :", err)
			return 1
		}
		fmt.Println("terminé")
	case "set":
		if len(args) != 3 {
			fmt.Fprintln(os.Stderr, "usage : set <code VCP hexadécimal> <valeur>")
			return 2
		}
		code, err := parseVCP(args[1])
		val, err2 := strconv.ParseUint(args[2], 10, 32)
		if err != nil || err2 != nil {
			fmt.Fprintln(os.Stderr, "code ou valeur invalide")
			return 2
		}
		if err := WriteVCP(app.Config().MonitorIndex, code, uint32(val)); err != nil {
			fmt.Fprintln(os.Stderr, "erreur :", err)
			return 1
		}
		fmt.Println("terminé")
	case "icon":
		// Utilisé par install.ps1 pour donner une icône au raccourci du menu Démarrer.
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage : icon <fichier.ico>")
			return 2
		}
		if err := os.WriteFile(args[1], trayIcon(), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "erreur :", err)
			return 1
		}
		fmt.Println("terminé")
	default:
		fmt.Println(`Dell Screen Manager

  dell-screen-manager.exe              icône dans la zone de notification + interface
  dell-screen-manager.exe list         liste les modes et raccourcis
  dell-screen-manager.exe read         affiche les valeurs actuelles (60, E9, E7)
  dell-screen-manager.exe apply <mode> applique un mode (identifiant ou nom)
  dell-screen-manager.exe set <vcp> <valeur>   écrit une commande DDC/CI
  dell-screen-manager.exe icon <fichier.ico>   écrit l'icône du programme dans un fichier`)
	}
	return 0
}
