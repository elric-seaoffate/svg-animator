package applets

import (
	"fmt"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

// syncLiveAppletPosition derives the live percentage (x, y) center from the primary
// background card/chassis node of an existing applet group whenever the caller omitted
// explicit "x" or "y" parameters. This preserves manual canvas drag/repositioning across
// partial metric updates (ENG-13).
func syncLiveAppletPosition(sc *scene.Scene, grp scene.Group, primarySlot string, reqParams, merged map[string]any) {
	if sc == nil || merged == nil {
		return
	}
	_, hasX := reqParams["x"]
	_, hasY := reqParams["y"]
	if hasX && hasY {
		return
	}
	slot, ok := grp.Slots[primarySlot]
	if !ok || slot.Type != scene.SelectionNode || slot.ID == "" {
		return
	}
	card := sc.GetNode(slot.ID)
	if card == nil {
		return
	}
	if !hasX {
		merged["x"] = card.X
	}
	if !hasY {
		merged["y"] = card.Y
	}
}

// checkAppletGroupUnlocked verifies neither the applet group nor any of its existing
// members is effectively locked before an in-place applet update mutates or prunes members (ENG-14).
func checkAppletGroupUnlocked(sc *scene.Scene, grp scene.Group) error {
	if grp.IsLocked() {
		return &AppletError{
			Code:    ErrCodeConstraint,
			Field:   "instanceName",
			Message: fmt.Sprintf("target group %q (%s) is locked", grp.Name, grp.ID),
		}
	}
	if sc == nil {
		return nil
	}
	for _, m := range grp.Members {
		if sc.GetEffectiveLocked(m.Type, m.ID) {
			return &AppletError{
				Code:    ErrCodeConstraint,
				Field:   "instanceName",
				Message: fmt.Sprintf("member %s %q in group %q (%s) is locked", m.Type, m.ID, grp.Name, grp.ID),
			}
		}
	}
	return nil
}
