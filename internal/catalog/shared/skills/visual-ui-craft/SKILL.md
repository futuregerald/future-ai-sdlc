---
name: visual-ui-craft
description: "Hard ban on fingernails (one-sided left accent borders on rounded cards/rows), eleven AI-slop tells (gradient-everything, rainbow palettes, pulsing status badges, box-soup cards, emoji icons, misaligned glyphs, default Inter/JetBrains Mono, leaked stack text, reflex glassmorphism, hype taglines, subject-blind templates), five positive visual hierarchy craft rules (value-dominant KPIs, safe text/media separation, contained icons over media, imagination-gap real product previews, dual-cue active states with inverse line-height and WCAG AA 4.5:1 contrast), and rejected teardown anti-patterns. Use when designing, building, restyling, or reviewing any UI, landing page, dashboard, README banner, or generated frontend code."
author: Gerald Onyango
tags: [ui, design, frontend, review, anti-patterns, craft]
---

# Visual UI Craft

Slop is generated UI with no vision behind it: decoration where nothing needed
decorating, labels for states that cannot vary, and copy written for a landing page
that isn't one. With **one unconditional exception — fingernails, which are never
allowed** — none of the eleven tells below is a banned technique: each is a *default
to resist*. Use one when there is a reason, and be able to say the reason. Pair that
restraint with the five positive hierarchy rules below so finished screens are legible,
honest, and unmistakably built for their subject.

Slop is cumulative. One gradient is a choice; gradient plus purple plus a pulsing
badge plus a hype H1 is a tell.

## Hard ban (zero exceptions): Never ever use fingernails

**Never ever use fingernails.** Unlike the soft stylistic defaults below, fingernails
are strictly forbidden everywhere with zero exceptions — never on selected rows,
cards, alerts, callouts, banners, notifications, or sidebars.

- **What a fingernail is:** A one-sided thick left border or horizontal inset accent
  bar (`border-left`, `border-inline-start`, `box-shadow: inset <N>px 0 0`, Tailwind
  `rounded*` + `border-l-*`/`border-s-*`, Flutter `BoxDecoration`/`ClipRRect` +
  one-sided `Border(left:)`/`BorderDirectional(start:)`, or a colored left strip
  clipped inside a rounded container) applied to a rounded card, row, or box so the
  left stripe curves around the top-left and bottom-left corners like a fingernail.
- **What to do instead:** Frame selected or emphasized rounded surfaces with a
  uniform full-perimeter subtle `1px` border on a calm tinted surface, or use tonal
  fill, typography weight, alignment, and whitespace.
- **What is not a fingernail:** Straight, unrounded structural tree hierarchy rails
  (such as vertical indent guides positioned cleanly to the left of, and never
  slicing through, any selected card) and straight full-height split-pane dividers.

## The eleven AI-slop tells

1. **Gradients everywhere** — on buttons, cards, backgrounds, headings, and above all
   purple-to-blue. Default to flat fills. At most one gradient per screen, where it
   carries meaning (a scale, a fade over an image).
2. **Rainbow palette** — a different unrelated hue per card or section. Work to roughly
   70/30/10: one dominant neutral, one secondary, one accent. Hue encodes meaning
   (state, category), never variety.
3. **Pulsing badges** — animated "Active", "Live", "Verified" dots. Show a status only
   if the user can also see its opposite; name that opposite state and when it appears.
   A "Verified" badge backed by no verification is a lie. Animate only what changes.
4. **Box-soup cards** — everything in a heavy-radius, soft-shadow card, cards nested
   in cards. Pick one radius scale and one elevation rule; group with whitespace and
   alignment instead of more boxes. (And never put a fingernail left accent border on
   any card or row — see the hard ban above.)
5. **Emoji as icons** — in headings, bullets, buttons, section titles. Use the icon set
   or nothing. Emoji render differently per platform and set a tone most products
   don't want.
6. **Misalignment** — SVGs, icons, list markers and ASCII art sitting a few pixels off
   the text baseline. Align to a grid and the baseline, not by eye; check optical
   centring for any glyph inside a circle.
7. **Default type** — Inter for everything, JetBrains Mono the instant the subject is
   technical, plus `//` or `>` sprinkled on as decoration. Choose the typeface
   deliberately and drop the punctuation cosplay.
8. **Leaked context** — "Built with Hugo", "Written in Neovim", "Modern C++20
   features", framework names in a product hero or README banner. Say what the thing
   does for the reader; the stack belongs in docs.
9. **Reflex glassmorphism** — frosted translucent panels over a blurred blob, and its
   twin the identical-looking "brutalist" theme. Either is fine as a chosen language
   and poor as a default; whichever you pick, don't apply it to every surface.
10. **Hype copy** — "Elevate", "Seamless", "Next-generation", "Supercharge", "Unleash",
    "Empower"; an H1 trailed by a grey subtitle promising a paradigm; the two-beat
    tagline ("Ship faster. Sleep better.", "Wellness that fits real life."); "Welcome to
    your dashboard, [Name] ✨". Write what the screen does. A functional tool is not a
    landing page.
11. **One template for every subject** — the same hero, card grid, dashboard mock and
    gradient whether the page sells software, wellness or Korean barbecue. Every element
    can pass the ten checks above and the page is still slop, because it could belong to
    anyone. Run the swap test: replace the business name with a different kind of
    business — if nothing else would need to change, it's a template, not a design.
    Start from the subject's own world: its materials, its vocabulary, its photographs,
    and what a visitor actually comes to do (see the menu, book a table, find the
    location).

## Positive Visual Craft & Hierarchy Rules

1. **Value-dominant KPI tiles:** Make the primary metric or price (`£778.41`, `72/100`,
   `$588/yr`) the unmistakable anchor via scale, weight, and
   `font-variant-numeric: tabular-nums`. Subordinate labels, baselines, and cadence
   metadata in calm secondary text rather than competing pills or decorative sparklines.
2. **Never overlay readable text on uncontrolled user or merchant photos:** Variable
   uploads have unpredictable luminance and busy edges. Separate media and typography
   onto distinct surfaces (clean image header above a solid text body); on curated
   editorial photography only, place text over a deterministic dark scrim or solid
   surface that guarantees `>=4.5:1` contrast across every edge.
3. **Contained high-opacity neutral icons over variable imagery:** Never float bare
   line icons over photographs, maps, or multi-tone imagery where contrast collapses.
   Place overlaid action icons (close, favorite, zoom, verify) inside a solid or
   high-opacity neutral circular/rounded badge with `>=3:1` graphical contrast against
   both the glyph and outer edge.
4. **Close the imagination gap with finished-state, real product visuals:** Replace
   abstract gradient blobs, generic stock hands, or decorative 3D shapes with real
   interior previews (actual report layout, workspace view, transfer confirmation, or
   product cross-section), keeping captions and sensory descriptors inline and
   focus/tap accessible rather than buried in hover overlays.
5. **Dual-cue active states, inverse `line-height`, WCAG AA `>=4.5:1` on `10–12px`
   labels, and disciplined elevation:**
   - Never signal active or selected state by color alone — pair color with a second
     cue (filled surface + uniform `1px` perimeter border, check icon, bold weight, or
     underline indicator).
   - Apply the inverse `line-height` rule: tighten display and heading line height
     (`110–130%` / `1.1–1.3`) so multi-line titles hold together, and open body and
     table copy (`140–170%` / `1.4–1.7`) for scanning.
   - Hold `>=4.5:1` WCAG AA contrast on all body copy, helper text, and small
     `10–12px` labels/captions; reserve `>=3:1` strictly for large text and non-text UI
     controls.
   - Use one restrained elevation scale (prefer crisp `1px` borders and calm tonal
     surface steps over stacked blurred drop shadows).

## Channel Anti-Patterns to Reject

Even popular UI teardowns sneak accessibility regressions and low-craft gimmicks into
polished case studies. Reject these five traps unconditionally:

- **`3:1`-only contrast on small text labels:** Fails WCAG AA (`>=4.5:1` is required
  for normal and `10–12px` body, price, and metadata labels).
- **Dismissing explicit `"Price"` / field accessibility labels:** Stripping visible
  `<label>` elements for "clean minimalism" breaks screen readers and slows scanning on
  dense forms and cards.
- **Curved swipe-only arc dials without direct input:** Imprecise on repeat inputs and
  unusable for keyboard and assistive-technology users — pair any exploratory slider
  with direct numeric and keyboard entry.
- **Inverted dark-gray-on-black contrast:** Low-contrast muted gray text (`#444`–`#666`)
  on pure `#000` surfaces collapses readability on non-OLED and sunlit screens; use
  elevated neutral dark surfaces with `>=4.5:1` foreground contrast.
- **Reflex neon glassmorphism:** Blurred translucent panels with glowing neon accents
  over busy imagery wreck text contrast and burn GPU compositing; use opaque or
  high-opacity neutral surfaces with deterministic borders.

## Two checks that catch most of it

- **Point at each decorative element and name the job it does.** No job, delete it.
- **Read the copy back as a sentence a user would say.** If it sounds like the prompt
  that produced it, or like a press release, rewrite it plainly.

## When reviewing someone else's UI

Name the specific element and the fix — "the `Active` pill on the ID card has no
inactive state, drop it" — not the category. Flag a tell once per pattern, not once per
instance. Flag every fingernail unconditionally and require replacing it with a uniform
perimeter border, calm tonal fill, or whitespace/alignment hierarchy.

Adapted from "10 tells of a slop ui", hereticpleb, 2026-09-27.
Tell 11 and the two-beat tagline adapted from Katie Dill (Stripe), "How to scale intent,
quality, and artistry with AI", Lenny & Friends Summit, 2026 —
https://www.youtube.com/watch?v=GLvFTMtw4Jk.
Positive visual hierarchy rules and rejected channel anti-patterns synthesized from
audited 2024–2026 uxpeak UI teardowns.
