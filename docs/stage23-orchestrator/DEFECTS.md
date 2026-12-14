# Stage 23 Defect Register (DEFECTS.md)

| Defect ID | Severity | Subsystem | Description | Root Cause | Fix Commit | Regression Test | Status |
|---|---|---|---|---|---|---|---|
| `DEF-S23-001` | High | `pkg/engine/scene/clipboard.go` | Instantiating a single-member reusable child component (e.g. a 1-primitive badge or icon component) failed with `instantiated group  not found`. | `PastePayload` required `len(remappedMembers) >= 2` even for Component/Composite instance groups (`CompositeID != "" \|\| ComponentID != ""`). | Stage 23 WS-3 commit | `scripts/regression-harness.js` Scenario 114 + `go test ./pkg/engine/scene/...` | **Fixed & Verified** |
