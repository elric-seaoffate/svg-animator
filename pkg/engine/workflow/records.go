package workflow

// TaskStatus represents the lifecycle state of a workflow run or individual task execution.
type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"
	StatusRunning   TaskStatus = "running"
	StatusPaused    TaskStatus = "paused"
	StatusCompleted TaskStatus = "completed"
	StatusFailed    TaskStatus = "failed"
	StatusCancelled TaskStatus = "cancelled"
	StatusSkipped   TaskStatus = "skipped"
)

// PermissionScope enumerates least-privilege scopes for external AI workflow access.
type PermissionScope string

const (
	ScopeDiscover PermissionScope = "workflow:discover"
	ScopeValidate PermissionScope = "workflow:validate"
	ScopeExecute  PermissionScope = "workflow:execute"
	ScopeArtifact PermissionScope = "workflow:artifacts:read"
	ScopeModify   PermissionScope = "workflow:modify"
	ScopeRestore  PermissionScope = "workflow:restore"
)

// AllPermissionScopes returns all supported Stage 22 least-privilege permission scopes.
func AllPermissionScopes() []PermissionScope {
	return []PermissionScope{
		ScopeDiscover,
		ScopeValidate,
		ScopeExecute,
		ScopeArtifact,
		ScopeModify,
		ScopeRestore,
	}
}

// ProjectRecord stores the persistent root record for a Stage 22 hierarchical workflow project.
type ProjectRecord struct {
	ProjectID          string `json:"projectId"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	WorkspacePath      string `json:"workspacePath"`
	MacroSchemaVersion string `json:"macroSchemaVersion"`
	MasterVersion      string `json:"masterVersion"`
	MasterSHA256       string `json:"masterSha256"`
	ThemeName          string `json:"themeName"`
	ThemeVersion       string `json:"themeVersion"`
	ActiveRunID        string `json:"activeRunId,omitempty"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

// ScriptRevisionRecord preserves an immutable snapshot of a master or child script by SHA-256.
type ScriptRevisionRecord struct {
	ProjectID          string `json:"projectId"`
	ScriptID           string `json:"scriptId"`
	ScriptKind         string `json:"scriptKind"` // "master" or "child"
	MacroSchemaVersion string `json:"macroSchemaVersion"`
	Version            string `json:"version"`
	ContentSHA256      string `json:"contentSha256"`
	SnapshotPath       string `json:"snapshotPath"`
	CreatedAt          string `json:"createdAt"`
}

// ExecutionRunRecord tracks an asynchronous or batch execution job across a project.
type ExecutionRunRecord struct {
	RunID              string     `json:"runId"`
	ProjectID          string     `json:"projectId"`
	MacroSchemaVersion string     `json:"macroSchemaVersion"`
	MasterSHA256       string     `json:"masterSha256"`
	EngineVersion      string     `json:"engineVersion"`
	Scope              string     `json:"scope"` // "full", "subproject:<id>", "stage:<id>", "task:<key>"
	Status             TaskStatus `json:"status"`
	TotalTasks         int        `json:"totalTasks"`
	CompletedTasks     int        `json:"completedTasks"`
	FailedTasks        int        `json:"failedTasks"`
	StartedAt          string     `json:"startedAt"`
	CompletedAt        string     `json:"completedAt,omitempty"`
	ErrorSummary       string     `json:"errorSummary,omitempty"`
}

// ArtifactRecord represents a single immutable, hashed output produced by a task execution.
type ArtifactRecord struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
	MimeType  string `json:"mimeType,omitempty"`
}

// TaskValidationOutcome captures the pass/fail result of a single declared ValidationCheck.
type TaskValidationOutcome struct {
	CheckType string `json:"checkType"`
	Passed    bool   `json:"passed"`
	Message   string `json:"message,omitempty"`
}

// TaskExecutionRecord preserves the complete, versioned provenance and outcome of a single task run.
type TaskExecutionRecord struct {
	ExecutionID         string                  `json:"executionId"`
	RunID               string                  `json:"runId"`
	ProjectID           string                  `json:"projectId"`
	SubprojectID        string                  `json:"subprojectId"`
	StageID             string                  `json:"stageId"`
	TaskID              string                  `json:"taskId"`
	TaskKey             string                  `json:"taskKey"`
	Version             int                     `json:"version"`
	MacroSchemaVersion  string                  `json:"macroSchemaVersion"`
	Skill               string                  `json:"skill"`
	SkillVersion        string                  `json:"skillVersion"`
	ScriptVersion       string                  `json:"scriptVersion"`
	ScriptSHA256        string                  `json:"scriptSha256"`
	ResolvedParams      map[string]any          `json:"resolvedParams,omitempty"`
	ThemeVersion        string                  `json:"themeVersion,omitempty"`
	AssetVersions       map[string]string       `json:"assetVersions,omitempty"`       // assetID -> version@sha256
	InputArtifactHashes map[string]string       `json:"inputArtifactHashes,omitempty"` // upstreamTaskKey -> sha256
	EngineVersion       string                  `json:"engineVersion"`
	StartedAt           string                  `json:"startedAt"`
	CompletedAt         string                  `json:"completedAt,omitempty"`
	Status              TaskStatus              `json:"status"`
	Outputs             []ArtifactRecord        `json:"outputs,omitempty"`
	ValidationOutcomes  []TaskValidationOutcome `json:"validationOutcomes,omitempty"`
	ErrorDetails        string                  `json:"errorDetails,omitempty"`
	Approved            bool                    `json:"approved"`
	Active              bool                    `json:"active"`
	Stale               bool                    `json:"stale"`
	StaleReason         string                  `json:"staleReason,omitempty"`
}
