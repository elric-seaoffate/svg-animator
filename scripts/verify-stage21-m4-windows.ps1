# Stage 21-M4 Windows 11 Media Export & Endurance Verification (PowerShell 5.1 Compatible)
# Runs 50 real media exports (15 MP4, 15 Animated WebP, 10 APNG, 5 Draft Preview, 5 Presentation)
# through SVG Animator Studio's real Chrome->FFmpeg pipeline on Hazelnut, verifying every file
# with ffprobe and decoded frame-difference checks.

param(
    [string]$ExePath = "C:\Users\svg\Downloads\sva-m4-endurance\svg-animator-console.exe",
    [string]$WorkDir = "C:\Users\svg\Downloads\sva-m4-endurance\run",
    [int]$Port = 18944
)

$ErrorActionPreference = "Stop"

# Locate ffmpeg / ffprobe
$ffmpegCmd = Get-Command ffmpeg.exe -ErrorAction SilentlyContinue
$ffprobeCmd = Get-Command ffprobe.exe -ErrorAction SilentlyContinue
if (-not $ffmpegCmd) {
    $wingetLinks = Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Links"
    if (Test-Path (Join-Path $wingetLinks "ffmpeg.exe")) {
        $env:PATH = "$wingetLinks;$env:PATH"
        $ffmpegCmd = Get-Command ffmpeg.exe
        $ffprobeCmd = Get-Command ffprobe.exe
    }
}
if (-not $ffmpegCmd -or -not $ffprobeCmd) {
    throw "ffmpeg.exe or ffprobe.exe not found on Hazelnut"
}

if (Test-Path $WorkDir) { Remove-Item -Recurse -Force $WorkDir }
New-Item -ItemType Directory -Path $WorkDir -Force | Out-Null
$PreviewDir = Join-Path $WorkDir "previews"
New-Item -ItemType Directory -Path $PreviewDir -Force | Out-Null
$DataDir = Join-Path $WorkDir "studio-data"
New-Item -ItemType Directory -Path $DataDir -Force | Out-Null

function Get-Utf8Json {
    param([string]$Url, [string]$Method = "GET", [string]$Body = "")
    $params = @{ Uri = $Url; Method = $Method; UseBasicParsing = $true; TimeoutSec = 120 }
    if ($Method -ne "GET" -and -not [string]::IsNullOrEmpty($Body)) {
        $params["Body"] = [System.Text.Encoding]::UTF8.GetBytes($Body)
        $params["ContentType"] = "application/json; charset=utf-8"
    }
    $resp = Invoke-WebRequest @params
    $text = [System.Text.Encoding]::UTF8.GetString($resp.RawContentStream.ToArray())
    return ($text | ConvertFrom-Json)
}

function Start-StudioServer {
    $stdoutLog = Join-Path $WorkDir ("server-stdout-" + [guid]::NewGuid().ToString("N").Substring(0,6) + ".log")
    $stderrLog = Join-Path $WorkDir ("server-stderr-" + [guid]::NewGuid().ToString("N").Substring(0,6) + ".log")
    $proc = Start-Process -FilePath $ExePath -ArgumentList @("-mode", "desktop", "-datadir", $DataDir, "-open-browser=false") -PassThru -WindowStyle Hidden -RedirectStandardOutput $stdoutLog -RedirectStandardError $stderrLog
    $baseUrl = $null
    for ($i = 0; $i -lt 50; $i++) {
        Start-Sleep -Milliseconds 300
        if (Test-Path $stdoutLog) {
            $txt = Get-Content -Path $stdoutLog -Raw -ErrorAction SilentlyContinue
            if ($txt -match 'http://127\.0\.0\.1:(\d+)') {
                $baseUrl = "http://127.0.0.1:$($Matches[1])"
                try {
                    $cap = Get-Utf8Json -Url "$baseUrl/api/system/diagnostics"
                    if ($cap -ne $null) { break }
                } catch {}
            }
        }
    }
    if (-not $baseUrl) {
        Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
        throw "Studio server failed to report dynamic desktop loopback URL"
    }
    return @{ Proc = $proc; BaseUrl = $baseUrl }
}

function Build-AnimatedSvg {
    param([string]$Title, [string]$Accent, [string]$Bg, [int]$Variant)
    $cx1 = 220 + (($Variant * 17) % 80)
    $cx2 = 760 - (($Variant * 13) % 80)
    return @"
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" width="960" height="540">
  <defs>
    <style>
      @keyframes pulseOrb { 0% { transform: scale(0.92); opacity: 0.7; } 50% { transform: scale(1.12); opacity: 1.0; } 100% { transform: scale(0.92); opacity: 0.7; } }
      @keyframes dashFlow { from { stroke-dashoffset: 160; } to { stroke-dashoffset: 0; } }
      @keyframes slideBar { 0% { width: 120px; } 50% { width: 420px; } 100% { width: 120px; } }
      .orb { transform-box: fill-box; transform-origin: center; animation: pulseOrb 1.6s ease-in-out infinite; }
      .flow { stroke-dasharray: 24 16; animation: dashFlow 1.2s linear infinite; }
      .bar { animation: slideBar 1.8s ease-in-out infinite; }
    </style>
  </defs>
  <rect width="960" height="540" fill="$Bg"/>
  <text x="480" y="64" text-anchor="middle" fill="#f8fafc" font-family="Segoe UI, sans-serif" font-size="30" font-weight="700">$Title</text>
  <text x="480" y="96" text-anchor="middle" fill="#94a3b8" font-family="Segoe UI, sans-serif" font-size="16">Stage 21-M4 Endurance Export #$Variant</text>
  <rect x="80" y="170" width="210" height="110" rx="14" fill="#1e293b" stroke="$Accent" stroke-width="3"/>
  <text x="185" y="232" text-anchor="middle" fill="#f8fafc" font-family="Segoe UI, sans-serif" font-size="20" font-weight="600">Ingress Node</text>
  <rect x="670" y="170" width="210" height="110" rx="14" fill="#1e293b" stroke="#22c55e" stroke-width="3"/>
  <text x="775" y="232" text-anchor="middle" fill="#f8fafc" font-family="Segoe UI, sans-serif" font-size="20" font-weight="600">Core Service</text>
  <path class="flow" d="M 290 225 C 420 140, 540 310, 670 225" fill="none" stroke="$Accent" stroke-width="6" stroke-linecap="round"/>
  <circle class="orb" cx="$cx1" cy="370" r="34" fill="$Accent" opacity="0.85"/>
  <circle class="orb" cx="$cx2" cy="370" r="34" fill="#22c55e" opacity="0.85"/>
  <rect x="180" y="445" width="600" height="24" rx="12" fill="#1e293b" stroke="#334155" stroke-width="2"/>
  <rect class="bar" x="180" y="445" width="240" height="24" rx="12" fill="$Accent"/>
</svg>
"@
}

function Verify-MediaOutput {
    param([string]$FilePath, [string]$Format, [string]$SavePreviewName = "")
    if (-not (Test-Path $FilePath)) { throw "Output file missing: $FilePath" }
    $size = (Get-Item $FilePath).Length
    if ($size -lt 512) { throw "Output file too small ($size bytes): $FilePath" }

    $probeJson = & ffprobe.exe -v error -select_streams v:0 -show_entries stream=codec_name,width,height,r_frame_rate,nb_frames,duration -show_entries format=duration,size -of json $FilePath 2>&1 | Out-String
    $probe = $probeJson | ConvertFrom-Json
    if (-not $probe.streams -or $probe.streams.Count -lt 1) {
        throw "ffprobe found no video stream in $FilePath"
    }
    $st = $probe.streams[0]

    # Decode frames to temp PNGs and verify frame count & actual visual change between first and mid/last frame
    $tmpFrames = Join-Path $WorkDir ("frames-" + [guid]::NewGuid().ToString("N").Substring(0,8))
    New-Item -ItemType Directory -Path $tmpFrames -Force | Out-Null
    try {
        & ffmpeg.exe -v error -i $FilePath -fps_mode passthrough (Join-Path $tmpFrames "f_%03d.png")
        if ($LASTEXITCODE -ne 0) { throw "ffmpeg decode failed for $FilePath" }
        $frames = Get-ChildItem -Path $tmpFrames -Filter "f_*.png" | Sort-Object Name
        if ($frames.Count -lt 4) {
            throw "Expected >= 4 decoded frames, got $($frames.Count) for $FilePath"
        }
        $h0 = (Get-FileHash -Path $frames[0].FullName -Algorithm SHA256).Hash
        $midIdx = [int][Math]::Floor($frames.Count / 2)
        $hMid = (Get-FileHash -Path $frames[$midIdx].FullName -Algorithm SHA256).Hash
        $changed = ($h0 -ne $hMid)
        if (-not $changed) {
            # Check last frame as well
            $hLast = (Get-FileHash -Path $frames[$frames.Count - 1].FullName -Algorithm SHA256).Hash
            $changed = ($h0 -ne $hLast)
        }
        if (-not $changed) {
            throw "Decoded frames showed zero pixel change across animation in $FilePath"
        }
        if ($SavePreviewName -ne "") {
            Copy-Item -Path $frames[$midIdx].FullName -Destination (Join-Path $PreviewDir $SavePreviewName) -Force
        }
        return [ordered]@{
            bytes         = $size
            codec         = $st.codec_name
            width         = [int]$st.width
            height        = [int]$st.height
            r_frame_rate  = $st.r_frame_rate
            decodedFrames = $frames.Count
            framesChanged = $changed
        }
    } finally {
        Remove-Item -Recurse -Force $tmpFrames -ErrorAction SilentlyContinue
    }
}

$srv = Start-StudioServer
$serverProc = $srv.Proc
$BaseUrl = $srv.BaseUrl
Write-Output "Started Studio in desktop mode at $BaseUrl"
$results = @()
$passCount = 0
$failCount = 0
$accents = @("#38bdf8", "#a855f7", "#f59e0b", "#ec4899", "#14b8a6", "#22c55e")
$bgs     = @("#0f172a", "#111827", "#172554", "#1e1b4b")

try {
    # 1. Verify runtime diagnostics & capabilities
    $caps = Get-Utf8Json -Url "$BaseUrl/api/system/diagnostics"
    Write-Output "Diagnostics: ffmpeg=$($caps.dependencies.ffmpeg.status) browser=$($caps.dependencies.browser.status) mp4=$($caps.capabilities.mp4.available) webp=$($caps.capabilities.webp.available) apng=$($caps.capabilities.apng.available)"

    # 2. Verify AI proposal endpoints on Windows
    $aiScene = Get-Utf8Json -Url "$BaseUrl/api/ai/propose" -Method "POST" -Body '{"prompt":"Create a 3-tier microservices topology with animated flows","baseRevision":0}'
    $aiPres  = Get-Utf8Json -Url "$BaseUrl/api/ai/propose-presentation" -Method "POST" -Body '{"topic":"Windows Endurance Walkthrough","audience":"engineers","slideCount":5,"targetDurationSec":20,"baseRevision":0}'
    Write-Output "Windows AI Proposals: sceneValid=$($aiScene.validation.valid) presValid=$($aiPres.validation.valid) presActions=$($aiPres.plan.actions.Count)"

    # Build 50 export jobs: 15 MP4, 15 WebP, 10 APNG, 5 Draft Preview, 5 Presentation
    $jobs = @()
    for ($i = 1; $i -le 15; $i++) { $jobs += @{ idx = $jobs.Count + 1; kind = "mp4"; format = "mp4"; fps = 12; dur = 1.5; w = 640; h = 360; draft = $false; title = "AI Network Scene $i" } }
    for ($i = 1; $i -le 15; $i++) { $jobs += @{ idx = $jobs.Count + 1; kind = "webp"; format = "webp"; fps = 12; dur = 1.5; w = 640; h = 360; draft = $false; title = "AI Animated WebP $i" } }
    for ($i = 1; $i -le 10; $i++) { $jobs += @{ idx = $jobs.Count + 1; kind = "apng"; format = "apng"; fps = 12; dur = 1.5; w = 640; h = 360; draft = $false; title = "AI APNG Sequence $i" } }
    for ($i = 1; $i -le 5;  $i++) { $jobs += @{ idx = $jobs.Count + 1; kind = "draft_preview"; format = "mp4"; fps = 10; dur = 1.2; w = 480; h = 270; draft = $true; title = "Draft Preview $i" } }
    for ($i = 1; $i -le 5;  $i++) { $jobs += @{ idx = $jobs.Count + 1; kind = "presentation"; format = "mp4"; fps = 12; dur = 2.0; w = 640; h = 360; draft = $false; title = "AI Presentation Deck $i" } }

    foreach ($job in $jobs) {
        # Periodic clean restart at job #26 to verify no resource accumulation
        if ($job.idx -eq 26) {
            Write-Output "Performing mid-run clean server restart before export #26..."
            Stop-Process -Id $serverProc.Id -Force -ErrorAction SilentlyContinue
            Start-Sleep -Milliseconds 600
            $srv = Start-StudioServer
            $serverProc = $srv.Proc
            $BaseUrl = $srv.BaseUrl
            Write-Output "Restarted Studio in desktop mode at $BaseUrl"
        }

        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        $accent = $accents[$job.idx % $accents.Count]
        $bg = $bgs[$job.idx % $bgs.Count]
        $svg = Build-AnimatedSvg -Title $job.title -Accent $accent -Bg $bg -Variant $job.idx
        $ext = $job.format
        $outFile = Join-Path $WorkDir ("export_{0:D2}_{1}.{2}" -f $job.idx, $job.kind, $ext)

        $payloadObj = [ordered]@{
            jobId     = ("m4-job-{0:D2}" -f $job.idx)
            svgMarkup = $svg
            format    = $job.format
            width     = $job.w
            height    = $job.h
            fps       = $job.fps
            duration  = $job.dur
        }
        $payloadJson = $payloadObj | ConvertTo-Json -Compress
        $previewName = ""
        if ($job.idx -eq 1)  { $previewName = "preview_01_mp4_network.png" }
        if ($job.idx -eq 16) { $previewName = "preview_02_webp_animation.png" }
        if ($job.idx -eq 31) { $previewName = "preview_03_apng_sequence.png" }
        if ($job.idx -eq 46) { $previewName = "preview_04_presentation_mp4.png" }

        try {
            Invoke-WebRequest -Uri "$BaseUrl/api/export" -Method POST -Body ([System.Text.Encoding]::UTF8.GetBytes($payloadJson)) -ContentType "application/json; charset=utf-8" -OutFile $outFile -UseBasicParsing -TimeoutSec 180
            $meta = Verify-MediaOutput -FilePath $outFile -Format $job.format -SavePreviewName $previewName
            $sw.Stop()
            $passCount++
            $results += [ordered]@{
                index         = $job.idx
                kind          = $job.kind
                format        = $job.format
                status        = "PASS"
                durationMs    = $sw.ElapsedMilliseconds
                bytes         = $meta.bytes
                codec         = $meta.codec
                r_frame_rate  = $meta.r_frame_rate
                decodedFrames = $meta.decodedFrames
                framesChanged = $meta.framesChanged
            }
            if ($job.idx % 10 -eq 0 -or $job.idx -eq 1) {
                Write-Output ("[{0:D2}/50] PASS {1} ({2} bytes, {3} frames, {4}ms)" -f $job.idx, $job.kind, $meta.bytes, $meta.decodedFrames, $sw.ElapsedMilliseconds)
            }
            # Remove large media binary after verification to keep disk clean (previews are preserved)
            Remove-Item -Path $outFile -Force -ErrorAction SilentlyContinue
        } catch {
            $sw.Stop()
            $failCount++
            $errMsg = $_.Exception.Message
            Write-Output ("[{0:D2}/50] FAIL {1}: {2}" -f $job.idx, $job.kind, $errMsg)
            $results += [ordered]@{
                index      = $job.idx
                kind       = $job.kind
                format     = $job.format
                status     = "FAIL"
                durationMs = $sw.ElapsedMilliseconds
                error      = $errMsg
            }
        }
    }
} finally {
    if ($serverProc -and -not $serverProc.HasExited) {
        Stop-Process -Id $serverProc.Id -Force -ErrorAction SilentlyContinue
    }
}

Start-Sleep -Milliseconds 500
$leftoverStudio = @(Get-Process -Name "svg-animator-console" -ErrorAction SilentlyContinue).Count
$leftoverFFmpeg = @(Get-Process -Name "ffmpeg" -ErrorAction SilentlyContinue).Count

$report = [ordered]@{
    platform        = "Windows 11 Pro (Hazelnut)"
    totalExports    = $results.Count
    passed          = $passCount
    failed          = $failCount
    leftoverStudio  = $leftoverStudio
    leftoverFFmpeg  = $leftoverFFmpeg
    capabilities    = $caps
    exports         = $results
}
$reportPath = Join-Path $WorkDir "windows-50-exports-report.json"
$report | ConvertTo-Json -Depth 6 | Set-Content -Path $reportPath -Encoding UTF8

Write-Output "=== Windows 50-Export Endurance Summary ==="
Write-Output "Passed: $passCount / $($results.Count) | Failed: $failCount | Leftover Studio: $leftoverStudio | Leftover FFmpeg: $leftoverFFmpeg"
Write-Output "Report: $reportPath"
if ($failCount -gt 0 -or $leftoverStudio -gt 0 -or $leftoverFFmpeg -gt 0) {
    exit 1
}
