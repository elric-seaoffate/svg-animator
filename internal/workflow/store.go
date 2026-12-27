package workflow

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	_ "modernc.org/sqlite"
)

// Store provides restart-safe SQLite persistence for Stage 22 hierarchical projects,
// immutable script revisions, execution runs, versioned task histories, and stale tracking.
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

// OpenStore opens or creates a workflow SQLite database at dbPath and ensures all tables exist.
func OpenStore(dbPath string) (*Store, error) {
	dsn := appruntime.BuildSQLiteDSN(dbPath)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening workflow sqlite db: %w", err)
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("pinging workflow sqlite db: %w", err)
	}

	schemaSQL := `
	CREATE TABLE IF NOT EXISTS workflow_projects (
		project_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		workspace_path TEXT NOT NULL,
		macro_schema_version TEXT NOT NULL DEFAULT '1.0.0',
		master_version TEXT NOT NULL DEFAULT '1.0.0',
		master_sha256 TEXT NOT NULL DEFAULT '',
		theme_name TEXT NOT NULL DEFAULT '',
		theme_version TEXT NOT NULL DEFAULT '',
		active_run_id TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS workflow_script_revisions (
		project_id TEXT NOT NULL,
		script_id TEXT NOT NULL,
		script_kind TEXT NOT NULL,
		macro_schema_version TEXT NOT NULL DEFAULT '1.0.0',
		version TEXT NOT NULL,
		content_sha256 TEXT NOT NULL,
		snapshot_path TEXT NOT NULL,
		created_at TEXT NOT NULL,
		PRIMARY KEY (project_id, script_id, content_sha256)
	);

	CREATE TABLE IF NOT EXISTS workflow_runs (
		run_id TEXT PRIMARY KEY,
		project_id TEXT NOT NULL,
		macro_schema_version TEXT NOT NULL DEFAULT '1.0.0',
		master_sha256 TEXT NOT NULL,
		engine_version TEXT NOT NULL,
		scope TEXT NOT NULL,
		status TEXT NOT NULL,
		total_tasks INTEGER NOT NULL DEFAULT 0,
		completed_tasks INTEGER NOT NULL DEFAULT 0,
		failed_tasks INTEGER NOT NULL DEFAULT 0,
		started_at TEXT NOT NULL,
		completed_at TEXT NOT NULL DEFAULT '',
		error_summary TEXT NOT NULL DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS workflow_task_executions (
		execution_id TEXT PRIMARY KEY,
		run_id TEXT NOT NULL,
		project_id TEXT NOT NULL,
		subproject_id TEXT NOT NULL,
		stage_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		task_key TEXT NOT NULL,
		version INTEGER NOT NULL,
		macro_schema_version TEXT NOT NULL DEFAULT '1.0.0',
		skill TEXT NOT NULL,
		skill_version TEXT NOT NULL DEFAULT '1.0.0',
		script_version TEXT NOT NULL DEFAULT '',
		script_sha256 TEXT NOT NULL DEFAULT '',
		resolved_params_json TEXT NOT NULL DEFAULT '{}',
		theme_version TEXT NOT NULL DEFAULT '',
		asset_versions_json TEXT NOT NULL DEFAULT '{}',
		input_artifact_hashes_json TEXT NOT NULL DEFAULT '{}',
		engine_version TEXT NOT NULL DEFAULT '',
		started_at TEXT NOT NULL,
		completed_at TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		outputs_json TEXT NOT NULL DEFAULT '[]',
		validation_outcomes_json TEXT NOT NULL DEFAULT '[]',
		error_details TEXT NOT NULL DEFAULT '',
		approved INTEGER NOT NULL DEFAULT 0,
		active INTEGER NOT NULL DEFAULT 0,
		stale INTEGER NOT NULL DEFAULT 0,
		stale_reason TEXT NOT NULL DEFAULT '',
		UNIQUE (project_id, task_key, version)
	);

	CREATE INDEX IF NOT EXISTS idx_wf_task_key ON workflow_task_executions(project_id, task_key, version DESC);
	CREATE INDEX IF NOT EXISTS idx_wf_task_active ON workflow_task_executions(project_id, task_key, active);

	CREATE TABLE IF NOT EXISTS workflow_checkpoints (
		run_id TEXT NOT NULL,
		project_id TEXT NOT NULL,
		task_key TEXT NOT NULL,
		stage_key TEXT NOT NULL,
		status TEXT NOT NULL,
		attempt INTEGER NOT NULL DEFAULT 1,
		version INTEGER NOT NULL DEFAULT 0,
		artifact_path TEXT NOT NULL DEFAULT '',
		artifact_sha256 TEXT NOT NULL DEFAULT '',
		scene_checkpoint_path TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0,
		error_details TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL,
		PRIMARY KEY (run_id, task_key)
	);
	CREATE INDEX IF NOT EXISTS idx_wf_cp_run ON workflow_checkpoints(run_id, status);
	`
	if _, err := conn.Exec(schemaSQL); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("initializing workflow schema: %w", err)
	}
	if err := runWorkflowMigrations(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("running workflow schema migrations: %w", err)
	}
	return &Store{db: conn}, nil
}

const CurrentWorkflowUserVersion = 1

func runWorkflowMigrations(conn *sql.DB) error {
	var uv int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&uv); err != nil {
		return err
	}
	if uv < 1 {
		if _, err := conn.Exec(`PRAGMA user_version = 1`); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		err := s.db.Close()
		s.db = nil
		return err
	}
	return nil
}

var errWorkflowStoreClosed = fmt.Errorf("workflow store is closed")

func (s *Store) UpsertProject(p enginewf.ProjectRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errWorkflowStoreClosed
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if p.MacroSchemaVersion == "" {
		p.MacroSchemaVersion = enginewf.SchemaVersion
	}
	if p.CreatedAt == "" {
		p.CreatedAt = now
	}
	if p.UpdatedAt == "" {
		p.UpdatedAt = now
	}
	_, err := s.db.Exec(`
		INSERT INTO workflow_projects (project_id, name, description, workspace_path, macro_schema_version, master_version, master_sha256, theme_name, theme_version, active_run_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			workspace_path = excluded.workspace_path,
			macro_schema_version = excluded.macro_schema_version,
			master_version = excluded.master_version,
			master_sha256 = excluded.master_sha256,
			theme_name = excluded.theme_name,
			theme_version = excluded.theme_version,
			active_run_id = CASE WHEN excluded.active_run_id <> '' THEN excluded.active_run_id ELSE workflow_projects.active_run_id END,
			updated_at = excluded.updated_at
	`, p.ProjectID, p.Name, p.Description, p.WorkspacePath, p.MacroSchemaVersion, p.MasterVersion, p.MasterSHA256, p.ThemeName, p.ThemeVersion, p.ActiveRunID, p.CreatedAt, p.UpdatedAt)
	return err
}

func (s *Store) GetProject(projectID string) (*enginewf.ProjectRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	var p enginewf.ProjectRecord
	err := s.db.QueryRow(`
		SELECT project_id, name, description, workspace_path, macro_schema_version, master_version, master_sha256, theme_name, theme_version, active_run_id, created_at, updated_at
		FROM workflow_projects WHERE project_id = ?
	`, projectID).Scan(&p.ProjectID, &p.Name, &p.Description, &p.WorkspacePath, &p.MacroSchemaVersion, &p.MasterVersion, &p.MasterSHA256, &p.ThemeName, &p.ThemeVersion, &p.ActiveRunID, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) SaveScriptRevision(r enginewf.ScriptRevisionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errWorkflowStoreClosed
	}
	if r.MacroSchemaVersion == "" {
		r.MacroSchemaVersion = enginewf.SchemaVersion
	}
	if r.CreatedAt == "" {
		r.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO workflow_script_revisions (project_id, script_id, script_kind, macro_schema_version, version, content_sha256, snapshot_path, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ProjectID, r.ScriptID, r.ScriptKind, r.MacroSchemaVersion, r.Version, r.ContentSHA256, r.SnapshotPath, r.CreatedAt)
	return err
}

func (s *Store) ListScriptRevisions(projectID string) ([]enginewf.ScriptRevisionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	rows, err := s.db.Query(`
		SELECT project_id, script_id, script_kind, macro_schema_version, version, content_sha256, snapshot_path, created_at
		FROM workflow_script_revisions WHERE project_id = ? ORDER BY created_at ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []enginewf.ScriptRevisionRecord
	for rows.Next() {
		var r enginewf.ScriptRevisionRecord
		if err := rows.Scan(&r.ProjectID, &r.ScriptID, &r.ScriptKind, &r.MacroSchemaVersion, &r.Version, &r.ContentSHA256, &r.SnapshotPath, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateRun(r enginewf.ExecutionRunRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errWorkflowStoreClosed
	}
	if r.MacroSchemaVersion == "" {
		r.MacroSchemaVersion = enginewf.SchemaVersion
	}
	if r.StartedAt == "" {
		r.StartedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`
		INSERT INTO workflow_runs (run_id, project_id, macro_schema_version, master_sha256, engine_version, scope, status, total_tasks, completed_tasks, failed_tasks, started_at, completed_at, error_summary)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.RunID, r.ProjectID, r.MacroSchemaVersion, r.MasterSHA256, r.EngineVersion, r.Scope, string(r.Status), r.TotalTasks, r.CompletedTasks, r.FailedTasks, r.StartedAt, r.CompletedAt, r.ErrorSummary)
	return err
}

func (s *Store) UpdateRunStatus(runID string, status enginewf.TaskStatus, completed, failed int, errSummary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errWorkflowStoreClosed
	}
	completedAt := ""
	if status == enginewf.StatusCompleted || status == enginewf.StatusFailed || status == enginewf.StatusCancelled {
		completedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`
		UPDATE workflow_runs SET status = ?, completed_tasks = ?, failed_tasks = ?, completed_at = ?, error_summary = ?
		WHERE run_id = ?
	`, string(status), completed, failed, completedAt, errSummary, runID)
	return err
}

func (s *Store) GetRun(runID string) (*enginewf.ExecutionRunRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	var r enginewf.ExecutionRunRecord
	var status string
	err := s.db.QueryRow(`
		SELECT run_id, project_id, macro_schema_version, master_sha256, engine_version, scope, status, total_tasks, completed_tasks, failed_tasks, started_at, completed_at, error_summary
		FROM workflow_runs WHERE run_id = ?
	`, runID).Scan(&r.RunID, &r.ProjectID, &r.MacroSchemaVersion, &r.MasterSHA256, &r.EngineVersion, &r.Scope, &status, &r.TotalTasks, &r.CompletedTasks, &r.FailedTasks, &r.StartedAt, &r.CompletedAt, &r.ErrorSummary)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Status = enginewf.TaskStatus(status)
	return &r, nil
}

// RecordTaskExecution persists a new monotonic version for taskKey while preserving all historical versions.
// If an existing active version is Approved, RecordTaskExecution refuses to silently supersede it unless
// supersedeApproved is explicitly true.
func (s *Store) RecordTaskExecution(rec enginewf.TaskExecutionRecord, makeActive bool, supersedeApproved ...bool) (enginewf.TaskExecutionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return rec, errWorkflowStoreClosed
	}

	allowSupersede := len(supersedeApproved) > 0 && supersedeApproved[0]

	tx, err := s.db.Begin()
	if err != nil {
		return rec, err
	}
	defer func() { _ = tx.Rollback() }()

	if rec.MacroSchemaVersion == "" {
		rec.MacroSchemaVersion = enginewf.SchemaVersion
	}
	if rec.SkillVersion == "" {
		if sk, ok := enginewf.GetSkill(rec.Skill); ok {
			rec.SkillVersion = sk.Version
		} else {
			rec.SkillVersion = "1.0.0"
		}
	}

	if rec.Version <= 0 {
		var maxVer int
		if err := tx.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM workflow_task_executions WHERE project_id = ? AND task_key = ?`, rec.ProjectID, rec.TaskKey).Scan(&maxVer); err != nil {
			return rec, err
		}
		rec.Version = maxVer + 1
	}
	if rec.StartedAt == "" {
		rec.StartedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if rec.ExecutionID == "" {
		rec.ExecutionID = fmt.Sprintf("%s:%s:v%d", rec.RunID, rec.TaskKey, rec.Version)
	}

	activate := makeActive && rec.Status == enginewf.StatusCompleted
	if activate {
		var existingApproved int
		err := tx.QueryRow(`SELECT approved FROM workflow_task_executions WHERE project_id = ? AND task_key = ? AND active = 1 LIMIT 1`, rec.ProjectID, rec.TaskKey).Scan(&existingApproved)
		if err != nil && err != sql.ErrNoRows {
			return rec, err
		}
		if err == nil && existingApproved != 0 && !allowSupersede {
			return rec, fmt.Errorf("active version of task %q is approved; explicit supersede authorisation is required before replacing active version", rec.TaskKey)
		}
		if _, err := tx.Exec(`UPDATE workflow_task_executions SET active = 0 WHERE project_id = ? AND task_key = ?`, rec.ProjectID, rec.TaskKey); err != nil {
			return rec, err
		}
		rec.Active = true
	} else {
		rec.Active = false
	}

	paramsJSON := marshalOrDefault(rec.ResolvedParams, "{}")
	assetsJSON := marshalOrDefault(rec.AssetVersions, "{}")
	inputsJSON := marshalOrDefault(rec.InputArtifactHashes, "{}")
	outputsJSON := marshalOrDefault(rec.Outputs, "[]")
	valJSON := marshalOrDefault(rec.ValidationOutcomes, "[]")

	_, err = tx.Exec(`
		INSERT INTO workflow_task_executions (
			execution_id, run_id, project_id, subproject_id, stage_id, task_id, task_key, version,
			macro_schema_version, skill, skill_version, script_version, script_sha256, resolved_params_json, theme_version,
			asset_versions_json, input_artifact_hashes_json, engine_version, started_at, completed_at,
			status, outputs_json, validation_outcomes_json, error_details, approved, active, stale, stale_reason
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rec.ExecutionID, rec.RunID, rec.ProjectID, rec.SubprojectID, rec.StageID, rec.TaskID, rec.TaskKey, rec.Version,
		rec.MacroSchemaVersion, rec.Skill, rec.SkillVersion, rec.ScriptVersion, rec.ScriptSHA256, paramsJSON, rec.ThemeVersion,
		assetsJSON, inputsJSON, rec.EngineVersion, rec.StartedAt, rec.CompletedAt,
		string(rec.Status), outputsJSON, valJSON, rec.ErrorDetails,
		boolToInt(rec.Approved), boolToInt(rec.Active), boolToInt(rec.Stale), rec.StaleReason,
	)
	if err != nil {
		return rec, err
	}
	if err := tx.Commit(); err != nil {
		return rec, err
	}
	return rec, nil
}

// SetActiveVersion restores a specific historical completed version as the active version for taskKey
// without deleting or mutating any other historical version.
func (s *Store) SetActiveVersion(projectID, taskKey string, version int) error {
	_, err := s.SetActiveVersionAndMarkDownstreamStale(projectID, taskKey, version, nil, "")
	return err
}

// SetActiveVersionAndMarkDownstreamStale atomically restores a historical completed version
// as active AND marks downstream active tasks stale within a single SQLite transaction.
func (s *Store) SetActiveVersionAndMarkDownstreamStale(projectID, taskKey string, version int, downstreamKeys []string, reason string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, errWorkflowStoreClosed
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.QueryRow(`SELECT status FROM workflow_task_executions WHERE project_id = ? AND task_key = ? AND version = ?`, projectID, taskKey, version).Scan(&status); err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("task %q version %d not found", taskKey, version)
		}
		return 0, err
	}
	if enginewf.TaskStatus(status) != enginewf.StatusCompleted {
		return 0, fmt.Errorf("cannot activate version %d of task %q with status %q", version, taskKey, status)
	}
	if _, err := tx.Exec(`UPDATE workflow_task_executions SET active = 0 WHERE project_id = ? AND task_key = ?`, projectID, taskKey); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE workflow_task_executions SET active = 1, stale = 0, stale_reason = '' WHERE project_id = ? AND task_key = ? AND version = ?`, projectID, taskKey, version); err != nil {
		return 0, err
	}
	staleMarked := 0
	for _, k := range downstreamKeys {
		res, err := tx.Exec(`UPDATE workflow_task_executions SET stale = 1, stale_reason = ? WHERE project_id = ? AND task_key = ? AND active = 1`, reason, projectID, k)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			staleMarked += int(n)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return staleMarked, nil
}

// MarkDownstreamStale marks the currently active execution of each downstream task key as stale
// without overwriting or deleting their existing approved artifacts.
func (s *Store) MarkDownstreamStale(projectID string, downstreamKeys []string, reason string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, errWorkflowStoreClosed
	}
	if len(downstreamKeys) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	updated := 0
	for _, k := range downstreamKeys {
		res, err := tx.Exec(`UPDATE workflow_task_executions SET stale = 1, stale_reason = ? WHERE project_id = ? AND task_key = ? AND active = 1`, reason, projectID, k)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			updated += int(n)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return updated, nil
}

// GetTaskHistory returns all recorded versions for taskKey ordered newest-first.
func (s *Store) GetTaskHistory(projectID, taskKey string) ([]enginewf.TaskExecutionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	rows, err := s.db.Query(`
		SELECT execution_id, run_id, project_id, subproject_id, stage_id, task_id, task_key, version,
		       macro_schema_version, skill, skill_version, script_version, script_sha256, resolved_params_json, theme_version,
		       asset_versions_json, input_artifact_hashes_json, engine_version, started_at, completed_at,
		       status, outputs_json, validation_outcomes_json, error_details, approved, active, stale, stale_reason
		FROM workflow_task_executions
		WHERE project_id = ? AND task_key = ?
		ORDER BY version DESC
	`, projectID, taskKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []enginewf.TaskExecutionRecord
	for rows.Next() {
		rec, err := scanTaskExecution(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetActiveTaskExecution returns the currently active execution record for taskKey, or nil if none exists.
func (s *Store) GetActiveTaskExecution(projectID, taskKey string) (*enginewf.TaskExecutionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	row := s.db.QueryRow(`
		SELECT execution_id, run_id, project_id, subproject_id, stage_id, task_id, task_key, version,
		       macro_schema_version, skill, skill_version, script_version, script_sha256, resolved_params_json, theme_version,
		       asset_versions_json, input_artifact_hashes_json, engine_version, started_at, completed_at,
		       status, outputs_json, validation_outcomes_json, error_details, approved, active, stale, stale_reason
		FROM workflow_task_executions
		WHERE project_id = ? AND task_key = ? AND active = 1
		LIMIT 1
	`, projectID, taskKey)
	rec, err := scanTaskExecution(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// RecoverInterruptedRuns marks any runs left in "running" state after an unexpected shutdown as "paused"
// so projects can be safely resumed after restart recovery.
func (s *Store) RecoverInterruptedRuns() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, errWorkflowStoreClosed
	}
	res, err := s.db.Exec(`UPDATE workflow_runs SET status = ?, error_summary = 'interrupted by process restart; resumable' WHERE status = ?`, string(enginewf.StatusPaused), string(enginewf.StatusRunning))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// TaskCheckpointRecord captures durable mid-run task execution state for crash/restart recovery (Stage 24).
type TaskCheckpointRecord struct {
	RunID               string `json:"runId"`
	ProjectID           string `json:"projectId"`
	TaskKey             string `json:"taskKey"`
	StageKey            string `json:"stageKey"`
	Status              string `json:"status"` // "running", "completed", "failed", "needs_retry"
	Attempt             int    `json:"attempt"`
	Version             int    `json:"version"`
	ArtifactPath        string `json:"artifactPath,omitempty"`
	ArtifactSHA256      string `json:"artifactSha256,omitempty"`
	SceneCheckpointPath string `json:"sceneCheckpointPath,omitempty"`
	DurationMs          int64  `json:"durationMs"`
	ErrorDetails        string `json:"errorDetails,omitempty"`
	UpdatedAt           string `json:"updatedAt"`
}

// RecoveryReport summarizes interrupted runs and reconciled task checkpoints after a restart (Stage 24).
type RecoveryReport struct {
	RecoveredRuns       int      `json:"recoveredRuns"`
	ResumableRunIDs     []string `json:"resumableRunIds"`
	VerifiedCheckpoints int      `json:"verifiedCheckpoints"`
	ReconciledForRetry  int      `json:"reconciledForRetry"`
	Details             []string `json:"details,omitempty"`
}

// UpsertCheckpoint durably records or updates a task checkpoint in SQLite.
func (s *Store) UpsertCheckpoint(cp TaskCheckpointRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errWorkflowStoreClosed
	}
	if cp.UpdatedAt == "" {
		cp.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if cp.Attempt <= 0 {
		cp.Attempt = 1
	}
	_, err := s.db.Exec(`
		INSERT INTO workflow_checkpoints (run_id, project_id, task_key, stage_key, status, attempt, version, artifact_path, artifact_sha256, scene_checkpoint_path, duration_ms, error_details, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id, task_key) DO UPDATE SET
			status = excluded.status,
			attempt = excluded.attempt,
			version = excluded.version,
			artifact_path = excluded.artifact_path,
			artifact_sha256 = excluded.artifact_sha256,
			scene_checkpoint_path = excluded.scene_checkpoint_path,
			duration_ms = excluded.duration_ms,
			error_details = excluded.error_details,
			updated_at = excluded.updated_at`,
		cp.RunID, cp.ProjectID, cp.TaskKey, cp.StageKey, cp.Status, cp.Attempt, cp.Version,
		cp.ArtifactPath, cp.ArtifactSHA256, cp.SceneCheckpointPath, cp.DurationMs, cp.ErrorDetails, cp.UpdatedAt,
	)
	return err
}

// ListRunCheckpoints returns all durable task checkpoints for runID ordered deterministically.
func (s *Store) ListRunCheckpoints(runID string) ([]TaskCheckpointRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	rows, err := s.db.Query(`
		SELECT run_id, project_id, task_key, stage_key, status, attempt, version,
		       artifact_path, artifact_sha256, scene_checkpoint_path, duration_ms, error_details, updated_at
		FROM workflow_checkpoints
		WHERE run_id = ?
		ORDER BY updated_at ASC, task_key ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskCheckpointRecord
	for rows.Next() {
		var cp TaskCheckpointRecord
		if err := rows.Scan(
			&cp.RunID, &cp.ProjectID, &cp.TaskKey, &cp.StageKey, &cp.Status, &cp.Attempt, &cp.Version,
			&cp.ArtifactPath, &cp.ArtifactSHA256, &cp.SceneCheckpointPath, &cp.DurationMs, &cp.ErrorDetails, &cp.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, rows.Err()
}

// ListLatestRuns returns recent execution runs for projectID (most recent first).
func (s *Store) ListLatestRuns(projectID string, limit int) ([]enginewf.ExecutionRunRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT run_id, project_id, macro_schema_version, master_sha256, engine_version, scope, status,
		       total_tasks, completed_tasks, failed_tasks, started_at, completed_at, error_summary
		FROM workflow_runs
		WHERE project_id = ?
		ORDER BY started_at DESC, run_id DESC
		LIMIT ?
	`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []enginewf.ExecutionRunRecord
	for rows.Next() {
		var r enginewf.ExecutionRunRecord
		var status string
		if err := rows.Scan(
			&r.RunID, &r.ProjectID, &r.MacroSchemaVersion, &r.MasterSHA256, &r.EngineVersion, &r.Scope, &status,
			&r.TotalTasks, &r.CompletedTasks, &r.FailedTasks, &r.StartedAt, &r.CompletedAt, &r.ErrorSummary,
		); err != nil {
			return nil, err
		}
		r.Status = enginewf.TaskStatus(status)
		out = append(out, r)
	}
	return out, rows.Err()
}

// AverageSkillDurationMs returns historical mean duration in milliseconds for a task_key (or skill fallback) if evidence exists.
func (s *Store) AverageTaskDurationMs(projectID, taskKey string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return 0, false
	}
	var avg sql.NullFloat64
	err := s.db.QueryRow(`SELECT AVG(duration_ms) FROM workflow_checkpoints WHERE project_id = ? AND task_key = ? AND status = 'completed' AND duration_ms > 0`, projectID, taskKey).Scan(&avg)
	if err == nil && avg.Valid && avg.Float64 > 0 {
		return int64(avg.Float64), true
	}
	return 0, false
}

// ListAllActiveExecutions returns all currently active task executions for projectID ordered by task_key.
func (s *Store) ListAllActiveExecutions(projectID string) ([]enginewf.TaskExecutionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, errWorkflowStoreClosed
	}
	rows, err := s.db.Query(`
		SELECT execution_id, run_id, project_id, subproject_id, stage_id, task_id, task_key, version,
		       macro_schema_version, skill, skill_version, script_version, script_sha256, resolved_params_json, theme_version,
		       asset_versions_json, input_artifact_hashes_json, engine_version, started_at, completed_at,
		       status, outputs_json, validation_outcomes_json, error_details, approved, active, stale, stale_reason
		FROM workflow_task_executions
		WHERE project_id = ? AND active = 1
		ORDER BY task_key ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []enginewf.TaskExecutionRecord
	for rows.Next() {
		rec, err := scanTaskExecution(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTaskExecution(sc rowScanner) (enginewf.TaskExecutionRecord, error) {
	var rec enginewf.TaskExecutionRecord
	var status, paramsJSON, assetsJSON, inputsJSON, outputsJSON, valJSON string
	var approved, active, stale int
	if err := sc.Scan(
		&rec.ExecutionID, &rec.RunID, &rec.ProjectID, &rec.SubprojectID, &rec.StageID, &rec.TaskID, &rec.TaskKey, &rec.Version,
		&rec.MacroSchemaVersion, &rec.Skill, &rec.SkillVersion, &rec.ScriptVersion, &rec.ScriptSHA256, &paramsJSON, &rec.ThemeVersion,
		&assetsJSON, &inputsJSON, &rec.EngineVersion, &rec.StartedAt, &rec.CompletedAt,
		&status, &outputsJSON, &valJSON, &rec.ErrorDetails, &approved, &active, &stale, &rec.StaleReason,
	); err != nil {
		return rec, err
	}
	rec.Status = enginewf.TaskStatus(status)
	rec.Approved = approved != 0
	rec.Active = active != 0
	rec.Stale = stale != 0
	_ = json.Unmarshal([]byte(paramsJSON), &rec.ResolvedParams)
	_ = json.Unmarshal([]byte(assetsJSON), &rec.AssetVersions)
	_ = json.Unmarshal([]byte(inputsJSON), &rec.InputArtifactHashes)
	_ = json.Unmarshal([]byte(outputsJSON), &rec.Outputs)
	_ = json.Unmarshal([]byte(valJSON), &rec.ValidationOutcomes)
	return rec, nil
}

func marshalOrDefault(v any, def string) string {
	if v == nil {
		return def
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return def
	}
	return string(b)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
