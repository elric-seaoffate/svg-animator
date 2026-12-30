<#
.SYNOPSIS
  Reproducible Windows AMD64 build script for SVG Animator Studio.
  Builds embedded WASM, GUI executable (svg-animator.exe), diagnostic console
  executable (svg-animator-console.exe), remote client (sva-remote.exe),
  matching Agent Skill ZIP, portable ZIP, Inno Setup 6 installer (when ISCC.exe
  is installed), BUILD-METADATA.json, and SHA256SUMS.txt.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\build-windows-installer.ps1 -Version 1.4.1
#>
param(
  [string]$Version = "1.4.1",
  [string]$OutDir = ""
)

$ErrorActionPreference = "Stop"
$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
Set-Location $RepoRoot

if ([string]::IsNullOrWhiteSpace($OutDir)) {
  $OutDir = Join-Path $RepoRoot "release\v$Version"
}

$GitCommit = (git rev-parse --short HEAD 2>$null)
if (-not $GitCommit) { $GitCommit = "unknown" }
$GitFullCommit = (git rev-parse HEAD 2>$null)
if (-not $GitFullCommit) { $GitFullCommit = "unknown" }
$Dirty = (git status --porcelain 2>$null)
if ($Dirty) { $GitCommit = "$GitCommit-dirty" }
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$GoVer = ((go version) -split "\s+")[2]

Write-Host "============================================================"
Write-Host " SVG Animator Studio -- Windows AMD64 Release Builder"
Write-Host "   Version    : $Version"
Write-Host "   Git Commit : $GitCommit"
Write-Host "   Build Date : $BuildDate"
Write-Host "   Go Version : $GoVer"
Write-Host "   Output Dir : $OutDir"
Write-Host "============================================================"

# 1. Compile Go/WASM engine
$WasmOut = "internal\web\static\wasm\engine.wasm"
$env:GOOS = "js"; $env:GOARCH = "wasm"; $env:CGO_ENABLED = "0"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o $WasmOut .\cmd\wasm
if ($LASTEXITCODE -ne 0) { throw "Failed to build engine.wasm ($LASTEXITCODE)" }
$WasmHash = (Get-FileHash -Algorithm SHA256 $WasmOut).Hash.ToLowerInvariant()
Write-Host ">> Embedded engine.wasm SHA-256: $WasmHash"

if (Test-Path $OutDir) { Remove-Item -Recurse -Force $OutDir }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$StageDir = Join-Path $OutDir "win-stage"
if (Test-Path $StageDir) { Remove-Item -Recurse -Force $StageDir }
New-Item -ItemType Directory -Force -Path (Join-Path $StageDir "bin") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $StageDir "docs\installation") | Out-Null

$BaseLdflags = "-s -w -X main.Version=$Version -X main.GitCommit=$GitCommit -X main.BuildDate=$BuildDate -X main.GoVersion=$GoVer"

# 2. Build Windows AMD64 GUI binary (-H=windowsgui), diagnostic console binary, and sva-remote.exe
$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
Write-Host ">> Building svg-animator.exe (Windows GUI)..."
go build -trimpath -ldflags="$BaseLdflags -H=windowsgui" -o (Join-Path $StageDir "svg-animator.exe") .\cmd\svg-animator
if ($LASTEXITCODE -ne 0) { throw "Failed to build svg-animator.exe ($LASTEXITCODE)" }

Write-Host ">> Building svg-animator-console.exe (Diagnostic Console)..."
go build -trimpath -ldflags="$BaseLdflags" -o (Join-Path $StageDir "svg-animator-console.exe") .\cmd\svg-animator
if ($LASTEXITCODE -ne 0) { throw "Failed to build svg-animator-console.exe ($LASTEXITCODE)" }

Write-Host ">> Building sva-remote.exe (Remote AI & MCP Client)..."
$SvaRemoteStage = Join-Path $StageDir "bin\sva-remote.exe"
$SvaRemoteOut = Join-Path $OutDir "sva-remote.exe"
go build -trimpath -ldflags="$BaseLdflags -X main.ClientVersion=$Version" -o $SvaRemoteStage .\cmd\sva-remote
if ($LASTEXITCODE -ne 0) { throw "Failed to build sva-remote.exe ($LASTEXITCODE)" }
Copy-Item $SvaRemoteStage $SvaRemoteOut -Force

Write-Host ">> Exporting matching portable Agent Skill bundle..."
$SkillZipOut = Join-Path $OutDir "svg-animator-skill-$Version.zip"
& (Join-Path $StageDir "svg-animator-console.exe") -export-skill-bundle $SkillZipOut
if ($LASTEXITCODE -ne 0) { throw "Failed to export embedded Agent Skill bundle ($LASTEXITCODE)" }
Copy-Item $SkillZipOut (Join-Path $StageDir "svg-animator-skill-$Version.zip") -Force
$SkillHash = (Get-FileHash -Algorithm SHA256 $SkillZipOut).Hash.ToLowerInvariant()

Copy-Item "packaging\windows\svg-animator.ico" $StageDir
Copy-Item "packaging\windows\README-FFMPEG.txt" (Join-Path $StageDir "bin")
Copy-Item "LICENSE", "THIRD_PARTY_NOTICES.md", "Windows_Binary_Deployment_Guide.md" $StageDir
Copy-Item "docs\installation\*.md" (Join-Path $StageDir "docs\installation")

# 3. Create Portable ZIP (explicit allowlist -- zero .db, config.json, .env, or render_workspace)
$ZipPath = Join-Path $OutDir "svg-animator_${Version}_windows_amd64.zip"
if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
Compress-Archive -Path (Join-Path $StageDir "*") -DestinationPath $ZipPath -CompressionLevel Optimal
Write-Host ">> Created portable archive: $ZipPath"

# 4. Compile Inno Setup Installer if ISCC.exe is installed
$Iscc = Get-Command "ISCC.exe" -ErrorAction SilentlyContinue
if (-not $Iscc) {
  $Candidates = @(
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles}\Inno Setup 6\ISCC.exe",
    "${env:LOCALAPPDATA}\Programs\Inno Setup 6\ISCC.exe"
  )
  foreach ($c in $Candidates) {
    if (Test-Path $c) { $Iscc = $c; break }
  }
} else {
  $Iscc = $Iscc.Source
}

if ($Iscc) {
  Write-Host ">> Compiling Inno Setup installer via $Iscc..."
  & $Iscc "/DAppVersion=$Version" "/DSourceDir=$StageDir" "/DOutputDir=$OutDir" "packaging\windows\svg-animator.iss"
  if ($LASTEXITCODE -ne 0) { throw "ISCC.exe failed with exit code $LASTEXITCODE" }
  Write-Host ">> Created Windows installer: $OutDir\SVG-Animator-Studio-$Version-setup-x64.exe"
} else {
  Write-Warning "Inno Setup 6 (ISCC.exe) not found. Install Inno Setup 6 to compile SVG-Animator-Studio-$Version-setup-x64.exe."
}

# Cleanup staging dir before metadata & checksumming
Remove-Item -Recurse -Force $StageDir

# 5. Write BUILD-METADATA.json
$ArtFiles = Get-ChildItem -Path $OutDir -File | Where-Object { $_.Name -notin @("SHA256SUMS.txt", "BUILD-METADATA.json") } | Sort-Object Name
$Artifacts = @()
foreach ($f in $ArtFiles) {
  $Artifacts += [ordered]@{
    name      = $f.Name
    sizeBytes = $f.Length
    sha256    = (Get-FileHash -Algorithm SHA256 $f.FullName).Hash.ToLowerInvariant()
  }
}
$Meta = [ordered]@{
  application               = "SVG Animator Studio"
  version                   = $Version
  gitCommit                 = $GitCommit
  gitFullCommit             = $GitFullCommit
  buildDate                 = $BuildDate
  goVersion                 = $GoVer
  wasmSha256                = $WasmHash
  skillBundleSha256         = $SkillHash
  license                   = "MIT"
  thirdPartyBundledBinaries = $false
  artifacts                 = $Artifacts
}
$MetaPath = Join-Path $OutDir "BUILD-METADATA.json"
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($MetaPath, (($Meta | ConvertTo-Json -Depth 6) + "`n"), $Utf8NoBom)

# 6. Update SHA256SUMS.txt (LF UTF-8 without BOM for cross-platform sha256sum -c compatibility)
$SumFile = Join-Path $OutDir "SHA256SUMS.txt"
$Files = Get-ChildItem -Path $OutDir -File | Where-Object { $_.Name -ne "SHA256SUMS.txt" } | Sort-Object Name
$Lines = foreach ($f in $Files) {
  $h = (Get-FileHash -Algorithm SHA256 $f.FullName).Hash.ToLowerInvariant()
  "$h  $($f.Name)"
}
[System.IO.File]::WriteAllText($SumFile, (($Lines -join "`n") + "`n"), $Utf8NoBom)
Write-Host ">> Updated checksums: $SumFile"
Get-Content $SumFile
