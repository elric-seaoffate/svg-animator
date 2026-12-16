package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
)

func TestStage29Integrity_BuildSQLiteDSNRelativePath(t *testing.T) {
	// DBWF-004: Relative DB paths MUST resolve against cwd, NOT become file:///studio_library.db at filesystem root
	dsn := appruntime.BuildSQLiteDSN("studio_library.db")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	wantSub := filepath.ToSlash(filepath.Join(wd, "studio_library.db"))
	if !strings.Contains(dsn, wantSub) {
		t.Fatalf("DBWF-004 REGRESSION: relative BuildSQLiteDSN produced %q (expected to contain %q)", dsn, wantSub)
	}
	// Windows drive-letter paths must remain preserved cleanly (not mangled with Linux cwd)
	winDSN := appruntime.BuildSQLiteDSN(`C:\Users\Test User\studio_library.db`)
	if !strings.Contains(winDSN, "C:/Users/Test%20User/studio_library.db") {
		t.Fatalf("Windows drive path mangled: %q", winDSN)
	}
}

func TestStage29Integrity_InitDBReinitAndTransactionalDelete(t *testing.T) {
	p1 := filepath.Join(t.TempDir(), "first.db")
	p2 := filepath.Join(t.TempDir(), "second.db")

	if err := InitDB(p1); err != nil {
		t.Fatalf("InitDB(p1): %v", err)
	}
	// DBWF-021 / ARCH-013: Re-initializing without CloseDB closes the prior connection cleanly
	if err := InitDB(p2); err != nil {
		t.Fatalf("InitDB(p2): %v", err)
	}
	defer CloseDB()

	// Save component with 2 revisions and verify transactional DeleteComponent removes both cleanly
	if _, err := SaveComponent(ComponentRecord{
		ComponentSummary: ComponentSummary{
			ComponentID:   "s29-comp",
			Name:          "Stage 29 Comp",
			LatestVersion: "1.0.0",
		},
		DefinitionJSON: `{"qualifiedName":"s29.comp","version":"1.0.0"}`,
	}); err != nil {
		t.Fatalf("SaveComponent v1: %v", err)
	}
	if _, err := SaveComponent(ComponentRecord{
		ComponentSummary: ComponentSummary{
			ComponentID:   "s29-comp",
			Name:          "Stage 29 Comp",
			LatestVersion: "1.1.0",
		},
		DefinitionJSON: `{"qualifiedName":"s29.comp","version":"1.1.0"}`,
	}); err != nil {
		t.Fatalf("SaveComponent v2: %v", err)
	}

	if _, err := DeleteComponent("s29-comp", false); err != nil {
		t.Fatalf("DeleteComponent: %v", err)
	}
	revs, err := ListComponentRevisions("s29-comp")
	if err != nil {
		t.Fatalf("ListComponentRevisions: %v", err)
	}
	if len(revs) != 0 {
		t.Fatalf("expected 0 revisions after transactional delete, got %d", len(revs))
	}
}
