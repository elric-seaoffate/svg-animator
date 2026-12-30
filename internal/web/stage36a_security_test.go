package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
)

func TestStage36A_D01_SanitizeStyleEntityAndCSSEscapeXSS(t *testing.T) {
	payloads := []struct {
		name string
		in   string
	}{
		{
			name: "html_entity_style_breakout_img_onerror",
			in:   `<svg xmlns="http://www.w3.org/2000/svg"><style>&lt;/style&gt;&lt;img src=x onerror=alert(1)&gt;</style></svg>`,
		},
		{
			name: "html_entity_svg_onload_with_expression",
			in:   `<svg xmlns="http://www.w3.org/2000/svg"><style>a{x:expression(1)}&lt;svg onload="alert(1)"/&gt;</style></svg>`,
		},
		{
			name: "css_hex_escape_img_onerror",
			in:   `<svg xmlns="http://www.w3.org/2000/svg"><style>a{x:expression(1)}\3c img src=x onerror=alert(1)\3e</style></svg>`,
		},
		{
			name: "cdata_style_breakout",
			in:   `<svg xmlns="http://www.w3.org/2000/svg"><style><![CDATA[</style><script>alert(1)</script>]]></style></svg>`,
		},
	}

	for _, tc := range payloads {
		t.Run(tc.name, func(t *testing.T) {
			out := sanitizeSVGMarkup(tc.in)
			lower := strings.ToLower(out)
			if strings.Contains(lower, "<img") || strings.Contains(lower, "<script") || strings.Contains(lower, "<svg onload") {
				t.Fatalf("XSS payload survived sanitizeSVGMarkup: %s", out)
			}
			// Verify no unescaped '<' appears inside <style>...</style>
			sIdx := strings.Index(lower, "<style>")
			eIdx := strings.Index(lower, "</style>")
			if sIdx >= 0 && eIdx > sIdx {
				inner := lower[sIdx+len("<style>") : eIdx]
				if strings.Contains(inner, "<") {
					t.Fatalf("raw '<' survived inside <style> block: %q", inner)
				}
			}
		})
	}
}

func TestStage36A_D03_SanitizePresentationAttrsAndSMIL(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		forbidden string
	}{
		{
			name:      "filter_external_https",
			in:        `<svg xmlns="http://www.w3.org/2000/svg"><rect filter="url(https://evil.example/x.svg#f)" width="10" height="10"/></svg>`,
			forbidden: "evil.example",
		},
		{
			name:      "fill_protocol_relative",
			in:        `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(//evil.example/track.svg#g)" width="10" height="10"/></svg>`,
			forbidden: "evil.example",
		},
		{
			name:      "cursor_external_url",
			in:        `<svg xmlns="http://www.w3.org/2000/svg"><g cursor="url(https://evil.example/c.cur), auto"/></svg>`,
			forbidden: "evil.example",
		},
		{
			name:      "smil_set_style",
			in:        `<svg xmlns="http://www.w3.org/2000/svg"><rect><set attributeName="style" to="background:url(https://evil.example/x)"/></rect></svg>`,
			forbidden: "evil.example",
		},
		{
			name:      "smil_animate_filter_url",
			in:        `<svg xmlns="http://www.w3.org/2000/svg"><rect><animate attributeName="filter" to="url(https://evil.example/x#f)"/></rect></svg>`,
			forbidden: "evil.example",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := sanitizeSVGMarkup(tc.in)
			if strings.Contains(strings.ToLower(out), tc.forbidden) {
				t.Fatalf("external URL survived sanitization: %s", out)
			}
		})
	}

	// Internal fragment references (#grad1) must remain intact!
	safe := `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(#grad1)" filter="url(#shadow1)" width="10" height="10"/></svg>`
	got := sanitizeSVGMarkup(safe)
	if !strings.Contains(got, `fill="url(#grad1)"`) || !strings.Contains(got, `filter="url(#shadow1)"`) {
		t.Fatalf("legitimate local fragment url(#...) was stripped: %s", got)
	}
}

func TestStage36A_D21_NormalizeExternalOriginDefaultPorts(t *testing.T) {
	got, err := normalizeExternalOrigin("https://Studio.Example.com:443/")
	if err != nil || got != "https://studio.example.com" {
		t.Fatalf("expected https://studio.example.com, got %q (err=%v)", got, err)
	}
	got, err = normalizeExternalOrigin("http://studio.example.com:80")
	if err != nil || got != "http://studio.example.com" {
		t.Fatalf("expected http://studio.example.com, got %q (err=%v)", got, err)
	}
	got, err = normalizeExternalOrigin("https://studio.example.com:8443")
	if err != nil || got != "https://studio.example.com:8443" {
		t.Fatalf("expected non-default port preserved, got %q (err=%v)", got, err)
	}
}

func TestStage36A_D13_OutputStorageSweepsOrphanAgentScratch(t *testing.T) {
	scratch := t.TempDir()
	orphan := filepath.Join(scratch, "agent-render-dead1234")
	keep := filepath.Join(scratch, "unrelated-dir")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(keep, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = NewOutputStorageManager(OutputStorageConfig{ScratchDir: scratch}, "")

	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("expected orphaned agent-render-* dir to be swept on startup")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("expected unrelated dir to remain untouched: %v", err)
	}
}

func TestStage36A_D09_MatchesFileURLRejectsUNCHost(t *testing.T) {
	if appruntime.MatchesFileURL("file://evil.example/tmp/index.html", "file:///tmp/index.html") {
		t.Fatalf("MatchesFileURL must reject non-empty host (Windows UNC bypass)")
	}
	if !appruntime.MatchesFileURL("file:///tmp/index.html", "file:///tmp/index.html") {
		t.Fatalf("MatchesFileURL must allow identical local file:/// URL")
	}
}

func TestStage36A_C13_NormalizeDTPackSceneKeyAndFilename(t *testing.T) {
	key := normalizeDTPackSceneKey("_My App (v2)+&")
	if key == "" || key[0] < 'a' || key[0] > 'z' {
		t.Fatalf("C-13 regression: normalizeDTPackSceneKey returned invalid leading char: %q", key)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="100" height="100" fill="#1e293b"/></svg>`
	if _, err := appwf.BuildDTPack(key, "_My App (v2)+&", key+".svg", []byte(svg)); err != nil {
		t.Fatalf("C-13 regression: BuildDTPack failed with normalized key=%q filename=%q: %v", key, key+".svg", err)
	}
}
