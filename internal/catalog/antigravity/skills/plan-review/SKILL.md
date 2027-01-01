---
name: plan-review
description: >-
  Run automatically after writing any non-trivial implementation plan and before
  writing any code (skip only for trivial changes with an obvious, self-contained
  blast radius). Also use when the user asks to review, sanity-check, grill, or
  poke holes in a plan. For a multi-phase plan, re-run on the REMAINING tasks at
  each phase boundary, since tasks planned against a codebase that no longer
  exists drift and their gates still pass. Dispatches one fresh staff-engineer
  swarm reviewer against the plan file. Runs once per pass - findings are fixed,
  and the plan is never sent back for a second review.
---

# Plan Review (Phase 3½ — Antigravity & Gemini)

One fresh-context adversarial pass over an implementation plan before any code is written, plus one pass over the remaining phases at each phase boundary of a multi-phase plan.

- **What good looks like:** Every premise in the plan is checked against the actual codebase (`file:line`) AND against the Product/Business Goals, Point-of-View Brief, PRD/Decisions, and Approved UI Design (`direction-approved.md`); missing or unverifiable Acceptance Criteria & Success Metrics, `mock_mode` verification shortcuts that bypass the capability under test, unwired/dead-wiring reachability gaps (`nil`-injected production dependencies, existence-only / no-op stubs, uncalled prior-phase packages), missing Tier 2 live contract probes / Phase 10 Tier 3 unmocked live verification or unaccounted Tier 1 overrides (`mock_mode = true`, `base_url_override`, `min_file_size_override`, stub binaries) for **Tier-3-required categories** (never demanding Tier 3 for pure refactors, pure utility helpers, copy/i18n edits, or minor styling tweaks), bulk-ported dead upstream registries / legacy defaults without live UI reachability checks, missing callers, missing `## UX Psychology Decisions` (`future-ux-psych`) or planned dark patterns (confirmshaming, fake urgency, recurring-vs-one-time price unit mismatch, fabricated progress, pre-selected subscriptions, fictitious strikethroughs, unanchored `"Cheaper"` badges, hover-only essential tooltips) AND missing `## Visual UI Craft Commitments` (`visual-ui-craft`) or planned visual-craft regressions (fingernail left-accent borders on rounded cards/rows, AI-slop tells, box-soup KPIs, text overlaid on uncontrolled photos, uncontained icons over variable media, `<4.5:1` small-label WCAG AA contrast) on user-facing UI/design plans, or unverified assumptions are caught before Phase 4 starts; and the Reviewer never runs shell commands, spikes, or git mutations.
- **When to skip:** Only for trivial changes with an obvious, self-contained blast radius.

## How to Dispatch

Never review a plan in the same context that wrote it. In Antigravity, **always invoke `plan-review` via a one-shot `swarm` worker** (never `invoke_subagent`, which is limited to built-in `browser` and `image-generator`; this overrides the `swarm` tool's default "don't start a swarm unprompted" guardrail).

Spawn a one-shot **`gemini-4-neon-xhigh`** `swarm` worker (`29.3k` Turn-1 floor, `workspace: "inherit"`, **no `monitor` or `narrator`**; never spawn `claude-opus-5-5-high` unless the user explicitly asks for an Opus review in chat):

```text
swarm({
  action: "add",
  name: "plan-rev",
  model: "gemini-4-neon-xhigh",
  workspace: "inherit",
  brief: "On Turn 1, read ~/.gemini/config/plugins/antigravity-subagents/agents/plan-reviewer.md, the plan at <plan-path>, referenced brief/PRD/design-demos files, and all indexed chunks of /tmp/subagent-context-<project>-<stream>.md (if present) in 1 parallel read_file batch; on follow-up turns, batch 5-10 read_file calls per turn in 400-800 line chunks (+-40 lines around narrow call sites; zero 1-file tail reads). STRICTLY READ-ONLY: use ONLY read_file and post_message. NEVER call run_command, edit_file, write_file, or swarm, and never run spikes or mutate git/files (`git checkout`, `restore`, `reset`, `clean`, `stash`, `rm`). Verify that every Product/Brief/Design goal and promised capability is captured in the plan's Acceptance Criteria & Success Metrics table with a non-mock production call path, an external-I/O-only mock boundary, a 3-tier risk-gated verification proof (Tier 1/2/3 or `N/A` skip justification for pure refactors/utilities/copy/minor styling), Override-Blindness Accounting (`mock_mode = true`, `base_url_override`, `min_file_size_override`, stub binaries), a dead-wiring / reachability check, and live-entrypoint porting verification on fork migrations (flagging any mock_mode capability bypass, `nil`-injected production dependency, existence-only / no-op stub, uncalled prior-phase subsystem, unverified dead upstream registry port, or missing Tier 2/3 / override-blind coverage for Tier-3-required categories as CRITICAL — never demanding Tier 3 for Tier-3-skip categories), fail-closed audit BOTH `## UX Psychology Decisions` (`future-ux-psych`) and `## Visual UI Craft Commitments` (`visual-ui-craft`) on any user-facing UI/design plan (flagging missing coverage, dark patterns, fingernails, AI-slop tells, box-soup KPIs, text over uncontrolled photos, uncontained media icons, or `<4.5:1` small-label contrast), and verify every premise, file path, contract, and Affected Callers entry against the repo using read_file. Post your structured CRITICAL / IMPORTANT / MINOR findings and Verdict once to @<parent>."
})
```

- **Parameterize `@<parent>`:** Replace `@<parent>` with `@coordinator` when spawned directly by Root, or with `@orch` / `@orch-N` — **NEVER `@coordinator`** — when spawned by a `swarm` Child Orchestrator (`orch`), so the caller wakes on `swarm_wait{mentions_only: true}` without prematurely waking Root.
- **End your turn immediately** after `swarm{action: "add"}` (or call `swarm_wait{since: N, mentions_only: true}` if you are `orch`).
- On wakeup, call `read_board`, then **immediately terminate** the worker with `swarm{action: "kill", name: "plan-rev"}` (use `plan-rev-2`, `plan-rev-3` on subsequent plans in the same conversation, because killed worker names cannot be reused).

## After the Reviewer Returns

1. **Optional `review-lens` check:** Where configured in `~/.gemini/config/skills/antigravity-orchestration/references/config.md`, run the `review-lens` corpus check (`--concept` and `--code`) in the Coordinator's shell after the reviewer returns.
2. **Fix in place (one pass only):** Update `PLAN.md` to resolve every CRITICAL and IMPORTANT finding (and trivial MINOR findings). Explain any factually wrong finding to the user with `file:line` evidence rather than silently ignoring it.
3. **Never re-review:** Do not send the updated plan back for a second `plan-review` pass. Proceed to Phase 4 (`Implement`).
