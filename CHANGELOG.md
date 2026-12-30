# Changelog

All notable changes to `future-ai-sdlc` (`sdlc`) are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [5.1.0] - 2026-12-30

### Added
- **3-Tier Risk-Gated Verification Pyramid** across Claude Code, Antigravity, Zed, and OpenCode workflows ([#151](https://github.com/futuregerald/future-ai-sdlc/pull/151)):
  - **Tier 1 (`<15s`):** Fast unit tests, linters, typechecks, and External-I/O-Only mocked logic tests during implementation inner loops.
  - **Tier 2 (`<5s`):** Cheap read-only live contract probes (e.g., `fetch`/auth/header/schema checks) run before review.
  - **Tier 3 (Phase 10):** Full unmocked live feature verification run once after Phase 8/9 review fixes merge for Tier-3-required categories (with explicit `N/A` skips for pure refactors, utilities, copy edits, and minor styling, plus targeted `fix-check` on Phase 10 catches).
- **Capability Verification Matrix & External-I/O-Only Mock Boundary** in `future-writing-plans`, `plan-review`, and lifecycle templates ([#150](https://github.com/futuregerald/future-ai-sdlc/pull/150), [#151](https://github.com/futuregerald/future-ai-sdlc/pull/151)):
  - Plans map each capability to its `Non-Mock Production Call Path`, `Allowed Mock Boundary (External I/O Only)`, and Tier 1/2/3 `Verification Proof`.
  - **Override-Blindness Accounting:** Every test override (base URL, retry/batch limit, concurrency cap, mock transport) must explicitly list which production invariants it blinds and how they are verified without overrides.
  - **Live-Entrypoint & Fork-History Porting rules:** Plans and reviews verify that ported code targets live production entrypoints rather than dead upstream registries or superseded forks.
- **Production Reachability / Dead-Wiring Gate** across planning, review, and Phase 10 verification ([#150](https://github.com/futuregerald/future-ai-sdlc/pull/150)):
  - Fail-closed plan review and code review rejection of `mock_mode` bypasses, `nil`-injected production dependencies, existence-only / no-op stubs, and uncalled handles.
- **Always-On Product Vision & Standalone PR Review Fallback** in `comprehensive-code-review` and reviewer subagents ([#150](https://github.com/futuregerald/future-ai-sdlc/pull/150)):
  - Reviewers pre-flight linked briefs, PRDs, and tickets to validate diffs against product goals even on standalone PRs without a `PLAN.md`.
- Regression tests in `internal/catalog/catalog_test.go` and `internal/installer/installer_test.go` verifying the verification matrix, dead-wiring, override-blindness, and live-entrypoint rules across all 4 harnesses.

## [5.0.0] - 2026-12-24

### Added
- **Portable encrypted setup sync (`sdlc export` / `sdlc import`):** Password-encrypted `.sdlc-sync` bundles (Argon2id + chunked streaming AES-256-GCM) for Antigravity, Claude Code, Prism MCP, and custom flows with interactive TUI wizards and `overwrite` / `merge` / `skip` conflict modes ([#145](https://github.com/futuregerald/future-ai-sdlc/pull/145)).
- **Prism MCP `portable` / `full` sync modes:** Project-scoped portable export by default, or WAL-consistent single-file SQLite snapshots with `--prism-mode full` ([#145](https://github.com/futuregerald/future-ai-sdlc/pull/145)).
- **Opt-in `portable-history` Markdown transcripts:** Export project-filtered chat transcripts as clean Markdown + `INDEX.md` restored `0600` to `~/.config/sdlc/history/` ([#147](https://github.com/futuregerald/future-ai-sdlc/pull/147), [#148](https://github.com/futuregerald/future-ai-sdlc/pull/148)).
- **Antigravity Swarm-Only Orchestration & Model Routing:** Thin Root Supervisor, Stage-1 `planner`, disposable Child Orchestrators (`orch`), `/start-small` lightweight workflow, `512k` context window / `350k` baton & breaker thresholds, and Gemini Helium / Neon role-guarded routing ([#119](https://github.com/futuregerald/future-ai-sdlc/pull/119), [#125](https://github.com/futuregerald/future-ai-sdlc/pull/125), [#127](https://github.com/futuregerald/future-ai-sdlc/pull/127), [#128](https://github.com/futuregerald/future-ai-sdlc/pull/128), [#129](https://github.com/futuregerald/future-ai-sdlc/pull/129), [#130](https://github.com/futuregerald/future-ai-sdlc/pull/130), [#131](https://github.com/futuregerald/future-ai-sdlc/pull/131), [#140](https://github.com/futuregerald/future-ai-sdlc/pull/140)).
- **Subagent context bundler & harness-tailored batching:** `build_subagent_context.py` pre-packs Turn-1 read manifests and byte-bounded diff chunks ([#126](https://github.com/futuregerald/future-ai-sdlc/pull/126)).
- **Forensic investigation track in `systematic-debugging`** and anti-over-engineering / Ruby idioms in `code-simplifier` ([#141](https://github.com/futuregerald/future-ai-sdlc/pull/141), [#142](https://github.com/futuregerald/future-ai-sdlc/pull/142), [#143](https://github.com/futuregerald/future-ai-sdlc/pull/143)).
- **Team Pulse 1:1 reporting enhancements:** Team comparison, week-by-week trends, assigned work, roster filtering, and bike-shedding/overengineering analysis ([#132](https://github.com/futuregerald/future-ai-sdlc/pull/132), [#133](https://github.com/futuregerald/future-ai-sdlc/pull/133), [#136](https://github.com/futuregerald/future-ai-sdlc/pull/136), [#137](https://github.com/futuregerald/future-ai-sdlc/pull/137), [#139](https://github.com/futuregerald/future-ai-sdlc/pull/139)).
- **Config merge mode, specific project directory picker, and local Docker/desktop E2E suite** ([#121](https://github.com/futuregerald/future-ai-sdlc/pull/121), [#122](https://github.com/futuregerald/future-ai-sdlc/pull/122)).

### Changed
- **Renamed repository to `future-ai-sdlc` and CLI binary to `sdlc`** with backward compatibility for legacy `~/.config/skill-installer`, `.skill-installer.yaml`, and `SKILL_INSTALLER_*` environment variables ([#144](https://github.com/futuregerald/future-ai-sdlc/pull/144), [#149](https://github.com/futuregerald/future-ai-sdlc/pull/149)).
- Renamed `writing-plans` to `future-writing-plans` with mandatory acceptance-criteria review gates ([#124](https://github.com/futuregerald/future-ai-sdlc/pull/124)).

### Fixed
- Excluded non-portable runtime caches from sync bundles and normalized `config/mcp_config.json` ([#146](https://github.com/futuregerald/future-ai-sdlc/pull/146)).
- Removed wrapped line breaks from posted Jira comments in `ticket-grooming` ([#135](https://github.com/futuregerald/future-ai-sdlc/pull/135)).

## [4.0.0] - 2026-11-14

### Added
- Cross-platform Go CLI and Bubble Tea TUI installer supporting **Claude Code**, **Google Antigravity**, **Zed Editor**, and **OpenCode** across macOS, Linux, and Windows.
- Five curated workflow tracks (`opinionated`, `basics`, `product`, `copy-polish`, `custom`) with embedded catalog validation and track dependency closure tests.
- Non-destructive config installation with timestamped rollback backups (`restore`), interactive `guide`, and update checking (`update`).
- Antigravity-exclusive `baton-pass` workflow and PreToolUse circuit-breaker hooks.

[5.1.0]: https://github.com/futuregerald/future-ai-sdlc/compare/v5.0.0...v5.1.0
[5.0.0]: https://github.com/futuregerald/future-ai-sdlc/compare/v4.0.0...v5.0.0
[4.0.0]: https://github.com/futuregerald/future-ai-sdlc/releases/tag/v4.0.0
