package scene

import (
	"math"
	"testing"
)

func TestStage19M2_PresentationCRUDUndoAndDeterministicEvaluation(t *testing.T) {
	sc := NewScene()
	sc.SetCanvas(CanvasConfig{Width: 1280, Height: 720})
	n1 := sc.CreateNode(Node{Shape: "rounded", X: 25, Y: 30, Width: 160, Height: 80}, nil, false)
	n2 := sc.CreateNode(Node{Shape: "rounded", X: 75, Y: 70, Width: 160, Height: 80}, nil, false)

	// Add 2 slides (overview + target node-2 with visibility override & spotlight)
	sl1, err := sc.AddPresentationSlide(PresentationSlide{
		Title:          "Overview",
		Notes:          "Full system view",
		TransitionType: "cut",
		HoldDuration:   2.0,
		Camera:         PresentationCameraView{Mode: "overview"},
	})
	if err != nil {
		t.Fatalf("AddPresentationSlide 1: %v", err)
	}
	sl2, err := sc.AddPresentationSlide(PresentationSlide{
		Title:           "Detail Node 2",
		Notes:           "Zoom into subsystem",
		TransitionType:  "camera-fly",
		TransitionDur:   1.0,
		HoldDuration:    3.0,
		Camera:          PresentationCameraView{Mode: "target", TargetType: "node", TargetID: string(n2.ID), Zoom: 2.0, Roll: 6.0},
		OpticalPreset:   "spotlight-target",
		SpotlightTarget: "node-" + string(n2.ID),
		HiddenTargets:   []string{"node-" + string(n1.ID)},
	})
	if err != nil {
		t.Fatalf("AddPresentationSlide 2: %v", err)
	}

	// Duplicate slide 2 -> distinct ID, scene objects NOT duplicated
	dup, err := sc.DuplicatePresentationSlide(sl2.ID)
	if err != nil {
		t.Fatalf("DuplicatePresentationSlide: %v", err)
	}
	if dup.ID == sl2.ID || len(sc.GetAllNodes()) != 2 {
		t.Fatalf("duplicate slide failed: dupID=%s nodeCount=%d", dup.ID, len(sc.GetAllNodes()))
	}

	// Reorder slides
	reordered, err := sc.ReorderPresentationSlides([]string{sl2.ID, sl1.ID, dup.ID})
	if err != nil || len(reordered) != 3 || reordered[0].ID != sl2.ID {
		t.Fatalf("ReorderPresentationSlides failed: %+v err=%v", reordered, err)
	}

	// Delete duplicated slide -> shared scene objects preserved
	if err := sc.DeletePresentationSlide(dup.ID); err != nil {
		t.Fatalf("DeletePresentationSlide: %v", err)
	}
	if len(sc.GetAllNodes()) != 2 {
		t.Fatalf("deleting slide must not delete shared scene nodes")
	}

	// Restore [sl1, sl2] order for deterministic timeline checks
	_, _ = sc.ReorderPresentationSlides([]string{sl1.ID, sl2.ID})

	// Schedule check: Slide 1 = [0..2.0s] (hold 2.0), Slide 2 = trans [2.0..3.0s], hold [3.0..6.0s] => total 6.0s (no double counting)
	evStart := sc.EvaluatePresentationAtTime(0.5, 1280, 720)
	if evStart.ActiveSlideIndex != 0 || evStart.InTransition || math.Abs(evStart.TotalDuration-6.0) > 0.01 {
		t.Fatalf("t=0.5s eval mismatch: %+v", evStart)
	}

	evMidTrans := sc.EvaluatePresentationAtTime(2.5, 1280, 720)
	if evMidTrans.ActiveSlideIndex != 1 || !evMidTrans.InTransition || math.Abs(evMidTrans.TransitionProgress-0.5) > 0.01 {
		t.Fatalf("t=2.5s mid-transition eval mismatch: %+v", evMidTrans)
	}
	if evMidTrans.CamZoom <= 1.1 || evMidTrans.CamZoom >= 1.9 {
		t.Fatalf("expected interpolated zoom between 1.0 and 2.0, got %v", evMidTrans.CamZoom)
	}

	evSlide2 := sc.EvaluatePresentationAtTime(4.0, 1280, 720)
	if evSlide2.ActiveSlideIndex != 1 || evSlide2.InTransition || math.Abs(evSlide2.CamX-75) > 0.1 || math.Abs(evSlide2.CamY-70) > 0.1 || !evSlide2.HasSpotlightCoords {
		t.Fatalf("t=4.0s slide 2 eval mismatch: %+v", evSlide2)
	}

	// Missing target fallback: delete n2, evaluate Slide 2 -> must NOT crash, must report missing target and retain last valid cam
	sc.RemoveNode(n2.ID)
	evMissing := sc.EvaluatePresentationAtTime(4.0, 1280, 720)
	if len(evMissing.MissingTargets) == 0 || math.Abs(evMissing.CamX-50) > 0.1 {
		t.Fatalf("expected missing target warning & fallback to previous slide cam (50,50), got %+v", evMissing)
	}

	// Sync to Camera Journey & Generate From Camera Stops
	cam, err := sc.SyncPresentationToCameraJourney()
	if err != nil || cam.Motion != "multi-stop" || len(cam.Stops) != 2 {
		t.Fatalf("SyncPresentationToCameraJourney failed: %+v err=%v", cam, err)
	}
	gen, err := sc.GeneratePresentationFromCameraStops()
	if err != nil || len(gen.Slides) != 2 {
		t.Fatalf("GeneratePresentationFromCameraStops failed: %+v err=%v", gen, err)
	}
}
