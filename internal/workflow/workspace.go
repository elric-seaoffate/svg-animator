// Package workflow implements persistent Stage 22 project workspaces,
// immutable script/artifact snapshots, asset integrity verification, and
// SQLite-backed versioned execution history.
package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

var (
	workspaceLocksMu sync.Mutex
	workspaceLocks   = make(map[string]chan struct{})
)

func getWorkspaceSem(dir string) chan struct{} {
	key := strings.TrimSpace(dir)
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	if real, err := filepath.EvalSymlinks(key); err == nil {
		key = real
	}
	key = filepath.Clean(key)

	workspaceLocksMu.Lock()
	sem, ok := workspaceLocks[key]
	if !ok {
		sem = make(chan struct{}, 1)
		workspaceLocks[key] = sem
	}
	workspaceLocksMu.Unlock()
	return sem
}

// lockCanonicalDir acquires a process-wide lock keyed by canonical directory path.
func lockCanonicalDir(dir string) func() {
	sem := getWorkspaceSem(dir)
	sem <- struct{}{}
	return func() { <-sem }
}

// LockCanonicalDirContext acquires the per-workspace lock while respecting ctx.Done()
// so paused/stalled runs cannot wedge waiting HTTP callers or async slots indefinitely (ADV-B-04).
func LockCanonicalDirContext(ctx context.Context, dir string) (func(), error) {
	if ctx == nil {
		return lockCanonicalDir(dir), nil
	}
	sem := getWorkspaceSem(dir)
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// AtomicWriteWorkspaceFile acquires the workspace lock, validates that relPath is a safe
// non-protected workspace path, and writes data atomically via temp+rename (ADV-B-04 / C-SEC-08 / D-MED-01).
func AtomicWriteWorkspaceFile(ctx context.Context, wsDir, relPath string, data []byte, perm os.FileMode) (string, error) {
	target, slashRel, err := ValidateWritableWorkspacePath(wsDir, relPath)
	if err != nil {
		return "", err
	}
	unlock, err := LockCanonicalDirContext(ctx, wsDir)
	if err != nil {
		return "", err
	}
	defer unlock()
	// Re-check symlink safety under lock before writing
	if _, _, err := ValidateWritableWorkspacePath(wsDir, relPath); err != nil {
		return "", err
	}
	if err := atomicWriteFileSafe(target, data, perm); err != nil {
		return "", err
	}
	return slashRel, nil
}

func atomicWriteFileSafe(target string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sva-atomic-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func compareSemVerDesc(a, b string) bool {
	parse := func(v string) ([3]int, string, bool) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		core := v
		suffix := ""
		if idx := strings.IndexAny(v, "-+"); idx >= 0 {
			core = v[:idx]
			suffix = v[idx:]
		}
		parts := strings.Split(core, ".")
		if len(parts) != 3 {
			return [3]int{}, v, false
		}
		var nums [3]int
		for i := 0; i < 3; i++ {
			n, err := strconv.Atoi(parts[i])
			if err != nil || n < 0 {
				return [3]int{}, v, false
			}
			nums[i] = n
		}
		return nums, suffix, true
	}
	na, sa, oka := parse(a)
	nb, sb, okb := parse(b)
	if oka && okb {
		for i := 0; i < 3; i++ {
			if na[i] != nb[i] {
				return na[i] > nb[i]
			}
		}
		if (sa == "") != (sb == "") {
			return sa == "" // release > pre-release
		}
		return sa > sb
	}
	return a > b
}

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

// OpenExistingWorkspace opens an existing Stage 22 workspace directory WITHOUT creating
// any directories or SQLite files on disk (C-SEC-05 / D-MED-04: read-only scopes cannot
// create phantom projects by probing nonexistent projectIds).
func OpenExistingWorkspace(rootDir string) (*Workspace, error) {
	absRoot, err := filepath.Abs(strings.TrimSpace(rootDir))
	if err != nil {
		return nil, fmt.Errorf("resolving workspace path: %w", err)
	}
	fi, err := os.Lstat(absRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return nil, fmt.Errorf("workspace %q is not a valid directory", absRoot)
	}
	dbPath := filepath.Join(absRoot, "workflow.db")
	if _, serr := os.Stat(dbPath); serr != nil {
		if os.IsNotExist(serr) {
			return nil, os.ErrNotExist
		}
		return nil, serr
	}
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
		altYml := filepath.Join(w.RootDir, "master.yml")
		altJSON := filepath.Join(w.RootDir, "master.json")
		if _, errY := os.Stat(altYml); errY == nil {
			masterPath = altYml
		} else if _, err2 := os.Stat(altJSON); err2 == nil {
			masterPath = altJSON
		} else {
			return nil, fmt.Errorf("neither master.yaml, master.yml, nor master.json found in %s", w.RootDir)
		}
	}

	rawMaster, err := ReadRegularFileSafe(w.RootDir, masterPath)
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
	childRawBytes := make(map[string][]byte)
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
			rawChild, err := ReadRegularFileSafe(w.RootDir, fullChildPath)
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
			childRawBytes[ref] = rawChild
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
		rawAsset, err := ReadRegularFileSafe(assetsRoot, assetFull)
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
			if rawChild, ok := childRawBytes[ref]; ok {
				cHash := childHashes[ref]
				cSnap, _ := w.writeImmutableSnapshot("child-"+cs.ID, cHash, rawChild)
				if err := w.Store.SaveScriptRevision(enginewf.ScriptRevisionRecord{
					ProjectID:          ms.Project.ID,
					ScriptID:           cs.ID,
					ScriptKind:         "child",
					MacroSchemaVersion: cs.SchemaVersion,
					Version:            cs.Version,
					ContentSHA256:      cHash,
					SnapshotPath:       cSnap,
					CreatedAt:          now,
				}); err != nil {
					return loaded, fmt.Errorf("recording child script revision %q: %w", cs.ID, err)
				}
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
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return enginewf.ArtifactRecord{}, err
	}
	f, err := os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return enginewf.ArtifactRecord{}, fmt.Errorf("refusing to overwrite existing versioned artifact %s", outPath)
		}
		return enginewf.ArtifactRecord{}, err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(outPath)
		if werr != nil {
			return enginewf.ArtifactRecord{}, werr
		}
		return enginewf.ArtifactRecord{}, cerr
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

// WidgetContractMetadata exposes machine-readable external web/GUI integration metadata for exported widgets (Stage 25).
type WidgetContractMetadata struct {
	ComponentID            string   `json:"componentId,omitempty"`
	ComponentName          string   `json:"componentName,omitempty"`
	ComponentVersion       string   `json:"componentVersion,omitempty"`
	InstanceName           string   `json:"instanceName,omitempty"`
	ViewBox                string   `json:"viewBox,omitempty"`
	Width                  float64  `json:"width,omitempty"`
	Height                 float64  `json:"height,omitempty"`
	AspectRatio            string   `json:"aspectRatio,omitempty"`
	Slots                  []string `json:"slots,omitempty"`
	VisualStates           []string `json:"visualStates,omitempty"`
	Parameters             []string `json:"parameters,omitempty"`
	DataBindingTargets     []string `json:"dataBindingTargets,omitempty"`
	Dependencies           []string `json:"dependencies,omitempty"`
	ReducedMotionSupported bool     `json:"reducedMotionSupported"`
	AccessibilityGuidance  string   `json:"accessibilityGuidance,omitempty"`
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
	Widget       *WidgetContractMetadata   `json:"widget,omitempty"`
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
	if err := atomicWriteFileSafe(full, raw, 0o644); err != nil {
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
		return compareSemVerDesc(all[i].Version, all[j].Version)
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
	compByName := make(map[string]scene.CompositeDef)
	seenComp := make(map[string]bool)
	for _, c := range w.ListWorkspaceComponents() {
		key := fmt.Sprintf("%s@%s", c.QualifiedName, c.Version)
		if !seenComp[key] {
			seenComp[key] = true
			mf.Components = append(mf.Components, key)
		}
		if _, exists := compByName[c.QualifiedName]; !exists {
			compByName[c.QualifiedName] = c
		}
	}
	for _, a := range actives {
		entry := OutputManifestEntry{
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
		}
		entry.Widget = w.extractWidgetMetadata(a, compByName)
		mf.Entries = append(mf.Entries, entry)
	}
	raw, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return "", err
	}
	outPath := filepath.Join(w.RootDir, "outputs", "output-manifest.json")
	if err := atomicWriteFileSafe(outPath, raw, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("outputs", "output-manifest.json")), nil
}

// WriteRunLog saves a human-readable execution log inside history/run-<runId>.log
// and refreshes outputs/last-run.log so recipes, logs, and outputs stay together cleanly.
func (w *Workspace) WriteRunLog(runID string, lines []string) (string, error) {
	safeRun := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, strings.TrimSpace(runID))
	if safeRun == "" {
		safeRun = "run"
	}
	content := strings.Join(lines, "\n") + "\n"
	histDir := filepath.Join(w.RootDir, "history")
	if err := os.MkdirAll(histDir, 0o755); err != nil {
		return "", err
	}
	histFile := filepath.Join(histDir, safeRun+".log")
	if err := atomicWriteFileSafe(histFile, []byte(content), 0o644); err != nil {
		return "", err
	}
	outDir := filepath.Join(w.RootDir, "outputs")
	if err := os.MkdirAll(outDir, 0o755); err == nil {
		_ = atomicWriteFileSafe(filepath.Join(outDir, "last-run.log"), []byte(content), 0o644)
	}
	return filepath.ToSlash(filepath.Join("history", safeRun+".log")), nil
}

// ReadRegularFileSafe refuses symlinks (SEC-03 / SEC-012) at the leaf AND every
// intermediate directory segment inside baseDir, and reads only regular files.
func ReadRegularFileSafe(baseDir, fullPath string) ([]byte, error) {
	if !isWithinDir(baseDir, fullPath) {
		return nil, fmt.Errorf("path %q escapes allowed directory", fullPath)
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	absTarget, err := filepath.Abs(fullPath)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, fmt.Errorf("path %q escapes allowed directory", fullPath)
	}
	cur := absBase
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		fi, lerr := os.Lstat(cur)
		if lerr != nil {
			return nil, lerr
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink segment in path %q", fullPath)
		}
	}
	fi, err := os.Lstat(absTarget)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular file or symlink %q", fullPath)
	}
	// D-HIGH-05 / D-ASSURE-LOW-04: Open the handle, verify regular file via f.Stat(), and bound read via io.LimitReader.
	const maxSafeRegularReadBytes int64 = 256 * 1024 * 1024
	if fi.Size() > maxSafeRegularReadBytes {
		return nil, fmt.Errorf("file %q (%d bytes) exceeds maximum safe read limit (%d bytes)", filepath.Base(absTarget), fi.Size(), maxSafeRegularReadBytes)
	}
	f, err := os.Open(absTarget)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ffi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !ffi.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular file %q", fullPath)
	}
	if ffi.Size() > maxSafeRegularReadBytes {
		return nil, fmt.Errorf("file %q (%d bytes) exceeds maximum safe read limit (%d bytes)", filepath.Base(absTarget), ffi.Size(), maxSafeRegularReadBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSafeRegularReadBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSafeRegularReadBytes {
		return nil, fmt.Errorf("file %q exceeds maximum safe read limit (%d bytes)", filepath.Base(absTarget), maxSafeRegularReadBytes)
	}
	return data, nil
}

func (w *Workspace) extractWidgetMetadata(a enginewf.TaskExecutionRecord, compByName map[string]scene.CompositeDef) *WidgetContractMetadata {
	hasSVG := false
	svgRel := ""
	for _, o := range a.Outputs {
		if strings.EqualFold(o.MimeType, "image/svg+xml") || strings.HasSuffix(strings.ToLower(o.Path), ".svg") {
			hasSVG = true
			svgRel = o.Path
			break
		}
	}
	compName := ""
	if strings.HasPrefix(a.Skill, "component.use:") {
		compName = strings.TrimPrefix(a.Skill, "component.use:")
	} else if a.Skill == "component.instantiate" {
		if c, ok := a.ResolvedParams["component"].(string); ok {
			compName = c
		}
	}
	if !hasSVG && compName == "" {
		return nil
	}
	wm := &WidgetContractMetadata{
		ComponentName:          compName,
		ReducedMotionSupported: true,
		AccessibilityGuidance:  "Wrap decorative SVG in native interactive HTML (<button>, <a>, or role='region' with aria-label) and set aria-hidden='true' on purely decorative artwork; expose live telemetry values via aria-live or semantic text.",
	}
	if inst, ok := a.ResolvedParams["instanceName"].(string); ok && inst != "" {
		wm.InstanceName = inst
	}
	if def, ok := compByName[compName]; ok {
		wm.ComponentID = def.ComponentID
		wm.ComponentVersion = def.Version
		wm.Slots = append([]string{}, def.SlotOrder...)
		for _, ap := range def.AnimationPresets {
			wm.VisualStates = append(wm.VisualStates, ap.Name)
		}
		for _, cp := range def.ComponentParameters {
			wm.Parameters = append(wm.Parameters, cp.Name)
		}
		for _, ch := range def.ChildComponents {
			if ch.ComponentRef != "" {
				wm.Dependencies = append(wm.Dependencies, ch.ComponentRef)
			}
		}
	}
	if hasSVG && svgRel != "" {
		if raw, err := ReadRegularFileSafe(w.RootDir, filepath.Join(w.RootDir, filepath.FromSlash(svgRel))); err == nil {
			s := string(raw)
			if idx := strings.Index(s, `viewBox="`); idx >= 0 {
				rest := s[idx+9:]
				if end := strings.Index(rest, `"`); end > 0 {
					wm.ViewBox = rest[:end]
					parts := strings.Fields(wm.ViewBox)
					if len(parts) == 4 {
						var vx, vy, vw, vh float64
						if _, err := fmt.Sscanf(wm.ViewBox, "%f %f %f %f", &vx, &vy, &vw, &vh); err == nil && vw > 0 && vh > 0 {
							wm.Width = vw
							wm.Height = vh
							wm.AspectRatio = fmt.Sprintf("%.3f", vw/vh)
						}
					}
				}
			}
			// Extract semantic target IDs (id="...") suitable for external data binding (capped at 40)
			scan := s
			seen := make(map[string]bool)
			for len(wm.DataBindingTargets) < 40 {
				pos := strings.Index(scan, ` id="`)
				if pos < 0 {
					break
				}
				scan = scan[pos+5:]
				end := strings.Index(scan, `"`)
				if end <= 0 {
					break
				}
				idVal := scan[:end]
				if idVal != "" && !seen[idVal] && !strings.HasPrefix(idVal, "sva-scene-root") {
					seen[idVal] = true
					wm.DataBindingTargets = append(wm.DataBindingTargets, idVal)
				}
				scan = scan[end+1:]
			}
		}
	}
	return wm
}
