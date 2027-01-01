# Visual Hierarchy Checklist & Rejected Teardown Traps (`future-ux-psych`)

Use this companion checklist during frontend implementation, UI audits, and `/copy-edit` reviews. Every rule aligns with `no-slop-ui` and WCAG AA accessibility so psychological clarity never trades away legibility, honesty, or craft.

---

## 5 `no-slop-ui`-Aligned Visual-Craft Rules

### 1. Value-Dominant KPIs
- Make the primary metric or price (`£778.41`, `72/100`, `$588/yr`) the unmistakable visual anchor using size, weight, and `font-variant-numeric: tabular-nums` so numbers align cleanly across columns and updates.
- Subordinate supporting labels, comparison baselines, and cadence metadata in calm secondary text rather than competing badges or decorative sparklines.
- Avoid box-soup KPI cards with thick left accent borders ("fingernails"), rainbow palettes, or pulsing status dots.

### 2. Never Overlay Readable Text on Uncontrolled User Photos
- User-uploaded avatars, cover images, or variable product photography have unpredictable luminance and busy edges.
- Separate media and typography onto distinct surfaces (clean card header above text body), or place text inside a deterministic high-contrast scrim/solid surface that guarantees `>=4.5:1` contrast regardless of the underlying photo.

### 3. Contained Icons Over Variable Media
- Never float bare line icons or glyphs directly over photographs, maps, or multi-tone imagery where contrast collapses.
- Place overlaid action icons (close, favorite, zoom, verify) inside a clean solid or high-opacity neutral circular/rounded badge container with a predictable background and `>=3:1` graphical contrast against both the icon and outer edge.

### 4. Imagination-Gap Product Imagery
- Replace abstract gradient blobs, generic stock hands, or decorative 3D shapes with **real interior previews** (actual report layout, workspace view, transfer confirmation, or product cross-section) so visitors immediately understand what they are getting.
- Keep captions and sensory descriptors inline and accessible rather than hidden behind hover overlays.

### 5. Dual-Cue Active States & Inverse `line-height` with WCAG AA Contrast
- **Never indicate active/selected state by color alone:** pair color with a second cue (filled surface + border, check icon, bold weight, or underline indicator) so color-vision-deficient users can scan selected chips, tabs, and rows reliably.
- **Inverse `line-height` rule:** Tighten display and heading line height (`110–130%` / `1.1–1.3`) so multi-line headlines hold together as one unit; open body and table copy (`140–170%` / `1.4–1.7`) for effortless scanning.
- **Strict WCAG AA contrast:** Maintain `>=4.5:1` contrast for all normal body copy, form labels, helper text, and secondary captions. Reserve `>=3:1` strictly for large text (`>=18pt` / `24px` regular or `>=14pt` / `18.67px` bold) and non-text UI components/focus rings.

---

## 9 Rejected Channel Traps (Never Copy From Raw Teardowns)

Popular UI teardown videos frequently mix strong interaction mechanics with manipulative conversion tricks or accessibility regressions. Reject all nine traps below even when they appear in high-performing case studies:

| # | Rejected Trap | Why It Fails | Compliant Replacement |
|---|---|---|---|
| 1 | **Pre-selected `Subscribe & Save` / recurring billing** | Converts passive default bias into involuntary recurring charges and erodes trust. | Place One-Time and Subscribe cards side-by-side with One-Time (or unselected) as the default. |
| 2 | **Fictitious / ungrounded strikethrough reference prices** | Fabricated "was $99" anchors deceive buyers and violate deceptive-pricing regulations. | Show strikethrough prices only when backed by verifiable prior, regular, or 30-day documented list prices. |
| 3 | **Unanchored `"Cheaper"` badges** | Bare `"Cheaper"` pills leave the comparison denominator ambiguous and inflate perceived savings. | State the explicit baseline (`"20% less than monthly billing"` or `"Lowest per-unit price vs. 1-pack"`). |
| 4 | **Hover-only essential tooltips** | Essential pricing, fee, or sensory details disappear on mobile/touch screens and fail keyboard-only users. | Render essential descriptors inline or via focus- and tap-accessible disclosure toggles. |
| 5 | **`3:1` contrast for small body or label text** | Fails WCAG AA (`4.5:1` required for normal text) and makes prices, deadlines, and disclaimers unreadable. | Enforce `>=4.5:1` for all body, caption, and label text; reserve `>=3:1` for large text and non-text UI controls. |
| 6 | **Dropping visible `"Price"` / field labels** | Removing explicit labels for minimalism breaks screen-reader clarity and slows scanning on dense forms. | Keep concise, persistent field labels above or paired with inputs (`<label for="...">`), never placeholder-only inputs. |
| 7 | **Swipe-only arc dials without direct numeric/keyboard fallback** | Slow, imprecise on repeat inputs, and inaccessible to keyboard and assistive-technology users. | Use direct numeric inputs for exact logging, or pair exploratory sliders with keyboard and text entry fallback. |
| 8 | **Emoji icons in production UI chrome** | Renders inconsistently across OSes, clashes with typography, and signals low-craft AI slop (`no-slop-ui`). | Use a consistent SVG icon system with optical alignment and intentional sizing. |
| 9 | **Reflex glassmorphism over busy media** | Translucent blur over high-contrast photos destroys text legibility and inflates GPU compositing cost. | Use opaque or high-opacity neutral surfaces with crisp borders and deterministic contrast ratios. |
