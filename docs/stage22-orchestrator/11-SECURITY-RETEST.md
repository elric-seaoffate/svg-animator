# 11 — Post-Implementation Security Retest Plan & Evidence (WS-7)

## Objective
Verify every Critical and High security mitigation from `02-SECURITY-REVIEW.md` (`SEC-01` through `SEC-08`) against the finished Stage 22 implementation using executable negative tests.

## Required Retest Matrix (Populated with Actual Evidence in WS-7)
| Security ID | Negative Test Vector | Expected Result | Status |
|---|---|---|---|
| **SEC-01** | External HTTP request without Bearer token / invalid token / insufficient scope (`workflow:discover` token calling `/execute`) | HTTP `401` (unauth) and `403` (scope denied) | Pending WS-5 |
| **SEC-02** | Macro invoking `bash.exec` / `powershell` / disallowed `when.field: env.PATH` / expression code injection | Rejected (`FORBIDDEN_SKILL`, `DISALLOWED_CONDITION_FIELD`) | Verified M1 + Retest WS-7 |
| **SEC-03** | Path traversal (`../../etc/passwd`), absolute paths, Windows drive paths, or symlinks in workspace/assets/MCP | Rejected (`UNSAFE_PATH` / symlink refused via `os.Lstat`) | Pending WS-5 |
| **SEC-04** | Malicious SVG asset with `<!DOCTYPE>`, `<script>`, `<foreignObject>`, `onload=`, `javascript:`, CSS `url(` | Rejected by XML sanitizer & `ValidateDTSafeSceneSVG` | Pending WS-4 |
| **SEC-05** | Excessive geometry (`sides: 999`, `d > 16384`, Boolean vertices `> 2048`, `tasks > 500`, `script > 2 MiB`) | Rejected cleanly with zero panic/OOM | Pending WS-2/4 |
| **SEC-06** | Workspace script containing `apiKey` / `secret` / `token`; token store file permissions & log scan | Rejected (`FORBIDDEN_CREDENTIAL`); `0600` SHA-256 hashes only | Pending WS-5 |
| **SEC-07** | External AI / DT calling approval-gated execution without `approved: true` | Blocked (`APPROVAL_REQUIRED`) | Pending WS-5 |
| **SEC-08** | Attempt to overwrite existing `outputs/.../v1/...` file or supersede `Approved: true` task silently | Refused; historical `v1` artifact byte-identical | Verified M1 + Retest WS-7 |

## Boundary Notice
Automated security tests and internal Carbon/Neon reviews provide engineering verification, not independent third-party security certification.
