package scene

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestStage36A1_ADV_A02_DemoHTMLUsesTextContentNotInnerHTML(t *testing.T) {
	s := NewScene()
	n := s.CreateNode(Node{Name: "Status", Shape: "rect", X: 50, Y: 50, Width: 100, Height: 40, Text: `<img src=x onerror=marker()>`}, nil, false)
	if err := s.AddParameter(WidgetParameter{
		Name:     "status-node-text",
		Type:     "text",
		Target:   "node-" + string(n.ID),
		Property: "text",
		Default:  `<img src=x onerror=marker()>`,
	}); err != nil {
		t.Fatalf("AddParameter failed: %v", err)
	}
	rawSVG, err := s.CompileSVG(SVGCompileOptions{WidgetIsolated: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG failed: %v", err)
	}
	zipBytes, err := BuildWidgetPackageZip(s, "xss-demo", rawSVG, "// runtime")
	if err != nil {
		t.Fatalf("BuildWidgetPackageZip failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader failed: %v", err)
	}
	var demoHTML string
	for _, f := range zr.File {
		if f.Name == "demo.html" || strings.HasSuffix(f.Name, "/demo.html") {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open demo.html: %v", err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			demoHTML = string(b)
		}
	}
	if demoHTML == "" {
		t.Fatalf("demo.html missing from widget package")
	}
	if strings.Contains(demoHTML, "labelRow.innerHTML =") || strings.Contains(demoHTML, "document.body.innerHTML =") {
		t.Fatalf("demo.html still uses unsafe innerHTML with untrusted parameter/error values")
	}
	if !strings.Contains(demoHTML, "valSpan.textContent =") || !strings.Contains(demoHTML, "nameSpan.textContent =") {
		t.Fatalf("demo.html must populate parameter name/value via textContent")
	}
}

func TestStage36A1_ADV_A03_IsolateSVGWidgetStripsDisguisedScriptsAndEscapesManifest(t *testing.T) {
	hostileSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` +
		`<script data-x="application/json" id="sva-widget-manifest">marker1()</script>` +
		`<script>marker2()</script >` +
		`<script type="application/json" id="sva-widget-manifest" onload="marker3()">{"schemaVersion":1,"parameters":[{"name":"p","default":"<img src=x>"}]}</script>` +
		`<rect id="r1" width="50" height="50"/></svg>`

	isolated, _, err := IsolateSVGWidget(hostileSVG, WidgetIsolationOptions{
		InstanceID: "inst1",
		Prefix:     `bad"onload="x__`,
	})
	if err != nil {
		t.Fatalf("IsolateSVGWidget error: %v", err)
	}
	for _, forbidden := range []string{"marker1()", "marker2()", "marker3()", `onload="`, `"<img`} {
		if strings.Contains(isolated, forbidden) {
			t.Fatalf("isolated SVG leaked forbidden content %q:\n%s", forbidden, isolated)
		}
	}
	if !strings.Contains(isolated, `<script type="application/json" id="bad-onload--x__sva-widget-manifest">`) {
		t.Fatalf("expected sanitized prefix and re-serialized manifest script:\n%s", isolated)
	}
}

func TestStage36A1_ADV_A09_CompileSVGRejectsUnsafeImageHrefAndExternalColorURL(t *testing.T) {
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 200, Height: 100, BgColor: `url(https://evil.example/bg.svg#p)`})
	s.CreateNode(Node{Name: "N1", Shape: "rect", X: 50, Y: 50, Width: 80, Height: 40, Fill: `url(https://evil.example/n.svg#f)`, Stroke: "#38bdf8"}, nil, false)
	if _, err := s.CreateImage(Image{Name: "BadImg", X: 50, Y: 50, Width: 40, Height: 40, Src: "javascript:marker()"}); err != nil {
		t.Fatalf("CreateImage javascript failed: %v", err)
	}
	if _, err := s.CreateImage(Image{Name: "BadSVGData", X: 50, Y: 50, Width: 40, Height: 40, Src: "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4="}); err != nil {
		t.Fatalf("CreateImage svg+xml failed: %v", err)
	}
	if _, err := s.CreateImage(Image{Name: "GoodPNG", X: 50, Y: 50, Width: 40, Height: 40, Src: "data:image/png;base64,iVBORw0KGgo="}); err != nil {
		t.Fatalf("CreateImage good png failed: %v", err)
	}

	compiled, err := s.CompileSVG(SVGCompileOptions{DTSafeMode: false, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG failed: %v", err)
	}
	for _, forbidden := range []string{"evil.example", "javascript:", "data:image/svg+xml"} {
		if strings.Contains(compiled, forbidden) {
			t.Fatalf("CompileSVG(dtSafe=false) leaked %q:\n%s", forbidden, compiled)
		}
	}
	if !strings.Contains(compiled, "data:image/png;base64,iVBORw0KGgo=") {
		t.Fatalf("CompileSVG unexpectedly stripped valid raster PNG data URI")
	}
}

func TestStage36A1_PostReviewA2_A5_IsolateScriptReconstructionAndLiteColors(t *testing.T) {
	// A #2 / S36A2-INT-02: Deeply nested (10-layer) <scr<script>ipt> reconstruction and <svg:script> namespace-prefixed tags
	deepOpen := strings.Repeat("<scr", 10) + "<script>" + strings.Repeat("ipt>", 10)
	deepClose := strings.Repeat("</scr", 10) + "<script>" + strings.Repeat("ipt>", 10)
	malformed := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:svg="http://www.w3.org/2000/svg">` + deepOpen + `marker1()` + deepClose + `<svg:script>marker2()</svg:script><rect width="10" height="10"/></svg>`
	iso, _, _ := IsolateSVGWidget(malformed, WidgetIsolationOptions{InstanceID: "test"})
	low := strings.ToLower(iso)
	if strings.Contains(low, "<script") || strings.Contains(low, ":script") || strings.Contains(low, "marker1") || strings.Contains(low, "marker2") {
		t.Fatalf("Post-Review A #2 regression: executable script survived IsolateSVGWidget:\n%s", iso)
	}

	// A #5: text-lite BgColor/BorderColor and gauge-lite Thresholds/WarnColor/CritColor sanitized in CompileSVG
	s := NewScene()
	bgOp := 1.0
	val := 80.0
	warn := 50.0
	crit := 75.0
	_ = s.CreateLiteEffect(LiteEffect{
		Kind:        "text-lite",
		Name:        "T1",
		Variant:     "rect",
		LabelText:   "Hi",
		X:           100,
		Y:           50,
		Width:       100,
		Height:      40,
		Color:       "#ffffff",
		BgColor:     "url(https://evil.example/bg.svg#p)",
		BgOpacity:   &bgOp,
		BorderColor: "url(https://evil.example/bd.svg#p)",
		StrokeWidth: 2,
	})
	_ = s.CreateLiteEffect(LiteEffect{
		Kind:          "gauge-lite",
		Name:          "G1",
		Variant:       "ring",
		X:             100,
		Y:             100,
		Width:         80,
		Height:        80,
		Color:         "#22c55e",
		UseThresholds: true,
		Value:         &val,
		WarnThreshold: &warn,
		WarnColor:     "url(https://evil.example/w.svg#p)",
		CritThreshold: &crit,
		CritColor:     "url(https://evil.example/c.svg#p)",
		Thresholds:    []GaugeThresholdBand{{Enabled: true, Value: 50, Color: "url(https://evil.example/t1.svg#p)"}},
	})
	compiled, err := s.CompileSVG(SVGCompileOptions{DTSafeMode: false, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG failed: %v", err)
	}
	if strings.Contains(compiled, "evil.example") {
		t.Fatalf("Post-Review A #5 regression: CompileSVG leaked external url() in lite colors:\n%s", compiled)
	}
}
