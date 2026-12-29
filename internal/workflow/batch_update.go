package workflow

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// BatchScriptUpdateRequest describes an atomic multi-file update to master.yaml, child scripts, and/or SVG assets (Stage 24).
type BatchScriptUpdateRequest struct {
	MasterScript *string           `json:"masterScript,omitempty"`
	ChildScripts map[string]string `json:"childScripts,omitempty"`
	Assets       map[string]string `json:"assets,omitempty"`
}

// BatchScriptUpdateResult reports the outcome of an atomic validate-before-swap multi-script update.
type BatchScriptUpdateResult struct {
	Applied       bool                      `json:"applied"`
	UpdatedFiles  []string                  `json:"updatedFiles,omitempty"`
	MasterSHA256  string                    `json:"masterSha256,omitempty"`
	Validation    enginewf.ValidationResult `json:"validation"`
	ExecutionPlan []string                  `json:"executionPlan,omitempty"`
}

// ApplyAtomicScriptBatch stages all proposed script/asset changes in a sibling temp directory,
// runs complete workspace validation (schema, skill params, asset safety, DAG acyclicity),
// and only swaps the updated files into ws.RootDir if validation passes with zero errors.
// On any error, the live workspace remains 100% untouched.
func ApplyAtomicScriptBatch(ws *Workspace, req BatchScriptUpdateRequest) (*BatchScriptUpdateResult, error) {
	if ws == nil {
		return nil, fmt.Errorf("workspace is nil")
	}
	unlock := lockCanonicalDir(ws.RootDir)
	defer unlock()
	if req.MasterScript == nil && len(req.ChildScripts) == 0 && len(req.Assets) == 0 {
		return nil, fmt.Errorf("batch update requires at least one of masterScript, childScripts, or assets")
	}

	// Pre-validate all proposed relative paths against the live workspace sandbox before staging
	stagedWrites := make(map[string][]byte)
	if req.MasterScript != nil {
		stagedWrites["master.yaml"] = []byte(*req.MasterScript)
	}
	for rel, content := range req.ChildScripts {
		_, cleanRel, err := ValidateWritableWorkspacePath(ws.RootDir, rel)
		if err != nil {
			return nil, fmt.Errorf("unsafe child script path %q: %w", rel, err)
		}
		stagedWrites[cleanRel] = []byte(content)
	}
	for rel, content := range req.Assets {
		cleanAsset := filepath.ToSlash(filepath.Clean(strings.TrimSpace(rel)))
		if _, err := ResolveSandboxedSubpath(filepath.Join(ws.RootDir, "assets"), cleanAsset); err != nil {
			return nil, fmt.Errorf("unsafe asset path %q: %w", rel, err)
		}
		stagedWrites[filepath.ToSlash(filepath.Join("assets", cleanAsset))] = []byte(content)
	}

	// Create temporary sibling staging directory
	stageDir, err := os.MkdirTemp(filepath.Dir(ws.RootDir), ".s24-batch-stage-*")
	if err != nil {
		return nil, fmt.Errorf("creating batch staging directory: %w", err)
	}
	defer os.RemoveAll(stageDir)

	// Copy existing declarative files (master.yaml, master.json, scripts/, assets/, components/) into staging
	copyDirIfExists := func(sub string) error {
		srcDir := filepath.Join(ws.RootDir, sub)
		info, err := os.Stat(srcDir)
		if err != nil || !info.IsDir() {
			return nil
		}
		return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(ws.RootDir, path)
			if err != nil {
				return err
			}
			dst := filepath.Join(stageDir, rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755)
			}
			if !d.Type().IsRegular() {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dst, raw, 0o644)
		})
	}
	for _, mf := range []string{"master.yaml", "master.yml", "master.json"} {
		if req.MasterScript != nil && mf != "master.yaml" {
			continue
		}
		src := filepath.Join(ws.RootDir, mf)
		if raw, err := ReadRegularFileSafe(ws.RootDir, src); err == nil {
			_ = os.WriteFile(filepath.Join(stageDir, mf), raw, 0o644)
		}
	}
	for _, sub := range []string{"scripts", "assets", "components"} {
		if err := copyDirIfExists(sub); err != nil {
			return nil, fmt.Errorf("staging %s: %w", sub, err)
		}
	}

	// Apply proposed writes inside staging directory
	for rel, data := range stagedWrites {
		dst, err := ResolveSandboxedSubpath(stageDir, rel)
		if err != nil {
			return nil, fmt.Errorf("staging path %q: %w", rel, err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return nil, err
		}
	}

	// Open staging workspace and run full authoritative Go validation
	stagedWS, err := InitWorkspace(stageDir)
	if err != nil {
		return nil, fmt.Errorf("initializing staging workspace: %w", err)
	}
	loaded, loadErr := stagedWS.LoadAndValidate()
	_ = stagedWS.Close()
	if loadErr != nil {
		return &BatchScriptUpdateResult{Applied: false}, fmt.Errorf("batch validation load error (live workspace unchanged): %w", loadErr)
	}
	if !loaded.Validation.Valid {
		msg := "validation failed"
		if len(loaded.Validation.Errors) > 0 {
			msg = loaded.Validation.Errors[0].Error()
		}
		return &BatchScriptUpdateResult{
			Applied:    false,
			Validation: loaded.Validation,
		}, fmt.Errorf("BATCH_VALIDATION_FAILED (live workspace unchanged): %s", msg)
	}

	// Validation succeeded: snapshot existing targets so any mid-swap error can be rolled back cleanly
	sortedRels := make([]string, 0, len(stagedWrites))
	for rel := range stagedWrites {
		sortedRels = append(sortedRels, rel)
	}
	sort.Strings(sortedRels)

	type rollbackEntry struct {
		dst     string
		existed bool
		prev    []byte
		perm    os.FileMode
	}
	backups := make([]rollbackEntry, 0, len(sortedRels))
	rollbackAll := func() {
		for i := len(backups) - 1; i >= 0; i-- {
			b := backups[i]
			if b.existed {
				_ = atomicWriteFileSafe(b.dst, b.prev, b.perm)
			} else {
				_ = os.Remove(b.dst)
			}
		}
	}

	updatedFiles := make([]string, 0, len(sortedRels))
	for _, rel := range sortedRels {
		data := stagedWrites[rel]
		dst, err := ResolveSandboxedSubpath(ws.RootDir, rel)
		if err != nil {
			rollbackAll()
			return nil, err
		}
		var entry rollbackEntry
		entry.dst = dst
		if info, statErr := os.Lstat(dst); statErr == nil {
			if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				rollbackAll()
				return nil, fmt.Errorf("refusing to overwrite directory or symlink at %q", rel)
			}
			prevBytes, rerr := os.ReadFile(dst)
			if rerr != nil {
				rollbackAll()
				return nil, fmt.Errorf("backing up %q before batch swap: %w", rel, rerr)
			}
			entry.existed = true
			entry.prev = prevBytes
			entry.perm = info.Mode().Perm()
		}
		if err := atomicWriteFileSafe(dst, data, 0o644); err != nil {
			rollbackAll()
			return nil, fmt.Errorf("swapping %q into live workspace (rolled back): %w", rel, err)
		}
		backups = append(backups, entry)
		updatedFiles = append(updatedFiles, rel)
	}
	if req.MasterScript != nil {
		for _, legacyMaster := range []string{"master.yml", "master.json"} {
			p := filepath.Join(ws.RootDir, legacyMaster)
			if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
				prev, rerr := os.ReadFile(p)
				if rerr == nil {
					backups = append(backups, rollbackEntry{
						dst:     p,
						existed: true,
						prev:    prev,
						perm:    info.Mode().Perm(),
					})
				}
				_ = os.Remove(p)
			}
		}
	}

	// Re-sync live workspace SQLite script snapshots and propagate any unexpected load error
	liveLoaded, loadErr := ws.LoadAndValidate()
	if loadErr != nil {
		rollbackAll()
		return nil, fmt.Errorf("re-syncing live workspace after batch swap (rolled back): %w", loadErr)
	}
	var order []string
	masterSHA := loaded.MasterSHA256
	if liveLoaded != nil {
		masterSHA = liveLoaded.MasterSHA256
		if liveLoaded.Graph != nil {
			order = liveLoaded.Graph.Order
		}
	} else if loaded.Graph != nil {
		order = loaded.Graph.Order
	}

	return &BatchScriptUpdateResult{
		Applied:       true,
		UpdatedFiles:  updatedFiles,
		MasterSHA256:  masterSHA,
		Validation:    loaded.Validation,
		ExecutionPlan: order,
	}, nil
}
