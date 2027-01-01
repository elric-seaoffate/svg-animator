package scene

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Digital Twin 840ae5d importer ceilings (Section 3.1–3.4 of DT Consumer Requirements).
const (
	DTMaxParameters          = 64
	DTMaxTargetsPerParam     = 32
	DTMaxZipBytes            = 4 * 1024 * 1024 // 4 MiB
	DTMaxArchiveEntries      = 32
	DTMaxEntryUncompressed   = 2 * 1024 * 1024 // 2 MiB
	DTMaxTotalUncompressed   = 8 * 1024 * 1024 // 8 MiB
	DTMaxCompressionRatio    = 50.0
	DTMaxSVGBytes            = 1 * 1024 * 1024 // 1 MiB
	DTBaselineRuntimeVersion = "1.2.1"
)

// WidgetRuntimePropertySpec declares one supported visual property in widget-runtime-manifest.json.
type WidgetRuntimePropertySpec struct {
	Types []string `json:"types"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
}

// WidgetRuntimeManifest matches Digital Twin's strict DisallowUnknownFields capability descriptor (contractVersion: 1).
type WidgetRuntimeManifest struct {
	ContractVersion          int                                  `json:"contractVersion"`
	RuntimeName              string                               `json:"runtimeName,omitempty"`
	RuntimeVersion           string                               `json:"runtimeVersion"`
	SourceCommit             string                               `json:"sourceCommit"`
	RuntimeSha256            string                               `json:"runtimeSha256"`
	SupportedManifestSchemas []int                                `json:"supportedManifestSchemas"`
	Properties               map[string]WidgetRuntimePropertySpec `json:"properties"`
}

// VerifiedRuntimeProperties returns the verified visual properties supported by svg-widget.js,
// aligned accurately with ObjectPropertyCatalog and actual svg-widget.js runtime behaviour.
func VerifiedRuntimeProperties() map[string]WidgetRuntimePropertySpec {
	return map[string]WidgetRuntimePropertySpec{
		"armThickness":    {Types: []string{"number"}, Min: floatPtr(1), Max: floatPtr(20)},
		"bgColor":         {Types: []string{"color"}},
		"bgOpacity":       {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(1)},
		"borderColor":     {Types: []string{"color"}},
		"burstCycles":     {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(100)},
		"clearDuration":   {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(30)},
		"color":           {Types: []string{"color"}},
		"curvature":       {Types: []string{"number"}, Min: floatPtr(-100), Max: floatPtr(100)},
		"dashLength":      {Types: []string{"number"}, Min: floatPtr(2), Max: floatPtr(400)},
		"delay":           {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(60)},
		"direction":       {Types: []string{"enum", "text"}},
		"dotSize":         {Types: []string{"number"}, Min: floatPtr(1), Max: floatPtr(40)},
		"duration":        {Types: []string{"number"}, Min: floatPtr(20), Max: floatPtr(1500)},
		"endDelay":        {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(60)},
		"endMode":         {Types: []string{"enum", "text"}},
		"fill":            {Types: []string{"color"}},
		"fontSize":        {Types: []string{"number"}, Min: floatPtr(8), Max: floatPtr(120)},
		"gapLength":       {Types: []string{"number"}, Min: floatPtr(2), Max: floatPtr(300)},
		"holdDelay":       {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(30)},
		"intensity":       {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(1)},
		"labelText":       {Types: []string{"text", "number"}},
		"letterSpacing":   {Types: []string{"number"}, Min: floatPtr(-2), Max: floatPtr(20)},
		"lineGapRatio":    {Types: []string{"text", "enum"}},
		"lineSpacing":     {Types: []string{"number"}, Min: floatPtr(0.8), Max: floatPtr(3.0)},
		"linesPerSec":     {Types: []string{"number", "speed"}, Min: floatPtr(0.1), Max: floatPtr(20)},
		"maxValue":        {Types: []string{"number"}},
		"minScale":        {Types: []string{"number"}, Min: floatPtr(0.05), Max: floatPtr(2.0)},
		"minValue":        {Types: []string{"number"}},
		"opacity":         {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(1)},
		"operatingState":  {Types: []string{"enum", "text"}},
		"padding":         {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(60)},
		"pauseSeconds":    {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(300)},
		"pauseVisibility": {Types: []string{"enum", "text"}},
		"period":          {Types: []string{"number", "speed"}, Min: floatPtr(0.2), Max: floatPtr(30)},
		"play":            {Types: []string{"boolean"}},
		"playbackMode":    {Types: []string{"enum", "text"}},
		"playbackRate":    {Types: []string{"speed", "number"}, Min: floatPtr(0.1), Max: floatPtr(10)},
		"repeat":          {Types: []string{"boolean"}},
		"repeatInterval":  {Types: []string{"number"}, Min: floatPtr(0.2), Max: floatPtr(60)},
		"rings":           {Types: []string{"number"}, Min: floatPtr(1), Max: floatPtr(6)},
		"samples":         {Types: []string{"text"}},
		"scale":           {Types: []string{"number"}, Min: floatPtr(0.2), Max: floatPtr(3)},
		"scrollSpeed":     {Types: []string{"number", "speed"}, Min: floatPtr(10), Max: floatPtr(600)},
		"segmentStyle":    {Types: []string{"enum", "text"}},
		"segments":        {Types: []string{"number"}, Min: floatPtr(1), Max: floatPtr(32)},
		"showGuide":       {Types: []string{"boolean"}},
		"speed":           {Types: []string{"speed", "number"}, Min: floatPtr(0), Max: floatPtr(30)},
		"src":             {Types: []string{"text"}},
		"startMode":       {Types: []string{"enum", "text"}},
		"startOffset":     {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(100)},
		"state":           {Types: []string{"enum", "text"}},
		"stroke":          {Types: []string{"color"}},
		"strokeWidth":     {Types: []string{"number"}, Min: floatPtr(0), Max: floatPtr(32)},
		"text":            {Types: []string{"text", "number", "speed"}},
		"textAnim":        {Types: []string{"enum", "text"}},
		"textContent":     {Types: []string{"text", "number", "speed"}},
		"trigger":         {Types: []string{"number", "boolean"}, Min: floatPtr(0), Max: floatPtr(1000000)},
		"typeMode":        {Types: []string{"enum", "text"}},
		"typeRepeat":      {Types: []string{"boolean"}},
		"typeSpeed":       {Types: []string{"number", "speed"}, Min: floatPtr(1), Max: floatPtr(120)},
		"unit":            {Types: []string{"text"}},
		"value":           {Types: []string{"number"}},
		"visibility":      {Types: []string{"boolean"}},
	}
}

// BuildWidgetRuntimeManifest constructs the deterministic capability descriptor for a given svg-widget.js payload.
func BuildWidgetRuntimeManifest(svgWidgetJS []byte, runtimeVersion, sourceCommit string) WidgetRuntimeManifest {
	if strings.TrimSpace(runtimeVersion) == "" {
		runtimeVersion = DTBaselineRuntimeVersion
	}
	if strings.TrimSpace(sourceCommit) == "" {
		sourceCommit = "dev"
	}
	sum := sha256.Sum256(svgWidgetJS)
	return WidgetRuntimeManifest{
		ContractVersion:          1,
		RuntimeName:              "svg-widget.js",
		RuntimeVersion:           strings.TrimSpace(runtimeVersion),
		SourceCommit:             strings.TrimSpace(sourceCommit),
		RuntimeSha256:            hex.EncodeToString(sum[:]),
		SupportedManifestSchemas: []int{1},
		Properties:               VerifiedRuntimeProperties(),
	}
}

// DTCompatibilityReport summarizes whether an exported widget package ZIP satisfies Digital Twin's 840ae5d contract.
type DTCompatibilityReport struct {
	Compatible    bool     `json:"compatible"`
	Errors        []string `json:"errors,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	ZipBytes      int      `json:"zipBytes"`
	EntryCount    int      `json:"entryCount"`
	SVGBytes      int      `json:"svgBytes"`
	ParamCount    int      `json:"paramCount"`
	DuplicateIDs  []string `json:"duplicateIds,omitempty"`
	PackageSHA256 string   `json:"packageSha256"`
}

var (
	reDTBlockedTags    = regexp.MustCompile(`(?i)<\s*(foreignObject|iframe|object|embed|canvas|video|audio|form|input|button|set|animateColor|handler|listener)\b`)
	reDTEventAttr      = regexp.MustCompile(`(?i)[\s/]on[a-z]+\s*=`)
	reDTExternalURL    = regexp.MustCompile(`(?i)(?:[a-z0-9_-]+:)?(?:href|src)\s*=\s*["']\s*(?:https?:|javascript:|vbscript:|file:|//|\\\\|data:image/svg\+xml)`)
	reDTScriptTag      = regexp.MustCompile(`(?is)<script\b([^>]*)>([\s\S]*?)</script\s*>`)
	reDTAppJSONType    = regexp.MustCompile(`(?i)(?:^|\s)type\s*=\s*["']application/json["']`)
	reDTManifestID     = regexp.MustCompile(`(?i)(?:^|\s)id\s*=\s*["'](?:[^"']*__)?sva-widget-manifest["']`)
	reDTViewBox        = regexp.MustCompile(`(?i)<svg\b[^>]*\bviewBox\s*=\s*["'][^"']+["']`)
	reDTDeclaredIDAttr = regexp.MustCompile(`[\s]id\s*=\s*["']([^"']+)["']`)
)

// ValidateWidgetPackageDTCompatibility inspects a built widget package ZIP against Digital Twin's 840ae5d contract.
func ValidateWidgetPackageDTCompatibility(zipBytes []byte) DTCompatibilityReport {
	sum := sha256.Sum256(zipBytes)
	rep := DTCompatibilityReport{
		Compatible:    true,
		ZipBytes:      len(zipBytes),
		PackageSHA256: hex.EncodeToString(sum[:]),
	}
	addErr := func(msg string) {
		rep.Compatible = false
		rep.Errors = append(rep.Errors, msg)
	}

	if len(zipBytes) == 0 {
		addErr("ZIP archive is empty")
		return rep
	}
	if len(zipBytes) > DTMaxZipBytes {
		addErr(fmt.Sprintf("ZIP size (%d bytes) exceeds DT 4 MiB limit (%d bytes)", len(zipBytes), DTMaxZipBytes))
		return rep
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		addErr("invalid ZIP archive: " + err.Error())
		return rep
	}

	rep.EntryCount = len(zr.File)
	if len(zr.File) > DTMaxArchiveEntries {
		addErr(fmt.Sprintf("ZIP entry count (%d) exceeds DT limit (%d)", len(zr.File), DTMaxArchiveEntries))
		return rep
	}

	var totalUncomp uint64
	var totalCompressed uint64
	var manifestBytes []byte
	var svgBytes []byte
	manifestCount := 0
	svgCount := 0
	seenNames := make(map[string]bool)

	for _, f := range zr.File {
		if strings.Contains(f.Name, `\`) || strings.Contains(f.Name, ":") || strings.ContainsRune(f.Name, 0) {
			addErr(fmt.Sprintf("unsafe ZIP entry path %q", f.Name))
			continue
		}
		normName := path.Clean(f.Name)
		if seenNames[normName] {
			addErr(fmt.Sprintf("duplicate ZIP entry %q", f.Name))
			continue
		}
		seenNames[normName] = true
		if strings.HasPrefix(f.Name, "/") || strings.HasPrefix(normName, "/") || strings.Contains(normName, "..") {
			addErr(fmt.Sprintf("unsafe ZIP entry path %q", f.Name))
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			addErr(fmt.Sprintf("symlink ZIP entry %q is not allowed", f.Name))
			continue
		}
		if f.UncompressedSize64 > DTMaxEntryUncompressed {
			addErr(fmt.Sprintf("entry %q uncompressed size (%d) exceeds 2 MiB", f.Name, f.UncompressedSize64))
			continue
		}
		if f.CompressedSize64 > uint64(len(zipBytes)) {
			addErr(fmt.Sprintf("entry %q compressed size (%d) exceeds archive size", f.Name, f.CompressedSize64))
			continue
		}
		if f.CompressedSize64 > uint64(len(zipBytes))-totalCompressed {
			addErr(fmt.Sprintf("entry %q overlapping/inflated compressed sizes exceed archive size", f.Name))
			continue
		}
		totalCompressed += f.CompressedSize64
		if f.CompressedSize64 > 0 && float64(f.UncompressedSize64)/float64(f.CompressedSize64) > DTMaxCompressionRatio {
			addErr(fmt.Sprintf("entry %q compression ratio exceeds 50:1", f.Name))
			continue
		}

		rc, err := f.Open()
		if err != nil {
			addErr(fmt.Sprintf("cannot open entry %q: %v", f.Name, err))
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, DTMaxEntryUncompressed+1))
		rc.Close()
		if err != nil {
			addErr(fmt.Sprintf("cannot read entry %q: %v", f.Name, err))
			continue
		}
		actualSize := uint64(len(data))
		if actualSize > DTMaxEntryUncompressed {
			addErr(fmt.Sprintf("entry %q actual uncompressed size exceeds 2 MiB", f.Name))
			continue
		}
		if f.CompressedSize64 > 0 && actualSize > 0 && float64(actualSize)/float64(f.CompressedSize64) > DTMaxCompressionRatio {
			addErr(fmt.Sprintf("entry %q actual compression ratio exceeds 50:1", f.Name))
			continue
		}
		if actualSize > DTMaxTotalUncompressed-totalUncomp {
			totalUncomp = DTMaxTotalUncompressed + 1
			addErr(fmt.Sprintf("total uncompressed size exceeds DT 8 MiB limit"))
			break
		}
		totalUncomp += actualSize

		base := path.Base(normName)
		if base == "widget-manifest.json" {
			manifestCount++
			manifestBytes = data
		} else if strings.HasSuffix(strings.ToLower(base), ".svg") && base != "preview.svg" {
			svgCount++
			if svgCount == 1 {
				svgBytes = data
			}
		}
	}

	if totalUncomp > DTMaxTotalUncompressed {
		addErr(fmt.Sprintf("total uncompressed size (%d) exceeds DT 8 MiB limit", totalUncomp))
	}
	if len(zipBytes) > 0 && totalUncomp > 0 && float64(totalUncomp)/float64(len(zipBytes)) > DTMaxCompressionRatio {
		addErr(fmt.Sprintf("aggregate archive compression ratio (%.1f:1) exceeds DT 50:1 limit", float64(totalUncomp)/float64(len(zipBytes))))
	}
	if manifestCount != 1 {
		addErr(fmt.Sprintf("expected exactly 1 widget-manifest.json, found %d", manifestCount))
	}
	if svgCount > 1 {
		addErr(fmt.Sprintf("expected exactly 1 primary <slug>.svg, found %d", svgCount))
	}
	if len(svgBytes) == 0 {
		addErr("primary <slug>.svg not found in ZIP")
		return rep
	}

	rep.SVGBytes = len(svgBytes)
	if len(svgBytes) > DTMaxSVGBytes {
		addErr(fmt.Sprintf("primary SVG size (%d bytes) exceeds DT 1 MiB limit", len(svgBytes)))
	}

	svgStr := string(svgBytes)
	if !reDTViewBox.MatchString(svgStr) {
		rep.Warnings = append(rep.Warnings, "root <svg> does not declare a viewBox attribute")
	}

	// D-ASSURE-MED-02: Validate the primary widget SVG via strict xml.NewDecoder token inspection
	// (matching t.Name.Local) so self-closing <script href="data:text/javascript,..."/>, namespace-prefixed
	// <svg:script>/<svg:foreignObject>, and non-image data: URIs can never bypass regex checks.
	if bytes.IndexByte(svgBytes, 0) >= 0 || !utf8.Valid(svgBytes) {
		addErr("SVG contains invalid UTF-8 or NUL bytes")
	} else {
		dec := xml.NewDecoder(bytes.NewReader(svgBytes))
		dec.Strict = true
		seenRoot := false
		depth := 0
		jsonManifestScripts := 0
		inManifestScript := false
		var manifestBody strings.Builder
		idCounts := make(map[string]int)
		blockedWidgetTags := map[string]bool{
			"foreignobject": true, "iframe": true, "object": true, "embed": true,
			"applet": true, "audio": true, "video": true, "canvas": true, "form": true,
			"input": true, "button": true, "set": true, "animatecolor": true,
			"handler": true, "listener": true,
		}
		for {
			tok, derr := dec.Token()
			if errors.Is(derr, io.EOF) {
				break
			}
			if derr != nil {
				addErr(fmt.Sprintf("SVG XML parse error: %v", derr))
				break
			}
			switch t := tok.(type) {
			case xml.Directive:
				addErr("XML directives (DOCTYPE/ENTITY) are not permitted in DT widget SVG")
			case xml.ProcInst:
				if depth != 0 || seenRoot || !strings.EqualFold(t.Target, "xml") {
					addErr(fmt.Sprintf("XML processing instruction <?%s?> is not permitted", t.Target))
				}
			case xml.CharData:
				if inManifestScript {
					manifestBody.Write(t)
				}
			case xml.StartElement:
				elemLower := strings.ToLower(strings.TrimSpace(t.Name.Local))
				if depth == 0 {
					if seenRoot || elemLower != "svg" {
						addErr(fmt.Sprintf("root element must be <svg>, got <%s>", t.Name.Local))
					}
					seenRoot = true
				}
				depth++
				if blockedWidgetTags[elemLower] {
					addErr(fmt.Sprintf("SVG contains blocked element <%s>", t.Name.Local))
				}
				var attrType, attrID string
				hasHrefOrSrc := false
				for _, attr := range t.Attr {
					space := strings.ToLower(strings.TrimSpace(attr.Name.Space))
					local := strings.ToLower(strings.TrimSpace(attr.Name.Local))
					val := strings.TrimSpace(attr.Value)
					if space != "xmlns" && (strings.HasPrefix(local, "on") || strings.HasPrefix(space, "on")) {
						addErr(fmt.Sprintf("SVG contains blocked inline event handler %q on <%s>", attr.Name.Local, t.Name.Local))
					}
					if local == "id" && val != "" {
						idCounts[val]++
						attrID = val
					}
					if local == "type" {
						attrType = val
					}
					if local == "href" || local == "src" {
						hasHrefOrSrc = true
						lowerVal := strings.ToLower(strings.ReplaceAll(val, "\\", "/"))
						isSafeRasterData := false
						for _, pfx := range []string{"data:image/png", "data:image/jpeg", "data:image/jpg", "data:image/webp", "data:image/gif"} {
							if strings.HasPrefix(lowerVal, pfx) && len(lowerVal) > len(pfx) && (lowerVal[len(pfx)] == ';' || lowerVal[len(pfx)] == ',') {
								isSafeRasterData = true
								break
							}
						}
						if strings.HasPrefix(lowerVal, "http://") || strings.HasPrefix(lowerVal, "https://") ||
							strings.HasPrefix(lowerVal, "//") || strings.HasPrefix(lowerVal, "javascript:") ||
							strings.HasPrefix(lowerVal, "vbscript:") || strings.HasPrefix(lowerVal, "file:") ||
							(strings.HasPrefix(lowerVal, "data:") && !isSafeRasterData) {
							addErr(fmt.Sprintf("SVG contains blocked external or unsafe URI %q on <%s>", val, t.Name.Local))
						}
					} else if reDTExternalURL.MatchString(val) {
						addErr(fmt.Sprintf("SVG contains blocked external URL reference %q", val))
					}
				}
				if elemLower == "script" {
					if !hasHrefOrSrc && strings.EqualFold(attrType, "application/json") &&
						(attrID == "sva-widget-manifest" || strings.HasSuffix(attrID, "__sva-widget-manifest")) {
						inManifestScript = true
						manifestBody.Reset()
					} else {
						addErr("SVG contains executable or malformed <script> tag blocked by DT safe-SVG validation")
					}
				}
			case xml.EndElement:
				elemLower := strings.ToLower(strings.TrimSpace(t.Name.Local))
				if elemLower == "script" && inManifestScript {
					inManifestScript = false
					var parsedJSON any
					if strings.TrimSpace(manifestBody.String()) == "" || json.Unmarshal([]byte(strings.TrimSpace(manifestBody.String())), &parsedJSON) != nil {
						addErr("SVG contains executable or malformed <script> tag blocked by DT safe-SVG validation")
					} else {
						jsonManifestScripts++
					}
				}
				if depth > 0 {
					depth--
				}
			}
		}
		if jsonManifestScripts > 1 {
			addErr(fmt.Sprintf("SVG contains %d embedded manifest scripts (max 1)", jsonManifestScripts))
		}
		for id, cnt := range idCounts {
			if cnt > 1 {
				rep.DuplicateIDs = append(rep.DuplicateIDs, id)
			}
		}
	}
	sort.Strings(rep.DuplicateIDs)
	if len(rep.DuplicateIDs) > 0 {
		addErr(fmt.Sprintf("SVG contains duplicate element id(s): %s", strings.Join(rep.DuplicateIDs, ", ")))
	}

	// Validate manifest against DT schemaVersion: 1 & runtime capability set
	if len(manifestBytes) > 0 {
		var mf WidgetManifest
		if err := json.Unmarshal(manifestBytes, &mf); err != nil {
			addErr("invalid widget-manifest.json: " + err.Error())
		} else {
			if mf.SchemaVersion != 1 {
				addErr(fmt.Sprintf("unsupported manifest schemaVersion %d (expected 1)", mf.SchemaVersion))
			}
			rep.ParamCount = len(mf.Parameters)
			if len(mf.Parameters) > DTMaxParameters {
				addErr(fmt.Sprintf("parameter count (%d) exceeds DT limit (%d)", len(mf.Parameters), DTMaxParameters))
			}
			runtimeProps := VerifiedRuntimeProperties()
			for _, p := range mf.Parameters {
				if len(p.Targets) > DTMaxTargetsPerParam {
					addErr(fmt.Sprintf("parameter %q targets count (%d) exceeds DT limit (%d)", p.Name, len(p.Targets), DTMaxTargetsPerParam))
				}
				// Always validate top-level parameter property (DT validates both p.Property and every p.Targets[i].Property!)
				if strings.TrimSpace(p.Property) == "" {
					addErr(fmt.Sprintf("parameter %q has empty property", p.Name))
				} else if _, ok := runtimeProps[p.Property]; !ok {
					addErr(fmt.Sprintf("parameter %q property %q is not in baseline widget-runtime-manifest.json", p.Name, p.Property))
				}
				for _, tb := range p.Targets {
					if _, ok := runtimeProps[tb.Property]; !ok {
						addErr(fmt.Sprintf("parameter %q target property %q is not in baseline widget-runtime-manifest.json", p.Name, tb.Property))
					}
				}
			}
		}
	}

	return rep
}

var (
	dtSceneFragmentRefRe = regexp.MustCompile(`^#[A-Za-z_][A-Za-z0-9_.:-]*$`)
	dtSceneDisallowed    = map[string]struct{}{
		"script": {}, "foreignobject": {}, "iframe": {}, "frame": {}, "frameset": {},
		"object": {}, "embed": {}, "applet": {}, "audio": {}, "video": {}, "canvas": {},
		"portal": {}, "base": {}, "meta": {}, "link": {}, "form": {}, "input": {},
		"button": {}, "textarea": {}, "select": {}, "set": {}, "animate": {},
		"animatemotion": {}, "animatetransform": {}, "animatecolor": {}, "handler": {}, "listener": {},
	}
)

// ValidateDTSafeSceneSVG validates raw SVG bytes against Digital Twin 0.5.0-rc1's strict
// dt-presenter/internal/web/svg_validate.go contract (<= 1 MiB, strict XML, zero <script>/SMIL/event attrs,
// zero CSS url(/data:/expression(/import, and unique IDs).
func ValidateDTSafeSceneSVG(raw []byte) error {
	if len(raw) == 0 {
		return errors.New("SVG is empty")
	}
	if len(raw) > DTMaxSVGBytes {
		return fmt.Errorf("SVG size %d exceeds DT 1 MiB limit (%d)", len(raw), DTMaxSVGBytes)
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return errors.New("SVG contains NUL byte")
	}
	if !utf8.Valid(raw) {
		return errors.New("SVG is not valid UTF-8")
	}

	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	seenRoot := false
	depth := 0
	styleDepth := 0
	seenIDs := make(map[string]bool)

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("XML parse error: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errors.New("XML directives (DOCTYPE/ENTITY) are not permitted in DT scene SVG")
		case xml.ProcInst:
			if depth != 0 || seenRoot || !strings.EqualFold(t.Target, "xml") {
				return fmt.Errorf("XML processing instruction <?%s?> is not permitted", t.Target)
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return errors.New("unexpected character data outside <svg> root")
			}
			if styleDepth > 0 {
				if err := validateDTSafeCSS(string(t)); err != nil {
					return err
				}
			}
		case xml.StartElement:
			elemLower := strings.ToLower(strings.TrimSpace(t.Name.Local))
			if depth == 0 {
				if seenRoot {
					return errors.New("multiple root elements are not permitted")
				}
				if elemLower != "svg" {
					return fmt.Errorf("root element must be <svg>, got <%s>", t.Name.Local)
				}
				seenRoot = true
			}
			depth++
			if _, blocked := dtSceneDisallowed[elemLower]; blocked {
				return fmt.Errorf("element <%s> is not permitted in DT scene SVG", t.Name.Local)
			}
			if elemLower == "style" {
				styleDepth++
			}
			for _, attr := range t.Attr {
				space := strings.ToLower(strings.TrimSpace(attr.Name.Space))
				local := strings.ToLower(strings.TrimSpace(attr.Name.Local))
				if space != "xmlns" && (strings.HasPrefix(local, "on") || strings.HasPrefix(space, "on")) {
					return fmt.Errorf("event-handler attribute %q on <%s> is not permitted", attr.Name.Local, t.Name.Local)
				}
				switch local {
				case "href":
					v := strings.TrimSpace(attr.Value)
					safeAssetHref := elemLower == "image" &&
						strings.HasPrefix(v, "assets/") &&
						!strings.Contains(v, "..") &&
						!strings.Contains(v, "\\") &&
						!strings.ContainsAny(v, "\x00\r\n")
					if !dtSceneFragmentRefRe.MatchString(v) && !safeAssetHref {
						return fmt.Errorf("disallowed href %q on <%s> in DT scene SVG", attr.Value, t.Name.Local)
					}
				case "src", "action", "formaction":
					return fmt.Errorf("disallowed attribute %q on <%s>", attr.Name.Local, t.Name.Local)
				case "style":
					if err := validateDTSafeCSS(attr.Value); err != nil {
						return fmt.Errorf("unsafe style on <%s>: %w", t.Name.Local, err)
					}
				case "id":
					if space == "" && strings.TrimSpace(attr.Value) != "" {
						idVal := strings.TrimSpace(attr.Value)
						if seenIDs[idVal] {
							return fmt.Errorf("duplicate SVG id %q", idVal)
						}
						seenIDs[idVal] = true
					}
				}
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "style") && styleDepth > 0 {
				styleDepth--
			}
			depth--
		}
	}
	if !seenRoot || depth != 0 {
		return errors.New("SVG must contain a single balanced <svg>...</svg> root")
	}
	return nil
}

func validateDTSafeCSS(css string) error {
	var b strings.Builder
	for _, r := range css {
		if r > 0x20 && r != 0x7f && r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			b.WriteRune(r)
		}
	}
	norm := strings.ToLower(b.String())
	for _, bad := range []string{"url(", "expression(", "@import", "javascript:", "vbscript:", "data:"} {
		if strings.Contains(norm, bad) {
			return fmt.Errorf("CSS construct %q is not permitted in DT scene SVG", bad)
		}
	}
	return nil
}
