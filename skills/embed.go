// Package skills embeds the canonical portable svg-animator Agent Skill so every
// compiled SVG Animator Studio binary distributes the exact skill bundle matching
// its engine and API version with a deterministic SHA-256 checksum.
package skills

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"sync"
	"time"
)

//go:embed all:svg-animator
var FS embed.FS

// SkillManifest represents skills/svg-animator/manifest.json.
type SkillManifest struct {
	SchemaVersion            string            `json:"schemaVersion"`
	Name                     string            `json:"name"`
	Version                  string            `json:"version"`
	Description              string            `json:"description"`
	CompatibleEngineVersions string            `json:"compatibleEngineVersions"`
	APIVersions              map[string]string `json:"apiVersions"`
	EntryPoint               string            `json:"entryPoint"`
	InstallPaths             map[string]string `json:"installPaths"`
	OptionalClient           map[string]any    `json:"optionalClient"`
	Capabilities             map[string]string `json:"capabilities"`
	SupportedExportFormats   []string          `json:"supportedExportFormats"`
	DeliveryModes            []string          `json:"deliveryModes"`
}

// SkillBundle holds the deterministic ZIP bytes, SHA-256 checksum, manifest, and file count.
type SkillBundle struct {
	ZipBytes  []byte
	SHA256    string
	Manifest  SkillManifest
	FileCount int
	Files     []string
}

// LoadManifest reads and parses the embedded skills/svg-animator/manifest.json.
func LoadManifest() (SkillManifest, error) {
	var m SkillManifest
	raw, err := FS.ReadFile("svg-animator/manifest.json")
	if err != nil {
		return m, fmt.Errorf("reading embedded skill manifest: %w", err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("parsing embedded skill manifest: %w", err)
	}
	return m, nil
}

var (
	skillBundleOnce   sync.Once
	cachedSkillBundle SkillBundle
	cachedSkillErr    error
)

// BuildSkillBundle packages the embedded svg-animator skill directory into a
// deterministic ZIP archive (sorted paths, fixed UTC epoch timestamps) so its
// SHA-256 checksum is reproducible across Windows and Linux builds.
// The deterministic result is memoized in-process and returned as a defensive copy.
func BuildSkillBundle() (SkillBundle, error) {
	skillBundleOnce.Do(func() {
		cachedSkillBundle, cachedSkillErr = buildSkillBundleUncached()
	})
	if cachedSkillErr != nil {
		return SkillBundle{}, cachedSkillErr
	}
	cp := cachedSkillBundle
	cp.ZipBytes = append([]byte(nil), cachedSkillBundle.ZipBytes...)
	cp.Files = append([]string(nil), cachedSkillBundle.Files...)
	return cp, nil
}

func buildSkillBundleUncached() (SkillBundle, error) {
	var out SkillBundle
	manifest, err := LoadManifest()
	if err != nil {
		return out, err
	}

	var paths []string
	err = fs.WalkDir(FS, "svg-animator", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("walking embedded skill files: %w", err)
	}
	sort.Strings(paths)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fixedTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, p := range paths {
		data, rerr := FS.ReadFile(p)
		if rerr != nil {
			_ = zw.Close()
			return out, fmt.Errorf("reading embedded file %s: %w", p, rerr)
		}
		hdr := &zip.FileHeader{
			Name:     p,
			Method:   zip.Deflate,
			Modified: fixedTime,
		}
		hdr.SetMode(0o644)
		w, cerr := zw.CreateHeader(hdr)
		if cerr != nil {
			_ = zw.Close()
			return out, fmt.Errorf("creating zip entry %s: %w", p, cerr)
		}
		if _, werr := w.Write(data); werr != nil {
			_ = zw.Close()
			return out, fmt.Errorf("writing zip entry %s: %w", p, werr)
		}
	}
	if err := zw.Close(); err != nil {
		return out, fmt.Errorf("closing skill bundle zip: %w", err)
	}

	zipBytes := buf.Bytes()
	sum := sha256.Sum256(zipBytes)
	out = SkillBundle{
		ZipBytes:  zipBytes,
		SHA256:    hex.EncodeToString(sum[:]),
		Manifest:  manifest,
		FileCount: len(paths),
		Files:     paths,
	}
	return out, nil
}
