---
name: future-ux-psych
description: Apply nine practical in-product UX interaction psychology principles (Smart Defaults, Goal Gradient and Endowed Progress, Reciprocity and Value First, IKEA and Endowment pre-auth investment, Loss Aversion and Status Quo Bias, Contrast Effect and Anchoring, Proactive Trial and Commitment Safety Net, Pre-Action Impact Preview and Evaluative Ease, Actionable Empty States and Lifecycle Density) with strict ethical red lines during implementation planning, plan review, and /copy-edit audits. Use whenever designing, planning, reviewing, or auditing user-facing forms, onboarding, signup walls, trials, transfers, pricing, empty states, or upgrade flows.
author: Gerald Onyango
tags: [ux, psychology, design, planning, conversion]
---

# Future UX Psych — In-Product Interaction & Decision Psychology

## What good output looks like

- **For engineers, designers, and reviewers:** every principle maps to a specific UI step/component, names baseline friction, specifies the interaction, state, and copy change, and documents a substantive ethical check proving user autonomy.
- **Generic default to prevent:** dumping abstract buzzwords ("reduce friction", "use anchoring") without a component spec, or copying dark patterns (confirmshaming, fake timers, pre-selected subscriptions, fictitious strikethroughs, mixed billing-unit anchors).
- **Detail a careless version misses:** verifying the ethical red line holds when a real user clicks Dismiss, checks total annualized spend, tests keyboard/touch access, or opens an empty workspace.

**Scope vs. [`marketing-psychology`](../marketing-psychology/SKILL.md):** `marketing-psychology` covers positioning and pricing strategy across 70+ broad mental models; `future-ux-psych` covers **concrete in-product UI interaction mechanics** with visual before/after specs and enforceable ethical boundaries.

## Decision Tree: Which Principle Fits This Screen?

Walk the questions in order for each user-facing flow or screen in scope:

```text
Multi-field form, filter, booking, or setup screen with blank inputs or hidden controls?
  → 1. Smart Defaults

Multi-step onboarding, checklist, or profile completion starting at 0%?
  → 2. Goal Gradient & Endowed Progress

Tool, analyzer, catalog, or free utility gating output or previews behind signup/clicks?
  → 3. Reciprocity & Value First

Cold signup wall (Email / Password / Sign Up) before the user creates anything?
  → 4. IKEA & Endowment Effects (Pre-Auth Investment)

Upgrade, retention, or renewal prompt where users reflexively tap "Maybe Later"?
  → 5. Loss Aversion & Status Quo Bias (subject to Ethical Red Lines below)

Standalone add-on, subscription toggle, bundle, or tier price shown in isolation?
  → 6. Contrast Effect & Anchoring (subject to Ethical Red Lines below)

Free trial, paywall, or subscription commitment triggering hidden-charge fear?
  → 7. Proactive Trial & Commitment Safety Net

Transfer, checkout, booking, or destructive action with uncomputed final impact?
  → 8. Pre-Action Impact Preview & Evaluative Ease

Blank first-run screen, empty search, or static dashboard across user lifecycle stages?
  → 9. Actionable Empty States & Lifecycle Density
```

Emit one row per matching friction; if a task is backend-only, internal, or a minor UI tweak with none of these nine frictions, emit `N/A — <reason >=4 words>`.

## The 9 Principles at a Glance

| # | Principle | Core UI Mechanic | Primary Guardrail |
|---|---|---|---|
| 1 | **Smart Defaults** | Pre-fill the 80% choice; expose `<=5` chips/`N+` or presets + `"Other"`; use a single scrollable filter sheet, direct numeric inputs for frequent exact logging vs. sliders + keyboard fallback for one-time setup, inline currency chip, and optional derived-constraint mapping. Pair with a live result count CTA on search/filter screens or active outcome CTA on config forms. | Reflect genuine majority behavior and keep every default one-tap editable; never pre-select paid add-ons, recurring `Subscribe & Save`, consent opt-ins, or alert-suppressing settings. |
| 2 | **Goal Gradient & Endowed Progress** | Start onboarding from a real completed step (`20%` complete — e.g., account created, repo connected) instead of `0%`. | Count only genuine completed user actions; never fabricate fake steps or unearned progress. |
| 3 | **Reciprocity & Value First** | Deliver a real actionable preview and real interior previews before signup; open on a curated immediate content slice instead of teaser banners; show inline/focus-accessible sensory descriptors. | Preview must be genuinely useful — never blurred hostage output, empty teaser shells, or hover-only essential details. |
| 4 | **IKEA & Endowment Effects** | Move lightweight creation ahead of auth, keep the user's prior choice pinned visibly during selection, persist draft state cleanly, and shift CTA from `Sign Up` to `Continue`. | Clearly label that an account saves work; allow clean exit without unexpected paywalls or retention traps. |
| 5 | **Loss Aversion & Status Quo Bias** | Frame upgrade or retention prompts around concrete, verifiable policy stakes the user already owns instead of abstract feature lists. | Pair real stakes with a non-paid export/remediation path and neutral dismiss label; ban confirmshaming and fake timers. |
| 6 | **Contrast Effect & Anchoring** | Place add-ons inline beside the primary purchase; show side-by-side One-Time vs. Subscribe cards (One-Time/unselected default) and progressive one-time bundles showing upfront `Due today`. | Enforce strict like-for-like billing unit parity; ban fictitious strikethrough reference prices and unanchored `"Cheaper"` badges. |
| 7 | **Proactive Trial & Commitment Safety Net** | Show a `"How your free trial works"` 3-step `Today / Day 5 reminder / Day 7 charge` timeline, quantified effort (`"Start in 2 taps"`), and specific inline risk-reversal deadline under CTA (`"Free cancellation before Mar 26"`). | Reminder must genuinely fire, cancellation must be self-serve, and recurring post-trial charge must sit above the fold. |
| 8 | **Pre-Action Impact Preview & Evaluative Ease** | Show live computed post-action state (`"New balance: £778.41"`), explicit `From → To` switcher, full calculated total inside CTA (`"Reserve · €445 total"`), single point-estimate prices when predictable, and visual entity recognition anchors (photo/logo/muted monogram + masked ID). | Include real fees and FX spread; label variable costs `"Est."`; never hide mandatory surcharges until final confirm. |
| 9 | **Actionable Empty States & Lifecycle Density** | Open zero states with an outcome headline, 2–3 concrete next steps, and 1 primary CTA; show a curated content slice on open, zero-query search recents with 1-tap clear, and 3-tier adaptive home (`New → Repeat → Power`). | Keep core navigation landmarks stable across lifecycle tiers so muscle memory never breaks as density increases. |

## Ethical Red Lines (6 Non-Negotiable Traps)

1. **Contrast Billing-Unit Parity:** Never label a monthly fee (`$49/mo`) as `"Just 2.6%"` of a `$1,899` one-time or annual price (`12×` distortion). Normalize to matching units (`"$588/yr — 31% of $1,899/yr ($49/mo)"`) and separate annualized comparison from actual `Due today` invoice timing.
2. **Loss Aversion Without Confirmshaming or Fake Urgency:** Ban guilt-tripping dismisses (`"I'll risk it"`, `"Yes, delete my files"`) and arbitrary countdowns. Ground deadlines in real account policy, add non-paid remediation (`Export` / `Free up space`), and use neutral dismiss labels (`Keep free plan`).
3. **Real Endowed Progress vs. Fabricated Progress:** Never invent unearned steps (`"Account initialized"`). Count only real completed actions (`Step 1 of 5: Account created — 20%`).
4. **No Pre-Selected Subscriptions / Default-Off Recurring Billing:** Never pre-select `Subscribe & Save`, auto-renew add-ons, or paid tiers. Default side-by-side cards to One-Time or unselected so recurring consent is explicit.
5. **No Fictitious Strikethroughs or Unanchored `"Cheaper"` Badges:** Only show strikethrough prices backed by verifiable prior/regular price provenance, and never show bare `"Cheaper"` badges without a disclosed comparative baseline.
6. **No Hover-Only Essential Info & Maintain `>=4.5:1` Text Contrast:** Never trap essential pricing, sensory, or policy details inside hover-only tooltips; expose them inline or via focus/tap disclosure, keeping normal text `>=4.5:1` WCAG AA (`>=3:1` for large text or non-text UI components only).

## Dual-Phase Workflow Protocols

**Table hygiene:** Keep rejected draft quotes in `Before / Baseline` (or `Before / Friction`) and write only the shipped change in `Planned UX Change` / `After`.

### Phase A — Design Work, Planning & Plan Review (`huashu-design`, `ui-design`, `future-writing-plans`, `plan-review`)
Apply this skill alongside [../visual-ui-craft/SKILL.md](../visual-ui-craft/SKILL.md) on every design pass (including all 3 `huashu-design` / `ui-design` directions and prototypes) and whenever a plan touches user-facing forms, onboarding, auth/signup, trials, transfers, pricing, empty states, upgrades, or conversion flows; in plans, include `## UX Psychology Decisions` before implementation:

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| `<screen or flow>` | `<1 of 9 canonical principles>` | `<current friction or blank state>` | `<concrete UI, copy, and state change>` | `<substantive >=4-word check verifying user autonomy and unit parity>` |

Non-UI or pure-refactor plans emit: `N/A — <reason (>=4 words explaining why no user-facing flow is affected)>`. During `plan-review`, flag missing `## UX Psychology Decisions` or any planned dark pattern above before code is written.

### Phase B — `/copy-edit` Audits (Lens 3)
When invoked from [`../copy-edit/SKILL.md`](../copy-edit/SKILL.md), emit `## 4. UX Interaction & Decision Psychology Suggestions` with sequential IDs (`U1`, `U2`, ...), `Location / Flow Step`, `UX Principle`, `Before / Friction`, `After / Suggested Change`, and substantive `Ethical Check`. Assign concrete UI interaction mechanics to Lens 3 (`U1..UN`) and complementary buyer/positioning gaps to Lens 2 (`P1..PN`) with zero conflicting advice on the same field.

### Deterministic Self-Check
Run the bundled validator against every plan or `/copy-edit` report and fix all reported issues:

```bash
python3 scripts/check_ux_psych.py --mode plan <plan-file>
python3 scripts/check_ux_psych.py --mode copy-edit <report-file>
```

## Bundled References (Read On Demand)

- [references/principles-and-examples.md](references/principles-and-examples.md) — Read when designing/auditing forms, onboarding, value gates, pre-auth walls, upgrade modals, or add-on pricing (Principles #1–#6 + 12 screenshots `01`–`06`).
- [references/extended-principles.md](references/extended-principles.md) — Read when designing/auditing trial paywalls, transfers/checkouts, empty states, adaptive dashboards, or input control fit (Principles #7–#9 + 6 screenshots `07`–`09` + control-task-fit matrix).
- [references/worked-examples.md](references/worked-examples.md) — Read when formatting a Plan `## UX Psychology Decisions` table or `/copy-edit` Section 4 output validated by `scripts/check_ux_psych.py`.

For visual hierarchy, typography, contrast, and anti-slop UI craft checks, use sibling skill [../visual-ui-craft/SKILL.md](../visual-ui-craft/SKILL.md).

---

Adapted from uxpeak, "The UX Psychology Behind Apps People Can't Stop Using", YouTube, 2026 — https://youtu.be/2TlIg3VokY8, plus the audited 2024–2026 uxpeak UI teardown series.
