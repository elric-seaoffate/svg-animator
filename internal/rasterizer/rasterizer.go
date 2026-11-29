package rasterizer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// ProgressFunc reports the current frame index, total frame count, and active pipeline stage.
type ProgressFunc func(currentFrame, totalFrames int, phase string)

// AudioInspectResult holds the true decoded duration and header duration of an audio file.
type AudioInspectResult struct {
	DecodedDuration float64 `json:"decodedDuration"`
	HeaderDuration  float64 `json:"headerDuration"`
	HeaderMismatch  bool    `json:"headerMismatch"`
}

var (
	reInputDur = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
	reTimeStat = regexp.MustCompile(`time=(\d+):(\d+):(\d+(?:\.\d+)?)`)
)

func parseHMS(hStr, mStr, sStr string) float64 {
	h, _ := strconv.ParseFloat(hStr, 64)
	m, _ := strconv.ParseFloat(mStr, 64)
	s, _ := strconv.ParseFloat(sStr, 64)
	return h*3600.0 + m*60.0 + s
}

// ProbeAudioFile runs a full FFmpeg null-sink decode to measure the true sample duration vs header duration.
func ProbeAudioFile(ctx context.Context, audioPath string) (AudioInspectResult, error) {
	var res AudioInspectResult

	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-protocol_whitelist", "file", "-i", audioPath, "-f", "null", "-")
	outBytes, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return res, fmt.Errorf("audio probe cancelled or timed out: %w", ctx.Err())
	}
	out := string(outBytes)
	if err != nil && len(outBytes) == 0 {
		return res, fmt.Errorf("ffmpeg probe failed: %w", err)
	}

	if m := reInputDur.FindStringSubmatch(out); len(m) == 4 {
		res.HeaderDuration = parseHMS(m[1], m[2], m[3])
	}

	allTimes := reTimeStat.FindAllStringSubmatch(out, -1)
	if len(allTimes) > 0 {
		last := allTimes[len(allTimes)-1]
		res.DecodedDuration = parseHMS(last[1], last[2], last[3])
	}

	if res.DecodedDuration <= 0 && res.HeaderDuration > 0 {
		res.DecodedDuration = res.HeaderDuration
	}
	if res.DecodedDuration <= 0 {
		return res, fmt.Errorf("ffmpeg could not decode valid audio stream from file")
	}

	if res.HeaderDuration > 0 {
		diff := res.DecodedDuration - res.HeaderDuration
		if diff < 0 {
			diff = -diff
		}
		if diff > 0.35 {
			res.HeaderMismatch = true
		}
	}

	return res, nil
}

// FixAudioContainer rewrites the audio container with clean Xing/VBR seek headers so Windows and Linux report identical lengths.
func FixAudioContainer(ctx context.Context, inPath, outPath string) error {
	ext := strings.ToLower(filepath.Ext(outPath))
	args := []string{"-y", "-protocol_whitelist", "file", "-i", inPath, "-vn"}
	if ext == ".mp3" {
		args = append(args, "-c:a", "libmp3lame", "-q:a", "2", "-write_xing", "1")
	} else {
		args = append(args, "-c:a", "copy")
	}
	args = append(args, outPath)

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg audio fix failed: %v\nOutput: %s", err, string(out))
	}
	return nil
}

// normalizeAudioToWAV pre-decodes any uploaded audio into a clean 48kHz stereo PCM WAV so corrupt VBR headers never affect muxing.
func normalizeAudioToWAV(ctx context.Context, rawAudioPath, cleanWavPath string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-protocol_whitelist", "file", "-i", rawAudioPath, "-vn", "-acodec", "pcm_s16le", "-ar", "48000", "-ac", "2", cleanWavPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("audio normalization failed: %v\nOutput: %s", err, string(out))
	}
	return nil
}

type ffmpegPipeEncoder struct {
	name   string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr bytes.Buffer
}

func startFFmpegPipe(ctx context.Context, name string, args []string) (*ffmpegPipeEncoder, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to open ffmpeg stdin pipe for %s: %w", name, err)
	}
	enc := &ffmpegPipeEncoder{
		name:  name,
		cmd:   cmd,
		stdin: stdin,
	}
	cmd.Stderr = &enc.stderr
	if err := cmd.Start(); err != nil {
		stdin.Close()
		return nil, fmt.Errorf("failed to start ffmpeg for %s: %w", name, err)
	}
	return enc, nil
}

func (e *ffmpegPipeEncoder) finish() error {
	_ = e.stdin.Close()
	if err := e.cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg %s encode failed: %v\nOutput: %s", e.name, err, e.stderr.String())
	}
	return nil
}

func (e *ffmpegPipeEncoder) abort() {
	_ = e.stdin.Close()
	if e.cmd.Process != nil {
		_ = e.cmd.Process.Kill()
	}
	_ = e.cmd.Wait()
}

func buildWebPPipeArgs(outPath string, fps int, loopMode string) []string {
	args := []string{
		"-y",
		"-f", "image2pipe",
		"-c:v", "png",
		"-framerate", fmt.Sprintf("%d", fps),
		"-protocol_whitelist", "pipe,fd",
		"-i", "-",
		"-vcodec", "libwebp",
		"-lossless", "0",
		"-qscale", "80",
		"-pix_fmt", "yuva420p",
		"-an",
	}
	if loopMode == "once" {
		args = append(args, "-loop", "1")
	} else {
		args = append(args, "-loop", "0")
	}
	return append(args, outPath)
}

func buildAPNGPipeArgs(outPath string, fps int, loopMode string) []string {
	args := []string{
		"-y",
		"-f", "image2pipe",
		"-c:v", "png",
		"-framerate", fmt.Sprintf("%d", fps),
		"-protocol_whitelist", "pipe,fd",
		"-i", "-",
		"-f", "apng",
		"-pix_fmt", "rgba",
	}
	if loopMode == "once" {
		args = append(args, "-plays", "1")
	} else {
		args = append(args, "-plays", "0")
	}
	return append(args, outPath)
}

func buildMP4PipeArgs(outPath string, fps int, durationSecs float64, effectiveAudioPath, audioFit string) []string {
	args := []string{
		"-y",
		"-f", "image2pipe",
		"-c:v", "png",
		"-framerate", fmt.Sprintf("%d", fps),
		"-protocol_whitelist", "pipe,fd",
		"-i", "-",
	}

	if effectiveAudioPath != "" {
		if audioFit == "" || audioFit == "loop" {
			args = append(args, "-stream_loop", "-1", "-protocol_whitelist", "file", "-i", effectiveAudioPath)
		} else {
			args = append(args, "-protocol_whitelist", "file", "-i", effectiveAudioPath)
		}
		args = append(args, "-map", "0:v:0", "-map", "1:a:0")
	}

	args = append(args,
		"-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2",
		"-c:v", "libx264",
		"-preset", "medium",
		"-crf", "18",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
	)

	if effectiveAudioPath != "" {
		switch audioFit {
		case "pad":
			args = append(args, "-af", "apad")
		case "fade":
			fadeStart := durationSecs - 0.5
			if fadeStart < 0 {
				fadeStart = 0
			}
			args = append(args, "-af", fmt.Sprintf("apad,afade=t=out:st=%.2f:d=0.5", fadeStart))
		}
		args = append(args,
			"-c:a", "aac",
			"-b:a", "192k",
			"-t", fmt.Sprintf("%.2f", durationSecs),
		)
	} else {
		args = append(args, "-an")
	}

	return append(args, outPath)
}

// Export preserves backward compatibility for headless CLI invocations.
func Export(htmlPath, outPath, format string, durationSecs float64, fps int, loopMode string, dims ...int) error {
	return ExportContext(context.Background(), htmlPath, outPath, format, durationSecs, fps, loopMode, "", "loop", nil, dims...)
}

// ExportContext streams frames directly from Headless Chrome into FFmpeg via RAM pipe (0 MB disk usage for frames).
func ExportContext(ctx context.Context, htmlPath, outPath, format string, durationSecs float64, fps int, loopMode, audioPath, audioFit string, onProgress ProgressFunc, dims ...int) error {
	switch format {
	case "webp":
		return ExportBundleContext(ctx, htmlPath, outPath, "", "", "", audioFit, durationSecs, fps, loopMode, onProgress, dims...)
	case "mp4":
		return ExportBundleContext(ctx, htmlPath, "", "", outPath, audioPath, audioFit, durationSecs, fps, loopMode, onProgress, dims...)
	default:
		return ExportBundleContext(ctx, htmlPath, "", outPath, "", "", audioFit, durationSecs, fps, loopMode, onProgress, dims...)
	}
}

// ExportBothContext preserves compatibility and delegates to ExportBundleContext.
func ExportBothContext(ctx context.Context, htmlPath, webpOutPath, apngOutPath string, durationSecs float64, fps int, loopMode string, onProgress ProgressFunc, dims ...int) error {
	return ExportBundleContext(ctx, htmlPath, webpOutPath, apngOutPath, "", "", "loop", durationSecs, fps, loopMode, onProgress, dims...)
}

type encoderWorker struct {
	enc *ffmpegPipeEncoder
	ch  chan []byte
	err error
	wg  sync.WaitGroup
}

type fanOutDistributor struct {
	workers []*encoderWorker
	ctx     context.Context
}

func newFanOutDistributor(ctx context.Context, encoders []*ffmpegPipeEncoder) *fanOutDistributor {
	d := &fanOutDistributor{
		ctx: ctx,
	}
	for _, enc := range encoders {
		w := &encoderWorker{
			enc: enc,
			ch:  make(chan []byte, 8),
		}
		w.wg.Add(1)
		go func(worker *encoderWorker) {
			defer worker.wg.Done()
			defer worker.enc.stdin.Close()
			for {
				select {
				case <-ctx.Done():
					return
				case frame, ok := <-worker.ch:
					if !ok {
						return
					}
					if _, err := worker.enc.stdin.Write(frame); err != nil {
						worker.err = fmt.Errorf("write error on %s: %w", worker.enc.name, err)
						return
					}
				}
			}
		}(w)
		d.workers = append(d.workers, w)
	}
	return d
}

func (d *fanOutDistributor) Write(frame []byte) (int, error) {
	for _, w := range d.workers {
		if w.err != nil {
			return 0, w.err
		}
	}
	frameCopy := make([]byte, len(frame))
	copy(frameCopy, frame)

	for _, w := range d.workers {
		select {
		case <-d.ctx.Done():
			return 0, d.ctx.Err()
		case w.ch <- frameCopy:
		}
	}
	return len(frame), nil
}

func (d *fanOutDistributor) Finish() error {
	for _, w := range d.workers {
		close(w.ch)
	}
	for _, w := range d.workers {
		w.wg.Wait()
	}

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errList []error

	for _, w := range d.workers {
		wg.Add(1)
		go func(worker *encoderWorker) {
			defer wg.Done()
			if worker.err != nil {
				errMu.Lock()
				errList = append(errList, worker.err)
				errMu.Unlock()
				return
			}
			if err := worker.enc.cmd.Wait(); err != nil {
				errMu.Lock()
				errList = append(errList, fmt.Errorf("ffmpeg %s encode failed: %v\nOutput: %s", worker.enc.name, err, worker.enc.stderr.String()))
				errMu.Unlock()
			}
		}(w)
	}
	wg.Wait()

	if len(errList) > 0 {
		return errList[0]
	}
	return nil
}

// ExportBundleContext captures SVG frames once and streams them directly into active FFmpeg pipes in RAM.
func ExportBundleContext(ctx context.Context, htmlPath, webpOutPath, apngOutPath, mp4OutPath, audioPath, audioFit string, durationSecs float64, fps int, loopMode string, onProgress ProgressFunc, dims ...int) error {
	width, height, fps, captureDuration, totalFrames := normalizeParams(durationSecs, fps, loopMode, dims...)

	effectiveAudioPath := ""
	if mp4OutPath != "" && audioPath != "" {
		cleanWav := audioPath + "_norm.wav"
		if err := normalizeAudioToWAV(ctx, audioPath, cleanWav); err == nil {
			effectiveAudioPath = cleanWav
			defer os.Remove(cleanWav)
		} else {
			effectiveAudioPath = audioPath
		}
	}

	var encoders []*ffmpegPipeEncoder

	abortAll := func() {
		for _, enc := range encoders {
			enc.abort()
		}
	}

	if webpOutPath != "" {
		enc, err := startFFmpegPipe(ctx, "WebP", buildWebPPipeArgs(webpOutPath, fps, loopMode))
		if err != nil {
			abortAll()
			return err
		}
		encoders = append(encoders, enc)
	}

	if apngOutPath != "" {
		enc, err := startFFmpegPipe(ctx, "APNG", buildAPNGPipeArgs(apngOutPath, fps, loopMode))
		if err != nil {
			abortAll()
			return err
		}
		encoders = append(encoders, enc)
	}

	if mp4OutPath != "" {
		enc, err := startFFmpegPipe(ctx, "MP4", buildMP4PipeArgs(mp4OutPath, fps, captureDuration, effectiveAudioPath, audioFit))
		if err != nil {
			abortAll()
			return err
		}
		encoders = append(encoders, enc)
	}

	distributor := newFanOutDistributor(ctx, encoders)

	if err := streamFramesToWriter(ctx, htmlPath, distributor, captureDuration, fps, width, height, onProgress); err != nil {
		abortAll()
		return fmt.Errorf("frame capture failed: %w", err)
	}

	if onProgress != nil {
		onProgress(totalFrames, totalFrames, "Finalizing video container & audio streams...")
	}

	if err := distributor.Finish(); err != nil {
		abortAll()
		return err
	}

	return nil
}

func normalizeParams(durationSecs float64, fps int, loopMode string, dims ...int) (int, int, int, float64, int) {
	width := 1920
	height := 1080
	if len(dims) >= 2 && dims[0] > 0 && dims[1] > 0 {
		width = dims[0]
		height = dims[1]
	}
	if width%2 != 0 {
		width++
	}
	if height%2 != 0 {
		height++
	}
	if fps <= 0 {
		fps = 24
	}
	if durationSecs <= 0 {
		durationSecs = 7.0
	}

	captureDuration := durationSecs
	if loopMode == "pingpong" {
		captureDuration = durationSecs * 2.0
	}

	totalFrames := int(captureDuration * float64(fps))
	if totalFrames < 1 {
		totalFrames = 1
	}

	return width, height, fps, captureDuration, totalFrames
}

const scrubberJS = `
		function solveCubicBezier(x1, y1, x2, y2, x) {
			if (x <= 0) return 0;
			if (x >= 1) return 1;
			if (x1 === y1 && x2 === y2) return x;
			let t = x;
			for (let i = 0; i < 8; i++) {
				const cx = 3 * x1;
				const bx = 3 * (x2 - x1) - cx;
				const ax = 1 - cx - bx;
				const currentX = ((ax * t + bx) * t + cx) * t - x;
				if (Math.abs(currentX) < 1e-6) break;
				const deriv = (3 * ax * t + 2 * bx) * t + cx;
				if (Math.abs(deriv) < 1e-6) break;
				t -= currentX / deriv;
			}
			const cy = 3 * y1;
			const by = 3 * (y2 - y1) - cy;
			const ay = 1 - cy - by;
			return ((ay * t + by) * t + cy) * t;
		}

		function segmentGraphemes(str) {
			const t = String(str || '');
			if (!t) return [];
			if (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function') {
				try {
					return Array.from((new Intl.Segmenter(undefined, { granularity: 'grapheme' })).segment(t), function(x) { return x.segment; });
				} catch (_) {}
			}
			return Array.from(t);
		}

		function isStoppedByPlayFalse(el) {
			if (!el) return false;
			if (el.getAttribute && (el.getAttribute('data-lite-play') === 'false' || el.getAttribute('data-play-animation') === 'false')) {
				return true;
			}
			if (el.closest && el.closest('[data-lite-play="false"], [data-play-animation="false"]')) {
				return true;
			}
			return false;
		}

		function initDeterministicScene() {
			if (window.__svaDeterministicInitDone) return;
			window.__svaDeterministicInitDone = true;

			// 1. Apply play === false stopping for CSS & SMIL objects
			document.querySelectorAll('[data-lite-play="false"], [data-play-animation="false"]').forEach(stEl => {
				stEl.querySelectorAll('.lite-payload, .lite-osc-wave, .lite-text-element').forEach(node => {
					if (node.style) {
						node.style.animationPlayState = 'paused';
						node.style.animationName = 'none';
					}
				});
				stEl.querySelectorAll('animate, animateTransform, animateMotion, set').forEach(smil => {
					smil.setAttribute('begin', 'indefinite');
					if (typeof smil.endElement === 'function') {
						try { smil.endElement(); } catch (_) {}
					}
					if (smil.parentNode) {
						smil.parentNode.removeChild(smil);
					}
				});
				if (stEl.classList && stEl.classList.contains('diagram-flow-instance')) {
					stEl.querySelectorAll('.flow-payload-wrapper, .flow-payload-group').forEach(p => {
						p.setAttribute('visibility', 'hidden');
						if (p.style) p.style.visibility = 'hidden';
					});
				}
			});

			// 2. Calibrate horizontal tickers (ticker-h) using true rendered DOM text length
			document.querySelectorAll('[data-lite-kind="text-lite"]').forEach(g => {
				if (isStoppedByPlayFalse(g)) return;
				let anim = g.getAttribute('data-text-anim') || 'none';
				if (anim === 'overtype') anim = 'typewriter';
				if (anim !== 'ticker-h') return;
				const txtEl = g.querySelector('.lite-text-element');
				if (!txtEl) return;
				const fullStr = g.getAttribute('data-text-content') || txtEl.textContent || '';
				const w = parseFloat(g.getAttribute('data-text-w')) || 220;
				const pad = parseFloat(g.getAttribute('data-text-padding')) || 12;
				const dir = g.getAttribute('data-text-direction') === 'reverse' ? 'reverse' : 'forward';
				const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
				const spd = Math.max(10, parseFloat(g.getAttribute('data-text-scroll-speed')) || 90);
				let tw = 0;
				try { tw = txtEl.getComputedTextLength(); } catch (_) {}
				if (!(tw > 0)) tw = Math.max(18, segmentGraphemes(fullStr).length * 10);
				const dist = Math.max(20, w + tw);
				const dur = Math.max(0.15, dist / spd);
				const startPx = dir === 'reverse' ? -tw : w;
				const endPx = pMode === 'once' ? pad : (dir === 'reverse' ? w : -tw);
				txtEl.style.setProperty('--sva-ticker-start', startPx.toFixed(2) + 'px');
				txtEl.style.setProperty('--sva-ticker-end', endPx.toFixed(2) + 'px');
				txtEl.style.animationDuration = dur.toFixed(4) + 's';
			});
		}

		function evaluateTextLiteAtTime(g, ms) {
			let anim = g.getAttribute('data-text-anim') || 'none';
			if (anim === 'overtype') anim = 'typewriter';
			if (anim !== 'typewriter' && anim !== 'scramble') return;
			const txtEl = g.querySelector('.lite-text-element');
			const targetNode = g.querySelector('.lite-text-path') || txtEl;
			if (!txtEl || !targetNode) return;
			const fullStr = g.getAttribute('data-text-content') || '';
			if (isStoppedByPlayFalse(g)) {
				targetNode.textContent = fullStr;
				return;
			}
			const gs = segmentGraphemes(fullStr);
			const N = gs.length;
			if (N === 0) {
				targetNode.textContent = '';
				return;
			}
			const rate = Math.max(1, parseFloat(g.getAttribute('data-text-type-speed')) || 14);
			const hold = Math.max(0, parseFloat(g.getAttribute('data-text-hold-delay')) || 1.5);
			const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
			const stepMs = Math.max(12, Math.round(1000 / rate));
			const startDelaySec = Math.max(0, parseFloat(g.getAttribute('data-lite-delay') || g.getAttribute('data-text-delay') || '0') || 0);
			const startDelayMs = startDelaySec * 1000.0;
			if (startDelayMs > 0 && ms < startDelayMs) {
				targetNode.textContent = '';
				return;
			}
			const activeElapsedMs = Math.max(0, ms - startDelayMs);

			if (anim === 'scramble') {
				const cipher = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ#%&*';
				const activeDur = N * stepMs;
				const holdDur = Math.max(200, hold * 1000);
				const cycleDur = activeDur + holdDur;
				let localMs = activeElapsedMs;
				if (pMode !== 'once' && cycleDur > 0) {
					localMs = activeElapsedMs % cycleDur;
				}
				let idx = Math.floor(localMs / stepMs);
				if (idx > N) idx = N;
				if (idx < 0) idx = 0;
				let out = '';
				for (let k = 0; k < N; k++) {
					if (k < idx || gs[k] === ' ') {
						out += gs[k];
					} else {
						out += cipher.charAt((k * 7 + (idx + 1) * 13) % cipher.length);
					}
				}
				targetNode.textContent = out;
				return;
			}

			// Typewriter
			let mode = g.getAttribute('data-text-type-mode') || 'hold';
			if (mode === 'loop') mode = 'delete';
			const rep = g.getAttribute('data-text-type-repeat') === 'true' || pMode === 'loop';
			const delStepMs = Math.max(10, Math.round(stepMs * 0.75));
			const typeDur = N * stepMs;

			if (mode === 'delete' || mode === 'delete-forward') {
				const holdDur = Math.max(60, hold * 1000);
				const delDur = N * delStepMs;
				const pauseDur = rep ? 250 : 0;
				const cycleDur = typeDur + holdDur + delDur + pauseDur;
				let localMs = activeElapsedMs;
				if (rep && cycleDur > 0) {
					localMs = activeElapsedMs % cycleDur;
				}
				if (localMs < typeDur) {
					const idx = Math.min(N, Math.floor(localMs / stepMs));
					targetNode.textContent = gs.slice(0, idx).join('');
				} else if (localMs < typeDur + holdDur) {
					targetNode.textContent = fullStr;
				} else if (localMs < typeDur + holdDur + delDur) {
					const delElapsed = localMs - (typeDur + holdDur);
					const delSteps = Math.min(N, Math.floor(delElapsed / delStepMs) + 1);
					const rem = Math.max(0, N - delSteps);
					if (mode === 'delete') {
						targetNode.textContent = gs.slice(0, rem).join('');
					} else {
						targetNode.textContent = gs.slice(N - rem).join('');
					}
				} else {
					targetNode.textContent = '';
				}
			} else {
				const holdDur = Math.max(200, hold * 1000);
				const cycleDur = typeDur + holdDur;
				let localMs = activeElapsedMs;
				if (rep && cycleDur > 0) {
					localMs = activeElapsedMs % cycleDur;
				}
				if (localMs < typeDur) {
					const idx = Math.min(N, Math.floor(localMs / stepMs));
					targetNode.textContent = gs.slice(0, idx).join('');
				} else {
					targetNode.textContent = fullStr;
				}
			}
		}

		function evaluateBurstCyclesAtTime(n, ms) {
			if (isStoppedByPlayFalse(n)) return;
			const cyc = parseInt(n.getAttribute('data-burst-cycles') || '0', 10);
			const pSec = parseFloat(n.getAttribute('data-pause-seconds') || '0');
			if (!(cyc > 0 && pSec > 0)) return;
			const anims = (typeof n.getAnimations === 'function') ? n.getAnimations() : [];
			let baseDurSec = parseFloat((n.style && n.style.getPropertyValue('--sva-base-dur')) || (n.style && n.style.animationDuration) || '0');
			if (!(baseDurSec > 0) && anims.length > 0 && anims[0].effect && typeof anims[0].effect.getTiming === 'function') {
				const d = anims[0].effect.getTiming().duration;
				if (typeof d === 'number' && d > 0) baseDurSec = d / 1000.0;
			}
			if (!(baseDurSec > 0) && typeof window.getComputedStyle === 'function') {
				const cd = parseFloat(window.getComputedStyle(n).animationDuration || '0');
				if (cd > 0) baseDurSec = cd;
			}
			if (!(baseDurSec > 0)) baseDurSec = 1;
			const activeMs = cyc * baseDurSec * 1000.0;
			const pauseMs = pSec * 1000.0;
			const startDelaySec = parseFloat(n.getAttribute('data-flow-start-delay') || '0') || 0;
			const startDelayMs = startDelaySec * 1000.0;
			const totalCycleMs = activeMs + pauseMs;
			if (totalCycleMs <= 0) return;

			const visMode = n.getAttribute('data-pause-visibility') || 'hide';
			const phaseRatio = parseFloat((n.style && n.style.getPropertyValue('--sva-phase-ratio')) || '0') || 0;
			const phaseDelayMs = Math.abs(phaseRatio) * baseDurSec * 1000.0;

			if (ms < startDelayMs) {
				if (visMode === 'hide') {
					n.setAttribute('visibility', 'hidden');
					if (n.style) {
						n.style.visibility = 'hidden';
						n.style.opacity = '0';
					}
				}
				anims.forEach(a => {
					try { a.pause(); a.currentTime = phaseDelayMs; } catch (_) {}
				});
				return;
			}

			const localMs = (ms - startDelayMs) % totalCycleMs;
			if (localMs < activeMs) {
				n.removeAttribute('visibility');
				if (n.style) {
					n.style.visibility = '';
					n.style.opacity = '';
				}
				anims.forEach(a => {
					try { a.pause(); a.currentTime = localMs + phaseDelayMs; } catch (_) {}
				});
			} else {
				if (visMode === 'hide') {
					n.setAttribute('visibility', 'hidden');
					if (n.style) {
						n.style.visibility = 'hidden';
						n.style.opacity = '0';
					}
				} else {
					n.removeAttribute('visibility');
					if (n.style) {
						n.style.visibility = '';
						n.style.opacity = '';
					}
				}
				anims.forEach(a => {
					try { a.pause(); a.currentTime = Math.max(0, activeMs - 0.1) + phaseDelayMs; } catch (_) {}
				});
			}
		}

		function evaluateOpticalEasing(easing, p) {
			if (p <= 0) return 0;
			if (p >= 1) return 1;
			const e = String(easing || 'ease-in-out').toLowerCase().trim();
			if (e === 'linear') return p;
			if (e === 'cinematic' || e === 'cinematic-smooth') return solveCubicBezier(0.22, 1.0, 0.36, 1.0, p);
			if (e === 'ease-out') return solveCubicBezier(0.25, 1.0, 0.5, 1.0, p);
			if (e === 'ease-in') return solveCubicBezier(0.42, 0.0, 1.0, 1.0, p);
			if (e === 'whip') return solveCubicBezier(0.75, 0.0, 0.25, 1.0, p);
			return solveCubicBezier(0.42, 0.0, 0.58, 1.0, p);
		}

		function lerpAngleShortest(degA, degB, u) {
			const a = Number(degA) || 0;
			const b = Number(degB) || 0;
			const rad = (b - a) * (Math.PI / 180.0);
			const delta = Math.atan2(Math.sin(rad), Math.cos(rad)) * (180.0 / Math.PI);
			return a + delta * u;
		}

		function lerpColorLinearSRGB(hexA, hexB, u) {
			function parseHex(str) {
				let s = String(str || '#000000').trim().replace(/^#/, '');
				if (s.length === 3) s = s[0] + s[0] + s[1] + s[1] + s[2] + s[2];
				if (s.length !== 6) return [0, 0, 0];
				const r = parseInt(s.slice(0, 2), 16);
				const g = parseInt(s.slice(2, 4), 16);
				const b = parseInt(s.slice(4, 6), 16);
				if (isNaN(r) || isNaN(g) || isNaN(b)) return [0, 0, 0];
				return [r / 255.0, g / 255.0, b / 255.0];
			}
			const ca = String(hexA || '#000000');
			const cb = String(hexB || ca);
			if (u <= 0) return ca;
			if (u >= 1) return cb;
			const c1 = parseHex(ca);
			const c2 = parseHex(cb);
			const lr = Math.pow(c1[0], 2.2) * (1 - u) + Math.pow(c2[0], 2.2) * u;
			const lg = Math.pow(c1[1], 2.2) * (1 - u) + Math.pow(c2[1], 2.2) * u;
			const lb = Math.pow(c1[2], 2.2) * (1 - u) + Math.pow(c2[2], 2.2) * u;
			function toHex(v) {
				return Math.round(Math.pow(Math.max(0, Math.min(1, v)), 1 / 2.2) * 255).toString(16).padStart(2, '0');
			}
			return '#' + toHex(lr) + toHex(lg) + toHex(lb);
		}

		function buildRegionalMaskDataURI(w, h, shape, posX, posY, widthPct, featherPct, angleDeg) {
			const cw = Number(w) > 0 ? Number(w) : 1280;
			const ch = Number(h) > 0 ? Number(h) : 720;
			const wp = Number(widthPct) > 0 ? Number(widthPct) : 20;
			const fp = Number(featherPct) > 0 ? Number(featherPct) : 15;
			const cx = ((Number(posX) || 0) / 100.0) * cw;
			const cy = ((Number(posY) || 0) / 100.0) * ch;
			const halfW = wp / 2.0;
			const cleanShape = String(shape || 'horizontal').toLowerCase().trim();
			let svg = '';
			if (cleanShape === 'radial' || cleanShape === 'radial-spot') {
				const r = Math.max(10, Math.max(cw, ch) * 0.75);
				const s1 = Math.max(0, Math.min(98, halfW));
				const s2 = Math.max(s1 + 1.0, Math.min(100, halfW + fp));
				svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ' + Math.round(cw) + ' ' + Math.round(ch) + '" width="' + Math.round(cw) + '" height="' + Math.round(ch) + '"><defs><radialGradient id="g" gradientUnits="userSpaceOnUse" cx="' + cx.toFixed(2) + '" cy="' + cy.toFixed(2) + '" r="' + r.toFixed(2) + '"><stop offset="0%" stop-color="white" stop-opacity="0"/><stop offset="' + s1.toFixed(2) + '%" stop-color="white" stop-opacity="0"/><stop offset="' + s2.toFixed(2) + '%" stop-color="white" stop-opacity="1"/><stop offset="100%" stop-color="white" stop-opacity="1"/></radialGradient></defs><rect width="' + Math.round(cw) + '" height="' + Math.round(ch) + '" fill="url(#g)"/></svg>';
			} else {
				let effAngle = Number(angleDeg) || 0;
				if (cleanShape === 'vertical' && Math.abs(effAngle) < 1e-4) effAngle = 90.0;
				const span = Math.max(100, Math.hypot(cw, ch) * 1.15);
				const s1 = Math.max(0, Math.min(100, 50.0 - halfW - fp));
				const s2 = Math.max(s1, Math.min(100, 50.0 - halfW));
				const s3 = Math.max(s2, Math.min(100, 50.0 + halfW));
				const s4 = Math.max(s3, Math.min(100, 50.0 + halfW + fp));
				svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ' + Math.round(cw) + ' ' + Math.round(ch) + '" width="' + Math.round(cw) + '" height="' + Math.round(ch) + '"><defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="' + cx.toFixed(2) + '" y1="' + (cy - span * 0.5).toFixed(2) + '" x2="' + cx.toFixed(2) + '" y2="' + (cy + span * 0.5).toFixed(2) + '" gradientTransform="rotate(' + effAngle.toFixed(2) + ', ' + cx.toFixed(2) + ', ' + cy.toFixed(2) + ')"><stop offset="0%" stop-color="white" stop-opacity="1"/><stop offset="' + s1.toFixed(2) + '%" stop-color="white" stop-opacity="1"/><stop offset="' + s2.toFixed(2) + '%" stop-color="white" stop-opacity="0"/><stop offset="' + s3.toFixed(2) + '%" stop-color="white" stop-opacity="0"/><stop offset="' + s4.toFixed(2) + '%" stop-color="white" stop-opacity="1"/><stop offset="100%" stop-color="white" stop-opacity="1"/></linearGradient></defs><rect width="' + Math.round(cw) + '" height="' + Math.round(ch) + '" fill="url(#g)"/></svg>';
			}
			return 'data:image/svg+xml;base64,' + btoa(svg);
		}

		function evaluateOpticalSceneAtTime(sec) {
			const optRoot = document.querySelector('#opt-filter-root[data-sva-optical-config]');
			if (!optRoot) return;
			let opt;
			try {
				opt = JSON.parse(optRoot.getAttribute('data-sva-optical-config') || '{}');
			} catch (_) {
				return;
			}
			if (!opt || !opt.type || opt.type === 'none') return;

			document.querySelectorAll(
				'#opt-focus animate, #opt-ts-blur animate, #opt-mb-blur animate, #opt-mb-outer > animateTransform, #opt-mb-inner > animateTransform, #opt-vignette-grad animate, #opt-grade animate, #opt-chroma animate, #opt-bloom animate'
			).forEach(el => el.remove());

			const camDur = parseFloat(optRoot.getAttribute('data-cam-duration')) || 7.0;
			const camLoop = optRoot.getAttribute('data-cam-loop') || 'once';
			const w = parseFloat(optRoot.getAttribute('data-canvas-w')) || 1280;
			const h = parseFloat(optRoot.getAttribute('data-canvas-h')) || 720;

			const rawMode = String(opt.mode || '').toLowerCase().trim();
			const mode = (rawMode === 'animated' || rawMode === 'static') ? rawMode : (opt.type === 'focus-pull' ? 'animated' : 'static');
			const delay = Math.max(0, Number(opt.startDelay) || 0);
			const dur = Math.max(0.1, Number(opt.focusDur) > 0 ? Number(opt.focusDur) : camDur);
			const h0 = Math.max(0, Number(opt.holdStart) || 0);
			const h1 = Math.max(0, Number(opt.holdEnd) || 0);
			let loopMode = String(opt.optLoop || '').toLowerCase().trim();
			if (!loopMode || loopMode === 'inherit-camera') loopMode = String(camLoop || 'once').toLowerCase().trim() || 'once';
			const easing = opt.easing || 'ease-in-out';

			let u = 0;
			let rawP = 0;
			if (mode === 'animated' && sec >= delay) {
				const elapsed = sec - delay;
				if (loopMode === 'pingpong') {
					if (h0 === 0 && h1 === 0) {
						const totalCycle = dur * 2.0;
						const rem = (elapsed % totalCycle) / dur;
						if (rem <= 1.0) { rawP = Math.max(0, Math.min(1, rem)); u = evaluateOpticalEasing(easing, rawP); }
						else { const rev = Math.max(0, Math.min(1, rem - 1.0)); rawP = 1.0 - rev; u = 1.0 - evaluateOpticalEasing(easing, rev); }
					} else {
						const totalCycle = h0 + dur + h1 + dur;
						const rem = elapsed % totalCycle;
						if (rem <= h0) { u = 0; rawP = 0; }
						else if (rem < h0 + dur) { rawP = (rem - h0) / dur; u = evaluateOpticalEasing(easing, rawP); }
						else if (rem <= h0 + dur + h1) { u = 1; rawP = 1; }
						else { const rev = (rem - (h0 + dur + h1)) / dur; rawP = Math.max(0, Math.min(1, 1.0 - rev)); u = 1.0 - evaluateOpticalEasing(easing, rev); }
					}
				} else if (loopMode === 'loop') {
					const passSpan = h0 + dur + h1;
					const rem = elapsed % passSpan;
					if (rem <= h0) { u = 0; rawP = 0; }
					else if (rem < h0 + dur) { rawP = (rem - h0) / dur; u = evaluateOpticalEasing(easing, rawP); }
					else { u = 1; rawP = 1; }
				} else {
					if (elapsed <= h0) { u = 0; rawP = 0; }
					else if (elapsed < h0 + dur) { rawP = (elapsed - h0) / dur; u = evaluateOpticalEasing(easing, rawP); }
					else { u = 1; rawP = 1; }
				}
			}

			function evalEnv(rp, ratio) {
				if (rp <= 0 || rp >= 1) return 0;
				let r = Number(ratio) > 0 ? Number(ratio) : 0.35;
				r = Math.max(0.05, Math.min(0.49, r));
				if (rp < r) return evaluateOpticalEasing(easing, rp / r);
				if (rp <= 1.0 - r) return 1.0;
				return 1.0 - evaluateOpticalEasing(easing, (rp - (1.0 - r)) / r);
			}

			function evalStops(stops) {
				const s0 = stops[0];
				if (stops.length === 1 || sec < delay) {
					return { blur: Number(s0.blur) || 0, posX: Number(s0.posX) || 50, posY: Number(s0.posY) || 50, width: Number(s0.width) || 20, feather: Number(s0.feather) || 15, angle: Number(s0.angle) || 0 };
				}
				const elapsed = sec - delay;
				const sh0 = Math.max(0, Number(s0.holdDur) || 0);
				let totalForward = sh0;
				for (let i = 1; i < stops.length; i++) {
					totalForward += (Number(stops[i].travelDur) > 0 ? Number(stops[i].travelDur) : 1.0) + Math.max(0, Number(stops[i].holdDur) || 0);
				}
				let localSec = elapsed;
				if (loopMode === 'pingpong') {
					const cyc = totalForward * 2.0;
					const rem = elapsed % cyc;
					localSec = rem <= totalForward ? rem : (cyc - rem);
				} else if (loopMode === 'loop') {
					localSec = elapsed % totalForward;
				} else if (elapsed >= totalForward) {
					const last = stops[stops.length - 1];
					return { blur: Number(last.blur) || 0, posX: Number(last.posX) || 50, posY: Number(last.posY) || 50, width: Number(last.width) || 20, feather: Number(last.feather) || 15, angle: Number(last.angle) || 0 };
				}
				if (localSec <= sh0) {
					return { blur: Number(s0.blur) || 0, posX: Number(s0.posX) || 50, posY: Number(s0.posY) || 50, width: Number(s0.width) || 20, feather: Number(s0.feather) || 15, angle: Number(s0.angle) || 0 };
				}
				let cursor = sh0;
				for (let i = 1; i < stops.length; i++) {
					const prev = stops[i - 1];
					const curr = stops[i];
					const td = Number(curr.travelDur) > 0 ? Number(curr.travelDur) : 1.0;
					const hd = Math.max(0, Number(curr.holdDur) || 0);
					if (localSec < cursor + td) {
						const su = evaluateOpticalEasing(curr.easing || easing, (localSec - cursor) / td);
						return {
							blur: (Number(prev.blur) || 0) + ((Number(curr.blur) || 0) - (Number(prev.blur) || 0)) * su,
							posX: (Number(prev.posX) || 50) + ((Number(curr.posX) || 50) - (Number(prev.posX) || 50)) * su,
							posY: (Number(prev.posY) || 50) + ((Number(curr.posY) || 50) - (Number(prev.posY) || 50)) * su,
							width: (Number(prev.width) || 20) + ((Number(curr.width) || 20) - (Number(prev.width) || 20)) * su,
							feather: (Number(prev.feather) || 15) + ((Number(curr.feather) || 15) - (Number(prev.feather) || 15)) * su,
							angle: lerpAngleShortest(prev.angle || 0, curr.angle || 0, su)
						};
					}
					cursor += td;
					if (localSec <= cursor + hd) {
						return { blur: Number(curr.blur) || 0, posX: Number(curr.posX) || 50, posY: Number(curr.posY) || 50, width: Number(curr.width) || 20, feather: Number(curr.feather) || 15, angle: Number(curr.angle) || 0 };
					}
					cursor += hd;
				}
				const last = stops[stops.length - 1];
				return { blur: Number(last.blur) || 0, posX: Number(last.posX) || 50, posY: Number(last.posY) || 50, width: Number(last.width) || 20, feather: Number(last.feather) || 15, angle: Number(last.angle) || 0 };
			}

			if (opt.type === 'focus-pull') {
				const regMode = String(opt.focusRegionMode || 'full-scene').toLowerCase().trim() || 'full-scene';
				let curBlur, posX, posY, rad, feather, ang;
				if (mode === 'animated' && Array.isArray(opt.stops) && opt.stops.length >= 2) {
					const r = evalStops(opt.stops);
					curBlur = r.blur; posX = r.posX; posY = r.posY; rad = r.width; feather = r.feather; ang = r.angle;
				} else {
					const sb = Number(opt.startBlur) || 0;
					const eb = mode === 'static' ? sb : (Number(opt.endBlur) || 0);
					curBlur = sb + (eb - sb) * u;
					const sx = opt.focusPosX !== undefined ? Number(opt.focusPosX) : 50;
					const sy = opt.focusPosY !== undefined ? Number(opt.focusPosY) : 50;
					const sr = Number(opt.focusRadius) > 0 ? Number(opt.focusRadius) : 30;
					const sf = Number(opt.focusFeather) > 0 ? Number(opt.focusFeather) : 18;
					const sa = Number(opt.focusAngle) || 0;
					const ex = opt.focusEndPosX !== undefined ? Number(opt.focusEndPosX) : sx;
					const ey = opt.focusEndPosY !== undefined ? Number(opt.focusEndPosY) : sy;
					const er = Number(opt.focusEndRadius) > 0 ? Number(opt.focusEndRadius) : sr;
					const ef = Number(opt.focusEndFeather) > 0 ? Number(opt.focusEndFeather) : sf;
					const ea = opt.focusEndAngle !== undefined ? Number(opt.focusEndAngle) : sa;
					posX = sx + (ex - sx) * u; posY = sy + (ey - sy) * u; rad = sr + (er - sr) * u; feather = sf + (ef - sf) * u; ang = lerpAngleShortest(sa, ea, u);
				}
				curBlur = Math.max(0, curBlur);
				if (curBlur < 0.05) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-focus)');
				const fe = document.querySelector('#opt-focus-fe-blur') || document.querySelector('#opt-focus feGaussianBlur');
				if (fe) fe.setAttribute('stdDeviation', curBlur.toFixed(2));
				if (regMode === 'radial-spot' || regMode === 'linear-band') {
					const fm = document.querySelector('#opt-focus-fe-mask');
					if (fm) fm.setAttribute('href', buildRegionalMaskDataURI(w, h, regMode === 'linear-band' ? 'linear' : 'radial', posX, posY, rad, feather, ang));
				}
			} else if (opt.type === 'tilt-shift') {
				const shape = opt.tsShape || 'horizontal';
				let curBlur, posX, posY, widthPct, featherPct, ang;
				if (mode === 'animated' && Array.isArray(opt.stops) && opt.stops.length >= 2) {
					const r = evalStops(opt.stops);
					curBlur = r.blur; posX = r.posX; posY = r.posY; widthPct = r.width; featherPct = r.feather; ang = r.angle;
				} else {
					const sb = Number(opt.tsBlur != null ? opt.tsBlur : 12);
					const eb = mode === 'static' ? sb : Number(opt.tsEndBlur != null ? opt.tsEndBlur : sb);
					const sx = Number(opt.tsPosX != null ? opt.tsPosX : 50);
					const sy = Number(opt.tsPos != null ? opt.tsPos : 50);
					const sw = Number(opt.tsWidth) > 0 ? Number(opt.tsWidth) : 20;
					const sf = Number(opt.tsFeather) > 0 ? Number(opt.tsFeather) : 15;
					let sa = Number(opt.tsAngle) || 0;
					if (shape === 'vertical' && Math.abs(sa) < 1e-4) sa = 90;
					const ex = Number(opt.tsEndPosX != null ? opt.tsEndPosX : sx);
					const ey = Number(opt.tsEndPos != null ? opt.tsEndPos : sy);
					const ew = Number(opt.tsEndWidth) > 0 ? Number(opt.tsEndWidth) : sw;
					const ef = Number(opt.tsEndFeather) > 0 ? Number(opt.tsEndFeather) : sf;
					let ea = Number(opt.tsEndAngle != null ? opt.tsEndAngle : sa);
					if (shape === 'vertical' && Math.abs(ea) < 1e-4 && Math.abs(Number(opt.tsAngle) || 0) < 1e-4) ea = 90;
					curBlur = sb + (eb - sb) * u; posX = sx + (ex - sx) * u; posY = sy + (ey - sy) * u; widthPct = sw + (ew - sw) * u; featherPct = sf + (ef - sf) * u; ang = lerpAngleShortest(sa, ea, u);
				}
				curBlur = Math.max(0, curBlur);
				if (curBlur < 0.05) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-ts-blur)');
				const fe = document.querySelector('#opt-ts-fe-blur') || document.querySelector('#opt-ts-blur feGaussianBlur');
				if (fe) fe.setAttribute('stdDeviation', curBlur.toFixed(2));
				const fm = document.querySelector('#opt-ts-fe-mask');
				if (fm) fm.setAttribute('href', buildRegionalMaskDataURI(w, h, shape, posX, posY, widthPct, featherPct, ang));
			} else if (opt.type === 'motion-blur') {
				const sb = Number(opt.mbInt) || 0;
				const eb = Number(opt.mbEndInt != null ? opt.mbEndInt : sb);
				const sa = Number(opt.mbAng) || 0;
				const ea = Number(opt.mbEndAng != null ? opt.mbEndAng : sa);
				let curInt = sb;
				let curAng = sa;
				if (mode === 'animated') {
					curAng = lerpAngleShortest(sa, ea, u);
					const env = String(opt.mbEnvelope || '').toLowerCase().trim();
					if (env === 'ramp-peak-ramp') curInt = Math.max(sb, eb) * evalEnv(rawP, opt.mbRampRatio);
					else if (env === 'ramp-in') curInt = Math.max(sb, eb) * u;
					else if (env === 'ramp-out') curInt = Math.max(sb, eb) * (1.0 - u);
					else curInt = sb + (eb - sb) * u;
				}
				curInt = Math.max(0, curInt);
				if (curInt < 0.05) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-mb-blur)');
				const fe = document.querySelector('#opt-mb-fe-blur') || document.querySelector('#opt-mb-blur feGaussianBlur');
				if (fe) fe.setAttribute('stdDeviation', curInt.toFixed(2) + ' 0');
				const cx = (w * 0.5).toFixed(2);
				const cy = (h * 0.5).toFixed(2);
				const outerG = document.querySelector('#opt-mb-outer');
				const innerG = document.querySelector('#opt-mb-inner');
				if (outerG) outerG.setAttribute('transform', 'rotate(' + curAng.toFixed(2) + ', ' + cx + ', ' + cy + ')');
				if (innerG) innerG.setAttribute('transform', 'rotate(' + (-curAng).toFixed(2) + ', ' + cx + ', ' + cy + ')');
			} else if (opt.type === 'vignette') {
				const sInt = opt.vigIntensity != null ? Number(opt.vigIntensity) : 0.65;
				const eInt = mode === 'static' ? sInt : (opt.vigEndIntensity != null ? Number(opt.vigEndIntensity) : sInt);
				const sRad = Number(opt.vigRadius) > 0 ? Number(opt.vigRadius) : 65;
				const eRad = mode === 'static' ? sRad : (Number(opt.vigEndRadius) > 0 ? Number(opt.vigEndRadius) : sRad);
				const sSoft = Number(opt.vigSoftness) > 0 ? Number(opt.vigSoftness) : 35;
				const eSoft = mode === 'static' ? sSoft : (Number(opt.vigEndSoftness) > 0 ? Number(opt.vigEndSoftness) : sSoft);
				const sRnd = Number(opt.vigRoundness) > 0 ? Number(opt.vigRoundness) : 1.0;
				const eRnd = mode === 'static' ? sRnd : (Number(opt.vigEndRoundness) > 0 ? Number(opt.vigEndRoundness) : sRnd);
				const sx = opt.vigX != null ? Number(opt.vigX) : 50;
				const ex = mode === 'static' ? sx : (opt.vigEndX != null ? Number(opt.vigEndX) : sx);
				const sy = opt.vigY != null ? Number(opt.vigY) : 50;
				const ey = mode === 'static' ? sy : (opt.vigEndY != null ? Number(opt.vigEndY) : sy);
				const sCol = opt.vigColor || '#000000';
				const eCol = mode === 'static' ? sCol : (opt.vigEndColor || sCol);

				const curInt = Math.max(0, Math.min(1, sInt + (eInt - sInt) * u));
				const curRad = sRad + (eRad - sRad) * u;
				const curSoft = sSoft + (eSoft - sSoft) * u;
				const curRnd = sRnd + (eRnd - sRnd) * u;
				const curX = sx + (ex - sx) * u;
				const curY = sy + (ey - sy) * u;
				const curCol = lerpColorLinearSRGB(sCol, eCol, u);
				const inner = Math.max(0, Math.min(88, curRad - curSoft * 0.85));
				const outer = Math.max(inner + 10, Math.min(100, curRad + curSoft * 0.65));

				const vigRect = document.querySelector('#opt-vignette-overlay');
				if (vigRect) vigRect.style.display = curInt < 0.005 ? 'none' : '';
				const vigGrad = document.querySelector('#opt-vignette-grad');
				if (vigGrad) {
					const cx = (curX / 100.0) * w;
					const cy = (curY / 100.0) * h;
					const baseR = Math.max(10, Math.hypot(w, h) * 0.5);
					const natSX = (w / Math.SQRT2) / baseR;
					const natSY = (h / Math.SQRT2) / baseR;
					let sxScale = natSX;
					let syScale = natSY;
					if (curRnd >= 1.0) {
						const blend = Math.min(1.0, curRnd - 1.0);
						sxScale = natSX + (1.0 - natSX) * blend;
						syScale = natSY + (1.0 - natSY) * blend;
					} else {
						const factor = Math.max(0.35, curRnd);
						if (natSX < natSY) sxScale = natSX * factor;
						else syScale = natSY * factor;
					}
					vigGrad.setAttribute('cx', cx.toFixed(2));
					vigGrad.setAttribute('cy', cy.toFixed(2));
					vigGrad.setAttribute('gradientTransform', 'translate(' + cx.toFixed(2) + ', ' + cy.toFixed(2) + ') scale(' + sxScale.toFixed(4) + ', ' + syScale.toFixed(4) + ') translate(' + (-cx).toFixed(2) + ', ' + (-cy).toFixed(2) + ')');
				}
				const vigStops = document.querySelectorAll('#opt-vignette-grad stop[data-vig-stop]');
				if (vigStops && vigStops.length >= 16) {
					const N = 15;
					vigStops.forEach(stEl => {
						const k = parseInt(stEl.getAttribute('data-vig-stop') || '0', 10);
						const isEdge = k === N;
						const t = isEdge ? 1.0 : (k / (N - 1));
						const curve = isEdge ? 1.0 : (t * t * t * (t * (t * 6.0 - 15.0) + 10.0));
						const pct = isEdge ? 100.0 : (inner + (outer - inner) * t);
						const op = curInt * curve;
						stEl.setAttribute('offset', pct.toFixed(2) + '%');
						stEl.setAttribute('stop-color', curCol);
						stEl.setAttribute('stop-opacity', op.toFixed(4));
					});
				} else {
					const sInner = document.querySelector('#opt-vig-stop-inner');
					const sOuter = document.querySelector('#opt-vig-stop-outer');
					const sEdge = document.querySelector('#opt-vig-stop-edge');
					if (sInner) { sInner.setAttribute('offset', inner.toFixed(2) + '%'); sInner.setAttribute('stop-color', curCol); }
					if (sOuter) { sOuter.setAttribute('offset', outer.toFixed(2) + '%'); sOuter.setAttribute('stop-color', curCol); sOuter.setAttribute('stop-opacity', curInt.toFixed(4)); }
					if (sEdge) { sEdge.setAttribute('stop-color', curCol); sEdge.setAttribute('stop-opacity', curInt.toFixed(4)); }
				}
			} else if (opt.type === 'color-grade') {
				const sb = Number(opt.cgBrightness) > 0 ? Number(opt.cgBrightness) : 1.0;
				const eb = mode === 'static' ? sb : (Number(opt.cgEndBrightness) > 0 ? Number(opt.cgEndBrightness) : sb);
				const sc = Number(opt.cgContrast) > 0 ? Number(opt.cgContrast) : 1.0;
				const ec = mode === 'static' ? sc : (Number(opt.cgEndContrast) > 0 ? Number(opt.cgEndContrast) : sc);
				const ss = opt.cgSaturation != null ? Math.max(0, Number(opt.cgSaturation)) : 1.0;
				const es = mode === 'static' ? ss : (opt.cgEndSaturation != null ? Math.max(0, Number(opt.cgEndSaturation)) : ss);
				const stmp = Number(opt.cgTintTemp) || 0;
				const etmp = mode === 'static' ? stmp : (opt.cgEndTintTemp != null ? Number(opt.cgEndTintTemp) : stmp);

				const curB = sb + (eb - sb) * u;
				const curC = sc + (ec - sc) * u;
				const curS = ss + (es - ss) * u;
				const curT = stmp + (etmp - stmp) * u;
				const t = Math.max(-1, Math.min(1, curT / 100.0));
				const sr = Math.max(0, curB * curC * (1.0 + 0.35 * t));
				const sg = Math.max(0, curB * curC * (1.0 + 0.05 * t));
				const sblue = Math.max(0, curB * curC * (1.0 - 0.35 * t));
				const icpt = (0.5 * (1.0 - curC)).toFixed(3);
				const neutral = Math.abs(curB - 1) < 0.005 && Math.abs(curC - 1) < 0.005 && Math.abs(curS - 1) < 0.005 && Math.abs(curT) < 0.2;
				if (neutral) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-grade)');
				const satEl = document.querySelector('#opt-cg-sat');
				if (satEl) satEl.setAttribute('values', curS.toFixed(3));
				const rEl = document.querySelector('#opt-cg-r');
				const gEl = document.querySelector('#opt-cg-g');
				const bEl = document.querySelector('#opt-cg-b');
				if (rEl) { rEl.setAttribute('slope', sr.toFixed(3)); rEl.setAttribute('intercept', icpt); }
				if (gEl) { gEl.setAttribute('slope', sg.toFixed(3)); gEl.setAttribute('intercept', icpt); }
				if (bEl) { bEl.setAttribute('slope', sblue.toFixed(3)); bEl.setAttribute('intercept', icpt); }
			} else if (opt.type === 'chromatic-aberration') {
				const so = Number(opt.caOffset) || 0;
				const eo = Number(opt.caEndOffset != null ? opt.caEndOffset : so);
				const sa = Number(opt.caAngle) || 0;
				const ea = Number(opt.caEndAngle != null ? opt.caEndAngle : sa);
				let curOff = so;
				let curAng = sa;
				if (mode === 'animated') {
					curAng = lerpAngleShortest(sa, ea, u);
					const env = String(opt.caEnvelope || '').toLowerCase().trim();
					const caRatio = Number(opt.caRampRatio) > 0 ? Number(opt.caRampRatio) : opt.mbRampRatio;
					if (env === 'ramp-peak-ramp') curOff = Math.max(so, eo) * evalEnv(rawP, caRatio);
					else if (env === 'ramp-in') curOff = Math.max(so, eo) * u;
					else if (env === 'ramp-out') curOff = Math.max(so, eo) * (1.0 - u);
					else curOff = so + (eo - so) * u;
				}
				curOff = Math.max(0, Math.min(40, curOff));
				if (curOff < 0.05) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-chroma)');
				const rad = curAng * (Math.PI / 180.0);
				const dx = curOff * Math.cos(rad);
				const dy = curOff * Math.sin(rad);
				const rOff = document.querySelector('#opt-ca-r-off');
				const bOff = document.querySelector('#opt-ca-b-off');
				if (rOff) { rOff.setAttribute('dx', dx.toFixed(2)); rOff.setAttribute('dy', dy.toFixed(2)); }
				if (bOff) { bOff.setAttribute('dx', (-dx).toFixed(2)); bOff.setAttribute('dy', (-dy).toFixed(2)); }
			} else if (opt.type === 'bloom') {
				const sThr = Number(opt.bloomThreshold) > 0 ? Number(opt.bloomThreshold) : 0.65;
				const eThr = mode === 'static' ? sThr : (Number(opt.bloomEndThreshold) > 0 ? Number(opt.bloomEndThreshold) : sThr);
				const sInt = opt.bloomIntensity != null ? Number(opt.bloomIntensity) : 0.85;
				const eInt = mode === 'static' ? sInt : (opt.bloomEndIntensity != null ? Number(opt.bloomEndIntensity) : sInt);
				const sRad = opt.bloomRadius != null ? Number(opt.bloomRadius) : 10;
				const eRad = mode === 'static' ? sRad : (opt.bloomEndRadius != null ? Number(opt.bloomEndRadius) : sRad);

				const curThr = Math.max(0.3, Math.min(0.95, sThr + (eThr - sThr) * u));
				const curInt = Math.max(0, Math.min(2.0, sInt + (eInt - sInt) * u));
				const curRad = Math.max(0, Math.min(24, sRad + (eRad - sRad) * u));
				if (curInt < 0.01 || curRad < 0.05) optRoot.removeAttribute('filter');
				else optRoot.setAttribute('filter', 'url(#opt-bloom)');
				const gain = curInt / Math.max(0.08, 1.05 - curThr);
				const off = -curThr * gain;
				const ar = 0.299 * gain;
				const ag = 0.587 * gain;
				const ab = 0.114 * gain;
				const mat = gain.toFixed(3) + ' 0 0 0 ' + off.toFixed(3) + '  0 ' + gain.toFixed(3) + ' 0 0 ' + off.toFixed(3) + '  0 0 ' + gain.toFixed(3) + ' 0 ' + off.toFixed(3) + '  ' + ar.toFixed(3) + ' ' + ag.toFixed(3) + ' ' + ab.toFixed(3) + ' 0 ' + off.toFixed(3);
				const thrEl = document.querySelector('#opt-bloom-thresh');
				const blrEl = document.querySelector('#opt-bloom-blur');
				if (thrEl) thrEl.setAttribute('values', mat);
				if (blrEl) blrEl.setAttribute('stdDeviation', curRad.toFixed(2));
			}
		}

		function setAnimTime(ms) {
			initDeterministicScene();
			const sec = ms / 1000.0;
			
			document.getAnimations({ subtree: true }).forEach(anim => {
				try {
					const target = anim.effect && anim.effect.target;
					if (target && isStoppedByPlayFalse(target)) {
						anim.pause();
						return;
					}
					anim.pause();
					anim.currentTime = ms;
				} catch (_) {}
			});
			
			document.querySelectorAll('svg').forEach(svg => { 
				if (svg.setCurrentTime) { 
					try {
						svg.pauseAnimations(); 
						svg.setCurrentTime(sec); 
					} catch (_) {}
				} 
			});

			document.querySelectorAll('[data-burst-cycles]').forEach(n => {
				evaluateBurstCyclesAtTime(n, ms);
			});

			document.querySelectorAll('[data-lite-kind="text-lite"]').forEach(g => {
				evaluateTextLiteAtTime(g, ms);
			});

			evaluateOpticalSceneAtTime(sec);

			document.querySelectorAll('filter animate, filter animateTransform, mask animate, mask animateTransform, linearGradient animate, linearGradient animateTransform, radialGradient animate, radialGradient animateTransform').forEach(anim => {
				const parent = anim.parentElement;
				if (!parent) return;
				const attr = anim.getAttribute('attributeName');
				if (anim.getAttribute('begin') === 'indefinite' || isStoppedByPlayFalse(anim)) return;
				let durAttr = anim.getAttribute('dur') || '';
				let dur = parseFloat(durAttr);
				if (durAttr.endsWith('ms')) dur = dur / 1000.0;
				if (isNaN(dur) || dur <= 0) dur = 1.0;

				let beginAttr = anim.getAttribute('begin') || '';
				let begin = parseFloat(beginAttr) || 0.0;
				if (beginAttr.endsWith('ms')) begin = begin / 1000.0;

				const localSec = sec - begin;
				if (localSec < 0) return;

				let progress;
				const fill = anim.getAttribute('fill') || 'remove';
				if (anim.getAttribute('repeatCount') === 'indefinite') {
					progress = (localSec % dur) / dur;
				} else {
					if (localSec > dur && fill !== 'freeze') {
						return;
					}
					progress = localSec / dur;
					if (progress > 1.0) progress = 1.0;
				}
				if (progress < 0.0) progress = 0.0;
				
				let fromAttr = anim.getAttribute('from');
				let toAttr = anim.getAttribute('to');
				let segProgress = progress;

				const calcMode = anim.getAttribute('calcMode') || 'linear';
				const splinesAttr = anim.getAttribute('keySplines');
				const splines = splinesAttr ? splinesAttr.split(';').map(s => s.trim()).filter(Boolean) : [];
				const keyTimesAttr = anim.getAttribute('keyTimes');
				const keyTimes = keyTimesAttr ? keyTimesAttr.split(';').map(k => parseFloat(k.trim())).filter(k => !isNaN(k)) : [];

				if (anim.hasAttribute('values')) {
					const vals = anim.getAttribute('values').split(';').map(v => v.trim()).filter(v => v !== '');
					const numSegments = vals.length - 1;
					if (numSegments > 0) {
						let segIdx = 0;
						if (keyTimes.length === vals.length) {
							for (let i = 0; i < numSegments; i++) {
								if (progress >= keyTimes[i] && progress <= keyTimes[i + 1]) {
									segIdx = i;
									const span = keyTimes[i + 1] - keyTimes[i];
									segProgress = span > 0 ? (progress - keyTimes[i]) / span : 1.0;
									break;
								} else if (progress > keyTimes[numSegments]) {
									segIdx = numSegments - 1;
									segProgress = 1.0;
								}
							}
						} else {
							let scaled = progress * numSegments;
							if (scaled >= numSegments) {
								segIdx = numSegments - 1;
								segProgress = 1.0;
							} else {
								segIdx = Math.floor(scaled);
								segProgress = scaled - segIdx;
							}
						}

						fromAttr = vals[segIdx];
						toAttr = vals[segIdx + 1];

						if (calcMode === 'spline' && splines[segIdx]) {
							const pts = splines[segIdx].split(/[\s,]+/).map(parseFloat);
							if (pts.length === 4 && !pts.some(isNaN)) {
								segProgress = solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
							}
						}
					}
				} else if (calcMode === 'spline' && splines[0]) {
					const pts = splines[0].split(/[\s,]+/).map(parseFloat);
					if (pts.length === 4 && !pts.some(isNaN)) {
						segProgress = solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
					}
				}

				if (fromAttr != null && toAttr != null) {
					if (calcMode === 'discrete') {
						parent.setAttribute(attr, segProgress >= 1.0 ? toAttr : fromAttr);
						return;
					}
					const fromParts = fromAttr.split(/[\s,]+/);
					const toParts = toAttr.split(/[\s,]+/);
					
					let resultVals = [];
					for (let i = 0; i < fromParts.length; i++) {
						const f = parseFloat(fromParts[i]);
						const t = parseFloat(toParts[i] !== undefined ? toParts[i] : toParts[0]);
						if (!isNaN(f) && !isNaN(t)) {
							const val = f + (t - f) * segProgress;
							resultVals.push(val.toFixed(4));
						}
					}
					if (resultVals.length > 0) {
						if (anim.tagName && anim.tagName.toLowerCase() === 'animatetransform') {
							const tType = anim.getAttribute('type') || 'translate';
							parent.setAttribute(attr, tType + '(' + resultVals.join(', ') + ')');
						} else {
							parent.setAttribute(attr, resultVals.join(' '));
						}
					} else {
						parent.setAttribute(attr, segProgress >= 0.5 ? toAttr : fromAttr);
					}
				}
			});

			const svgEl = document.querySelector('svg');
			if (svgEl) {
				void svgEl.getBoundingClientRect();
			}
			return true;
		}
	`

func streamFramesToWriter(parentCtx context.Context, htmlPath string, frameWriter io.Writer, duration float64, fps, width, height int, onProgress ProgressFunc) error {
	totalFrames := int(duration * float64(fps))
	if totalFrames < 1 {
		totalFrames = 1
	}

	if onProgress != nil {
		onProgress(0, totalFrames, "Initializing vector rasterization pipeline...")
	}

	absPath, err := filepath.Abs(htmlPath)
	if err != nil {
		return fmt.Errorf("failed to get absolute html path: %w", err)
	}

	isTransparent := false
	if rawHTML, readErr := os.ReadFile(absPath); readErr == nil {
		if strings.Contains(string(rawHTML), `data-bg-transparent="true"`) {
			isTransparent = true
		}
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("window-size", fmt.Sprintf("%d,%d", width, height)),
	)

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parentCtx, opts...)
	defer cancelAlloc()

	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	ctx, cancelTimeout := context.WithTimeout(ctx, 30*time.Minute)
	defer cancelTimeout()

	fileURL := "file://" + filepath.ToSlash(absPath)

	// Intercept and strictly block external network requests and unauthorized file reads
	events := chromedp.Events(ctx, fetch.RequestPaused)
	go func() {
		for ev, err := range events {
			if err != nil {
				return
			}
			reqURL := ev.Request.URL
			// Allow main document navigation to fileURL and inline data URIs; block all SSRF / external URLs
			if reqURL == fileURL || strings.HasPrefix(reqURL, "data:") {
				_, _ = chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{
					RequestID: ev.RequestID,
				})
			} else {
				_, _ = chromedp.Call(ctx, fetch.FailRequest, fetch.FailRequestParams{
					RequestID:   ev.RequestID,
					ErrorReason: network.ErrorReasonBlockedByClient,
				})
			}
		}
	}()

	cssOverrideJS := `
		var isTrans = document.body.getAttribute('data-bg-transparent') === 'true' ||
			(document.querySelector('svg') && document.querySelector('svg').getAttribute('data-bg-transparent') === 'true');
		var customBg = document.body.getAttribute('data-bg-color') || '';
		if (document.documentElement) {
			document.documentElement.style.background = isTrans ? 'transparent' : (customBg || '#000000');
			document.documentElement.style.backgroundColor = isTrans ? 'transparent' : (customBg || '#000000');
		}
		document.body.style.margin = '0';
		document.body.style.padding = '0';
		document.body.style.overflow = 'hidden';
		if (isTrans) {
			document.body.style.background = 'transparent';
			document.body.style.backgroundColor = 'transparent';
		} else if (customBg) {
			document.body.style.background = customBg;
			document.body.style.backgroundColor = customBg;
		} else {
			document.body.style.background = '#000000';
			document.body.style.backgroundColor = '#000000';
		}
		
		var vp = document.querySelector('.viewport');
		if (vp) {
			vp.style.all = 'unset';
			vp.style.display = 'block';
			vp.style.width = '100vw';
			vp.style.height = '100vh';
			if (isTrans) {
				vp.style.background = 'transparent';
				vp.style.backgroundColor = 'transparent';
			}
		}
		
		var svg = document.querySelector('svg');
		if (svg) {
			svg.style.position = 'absolute';
			svg.style.top = '0';
			svg.style.left = '0';
			svg.style.width = '100vw';
			svg.style.height = '100vh';
			svg.style.margin = '0';
			svg.style.display = 'block';
			if (isTrans) {
				svg.style.background = 'transparent';
				svg.style.backgroundColor = 'transparent';
			}
			var curPreserve = svg.getAttribute('preserveAspectRatio');
			if (!curPreserve || curPreserve === 'none') {
				svg.setAttribute('preserveAspectRatio', 'xMidYMid meet');
			}
		}
	`

	fmt.Println(">> Target URL:", fileURL)
	fmt.Println(">> Initializing zero-disk streaming vector rasterizer...")

	if _, err := chromedp.Call(ctx, fetch.Enable, fetch.EnableParams{}); err != nil {
		return fmt.Errorf("failed to enable fetch security filter: %w", err)
	}

	if _, err := chromedp.Run(ctx, chromedp.Navigate(fileURL)); err != nil {
		return fmt.Errorf("failed to navigate: %w", err)
	}

	if _, err := chromedp.Run(ctx, chromedp.WaitReady(`svg`)); err != nil {
		return fmt.Errorf("svg failed to render: %w", err)
	}

	if _, err := chromedp.Call(ctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
		Width:             int64(width),
		Height:            int64(height),
		DeviceScaleFactor: 1.0,
		Mobile:            false,
	}); err != nil {
		fmt.Printf(">> Notice: failed to set device metrics override (%dx%d): %v\n", width, height, err)
	}

	if isTransparent {
		if _, err := chromedp.Call(ctx, emulation.SetDefaultBackgroundColorOverride, emulation.SetDefaultBackgroundColorOverrideParams{
			Color: &cdp.RGBA{R: 0, G: 0, B: 0, A: 1e-6},
		}); err != nil {
			fmt.Printf(">> Notice: failed to set transparent background override: %v\n", err)
		}
	}

	// Wait for any embedded images or images to fully decode before starting frame capture (H-001)
	waitForImagesJS := `(async () => {
		const imgs = Array.from(document.querySelectorAll('image, img'));
		await Promise.all(imgs.map((img) => {
			if (img.complete) return Promise.resolve();
			if (typeof img.decode === 'function') return img.decode().catch(() => {});
			return new Promise((res) => { img.onload = img.onerror = res; });
		}));
		return true;
	})()`
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](waitForImagesJS)); err != nil {
		fmt.Printf(">> Notice: image pre-decode completed or bypassed: %v\n", err)
	}

	if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](cssOverrideJS)); err != nil {
		return fmt.Errorf("failed to inject css overrides: %w", err)
	}

	if isTransparent {
		_, _ = chromedp.Call(ctx, emulation.SetDefaultBackgroundColorOverride, emulation.SetDefaultBackgroundColorOverrideParams{
			Color: &cdp.RGBA{R: 0, G: 0, B: 0, A: 1e-6},
		})
	}

	if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](scrubberJS)); err != nil {
		return fmt.Errorf("failed to inject scrubber: %w", err)
	}

	fmt.Printf(">> Streaming %d frames at %d FPS (%dx%d) directly to FFmpeg pipe...\n", totalFrames, fps, width, height)

	for i := 0; i < totalFrames; i++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("render canceled: %w", err)
		}

		ms := float64(i) * (1000.0 / float64(fps))

		if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](fmt.Sprintf("setAnimTime(%f)", ms))); err != nil {
			return fmt.Errorf("failed scrubbing frame %d: %w", i, err)
		}

		if err := ctx.Err(); err != nil {
			return fmt.Errorf("render canceled: %w", err)
		}

		buf, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
		if err != nil {
			return fmt.Errorf("failed capturing frame %d: %w", i, err)
		}

		if _, err := frameWriter.Write(buf); err != nil {
			return fmt.Errorf("failed piping frame %d to ffmpeg: %w", i, err)
		}

		if onProgress != nil {
			onProgress(i+1, totalFrames, fmt.Sprintf("Streaming & encoding frame %d of %d", i+1, totalFrames))
		}
	}

	fmt.Println(">> Frame streaming complete.")
	return nil
}