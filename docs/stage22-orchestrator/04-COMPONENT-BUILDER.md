# 04 — Four-Level Reusable Component Builder (WS-3)

## Objective
Implement the four-level hierarchy (`Primitive → Assembly → Component Definition → Component Instance`) directly atop existing `Group`, `CompositeDef`, and `component.go` with structural parameter bindings, override preservation across master upgrades, and cycle safety.

## Existing Implementation Reused
- `pkg/engine/scene/group.go`, `composite.go`, `component.go` (`CreateComponentFromSelection`, `InstantiateComponent`, `CheckComponentUpgradeCompatibility`, `ApplyComponentUpdateToInstance`, `DetectComponentCycle`).

## Required Functionality
1. **Assembly (`Group` extensions):** `Slots map[string]GroupMember`, `LayoutAnchors map[string]AssemblyAnchor`, `InstanceOverrides map[string]any`, `VersionPolicy string` (`follow_compatible` | `pinned`).
2. **Component Definition (`CompositeDef` extensions):** `Namespace`, `QualifiedName` (e.g. `network.hex-status-gauge`), `ComponentParameters []ComponentParamDef` with typed defaults/constraints and `Bindings []ComponentSlotBinding` targeting named slots (`sides`, `width`, `height`, `fill`, `stroke`, `color`, `text`, `value`, `speed`, `play`, `visible`, `opacity`).
3. **Operations (`pkg/engine/scene/component_builder.go`):** `CreateAssembly`, `DefineParametricComponent`, `InstantiateParametricComponent`, `ApplyInstanceOverrides`, `UpgradeComponentInstances` (preserving all per-instance overrides when master `v1.0.0 → v1.1.0` adds decorative elements!).

## Interfaces & Data Structures
- WASM commands: `Assembly.Create`, `Component.DefineParametric`, `Component.InstantiateParametric`, `Component.ApplyOverrides`, `Component.UpgradeInstances`.

## Files Likely to Change
`pkg/engine/scene/group.go`, `composite.go`, `component.go`, `component_builder.go`, `deepcopy.go`, `pkg/engine/protocol/commands.go`, `internal/web/static/wasm/engine.wasm`.

## Constraints & Security Considerations
- Zero arbitrary code evaluation in parameter bindings; strict type/min/max/enum validation.
- Existing groups and `.sva` projects remain 100% compatible.

## Tests & Completion Criteria
- `pkg/engine/scene/component_parametric_test.go` covering `network.hex-status-gauge` definition, 20+ independent instances, `v1.0.0 → v1.1.0` decorative upgrade with override preservation, single-instance override isolation, nesting, cycle rejection, undo/redo, and `.sva` round-trip.
- Dependencies: Requires WS-2; prerequisite for WS-4 & WS-5.
