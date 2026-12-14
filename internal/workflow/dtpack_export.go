package workflow

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gopkg.in/yaml.v3"
)

var (
	dtSceneKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	dtSVGFileRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,123}\.svg$`)
	dtFixedTime  = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
)

// dtPackFileEntry matches nigel/digital-twin/pkg/dtpack.FileEntry byte-for-byte.
type dtPackFileEntry struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	ContentType string `json:"content_type"`
}

// dtPackDescriptor matches nigel/digital-twin/pkg/dtpack.Descriptor byte-for-byte.
type dtPackDescriptor struct {
	SchemaVersion int               `json:"schema_version"`
	Format        string            `json:"format"`
	Manifest      string            `json:"manifest"`
	SVG           string            `json:"svg"`
	Files         []dtPackFileEntry `json:"files"`
}

// dtManifestScene matches nigel/digital-twin/dt-designer/internal/sceneexport.ManifestScene.
type dtManifestScene struct {
	SVG string `yaml:"svg"`
}

// dtSceneManifest matches nigel/digital-twin/dt-designer/internal/sceneexport.Manifest (dt-scene-v1) byte-for-byte.
type dtSceneManifest struct {
	SchemaVersion int             `yaml:"schema_version"`
	Format        string          `yaml:"format"`
	SceneID       string          `yaml:"scene_id"`
	Title         string          `yaml:"title,omitempty"`
	Revision      int             `yaml:"revision"`
	GeneratedAt   string          `yaml:"generated_at"`
	Scene         dtManifestScene `yaml:"scene"`
	Bindings      []dtSceneBind   `yaml:"bindings"`
}

type dtSceneBind struct {
	ID       string `yaml:"id"`
	TargetID string `yaml:"target_id"`
	OutputID string `yaml:"output_id"`
	ObjectID string `yaml:"object_id"`
	Property string `yaml:"property"`
}

// BuildDTPack constructs a deterministic Digital Twin 0.5.0-rc1 .dtpack archive
// (format: dt-pack-v1, schema_version: 1) containing dtpack.json, scene-manifest.yaml
// (dt-scene-v1), and a strictly DT-safe validated <svgFilename>.
func BuildDTPack(sceneKey, sceneTitle, svgFilename string, svgBytes []byte) ([]byte, error) {
	key := strings.TrimSpace(sceneKey)
	if !dtSceneKeyRe.MatchString(key) {
		return nil, fmt.Errorf("invalid DT sceneKey %q (must match %s)", sceneKey, dtSceneKeyRe.String())
	}
	title := strings.TrimSpace(sceneTitle)
	if title == "" {
		title = key
	}
	svgName := strings.TrimSpace(svgFilename)
	if svgName == "" {
		svgName = key + ".svg"
	}
	if !dtSVGFileRe.MatchString(svgName) {
		return nil, fmt.Errorf("invalid DT svgFilename %q (must match %s)", svgName, dtSVGFileRe.String())
	}

	if err := scene.ValidateDTSafeSceneSVG(svgBytes); err != nil {
		return nil, fmt.Errorf("SVG failed Digital Twin safe-SVG validation: %w", err)
	}

	// Verify SVG contains extractable IDs so bindings can be attached in DT-Designer
	ids := extractSVGElementIDs(svgBytes)
	if len(ids) == 0 {
		return nil, fmt.Errorf("DT scene SVG must contain at least one element id")
	}

	manifest := dtSceneManifest{
		SchemaVersion: 1,
		Format:        "dt-scene-v1",
		SceneID:       key,
		Title:         title,
		Revision:      1,
		GeneratedAt:   dtFixedTime.Format(time.RFC3339),
		Scene:         dtManifestScene{SVG: svgName},
		Bindings:      []dtSceneBind{},
	}
	manifestBytes, err := yaml.Marshal(&manifest)
	if err != nil {
		return nil, fmt.Errorf("marshaling scene-manifest.yaml: %w", err)
	}

	const manifestName = "scene-manifest.yaml"
	files := []dtPackFileEntry{
		{
			Path:        manifestName,
			Size:        int64(len(manifestBytes)),
			SHA256:      enginewf.ContentSHA256(manifestBytes),
			ContentType: "application/x-yaml",
		},
		{
			Path:        svgName,
			Size:        int64(len(svgBytes)),
			SHA256:      enginewf.ContentSHA256(svgBytes),
			ContentType: "image/svg+xml",
		},
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	desc := dtPackDescriptor{
		SchemaVersion: 1,
		Format:        "dt-pack-v1",
		Manifest:      manifestName,
		SVG:           svgName,
		Files:         files,
	}
	descBytes, err := json.MarshalIndent(desc, "", "  ")
	if err != nil {
		return nil, err
	}
	descBytes = append(descBytes, '\n')

	payloads := map[string][]byte{
		"dtpack.json": descBytes,
		manifestName:  manifestBytes,
		svgName:       svgBytes,
	}
	order := []string{"dtpack.json", manifestName, svgName}
	sort.Strings(order[1:])

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range order {
		data := payloads[name]
		hdr := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: dtFixedTime,
		}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func extractSVGElementIDs(raw []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	seen := make(map[string]bool)
	var out []string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			for _, a := range se.Attr {
				if a.Name.Space == "" && strings.EqualFold(a.Name.Local, "id") && strings.TrimSpace(a.Value) != "" {
					id := strings.TrimSpace(a.Value)
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}
