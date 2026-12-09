// Package workflow implements persistent Stage 22 project workspaces,
// immutable script/artifact snapshots, asset integrity verification, and
// SQLite-backed versioned execution history.
package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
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
	for _, sub := range []string{"", "scripts", "theme", "assets", "outputs", "history"} {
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

	val := enginewf.ValidateMasterScript(ms, children)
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
