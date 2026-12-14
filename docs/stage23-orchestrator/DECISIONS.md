# Stage 23 Architecture Decision Records (DECISIONS.md)

## ADR-S23-01 — Editable Cubic/Smooth Bézier Anchors Inside `geometry.PrimitiveSpec`
- **Date:** 2026-12-14
- **Decision:** Add optional `Anchors []BezierAnchor` (`X, Y, InX, InY, OutX, OutY, Smooth`) to `geometry.PrimitiveSpec` alongside `Segments []BezierSegment` and `PathD`, plus `BooleanSource *BooleanSourceSpec` for non-destructive Boolean re-composition.
- **Rationale:** Preserves 100% `.sva` v1.2.0 backward compatibility while giving GUI, WASM, REST, and Macro callers a structured, editable anchor model with Go-enforced safety ceilings (`MaxPrimitivePoints = 512`).

## ADR-S23-02 — First-Class `<mask>` Compilation Alongside `<clipPath>`
- **Date:** 2026-12-14
- **Decision:** Compile `Node.MaskTargetID` into deterministic `<mask id="mask-...">` `<defs>` entries with `MaskMode` (`"luminance"`, `"alpha"`, `"invert"`), preserving DT Safe-SVG compliance (zero `<script>`, zero `foreignObject`, zero event handlers).
- **Rationale:** Completes the clip/mask geometry pair already modeled on `scene.Node` without breaking existing renders.

## ADR-S23-03 — Active Layout Constraint Solver & True Nested Component Composition
- **Date:** 2026-12-14
- **Decision:** Extend `AssemblyAnchor` with explicit edge-pinning/margin/preserve-size flags (`PinLeft`, `PinRight`, `PinTop`, `PinBottom`, `CenterX`, `CenterY`, `PreserveSize`, `PreserveAspect`, `MarginLeft/Right/Top/Bottom`) evaluated authoritatively in Go during instantiation, resizing (`ResizeComponentInstance`), and master upgrades. Extend `CompositeDef` with `ChildComponents []NestedComponentSlot` (DAG cycle check + `MaxComponentNestingDepth = 6`) so parent instances materialize concrete child component groups (`ParentGroupID = parentGroup.ID`) with cascading child & parent master upgrades that preserve both parent and child overrides.
- **Rationale:** Prevents aspect-ratio distortion of sci-fi HUD panels/icons and unlocks true multi-level component reuse while keeping existing flat groups/components 100% compatible.

## ADR-S23-04 — Authoritative `Scene.Theme` Token Registry & Component-Local Animation States
- **Date:** 2026-12-14
- **Decision:** Store `Theme *ThemeConfig` directly in `Scene` & `Snapshot` (omitted when nil for `.sva` backward compatibility), add `TokenBindings map[string]string` to `Node` and `LiteEffect`, and add `AnimationPresets []ComponentAnimationPreset` + `ActiveAnimationState string` to `CompositeDef`/`Group`.
- **Rationale:** Enables single-click interactive theme updates and declarative component-local animation state switches (`nominal` / `warning` / `critical` / `idle`) identically across Studio GUI, WASM, Macro scripts, and standalone SVG/DT exports.
