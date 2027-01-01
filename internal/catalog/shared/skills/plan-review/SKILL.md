---
name: plan-review
description: Run automatically after writing any non-trivial implementation plan and before writing any code (skip only for trivial changes with an obvious, self-contained blast radius). Also use when the user asks to review, sanity-check, grill, or poke holes in a plan. For a multi-phase plan, re-run on the REMAINING tasks at each phase boundary, since tasks planned against a codebase that no longer exists drift and their gates still pass. Dispatches one fresh staff-engineer reviewer against the plan file. Runs once per pass - findings are fixed, and the plan is never sent back for a second review.
tags: [plan, review, adversarial, staff-engineer]
model: inherit
effort: high
---

# Plan Review

**Run this at the strongest reasoning model available to you.** `model: inherit` takes the session's model, so this is a request rather than a guarantee — if the session is on a small or fast model, escalate before reviewing. A downgraded adversarial review is the failure mode that matters here: it returns generic approval and nothing signals that it was shallow.

Dispatch one fresh reviewer to attack an implementation plan the way an experienced staff
engineer would, then fix what it finds before writing code.

**This is a gate, and it runs exactly once.** Blocking and Worth-fixing findings are fixed
before implementation starts. The plan is *not* sent back for a second review — you verify
your own fixes against the plan diff and proceed. One pass, then implement.

That single pass is the whole design. A gate that re-reviews until it is satisfied is
unbounded: the previous version of this gate ran to a median of ~5 rounds and a maximum of 9,
which cost more than the defects it caught were worth.

## When to use

- After writing any non-trivial implementation plan (`future-writing-plans`) and before writing any code — invoke it yourself without waiting to be asked
- When the user asks to review, sanity-check, grill, or poke holes in a plan
- At each phase boundary of a multi-phase plan, on the remaining tasks

**When to skip:** only for a trivial change with an obvious, self-contained blast radius (e.g., a one-line fix or config tweak that does not alter any contract other callers depend on). Every change still gets a written plan (`future-writing-plans`); only the `plan-review` sub-agent dispatch is skipped for trivial changes.

## Preconditions

A plan file must exist. If the plan is still an idea in the conversation, write it down
first (`future-writing-plans`) — there is nothing to review otherwise.

## Dispatch

One read-only **Adversarial Reviewer** sub-agent call (routed via the active harness's root configuration):

```
Agent tool:
  subagent_type: adversarial-plan-reviewer
  model: opus
  description: "Adversarial plan review"
  prompt: |
    Review the implementation plan at: <absolute path to plan file>

    Goal this plan serves: <ticket key + URL, or the task description verbatim>
    Repo root: <absolute path>
    Base SHA: <git rev-parse HEAD>
```

That is the entire prompt. The agent carries its own methodology — do not restate it. That
includes its fail-closed capability gate, cost, and batching rules:
- Its fail-closed `Blocking` (`CRITICAL`) gate rejects any plan that lacks a concrete end-to-end verification proof per promised capability, mocks out the capability under test or bypasses real production wiring via `mock_mode`, passes `nil`-injected production dependencies, substitutes existence-only / no-op stubs, omits a Production Reachability / Dead-Wiring check on integration plans, omits Tier 2 live contract probes or Phase 10 Tier 3 unmocked live verification or **Override-Blindness Accounting** (`mock_mode = true`, `base_url_override`, `min_file_size_override`, stub binaries) for **Tier-3-required categories** (new/modified user-facing flows, external downloaders/URLs, bundled sidecars/daemons, OS/hardware hooks, ML model loading/inference, multi-stage pipelines, DB migrations/backup-restore, auth/OAuth, packaging/installers), or bulk-ports dead upstream registries, static JSON catalogs, or legacy fallback defaults without verifying live UI/entrypoint reachability and recent git history first. **Never** demand Tier 3 slow E2E for Tier-3-skip categories (pure refactors, pure utility helpers, copy/i18n edits, minor styling tweaks — accept `N/A` with a 1-line justification + Tier 1).
- When a plan touches user-facing UI/design, forms, onboarding, auth/signup, pricing, upgrades, or conversion flows, it fail-closed audits **BOTH** `## UX Psychology Decisions` (`future-ux-psych`) AND `## Visual UI Craft Commitments` (`visual-ui-craft`): flagging missing `UX Psychology Decisions` (or missing `N/A` rationale) or planned dark patterns (confirmshaming dismiss labels, fake urgency countdowns, recurring-vs-one-time price unit mismatch, fabricated progress, pre-selected subscriptions, fictitious strikethroughs, unanchored `"Cheaper"` badges, hover-only essential tooltips), as well as missing `Visual UI Craft Commitments` or planned visual-craft regressions (fingernail left-accent borders on rounded cards/rows, AI-slop tells, box-soup KPIs, readable text overlaid on uncontrolled photos, uncontained icons over variable imagery, or `<4.5:1` small-label WCAG AA contrast) as `Worth fixing` (`IMPORTANT`), or `Blocking` (`CRITICAL`) for fingernails, deceptive pricing/dark-pattern claims, or WCAG AA contrast failures.
- It reviews strictly by reading the plan, product/brief/design sources, and cited code files (**zero spikes, zero builds or test runs**), so a plan that contains full function bodies is already too expensive to review (see `future-writing-plans`).
- On Turn 1 it reads the plan file (and any linked Point-of-View Brief, PRD, or Approved UI Design docs) in parallel, then batches code/caller verification reads (`5–10` files per turn, `400–800` lines per read, zero 1-file-per-turn micro-slices). If a pre-built `/tmp/subagent-context-<project>-<stream>.md` bundle is supplied and exceeds `750` lines, it reads all `## Read Chunk Index` windows in parallel on Turn 1.

**Do not steer it.** No suspicions, no "areas of concern", no "please check X". A reviewer
pointed at your worries inherits your blind spots, which defeats the point of dispatching a
fresh one. Do not summarise the plan for it either; let it form its own view. The agent
reports steering it detects.

If the reviewer will read a working tree shared with other sessions, add one line telling it
to investigate read-only and not to mutate git state. That is a safety constraint about the
checkout, not steering about the plan.

## Handling the findings

Relay every finding with its evidence, at the severity the reviewer assigned. **Never soften
a finding while relaying it, and never quietly drop one.**

- **Blocking** and **Worth fixing** — fix the plan before implementing.
- **Minor** — fix when trivial; otherwise surface it with the reviewer's evidence and let
  the author decide.
- A finding you believe is factually wrong gets explained to the author, with your evidence.
  Never argue one away silently.

Then **verify each fix against the plan diff yourself** and report the evidence per finding.
That verification is what replaces a second review — do not re-dispatch, and do not ask for
another round. Once the fixes are verified, implementation starts.

Reading the plan over yourself is not a substitute for the review itself. You wrote it; a
self-review is exactly what the fresh reviewer replaces.
