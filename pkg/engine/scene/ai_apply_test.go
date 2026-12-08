package scene

import (
	"testing"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

func TestApplyAIPlanAtomicUndoRedoAndSelectionEditing(t *testing.T) {
	s := NewScene()
	initialNode := s.CreateNode(Node{Shape: "rounded", Text: "Existing", X: 20, Y: 40, Width: 140, Height: 60}, nil, false)
	s.RecordHistory()
	baseRev := s.Revision()

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create Server node, connect flow, update selected node, add pulse & camera zoom",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "rounded", "text": "Server", "x": float64(70), "y": float64(40), "fill": "#0f172a", "stroke": "#22c55e"}},
			{Type: engineai.ActionFlowCreate, Params: map[string]any{"from": string(initialNode.ID), "to": "$ref:0", "color": "#38bdf8", "speed": float64(1.5)}},
			{Type: engineai.ActionNodeUpdate, Target: string(initialNode.ID), Params: map[string]any{"text": "Gateway Updated", "animation": "pulse-border"}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "pulse", "x": float64(70), "y": float64(40), "color": "#22c55e"}},
			{Type: engineai.ActionCameraUpdate, Params: map[string]any{"motion": "ken-burns", "startZoom": float64(1.0), "endZoom": float64(1.25), "camDuration": float64(5.0)}},
		},
	}

	// 1. Unapproved plan must be rejected
	if _, err := s.ApplyAIPlan(plan, baseRev, false); err == nil {
		t.Fatalf("expected unapproved plan to be rejected")
	}

	// 2. Approved plan applies atomically
	res, err := s.ApplyAIPlan(plan, baseRev, true)
	if err != nil {
		t.Fatalf("ApplyAIPlan failed: %v", err)
	}
	if !res.Applied || res.AppliedActions != 5 || res.NewRevision <= baseRev {
		t.Fatalf("unexpected ApplyAIPlan result: %+v", res)
	}
	if len(s.GetAllNodes()) != 2 || len(s.GetAllFlows()) != 1 || len(s.GetLiteEffects()) != 1 {
		t.Fatalf("expected 2 nodes, 1 flow, 1 lite effect; got %d/%d/%d", len(s.GetAllNodes()), len(s.GetAllFlows()), len(s.GetLiteEffects()))
	}
	if s.GetNode(initialNode.ID).Text != "Gateway Updated" {
		t.Fatalf("selection-aware node update did not apply")
	}
	if s.GetCamera().Motion != "ken-burns" {
		t.Fatalf("camera update did not apply")
	}

	// 3. Single Undo restores complete prior state
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory failed: %v", err)
	}
	if len(s.GetAllNodes()) != 1 || len(s.GetAllFlows()) != 0 || len(s.GetLiteEffects()) != 0 {
		t.Fatalf("Undo did not restore prior scene: nodes=%d flows=%d lites=%d", len(s.GetAllNodes()), len(s.GetAllFlows()), len(s.GetLiteEffects()))
	}
	if s.GetNode(initialNode.ID).Text != "Existing" {
		t.Fatalf("Undo did not restore original node text, got %q", s.GetNode(initialNode.ID).Text)
	}

	// 4. Single Redo reapplies exact approved changes
	if _, err := s.RedoHistory(); err != nil {
		t.Fatalf("RedoHistory failed: %v", err)
	}
	if len(s.GetAllNodes()) != 2 || len(s.GetAllFlows()) != 1 || s.GetNode(initialNode.ID).Text != "Gateway Updated" {
		t.Fatalf("Redo did not reapply exact approved changes")
	}
}

func TestApplyAIPlanStaleRevisionAndAtomicRollback(t *testing.T) {
	s := NewScene()
	s.CreateNode(Node{Shape: "rounded", Text: "N1", X: 10, Y: 10}, nil, false)
	staleRev := s.Revision()

	// User makes a newer edit
	s.CreateNode(Node{Shape: "rounded", Text: "UserEdit", X: 30, Y: 30}, nil, false)

	validPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Add N3",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "N3"}},
		},
	}

	// Stale plan must be rejected without touching the scene
	if _, err := s.ApplyAIPlan(validPlan, staleRev, true); err == nil {
		t.Fatalf("expected stale plan to be rejected")
	}
	if len(s.GetAllNodes()) != 2 {
		t.Fatalf("stale plan must not mutate scene")
	}

	// Mid-plan failure must roll back earlier actions atomically
	failingPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create node then delete missing node",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "ShouldRollBack"}},
			{Type: engineai.ActionNodeDelete, Target: "nonexistent-node-999"},
		},
	}
	if _, err := s.ApplyAIPlan(failingPlan, s.Revision(), true); err == nil {
		t.Fatalf("expected failing plan to return error")
	}
	if len(s.GetAllNodes()) != 2 {
		t.Fatalf("atomic rollback failed: expected 2 nodes, got %d", len(s.GetAllNodes()))
	}
}
