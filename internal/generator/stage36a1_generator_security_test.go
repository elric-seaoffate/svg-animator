package generator

import (
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/effects"
)

func TestStage36A1_ADV_A08_FrameMouldingDataAndTripleHyphenComment(t *testing.T) {
	hostileMoulding := `"/><script>marker()</script><image x="`
	svg := BuildStandaloneSVG(200, 120, "image/png", "iVBORw0KGgo=", Options{
		Duration:          "5.0s",
		LoopMode:          "loop---break",
		FrameStyle:        "tiled",
		FrameDepth:        24,
		FrameMouldingData: hostileMoulding,
	})
	if strings.Contains(svg, "<script>") || strings.Contains(svg, "marker()") {
		t.Fatalf("BuildStandaloneSVG allowed FrameMouldingData injection: %s", svg)
	}
	if strings.Contains(svg, "loop--") {
		t.Fatalf("sanitizeXMLCommentText left double hyphen in XML comment: %s", svg)
	}

	// Direct caller to effects.BuildFrameMarkup must also reject hostile FrameMouldingData
	fm := effects.BuildFrameMarkup(effects.Params{
		Width:             200,
		Height:            120,
		FrameStyle:        "tiled",
		FrameDepth:        24,
		FrameMouldingData: hostileMoulding,
	})
	if strings.Contains(fm.Defs, "<script>") || strings.Contains(fm.Defs, "marker()") {
		t.Fatalf("effects.BuildFrameMarkup allowed FrameMouldingData injection: %s", fm.Defs)
	}

	// Positive test: valid raster data URI still accepted
	validURI := "data:image/png;base64,iVBORw0KGgo="
	fmOK := effects.BuildFrameMarkup(effects.Params{
		Width:             200,
		Height:            120,
		FrameStyle:        "tiled",
		FrameDepth:        24,
		FrameMouldingData: validURI,
	})
	if !strings.Contains(fmOK.Defs, validURI) {
		t.Fatalf("effects.BuildFrameMarkup rejected valid raster FrameMouldingData")
	}
}
