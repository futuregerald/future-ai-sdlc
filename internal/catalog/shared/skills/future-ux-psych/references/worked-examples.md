# Worked Examples (`future-ux-psych`)

Both sections below are complete, realistic outputs validated by `scripts/check_ux_psych.py` (`--mode plan`, `--mode copy-edit`, and `--mode auto`).

---

## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Workspace setup form (`src/onboarding/SetupForm.tsx`) | Smart Defaults | Five blank inputs (timezone, digest cadence, default role, currency, region) force cold decisions before creating a workspace | Pre-select detected browser timezone, weekly Monday digest, Member role, and locale currency with one-tap chip overrides and active `Create Workspace (3 templates ready)` CTA | Defaults reflect majority team configuration, exclude any paid add-ons or marketing opt-ins, and stay editable before submit |
| Onboarding checklist (`src/onboarding/ProgressCard.tsx`) | Goal Gradient & Endowed Progress | Five-step setup card starts at `0% Complete` with five empty circles after signup | Derive initial progress from completed `account_created` state so Step 1 of 5 renders checked (`20% Complete`) above the remaining four steps | Counts an actual completed account-creation action rather than fabricating unearned progress steps |
| Storage quota warning modal (`src/billing/QuotaModal.tsx`) | Loss Aversion & Status Quo Bias | Generic `Upgrade to Pro` modal listing `100 GB storage` and `Maybe Later` ignores real account impact | Show exact over-quota files (`3 oldest recordings, 2.8 GB`) and real 14-day billing-cycle archive date with `Upgrade to Pro`, `Manage Storage`, and neutral `Keep free plan` dismiss CTA | Stakes reflect verifiable account quota policy and dismiss copy stays neutral without confirmshaming or fake timers |
| Checkout backup add-on (`src/checkout/OrderSummary.tsx`) | Contrast Effect & Anchoring | Standalone interstitial offered `$49/mo` backup protection in isolation (and PM draft tested `"Just 2.6%"` against the `$1,899/yr` plan) | Place add-on inline below the `$1,899/yr` team plan showing matched annual units (`$588/yr — 31% of annual plan, billed at $49/mo`) and toggleable checkbox | Normalizes recurring add-on and primary plan to identical annual billing periods with unchecked default so total spend is transparent |

Non-UI / internal-only plan exemption format (for backend or pure-refactor plans):

```markdown
## UX Psychology Decisions

N/A — internal-only job queue retry refactor with zero user-facing screens or copy.
```

---

## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Free Site Audit results screen (`AuditResultPage.tsx:42`) | Reciprocity & Value First | Entire audit is blurred behind a `Create Account to Unlock` wall after the user waited 15 seconds for the scan | Render the real `72/100` score, top 3 critical issues, and passed-check count immediately; place a `Save Full 50-Page Report — Free` prompt below that binds the anonymous scan token on signup | Gives genuine standalone diagnostic value upfront instead of holding computed output hostage behind signup |
| U2 | Workspace signup entry (`SignupWall.tsx:18`) | IKEA & Endowment Effects | Cold `Email / Password / Sign Up` screen gives first-time visitors nothing of theirs to preserve | Move workspace name, primary metric selection, and dashboard theme preview ahead of auth (persisted in `sessionStorage`), changing the button to `Continue to sign up` | Clearly labels the signup step, preserves user draft locally, and allows clean exit without deceptive retention prompts |
| U3 | Free-to-Pro limit modal (`UpgradeModal.tsx:64`) | Loss Aversion & Status Quo Bias | Draft tested confirmshaming dismiss copy (`"I'll Risk Losing History"`) and a generic feature pitch | Display the actual 30-day retention cutoff date from the user's real billing cycle and real affected dashboard count, paired with a neutral `Keep free plan` dismiss button | Replaces confirmshaming with respectful neutral dismissal and grounds urgency strictly in real account retention dates |
| U4 | Add-on checkout card (`CheckoutAddon.tsx:91`) | Contrast Effect & Anchoring | Draft labeled `$49/mo` audit retention add-on as `"Just 2.6%"` of the `$1,899/yr` annual plan | Display `$588/yr ($49/mo) — 31% of your $1,899/yr plan` inline in order review so both numbers share an annual billing period | Eliminates the 12x monthly-vs-annual unit mismatch while keeping helpful contextual comparison beside the primary plan |
