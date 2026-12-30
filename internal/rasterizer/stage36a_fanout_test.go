package rasterizer

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type failingWriteCloser struct {
	failAfter int
	writes    int
	closed    bool
}

func (f *failingWriteCloser) Write(p []byte) (int, error) {
	f.writes++
	if f.writes > f.failAfter {
		return 0, errors.New("broken pipe simulated")
	}
	return len(p), nil
}

func (f *failingWriteCloser) Close() error {
	f.closed = true
	return nil
}

func TestStage36A_D05_LimitedBufferCapsMemory(t *testing.T) {
	lb := newLimitedBuffer(1024)
	chunk := strings.Repeat("x", 512)
	for i := 0; i < 10; i++ {
		if n, err := lb.Write([]byte(chunk)); err != nil || n != len(chunk) {
			t.Fatalf("unexpected write error: n=%d err=%v", n, err)
		}
	}
	got := lb.String()
	if len(got) > 1100 {
		t.Fatalf("limitedBuffer exceeded cap: len=%d", len(got))
	}
	if !strings.Contains(got, "truncated") {
		t.Fatalf("expected truncation marker in limitedBuffer output")
	}
}

func TestStage36A_D04_FanOutDistributorEarlyFailureNoDeadlockOrRace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	badStdin := &failingWriteCloser{failAfter: 1}
	goodR, goodW := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, goodR) }()

	enc1 := &ffmpegPipeEncoder{name: "BadEnc", stdin: badStdin, stderr: newLimitedBuffer(1024)}
	enc2 := &ffmpegPipeEncoder{name: "GoodEnc", stdin: goodW, stderr: newLimitedBuffer(1024)}

	dist := newFanOutDistributor(ctx, []*ffmpegPipeEncoder{enc1, enc2})
	defer dist.Abort()

	var writeErr error
	for i := 0; i < 30; i++ {
		_, err := dist.Write([]byte("frame-bytes"))
		if err != nil {
			writeErr = err
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if writeErr == nil {
		t.Fatalf("expected early write error from failing encoder, got nil")
	}
	// Abort must complete promptly and idempotently without deadlock or double-close panic
	dist.Abort()
	dist.Abort()
}
