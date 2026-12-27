package sva

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

func TestStage35_SVAPreservesThemeTokensAndDedupesBgCollision(t *testing.T) {
	tinyPNG := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	studioState := map[string]any{
		"version": "1.2.0",
		"canvas":  map[string]any{"width": 320, "height": 180, "bgColor": "#0f172a"},
		"loadedPhoto": map[string]any{
			"filename":      "image_1", // collides with assets/image_1.png if not prefixed (DB-01)
			"mime":          "image/png",
			"b64":           tinyPNG,
			"naturalWidth":  1,
			"naturalHeight": 1,
		},
		"images": []map[string]any{
			{"id": "image-1", "name": "icon", "src": tinyPNG, "mime": "image/png", "x": 50, "y": 50, "width": 32, "height": 32, "opacity": 1},
		},
		"theme": map[string]any{
			"name":    "Obsidian Ops",
			"version": "1.1.0",
			"palette": map[string]string{"bg": "#0b1220", "accent": "#f59e0b"},
		},
	}
	rawJSON, err := json.Marshal(studioState)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	proj, err := BuildProjectFromStudioState("ThemeTest", "Stage 35", rawJSON)
	if err != nil {
		t.Fatalf("BuildProjectFromStudioState: %v", err)
	}
	if len(proj.Assets) != 2 {
		t.Fatalf("expected 2 distinct bundled assets (bg + image-1), got %d: %v", len(proj.Assets), proj.Assets)
	}
	encoded, err := Encode(proj)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	decoded, err := Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.Scene.Theme == nil || decoded.Scene.Theme.Name != "Obsidian Ops" || decoded.Scene.Theme.Palette["accent"] != "#f59e0b" {
		t.Fatalf("Theme lost across SVA round-trip: %+v", decoded.Scene.Theme)
	}
	snap := decoded.Scene.ToSnapshot()
	if snap.Theme == nil || snap.Theme.Palette["bg"] != "#0b1220" {
		t.Fatalf("ToSnapshot lost Theme: %+v", snap.Theme)
	}
	restoredJSON, err := ExtractStudioState(decoded)
	if err != nil {
		t.Fatalf("ExtractStudioState: %v", err)
	}
	var restored struct {
		Theme *scene.ThemeConfig `json:"theme"`
	}
	if err := json.Unmarshal(restoredJSON, &restored); err != nil {
		t.Fatalf("Unmarshal restored: %v", err)
	}
	if restored.Theme == nil || restored.Theme.Palette["accent"] != "#f59e0b" {
		t.Fatalf("ExtractStudioState omitted Theme: %+v", restored.Theme)
	}
}

func TestStage35_SVARejectsCumulativeMultiEntryZipBomb(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mf, _ := zw.Create(ManifestFileName)
	_, _ = mf.Write([]byte(`{"format":"svg-animator-sva","version":"1.0.0","minReaderVersion":"1.0.0","name":"bomb","scene":"scene.json"}`))
	sf, _ := zw.Create(SceneFileName)
	_, _ = sf.Write([]byte(`{"schemaVersion":"1.0.0","canvas":{"width":200,"height":200}}`))

	// Write three 900 KiB all-zero entries (each <= 1 MiB individual threshold, aggregate 2.7 MiB > 1 MiB with >100:1 ratio).
	chunk := bytes.Repeat([]byte{'A'}, 900*1024)
	for i := 0; i < 3; i++ {
		w, err := zw.Create("assets/pad_" + string(rune('a'+i)) + ".bin")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, _ = w.Write(chunk)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := Validate(buf.Bytes())
	if !errors.Is(err, ErrZipBombAttempt) {
		t.Fatalf("expected ErrZipBombAttempt on cumulative high-ratio archive, got %v", err)
	}
}
