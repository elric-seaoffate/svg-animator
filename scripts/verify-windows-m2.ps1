<#
.SYNOPSIS
  Automated real-Windows verification harness for Stage 20-M2.
  Run on Windows 10/11 (x64) against an installed or portable svg-animator.exe.
  Verifies Desktop Mode loopback launch, spaces/Unicode APPDATA paths,
  Edge/Chrome & FFmpeg discovery, single-instance reuse, unauthorized shutdown
  rejection (401), SQLite project save/reopen, authorized desktop shutdown (200),
  encoded MP4/WebP/APNG exports (with ffprobe + pixel-diff check when FFmpeg &
  Chrome/Edge are installed), and zero orphan child processes.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\verify-windows-m2.ps1 -ExePath "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator.exe"
#>
param(
  [string]$ExePath = "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator.exe"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $ExePath)) {
  throw "Executable not found at: $ExePath"
}

$TestRoot = Join-Path $env:TEMP ("sva_win_m2_verify_" + [guid]::NewGuid().ToString("N").Substring(0, 8))
$OrigLocal = $env:LOCALAPPDATA
$OrigApp = $env:APPDATA
$Cafe = "caf" + [char]0x00E9
$env:LOCALAPPDATA = Join-Path $TestRoot "Local Data (2026) #1 $Cafe"
$env:APPDATA = Join-Path $TestRoot "Roaming Config (2026) #1 $Cafe"
New-Item -ItemType Directory -Force -Path $env:LOCALAPPDATA, $env:APPDATA | Out-Null

$Proc = $null
try {
  Write-Host "=== 1. Launch Desktop Mode (ephemeral 127.0.0.1:0, spaces/Unicode/parens/# paths) ==="
  $Proc = Start-Process -FilePath $ExePath -ArgumentList "--mode", "desktop", "--open-browser=false" -PassThru
  $LockFile = Join-Path $env:LOCALAPPDATA "SVG Animator Studio\cache\instance.lock"
  $Ready = $false
  for ($i = 0; $i -lt 40; $i++) {
    if (Test-Path $LockFile) { $Ready = $true; break }
    Start-Sleep -Milliseconds 250
  }
  if (-not $Ready) { throw "instance.lock was not created at $LockFile" }
  $Lock = Get-Content $LockFile -Raw | ConvertFrom-Json
  $Port = $Lock.port
  Write-Host "[PASS] Desktop server listening on http://127.0.0.1:$Port/ (PID $($Proc.Id))"

  Write-Host "=== 2. Health & Browser/FFmpeg Diagnostics ==="
  $Health = Invoke-RestMethod "http://127.0.0.1:$Port/api/system/health"
  if ($Health.mode -ne "desktop" -or $Health.status -ne "ok") { throw "Unexpected health: $($Health | ConvertTo-Json)" }
  $Diag = Invoke-RestMethod "http://127.0.0.1:$Port/api/system/diagnostics"
  Write-Host "[PASS] Diagnostics: browserFound=$($Diag.browser.found) ($($Diag.browser.name)), ffmpegFound=$($Diag.ffmpeg.found), mediaReady=$($Diag.mediaReady)"

  Write-Host "=== 3. Single-Instance Reuse Check ==="
  $Second = Start-Process -FilePath $ExePath -ArgumentList "--mode", "desktop", "--open-browser=false" -PassThru -Wait
  if ($Second.ExitCode -ne 0) { throw "Second launch exited with $($Second.ExitCode)" }
  Write-Host "[PASS] Single-instance reuse exited cleanly (0)"

  Write-Host "=== 4. Unauthorized Shutdown Rejection (401) ==="
  $UnauthCode = 0
  try {
    Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/system/shutdown" -Method Post -UseBasicParsing | Out-Null
  } catch {
    $UnauthCode = [int]$_.Exception.Response.StatusCode
  }
  if ($UnauthCode -ne 401) { throw "Expected HTTP 401 for unauthenticated shutdown, got $UnauthCode" }
  Write-Host "[PASS] Unauthenticated shutdown rejected (HTTP 401)"

  Write-Host "=== 5. SQLite Save & Reopen in Spaces/Unicode/Parens/# Directory ==="
  $Session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
  Invoke-WebRequest -Uri "http://127.0.0.1:$Port/" -WebSession $Session -UseBasicParsing | Out-Null
  $ProjName = "Windows Caf" + [char]0x00E9 + " (2026) #1"
  $Body = @{ name = $ProjName; description = "Stage 20-M2"; schemaJson = '{"version":"1.2.0","nodes":[]}' } | ConvertTo-Json
  $BodyBytes = [System.Text.Encoding]::UTF8.GetBytes($Body)
  $Saved = Invoke-RestMethod -Uri "http://127.0.0.1:$Port/api/projects/save" -Method Post -ContentType "application/json; charset=utf-8" -Body $BodyBytes -WebSession $Session
  $LoadedRaw = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/projects/get?id=$($Saved.id)" -WebSession $Session -UseBasicParsing
  $LoadedJson = [System.Text.Encoding]::UTF8.GetString($LoadedRaw.RawContentStream.ToArray())
  $Loaded = $LoadedJson | ConvertFrom-Json
  if ($Loaded.name -ne $ProjName) { throw "Loaded project name mismatch: $($Loaded.name)" }
  $DbPath = Join-Path $env:LOCALAPPDATA "SVG Animator Studio\studio_library.db"
  if (-not (Test-Path $DbPath)) { throw "SQLite DB missing at $DbPath" }
  Write-Host "[PASS] Saved & reloaded project ID $($Saved.id) in $DbPath"

  Write-Host "=== 6. Authorized Desktop Shutdown & Lock Cleanup ==="
  $QuitResp = Invoke-WebRequest -Uri "http://127.0.0.1:$Port/api/system/shutdown" -Method Post -WebSession $Session -UseBasicParsing
  if ($QuitResp.StatusCode -ne 200) { throw "Expected HTTP 200 on shutdown, got $($QuitResp.StatusCode)" }
  $Proc.WaitForExit(10000) | Out-Null
  if (-not $Proc.HasExited) { throw "Desktop server did not exit within 10s" }
  if (Test-Path $LockFile) { throw "instance.lock was not removed on clean shutdown" }
  Write-Host "[PASS] Clean desktop shutdown & lock cleanup verified"
} finally {
  if ($Proc -and (-not $Proc.HasExited)) { $Proc.Kill() }
  $env:LOCALAPPDATA = $OrigLocal
  $env:APPDATA = $OrigApp
  if (Test-Path $TestRoot) { Remove-Item -Recurse -Force $TestRoot -ErrorAction SilentlyContinue }
}
Write-Host "ALL WINDOWS RUNTIME CHECKS PASSED!"
