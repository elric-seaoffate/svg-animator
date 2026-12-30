package workflow

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

// IsProtectedWorkflowDBPath returns true if relPath targets the internal workspace
// SQLite database (workflow.db, workflow.db-wal, workflow.db-shm, or workflow.db.*).
// Normalizes backslashes to forward slashes BEFORE cleaning so Windows-style paths
// such as ".\workflow.db" cannot bypass the check on Linux (C-SEC-01).
func IsProtectedWorkflowDBPath(relPath string) bool {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	cleaned := strings.ToLower(path.Clean(norm))
	if cleaned == "" || cleaned == "." {
		return false
	}
	for _, seg := range strings.Split(cleaned, "/") {
		trimmedSeg := strings.TrimRight(seg, ". ")
		if trimmedSeg == "workflow.db" || strings.HasPrefix(trimmedSeg, "workflow.db-") || strings.HasPrefix(trimmedSeg, "workflow.db.") {
			return true
		}
	}
	return false
}

const (
	MaxComponentDefBytes      = 2 * 1024 * 1024 // 2 MB serialized JSON ceiling
	MaxComponentPayloadObjs   = 200             // max nodes+flows+glows+ripples+lites+images
	MaxComponentParameters    = 64
	MaxComponentNestedChilds  = 32
	MaxComponentAnimPresets   = 32
	MaxComponentPathLength    = 65536
)

var reDangerousComponentPayload = regexp.MustCompile(`(?i)(<\s*(?:[a-z0-9_-]+:)?(?:script|iframe|object|embed|foreignobject|handler|listener)\b|</\s*(?:[a-z0-9_-]+:)?script\b|javascript\s*:|vbscript\s*:|data\s*:\s*text/html|\bon[a-z]{2,}\s*=)`)

// ValidateUntrustedComponentDef performs defense-in-depth validation on any component definition
// before publishing to or importing from a shared library (Stage 25 security hardening).
func ValidateUntrustedComponentDef(def scene.CompositeDef) error {
	qName := strings.TrimSpace(def.QualifiedName)
	if qName == "" {
		qName = strings.TrimSpace(def.Name)
	}
	if qName == "" || len(qName) > 128 || strings.Contains(qName, "..") || strings.ContainsAny(qName, `/\:`+"\x00") {
		return fmt.Errorf("UNTRUSTED_COMPONENT: invalid component identifier %q", qName)
	}
	if len(def.ComponentParameters) > MaxComponentParameters || len(def.Parameters) > MaxComponentParameters {
		return fmt.Errorf("UNTRUSTED_COMPONENT: parameter count exceeds ceiling (%d)", MaxComponentParameters)
	}
	if len(def.ChildComponents) > MaxComponentNestedChilds {
		return fmt.Errorf("UNTRUSTED_COMPONENT: nested child count %d exceeds ceiling (%d)", len(def.ChildComponents), MaxComponentNestedChilds)
	}
	if len(def.AnimationPresets) > MaxComponentAnimPresets {
		return fmt.Errorf("UNTRUSTED_COMPONENT: animation preset count %d exceeds ceiling (%d)", len(def.AnimationPresets), MaxComponentAnimPresets)
	}

	totalObjs := len(def.Payload.Nodes) + len(def.Payload.Flows) + len(def.Payload.Glows) +
		len(def.Payload.Ripples) + len(def.Payload.LiteEffects) + len(def.Payload.Images)
	if totalObjs > MaxComponentPayloadObjs {
		return fmt.Errorf("UNTRUSTED_COMPONENT: payload object count %d exceeds ceiling (%d)", totalObjs, MaxComponentPayloadObjs)
	}

	// Inspect string fields and path lengths for XSS / script injection / exhaustion
	checkStr := func(field, val string) error {
		if strings.ContainsRune(val, '\x00') {
			return fmt.Errorf("UNTRUSTED_COMPONENT: NUL byte rejected in %s", field)
		}
		if reDangerousComponentPayload.MatchString(val) {
			return fmt.Errorf("UNTRUSTED_COMPONENT: dangerous active markup/script pattern rejected in %s", field)
		}
		return nil
	}

	if err := checkStr("qualifiedName", qName); err != nil {
		return err
	}
	if err := checkStr("description", def.Description); err != nil {
		return err
	}
	for i, n := range def.Payload.Nodes {
		if err := checkStr(fmt.Sprintf("nodes[%d].name", i), n.Name); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("nodes[%d].text", i), n.Text); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("nodes[%d].label", i), n.Label); err != nil {
			return err
		}
		if n.Primitive != nil {
			if len(n.Primitive.PathD) > MaxComponentPathLength {
				return fmt.Errorf("UNTRUSTED_COMPONENT: nodes[%d] pathD exceeds %d byte ceiling", i, MaxComponentPathLength)
			}
			if err := checkStr(fmt.Sprintf("nodes[%d].primitive.pathD", i), n.Primitive.PathD); err != nil {
				return err
			}
		}
	}
	for i, le := range def.Payload.LiteEffects {
		if len(le.PathD) > MaxComponentPathLength {
			return fmt.Errorf("UNTRUSTED_COMPONENT: liteEffects[%d] pathD exceeds %d byte ceiling", i, MaxComponentPathLength)
		}
		if err := checkStr(fmt.Sprintf("liteEffects[%d].name", i), le.Name); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("liteEffects[%d].labelText", i), le.LabelText); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("liteEffects[%d].pathD", i), le.PathD); err != nil {
			return err
		}
	}
	for i, fl := range def.Payload.Flows {
		if err := checkStr(fmt.Sprintf("flows[%d].name", i), fl.Name); err != nil {
			return err
		}
	}
	for i, gl := range def.Payload.Glows {
		if err := checkStr(fmt.Sprintf("glows[%d].name", i), gl.Name); err != nil {
			return err
		}
	}
	for i, rp := range def.Payload.Ripples {
		if err := checkStr(fmt.Sprintf("ripples[%d].name", i), rp.Name); err != nil {
			return err
		}
	}
	for i, im := range def.Payload.Images {
		if err := checkStr(fmt.Sprintf("images[%d].src", i), im.Src); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("images[%d].data", i), im.Data); err != nil {
			return err
		}
	}
	for i, wp := range def.Parameters {
		if err := checkStr(fmt.Sprintf("parameters[%d].name", i), wp.Name); err != nil {
			return err
		}
		if err := checkStr(fmt.Sprintf("parameters[%d].label", i), wp.Label); err != nil {
			return err
		}
		if s, ok := wp.Default.(string); ok {
			if err := checkStr(fmt.Sprintf("parameters[%d].default", i), s); err != nil {
				return err
			}
		}
	}
	for i, cp := range def.ComponentParameters {
		if err := checkStr(fmt.Sprintf("componentParameters[%d].name", i), cp.Name); err != nil {
			return err
		}
		if s, ok := cp.Default.(string); ok {
			if err := checkStr(fmt.Sprintf("componentParameters[%d].default", i), s); err != nil {
				return err
			}
		}
	}

	raw, err := json.Marshal(def)
	if err != nil {
		return fmt.Errorf("UNTRUSTED_COMPONENT: marshal failed: %w", err)
	}
	if len(raw) > MaxComponentDefBytes {
		return fmt.Errorf("UNTRUSTED_COMPONENT: serialized size %d exceeds %d byte ceiling", len(raw), MaxComponentDefBytes)
	}
	if reDangerousComponentPayload.Match(raw) {
		return fmt.Errorf("UNTRUSTED_COMPONENT: dangerous active markup/script pattern rejected in component payload")
	}
	return nil
}
