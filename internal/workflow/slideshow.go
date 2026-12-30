package workflow

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/generator"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/rasterizer"
	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// Testable dependency resolvers (defaulting to internal/runtime cross-platform discovery).
var (
	resolveSlideshowFFmpeg  = appruntime.ResolveFFmpegPath
	resolveSlideshowBrowser = appruntime.ResolveBrowserPath
)

type kenBurnsPreset struct {
	StartZoom float64
	EndZoom   float64
	StartXPct float64
	EndXPct   float64
	StartYPct float64
	EndYPct   float64
}

var defaultKenBurnsPresets = []kenBurnsPreset{
	{StartZoom: 1.02, EndZoom: 1.18, StartXPct: 35, EndXPct: 65, StartYPct: 55, EndYPct: 42},
	{StartZoom: 1.18, EndZoom: 1.02, StartXPct: 65, EndXPct: 35, StartYPct: 45, EndYPct: 55},
	{StartZoom: 1.03, EndZoom: 1.19, StartXPct: 50, EndXPct: 50, StartYPct: 65, EndYPct: 35},
	{StartZoom: 1.17, EndZoom: 1.02, StartXPct: 35, EndXPct: 65, StartYPct: 40, EndYPct: 60},
	{StartZoom: 1.02, EndZoom: 1.17, StartXPct: 65, EndXPct: 35, StartYPct: 55, EndYPct: 42},
	{StartZoom: 1.18, EndZoom: 1.03, StartXPct: 50, EndXPct: 50, StartYPct: 35, EndYPct: 65},
}

// SlideshowSlidePlan describes one deterministic framed Ken Burns slide in a portable slideshow recipe.
type SlideshowSlidePlan struct {
	Index         int     `json:"index"`
	SourcePath    string  `json:"sourcePath"`
	Filename      string  `json:"filename"`
	SourceWidth   int     `json:"sourceWidth"`
	SourceHeight  int     `json:"sourceHeight"`
	TargetWidth   int     `json:"targetWidth"`
	TargetHeight  int     `json:"targetHeight"`
	FrameStyle    string  `json:"frameStyle"`
	SoloHoldSec   float64 `json:"soloHoldSec"`
	ClipFrames    int     `json:"clipFrames"`
	ClipSec       float64 `json:"clipSec"`
	StartZoom     float64 `json:"startZoom"`
	EndZoom       float64 `json:"endZoom"`
	StartX        float64 `json:"startX"`
	EndX          float64 `json:"endX"`
	StartY        float64 `json:"startY"`
	EndY          float64 `json:"endY"`
	SVGOutputPath string  `json:"svgOutputPath,omitempty"`
}

// SlideshowPlanManifest is a deterministic, cross-platform JSON summary written alongside slideshow artifacts.
type SlideshowPlanManifest struct {
	SchemaVersion    string               `json:"schemaVersion"`
	ImageDir         string               `json:"imageDir"`
	AudioFile        string               `json:"audioFile,omitempty"`
	AudioDurationSec float64              `json:"audioDurationSec,omitempty"`
	AudioLoops       int                  `json:"audioLoops"`
	LoopAudio        bool                 `json:"loopAudio"`
	SlideCount       int                  `json:"slideCount"`
	FPS              int                  `json:"fps"`
	CanvasWidth      int                  `json:"canvasWidth"`
	CanvasHeight     int                  `json:"canvasHeight"`
	MinHoldSec       float64              `json:"minHoldSec"`
	MinTransitionSec float64              `json:"minTransitionSec"`
	ActualHoldMinSec float64              `json:"actualHoldMinSec"`
	ActualHoldMaxSec float64              `json:"actualHoldMaxSec"`
	TransitionSec    float64              `json:"transitionSec"`
	TransitionFrames int                  `json:"transitionFrames"`
	TotalVideoSec    float64              `json:"totalVideoSec"`
	TotalAudioSec    float64              `json:"totalAudioSec,omitempty"`
	KenBurnsEnabled  bool                 `json:"kenBurnsEnabled"`
	ExportedSVGCount int                  `json:"exportedSvgCount"`
	MP4OutputPath    string               `json:"mp4OutputPath,omitempty"`
	Slides           []SlideshowSlidePlan `json:"slides"`
}

// SlideshowTimingPlan holds the exact frame-aligned timing calculation.
type SlideshowTimingPlan struct {
	AudioLoops       int
	TransFrames      int
	TransSec         float64
	HoldFrames       []int
	ClipFrames       []int
	TotalVideoFrames int
	TotalVideoSec    float64
	TargetTotalSec   float64
}

// PlanSlideshowTiming computes exact frame-aligned solo hold and transition durations,
// guaranteeing soloHold >= minHoldSec, transition >= minTransitionSec, and complete
// integer audio loops whenever audioDurSec > 0 and loopAudio is enabled.
func PlanSlideshowTiming(slideCount int, audioDurSec float64, loopAudio bool, minHoldSec, minTransSec float64, fps int) SlideshowTimingPlan {
	if slideCount < 1 {
		slideCount = 1
	}
	if fps < 1 {
		fps = 24
	}
	if minHoldSec < 0.5 {
		minHoldSec = 5.0
	}
	if minTransSec < 0 {
		minTransSec = 0
	}

	numTrans := slideCount - 1
	minTotal := float64(slideCount)*minHoldSec + float64(numTrans)*minTransSec

	loops := 0
	targetTotal := minTotal
	if audioDurSec > 0 {
		if loopAudio {
			loops = int(math.Ceil(minTotal / audioDurSec))
			if loops < 1 {
				loops = 1
			}
			targetTotal = float64(loops) * audioDurSec
		} else {
			loops = 1
			targetTotal = math.Max(minTotal, audioDurSec)
		}
	}

	minHoldFrames := int(math.Ceil(minHoldSec * float64(fps)))
	minTransFrames := int(math.Ceil(minTransSec * float64(fps)))
	targetFrames := int(math.Round(targetTotal * float64(fps)))
	if targetFrames < slideCount*minHoldFrames+numTrans*minTransFrames {
		targetFrames = slideCount*minHoldFrames + numTrans*minTransFrames
	}

	transFrames := 0
	if numTrans > 0 {
		idealTransSec := math.Max(minTransSec, (targetTotal*0.40)/float64(numTrans))
		maxTransSec := (targetTotal - float64(slideCount)*minHoldSec) / float64(numTrans)
		chosenTrans := math.Min(idealTransSec, maxTransSec)
		transFrames = int(math.Round(chosenTrans * float64(fps)))
		if transFrames < minTransFrames {
			transFrames = minTransFrames
		}
		maxAllowedFrames := (targetFrames - slideCount*minHoldFrames) / numTrans
		if transFrames > maxAllowedFrames {
			transFrames = maxAllowedFrames
		}
		if transFrames < minTransFrames {
			transFrames = minTransFrames
		}
	}

	remHoldFrames := targetFrames - numTrans*transFrames
	if remHoldFrames < slideCount*minHoldFrames {
		remHoldFrames = slideCount * minHoldFrames
	}
	baseHold := remHoldFrames / slideCount
	extra := remHoldFrames - baseHold*slideCount

	holdFrames := make([]int, slideCount)
	clipFrames := make([]int, slideCount)
	sumHold := 0
	for i := 0; i < slideCount; i++ {
		hf := baseHold
		if i < extra {
			hf++
		}
		holdFrames[i] = hf
		sumHold += hf
		switch {
		case slideCount == 1:
			clipFrames[i] = hf
		case i == 0 || i == slideCount-1:
			clipFrames[i] = hf + transFrames
		default:
			clipFrames[i] = hf + 2*transFrames
		}
	}
	totalFrames := sumHold + numTrans*transFrames
	return SlideshowTimingPlan{
		AudioLoops:       loops,
		TransFrames:      transFrames,
		TransSec:         round4(float64(transFrames) / float64(fps)),
		HoldFrames:       holdFrames,
		ClipFrames:       clipFrames,
		TotalVideoFrames: totalFrames,
		TotalVideoSec:    round4(float64(totalFrames) / float64(fps)),
		TargetTotalSec:   round4(targetTotal),
	}
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// naturalCompare sorts strings in human numeric order (e.g. "img (2).png" < "img (11).png"),
// preserving deterministic ordering across Windows and Linux including spaces and Unicode.
func naturalCompare(a, b string) bool {
	ra := []rune(strings.ToLower(a))
	rb := []rune(strings.ToLower(b))
	ia, ib := 0, 0
	for ia < len(ra) && ib < len(rb) {
		if unicode.IsDigit(ra[ia]) && unicode.IsDigit(rb[ib]) {
			ja, jb := ia, ib
			for ja < len(ra) && unicode.IsDigit(ra[ja]) {
				ja++
			}
			for jb < len(rb) && unicode.IsDigit(rb[jb]) {
				jb++
			}
			na, errA := strconv.ParseUint(string(ra[ia:ja]), 10, 64)
			nb, errB := strconv.ParseUint(string(rb[ib:jb]), 10, 64)
			if errA == nil && errB == nil && na != nb {
				return na < nb
			}
			if (ja - ia) != (jb - ib) {
				return (ja - ia) < (jb - ib)
			}
			ia, ib = ja, jb
			continue
		}
		if ra[ia] != rb[ib] {
			return ra[ia] < rb[ib]
		}
		ia++
		ib++
	}
	if len(ra) != len(rb) {
		return len(ra) < len(rb)
	}
	return a < b
}

func decodeImageDimensionsAndMime(data []byte, filename string) (int, int, string, error) {
	const (
		maxSlideshowImgDim    = 16384
		maxSlideshowImgPixels = 64_000_000
	)
	checkDims := func(w, h int) error {
		if w <= 0 || h <= 0 || w > maxSlideshowImgDim || h > maxSlideshowImgDim || int64(w)*int64(h) > maxSlideshowImgPixels {
			return fmt.Errorf("image %q dimensions (%dx%d) exceed safe slideshow ceiling (16384px / 64M pixels)", filename, w, h)
		}
		return nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width > 0 && cfg.Height > 0 {
		if derr := checkDims(cfg.Width, cfg.Height); derr != nil {
			return 0, 0, "", derr
		}
		mime := "image/png"
		switch strings.ToLower(format) {
		case "jpeg", "jpg":
			mime = "image/jpeg"
		case "gif":
			mime = "image/gif"
		}
		return cfg.Width, cfg.Height, mime, nil
	}
	if w, h, ok := parseWebPDimensions(data); ok {
		if derr := checkDims(w, h); derr != nil {
			return 0, 0, "", derr
		}
		return w, h, "image/webp", nil
	}
	return 0, 0, "", fmt.Errorf("unsupported or unreadable image %q: %v", filename, err)
}

func parseWebPDimensions(data []byte) (int, int, bool) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(data[12:16]) {
	case "VP8 ":
		if data[23] != 0x9d || data[24] != 0x01 || data[25] != 0x2a {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(data[26:28])) & 0x3fff
		h := int(binary.LittleEndian.Uint16(data[28:30])) & 0x3fff
		return w, h, w > 0 && h > 0
	case "VP8L":
		bits := binary.LittleEndian.Uint32(data[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w, h, w > 0 && h > 0
	case "VP8X":
		w := (int(data[24]) | int(data[25])<<8 | int(data[26])<<16) + 1
		h := (int(data[27]) | int(data[28])<<8 | int(data[29])<<16) + 1
		return w, h, w > 0 && h > 0
	default:
		return 0, 0, false
	}
}

func isAllowedSlideshowImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	default:
		return false
	}
}

func isAllowedAudioExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac":
		return true
	default:
		return false
	}
}

func parseFrameStylesParam(p map[string]any) []string {
	allowed := map[string]bool{
		"none":      true,
		"walnut":    true,
		"dark-wood": true,
		"oak":       true,
		"mahogany":  true,
		"gold":      true,
		"matte":     true,
		"obsidian":  true,
		"gallery":   true,
	}
	var styles []string
	switch v := p["frameStyles"].(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				s = strings.ToLower(strings.TrimSpace(s))
				if allowed[s] {
					styles = append(styles, s)
				}
			}
		}
	case []string:
		for _, s := range v {
			s = strings.ToLower(strings.TrimSpace(s))
			if allowed[s] {
				styles = append(styles, s)
			}
		}
	case string:
		for _, part := range strings.Split(v, ",") {
			s := strings.ToLower(strings.TrimSpace(part))
			if allowed[s] {
				styles = append(styles, s)
			}
		}
	}
	if len(styles) == 0 {
		return []string{"walnut", "gold", "walnut", "obsidian", "gold", "matte"}
	}
	return styles
}

func findFFprobeForFFmpeg(ffmpegPath string) string {
	dir := filepath.Dir(ffmpegPath)
	name := "ffprobe"
	if runtime.GOOS == "windows" {
		name = "ffprobe.exe"
	}
	sibling := filepath.Join(dir, name)
	if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
		return sibling
	}
	if lp, err := exec.LookPath(name); err == nil {
		return lp
	}
	return ""
}

var (
	reFFmpegDuration       = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
	reSafeSlideshowHexColor = regexp.MustCompile(`^#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$`)
)

const (
	maxSlideshowCanvasDim      = 4096
	maxSlideshowHoldSec        = 60.0
	maxSlideshowTransitionSec  = 30.0
	maxSlideshowSlideCount     = 250
)

const maxSlideshowMP4OutputBytes = 256 * 1024 * 1024 // 256 MiB output ceiling (D-ASSURE-HIGH-01)

func probeMediaDurationSec(ctx context.Context, ffmpegPath, mediaPath string) (float64, error) {
	// D-ASSURE-HIGH-01: Strictly detect audio container via magic bytes and pin -f <demuxer>
	// before invoking ffprobe/ffmpeg so disguised HLS/concat playlists can never trigger LFI.
	demuxer, err := rasterizer.DetectSafeAudioDemuxer(mediaPath)
	if err != nil {
		return 0, fmt.Errorf("unsafe or unsupported audio container %q: %w", filepath.Base(mediaPath), err)
	}
	pCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	mediaURI := "file:" + mediaPath
	if ffprobe := findFFprobeForFFmpeg(ffmpegPath); ffprobe != "" {
		cmd := exec.CommandContext(pCtx, ffprobe,
			"-protocol_whitelist", "file",
			"-f", demuxer,
			"-v", "error",
			"-show_entries", "format=duration",
			"-of", "default=noprint_wrappers=1:nokey=1",
			"--", mediaURI,
		)
		appruntime.ConfigureSubprocess(cmd)
		if out, err := cmd.Output(); err == nil {
			if d, perr := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); perr == nil && d > 0 {
				return d, nil
			}
		}
	}

	// Fallback: parse Duration header from ffmpeg -i (always explicit arg array, no shell)
	cmd := exec.CommandContext(pCtx, ffmpegPath, "-protocol_whitelist", "file", "-f", demuxer, "-hide_banner", "-i", mediaURI)
	appruntime.ConfigureSubprocess(cmd)
	outBytes, _ := cmd.CombinedOutput()
	if m := reFFmpegDuration.FindStringSubmatch(string(outBytes)); len(m) == 4 {
		hh, _ := strconv.ParseFloat(m[1], 64)
		mm, _ := strconv.ParseFloat(m[2], 64)
		ss, _ := strconv.ParseFloat(m[3], 64)
		total := hh*3600 + mm*60 + ss
		if total > 0 {
			return total, nil
		}
	}
	return 0, fmt.Errorf("could not determine duration of media file %q", filepath.Base(mediaPath))
}

// renderMiteredFramePNGPureGo renders a deterministic, zero-browser transparent-aperture
// mitered picture-frame PNG overlay using pure Go stdlib image/color/png so headless
// Linux servers and browser-free Windows installs can still compile framed MP4 slideshows
// with ONLY optional FFmpeg.
func renderMiteredFramePNGPureGo(w, h int, style string, frameDepth, frameShadow float64) ([]byte, error) {
	if w < 16 || h < 16 {
		return nil, fmt.Errorf("invalid frame dimensions %dx%d", w, h)
	}
	border := int(math.Round(frameDepth))
	if border < 8 {
		border = 8
	}
	maxBorder := int(math.Min(float64(w), float64(h)) / 3.0)
	if border > maxBorder {
		border = maxBorder
	}

	type framePalette struct {
		outer [3]float64
		mid   [3]float64
		inner [3]float64
		lip   [3]float64
	}
	palettes := map[string]framePalette{
		"walnut":    {outer: [3]float64{58, 34, 20}, mid: [3]float64{98, 59, 34}, inner: [3]float64{45, 25, 14}, lip: [3]float64{212, 175, 95}},
		"dark-wood": {outer: [3]float64{38, 22, 14}, mid: [3]float64{68, 40, 25}, inner: [3]float64{26, 15, 9}, lip: [3]float64{184, 150, 88}},
		"oak":       {outer: [3]float64{138, 98, 56}, mid: [3]float64{186, 140, 86}, inner: [3]float64{106, 72, 38}, lip: [3]float64{235, 222, 196}},
		"mahogany":  {outer: [3]float64{78, 24, 18}, mid: [3]float64{124, 42, 30}, inner: [3]float64{52, 14, 10}, lip: [3]float64{220, 182, 102}},
		"gold":      {outer: [3]float64{138, 102, 28}, mid: [3]float64{218, 176, 72}, inner: [3]float64{110, 78, 18}, lip: [3]float64{248, 232, 168}},
		"obsidian":  {outer: [3]float64{18, 22, 30}, mid: [3]float64{44, 52, 68}, inner: [3]float64{12, 15, 22}, lip: [3]float64{118, 134, 162}},
		"matte":     {outer: [3]float64{42, 46, 54}, mid: [3]float64{226, 228, 232}, inner: [3]float64{192, 196, 204}, lip: [3]float64{245, 246, 248}},
		"gallery":   {outer: [3]float64{212, 212, 218}, mid: [3]float64{242, 242, 246}, inner: [3]float64{186, 186, 194}, lip: [3]float64{252, 252, 254}},
	}
	pal, ok := palettes[strings.ToLower(strings.TrimSpace(style))]
	if !ok {
		pal = palettes["walnut"]
	}

	clampByte := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(math.Round(v))
	}
	lerp3 := func(a, b [3]float64, t float64) [3]float64 {
		return [3]float64{
			a[0] + (b[0]-a[0])*t,
			a[1] + (b[1]-a[1])*t,
			a[2] + (b[2]-a[2])*t,
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	shadowPx := int(math.Round(math.Max(4, math.Min(20, float64(border)*0.32))))
	shadowAlpha := math.Max(0, math.Min(0.85, frameShadow*0.55))
	lipPx := int(math.Max(2, math.Round(float64(border)*0.11)))

	for y := 0; y < h; y++ {
		dTop := y
		dBot := (h - 1) - y
		for x := 0; x < w; x++ {
			dLeft := x
			dRight := (w - 1) - x

			minEdge := dTop
			side := 0 // 0=top, 1=left, 2=bottom, 3=right (mitered 45-deg corners!)
			if dLeft < minEdge {
				minEdge = dLeft
				side = 1
			}
			if dBot < minEdge {
				minEdge = dBot
				side = 2
			}
			if dRight < minEdge {
				minEdge = dRight
				side = 3
			}

			if minEdge < border {
				// Inside the solid mitered picture frame
				t := float64(minEdge) / float64(border) // 0=outer rim, 1=inner aperture edge
				var rgb [3]float64
				if minEdge >= border-lipPx {
					rgb = pal.lip
				} else if t < 0.45 {
					rgb = lerp3(pal.outer, pal.mid, t/0.45)
				} else {
					rgb = lerp3(pal.mid, pal.inner, (t-0.45)/0.55)
				}
				// Directional gallery lighting on mitered sides (top/left brighter, bottom/right shaded)
				shade := 1.0
				switch side {
				case 0:
					shade = 1.12
				case 1:
					shade = 1.05
				case 2:
					shade = 0.78
				case 3:
					shade = 0.86
				}
				// Subtle wood/brushed grain modulation along the molding axis
				grainPos := float64(x)
				if side == 1 || side == 3 {
					grainPos = float64(y)
				}
				grain := 1.0 + 0.035*math.Sin(grainPos*0.18+float64(minEdge)*0.55)
				img.SetNRGBA(x, y, color.NRGBA{
					R: clampByte(rgb[0] * shade * grain),
					G: clampByte(rgb[1] * shade * grain),
					B: clampByte(rgb[2] * shade * grain),
					A: 255,
				})
			} else if shadowAlpha > 0 {
				// Soft inner rabbet drop shadow cast onto the photo aperture (top & left slightly deeper)
				inTop := y - border
				inLeft := x - border
				inBot := (h - 1 - border) - y
				inRight := (w - 1 - border) - x
				if inTop < shadowPx || inLeft < shadowPx || inBot < shadowPx/2 || inRight < shadowPx/2 {
					s := 0.0
					if inTop < shadowPx {
						f := 1.0 - float64(inTop)/float64(shadowPx)
						if f > s {
							s = f
						}
					}
					if inLeft < shadowPx {
						f := 0.85 * (1.0 - float64(inLeft)/float64(shadowPx))
						if f > s {
							s = f
						}
					}
					if inBot < shadowPx/2 && shadowPx/2 > 0 {
						f := 0.45 * (1.0 - float64(inBot)/float64(shadowPx/2))
						if f > s {
							s = f
						}
					}
					if inRight < shadowPx/2 && shadowPx/2 > 0 {
						f := 0.45 * (1.0 - float64(inRight)/float64(shadowPx/2))
						if f > s {
							s = f
						}
					}
					if s > 0 {
						img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: clampByte(s * s * shadowAlpha * 255.0)})
					}
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func executeSlideshowBuild(ctx context.Context, ws *Workspace, gn *enginewf.GraphNode, p map[string]any, version int, writeOutputs bool) (skillExecOutput, error) {
	var out skillExecOutput

	imageDirRel := strings.TrimSpace(pStr(p, "imageDir", ""))
	if imageDirRel == "" {
		return out, fmt.Errorf("INVALID_PATH: slideshow.build requires parameter 'imageDir'")
	}
	absImageDir, err := ResolveSandboxedSubpath(ws.RootDir, imageDirRel)
	if err != nil {
		return out, fmt.Errorf("INVALID_PATH: %w", err)
	}
	dirInfo, err := os.Stat(absImageDir)
	if err != nil || !dirInfo.IsDir() {
		return out, fmt.Errorf("INVALID_PATH: imageDir %q does not exist or is not a directory", imageDirRel)
	}

	entries, err := os.ReadDir(absImageDir)
	if err != nil {
		return out, fmt.Errorf("reading imageDir %q: %w", imageDirRel, err)
	}
	var imgNames []string
	for _, de := range entries {
		if de.IsDir() || de.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !de.Type().IsRegular() {
			continue
		}
		if isAllowedSlideshowImageExt(filepath.Ext(de.Name())) {
			imgNames = append(imgNames, de.Name())
		}
	}
	if len(imgNames) == 0 {
		return out, fmt.Errorf("NO_IMAGES: no supported PNG/JPEG/WebP images found in %q", imageDirRel)
	}
	if len(imgNames) > maxSlideshowSlideCount {
		return out, fmt.Errorf("INVALID_PARAM: slide count %d exceeds maximum %d", len(imgNames), maxSlideshowSlideCount)
	}
	sort.Slice(imgNames, func(i, j int) bool {
		return naturalCompare(imgNames[i], imgNames[j])
	})

	audioRel := strings.TrimSpace(pStr(p, "audioFile", ""))
	absAudioPath := ""
	if audioRel != "" {
		if !isAllowedAudioExt(filepath.Ext(audioRel)) {
			return out, fmt.Errorf("INVALID_PATH: unsupported audio extension for %q (supported: .mp3, .wav, .m4a, .aac, .ogg, .flac)", audioRel)
		}
		absAudioPath, err = ResolveSandboxedSubpath(ws.RootDir, audioRel)
		if err != nil {
			return out, fmt.Errorf("INVALID_PATH: %w", err)
		}
		if info, statErr := os.Lstat(absAudioPath); statErr != nil || !info.Mode().IsRegular() {
			return out, fmt.Errorf("INVALID_PATH: audioFile %q not found or is not a regular file", audioRel)
		}
	}

	loopAudio := pBool(p, "loopAudio", true)
	minHoldSec := pFloat(p, "minHoldSec", 5.0)
	if minHoldSec < 0.2 {
		minHoldSec = 0.2
	}
	if minHoldSec > maxSlideshowHoldSec {
		return out, fmt.Errorf("INVALID_PARAM: minHoldSec %.2f exceeds maximum %.1f seconds", minHoldSec, maxSlideshowHoldSec)
	}
	minTransSec := pFloat(p, "minTransitionSec", 5.0)
	if minTransSec < 0 {
		minTransSec = 0
	}
	if minTransSec > maxSlideshowTransitionSec {
		return out, fmt.Errorf("INVALID_PARAM: minTransitionSec %.2f exceeds maximum %.1f seconds", minTransSec, maxSlideshowTransitionSec)
	}
	fps := int(math.Round(pFloat(p, "fps", 24)))
	if fps < 1 {
		fps = 24
	}
	if fps > 60 {
		fps = 60
	}
	canvasW := int(math.Round(pFloat(p, "canvasWidth", 1920)))
	canvasH := int(math.Round(pFloat(p, "canvasHeight", 1080)))
	if canvasW > maxSlideshowCanvasDim || canvasH > maxSlideshowCanvasDim {
		return out, fmt.Errorf("INVALID_PARAM: canvas dimensions %dx%d exceed maximum %dx%d", canvasW, canvasH, maxSlideshowCanvasDim, maxSlideshowCanvasDim)
	}
	canvasW = (canvasW / 2) * 2
	canvasH = (canvasH / 2) * 2
	if canvasW < 320 {
		canvasW = 320
	}
	if canvasH < 240 {
		canvasH = 240
	}
	maxImgH := int(math.Round(pFloat(p, "maxImageHeight", 960)))
	if maxImgH > canvasH-40 {
		maxImgH = canvasH - 40
	}
	maxImgH = (maxImgH / 2) * 2
	if maxImgH < 160 {
		maxImgH = 160
	}
	bgColor := strings.TrimSpace(defaultStr(pStr(p, "bgColor", "#0c0e14"), "#0c0e14"))
	if !reSafeSlideshowHexColor.MatchString(bgColor) {
		return out, fmt.Errorf("INVALID_PARAM: bgColor %q must be a safe hex color (#rgb, #rrggbb, or #rrggbbaa)", bgColor)
	}
	frameStyles := parseFrameStylesParam(p)
	frameDepth := pFloat(p, "frameDepth", 46.0)
	frameShadow := pFloat(p, "frameShadow", 0.68)
	kenBurns := pBool(p, "kenBurns", true)
	exportSvgSlides := pBool(p, "exportSvgSlides", true)
	exportMp4 := pBool(p, "exportMp4", false)
	mp4Filename := filepath.Base(filepath.Clean(defaultStr(pStr(p, "outputFilename", "slideshow.mp4"), "slideshow.mp4")))
	if mp4Filename == "." || mp4Filename == ".." || mp4Filename == "/" || mp4Filename == "" {
		mp4Filename = "slideshow.mp4"
	}
	if !strings.HasSuffix(strings.ToLower(mp4Filename), ".mp4") {
		mp4Filename += ".mp4"
	}
	maxWorkers := int(math.Round(pFloat(p, "maxWorkers", 2)))
	if maxWorkers < 1 {
		maxWorkers = 1
	}
	if maxWorkers > 4 {
		maxWorkers = 4
	}

	// Optional dependency check BEFORE heavy work when MP4 export is requested.
	var ffmpegPath string
	if exportMp4 {
		var ok bool
		ffmpegPath, _, ok = resolveSlideshowFFmpeg()
		if !ok || strings.TrimSpace(ffmpegPath) == "" {
			return out, fmt.Errorf("MISSING_DEPENDENCY (ffmpeg): MP4 slideshow compilation requires optional FFmpeg, which was not found. SVG slide and widget workflows work without FFmpeg; install FFmpeg (e.g. via the SVG Animator Windows installer optional component or 'winget install Gyan.FFmpeg') and retry, or set exportMp4: false to produce standalone SVG slides")
		}
	}

	// Probe optional audio duration (pure-Go WAV duration reader works without FFmpeg; FFmpeg/ffprobe handles MP3/AAC/etc.)
	audioDurSec := 0.0
	audioDemuxer := ""
	if absAudioPath != "" {
		var derr error
		audioDemuxer, derr = rasterizer.DetectSafeAudioDemuxer(absAudioPath)
		if derr != nil {
			return out, fmt.Errorf("INVALID_AUDIO: audioFile %q rejected: %w", audioRel, derr)
		}
		if d, wavOK := probeWAVDurationPureGo(absAudioPath); wavOK {
			audioDurSec = d
		} else if ffmpegPath != "" {
			d, perr := probeMediaDurationSec(ctx, ffmpegPath, absAudioPath)
			if perr != nil {
				return out, fmt.Errorf("INVALID_AUDIO: failed to probe audioFile %q: %w", audioRel, perr)
			}
			audioDurSec = d
		} else if ff, _, ok := resolveSlideshowFFmpeg(); ok && ff != "" {
			if d, perr := probeMediaDurationSec(ctx, ff, absAudioPath); perr == nil {
				audioDurSec = d
			}
		}
	}

	timing := PlanSlideshowTiming(len(imgNames), audioDurSec, loopAudio, minHoldSec, minTransSec, fps)

	type loadedImage struct {
		name    string
		absPath string
		relPath string
		raw     []byte
		mime    string
		srcW    int
		srcH    int
		targetW int
		targetH int
		style   string
		kb      kenBurnsPreset
	}
	loadedImages := make([]loadedImage, 0, len(imgNames))
	slides := make([]SlideshowSlidePlan, 0, len(imgNames))

	for i, name := range imgNames {
		absImg := filepath.Join(absImageDir, name)
		raw, rerr := ReadRegularFileSafe(absImageDir, absImg)
		if rerr != nil {
			return out, fmt.Errorf("reading image %q: %w", name, rerr)
		}
		sw, sh, mime, derr := decodeImageDimensionsAndMime(raw, name)
		if derr != nil {
			return out, derr
		}
		th := maxImgH
		tw := int(math.Round(float64(sw) * (float64(th) / float64(sh))))
		if tw > canvasW-80 {
			tw = canvasW - 80
		}
		tw = (tw / 2) * 2
		if tw < 160 {
			tw = 160
		}
		style := frameStyles[i%len(frameStyles)]
		kb := defaultKenBurnsPresets[i%len(defaultKenBurnsPresets)]
		if !kenBurns {
			kb = kenBurnsPreset{StartZoom: 1.0, EndZoom: 1.0, StartXPct: 50, EndXPct: 50, StartYPct: 50, EndYPct: 50}
		}
		relPosix := filepath.ToSlash(filepath.Join(imageDirRel, name))
		loadedImages = append(loadedImages, loadedImage{
			name: name, absPath: absImg, relPath: relPosix, raw: raw, mime: mime,
			srcW: sw, srcH: sh, targetW: tw, targetH: th, style: style, kb: kb,
		})
		slides = append(slides, SlideshowSlidePlan{
			Index:        i + 1,
			SourcePath:   relPosix,
			Filename:     name,
			SourceWidth:  sw,
			SourceHeight: sh,
			TargetWidth:  tw,
			TargetHeight: th,
			FrameStyle:   style,
			SoloHoldSec:  round4(float64(timing.HoldFrames[i]) / float64(fps)),
			ClipFrames:   timing.ClipFrames[i],
			ClipSec:      round4(float64(timing.ClipFrames[i]) / float64(fps)),
			StartZoom:    kb.StartZoom,
			EndZoom:      kb.EndZoom,
			StartX:       kb.StartXPct,
			EndX:         kb.EndXPct,
			StartY:       kb.StartYPct,
			EndY:         kb.EndYPct,
		})
	}

	// 1. Generate standalone animated framed Ken Burns SVG slides (100% pure Go, zero external deps!)
	svgCount := 0
	if exportSvgSlides && writeOutputs {
		for i, li := range loadedImages {
			motion := "static"
			if kenBurns {
				motion = "ken-burns"
			}
			clipSec := slides[i].ClipSec
			svgMarkup := generator.BuildStandaloneSVG(
				li.targetW, li.targetH, li.mime, base64.StdEncoding.EncodeToString(li.raw),
				generator.Options{
					Duration:     fmt.Sprintf("%.3fs", clipSec),
					LoopMode:     "once",
					CameraMotion: motion,
					StartX:       li.kb.StartXPct,
					StartY:       li.kb.StartYPct,
					EndX:         li.kb.EndXPct,
					EndY:         li.kb.EndYPct,
					StartScale:   li.kb.StartZoom,
					EndScale:     li.kb.EndZoom,
					FrameStyle:   li.style,
					FrameDepth:   frameDepth,
					FrameShadow:  frameShadow,
				},
			)
			slideFile := fmt.Sprintf("slide_%03d.svg", i+1)
			art, werr := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, slideFile, []byte(svgMarkup), "image/svg+xml")
			if werr != nil {
				return out, werr
			}
			slides[i].SVGOutputPath = art.Path
			out.artifacts = append(out.artifacts, art)
			svgCount++
		}
	}

	// 2. Optional MP4 compilation via native Go orchestration + explicit subprocess arg arrays (no Bash/Python!)
	mp4ArtifactPath := ""
	if exportMp4 && writeOutputs {
		tmpDir, terr := os.MkdirTemp("", "sva-slideshow-*")
		if terr != nil {
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: creating temp dir: %w", terr)
		}
		defer os.RemoveAll(tmpDir)

		framesDir := filepath.Join(tmpDir, "frames")
		clipsDir := filepath.Join(tmpDir, "clips")
		_ = os.MkdirAll(framesDir, 0o755)
		_ = os.MkdirAll(clipsDir, 0o755)

		// Cache deterministic, zero-browser pure-Go mitered picture-frame PNG overlays per (style, W, H).
		// Using pure Go avoids browser spawn overhead, eliminates stdout noise in CLI JSON output,
		// and guarantees pixel-identical frames on both Windows and headless Linux.
		framePNGs := make(map[string]string)
		for _, li := range loadedImages {
			if li.style == "none" {
				continue
			}
			key := fmt.Sprintf("%s_%dx%d", li.style, li.targetW, li.targetH)
			if _, exists := framePNGs[key]; exists {
				continue
			}
			pngPath := filepath.Join(framesDir, key+".png")
			pngBytes, perr := renderMiteredFramePNGPureGo(li.targetW, li.targetH, li.style, frameDepth, frameShadow)
			if perr != nil {
				return out, fmt.Errorf("MEDIA_RENDER_FAILED: pure-Go %s mitered frame overlay: %w", li.style, perr)
			}
			if werr := os.WriteFile(pngPath, pngBytes, 0o644); werr != nil {
				return out, fmt.Errorf("MEDIA_RENDER_FAILED: writing %s mitered frame overlay: %w", li.style, werr)
			}
			framePNGs[key] = pngPath
		}

		// Render each slide clip with bounded concurrency using explicit FFmpeg argument arrays
		workCtx, workCancel := context.WithCancel(ctx)
		defer workCancel()

		clipPaths := make([]string, len(loadedImages))
		sem := make(chan struct{}, maxWorkers)
		var wg sync.WaitGroup
		var firstErr error
		var errMu sync.Mutex

		for i, li := range loadedImages {
			wg.Add(1)
			go func(idx int, item loadedImage, cFrames int) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-workCtx.Done():
					return
				}

				if workCtx.Err() != nil {
					return
				}
				clipOut := filepath.Join(clipsDir, fmt.Sprintf("slide_%03d.mp4", idx+1))
				clipPaths[idx] = clipOut

				overW := item.targetW * 2
				overH := item.targetH * 2
				denom := cFrames - 1
				if denom < 1 {
					denom = 1
				}
				prog := fmt.Sprintf("(0.5-0.5*cos(PI*on/%d))", denom)
				zExpr := fmt.Sprintf("%.4f+(%.4f-%.4f)*%s", item.kb.StartZoom, item.kb.EndZoom, item.kb.StartZoom, prog)
				sx := item.kb.StartXPct / 100.0
				ex := item.kb.EndXPct / 100.0
				sy := item.kb.StartYPct / 100.0
				ey := item.kb.EndYPct / 100.0
				xExpr := fmt.Sprintf("(iw-iw/zoom)*(%.4f+(%.4f-%.4f)*%s)", sx, ex, sx, prog)
				yExpr := fmt.Sprintf("(ih-ih/zoom)*(%.4f+(%.4f-%.4f)*%s)", sy, ey, sy, prog)

				args := []string{"-y", "-hide_banner", "-loglevel", "error", "-protocol_whitelist", "file", "-f", "image2", "-pattern_type", "none", "-i", "file:" + item.absPath}
				var fc string
				if item.style != "none" {
					fKey := fmt.Sprintf("%s_%dx%d", item.style, item.targetW, item.targetH)
					args = append(args, "-protocol_whitelist", "file", "-f", "image2", "-pattern_type", "none", "-i", "file:"+framePNGs[fKey])
					fc = fmt.Sprintf(
						"[0:v]scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d,"+
							"zoompan=z='%s':x='%s':y='%s':d=%d:s=%dx%d:fps=%d,format=rgba[kb];"+
							"[kb][1:v]overlay=0:0:format=auto,"+
							"scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,"+
							"pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=%s,fps=%d,format=yuv420p,setsar=1[v]",
						overW, overH, overW, overH,
						zExpr, xExpr, yExpr, cFrames, item.targetW, item.targetH, fps,
						canvasW, canvasH, canvasW, canvasH, bgColor, fps,
					)
				} else {
					fc = fmt.Sprintf(
						"[0:v]scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d,"+
							"zoompan=z='%s':x='%s':y='%s':d=%d:s=%dx%d:fps=%d,"+
							"scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,"+
							"pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=%s,fps=%d,format=yuv420p,setsar=1[v]",
						overW, overH, overW, overH,
						zExpr, xExpr, yExpr, cFrames, item.targetW, item.targetH, fps,
						canvasW, canvasH, canvasW, canvasH, bgColor, fps,
					)
				}
				args = append(args,
					"-filter_complex", fc,
					"-map", "[v]",
					"-c:v", "libx264", "-preset", "fast", "-crf", "18", "-pix_fmt", "yuv420p",
					"-fs", strconv.Itoa(maxSlideshowMP4OutputBytes),
					clipOut,
				)
				cCtx, cCancel := context.WithTimeout(workCtx, 5*time.Minute)
				cmd := exec.CommandContext(cCtx, ffmpegPath, args...)
				appruntime.ConfigureSubprocess(cmd)
				_, cerr := cmd.CombinedOutput()
				cCancel()
				if cerr != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("MEDIA_RENDER_FAILED: slide %d (%s): ffmpeg clip encode failed (%v)", idx+1, item.name, cerr)
						workCancel()
					}
					errMu.Unlock()
				}
			}(i, li, timing.ClipFrames[i])
		}
		wg.Wait()
		if firstErr != nil {
			return out, firstErr
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}

		// Chain crossfade transitions & optional exact complete audio loops via -filter_complex_script
		var fgLines []string
		for i := range clipPaths {
			fgLines = append(fgLines, fmt.Sprintf("[%d:v]fps=%d,settb=AVTB,format=yuv420p,setsar=1[v%d]", i, fps, i))
		}
		curLabel := "v0"
		totalV := float64(timing.ClipFrames[0]) / float64(fps)
		if len(clipPaths) > 1 {
			cum := totalV
			for i := 1; i < len(clipPaths); i++ {
				clipDur := float64(timing.ClipFrames[i]) / float64(fps)
				offset := math.Max(0.0, cum-timing.TransSec)
				nextLabel := fmt.Sprintf("xf%d", i)
				if timing.TransSec > 0 {
					fgLines = append(fgLines, fmt.Sprintf("[%s][v%d]xfade=transition=fade:duration=%.4f:offset=%.4f[%s]", curLabel, i, timing.TransSec, offset, nextLabel))
					cum = cum + clipDur - timing.TransSec
				} else {
					fgLines = append(fgLines, fmt.Sprintf("[%s][v%d]concat=n=2:v=1:a=0[%s]", curLabel, i, nextLabel))
					cum = cum + clipDur
				}
				curLabel = nextLabel
			}
			totalV = cum
		}
		fadeInDur := math.Min(1.0, totalV*0.15)
		fadeOutDur := math.Min(1.5, totalV*0.2)
		fadeOutStart := math.Max(0.0, totalV-fadeOutDur)
		fgLines = append(fgLines, fmt.Sprintf("[%s]fade=t=in:st=0:d=%.3f,fade=t=out:st=%.4f:d=%.3f,format=yuv420p[vout]", curLabel, fadeInDur, fadeOutStart, fadeOutDur))

		fgStr := strings.Join(fgLines, ";")
		fgPath := filepath.Join(tmpDir, "assemble_filter.txt")
		if len(fgStr) > 12000 {
			if werr := os.WriteFile(fgPath, []byte(strings.Join(fgLines, ";\n")+"\n"), 0o644); werr != nil {
				return out, fmt.Errorf("MEDIA_RENDER_FAILED: writing assemble filtergraph: %w", werr)
			}
		}

		finalMP4Tmp := filepath.Join(tmpDir, mp4Filename)
		buildFinalArgs := func(filterFlag, filterVal string) []string {
			fa := []string{"-y", "-hide_banner", "-loglevel", "error"}
			for _, cp := range clipPaths {
				fa = append(fa, "-protocol_whitelist", "file", "-i", "file:"+cp)
			}
			if absAudioPath != "" {
				streamLoop := timing.AudioLoops - 1
				if streamLoop < 0 {
					streamLoop = 0
				}
				fa = append(fa, "-protocol_whitelist", "file", "-f", audioDemuxer, "-stream_loop", strconv.Itoa(streamLoop), "-i", "file:"+absAudioPath)
			}
			fa = append(fa, filterFlag, filterVal, "-map", "[vout]")
			if absAudioPath != "" {
				fa = append(fa,
					"-map", fmt.Sprintf("%d:a", len(clipPaths)),
					"-c:a", "aac", "-b:a", "192k", "-ar", "44100",
				)
			}
			fa = append(fa,
				"-c:v", "libx264", "-preset", "medium", "-crf", "19", "-pix_fmt", "yuv420p",
				"-movflags", "+faststart",
				"-fs", strconv.Itoa(maxSlideshowMP4OutputBytes),
				finalMP4Tmp,
			)
			return fa
		}

		runFinalFFmpeg := func(fa []string) ([]byte, error) {
			aCtx, aCancel := context.WithTimeout(ctx, 10*time.Minute)
			defer aCancel()
			aCmd := exec.CommandContext(aCtx, ffmpegPath, fa...)
			appruntime.ConfigureSubprocess(aCmd)
			return aCmd.CombinedOutput()
		}

		var aOut []byte
		var aErr error
		if len(fgStr) <= 12000 {
			aOut, aErr = runFinalFFmpeg(buildFinalArgs("-filter_complex", fgStr))
		} else {
			// FFmpeg 7+/8+ uses -/filter_complex <file>; fall back to legacy -filter_complex_script for FFmpeg 5/6.
			aOut, aErr = runFinalFFmpeg(buildFinalArgs("-/filter_complex", fgPath))
			if aErr != nil && strings.Contains(strings.ToLower(string(aOut)), "unrecognized option") {
				aOut, aErr = runFinalFFmpeg(buildFinalArgs("-filter_complex_script", fgPath))
			}
		}
		if aErr != nil {
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: assembling final MP4 failed (%v)", aErr)
		}
		mp4File, oerr := os.Open(finalMP4Tmp)
		if oerr != nil {
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: reading compiled MP4: %w", oerr)
		}
		mp4Info, serr := mp4File.Stat()
		if serr != nil {
			_ = mp4File.Close()
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: stating compiled MP4: %w", serr)
		}
		if mp4Info.Size() > maxSlideshowMP4OutputBytes {
			_ = mp4File.Close()
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: compiled MP4 exceeds %d-byte safety limit", maxSlideshowMP4OutputBytes)
		}
		mp4Bytes, rerr := io.ReadAll(io.LimitReader(mp4File, maxSlideshowMP4OutputBytes+1))
		_ = mp4File.Close()
		if rerr != nil {
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: reading compiled MP4: %w", rerr)
		}
		if len(mp4Bytes) > maxSlideshowMP4OutputBytes {
			return out, fmt.Errorf("MEDIA_RENDER_FAILED: compiled MP4 exceeds %d-byte safety limit", maxSlideshowMP4OutputBytes)
		}
		mp4Art, werr := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, mp4Filename, mp4Bytes, "video/mp4")
		if werr != nil {
			return out, werr
		}
		mp4ArtifactPath = mp4Art.Path
		out.artifacts = append(out.artifacts, mp4Art)
	}

	minActualHold, maxActualHold := 0.0, 0.0
	for i, hf := range timing.HoldFrames {
		hs := round4(float64(hf) / float64(fps))
		if i == 0 || hs < minActualHold {
			minActualHold = hs
		}
		if i == 0 || hs > maxActualHold {
			maxActualHold = hs
		}
	}
	planManifest := SlideshowPlanManifest{
		SchemaVersion:    "1.0.0",
		ImageDir:         filepath.ToSlash(imageDirRel),
		AudioFile:        filepath.ToSlash(audioRel),
		AudioDurationSec: round4(audioDurSec),
		AudioLoops:       timing.AudioLoops,
		LoopAudio:        loopAudio,
		SlideCount:       len(slides),
		FPS:              fps,
		CanvasWidth:      canvasW,
		CanvasHeight:     canvasH,
		MinHoldSec:       minHoldSec,
		MinTransitionSec: minTransSec,
		ActualHoldMinSec: minActualHold,
		ActualHoldMaxSec: maxActualHold,
		TransitionSec:    timing.TransSec,
		TransitionFrames: timing.TransFrames,
		TotalVideoSec:    timing.TotalVideoSec,
		TotalAudioSec:    round4(float64(timing.AudioLoops) * audioDurSec),
		KenBurnsEnabled:  kenBurns,
		ExportedSVGCount: svgCount,
		MP4OutputPath:    mp4ArtifactPath,
		Slides:           slides,
	}
	planBytes, merr := json.MarshalIndent(planManifest, "", "  ")
	if merr != nil {
		return out, merr
	}
	planBytes = append(planBytes, '\n')
	out.primaryBytes = planBytes
	if writeOutputs {
		planName := defaultStr(gn.Task.OutputPath, "slideshow-plan.json")
		if strings.HasSuffix(strings.ToLower(planName), ".mp4") {
			planName = strings.TrimSuffix(planName, filepath.Ext(planName)) + "-plan.json"
		}
		planArt, werr := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, planName, planBytes, "application/json")
		if werr != nil {
			return out, werr
		}
		// Put plan manifest first as primary metadata artifact, keeping SVGs and MP4 attached too
		out.artifacts = append([]enginewf.ArtifactRecord{planArt}, out.artifacts...)
	}
	return out, nil
}

// probeWAVDurationPureGo parses standard RIFF/WAVE headers via bounded streaming reads
// using int64 offsets (preventing unbounded RAM reads and 32-bit chunkSize wraparound, D-HIGH-05).
func probeWAVDurationPureGo(path string) (float64, bool) {
	if !strings.EqualFold(filepath.Ext(path), ".wav") {
		return 0, false
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 44 {
		return 0, false
	}
	fileSize := fi.Size()
	var riffHdr [12]byte
	if _, err := io.ReadFull(f, riffHdr[:]); err != nil {
		return 0, false
	}
	if string(riffHdr[0:4]) != "RIFF" || string(riffHdr[8:12]) != "WAVE" {
		return 0, false
	}
	var byteRate uint32
	var dataSize uint32
	var off int64 = 12
	for chunks := 0; chunks < 4096 && off+8 <= fileSize; chunks++ {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			break
		}
		var ch [8]byte
		if _, err := io.ReadFull(f, ch[:]); err != nil {
			break
		}
		chunkID := string(ch[0:4])
		chunkSize := int64(binary.LittleEndian.Uint32(ch[4:8]))
		off += 8
		if chunkSize < 0 || off+chunkSize > fileSize {
			break
		}
		if chunkID == "fmt " && chunkSize >= 16 {
			var fmtBuf [16]byte
			if _, err := io.ReadFull(f, fmtBuf[:]); err != nil {
				break
			}
			byteRate = binary.LittleEndian.Uint32(fmtBuf[8:12])
		} else if chunkID == "data" {
			dataSize = uint32(chunkSize)
		}
		step := chunkSize
		if step%2 == 1 {
			step++
		}
		if step < 0 {
			break
		}
		off += step
	}
	if byteRate > 0 && dataSize > 0 {
		return float64(dataSize) / float64(byteRate), true
	}
	return 0, false
}
