package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	_ "modernc.org/sqlite"
)

type ProjectSummary struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	CanvasWidth  int    `json:"canvasWidth"`
	CanvasHeight int    `json:"canvasHeight"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type ProjectRecord struct {
	ProjectSummary
	SchemaJSON string `json:"schemaJson"`
}

// RecoveryDraftRecord stores an uncommitted auto-recovery draft completely separate from ordinary projects.
type RecoveryDraftRecord struct {
	DraftKey          string `json:"draftKey"`
	SourceProjectID   int64  `json:"sourceProjectId"`
	SourceProjectName string `json:"sourceProjectName"`
	SourceSavedAt     string `json:"sourceSavedAt"`
	DraftSavedAt      string `json:"draftSavedAt"`
	SchemaJSON        string `json:"schemaJson"`
}

var (
	conn *sql.DB
	mu   sync.RWMutex
)

// InitDB opens or creates the local SQLite database file and initializes the schema.
func InitDB(dbPath string) error {
	mu.Lock()
	defer mu.Unlock()

	dsn := appruntime.BuildSQLiteDSN(dbPath)
	database, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("opening sqlite db: %w", err)
	}

	database.SetMaxOpenConns(1)
	database.SetMaxIdleConns(1)

	if err := database.Ping(); err != nil {
		_ = database.Close()
		return fmt.Errorf("pinging sqlite db: %w", err)
	}

	schemaSQL := `
	CREATE TABLE IF NOT EXISTS projects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		canvas_width INTEGER NOT NULL DEFAULT 1280,
		canvas_height INTEGER NOT NULL DEFAULT 720,
		schema_json TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_projects_updated_at ON projects(updated_at DESC);

	CREATE TABLE IF NOT EXISTS assets (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		category TEXT NOT NULL DEFAULT 'general',
		mime_type TEXT NOT NULL,
		width INTEGER NOT NULL DEFAULT 0,
		height INTEGER NOT NULL DEFAULT 0,
		data_b64 TEXT NOT NULL,
		created_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS components (
		component_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		category TEXT NOT NULL DEFAULT 'general',
		tags_json TEXT NOT NULL DEFAULT '[]',
		latest_version TEXT NOT NULL DEFAULT '1.0.0',
		thumbnail_svg TEXT NOT NULL DEFAULT '',
		definition_json TEXT NOT NULL,
		content_sha256 TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_components_updated_at ON components(updated_at DESC);
	CREATE INDEX IF NOT EXISTS idx_components_category ON components(category);

	CREATE TABLE IF NOT EXISTS component_revisions (
		component_id TEXT NOT NULL,
		version TEXT NOT NULL,
		definition_json TEXT NOT NULL,
		changelog TEXT NOT NULL DEFAULT '',
		content_sha256 TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		PRIMARY KEY (component_id, version),
		FOREIGN KEY (component_id) REFERENCES components(component_id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS recovery_drafts (
		draft_key TEXT PRIMARY KEY,
		source_project_id INTEGER NOT NULL DEFAULT 0,
		source_project_name TEXT NOT NULL DEFAULT '',
		source_saved_at TEXT NOT NULL DEFAULT '',
		draft_saved_at TEXT NOT NULL,
		schema_json TEXT NOT NULL
	);
	`

	if _, err := database.Exec(schemaSQL); err != nil {
		_ = database.Close()
		return fmt.Errorf("initializing sqlite schema: %w", err)
	}
	if err := runStudioMigrations(database); err != nil {
		_ = database.Close()
		return fmt.Errorf("running sqlite schema migrations: %w", err)
	}

	if conn != nil && conn != database {
		_ = conn.Close()
	}
	conn = database
	return nil
}

const CurrentStudioUserVersion = 1

func runStudioMigrations(database *sql.DB) error {
	var uv int
	if err := database.QueryRow(`PRAGMA user_version`).Scan(&uv); err != nil {
		return err
	}
	if uv < 1 {
		if _, err := database.Exec(`PRAGMA user_version = 1`); err != nil {
			return err
		}
	}
	return nil
}

// ListProjects returns metadata for all saved projects ordered by most recently updated.
func ListProjects() ([]ProjectSummary, error) {
	mu.RLock()
	defer mu.RUnlock()

	if conn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	rows, err := conn.Query(`
		SELECT id, name, description, canvas_width, canvas_height, created_at, updated_at
		FROM projects
		ORDER BY updated_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ProjectSummary
	for rows.Next() {
		var p ProjectSummary
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.CanvasWidth, &p.CanvasHeight, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	if list == nil {
		list = []ProjectSummary{}
	}
	return list, rows.Err()
}

// GetProject retrieves a full project record including its serialized JSON state.
func GetProject(id int64) (*ProjectRecord, error) {
	mu.RLock()
	defer mu.RUnlock()

	if conn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var p ProjectRecord
	err := conn.QueryRow(`
		SELECT id, name, description, canvas_width, canvas_height, schema_json, created_at, updated_at
		FROM projects
		WHERE id = ?
	`, id).Scan(&p.ID, &p.Name, &p.Description, &p.CanvasWidth, &p.CanvasHeight, &p.SchemaJSON, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SaveProject inserts a new project (if id <= 0) or updates an existing project (if id > 0).
func SaveProject(p ProjectRecord) (*ProjectSummary, error) {
	mu.Lock()
	defer mu.Unlock()

	if conn == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	if !json.Valid([]byte(p.SchemaJSON)) {
		return nil, fmt.Errorf("invalid json in schema_json payload")
	}

	nowStr := time.Now().Format("2006-01-02 15:04:05")
	if p.CanvasWidth <= 0 {
		p.CanvasWidth = 1280
	}
	if p.CanvasHeight <= 0 {
		p.CanvasHeight = 720
	}

	tx, err := conn.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if p.ID > 0 {
		var existingCreatedAt string
		_ = tx.QueryRow(`SELECT created_at FROM projects WHERE id = ?`, p.ID).Scan(&existingCreatedAt)
		if existingCreatedAt == "" {
			existingCreatedAt = nowStr
		}

		res, err := tx.Exec(`
			UPDATE projects
			SET name = ?, description = ?, canvas_width = ?, canvas_height = ?, schema_json = ?, updated_at = ?
			WHERE id = ?
		`, p.Name, p.Description, p.CanvasWidth, p.CanvasHeight, p.SchemaJSON, nowStr, p.ID)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		if affected > 0 {
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			return &ProjectSummary{
				ID:           p.ID,
				Name:         p.Name,
				Description:  p.Description,
				CanvasWidth:  p.CanvasWidth,
				CanvasHeight: p.CanvasHeight,
				CreatedAt:    existingCreatedAt,
				UpdatedAt:    nowStr,
			}, nil
		}
	}

	res, err := tx.Exec(`
		INSERT INTO projects (name, description, canvas_width, canvas_height, schema_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, p.Name, p.Description, p.CanvasWidth, p.CanvasHeight, p.SchemaJSON, nowStr, nowStr)
	if err != nil {
		return nil, err
	}

	newID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &ProjectSummary{
		ID:           newID,
		Name:         p.Name,
		Description:  p.Description,
		CanvasWidth:  p.CanvasWidth,
		CanvasHeight: p.CanvasHeight,
		CreatedAt:    nowStr,
		UpdatedAt:    nowStr,
	}, nil
}

// CloseDB cleanly terminates the SQLite database connection.
func CloseDB() error {
	mu.Lock()
	defer mu.Unlock()

	if conn != nil {
		err := conn.Close()
		conn = nil
		return err
	}
	return nil
}

// DeleteProject removes a project by ID.
func DeleteProject(id int64) error {
	mu.Lock()
	defer mu.Unlock()

	if conn == nil {
		return fmt.Errorf("database not initialized")
	}

	_, err := conn.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

// SaveRecoveryDraft upserts a dedicated auto-recovery draft record without touching the projects table.
func SaveRecoveryDraft(d RecoveryDraftRecord) (*RecoveryDraftRecord, error) {
	mu.Lock()
	defer mu.Unlock()

	if conn == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	if d.DraftKey == "" {
		d.DraftKey = "default"
	}
	if d.DraftSavedAt == "" {
		d.DraftSavedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if !json.Valid([]byte(d.SchemaJSON)) {
		return nil, fmt.Errorf("invalid recovery draft schema_json")
	}

	_, err := conn.Exec(`
		INSERT INTO recovery_drafts (draft_key, source_project_id, source_project_name, source_saved_at, draft_saved_at, schema_json)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(draft_key) DO UPDATE SET
			source_project_id = excluded.source_project_id,
			source_project_name = excluded.source_project_name,
			source_saved_at = excluded.source_saved_at,
			draft_saved_at = excluded.draft_saved_at,
			schema_json = excluded.schema_json
	`, d.DraftKey, d.SourceProjectID, d.SourceProjectName, d.SourceSavedAt, d.DraftSavedAt, d.SchemaJSON)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// GetRecoveryDraft retrieves the dedicated auto-recovery draft record, or (nil, nil) if none exists.
func GetRecoveryDraft(draftKey string) (*RecoveryDraftRecord, error) {
	mu.RLock()
	defer mu.RUnlock()

	if conn == nil {
		return nil, fmt.Errorf("database not initialized")
	}
	if draftKey == "" {
		draftKey = "default"
	}

	var rec RecoveryDraftRecord
	err := conn.QueryRow(`
		SELECT draft_key, source_project_id, source_project_name, source_saved_at, draft_saved_at, schema_json
		FROM recovery_drafts
		WHERE draft_key = ?
	`, draftKey).Scan(&rec.DraftKey, &rec.SourceProjectID, &rec.SourceProjectName, &rec.SourceSavedAt, &rec.DraftSavedAt, &rec.SchemaJSON)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// DeleteRecoveryDraft removes the dedicated auto-recovery draft record.
func DeleteRecoveryDraft(draftKey string) error {
	mu.Lock()
	defer mu.Unlock()

	if conn == nil {
		return fmt.Errorf("database not initialized")
	}
	if draftKey == "" {
		draftKey = "default"
	}

	_, err := conn.Exec(`DELETE FROM recovery_drafts WHERE draft_key = ?`, draftKey)
	return err
}
