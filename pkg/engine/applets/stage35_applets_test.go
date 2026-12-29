package applets

import (
	"errors"
	"strings"
	"testing"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

type failingPartialApplet struct{}

func (f *failingPartialApplet) Manifest() AppletManifest {
	return AppletManifest{
		SchemaVersion: "1.0.0",
		ID:            "test-partial-fail",
		Name:          "Partial Fail Test Applet",
		Version:       "1.0.0",
		Parameters: []ParameterSpec{
			{Name: "panicMidway", Label: "Panic Midway", Type: ParamBoolean, Default: false},
		},
	}
}

func (f *failingPartialApplet) ValidateParams(raw map[string]any) (map[string]any, error) {
	return NormalizeParams(f.Manifest().Parameters, raw)
}

func (f *failingPartialApplet) Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error) {
	// Mutate scene before failing/panicking to verify Registry.Invoke atomic rollback (ENG-11).
	sc.CreateNode(scene.Node{Name: "leaked-node", Shape: "rect", X: 50, Y: 50, Width: 80, Height: 40}, nil, false)
	if pm, _ := req.Params["panicMidway"].(bool); pm {
		panic("boom after partial mutation")
	}
	return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: "failed after partial node creation"}
}

func TestStage35_RegistryInvokeRollsBackPartialMutationsOnErrorAndPanic(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(&failingPartialApplet{}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	sc := scene.NewScene()
	sc.CreateNode(scene.Node{Name: "keep-me", Shape: "rounded", X: 25, Y: 25, Width: 100, Height: 50}, nil, false)

	// 1. Direct error rollback
	if _, err := reg.Invoke(sc, InvokeRequest{AppletID: "test-partial-fail", Params: map[string]any{"panicMidway": false}}); err == nil {
		t.Fatalf("expected error")
	}
	if got := len(sc.GetAllNodes()); got != 1 {
		t.Fatalf("expected Registry.Invoke error rollback to preserve 1 node, got %d", got)
	}

	// 2. Panic rollback AND safe nesting inside sc.RunAtomic without aiApplyMu deadlock
	err := sc.RunAtomic(func() error {
		_, ierr := reg.Invoke(sc, InvokeRequest{AppletID: "test-partial-fail", Params: map[string]any{"panicMidway": true}})
		return ierr
	})
	if err == nil || !strings.Contains(err.Error(), "panic recovered") {
		t.Fatalf("expected recovered panic error inside RunAtomic, got %v", err)
	}
	if got := len(sc.GetAllNodes()); got != 1 {
		t.Fatalf("expected 1 node after nested RunAtomic + Registry.Invoke panic rollback, got %d", got)
	}
}

func TestStage35_AppletPositionSyncPreviewLockingClipboardAndSlotRecovery(t *testing.T) {
	reg := DefaultRegistry()
	sc := scene.NewScene()

	res, err := reg.Invoke(sc, InvokeRequest{
		AppletID: "network-link-status",
		Mode:     ModeCreate,
		Params: map[string]any{
			"linkName":           "UPLINK-WEST",
			"utilizationPercent": 42.0,
			"x":                  30.0,
			"y":                  40.0,
		},
	})
	if err != nil {
		t.Fatalf("Invoke create: %v", err)
	}

	// Move group on canvas by (+20%, +15%) -> live position becomes (50%, 55%).
	if err := sc.MoveGroup(res.GroupID, 20.0, 15.0); err != nil {
		t.Fatalf("MoveGroup: %v", err)
	}

	// ENG-12: Preview in upsert mode WITH empty InstanceName (resolved from linkName) must preserve moved position & params.
	prev, err := reg.Preview(sc, InvokeRequest{
		AppletID: "network-link-status",
		Mode:     ModeUpsert,
		Params: map[string]any{
			"linkName":           "UPLINK-WEST",
			"utilizationPercent": 84.0,
		},
	})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if !strings.Contains(prev.SVG, "TRAFFIC: 84%") || prev.Result == nil || prev.Result.Outputs["statusLevel"] != "warning" {
		t.Fatalf("unexpected preview output: res=%+v svg=\n%s", prev.Result, prev.SVG)
	}

	// ENG-13: Partial metric update without x/y must preserve the moved live position (50%, 55%).
	if _, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "network-link-status",
		Mode:         ModeUpdate,
		InstanceName: res.InstanceName,
		Params:       map[string]any{"utilizationPercent": 84.0},
	}); err != nil {
		t.Fatalf("Invoke partial update: %v", err)
	}
	grp, _ := sc.GetGroup(res.GroupID)
	card := sc.GetNode(grp.Slots["card"].ID)
	if card == nil || card.X != 50.0 || card.Y != 55.0 {
		t.Fatalf("partial update snapped moved applet back! got card=(%+v)", card)
	}

	// ENG-14 (part 1): Delete a slot LiteEffect ("statusBadge") and verify update recreates it cleanly.
	sc.DeleteLiteEffect(grp.Slots["statusBadge"].ID)
	updRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "network-link-status",
		Mode:         ModeUpdate,
		InstanceName: res.InstanceName,
		CompileSVG:   true,
		DTSafe:       true,
		Params:       map[string]any{"utilizationPercent": 93.0},
	})
	if err != nil {
		t.Fatalf("update after missing slot failed: %v", err)
	}
	if !strings.Contains(updRes.SVG, "CRITICAL") {
		t.Fatalf("recreated statusBadge missing CRITICAL in compiled SVG")
	}

	// ENG-14 (part 2): Locking an individual member must block applet update without partial mutation.
	grp, _ = sc.GetGroup(res.GroupID)
	if err := sc.SetObjectLocked(scene.SelectionNode, grp.Slots["card"].ID, true); err != nil {
		t.Fatalf("SetObjectLocked: %v", err)
	}
	_, lockErr := reg.Invoke(sc, InvokeRequest{
		AppletID:     "network-link-status",
		Mode:         ModeUpdate,
		InstanceName: res.InstanceName,
		Params:       map[string]any{"utilizationPercent": 12.0},
	})
	var ae *AppletError
	if !errors.As(lockErr, &ae) || ae.Code != ErrCodeConstraint {
		t.Fatalf("expected CONSTRAINT_VIOLATION when member is locked, got %v", lockErr)
	}
	_ = sc.SetObjectLocked(scene.SelectionNode, grp.Slots["card"].ID, false)

	// ENG-03: Copy/paste of an applet group preserves Slots and assigns a distinct appletInstance slug.
	clip, err := sc.CopySelection(nil, res.GroupID)
	if err != nil {
		t.Fatalf("CopySelection: %v", err)
	}
	_, pastedGID, err := sc.PastePayload(clip, 5, 5)
	if err != nil {
		t.Fatalf("PastePayload: %v", err)
	}
	pastedGrp, ok := sc.GetGroup(pastedGID)
	if !ok || len(pastedGrp.Slots) != len(grp.Slots) {
		t.Fatalf("pasted applet group lost Slots: got %+v", pastedGrp.Slots)
	}
	if pastedGrp.Metadata["appletInstance"] == grp.Metadata["appletInstance"] {
		t.Fatalf("pasted applet group collided on appletInstance %v", pastedGrp.Metadata["appletInstance"])
	}

	// ENG-15: AI plan validation accepts "applet" alias and rejects unknown applet or invalid applet params.
	validPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Invoke CPU applet via applet alias",
		Actions: []engineai.Action{
			{
				Type:   engineai.ActionAppletInvoke,
				Params: map[string]any{"applet": "cpu-server-status", "params": map[string]any{"serverName": "AI-NODE", "cpuPercent": 61.0}},
			},
		},
	}
	if vr := engineai.ValidatePlan(validPlan); !vr.Valid {
		t.Fatalf("expected valid AI plan with applet alias, got %+v", vr.Errors)
	}
	badPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Bad applet params",
		Actions: []engineai.Action{
			{
				Type:   engineai.ActionAppletInvoke,
				Params: map[string]any{"appletId": "cpu-server-status", "params": map[string]any{"cpuPercent": 999.0}},
			},
		},
	}
	if vr := engineai.ValidatePlan(badPlan); vr.Valid {
		t.Fatalf("expected out-of-range cpuPercent=999 in AI plan to be rejected at validation time")
	}

	// RA-02: Sample AI plans constructed from documented proposalSystemPrompt enum values for all 3 built-in applets must pass ValidatePlan
	promptContractPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Invoke all 3 applets with documented prompt enums",
		Actions: []engineai.Action{
			{
				Type: engineai.ActionAppletInvoke,
				Params: map[string]any{
					"appletId": "cpu-server-status",
					"mode":     "upsert",
					"params":   map[string]any{"cpuPercent": 72.0, "serverName": "SRV-01", "gaugeStyle": "hbar", "theme": "dark-blue-gold", "animated": true},
				},
			},
			{
				Type: engineai.ActionAppletInvoke,
				Params: map[string]any{
					"appletId": "network-link-status",
					"mode":     "create",
					"params":   map[string]any{"linkName": "WAN-01", "linkState": "degraded", "utilizationPercent": 64.0, "bandwidthLabel": "10 Gbps", "theme": "slate-cyan", "animated": true},
				},
			},
			{
				Type: engineai.ActionAppletInvoke,
				Params: map[string]any{
					"appletId": "server-rack-status",
					"mode":     "create",
					"params":   map[string]any{"rackId": "RACK-01", "slotCount": 4, "slotStates": "ok,warn,crit,offline", "overallLoadPercent": 58.0, "theme": "emerald-ops", "animated": true},
				},
			},
		},
	}
	if vr := engineai.ValidatePlan(promptContractPlan); !vr.Valid {
		t.Fatalf("RA-02: documented AI applet enum plan failed ValidatePlan: %+v", vr.Errors)
	}
}
