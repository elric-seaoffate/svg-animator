package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitDBWithSpacesHashAndUnicodePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Projects #1", "café studio")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "studio_library.db")
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed for path with spaces/hash/unicode %q: %v", dbPath, err)
	}
	defer CloseDB()

	saved, err := SaveProject(ProjectRecord{
		ProjectSummary: ProjectSummary{
			Name:         "Unicode Café Project #1",
			Description:  "Stage 20-M1 path verification",
			CanvasWidth:  1280,
			CanvasHeight: 720,
		},
		SchemaJSON: `{"version":"1.2.0","nodes":[]}`,
	})
	if err != nil {
		t.Fatalf("SaveProject failed: %v", err)
	}
	loaded, err := GetProject(saved.ID)
	if err != nil {
		t.Fatalf("GetProject failed: %v", err)
	}
	if loaded.Name != "Unicode Café Project #1" {
		t.Fatalf("unexpected project name: %q", loaded.Name)
	}
}
