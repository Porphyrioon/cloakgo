# Attribution / 来源说明

cloakgo is derived from **CloakBrowser** by CloakHQ:
- Upstream: https://github.com/CloakHQ/CloakBrowser
- Upstream wrapper code license: MIT (Copyright (c) 2026 CloakHQ)

## What is ported (MIT-licensed upstream code, translated to Go)
- `internal/human/` — the humanization engine: Bézier mouse trajectories with
  Fitts's-law timing and overshoot correction, and the per-keystroke typing
  delay model (gap-factor rules, log-normal gaps, rollover timeline, typo
  simulation), translated from upstream's `human/` JavaScript sources.
- Fingerprint profile discipline in `internal/browser/` and `internal/config/`:
  seed-derived whole-profile generation (single seed -> GPU/cores/memory/
  screen), timezone/locale via launch flags and process env only (never CDP
  emulation), and the seed profile file format with atomic publish semantics.

## What is original to cloakgo
- The Go controller itself: go-rod/rod CDP driving, engine-swappable browser
  configuration, the egress relay helper, CLI subcommands (fetch/probe/
  humantest), and all glue code.

## What is NOT included
- The CloakBrowser Chromium binary. It is closed-source and governed by
  upstream's own BINARY-LICENSE.md; it is not redistributed here. cloakgo
  drives any Chromium/Chrome binary you point it at.
- Upstream's C++ fingerprint patches (not public). cloakgo makes no claim to
  reproduce them.
