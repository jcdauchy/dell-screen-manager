<#
.SYNOPSIS
    Installs (or uninstalls) Dell Screen Manager on this computer.

.DESCRIPTION
    - copies the program to an installation folder (default: C:\Program Files\DellScreenManager);
    - creates a Start menu shortcut with an icon (and, optionally, a desktop one);
    - adds the program to Windows startup so that the tray icon and the global hotkeys are available
      as soon as you sign in;
    - starts the program.

    The script needs administrator rights (Program Files, common Start menu). If it is not already
    elevated, it relaunches itself elevated (a UAC prompt appears).

    The program is looked for in this order: -ExePath, the script folder, then .\dist.
    Otherwise, from a clone of the repository, it is built if Go is installed (see -Build, -InstallGo).

    The configuration (modes, hotkeys) belongs to each Windows user, in %APPDATA%\DellScreenManager.
    To reuse the one of another computer, copy its config.json there.

    Messages are shown in French if the Windows display language is French, in English otherwise
    (see -Language).

.PARAMETER InstallDir
    Installation folder. Default: C:\Program Files\DellScreenManager.
.PARAMETER ExePath
    Path of an already built program to install.
.PARAMETER Build
    Forces a build from the repository sources (Go required), even if an exe is present.
.PARAMETER InstallGo
    With -Build, or when no exe is found: installs Go with winget if it is missing.
.PARAMETER AllUsers
    Start with Windows for all users (HKLM key) instead of the current user (HKCU).
.PARAMETER NoStartup
    Do not add the program to Windows startup.
.PARAMETER NoShortcut
    Do not create a Start menu shortcut.
.PARAMETER DesktopShortcut
    Also create a shortcut on the desktop.
.PARAMETER NoLaunch
    Do not start the program at the end.
.PARAMETER Uninstall
    Uninstalls: removes the startup entry, the shortcuts and the installed files.
.PARAMETER RemoveConfig
    With -Uninstall: also deletes the user's configuration and log.
.PARAMETER NoPause
    Do not wait for a key before closing the elevated window.
.PARAMETER Language
    Language of the messages: auto (default), en or fr.

.EXAMPLE
    .\install.ps1
    Installs the exe placed next to the script (or in .\dist).
.EXAMPLE
    .\install.ps1 -Build -InstallGo
    Builds from the repository (installs Go with winget if needed), then installs.
.EXAMPLE
    .\install.ps1 -Uninstall
    Uninstalls, keeping the configuration.
#>
[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:ProgramFiles 'DellScreenManager'),
    [string]$ExePath,
    [switch]$Build,
    [switch]$InstallGo,
    [switch]$AllUsers,
    [switch]$NoStartup,
    [switch]$NoShortcut,
    [switch]$DesktopShortcut,
    [switch]$NoLaunch,
    [switch]$Uninstall,
    [switch]$RemoveConfig,
    [switch]$NoPause,
    [ValidateSet('auto', 'en', 'fr')]
    [string]$Language = 'auto',
    # Names used for the startup entry and the shortcuts (changed mostly for tests).
    [string]$StartupValueName = 'DellScreenManager',
    [string]$ShortcutName = 'Dell Screen Manager',
    # Passed automatically when the script relaunches itself elevated.
    [switch]$Relaunched
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# ---------------------------------------------------------------- Messages
# English is the source text; $FR holds the French translations, keyed by the English text.
$Lang = $Language
if ($Lang -eq 'auto') { $Lang = if ($PSUICulture -like 'fr*') { 'fr' } else { 'en' } }

$FR = @{
    'Administrator rights are required: the script is relaunching itself elevated (UAC prompt)...' = "Droits administrateur requis : le script se relance en mode élevé (fenêtre UAC)..."
    'Elevation was refused or is impossible: {0}' = "Élévation refusée ou impossible : {0}"
    '    stopping the running program' = "    arrêt du programme en cours d'exécution"
    'Program not found: {0}' = "Programme introuvable : {0}"
    'No {0} next to the script and no source code here. Copy the exe next to install.ps1, or give it with -ExePath.' = "Aucun {0} à côté du script et pas de code source ici. Copiez l'exe à côté de install.ps1, ou indiquez-le avec -ExePath."
    'Go was not found. Install it (winget install GoLang.Go) or rerun with -InstallGo, or provide a compiled exe with -ExePath.' = "Go est introuvable. Installez-le (winget install GoLang.Go) ou relancez avec -InstallGo, ou fournissez un exe déjà compilé avec -ExePath."
    'Installing Go (winget)' = "Installation de Go (winget)"
    'winget was not found: install Go manually (https://go.dev/dl/).' = "winget est introuvable : installez Go manuellement (https://go.dev/dl/)."
    'Go is installed but cannot be found: reopen PowerShell and rerun the script.' = "Go est installé mais introuvable : rouvrez PowerShell et relancez le script."
    'Building with {0}' = "Compilation avec {0}"
    'The build failed.' = "La compilation a échoué."
    'Installing into {0}' = "Installation dans {0}"
    'Icon not generated: the shortcut will use the default icon.' = "Icône non générée : le raccourci aura l'icône par défaut."
    'Shortcuts' = "Raccourcis"
    'Switch the mode, input and USB KVM of the Dell monitor' = "Changer le mode, l'entrée et le KVM USB de l'écran Dell"
    'Start with Windows' = "Démarrage automatique"
    'Installation complete.' = "Installation terminée."
    '    program: {0}' = "    programme : {0}"
    '    configuration: %APPDATA%\DellScreenManager (created on first launch)' = "    configuration : %APPDATA%\DellScreenManager (créée au premier lancement)"
    '    To reuse the modes of another computer, copy its config.json there.' = "    Pour reprendre les modes d'un autre ordinateur, copiez son config.json à cet endroit."
    '    starting the program (window + tray icon)' = "    lancement du programme (fenêtre + icône dans la zone de notification)"
    '    Start {0} from {1} (without administrator rights).' = "    Lancez {0} depuis {1} (sans droits administrateur)."
    'Uninstalling' = "Désinstallation"
    'The folder {0} contains other files: it was not deleted.' = "Le dossier {0} contient d'autres fichiers : il n'a pas été supprimé."
    '    configuration and log deleted' = "    configuration et journal supprimés"
    '    configuration kept (%APPDATA%\DellScreenManager); use -RemoveConfig to delete it' = "    configuration conservée (%APPDATA%\DellScreenManager) ; -RemoveConfig pour la supprimer"
    'Uninstallation complete.' = "Désinstallation terminée."
    'ERROR: {0}' = "ERREUR : {0}"
    'Press Enter to close this window' = "Appuyez sur Entrée pour fermer cette fenêtre"
}

# T returns the message in the current language; {0}, {1}... are filled from $Values.
function T([string]$Msg, [object[]]$Values = @()) {
    $s = $Msg
    if ($Lang -eq 'fr' -and $FR.ContainsKey($Msg)) { $s = $FR[$Msg] }
    if ($Values.Count -gt 0) { $s = $s -f $Values }
    return $s
}

$ExeName = 'dell-screen-manager.exe'
$RunKeyPath = 'Software\Microsoft\Windows\CurrentVersion\Run'
$AppFiles = @($ExeName, 'dell-screen-manager.ico', 'config.example.json', 'LICENSE', 'README.md', 'README.fr.md')

function Write-Step([string]$Text) { Write-Host "==> $Text" -ForegroundColor Cyan }

function Test-Admin {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    ([Security.Principal.WindowsPrincipal]$id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# ---------------------------------------------------------------- Elevation
if (-not (Test-Admin)) {
    Write-Host (T 'Administrator rights are required: the script is relaunching itself elevated (UAC prompt)...')
    $argList = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', ('"{0}"' -f $PSCommandPath), '-Relaunched')
    foreach ($kv in $PSBoundParameters.GetEnumerator()) {
        if ($kv.Value -is [System.Management.Automation.SwitchParameter]) {
            if ($kv.Value.IsPresent) { $argList += "-$($kv.Key)" }
        } else {
            $argList += "-$($kv.Key)"
            $argList += ('"{0}"' -f $kv.Value)
        }
    }
    try {
        $p = Start-Process -FilePath powershell.exe -Verb RunAs -ArgumentList $argList -Wait -PassThru
    } catch {
        Write-Host (T 'Elevation was refused or is impossible: {0}' @($_.Exception.Message)) -ForegroundColor Red
        exit 1
    }
    exit $p.ExitCode
}

# ---------------------------------------------------------------- Helpers
function Get-RunKey([string]$Hive) { '{0}:\{1}' -f $Hive, $RunKeyPath }

function Stop-App {
    $procs = Get-Process -Name ([IO.Path]::GetFileNameWithoutExtension($ExeName)) -ErrorAction SilentlyContinue
    if ($procs) {
        Write-Host (T '    stopping the running program')
        $procs | Stop-Process -Force -ErrorAction SilentlyContinue
        Start-Sleep -Seconds 1
    }
}

function Find-Go {
    $cmd = Get-Command go.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($base in @($env:ProgramFiles, ${env:ProgramFiles(x86)})) {
        if (-not $base) { continue }
        $p = Join-Path $base 'Go\bin\go.exe'
        if (Test-Path -LiteralPath $p) { return $p }
    }
    return $null
}

function Resolve-Exe {
    if ($ExePath) {
        if (-not (Test-Path -LiteralPath $ExePath -PathType Leaf)) { throw (T 'Program not found: {0}' @($ExePath)) }
        return (Resolve-Path -LiteralPath $ExePath).Path
    }
    if (-not $Build) {
        foreach ($c in @((Join-Path $PSScriptRoot $ExeName), (Join-Path $PSScriptRoot "dist\$ExeName"))) {
            if (Test-Path -LiteralPath $c -PathType Leaf) { return $c }
        }
    }
    if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'go.mod'))) {
        throw (T 'No {0} next to the script and no source code here. Copy the exe next to install.ps1, or give it with -ExePath.' @($ExeName))
    }

    $go = Find-Go
    if (-not $go) {
        if (-not $InstallGo) {
            throw (T 'Go was not found. Install it (winget install GoLang.Go) or rerun with -InstallGo, or provide a compiled exe with -ExePath.')
        }
        Write-Step (T 'Installing Go (winget)')
        if (-not (Get-Command winget.exe -ErrorAction SilentlyContinue)) { throw (T 'winget was not found: install Go manually (https://go.dev/dl/).') }
        winget install --id GoLang.Go --exact --silent --accept-package-agreements --accept-source-agreements
        $go = Find-Go
        if (-not $go) { throw (T 'Go is installed but cannot be found: reopen PowerShell and rerun the script.') }
    }

    Write-Step (T 'Building with {0}' @($go))
    $out = Join-Path $PSScriptRoot "dist\$ExeName"
    New-Item -ItemType Directory -Force -Path (Split-Path $out) | Out-Null
    # A local build reports the version "dev"; the commit is added when git is available.
    $ldflags = '-H=windowsgui -s -w'
    if (Get-Command git.exe -ErrorAction SilentlyContinue) {
        $commit = & git -C $PSScriptRoot rev-parse --short=7 HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $commit) { $ldflags += " -X main.commit=$commit" }
    }
    Push-Location $PSScriptRoot
    try {
        & $go build -trimpath -ldflags $ldflags -o $out .
        if ($LASTEXITCODE -ne 0) { throw (T 'The build failed.') }
    } finally {
        Pop-Location
    }
    return $out
}

function Get-ShortcutFolders {
    $folders = @([Environment]::GetFolderPath('CommonPrograms'))
    if ($DesktopShortcut) { $folders += [Environment]::GetFolderPath('CommonDesktopDirectory') }
    return $folders
}

# ---------------------------------------------------------------- Install
function Invoke-Install {
    $src = Resolve-Exe
    Write-Step (T 'Installing into {0}' @($InstallDir))
    Stop-App

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $dst = Join-Path $InstallDir $ExeName
    Copy-Item -LiteralPath $src -Destination $dst -Force
    Unblock-File -LiteralPath $dst -ErrorAction SilentlyContinue
    foreach ($f in 'config.example.json', 'LICENSE', 'README.md', 'README.fr.md') {
        $p = Join-Path $PSScriptRoot $f
        if (Test-Path -LiteralPath $p) { Copy-Item -LiteralPath $p -Destination $InstallDir -Force }
    }

    # The program can write its own icon: it is used for the shortcut.
    $ico = Join-Path $InstallDir 'dell-screen-manager.ico'
    $proc = Start-Process -FilePath $dst -ArgumentList @('icon', ('"{0}"' -f $ico)) -Wait -PassThru -WindowStyle Hidden
    if ($proc.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $ico)) {
        Write-Warning (T 'Icon not generated: the shortcut will use the default icon.')
        $ico = $null
    }

    $lnkMain = $null
    if (-not $NoShortcut) {
        Write-Step (T 'Shortcuts')
        $shell = New-Object -ComObject WScript.Shell
        foreach ($dir in Get-ShortcutFolders) {
            $lnk = Join-Path $dir "$ShortcutName.lnk"
            $s = $shell.CreateShortcut($lnk)
            $s.TargetPath = $dst
            $s.WorkingDirectory = $InstallDir
            $s.Description = T 'Switch the mode, input and USB KVM of the Dell monitor'
            if ($ico) { $s.IconLocation = "$ico,0" }
            $s.Save()
            Write-Host "    $lnk"
            if (-not $lnkMain) { $lnkMain = $lnk }
        }
    }

    if (-not $NoStartup) {
        Write-Step (T 'Start with Windows')
        $hive = if ($AllUsers) { 'HKLM' } else { 'HKCU' }
        $key = Get-RunKey $hive
        if (-not (Test-Path $key)) { New-Item -Path $key -Force | Out-Null }
        Set-ItemProperty -Path $key -Name $StartupValueName -Value ('"{0}" --background' -f $dst)
        Write-Host "    $hive\$RunKeyPath : $StartupValueName"
    }

    Write-Host ''
    Write-Host (T 'Installation complete.') -ForegroundColor Green
    Write-Host (T '    program: {0}' @($dst))
    Write-Host (T '    configuration: %APPDATA%\DellScreenManager (created on first launch)')
    Write-Host (T '    To reuse the modes of another computer, copy its config.json there.')

    if (-not $NoLaunch) {
        if ($lnkMain) {
            # Started through Explorer: the program runs with normal rights, not elevated.
            Start-Process -FilePath explorer.exe -ArgumentList ('"{0}"' -f $lnkMain)
            Write-Host (T '    starting the program (window + tray icon)')
        } else {
            Write-Host (T '    Start {0} from {1} (without administrator rights).' @($ExeName, $InstallDir))
        }
    }
}

# ---------------------------------------------------------------- Uninstall
function Invoke-Uninstall {
    Write-Step (T 'Uninstalling')
    Stop-App

    foreach ($hive in 'HKCU', 'HKLM') {
        $key = Get-RunKey $hive
        if (Test-Path $key) {
            Remove-ItemProperty -Path $key -Name $StartupValueName -ErrorAction SilentlyContinue
        }
    }
    foreach ($dir in @([Environment]::GetFolderPath('CommonPrograms'), [Environment]::GetFolderPath('CommonDesktopDirectory'))) {
        Remove-Item -LiteralPath (Join-Path $dir "$ShortcutName.lnk") -Force -ErrorAction SilentlyContinue
    }

    # Only the files installed by this script are removed, never the whole folder blindly.
    if (Test-Path -LiteralPath $InstallDir) {
        foreach ($f in $AppFiles) {
            Remove-Item -LiteralPath (Join-Path $InstallDir $f) -Force -ErrorAction SilentlyContinue
        }
        if (-not (Get-ChildItem -LiteralPath $InstallDir -Force)) {
            Remove-Item -LiteralPath $InstallDir -Force
        } else {
            Write-Warning (T 'The folder {0} contains other files: it was not deleted.' @($InstallDir))
        }
    }

    if ($RemoveConfig) {
        $cfg = Join-Path $env:APPDATA 'DellScreenManager'
        if (Test-Path -LiteralPath $cfg) { Remove-Item -LiteralPath $cfg -Recurse -Force }
        Write-Host (T '    configuration and log deleted')
    } else {
        Write-Host (T '    configuration kept (%APPDATA%\DellScreenManager); use -RemoveConfig to delete it')
    }
    Write-Host ''
    Write-Host (T 'Uninstallation complete.') -ForegroundColor Green
}

# ---------------------------------------------------------------- Main
$exitCode = 0
try {
    if ($Uninstall) { Invoke-Uninstall } else { Invoke-Install }
} catch {
    Write-Host ''
    Write-Host (T 'ERROR: {0}' @($_.Exception.Message)) -ForegroundColor Red
    $exitCode = 1
}
if ($Relaunched -and -not $NoPause) {
    Write-Host ''
    [void](Read-Host (T 'Press Enter to close this window'))
}
exit $exitCode
