# ADR-004: Go-Authoritative Engine & Native Cross-Platform Scripting

- **Status:** Accepted (Permanent)
- **Context:** Earlier slideshow automation used ad-hoc Python/Bash scripts on Linux, which could not run on a standard Windows 11 desktop installation without installing extra toolchains.
- **Decision:** Keep Go (`pkg/engine/`, `internal/`) as the sole authoritative implementation of geometry, SVG compilation, workflow orchestration, slideshow planning/rendering (`slideshow.build`), and remote client tooling (`cmd/sva-remote`). Never shell out to Bash/Python or require WSL/Git Bash.
- **Consequences:** Single portable YAML/JSON recipes run identically on Windows and Linux (7/10 Stage 26 outputs bit-for-bit SHA-256 identical); pure-Go mitered frame overlays remove even Chromium from slideshow MP4 compilation.
