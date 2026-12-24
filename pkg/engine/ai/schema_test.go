package ai

import (
	"strings"
	"testing"
)

func TestParseAndValidateValidProposalPlan(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Create a 2-node network diagram with animated flow",
		"actions": [
			{
				"type": "node.create",
				"description": "Add Gateway node",
				"params": {"shape": "rounded", "text": "Gateway", "x": 120, "y": 200}
			},
			{
				"type": "flow.create",
				"description": "Connect Gateway to Server",
				"params": {"from": "node-1", "to": "node-2", "color": "#38bdf8"}
			},
			{
				"type": "canvas.update",
				"params": {"width": 1280, "height": 720}
			}
		]
	}`)

	plan, res, err := ParseAndValidatePlan(raw)
	if err != nil || !res.Valid {
		t.Fatalf("expected valid plan, got err=%v errors=%+v", err, res.Errors)
	}
	if plan.Mode != ModeProposal || len(res.DiffPreview) != 3 {
		t.Fatalf("unexpected plan/diffPreview: mode=%q diffLen=%d", plan.Mode, len(res.DiffPreview))
	}
	if res.DiffPreview[0].Destructive {
		t.Fatalf("node.create must not be flagged destructive")
	}
}

func TestRejectUnknownActionAndOSCommandAttempts(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Attempt disallowed shell command",
		"actions": [
			{
				"type": "system.exec",
				"params": {"command": "rm -rf /"}
			}
		]
	}`)

	_, res, err := ParseAndValidatePlan(raw)
	if err == nil || res.Valid {
		t.Fatalf("expected unknown action type to be rejected")
	}
}

func TestRejectScriptAndEventHandlerInjection(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Inject script into node text",
		"actions": [
			{
				"type": "node.create",
				"params": {"text": "<script>alert(1)</script>", "onclick": "evil()"}
			}
		]
	}`)

	_, res, err := ParseAndValidatePlan(raw)
	if err == nil || res.Valid {
		t.Fatalf("expected script/onclick injection to be rejected")
	}
	if len(res.Errors) < 2 {
		t.Fatalf("expected both script and onclick errors, got %+v", res.Errors)
	}
}

func TestRejectGuidanceModeWithActions(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "guidance",
		"summary": "Read-only guidance should not include mutations",
		"guidance": "Use the Camera Rig panel to add zoom keyframes.",
		"actions": [
			{"type": "node.delete", "target": "node-1"}
		]
	}`)

	_, res, err := ParseAndValidatePlan(raw)
	if err == nil || res.Valid {
		t.Fatalf("expected guidance mode with actions to fail validation")
	}
}

func TestRejectOversizedAndPathTraversalTargets(t *testing.T) {
	p := &Plan{
		SchemaVersion: SchemaVersion,
		Mode:          ModeProposal,
		Summary:       "Bad target & canvas bounds",
		Actions: []Action{
			{Type: ActionNodeDelete, Target: "../../etc/passwd"},
			{Type: ActionCanvasUpdate, Params: map[string]any{"width": float64(10), "height": float64(9999)}},
		},
	}
	res := ValidatePlan(p)
	if res.Valid {
		t.Fatalf("expected path traversal target and out-of-bounds canvas to fail")
	}
	foundTraversal := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "filesystem path") {
			foundTraversal = true
		}
	}
	if !foundTraversal {
		t.Fatalf("expected filesystem path rejection error, got %+v", res.Errors)
	}
}

func TestRejectUnknownJSONFields(t *testing.T) {
	raw := []byte(`{"schemaVersion":"1.0.0","mode":"guidance","summary":"ok","sneakyField":123}`)
	_, res, err := ParseAndValidatePlan(raw)
	if err == nil || res.Valid {
		t.Fatalf("expected unknown JSON fields to be rejected")
	}
}

func TestValidatePresentationSlideLimitsAndTransitions(t *testing.T) {
	bad := &Plan{
		SchemaVersion: SchemaVersion,
		Mode:          ModeProposal,
		Summary:       "Invalid slide transition & duration",
		Actions: []Action{
			{Type: ActionPresentationSlideAdd, Params: map[string]any{
				"title":          "Slide 1",
				"transitionType": "explode-3d",
				"transitionDur":  float64(99.0),
				"opticalPreset":  "invalid-optic",
				"camera":         map[string]any{"zoom": float64(50.0)},
			}},
		},
	}
	res := ValidatePlan(bad)
	if res.Valid || len(res.Errors) < 4 {
		t.Fatalf("expected >=4 validation errors for invalid slide parameters, got %+v", res.Errors)
	}
}

func TestStage31D_LiteCreateCategoryAndKindValidation(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Create gauge and update it",
		"actions": [
			{"type": "lite.create", "description": "Create CPU gauge", "params": {"kind": "gauge-lite", "value": 74}},
			{"type": "lite.update", "target": "$ref:0", "description": "Update gauge", "params": {"value": 80}},
			{"type": "glow.create", "description": "Add glow", "params": {"color": "#fbbf24"}},
			{"type": "ripple.create", "description": "Add ripple", "params": {"color": "#38bdf8"}}
		]
	}`)
	_, res, err := ParseAndValidatePlan(raw)
	if err != nil || !res.Valid {
		t.Fatalf("expected valid plan, got err=%v errors=%+v", err, res.Errors)
	}
	if res.DiffPreview[0].Category != "create" {
		t.Fatalf("expected lite.create category 'create', got %q", res.DiffPreview[0].Category)
	}
	if res.DiffPreview[1].Category != "animation" {
		t.Fatalf("expected lite.update category 'animation', got %q", res.DiffPreview[1].Category)
	}
	if res.DiffPreview[2].Category != "create" || res.DiffPreview[3].Category != "create" {
		t.Fatalf("expected glow.create/ripple.create category 'create', got %q/%q", res.DiffPreview[2].Category, res.DiffPreview[3].Category)
	}

	badRaw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Unsupported lite kind",
		"actions": [
			{"type": "lite.create", "description": "Bad lite kind", "params": {"kind": "3d-hologram"}}
		]
	}`)
	_, badRes, badErr := ParseAndValidatePlan(badRaw)
	if badErr == nil || badRes.Valid {
		t.Fatalf("expected unsupported lite.create kind to fail validation")
	}
}

func TestStage34_AppletInvokeAISchemaValidation(t *testing.T) {
	goodRaw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Create CPU status applet",
		"actions": [
			{"type": "applet.invoke", "description": "Add CPU applet", "params": {
				"appletId": "cpu-server-status",
				"mode": "upsert",
				"instanceName": "ai-cpu-01",
				"params": {"cpuPercent": 62, "serverName": "AI-NODE"}
			}}
		]
	}`)
	_, res, err := ParseAndValidatePlan(goodRaw)
	if err != nil || !res.Valid {
		t.Fatalf("expected valid applet.invoke plan, got err=%v errors=%+v", err, res.Errors)
	}

	badRaw := []byte(`{
		"schemaVersion": "1.0.0",
		"mode": "proposal",
		"summary": "Invalid applet id traversal",
		"actions": [
			{"type": "applet.invoke", "params": {"appletId": "../evil", "mode": "exec"}}
		]
	}`)
	_, badRes, badErr := ParseAndValidatePlan(badRaw)
	if badErr == nil || badRes.Valid || len(badRes.Errors) < 2 {
		t.Fatalf("expected invalid applet.invoke plan to fail with >=2 errors, got err=%v errors=%+v", badErr, badRes.Errors)
	}
}
