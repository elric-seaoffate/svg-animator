package scene

import (
	"math"
	"testing"
)

func TestStage19M1_UniversalMixedObjectTransforms(t *testing.T) {
	sc := NewScene()
	sc.SetCanvas(CanvasConfig{Width: 1000, Height: 500})

	n := sc.CreateNode(Node{Shape: "rounded", X: 20, Y: 30, Width: 100, Height: 60, Rotation: 45}, nil, false)
	img, err := sc.CreateImage(Image{Name: "Img1", X: 50, Y: 60, Width: 120, Height: 80, Rotation: -90, Opacity: 1.0})
	if err != nil {
		t.Fatalf("CreateImage: %v", err)
	}
	le := sc.CreateLiteEffect(LiteEffect{Kind: "text-lite", Name: "Label", X: 800, Y: 400, Width: 100, Height: 40})

	items := []SelectionItem{
		{Type: SelectionNode, ID: n.ID},
		{Type: SelectionImage, ID: img.ID},
		{Type: SelectionLite, ID: le.ID},
	}

	// 1. MoveObjects (dx=+5% => +50px, dy=-10% => -50px)
	if err := sc.MoveObjects(items, 5, -10, 1000, 500); err != nil {
		t.Fatalf("MoveObjects: %v", err)
	}

	nAfter := sc.GetNode(n.ID)
	imgAfter, _ := sc.GetImage(img.ID)
	leAfter, _ := sc.GetLiteEffect(le.ID)

	if math.Abs(nAfter.X-25) > 0.01 || math.Abs(nAfter.Y-20) > 0.01 {
		t.Fatalf("node move mismatch: got (%.2f, %.2f)", nAfter.X, nAfter.Y)
	}
	if math.Abs(imgAfter.X-55) > 0.01 || math.Abs(imgAfter.Y-50) > 0.01 {
		t.Fatalf("image move mismatch: got (%.2f, %.2f)", imgAfter.X, imgAfter.Y)
	}
	if math.Abs(leAfter.X-850) > 0.1 || math.Abs(leAfter.Y-350) > 0.1 {
		t.Fatalf("lite move mismatch: got (%.2f, %.2f)", leAfter.X, leAfter.Y)
	}

	// 2. AlignObjects("top") -> all top edges match the topmost item's top edge
	if err := sc.AlignObjects(items, "top", 1000, 500); err != nil {
		t.Fatalf("AlignObjects(top): %v", err)
	}
	nAlign := sc.GetNode(n.ID)
	imgAlign, _ := sc.GetImage(img.ID)
	leAlign, _ := sc.GetLiteEffect(le.ID)

	topNode := (nAlign.Y/100.0)*500.0 - nAlign.Height/2.0
	topImg := (imgAlign.Y/100.0)*500.0 - imgAlign.Height/2.0
	topLite := leAlign.Y - leAlign.Height/2.0

	if math.Abs(topNode-topImg) > 0.5 || math.Abs(topNode-topLite) > 0.5 {
		t.Fatalf("align top mismatch: node=%.2f img=%.2f lite=%.2f", topNode, topImg, topLite)
	}

	// 3. DistributeObjects("horizontal") -> equal pixel gaps between left/middle/right objects
	if err := sc.DistributeObjects(items, "horizontal", 1000, 500); err != nil {
		t.Fatalf("DistributeObjects(horizontal): %v", err)
	}
	nDist := sc.GetNode(n.ID)
	imgDist, _ := sc.GetImage(img.ID)
	leDist, _ := sc.GetLiteEffect(le.ID)

	rightNode := (nDist.X/100.0)*1000.0 + nDist.Width/2.0
	leftImg := (imgDist.X/100.0)*1000.0 - imgDist.Width/2.0
	rightImg := (imgDist.X/100.0)*1000.0 + imgDist.Width/2.0
	leftLite := leDist.X - leDist.Width/2.0

	gap1 := leftImg - rightNode
	gap2 := leftLite - rightImg
	if math.Abs(gap1-gap2) > 1.0 {
		t.Fatalf("distribute horizontal gaps uneven: gap1=%.2f gap2=%.2f", gap1, gap2)
	}

	// 4. ImagePatch Rotation clamping (-360..360)
	overRot := 420.0
	updatedImg, err := sc.UpdateImagePatch(img.ID, ImagePatch{Rotation: &overRot})
	if err != nil {
		t.Fatalf("UpdateImagePatch rotation: %v", err)
	}
	if updatedImg.Rotation != 360.0 {
		t.Fatalf("expected rotation clamped to 360, got %v", updatedImg.Rotation)
	}
}
