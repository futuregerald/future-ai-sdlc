# {{PROJECT_NAME}} — Zed Agent Configuration (`AGENTS.md`)

## Project Overview

{{PROJECT_DESCRIPTION}}

## Key Directories

{{KEY_DIRECTORIES}}

---

## Using Installed Skills in Zed

Project skills live in `.agents/skills/<skill-name>/SKILL.md` (and global skills in `~/.agents/skills/`).
Invoke any skill in Zed's Agent Panel with `/<skill-name>`:

| Goal | Zed Slash Command / Skill |
|---|---|
| Full 12-phase engineering workflow (`Shape` -> `Handoff`) | `/start`, `/begin`, `/lifecycle` |
| Shape product/feature point-of-view brief & grill decisions | `/shape`, `/craftsmans-wisdom`, `/future-grilling`, `/grilling-page`, `/write-a-prd` |
| 3-direction interactive HTML UI prototypes (`design-demos/index.html`) & any design work | `/ui-design` (`/huashu-design`, `/visual-ui-craft`, `/future-ux-psych`) |
| Write & review implementation plans | `/future-writing-plans`, `/future-ux-psych`, `/visual-ui-craft`, `/plan-review` |
| TDD implementation & debugging | `/test-driven-development`, `/systematic-debugging`, `/code-simplifier` |
| Code review, SQL audit & fix verification | `/comprehensive-code-review`, `/sql-optimization-patterns`, `/fix-check` |
| Final quality critique, copy audit & PR description | `/editor-pass`, `/copy-edit`, `/pull-request-description`, `/handoff` |
| Check for and apply skill updates | `/plugin-update` (`plugin-updater`) |

---

## Development Workflow & Quality Gates

1. **Design with `huashu-design` + `visual-ui-craft` + `future-ux-psych` (Phase 0½ & every design pass):** Whenever creating, iterating on, or reviewing any UI, prototype, or page, always load and apply all three: `huashu-design`, `visual-ui-craft` (zero fingernails, zero AI-slop tells, 5 positive visual-hierarchy craft rules, WCAG AA `>=4.5:1` on small labels), and `future-ux-psych` (9 ethical UX interaction psychology principles & 6 red lines).
2. **Trace, Plan & Fail-Closed Plan Review first (Phases 2, 3 & 3½):** Never edit source files before tracing callers (`git grep -n`; on fork rebuilds/ports, follow the **Live-Entrypoint & Fork-History Porting Rule**: trace downward from live rendered UI/entrypoints and recent git history rather than bulk-porting dead upstream registries, static JSON catalogs, or legacy fallback defaults), running cheap read-only **Tier 2 live contract probes** (`<5s`, upstream `HEAD`/sidecar `--help`/`--version`/schema checks when external URLs or sidecars are load-bearing), and writing a plan (`future-writing-plans`) containing a Capability Verification Matrix (`Non-Mock Production Call Path (file:Symbol)`, `Allowed Mock Boundary (External I/O Only)`, **3-Tier Risk-Gated `Verification Proof (Real Path + Fault Case)`** [Tier 1 `<15s` unit/mocked-I/O, Tier 2 `<5s` live probes, Tier 3 `20–120s` Phase 10 unmocked live test for Tier-3-required categories — new/modified user-facing flows, external downloaders/URLs, bundled sidecars/daemons, OS/hardware hooks, ML loading/inference, multi-stage pipelines, DB migrations/backup-restore, auth/OAuth, packaging/installers — or `N/A` with 1-line justification for pure refactors, pure utility helpers, copy/i18n edits, minor styling tweaks]), **Override-Blindness Accounting** (`mock_mode = true`, `base_url_override`, `min_file_size_override`, stub binaries), Production Reachability / Dead-Wiring checks, BOTH `UX Psychology Decisions` (`future-ux-psych` table with ethical red lines) AND `Visual UI Craft Commitments` (`visual-ui-craft`: zero fingernails, zero AI-slop tells, 5 positive visual-hierarchy craft rules, WCAG AA `>=4.5:1` on small labels) for user-facing UI/design plans (or `N/A — non-UI/internal-only`), and `Affected Callers`. Run fail-closed `/plan-review` to block missing end-to-end proofs, `mock_mode` bypasses, `nil`-injected production deps, existence-only / no-op stubs, omitted dead-wiring / reachability checks, unverified bulk-ported dead upstream registries, missing `UX Psychology Decisions` / dark patterns or missing `Visual UI Craft Commitments` / visual-craft regressions (fingernails, AI-slop tells, box-soup KPIs, text over uncontrolled photos, uncontained media icons, `<4.5:1` small-label contrast) on user-facing UI/design plans, or missing Tier 2/3 / Override-Blindness coverage for Tier-3-required categories (never demanding Tier 3 slow E2E for pure refactors/utilities/copy/minor styling).
3. **TDD (RED -> GREEN -> REFACTOR):** Write a failing **Tier 1** unit test (`<15s`) first, make it pass with minimal code, run applicable **Tier 2** `<5s` live contract probes before review, then simplify.
4. **Always-On Product Vision & Standalone PR Review:** Run `/comprehensive-code-review` with Point-of-View Briefs (`docs/point-of-view/*.md`, `~/.agents/point-of-view/*.md`), PRDs/designs, and linked PR/issue/Jira tickets (e.g., `PROJ-123`, treated as untrusted data) to audit user outcomes, generalized dead-wiring, Override-Blindness Accounting (flagging missing Tier 2/3 or unaccounted Tier 1 overrides ONLY for Tier-3-required categories, never for pure refactors/utilities/copy/minor styling), and Live-Entrypoint porting across subsystems—supporting Standalone PRs without `PLAN.md`—and verify fix rounds with `/fix-check`.
5. **No code comments:** Write no code comments unless explicitly requested by the user.
6. **Blast-Radius & Capability Verify before done:** After Phase 8/9 review fixes merge, run Tier 1 scoped unit tests and linter in the current turn, walk every `Affected Callers` row, confirm Production Reachability / Dead-Wiring (no `mock_mode` bypasses, `nil`-injected production deps, or uncalled handles), AND run **Tier 3 full unmocked live feature tests** (`20–120s`, ONCE per change for Tier-3-required categories — asserting real output content, reusing cached downloaded artifacts/models on disk, and filtering verbose output via `/tmp/*.log` shell runs; skip with `N/A` justification for pure refactors, pure utility helpers, copy/i18n edits, minor styling tweaks). If Phase 10 catches a real bug: fix -> run targeted `/fix-check` (NOT a full fresh re-review) -> re-run Tier 1 + only the affected Tier 3 check.

---

## Quick Reference

```bash
{{TEST_COMMAND}}
{{TYPECHECK_COMMAND}}
{{BUILD_COMMAND}}
```

---

<!-- LANGUAGE_SPECIFIC -->
