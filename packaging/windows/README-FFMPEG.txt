Optional Side-by-Side FFmpeg Directory
======================================

SVG Animator Studio works out of the box for SVG drawing, Low-Load animations,
Still Canvas exports (PNG/JPEG/WebP), Standalone HTML, Interactive Presentation
HTML, Widget packages, and .sva project files without FFmpeg.

To enable rasterized video & animated image exports (MP4, Animated WebP, APNG,
Draft Preview, and audio inspection), either:

1. Install FFmpeg via WinGet in PowerShell (independent third-party software,
   package Gyan.FFmpeg, GPL-3.0; https://ffmpeg.org/legal.html):
     winget install --exact --id Gyan.FFmpeg

2. OR place ffmpeg.exe directly inside this bin\ folder:
     <install-dir>\bin\ffmpeg.exe

3. OR set SVG_ANIMATOR_FFMPEG or "ffmpeg_path" in:
     %APPDATA%\SVG Animator Studio\config.json
