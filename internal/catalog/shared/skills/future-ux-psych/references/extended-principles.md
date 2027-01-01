# UX Interaction Psychology — Extended Principles #7–#9, Visual Before/Afters & Control-Task Fit

Use this reference when designing or auditing free-trial paywalls, money transfers, checkout totals, zero-data screens, adaptive dashboards, or complex form/filter controls. For Principles #1–#6, read [principles-and-examples.md](principles-and-examples.md).

---

## 7. Proactive Trial & Commitment Safety Net

**Research grounding:** Prospect theory and ambiguity aversion show that users avoid free trials not because they dislike the product, but because they fear forgetting to cancel and absorbing a surprise charge. Making future billing milestones explicit reduces perceived risk far more effectively than louder promotional headlines.

**Interaction shift:** Replace generic promotional paywall copy (`"Get access to 1000+ futuristic and fun games"`) with an explicit chronological safety net showing what happens today, when a reminder fires, and the exact calendar date the first charge occurs.

### Before vs. After

| Before (Vague Promo Paywall) | After (3-Step Trial Timeline + Quantified Effort) |
|---|---|
| ![Trial Safety Net Before](../assets/07-trial-safety-net-before.png) | ![Trial Safety Net After](../assets/07-trial-safety-net-after.png) |

- **What changed:** A vague feature-promo headline (`"Get access to 1000+ futuristic and fun games"`, which lists `"$19 per month"` prominently but omits any trial timeline, reminder commitment, or conversion date) became `"How your free trial works"` featuring a vertical 3-step timeline (`Today` — instant access, `Day 5` — reminder sent before billing, `Day 7` — `"Your first charge of $19/mo begins on 03 Mar 2026. Cancel anytime before"`), paired with `"Start my free trial now"` and a quantified effort cue (`"Start in 2 taps, cancel anytime."`) directly beneath the CTA.
- **Engineering checklist:**
  - Compute the exact reminder date and first-charge date from the user's locale and server billing clock (`Today / Day 5 reminder / Day 7 charge` on `03 Mar 2026`) — never hardcode static strings that drift from the billing system.
  - Pair the primary CTA with a quantified effort cue (`"Start in 2 taps, cancel anytime."`), and when omitting a full timeline, place the specific inline risk-reversal deadline directly beneath the CTA (`"Free cancellation before 03 Mar 2026"`).
  - Surface the post-trial recurring charge and cadence clearly above the fold beside the timeline so no price is hidden behind scroll or fine print.
  - Wire the promised Day-5 reminder to a real scheduled notification/email job with a direct one-click link to billing settings.
- **Ethical boundary:** The reminder **must genuinely fire** on the stated day, cancellation **must be self-serve** in the same channel without forcing phone calls or support tickets, and the recurring charge must stay legible above the fold at `>=4.5:1` contrast.

---

## 8. Pre-Action Impact Preview & Evaluative Ease

**Research grounding:** Mental arithmetic and identity verification are high-error cognitive loads under financial or irreversible stakes. Evaluative ease removes guesswork by pre-computing the post-action state and anchoring entities visually so users recognize rather than recall.

**Interaction shift:** Move users from *"verify raw account numbers and subtract totals in your head"* to *"confirm the exact post-action balance, explicit `From → To` direction, full calculated total inside the CTA, and recognizable recipient identity."*

### Before vs. After

| Before (Uncomputed Raw Transfer Form) | After (Live Balance Preview + Explicit `From → To` + Recognition Anchors) |
|---|---|
| ![Pre-Action Impact Preview Before](../assets/08-pre-action-preview-before.png) | ![Pre-Action Impact Preview After](../assets/08-pre-action-preview-after.png) |

- **What changed:** A plain `"Transfer money"` screen showing only the `£250.32` amount and inline `[GBP]` currency chip — with no source/recipient account fields or balance preview — adds explicit `From Personal account` and `To Jenny Spenser 124543167 12-23-32` cards with photo avatars (visual entity recognition anchors) and a live computed post-action readout (`"Your new balance £778.41"`) updating before confirmation.
- **Engineering checklist:**
  - **Live computed post-action state:** Calculate and render the post-action outcome inline as inputs change (`"Your new balance £778.41"`, `"Seats after change: 14 of 15"`, `"Storage after archive: 8.2 GB / 15 GB"`).
  - **Explicit `From → To` switcher:** Show source and destination cards with a directional cue and clear swap/change affordance so users never send funds or move resources in reverse.
  - **Full calculated total inside the CTA:** On bookings, checkouts, and transfers, place the real all-in amount directly inside the action button (`"Reserve · €445 total"`, `"Send £250.32 now"`).
  - **Single clear point-estimate prices:** When total cost is predictable, show a single clear point estimate rather than wide ranges (`"$40–$120"`) that trigger ceiling anchoring and uncertainty.
  - **Visual entity recognition anchors:** Pair entity names with a real photo, verified brand logo, or muted monogram avatar plus a formatted or masked identifier (e.g., `Jenny Spenser · 124543167 · 12-23-32` or `•••• 3167`) so users spot wrong recipients instantly.
- **Ethical boundary:** Pre-action previews must include **real fees, taxes, and FX spread** — never show an artificially clean balance or CTA total only to tack on mandatory surcharges on the final receipt. Label genuinely variable estimates (`"Est."`) explicitly and disclose what can change them.

---

## 9. Actionable Empty States & Lifecycle Density

**Research grounding:** Blank screens trigger decision paralysis ("what am I supposed to do here?") while overly dense first-run dashboards overwhelm new users. Progressive lifecycle density matches UI complexity to earned user context while keeping spatial landmarks predictable.

**Interaction shift:** Replace dead-end status notices (`"You have no projects!"`) with an outcome-focused prompt, 2–3 concrete next steps, and one clear primary CTA — then adapt home-screen density gracefully from first run to power usage.

### Before vs. After

| Before (Dead-End Zero State) | After (Outcome Headline + Next Steps + Primary CTA) |
|---|---|
| ![Actionable Empty State Before](../assets/09-actionable-empty-state-before.png) | ![Actionable Empty State After](../assets/09-actionable-empty-state-after.png) |

- **What changed:** A scolding dead-end message (`"You have no projects!"`) with no guidance became `"Start managing your projects and stay organised."`, paired with 2 concrete next-step rows explaining what happens next and a single primary CTA (`"Create new project"`).
- **Engineering checklist:**
  - **Actionable zero states:** Structure every empty view with (1) a calm, outcome-oriented headline (never scolding `"You have no X!"`), (2) 2–3 concrete next steps or starter templates, and (3) **one** primary CTA (`"Create new project"`).
  - **Curated content slice on open:** For discovery, docs, or marketplace surfaces, open directly on a curated slice of real items instead of a blank search box or oversized promotional banner.
  - **Zero-query search recents:** When a user focuses an empty search input, display their recent queries or common starter filters with an explicit **1-tap clear** control.
  - **3-tier adaptive home (`New → Repeat → Power`):**
    - *New (0 items):* Actionable empty state + starter templates / sample data toggle.
    - *Repeat (1–10 items):* Recent activity + quick resume cards + primary create action.
    - *Power (10+ items):* Compact tabular/list density, saved filters, keyboard shortcuts, and bulk actions.
- **Ethical boundary:** Keep top-level navigation landmarks, sidebar structure, and primary create positions **stable across all three lifecycle tiers** so returning users never lose muscle memory. Never auto-inject fake user data without clearly labeling it as removable sample data.

---

## Control-Task-Fit Matrix & Derived-Constraint Mapping

Choosing the wrong input control creates mechanical friction even when defaults are smart. Use this matrix when planning forms, filters, and setup screens:

| Task / Input Scenario | Recommended Control | Avoid | Notes |
|---|---|---|---|
| **Frequent exact logging** (money transfers, quantities, dosages, hours) | **Direct numeric input** (`inputmode="decimal"`, inline currency/unit chip) | Sliders, rotary/arc dials, multi-step incrementers | Precision beats playfulness on repeat tasks; keep unit chip inside the input. |
| **One-time exploratory setup** (budget range, radius, alert threshold) | **Slider paired with direct keyboard/numeric fallback** | Slider-only or swipe-only arc dial with no text/keyboard entry | Always allow typing exact bounds and full arrow-key control. |
| **Small closed option set (`<=5` items)** (guest count, seating, frequency) | **Exposed segmented chips / `1 / 2 / 3 / 4+` pills** (or 3 presets + `"Other"`) | Native select dropdown hiding options behind a click | Eliminates blind tapping and reveals the full choice space at a glance. |
| **Large option set (`>5` items)** (countries, timezones, tags) | **Searchable combobox / picker** with detected default pre-selected | Wall of 20+ exposed pills or unsearchable long dropdown | Show recent/suggested picks at the top of the list. |
| **Multi-facet filtering** (price, dates, category, rating) | **Single scrollable filter sheet** with sticky live-count CTA (`Show 24 results`) | Nested sub-screens, multi-tab filter modals, or hidden Apply buttons | One scroll surface preserves context across facets and shows live match count. |
| **Intent-driven presets** (dietary goal, trip type, role template) | **Optional derived-constraint mapping** (preset populates visible downstream filters) | Silent hidden filtering or uneditable black-box bundles | Show which filters the preset activated as removable chips so users stay in control. |
