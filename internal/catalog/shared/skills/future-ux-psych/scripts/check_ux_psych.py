#!/usr/bin/env python3
from __future__ import annotations

import argparse
import re
import struct
import sys
from pathlib import Path

PNG_MAGIC = b"\x89PNG\r\n\x1a\n"
MAX_PNG_BYTES = 10 * 1024 * 1024
MIN_PNG_WIDTH = 350
MAX_PNG_WIDTH = 700
MIN_PNG_HEIGHT = 750
MAX_PNG_HEIGHT = 1150

EXPECTED_ASSETS = (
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
)

BANNED_AD_TERMS = (
    "mob" + "bin",
    "uxpeak" + "+",
    "ux peak " + "plus",
    "uxpeak" + "20",
    "ux peak " + "20",
)

EXTRANEOUS_FILES = (
    "README.md",
    "CHANGELOG.md",
    "INSTALLATION_GUIDE.md",
)

CANONICAL_PRINCIPLE_PATTERNS = (
    re.compile(r"\bsmart\s+defaults?\b", re.IGNORECASE),
    re.compile(r"\b(?:goal\s+gradient|endowed\s+progress)\b", re.IGNORECASE),
    re.compile(r"\b(?:reciprocity|value\s+first)\b", re.IGNORECASE),
    re.compile(r"\b(?:ikea|endowment)\b", re.IGNORECASE),
    re.compile(r"\b(?:loss\s+aversion|status\s+quo)\b", re.IGNORECASE),
    re.compile(r"\b(?:contrast\s+effect|anchoring|contrast)\b", re.IGNORECASE),
)

PLAN_HEADING_RE = re.compile(r"^##\s+UX\s+Psychology\s+Decisions\b", re.IGNORECASE)
COPY_EDIT_HEADING_RE = re.compile(
    r"^##\s+(?:4\.\s+UX\s+Interaction\b|.*Lens\s+3\b)",
    re.IGNORECASE,
)
ANY_H2_RE = re.compile(r"^##\s+")
FENCE_RE = re.compile(r"^\s*(?:```|~~~)")

NA_LINE_RE = re.compile(r"^\s*(?:[-*]\s+)?(?:\*\*)?N/?A(?:\*\*)?\s*(?:—|--|-|:)\s*(.+?)\s*$", re.IGNORECASE)
BARE_NA_RE = re.compile(r"^\s*(?:[-*]\s+)?(?:\*\*)?N/?A(?:\*\*)?\s*$", re.IGNORECASE)

RUBBER_STAMP_ETHICAL = {
    "",
    "ok",
    "okay",
    "pass",
    "passed",
    "yes",
    "none",
    "good",
    "fine",
    "clean",
    "ethical",
    "-",
    "—",
    "--",
    "n/a",
    "na",
}

CONFIRMSHAMING_RE = re.compile(
    r"(?:"
    r"i['’]?ll\s+risk\s+it"
    r"|no\s+thanks,\s*i\s+prefer"
    r"|i\s+don['’]?t\s+want\s+to\s+save"
    r"|i\s+hate\s+saving"
    r"|i['’]?ll\s+stay\s+broke"
    r"|yes,\s*delete\s+my\s+files"
    r"|i['’]?ll\s+risk\s+losing"
    r")",
    re.IGNORECASE,
)

URGENCY_RE = re.compile(r"\b(?:countdown|timer|expires?\s+in\s+\d+)\b", re.IGNORECASE)
REAL_STAKES_RE = re.compile(
    r"\b(?:real|actual|verifiable|grace\s+period|billing\s+cycle|quota|scheduled|account)\b",
    re.IGNORECASE,
)

SMALL_PCT_RE = re.compile(
    r"(?:\b(?:just|only)\s+\d+(?:\.\d+)?%|\b\d+(?:\.\d+)?%\s+of\b)",
    re.IGNORECASE,
)
RECURRING_PRICE_RE = re.compile(
    r"\$\s*\d[\d,]*(?:\.\d+)?\s*(?:/\s*mo\b|/\s*month\b|per\s+month\b|a\s+month\b)",
    re.IGNORECASE,
)
ANNUAL_OR_LARGE_ANCHOR_RE = re.compile(
    r"(?:\bone[- ]time\b|/\s*yr\b|/\s*year\b|\bannual\b|\$\s*\d,\d{3,})",
    re.IGNORECASE,
)
NORMALIZED_ANNUAL_OR_TERM_PRICE_RE = re.compile(
    r"\$\s*\d[\d,]*(?:\.\d+)?\s*(?:/\s*yr\b|/\s*year\b|per\s+year\b|\bannual\b|\b\d+[- ]year\b|\btotal\b)",
    re.IGNORECASE,
)

FABRICATED_PROGRESS_RE = re.compile(
    r"\b(?:fake\s+progress|fabricated\s+step|invented\s+completion|artificial\s+progress)\b",
    re.IGNORECASE,
)

COPY_EDIT_ID_RE = re.compile(r"^U(\d+)$")


def extract_section(text: str, heading_re: re.Pattern[str]) -> str | None:
    lines = text.splitlines()
    in_fence = False
    capturing = False
    captured: list[str] = []
    for line in lines:
        if FENCE_RE.match(line):
            in_fence = not in_fence
            if capturing:
                captured.append(line)
            continue
        if not in_fence and ANY_H2_RE.match(line):
            if capturing:
                break
            if heading_re.match(line):
                capturing = True
                continue
        if capturing:
            captured.append(line)
    if not capturing:
        return None
    return "\n".join(captured)


def parse_markdown_tables(section_text: str) -> list[tuple[list[str], list[list[str]]]]:
    lines = section_text.splitlines()
    tables: list[tuple[list[str], list[list[str]]]] = []
    i = 0
    in_fence = False
    while i < len(lines):
        line = lines[i]
        if FENCE_RE.match(line):
            in_fence = not in_fence
            i += 1
            continue
        if not in_fence and line.strip().startswith("|") and i + 1 < len(lines):
            sep = lines[i + 1].strip()
            if sep.startswith("|") and re.fullmatch(r"[\|\s:\-]+", sep) and "-" in sep:
                headers = split_table_row(line)
                rows: list[list[str]] = []
                j = i + 2
                while j < len(lines) and lines[j].strip().startswith("|"):
                    row = split_table_row(lines[j])
                    if any(cell.strip() for cell in row):
                        rows.append(row)
                    j += 1
                tables.append((headers, rows))
                i = j
                continue
        i += 1
    return tables


def split_table_row(line: str) -> list[str]:
    stripped = line.strip()
    if stripped.startswith("|"):
        stripped = stripped[1:]
    if stripped.endswith("|"):
        stripped = stripped[:-1]
    return [cell.strip() for cell in stripped.split("|")]


def find_column(headers: list[str], patterns: tuple[str, ...]) -> int | None:
    lowered = [h.strip().lower() for h in headers]
    for idx, h in enumerate(lowered):
        for pat in patterns:
            if pat in h:
                return idx
    return None


def check_na_exemption(section_text: str) -> tuple[bool, list[str]]:
    for line in section_text.splitlines():
        if BARE_NA_RE.match(line):
            return True, ["N/A exemption must include a substantive reason (>=4 words), e.g. 'N/A — internal-only backend refactor'"]
        match = NA_LINE_RE.match(line)
        if match:
            reason = match.group(1).strip()
            words = re.findall(r"[A-Za-z0-9]+", reason)
            if len(words) < 4:
                return True, [f"N/A exemption reason is too short ({len(words)} words; require >=4 words): {reason!r}"]
            return True, []
    return False, []


def is_canonical_principle(cell: str) -> bool:
    return any(pat.search(cell) for pat in CANONICAL_PRINCIPLE_PATTERNS)


def check_ethical_cell(row_label: str, ethical_cell: str) -> list[str]:
    cleaned = ethical_cell.strip().strip("`*_ ")
    if cleaned.lower() in RUBBER_STAMP_ETHICAL:
        return [f"{row_label}: Ethical Check is empty or rubber-stamp ({ethical_cell!r}); explain why the UX stays ethical (>=4 words)"]
    words = re.findall(r"[A-Za-z0-9]+", cleaned)
    if len(words) < 4:
        return [f"{row_label}: Ethical Check is too brief ({len(words)} words; require >=4 words): {ethical_cell!r}"]
    return []


def check_after_cell_dark_patterns(row_label: str, before_cell: str, after_cell: str) -> list[str]:
    problems: list[str] = []
    if CONFIRMSHAMING_RE.search(after_cell):
        problems.append(
            f"{row_label}: confirmshaming dismiss copy detected in After/Planned UX Change cell; use neutral, respectful dismiss copy"
        )
    if URGENCY_RE.search(after_cell) and not REAL_STAKES_RE.search(after_cell):
        problems.append(
            f"{row_label}: ungrounded urgency/countdown timer detected in After/Planned UX Change cell without verifiable stakes"
        )
    if FABRICATED_PROGRESS_RE.search(after_cell):
        problems.append(
            f"{row_label}: fabricated/unearned progress detected in After/Planned UX Change cell; count a real completed user action"
        )
    row_context = f"{before_cell} {after_cell}"
    has_small_pct = bool(SMALL_PCT_RE.search(after_cell))
    has_recurring = bool(RECURRING_PRICE_RE.search(row_context))
    has_anchor = bool(ANNUAL_OR_LARGE_ANCHOR_RE.search(row_context))
    after_has_recurring = bool(RECURRING_PRICE_RE.search(after_cell))
    normalized_count = len(NORMALIZED_ANNUAL_OR_TERM_PRICE_RE.findall(after_cell))
    is_unit_normalized = normalized_count >= 2 or (not after_has_recurring and normalized_count >= 1)
    if has_small_pct and has_recurring and has_anchor and not is_unit_normalized:
        problems.append(
            f"{row_label}: contrast billing unit mismatch detected (recurring monthly price compared as a small percentage of a one-time or annual anchor without matching billing periods)"
        )
    return problems


def validate_plan_section(section_text: str) -> list[str]:
    is_na, na_problems = check_na_exemption(section_text)
    if is_na:
        return na_problems

    tables = parse_markdown_tables(section_text)
    if not tables:
        return ["UX Psychology Decisions section must contain a markdown table or an explicit 'N/A — <reason>' exemption"]

    headers, rows = tables[0]
    col_flow = find_column(headers, ("flow", "screen"))
    col_principle = find_column(headers, ("principle",))
    col_before = find_column(headers, ("before", "baseline", "current", "default"))
    col_after = find_column(headers, ("planned ux", "ux change", "after", "suggested"))
    col_ethical = find_column(headers, ("ethical",))

    problems: list[str] = []
    if col_flow is None:
        problems.append("UX Psychology Decisions table missing 'Flow / Screen' column")
    if col_principle is None:
        problems.append("UX Psychology Decisions table missing 'Principle' column")
    if col_before is None:
        problems.append("UX Psychology Decisions table missing 'Before / Baseline' column")
    if col_after is None:
        problems.append("UX Psychology Decisions table missing 'Planned UX Change' column")
    if col_ethical is None:
        problems.append("UX Psychology Decisions table missing 'Ethical Check' column")
    if problems:
        return problems

    if not rows:
        return ["UX Psychology Decisions table must contain at least one populated data row"]

    for idx, row in enumerate(rows, start=1):
        row_label = f"Plan row {idx}"
        padded = row + [""] * max(0, len(headers) - len(row))
        flow_cell = padded[col_flow].strip()
        principle_cell = padded[col_principle].strip()
        before_cell = padded[col_before].strip()
        after_cell = padded[col_after].strip()
        ethical_cell = padded[col_ethical].strip()

        if not flow_cell:
            problems.append(f"{row_label}: empty Flow / Screen cell")
        if not is_canonical_principle(principle_cell):
            problems.append(
                f"{row_label}: unrecognized UX principle {principle_cell!r}; cite one of the 6 canonical principles"
            )
        if not before_cell:
            problems.append(f"{row_label}: empty Before / Baseline cell")
        if not after_cell:
            problems.append(f"{row_label}: empty Planned UX Change cell")
        problems.extend(check_ethical_cell(row_label, ethical_cell))
        problems.extend(check_after_cell_dark_patterns(row_label, before_cell, after_cell))
    return problems


def validate_copy_edit_section(section_text: str) -> list[str]:
    is_na, na_problems = check_na_exemption(section_text)
    if is_na:
        return na_problems

    tables = parse_markdown_tables(section_text)
    if not tables:
        return ["Section 4 (UX Interaction & Decision Psychology) must contain a markdown table or an explicit 'N/A — <reason>' exemption"]

    headers, rows = tables[0]
    col_id = find_column(headers, ("#", "id"))
    col_loc = find_column(headers, ("location", "flow"))
    col_principle = find_column(headers, ("principle",))
    col_before = find_column(headers, ("before", "friction"))
    col_after = find_column(headers, ("after", "suggested"))
    col_ethical = find_column(headers, ("ethical",))

    problems: list[str] = []
    if col_id is None:
        problems.append("Section 4 table missing '#' ID column")
    if col_loc is None:
        problems.append("Section 4 table missing 'Location / Flow Step' column")
    if col_principle is None:
        problems.append("Section 4 table missing 'UX Principle' column")
    if col_before is None:
        problems.append("Section 4 table missing 'Before / Friction' column")
    if col_after is None:
        problems.append("Section 4 table missing 'After / Suggested Change' column")
    if col_ethical is None:
        problems.append("Section 4 table missing 'Ethical Check' column")
    if problems:
        return problems

    if not rows:
        return ["Section 4 table must contain at least one populated U1..UN row"]

    seen_ids: list[int] = []
    for idx, row in enumerate(rows, start=1):
        padded = row + [""] * max(0, len(headers) - len(row))
        id_cell = padded[col_id].strip().strip("`*_ ")
        row_label = f"Row {id_cell or idx}"
        m = COPY_EDIT_ID_RE.match(id_cell)
        if not m:
            problems.append(f"{row_label}: ID must match U1, U2, ... (got {id_cell!r})")
        else:
            seen_ids.append(int(m.group(1)))

        loc_cell = padded[col_loc].strip()
        principle_cell = padded[col_principle].strip()
        before_cell = padded[col_before].strip()
        after_cell = padded[col_after].strip()
        ethical_cell = padded[col_ethical].strip()

        if not loc_cell:
            problems.append(f"{row_label}: empty Location / Flow Step cell")
        if not is_canonical_principle(principle_cell):
            problems.append(
                f"{row_label}: unrecognized UX principle {principle_cell!r}; cite one of the 6 canonical principles"
            )
        if not before_cell:
            problems.append(f"{row_label}: empty Before / Friction cell")
        if not after_cell:
            problems.append(f"{row_label}: empty After / Suggested Change cell")
        problems.extend(check_ethical_cell(row_label, ethical_cell))
        problems.extend(check_after_cell_dark_patterns(row_label, before_cell, after_cell))

    if seen_ids:
        for num in sorted({n for n in seen_ids if seen_ids.count(n) > 1}):
            problems.append(f"Row U{num}: duplicate ID")
        present = set(seen_ids)
        for expected in range(1, max(seen_ids) + 1):
            if expected not in present:
                problems.append(f"Row U{expected}: missing — IDs must run U1, U2, ... with no gaps")

    return problems


def check_document(text: str, mode: str = "auto") -> list[str]:
    if mode not in ("auto", "plan", "copy-edit"):
        return [f"Unsupported mode: {mode!r}"]

    plan_sec = extract_section(text, PLAN_HEADING_RE)
    copy_sec = extract_section(text, COPY_EDIT_HEADING_RE)

    if mode == "plan":
        if plan_sec is None:
            return ["Missing '## UX Psychology Decisions' section"]
        return validate_plan_section(plan_sec)

    if mode == "copy-edit":
        if copy_sec is None:
            return ["Missing '## 4. UX Interaction & Decision Psychology Suggestions' section"]
        return validate_copy_edit_section(copy_sec)

    problems: list[str] = []
    if plan_sec is not None:
        problems.extend(validate_plan_section(plan_sec))
    if copy_sec is not None:
        problems.extend(validate_copy_edit_section(copy_sec))
    if plan_sec is None and copy_sec is None:
        is_na, na_problems = check_na_exemption(text)
        if is_na:
            return na_problems
        return ["No UX Psychology section found ('## UX Psychology Decisions' or '## 4. UX Interaction ...')"]
    return problems


def verify_assets(skill_dir: Path) -> list[str]:
    problems: list[str] = []
    if not skill_dir.is_dir():
        return [f"Skill directory does not exist: {skill_dir}"]

    for extra in EXTRANEOUS_FILES:
        if (skill_dir / extra).exists():
            problems.append(f"Extraneous file present: {extra}")

    skill_md = skill_dir / "SKILL.md"
    if not skill_md.is_file():
        problems.append("Missing SKILL.md")
        skill_text = ""
    else:
        skill_bytes = skill_md.read_bytes()
        skill_text = skill_bytes.decode("utf-8")
        skill_lines = skill_text.splitlines()
        if len(skill_lines) >= 300:
            problems.append(f"SKILL.md has {len(skill_lines)} lines (must be <300)")
        if len(skill_bytes) >= 12000:
            problems.append(f"SKILL.md is {len(skill_bytes)} bytes (must be <12000)")
        if "references/principles-and-examples.md" not in skill_text:
            problems.append("SKILL.md missing link to references/principles-and-examples.md")
        if "references/worked-examples.md" not in skill_text:
            problems.append("SKILL.md missing link to references/worked-examples.md")
        if "uxpeak" not in skill_text.lower() or "2TlIg3VokY8" not in skill_text:
            problems.append("SKILL.md missing source attribution (uxpeak + 2TlIg3VokY8)")

    refs_dir = skill_dir / "references"
    total_md_lines = len(skill_text.splitlines())
    principles_text = ""
    if not refs_dir.is_dir():
        problems.append("Missing references/ directory")
    else:
        for child in sorted(refs_dir.iterdir()):
            if child.is_dir():
                problems.append(f"references/{child.name}: references must be one level deep (no subdirectories)")
            elif child.suffix == ".md":
                md_text = child.read_text(encoding="utf-8")
                total_md_lines += len(md_text.splitlines())
                if child.name == "principles-and-examples.md":
                    principles_text = md_text
        if not (refs_dir / "principles-and-examples.md").is_file():
            problems.append("Missing references/principles-and-examples.md")
        if not (refs_dir / "worked-examples.md").is_file():
            problems.append("Missing references/worked-examples.md")

    if total_md_lines >= 1500:
        problems.append(f"Total SKILL.md + references/*.md is {total_md_lines} lines (must be <1500)")

    assets_dir = skill_dir / "assets"
    if not assets_dir.is_dir():
        problems.append("Missing assets/ directory")
    else:
        for asset_name in EXPECTED_ASSETS:
            asset_path = assets_dir / asset_name
            if not asset_path.is_file():
                problems.append(f"Missing required asset: assets/{asset_name}")
            else:
                data = asset_path.read_bytes()
                if len(data) >= MAX_PNG_BYTES:
                    problems.append(f"assets/{asset_name}: size {len(data)} bytes exceeds 10 MiB limit")
                if len(data) < 24 or data[:8] != PNG_MAGIC or data[12:16] != b"IHDR":
                    problems.append(f"assets/{asset_name}: invalid PNG magic or IHDR header")
                else:
                    width, height = struct.unpack(">II", data[16:24])
                    if not (MIN_PNG_WIDTH <= width <= MAX_PNG_WIDTH and MIN_PNG_HEIGHT <= height <= MAX_PNG_HEIGHT):
                        problems.append(
                            f"assets/{asset_name}: dimensions {width}x{height} outside allowed {MIN_PNG_WIDTH}-{MAX_PNG_WIDTH}x{MIN_PNG_HEIGHT}-{MAX_PNG_HEIGHT}"
                        )
            rel_link = f"../assets/{asset_name}"
            if principles_text and rel_link not in principles_text:
                problems.append(f"references/principles-and-examples.md missing relative image link {rel_link}")

        for entry in sorted(assets_dir.iterdir()):
            low_name = entry.name.lower()
            for term in BANNED_AD_TERMS:
                if term in low_name:
                    problems.append(f"assets/{entry.name}: contains banned ad/promo term")

    for path in sorted(skill_dir.rglob("*")):
        if not path.is_file():
            continue
        if path.suffix == ".md" or (path.suffix == ".py" and not path.name.startswith("test_")):
            content_low = path.read_text(encoding="utf-8", errors="ignore").lower()
            for term in BANNED_AD_TERMS:
                if term in content_low:
                    rel = path.relative_to(skill_dir)
                    problems.append(f"{rel}: contains banned ad/promo term")

    return problems


def parse_args(argv: list[str]) -> argparse.Namespace | None:
    parser = argparse.ArgumentParser(
        prog="check_ux_psych.py",
        description="Validate UX Psychology Decisions tables, /copy-edit Lens 3 reports, and skill assets.",
    )
    parser.add_argument(
        "--mode",
        choices=("auto", "plan", "copy-edit"),
        default="auto",
        help="Validation mode for document checks.",
    )
    parser.add_argument(
        "--verify-assets",
        metavar="SKILL_DIR",
        help="Verify future-ux-psych assets, references, line/byte budgets, attribution, and banned terms.",
    )
    parser.add_argument(
        "target",
        nargs="?",
        help="Markdown file to check, or '-' to read from stdin.",
    )
    try:
        args = parser.parse_args(argv)
    except SystemExit:
        return None
    if args.verify_assets and args.target:
        print("check_ux_psych.py: pass either --verify-assets SKILL_DIR or FILE|-", file=sys.stderr)
        return None
    if not args.verify_assets and not args.target:
        print("usage: check_ux_psych.py [--mode auto|plan|copy-edit] FILE|- | --verify-assets SKILL_DIR", file=sys.stderr)
        return None
    return args


def main(argv: list[str]) -> int:
    args = parse_args(argv)
    if args is None:
        return 2

    if args.verify_assets:
        skill_dir = Path(args.verify_assets)
        if not skill_dir.is_dir():
            print(f"check_ux_psych.py: no such directory: {skill_dir}", file=sys.stderr)
            return 2
        problems = verify_assets(skill_dir)
    else:
        if args.target == "-":
            text = sys.stdin.read()
        else:
            path = Path(args.target)
            if not path.is_file():
                print(f"check_ux_psych.py: no such file: {path}", file=sys.stderr)
                return 2
            text = path.read_text(encoding="utf-8")
        problems = check_document(text, mode=args.mode)

    for problem in problems:
        print(problem)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
