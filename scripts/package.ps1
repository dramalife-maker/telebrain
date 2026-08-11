# Builds the release exe and produces both Windows packages into dist/:
#   - telebrain-portable-v<version>-win64.zip (exe + config.example.yaml)
#   - telebrain-setup-<version>.exe (Inno Setup per-user installer)
#
# Requires Inno Setup 6 (ISCC.exe) installed for the installer step; the
# portable zip is produced regardless.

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

Write-Host '--- cargo build --release ---'
& cargo build --release --manifest-path (Join-Path $repoRoot 'Cargo.toml')
if ($LASTEXITCODE -ne 0) { throw 'cargo build failed' }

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

Write-Host '--- installer (Inno Setup) ---'
$isccCandidates = @(
    'ISCC.exe',
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles}\Inno Setup 6\ISCC.exe",
    "${env:LOCALAPPDATA}\Programs\Inno Setup 6\ISCC.exe"
)
$iscc = $null
foreach ($candidate in $isccCandidates) {
    $resolved = Get-Command $candidate -ErrorAction SilentlyContinue
    if ($resolved) { $iscc = $resolved.Source; break }
    if (Test-Path $candidate) { $iscc = $candidate; break }
}

if (-not $iscc) {
    Write-Warning 'ISCC.exe (Inno Setup 6) not found — skipping installer build. Install it from https://jrsoftware.org/isinfo.php and re-run this script.'
    exit 0
}

& $iscc "/DAppVersion=$version" (Join-Path $repoRoot 'installer\telebrain.iss')
if ($LASTEXITCODE -ne 0) { throw 'ISCC installer build failed' }

Write-Host "Done. Packages are in $distDir"
