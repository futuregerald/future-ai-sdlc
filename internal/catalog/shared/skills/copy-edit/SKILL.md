---
name: copy-edit
description: Optional on-demand slash command (/copy-edit) that audits a page, UI, flow, or document using copywriting, marketing-psychology, and future-ux-psych (in-product UX interaction psychology) and generates a structured report with concrete copy rewrites, behavioral-science suggestions, and ethical UI interaction fixes. Use when the user invokes /copy-edit or asks for a combined copy edit, marketing psychology, and UX interaction psychology review report.
tags: [marketing, copywriting, psychology, ux, review, report]
---

# Copy Edit, Marketing Psychology & UX Interaction Report (`/copy-edit`)

Run a combined **Conversion Copywriting + Marketing Psychology + In-Product UX Interaction Psychology** audit on a page, UI, onboarding flow, pricing table, feature, or document, and output a structured **suggestions report** (never mutate the source files automatically unless the user asks you to apply specific items afterward).

This skill is **optional** (not a mandatory lifecycle gate).

## Steps

1. **Load context and the target work:**
   - Read the target files, UI components, copy deck, or URL/screenshots provided by the user.
   - Check for an existing point-of-view brief at `docs/point-of-view/<slug>.md` or `~/.claude/point-of-view/<slug>.md` (plus `PRODUCT.md` / `DESIGN.md` if present) so every suggestion stays anchored to who the work is for, what they care about, and the generic default to avoid.
   - Load all three underlying skills:
     - [`../copywriting/SKILL.md`](../copywriting/SKILL.md) (and its [`references/page-sections.md`](../copywriting/references/page-sections.md) / [`references/page-specific-guidance.md`](../copywriting/references/page-specific-guidance.md) when reviewing a full page)
     - [`../marketing-psychology/SKILL.md`](../marketing-psychology/SKILL.md) (and its reference files [`references/buyer-psychology.md`](../marketing-psychology/references/buyer-psychology.md), [`references/persuasion-and-pricing.md`](../marketing-psychology/references/persuasion-and-pricing.md), and [`references/design-and-growth.md`](../marketing-psychology/references/design-and-growth.md) as applicable)
     - [`../future-ux-psych/SKILL.md`](../future-ux-psych/SKILL.md) (and its [`references/principles-and-examples.md`](../future-ux-psych/references/principles-and-examples.md), [`references/extended-principles.md`](../future-ux-psych/references/extended-principles.md), and [`references/visual-hierarchy-checklist.md`](../future-ux-psych/references/visual-hierarchy-checklist.md) when auditing concrete UI forms, onboarding, signup walls, trials, transfers, empty states, upgrade modals, or checkout add-ons)

2. **Audit through Lens 1 — Copy Editing & Conversion Copywriting (`copywriting`):**
   - **Clarity over cleverness:** Identify sentences trying to do too much, passive voice, hedging qualifiers ("almost", "very", "really"), and empty buzzwords ("streamline", "optimize", "innovative").
   - **Specificity & benefits over features:** Flag vague claims or raw feature labels that fail to state the concrete customer outcome.
   - **Customer language vs. internal jargon:** Flag leaked implementation terms or company-speak where voice-of-customer phrasing belongs.
   - **Above-the-fold & CTA strength:** Evaluate the Headline, Subheadline, and Primary/Secondary CTAs (`[Action Verb] + [What They Get]`). Propose 2–3 concrete alternative options with rationale.

3. **Audit through Lens 2 — Marketing Psychology & Behavioral Science (`marketing-psychology`):**
   - Focus on **buyer positioning, messaging framing, trust signals, and pricing strategy** across the specific mental models that bear on this page or flow (typically 4–7 models; never dump a generic list):
     - *Conversion & positioning:* Hick's Law, Activation Energy, BJ Fogg (`B = MAP`), EAST, Curse of Knowledge, Paradox of Choice
     - *Value & pricing strategy:* Jobs to Be Done, Framing, Regret Aversion, Mental Accounting, Good-Better-Best / Decoy Effect
     - *Trust & social proof:* Social Proof, Authority, Pratfall Effect, Switching Costs
   - Diagnose where cognitive load, unaddressed buyer risk, or weak positioning slows down the user's decision, and propose ethical, concrete interventions.

4. **Audit through Lens 3 — UX Interaction & Decision Psychology (`future-ux-psych`):**
   - **Lens 2 vs. Lens 3 de-duplication:** Assign concrete form defaults, endowed progress, pre-auth walls, upgrade dark patterns, and add-on unit parity exclusively to Lens 3 (`U1..UN`); spend Lens 2 (`P1..PN`) on complementary buyer/positioning gaps (Social Proof, Authority/Security trust, Jobs to Be Done, Pricing Tier Strategy, Risk Reversal, Switching Costs).
   - **No cross-lens conflicts:** Never issue conflicting UI recommendations for the same field across `P` and `U` rows.
   - Distinct from Lens 2's buyer/positioning models, audit **concrete in-product UI interaction mechanics** using the 9 `future-ux-psych` principles:
     1. **Smart Defaults** (pre-fill majority choices + live result count CTA on search/filter screens, or an active outcome-driven submit CTA on configuration forms — never invent unbacked item counts)
     2. **Goal Gradient & Endowed Progress** (never start onboarding at `0%`; count a real completed step as Step 1)
     3. **Reciprocity & Value First** (deliver real preview value before gating behind signup)
     4. **IKEA & Endowment Effects** (let users configure/build before the cold auth wall; shift `Sign Up` to `Continue`)
     5. **Loss Aversion & Status Quo Bias** (show concrete verifiable account stakes instead of abstract feature lists)
     6. **Contrast Effect & Anchoring** (place add-ons inline beside the primary purchase rather than in isolation)
     7. **Proactive Trial & Commitment Safety Net** (show a chronological `Today / Day 5 reminder / Day 7 charge` timeline, exact conversion date, quantified effort cue, and visible post-trial charge)
     8. **Pre-Action Impact Preview & Evaluative Ease** (render live computed post-action state, explicit `From → To` direction, full calculated CTA total, single clear point estimates, and entity recognition anchors)
     9. **Actionable Empty States & Lifecycle Density** (replace dead-end zero states with an outcome headline, 2–3 concrete next steps, 1 primary CTA, zero-query recents, and stable landmarks across `New → Repeat → Power` density)
   - **Mandatory Ethical Red-Line Check:** Reject confirmshaming dismiss labels (e.g., `"I'll risk it"`), fake/ungrounded countdown timers, recurring-vs-one-time price unit mismatches (e.g., calling `$49/mo` `"Just 2.6%"` of a `$1,899` annual/one-time price instead of matching units like `$588/yr = 31%`), fabricated progress bars, pre-selected subscriptions / `Subscribe & Save`, fictitious/ungrounded strikethrough reference prices, unanchored `"Cheaper"` badges, and hover-only essential tooltips. Record a substantive (`>=4` words) `Ethical Check` on every `U1..UN` row.

5. **Generate & Validate the Report:**
   - Present the report in chat (or as an artifact when lengthy) using the structure below.
   - When shell access is available, validate Section 4 with `python3 ../future-ux-psych/scripts/check_ux_psych.py --mode copy-edit <report-file>` (or stdin `-`) and fix any reported issues before presenting the report.

---

## Report Template

```markdown
# Copy Edit, Marketing Psychology & UX Interaction Report: <Target Name>

## 1. Executive Summary & Top 3 High-Impact Changes
- **Target audience & primary action:** <1-2 lines from brief or inferred>
- **Biggest copy weakness:** <1 line>
- **Biggest psychological/interaction bottleneck:** <1 line>
- **Top 3 changes to make first:**
  1. **[Location]** — <change> (<why it moves the needle>)
  2. **[Location]** — <change> (<why it moves the needle>)
  3. **[Location]** — <change> (<why it moves the needle>)

## 2. Copy Editing & Conversion Suggestions (`copywriting`)

### Above-the-Fold & CTA Options
- **Current Headline / Subheadline / CTA:** `<exact current text>`
- **Option A:** `<headline>` / `<subheadline>` / CTA: `<button text>` — *<rationale>*
- **Option B:** `<headline>` / `<subheadline>` / CTA: `<button text>` — *<rationale>*
- **Option C:** `<headline>` / `<subheadline>` / CTA: `<button text>` — *<rationale>*

### Line-by-Line Copy Edits
| # | Location (`file:line` or section) | Current Copy | Suggested Rewrite | Copywriting Principle |
|---|---|---|---|---|
| C1 | ... | "..." | "..." | Clarity / Specificity / Benefit over feature / Active voice |

## 3. Marketing Psychology Suggestions (`marketing-psychology`)

| # | Location / Flow Step | Mental Model | Current Friction or Missed Opportunity | Suggested Change & Expected Effect |
|---|---|---|---|---|
| P1 | ... | e.g. Activation Energy / Curse of Knowledge / Social Proof | ... | ... |

## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | ... | Smart Defaults / Goal Gradient / Reciprocity / IKEA & Endowment / Loss Aversion / Contrast Effect / Proactive Trial Safety Net / Pre-Action Impact Preview / Actionable Empty States | ... | ... | <substantive >=4-word check confirming user autonomy, real stakes, and unit parity> |
```

After presenting the report, ask which numbered items (`C1`, `P1`, `U1`, etc. or Headline Option `A`/`B`/`C`) the user wants applied.
