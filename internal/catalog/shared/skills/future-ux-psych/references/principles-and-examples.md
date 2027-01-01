# UX Interaction Psychology — Core Principles #1–#6, Visual Before/Afters & Implementation Specs

Use this reference when designing or auditing forms, onboarding checklists, value gates, pre-auth walls, upgrade modals, or add-on pricing. For trial safety nets, pre-action impact previews, actionable empty states, and control-task-fit matrices, read [extended-principles.md](extended-principles.md).

---

## 1. Smart Defaults (Decision Fatigue & Default Bias)

**Research grounding:** Choice overload reduces action (in Iyengar & Lepper's jam study, 24 flavors converted at 3% vs. 6 flavors at 30%). In digital products, roughly 70–90% of users keep sensible defaults because defaults read as an implicit recommendation ("this is what most people pick").

**Interaction shift:** Move the user's cognitive job from *"fill five blank inputs from scratch"* to *"scan a valid pre-filled state and adjust only what differs."*

### Before vs. After

| Before (Blank Form Friction) | After (Smart Defaults + Live Result Count) |
|---|---|
| ![Smart Defaults Before](../assets/01-smart-defaults-before.png) | ![Smart Defaults After](../assets/01-smart-defaults-after.png) |

- **What changed:** Five empty inputs (`Select date`, `Select time`, `Number of guests`, `Choose preference`, `Select occasion`) with a disabled-looking `Search Available Tables` CTA became pre-selected majority choices (`Tomorrow, Fri 25 Mar`, `7:00` marked `POPULAR TIMES`, `2` guests with `- / +` stepper, `Indoor` seating selected) and an active CTA showing live inventory (`Search 12 Available Tables`).
- **Engineering checklist:**
  - Compute defaults from telemetry or locale/timezone (`Intl.DateTimeFormat().resolvedOptions().timeZone`, next evening slot, `guests = 2`).
  - Expose `<=5` options directly as scannable segmented chips or `1 / 2 / 3 / 4+` pills (or 3–4 common presets plus an explicit `"Other"` reveal) instead of hiding short lists inside dropdowns.
  - Consolidate multi-facet filters into a **single scrollable filter sheet** with a sticky live-count CTA (`Show 24 results`) rather than nested sub-pages or accordion drills.
  - Match control to task: use **direct numeric inputs** for frequent exact logging (amounts, weights, quantities) and reserve **sliders (with keyboard/numeric fallback)** for one-time exploratory setup ranges.
  - Keep currency selection as an **inline currency chip** inside the amount field (e.g., `£250.32 [GBP]`) rather than a separate form row.
  - Apply **optional derived-constraint mapping** where a user's high-level intent (e.g., `"Vegetarian"` or `"Solo trip"`) pre-applies sensible downstream filters while remaining visibly editable and clearable.
  - Pair defaults with a live result count CTA on search/filter screens, or an active outcome-driven submit CTA on configuration forms — never invent unbacked item counts.
- **Ethical boundary:** Never pre-select paid upgrades, recurring billing (`Subscribe & Save`), marketing/privacy opt-ins, or safety-/alert-suppressing settings (e.g., muting incident alerts via Quiet Hours — default suppression toggles to off / `24/7 active` with one-tap opt-in). Smart defaults must serve the user's primary intent.

---

## 2. Goal Gradient & Endowed Progress

**Research grounding:** In Nunes & Drèze's car wash loyalty study, customers given a 10-stamp card with 2 stamps already filled completed the remaining 8 washes at nearly double the rate of customers given an empty 8-stamp card. People accelerate as they perceive themselves closer to a finish line.

**Interaction shift:** Never open an onboarding or profile setup flow at `0%`. Reframe a genuine step the user already completed (such as creating an account, confirming email, or selecting a workspace template) as Step 1.

### Before vs. After

| Before (`0% Complete` Cold Start) | After (`20%` Endowed Progress) |
|---|---|
| ![Goal Gradient Before](../assets/02-goal-gradient-before.png) | ![Goal Gradient After](../assets/02-goal-gradient-after.png) |

- **What changed:** `Let's get started` with `0% Complete` and five hollow circles became `You're doing great!` with `20%` progress, a filled bar segment, and Step 1 (`Sign up`) checked off beside `Profile` (active), `Photo`, `Verify`, and `Done`.
- **Engineering checklist:**
  - Model onboarding state with explicit step completion records (`completedSteps: ['signup']`) so the initial bar width (`completed / total`) is derived from real state.
  - Label every step concisely so users see both what is done and how few steps remain.
  - Keep the same actual input fields; do not add extra steps merely to inflate the denominator.
- **Ethical boundary:** Count only real actions the user genuinely took. Never invent fake steps ("Profile initialized", "System ready") to fabricate unearned progress.

---

## 3. Reciprocity & Value First

**Research grounding:** Robert Cialdini identified reciprocity as a primary driver of human compliance — delivering genuine unconditioned value first creates trust and a natural willingness to engage further (mirroring free trials, live sandboxes, and instant previews).

**Interaction shift:** Never hold computed results or core product clarity hostage behind an immediate signup modal or teaser banner. Deliver actionable value and real product previews upfront, then invite account creation to save, track, or unlock the full breakdown.

### Before vs. After

| Before (Blurred Hostage Gate) | After (Real Value Preview + Save CTA) |
|---|---|
| ![Reciprocity Before](../assets/03-reciprocity-before.png) | ![Reciprocity After](../assets/03-reciprocity-after.png) |

- **What changed:** A blurred SEO scan blocked by `Sign up to unlock` + Email/Password form became an unlocked `Your SEO Report` showing `Overall SEO Score 72/100`, `3 Critical Issues` with specific descriptions, `5 Warnings`, and `8 Passed` checks, followed by an honest bottom prompt: `Want the full 50-page report? Save My Report — Free`.
- **Engineering checklist:**
  - Run anonymous/unauthenticated scan endpoints with rate limiting and return a genuinely useful summary payload (score + top 3 concrete findings + pass count) without requiring an account.
  - Persist the anonymous report ID in a short-lived token so clicking `Save My Report` attaches the already-computed report to the newly created account without re-running the scan.
  - Close the imagination gap with **real interior previews** (actual report pages, workspace templates, or product cross-sections) instead of blurred overlays or abstract illustrations.
  - Open catalogs and content apps on a **curated immediate content slice** (real browsable items or sample projects) rather than an oversized promotional teaser banner.
  - Render **inline or focus/tap-accessible sensory descriptors** (e.g., texture, fit, latency, or format cues right on the card) — never bury essential product descriptors in hover-only tooltips that vanish on touch and keyboard navigation.
- **Ethical boundary:** The free preview must deliver real standalone utility, not fake diagnostic numbers, hover-only hidden specs, or a single blurred line masquerading as a report.

---

## 4. IKEA & Endowment Effects (Pre-Auth Investment)

**Research grounding:** Users place higher value on artifacts they helped configure or create (the IKEA effect) and resist abandoning things that already feel like theirs (the endowment effect).

**Interaction shift:** Move lightweight personalization or creation *before* the cold `Email / Password / Sign Up` screen. When the auth prompt appears after 60–120 seconds of real setup, the primary action shifts from `Sign Up` to `Continue` (to save what the user already built).

### Before vs. After

| Before (Cold Auth Wall) | After (Pre-Auth Creation + Continue) |
|---|---|
| ![IKEA Endowment Before](../assets/04-ikea-endowment-before.png) | ![IKEA Endowment After](../assets/04-ikea-endowment-after.png) |

- **What changed:** A cold `Create Your Workspace` email/password form with zero user context became `Step 2 of 3 — Design Your Profile`, letting the visitor live-preview their name (`Sarah Johnson`), title (`Product Designer`), color palette, and card style (`Soft / Dark / Minimal`) before tapping `Continue to sign up`.
- **Engineering checklist:**
  - Store pre-auth configuration state in `localStorage` / `sessionStorage` (or an anonymous draft record) and hydrate it cleanly across OAuth/email redirects so user work is never lost at signup.
  - **Keep the user's prior choice pinned visibly** during multi-step selection (e.g., sticky summary chip showing selected workspace name, plan, or design style) so endowment compounds without memory load.
  - Keep pre-auth steps lightweight (3–4 high-signal choices with instant live preview) so investment feels rewarding rather than tedious.
- **Ethical boundary:** Make it obvious that an account is needed to save/publish (e.g., `Continue to sign up`), never trap users in a multi-minute wizard only to spring an unexpected paywall, and allow clean abandonment without nagging dialogs.

---

## 5. Loss Aversion & Status Quo Bias

**Research grounding:** Daniel Kahneman and Amos Tversky demonstrated that losses weigh roughly twice as heavily as equivalent gains. Status quo bias reinforces this: users are strongly motivated to protect assets or workflows they already have, whereas abstract gain pitches (`Upgrade to Premium` / `Maybe Later`) carry low urgency.

**Interaction shift:** Replace generic feature-list upgrade modals with concrete, verifiable stakes tied to the user's real account state.

### Before vs. After (With Mandatory Ethical Correction)

| Before (Generic Pitch + Weak Escape Hatch) | Raw Pattern (Shows Stakes — **Contains Confirmshaming Trap**) |
|---|---|
| ![Loss Aversion Before](../assets/05-loss-aversion-before.png) | ![Loss Aversion After](../assets/05-loss-aversion-after.png) |

- **What works in the After screen:** Instead of listing abstract benefits (`100GB of storage`, `Priority file sync`), it surfaces concrete, user-specific reality (`Storage is full`, specific filenames `Project_Proposal.pdf`, `Design_Mockups.fig`, `Total: 2.8 GB`).
- **CRITICAL ETHICAL CORRECTION — Do NOT copy `"I'll Risk It"` or fabricate `"In 3 days"`:**
  - The raw After screenshot includes `"I'll Risk It"` as the dismiss button — a textbook **confirmshaming dark pattern** that shames users for declining an upsell.
  - **Required ethical implementation:**
    1. Only show a deadline (`in 14 days`, `on May 14`) when backed by a **real, verifiable account policy** (actual quota grace period or billing cycle close). Never invent a countdown timer.
    2. Pair real stakes with a **neutral, respectful dismiss button** (`"Keep free plan"`, `"Manage storage"`, or `"Not now"`), plus a clear non-paid remediation path (e.g., `"Export"` / `"Free up space"`).

---

## 6. Contrast Effect & Anchoring

**Research grounding:** Humans evaluate prices relatively rather than in isolation. The number processed immediately beforehand acts as a cognitive ruler (anchoring) that shapes perceived value.

**Interaction shift:** Avoid displaying an add-on, subscription option, or bundle alone where users judge cost in a vacuum; present comparisons inline beside the primary purchase or comparable risk benchmark with transparent upfront totals.

### Before vs. After (With Mandatory Unit-Parity & Pricing Corrections)

| Before (Isolated Add-On Screen) | Raw Pattern (Inline Anchor — **Contains Billing-Unit Trap**) |
|---|---|
| ![Contrast Effect Before](../assets/06-contrast-effect-before.png) | ![Contrast Effect After](../assets/06-contrast-effect-after.png) |

- **What works in the After screen:** Moving protection from an isolated full-screen interstitial (`$49.99/month`) directly into `Order Review` beneath the `$1,899 MacBook Pro 14"` gives the user immediate context on *what* is being protected at the exact moment of decision.
- **Additional clean contrast patterns:**
  - **Side-by-side One-Time vs. Subscribe cards:** Place One-Time purchase and Subscribe options side-by-side with identical unit breakdowns so buyers can compare cadence cleanly — **always default to One-Time or unselected**, never pre-selecting `Subscribe & Save`.
  - **Progressive one-time bundles:** When presenting multi-unit or multi-month bundles (e.g., 1-pack vs. 3-pack), display both per-unit price and the bold upfront **`Due today`** total so the buyer immediately sees total out-of-pocket spend.
- **CRITICAL ETHICAL CORRECTIONS:**
  1. **Strict billing-unit parity:** In the raw After screenshot, `$49 / $1,899 = 2.58%` compares a **recurring monthly charge** (`$588/yr`, or `$1,176` over 2 years = `61.9%` of the laptop!) against a **one-time hardware price** (`12×` yearly distortion). Match billing units strictly like-for-like:
     - One-time vs. one-time/fixed term: `"$199 for 2 years — 10.5% of your $1,899 laptop"`
     - Annual vs. annual: `"$588/yr ($49/mo) — 31% of your $1,899/yr team plan"`
     - Monthly vs. real incident cost: `"$49/mo (cancel anytime) — covers $399 accidental screen repairs"`
     - Distinguish annualized value comparison (`$588/yr — 31%`) from actual invoice timing in `Due today` (separate `$1,899/yr` + `$49/mo` recurring line vs. single `$2,487/yr` upfront charge).
  2. **No fictitious strikethrough reference prices:** Never invent inflated crossed-out anchor prices (`$99` struck through to `$49`) unless grounded in verifiable prior, regular, or documented 30-day historical list pricing.
  3. **No unanchored `"Cheaper"` badges:** Never slap a bare `"Cheaper"` pill on a tier or bundle without disclosing the exact comparative baseline (e.g., `"20% less than monthly billing"` or `"Lowest per-unit price vs. single pack"`).
