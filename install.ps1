<#
.SYNOPSIS
    Installe (ou désinstalle) Dell Screen Manager sur cet ordinateur.

.DESCRIPTION
    - copie le programme dans un dossier d'installation (par défaut C:\Program Files\DellScreenManager) ;
    - crée un raccourci avec icône dans le menu Démarrer (et, en option, sur le bureau) ;
    - ajoute le programme au démarrage de Windows pour que l'icône apparaisse dans la zone de
      notification et que les raccourcis clavier fonctionnent dès l'ouverture de session ;
    - lance le programme.

    Le script a besoin des droits administrateur (dossier Program Files, menu Démarrer commun) : s'il
    n'est pas déjà élevé, il se relance tout seul en mode élevé (une fenêtre UAC s'affiche).

    Le programme est cherché dans cet ordre : -ExePath, puis dossier du script, puis .\dist.
    Sinon, depuis un clone du dépôt, il est compilé si Go est installé (voir -Build et -InstallGo).

    La configuration (modes, raccourcis) est propre à chaque utilisateur Windows, dans
    %APPDATA%\DellScreenManager. Pour reprendre celle d'un autre ordinateur, copiez son config.json.

.PARAMETER InstallDir
    Dossier d'installation. Par défaut : C:\Program Files\DellScreenManager.
.PARAMETER ExePath
    Chemin du programme déjà compilé à installer.
.PARAMETER Build
    Force la compilation depuis les sources du dépôt (Go requis), même si un exe est présent.
.PARAMETER InstallGo
    Avec -Build ou en l'absence d'exe : installe Go avec winget s'il manque.
.PARAMETER AllUsers
    Démarrage automatique pour tous les utilisateurs (clé HKLM) au lieu de l'utilisateur actuel (HKCU).
.PARAMETER NoStartup
    Ne pas ajouter le programme au démarrage de Windows.
.PARAMETER NoShortcut
    Ne pas créer de raccourci dans le menu Démarrer.
.PARAMETER DesktopShortcut
    Crée aussi un raccourci sur le bureau.
.PARAMETER NoLaunch
    Ne pas lancer le programme à la fin.
.PARAMETER Uninstall
    Désinstalle : retire le démarrage automatique, les raccourcis et les fichiers installés.
.PARAMETER RemoveConfig
    Avec -Uninstall : supprime aussi la configuration et le journal de l'utilisateur.
.PARAMETER NoPause
    Ne pas attendre une touche avant de fermer la fenêtre élevée.

.EXAMPLE
    .\install.ps1
    Installe l'exe placé à côté du script (ou dans .\dist).
.EXAMPLE
    .\install.ps1 -Build -InstallGo
    Compile depuis le dépôt (installe Go via winget si besoin), puis installe.
.EXAMPLE
    .\install.ps1 -Uninstall
    Désinstalle en conservant la configuration.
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
    # Noms utilisés pour le démarrage automatique et les raccourcis (changés surtout pour les tests).
    [string]$StartupValueName = 'DellScreenManager',
    [string]$ShortcutName = 'Dell Screen Manager',
    # Passé automatiquement lors de la relance en mode élevé.
    [switch]$Relaunched
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$ExeName = 'dell-screen-manager.exe'
$RunKeyPath = 'Software\Microsoft\Windows\CurrentVersion\Run'
$AppFiles = @($ExeName, 'dell-screen-manager.ico', 'config.example.json', 'LICENSE', 'README.md')

function Write-Step([string]$Text) { Write-Host "==> $Text" -ForegroundColor Cyan }

function Test-Admin {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    ([Security.Principal.WindowsPrincipal]$id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# ---------------------------------------------------------------- Élévation
if (-not (Test-Admin)) {
    Write-Host 'Droits administrateur requis : le script se relance en mode élevé (fenêtre UAC)...'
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
        Write-Host "Élévation refusée ou impossible : $($_.Exception.Message)" -ForegroundColor Red
        exit 1
    }
    exit $p.ExitCode
}

# ---------------------------------------------------------------- Outils
function Get-RunKey([string]$Hive) { '{0}:\{1}' -f $Hive, $RunKeyPath }

function Stop-App {
    $procs = Get-Process -Name ([IO.Path]::GetFileNameWithoutExtension($ExeName)) -ErrorAction SilentlyContinue
    if ($procs) {
        Write-Host '    arrêt du programme en cours d''exécution'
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
        if (-not (Test-Path -LiteralPath $ExePath -PathType Leaf)) { throw "Programme introuvable : $ExePath" }
        return (Resolve-Path -LiteralPath $ExePath).Path
    }
    if (-not $Build) {
        foreach ($c in @((Join-Path $PSScriptRoot $ExeName), (Join-Path $PSScriptRoot "dist\$ExeName"))) {
            if (Test-Path -LiteralPath $c -PathType Leaf) { return $c }
        }
    }
    if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'go.mod'))) {
        throw "Aucun $ExeName à côté du script et pas de code source ici. Copiez l'exe à côté de install.ps1, ou indiquez-le avec -ExePath."
    }

    $go = Find-Go
    if (-not $go) {
        if (-not $InstallGo) {
            throw "Go est introuvable. Installez-le (winget install GoLang.Go) ou relancez avec -InstallGo, ou fournissez un exe déjà compilé avec -ExePath."
        }
        Write-Step 'Installation de Go (winget)'
        if (-not (Get-Command winget.exe -ErrorAction SilentlyContinue)) { throw 'winget est introuvable : installez Go manuellement (https://go.dev/dl/).' }
        winget install --id GoLang.Go --exact --silent --accept-package-agreements --accept-source-agreements
        $go = Find-Go
        if (-not $go) { throw 'Go est installé mais introuvable : rouvrez PowerShell et relancez le script.' }
    }

    Write-Step "Compilation avec $go"
    $out = Join-Path $PSScriptRoot "dist\$ExeName"
    New-Item -ItemType Directory -Force -Path (Split-Path $out) | Out-Null
    Push-Location $PSScriptRoot
    try {
        & $go build -trimpath -ldflags '-H=windowsgui -s -w' -o $out .
        if ($LASTEXITCODE -ne 0) { throw 'La compilation a échoué.' }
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

# ---------------------------------------------------------------- Installation
function Invoke-Install {
    $src = Resolve-Exe
    Write-Step "Installation dans $InstallDir"
    Stop-App

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $dst = Join-Path $InstallDir $ExeName
    Copy-Item -LiteralPath $src -Destination $dst -Force
    Unblock-File -LiteralPath $dst -ErrorAction SilentlyContinue
    foreach ($f in 'config.example.json', 'LICENSE', 'README.md') {
        $p = Join-Path $PSScriptRoot $f
        if (Test-Path -LiteralPath $p) { Copy-Item -LiteralPath $p -Destination $InstallDir -Force }
    }

    # Le programme sait écrire sa propre icône : on s'en sert pour le raccourci.
    $ico = Join-Path $InstallDir 'dell-screen-manager.ico'
    $proc = Start-Process -FilePath $dst -ArgumentList @('icon', ('"{0}"' -f $ico)) -Wait -PassThru -WindowStyle Hidden
    if ($proc.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $ico)) {
        Write-Warning "Icône non générée : le raccourci aura l'icône par défaut."
        $ico = $null
    }

    $lnkMain = $null
    if (-not $NoShortcut) {
        Write-Step 'Raccourcis'
        $shell = New-Object -ComObject WScript.Shell
        foreach ($dir in Get-ShortcutFolders) {
            $lnk = Join-Path $dir "$ShortcutName.lnk"
            $s = $shell.CreateShortcut($lnk)
            $s.TargetPath = $dst
            $s.WorkingDirectory = $InstallDir
            $s.Description = 'Changer le mode, l''entrée et le KVM USB de l''écran Dell'
            if ($ico) { $s.IconLocation = "$ico,0" }
            $s.Save()
            Write-Host "    $lnk"
            if (-not $lnkMain) { $lnkMain = $lnk }
        }
    }

    if (-not $NoStartup) {
        Write-Step 'Démarrage automatique'
        $hive = if ($AllUsers) { 'HKLM' } else { 'HKCU' }
        $key = Get-RunKey $hive
        if (-not (Test-Path $key)) { New-Item -Path $key -Force | Out-Null }
        Set-ItemProperty -Path $key -Name $StartupValueName -Value ('"{0}" --background' -f $dst)
        Write-Host "    $hive\$RunKeyPath : $StartupValueName"
    }

    Write-Host ''
    Write-Host 'Installation terminée.' -ForegroundColor Green
    Write-Host "    programme : $dst"
    Write-Host '    configuration : %APPDATA%\DellScreenManager (créée au premier lancement)'
    Write-Host '    Pour reprendre les modes d''un autre ordinateur, copiez son config.json à cet endroit.'

    if (-not $NoLaunch) {
        if ($lnkMain) {
            # Lancé via l'explorateur : le programme tourne avec les droits normaux, pas élevés.
            Start-Process -FilePath explorer.exe -ArgumentList ('"{0}"' -f $lnkMain)
            Write-Host '    lancement du programme (fenêtre + icône dans la zone de notification)'
        } else {
            Write-Host "    Lancez $ExeName depuis $InstallDir (sans droits administrateur)."
        }
    }
}

# ---------------------------------------------------------------- Désinstallation
function Invoke-Uninstall {
    Write-Step 'Désinstallation'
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

    # Seuls les fichiers installés par ce script sont supprimés, jamais le dossier à l'aveugle.
    if (Test-Path -LiteralPath $InstallDir) {
        foreach ($f in $AppFiles) {
            Remove-Item -LiteralPath (Join-Path $InstallDir $f) -Force -ErrorAction SilentlyContinue
        }
        if (-not (Get-ChildItem -LiteralPath $InstallDir -Force)) {
            Remove-Item -LiteralPath $InstallDir -Force
        } else {
            Write-Warning "Le dossier $InstallDir contient d'autres fichiers : il n'a pas été supprimé."
        }
    }

    if ($RemoveConfig) {
        $cfg = Join-Path $env:APPDATA 'DellScreenManager'
        if (Test-Path -LiteralPath $cfg) { Remove-Item -LiteralPath $cfg -Recurse -Force }
        Write-Host '    configuration et journal supprimés'
    } else {
        Write-Host '    configuration conservée (%APPDATA%\DellScreenManager) ; -RemoveConfig pour la supprimer'
    }
    Write-Host ''
    Write-Host 'Désinstallation terminée.' -ForegroundColor Green
}

# ---------------------------------------------------------------- Programme principal
$exitCode = 0
try {
    if ($Uninstall) { Invoke-Uninstall } else { Invoke-Install }
} catch {
    Write-Host ''
    Write-Host "ERREUR : $($_.Exception.Message)" -ForegroundColor Red
    $exitCode = 1
}
if ($Relaunched -and -not $NoPause) {
    Write-Host ''
    [void](Read-Host 'Appuyez sur Entrée pour fermer cette fenêtre')
}
exit $exitCode
