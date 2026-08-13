# Builds the release exe and produces both Windows packages into dist/:
#   - telebrain-portable-v<version>-win64.zip (exe + config.example.yaml)
#   - telebrain-setup-<version>.exe (Tauri/NSIS per-user installer)
#
# Requires the Rust `tauri-cli` (`cargo install tauri-cli`, not the npm
# package — this repo has no Node dependency and the CLI build step
# shouldn't introduce one).

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$distDir = Join-Path $repoRoot 'dist'

$cargoToml = Get-Content (Join-Path $repoRoot 'Cargo.toml') -Raw
if ($cargoToml -notmatch 'version\s*=\s*"([^"]+)"') {
    throw 'Could not find version in Cargo.toml'
}
$version = $Matches[1]
Write-Host "Packaging telebrain v$version"

New-Item -ItemType Directory -Force -Path $distDir | Out-Null

if (-not (Get-Command cargo-tauri -ErrorAction SilentlyContinue)) {
    throw "tauri-cli not found. Install it with: cargo install tauri-cli --locked"
}

Write-Host '--- cargo tauri build (release + NSIS installer) ---'
Push-Location $repoRoot
try {
    & cargo tauri build
    if ($LASTEXITCODE -ne 0) { throw 'cargo tauri build failed' }
} finally {
    Pop-Location
}

$exePath = Join-Path $repoRoot 'target\release\telebrain.exe'
if (-not (Test-Path $exePath)) { throw "Build output not found: $exePath" }

Write-Host '--- portable zip ---'
$portableStage = Join-Path $env:TEMP "telebrain-portable-$version"
if (Test-Path $portableStage) { Remove-Item $portableStage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $portableStage | Out-Null
Copy-Item $exePath $portableStage
Copy-Item (Join-Path $repoRoot 'config.example.yaml') $portableStage

$portableZip = Join-Path $distDir "telebrain-portable-v$version-win64.zip"
if (Test-Path $portableZip) { Remove-Item $portableZip -Force }
Compress-Archive -Path (Join-Path $portableStage '*') -DestinationPath $portableZip
Remove-Item $portableStage -Recurse -Force
Write-Host "Portable package: $portableZip"

Write-Host '--- installer (Tauri / NSIS) ---'
$nsisDir = Join-Path $repoRoot 'target\release\bundle\nsis'
# Built by the exact Cargo.toml version, not picked from a directory listing:
# tauri.conf.json's own (independent) version field controls what Tauri
# actually names/embeds in the bundle, so if the two version fields drift
# apart this look-up fails loudly instead of silently grabbing a stale
# leftover *-setup.exe from a previous build with a different version.
$builtInstallerPath = Join-Path $nsisDir "telebrain_${version}_x64-setup.exe"
if (-not (Test-Path $builtInstallerPath)) {
    throw "Expected NSIS installer not found at $builtInstallerPath — check that tauri.conf.json's version matches Cargo.toml's ($version)"
}

$installerDest = Join-Path $distDir "telebrain-setup-$version.exe"
Copy-Item $builtInstallerPath $installerDest -Force
Write-Host "Installer package: $installerDest"

Write-Host "Done. Packages are in $distDir"
