# `sdlc` (v5.1)

[![Test](https://github.com/futuregerald/future-ai-sdlc/actions/workflows/test.yaml/badge.svg)](https://github.com/futuregerald/future-ai-sdlc/actions/workflows/test.yaml)
[![Latest Release](https://img.shields.io/github/v/release/futuregerald/future-ai-sdlc)](https://github.com/futuregerald/future-ai-sdlc/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Set up a complete, role-matched AI workflow across Claude Code, Claude Desktop, Google Antigravity, Zed, and OpenCode in 60 seconds—without bloating your context window or overwriting your existing rules.**

`sdlc` is a cross-platform (macOS, Linux, Windows) interactive terminal wizard and CLI that installs **curated tracks** of AI skills, `/slash` commands, adversarial review subagents, and harness rules—preserving your custom `CLAUDE.md`, `GEMINI.md`, or `AGENTS.md` and saving a timestamped rollback snapshot before touching a single file.

<p align="center">
  <img src="docs/assets/tui-walkthrough.gif" alt="sdlc interactive 3-step TUI wizard and command explorer walkthrough" width="900">
  <br>
  <sub>Interactive 3-step TUI wizard &amp; command explorer (<a href="docs/assets/tui-walkthrough.mp4">watch MP4 video</a>)</sub>
</p>

---

## What's New in v5.1

- **3-Tier Risk-Gated Verification Pyramid:** Separates fast Tier 1 (`<15s`) unit/mocked-I/O inner-loop checks, cheap read-only Tier 2 (`<5s`) live contract probes before review, and Tier 3 Phase 10 unmocked live feature verification run once after review fixes merge (with explicit `N/A` skips for pure refactors, utilities, copy edits, and minor styling, plus targeted `fix-check` on Phase 10 catches).
- **Capability Verification Matrix & Override-Blindness Accounting:** Plans trace every capability to its `Non-Mock Production Call Path` and `Allowed Mock Boundary (External I/O Only)`, and explicitly account for any production invariants blinded by test overrides.
- **Production Reachability / Dead-Wiring & Live-Entrypoint Porting Gates:** Fail-closed plan and code reviews reject `mock_mode` bypasses, `nil`-injected production dependencies, no-op stubs, uncalled handles, and ports targeting dead upstream registries or superseded forks.
- **Always-On Product Vision & Standalone PR Reviews:** Adversarial code reviews pre-flight linked briefs, PRDs, and tickets to validate diffs against product goals even on standalone PRs without a `PLAN.md`.

See [CHANGELOG.md](CHANGELOG.md) for the full release history (including `v5.0` encrypted setup sync and `v4.0`).

---

## Why `sdlc`?

Dumping 50+ skills into your AI agent all at once backfires: every loaded skill competes for your model's context window and attention, and manual repo scripts often clobber your carefully tuned `CLAUDE.md` or `GEMINI.md`.

| Without `sdlc` | With `sdlc` |
|---|---|
| **Context bloat:** Loading 50+ skills at once crowds out code context and degrades instruction-following | **Role-matched tracks:** Pick a curated track (`8` to `37` skills) built for how you actually work |
| **Fragile manual setup:** Copying files between `~/.claude/`, `~/.gemini/`, `.agents/`, and `.opencode/` by hand | **One 60-second wizard:** Installs the right layout for **Claude Code**, **Claude Desktop**, **Antigravity**, **Zed**, or **OpenCode** |
| **Clobbered config files:** Template scripts overwrite your personal or repo `CLAUDE.md` / `GEMINI.md` | **Non-destructive merge + 1-command rollback:** Updates a delimited section inside your existing config after saving a backup |
| **Serial 1-file subagent loops & cross-harness rule leaks:** Reviewers re-read full files one per turn or inherit rules built for a different runtime | **Harness-tailored batching & read-only hardening:** Pre-packed byte-bounded diff/slice bundles (`build_subagent_context.py`), parallel read/edit batching, explicit read-only reviewer MCP allowlists, and Antigravity-only sleeping Helium `ops` routing |
| **Mock-passing tests, dead wiring & product-blind PR reviews:** Unit tests pass against mocked internals or overridden URLs/sizes while production handles stay uncalled or reviews ignore product goals | **3-Tier Risk-Gated Verification & Always-On Product Vision:** Plans enforce a 3-Tier Capability Verification Matrix (Tier 1 `<15s` unit/mocked-I/O, Tier 2 `<5s` live contract probes, Tier 3 Phase 10 unmocked live tests with `N/A` skips for pure refactors/utilities), Override-Blindness Accounting, Live-Entrypoint fork porting, and Production Reachability / Dead-Wiring gates, while code reviews load linked briefs/PRDs/tickets and audit real runtime paths (including standalone PRs without `PLAN.md`) |
| **"Wait, what did that install?":** Digging through Markdown files to remember command names | **Built-in interactive guide (`sdlc guide`):** Browse every skill, `/slash` command, and copy-ready starter prompt in your terminal |

---

## Quick Start (60 Seconds)

Download the prebuilt binary for your OS from the [**Latest GitHub Release**](https://github.com/futuregerald/future-ai-sdlc/releases/latest) and run it with no flags to launch the interactive wizard:

### macOS & Linux

```bash
# Download the archive for your OS/CPU from Releases, extract, and launch:
tar -xzf sdlc_<version>_<os>_<arch>.tar.gz
./sdlc
```

> **macOS Gatekeeper note:** If macOS blocks an unsigned binary downloaded in a browser, clear the quarantine attribute once before running:
> ```bash
> xattr -d com.apple.quarantine ./sdlc
> ```

### Windows (PowerShell)

```powershell
Expand-Archive sdlc_<version>_windows_amd64.zip -DestinationPath .
.\sdlc.exe
```

### Build from Source (Go 1.24+)

```bash
git clone https://github.com/futuregerald/future-ai-sdlc.git
cd future-ai-sdlc
go build -o sdlc .
./sdlc
```

---

## Which Track Fits Your Role?

Every loaded skill competes for your AI agent's context window. Instead of installing everything, pick the track designed for your day-to-day work (or cherry-pick individual skills):

| Track | Best For | Skills Installed | Key `/slash` Commands & Capabilities | Starter Prompt to Try Immediately |
|---|---|---|---|---|
| **Opinionated Dev Workflow** (`--track=opinionated`) | Software engineers shipping production code with high rigor | **33** (Claude / Zed / OpenCode)<br>**37** (Antigravity) | `/start`, `/start-small` (Antigravity), `/begin`, `/lifecycle`, `/shape`, `/ui-design`, `/plan-review`, `/fix-check`, `/copy-edit` — full 12-phase lifecycle with 3-direction HTML UI prototyping, live-entrypoint caller tracing, 3-Tier Risk-Gated Capability Verification Matrix (Tier 1/2/3, External-I/O-Only Mock Boundary & Override-Blindness Accounting), UX interaction psychology (`future-ux-psych`), fail-closed plan review, byte-bounded subagent context bundling (`build_subagent_context.py`), parallel read/edit batching, TDD, Always-On Product Vision & Standalone PR read-only code/security reviews, and Phase 10 Blast-Radius, Production Reachability / Dead-Wiring & Tier 3 unmocked live verification | `"/start Add passwordless magic-link sign-in to the auth service"` |
| **Just the Basics** (`--track=basics`) | Developers who want everyday tools without strict phase gates or hooks | **8** | `/brainstorming`, `/future-writing-plans` (3-Tier Risk-Gated Capability Verification Matrix + Override-Blindness Accounting + Live-Entrypoint porting), `/systematic-debugging`, `/test-driven-development`, `/comprehensive-code-review` (Always-On Product Vision, linked brief/ticket fetch, Override-Blindness & Standalone PR support), `/pull-request-description`, `/handoff`, `/plugin-update` | `"/brainstorming Let's design a webhook retry queue with exponential backoff"` |
| **Product & Strategy Flow** (`--track=product`) | PMs, designers, founders, and engineering managers | **23** | `/shape`, `/craftsmans-wisdom`, `/future-grilling`, `/future-wayfinder`, `/grilling-page`, `/write-a-prd`, `/writing-tickets`, `/ticket-grooming`, `/ui-design`, `/visualize-plan`, `/copy-edit`, `/future-ux-psych`, `/editor-pass`, `/meeting-debrief`, `/team-pulse` | `"/shape We want to redesign customer onboarding so teams activate in under 5 minutes"` |
| **Copy, Brand & UI Polish** (`--track=copy-polish`) | Auditing and elevating landing pages, product UI, copy, and motion | **10** | `/copy-edit`, `/copywriting`, `/marketing-psychology`, `/future-ux-psych`, `/editor-pass`, `/impeccable`, `/visual-ui-craft`, `/huashu-design`, `/animation-principles`, `/plugin-update` | `"/copy-edit Audit our pricing page for clarity, conversion friction, and visual hierarchy"` |
| **Pick Individual Skills** (`--track=custom`) | Power users building a custom à la carte toolkit | **Any subset of 52** (Claude / Zed / OpenCode)<br>**or 56** (Antigravity) | Interactive skill browser with `[x]` multi-select, category badges, and plain-English descriptions | Any starter prompt from your chosen skills |

---

## Interactive Guided Tour (What Happens When You Run `./sdlc`)

Running `./sdlc` with no arguments opens the **SkillBot** terminal UI:

### Home Screen — Install, Explore, Update, Restore, or Uninstall

Choose a 60-second guided setup, open the interactive command guide, pull updates from `main`, restore a timestamped backup, or cleanly uninstall.

<p align="center">
  <img src="docs/assets/tui-home.png" alt="sdlc Home Screen" width="760">
</p>

### Step 1 of 3 — Pick Your AI App & Scope (Global vs. Project Folder)

Select **Claude Code** (CLI & Claude Desktop), **Google Antigravity** (Desktop IDE), **Zed Editor**, or **OpenCode**, then choose whether to install **Globally** (`~`) or into a **Specific Project Folder** (e.g., `~/code/acme-api`) so you can trial a track in one repo without touching your global setup.

<p align="center">
  <img src="docs/assets/tui-step1-target-scope.png" alt="Step 1 of 3: Select AI Harness and Global vs Project Scope" width="860">
</p>

### Step 2 of 3 — Choose a Curated Workflow Track & Preview Every Skill

Compare the 5 tracks with plain-English summaries, skill counts, and a recommendation badge. Press **`p`** on any track to inspect every included skill, or press **`d`** / **`Enter`** on a skill to expand its full description and copy-ready starter prompt before installing.

<p align="center">
  <img src="docs/assets/tui-step2-tracks.png" alt="Step 2 of 3: Choose a Curated Workflow Track" width="780">
</p>

<p align="center">
  <img src="docs/assets/tui-skill-preview.png" alt="Step 2 Skill Preview with expanded plain-English description and starter prompt" width="860">
</p>

### Step 3 of 3 — Non-Destructive Config Merge & Automatic Safety Backup

If `sdlc` detects an existing `CLAUDE.md`, `GEMINI.md`, or `AGENTS.md`, it **never** blindly overwrites your file. You choose how to handle it:

1. **Add / update workflow section in existing config + save backup (Recommended)** — Keeps every line of your existing rules intact and appends/updates a managed block (`<!-- BEGIN SDLC WORKFLOW RULES -->` … `<!-- END SDLC WORKFLOW RULES -->`) after saving a full backup snapshot.
2. **Replace config with clean track template + save backup** — Snapshots your existing file first, then writes the clean track template.
3. **Keep my existing config untouched** — Installs skills, subagents, and `/slash` commands without modifying your `CLAUDE.md` / `GEMINI.md` / `AGENTS.md`.
4. **Replace without saving a backup** — Overwrites directly.

<p align="center">
  <img src="docs/assets/tui-step3-merge-backup.png" alt="Step 3 of 3: Non-Destructive Config Merge and Safety Backup" width="760">
</p>

### Setup Complete — Immediate Starter Prompts & Backup Receipt

Every run finishes with exact file paths, your rollback snapshot ID, and **copy-ready starter prompts** tailored to your installed track so you can paste one directly into your next AI session.

<p align="center">
  <img src="docs/assets/tui-setup-complete.png" alt="Setup Complete screen with starter prompts and backup receipt" width="760">
</p>

---

## Interactive 3-Tab Command & Skill Guide (`sdlc guide`)

Run `sdlc guide` at any time (or open it directly from the **Setup Complete** screen) for an interactive terminal tour of your installed toolkit:

- **Tab 1 (`1. What You Can Type Now`):** Plain-English breakdown of `/slash` commands vs. auto-loaded skills for your specific harness, plus copy-ready prompts.
- **Tab 2 (`2. How This Toolkit Works`):** Explains why curated tracks protect your context window, how skills vs. subagents vs. rules fit together, and how rollback backups work.
- **Tab 3 (`3. Skill & Command Explorer`):** Searchable browser of your track's skills (press **`a`** to toggle between your installed track and all 56 catalog skills) with category badges, `/slash` triggers, full descriptions, and starter prompts.

<p align="center">
  <img src="docs/assets/tui-guide.png" alt="sdlc guide Interactive 3-Tab Command and Skill Explorer" width="860">
</p>

```bash
# Open the interactive 3-tab guide
sdlc guide

# Print a plain-text summary for scripts or non-TTY terminals
sdlc guide --target=claude --track=opinionated --yes
```

---

## Supported Harnesses (Desktop Apps & CLIs)

`sdlc` adapts every skill, subagent, `/slash` command, and rule file to each harness's native directory structure—and coexists cleanly with your existing desktop app settings and MCP servers:

| Harness | CLI & Desktop Coverage | Global Install Paths | Project Install Paths | Coexistence Guarantees |
|---|---|---|---|---|
| **Claude Code & Claude Desktop** (`--target=claude`) | `claude` CLI + **Claude Desktop** (`Claude.app` Code / Cowork tab) | `~/.claude/CLAUDE.md`<br>`~/.claude/skills/`<br>`~/.claude/agents/`<br>`~/.claude/commands/` | `<project>/CLAUDE.md`<br>`<project>/.claude/skills/`<br>`<project>/.claude/agents/`<br>`<project>/.claude/commands/` | Preserves `claude_desktop_config.json` (MCP servers & desktop preferences) untouched; installs explicit read-only reviewer MCP allowlists and `effort: low` search/test helpers |
| **Google Antigravity** (`--target=antigravity`) | **Antigravity Desktop IDE** (`Antigravity.app`) + `agy` CLI | `~/.gemini/GEMINI.md`<br>`~/.gemini/config/skills/`<br>`~/.gemini/config/plugins/antigravity-subagents/`<br>`~/.gemini/config/hooks/` & `~/.gemini/config/hooks.json` *(Opinionated track)*<br>`~/.gemini/config/rules/org.example.md` | `<project>/GEMINI.md`<br>`<project>/.agents/skills/`<br>`<project>/.agents/agents/` | Preserves `~/.gemini/antigravity/mcp_config.json`, merges co-tenant `PreToolUse` entries in `~/.gemini/config/hooks.json`, and includes `Neon High` / `/start-small` (`Helium XHigh`) + `Neon XHigh` reviews + sleeping `Helium High` (`0.5×`) `ops` routing |
| **Zed Editor** (`--target=zed`) | **Zed Desktop** (`Zed.app` / `zed` CLI) | `~/.config/zed/AGENTS.md` *(macOS/Linux)*<br>`%APPDATA%\Zed\AGENTS.md` *(Windows)*<br>`~/.agents/skills/` | `<project>/AGENTS.md`<br>`<project>/.agents/skills/` | Preserves `~/.config/zed/settings.json` and `keymap.json`; skills surface automatically as native `/<skill-name>` slash commands |
| **OpenCode** (`--target=opencode`) | `opencode` CLI & TUI | `~/.config/opencode/AGENTS.md`<br>`~/.config/opencode/skills/`<br>`~/.config/opencode/agents/`<br>`~/.config/opencode/commands/` | `<project>/AGENTS.md`<br>`<project>/.opencode/skills/`<br>`<project>/.opencode/agents/`<br>`<project>/.opencode/commands/` | Preserves `~/.config/opencode/opencode.json` model and provider config untouched; installs validated YAML boolean `tools:` maps on read-only reviewers |

---

## Non-Interactive CLI Reference (Scripting & CI)

Every action in the interactive wizard is also available via flags for dotfiles, onboarding scripts, and headless environments:

```bash
# Install the Opinionated Dev Workflow globally for Claude Code + Claude Desktop
sdlc --target=claude --global --track=opinionated --backup=true --yes

# Non-destructively merge the workflow block into an existing CLAUDE.md / GEMINI.md / AGENTS.md
sdlc --target=claude --global --track=opinionated --merge-config --backup=true --yes

# Install the Product & Strategy track into a single project repository
sdlc --target=claude --project=/path/to/repo --track=product --yes

# Install a custom subset of skills for Zed Editor
sdlc --target=zed --global --track=custom \
  --skills=brainstorming,future-writing-plans,test-driven-development,comprehensive-code-review --yes

# List all tracks and catalog skills (or filter by --target / --track)
sdlc list --target=claude

# Check for and apply upstream skill updates from main (saves a backup first)
sdlc update --apply --yes

# Restore the latest safety backup (or pass --id=<backup-id>)
sdlc restore --yes

# Uninstall plugin-managed files while keeping your custom skills untouched
sdlc uninstall --target=claude --global --yes
```

---

## Updating, Restoring Backups & Uninstalling

### Updating Installed Skills (`sdlc update` or `/plugin-update`)

Skill, `/slash` command, subagent, and workflow rule updates ship continuously on `main`—you **do not** need to wait for a new GitHub Release or re-download the binary to get new or updated skills:

- **From your AI chat session:** Type `/plugin-update` in Claude Code, Antigravity, Zed, or OpenCode.
- **From your terminal:** Run `sdlc update` (or choose **Check for skill & workflow updates** on the home screen). It compares your installed commit SHA against the latest commit on `main`, lists the exact commits and skills that changed, saves a rollback snapshot, and refreshes your installed track directly from `main`.
- **Upgrading the CLI binary itself (major releases only):** GitHub Releases are only cut when the `sdlc` binary itself has major changes. When a new binary release is available, `sdlc update` will let you know and you can run `sdlc update --self` to upgrade the executable in place.

### Restoring a Backup (`sdlc restore`)

Every backup snapshot is stored under `~/.config/sdlc/backups/<timestamp>-<seq>-<harness>-<scope>/` (or `%APPDATA%\sdlc\backups\` on Windows) with a complete manifest of pre-existing and newly created files. Running `sdlc restore` restores modified files and removes newly added ones in one step.

### Uninstalling (`sdlc uninstall`)

Each installation writes a receipt tracking only the files managed by `sdlc`. Running `sdlc uninstall` removes those managed files (or strips only the `<!-- BEGIN SDLC WORKFLOW RULES -->` block if you merged into an existing `CLAUDE.md` / `GEMINI.md` / `AGENTS.md`), leaving your own custom skills and rules untouched.

---

## Exporting & Importing Encrypted Setups (`sdlc export` / `sdlc import`)

Move your local Antigravity (`~/.gemini`), Claude Code (`~/.claude` + `~/.claude.json`), Prism MCP (`~/.prism-mcp`), and custom YAML flows between machines in a single password-encrypted `.sdlc-sync` file (Argon2id + chunked streaming AES-256-GCM).

### Interactive TUI

Run `sdlc export` or `sdlc import` in a terminal (or pick **Export encrypted setup bundle** / **Import encrypted setup bundle** from the `sdlc` home screen) for a guided wizard with flow discovery, opt-in warnings (`auth` restored `0600`, `history`), Prism project multi-select, masked password prompts, and conflict selection.

### Non-Interactive CLI

```bash
# Export portable defaults (prompted for password, or use SDLC_PASSWORD / --password-file)
sdlc export my-setup.sdlc-sync --all --yes --password-file ~/.config/sdlc/sync.pass

# Include sensitive opt-in auth credentials or history and select specific Prism projects
sdlc export --flows antigravity,claude,prism --include-opt-in auth \
  --prism-projects my-app,api --prism-mode portable --yes --password-file sync.pass

# Export opt-in portable Markdown chat transcripts filtered by project slug globs
sdlc export chat-backup.sdlc-sync --all --include-opt-in portable-history \
  --history-projects 'my-app,api-*' --history-exclude '*-scratch' --yes --password-file sync.pass

# Export a WAL-consistent full Prism SQLite snapshot
sdlc export full.sdlc-sync --prism-mode full --dry-run

# Import with merge conflict handling (merges JSON mcpServers/top-level keys & Prism DB)
SDLC_PASSWORD='your-strong-passphrase' sdlc import my-setup.sdlc-sync --all --conflict merge --yes

# Import opt-in portable Markdown chat transcripts into ~/.config/sdlc/history/ + INDEX.md
SDLC_PASSWORD='your-strong-passphrase' sdlc import chat-backup.sdlc-sync --all \
  --include-opt-in portable-history --history-projects 'my-app' --yes

# Roll back changes from an import using its printed safety backup snapshot ID
sdlc restore <snapshot-id> --yes
```

For security, there is intentionally no cleartext `--password` CLI flag. Passwords are supplied via `--password-file` (recommended `chmod 0600`; POSIX warns if wider), the `SDLC_PASSWORD` environment variable, or an interactive masked prompt.

### What Gets Moved (Per Harness)

Running `sdlc export --all` (or choosing **Everything** in the TUI) exports **portable defaults** for every detected flow. Sensitive credentials (`auth`), raw chat transcripts (`history`), and portable Markdown transcripts (`portable-history`) are discovered as **opt-in groups** (unchecked by default in the TUI; include explicitly via `--include-opt-in auth`, `--include-opt-in history`, `--include-opt-in portable-history`, or `<flow>:<group>`).

| Harness / Flow | Default Included (Portable) | Opt-In (`--include-opt-in`) | Always Excluded | `$HOME`-Normalized & JSON-Merged |
| --- | --- | --- | --- | --- |
| **Antigravity** (`~/.gemini`) | `GEMINI.md`, `settings.json`, `mcp_config.json`, `antigravity/mcp_config.json`, `config/**` (`config/skills`, `config/rules`, `config/hooks`, `config/hooks.json`, `config/mcp_config.json`, `config/plugins`, `config/config.json`) | **`auth`** (`0600`): `oauth_creds.json`, `google_accounts.json`, `antigravity/auth.json`<br>**`history`**: raw `antigravity/brain/**`, `antigravity/conversations/**`<br>**`portable-history`** (`0600`): project-filtered Markdown transcripts + `INDEX.md` restored to `~/.config/sdlc/history/` (`%APPDATA%\sdlc\history\`) | `state/**`, `metrics/**`, `tmp/**`, `cache/**`, `**/*.{log,sock,lock,bak*}`, `**/__pycache__/**`, `**/.venv/**`, `**/venv/**`, `**/node_modules/**`, `**/ms-playwright/**`, `**/.pytest_cache/**`, `**/.git/**`, symlinks | `settings.json`, `mcp_config.json`, `config/mcp_config.json`, `antigravity/mcp_config.json`, `config/hooks.json`, `config/plugins/**/plugin.json` |
| **Claude Code** (`~/.claude` + `~/.claude.json`) | `~/.claude.json`, `.claude/CLAUDE.md`, `.claude/settings.json`, `.claude/settings.local.json`, `.claude/skills/**`, `.claude/agents/**`, `.claude/commands/**`, `.claude/rules/**`, `.claude/hooks/**` | **`auth`** (`0600`): `.claude/.credentials.json`, `.claude/auth.json`<br>**`history`**: raw `.claude/projects/**`, `.claude/history.jsonl`, `.claude/todos/**`<br>**`portable-history`** (`0600`): project-filtered Markdown transcripts + `INDEX.md` restored to `~/.config/sdlc/history/` (`%APPDATA%\sdlc\history\`) | `.claude/debug/**`, `.claude/file-history/**`, `.claude/cache/**`, `**/*.{log,tmp,bak*,sock,lock}`, `**/__pycache__/**`, `**/.venv/**`, `**/venv/**`, `**/node_modules/**`, `**/ms-playwright/**`, `**/.pytest_cache/**`, `**/.git/**`, symlinks | `.claude.json`, `.claude/settings.json`, `.claude/settings.local.json` |
| **Prism MCP** (`~/.prism-mcp`) | Selected projects in **`portable`** mode (default): all 12 memory tables (ledger, handoffs, semantic knowledge, SDM state, agent registry, verification runs, FK-filtered `memory_links`/`memory_access_log`, `hdc_dictionary`), `prism-config.db`, and `media/<project>/**` | **`--prism-mode full`**: WAL-consistent single-file `data.db` via SQLite Online Backup API + `prism-config.db` + `media/**` (preserves raw DiskANN vector blobs without backfilling) | Daemon & runtime artifacts: `prismd.{sock,lock,log,spawn*}`, `dashboard.port`, `sync.lock`, `shared-daemon`, `*-wal`, `*-shm`, `data.db.backup-*`, `prism_jobs`, `prism_request_log`, derived FTS/vector shadow tables | `prism-config.db` settings merge-imported on target; existing DBs drop derived `idx_ledger_embedding` safely in a transaction so Prism rebuilds it on next startup |
| **Custom YAML Flows** (`~/.config/sdlc/flows/`) | All `*.yaml` / `*.yml` flow definitions (and any files matched by their `include` globs when selected) | Any `opt_in` groups defined in the custom flow YAML | Any `exclude` globs + symlinks; archive-embedded YAML hooks are **never** auto-executed on import | Paths listed under `normalize_home` and `json_merge` in each flow YAML |

> **Raw `history` vs. `portable-history` (both opt-in):** Raw harness transcripts (`--include-opt-in history`) copy `~/.gemini/antigravity/{conversations,brain}` and `~/.claude/{projects,history.jsonl}` verbatim—useful only when migrating to a machine with identical workspace paths. For human- and AI-readable cross-machine archives filtered by project (`--history-projects` / `--history-exclude`), use `--include-opt-in portable-history`, which exports clean Markdown transcripts with YAML frontmatter and rebuilds `~/.config/sdlc/history/INDEX.md` (`%APPDATA%\sdlc\history\INDEX.md` on Windows) with `0600` permissions while leaving raw harness internals untouched. For compact cross-machine project memory, **Prism MCP** remains enabled by default.

### Prism MCP Modes

- **`portable` (default):** Exports selected projects across Prism tables, FK-filtered links/access logs, `prism-config.db` settings, and `media/<project>`, then safely merge-imports into fresh or existing DBs (including libSQL `idx_ledger_embedding` indexes) without touching unrelated projects.
- **`full`:** Uses SQLite's Online Backup API to capture a WAL-consistent single-file `data.db` snapshot plus `prism-config.db` and `media/`, excluding daemon sockets, locks, and logs.

### Conflict Modes & Safety Backups

`sdlc import` supports `--conflict overwrite` (default), `--conflict merge`, and `--conflict skip`. Before modifying existing target files (unless `--no-backup` is passed), `sdlc import` saves a timestamped safety snapshot restorable via `sdlc restore`. Both `sdlc export` and `--dry-run` leave legacy state directories untouched.

### Custom YAML Flows

Define additional portable flows in `~/.config/sdlc/flows/*.yaml` (or `%APPDATA%\sdlc\flows\*.yaml` on Windows). Custom flow files embedded inside a bundle are restored strictly as inert data; hooks never run automatically on import and require explicit `--allow-custom-hooks` approval for locally pre-installed flows.

---

## Development & Verification Gates

### Fast Unit & Catalog Closure Tests

```bash
test -z "$(gofmt -l .)"
go vet ./...
HOME=$(mktemp -d) go test -race ./...
PYTHONDONTWRITEBYTECODE=1 pytest -p no:cacheprovider -q \
  internal/catalog/shared/skills/editor-pass/scripts \
  internal/catalog/shared/skills/future-skill-creator/scripts \
  internal/catalog/shared/skills/future-ux-psych/scripts \
  internal/catalog/shared/skills/grilling-page/scripts \
  internal/catalog/shared/skills/subagent-driven-development/scripts \
  internal/catalog/shared/skills/team-pulse/scripts \
  internal/catalog/shared/skills/visualize-plan/scripts \
  internal/catalog/antigravity/hooks
```

### Real Multi-Harness Docker & PTY E2E Suite (`make test-e2e`)

To verify `sdlc` against real installed CLI & desktop harnesses (`claude`, `Claude.app`, `Antigravity.app`, `Zed.app`, `opencode`), live `PreToolUse` circuit-breaker hook execution, and real pseudo-terminal (`PTY`) Bubble Tea keystroke journeys inside an isolated Linux container:

```bash
make test-e2e
```
