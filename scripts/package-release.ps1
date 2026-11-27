<#
.SYNOPSIS
    Packages a release: a zip with the program and its installer, and a SHA256SUMS.txt file.

.DESCRIPTION
    Used by the release workflow (.github/workflows/release.yml) and runnable locally to check what a
    release would contain. It does not build the program: build it first, then pass its path.

    Output, in -OutDir (default dist\release):
      dell-screen-manager-v<Version>-windows-amd64.zip   a folder holding the exe, install.ps1,
                                                         README.md, README.fr.md, LICENSE and
                                                         config.example.json
      SHA256SUMS.txt                                     "<sha256>  <file name>" for the zip

.PARAMETER Version
    Version number without the leading "v", e.g. 1.0.0 or 1.1.0-rc.1.
.PARAMETER ExePath
    The built program. Default: dist\dell-screen-manager.exe.
.PARAMETER OutDir
    Where to write the zip and the checksums. Default: dist\release.

.EXAMPLE
    .\scripts\package-release.ps1 -Version 1.0.0
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$')]
    [string]$Version,
    [string]$ExePath = 'dist\dell-screen-manager.exe',
    [string]$OutDir = 'dist\release'
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not (Test-Path -LiteralPath $ExePath -PathType Leaf)) { throw "Program not found: $ExePath (build it first)." }

    $name = "dell-screen-manager-v$Version-windows-amd64"
    $stage = Join-Path $OutDir $name
    $zip = Join-Path $OutDir "$name.zip"

    if (Test-Path -LiteralPath $OutDir) { Remove-Item -LiteralPath $OutDir -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $stage | Out-Null

    Copy-Item -LiteralPath $ExePath -Destination (Join-Path $stage 'dell-screen-manager.exe')
    foreach ($f in 'install.ps1', 'README.md', 'README.fr.md', 'LICENSE', 'config.example.json') {
        if (-not (Test-Path -LiteralPath $f -PathType Leaf)) { throw "Missing file for the release: $f" }
        Copy-Item -LiteralPath $f -Destination $stage
    }

    # The zip is built entry by entry so that paths always use "/" (the zip format's separator), even in
    # Windows PowerShell 5.1 where Compress-Archive and ZipFile.CreateFromDirectory may write "\".
    Add-Type -AssemblyName System.IO.Compression, System.IO.Compression.FileSystem
    $stageFull = (Resolve-Path $stage).Path
    $zipFull = Join-Path (Resolve-Path $OutDir).Path "$name.zip"
    $fs = [IO.File]::Create($zipFull)
    try {
        $arc = New-Object IO.Compression.ZipArchive($fs, [IO.Compression.ZipArchiveMode]::Create)
        try {
            foreach ($file in Get-ChildItem -LiteralPath $stageFull -File -Recurse) {
                $rel = $file.FullName.Substring($stageFull.Length).TrimStart('\', '/').Replace('\', '/')
                $entry = $arc.CreateEntry("$name/$rel", [IO.Compression.CompressionLevel]::Optimal)
                $out = $entry.Open()
                try {
                    $in = [IO.File]::OpenRead($file.FullName)
                    try { $in.CopyTo($out) } finally { $in.Dispose() }
                } finally { $out.Dispose() }
            }
        } finally { $arc.Dispose() }
    } finally { $fs.Dispose() }
    Remove-Item -LiteralPath $stage -Recurse -Force

    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
    $sums = Join-Path $OutDir 'SHA256SUMS.txt'
    [IO.File]::WriteAllText((Join-Path (Resolve-Path $OutDir).Path 'SHA256SUMS.txt'), "$hash  $name.zip`n", (New-Object Text.UTF8Encoding($false)))

    Write-Host "Packaged: $zip"
    Write-Host "SHA256:   $hash"
    Write-Host "Checksums: $sums"
} finally {
    Pop-Location
}
