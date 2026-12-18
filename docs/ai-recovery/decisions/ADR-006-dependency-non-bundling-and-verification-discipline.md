# ADR-006: Optional Media Dependency Non-Bundling & Physical Runtime Verification

- **Status:** Accepted (Permanent)
- **Context:** Distributing FFmpeg or Chromium binaries inside installers introduces large binaries, security maintenance burdens, and GPL/LGPL compliance obligations. Meanwhile, cross-compilation and unit tests alone missed real Windows FFmpeg 8.x flag removals and CSS transform visual defects.
- **Decision:**
  1. Never bundle FFmpeg, Chrome/Edge, Go, Python, or Bash with Studio installers or portable ZIPs; preserve Stage 20-M3 Windows installer independent consent/licensing screens and `THIRD_PARTY_NOTICES.md`.
  2. Require real physical runtime verification on Hazelnut for Windows milestones and real pixel inspection for visual rendering milestones; explicitly mark unverified hosts (macOS, physical Elderberry) as `NOT TESTED` / `BLOCKED`.
- **Consequences:** Clean licensing boundary, compact 8.8 MB Windows installer, and honest verification records.
