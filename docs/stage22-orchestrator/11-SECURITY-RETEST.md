# 11 — Stage 22 Post-Implementation Security Retest

**Reviewer:** Carbon (Internal Security Verification)  
**Branch:** `stage22-scriptable-skills`  
**Date:** 2026-12-09  

> **Scope & Qualification Statement:** This document records internal automated and adversarial security verification performed by Carbon/Neon against the Stage 22 threat model (`02-SECURITY-REVIEW.md`). It is **not** an independent third-party penetration test or legal compliance certification.

## Control-by-Control Retest Matrix

| Threat ID | Control Implemented | Verification Test | Actual Result |
|---|---|---|---|
| **SEC-01** | Scoped Bearer token auth (`internal/workflow/auth.go`), SHA-256 digests only, `0600` file permissions, constant-time compare, `401` unauthenticated / `403` insufficient scope | `TestTokenManager_CreateVerifyScopeRevokeAndNoPlaintext`, `TestWorkflowAPI_AuthEnforcementAndEndToEndFlow`, `cmd/stage22-e2e-verify` (`REST-Unauth-401`) | **PASS** — plaintext token never stored on disk; revoked and wrong-scope tokens rejected (`401`/`403`) |
| **SEC-02** | Sandboxed workspace root (`ResolveSandboxedWorkspace`, `ResolveSandboxedSubpath`) + `os.Lstat` symlink guard on every segment | `TestSandboxResolution_RejectsTraversalAndSymlinks`, `TestExecuteWorkspace_RejectsMaliciousSVGAssetAndSymlink`, `TestMCPServer_StdioProtocolAndSandboxedExecution` | **PASS** — `../`, absolute paths, and symlinks rejected across REST, CLI, and MCP |
| **SEC-03** | Zero OS command execution in macro/MCP schemas; strict allowlisted skill IDs & `ConditionSpec` fields (`theme.*`, `params.*`, `capability.*`) | `TestStructuredErrorContractAndSecurityRejection` (`forbidden_OS_command_skill`, `disallowed_condition_namespace`) | **PASS** |
| **SEC-04** | Inline SVG asset sanitization (`SanitizeInlineSVGFragment`) + DT Safe-SVG validator (`ValidateDTSafeSceneSVG`) rejecting `<script>`, SMIL `<animate*>`, `<foreignObject>`, `on*`, CSS `url(`, `data:` | `TestBuildDTPack_RejectsUnsafeSVGAndInvalidInputs`, `TestExecuteWorkspace_RejectsMaliciousSVGAssetAndSymlink`, real `nigel/digital-twin` `dt-presenter` `ValidateAndExtractSVGWithAssets` | **PASS** |
| **SEC-05** | Strict geometry & resource ceilings (`sides: 3..64`, `points <= 512`, `pathD <= 16384`, Boolean vertices `<= 2048`, script `<= 2 MiB`, tasks `<= 500`, SVG `<= 1 MiB`) | `pkg/engine/geometry/primitives_test.go`, `boolean_test.go`, `dtpack_export_test.go` | **PASS** |
| **SEC-06** | Explicit approval gate (`approvalRequired: true` → `428 Precondition Required` / `APPROVAL_REQUIRED`) & pre-flight approved-artifact supersede guard (`DEF-S22-002` fixed) | `TestExecuteWorkspace_FullPipelineAndApprovalGate`, `TestSelectiveRerun_PreserveHistoryCompareAndRestore`, `REST-ApprovalGate-428` | **PASS** |
| **SEC-07** | No credentials inside `.sva` or workflow workspaces (`workspace_credential_leakage` check) | `TestStructuredErrorContractAndSecurityRejection/workspace_credential_leakage` | **PASS** |
| **SEC-08** | Stage 20-M3 dependency consent & licensing boundaries preserved; optional media skills declare `requiredCapabilities: ["ffmpeg", "headless_browser"]` without silent downloads | CLI `-workflow-discover capabilities`, `workflow_handlers_test.go` | **PASS** |
