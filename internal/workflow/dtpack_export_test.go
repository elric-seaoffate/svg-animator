package workflow

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gopkg.in/yaml.v3"
)

func TestBuildDTPack_DeterministicAndValidStructure(t *testing.T) {
	sc := scene.NewScene()
	sc.SetCanvas(scene.CanvasConfig{Width: 320, Height: 240, BgColor: "#0a0e1a", Duration: 4})
	spec := geometry.PrimitiveSpec{
		Kind:         "regular-polygon",
		Sides:        6,
		CornerRadius: 6,
	}
	sc.CreateNode(scene.Node{
		Name:        "hex-panel",
		X:           50,
		Y:           50,
		Width:       144,
		Height:      144,
		Fill:        "#0f172a",
		Stroke:      "#38bdf8",
		StrokeWidth: 2.5,
		Primitive:   &spec,
	}, nil, false)
	svgStr, err := sc.CompileSVG(scene.SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG(DTSafeMode) failed: %v", err)
	}

	pack1, err := BuildDTPack("core-router-hud", "Core Router HUD", "core-router-hud.svg", []byte(svgStr))
	if err != nil {
		t.Fatalf("BuildDTPack failed: %v", err)
	}
	pack2, err := BuildDTPack("core-router-hud", "Core Router HUD", "core-router-hud.svg", []byte(svgStr))
	if err != nil {
		t.Fatalf("BuildDTPack second call failed: %v", err)
	}
	if !bytes.Equal(pack1, pack2) {
		t.Fatalf("BuildDTPack is not deterministic across identical inputs")
	}

	zr, err := zip.NewReader(bytes.NewReader(pack1), int64(len(pack1)))
	if err != nil {
		t.Fatalf("zip.NewReader failed: %v", err)
	}
	if len(zr.File) != 3 {
		t.Fatalf("expected 3 entries in .dtpack, got %d", len(zr.File))
	}

	entries := map[string][]byte{}
	for _, f := range zr.File {
		if f.Modified.UTC().Year() != 1980 {
			t.Errorf("expected deterministic 1980 timestamp for %s, got %v", f.Name, f.Modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		entries[f.Name] = data
	}

	var desc dtPackDescriptor
	if err := json.Unmarshal(entries["dtpack.json"], &desc); err != nil {
		t.Fatalf("unmarshal dtpack.json: %v", err)
	}
	if desc.Format != "dt-pack-v1" || desc.SchemaVersion != 1 {
		t.Fatalf("unexpected dtpack format=%q schema_version=%d", desc.Format, desc.SchemaVersion)
	}
	if desc.Manifest != "scene-manifest.yaml" || desc.SVG != "core-router-hud.svg" {
		t.Fatalf("unexpected descriptor refs: %+v", desc)
	}
	if len(desc.Files) != 2 {
		t.Fatalf("expected 2 files[] entries, got %d", len(desc.Files))
	}
	for _, fe := range desc.Files {
		raw, ok := entries[fe.Path]
		if !ok {
			t.Fatalf("descriptor references missing file %q", fe.Path)
		}
		if fe.Size != int64(len(raw)) {
			t.Errorf("size mismatch for %s: desc=%d actual=%d", fe.Path, fe.Size, len(raw))
		}
		if fe.SHA256 != enginewf.ContentSHA256(raw) {
			t.Errorf("sha256 mismatch for %s: desc=%s actual=%s", fe.Path, fe.SHA256, enginewf.ContentSHA256(raw))
		}
	}

	var man dtSceneManifest
	if err := yaml.Unmarshal(entries["scene-manifest.yaml"], &man); err != nil {
		t.Fatalf("unmarshal scene-manifest.yaml: %v", err)
	}
	if man.Format != "dt-scene-v1" || man.SchemaVersion != 1 || man.SceneID != "core-router-hud" || man.Scene.SVG != "core-router-hud.svg" || man.Revision != 1 {
		t.Fatalf("unexpected scene-manifest.yaml: %+v", man)
	}
}

func TestBuildDTPack_RejectsUnsafeSVGAndInvalidInputs(t *testing.T) {
	cases := []struct {
		name string
		key  string
		svg  string
	}{
		{
			name: "script_tag",
			key:  "bad-script",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="10" height="10"/><script type="application/json">{}</script></svg>`,
		},
		{
			name: "smil_animate",
			key:  "bad-smil",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="10" height="10"><animate attributeName="opacity" from="0" to="1" dur="1s"/></rect></svg>`,
		},
		{
			name: "foreignObject",
			key:  "bad-fo",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><foreignObject id="f1" width="10" height="10"><div/></foreignObject></svg>`,
		},
		{
			name: "css_url_in_style",
			key:  "bad-css",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><style>rect{background:url(https://evil.example/x.png);}</style><rect id="r1" width="10" height="10"/></svg>`,
		},
		{
			name: "oversized_svg",
			key:  "bad-size",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="10" height="10"/><desc>` + strings.Repeat("A", 1024*1024+32) + `</desc></svg>`,
		},
		{
			name: "invalid_scene_key",
			key:  "../escape",
			svg:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="10" height="10"/></svg>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildDTPack(tc.key, "Test", "scene.svg", []byte(tc.svg)); err == nil {
				t.Fatalf("expected BuildDTPack to reject %s, but it succeeded", tc.name)
			}
		})
	}
}
