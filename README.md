# Dell Screen Manager

**English** | [Français](README.fr.md)

A small Windows tray app (Go, a single exe, no runtime dependencies) that drives a Dell monitor over
**DDC/CI**: switch the **PBP** mode (one PC per half of the screen / one PC full screen), the **video
input** and the **USB KVM**, from a small UI, the tray icon, configurable **global hotkeys** or the
command line. A lightweight alternative to Dell Display Manager for these functions.

Tested on a **Dell U4323QE** with two computers (a desktop on HDMI and a laptop on USB-C). The default
values are specific to that model; a detection assistant finds the right ones on another monitor.
The UI, the tray menu and the messages are available in **English and French**.

## Quick start

On the computer you want to install it on:

```powershell
git clone https://github.com/jcdauchy/dell-screen-manager.git   # or download the repository
cd dell-screen-manager
.\install.ps1 -Build -InstallGo      # builds from source (installs Go with winget if needed)
```

The script asks for administrator rights (UAC), installs the program, adds a Start menu shortcut with
an icon, makes it start with Windows and launches it. See [Installation](#installation).

## Usage

```text
dell-screen-manager.exe              tray icon + UI window
dell-screen-manager.exe --background tray icon only (used by the start-with-Windows entry)
dell-screen-manager.exe list         list the modes and their hotkeys
dell-screen-manager.exe monitors     list the monitors and which one answers DDC/CI
dell-screen-manager.exe read         show the current values (60, E9, E7)
dell-screen-manager.exe apply <mode> apply a mode (identifier or name)
dell-screen-manager.exe set <vcp> <value>   write a DDC/CI command (VCP code in hexadecimal)
dell-screen-manager.exe icon <file.ico>     write the program icon to a file (used by install.ps1)
dell-screen-manager.exe version      show the version (also --version)
```

The version is also shown next to the title in the window and in the tray icon's tooltip.

### My computers

You declare each computer once: its **video input** (VCP command `60`) and its **USB upstream
cable** (VCP command `E7`, the KVM). Modes are then computed from these computers, so when you move a
cable there is a single line to change. Kinds of modes:

| Kind | Effect |
|---|---|
| Full screen | the chosen computer alone on the whole screen (`60` = its input, `E9` = 0) |
| Keyboard/mouse | the KVM sends the monitor's keyboard and mouse to the chosen computer (`E7`) |
| Side by side | two sources in PBP (`E9` = 36); the chosen computer is on the main input |
| Custom mode | a list of `command = value` steps written by hand |

The lists of inputs and USB ports come from the monitor itself (its DDC/CI capabilities string, read once).

### Detection assistant

Instead of guessing values, the assistant tries each video input and each USB port for 8 seconds, asks
what you saw (which computer was displayed, on which one the keyboard reacted), then **restores the
original state by itself**, even if the picture or the keyboard disappeared. The "Test this input" and
"Test this USB port" buttons do the same for a single setting. During a video test the monitor goes to
full screen so the tested input is clearly visible.

### Interface

- **Monitor**: the program drives the monitor that answers DDC/CI, preferring a Dell, and remembers it by its
  identifier. A laptop also reports **its own panel**, which does not answer DDC/CI: if there are several
  monitors, a list lets you choose (each is tested and marked "DDC/CI OK" or "no DDC/CI"). The error
  "A device attached to the system is not functioning" usually means the wrong monitor is selected, or that
  DDC/CI is off in the monitor's menu. `dell-screen-manager.exe monitors` shows the same information.
- **Apply** runs a mode; progress is shown during the pauses between steps.
- To set a hotkey, click in its field and press the combination (at least Ctrl, Alt or Shift;
  Backspace clears it). Hotkeys work when the window is closed.
- In a custom mode, **Verify** reads the value back after writing it and rewrites it until the monitor
  has taken it (computed modes always do this for `60` and `E9`).
- **Start with Windows** adds a `HKCU\...\Run` entry, no administrator rights needed.
- **Language**: Automatic (follows the Windows display language, English if it is neither), English or
  French. It applies to the UI, the tray menu, the messages and the command line.
- Clicking the tray icon opens the window; its menu lists the modes (10 at most). On first launch the
  program tries to ask Windows 11 to show the icon permanently instead of under the "^" arrow; if Windows
  has no entry for it (seen on some installations) it says so in the log and you can drag the icon out
  of the arrow yourself.

The configuration is in `%APPDATA%\DellScreenManager\config.json` (migrated automatically between
versions). [`config.example.json`](config.example.json) is an example: copy it there and adapt the names,
video inputs and USB ports to your setup. The log is `app.log` next to it: read-backs from the monitor
and any failure, including at Windows startup.

## Installation

**From a release** (no Go needed): download `dell-screen-manager-vX.Y.Z-windows-amd64.zip` from the
[Releases](https://github.com/jcdauchy/dell-screen-manager/releases) page, extract it, and run
`.\install.ps1` from the extracted folder. `SHA256SUMS.txt` lets you check the download; see
[RELEASING.md](RELEASING.md) (it also explains how a release is made).

[`install.ps1`](install.ps1) installs the program, creates a Start menu shortcut with an icon, adds it
to Windows startup (the tray icon then appears and the hotkeys are active as soon as you sign in) and
starts it. It needs administrator rights and **relaunches itself elevated** (UAC prompt).

```powershell
.\install.ps1                      # installs the exe placed next to the script (or in .\dist)
.\install.ps1 -Build -InstallGo    # builds from the repository (installs Go with winget if needed)
.\install.ps1 -Uninstall           # uninstalls, keeping the configuration
```

If script execution is blocked: `powershell -ExecutionPolicy Bypass -File .\install.ps1`.

| Option | Effect |
|---|---|
| `-InstallDir <folder>` | installation folder (default `C:\Program Files\DellScreenManager`) |
| `-ExePath <exe>` | install an already built exe |
| `-Build` / `-InstallGo` | build from source (Go required) / install Go with winget |
| `-AllUsers` | start with Windows for all users (`HKLM`) instead of the current user |
| `-NoStartup`, `-NoShortcut`, `-NoLaunch` | do not add to startup / create no shortcut / do not launch |
| `-DesktopShortcut` | also add a desktop shortcut |
| `-Uninstall`, `-RemoveConfig` | uninstall; also delete the configuration and log |
| `-Language auto\|en\|fr` | language of the script's messages |

The configuration belongs to each Windows user (`%APPDATA%\DellScreenManager`). To reuse on a second
computer the modes already set up on the first, copy its `config.json` to the same place: it only
contains names, input values and hotkeys. Each computer drives the monitor through its own video cable
(DDC/CI must be enabled in the monitor's menu).

## Building

Go 1.27 or newer (the version in `go.mod`), Windows only.

```powershell
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist\dell-screen-manager.exe .
```

## Values observed on the U4323QE

Measured by reading the monitor's commands; these are observations, not Dell documentation.

| Command | Role | Values |
|---|---|---|
| `60` | Video input (VESA standard) | 15 = DP, 17 = HDMI 1, 18 = HDMI 2, 27 = USB-C |
| `E9` | PBP mode (Dell-specific) | 36 = two sources side by side, 0 = one source full screen |
| `E7` | USB KVM (Dell-specific) | 5440 = main computer, 1 = second computer |

In "side by side" mode, command `60` selects the source of the main half. To go to one PC full screen
you must set the input **then** `E9`. Right after writing `E9` the monitor **disappears for 1 to 2
seconds** from Windows' point of view (display topology change) and may ignore the write: the program
therefore reads the value back and rewrites it until it is taken. The values read on `60` have a high byte
that does not matter (4379 = 0x111B for input 27).

## Limits and safety

- **DDC/CI must be enabled** in the monitor's menu, and the video cable must carry it.
- The manufacturer-specific commands (`E7`, `E9`) differ between models: try them with `read` and `set`,
  staying in front of the monitor, because a wrong value can move the picture or the keyboard to
  another computer (the monitor's buttons bring them back). The detection assistant restores the original
  state automatically.
- The UI is a small **local** HTTP server (`127.0.0.1`, random port). Every request needs a token generated
  at each launch and the right `Host` header, so a random web page cannot drive the monitor.
- The exe is not signed: Windows SmartScreen may flag it.

## Translating

The Go messages are written in English and translated in [`i18n_fr.go`](i18n_fr.go), the UI texts in the
`FR` object of [`ui/index.html`](ui/index.html), and the installer's in the `$FR` table of
[`install.ps1`](install.ps1). Tests check that every text has a translation and that the placeholders
match (`go test ./...`). To add a language, follow the same pattern and extend `resolveLang`
(`i18n.go`) and the language selector.

## License

[MIT](LICENSE): you may clone, use, modify and redistribute this project freely, keeping the copyright
notice.

Independent project, **not affiliated with Dell Technologies**. "Dell" is a trademark of its owners; it is used
here only to say which monitors the tool was tested with. This program is provided without warranty:
writing unsuitable values to a monitor can destabilise it (see "Limits and safety").
