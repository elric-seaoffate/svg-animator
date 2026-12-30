package web

import (
	"strings"
	"testing"
)

func TestStage36A1_ADV_A04_NestedStyleTagBypass(t *testing.T) {
	payload := `<svg xmlns="http://www.w3.org/2000/svg"><style><style></style>@import url("https://evil.example/a.css"); rect{fill:url("https://evil.example/b.svg#g")}</style><rect width="10" height="10"/></svg>`
	got := sanitizeSVGMarkup(payload)
	if strings.Contains(got, "evil.example") || strings.Contains(strings.ToLower(got), "@import") {
		t.Fatalf("nested <style><style></style> bypassed CSS sanitization: %s", got)
	}
}

func TestStage36A1_ADV_A05_CSSStringCommentImageSetAndBackslashURLs(t *testing.T) {
	cases := []struct {
		name string
		svg  string
	}{
		{
			name: "css_string_wrapped_comment_in_style",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><style>a{content:"/*"} rect{fill:url("https://evil.example/x.svg#g")} b{content:"*/"}</style><rect width="10" height="10"/></svg>`,
		},
		{
			name: "css_string_wrapped_comment_inline_style",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><rect style="content:'/*';background:url(https://evil.example/track);--x:'*/'" width="10" height="10"/></svg>`,
		},
		{
			name: "css_image_set_external",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{background-image:image-set("https://evil.example/beacon.png" 1x)}</style><rect width="10" height="10"/></svg>`,
		},
		{
			name: "backslash_protocol_relative_href",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg"><image href="\\evil.example/x.png" width="10" height="10"/><image href="/\evil.example/y.png" width="10" height="10"/><image href="\/evil.example/z.png" width="10" height="10"/></svg>`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeSVGMarkup(tc.svg)
			if strings.Contains(got, "evil.example") {
				t.Fatalf("payload %q survived sanitizeSVGMarkup: %s", tc.name, got)
			}
		})
	}
}

func TestStage36A1_ADV_A11_PreservesCSSChildCombinatorWhileBlockingBreakout(t *testing.T) {
	safeSVG := `<svg xmlns="http://www.w3.org/2000/svg"><style>.a > .b { fill: #22c55e; } #opt-mb-outer > g { opacity: 0.8; }</style><g class="a"><rect class="b" width="10" height="10"/></g></svg>`
	got := sanitizeSVGMarkup(safeSVG)
	if !strings.Contains(got, ".a > .b") || !strings.Contains(got, "#opt-mb-outer > g") {
		t.Fatalf("legitimate CSS '>' child combinator was corrupted: %s", got)
	}
	if strings.Contains(got, "/*gt*/") {
		t.Fatalf("unexpected /*gt*/ replacement in sanitized CSS: %s", got)
	}
	hostile := `<svg xmlns="http://www.w3.org/2000/svg"><style>body{color:red}--><![CDATA[</style><script>marker()</script>]]></style></svg>`
	gotHostile := sanitizeSVGMarkup(hostile)
	if strings.Contains(strings.ToLower(gotHostile), "<script") || strings.Contains(gotHostile, "-->") || strings.Contains(gotHostile, "]]>") {
		t.Fatalf("style breakout token survived sanitizeSVGMarkup: %s", gotHostile)
	}
}

func TestStage36A1_ADV_A12_SMILAnimateColorAndByAttributeBlocked(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><a id="a1"><animateColor attributeName="href" by="javascript:marker()"/><set attributeName="formaction" to="https://evil.example/x"/><animate attributeName="fill" by="url(https://evil.example/p.svg#g)"/></a></svg>`
	got := sanitizeSVGMarkup(svg)
	if strings.Contains(strings.ToLower(got), "animatecolor") || strings.Contains(got, "evil.example") || strings.Contains(strings.ToLower(got), "javascript:") {
		t.Fatalf("dangerous SMIL animateColor/by/formaction survived: %s", got)
	}
}

func TestStage36A1_ADV_A09_SanitizeWidgetSVGMarkupPreservesValidManifestOnly(t *testing.T) {
	// Valid manifest with angle brackets inside string value (escaped safely by json.Marshal)
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/x.png"/><script>marker()</script><script type="application/json" id="inst__sva-widget-manifest">{"schemaVersion":1,"parameters":[{"name":"p1","default":"<img src=x>"}]}</script></svg>`
	got := sanitizeWidgetSVGMarkup(svg)
	if strings.Contains(got, "evil.example") || strings.Contains(got, "marker()") {
		t.Fatalf("hostile content survived sanitizeWidgetSVGMarkup: %s", got)
	}
	if !strings.Contains(got, `id="inst__sva-widget-manifest"`) {
		t.Fatalf("valid widget manifest was stripped unexpectedly: %s", got)
	}
	if strings.Contains(got, `"<img`) {
		t.Fatalf("manifest JSON was not safely unicode-escaped: %s", got)
	}
	// Raw </script> breakout inside manifest fails closed (drops malformed manifest)
	broken := `<svg xmlns="http://www.w3.org/2000/svg"><script type="application/json" id="inst__sva-widget-manifest">{"a":"</script><img src=x onerror=marker()>"}</script></svg>`
	gotBroken := sanitizeWidgetSVGMarkup(broken)
	if strings.Contains(gotBroken, "marker()") || strings.Contains(gotBroken, "onerror") {
		t.Fatalf("malformed </script> breakout survived sanitizeWidgetSVGMarkup: %s", gotBroken)
	}
}

func TestStage36A1_H08_AgentExportHTMLSanitizesSVG(t *testing.T) {
	tmpDir := t.TempDir()
	storage := NewOutputStorageManager(OutputStorageConfig{TempDir: tmpDir}, tmpDir)
	data, filename, contentType, status, errCode, errMsg := executeAgentExport(
		t.Context(),
		agentExportRequest{
			Format:    "html",
			Width:     120,
			Height:    40,
			SVGMarkup: `<svg xmlns="http://www.w3.org/2000/svg"><style><style></style>@import url("https://evil.example/x.css");</style><rect width="120" height="40" onclick="marker()"/></svg>`,
		},
		"html",
		nil,
		storage,
	)
	if status != 0 || errCode != "" {
		t.Fatalf("expected executeAgentExport(html) success, got status=%d code=%s msg=%s", status, errCode, errMsg)
	}
	if !strings.HasSuffix(filename, ".html") || !strings.Contains(contentType, "text/html") {
		t.Fatalf("unexpected filename/contentType: %s / %s", filename, contentType)
	}
	resp := string(data)
	if strings.Contains(resp, "evil.example") || strings.Contains(resp, "onclick") || strings.Contains(resp, "marker()") {
		t.Fatalf("executeAgentExport(html) emitted unsanitized SVG markup: %s", resp)
	}
}

func TestStage36A1_PostReviewA1_StyleChunkSplittingBypassBlocked(t *testing.T) {
	payloads := []struct {
		name      string
		svg       string
		forbidden []string
	}{
		{
			name:      "cdata_split_import",
			svg:       `<svg xmlns="http://www.w3.org/2000/svg"><style>@imp<![CDATA[ort "https://evil.example/a.css";]]></style></svg>`,
			forbidden: []string{"@import", "evil.example"},
		},
		{
			name:      "pi_split_url",
			svg:       `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{fill:u<?x?>rl("https://evil.example/track.svg#g")}</style></svg>`,
			forbidden: []string{"evil.example"},
		},
		{
			name:      "nested_tag_split_image_set",
			svg:       `<svg xmlns="http://www.w3.org/2000/svg"><style>rect{background-image:image-s<b/>et("https://evil.example/beacon.png" 1x)}</style></svg>`,
			forbidden: []string{"image-set", "evil.example"},
		},
	}
	for _, tc := range payloads {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeSVGMarkup(tc.svg)
			low := strings.ToLower(got)
			for _, f := range tc.forbidden {
				if strings.Contains(low, strings.ToLower(f)) {
					t.Fatalf("Post-Review A #1 chunk-splitting bypass survived (%q): %s", f, got)
				}
			}
		})
	}
}
