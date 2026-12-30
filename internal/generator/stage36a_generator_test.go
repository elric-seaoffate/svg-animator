package generator

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage36A_D02_BuildStandaloneSVGSanitizesHostileInputs(t *testing.T) {
	opts := Options{
		Duration:     `1s;}</style><script>alert(1)</script>`,
		LoopMode:     `--><script>alert(2)</script><!--`,
		CameraMotion: `--><img src=x onerror=alert(3)>`,
		FrameStyle:   `walnut--><script>alert(4)</script>`,
	}

	svg := BuildStandaloneSVG(320, 180, "image/png", `"/><script>alert(5)</script><image x="`, opts)
	lower := strings.ToLower(svg)
	if strings.Contains(lower, "<script") || strings.Contains(lower, "onerror=") {
		t.Fatalf("hostile input broke out of BuildStandaloneSVG: %s", svg)
	}
	if !strings.Contains(svg, "animation: animEffect 7.0s") {
		t.Fatalf("invalid duration was not replaced with safe default 7.0s: %s", svg)
	}

	widgetHTML := BuildStandaloneWidgetHTML("demo", 200, 100, `<svg></svg>`, `foo" onclick="alert(1)`)
	if strings.Contains(widgetHTML, `onclick="alert(1)"`) {
		t.Fatalf("BuildStandaloneWidgetHTML failed to escape instanceID: %s", widgetHTML)
	}
}

func TestStage36A_GeneratorRunSVGOutput(t *testing.T) {
	tmp := t.TempDir()
	inPath := filepath.Join(tmp, "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inPath, pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(tmp, "out")
	opts := Options{
		InputPath: inPath,
		OutputDir: outDir,
		Format:    "svg",
		Duration:  "5.0s",
	}
	if err := Run(opts); err != nil {
		t.Fatalf("generator.Run(svg) failed: %v", err)
	}
	outSVG, err := os.ReadFile(filepath.Join(outDir, "sample.svg"))
	if err != nil {
		t.Fatalf("expected output SVG file: %v", err)
	}
	if !strings.Contains(string(outSVG), "<svg") {
		t.Fatalf("output SVG missing <svg> root")
	}
}
