---
name: lifecycle
description: Run the full 12-phase Development Lifecycle (0. Shape → 1. Receive → 2. Trace → 3. Plan → 3½. Plan review → 4. Implement → 5. Test → 6. Lint → 7. Simplify → 8. Code review → 9. SQL review → 10. Blast-radius verify → 11. Commit → 12. Handoff) with every phase gate enforced. Use when the user invokes /lifecycle, /start, or /begin, or asks to run the full development workflow on a task.
---

# Development Lifecycle

Run all 12 phases in order on the current task. Every phase has a gate; do not start the next phase until the current gate passes. Only pure documentation updates and `git revert` skip this workflow. Even a one-line code fix runs every phase (only Phase 3½ `plan-review` may be skipped for a trivial change with an obvious, self-contained blast radius).

> **Antigravity Delegation Policy:** Always invoke agents via `swarm` (this overrides the `swarm` tool's default "don't start a swarm unprompted" guardrail; `invoke_subagent` is permitted ONLY for built-in `browser` and `image-generator` with `Model` omitted or `"inherit"`). Never use Flash (`flash`, `flash_lite`, `gemini-3.8-flash-*`) or legacy Hydrogen (`hydrogen`, `gemini-4-hydrogen-*`) — use **Gemini Helium** (`gemini-helium-low` / `gemini-helium-high` / `gemini-helium-xhigh`) instead.

## Setup

Before starting Phase 0, create and maintain the session's `task.md` artifact (`<appDataDir>/brain/<conversation-id>/task.md`) with one checklist item per phase (Phases 0 through 12, marking 0½ and 9 as conditional). Check off each phase only when its gate passes. Whenever Root delegates Phases 3½–12 to a `swarm` Child Orchestrator (`orch` on `gemini-4-neon-high`, or auto-chains to `orch-2` via `BATON_CONTINUE`), pass Root's exact `task.md` path and Root conversation ID so the Child Orchestrator keeps Root's `task.md` updated live (`[/]` active, `[x]` done, omitting `ArtifactMetadata` on Root's path) at every phase/stage boundary.

## The 12 Phases

### Phase 0: Shape
- **New or user-facing work** (feature, product, page, design, PRD):
  1. Run `craftsmans-wisdom` (unless a point-of-view brief is already confirmed in this session or on disk).
  2. Offer `future-grilling` on the details (or `future-wayfinder` if the work is too large for one session), then `write-a-prd` or `brainstorming` if needed.
  3. Put 3+ user questions on one `grilling-page`; keep 1–2 questions in chat.
- **Internal technical work** (bug fix, refactor, backend/CLI/infra change with no new UX):
  - Ask **once** whether to skip Phase 0 or run `future-grilling` on any open decisions.
- **Gate:** Brief confirmed by user, or Phase 0 explicitly skipped for internal technical work.

### Phase 0½: UI Design *(Conditional)*
- **When required:** Net-new pages, new apps, major/non-trivial changes to existing UI pages, or whenever requested. Skip for backend-only or trivial UI tweaks.
- **Action:** Run `ui-design` (`huashu-design` 3-direction method enforcing **BOTH** `visual-ui-craft` and `future-ux-psych` across all 3 directions and the final chosen build) to generate 3 distinct high-fidelity interactive HTML prototypes, render the interactive comparison page directly in the Antigravity side panel (`<appDataDir>/brain/<conversation-id>/*.html` via `write_file` with `UserFacing: true`, plus `design-demos/index.html` in the repo), and **stop** for the user to pick a direction (`direction-approved.md`).
- **Gate:** Direction selected by user, or N/A recorded for backend/trivial UI.

### Phase 1: Receive
- **Action:** Read the request and relevant repo instructions (`GEMINI.md`, `AGENTS.md`, `CONTRIBUTING.md`, `docs/adr/`). Load Prism `session_load_context` on turn 1. Suggest a tracker ticket and create it only after the user agrees. Ensure you are on a feature branch (never `main`; if reusing a branch with an existing PR, run `gh pr view --json state,mergedAt && git fetch origin main` first).
- **Gate:** Task and constraints understood; `task.md` created; feature branch checked out.

### Phase 2: Trace
- **Action:** Run `1–3` inline `git grep -n` entry-point lookups first. Keep `1–2` file traces inline in the Root Supervisor; for `3+`-file, cross-package, or unknown-blast-radius work, spawn a Stage-1 `swarm` `planner` worker (`swarm{action: "add", name: "planner", model: "gemini-4-neon-high", workspace: "inherit"}`, reading `~/.gemini/config/plugins/antigravity-subagents/agents/planner.md`, `29.3k` floor; `350k` cap, killed immediately on completion) to map the call chain both ways before editing:
  - **Upward:** Every caller out to the controller, job, CLI command, rake task, or API endpoint, and what each caller expects.
  - **Downward:** Side effects, transactions, external calls, and what raises or returns errors.
  - **Invisible edges:** Grep for dynamic dispatch (`send`, `constantize`, serializers, callbacks, string-named jobs) and cross-package E2E suites where applicable.
  - **Live-Entrypoint & Fork-History Porting Rule:** When rebuilding, porting, or migrating a fork or reference repo, trace downward from the live rendered UI/entrypoints and recent git history (what users actually see and run today) — never bulk-port dead upstream registries, static JSON catalogs, or legacy fallback defaults without verifying live UI reachability first.
  - **Tier 2 Live Contract Probes (`<5s`, read-only):** When external URLs, bundled sidecars, or schemas are load-bearing, run tiny read-only probes (`HEAD` for real upstream `Content-Length`/redirects/headers, bundled sidecar `--help`/`--version` for `dyld`/flags/codesign, real schema/header inspection) during Phase 2–3 planning or at the end of Phase 4 before Phase 8/9 review.
- **Gate:** Every caller named, with what it expects.

### Phase 3: Plan
- **Action:** Follow `future-writing-plans` (inline on `1–2` file tasks, or via the Stage-1 `swarm` `planner` worker writing git-ignored `docs/plans/<slug>.md` + `/tmp/plan-<project>-<stream>.md` and running `build_subagent_context.py pre-code --touch ...` to emit `## Turn-1 Parallel Read Manifest`; `planner` never edits source/test files or guesses UX ambiguity, returning `### Open Questions for User` if any). Write the uncommitted plan covering all work, including:
  - **Goal & Product/Design Sources** (links to `docs/prd.md`, `docs/decisions/product-scope.md`, `docs/point-of-view/*.md`, and `design-demos/*/direction-approved.md`)
  - **Acceptance Criteria & Success Metrics** (required Capability Verification Matrix mapping every promised phase deliverable, brief commitment, responsive layout breakpoint, animation, and design target to a measurable metric, a non-mock production call path `file:Symbol`, an external-I/O-only mock boundary, a **3-Tier Risk-Gated Verification Proof** [Tier 1 `<15s` unit/mocked-I/O, Tier 2 `<5s` live contract probes, Tier 3 `20–120s` Phase 10 unmocked live run for Tier-3-required categories — new/modified user-facing flows, external downloaders/URLs, bundled sidecars/daemons, OS/hardware hooks, ML loading/inference, multi-stage pipelines, DB migrations/backup-restore, auth/OAuth, packaging/installers — or `N/A` with 1-line justification for pure refactors, pure utility helpers, copy/i18n edits, minor styling tweaks], explicit **Override-Blindness Accounting** for `mock_mode = true`, `base_url_override`, `min_file_size_override`, or stub binaries, and a production reachability / dead-wiring check for integration phases)
  - **UX Psychology Decisions & Visual UI Craft Commitments** (load and apply BOTH `future-ux-psych` — `## UX Psychology Decisions` table with ethical red lines — AND `visual-ui-craft` — `## Visual UI Craft Commitments`: zero fingernails, zero AI-slop tells, 5 positive visual-hierarchy craft rules, WCAG AA `>=4.5:1` on small labels — whenever touching user-facing UI/design, forms, onboarding, auth/signup, pricing, upgrades, or conversion flows, or `N/A — non-UI/internal-only`)
  - **Affected Callers** (callers the change breaks with consequence, plus unbroken callers with no test)
  - **Approach** (reusing existing helpers and matching the newest sibling file's pattern, citing `file:line`)
  - **TDD tasks** with exact file paths, signatures, test cases, and gate commands — never function bodies
  - **Risks**, **Rollback**, **Out of scope**
- **Mandatory Stop for Plan Approval in Chat:** Always present (1) what root causes or facts you uncovered in Phase 2 (Trace), (2) the Acceptance Criteria & Success Metrics for this phase, and (3) the proposed changes in `PLAN.md` to the user in chat, and **STOP calling tools at the end of Phase 3 to wait for the user's go-ahead** before continuing with development — **unless** the user has explicitly told you to *"just work"*, *"work autonomously"*, *"keep going"*, or invoked `/goal`.
- **Gate:** Plan file exists on disk with `Acceptance Criteria & Success Metrics` (Tier 1/2/3 + Override-Blindness), `Affected Callers`, and repo lint/wording gate invariants, and the user has approved the proposed plan in chat (unless running in explicit autonomous mode).

### Phase 3½: Plan Review
- **Action:** Follow `plan-review`. Spawn a one-shot `gemini-4-neon-xhigh` `swarm` worker (`plan-rev`, `workspace: "inherit"`, no `monitor`, strictly read-only brief reading `~/.gemini/config/plugins/antigravity-subagents/agents/plan-reviewer.md` and forbidding `run_command`/`edit_file`/`write_file`/`swarm` and git/tree mutations, immediate `kill` on completion) for a single adversarial review pass (**zero spikes / zero shell commands**) verifying codebase premises AND the Capability Verification Matrix (flagging `mock_mode` capability bypasses, `nil`-injected production dependencies, existence-only / no-op stubs, missing dead-wiring / reachability checks, bulk-ported dead upstream registries / legacy defaults without live UI reachability checks, or missing Tier 2/3 / Override-Blindness coverage for Tier-3-required categories as `CRITICAL` — never demanding Tier 3 slow E2E for pure refactors, pure utility helpers, copy/i18n edits, or minor styling tweaks), plus fail-closed auditing BOTH `## UX Psychology Decisions` (`future-ux-psych`, flagging missing coverage or dark patterns such as confirmshaming, fake urgency, or billing-unit mismatch) AND `## Visual UI Craft Commitments` (`visual-ui-craft`, flagging fingernails, AI-slop tells, box-soup KPIs, text over uncontrolled photos, uncontained media icons, or `<4.5:1` small-label contrast) on user-facing UI/design plans. Where configured for the repo, also run the `review-lens` corpus check (`--code` and `--concept`). Fix all CRITICAL and IMPORTANT findings in the plan; never send the plan back for a second review. Post a brief visible chat update noting any significant plan adjustments before starting Phase 4.
- **Exemption:** Skip only for a trivial change with an obvious, self-contained blast radius.
- **Gate:** All CRITICAL and IMPORTANT plan findings fixed (or skipped for trivial change).

### Phase 4: Implement
- **Action:** Follow `test-driven-development` (`RED → GREEN → REFACTOR`) and write zero code comments:
  - **In Antigravity (`/start`, `/begin`, `/peer-pipeline-swarm`):** For standard 1-stream or multi-stream changes (`≥3` files or `>3` tool calls), run [`peer-pipeline-swarm`](../peer-pipeline-swarm/SKILL.md) (`gemini-4-neon-high` `impl` with `workspace: "share"` for complex/security/auth/concurrency tasks — or `gemini-helium-xhigh` under `/start-small` & locked non-security single-subsystem subtasks — plus `gemini-4-neon-xhigh` `code-rev` & `sec-rev`/`sql-rev`, and `gemini-helium-low` `monitor`; `~117k` 4-worker boot floor — **never** use `claude-opus-5-5-high` unless the user explicitly asks for an Opus review in chat) so Phases 4–9 execute hands-off and wake the Coordinator on `@coordinator [green]`. Run cheap read-only **Tier 2 live contract probes** (`<5s`, e.g., upstream `HEAD`, bundled sidecar `--help`/`--version`, schema checks) at the end of Phase 4 before Phase 8/9 review whenever external URLs, sidecars, or schemas are touched.
  - **Step-by-step (`subagent-driven-development`):** Or spawn a `swarm` `impl` worker (`gemini-4-neon-high`, or `gemini-helium-xhigh` for clear non-security subtasks, `workspace: "share"`, reading `agents/implementer.md` + `/tmp/subagent-context-<project>-<stream>.md`, returning the 5-section handoff: `Changes Made`, `Acceptance Criteria & Success Metrics Met`, `Flawed Assumptions`, `Carried Risks`, `Verification Evidence`; merge `share` branch before `kill`). For quick (`<5`-turn, `≤2`-file) changes where all traced files are already in context, implement inline.
- **Gate:** Fast Tier 1 scoped unit tests + applicable Tier 2 live contract probes pass; nothing duplicated; zero new comments added.

### Phase 5: Test
- **Action:** Run **Tier 1** fast unit & mocked-I/O tests scoped to the affected specs in the shell (e.g., `go test ./<affected-pkg> -run <AffectedTests> -race`, `npx vitest run <spec>`, `bundle exec rspec <spec_file>`; `<15s` target). Never run unscoped `go test ./...`, slow DB integration suites, or Tier 3 / E2E suites locally between changes.
- **Gate:** Zero Tier 1 test failures (`exit code 0` verified in this turn).

### Phase 6: Lint
- **Action:** Run the project's linter, formatter check, and typechecker in the shell (e.g., `test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run`, `npm run lint`, `bundle exec rubocop`). Append passing Tier 1 test/lint (and any Tier 2 probe) output and `git diff -U3` to `/tmp/subagent-context-<project>-<stream>.md`.
- **Gate:** Zero offenses (`exit code 0` verified in this turn).

### Phase 7: Simplify
- **Action:** Follow `code-simplifier` on the recently changed code to improve reuse, clarity, and efficiency without changing behavior. Re-run Phase 5 and Phase 6 checks if any file changed.
- **Gate:** Code simplified and fast tests + lint still pass.

### Phase 8: Code Review
- **Action:** Follow `comprehensive-code-review` (`gemini-4-neon-xhigh` is the sole default reviewer; **never** spawn `claude-opus-5-5-high` unless the user explicitly asks for an Opus review in chat). Pre-flight fetch Point-of-View Briefs (`docs/point-of-view/*.md` and `~/.gemini/point-of-view/*.md`), PRD/Roadmap, Approved UI Design, and linked PR/issue/Jira tickets into `/tmp/subagent-context-<project>-<stream>.md` (with standalone PR fallback when no `PLAN.md` exists). Under `peer-pipeline-swarm`, `code-rev` (`gemini-4-neon-xhigh`) and `sec-rev` (`gemini-4-neon-xhigh`) review the committed `share` branch peer-to-peer with `@impl`; for standalone or small-change reviews, spawn parallel one-shot `gemini-4-neon-xhigh` `swarm` workers (`code-rev` + `sec-rev`, `workspace: "inherit"`, no `monitor`, strictly read-only brief forbidding `run_command`/`edit_file`/`write_file`/`swarm` and git/tree mutations, immediate `kill` on completion) reading `/tmp/subagent-context-<project>-<stream>.md` and running the Always-On Product Vision, Generalized Dead-Wiring, **Override-Blindness Accounting**, and **Live-Entrypoint & Fork-History Porting** `CRITICAL` Audit (flagging missing Tier 2/3 proofs or unaccounted Tier 1 overrides such as `mock_mode = true`, `base_url_override`, `min_file_size_override`, or stub binaries as `CRITICAL` **ONLY for Tier-3-required categories** — never demanding Tier 3 slow E2E for Tier-3-skip categories like pure refactors, pure utility helpers, copy/i18n edits, or minor styling tweaks — and flagging bulk-ported dead upstream registries / legacy defaults without live UI reachability verification as `CRITICAL`). Run the `review-lens` corpus check on the diff where configured. Fix all CRITICAL and IMPORTANT findings; verify any fix round via `fix-check` (one-shot read-only `swarm` `fix-check` worker on `gemini-helium-xhigh`, or `gemini-4-neon-xhigh` for security/auth findings; never a second full review). Delete the temp context file once approved.
- **Gate:** Approved with zero open CRITICAL or IMPORTANT findings; temp context file deleted.

### Phase 9: SQL Review *(Conditional)*
- **When required:** Only if SQL queries, migrations, scopes, or ORM mutations changed.
- **Action:** Spawn a fresh strictly read-only `gemini-4-neon-xhigh` `sql-rev` `swarm` worker (`workspace: "inherit"`, reading `agents/sql-reviewer.md`, killed on completion) following `sql-optimization-patterns` to audit query plans, indexes, security, and defensive coding. Fix any CRITICAL or IMPORTANT findings.
- **Gate:** SQL reviewed and approved, or N/A if no queries/migrations changed.

### Phase 10: Blast-Radius & Capability Verify
- **Action:** **Runs last — AFTER Phase 8/9 review fixes merge and Tier 1 is green, BEFORE Phase 11 Commit/PR.** Any code edit made during Phase 7 (Simplify) or Phase 8/9 fix rounds re-opens Phase 10. Run repo version bump once if applicable (`node scripts/version.mjs bump patch|minor && make version-check`), re-run **Tier 1** `<15s` scoped fast unit tests and lint in the Coordinator's shell (`exit 0`), AND execute every dead-wiring / reachability check (confirming zero allocated-but-uncalled backends, zero `nil`-injected production dependencies, and zero stubbed handlers) plus the **Tier 3 full unmocked live feature test** (`20–120s`, ONCE per change for Tier-3-required categories — exercising real artifacts, real bundled sidecars/binaries, real ML weights, real URLs, and real multi-stage pipelines end-to-end, substituting ONLY unavailable human hardware like a live mic with real recorded/synthesized media, and asserting real output content rather than exit code `0` or `"ok": true`; reuse cached real downloaded artifacts/models on disk, filter verbose logs to `/tmp/*.log`, and offload heavy/noisy Tier 3 runs to a cheap `0.5×` `ops` worker where available; skip with `N/A` justification for pure refactors, pure utility helpers, copy/i18n edits, minor styling tweaks). **Phase 10 bug loop:** If Tier 3 catches a real bug: fix -> run cheap targeted `fix-check` (NOT a full fresh re-review) -> re-run Tier 1 + only the affected Tier 3 check. Apply the **Stage-3 `~120k` Hybrid Wrap-Up Rule**: when the orchestrator is **lean (`<~120k` tokens:** single-feature chat, `<25` turns, `<5` untouched caller files), walk `Affected Callers` inline; when **warm (`>=~120k` tokens, or proxies:** `2+` feature phases/streams in one chat, post-compaction/baton resume, `>=25` turns, or `5+` untouched caller files), offload untouched-caller inspection to a fresh one-shot read-only `swarm` `code-rev` (`gemini-4-neon-xhigh`, killed on completion) and heavy Tier 3 suites / emulator capture to sleeping `ops` (`gemini-helium-high`, `0.5×`).
- **Gate:** Every affected caller, Tier 1, dead-wiring, and applicable Tier 3 live proof verified with evidence; fast tests and lint green on the final tree.

### Phase 11: Commit
- **Action:** Create a clean conventional commit on a feature branch (never `main`), following repo and org branch/ticket conventions.
- **Gate:** `git status` clean and commit recorded on the feature branch.

### Phase 12: Handoff
- **Action:**
  - For user-facing work, run `editor-pass` (one-shot strictly read-only `gemini-4-neon-xhigh` `editor-rev` `swarm` worker, killed on completion) against the Phase 0 brief before shipping (delegate any `editor-pass` code fixes touching `>1` file or `>15` LOC to a `swarm` `impl` worker and run `fix-check` + Phase 10 rather than coding inline in the Coordinator).
  - On repos configured for auto-PR, push the branch and open the PR in the user's voice (`pull-request-description` stays in Root), immediately ask whether the user wants to run `/copy-edit` (`copywriting` + `marketing-psychology` + `future-ux-psych` report) while CI is running (`gh pr checks <pr> --watch` — offload CI watch and bundle/artifact sync to sleeping `ops` whenever the orchestrator is `>=~120k` or multi-stream), watch CI until green, and kill any active/waiting `ops` or `monitor` workers. Never auto-merge.
  - Present a concise summary of what changed, verification evidence, and the PR/commit link.
- **Gate:** All `task.md` items checked off; user acknowledges (and CI is green on auto-PR repos).
