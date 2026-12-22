# Packages Clm0123 on Windows, the same way scripts/package.sh does.
#
#   .\scripts\package.ps1                  # every platform into dist\
#   .\scripts\package.ps1 -Current         # only this machine's
#   .\scripts\package.ps1 -Version 1.2.0
#   .\scripts\package.ps1 -Platforms linux/amd64,windows/amd64
#
# The .app and the .dmg need a Mac; the rest compile here too, MyGo needing
# no cgo.
param(
    [string]$Version = "",
    [string]$Platforms = "darwin/universal,linux/amd64,linux/arm64,windows/amd64,windows/arm64",
    [string]$Out = "dist",
    [string]$Sign = "",
    [switch]$Current,
    [switch]$SkipDmg,
    [switch]$SkipInstaller,
    [switch]$Keep
)

$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
$appDir = Get-Location

if ($Current) {
    $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
        "ARM64" { "arm64" }
        default { "amd64" }
    }
    $Platforms = "windows/$arch"
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "go is not installed"
}
if (-not (Test-Path "../ui")) {
    Write-Warning "../ui is missing, and go.mod replaces github.com/egoist/mygo with ../"
}

if (-not $Keep -and (Test-Path $Out)) {
    Remove-Item -Recurse -Force $Out
}
New-Item -ItemType Directory -Force -Path $Out | Out-Null

$args = @("build", "-platform", $Platforms, "-o", $Out, "-skip-notarize")
if ($Version) { $args += @("-version", $Version) }
if ($Sign) { $args += @("-sign", $Sign) }
if ($SkipDmg) { $args += "-skip-dmg" }
if ($SkipInstaller) { $args += "-skip-installer" }

Write-Host "==> packaging $Platforms"
& go run github.com/egoist/mygo/cmd/mygo @args $appDir
if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }

Write-Host ""
Write-Host "==> artifacts in $Out"
Get-ChildItem -Recurse -File $Out |
    Where-Object { $_.Extension -in ".dmg", ".gz", ".deb", ".rpm", ".exe", ".zip" } |
    ForEach-Object { "  {0,8:N1} MB  {1}" -f ($_.Length / 1MB), $_.FullName.Substring((Get-Location).Path.Length + 1) }

$artifacts = Get-ChildItem -Recurse -File $Out |
    Where-Object { $_.Extension -in ".dmg", ".gz", ".deb", ".rpm", ".exe", ".zip" }
if ($artifacts) {
    $lines = foreach ($f in $artifacts) {
        $hash = (Get-FileHash -Algorithm SHA256 $f.FullName).Hash.ToLower()
        "$hash  $($f.Name)"
    }
    $lines | Set-Content -Encoding ascii (Join-Path $Out "checksums.txt")
    Write-Host ""
    Write-Host "==> $Out\checksums.txt"
}
