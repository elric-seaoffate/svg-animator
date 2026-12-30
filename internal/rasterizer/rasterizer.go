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
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
)

func ffmpegBin() string {
	p, _, _ := appruntime.ResolveFFmpegPath()
	return p
}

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

// limitedBuffer captures up to maxBytes of subprocess stderr/stdout to prevent unbounded RAM growth.
// When output exceeds maxBytes, it preserves the first half (header/errors) and last half (tail/progress)
// so FFmpeg ProbeAudioFile never loses the final time= line on verbose/long audio (ADV-B-13).
type limitedBuffer struct {
	mu        sync.Mutex
	head      bytes.Buffer
	tail      []byte
	maxBytes  int
	truncated bool
}

func newLimitedBuffer(maxBytes int) *limitedBuffer {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}
	return &limitedBuffer{maxBytes: maxBytes}
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	headCap := l.maxBytes / 2
	if headCap < 1 {
		headCap = l.maxBytes
	}
	tailCap := l.maxBytes - headCap

	if !l.truncated && l.head.Len()+len(p) <= l.maxBytes {
		_, _ = l.head.Write(p)
		return len(p), nil
	}
	if !l.truncated {
		// Transition from contiguous buffer to head+tail ring
		combined := append([]byte(nil), l.head.Bytes()...)
		combined = append(combined, p...)
		l.head.Reset()
		if len(combined) > headCap {
			_, _ = l.head.Write(combined[:headCap])
			rest := combined[headCap:]
			if len(rest) > tailCap {
				rest = rest[len(rest)-tailCap:]
			}
			l.tail = append(l.tail[:0], rest...)
		} else {
			_, _ = l.head.Write(combined)
		}
		l.truncated = true
		return len(p), nil
	}
	if tailCap > 0 {
		if len(p) >= tailCap {
			l.tail = append(l.tail[:0], p[len(p)-tailCap:]...)
		} else {
			l.tail = append(l.tail, p...)
			if len(l.tail) > tailCap {
				l.tail = append([]byte(nil), l.tail[len(l.tail)-tailCap:]...)
			}
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.truncated {
		return l.head.String() + fmt.Sprintf("\n... [output truncated at %d bytes] ...\n", l.maxBytes) + string(l.tail)
	}
	return l.head.String()
}

func runLimitedCombinedOutput(cmd *exec.Cmd, maxBytes int) ([]byte, error) {
	lb := newLimitedBuffer(maxBytes)
	cmd.Stdout = lb
	cmd.Stderr = lb
	err := cmd.Run()
	return []byte(lb.String()), err
}

// DetectSafeAudioDemuxer sniffs magic bytes and validates the audio file against an explicit
// safe FFmpeg demuxer allowlist so crafted HLS/M3U8/concat playlists cannot trigger local file
// reads via FFmpeg auto-detection (D-HIGH-02).
func DetectSafeAudioDemuxer(audioPath string) (string, error) {
	f, err := os.Open(audioPath)
	if err != nil {
		return "", fmt.Errorf("failed to open audio file: %w", err)
	}
	defer f.Close()
	hdr := make([]byte, 32)
	n, err := io.ReadFull(f, hdr)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", fmt.Errorf("failed to inspect audio header: %w", err)
	}
	hdr = hdr[:n]
	if len(hdr) < 4 {
		return "", fmt.Errorf("audio file is too small or empty")
	}
	// Explicitly block playlist/script text formats
	upperHead := strings.ToUpper(string(hdr))
	if strings.Contains(upperHead, "#EXTM3U") || strings.Contains(upperHead, "FFCONCAT") || strings.Contains(upperHead, "<?XML") {
		return "", fmt.Errorf("unsupported or unsafe playlist container")
	}

	ext := strings.ToLower(filepath.Ext(audioPath))
	// RIFF....WAVE
	if len(hdr) >= 12 && string(hdr[:4]) == "RIFF" && string(hdr[8:12]) == "WAVE" {
		return "wav", nil
	}
	// OggS
	if string(hdr[:4]) == "OggS" {
		return "ogg", nil
	}
	// fLaC
	if string(hdr[:4]) == "fLaC" {
		return "flac", nil
	}
	// ISO BMFF / MP4 / M4A (ftyp at offset 4)
	if len(hdr) >= 8 && string(hdr[4:8]) == "ftyp" {
		return "mov", nil
	}
	// ID3v2 tag (MP3 or AAC)
	if string(hdr[:3]) == "ID3" {
		if ext == ".aac" {
			return "aac", nil
		}
		return "mp3", nil
	}
	// Raw ADTS AAC syncword (0xFFF0 mask) vs MPEG Layer 3 syncword (0xFFE0 mask)
	if hdr[0] == 0xFF && (hdr[1]&0xE0) == 0xE0 {
		if ext == ".aac" && (hdr[1]&0xF6) == 0xF0 {
			return "aac", nil
		}
		return "mp3", nil
	}
	return "", fmt.Errorf("unrecognized or unsupported audio format (magic header rejected)")
}

// ProbeAudioFile runs a full FFmpeg null-sink decode to measure the true sample duration vs header duration.
func ProbeAudioFile(ctx context.Context, audioPath string) (AudioInspectResult, error) {
	var res AudioInspectResult
	demuxer, err := DetectSafeAudioDemuxer(audioPath)
	if err != nil {
		return res, err
	}

	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-protocol_whitelist", "file", "-f", demuxer, "-i", audioPath, "-f", "null", "-")
	appruntime.ConfigureSubprocess(cmd)
	outBytes, err := runLimitedCombinedOutput(cmd, 256*1024)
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
	demuxer, err := DetectSafeAudioDemuxer(inPath)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	args := []string{"-y", "-protocol_whitelist", "file", "-f", demuxer, "-i", inPath, "-vn"}
	if ext == ".mp3" {
		args = append(args, "-c:a", "libmp3lame", "-q:a", "2", "-write_xing", "1")
	} else {
		args = append(args, "-c:a", "copy")
	}
	args = append(args, "-fs", "67108864", outPath)

	cmd := exec.CommandContext(ctx, ffmpegBin(), args...)
	appruntime.ConfigureSubprocess(cmd)
	if out, err := runLimitedCombinedOutput(cmd, 64*1024); err != nil {
		return fmt.Errorf("ffmpeg audio fix failed: %v\nOutput: %s", err, string(out))
	}
	return nil
}

// normalizeAudioToWAV pre-decodes any uploaded audio into a clean 48kHz stereo PCM WAV so corrupt VBR headers never affect muxing.
func normalizeAudioToWAV(ctx context.Context, rawAudioPath, cleanWavPath string) error {
	demuxer, err := DetectSafeAudioDemuxer(rawAudioPath)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-y", "-protocol_whitelist", "file", "-f", demuxer, "-i", rawAudioPath, "-vn", "-acodec", "pcm_s16le", "-ar", "48000", "-ac", "2", "-fs", "268435456", cleanWavPath)
	appruntime.ConfigureSubprocess(cmd)
	if out, err := runLimitedCombinedOutput(cmd, 64*1024); err != nil {
		return fmt.Errorf("audio normalization failed: %v\nOutput: %s", err, string(out))
	}
	return nil
}

type ffmpegPipeEncoder struct {
	name     string
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stderr   *limitedBuffer
	waitOnce sync.Once
	waitErr  error
	closeMu  sync.Mutex
	closed   bool
}

func startFFmpegPipe(ctx context.Context, name string, args []string) (*ffmpegPipeEncoder, error) {
	cmd := exec.CommandContext(ctx, ffmpegBin(), args...)
	appruntime.ConfigureSubprocess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to open ffmpeg stdin pipe for %s: %w", name, err)
	}
	enc := &ffmpegPipeEncoder{
		name:   name,
		cmd:    cmd,
		stdin:  stdin,
		stderr: newLimitedBuffer(64 * 1024),
	}
	cmd.Stderr = enc.stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("failed to start ffmpeg for %s: %w", name, err)
	}
	return enc, nil
}

func (e *ffmpegPipeEncoder) closeStdin() {
	e.closeMu.Lock()
	if !e.closed && e.stdin != nil {
		e.closed = true
		_ = e.stdin.Close()
	}
	e.closeMu.Unlock()
}

func (e *ffmpegPipeEncoder) wait() error {
	e.waitOnce.Do(func() {
		if e.cmd != nil {
			e.waitErr = e.cmd.Wait()
		}
	})
	return e.waitErr
}

func (e *ffmpegPipeEncoder) finish() error {
	e.closeStdin()
	if err := e.wait(); err != nil {
		return fmt.Errorf("ffmpeg %s encode failed: %v\nOutput: %s", e.name, err, e.stderr.String())
	}
	return nil
}

func (e *ffmpegPipeEncoder) abort() {
	e.closeStdin()
	e.waitOnce.Do(func() {
		if e.cmd != nil {
			if e.cmd.Process != nil {
				_ = e.cmd.Process.Kill()
			}
			e.waitErr = e.cmd.Wait()
		}
	})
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
	return append(args, "-fs", "268435456", outPath)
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
	return append(args, "-fs", "268435456", outPath)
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
		demuxer, err := DetectSafeAudioDemuxer(effectiveAudioPath)
		if err != nil {
			demuxer = "wav"
		}
		if audioFit == "" || audioFit == "loop" {
			args = append(args, "-stream_loop", "-1", "-protocol_whitelist", "file", "-f", demuxer, "-i", effectiveAudioPath)
		} else {
			args = append(args, "-protocol_whitelist", "file", "-f", demuxer, "-i", effectiveAudioPath)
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

	return append(args, "-fs", "268435456", outPath)
}

func isSafeRasterizerDataURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "data:") {
		return false
	}
	for _, prefix := range []string{
		"data:image/png",
		"data:image/jpeg",
		"data:image/jpg",
		"data:image/gif",
		"data:image/webp",
		"data:image/avif",
		"data:image/svg+xml",
	} {
		if strings.HasPrefix(lower, prefix) && len(lower) > len(prefix) {
			next := lower[len(prefix)]
			if next == ';' || next == ',' {
				return true
			}
		}
	}
	return false
}

// Export preserves backward compatibility for headless CLI invocations.
func Export(htmlPath, outPath, format string, durationSecs float64, fps int, loopMode string, dims ...int) error {
	return ExportContext(context.Background(), htmlPath, outPath, format, durationSecs, fps, loopMode, "", "loop", nil, dims...)
}

// ExportContext streams frames directly from Headless Chrome into FFmpeg via RAM pipe (0 MB disk usage for frames),
// or writes a single-frame PNG directly from Headless Chrome when format == "png".
func ExportContext(ctx context.Context, htmlPath, outPath, format string, durationSecs float64, fps int, loopMode, audioPath, audioFit string, onProgress ProgressFunc, dims ...int) error {
	switch format {
	case "png":
		width, height, _, _, _ := normalizeParams(1.0, 1, "once", dims...)
		f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return fmt.Errorf("creating png output: %w", err)
		}
		if err := streamFramesToWriter(ctx, htmlPath, f, 1.0, 1, width, height, onProgress); err != nil {
			_ = f.Close()
			_ = os.Remove(outPath)
			return fmt.Errorf("png frame capture failed: %w", err)
		}
		return f.Close()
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
	enc   *ffmpegPipeEncoder
	ch    chan []byte
	errMu sync.Mutex
	err   error
	wg    sync.WaitGroup
}

func (w *encoderWorker) setErr(err error) {
	w.errMu.Lock()
	if w.err == nil {
		w.err = err
	}
	w.errMu.Unlock()
}

func (w *encoderWorker) getErr() error {
	w.errMu.Lock()
	defer w.errMu.Unlock()
	return w.err
}

type fanOutDistributor struct {
	workers     []*encoderWorker
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	closed      bool
	closeChOnce sync.Once
}

func newFanOutDistributor(ctx context.Context, encoders []*ffmpegPipeEncoder) *fanOutDistributor {
	distCtx, cancel := context.WithCancel(ctx)
	d := &fanOutDistributor{
		ctx:    distCtx,
		cancel: cancel,
	}
	for _, enc := range encoders {
		w := &encoderWorker{
			enc: enc,
			ch:  make(chan []byte, 8),
		}
		w.wg.Add(1)
		go func(worker *encoderWorker) {
			defer worker.wg.Done()
			defer worker.enc.closeStdin()
			for {
				select {
				case <-distCtx.Done():
					return
				case frame, ok := <-worker.ch:
					if !ok {
						return
					}
					if _, err := worker.enc.stdin.Write(frame); err != nil {
						worker.setErr(fmt.Errorf("write error on %s: %w", worker.enc.name, err))
						cancel()
						return
					}
				}
			}
		}(w)
		d.workers = append(d.workers, w)
	}
	return d
}

func (d *fanOutDistributor) firstWorkerErr() error {
	for _, w := range d.workers {
		if err := w.getErr(); err != nil {
			return err
		}
	}
	return nil
}

func (d *fanOutDistributor) closeChannels() {
	d.mu.Lock()
	d.closed = true
	d.closeChOnce.Do(func() {
		for _, w := range d.workers {
			close(w.ch)
		}
	})
	d.mu.Unlock()
}

func (d *fanOutDistributor) Write(frame []byte) (int, error) {
	if err := d.firstWorkerErr(); err != nil {
		return 0, err
	}
	frameCopy := make([]byte, len(frame))
	copy(frameCopy, frame)

	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		if err := d.firstWorkerErr(); err != nil {
			return 0, err
		}
		return 0, context.Canceled
	}
	for _, w := range d.workers {
		select {
		case <-d.ctx.Done():
			d.mu.Unlock()
			if err := d.firstWorkerErr(); err != nil {
				return 0, err
			}
			return 0, d.ctx.Err()
		case w.ch <- frameCopy:
		}
	}
	d.mu.Unlock()
	return len(frame), nil
}

// Abort kills stalled encoder subprocesses BEFORE waiting for worker goroutines so a worker
// blocked inside kernel stdin.Write() on a full OS pipe always unblocks promptly (ADV-B-01).
func (d *fanOutDistributor) Abort() {
	d.cancel()
	for _, w := range d.workers {
		w.enc.abort()
	}
	d.closeChannels()
	for _, w := range d.workers {
		w.wg.Wait()
	}
}

func (d *fanOutDistributor) Finish() error {
	d.closeChannels()
	for _, w := range d.workers {
		w.wg.Wait()
	}
	d.cancel()

	// If any worker errored while draining, abort ALL encoders cleanly so no sibling stalls or leaves truncated output.
	if firstErr := d.firstWorkerErr(); firstErr != nil {
		for _, w := range d.workers {
			w.enc.abort()
		}
		return firstErr
	}

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errList []error

	for _, w := range d.workers {
		wg.Add(1)
		go func(worker *encoderWorker) {
			defer wg.Done()
			if err := worker.enc.wait(); err != nil {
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
		// Always clean up temporary normalized WAV even if normalizeAudioToWAV fails mid-write (ADV-B-01 / D-MED-03)
		defer os.Remove(cleanWav)
		if err := normalizeAudioToWAV(ctx, audioPath, cleanWav); err == nil {
			effectiveAudioPath = cleanWav
		} else {
			if _, dErr := DetectSafeAudioDemuxer(audioPath); dErr != nil {
				return fmt.Errorf("invalid audio input: %w", dErr)
			}
			effectiveAudioPath = audioPath
		}
	}

	// Shared cancellable context so cancelling the distributor immediately terminates every FFmpeg pipe (ADV-B-01).
	pipeCtx, cancelPipes := context.WithCancel(ctx)
	defer cancelPipes()

	var encoders []*ffmpegPipeEncoder

	abortAll := func() {
		cancelPipes()
		for _, enc := range encoders {
			enc.abort()
		}
	}
	removePartialOutputs := func() {
		for _, p := range []string{webpOutPath, apngOutPath, mp4OutPath} {
			if p != "" {
				_ = os.Remove(p)
			}
		}
	}

	if webpOutPath != "" {
		enc, err := startFFmpegPipe(pipeCtx, "WebP", buildWebPPipeArgs(webpOutPath, fps, loopMode))
		if err != nil {
			abortAll()
			removePartialOutputs()
			return err
		}
		encoders = append(encoders, enc)
	}

	if apngOutPath != "" {
		enc, err := startFFmpegPipe(pipeCtx, "APNG", buildAPNGPipeArgs(apngOutPath, fps, loopMode))
		if err != nil {
			abortAll()
			removePartialOutputs()
			return err
		}
		encoders = append(encoders, enc)
	}

	if mp4OutPath != "" {
		enc, err := startFFmpegPipe(pipeCtx, "MP4", buildMP4PipeArgs(mp4OutPath, fps, captureDuration, effectiveAudioPath, audioFit))
		if err != nil {
			abortAll()
			removePartialOutputs()
			return err
		}
		encoders = append(encoders, enc)
	}

	distributor := newFanOutDistributor(pipeCtx, encoders)
	finished := false
	defer func() {
		if !finished {
			cancelPipes()
			distributor.Abort()
			removePartialOutputs()
		}
	}()

	if err := streamFramesToWriter(pipeCtx, htmlPath, distributor, captureDuration, fps, width, height, onProgress); err != nil {
		return fmt.Errorf("frame capture failed: %w", err)
	}

	if onProgress != nil {
		onProgress(totalFrames, totalFrames, "Finalizing video container & audio streams...")
	}

	if err := distributor.Finish(); err != nil {
		return err
	}

	finished = true
	return nil
}

func normalizeParams(durationSecs float64, fps int, loopMode string, dims ...int) (int, int, int, float64, int) {
	width := 1920
	height := 1080
	if len(dims) >= 2 && dims[0] > 0 && dims[1] > 0 {
		width = dims[0]
		height = dims[1]
	}
	// Exact user-requested pixel dimensions (including odd widths/heights such as 120x25)
	// are preserved for PNG, APNG, and Animated WebP. H.264 yuv420p MP4 macroblock alignment
	// is handled strictly inside buildMP4PipeArgs via -vf pad=ceil(iw/2)*2:ceil(ih/2)*2.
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

		function computeCameraTransformWithBounds(w, h, zx, zy, zz, rollDeg, clampToCanvas) {
			const cw = Number(w) > 0 ? Number(w) : 1280;
			const ch = Number(h) > 0 ? Number(h) : 720;
			const rawZoom = Number(zz) > 0 ? Number(zz) : 1.0;
			const safeZoom = clampToCanvas ? Math.max(1.0, rawZoom) : Math.max(0.1, rawZoom);
			const vw = cw / safeZoom;
			const vh = ch / safeZoom;
			let cx = ((zx !== undefined && zx !== null ? Number(zx) : 50) / 100.0) * cw;
			let cy = ((zy !== undefined && zy !== null ? Number(zy) : 50) / 100.0) * ch;
			const roll = Number(rollDeg) || 0;
			const rad = roll * (Math.PI / 180.0);
			const cosR = Math.cos(rad);
			const sinR = Math.sin(rad);

			if (clampToCanvas) {
				if (Math.abs(roll) <= 0.001) {
					let vx = cx - (vw / 2.0);
					let vy = cy - (vh / 2.0);
					if (vx < 0) vx = 0;
					if (vy < 0) vy = 0;
					if (vx + vw > cw) vx = cw - vw;
					if (vy + vh > ch) vy = ch - vh;
					const tx = -vx * safeZoom;
					const ty = -vy * safeZoom;
					return {
						translateX: tx,
						translateY: ty,
						scale: safeZoom,
						roll: 0,
						transform: 'translate3d(' + tx.toFixed(3) + 'px, ' + ty.toFixed(3) + 'px, 0px) scale(' + safeZoom.toFixed(4) + ')'
					};
				}
				const hx = (vw * 0.5) * Math.abs(cosR) + (vh * 0.5) * Math.abs(sinR);
				const hy = (vw * 0.5) * Math.abs(sinR) + (vh * 0.5) * Math.abs(cosR);
				if (2.0 * hx <= cw) cx = Math.max(hx, Math.min(cw - hx, cx));
				else cx = cw * 0.5;
				if (2.0 * hy <= ch) cy = Math.max(hy, Math.min(ch - hy, cy));
				else cy = ch * 0.5;
			}

			const tx = (cw * 0.5) - safeZoom * (cx * cosR - cy * sinR);
			const ty = (ch * 0.5) - safeZoom * (cx * sinR + cy * cosR);
			const rotStr = Math.abs(roll) > 0.001 ? ' rotateZ(' + roll.toFixed(3) + 'deg)' : '';
			return {
				translateX: tx,
				translateY: ty,
				scale: safeZoom,
				roll: roll,
				transform: 'translate3d(' + tx.toFixed(3) + 'px, ' + ty.toFixed(3) + 'px, 0px)' + rotStr + ' scale(' + safeZoom.toFixed(4) + ')'
			};
		}

		function projectScenePointToViewport(xPct, yPct, cw, ch, cs) {
			const sx = ((Number(xPct) || 0) / 100.0) * cw;
			const sy = ((Number(yPct) || 0) / 100.0) * ch;
			const z = (cs && Number(cs.scale) > 0) ? Number(cs.scale) : 1.0;
			const roll = (cs && Number(cs.roll)) || 0;
			const rad = roll * (Math.PI / 180.0);
			const cosR = Math.cos(rad);
			const sinR = Math.sin(rad);
			const tx = (cs && Number(cs.translateX)) || 0;
			const ty = (cs && Number(cs.translateY)) || 0;
			const screenX = tx + z * (sx * cosR - sy * sinR);
			const screenY = ty + z * (sx * sinR + sy * cosR);
			return { x: (screenX / cw) * 100.0, y: (screenY / ch) * 100.0 };
		}

		function evaluateCameraPhaseAtTime(c, timeSec) {
			const delay = Math.max(0, Number(c.startDelay) || 0);
			if (timeSec < delay) return { u: 0, rawProgress: 0, isHolding: true };
			const elapsed = timeSec - delay;
			const dur = Math.max(0.1, Number(c.camDuration) || Number(c.duration) || 7.0);
			const h0 = Math.max(0, Number(c.holdStart) || 0);
			const h1 = Math.max(0, Number(c.holdEnd) || 0);
			const loopMode = String(c.camLoop || c.loop || 'once').toLowerCase().trim() || 'once';

			function applyEase(p) {
				const clamped = Math.max(0, Math.min(1, p));
				if (c.easing) return evaluateOpticalEasing(c.easing, clamped);
				if (c.motion === 'whip-pan') return evaluateOpticalEasing('whip', clamped);
				if (c.motion === 'ken-burns') {
					if (loopMode === 'pingpong') return solveCubicBezier(0.42, 0, 0.58, 1, clamped);
					return solveCubicBezier(0.37, 0, 0.63, 1, clamped);
				}
				return evaluateOpticalEasing('ease-in-out', clamped);
			}

			if (loopMode === 'pingpong') {
				if (h0 === 0 && h1 === 0) {
					const cycles = Math.floor(elapsed / dur);
					const rem = Math.max(0, Math.min(1, (elapsed - cycles * dur) / dur));
					const rawP = (cycles % 2 === 1) ? (1.0 - rem) : rem;
					return { u: applyEase(rawP), rawProgress: rawP, isHolding: false };
				}
				const totalCycle = h0 + dur + h1 + dur;
				const rem = elapsed % totalCycle;
				if (rem <= h0) return { u: 0, rawProgress: 0, isHolding: true };
				if (rem < h0 + dur) { const rawP = (rem - h0) / dur; return { u: applyEase(rawP), rawProgress: rawP, isHolding: false }; }
				if (rem <= h0 + dur + h1) return { u: 1, rawProgress: 1, isHolding: true };
				const rev = Math.max(0, Math.min(1, (rem - (h0 + dur + h1)) / dur));
				return { u: 1.0 - applyEase(rev), rawProgress: 1.0 - rev, isHolding: false };
			}
			if (loopMode === 'loop') {
				const passSpan = h0 + dur + h1;
				const rem = elapsed % passSpan;
				if (rem <= h0) return { u: 0, rawProgress: 0, isHolding: true };
				if (rem < h0 + dur) { const rawP = (rem - h0) / dur; return { u: applyEase(rawP), rawProgress: rawP, isHolding: false }; }
				return { u: 1, rawProgress: 1, isHolding: h1 > 0 };
			}
			if (elapsed < h0 || (h0 > 0 && elapsed <= h0)) return { u: 0, rawProgress: 0, isHolding: true };
			if (elapsed < h0 + dur) { const rawP = (elapsed - h0) / dur; return { u: applyEase(rawP), rawProgress: rawP, isHolding: false }; }
			return { u: 1, rawProgress: 1, isHolding: true };
		}

		function evaluateCameraShakeAtTime(c, timeSec, rawProgress, isHolding) {
			let amp = Number(c.shakeIntensity) || 0;
			if (amp <= 0 && c.motion === 'camera-shake') amp = 1.2;
			if (amp <= 0) return { dx: 0, dy: 0, dRoll: 0 };
			const delay = Math.max(0, Number(c.startDelay) || 0);
			if (timeSec < delay) return { dx: 0, dy: 0, dRoll: 0 };
			let freq = Number(c.shakeFreq) > 0 ? Number(c.shakeFreq) : 8.0;
			freq = Math.max(0.5, Math.min(30.0, freq));
			let envGain = 1.0;
			const env = String(c.shakeEnvelope || 'continuous').toLowerCase().trim();
			if (env === 'decay') {
				if (isHolding && rawProgress >= 1.0) return { dx: 0, dy: 0, dRoll: 0 };
				envGain = Math.pow(Math.max(0, 1.0 - rawProgress), 1.8);
			} else if (env === 'peak') {
				if (isHolding) return { dx: 0, dy: 0, dRoll: 0 };
				envGain = Math.sin(Math.max(0, Math.min(1, rawProgress)) * Math.PI);
			}
			if (envGain <= 1e-4) return { dx: 0, dy: 0, dRoll: 0 };
			const t = (timeSec - delay) * freq * 2.0 * Math.PI;
			const nx = 0.55 * Math.sin(t) + 0.30 * Math.sin(t * 1.73205 + 1.1) + 0.15 * Math.cos(t * 2.64575 + 2.3);
			const ny = 0.55 * Math.cos(t * 1.14142 + 0.7) + 0.30 * Math.sin(t * 1.93185 + 3.1) + 0.15 * Math.sin(t * 2.82843 + 0.4);
			const nr = 0.60 * Math.sin(t * 0.86602 + 1.9) + 0.40 * Math.cos(t * 1.61803 + 0.5);
			return { dx: amp * envGain * nx, dy: amp * envGain * ny, dRoll: (amp * 0.45) * envGain * nr };
		}

		function evaluateCameraCoreAtTime(c, timeSec, cw, ch) {
			const clamp = c.clampToCanvas !== false;
			const sz = Number(c.startZoom) > 0 ? Number(c.startZoom) : 1.0;
			const ez = Number(c.endZoom) > 0 ? Number(c.endZoom) : sz;
			const sx = c.startX !== undefined ? Number(c.startX) : 50;
			const sy = c.startY !== undefined ? Number(c.startY) : 50;
			const ex = c.endX !== undefined ? Number(c.endX) : sx;
			const ey = c.endY !== undefined ? Number(c.endY) : sy;

			if (c.motion === 'multi-stop') {
				const stops = Array.isArray(c.stops) ? c.stops : [];
				if (stops.length === 0) {
					const tf0 = computeCameraTransformWithBounds(cw, ch, sx, sy, sz, Number(c.startRoll) || 0, clamp);
					return { motion: c.motion, progress: 0, rawProgress: 0, focalX: sx, focalY: sy, scale: tf0.scale, roll: tf0.roll, translateX: tf0.translateX, translateY: tf0.translateY, rotateX: 0, rotateY: 0, transform: tf0.transform, stage3d: '', isHolding: true };
				}
				const s0 = stops[0];
				const delay = Math.max(0, Number(c.startDelay) || 0);
				if (stops.length === 1 || timeSec < delay) {
					const tf0 = computeCameraTransformWithBounds(cw, ch, Number(s0.x) || 50, Number(s0.y) || 50, Number(s0.zoom) || 1, Number(s0.roll) || 0, clamp);
					return { motion: c.motion, progress: 0, rawProgress: 0, focalX: Number(s0.x) || 50, focalY: Number(s0.y) || 50, scale: tf0.scale, roll: tf0.roll, translateX: tf0.translateX, translateY: tf0.translateY, rotateX: 0, rotateY: 0, transform: tf0.transform, stage3d: '', isHolding: true };
				}
				const elapsed = timeSec - delay;
				const h0 = Math.max(0, Number(s0.holdDur) || 0);
				let totalForward = h0;
				for (let i = 1; i < stops.length; i++) {
					totalForward += (Number(stops[i].travelDur) > 0 ? Number(stops[i].travelDur) : 1.5) + Math.max(0, Number(stops[i].holdDur) || 0);
				}
				const loopMode = String(c.camLoop || c.loop || 'once').toLowerCase().trim() || 'once';
				let localSec = elapsed;
				let isEndHold = false;
				if (loopMode === 'pingpong') {
					const cyc = totalForward * 2.0;
					const rem = elapsed % cyc;
					localSec = rem <= totalForward ? rem : (cyc - rem);
				} else if (loopMode === 'loop') {
					localSec = elapsed % totalForward;
				} else if (elapsed >= totalForward) {
					localSec = totalForward;
					isEndHold = true;
				}
				const rawProgress = totalForward > 0 ? Math.max(0, Math.min(1, localSec / totalForward)) : 0;
				let zx = Number(s0.x) || 50, zy = Number(s0.y) || 50, zz = Number(s0.zoom) || 1, roll = Number(s0.roll) || 0;
				let u = 0, holding = true;
				if (isEndHold) {
					const last = stops[stops.length - 1];
					zx = Number(last.x) || 50; zy = Number(last.y) || 50; zz = Number(last.zoom) || 1; roll = Number(last.roll) || 0;
					u = 1; holding = true;
				} else if (!(localSec <= h0 && h0 > 0)) {
					const n = stops.length;
					const tx = new Array(n).fill(0);
					const ty = new Array(n).fill(0);
					for (let i = 1; i < n - 1; i++) {
						if (Number(stops[i].holdDur) > 0) continue;
						const p0x = Number(stops[i - 1].x) || 0, p0y = Number(stops[i - 1].y) || 0;
						const p1x = Number(stops[i].x) || 0, p1y = Number(stops[i].y) || 0;
						const p2x = Number(stops[i + 1].x) || 0, p2y = Number(stops[i + 1].y) || 0;
						const d01 = Math.pow(Math.hypot(p1x - p0x, p1y - p0y), 0.5);
						const d12 = Math.pow(Math.hypot(p2x - p1x, p2y - p1y), 0.5);
						if (d01 < 1e-4 || d12 < 1e-4) {
							tx[i] = 0.5 * (p2x - p0x); ty[i] = 0.5 * (p2y - p0y);
						} else {
							const w0 = d12 / (d01 * (d01 + d12));
							const w2 = d01 / (d12 * (d01 + d12));
							tx[i] = (w0 * (p1x - p0x) + w2 * (p2x - p1x)) * d12;
							ty[i] = (w0 * (p1y - p0y) + w2 * (p2y - p1y)) * d12;
						}
					}
					let cursor = h0;
					for (let i = 1; i < n; i++) {
						const prev = stops[i - 1], curr = stops[i];
						const td = Number(curr.travelDur) > 0 ? Number(curr.travelDur) : 1.5;
						const hd = Math.max(0, Number(curr.holdDur) || 0);
						if (localSec < cursor + td) {
							const segP = Math.max(0, Math.min(1, (localSec - cursor) / td));
							u = evaluateOpticalEasing(curr.easing || c.easing || 'cinematic', segP);
							const u2 = u * u, u3 = u2 * u;
							const h00 = 2 * u3 - 3 * u2 + 1, h10 = u3 - 2 * u2 + u, h01 = -2 * u3 + 3 * u2, h11 = u3 - u2;
							zx = h00 * (Number(prev.x) || 0) + h10 * tx[i - 1] + h01 * (Number(curr.x) || 0) + h11 * tx[i];
							zy = h00 * (Number(prev.y) || 0) + h10 * ty[i - 1] + h01 * (Number(curr.y) || 0) + h11 * ty[i];
							const z0 = Math.max(0.1, Number(prev.zoom) || 1), z1 = Math.max(0.1, Number(curr.zoom) || 1);
							zz = z0 * Math.pow(z1 / z0, u);
							roll = (Number(prev.roll) || 0) + ((Number(curr.roll) || 0) - (Number(prev.roll) || 0)) * u;
							holding = false;
							break;
						}
						cursor += td;
						if (localSec <= cursor + hd) {
							zx = Number(curr.x) || 50; zy = Number(curr.y) || 50; zz = Number(curr.zoom) || 1; roll = Number(curr.roll) || 0;
							u = 1; holding = true;
							break;
						}
						cursor += hd;
					}
				}
				const sh = evaluateCameraShakeAtTime(c, timeSec, rawProgress, holding);
				zx += sh.dx; zy += sh.dy; roll += sh.dRoll;
				const tf = computeCameraTransformWithBounds(cw, ch, zx, zy, zz, roll, clamp);
				return { motion: c.motion, progress: u, rawProgress: rawProgress, focalX: zx, focalY: zy, scale: tf.scale, roll: roll, translateX: tf.translateX, translateY: tf.translateY, rotateX: 0, rotateY: 0, transform: tf.transform, stage3d: '', isHolding: holding };
			}

			if (['ken-burns', 'pan', 'whip-pan', 'push-in', 'pull-back', 'tracking', 'reveal', 'camera-roll'].indexOf(c.motion) !== -1) {
				const ph = evaluateCameraPhaseAtTime(c, timeSec);
				let endZ = ez;
				if ((c.motion === 'pan' || c.motion === 'whip-pan') && Math.abs(ez - 1.3) < 1e-6 && Math.abs(sz - 1.0) < 1e-6) {
					endZ = sz;
				}
				let zx = sx + (ex - sx) * ph.u;
				let zy = sy + (ey - sy) * ph.u;
				let zz;
				if (c.motion === 'ken-burns' && !c.easing && !(Number(c.startDelay) > 0) && !(Number(c.holdStart) > 0) && !(Number(c.holdEnd) > 0)) {
					zz = sz + (endZ - sz) * ph.u;
				} else {
					zz = Math.max(0.1, sz) * Math.pow(Math.max(0.1, endZ) / Math.max(0.1, sz), ph.u);
				}
				let roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * ph.u;
				const sh = evaluateCameraShakeAtTime(c, timeSec, ph.rawProgress, ph.isHolding);
				zx += sh.dx; zy += sh.dy; roll += sh.dRoll;
				const tf = computeCameraTransformWithBounds(cw, ch, zx, zy, zz, roll, clamp);
				return { motion: c.motion, progress: ph.u, rawProgress: ph.rawProgress, focalX: zx, focalY: zy, scale: tf.scale, roll: roll, translateX: tf.translateX, translateY: tf.translateY, rotateX: 0, rotateY: 0, transform: tf.transform, stage3d: '', isHolding: ph.isHolding };
			}

			if (c.motion === 'camera-shake') {
				const ph = evaluateCameraPhaseAtTime(c, timeSec);
				let zx = sx, zy = sy;
				if ((ex !== 0 || ey !== 0) && (ex !== sx || ey !== sy)) {
					zx = sx + (ex - sx) * ph.u; zy = sy + (ey - sy) * ph.u;
				}
				let roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * ph.u;
				const sh = evaluateCameraShakeAtTime(c, timeSec, ph.rawProgress, ph.isHolding);
				zx += sh.dx; zy += sh.dy; roll += sh.dRoll;
				const tf = computeCameraTransformWithBounds(cw, ch, zx, zy, sz, roll, clamp);
				const holding = ph.isHolding && String(c.shakeEnvelope || 'continuous').toLowerCase() !== 'continuous' && timeSec < (Number(c.startDelay) || 0);
				return { motion: c.motion, progress: ph.u, rawProgress: ph.rawProgress, focalX: zx, focalY: zy, scale: tf.scale, roll: roll, translateX: tf.translateX, translateY: tf.translateY, rotateX: 0, rotateY: 0, transform: tf.transform, stage3d: '', isHolding: holding };
			}

			if (c.motion === 'handheld-drift') {
				const sway = c.sway !== undefined ? Number(c.sway) : 1.4;
				const breatheRatio = (c.breathe !== undefined ? Number(c.breathe) : 1.8) / 100.0;
				const baseZoom = Math.max(1.06, sz > 1.0 ? sz : 1.1);
				const delay = Math.max(0, Number(c.startDelay) || 0);
				if (timeSec < delay) {
					const tf0 = computeCameraTransformWithBounds(cw, ch, sx, sy, baseZoom, 0, clamp);
					return { motion: c.motion, progress: 0, rawProgress: 0, focalX: sx, focalY: sy, scale: tf0.scale, roll: 0, translateX: tf0.translateX, translateY: tf0.translateY, rotateX: 0, rotateY: 0, transform: tf0.transform, stage3d: '', isHolding: true };
				}
				const ph = evaluateCameraPhaseAtTime(c, timeSec);
				const tNorm = ph.rawProgress;
				const kfs = [
					[0.000, 0.0, 0.0, 0.0, 0.0],
					[0.125, 0.50 * sway, -0.35 * sway, 0.35 * breatheRatio, 0.18],
					[0.250, 0.70 * sway, 0.15 * sway, 0.75 * breatheRatio, -0.12],
					[0.375, 0.25 * sway, 0.55 * sway, 0.45 * breatheRatio, -0.28],
					[0.500, -0.45 * sway, 0.30 * sway, 0.90 * breatheRatio, 0.15],
					[0.625, -0.65 * sway, -0.25 * sway, 0.50 * breatheRatio, 0.25],
					[0.750, -0.30 * sway, -0.55 * sway, 0.20 * breatheRatio, -0.18],
					[0.875, 0.20 * sway, -0.25 * sway, 0.10 * breatheRatio, -0.08],
					[1.000, 0.0, 0.0, 0.0, 0.0]
				];
				let prev = kfs[0], next = kfs[1];
				for (let i = 0; i < kfs.length - 1; i++) {
					if (tNorm >= kfs[i][0] && tNorm <= kfs[i + 1][0]) { prev = kfs[i]; next = kfs[i + 1]; break; }
				}
				const span = next[0] - prev[0];
				const segP = span > 0 ? (tNorm - prev[0]) / span : 0;
				const smoothP = segP * segP * (3.0 - 2.0 * segP);
				const curZx = sx + prev[1] + (next[1] - prev[1]) * smoothP;
				const curZy = sy + prev[2] + (next[2] - prev[2]) * smoothP;
				const curZz = baseZoom * (1.0 + prev[3] + (next[3] - prev[3]) * smoothP);
				const curRoll = prev[4] + (next[4] - prev[4]) * smoothP;
				const tf = computeCameraTransformWithBounds(cw, ch, curZx, curZy, curZz, curRoll, clamp);
				return { motion: c.motion, progress: tNorm, rawProgress: tNorm, focalX: curZx, focalY: curZy, scale: tf.scale, roll: curRoll, translateX: tf.translateX, translateY: tf.translateY, rotateX: 0, rotateY: 0, transform: tf.transform, stage3d: '', isHolding: ph.isHolding };
			}

			if (c.motion === 'perspective-tilt') {
				let pitch = Number(c.tiltX) || 0, yaw = Number(c.tiltY) || 0;
				let zx = sx, zy = sy, zz = sz, roll = Number(c.startRoll) || 0;
				let holding = true, u = 0, rawP = 0;
				if (String(c.mode || '').toLowerCase().trim() === 'animated') {
					const ph = evaluateCameraPhaseAtTime(c, timeSec);
					u = ph.u; rawP = ph.rawProgress; holding = ph.isHolding;
					const endPitch = c.endTiltX !== undefined ? Number(c.endTiltX) : pitch;
					const endYaw = c.endTiltY !== undefined ? Number(c.endTiltY) : yaw;
					pitch = pitch + (endPitch - pitch) * u;
					yaw = yaw + (endYaw - yaw) * u;
					zx = sx + (ex - sx) * u; zy = sy + (ey - sy) * u;
					zz = Math.max(0.1, sz) * Math.pow(Math.max(0.1, ez) / Math.max(0.1, sz), u);
					roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * u;
				}
				const tf = computeCameraTransformWithBounds(cw, ch, zx, zy, zz, roll, clamp);
				return {
					motion: c.motion, progress: u, rawProgress: rawP, focalX: zx, focalY: zy, scale: tf.scale, roll: roll,
					translateX: tf.translateX, translateY: tf.translateY, rotateX: pitch, rotateY: yaw, transform: tf.transform,
					stage3d: 'perspective(1000px) rotateX(' + pitch.toFixed(2) + 'deg) rotateY(' + yaw.toFixed(2) + 'deg)',
					isHolding: holding
				};
			}

			const tf = computeCameraTransformWithBounds(cw, ch, sx, sy, sz, Number(c.startRoll) || 0, clamp);
			return { motion: c.motion || 'static', progress: 0, rawProgress: 0, focalX: sx, focalY: sy, scale: tf.scale, roll: tf.roll, translateX: tf.translateX, translateY: tf.translateY, rotateX: 0, rotateY: 0, transform: tf.transform, stage3d: '', isHolding: true };
		}

		function evaluateCameraSceneAtTime(sec) {
			const camRig = document.querySelector('.camera-rig[data-sva-camera-config]');
			if (!camRig) return null;
			let c;
			try {
				c = JSON.parse(camRig.getAttribute('data-sva-camera-config') || '{}');
			} catch (_) {
				return null;
			}
			const cw = parseFloat(camRig.getAttribute('data-canvas-w')) || 1280;
			const ch = parseFloat(camRig.getAttribute('data-canvas-h')) || 720;
			const state = evaluateCameraCoreAtTime(c, sec, cw, ch);
			state.speedPxPerSec = 0;
			state.motionAngleDeg = 0;
			if (!state.isHolding && c.motion && c.motion !== 'static') {
				const delta = 1.0 / 120.0;
				const tPrev = Math.max(0, sec - delta);
				const tNext = sec + delta;
				const dt = tNext - tPrev;
				if (dt > 1e-6) {
					const prev = evaluateCameraCoreAtTime(c, tPrev, cw, ch);
					const next = evaluateCameraCoreAtTime(c, tNext, cw, ch);
					let vx = (next.translateX - prev.translateX) / dt;
					let vy = (next.translateY - prev.translateY) / dt;
					if (c.motion === 'perspective-tilt') {
						vx += ((next.rotateY - prev.rotateY) / dt) * (cw / 45.0);
						vy -= ((next.rotateX - prev.rotateX) / dt) * (ch / 45.0);
					}
					const speed = Math.hypot(vx, vy);
					state.speedPxPerSec = speed;
					state.motionAngleDeg = speed > 0.5 ? (Math.atan2(vy, vx) * (180.0 / Math.PI)) : 0;
				}
			}
			if (state.transform) {
				camRig.style.animation = 'none';
				camRig.style.transform = state.transform;
			}
			const camStage = document.querySelector('#cameraStage3D') || document.querySelector('.camera-stage-3d');
			if (camStage) {
				camStage.style.animation = 'none';
				camStage.style.transform = state.stage3d || '';
			}
			return { cam: c, state: state, cw: cw, ch: ch };
		}

		function evaluateOpticalSceneAtTime(sec, camEval) {
			const optRoot = document.querySelector('#opt-filter-root[data-sva-optical-config]');
			if (!optRoot) return;
			let rawOpt;
			try {
				rawOpt = JSON.parse(optRoot.getAttribute('data-sva-optical-config') || '{}');
			} catch (_) {
				return;
			}
			if (!rawOpt || !rawOpt.type || rawOpt.type === 'none') return;
			const opt = JSON.parse(JSON.stringify(rawOpt));

			document.querySelectorAll(
				'#opt-focus animate, #opt-ts-blur animate, #opt-mb-blur animate, #opt-mb-outer > animateTransform, #opt-mb-inner > animateTransform, #opt-vignette-grad animate, #opt-grade animate, #opt-chroma animate, #opt-bloom animate'
			).forEach(el => el.remove());

			let camDur = parseFloat(optRoot.getAttribute('data-cam-duration')) || 7.0;
			let camLoop = optRoot.getAttribute('data-cam-loop') || 'once';
			const w = parseFloat(optRoot.getAttribute('data-canvas-w')) || 1280;
			const h = parseFloat(optRoot.getAttribute('data-canvas-h')) || 720;

			const coord = opt.coord || {};
			const c = (camEval && camEval.cam) || {};
			const cs = (camEval && camEval.state) || { focalX: 50, focalY: 50, scale: 1, roll: 0, translateX: 0, translateY: 0, speedPxPerSec: 0, motionAngleDeg: 0, isHolding: true };

			const syncTiming = String(coord.syncTiming || 'none').toLowerCase().trim();
			if (syncTiming === 'camera-move' && camEval) {
				opt.mode = 'animated';
				opt.startDelay = Number(c.startDelay) || 0;
				opt.focusDur = Number(c.camDuration) || camDur;
				opt.holdStart = Number(c.holdStart) || 0;
				opt.holdEnd = Number(c.holdEnd) || 0;
				if (c.camLoop) opt.optLoop = c.camLoop;
				if (c.easing) opt.easing = c.easing;
				else if (c.motion === 'whip-pan') opt.easing = 'whip';
			} else if (syncTiming === 'camera-stops' && camEval) {
				opt.mode = 'animated';
				opt.startDelay = Number(c.startDelay) || 0;
				if (c.motion === 'multi-stop' && Array.isArray(c.stops) && c.stops.length >= 2) {
					let totalFwd = Math.max(0, Number(c.stops[0].holdDur) || 0);
					for (let i = 1; i < c.stops.length; i++) {
						totalFwd += (Number(c.stops[i].travelDur) > 0 ? Number(c.stops[i].travelDur) : 1.5) + Math.max(0, Number(c.stops[i].holdDur) || 0);
					}
					if (totalFwd > 0) opt.focusDur = totalFwd;
				}
			}

			const focalSpace = String(coord.focalSpace || 'viewport').toLowerCase().trim();
			if (focalSpace === 'scene' && camEval) {
				if (opt.type === 'focus-pull') {
					const p0 = projectScenePointToViewport(opt.focusPosX != null ? opt.focusPosX : 50, opt.focusPosY != null ? opt.focusPosY : 50, w, h, cs);
					const p1 = projectScenePointToViewport(opt.focusEndPosX != null ? opt.focusEndPosX : (opt.focusPosX != null ? opt.focusPosX : 50), opt.focusEndPosY != null ? opt.focusEndPosY : (opt.focusPosY != null ? opt.focusPosY : 50), w, h, cs);
					opt.focusPosX = p0.x; opt.focusPosY = p0.y; opt.focusEndPosX = p1.x; opt.focusEndPosY = p1.y;
				} else if (opt.type === 'tilt-shift') {
					const p0 = projectScenePointToViewport(opt.tsPosX != null ? opt.tsPosX : 50, opt.tsPos != null ? opt.tsPos : 50, w, h, cs);
					const p1 = projectScenePointToViewport(opt.tsEndPosX != null ? opt.tsEndPosX : (opt.tsPosX != null ? opt.tsPosX : 50), opt.tsEndPos != null ? opt.tsEndPos : (opt.tsPos != null ? opt.tsPos : 50), w, h, cs);
					opt.tsPosX = p0.x; opt.tsPos = p0.y; opt.tsEndPosX = p1.x; opt.tsEndPos = p1.y;
				} else if (opt.type === 'vignette') {
					const p0 = projectScenePointToViewport(opt.vigX != null ? opt.vigX : 50, opt.vigY != null ? opt.vigY : 50, w, h, cs);
					const p1 = projectScenePointToViewport(opt.vigEndX != null ? opt.vigEndX : (opt.vigX != null ? opt.vigX : 50), opt.vigEndY != null ? opt.vigEndY : (opt.vigY != null ? opt.vigY : 50), w, h, cs);
					opt.vigX = p0.x; opt.vigY = p0.y; opt.vigEndX = p1.x; opt.vigEndY = p1.y;
				}
			} else if (focalSpace === 'camera-target' && camEval) {
				const vp = projectScenePointToViewport(cs.focalX != null ? cs.focalX : 50, cs.focalY != null ? cs.focalY : 50, w, h, cs);
				if (opt.type === 'focus-pull') {
					opt.focusPosX = vp.x; opt.focusPosY = vp.y; opt.focusEndPosX = vp.x; opt.focusEndPosY = vp.y;
					if (Array.isArray(opt.stops)) opt.stops.forEach(st => { st.posX = vp.x; st.posY = vp.y; });
				} else if (opt.type === 'tilt-shift') {
					opt.tsPosX = vp.x; opt.tsPos = vp.y; opt.tsEndPosX = vp.x; opt.tsEndPos = vp.y;
					if (Array.isArray(opt.stops)) opt.stops.forEach(st => { st.posX = vp.x; st.posY = vp.y; });
				} else if (opt.type === 'vignette') {
					opt.vigX = vp.x; opt.vigY = vp.y; opt.vigEndX = vp.x; opt.vigEndY = vp.y;
				}
			}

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
				if (coord.velocityLink && camEval) {
					const gain = Number(coord.velocityGain) > 0 ? Number(coord.velocityGain) : 1.0;
					const refDim = Math.max(320.0, Math.hypot(w, h));
					const normSpeed = (Number(cs.speedPxPerSec) || 0) / refDim;
					const isMoving = !cs.isHolding && (Number(cs.speedPxPerSec) || 0) >= 1.0;
					const peakBlur = Math.max(sb, eb) || 18.0;
					curInt = isMoving ? Math.min(50.0, normSpeed * peakBlur * gain * 1.35) : 0;
					if (coord.autoDirection && isMoving) curAng = Number(cs.motionAngleDeg) || 0;
				} else if (mode === 'animated') {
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
				if (coord.velocityLink && camEval) {
					const gain = Number(coord.velocityGain) > 0 ? Number(coord.velocityGain) : 1.0;
					const refDim = Math.max(320.0, Math.hypot(w, h));
					const normSpeed = (Number(cs.speedPxPerSec) || 0) / refDim;
					const isMoving = !cs.isHolding && (Number(cs.speedPxPerSec) || 0) >= 1.0;
					const peakOff = Math.max(so, eo) || 10.0;
					curOff = isMoving ? Math.min(40.0, normSpeed * peakOff * gain * 1.35) : 0;
					if (coord.autoDirection && isMoving) curAng = Number(cs.motionAngleDeg) || 0;
				} else if (mode === 'animated') {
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

		function evaluatePresentationAtTime(sec) {
			const deckScript = document.getElementById('sva-presentation-deck');
			if (!deckScript) return;
			let deck = null;
			try { deck = JSON.parse(deckScript.textContent || '{}'); } catch (_) { return; }
			if (!deck || !Array.isArray(deck.slides) || deck.slides.length === 0) return;

			const svg = document.querySelector('svg');
			if (!svg) return;
			const vb = (svg.getAttribute('viewBox') || '0 0 1280 720').trim().split(/[\s,]+/).map(Number);
			const cw = vb[2] || 1280;
			const ch = vb[3] || 720;

			const defHold = Number(deck.defaultHoldDur) > 0 ? Number(deck.defaultHoldDur) : 3.0;
			const sched = [];
			let cursor = 0;
			for (let i = 0; i < deck.slides.length; i++) {
				const sl = deck.slides[i];
				const tr = (i === 0 || sl.transitionType === 'cut') ? 0 : Math.max(0.1, Number(sl.transitionDur) || 1.2);
				const hd = Number(sl.holdDur) > 0 ? Number(sl.holdDur) : defHold;
				sched.push({ t0: cursor, t1: cursor + tr, h0: cursor + tr, h1: cursor + tr + hd, tr, hd });
				cursor += tr + hd;
			}
			let t = Math.max(0, sec);
			if (cursor > 0) {
				t = deck.loopDeck ? (t % cursor) : Math.min(t, cursor);
			}

			let activeIdx = sched.length - 1;
			for (let i = 0; i < sched.length; i++) {
				if (t < sched[i].h1 || i === sched.length - 1) { activeIdx = i; break; }
			}
			const prevIdx = activeIdx > 0 ? activeIdx - 1 : 0;
			const win = sched[activeIdx];
			const sl = deck.slides[activeIdx];
			const inTrans = activeIdx > 0 && win.tr > 0 && t < win.t1;
			const rawP = inTrans ? Math.max(0, Math.min(1, (t - win.t0) / win.tr)) : 1.0;

			const ease = (name, p) => {
				if (p <= 0) return 0;
				if (p >= 1) return 1;
				if (name === 'linear') return p;
				if (name === 'cinematic') return p < 0.5 ? 16*p*p*p*p*p : 1 - Math.pow(-2*p+2, 5)/2;
				if (name === 'whip') return p < 0.5 ? 4*p*p*p : 1 - Math.pow(-2*p+2, 3)/2;
				return p < 0.5 ? 2*p*p : 1 - Math.pow(-2*p+2, 2)/2;
			};
			const ep = ease(sl.transitionEasing || 'ease-in-out', rawP);

			const resolveSlideCam = (idx) => {
				const s = deck.slides[idx] || {};
				const c = s.resolvedCam || s.camera || {};
				return {
					x: Number(c.x !== undefined ? c.x : 50),
					y: Number(c.y !== undefined ? c.y : 50),
					zoom: Math.max(0.25, Number(c.zoom) || 1.0),
					roll: Number(c.roll) || 0
				};
			};
			const fromC = resolveSlideCam(prevIdx);
			const toC = resolveSlideCam(activeIdx);
			const cx = fromC.x + (toC.x - fromC.x) * ep;
			const cy = fromC.y + (toC.y - fromC.y) * ep;
			const cz = fromC.zoom + (toC.zoom - fromC.zoom) * ep;
			const cr = fromC.roll + (toC.roll - fromC.roll) * ep;

			const rig = svg.querySelector('.camera-rig') || svg.querySelector('#scene-world');
			if (rig) {
				let tx = (cw / 2) - ((cx / 100) * cw) * cz;
				let ty = (ch / 2) - ((cy / 100) * ch) * cz;
				let op = 1.0;
				if (inTrans) {
					if (sl.transitionType === 'crossfade') {
						op = rawP < 0.5 ? (1 - rawP * 1.4) : (0.3 + (rawP - 0.5) * 1.4);
					} else if (sl.transitionType === 'slide-left') {
						tx += (1 - ep) * cw * 0.35;
					} else if (sl.transitionType === 'slide-up') {
						ty += (1 - ep) * ch * 0.35;
					} else if (sl.transitionType === 'zoom-fade') {
						op = Math.max(0.25, rawP);
					}
				}
				const rotPart = Math.abs(cr) > 0.01 ? (' rotate(' + cr.toFixed(2) + ' ' + (cw/2).toFixed(1) + ' ' + (ch/2).toFixed(1) + ')') : '';
				rig.setAttribute('transform', 'translate(' + tx.toFixed(2) + ' ' + ty.toFixed(2) + ')' + rotPart + ' scale(' + cz.toFixed(4) + ')');
				rig.style.opacity = String(Math.max(0, Math.min(1, op)));
			}

			// Restore baseline visibility before applying active slide overrides
			if (!window.__svaPresBaseVis) {
				window.__svaPresBaseVis = new Map();
				svg.querySelectorAll('[data-semantic-target],[data-group-id],[data-node-id],[data-lite-id],[data-image-id],[data-flow-id],[data-glow-id],[data-ripple-id]').forEach(el => {
					window.__svaPresBaseVis.set(el, el.style.display || '');
				});
			}
			window.__svaPresBaseVis.forEach((origDisp, el) => { el.style.display = origDisp; });

			const findTargets = (canonId) => {
				if (!canonId) return [];
				const found = [];
				const esc = String(canonId).replace(/"/g, '');
				svg.querySelectorAll('[data-semantic-target="' + esc + '"], [data-group-id="' + esc + '"], [id="' + esc + '"]').forEach(e => found.push(e));
				return found;
			};
			(sl.hiddenTargets || []).forEach(tid => {
				findTargets(tid).forEach(el => { el.style.display = 'none'; });
			});
			(sl.revealedTargets || []).forEach(tid => {
				findTargets(tid).forEach(el => { el.style.display = ''; });
			});

			// Optional lower-third caption overlay in export
			let cap = document.getElementById('sva-pres-export-caption');
			if (deck.showCaptions && (sl.title || sl.notes)) {
				if (!cap) {
					cap = document.createElement('div');
					cap.id = 'sva-pres-export-caption';
					cap.style.cssText = 'position:fixed;left:24px;bottom:20px;max-width:72%;background:rgba(13,17,23,0.82);color:#f0f6fc;padding:10px 16px;border-radius:10px;border:1px solid rgba(88,166,255,0.45);font-family:system-ui,-apple-system,sans-serif;pointer-events:none;z-index:9999;';
					document.body.appendChild(cap);
				}
				cap.style.display = 'block';
				cap.textContent = (sl.title || '') + (sl.notes ? (' — ' + sl.notes) : '');
			} else if (cap) {
				cap.style.display = 'none';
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

			const camEval = evaluateCameraSceneAtTime(sec);
			evaluateOpticalSceneAtTime(sec, camEval);
			evaluatePresentationAtTime(sec);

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

	// TODO-RAST-001 fix: Chrome 155+ new headless Aura/Ozone window manager clamps or occludes
	// top-level browser windows below ~500x200 px, starving compositor BeginFrame scheduling after
	// frames 4-5 when --window-size=W,H is set directly to a compact viewport (e.g. 120x25, 240x64).
	// Allocate an unthrottled >=800x600 host window while sizing the actual layout viewport via
	// Emulation.setDeviceMetricsOverride(width, height, 1.0) and capturing an exact (0, 0, width, height)
	// Page.captureScreenshot clip so every output frame preserves exact user-requested pixel dimensions.
	winW := max(width+160, 800)
	winH := max(height+200, 600)
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-background-timer-throttling", true),
		chromedp.Flag("disable-backgrounding-occluded-windows", true),
		chromedp.Flag("disable-renderer-backgrounding", true),
		chromedp.Flag("disable-ipc-flooding-protection", true),
		chromedp.Flag("run-all-compositor-stages-before-draw", true),
		chromedp.Flag("window-size", fmt.Sprintf("%d,%d", winW, winH)),
	)
	if strings.TrimSpace(os.Getenv("SVG_ANIMATOR_SANDBOX")) != "1" {
		opts = append(opts, chromedp.Flag("no-sandbox", true))
	}
	if bPath, _ := appruntime.ResolveBrowserPath(); bPath != "" {
		opts = append(opts, chromedp.ExecPath(bPath))
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parentCtx, opts...)
	defer cancelAlloc()

	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	ctx, cancelTimeout := context.WithTimeout(ctx, 30*time.Minute)
	defer cancelTimeout()

	fileURL := appruntime.BuildFileURL(absPath)

	// Intercept and strictly block external network requests and unauthorized file reads
	events := chromedp.Events(ctx, fetch.RequestPaused)
	go func() {
		for ev, err := range events {
			if err != nil {
				return
			}
			reqURL := ev.Request.URL
			// Allow main document navigation to fileURL and safe inline image data URIs; block all SSRF,
			// external URLs, and active data:text/html or data:application/javascript URIs (ADV-A-13).
			if appruntime.MatchesFileURL(reqURL, fileURL) || isSafeRasterizerDataURL(reqURL) {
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
		return fmt.Errorf("failed to set device metrics override (%dx%d): %w", width, height, err)
	}

	if isTransparent {
		if _, err := chromedp.Call(ctx, emulation.SetDefaultBackgroundColorOverride, emulation.SetDefaultBackgroundColorOverrideParams{
			Color: &cdp.RGBA{R: 0, G: 0, B: 0, A: 1e-6},
		}); err != nil {
			fmt.Printf(">> Notice: failed to set transparent background override: %v\n", err)
		}
	}

	// Wait for embedded HTML <img> and SVG <image> elements to decode with a bounded timeout so already-loaded SVG images never hang (D-07)
	waitForImagesJS := `(async () => {
		const imgs = Array.from(document.querySelectorAll('image, img'));
		const withTimeout = (p, ms) => Promise.race([p, new Promise((res) => setTimeout(res, ms))]);
		await Promise.all(imgs.map((el) => withTimeout((async () => {
			if (el.tagName && el.tagName.toLowerCase() === 'img') {
				if (el.complete) return;
				if (typeof el.decode === 'function') { await el.decode().catch(() => {}); return; }
				await new Promise((res) => { el.addEventListener('load', res, { once: true }); el.addEventListener('error', res, { once: true }); });
				return;
			}
			const href = el.getAttribute('href') || el.getAttribute('xlink:href') || '';
			if (!href) return;
			const loader = new Image();
			loader.src = href;
			if (loader.complete) return;
			if (typeof loader.decode === 'function') { await loader.decode().catch(() => {}); return; }
			await new Promise((res) => { loader.onload = loader.onerror = res; });
		})(), 3000)));
		await new Promise((res) => requestAnimationFrame(() => requestAnimationFrame(res)));
		return true;
	})()`
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](waitForImagesJS, chromedp.EvalAwaitPromise)); err != nil {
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

		fromSurface := true
		beyondViewport := false
		shotRes, err := chromedp.Call(ctx, page.CaptureScreenshot, page.CaptureScreenshotParams{
			Format:                page.CaptureScreenshotFormatPng,
			FromSurface:           &fromSurface,
			CaptureBeyondViewport: &beyondViewport,
			Clip: &page.Viewport{
				X:      0,
				Y:      0,
				Width:  float64(width),
				Height: float64(height),
				Scale:  1.0,
			},
		})
		if err != nil {
			return fmt.Errorf("failed capturing frame %d: %w", i, err)
		}
		buf := shotRes.Data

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