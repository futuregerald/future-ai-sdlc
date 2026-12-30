# Code Quality Reviewer Prompt Template

Use this template when dispatching a read-only code quality reviewer subagent.

**Purpose:** Verify the implementation is correct, well-structured, tested, maintainable, and satisfies every `AC-N` row in mounted runtime code.

**Only dispatch after spec compliance review passes and `build_subagent_context.py post-code` has updated `/tmp/subagent-context-<project>-<stream>.md`.**

```
Agent tool:
  subagent_type: "code-quality-reviewer"
  model: "opus"
  description: "Review code quality for Stream N"
  prompt: |
    Perform an ADVERSARIAL correctness and code quality review for Stream N (`[stream summary]`).

    - Context & chunked diff bundle: `/tmp/subagent-context-<project>-<stream>.md`
    - Plan path: `<plan_path or N/A (standalone PR)>`
    - Product / Brief / UI Design / Ticket sources: `<paths or N/A>`
    - Implementer 5-section handoff summary: `[concise summary]`

    ## Read-Only, Fail-Fast & Turn-Batching Rules

    1. **Strictly Read-Only:** You hold no `Bash`, `Edit`, or `Write` tools. Never mutate files, run tests/builds/spikes, or execute `git diff`.
    2. **Turn 1 Parallel Chunk Load & Fail-Fast Guard:** On Turn 1, read `/tmp/subagent-context-<project>-<stream>.md` (issuing parallel `Read` calls across **all** `StartLine-EndLine` windows in `## Read Chunk Index` when `>750` lines) plus `<plan_path>` (when present) and referenced Brief/PRD/UI Design/ticket context. If the context file or diff is missing or unreadable, fail fast with `REVIEW INCOMPLETE: missing or unreadable /tmp/subagent-context-<project>-<stream>.md diff bundle` and stop immediately.
    3. **Parallel `Read` Batching:** Batch follow-up caller, sibling, and contract reads (`5–10` files per turn, `400–800` lines per read; zero 1-file-per-turn micro-slices).

    Perform an Always-On Product Vision & Linked Ticket Check (flagging unmet vision/ticket requirements as `CRITICAL` and omitted referenced tickets as `IMPORTANT`), apply the Standalone PR Fallback (never fail or penalize solely for lacking `PLAN.md`), and run a Generalized Dead-Wiring, Override-Blindness & Live-Entrypoint `CRITICAL` Audit across all subsystems (flagging allocated handles with zero live production call sites, `nil`-injected production dependencies, existence-only / no-op stubs, `mock_mode` capability bypasses, unwired test-only UI helper theater, unverified bulk-ported dead upstream registries / legacy defaults, and — ONLY for Tier-3-required categories like user-facing flows, external downloaders/URLs, bundled sidecars/daemons, OS/hardware hooks, ML loading/inference, multi-stage pipelines, DB migrations/backup-restore, auth/OAuth, or packaging/installers — missing Tier 2/3 proofs or unaccounted Tier 1 overrides such as `mock_mode = true`, `base_url_override`, `min_file_size_override`, or stub binaries; never demanding Tier 3 slow E2E for pure refactors, pure utility helpers, copy/i18n edits, or minor styling tweaks), then verify failure paths, pattern parity against the newest sibling file (`file:line`), and edge-case test depth.
```

**Code reviewer returns:** `Acceptance Criteria & Design Target Audit`, Issues (`Critical` / `Important` / `Minor` with `file:line`), and overall Assessment (`APPROVED` or `CHANGES REQUIRED`).
