from __future__ import annotations

import os
import struct
import subprocess
import sys
import time
from pathlib import Path

import pytest

import check_ux_psych

SCRIPT = Path(__file__).resolve().parent / "check_ux_psych.py"

VALID_PLAN = """# Plan: Workspace Onboarding & Upgrade

## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Workspace setup form | Smart Defaults | Five blank inputs force cold choices | Pre-select team timezone, weekday cadence, and default role with one-tap edit | Defaults match 80% of teams and remain editable before submission |
| Onboarding checklist | Goal Gradient & Endowed Progress | Bar starts at 0% across five empty items | Count completed account creation as Step 1 of 5 (20% complete) | Progress reflects an actual completed user action rather than an unearned bar |
| Storage limit modal | Loss Aversion & Status Quo Bias | Generic Upgrade Now and Maybe Later buttons | Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss | Stakes match real account storage quota and dismiss uses respectful neutral copy |
| Annual backup checkout | Contrast Effect & Anchoring | $49/mo add-on shown on an isolated screen | Display $588/yr alongside the $1,899/yr team plan (31% of annual plan) in order summary | Both figures use matching annual billing units so total yearly cost is transparent |
"""

VALID_PLAN_NA = """# Plan: Internal Queue Refactor

## UX Psychology Decisions

N/A — internal-only backend worker queue refactor with zero user-facing UI flows.
"""

VALID_COPY_EDIT = """# Copy Edit Report: Site Analyzer

## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Report preview screen | Reciprocity & Value First | Entire audit blurred behind Create Account modal | Show overall score, top 3 issues, and passed checks immediately with Save My Report CTA below | Delivers genuine free value upfront without holding scanned output hostage |
| U2 | Profile signup step | IKEA & Endowment Effects | Cold email/password wall before any customization | Let visitors pick workspace name and theme first, then show Continue to save workspace | Preserves user draft locally and allows exit without deceptive retention walls |
"""

DUAL_SECTION = VALID_PLAN + "\n---\n\n" + VALID_COPY_EDIT

PRINCIPLES_PNGS = [
    "01-smart-defaults-before.png",
    "01-smart-defaults-after.png",
    "02-goal-gradient-before.png",
    "02-goal-gradient-after.png",
    "03-reciprocity-before.png",
    "03-reciprocity-after.png",
    "04-ikea-endowment-before.png",
    "04-ikea-endowment-after.png",
    "05-loss-aversion-before.png",
    "05-loss-aversion-after.png",
    "06-contrast-effect-before.png",
    "06-contrast-effect-after.png",
]

EXTENDED_PNGS = [
    "07-trial-safety-net-before.png",
    "07-trial-safety-net-after.png",
    "08-pre-action-preview-before.png",
    "08-pre-action-preview-after.png",
    "09-actionable-empty-state-before.png",
    "09-actionable-empty-state-after.png",
]

EXPECTED_PNGS = PRINCIPLES_PNGS + EXTENDED_PNGS


def make_png_bytes(width: int = 500, height: int = 960) -> bytes:
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + struct.pack(">I", 13) + b"IHDR" + ihdr + b"\x00\x00\x00\x00"


def build_valid_skill_dir(base: Path) -> Path:
    skill = base / "future-ux-psych"
    (skill / "assets").mkdir(parents=True)
    (skill / "references").mkdir(parents=True)
    (skill / "scripts").mkdir(parents=True)

    for name in EXPECTED_PNGS:
        (skill / "assets" / name).write_bytes(make_png_bytes())

    (skill / "SKILL.md").write_text(
        "---\n"
        "name: future-ux-psych\n"
        "description: Practical UX interaction psychology.\n"
        "tags: [ux, psychology]\n"
        "---\n\n"
        "# Future UX Psych\n\n"
        "See [references/principles-and-examples.md](references/principles-and-examples.md), "
        "[references/extended-principles.md](references/extended-principles.md), "
        "[references/visual-hierarchy-checklist.md](references/visual-hierarchy-checklist.md), and "
        "[references/worked-examples.md](references/worked-examples.md).\n\n"
        'Adapted from uxpeak, "The UX Psychology Behind Apps People Can\'t Stop Using", YouTube, 2026 — https://youtu.be/2TlIg3VokY8\n',
        encoding="utf-8",
    )

    principles_imgs = "\n".join(f"![{name}](../assets/{name})" for name in PRINCIPLES_PNGS)
    (skill / "references" / "principles-and-examples.md").write_text(
        "# Principles and Examples\n\n" + principles_imgs + "\n",
        encoding="utf-8",
    )
    extended_imgs = "\n".join(f"![{name}](../assets/{name})" for name in EXTENDED_PNGS)
    (skill / "references" / "extended-principles.md").write_text(
        "# Extended Principles\n\n" + extended_imgs + "\n",
        encoding="utf-8",
    )
    (skill / "references" / "visual-hierarchy-checklist.md").write_text(
        "# Visual Hierarchy Checklist\n\nValue-dominant KPIs and contrast rules.\n",
        encoding="utf-8",
    )
    (skill / "references" / "worked-examples.md").write_text(
        DUAL_SECTION,
        encoding="utf-8",
    )
    (skill / "scripts" / "check_ux_psych.py").write_text(
        "#!/usr/bin/env python3\nprint('ok')\n",
        encoding="utf-8",
    )
    return skill


def problems_matching(problems: list[str], needle: str) -> list[str]:
    return [p for p in problems if needle.lower() in p.lower()]


def test_valid_plan_passes():
    assert check_ux_psych.check_document(VALID_PLAN, mode="plan") == []
    assert check_ux_psych.check_document(VALID_PLAN, mode="auto") == []


def test_valid_plan_na_exemption_passes():
    assert check_ux_psych.check_document(VALID_PLAN_NA, mode="plan") == []
    assert check_ux_psych.check_document(VALID_PLAN_NA, mode="auto") == []


def test_short_na_exemption_rejected():
    text = "# Plan\n\n## UX Psychology Decisions\n\nN/A — none\n"
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "n/a")


def test_missing_plan_section_fails():
    text = "# Plan\n\n## Architecture\n\nSome text.\n"
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "ux psychology decisions")


def test_plan_missing_required_column_fails():
    text = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change |
|---|---|---|---|
| Booking form | Smart Defaults | Blank inputs | Pre-fill date and time |
"""
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "ethical check")


def test_plan_unrecognized_principle_fails():
    text = VALID_PLAN.replace("Smart Defaults", "Vague Synergy")
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "principle")


@pytest.mark.parametrize("bad_check", ["", "OK", "PASS", "Yes", "None", "-", "—", "N/A", "Looks fine"])
def test_rubber_stamp_ethical_check_rejected(bad_check):
    text = VALID_PLAN.replace(
        "Defaults match 80% of teams and remain editable before submission",
        bad_check,
    )
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "ethical check")


def test_valid_copy_edit_passes():
    assert check_ux_psych.check_document(VALID_COPY_EDIT, mode="copy-edit") == []
    assert check_ux_psych.check_document(VALID_COPY_EDIT, mode="auto") == []


def test_copy_edit_duplicate_and_gapped_ids_fail():
    dup = VALID_COPY_EDIT.replace("| U2 |", "| U1 |")
    assert problems_matching(check_ux_psych.check_document(dup, mode="copy-edit"), "duplicate")

    gap = VALID_COPY_EDIT.replace("| U2 |", "| U3 |")
    assert problems_matching(check_ux_psych.check_document(gap, mode="copy-edit"), "u2")


def test_dual_section_document_validates_in_all_modes():
    assert check_ux_psych.check_document(DUAL_SECTION, mode="plan") == []
    assert check_ux_psych.check_document(DUAL_SECTION, mode="copy-edit") == []
    assert check_ux_psych.check_document(DUAL_SECTION, mode="auto") == []


@pytest.mark.parametrize(
    "shame",
    [
        "Dismiss button reads 'I'll risk it' to discourage dismissal",
        "Add 'No thanks, I prefer losing files' secondary link",
        "Secondary link says 'I don't want to save money'",
        "Dismiss reads 'Yes, delete my files'",
    ],
)
def test_confirmshaming_caught_in_after_cell(shame):
    text = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        shame,
    )
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "confirmshaming")


def test_dark_patterns_cited_in_before_or_ethical_check_do_not_false_positive():
    text = """## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Upgrade modal | Loss Aversion & Status Quo Bias | Draft used 'I'll risk it' confirmshaming and a fake countdown timer | Show real 30-day billing cycle archive date with neutral Keep free plan button | Replaces confirmshaming 'I'll risk it' and fake countdown with verifiable account rules |
| U2 | Checkout add-on | Contrast Effect & Anchoring | Showed $49/mo as 'Just 2.6%' of $1,899 annual plan | Show $588/yr add-on beside $1,899/yr plan (31% of annual plan) with monthly breakdown | Fixes recurring-vs-annual 'Just 2.6%' unit mismatch by matching annual periods |
"""
    assert check_ux_psych.check_document(text, mode="copy-edit") == []


def test_ungrounded_countdown_caught_while_real_grace_period_passes():
    bad = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        "Add a 10-minute countdown timer that expires in 10 minutes to create urgency",
    )
    found = check_ux_psych.check_document(bad, mode="plan")
    assert problems_matching(found, "urgency")


def test_contrast_unit_mismatch_caught_across_before_and_after():
    bad = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | $49/mo protection shown alone before $1,899 one-time laptop | Embed below laptop with 'Just 2.6%' badge next to the $49/mo add-on | Anchors the add-on price near the primary hardware purchase total |
"""
    found = check_ux_psych.check_document(bad, mode="plan")
    assert problems_matching(found, "unit mismatch")

    bad_from_before = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone $49/mo backup add-on alongside $1,899/yr annual plan | Render inline with 'Only 2.6%' pill right beside the add-on price | Keeps add-on contextual beside the primary plan in checkout |
"""
    found2 = check_ux_psych.check_document(bad_from_before, mode="plan")
    assert problems_matching(found2, "unit mismatch")

    bad_single_annual = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Isolated add-on card | Show $49/mo — just 2.6% of your $1,899/yr plan right inside checkout | Keeps pricing contextual next to the primary annual subscription |
"""
    found3 = check_ux_psych.check_document(bad_single_annual, mode="plan")
    assert problems_matching(found3, "unit mismatch")

    good_matched_with_monthly_note = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Isolated $49/mo add-on card | Display $588/yr ($49/mo) — 31% of your $1,899/yr plan inline in order review | Matches both figures to annual billing units while showing the monthly breakdown |
"""
    assert check_ux_psych.check_document(good_matched_with_monthly_note, mode="plan") == []


def test_fabricated_progress_caught_in_after_cell():
    bad = VALID_PLAN.replace(
        "Count completed account creation as Step 1 of 5 (20% complete)",
        "Show artificial progress at 25% using a fabricated step before signup",
    )
    found = check_ux_psych.check_document(bad, mode="plan")
    assert problems_matching(found, "progress")


def test_verify_assets_valid_skill_dir_passes(tmp_path):
    skill = build_valid_skill_dir(tmp_path)
    assert check_ux_psych.verify_assets(skill) == []


def test_verify_assets_detects_missing_corrupt_and_bad_dim_pngs(tmp_path):
    skill = build_valid_skill_dir(tmp_path)
    (skill / "assets" / EXPECTED_PNGS[0]).unlink()
    assert problems_matching(check_ux_psych.verify_assets(skill), EXPECTED_PNGS[0])

    (skill / "assets" / EXPECTED_PNGS[0]).write_bytes(b"not a png file")
    assert problems_matching(check_ux_psych.verify_assets(skill), "magic")

    (skill / "assets" / EXPECTED_PNGS[0]).write_bytes(make_png_bytes(width=200, height=900))
    assert problems_matching(check_ux_psych.verify_assets(skill), "dimensions")


def test_verify_assets_detects_missing_links_and_attribution(tmp_path):
    skill = build_valid_skill_dir(tmp_path)
    ref = skill / "references" / "principles-and-examples.md"
    ref.write_text(ref.read_text(encoding="utf-8").replace(PRINCIPLES_PNGS[-1], "other.png"), encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill), PRINCIPLES_PNGS[-1])

    skill_ext = build_valid_skill_dir(tmp_path / "sext")
    ext_ref = skill_ext / "references" / "extended-principles.md"
    ext_ref.write_text(ext_ref.read_text(encoding="utf-8").replace(EXTENDED_PNGS[-1], "other.png"), encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill_ext), EXTENDED_PNGS[-1])

    skill2 = build_valid_skill_dir(tmp_path / "s2")
    md = skill2 / "SKILL.md"
    md.write_text(md.read_text(encoding="utf-8").replace("references/worked-examples.md", "other.md"), encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill2), "worked-examples.md")

    skill_vh = build_valid_skill_dir(tmp_path / "svh")
    (skill_vh / "references" / "visual-hierarchy-checklist.md").unlink()
    assert problems_matching(check_ux_psych.verify_assets(skill_vh), "visual-hierarchy-checklist.md")

    skill3 = build_valid_skill_dir(tmp_path / "s3")
    md3 = skill3 / "SKILL.md"
    md3.write_text(md3.read_text(encoding="utf-8").replace("2TlIg3VokY8", "00000000000"), encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill3), "attribution")


@pytest.mark.parametrize(
    "banned",
    [
        "mob" + "bin",
        "uxpeak" + "+",
        "ux peak " + "plus",
        "uxpeak" + "20",
        "ux peak " + "20",
        "play" + "book50",
        "play" + "book15",
        "rede" + "sign25",
        "love" + "uxpeak40",
        "level" + "up40",
        "vip " + "60",
        "pride" + "50",
    ],
)
def test_verify_assets_detects_banned_ad_terms(tmp_path, banned):
    skill = build_valid_skill_dir(tmp_path)
    ref = skill / "references" / "worked-examples.md"
    ref.write_text(ref.read_text(encoding="utf-8") + f"\nVisit {banned} for more.\n", encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill), "banned")


def test_verify_assets_detects_size_limits_and_extraneous_files(tmp_path):
    skill = build_valid_skill_dir(tmp_path)
    (skill / "README.md").write_text("# Extra\n", encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill), "readme.md")
    (skill / "README.md").unlink()

    (skill / "references" / "nested").mkdir()
    assert problems_matching(check_ux_psych.verify_assets(skill), "one level")
    (skill / "references" / "nested").rmdir()

    md = skill / "SKILL.md"
    md.write_text(md.read_text(encoding="utf-8") + ("\nline" * 305), encoding="utf-8")
    assert problems_matching(check_ux_psych.verify_assets(skill), "300")


def run_cli(*args: str, stdin: str | None = None) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        input=stdin,
        capture_output=True,
        text=True,
    )


def test_cli_exit_codes_and_stdin(tmp_path):
    valid_file = tmp_path / "plan.md"
    valid_file.write_text(VALID_PLAN, encoding="utf-8")
    assert run_cli("--mode", "plan", str(valid_file)).returncode == 0
    assert run_cli("--mode", "copy-edit", "-", stdin=VALID_COPY_EDIT).returncode == 0

    bad_file = tmp_path / "bad.md"
    bad_file.write_text("# Plan\n\nNo ux section here.\n", encoding="utf-8")
    res = run_cli("--mode", "plan", str(bad_file))
    assert res.returncode == 1
    assert res.stdout.strip()

    skill = build_valid_skill_dir(tmp_path)
    assert run_cli("--verify-assets", str(skill)).returncode == 0

    assert run_cli().returncode == 2
    assert run_cli(str(tmp_path / "missing.md")).returncode == 2
    assert run_cli("--verify-assets", str(tmp_path / "missing-dir")).returncode == 2


def test_real_worked_examples_and_skill_dir_pass():
    skill_dir = Path(__file__).resolve().parent.parent
    worked = skill_dir / "references" / "worked-examples.md"
    text = worked.read_text(encoding="utf-8")
    assert check_ux_psych.check_document(text, mode="plan") == []
    assert check_ux_psych.check_document(text, mode="copy-edit") == []
    assert check_ux_psych.check_document(text, mode="auto") == []
    assert check_ux_psych.verify_assets(skill_dir) == []


def test_table_validation_not_bypassed_by_fenced_or_trailing_na():
    with_fenced_na = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Storage modal | Loss Aversion & Status Quo Bias | Generic prompt | Dismiss reads 'I'll risk it' to boost conversions | Shows real storage quota limits clearly to users |

```markdown
N/A — internal-only backend refactor with no UI changes.
```
"""
    found = check_ux_psych.check_document(with_fenced_na, mode="plan")
    assert problems_matching(found, "confirmshaming")

    fenced_only_na = """## UX Psychology Decisions

```markdown
N/A — internal-only backend refactor with no UI changes.
```
"""
    found_fenced_only = check_ux_psych.check_document(fenced_only_na, mode="plan")
    assert problems_matching(found_fenced_only, "markdown table")

    with_unfenced_na = """## UX Psychology Decisions

N/A — internal-only backend refactor with no UI changes.

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Storage modal | Loss Aversion & Status Quo Bias | Generic prompt | Dismiss reads 'I'll risk it' to boost conversions | Shows real storage quota limits clearly to users |
"""
    found_unfenced = check_ux_psych.check_document(with_unfenced_na, mode="plan")
    assert problems_matching(found_unfenced, "confirmshaming")


def test_auto_mode_requires_ux_section_even_when_other_section_has_na():
    doc = """# Implementation Plan

## Roadmap

N/A — single-plan change with no multi-phase roadmap required.

## Tasks

1. Refactor queue worker.
"""
    found = check_ux_psych.check_document(doc, mode="auto")
    assert problems_matching(found, "no ux psychology section found")


def test_multi_table_sections_validate_every_table():
    plan_two_tables = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Setup form | Smart Defaults | Blank fields | Pre-fill detected timezone with one-tap override | Defaults reflect majority behavior and stay editable |

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Upgrade modal | Loss Aversion & Status Quo Bias | Generic CTA | Add dismiss link 'I will risk it' on upgrade prompt | Keeps real quota policy visible to users |
"""
    found_plan = check_ux_psych.check_document(plan_two_tables, mode="plan")
    assert problems_matching(found_plan, "confirmshaming")

    copy_two_tables = """## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Audit preview | Reciprocity & Value First | Blurred score | Show real score and top three findings upfront | Delivers genuine standalone value without hostage walls |

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U2 | Upgrade modal | Loss Aversion & Status Quo Bias | Generic prompt | Add 'Continue without protection' dismiss link | Keeps real quota policy visible to users |
"""
    found_copy = check_ux_psych.check_document(copy_two_tables, mode="copy-edit")
    assert problems_matching(found_copy, "confirmshaming")

    copy_dup_across_tables = """## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Audit preview | Reciprocity & Value First | Blurred score | Show real score and top three findings upfront | Delivers genuine standalone value without hostage walls |

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Signup wall | IKEA & Endowment Effects | Cold email form | Let visitors name workspace before signup prompt | Preserves local draft cleanly with neutral exit |
"""
    found_dup = check_ux_psych.check_document(copy_dup_across_tables, mode="copy-edit")
    assert problems_matching(found_dup, "duplicate")


def test_escaped_pipe_in_table_cell_parses_and_catches_dark_pattern():
    doc = r"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Upgrade modal | Loss Aversion & Status Quo Bias | Option A \| Option B generic dialog | Primary Upgrade \| Secondary "I'll risk it" dismiss | Explains storage quota limits clearly before dismissal |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, "confirmshaming")

    clean = r"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Setup form | Smart Defaults | Timezone \| Locale blank inputs | Pre-fill detected timezone \| locale with one-tap edit | Defaults reflect majority behavior and stay editable |
"""
    assert check_ux_psych.check_document(clean, mode="plan") == []


def test_copy_edit_u0_sidebar_and_duplicate_column_binding_rejected():
    u0_doc = VALID_COPY_EDIT.replace("| U1 |", "| U0 |")
    assert problems_matching(check_ux_psych.check_document(u0_doc, mode="copy-edit"), "u1, u2")

    sidebar_doc = """## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| Sidebar | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Audit preview | Reciprocity & Value First | Blurred score | Show real score upfront | Delivers genuine free value upfront without walls |
"""
    assert problems_matching(check_ux_psych.check_document(sidebar_doc, mode="copy-edit"), "missing '#'")

    dup_col_plan = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / After | Ethical Check |
|---|---|---|---|
| Setup form | Smart Defaults | Pre-fill timezone | Defaults reflect majority behavior and stay editable |
"""
    assert problems_matching(check_ux_psych.check_document(dup_col_plan, mode="plan"), "duplicate column")


def test_contrast_unit_mismatch_precision_and_non_pricing_exemption():
    good_two_year = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Isolated protection card | Show $199 for 2 years — 10.5% of your $1,899 laptop inline in cart | Compares total two-year protection cost to hardware purchase transparently |
"""
    assert check_ux_psych.check_document(good_two_year, mode="plan") == []

    good_annual_pair = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Isolated $49/mo backup add-on | Show $588/yr ($49/mo) — 31% of your $1,899/yr plan inline in checkout | Both figures use annual billing units so total yearly spend is transparent |
"""
    assert check_ux_psych.check_document(good_annual_pair, mode="plan") == []

    good_non_pricing = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Workspace setup | Smart Defaults | Blank inputs for $49/mo teams on $1,899/yr plans | Pre-select timezone matching 80% of teams and alert at 80% of storage | Defaults match genuine majority behavior and remain editable before submission |
"""
    assert check_ux_psych.check_document(good_non_pricing, mode="plan") == []

    bad_below_annual = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | $49/mo backup add-on shown alone | Place below $1,899/yr plan with 'Just 2.6%' badge | Anchors add-on pricing inline beside the primary subscription |
"""
    assert problems_matching(check_ux_psych.check_document(bad_below_annual, mode="plan"), "unit mismatch")

    bad_two_anchors = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone add-on card | Show $49/mo (Just 2.6% of $1,899/yr Pro vs $2,400/yr Enterprise) | Compares add-on inline beside Pro and Enterprise tiers |
"""
    assert problems_matching(check_ux_psych.check_document(bad_two_anchors, mode="plan"), "unit mismatch")

    bad_unformatted_anchor = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone $49/mo protection | Show $49/mo (2.6%) beside $1899 laptop in cart | Places protection inline beside hardware checkout summary |
"""
    assert problems_matching(check_ux_psych.check_document(bad_unformatted_anchor, mode="plan"), "unit mismatch")

    bad_five_digit_anchor = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Enterprise checkout | Contrast Effect & Anchoring | Standalone $49/mo audit add-on | Show $49/mo — just 0.4% of $12,000 enterprise contract | Places audit add-on inline beside enterprise order summary |
"""
    assert problems_matching(check_ux_psych.check_document(bad_five_digit_anchor, mode="plan"), "unit mismatch")


@pytest.mark.parametrize(
    "bad_urgency",
    [
        "Add a fake 10-minute countdown timer on the account upgrade modal",
        "Banner reads offer ends in 10 minutes on account page",
        "Upgrade modal says only 3 spots left for your account",
        "Display a limited-time offer banner on the account billing screen",
    ],
)
def test_fake_and_ungrounded_urgency_variants_caught(bad_urgency):
    text = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        bad_urgency,
    )
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "urgency")


def test_real_retention_grace_period_passes():
    text = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        "Show countdown to the 3-day retention grace period with neutral Keep free plan dismiss",
    )
    assert check_ux_psych.check_document(text, mode="plan") == []


@pytest.mark.parametrize(
    "shame",
    [
        "Secondary dismiss button says 'I will risk it'",
        "Dismiss link reads 'No thanks I prefer paying more'",
        "Secondary CTA reads 'I'd rather lose my files'",
        "Dismiss CTA reads 'Continue without protection'",
    ],
)
def test_generalized_confirmshaming_variants_caught(shame):
    text = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        shame,
    )
    found = check_ux_psych.check_document(text, mode="plan")
    assert problems_matching(found, "confirmshaming")


def test_verify_assets_rejects_symlinks_and_scans_extra_suffixes(tmp_path):
    skill = build_valid_skill_dir(tmp_path / "sym")
    outside = tmp_path / "outside.txt"
    outside.write_text("external content\n", encoding="utf-8")
    os.symlink(outside, skill / "references" / "escape.md")
    found = check_ux_psych.verify_assets(skill)
    assert problems_matching(found, "symlink")

    skill2 = build_valid_skill_dir(tmp_path / "suffix")
    (skill2 / "notes.TXT").write_text("Check out " + "mob" + "bin today\n", encoding="utf-8")
    found2 = check_ux_psych.verify_assets(skill2)
    assert problems_matching(found2, "banned")


def test_cli_help_exits_zero_and_invalid_utf8_exits_two_cleanly(tmp_path):
    help_res = run_cli("--help")
    assert help_res.returncode == 0
    assert "usage:" in help_res.stdout.lower()

    bad_utf8 = tmp_path / "binary.md"
    bad_utf8.write_bytes(b"\xff\xfe\x00\x80not utf8")
    bin_res = run_cli("--mode", "auto", str(bad_utf8))
    assert bin_res.returncode == 2
    assert "traceback" not in bin_res.stderr.lower()
    assert bin_res.stderr.strip()


def test_copy_edit_heading_regex_no_polynomial_redos():
    evil = "##" + (" " * 50000)
    start = time.perf_counter()
    assert check_ux_psych.COPY_EDIT_HEADING_RE.match(evil) is None
    elapsed = time.perf_counter() - start
    assert elapsed < 0.1


def test_clause_scoped_rejection_stripping_for_contrast_and_dark_patterns():
    rejected_badge_pass = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone $49/mo add-on with draft 'Just 2.6%' of $1,899/yr plan | Reject the `2.6%` unit-mismatch badge. Display $588/yr ($49/mo) — 31.0% of your $1,899/yr annual team plan | Normalizes recurring add-on and primary plan to identical annual billing units transparently |
"""
    assert check_ux_psych.check_document(rejected_badge_pass, mode="plan") == []

    sentence_boundary_fail = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone $49/mo backup add-on alongside $1,899/yr annual plan | Reject confirmshaming. Show Just 2.6% of your $1,899/yr plan | Places backup add-on inline beside the annual team plan |
"""
    assert problems_matching(check_ux_psych.check_document(sentence_boundary_fail, mode="plan"), "unit mismatch")

    replace_with_fail = """## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout add-on | Contrast Effect & Anchoring | Standalone $49/mo backup add-on alongside $1,899/yr annual plan | Replace standalone step with 'Just 2.6%' badge | Places backup add-on inline beside the annual team plan |
"""
    assert problems_matching(check_ux_psych.check_document(replace_with_fail, mode="plan"), "unit mismatch")


def test_mmss_countdown_timer_not_excused_by_quota_or_retention():
    mmss_with_real_stakes = VALID_PLAN.replace(
        "Show the actual 3 files over quota and real 14-day billing cycle grace period with neutral Keep free plan dismiss",
        "Show quota retention notice with a 10:00 countdown timer",
    )
    found = check_ux_psych.check_document(mmss_with_real_stakes, mode="plan")
    assert problems_matching(found, "urgency")

    quiet_hours_range = VALID_PLAN.replace(
        "Pre-select team timezone, weekday cadence, and default role with one-tap edit",
        "Default alert quiet hours toggle to off (22:00–07:00) and offer one-tap opt-in",
    )
    assert check_ux_psych.check_document(quiet_hours_range, mode="plan") == []


@pytest.mark.parametrize(
    "principle",
    [
        "Proactive Trial & Commitment Safety Net",
        "Trial Safety Net",
        "Commitment Safety Net",
        "Pre-Action Impact Preview & Evaluative Ease",
        "Impact Preview",
        "Evaluative Ease",
        "Recognition Anchors",
        "Actionable Empty States & Lifecycle Density",
        "Actionable Empty State",
        "Lifecycle Density",
    ],
)
def test_new_canonical_principles_accepted_in_plan_and_copy_edit(principle):
    plan_doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Core flow | {principle} | Blank static screen with hidden billing | Render clear inline preview and transparent cancellation timing | Keeps total cost and user autonomy explicit before confirmation |
"""
    assert check_ux_psych.check_document(plan_doc, mode="plan") == []

    copy_doc = f"""## 4. UX Interaction & Decision Psychology Suggestions (`future-ux-psych`)

| # | Location / Flow Step | UX Principle | Before / Friction | After / Suggested Change | Ethical Check |
|---|---|---|---|---|---|
| U1 | Core flow | {principle} | Blank static screen with hidden billing | Render clear inline preview and transparent cancellation timing | Keeps total cost and user autonomy explicit before confirmation |
"""
    assert check_ux_psych.check_document(copy_doc, mode="copy-edit") == []


@pytest.mark.parametrize(
    "bad_recurring",
    [
        "Pre-select Subscribe & Save on the checkout card",
        'Pre-select "Subscribe & Save" on the checkout card',
        "Default to `Subscribe & Save` for returning shoppers",
        "`Subscribe & Save` selected by default beside One-Time",
        "Default to Subscribe & Save for returning shoppers",
        "Default to monthly subscription on checkout",
        "Subscription plan selected by default on checkout",
        "Set Subscribe & Save checked by default beside One-Time",
        "Pre-check the monthly recurring billing add-on",
        "Auto-renew enabled by default on annual checkout",
    ],
)
def test_preselected_recurring_billing_caught(bad_recurring):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout card | Contrast Effect & Anchoring | Single buy button | {bad_recurring} | Shows recurring cadence beside one-time purchase option |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, "pre-selected recurring")


@pytest.mark.parametrize(
    "good_recurring",
    [
        "Place One-Time and Subscribe & Save cards side-by-side and default to One-Time (unchecked Subscribe & Save)",
        "Ban pre-selected Subscribe & Save and default to One-Time purchase",
        "Replace pre-selected recurring billing with One-Time selected by default",
        "Ensure Subscribe & Save is not pre-selected on checkout",
        "Keep auto-renew not enabled by default on annual checkout",
        "Default to single purchase instead of Subscribe & Save",
        "Do not pre-select Subscribe & Save on the checkout card",
    ],
)
def test_legitimate_and_negated_recurring_billing_passes(good_recurring):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout card | Contrast Effect & Anchoring | Pre-selected subscription toggle | {good_recurring} | Requires explicit opt-in before enabling recurring billing charges |
"""
    assert check_ux_psych.check_document(doc, mode="plan") == []


@pytest.mark.parametrize(
    "bad_strike",
    [
        "Show strikethrough $99 anchor beside the $49 tier price",
        "Show ~~$99~~ beside the $49 tier price",
        "Show strikethrough `$99` beside the actual $49 checkout price",
        "Display `$199` slashed above the actual $49 checkout price during the 30-day trial",
        "Add crossed-out price $149 next to the $79 bundle",
        "Display a fictitious strikethrough reference price above the CTA",
        "Render $199 slashed price above the $89 checkout total",
    ],
)
def test_ungrounded_strikethrough_prices_caught(bad_strike):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Pricing card | Contrast Effect & Anchoring | Plain price card | {bad_strike} | Displays discount clearly beside the current plan rate |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, "strikethrough")


@pytest.mark.parametrize(
    "good_strike",
    [
        "Show verifiable 30-day prior strikethrough price $99 beside the $79 seasonal rate",
        "Show verifiable 30-day prior price $99 crossed-out beside the $79 rate",
        "Display documented regular list price $120 crossed-out beside the $96 member rate",
        "Display historical reference price $149 crossed-out beside the $99 bundle",
        "Display documented regular price $120 crossed-out beside the $96 member rate",
        "Remove fictitious strikethrough $99 anchor and show transparent $49 rate",
        "Render crossed-out invalid values in muted slate inside the validator log",
        "Show avatar recognition anchor crossed-out when the contact is archived",
    ],
)
def test_grounded_and_negated_strikethrough_prices_pass(good_strike):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Pricing card | Contrast Effect & Anchoring | Inflated anchor draft | {good_strike} | Grounds reference pricing strictly in verifiable historical list prices |
"""
    assert check_ux_psych.check_document(doc, mode="plan") == []


@pytest.mark.parametrize(
    "bad_cheaper",
    [
        'Add a "Cheaper" badge on the 3-pack card',
        "Add a \u201cCheaper\u201d badge on the 3-pack card",
        "Add a **Cheaper** badge on the 3-pack card",
        "Add a **Cheaper** badge rather than a plain card label",
        'Add a "Cheaper" badge so checkout feels faster than before',
        'Add a "Cheaper" badge to improve on the baseline card layout',
        "Show 'Cheaper' pill next to the annual plan",
        "Place a bare cheaper badge on the Pro tier",
        'Show "Cheaper" badge without a disclosed baseline',
        'Show "Cheaper" badge without any comparative price baseline',
    ],
)
def test_unanchored_cheaper_badge_caught(bad_cheaper):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Bundle selector | Contrast Effect & Anchoring | Unstyled tier list | {bad_cheaper} | Highlights bundle value directly beside single purchase |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, "cheaper")


@pytest.mark.parametrize(
    "good_cheaper",
    [
        'Show "20% cheaper than monthly billing" badge with annualized totals',
        'Show "Cheaper" pill with explicit baseline vs. 1-pack per-unit price',
        'Show "Cheaper" badge with disclosed comparative price baseline',
        'Remove bare "Cheaper" badge and show "Lowest per-unit cost vs. single pack"',
    ],
)
def test_anchored_and_negated_cheaper_badge_passes(good_cheaper):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Bundle selector | Contrast Effect & Anchoring | Bare badge draft | {good_cheaper} | Discloses the exact comparative baseline for every savings claim |
"""
    assert check_ux_psych.check_document(doc, mode="plan") == []


@pytest.mark.parametrize(
    "bad_hover",
    [
        "Add hover-only tooltip explaining foreign exchange fees",
        "Add a hover-only essential tooltip explaining foreign exchange fees",
        "Hide fabric notes inside hover-only sensory descriptors",
        "Ensure fee tooltips appear only on hover",
        "Keep FX breakdown visible only on hover",
        "Reveal fabric texture details on hover only",
        "Show fee disclosure on hover only next to the CTA",
        "Put plan cancellation terms in a hover-only disclosure",
    ],
)
def test_hover_only_essential_tooltips_caught(bad_hover):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Product card | Reciprocity & Value First | Sparse card layout | {bad_hover} | Provides extra product context while keeping cards compact |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, "hover-only")


@pytest.mark.parametrize(
    "good_hover",
    [
        "Replace hover-only tooltips with inline focus-accessible descriptions under each item",
        "Expose sensory descriptors inline and via keyboard-accessible disclosure toggles",
        "Ban hover-only disclosure and display FX fees directly inside the transfer summary",
        "Don't use hover-only tooltips for fee explanations",
        "Show tooltip on hover and keyboard focus alongside inline summary",
    ],
)
def test_accessible_and_negated_hover_disclosure_passes(good_hover):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Product card | Reciprocity & Value First | Hover-only info icon | {good_hover} | Keeps essential information reachable on touch and keyboard devices |
"""
    assert check_ux_psych.check_document(doc, mode="plan") == []


@pytest.mark.parametrize(
    ("mixed_clause", "expected_needle"),
    [
        ("Remove old banner and pre-select Subscribe & Save", "pre-selected recurring"),
        ("Ban generic copy and default to Subscribe & Save", "pre-selected recurring"),
        ("Eliminate clutter and set Subscribe & Save checked by default", "pre-selected recurring"),
        ("Remove dense card and put details in a hover-only tooltip", "hover-only"),
    ],
)
def test_strip_rejected_clauses_preserves_malicious_second_clause(mixed_clause, expected_needle):
    doc = f"""## UX Psychology Decisions

| Flow / Screen | Principle | Before / Baseline | Planned UX Change | Ethical Check |
|---|---|---|---|---|
| Checkout flow | Contrast Effect & Anchoring | Cluttered checkout card | {mixed_clause} | Keeps checkout layout focused on the primary action |
"""
    found = check_ux_psych.check_document(doc, mode="plan")
    assert problems_matching(found, expected_needle)


def test_verify_assets_zero_byte_reference_and_subdirectory_banned_filenames(tmp_path):
    skill = build_valid_skill_dir(tmp_path / "zero")
    (skill / "references" / "principles-and-examples.md").write_text("", encoding="utf-8")
    (skill / "references" / "extended-principles.md").write_text("", encoding="utf-8")
    found_zero = check_ux_psych.verify_assets(skill)
    assert problems_matching(found_zero, PRINCIPLES_PNGS[0])
    assert problems_matching(found_zero, EXTENDED_PNGS[0])

    skill_fn = build_valid_skill_dir(tmp_path / "fn")
    (skill_fn / "scripts" / ("mob" + "bin_helper.txt")).write_text("clean body\n", encoding="utf-8")
    found_fn = check_ux_psych.verify_assets(skill_fn)
    assert problems_matching(found_fn, "banned")





