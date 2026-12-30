package sva

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestStage36A1_D_HIGH04_SVARejectsDuplicateEntriesAndBackslashPaths(t *testing.T) {
	manifestJSON := []byte(`{"format":"sva","formatVersion":"1.0.0","sceneVersion":"1.2.0","scenePath":"scene.json"}`)
	sceneJSON := []byte(`{"canvas":{"width":800,"height":600}}`)

	// 1. Duplicate normalized entry must fail closed
	var dupBuf bytes.Buffer
	zw := zip.NewWriter(&dupBuf)
	for _, ent := range []struct {
		name string
		data []byte
	}{
		{"manifest.json", manifestJSON},
		{"./manifest.json", manifestJSON},
		{"scene.json", sceneJSON},
	} {
		w, _ := zw.Create(ent.name)
		_, _ = w.Write(ent.data)
	}
	_ = zw.Close()

	if _, err := Validate(dupBuf.Bytes()); err == nil {
		t.Fatalf("expected duplicate normalized entry in .sva archive to be rejected")
	}

	// 2. Backslash or drive-letter path must fail closed
	var bsBuf bytes.Buffer
	zw2 := zip.NewWriter(&bsBuf)
	w1, _ := zw2.Create("manifest.json")
	_, _ = w1.Write(manifestJSON)
	w2, _ := zw2.Create(`assets\evil.png`)
	_, _ = w2.Write([]byte("x"))
	_ = zw2.Close()

	if _, err := Validate(bsBuf.Bytes()); err == nil {
		t.Fatalf("expected backslash entry path in .sva archive to be rejected")
	}

	// 3. UTF-8 BOM on manifest.json and scene.json must succeed (WIN-01 parity)
	var bomBuf bytes.Buffer
	zw3 := zip.NewWriter(&bomBuf)
	bom := []byte{0xEF, 0xBB, 0xBF}
	w3, _ := zw3.Create("manifest.json")
	_, _ = w3.Write(append(append([]byte(nil), bom...), manifestJSON...))
	w4, _ := zw3.Create("scene.json")
	_, _ = w4.Write(append(append([]byte(nil), bom...), sceneJSON...))
	_ = zw3.Close()

	if _, err := Decode(bomBuf.Bytes()); err != nil {
		t.Fatalf("expected UTF-8 BOM .sva archive to decode cleanly, got: %v", err)
	}
}
