package rasterizer

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStage36A1_ADV_B01_FanOutAbortKillsStalledConsumerWithoutDeadlock proves that
// fanOutDistributor.Abort() kills a stalled subprocess whose stdin pipe is full BEFORE
// waiting for worker goroutines, preventing the Stage 36A permanent deadlock.
func TestStage36A1_ADV_B01_FanOutAbortKillsStalledConsumerWithoutDeadlock(t *testing.T) {
	// Spawn a single subprocess (exec sleep 60, matching ffmpeg's single-process model) that opens stdin
	// and never reads from it so its 64 KiB OS pipe buffer fills completely.
	parentCtx := context.Background()
	cmd := exec.CommandContext(parentCtx, "sh", "-c", "exec sleep 60")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stderr := newLimitedBuffer(4096)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	enc := &ffmpegPipeEncoder{
		name:   "StalledEnc",
		cmd:    cmd,
		stdin:  stdin,
		stderr: stderr,
	}

	dist := newFanOutDistributor(parentCtx, []*ffmpegPipeEncoder{enc})

	// Push enough data (> 256 KiB) to saturate the 64 KiB pipe buffer so the worker blocks inside stdin.Write()
	bigFrame := make([]byte, 128*1024)
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for i := 0; i < 16; i++ {
			if _, wErr := dist.Write(bigFrame); wErr != nil {
				return
			}
		}
	}()
	// Give worker a moment to block on stdin.Write()
	time.Sleep(150 * time.Millisecond)

	abortDone := make(chan struct{})
	go func() {
		dist.Abort()
		close(abortDone)
	}()

	select {
	case <-abortDone:
		// Success! Abort killed the stalled subprocess and returned promptly without deadlocking.
	case <-time.After(4 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("fanOutDistributor.Abort() deadlocked waiting on stalled subprocess stdin.Write()")
	}
	<-writeDone
}

// TestStage36A1_D_HIGH02_DetectSafeAudioDemuxerBlocksHLSAndConcat proves that crafted M3U8/HLS
// or ffconcat files disguised with audio extensions are rejected before FFmpeg ever runs.
func TestStage36A1_D_HIGH02_DetectSafeAudioDemuxerBlocksHLSAndConcat(t *testing.T) {
	tmp := t.TempDir()
	hlsPath := filepath.Join(tmp, "evil.ogg")
	hlsPayload := "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:10\n#EXTINF:10.0,\nfile:///etc/passwd\n#EXT-X-ENDLIST\n"
	if err := os.WriteFile(hlsPath, []byte(hlsPayload), 0o600); err != nil {
		t.Fatal(err)
	}
	if demux, err := DetectSafeAudioDemuxer(hlsPath); err == nil {
		t.Fatalf("expected M3U8 playlist disguised as .ogg to be rejected, got demuxer=%q", demux)
	}

	concatPath := filepath.Join(tmp, "evil.mp3")
	if err := os.WriteFile(concatPath, []byte("ffconcat version 1.0\nfile '/etc/passwd'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if demux, err := DetectSafeAudioDemuxer(concatPath); err == nil {
		t.Fatalf("expected ffconcat file disguised as .mp3 to be rejected, got demuxer=%q", demux)
	}

	// Positive check: real RIFF WAVE header is allowed and pinned to "wav"
	wavPath := filepath.Join(tmp, "ok.wav")
	wavHdr := []byte{'R', 'I', 'F', 'F', 36, 0, 0, 0, 'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}
	if err := os.WriteFile(wavPath, wavHdr, 0o600); err != nil {
		t.Fatal(err)
	}
	if demux, err := DetectSafeAudioDemuxer(wavPath); err != nil || demux != "wav" {
		t.Fatalf("expected valid WAV to return demuxer='wav', got (%q, %v)", demux, err)
	}
}

// TestStage36A1_ADV_B13_LimitedBufferRetainsHeadAndTailForProbeAudio proves that long FFmpeg
// stderr output preserves both initial Duration: header and final time= progress line.
func TestStage36A1_ADV_B13_LimitedBufferRetainsHeadAndTailForProbeAudio(t *testing.T) {
	lb := newLimitedBuffer(1024)
	_, _ = lb.Write([]byte("  Duration: 00:01:23.45, start: 0.000000\n"))
	chunk := strings.Repeat("frame=123 size=456kB bitrate=128kbits/s\n", 100)
	_, _ = lb.Write([]byte(chunk))
	_, _ = lb.Write([]byte("size=N/A time=00:01:23.45 bitrate=N/A speed=100x\n"))

	out := lb.String()
	if !strings.Contains(out, "Duration: 00:01:23.45") {
		t.Fatalf("head Duration line lost in limitedBuffer")
	}
	if !strings.Contains(out, "time=00:01:23.45") {
		t.Fatalf("tail time= line lost in limitedBuffer")
	}
	if !strings.Contains(out, "1024 bytes") {
		t.Fatalf("truncation notice should report actual maxBytes (1024 bytes), got: %s", out)
	}
}

func TestStage36A1_ADV_A13_IsSafeRasterizerDataURL(t *testing.T) {
	if isSafeRasterizerDataURL("data:text/html,<script>alert(1)</script>") {
		t.Fatalf("data:text/html must be blocked")
	}
	if isSafeRasterizerDataURL("data:application/javascript,alert(1)") {
		t.Fatalf("data:application/javascript must be blocked")
	}
	if !isSafeRasterizerDataURL("data:image/png;base64,iVBORw0KGgo=") {
		t.Fatalf("data:image/png must be allowed")
	}
}
