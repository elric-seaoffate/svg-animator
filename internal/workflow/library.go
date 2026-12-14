package workflow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

var reSafeLibraryID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// LibraryComponentVersion captures one immutable published component version with provenance and hash integrity.
type LibraryComponentVersion struct {
	Version                string   `json:"version"`
	ContentHash            string   `json:"contentHash"`
	FileSHA256             string   `json:"fileSha256"`
	FilePath               string   `json:"filePath"`
	SourceProject          string   `json:"sourceProject,omitempty"`
	PublishedAt            string   `json:"publishedAt"`
	Dependencies           []string `json:"dependencies,omitempty"`
	CompatibleWithPrevious bool     `json:"compatibleWithPrevious"`
	CompatibilityNotes     []string `json:"compatibilityNotes,omitempty"`
}

// LibraryComponentEntry tracks all immutable versions and the currently active version of a shared component.
type LibraryComponentEntry struct {
	QualifiedName string                    `json:"qualifiedName"`
	ActiveVersion string                    `json:"activeVersion"`
	Description   string                    `json:"description,omitempty"`
	Versions      []LibraryComponentVersion `json:"versions"`
}

// LibraryThemeVersion captures one immutable published theme version with provenance and hash integrity.
type LibraryThemeVersion struct {
	Version       string `json:"version"`
	FileSHA256    string `json:"fileSha256"`
	FilePath      string `json:"filePath"`
	SourceProject string `json:"sourceProject,omitempty"`
	PublishedAt   string `json:"publishedAt"`
}

// LibraryThemeEntry tracks all immutable versions and the active version of a shared theme.
type LibraryThemeEntry struct {
	Name          string                `json:"name"`
	ActiveVersion string                `json:"activeVersion"`
	Versions      []LibraryThemeVersion `json:"versions"`
}

// LibraryMetadata is persisted in <LibrariesRoot>/<library>/index.json.
type LibraryMetadata struct {
	SchemaVersion string                           `json:"schemaVersion"`
	LibraryName   string                           `json:"libraryName"`
	Description   string                           `json:"description,omitempty"`
	UpdatedAt     string                           `json:"updatedAt"`
	Components    map[string]LibraryComponentEntry `json:"components"`
	Themes        map[string]LibraryThemeEntry     `json:"themes"`
}

// LibraryPublishResult summarizes a component publish operation and any upgrade compatibility report.
type LibraryPublishResult struct {
	Library             string                        `json:"library"`
	QualifiedName       string                        `json:"qualifiedName"`
	Version             string                        `json:"version"`
	ActiveVersion       string                        `json:"activeVersion"`
	ContentHash         string                        `json:"contentHash"`
	FileSHA256          string                        `json:"fileSha256"`
	CompatibilityReport *scene.ComponentUpgradeReport `json:"compatibilityReport,omitempty"`
}

// SharedLibraryStore manages cross-project versioned reusable component and theme libraries under <WorkflowsRoot>/_libraries.
type SharedLibraryStore struct {
	RootDir string
}

// NewSharedLibraryStore initializes a SharedLibraryStore rooted safely at rootDir.
func NewSharedLibraryStore(rootDir string) (*SharedLibraryStore, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("shared library root directory is required")
	}
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &SharedLibraryStore{RootDir: abs}, nil
}

// DefaultLibraryRootForWorkspace returns the standard sibling <WorkflowsRoot>/_libraries directory for a workspace.
func DefaultLibraryRootForWorkspace(ws *Workspace) string {
	if ws == nil || ws.RootDir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(ws.RootDir), "_libraries")
}

func validateLibraryName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if !reSafeLibraryID.MatchString(n) || strings.Contains(n, "..") {
		return "", fmt.Errorf("invalid library name %q (must match ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$)", name)
	}
	return n, nil
}

func (s *SharedLibraryStore) libraryDir(libName string) (string, error) {
	n, err := validateLibraryName(libName)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.RootDir, n)
	if !isWithinDir(s.RootDir, dir) {
		return "", fmt.Errorf("library path escapes root sandbox")
	}
	return dir, nil
}

func (s *SharedLibraryStore) loadOrInitIndex(libName string) (*LibraryMetadata, string, error) {
	dir, err := s.libraryDir(libName)
	if err != nil {
		return nil, "", err
	}
	idxPath := filepath.Join(dir, "index.json")
	if raw, err := ReadRegularFileSafe(s.RootDir, idxPath); err == nil {
		var meta LibraryMetadata
		if uErr := json.Unmarshal(raw, &meta); uErr != nil {
			return nil, "", fmt.Errorf("corrupt library index %s: %w", libName, uErr)
		}
		if meta.Components == nil {
			meta.Components = make(map[string]LibraryComponentEntry)
		}
		if meta.Themes == nil {
			meta.Themes = make(map[string]LibraryThemeEntry)
		}
		return &meta, dir, nil
	}
	meta := &LibraryMetadata{
		SchemaVersion: "1.0.0",
		LibraryName:   strings.TrimSpace(libName),
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
		Components:    make(map[string]LibraryComponentEntry),
		Themes:        make(map[string]LibraryThemeEntry),
	}
	return meta, dir, nil
}

func atomicWriteJSON(baseRoot, fullPath string, v any) ([]byte, error) {
	if !isWithinDir(baseRoot, fullPath) {
		return nil, fmt.Errorf("target path escapes sandbox")
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := fullPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, fullPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return raw, nil
}

// PublishComponent stores an immutable versioned component definition in libName with compatibility checking and provenance.
func (s *SharedLibraryStore) PublishComponent(libName, sourceProject string, def scene.CompositeDef, force bool) (*LibraryPublishResult, error) {
	if err := ValidateUntrustedComponentDef(def); err != nil {
		return nil, err
	}
	meta, dir, err := s.loadOrInitIndex(libName)
	if err != nil {
		return nil, err
	}
	qName := strings.TrimSpace(def.QualifiedName)
	if qName == "" {
		qName = strings.TrimSpace(def.Name)
	}
	if qName == "" || strings.Contains(qName, "..") || strings.ContainsAny(qName, `/\`) {
		return nil, fmt.Errorf("invalid component qualifiedName %q", qName)
	}
	ver := scene.NormalizeSemVer(def.Version)
	def.Version = ver
	def.QualifiedName = qName
	def.ContentHash = scene.ComputeComponentContentHash(def)

	entry := meta.Components[qName]
	entry.QualifiedName = qName
	if def.Description != "" {
		entry.Description = def.Description
	}

	// Compatibility check against existing active version (if different version)
	compatOK := true
	var compatNotes []string
	var compatReport *scene.ComponentUpgradeReport
	if entry.ActiveVersion != "" && entry.ActiveVersion != ver {
		if prevDef, _, loadErr := s.ImportComponent(libName, qName, entry.ActiveVersion); loadErr == nil {
			rep := scene.CheckComponentUpgradeCompatibility(prevDef, def)
			compatReport = &rep
			compatOK = rep.Compatible
			if len(rep.AddedParams) > 0 {
				compatNotes = append(compatNotes, "added params: "+strings.Join(rep.AddedParams, ", "))
			}
			compatNotes = append(compatNotes, rep.BreakingChanges...)
			if !rep.Compatible && !force {
				return nil, fmt.Errorf("INCOMPATIBLE_UPGRADE: publishing %s@%s over %s introduces breaking changes (%s); pass force=true to override",
					qName, ver, entry.ActiveVersion, strings.Join(rep.BreakingChanges, "; "))
			}
		}
	}

	// Extract child component dependencies by canonical QualifiedName (DEF-S25-001)
	depSet := make(map[string]bool)
	for _, ch := range def.ChildComponents {
		if cn := strings.TrimSpace(ch.ComponentRef); cn != "" {
			depSet[cn] = true
		}
	}
	if len(depSet) == 0 {
		for _, d := range def.Dependencies {
			if cn := strings.TrimSpace(d.ComponentID); cn != "" {
				if _, exists := meta.Components[cn]; exists {
					depSet[cn] = true
				}
			}
		}
	}
	deps := make([]string, 0, len(depSet))
	for d := range depSet {
		deps = append(deps, d)
	}
	sort.Strings(deps)

	relFile := filepath.ToSlash(filepath.Join("components", fmt.Sprintf("%s@%s.json", qName, ver)))
	fullFile := filepath.Join(dir, filepath.FromSlash(relFile))
	raw, err := atomicWriteJSON(s.RootDir, fullFile, def)
	if err != nil {
		return nil, err
	}
	fileSHA := enginewf.ContentSHA256(raw)

	verRec := LibraryComponentVersion{
		Version:                ver,
		ContentHash:            def.ContentHash,
		FileSHA256:             fileSHA,
		FilePath:               relFile,
		SourceProject:          strings.TrimSpace(sourceProject),
		PublishedAt:            time.Now().UTC().Format(time.RFC3339),
		Dependencies:           deps,
		CompatibleWithPrevious: compatOK,
		CompatibilityNotes:     compatNotes,
	}

	// Replace existing version entry if re-publishing identical semver, else append
	replaced := false
	for i := range entry.Versions {
		if entry.Versions[i].Version == ver {
			entry.Versions[i] = verRec
			replaced = true
			break
		}
	}
	if !replaced {
		entry.Versions = append(entry.Versions, verRec)
	}
	entry.ActiveVersion = ver
	meta.Components[qName] = entry
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if _, err := atomicWriteJSON(s.RootDir, filepath.Join(dir, "index.json"), meta); err != nil {
		return nil, err
	}
	return &LibraryPublishResult{
		Library:             meta.LibraryName,
		QualifiedName:       qName,
		Version:             ver,
		ActiveVersion:       entry.ActiveVersion,
		ContentHash:         def.ContentHash,
		FileSHA256:          fileSHA,
		CompatibilityReport: compatReport,
	}, nil
}

// ImportComponent loads a component definition by pinned version (or active version if empty) and verifies its SHA-256 hash.
func (s *SharedLibraryStore) ImportComponent(libName, qualifiedName, version string) (scene.CompositeDef, LibraryComponentVersion, error) {
	meta, dir, err := s.loadOrInitIndex(libName)
	if err != nil {
		return scene.CompositeDef{}, LibraryComponentVersion{}, err
	}
	entry, ok := meta.Components[strings.TrimSpace(qualifiedName)]
	if !ok {
		return scene.CompositeDef{}, LibraryComponentVersion{}, fmt.Errorf("component %q not found in shared library %q", qualifiedName, libName)
	}
	wantVer := strings.TrimSpace(version)
	if wantVer == "" {
		wantVer = entry.ActiveVersion
	}
	var found *LibraryComponentVersion
	for i := range entry.Versions {
		if entry.Versions[i].Version == wantVer {
			found = &entry.Versions[i]
			break
		}
	}
	if found == nil {
		return scene.CompositeDef{}, LibraryComponentVersion{}, fmt.Errorf("component %q version %q not found in library %q", qualifiedName, wantVer, libName)
	}
	fullPath := filepath.Join(dir, filepath.FromSlash(found.FilePath))
	raw, err := ReadRegularFileSafe(s.RootDir, fullPath)
	if err != nil {
		return scene.CompositeDef{}, LibraryComponentVersion{}, err
	}
	if found.FileSHA256 != "" && enginewf.ContentSHA256(raw) != found.FileSHA256 {
		return scene.CompositeDef{}, LibraryComponentVersion{}, fmt.Errorf("integrity check failed for %s@%s in library %q (file SHA-256 mismatch)", qualifiedName, wantVer, libName)
	}
	var def scene.CompositeDef
	if err := json.Unmarshal(raw, &def); err != nil {
		return scene.CompositeDef{}, LibraryComponentVersion{}, fmt.Errorf("decoding component %s@%s: %w", qualifiedName, wantVer, err)
	}
	if err := ValidateUntrustedComponentDef(def); err != nil {
		return scene.CompositeDef{}, LibraryComponentVersion{}, err
	}
	return def, *found, nil
}

// ImportComponentWithDeps imports a shared component and its transitive child component dependencies into targetWS.
func (s *SharedLibraryStore) ImportComponentWithDeps(libName, qualifiedName, version string, targetWS *Workspace, includeDeps bool) ([]string, error) {
	if targetWS == nil {
		return nil, fmt.Errorf("target workspace is nil")
	}
	visited := make(map[string]bool)
	imported := make([]string, 0)
	var walk func(qName, ver string) error
	walk = func(qName, ver string) error {
		key := qName + "@" + ver
		if visited[key] {
			return nil
		}
		visited[key] = true
		def, metaVer, err := s.ImportComponent(libName, qName, ver)
		if err != nil {
			return err
		}
		if includeDeps {
			for _, depName := range metaVer.Dependencies {
				if err := walk(depName, ""); err != nil {
					return fmt.Errorf("importing dependency %q of %q: %w", depName, qName, err)
				}
			}
		}
		if _, err := targetWS.SaveComponent(def); err != nil {
			return err
		}
		imported = append(imported, fmt.Sprintf("%s@%s", def.QualifiedName, def.Version))
		return nil
	}
	if err := walk(qualifiedName, version); err != nil {
		return nil, err
	}
	return imported, nil
}

// RestoreComponentVersion switches the active version of a shared library component back to a previously published immutable version.
func (s *SharedLibraryStore) RestoreComponentVersion(libName, qualifiedName, version string) (*LibraryComponentVersion, error) {
	meta, dir, err := s.loadOrInitIndex(libName)
	if err != nil {
		return nil, err
	}
	entry, ok := meta.Components[strings.TrimSpace(qualifiedName)]
	if !ok {
		return nil, fmt.Errorf("component %q not found in library %q", qualifiedName, libName)
	}
	wantVer := scene.NormalizeSemVer(version)
	var matched *LibraryComponentVersion
	for i := range entry.Versions {
		if entry.Versions[i].Version == wantVer {
			matched = &entry.Versions[i]
			break
		}
	}
	if matched == nil {
		return nil, fmt.Errorf("version %q of %q not found in library %q", wantVer, qualifiedName, libName)
	}
	// Verify historical file integrity before restoring active pointer
	if _, _, err := s.ImportComponent(libName, qualifiedName, wantVer); err != nil {
		return nil, err
	}
	entry.ActiveVersion = wantVer
	meta.Components[strings.TrimSpace(qualifiedName)] = entry
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if _, err := atomicWriteJSON(s.RootDir, filepath.Join(dir, "index.json"), meta); err != nil {
		return nil, err
	}
	return matched, nil
}

// PublishTheme persists an immutable versioned theme configuration into a shared library.
func (s *SharedLibraryStore) PublishTheme(libName, sourceProject string, theme enginewf.ThemeConfig) (*LibraryThemeVersion, error) {
	meta, dir, err := s.loadOrInitIndex(libName)
	if err != nil {
		return nil, err
	}
	tName := strings.TrimSpace(theme.Name)
	if tName == "" || strings.Contains(tName, "..") || strings.ContainsAny(tName, `/\`) {
		return nil, fmt.Errorf("invalid theme name %q", theme.Name)
	}
	ver := scene.NormalizeSemVer(theme.Version)
	theme.Version = ver

	relFile := filepath.ToSlash(filepath.Join("themes", fmt.Sprintf("%s@%s.json", tName, ver)))
	fullFile := filepath.Join(dir, filepath.FromSlash(relFile))
	raw, err := atomicWriteJSON(s.RootDir, fullFile, theme)
	if err != nil {
		return nil, err
	}
	verRec := LibraryThemeVersion{
		Version:       ver,
		FileSHA256:    enginewf.ContentSHA256(raw),
		FilePath:      relFile,
		SourceProject: strings.TrimSpace(sourceProject),
		PublishedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	entry := meta.Themes[tName]
	entry.Name = tName
	replaced := false
	for i := range entry.Versions {
		if entry.Versions[i].Version == ver {
			entry.Versions[i] = verRec
			replaced = true
			break
		}
	}
	if !replaced {
		entry.Versions = append(entry.Versions, verRec)
	}
	entry.ActiveVersion = ver
	meta.Themes[tName] = entry
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if _, err := atomicWriteJSON(s.RootDir, filepath.Join(dir, "index.json"), meta); err != nil {
		return nil, err
	}
	return &verRec, nil
}

// ImportTheme loads a versioned theme (or active version if empty) from a shared library and verifies its hash.
func (s *SharedLibraryStore) ImportTheme(libName, themeName, version string) (enginewf.ThemeConfig, LibraryThemeVersion, error) {
	meta, dir, err := s.loadOrInitIndex(libName)
	if err != nil {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, err
	}
	entry, ok := meta.Themes[strings.TrimSpace(themeName)]
	if !ok {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, fmt.Errorf("theme %q not found in shared library %q", themeName, libName)
	}
	wantVer := strings.TrimSpace(version)
	if wantVer == "" {
		wantVer = entry.ActiveVersion
	}
	var found *LibraryThemeVersion
	for i := range entry.Versions {
		if entry.Versions[i].Version == wantVer {
			found = &entry.Versions[i]
			break
		}
	}
	if found == nil {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, fmt.Errorf("theme %q version %q not found in library %q", themeName, wantVer, libName)
	}
	fullPath := filepath.Join(dir, filepath.FromSlash(found.FilePath))
	raw, err := ReadRegularFileSafe(s.RootDir, fullPath)
	if err != nil {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, err
	}
	if found.FileSHA256 != "" && enginewf.ContentSHA256(raw) != found.FileSHA256 {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, fmt.Errorf("integrity check failed for theme %s@%s in library %q", themeName, wantVer, libName)
	}
	var theme enginewf.ThemeConfig
	if err := json.Unmarshal(raw, &theme); err != nil {
		return enginewf.ThemeConfig{}, LibraryThemeVersion{}, err
	}
	return theme, *found, nil
}

// ListLibraries returns metadata for all shared libraries under RootDir sorted by library name.
func (s *SharedLibraryStore) ListLibraries() ([]LibraryMetadata, error) {
	entries, err := os.ReadDir(s.RootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []LibraryMetadata{}, nil
		}
		return nil, err
	}
	out := make([]LibraryMetadata, 0)
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		if _, err := validateLibraryName(ent.Name()); err != nil {
			continue
		}
		meta, _, err := s.loadOrInitIndex(ent.Name())
		if err == nil && meta != nil {
			out = append(out, *meta)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LibraryName < out[j].LibraryName
	})
	return out, nil
}

// GetLibrary returns metadata for a single shared library.
func (s *SharedLibraryStore) GetLibrary(libName string) (*LibraryMetadata, error) {
	dir, err := s.libraryDir(libName)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); err != nil {
		return nil, fmt.Errorf("shared library %q not found", libName)
	}
	meta, _, err := s.loadOrInitIndex(libName)
	return meta, err
}
