#!/usr/bin/env python3
from __future__ import annotations

import argparse
import os
import re
import struct
import sys
from pathlib import Path

PNG_MAGIC = b"\x89PNG\r\n\x1a\n"
MAX_PNG_BYTES = 10 * 1024 * 1024
MAX_TEXT_BYTES = 2 * 1024 * 1024
MIN_PNG_WIDTH = 350
MAX_PNG_WIDTH = 700
MIN_PNG_HEIGHT = 750
MAX_PNG_HEIGHT = 1150

PRINCIPLES_ASSETS = (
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

EXTENDED_ASSETS = (
    "07-trial-safety-net-before.png",
    "07-trial-safety-net-after.png",
    "08-pre-action-preview-before.png",
    "08-pre-action-preview-after.png",
    "09-actionable-empty-state-before.png",
    "09-actionable-empty-state-after.png",
)

EXPECTED_ASSETS = PRINCIPLES_ASSETS + EXTENDED_ASSETS

REQUIRED_REFERENCES = (
    "principles-and-examples.md",
    "extended-principles.md",
    "visual-hierarchy-checklist.md",
    "worked-examples.md",
)

BANNED_AD_TERMS = (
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
)

BANNED_SCAN_SUFFIXES = {".md", ".txt", ".py", ".sh", ".yaml", ".yml", ".json", ".html"}

EXTRANEOUS_FILES = (
    "README.md",
    "CHANGELOG.md",
    "INSTALLATION_GUIDE.md",
)

CONTRAST_PRINCIPLE_RE = re.compile(r"\b(?:contrast\s+effect|anchoring|contrast)\b", re.IGNORECASE)

CANONICAL_PRINCIPLE_PATTERNS = (
    re.compile(r"\bsmart\s+defaults?\b", re.IGNORECASE),
    re.compile(r"\b(?:goal\s+gradient|endowed\s+progress)\b", re.IGNORECASE),
    re.compile(r"\b(?:reciprocity|value\s+first)\b", re.IGNORECASE),
    re.compile(r"\b(?:ikea|endowment)\b", re.IGNORECASE),
    re.compile(r"\b(?:loss\s+aversion|status\s+quo)\b", re.IGNORECASE),
    CONTRAST_PRINCIPLE_RE,
    re.compile(r"\b(?:proactive\s+trial|trial\s+(?:(?:&|and)\s+commitment\s+)?safety\s+net|commitment\s+safety\s+net)\b", re.IGNORECASE),
    re.compile(r"\b(?:pre[- ]action\s+(?:impact\s+)?preview|impact\s+preview|evaluative\s+ease|recognition\s+anchors?)\b", re.IGNORECASE),
    re.compile(r"\b(?:actionable\s+empty\s+states?|empty\s+states?|lifecycle\s+density)\b", re.IGNORECASE),
)

PLAN_HEADING_RE = re.compile(r"^##\s+UX\s+Psychology\s+Decisions\b", re.IGNORECASE)
COPY_EDIT_HEADING_RE = re.compile(
    r"^##[ \t]+(?:4\.[ \t]+UX[ \t]+Interaction\b|(?:\S[^\n]*?)?Lens[ \t]+3\b)",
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
    r"i(?:['’]|\s+wi)?ll\s+risk\s+(?:it|losing)"
    r"|no(?:\s+thanks)?,?\s+i\s+(?:prefer|don['’]?t\s+(?:want|need|care)|hate|like\s+paying|['’]?ll\s+pass\s+on)"
    r"|i\s+(?:don['’]?t\s+(?:want|need)\s+to\s+save|hate\s+saving|['’]?ll\s+stay\s+broke)"
    r"|i(?:['’]?d|\s+would)\s+rather\s+(?:lose|risk|pay\s+more)"
    r"|yes,?\s+delete\s+my\s+files"
    r"|continue\s+without\s+(?:protection|saving)"
    r")",
    re.IGNORECASE,
)

FAKE_URGENCY_RE = re.compile(
    r"\b(?:fake|artificial|fabricated)\s+(?:[\w-]+\s+){0,3}(?:urgency|countdown|timer|scarcity)\b",
    re.IGNORECASE,
)
URGENCY_RE = re.compile(
    r"\b(?:countdown|timer|(?:expires?|ends?|closing)\s+in\s+\d+|only\s+\d+\s+(?:spots?|seats?)\s+left|limited[- ]time)\b",
    re.IGNORECASE,
)
REAL_STAKES_RE = re.compile(
    r"\b(?:grace\s+period|billing[- ]cycle|quota|retention\s+(?:cutoff|date|window)|scheduled\s+(?:archive|deletion)|account\s+(?:policy|retention|deletion|archive|quota|expiration))\b",
    re.IGNORECASE,
)
CLOCK_RANGE_OR_MERIDIEM_RE = re.compile(
    r"\b\d{1,2}:\d{2}\s*(?:[-–—]\s*\d{1,2}:\d{2}|[ap]\.?m\.?\b)",
    re.IGNORECASE,
)
MMSS_TIMER_RE = re.compile(r"\b\d{1,2}:\d{2}\b")
MMSS_URGENCY_CONTEXT_RE = re.compile(
    r"\b(?:urgency|countdown|timer|expires?|offer)\b",
    re.IGNORECASE,
)
CLAUSE_BOUNDARY_RE = re.compile(
    r"(\.(?!\d)|[;!?\n]|,(?!\d{3}(?:\D|$))|\s+(?:—|--)\s+|\b(?:with|to|by)\b|"
    r"\b(?:and|but)\s+(?=(?:show|display|add|use|render|place|keep|include|offer|present|"
    r"pre[- ]?select|pre[- ]?check|default|auto[- ]?select|set|enable|put|hide|reveal|"
    r"attach|apply|introduce|label|mark|trigger|turn|switch|highlight)\b))",
    re.IGNORECASE,
)
REJECTION_HEAD_RE = re.compile(
    r"^[\s*_(\[]*(?:reject(?:s|ed|ing)?|remove(?:s|d|ing)?|replace(?:s|d|ing)?|ban(?:s|ned|ning)?|forbid(?:s|ding|den)?|drop(?:s|ped|ping)?|eliminate(?:s|d|ing)?|avoid(?:s|ed|ing)?|do\s+not|don['’]t|never|no(?!\s+(?:thanks\b|i(?:\b|['’])))|zero)\b\s+\S",
    re.IGNORECASE,
)

PRICING_CONTEXT_RE = re.compile(
    r"(?:[$€£]\s*\d|\b(?:price|pricing|plan|plans|purchase|billing|billed|protection|add-?on|warranty|tier|cost|annual|yearly|monthly|subscription|checkout|upgrade)\b)",
    re.IGNORECASE,
)
PCT_RE = re.compile(r"(?<!\d)(\d+(?:\.\d+)?)\s*%")
RECURRING_PRICE_RE = re.compile(
    r"[$€£]\s*(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?)\s*(?:/\s*(?:mo|month|wk|week)\b|(?:per|a)\s+(?:month|week)\b|\b(?:monthly|weekly)\b)",
    re.IGNORECASE,
)
ANCHOR_PRICE_RE = re.compile(
    r"[$€£]\s*(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d{4,}(?:\.\d+)?)(?!\s*(?:/\s*(?:mo|month|wk|week)\b|(?:per|a)\s+(?:month|week)\b|\b(?:monthly|weekly)\b))\b"
    r"|[$€£]\s*(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?)\s*(?:/\s*(?:yr|year)\b|per\s+year\b|annually\b|annual\b|one[- ]time\b|for\s+\d+\s+years?\b|\d+[- ]year\b|total\b)",
    re.IGNORECASE,
)
ANNUAL_OR_LARGE_ANCHOR_RE = re.compile(
    r"(?:\bone[- ]time\b|/\s*(?:yr|year)\b|\b(?:per\s+year|annually|annual)\b|[$€£]\s*(?:\d{1,3}(?:,\d{3})+|\d{4,})(?!\s*(?:/\s*(?:mo|month|wk|week)\b|(?:per|a)\s+(?:month|week)\b|\b(?:monthly|weekly)\b))\b)",
    re.IGNORECASE,
)
NORMALIZED_ANNUAL_OR_TERM_PRICE_RE = re.compile(
    r"[$€£]\s*(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?)\s*(?:/\s*(?:yr|year)\b|per\s+year\b|annually\b|annual\b|for\s+\d+\s+years?\b|\d+[- ]year\b|one[- ]time\b|total\b)",
    re.IGNORECASE,
)
ANCHOR_INTRO_RE = re.compile(
    r"(?:\b(?:of|below|beside|alongside|against|versus|vs\.?|next\s+to|compared\s+to)\s+(?:your\s+|the\s+|a\s+)?)$",
    re.IGNORECASE,
)

FABRICATED_PROGRESS_RE = re.compile(
    r"\b(?:fake\s+progress|fabricated\s+step|invented\s+completion|artificial\s+progress)\b",
    re.IGNORECASE,
)

_MD_WRAP = r"[\"'‘’“”`*]{0,2}"
_NEG_RECURRING_GUARD = (
    r"(?!one[- ]?time\b|single[- ]?(?:purchase|pack|buy)\b|uncheck|unselect|deselect|"
    r"disabled\b|off\b|not\b|never\b|instead\b|rather\b)"
)
_RECURRING_TERMS = (
    r"(?:subscribe\s*(?:&|and)\s*save"
    r"|recurring\s+(?:billing|subscription|plan|add-?on|charge)"
    r"|auto[- ]?renew(?:al|ing)?"
    r"|(?:monthly|annual|yearly)\s+subscription(?:\s+(?:option|plan|add-?on|tier|card))?"
    r"|subscription(?:\s+(?:option|plan|add-?on|tier|card))?)"
)

PRESELECTED_RECURRING_RE = re.compile(
    r"(?:"
    r"\b(?:pre[- ]?select(?:ed|ing|s)?|pre[- ]?check(?:ed|ing|s)?|default(?:ed|ing|s)?\s+to|auto[- ]?select(?:ed|ing|s)?|opt(?:ed)?[- ]?in\s+by\s+default)\s+"
    r"(?:" + _MD_WRAP + _NEG_RECURRING_GUARD + r"[\w&-]+" + _MD_WRAP + r"\s+){0,4}"
    + _MD_WRAP + _RECURRING_TERMS + r"\b"
    r"|\b" + _RECURRING_TERMS + r"\b" + _MD_WRAP + r"\s+"
    r"(?:" + _MD_WRAP + _NEG_RECURRING_GUARD + r"[\w&-]+" + _MD_WRAP + r"\s+){0,4}"
    + _MD_WRAP
    + r"\b(?:pre[- ]?select(?:ed)?|pre[- ]?check(?:ed)?|checked\s+by\s+default|selected\s+by\s+default|enabled\s+by\s+default|on\s+by\s+default)\b"
    r")",
    re.IGNORECASE,
)

FICTITIOUS_STRIKETHROUGH_RE = re.compile(
    r"\b(?:fictitious|fake|fabricated|invented|inflated|made[- ]?up|ungrounded)\s+"
    r"(?:[\w-]+\s+){0,3}(?:strikethrough|strike[- ]?through|crossed[- ]?out|reference\s+price|anchor\s+price)\b",
    re.IGNORECASE,
)

STRIKETHROUGH_PRICE_RE = re.compile(
    r"(?:"
    r"~~\s*[$€£]\s*\d[\d,]*(?:\.\d+)?\s*~~"
    r"|\b(?:strikethrough|strike[- ]?through|crossed[- ]?out|slashed)\s+"
    r"(?:[\w$€£,.\"'‘’“”`*-]+\s+){0,4}[\"'‘’“”`*]{0,2}(?:\b(?:prices?|anchors?|was|list|msrp|rrp|values?|rates?)\b|[$€£]\s*\d)"
    r"|(?:\b(?:prices?|anchors?)\b|[$€£]\s*\d[\d,]*(?:\.\d+)?)[\"'‘’“”`*]{0,2}\s+"
    r"(?:[\w\"'‘’“”`*-]+\s+){0,3}\b(?:strikethrough|strike[- ]?through|crossed[- ]?out|slashed)\b"
    r")",
    re.IGNORECASE,
)

STRIKETHROUGH_PRICING_CONTEXT_RE = re.compile(
    r"(?:[$€£]\s*\d|\b(?:prices?|pricing|rates?|msrp|rrp|plan|plans|purchase|billing|billed|protection|add-?on|warranty|tier|cost|annual|yearly|monthly|subscription|checkout|upgrade)\b)",
    re.IGNORECASE,
)

_STRONG_PROVENANCE = r"(?:verifiable|verified|historical|documented)"
_PROVENANCE_ADJ = r"(?:verifiable|verified|historical|prior|previous|regular|documented|original|30[- ]day)"
_PRICE_NOUN = r"(?:prices?|pricing|rates?|msrp|rrp|anchors?|strikethrough|strike[- ]?through|crossed[- ]?out|list|was[- ]?prices?|reference)"

GROUNDED_PRICE_PROVENANCE_RE = re.compile(
    r"(?:"
    r"\b" + _PROVENANCE_ADJ + r"\s+(?:(?!trial\b|checkout\b|promo\b|sale\b)[\w-]+\s+){0,3}" + _PRICE_NOUN + r"\b"
    r"|\b" + _PRICE_NOUN + r"\s+(?:[\w-]+\s+){0,3}" + _STRONG_PROVENANCE + r"\b"
    r")",
    re.IGNORECASE,
)

UNANCHORED_CHEAPER_RE = re.compile(
    r"(?:[\"'‘’“”`*]+\s*cheaper!?\s*[\"'‘’“”`*]+"
    r"|\bbare\s+cheaper!?\s+(?:badge|pill|tag|label)\b"
    r"|\bcheaper!?\s+(?:badge|pill|tag|label)\b)",
    re.IGNORECASE,
)

NON_PRICE_THAN_RE = re.compile(
    r"\b(?:rather|faster|better|clearer|easier|simpler|other)\s+than\b",
    re.IGNORECASE,
)

COMPARATIVE_BASELINE_RE = re.compile(
    r"(?:"
    r"\bthan\b"
    r"|\blowest\s+(?:per[- ]unit|cost|price|rate)\b"
    r"|\b(?:explicit|disclosed|comparative|comparison|price|pricing|cost|billing)\s+(?:[\w-]+\s+){0,1}baseline\b"
    r"|\b(?:vs\.?|versus|compared\s+to|per[- ]unit|annualized)\b"
    r")",
    re.IGNORECASE,
)

MISSING_BASELINE_RE = re.compile(
    r"\b(?:without|no|missing|lacking|unanchored)\s+(?:[\w-]+\s+){0,4}baseline\b",
    re.IGNORECASE,
)

HOVER_ONLY_RE = re.compile(
    r"\b(?:"
    r"hover[- ]only\s+(?:[\w-]+\s+){0,2}"
    r"(?:tooltips?|disclosures?|hints?|help|details?|info(?:rmation)?|labels?|descriptions?|descriptors?|popovers?|overlays?|captions?|specs?|cards?|panels?|pricing|fees?|terms|notes?|copy|text)"
    r"|on\s+hover\s+only"
    r"|only\s+(?:(?:shown|visible|revealed|displayed|appear(?:s|ing)?|available)\s+)?on\s+hover"
    r"|(?:shown|visible|revealed|displayed|appear(?:s|ing)?|available)\s+only\s+on\s+hover"
    r")\b",
    re.IGNORECASE,
)

COPY_EDIT_ID_RE = re.compile(r"^U([1-9]\d*)$")


def _parse_amount(raw: str) -> float:
    return float(raw.replace(",", ""))


def _read_bytes_bounded(path: Path, max_bytes: int = MAX_TEXT_BYTES) -> bytes:
    with path.open("rb") as f:
        data = f.read(max_bytes + 1)
    if len(data) > max_bytes:
        raise ValueError(f"{path}: exceeds {max_bytes} byte limit")
    return data


def _read_text_bounded(path: Path, max_bytes: int = MAX_TEXT_BYTES) -> str:
    return _read_bytes_bounded(path, max_bytes=max_bytes).decode("utf-8")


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
    if stripped.endswith("|") and not stripped.endswith(r"\|"):
        stripped = stripped[:-1]
    return [cell.strip().replace(r"\|", "|") for cell in re.split(r"(?<!\\)\|", stripped)]


def find_column(headers: list[str], patterns: tuple[str, ...]) -> int | None:
    lowered = [h.strip().lower() for h in headers]
    for idx, h in enumerate(lowered):
        for pat in patterns:
            if pat == "#":
                if h == "#" or re.search(r"(?:^|[\s/])#(?:[\s/]|$)", h):
                    return idx
            elif re.search(rf"\b{re.escape(pat)}\b", h):
                return idx
    return None


def check_na_exemption(section_text: str) -> tuple[bool, list[str]]:
    in_fence = False
    for line in section_text.splitlines():
        if FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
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


def _has_contrast_unit_mismatch(principle_cell: str, before_cell: str, after_cell: str) -> bool:
    is_contrast_principle = bool(CONTRAST_PRINCIPLE_RE.search(principle_cell))
    if not is_contrast_principle and not PRICING_CONTEXT_RE.search(after_cell):
        return False

    pct_values = [float(m.group(1)) for m in PCT_RE.finditer(after_cell) if float(m.group(1)) > 0]
    if not pct_values:
        return False

    row_context = f"{before_cell} {after_cell}"
    recurring_prices = [_parse_amount(m.group(1)) for m in RECURRING_PRICE_RE.finditer(row_context)]
    anchor_prices = [
        _parse_amount(m.group(1) or m.group(2))
        for m in ANCHOR_PRICE_RE.finditer(row_context)
    ]

    for recurring in recurring_prices:
        if recurring <= 0:
            continue
        for anchor in anchor_prices:
            if anchor >= 10 * recurring:
                expected_pct = (recurring / anchor) * 100.0
                if any(abs(expected_pct - pct) <= 0.5 for pct in pct_values):
                    return True

    small_pcts = [pct for pct in pct_values if pct < 10.0]
    has_recurring = bool(recurring_prices)
    has_anchor = bool(anchor_prices) or bool(ANNUAL_OR_LARGE_ANCHOR_RE.search(row_context))
    has_normalized_addon = any(
        not ANCHOR_INTRO_RE.search(after_cell[: m.start()])
        for m in NORMALIZED_ANNUAL_OR_TERM_PRICE_RE.finditer(after_cell)
    )
    if small_pcts and has_recurring and has_anchor and not has_normalized_addon:
        return True
    return False


def _strip_rejected_clauses(text: str) -> str:
    parts = CLAUSE_BOUNDARY_RE.split(text)
    kept: list[str] = []
    for idx, part in enumerate(parts):
        if idx % 2 == 1:
            kept.append(part)
        elif not REJECTION_HEAD_RE.match(part):
            kept.append(part)
    return "".join(kept)


def _has_explicit_mmss_countdown(text: str) -> bool:
    cleaned = CLOCK_RANGE_OR_MERIDIEM_RE.sub(" ", text)
    return bool(MMSS_TIMER_RE.search(cleaned) and MMSS_URGENCY_CONTEXT_RE.search(cleaned))


def _has_unanchored_cheaper_badge(text: str) -> bool:
    if not UNANCHORED_CHEAPER_RE.search(text):
        return False
    without_missing = MISSING_BASELINE_RE.sub(" ", text)
    without_non_price = NON_PRICE_THAN_RE.sub(" ", without_missing)
    return not COMPARATIVE_BASELINE_RE.search(without_non_price)


def _has_ungrounded_strikethrough_price(text: str) -> bool:
    if FICTITIOUS_STRIKETHROUGH_RE.search(text):
        return True
    if not STRIKETHROUGH_PRICE_RE.search(text):
        return False
    if not STRIKETHROUGH_PRICING_CONTEXT_RE.search(text):
        return False
    return not GROUNDED_PRICE_PROVENANCE_RE.search(text)


def check_after_cell_dark_patterns(
    row_label: str,
    principle_cell: str,
    before_cell: str,
    after_cell: str,
) -> list[str]:
    cleaned_after = _strip_rejected_clauses(after_cell)
    problems: list[str] = []
    if CONFIRMSHAMING_RE.search(cleaned_after):
        problems.append(
            f"{row_label}: confirmshaming dismiss copy detected in After/Planned UX Change cell; use neutral, respectful dismiss copy"
        )
    if (
        FAKE_URGENCY_RE.search(cleaned_after)
        or _has_explicit_mmss_countdown(cleaned_after)
        or (URGENCY_RE.search(cleaned_after) and not REAL_STAKES_RE.search(cleaned_after))
    ):
        problems.append(
            f"{row_label}: ungrounded urgency/countdown timer detected in After/Planned UX Change cell without verifiable stakes"
        )
    if FABRICATED_PROGRESS_RE.search(cleaned_after):
        problems.append(
            f"{row_label}: fabricated/unearned progress detected in After/Planned UX Change cell; count a real completed user action"
        )
    if _has_contrast_unit_mismatch(principle_cell, before_cell, cleaned_after):
        problems.append(
            f"{row_label}: contrast billing unit mismatch detected (recurring monthly price compared as a small percentage of a one-time or annual anchor without matching billing periods)"
        )
    if PRESELECTED_RECURRING_RE.search(cleaned_after):
        problems.append(
            f"{row_label}: pre-selected recurring billing/subscription detected in After/Planned UX Change cell; default to One-Time or unselected"
        )
    if _has_ungrounded_strikethrough_price(cleaned_after):
        problems.append(
            f"{row_label}: ungrounded or fictitious strikethrough reference price detected in After/Planned UX Change cell; cite verifiable prior or regular pricing"
        )
    if _has_unanchored_cheaper_badge(cleaned_after):
        problems.append(
            f"{row_label}: unanchored 'Cheaper' badge detected in After/Planned UX Change cell; disclose an explicit comparative baseline"
        )
    if HOVER_ONLY_RE.search(cleaned_after):
        problems.append(
            f"{row_label}: hover-only essential tooltip/disclosure detected in After/Planned UX Change cell; expose inline or via focus/tap disclosure"
        )
    return problems


def validate_plan_section(section_text: str) -> list[str]:
    tables = parse_markdown_tables(section_text)
    if not tables:
        is_na, na_problems = check_na_exemption(section_text)
        if is_na:
            return na_problems
        return ["UX Psychology Decisions section must contain a markdown table or an explicit 'N/A — <reason>' exemption"]

    problems: list[str] = []
    for table_idx, (headers, rows) in enumerate(tables, start=1):
        table_prefix = f"Table {table_idx} " if len(tables) > 1 else ""
        col_flow = find_column(headers, ("flow", "screen"))
        col_principle = find_column(headers, ("principle",))
        col_before = find_column(headers, ("before", "baseline", "current", "default"))
        col_after = find_column(headers, ("planned ux", "ux change", "after", "suggested"))
        col_ethical = find_column(headers, ("ethical",))

        table_problems: list[str] = []
        if col_flow is None:
            table_problems.append(f"{table_prefix}UX Psychology Decisions table missing 'Flow / Screen' column")
        if col_principle is None:
            table_problems.append(f"{table_prefix}UX Psychology Decisions table missing 'Principle' column")
        if col_before is None:
            table_problems.append(f"{table_prefix}UX Psychology Decisions table missing 'Before / Baseline' column")
        if col_after is None:
            table_problems.append(f"{table_prefix}UX Psychology Decisions table missing 'Planned UX Change' column")
        if col_ethical is None:
            table_problems.append(f"{table_prefix}UX Psychology Decisions table missing 'Ethical Check' column")
        if table_problems:
            problems.extend(table_problems)
            continue

        resolved_cols = [col_flow, col_principle, col_before, col_after, col_ethical]
        if len(set(resolved_cols)) != len(resolved_cols):
            problems.append(
                f"{table_prefix}UX Psychology Decisions table has duplicate column binding (required fields must map to distinct columns)"
            )
            continue

        if not rows:
            problems.append(f"{table_prefix}UX Psychology Decisions table must contain at least one populated data row")
            continue

        for idx, row in enumerate(rows, start=1):
            row_label = f"{table_prefix}Plan row {idx}"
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
                    f"{row_label}: unrecognized UX principle {principle_cell!r}; cite one of the 9 canonical principles"
                )
            if not before_cell:
                problems.append(f"{row_label}: empty Before / Baseline cell")
            if not after_cell:
                problems.append(f"{row_label}: empty Planned UX Change cell")
            problems.extend(check_ethical_cell(row_label, ethical_cell))
            problems.extend(check_after_cell_dark_patterns(row_label, principle_cell, before_cell, after_cell))
    return problems


def validate_copy_edit_section(section_text: str) -> list[str]:
    tables = parse_markdown_tables(section_text)
    if not tables:
        is_na, na_problems = check_na_exemption(section_text)
        if is_na:
            return na_problems
        return ["Section 4 (UX Interaction & Decision Psychology) must contain a markdown table or an explicit 'N/A — <reason>' exemption"]

    problems: list[str] = []
    seen_ids: list[int] = []
    for table_idx, (headers, rows) in enumerate(tables, start=1):
        table_prefix = f"Table {table_idx} " if len(tables) > 1 else ""
        col_id = find_column(headers, ("#", "id"))
        col_loc = find_column(headers, ("location", "flow"))
        col_principle = find_column(headers, ("principle",))
        col_before = find_column(headers, ("before", "friction"))
        col_after = find_column(headers, ("after", "suggested"))
        col_ethical = find_column(headers, ("ethical",))

        table_problems: list[str] = []
        if col_id is None:
            table_problems.append(f"{table_prefix}Section 4 table missing '#' ID column")
        if col_loc is None:
            table_problems.append(f"{table_prefix}Section 4 table missing 'Location / Flow Step' column")
        if col_principle is None:
            table_problems.append(f"{table_prefix}Section 4 table missing 'UX Principle' column")
        if col_before is None:
            table_problems.append(f"{table_prefix}Section 4 table missing 'Before / Friction' column")
        if col_after is None:
            table_problems.append(f"{table_prefix}Section 4 table missing 'After / Suggested Change' column")
        if col_ethical is None:
            table_problems.append(f"{table_prefix}Section 4 table missing 'Ethical Check' column")
        if table_problems:
            problems.extend(table_problems)
            continue

        resolved_cols = [col_id, col_loc, col_principle, col_before, col_after, col_ethical]
        if len(set(resolved_cols)) != len(resolved_cols):
            problems.append(
                f"{table_prefix}Section 4 table has duplicate column binding (required fields must map to distinct columns)"
            )
            continue

        if not rows:
            problems.append(f"{table_prefix}Section 4 table must contain at least one populated U1..UN row")
            continue

        for idx, row in enumerate(rows, start=1):
            padded = row + [""] * max(0, len(headers) - len(row))
            id_cell = padded[col_id].strip().strip("`*_ ")
            row_label = f"{table_prefix}Row {id_cell or idx}"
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
                    f"{row_label}: unrecognized UX principle {principle_cell!r}; cite one of the 9 canonical principles"
                )
            if not before_cell:
                problems.append(f"{row_label}: empty Before / Friction cell")
            if not after_cell:
                problems.append(f"{row_label}: empty After / Suggested Change cell")
            problems.extend(check_ethical_cell(row_label, ethical_cell))
            problems.extend(check_after_cell_dark_patterns(row_label, principle_cell, before_cell, after_cell))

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
        return ["No UX Psychology section found ('## UX Psychology Decisions' or '## 4. UX Interaction ...')"]
    return problems


def _check_safe_path(path: Path, root: Path, label: str) -> str | None:
    if path.is_symlink():
        return f"{label}: symlinks are not permitted inside skill directory"
    try:
        resolved = path.resolve(strict=True)
    except OSError as exc:
        return f"{label}: cannot resolve path ({exc})"
    if not resolved.is_relative_to(root):
        return f"{label}: path escapes skill directory root"
    return None


def verify_assets(skill_dir: Path) -> list[str]:
    try:
        root = skill_dir.resolve(strict=True)
    except OSError as exc:
        return [f"Skill directory does not exist or cannot be resolved: {skill_dir} ({exc})"]
    if not root.is_dir():
        return [f"Skill directory does not exist: {skill_dir}"]

    problems: list[str] = []
    reported_unsafe: set[Path] = set()

    def record_unsafe(path: Path, label: str) -> bool:
        err = _check_safe_path(path, root, label)
        if err is not None:
            if path not in reported_unsafe:
                reported_unsafe.add(path)
                problems.append(err)
            return True
        return False

    for extra in EXTRANEOUS_FILES:
        extra_path = skill_dir / extra
        if extra_path.is_symlink() or extra_path.exists():
            problems.append(f"Extraneous file present: {extra}")

    skill_md = skill_dir / "SKILL.md"
    skill_text = ""
    if skill_md.is_symlink():
        record_unsafe(skill_md, "SKILL.md")
    elif not skill_md.is_file():
        problems.append("Missing SKILL.md")
    elif not record_unsafe(skill_md, "SKILL.md"):
        try:
            skill_bytes = _read_bytes_bounded(skill_md)
            skill_text = skill_bytes.decode("utf-8")
        except (OSError, UnicodeDecodeError, ValueError) as exc:
            problems.append(f"SKILL.md: cannot read valid UTF-8 text ({exc})")
        else:
            skill_lines = skill_text.splitlines()
            if len(skill_lines) >= 300:
                problems.append(f"SKILL.md has {len(skill_lines)} lines (must be <300)")
            if len(skill_bytes) >= 12000:
                problems.append(f"SKILL.md is {len(skill_bytes)} bytes (must be <12000)")
            for required_ref in REQUIRED_REFERENCES:
                ref_link = f"references/{required_ref}"
                if ref_link not in skill_text:
                    problems.append(f"SKILL.md missing link to {ref_link}")
            if "uxpeak" not in skill_text.lower() or "2TlIg3VokY8" not in skill_text:
                problems.append("SKILL.md missing source attribution (uxpeak + 2TlIg3VokY8)")

    refs_dir = skill_dir / "references"
    total_md_lines = len(skill_text.splitlines())
    principles_text: str | None = None
    extended_text: str | None = None
    if refs_dir.is_symlink():
        record_unsafe(refs_dir, "references")
    elif not refs_dir.is_dir():
        problems.append("Missing references/ directory")
    elif not record_unsafe(refs_dir, "references"):
        for child in sorted(refs_dir.iterdir()):
            if record_unsafe(child, f"references/{child.name}"):
                continue
            if child.is_dir():
                problems.append(f"references/{child.name}: references must be one level deep (no subdirectories)")
            elif child.suffix.lower() == ".md":
                try:
                    md_text = _read_text_bounded(child)
                except (OSError, UnicodeDecodeError, ValueError) as exc:
                    problems.append(f"references/{child.name}: cannot read valid UTF-8 text ({exc})")
                    continue
                total_md_lines += len(md_text.splitlines())
                if child.name == "principles-and-examples.md":
                    principles_text = md_text
                elif child.name == "extended-principles.md":
                    extended_text = md_text
        for required_ref in REQUIRED_REFERENCES:
            req_path = refs_dir / required_ref
            if not req_path.is_symlink() and not req_path.is_file():
                problems.append(f"Missing references/{required_ref}")

    if total_md_lines >= 1500:
        problems.append(f"Total SKILL.md + references/*.md is {total_md_lines} lines (must be <1500)")

    assets_dir = skill_dir / "assets"
    if assets_dir.is_symlink():
        record_unsafe(assets_dir, "assets")
    elif not assets_dir.is_dir():
        problems.append("Missing assets/ directory")
    elif not record_unsafe(assets_dir, "assets"):
        for asset_name in EXPECTED_ASSETS:
            asset_path = assets_dir / asset_name
            if asset_path.is_symlink():
                record_unsafe(asset_path, f"assets/{asset_name}")
            elif not asset_path.is_file():
                problems.append(f"Missing required asset: assets/{asset_name}")
            elif not record_unsafe(asset_path, f"assets/{asset_name}"):
                try:
                    st = asset_path.lstat()
                except OSError as exc:
                    problems.append(f"assets/{asset_name}: cannot stat file ({exc})")
                else:
                    if st.st_size >= MAX_PNG_BYTES:
                        problems.append(f"assets/{asset_name}: size {st.st_size} bytes exceeds 10 MiB limit")
                    else:
                        try:
                            with asset_path.open("rb") as f:
                                header = f.read(24)
                        except OSError as exc:
                            problems.append(f"assets/{asset_name}: cannot read header ({exc})")
                        else:
                            if len(header) < 24 or header[:8] != PNG_MAGIC or header[12:16] != b"IHDR":
                                problems.append(f"assets/{asset_name}: invalid PNG magic or IHDR header")
                            else:
                                width, height = struct.unpack(">II", header[16:24])
                                if not (MIN_PNG_WIDTH <= width <= MAX_PNG_WIDTH and MIN_PNG_HEIGHT <= height <= MAX_PNG_HEIGHT):
                                    problems.append(
                                        f"assets/{asset_name}: dimensions {width}x{height} outside allowed {MIN_PNG_WIDTH}-{MAX_PNG_WIDTH}x{MIN_PNG_HEIGHT}-{MAX_PNG_HEIGHT}"
                                    )
            rel_link = f"../assets/{asset_name}"
            if asset_name in PRINCIPLES_ASSETS and principles_text is not None and rel_link not in principles_text:
                problems.append(f"references/principles-and-examples.md missing relative image link {rel_link}")
            if asset_name in EXTENDED_ASSETS and extended_text is not None and rel_link not in extended_text:
                problems.append(f"references/extended-principles.md missing relative image link {rel_link}")

        for entry in sorted(assets_dir.iterdir()):
            record_unsafe(entry, f"assets/{entry.name}")

    for dirpath, dirnames, filenames in os.walk(skill_dir, followlinks=False):
        current = Path(dirpath)
        dirnames.sort()
        filenames.sort()
        kept_dirs: list[str] = []
        for dname in dirnames:
            dpath = current / dname
            rel_dir = str(dpath.relative_to(skill_dir))
            low_dname = dname.lower()
            for term in BANNED_AD_TERMS:
                if term in low_dname:
                    problems.append(f"{rel_dir}: directory name contains banned ad/promo term")
            if record_unsafe(dpath, rel_dir):
                continue
            kept_dirs.append(dname)
        dirnames[:] = kept_dirs

        for fname in filenames:
            path = current / fname
            rel = str(path.relative_to(skill_dir))
            low_fname = fname.lower()
            for term in BANNED_AD_TERMS:
                if term in low_fname:
                    problems.append(f"{rel}: filename contains banned ad/promo term")
            if record_unsafe(path, rel):
                continue
            if not path.is_file():
                continue
            suffix = path.suffix.lower()
            if suffix in BANNED_SCAN_SUFFIXES and not (suffix == ".py" and path.name.startswith("test_")):
                try:
                    content_low = _read_text_bounded(path).lower()
                except (OSError, UnicodeDecodeError, ValueError) as exc:
                    problems.append(f"{rel}: cannot read valid UTF-8 text ({exc})")
                    continue
                for term in BANNED_AD_TERMS:
                    if term in content_low:
                        problems.append(f"{rel}: contains banned ad/promo term")

    return problems


def parse_args(argv: list[str]) -> tuple[argparse.Namespace | None, int]:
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
    except SystemExit as exc:
        code = exc.code if isinstance(exc.code, int) else 2
        return None, code
    if args.verify_assets and args.target:
        print("check_ux_psych.py: pass either --verify-assets SKILL_DIR or FILE|-", file=sys.stderr)
        return None, 2
    if not args.verify_assets and not args.target:
        print("usage: check_ux_psych.py [--mode auto|plan|copy-edit] FILE|- | --verify-assets SKILL_DIR", file=sys.stderr)
        return None, 2
    return args, 0


def main(argv: list[str]) -> int:
    args, code = parse_args(argv)
    if args is None:
        return code

    if args.verify_assets:
        skill_dir = Path(args.verify_assets)
        if not skill_dir.is_dir():
            print(f"check_ux_psych.py: no such directory: {skill_dir}", file=sys.stderr)
            return 2
        problems = verify_assets(skill_dir)
    else:
        try:
            if args.target == "-":
                raw = sys.stdin.buffer.read(MAX_TEXT_BYTES + 1)
                if len(raw) > MAX_TEXT_BYTES:
                    raise ValueError(f"stdin exceeds {MAX_TEXT_BYTES} byte limit")
                text = raw.decode("utf-8")
            else:
                path = Path(args.target)
                if not path.is_file():
                    print(f"check_ux_psych.py: no such file: {path}", file=sys.stderr)
                    return 2
                text = _read_text_bounded(path)
        except (OSError, UnicodeDecodeError, ValueError) as exc:
            print(f"check_ux_psych.py: {exc}", file=sys.stderr)
            return 2
        problems = check_document(text, mode=args.mode)

    for problem in problems:
        print(problem)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
