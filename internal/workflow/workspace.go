// Package workflow implements persistent Stage 22 project workspaces,
// immutable script/artifact snapshots, asset integrity verification, and
// SQLite-backed versioned execution history.
package workflow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// LoadedWorkspace holds a validated MasterScript, its resolved ChildScripts,
// verified asset SHA-256 hashes, and its deterministic ExecutionGraph.
type LoadedWorkspace struct {
	RootDir      string
	MasterPath   string
	MasterSHA256 string
	Master       *enginewf.MasterScript
	Children     map[string]*enginewf.ChildScript
	ChildHashes  map[string]string
	AssetHashes  map[string]string // assetID -> sha256
	Graph        *enginewf.ExecutionGraph
	Validation   enginewf.ValidationResult
}

// Workspace manages a Stage 22 project directory and its SQLite history database.
type Workspace struct {
	RootDir string
	Store   *Store
}

// InitWorkspace creates the canonical Stage 22 workspace directory structure
// (scripts/, theme/, assets/, outputs/, history/, workflow.db) and opens its SQLite store.
func InitWorkspace(rootDir string) (*Workspace, error) {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil {
		return nil, fmt.Errorf("resolving workspace path: %w", err)
	}
	for _, sub := range []string{"", "scripts", "theme", "assets", "components", "outputs", "history"} {
		dir := filepath.Join(absRoot, sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("creating workspace directory %s: %w", dir, err)
		}
	}
	dbPath := filepath.Join(absRoot, "workflow.db")
	store, err := OpenStore(dbPath)
	if err != nil {
		return nil, err
	}
	return &Workspace{RootDir: absRoot, Store: store}, nil
}

// Close cleanly closes the workspace's SQLite database.
func (w *Workspace) Close() error {
	if w != nil && w.Store != nil {
		return w.Store.Close()
	}
	return nil
}

// LoadAndValidate loads master.yaml (or master.json), resolves all child scripts
// under the workspace, verifies every declared asset file exists inside assets/
// with its SHA-256 hash, validates the schema and DAG, and saves immutable script
// snapshots into history/.
func (w *Workspace) LoadAndValidate() (*LoadedWorkspace, error) {
	masterPath := filepath.Join(w.RootDir, "master.yaml")
	if _, err := os.Stat(masterPath); os.IsNotExist(err) {
		alt := filepath.Join(w.RootDir, "master.json")
		if _, err2 := os.Stat(alt); err2 == nil {
			masterPath = alt
		} else {
			return nil, fmt.Errorf("neither master.yaml nor master.json found in %s", w.RootDir)
		}
	}

	rawMaster, err := os.ReadFile(masterPath)
	if err != nil {
		return nil, fmt.Errorf("reading master script: %w", err)
	}
	ms, err := enginewf.ParseMasterScript(rawMaster)
	if err != nil {
		return nil, err
	}
	masterHash := enginewf.ContentSHA256(rawMaster)

	children := make(map[string]*enginewf.ChildScript)
	childHashes := make(map[string]string)
	var extraErrs []enginewf.ValidationError

	// Resolve referenced child scripts
	for _, sub := range ms.Subprojects {
		for _, stg := range sub.Stages {
			ref := strings.TrimSpace(stg.ScriptRef)
			if ref == "" {
				continue
			}
			if !enginewf.IsSafeRelativePath(ref) {
				extraErrs = append(extraErrs, enginewf.ValidationError{
					ScriptPath: "master.yaml", SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef",
					Category: "security", Code: "UNSAFE_PATH", Message: fmt.Sprintf("scriptRef %q is not a safe relative path", ref),
				})
				continue
			}
			if _, loaded := children[ref]; loaded {
				continue
			}
			fullChildPath := filepath.Join(w.RootDir, filepath.FromSlash(ref))
			if !isWithinDir(w.RootDir, fullChildPath) {
				extraErrs = append(extraErrs, enginewf.ValidationError{
					ScriptPath: "master.yaml", SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef",
					Category: "security", Code: "UNSAFE_PATH", Message: fmt.Sprintf("scriptRef %q escapes workspace root", ref),
				})
				continue
			}
			rawChild, err := os.ReadFile(fullChildPath)
			if err != nil {
				extraErrs = append(extraErrs, enginewf.ValidationError{
					ScriptPath: "master.yaml", SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef",
					Category: "schema", Code: "MISSING_SCRIPT", Message: fmt.Sprintf("reading child script %q: %v", ref, err),
				})
				continue
			}
			cs, err := enginewf.ParseChildScript(rawChild)
			if err != nil {
				extraErrs = append(extraErrs, enginewf.ValidationError{
					ScriptPath: ref, SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef",
					Category: "schema", Code: "PARSE_ERROR", Message: fmt.Sprintf("parsing child script %q: %v", ref, err),
				})
				continue
			}
			children[ref] = cs
			childHashes[ref] = enginewf.ContentSHA256(rawChild)
		}
	}

	// Verify declared assets exist under assets/ and verify SHA-256 if declared
	assetsRoot := filepath.Join(w.RootDir, "assets")
	assetHashes := make(map[string]string, len(ms.Assets))
	for i, a := range ms.Assets {
		if !enginewf.IsSafeRelativePath(a.Path) {
			continue // already caught by ValidateMasterScript
		}
		assetFull := filepath.Join(assetsRoot, filepath.FromSlash(a.Path))
		if !isWithinDir(assetsRoot, assetFull) {
			extraErrs = append(extraErrs, enginewf.ValidationError{
				ScriptPath: "master.yaml", Field: fmt.Sprintf("assets[%d].path", i), Category: "security", Code: "UNSAFE_PATH",
				Message: fmt.Sprintf("asset %q escapes assets directory", a.ID),
			})
			continue
		}
		rawAsset, err := os.ReadFile(assetFull)
		if err != nil {
			extraErrs = append(extraErrs, enginewf.ValidationError{
				ScriptPath: "master.yaml", Field: fmt.Sprintf("assets[%d].path", i), Category: "asset", Code: "MISSING_ASSET",
				Message: fmt.Sprintf("asset %q file %q not found in assets/: %v", a.ID, a.Path, err),
			})
			continue
		}
		actualHash := enginewf.ContentSHA256(rawAsset)
		if strings.TrimSpace(a.SHA256) != "" && !strings.EqualFold(strings.TrimSpace(a.SHA256), actualHash) {
			extraErrs = append(extraErrs, enginewf.ValidationError{
				ScriptPath: "master.yaml", Field: fmt.Sprintf("assets[%d].sha256", i), Category: "asset", Code: "ASSET_HASH_MISMATCH",
				Message: fmt.Sprintf("asset %q SHA-256 mismatch: declared %s, actual %s", a.ID, a.SHA256, actualHash),
			})
			continue
		}
		assetHashes[a.ID] = actualHash
	}

	extraSkills := w.extraComponentSkillsMap()
	val := enginewf.ValidateMasterScriptWithExtraSkills(ms, children, extraSkills)
	if len(extraErrs) > 0 {
		val.Valid = false
		val.Errors = append(val.Errors, extraErrs...)
	}

	var graph *enginewf.ExecutionGraph
	if val.Valid {
		g, gErrs := enginewf.BuildGraph(ms, children)
		if len(gErrs) > 0 {
			val.Valid = false
			val.Errors = append(val.Errors, gErrs...)
		} else {
			graph = g
		}
	}

	loaded := &LoadedWorkspace{
		RootDir:      w.RootDir,
		MasterPath:   masterPath,
		MasterSHA256: masterHash,
		Master:       ms,
		Children:     children,
		ChildHashes:  childHashes,
		AssetHashes:  assetHashes,
		Graph:        graph,
		Validation:   val,
	}

	if val.Valid && w.Store != nil {
		now := time.Now().UTC().Format(time.RFC3339)
		snapPath, err := w.writeImmutableSnapshot("master-"+ms.Project.ID, masterHash, rawMaster)
		if err != nil {
			return loaded, err
		}
		if err := w.Store.UpsertProject(enginewf.ProjectRecord{
			ProjectID:          ms.Project.ID,
			Name:               ms.Project.Name,
			Description:        ms.Project.Description,
			WorkspacePath:      w.RootDir,
			MacroSchemaVersion: ms.SchemaVersion,
			MasterVersion:      ms.Project.Version,
			MasterSHA256:       masterHash,
			ThemeName:          ms.Theme.Name,
			ThemeVersion:       ms.Theme.Version,
			CreatedAt:          now,
			UpdatedAt:          now,
		}); err != nil {
			return loaded, err
		}
		_ = w.Store.SaveScriptRevision(enginewf.ScriptRevisionRecord{
			ProjectID:          ms.Project.ID,
			ScriptID:           ms.Project.ID,
			ScriptKind:         "master",
			MacroSchemaVersion: ms.SchemaVersion,
			Version:            ms.Project.Version,
			ContentSHA256:      masterHash,
			SnapshotPath:       snapPath,
			CreatedAt:          now,
		})
		for ref, cs := range children {
			fullChildPath := filepath.Join(w.RootDir, filepath.FromSlash(ref))
			if rawChild, rErr := os.ReadFile(fullChildPath); rErr == nil {
				cHash := childHashes[ref]
				cSnap, _ := w.writeImmutableSnapshot("child-"+cs.ID, cHash, rawChild)
				_ = w.Store.SaveScriptRevision(enginewf.ScriptRevisionRecord{
					ProjectID:          ms.Project.ID,
					ScriptID:           cs.ID,
					ScriptKind:         "child",
					MacroSchemaVersion: cs.SchemaVersion,
					Version:            cs.Version,
					ContentSHA256:      cHash,
					SnapshotPath:       cSnap,
					CreatedAt:          now,
				})
			}
		}
	}

	return loaded, nil
}

// WriteVersionedArtifact writes an immutable output artifact under
// outputs/<subproject>/<stage>/<task>/v<version>/<filename> and returns its hashed ArtifactRecord.
// Historical version files are never overwritten.
func (w *Workspace) WriteVersionedArtifact(subID, stgID, tskID string, version int, relFilename string, data []byte, mimeType string) (enginewf.ArtifactRecord, error) {
	if version < 1 {
		return enginewf.ArtifactRecord{}, fmt.Errorf("artifact version must be >= 1")
	}
	if !enginewf.IsSafeRelativePath(relFilename) {
		return enginewf.ArtifactRecord{}, fmt.Errorf("unsafe artifact filename %q", relFilename)
	}
	verDir := filepath.Join(w.RootDir, "outputs", subID, stgID, tskID, fmt.Sprintf("v%d", version))
	outPath := filepath.Join(verDir, filepath.FromSlash(relFilename))
	if !isWithinDir(filepath.Join(w.RootDir, "outputs"), outPath) {
		return enginewf.ArtifactRecord{}, fmt.Errorf("artifact path %q escapes outputs directory", relFilename)
	}
	if _, err := os.Stat(outPath); err == nil {
		return enginewf.ArtifactRecord{}, fmt.Errorf("refusing to overwrite existing versioned artifact %s", outPath)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return enginewf.ArtifactRecord{}, err
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return enginewf.ArtifactRecord{}, err
	}
	relOut, err := filepath.Rel(w.RootDir, outPath)
	if err != nil {
		relOut = outPath
	}
	return enginewf.ArtifactRecord{
		Path:      filepath.ToSlash(relOut),
		SHA256:    enginewf.ContentSHA256(data),
		SizeBytes: int64(len(data)),
		MimeType:  mimeType,
	}, nil
}

func (w *Workspace) writeImmutableSnapshot(prefix, sha string, raw []byte) (string, error) {
	short := sha
	if len(short) > 16 {
		short = short[:16]
	}
	name := fmt.Sprintf("%s_%s.snapshot", prefix, short)
	fullPath := filepath.Join(w.RootDir, "history", name)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		if err := os.WriteFile(fullPath, raw, 0o644); err != nil {
			return "", fmt.Errorf("writing script snapshot: %w", err)
		}
	}
	return filepath.ToSlash(filepath.Join("history", name)), nil
}

func isWithinDir(baseDir, targetPath string) bool {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// BuildSQLiteDSN exposes the runtime helper for internal workflow tests.
func BuildSQLiteDSN(path string) string {
	return appruntime.BuildSQLiteDSN(path)
}

// OutputManifestEntry maps one active workflow task to its active versioned output artifact.
type OutputManifestEntry struct {
	TaskKey      string                    `json:"taskKey"`
	SubprojectID string                    `json:"subprojectId"`
	StageID      string                    `json:"stageId"`
	TaskID       string                    `json:"taskId"`
	Skill        string                    `json:"skill"`
	SkillVersion string                    `json:"skillVersion"`
	Version      int                       `json:"version"`
	Status       enginewf.TaskStatus       `json:"status"`
	Stale        bool                      `json:"stale"`
	StaleReason  string                    `json:"staleReason,omitempty"`
	Outputs      []enginewf.ArtifactRecord `json:"outputs,omitempty"`
}

// OutputManifest is the canonical outputs/output-manifest.json published by a workflow workspace.
type OutputManifest struct {
	SchemaVersion string                `json:"schemaVersion"`
	ProjectID     string                `json:"projectId"`
	UpdatedAt     string                `json:"updatedAt"`
	Components    []string              `json:"components,omitempty"`
	Entries       []OutputManifestEntry `json:"entries"`
}

// SaveComponent persists a versioned Level-3 CompositeDef into components/<qualifiedName>@<version>.json.
func (w *Workspace) SaveComponent(def scene.CompositeDef) (string, error) {
	qName := strings.TrimSpace(def.QualifiedName)
	if qName == "" {
		qName = strings.TrimSpace(def.Name)
	}
	if qName == "" {
		return "", fmt.Errorf("component qualifiedName or name is required")
	}
	ver := scene.NormalizeSemVer(def.Version)
	def.Version = ver
	def.QualifiedName = qName
	if def.ContentHash == "" {
		def.ContentHash = scene.ComputeComponentContentHash(def)
	}
	safeName := strings.ReplaceAll(qName, "/", "_")
	filename := fmt.Sprintf("%s@%s.json", safeName, ver)
	if !enginewf.IsSafeRelativePath(filename) {
		return "", fmt.Errorf("unsafe component filename %q", filename)
	}
	compDir := filepath.Join(w.RootDir, "components")
	if err := os.MkdirAll(compDir, 0o755); err != nil {
		return "", err
	}
	full := filepath.Join(compDir, filename)
	if !isWithinDir(compDir, full) {
		return "", fmt.Errorf("component path escapes components directory")
	}
	raw, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(full, raw, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("components", filename)), nil
}

// ListWorkspaceComponents loads all saved component definitions from components/*.json (latest version per qualifiedName first).
func (w *Workspace) ListWorkspaceComponents() []scene.CompositeDef {
	compDir := filepath.Join(w.RootDir, "components")
	entries, err := os.ReadDir(compDir)
	if err != nil {
		return nil
	}
	var all []scene.CompositeDef
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		full := filepath.Join(compDir, ent.Name())
		fi, err := os.Lstat(full)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		var def scene.CompositeDef
		if err := json.Unmarshal(raw, &def); err == nil && (def.QualifiedName != "" || def.Name != "") {
			all = append(all, def)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].QualifiedName != all[j].QualifiedName {
			return all[i].QualifiedName < all[j].QualifiedName
		}
		return all[i].Version > all[j].Version
	})
	return all
}

// LoadComponent looks up a saved component by qualifiedName (and optional exact version; empty returns latest).
func (w *Workspace) LoadComponent(qualifiedName, version string) (scene.CompositeDef, bool) {
	target := strings.TrimSpace(qualifiedName)
	wantVer := strings.TrimSpace(version)
	for _, c := range w.ListWorkspaceComponents() {
		if c.QualifiedName == target || c.ComponentID == target || strings.EqualFold(c.Name, target) {
			if wantVer == "" || c.Version == wantVer {
				return c, true
			}
		}
	}
	return scene.CompositeDef{}, false
}

func (w *Workspace) extraComponentSkillsMap() map[string]enginewf.SkillSpec {
	comps := w.ListWorkspaceComponents()
	if len(comps) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	out := make(map[string]enginewf.SkillSpec)
	for _, c := range comps {
		if seen[c.QualifiedName] {
			continue // ListWorkspaceComponents sorts latest version first
		}
		seen[c.QualifiedName] = true
		sk := enginewf.ProjectComponentSkill(c)
		out[sk.ID] = sk
	}
	return out
}

// ListEffectiveSkills merges built-in Go skills with all dynamically published project component skills.
func (w *Workspace) ListEffectiveSkills() []enginewf.SkillSpec {
	base := enginewf.ListSkills("")
	extra := w.extraComponentSkillsMap()
	for _, sk := range extra {
		base = append(base, sk)
	}
	sort.Slice(base, func(i, j int) bool { return base[i].ID < base[j].ID })
	return base
}

// WriteOutputManifest writes outputs/output-manifest.json from the authoritative SQLite active records.
func (w *Workspace) WriteOutputManifest(projectID string) (string, error) {
	if w.Store == nil {
		return "", fmt.Errorf("workspace store is nil")
	}
	actives, err := w.Store.ListAllActiveExecutions(projectID)
	if err != nil {
		return "", err
	}
	mf := OutputManifest{
		SchemaVersion: enginewf.SchemaVersion,
		ProjectID:     projectID,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
		Entries:       make([]OutputManifestEntry, 0, len(actives)),
	}
	seenComp := make(map[string]bool)
	for _, c := range w.ListWorkspaceComponents() {
		key := fmt.Sprintf("%s@%s", c.QualifiedName, c.Version)
		if !seenComp[key] {
			seenComp[key] = true
			mf.Components = append(mf.Components, key)
		}
	}
	for _, a := range actives {
		mf.Entries = append(mf.Entries, OutputManifestEntry{
			TaskKey:      a.TaskKey,
			SubprojectID: a.SubprojectID,
			StageID:      a.StageID,
			TaskID:       a.TaskID,
			Skill:        a.Skill,
			SkillVersion: a.SkillVersion,
			Version:      a.Version,
			Status:       a.Status,
			Stale:        a.Stale,
			StaleReason:  a.StaleReason,
			Outputs:      a.Outputs,
		})
	}
	raw, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return "", err
	}
	outPath := filepath.Join(w.RootDir, "outputs", "output-manifest.json")
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("outputs", "output-manifest.json")), nil
}

// ReadRegularFileSafe refuses symlinks (SEC-03) and reads regular files within baseDir.
func ReadRegularFileSafe(baseDir, fullPath string) ([]byte, error) {
	if !isWithinDir(baseDir, fullPath) {
		return nil, fmt.Errorf("path %q escapes allowed directory", fullPath)
	}
	fi, err := os.Lstat(fullPath)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular file or symlink %q", fullPath)
	}
	return os.ReadFile(fullPath)
}
