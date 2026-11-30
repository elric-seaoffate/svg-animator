package db

import (
	"path/filepath"
	"testing"
)

func TestStage19M1_RecoveryDraftIsolation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_recovery.db")
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer CloseDB()

	// Create one ordinary project
	savedProj, err := SaveProject(ProjectRecord{
		ProjectSummary: ProjectSummary{
			Name:         "Ordinary Project",
			CanvasWidth:  1280,
			CanvasHeight: 720,
		},
		SchemaJSON: `{"version":"1.2.0","nodes":[]}`,
	})
	if err != nil {
		t.Fatalf("SaveProject: %v", err)
	}

	// Save a recovery draft referencing that project and its saved version
	draft, err := SaveRecoveryDraft(RecoveryDraftRecord{
		DraftKey:          "default",
		SourceProjectID:   savedProj.ID,
		SourceProjectName: savedProj.Name,
		SourceSavedAt:     savedProj.UpdatedAt,
		SchemaJSON:        `{"version":"1.2.0","nodes":[{"id":"1","text":"Recovered"}]}`,
	})
	if err != nil {
		t.Fatalf("SaveRecoveryDraft: %v", err)
	}
	if draft.DraftSavedAt == "" {
		t.Fatalf("expected draftSavedAt to be populated")
	}

	// Ordinary project list MUST NOT include the recovery draft
	projects, err := ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != savedProj.ID {
		t.Fatalf("expected exactly 1 ordinary project, got %+v", projects)
	}

	// Ordinary project content MUST remain untouched (never silently replaced)
	projRec, err := GetProject(savedProj.ID)
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if projRec.SchemaJSON != `{"version":"1.2.0","nodes":[]}` {
		t.Fatalf("ordinary project was modified unexpectedly: %s", projRec.SchemaJSON)
	}

	// Retrieve recovery draft and verify source project + saved-version metadata
	gotDraft, err := GetRecoveryDraft("default")
	if err != nil {
		t.Fatalf("GetRecoveryDraft: %v", err)
	}
	if gotDraft == nil {
		t.Fatalf("expected recovery draft, got nil")
	}
	if gotDraft.SourceProjectID != savedProj.ID || gotDraft.SourceProjectName != savedProj.Name || gotDraft.SourceSavedAt != savedProj.UpdatedAt {
		t.Fatalf("recovery draft metadata mismatch: %+v", gotDraft)
	}

	// Delete recovery draft and confirm clean removal
	if err := DeleteRecoveryDraft("default"); err != nil {
		t.Fatalf("DeleteRecoveryDraft: %v", err)
	}
	afterDel, err := GetRecoveryDraft("default")
	if err != nil || afterDel != nil {
		t.Fatalf("expected nil draft after delete, got rec=%+v err=%v", afterDel, err)
	}
}
