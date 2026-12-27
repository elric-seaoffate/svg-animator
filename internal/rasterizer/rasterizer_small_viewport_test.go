package rasterizer

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
)

const smallViewportAnimatedHTML = `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"></head>
<body data-bg-color="#0b1220" style="margin:0;padding:0;overflow:hidden;background:#0b1220;">
<div class="viewport" style="width:100vw;height:100vh;">
<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">
  <style>
    @keyframes sweep { 0%% { stroke-dashoffset: 120; } 100%% { stroke-dashoffset: 0; } }
    .trace { stroke-dasharray: 24 96; animation: sweep 1s linear infinite; }
  </style>
  <rect x="0" y="0" width="%d" height="%d" fill="#0b1220"/>
  <rect class="trace" x="2" y="2" width="%d" height="%d" rx="4" fill="#172554" stroke="#38bdf8" stroke-width="2"/>
  <text x="%d" y="%d" fill="#f8fafc" font-family="sans-serif" font-size="11" text-anchor="middle" dominant-baseline="middle">%dx%d</text>
</svg>
</div>
</body>
</html>`

func writeSmallViewportHTML(t *testing.T, dir string, w, h int) string {
	t.Helper()
	p := filepath.Join(dir, fmt.Sprintf("scene_%dx%d.html", w, h))
	content := fmt.Sprintf(smallViewportAnimatedHTML, w, h, w, h, w, h, max(4, w-4), max(4, h-4), w/2, h/2, w, h)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write html: %v", err)
	}
	return p
}

// TestNormalizeParams_PreservesExactRequestedDimensions verifies that odd pixel
// dimensions (such as 120x25 compact menu buttons) are preserved by normalizeParams
// rather than silently incremented for PNG/APNG/WebP exports.
func TestNormalizeParams_PreservesExactRequestedDimensions(t *testing.T) {
	w, h, fps, dur, total := normalizeParams(1.0, 12, "loop", 120, 25)
	if w != 120 || h != 25 {
		t.Fatalf("expected exact dimensions 120x25, got %dx%d", w, h)
	}
	if fps != 12 || dur != 1.0 || total != 12 {
		t.Fatalf("unexpected timing normalization: fps=%d dur=%v total=%d", fps, dur, total)
	}
}

// TestSmallViewportMultiFrameExport_LiveChrome exercises real Headless Chromium + FFmpeg
// across compact and odd viewports (120x25, 240x64, 480x128, 640x360) for multi-frame
// WebP, APNG, MP4, and single-frame PNG, plus mid-stream cancellation cleanup.
// Skips automatically when Chrome or FFmpeg is absent on the current host unless STAGE35_REQUIRE_LIVE_CHROME=1.
func TestSmallViewportMultiFrameExport_LiveChrome(t *testing.T) {
	requireLive := os.Getenv("STAGE35_REQUIRE_LIVE_CHROME") == "1"
	bPath, _ := appruntime.ResolveBrowserPath()
	fPath, _, fOK := appruntime.ResolveFFmpegPath()
	if bPath == "" || !fOK || fPath == "" {
		if requireLive {
			t.Fatalf("live Chrome/FFmpeg required (browser=%q, ffmpeg=%q ok=%v)", bPath, fPath, fOK)
		}
		t.Skipf("skipping live Chrome/FFmpeg rasterizer test (browser=%q, ffmpeg=%q)", bPath, fPath)
	}

	cases := []struct {
		w, h   int
		fps    int
		durSec float64
	}{
		{w: 120, h: 25, fps: 10, durSec: 1.0},  // 10 frames, odd height compact button
		{w: 240, h: 64, fps: 12, durSec: 1.0},  // 12 frames, Stage 31C Chrome 155 stall case
		{w: 480, h: 128, fps: 10, durSec: 1.0}, // 10 frames, banner size
		{w: 640, h: 360, fps: 10, durSec: 0.8}, // 8 frames, standard 16:9 control case
	}

	tmpDir := t.TempDir()
	for _, tc := range cases {
		tc := tc
		t.Run(fmt.Sprintf("%dx%d_%dfps", tc.w, tc.h, tc.fps), func(t *testing.T) {
			htmlPath := writeSmallViewportHTML(t, tmpDir, tc.w, tc.h)
			webpOut := filepath.Join(tmpDir, fmt.Sprintf("out_%dx%d.webp", tc.w, tc.h))
			apngOut := filepath.Join(tmpDir, fmt.Sprintf("out_%dx%d.png", tc.w, tc.h))
			mp4Out := filepath.Join(tmpDir, fmt.Sprintf("out_%dx%d.mp4", tc.w, tc.h))

			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()

			var mu sync.Mutex
			lastFrame := 0
			lastPhase := ""
			onProg := func(cur, tot int, phase string) {
				mu.Lock()
				lastFrame = cur
				lastPhase = phase
				mu.Unlock()
			}

			start := time.Now()
			err := ExportBundleContext(ctx, htmlPath, webpOut, apngOut, mp4Out, "", "loop", tc.durSec, tc.fps, "loop", onProg, tc.w, tc.h)
			elapsed := time.Since(start)
			if err != nil {
				mu.Lock()
				lf, lp := lastFrame, lastPhase
				mu.Unlock()
				t.Fatalf("ExportBundleContext(%dx%d) failed after %s at frame %d (%s): %v", tc.w, tc.h, elapsed, lf, lp, err)
			}

			for _, out := range []string{webpOut, apngOut, mp4Out} {
				st, err := os.Stat(out)
				if err != nil || st.Size() < 128 {
					t.Fatalf("expected non-empty output %s, stat=%v err=%v", out, st, err)
				}
			}

			// Verify APNG header reports exact requested dimensions (including odd 120x25).
			f, err := os.Open(apngOut)
			if err != nil {
				t.Fatalf("open apng: %v", err)
			}
			cfg, err := png.DecodeConfig(f)
			_ = f.Close()
			if err != nil {
				t.Fatalf("decode apng header: %v", err)
			}
			if cfg.Width != tc.w || cfg.Height != tc.h {
				t.Fatalf("APNG dimension mismatch: got %dx%d, want exact %dx%d", cfg.Width, cfg.Height, tc.w, tc.h)
			}

			// Verify WebP VP8X/VP8L & MP4 canvas dimensions if ffprobe is alongside ffmpeg.
			ffprobeBin := strings.TrimSuffix(fPath, filepath.Ext(fPath))
			if strings.HasSuffix(strings.ToLower(ffprobeBin), "ffmpeg") {
				ffprobeBin = ffprobeBin[:len(ffprobeBin)-len("ffmpeg")] + "ffprobe" + filepath.Ext(fPath)
			}
			if _, err := os.Stat(ffprobeBin); err == nil {
				out, err := exec.Command(ffprobeBin, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", mp4Out).CombinedOutput()
				if err == nil {
					wantMP4W := tc.w + (tc.w % 2)
					wantMP4H := tc.h + (tc.h % 2)
					got := strings.TrimSpace(string(out))
					want := fmt.Sprintf("%d,%d", wantMP4W, wantMP4H)
					if got != want {
						t.Fatalf("MP4 yuv420p dimensions mismatch: got %q, want %q", got, want)
					}
				}
				wOut, wErr := exec.Command(ffprobeBin, "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", webpOut).CombinedOutput()
				if wErr == nil && strings.TrimSpace(string(wOut)) != "" {
					gotW := strings.TrimSpace(string(wOut))
					wantW := fmt.Sprintf("%d,%d", tc.w, tc.h)
					if gotW != wantW {
						t.Fatalf("WebP dimensions mismatch: got %q, want %q", gotW, wantW)
					}
				}
			}

			// Also verify single-frame PNG export preserves exact odd/even dimensions.
			singlePNG := filepath.Join(tmpDir, fmt.Sprintf("still_%dx%d.png", tc.w, tc.h))
			if err := ExportContext(ctx, htmlPath, singlePNG, "png", 0, 1, "loop", "", "loop", nil, tc.w, tc.h); err != nil {
				t.Fatalf("single-frame PNG ExportContext(%dx%d) failed: %v", tc.w, tc.h, err)
			}
			sf, err := os.Open(singlePNG)
			if err != nil {
				t.Fatalf("open single png: %v", err)
			}
			scfg, err := png.DecodeConfig(sf)
			_ = sf.Close()
			if err != nil || scfg.Width != tc.w || scfg.Height != tc.h {
				t.Fatalf("single-frame PNG dimension mismatch: got %dx%d err=%v, want %dx%d", scfg.Width, scfg.Height, err, tc.w, tc.h)
			}
		})
	}

	// Cancellation test: cancel after frame 2 and confirm clean prompt return.
	t.Run("cancel_mid_stream_240x64", func(t *testing.T) {
		htmlPath := writeSmallViewportHTML(t, tmpDir, 240, 64)
		webpOut := filepath.Join(tmpDir, "cancel_240x64.webp")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		err := ExportContext(ctx, htmlPath, webpOut, "webp", 2.0, 12, "loop", "", "loop", func(cur, tot int, phase string) {
			if cur >= 2 {
				cancel()
			}
		}, 240, 64)
		if err == nil {
			t.Fatalf("expected cancellation error when context is cancelled mid-stream")
		}
	})
}
