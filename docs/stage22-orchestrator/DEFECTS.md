# Stage 22 Defect Register (DEFECTS.md)

Structured register of defects discovered during Stage 22 implementation, internal reviews, security testing, DT compatibility testing, and endurance runs.

| Defect ID | Severity | Subsystem | Description | Root Cause | Fix Commit | Regression Test | Status |
|---|---|---|---|---|---|---|---|
| `DEF-S22-001` | Medium | `internal/workflow/executor.go` | `project.save_sva` failed SVA round-trip validation when scene contained `asset.place_svg` objects (`asset is missing from archive`). | `sva.BuildProjectFromStudioState` did not automatically embed workspace SVG assets referenced by `Image.AssetRef` into `proj.Assets`. | WS-4 commit | `TestExecuteWorkspace_FullPipelineAndApprovalGate` | **Fixed & Verified** |
| `DEF-S22-002` | High | `internal/workflow/executor.go` | Rejected `ReviseAndRerun` (`SupersedeApproved: false`) wrote orphan `vN` output files to disk before `Store.RecordTaskExecution` enforced the approved-artifact guard, blocking subsequent authorised reruns. | Approved-artifact overwrite check ran after `executeSkill()` wrote versioned outputs instead of pre-flight before execution. | WS-4 commit | `TestSelectiveRerun_PreserveHistoryCompareAndRestore` | **Fixed & Verified** |
