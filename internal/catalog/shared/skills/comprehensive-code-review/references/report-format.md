# Unified Report Format

Use this template for the consolidated report in Phase 4.

`{DATE}` = current date (YYYY-MM-DD). `{COUNT}` = number of files in `{FILE_LIST}`.

```markdown
# Comprehensive Code Review Report

**PR:** {PR_URL or branch name} | **Reviewed:** {DATE} | **Range:** {BASE_SHA}..{HEAD_SHA} | **Files:** {COUNT}

## Acceptance Criteria & Design Target Audit

| ID | Requirement / Target (Plan / Brief / Design / Ticket) | Status | Non-Mock Runtime Evidence & Proof (`file:line` · Tier 1/2/3 & Override-Blindness) |
|----|-------------------------------------------------------|--------|-----------------------------------------------------------------------------------|
| AC-1 | {Required runtime behavior & success metric} | {PASS | FAIL} | `path/to/mounted_file:line` (T1/T2/T3 status or `N/A` skip reason; overrides accounted) |

*(For standalone PRs without `PLAN.md`, populate synthesized capability rows from the Point-of-View Brief, PRD/Roadmap, linked issue/ticket, PR description, and diff. Flag missing Tier 2/3 or override-blind claims as `CRITICAL` only for Tier-3-required categories — never for pure refactors, pure utility helpers, copy/i18n edits, or minor styling tweaks.)*

## CRITICAL ({count})
### 1. [Short title]
- **File:** `path/to/file:line_number` | **Dimension:** {Correctness | Safety}
- **Problem:** [Clear description]
- **Recommendation:** [Specific fix]
- **Impact:** [What happens if not fixed]

## IMPORTANT ({count})
[Same format as CRITICAL]

## MINOR ({count})
[Same format, omit Impact]

## Simplification Opportunities
[From Correctness agent Section C. Mark each "Approved — implement" or "Deferred — follow-up".]

## Out-of-Scope Changes (Advisory)
[From Correctness agent. Omit if all in scope or no requirements provided.]

## Overall Assessment

| Dimension | Verdict | Critical | Important | Minor |
|-----------|---------|----------|-----------|-------|
| Correctness | {verdict} | {n} | {n} | {n} |
| Safety | {verdict} | {n} | {n} | {n} |

**Final Verdict:** {APPROVED | CHANGES REQUIRED}
CHANGES REQUIRED if any CRITICAL **or IMPORTANT** is outstanding.

**Action Required:** CRITICAL: {n} must fix | IMPORTANT: {n} must fix | MINOR: {n} must fix

Every finding is a mandatory fix, MINOR included. There is no "at discretion" tier —
the only exception is a finding that is factually incorrect, which is explained to the
author rather than silently dropped.
```

## Skill File Reviews

If `{FILE_LIST}` contains any `SKILL.md` files or files under a `skills/` directory, dispatch an **additional** sub-agent:

```
Agent tool:
  subagent_type: "code-quality-reviewer"
  description: "Skill quality review"
  prompt: |
    You are reviewing skill files for quality. First, read the skill-reviewer
    skill by invoking: Skill tool with skill: "skill-reviewer"

    Then apply its checklist to every SKILL.md and reference file in this diff.

    ## Diff
    ```diff
    {DIFF}
    ```

    ## File List
    {FILE_LIST}

    Read each SKILL.md file in the diff (use the Read tool — the diff may
    truncate large files). For each skill, produce the review table and
    verdict from the skill-reviewer checklist.
```

Include skill review findings in the consolidated report under a `## Skill Quality` section after Simplification Opportunities.
