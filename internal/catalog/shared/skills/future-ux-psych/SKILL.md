---
name: future-ux-psych
description: Apply six practical in-product UX interaction psychology principles (Smart Defaults, Goal Gradient and Endowed Progress, Reciprocity and Value First, IKEA and Endowment pre-auth investment, Loss Aversion and Status Quo Bias, Contrast Effect and Anchoring) with strict ethical red lines during implementation planning, plan review, and /copy-edit audits. Use whenever designing, planning, reviewing, or auditing user-facing forms, onboarding flows, signup or auth walls, upgrade modals, retention prompts, pricing tables, or checkout add-ons.
author: Gerald Onyango
tags: [ux, psychology, design, planning, conversion]
---

# Future UX Psych — In-Product Interaction & Decision Psychology

## What good output looks like

- **For product engineers, designers, and reviewers:** every chosen principle maps to a specific UI step or component, names the exact baseline friction, specifies the concrete interaction or copy change (including state/persistence mechanics), and documents a substantive ethical check proving the pattern respects user autonomy.
- **The generic default to prevent:** dumping abstract psychology buzzwords ("reduce friction", "use anchoring") with no component-level spec, or blindly copying manipulative dark patterns (confirmshaming dismiss buttons, fabricated countdowns, or deceptive monthly-vs-one-time percentage anchors).
- **The detail a careless version misses:** verifying that the ethical red line still holds when a real user clicks Dismiss, inspects the total annualized cost, or checks whether a progress bar reflects work they actually did.

**Scope vs. [`marketing-psychology`](../marketing-psychology/SKILL.md):** `marketing-psychology` covers high-level positioning, messaging, and pricing strategy across 70+ broad mental models; `future-ux-psych` covers **concrete in-product UI interaction mechanics** (forms, onboarding, pre-auth walls, upgrade modals, cart add-ons) with visual before/after specs and enforceable ethical boundaries.

## Decision Tree: Which Principle Fits This Screen?

Walk the questions in order for each user-facing flow or screen in scope:

```text
Multi-field form, filter, booking, or setup screen with blank inputs?
  → 1. Smart Defaults

Multi-step onboarding, checklist, or profile completion starting at 0%?
  → 2. Goal Gradient & Endowed Progress

Tool, analyzer, calculator, or free utility gating output behind signup?
  → 3. Reciprocity & Value First

Cold signup wall (Email / Password / Sign Up) before the user creates anything?
  → 4. IKEA & Endowment Effects (Pre-Auth Investment)

Upgrade, retention, or renewal prompt where users reflexively tap "Maybe Later"?
  → 5. Loss Aversion & Status Quo Bias (subject to Ethical Red Lines below)

Standalone add-on, protection plan, or tier price shown in isolation?
  → 6. Contrast Effect & Anchoring (subject to Unit-Parity Red Line below)
```

A single flow with multiple distinct frictions may emit one row per matching principle; if a task is backend-only, internal, or a minor UI tweak with none of these six frictions, emit `N/A — <reason >=4 words>`.

## The 6 Principles at a Glance

| # | Principle | Core UI Mechanic | Primary Guardrail |
|---|---|---|---|
| 1 | **Smart Defaults** | Pre-fill the 80% choice (date, quantity, timezone, role) and pair with a live result count CTA on search/filter screens (`Search 12 Available Tables`), or an active outcome-driven submit CTA on configuration forms — never invent unbacked item counts. | Defaults must reflect genuine majority behavior and stay one-tap editable before submit; never pre-check paid add-ons, consent opt-ins, or safety-/alert-suppressing settings (e.g., muting incident alerts via Quiet Hours — default suppression toggles to off / `24/7 active` with one-tap opt-in). |
| 2 | **Goal Gradient & Endowed Progress** | Never start onboarding at `0%`. Reframe an already-completed step (account created, template picked, repo connected) as Step 1 (`20%` complete) to create real momentum. | Count only genuine completed user actions; never fabricate fake steps or unearned progress. |
| 3 | **Reciprocity & Value First** | Deliver a genuinely useful preview (score, top issues, passed checks) before asking for signup, then offer account creation to save or export the full breakdown. | Preview must be real and actionable — never blurred hostage output or empty teaser shells. |
| 4 | **IKEA & Endowment Effects** | Let visitors configure or build something of their own (profile card, workspace name, theme, first lesson) before the auth wall, shifting the CTA from `Sign Up` to `Continue` to save their work. | Persist pre-auth draft state cleanly (e.g., local storage or session draft) and allow clean exit without retention traps. |
| 5 | **Loss Aversion & Status Quo Bias** | Frame upgrade or retention prompts around concrete, verifiable stakes the user already owns (actual files over quota, real grace-period date) — verify the stated loss matches the exact policy-limited resource — instead of abstract feature lists. | Pair real stakes with a non-paid remediation action (`Export` / `Free up space`) and a neutral, respectful dismiss label; ban confirmshaming and fabricated urgency timers. |
| 6 | **Contrast Effect & Anchoring** | Place add-ons or upgrades inline beside the primary purchase or comparable cost-of-inaction rather than on an isolated pricing screen. | Compare strictly like-for-like billing units (annual vs. annual, total term vs. one-time) so total cost stays transparent. |

## Ethical Red Lines (Do / Don't Pairs)

Three real traps appear frequently in conversion teardowns (including the source examples). Enforce these lines every time:

### 1. Contrast Billing-Unit Parity
- **Don't:** Label a recurring `$49/mo` (`$588/yr`) protection add-on as `"Just 2.6%"` of a `$1,899` one-time laptop or `$1,899/yr` annual plan — comparing a monthly fee to an annual or one-time anchor hides a `12×` cost multiplier.
- **Do:** Normalize both numbers to matching billing periods (`"$588/yr — 31% of your $1,899/yr team plan ($49/mo)"` or `"$199 2-year plan — 10.5% of $1,899"`), or anchor `$49/mo` against a clear single-incident benchmark (`"vs. $399 out-of-warranty screen repair"`).
- **Invoice timing:** Distinguish annualized value comparison (`$588/yr — 31%`) from actual invoice timing in `Due today` (separate `$1,899/yr` + `$49/mo` recurring line vs. single `$2,487/yr` upfront charge).
- *What separates them:* Contextual anchoring helps users evaluate relative value; mixed billing periods deceive users about actual spend.

### 2. Loss Aversion Without Confirmshaming or Fake Urgency
- **Don't:** Use guilt-tripping dismiss labels (`"I'll risk it"`, `"No thanks, I prefer losing files"`, `"Yes, delete my files"`) or arbitrary countdown timers not backed by an actual account policy.
- **Do:** Verify the stated loss matches the exact policy-limited resource, surface real verifiable stakes (`"3 files over your 15 GB free quota will enter archive on May 14 at billing cycle close"`), and pair them with a non-paid remediation action (`"Export"` / `"Free up space"`) plus a neutral, respectful dismiss CTA (`"Keep free plan"` or `"Not now"`).
- *What separates them:* Honest loss framing informs users of real consequences; confirmshaming and fake timers manufacture anxiety and erode trust.

### 3. Real Endowed Progress vs. Fabricated Progress
- **Don't:** Pre-fill a progress bar with invented steps (`"Account initialized"`, `"AI warmed up"`) to show an artificial `25%` before the user has acted.
- **Do:** Count a real step the user genuinely completed (`Step 1 of 5: Account created — 20% complete`, or `Step 1 of 4: Repository selected`).
- *What separates them:* Counting real completed work honors the user's effort; fake progress signals manipulative UI.

## Dual-Phase Workflow Protocols

**Table hygiene:** Keep rejected draft quotes in `Before / Baseline` (or `Before / Friction`) and write only the shipped change in `Planned UX Change` / `After`.

### Phase A — Planning & Plan Review (`future-writing-plans` & `plan-review`)
When a plan touches user-facing forms, onboarding, auth/signup, pricing, upgrades, or conversion flows, include a `## UX Psychology Decisions` section before implementation:

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| `<screen or flow>` | `<1 of 6 canonical principles>` | `<current friction or blank state>` | `<concrete UI, copy, and state change>` | `<substantive >=4-word check verifying user autonomy and unit parity>` |

For non-UI, backend-only, or pure-refactor plans, include:
`N/A — <reason (>=4 words explaining why no user-facing flow is affected)>`

During `plan-review`, flag missing `## UX Psychology Decisions` on user-facing conversion/onboarding/pricing plans or any planned dark pattern (confirmshaming, fake urgency, unit mismatch, fabricated progress) before code is written.

### Phase B — `/copy-edit` Audits (Lens 3)
When invoked from [`../copy-edit/SKILL.md`](../copy-edit/SKILL.md), run Lens 3 alongside Copywriting (Lens 1) and Marketing Psychology (Lens 2) and emit `## 4. UX Interaction & Decision Psychology Suggestions` with sequential IDs (`U1`, `U2`, ...), `Location / Flow Step`, `UX Principle`, `Before / Friction`, `After / Suggested Change`, and a substantive `Ethical Check` column.
- **Lens 2 vs. Lens 3 de-duplication:** Assign concrete form defaults, endowed progress, pre-auth walls, upgrade dark patterns, and add-on unit parity exclusively to Lens 3 (`U1..UN`), spending Lens 2 (`P1..PN`) on complementary buyer/positioning gaps (Social Proof, Authority/Security trust, Jobs to Be Done, Pricing Tier Strategy, Risk Reversal, Switching Costs).
- **No cross-lens conflicts:** Never issue conflicting UI recommendations for the same field across `P` and `U` rows.

### Deterministic Self-Check
Whenever shell access is available, run the bundled validator against your plan or `/copy-edit` report and fix every reported issue before finalizing:

```bash
python3 scripts/check_ux_psych.py --mode plan <plan-file>
python3 scripts/check_ux_psych.py --mode copy-edit <report-file>
```

## Bundled References (Read On Demand)

- [references/principles-and-examples.md](references/principles-and-examples.md) — Read when designing or auditing specific UI screens to inspect all 6 principles, research grounding, concrete UI implementation mechanics, ethical corrections, and all 12 before/after screenshots (`assets/01-smart-defaults-before.png` through `assets/06-contrast-effect-after.png`).
- [references/worked-examples.md](references/worked-examples.md) — Read when formatting a complete Plan `## UX Psychology Decisions` table or `/copy-edit` Section 4 output that passes `scripts/check_ux_psych.py`.

---

Adapted from uxpeak, "The UX Psychology Behind Apps People Can't Stop Using", YouTube, 2026 — https://youtu.be/2TlIg3VokY8
