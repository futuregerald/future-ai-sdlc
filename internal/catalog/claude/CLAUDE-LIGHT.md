# Global Claude Code Guidelines

## Working Principles

- **Prove it before changing it:** Read the relevant code and trace callers (`git grep -n`) before proposing or making edits.
- **Verify before claiming done:** Always run the relevant check, test, or review pass in the current turn before reporting completion.
- **Plain, concise communication:** Lead with the answer, avoid filler, and cite exact file paths, line numbers, and commands.

## Installed Skills & Slash Commands

Check your installed skills in `~/.claude/skills/` (or `.claude/skills/` in the project) before starting a task:
- **Planning & Shaping:** `/shape` (`craftsmans-wisdom`), `brainstorming`, `/write-a-prd`, `writing-tickets`, `future-writing-plans`
- **Design & Copy Polish:** `/ui-design` (`huashu-design` + `visual-ui-craft` + `future-ux-psych` — always apply both `visual-ui-craft` and `future-ux-psych` on any design work and UI plans), `future-ux-psych`, `/copy-edit` (`copywriting` + `marketing-psychology` + `future-ux-psych`), `editor-pass`, `visual-ui-craft`
- **Engineering & Review:** `test-driven-development`, `systematic-debugging`, `comprehensive-code-review`, `pull-request-description`, `handoff`
- **Updates:** Run `/plugin-update` (`plugin-updater`) or `sdlc update` to check for and install skill updates.
