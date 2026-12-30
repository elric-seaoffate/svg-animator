package sva

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestStage36A_H06_SVAValidateRejectsOverflowAndBadVersion(t *testing.T) {
	// 1. Version compatibility must fail closed on unparseable minReaderVersion
	if err := checkVersionCompatibility("v2.0.0"); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("expected ErrUnsupportedVersion for 'v2.0.0', got %v", err)
	}
	if err := checkVersionCompatibility("garbage"); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("expected ErrUnsupportedVersion for 'garbage', got %v", err)
	}
	if err := checkVersionCompatibility("1.0.0"); err != nil {
		t.Fatalf("expected 1.0.0 to be accepted, got %v", err)
	}

	// 2. Build a tiny valid ZIP, then patch its central directory ZIP64 / size fields to verify overflow rejection
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(ManifestFileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"formatVersion":"1.0.0","minReaderVersion":"1.0.0","sceneFile":"scene.json"}`))
	w2, _ := zw.Create("scene.json")
	_, _ = w2.Write([]byte(`{"canvas":{"width":100,"height":100}}`))
	_ = zw.Close()

	raw := append([]byte(nil), buf.Bytes()...)
	// Corrupt central directory entry compressed size (offset +20 from PK\x01\x02) to exceed len(raw)
	cdIdx := bytes.Index(raw, []byte{0x50, 0x4b, 0x01, 0x02})
	if cdIdx < 0 {
		t.Fatal("central directory header not found")
	}
	binary.LittleEndian.PutUint32(raw[cdIdx+20:cdIdx+24], 0x7fffffff)
	if _, err := Validate(raw); err == nil {
		t.Fatalf("expected Validate to reject entry with CompressedSize64 > len(archive)")
	}
}
