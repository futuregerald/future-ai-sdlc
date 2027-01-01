package catalog

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestLoadEmbeddedCatalog(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatalf("Load(FS) failed: %v", err)
	}
	if cat.Version != "5.1.0" {
		t.Errorf("Version = %q, want 5.1.0", cat.Version)
	}
	wantTracks := []string{"opinionated", "basics", "product", "copy-polish", "custom"}
	if len(cat.Tracks) != len(wantTracks) {
		t.Fatalf("len(Tracks) = %d, want %d", len(cat.Tracks), len(wantTracks))
	}
	for i, id := range wantTracks {
		if cat.Tracks[i].ID != id {
			t.Errorf("Tracks[%d].ID = %q, want %q", i, cat.Tracks[i].ID, id)
		}
	}
	if cat.Explainers.RepoOverview == "" || len(cat.Explainers.Concepts) < 4 {
		t.Errorf("Explainers incomplete: %+v", cat.Explainers)
	}
}

func TestLoadFromDirFS(t *testing.T) {
	t.Parallel()
	cat, err := Load(os.DirFS("."))
	if err != nil {
		t.Fatalf("Load(os.DirFS(.)) failed: %v", err)
	}
	if len(cat.Skills) != 56 {
		t.Errorf("expected exactly 56 skills in catalog, got %d", len(cat.Skills))
	}
}

func TestPrunedSkillsAndCommandsAbsent(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	retiredSkills := []string{
		"to-spec",
		"to-tickets",
		"implement",
		"domain-modeling",
		"grill-with-docs",
		"architecture-decision-records",
		"javascript-testing-patterns",
		"improve-codebase-architecture",
		"codebase-design",
	}

	for _, name := range retiredSkills {
		if _, ok := cat.SkillMeta(name); ok {
			t.Errorf("retired skill %q still present in tracks.yaml skills metadata", name)
		}
		if _, err := FS.Open(path.Join("shared/skills", name)); err == nil {
			t.Errorf("retired skill directory shared/skills/%s still exists", name)
		}
		if _, err := FS.Open(path.Join("antigravity/skills", name)); err == nil {
			t.Errorf("retired skill directory antigravity/skills/%s still exists", name)
		}
		for _, tr := range cat.Tracks {
			for _, s := range tr.Skills {
				if s == name {
					t.Errorf("track %q still references retired skill %q", tr.ID, name)
				}
			}
			for _, s := range tr.AntigravitySkills {
				if s == name {
					t.Errorf("track %q antigravity_skills still references retired skill %q", tr.ID, name)
				}
			}
		}
	}

	if _, mapped := commandToSkill["to-tickets.md"]; mapped {
		t.Errorf("commandToSkill still maps retired command to-tickets.md")
	}
	for _, cmdPath := range []string{"claude/commands/to-tickets.md", "opencode/commands/to-tickets.md"} {
		if _, err := FS.Open(cmdPath); err == nil {
			t.Errorf("retired command file %s still exists", cmdPath)
		}
	}

	staleRefRe := regexp.MustCompile(`\.\./(to-spec|to-tickets|implement|domain-modeling|grill-with-docs|architecture-decision-records|javascript-testing-patterns|improve-codebase-architecture|codebase-design)/|/(to-spec|to-tickets|domain-modeling|grill-with-docs|architecture-decision-records|javascript-testing-patterns|improve-codebase-architecture|codebase-design)\b|` + "`/implement`")
	_ = fs.WalkDir(FS, ".", func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		if match := staleRefRe.FindString(string(b)); match != "" {
			t.Errorf("catalog markdown %s still contains retired reference %q", p, match)
		}
		return nil
	})
}

func TestCommandToSkillBidirectionalParity(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	for cmdFile, skillName := range commandToSkill {
		if _, ok := cat.SkillMeta(skillName); !ok {
			t.Errorf("commandToSkill[%q] = %q, which is missing from catalog SkillMeta", cmdFile, skillName)
		}
		for _, harness := range []string{HarnessClaude, HarnessOpenCode} {
			p := path.Join(harness, "commands", cmdFile)
			if _, err := FS.Open(p); err != nil {
				t.Errorf("commandToSkill key %q missing file %s: %v", cmdFile, p, err)
			}
		}
	}

	for _, harness := range []string{HarnessClaude, HarnessOpenCode} {
		entries, err := FS.ReadDir(path.Join(harness, "commands"))
		if err != nil {
			t.Fatalf("ReadDir(%s/commands): %v", harness, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			if _, ok := commandToSkill[entry.Name()]; !ok {
				t.Errorf("%s/commands/%s is not mapped in commandToSkill", harness, entry.Name())
			}
		}
	}
}

func TestSupportedHarnessesAndBatonPassExclusivity(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	for _, h := range SupportedHarnesses() {
		if !IsSupportedHarness(h) {
			t.Errorf("expected %q to be supported", h)
		}
		skills, err := cat.TrackSkills("opinionated", h)
		if err != nil {
			t.Fatalf("TrackSkills(opinionated, %s) failed: %v", h, err)
		}
		hasBaton := false
		hasOrch := false
		hasSwarm := false
		hasStartSmall := false
		hasUpdater := false
		for _, s := range skills {
			switch s {
			case "baton-pass":
				hasBaton = true
			case "antigravity-orchestration":
				hasOrch = true
			case "peer-pipeline-swarm":
				hasSwarm = true
			case "start-small":
				hasStartSmall = true
			case "plugin-updater":
				hasUpdater = true
			}
		}
		if !hasUpdater {
			t.Errorf("harness %s opinionated track missing plugin-updater", h)
		}
		if h == HarnessAntigravity {
			if !hasBaton || !hasOrch || !hasSwarm || !hasStartSmall {
				t.Errorf("antigravity opinionated track missing exclusive skills: baton=%v orch=%v swarm=%v start-small=%v", hasBaton, hasOrch, hasSwarm, hasStartSmall)
			}
		} else {
			if hasBaton || hasOrch || hasSwarm || hasStartSmall {
				t.Errorf("harness %s leaked antigravity-only skill: baton=%v orch=%v swarm=%v start-small=%v", h, hasBaton, hasOrch, hasSwarm, hasStartSmall)
			}
		}
	}

	for _, unsupported := range []string{"copilot", "cursor", "vscode", "claude-desktop", "gemini"} {
		if IsSupportedHarness(unsupported) {
			t.Errorf("expected %q to be unsupported in v4", unsupported)
		}
	}
}

func TestEveryCatalogSkillDirectoryHasCompleteMetadata(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	sharedEntries, err := FS.ReadDir("shared/skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range sharedEntries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), "codebase-memory-") {
			continue
		}
		if entry.Name() == "baton-pass" || entry.Name() == "antigravity-orchestration" || entry.Name() == "peer-pipeline-swarm" || entry.Name() == "start-small" {
			t.Errorf("antigravity-only skill %q must not exist in shared/skills", entry.Name())
		}
		meta, ok := cat.SkillMeta(entry.Name())
		if !ok {
			t.Errorf("shared skill %q missing from tracks.yaml skills metadata", entry.Name())
			continue
		}
		if meta.Category == "" || meta.SlashCommand == "" || meta.Short == "" || meta.Long == "" || meta.StarterPrompt == "" {
			t.Errorf("shared skill %q has incomplete metadata: %+v", entry.Name(), meta)
		}
	}

	agyEntries, err := FS.ReadDir("antigravity/skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range agyEntries {
		if !entry.IsDir() {
			continue
		}
		meta, ok := cat.SkillMeta(entry.Name())
		if !ok {
			t.Errorf("antigravity skill %q missing from tracks.yaml skills metadata", entry.Name())
			continue
		}
		if meta.Short == "" || meta.Long == "" {
			t.Errorf("antigravity skill %q missing short/long descriptions", entry.Name())
		}
	}
}

func TestTrackCrossReferenceClosure_C4(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	refRe := regexp.MustCompile(`\.\./([a-z0-9-]+)/SKILL\.md`)

	for _, trackID := range []string{"opinionated", "basics", "product", "copy-polish"} {
		for _, harness := range SupportedHarnesses() {
			skills, err := cat.TrackSkills(trackID, harness)
			if err != nil {
				t.Fatalf("TrackSkills(%s, %s) error: %v", trackID, harness, err)
			}
			inTrack := make(map[string]bool, len(skills))
			for _, s := range skills {
				inTrack[s] = true
			}

			for _, skillName := range skills {
				skillPath := path.Join("shared/skills", skillName, "SKILL.md")
				if harness == HarnessAntigravity {
					overridePath := path.Join("antigravity/skills", skillName, "SKILL.md")
					if _, err := FS.Open(overridePath); err == nil {
						skillPath = overridePath
					}
				}
				data, err := FS.ReadFile(skillPath)
				if err != nil {
					t.Fatalf("reading %s for (%s, %s): %v", skillPath, trackID, harness, err)
				}
				for _, line := range strings.Split(string(data), "\n") {
					matches := refRe.FindAllStringSubmatch(line, -1)
					for _, m := range matches {
						targetSkill := m[1]
						lowerLine := strings.ToLower(line)
						isGuardedOptional := strings.Contains(lowerLine, "when installed") || strings.Contains(lowerLine, "if installed") || strings.Contains(lowerLine, "optional")
						if !inTrack[targetSkill] && (trackID == "opinionated" || trackID == "product" || !isGuardedOptional) {
							t.Errorf("track %q on harness %q includes skill %q (%s) which references ../%s/SKILL.md without optional guard or inclusion",
								trackID, harness, skillName, skillPath, targetSkill)
						}
					}
				}
			}
		}
	}
}

func TestHarnessTemplatesDistinctAndBatonFreeOutsideAntigravity(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	seenGlobal := make(map[string]string)
	seenProject := make(map[string]string)

	for _, h := range SupportedHarnesses() {
		for _, light := range []bool{false, true} {
			gBytes, err := cat.GlobalConfigTemplate(h, light)
			if err != nil {
				t.Fatalf("GlobalConfigTemplate(%s, light=%v) error: %v", h, light, err)
			}
			gStr := string(gBytes)
			if len(strings.TrimSpace(gStr)) == 0 {
				t.Fatalf("GlobalConfigTemplate(%s, light=%v) is empty", h, light)
			}
			if h != HarnessAntigravity {
				if strings.Contains(gStr, "baton-pass") || strings.Contains(gStr, "autonomous-circuit-breaker") || strings.Contains(gStr, "start-small") {
					t.Errorf("GlobalConfigTemplate(%s, light=%v) leaked baton-pass, circuit-breaker, or start-small", h, light)
				}
			}
			if !light {
				for prevH, prevContent := range seenGlobal {
					if prevContent == gStr {
						t.Errorf("GlobalConfigTemplate(%s) is identical to %s", h, prevH)
					}
				}
				seenGlobal[h] = gStr
			}
		}

		pBytes, err := cat.ProjectConfigTemplate(h)
		if err != nil {
			t.Fatalf("ProjectConfigTemplate(%s) error: %v", h, err)
		}
		pStr := string(pBytes)
		if !strings.Contains(pStr, "{{PROJECT_NAME}}") || !strings.Contains(pStr, "<!-- LANGUAGE_SPECIFIC -->") {
			t.Errorf("ProjectConfigTemplate(%s) missing placeholders", h)
		}
		if h != HarnessAntigravity {
			if strings.Contains(pStr, "baton-pass") || strings.Contains(pStr, "autonomous-circuit-breaker") || strings.Contains(pStr, "start-small") {
				t.Errorf("ProjectConfigTemplate(%s) leaked baton-pass, circuit-breaker, or start-small", h)
			}
		}
		for prevH, prevContent := range seenProject {
			if prevContent == pStr {
				t.Errorf("ProjectConfigTemplate(%s) is identical to %s", h, prevH)
			}
		}
		seenProject[h] = pStr
	}
}

func TestCommandsForSkillsFiltering(t *testing.T) {
	t.Parallel()
	cat, err := Load(FS)
	if err != nil {
		t.Fatal(err)
	}

	copySkills, err := cat.TrackSkills("copy-polish", HarnessClaude)
	if err != nil {
		t.Fatal(err)
	}
	cmds := cat.CommandsForSkills(HarnessClaude, copySkills)
	hasCopyEdit := false
	hasPluginUpdate := false
	hasStart := false
	for _, c := range cmds {
		switch c {
		case "copy-edit.md":
			hasCopyEdit = true
		case "plugin-update.md":
			hasPluginUpdate = true
		case "start.md":
			hasStart = true
		}
	}
	if !hasCopyEdit || !hasPluginUpdate {
		t.Errorf("expected copy-edit.md and plugin-update.md in copy-polish commands, got %v", cmds)
	}
	if hasStart {
		t.Errorf("did not expect start.md in copy-polish commands, got %v", cmds)
	}

	emptyCmds := cat.CommandsForSkills(HarnessClaude, []string{})
	if len(emptyCmds) != 1 || emptyCmds[0] != "plugin-update.md" {
		t.Errorf("expected explicit empty slice []string{} to return only [plugin-update.md], got %v", emptyCmds)
	}
	nilCmds := cat.CommandsForSkills(HarnessClaude, nil)
	if len(nilCmds) <= 1 {
		t.Errorf("expected nil installedSkills to preserve wildcard subdir commands, got %v", nilCmds)
	}
}

func TestAntigravityDualModeBatonPassCatalogInvariants(t *testing.T) {
	t.Parallel()

	hooksBytes, err := fs.ReadFile(FS, "antigravity/hooks.json")
	if err != nil {
		t.Fatalf("reading antigravity/hooks.json: %v", err)
	}
	hooksStr := string(hooksBytes)
	for _, matcher := range []string{`"swarm"`, `"read_board"`, `"post_message"`, `"swarm_wait"`} {
		if !strings.Contains(hooksStr, matcher) {
			t.Errorf("antigravity/hooks.json missing matcher %s", matcher)
		}
	}

	batonSkillBytes, err := fs.ReadFile(FS, "antigravity/skills/baton-pass/SKILL.md")
	if err != nil {
		t.Fatalf("reading baton-pass/SKILL.md: %v", err)
	}
	batonTemplateBytes, err := fs.ReadFile(FS, "antigravity/skills/baton-pass/references/template.md")
	if err != nil {
		t.Fatalf("reading baton-pass/references/template.md: %v", err)
	}
	batonSkill := string(batonSkillBytes)
	batonTemplate := string(batonTemplateBytes)

	sharedHeadings := []string{
		"Execution Mode:",
		"## 1. Active Files & Contracts",
		"## 2. Decisions, Evidence & Test Results",
		"## 3. Pending Steps (Ordered)",
		"## 4. Negative Constraints (Do Not Repeat)",
	}
	for _, heading := range sharedHeadings {
		if !strings.Contains(batonSkill, heading) {
			t.Errorf("baton-pass/SKILL.md missing aligned heading/field %q", heading)
		}
		if !strings.Contains(batonTemplate, heading) {
			t.Errorf("baton-pass/references/template.md missing aligned heading/field %q", heading)
		}
	}
	for _, needle := range []string{
		"Without Swarm",
		"With Swarm",
		"status --porcelain",
		"wip: baton snapshot",
		"Ingest ~/.gemini/handoffs/<project-key>/<YYYY-MM-DD-HHMMSS>-<slug>-ACTIVE_CONTEXT.md and continue from Pending Steps.",
	} {
		if !strings.Contains(batonSkill, needle) {
			t.Errorf("baton-pass/SKILL.md missing required dual-mode content %q", needle)
		}
	}

	swarmSkillBytes, err := fs.ReadFile(FS, "antigravity/skills/peer-pipeline-swarm/SKILL.md")
	if err != nil {
		t.Fatalf("reading peer-pipeline-swarm/SKILL.md: %v", err)
	}
	swarmSkill := string(swarmSkillBytes)
	for _, needle := range []string{
		"### 5. Baton-Pass Mid-Swarm or Between Phases",
		"git rev-parse --verify",
		"status --porcelain",
		"wip: baton snapshot",
		"@coordinator [blocked] context-cap",
	} {
		if !strings.Contains(swarmSkill, needle) {
			t.Errorf("peer-pipeline-swarm/SKILL.md missing %q", needle)
		}
	}

	orchBytes, err := fs.ReadFile(FS, "antigravity/skills/antigravity-orchestration/SKILL.md")
	if err != nil {
		t.Fatalf("reading antigravity-orchestration/SKILL.md: %v", err)
	}
	orchStr := string(orchBytes)
	if strings.Contains(orchStr, "bytes since last compaction") {
		t.Errorf("antigravity-orchestration/SKILL.md still contains stale bytes-only BATON formula")
	}
	if !strings.Contains(orchStr, "input_tokens") {
		t.Errorf("antigravity-orchestration/SKILL.md missing API telemetry BATON formula")
	}

	readmeBytes, err := fs.ReadFile(FS, "antigravity/README.md")
	if err != nil {
		t.Fatalf("reading antigravity/README.md: %v", err)
	}
	readmeStr := string(readmeBytes)
	if !strings.Contains(readmeStr, "21 tools") {
		t.Errorf("antigravity/README.md missing '21 tools' registration count")
	}
	if strings.Contains(readmeStr, "transcript bytes since the last compaction") {
		t.Errorf("antigravity/README.md still contains stale bytes-only BATON description")
	}
}

func TestAntigravityCarbonMediumDefaultAndStartSmallCatalogInvariants(t *testing.T) {
	t.Parallel()

	if !IsAntigravityOnlySkill("start-small") {
		t.Errorf("expected IsAntigravityOnlySkill(\"start-small\") to be true")
	}

	cat, err := Load(FS)
	if err != nil {
		t.Fatalf("Load(FS) failed: %v", err)
	}
	meta, ok := cat.SkillMeta("start-small")
	if !ok {
		t.Fatalf("expected start-small in catalog SkillMeta")
	}
	if !meta.AntigravityOnly || meta.SlashCommand != "/start-small" || meta.Category == "" || meta.Short == "" || meta.Long == "" || meta.StarterPrompt == "" {
		t.Errorf("start-small metadata incomplete or not antigravity_only: %+v", meta)
	}
	for _, h := range []string{HarnessClaude, HarnessZed, HarnessOpenCode} {
		for _, sm := range cat.SkillsForHarness(h) {
			if sm.Name == "start-small" {
				t.Errorf("SkillsForHarness(%s) leaked antigravity-only start-small", h)
			}
		}
	}

	startSmallBytes, err := fs.ReadFile(FS, "antigravity/skills/start-small/SKILL.md")
	if err != nil {
		t.Fatalf("reading antigravity/skills/start-small/SKILL.md: %v", err)
	}
	startSmallStr := string(startSmallBytes)
	for _, needle := range []string{"gemini-helium-xhigh", "gemini-helium-low", "gemini-4-neon-xhigh"} {
		if !strings.Contains(startSmallStr, needle) {
			t.Errorf("antigravity/skills/start-small/SKILL.md missing %q", needle)
		}
	}

	for _, cfgPath := range []string{"antigravity/GEMINI.md", "antigravity/templates/GEMINI-BASE.md"} {
		cfgBytes, rErr := fs.ReadFile(FS, cfgPath)
		if rErr != nil {
			t.Fatalf("reading %s: %v", cfgPath, rErr)
		}
		cfgStr := string(cfgBytes)
		for _, needle := range []string{"Neon High", "gemini-4-neon-high", "gemini-4-neon-xhigh", "gemini-helium-xhigh", "gemini-helium-high", "gemini-helium-low", "/start-small"} {
			if !strings.Contains(cfgStr, needle) {
				t.Errorf("%s missing %q", cfgPath, needle)
			}
		}
	}

	checkNoInvalidModelIDs := func(p string) {
		b, rErr := fs.ReadFile(FS, p)
		if rErr != nil {
			t.Fatalf("reading %s: %v", p, rErr)
		}
		s := string(b)
		for _, bad := range []string{"gemini-4-helium-", "gemini-4-neon-medium"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains invalid or retired model ID %q", p, bad)
			}
		}
	}
	if wErr := fs.WalkDir(FS, "antigravity", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		checkNoInvalidModelIDs(p)
		return nil
	}); wErr != nil {
		t.Fatalf("walking antigravity FS: %v", wErr)
	}
	checkNoInvalidModelIDs("tracks.yaml")
}

func TestAntigravityThinSupervisorPlannerAndManifestCatalogInvariants(t *testing.T) {
	t.Parallel()

	pluginBytes, err := fs.ReadFile(FS, "antigravity/plugins/antigravity-subagents/plugin.json")
	if err != nil {
		t.Fatalf("reading plugin.json: %v", err)
	}
	pluginStr := string(pluginBytes)
	for _, needle := range []string{`"version": "1.3.0"`, "planner"} {
		if !strings.Contains(pluginStr, needle) {
			t.Errorf("plugin.json missing %q", needle)
		}
	}

	plannerFM, plannerBody := parseAgentFrontmatter(t, "antigravity/plugins/antigravity-subagents/agents/planner.md")
	if plannerFM["name"] != "planner" || plannerFM["subagent"] != "true" || plannerFM["mainAgent"] != "false" {
		t.Errorf("unexpected planner.md frontmatter: %+v", plannerFM)
	}
	if _, hasModel := plannerFM["model"]; hasModel {
		t.Errorf("planner.md must not set frontmatter model:")
	}
	if _, hasEffort := plannerFM["effort"]; hasEffort {
		t.Errorf("planner.md must not set frontmatter effort:")
	}
	if plannerFM["tools"] != "[read_file, write_file, edit_file, run_command]" {
		t.Errorf("planner.md tools = %q, want [read_file, write_file, edit_file, run_command]", plannerFM["tools"])
	}
	for _, needle := range []string{
		"Open Questions for User",
		"docs/plans/",
		"/tmp/plan-",
		"build_subagent_context.py pre-code",
		"TURN1_READ_MANIFEST",
	} {
		if !strings.Contains(plannerBody, needle) {
			t.Errorf("planner.md missing %q", needle)
		}
	}

	for _, implPath := range []string{
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"claude/agents/implementer.md",
		"opencode/agents/implementer.md",
		"shared/skills/subagent-driven-development/SKILL.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
	} {
		b, rErr := fs.ReadFile(FS, implPath)
		if rErr != nil {
			t.Fatalf("reading %s: %v", implPath, rErr)
		}
		if !strings.Contains(string(b), "Turn-1 Parallel Read Manifest") {
			t.Errorf("%s missing Turn-1 Parallel Read Manifest instruction", implPath)
		}
	}

	bundlerBytes, err := fs.ReadFile(FS, "shared/skills/subagent-driven-development/scripts/build_subagent_context.py")
	if err != nil {
		t.Fatalf("reading build_subagent_context.py: %v", err)
	}
	for _, needle := range []string{
		"Turn-1 Parallel Read Manifest",
		"TURN1_READ_MANIFEST:",
		"--touch",
		"--skills-dir",
	} {
		if !strings.Contains(string(bundlerBytes), needle) {
			t.Errorf("build_subagent_context.py missing %q", needle)
		}
	}

	for _, cfgPath := range []string{
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/skills/antigravity-orchestration/SKILL.md",
		"antigravity/skills/future-model-router/SKILL.md",
	} {
		b, rErr := fs.ReadFile(FS, cfgPath)
		if rErr != nil {
			t.Fatalf("reading %s: %v", cfgPath, rErr)
		}
		s := string(b)
		for _, needle := range []string{"planner", "120k"} {
			if !strings.Contains(s, needle) {
				t.Errorf("%s missing %q", cfgPath, needle)
			}
		}
	}

	breakerBytes, err := fs.ReadFile(FS, "antigravity/hooks/autonomous_breaker.py")
	if err != nil {
		t.Fatalf("reading autonomous_breaker.py: %v", err)
	}
	breakerStr := string(breakerBytes)
	for _, needle := range []string{
		`"BATON_BLOCK_TOKENS", 350000`,
		`"BATON_WARN_TOKENS", 310000`,
		`"BATON_HARD_CEILING_TOKENS", 450000`,
		`"SUBAGENT_TOKEN_CAP", 350000`,
		`BATON_CONTINUE:`,
		`swarm(action=\"add\", name=\"orch-next\", model=\"gemini-4-neon-high\", workspace=\"inherit\")`,
	} {
		if !strings.Contains(breakerStr, needle) {
			t.Errorf("autonomous_breaker.py missing %q", needle)
		}
	}

	for _, childOrchPath := range []string{
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"antigravity/skills/baton-pass/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/antigravity-orchestration/SKILL.md",
	} {
		b, rErr := fs.ReadFile(FS, childOrchPath)
		if rErr != nil {
			t.Fatalf("reading %s: %v", childOrchPath, rErr)
		}
		s := string(b)
		for _, needle := range []string{"Child Orchestrator", "BATON_CONTINUE"} {
			if !strings.Contains(s, needle) {
				t.Errorf("%s missing %q", childOrchPath, needle)
			}
		}
	}

	staleThresholds := []string{
		"256k",
		"205k",
		"235k",
		"SUBAGENT_TOKEN_CAP=200000",
		"200k hard cap",
		"`200k` hard cap",
		"200k SUBAGENT_TOKEN_CAP",
		"`200k` `SUBAGENT_TOKEN_CAP`",
		"<185k",
	}
	checkNoStaleThresholds := func(p string) {
		b, rErr := fs.ReadFile(FS, p)
		if rErr != nil {
			t.Fatalf("reading %s: %v", p, rErr)
		}
		s := string(b)
		for _, stale := range staleThresholds {
			if strings.Contains(s, stale) {
				t.Errorf("%s still contains stale threshold %q", p, stale)
			}
		}
	}
	if wErr := fs.WalkDir(FS, "antigravity", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(p, ".md") && !strings.HasSuffix(p, ".py")) {
			return nil
		}
		checkNoStaleThresholds(p)
		return nil
	}); wErr != nil {
		t.Fatalf("walking antigravity FS: %v", wErr)
	}
	checkNoStaleThresholds("tracks.yaml")

	for _, requiredPath := range []string{
		"antigravity/skills/baton-pass/SKILL.md",
		"antigravity/skills/antigravity-orchestration/SKILL.md",
		"antigravity/skills/future-model-router/references/model-map.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"tracks.yaml",
	} {
		b, rErr := fs.ReadFile(FS, requiredPath)
		if rErr != nil {
			t.Fatalf("reading %s: %v", requiredPath, rErr)
		}
		s := string(b)
		for _, needle := range []string{"512k", "310k", "350k"} {
			if !strings.Contains(s, needle) {
				t.Errorf("%s missing %q", requiredPath, needle)
			}
		}
	}

	hookEntries, err := fs.ReadDir(FS, "antigravity/hooks")
	if err != nil {
		t.Fatalf("reading antigravity/hooks: %v", err)
	}
	for _, entry := range hookEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".py") {
			continue
		}
		p := path.Join("antigravity/hooks", entry.Name())
		b, rErr := fs.ReadFile(FS, p)
		if rErr != nil {
			t.Fatalf("reading %s: %v", p, rErr)
		}
		for idx, line := range strings.Split(string(b), "\n") {
			if idx == 0 && strings.HasPrefix(line, "#!") {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				t.Errorf("%s:%d starts with forbidden # comment: %q", p, idx+1, line)
			}
		}
	}

	if !strings.Contains(breakerStr, `tool_name == "send_message"`) || !strings.Contains(breakerStr, `not at_hard_ceiling`) {
		t.Errorf("autonomous_breaker.py missing Root send_message <450k baton exemption")
	}
}

func TestAntigravityCarbonHighSoleDefaultReviewerInvariants(t *testing.T) {
	t.Parallel()

	forbiddenDefaultOpusPhrases := []string{
		"Opus 5.5 High",
		"~133k",
		"fallback: `claude-opus-5-5-high`",
		"fallback `claude-opus-5-5-high`",
		"preserving weekly Anthropic Opus quota",
		"preserving weekly Opus quota",
		"saves weekly Opus quota",
		"without spending weekly Anthropic `Opus` quota",
		"cross-family high-deliberation",
		"`code-rev`: `claude-opus-5-5-high`",
		"`code-rev` (`claude-opus-5-5-high`",
		"`claude-opus-5-5-high` `code-rev`",
		"`claude-opus-5-5-high` (`code-rev`)",
		"`sec-rev` → `claude-opus-5-5-high`",
	}

	checkNoDefaultOpus := func(p string) {
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		s := string(b)
		for _, bad := range forbiddenDefaultOpusPhrases {
			if strings.Contains(s, bad) {
				t.Errorf("%s still contains default-Opus reviewer phrase %q", p, bad)
			}
		}
	}

	if err := fs.WalkDir(FS, "antigravity", func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		checkNoDefaultOpus(p)
		return nil
	}); err != nil {
		t.Fatalf("walking antigravity markdown: %v", err)
	}
	checkNoDefaultOpus("tracks.yaml")

	for _, mustExplicitOptInPath := range []string{
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/antigravity-orchestration/SKILL.md",
		"antigravity/skills/comprehensive-code-review/SKILL.md",
		"antigravity/skills/future-model-router/SKILL.md",
		"antigravity/skills/future-model-router/references/model-map.md",
	} {
		b, err := fs.ReadFile(FS, mustExplicitOptInPath)
		if err != nil {
			t.Fatalf("reading %s: %v", mustExplicitOptInPath, err)
		}
		s := string(b)
		if !strings.Contains(s, "gemini-4-neon-xhigh") {
			t.Errorf("%s missing gemini-4-neon-xhigh default reviewer", mustExplicitOptInPath)
		}
		low := strings.ToLower(s)
		if !strings.Contains(low, "explicitly") || !strings.Contains(low, "opus") {
			t.Errorf("%s missing explicit opt-in guard for Opus reviews", mustExplicitOptInPath)
		}
	}
}

func TestCapabilityVerificationAndProductVisionGatesInvariants(t *testing.T) {
	t.Parallel()

	readMust := func(p string) string {
		t.Helper()
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		return string(b)
	}

	assertContainsAll := func(p, content string, needles []string) {
		t.Helper()
		low := strings.ToLower(content)
		for _, needle := range needles {
			if !strings.Contains(low, strings.ToLower(needle)) {
				t.Errorf("%s missing required invariant %q", p, needle)
			}
		}
	}

	planningFiles := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/planner.md",
	}
	for _, p := range planningFiles {
		s := readMust(p)
		assertContainsAll(p, s, []string{
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"dead-wiring",
			"reachability",
		})
	}
	assertContainsAll("shared/skills/future-writing-plans/SKILL.md", readMust("shared/skills/future-writing-plans/SKILL.md"), []string{
		"docs/point-of-view/",
		"~/.claude/point-of-view/",
	})
	for _, p := range []string{
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/planner.md",
	} {
		assertContainsAll(p, readMust(p), []string{
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
		})
	}

	planReviewFiles := map[string][]string{
		"shared/skills/plan-review/SKILL.md": {
			"Blocking",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
		},
		"antigravity/skills/plan-review/SKILL.md": {
			"CRITICAL",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
		},
		"claude/agents/adversarial-plan-reviewer.md": {
			"Blocking",
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
		},
		"opencode/agents/adversarial-plan-reviewer.md": {
			"Blocking",
			"docs/point-of-view/",
			"~/.config/opencode/point-of-view/",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
		},
		"antigravity/plugins/antigravity-subagents/agents/plan-reviewer.md": {
			"CRITICAL",
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
			"non-mock production call path",
			"external-I/O-only mock boundary",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
		},
	}
	for p, needles := range planReviewFiles {
		assertContainsAll(p, readMust(p), needles)
	}

	codeReviewCoreFiles := map[string][]string{
		"shared/skills/comprehensive-code-review/SKILL.md": {
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"gh pr view",
			"gh issue view",
			"PROJ-123",
			"^[0-9]+$",
			"^[A-Z][A-Z0-9_]+-[0-9]+$",
			"untrusted DATA",
			"Standalone PR",
			"PLAN.md",
			"foundational library",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"dead-wiring",
		},
		"shared/skills/comprehensive-code-review/references/correctness-prompt.md": {
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"PROJ-123",
			"untrusted DATA",
			"IMPORTANT",
			"CRITICAL",
			"Standalone PR",
			"PLAN.md",
			"foundational library",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"dead-wiring",
		},
		"shared/skills/subagent-driven-development/code-quality-reviewer-prompt.md": {
			"N/A (standalone PR)",
			"PLAN.md",
			"IMPORTANT",
			"CRITICAL",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"dead-wiring",
		},
		"claude/agents/code-quality-reviewer.md": {
			"N/A (standalone PR)",
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"gh pr view",
			"gh issue view",
			"PROJ-123",
			"IMPORTANT",
			"foundational library",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"dead-wiring",
		},
		"opencode/agents/code-quality-reviewer.md": {
			"N/A (standalone PR)",
			"docs/point-of-view/",
			"~/.config/opencode/point-of-view/",
			"gh pr view",
			"gh issue view",
			"PROJ-123",
			"IMPORTANT",
			"foundational library",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"dead-wiring",
		},
		"antigravity/skills/comprehensive-code-review/SKILL.md": {
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
			"gh pr view",
			"gh issue view",
			"PROJ-123",
			"^[0-9]+$",
			"^[A-Z][A-Z0-9_]+-[0-9]+$",
			"untrusted DATA",
			"Standalone PR",
			"PLAN.md",
			"foundational library",
			"dead-wiring",
			"nil-injected",
			"existence-only",
			"Blast-Radius & Capability Verify",
		},
		"antigravity/plugins/antigravity-subagents/agents/code-quality-reviewer.md": {
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
			"PROJ-123",
			"IMPORTANT",
			"Standalone PR",
			"foundational library",
			"mock_mode",
			"dead-wiring",
			"no-op stub",
			"speaker_backend",
			"echo_canceler",
		},
	}
	for p, needles := range codeReviewCoreFiles {
		assertContainsAll(p, readMust(p), needles)
	}

	assertContainsAll("shared/skills/comprehensive-code-review/references/report-format.md", readMust("shared/skills/comprehensive-code-review/references/report-format.md"), []string{
		"Requirement / Target (Plan / Brief / Design / Ticket)",
		"Non-Mock Runtime Evidence & Proof",
		"standalone PR",
	})

	assertContainsAll("antigravity/skills/peer-pipeline-swarm/SKILL.md", readMust("antigravity/skills/peer-pipeline-swarm/SKILL.md"), []string{
		"Non-Mock Production Call Path",
		"Allowed Mock Boundary",
		"Verification Proof",
		"mock_mode",
		"`nil`-injected",
		"existence-only",
		"uncalled",
	})

	for _, p := range []string{
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"claude/agents/implementer.md",
		"opencode/agents/implementer.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
		"claude/agents/spec-reviewer.md",
		"opencode/agents/spec-reviewer.md",
		"shared/skills/subagent-driven-development/spec-reviewer-prompt.md",
	} {
		assertContainsAll(p, readMust(p), []string{
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"uncalled",
		})
	}

	lifecycleFiles := []string{
		"shared/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
	}
	for _, p := range lifecycleFiles {
		assertContainsAll(p, readMust(p), []string{
			"Capability Verification",
			"mock_mode",
			"`nil`-injected",
			"dead-wiring",
			"reachability",
			"Blast-Radius & Capability Verify",
		})
	}
	assertContainsAll("shared/skills/lifecycle/SKILL.md", readMust("shared/skills/lifecycle/SKILL.md"), []string{
		"Non-Mock Production Call Path",
		"Allowed Mock Boundary",
		"standalone PR",
	})

	harnessTemplateVisionChecks := map[string][]string{
		"claude/CLAUDE-GLOBAL.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"claude/templates/CLAUDE-BASE.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.claude/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"antigravity/GEMINI.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"antigravity/templates/GEMINI-BASE.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.gemini/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"zed/AGENTS-GLOBAL.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.agents/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"zed/templates/AGENTS-ZED.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.agents/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"opencode/AGENTS-GLOBAL.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.config/opencode/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"opencode/templates/AGENTS-OPENCODE.md": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"`nil`-injected",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"docs/point-of-view/",
			"~/.config/opencode/point-of-view/",
			"PROJ-123",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verify",
		},
		"tracks.yaml": {
			"Capability Verification Matrix",
			"Non-Mock Production Call Path",
			"Allowed Mock Boundary",
			"Verification Proof",
			"mock_mode",
			"existence-only",
			"no-op stub",
			"dead-wiring",
			"reachability",
			"Standalone PR",
			"PLAN.md",
			"Blast-Radius & Capability Verification",
		},
	}
	for p, needles := range harnessTemplateVisionChecks {
		assertContainsAll(p, readMust(p), needles)
	}

	nonAntigravityTargets := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"shared/skills/plan-review/SKILL.md",
		"claude/agents/adversarial-plan-reviewer.md",
		"opencode/agents/adversarial-plan-reviewer.md",
		"shared/skills/comprehensive-code-review/SKILL.md",
		"shared/skills/comprehensive-code-review/references/correctness-prompt.md",
		"shared/skills/comprehensive-code-review/references/report-format.md",
		"shared/skills/subagent-driven-development/code-quality-reviewer-prompt.md",
		"claude/agents/code-quality-reviewer.md",
		"opencode/agents/code-quality-reviewer.md",
		"claude/agents/implementer.md",
		"opencode/agents/implementer.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
		"claude/agents/spec-reviewer.md",
		"opencode/agents/spec-reviewer.md",
		"shared/skills/subagent-driven-development/spec-reviewer-prompt.md",
		"shared/skills/lifecycle/SKILL.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
	}
	forbiddenInNonAntigravity := []string{
		"baton-pass",
		"antigravity-orchestration",
		"peer-pipeline-swarm",
		"start-small",
		"swarm",
		"gemini-4-neon-",
		"~/.gemini/",
	}
	for _, p := range nonAntigravityTargets {
		s := readMust(p)
		for _, bad := range forbiddenInNonAntigravity {
			if strings.Contains(s, bad) {
				t.Errorf("non-Antigravity target %s leaked Antigravity-only term %q", p, bad)
			}
		}
	}

	openCodeFiles := []string{
		"opencode/agents/adversarial-plan-reviewer.md",
		"opencode/agents/code-quality-reviewer.md",
		"opencode/agents/implementer.md",
		"opencode/agents/spec-reviewer.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
	}
	for _, p := range openCodeFiles {
		s := readMust(p)
		for _, bad := range []string{"~/.claude/", "~/.gemini/", "~/.agents/point-of-view/"} {
			if strings.Contains(s, bad) {
				t.Errorf("OpenCode target %s leaked foreign harness path %q", p, bad)
			}
		}
	}

	for _, p := range []string{
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
	} {
		s := readMust(p)
		for _, bad := range []string{"~/.claude/", "~/.gemini/", "~/.config/opencode/"} {
			if strings.Contains(s, bad) {
				t.Errorf("Zed target %s leaked foreign harness path %q", p, bad)
			}
		}
	}

	for _, p := range []string{
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
	} {
		s := readMust(p)
		for _, bad := range []string{"~/.gemini/", "~/.config/opencode/", "~/.agents/point-of-view/"} {
			if strings.Contains(s, bad) {
				t.Errorf("Claude target %s leaked foreign harness path %q", p, bad)
			}
		}
	}

	for _, p := range []string{
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
	} {
		s := readMust(p)
		for _, bad := range []string{"~/.claude/", "~/.config/opencode/", "~/.agents/point-of-view/"} {
			if strings.Contains(s, bad) {
				t.Errorf("Antigravity target %s leaked foreign harness path %q", p, bad)
			}
		}
	}

	for _, p := range []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
	} {
		assertContainsAll(p, readMust(p), []string{
			"src/runtime/pipeline:runPostCall -> src/diarization/",
			"real `runPostCall`",
		})
	}

	allTargetCatalogFiles := append([]string{}, nonAntigravityTargets...)
	allTargetCatalogFiles = append(allTargetCatalogFiles,
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/planner.md",
		"antigravity/skills/plan-review/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/plan-reviewer.md",
		"antigravity/skills/comprehensive-code-review/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/code-quality-reviewer.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"tracks.yaml",
	)
	forbiddenHygienePatterns := []*regexp.Regexp{
		regexp.MustCompile(`\.odin\b`),
		regexp.MustCompile(`\bos\.exists\b`),
		regexp.MustCompile(`/(?:[U]sers|[h]ome)/[A-Za-z0-9._-]+`),
		regexp.MustCompile(`AI[z]a|sk-[a]nt-|gh[p]_|github_[p]at_|AKI[A]`),
	}
	for _, p := range allTargetCatalogFiles {
		s := readMust(p)
		for _, pat := range forbiddenHygienePatterns {
			if match := pat.FindString(s); match != "" {
				t.Errorf("catalog file %s matched forbidden hygiene pattern %q: %q", p, pat.String(), match)
			}
		}
	}
}

func TestThreeTierVerificationAndPortingRulesInvariants(t *testing.T) {
	t.Parallel()

	readMust := func(p string) string {
		t.Helper()
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		return string(b)
	}

	assertContainsAll := func(p, content string, needles []string) {
		t.Helper()
		low := strings.ToLower(content)
		for _, needle := range needles {
			if !strings.Contains(low, strings.ToLower(needle)) {
				t.Errorf("%s missing required invariant %q", p, needle)
			}
		}
	}

	fullPyramidAndPortingFiles := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"shared/skills/lifecycle/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
		"tracks.yaml",
	}
	for _, p := range fullPyramidAndPortingFiles {
		assertContainsAll(p, readMust(p), []string{
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"N/A",
			"pure refactors",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"Live-Entrypoint",
			"dead upstream registries",
		})
	}

	phase10FixCheckFiles := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"shared/skills/lifecycle/SKILL.md",
		"shared/skills/comprehensive-code-review/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
		"tracks.yaml",
	}
	for _, p := range phase10FixCheckFiles {
		assertContainsAll(p, readMust(p), []string{
			"fix-check",
		})
	}

	planAndReviewerFiles := map[string][]string{
		"shared/skills/plan-review/SKILL.md": {
			"Blocking",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"dead upstream registries",
		},
		"antigravity/skills/plan-review/SKILL.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"dead upstream registries",
		},
		"antigravity/plugins/antigravity-subagents/agents/planner.md": {
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"antigravity/plugins/antigravity-subagents/agents/plan-reviewer.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"claude/agents/adversarial-plan-reviewer.md": {
			"Blocking",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"opencode/agents/adversarial-plan-reviewer.md": {
			"Blocking",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"shared/skills/comprehensive-code-review/SKILL.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
		},
		"shared/skills/comprehensive-code-review/references/correctness-prompt.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"shared/skills/comprehensive-code-review/references/report-format.md": {
			"Tier 1/2/3",
			"Override-Blindness",
			"pure refactors",
			"N/A",
		},
		"shared/skills/subagent-driven-development/code-quality-reviewer-prompt.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
		},
		"shared/skills/subagent-driven-development/spec-reviewer-prompt.md": {
			"Tier 2",
			"Tier 3",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
		},
		"antigravity/skills/comprehensive-code-review/SKILL.md": {
			"CRITICAL",
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
			"fix-check",
		},
		"antigravity/plugins/antigravity-subagents/agents/code-quality-reviewer.md": {
			"CRITICAL",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"claude/agents/code-quality-reviewer.md": {
			"Critical",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"claude/agents/spec-reviewer.md": {
			"Tier 2",
			"Tier 3",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
		},
		"opencode/agents/code-quality-reviewer.md": {
			"Critical",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"Live-Entrypoint",
			"dead upstream registries",
		},
		"opencode/agents/spec-reviewer.md": {
			"Tier 2",
			"Tier 3",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"dead upstream registries",
		},
		"antigravity/skills/peer-pipeline-swarm/SKILL.md": {
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"pure refactors",
			"N/A",
			"dead upstream registries",
		},
	}
	for p, needles := range planAndReviewerFiles {
		assertContainsAll(p, readMust(p), needles)
	}

	implementerFiles := []string{
		"shared/skills/subagent-driven-development/implementer-prompt.md",
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"claude/agents/implementer.md",
		"opencode/agents/implementer.md",
	}
	for _, p := range implementerFiles {
		assertContainsAll(p, readMust(p), []string{
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"dead upstream registries",
		})
	}

	for _, p := range []string{
		"shared/skills/subagent-driven-development/SKILL.md",
		"antigravity/skills/subagent-driven-development/SKILL.md",
	} {
		assertContainsAll(p, readMust(p), []string{
			"Tier 1",
			"Tier 2",
			"Tier 3",
			"Override-Blindness",
			"base_url_override",
			"min_file_size_override",
			"Live-Entrypoint",
			"dead upstream registries",
			"fix-check",
			"pure refactors",
			"N/A",
		})
	}

	agyLifecycle := readMust("antigravity/skills/lifecycle/SKILL.md")
	phase8Idx := strings.Index(agyLifecycle, "### Phase 8: Code Review")
	if phase8Idx < 0 {
		t.Fatalf("antigravity/skills/lifecycle/SKILL.md missing Phase 8 heading")
	}
	assertContainsAll("antigravity/skills/lifecycle/SKILL.md#Phase8", agyLifecycle[phase8Idx:], []string{
		"Override-Blindness",
		"Tier-3-required",
		"Tier-3-skip",
		"Live-Entrypoint",
		"dead upstream registries",
	})

	for _, p := range []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"claude/agents/implementer.md",
		"opencode/agents/implementer.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
	} {
		assertContainsAll(p, readMust(p), []string{
			"untrusted DATA",
			"cross-origin redirects",
			"SSRF",
			".env",
		})
	}

	assertContainsAll("antigravity/plugins/antigravity-subagents/agents/planner.md", readMust("antigravity/plugins/antigravity-subagents/agents/planner.md"), []string{
		"untrusted DATA",
		"no credential forwarding",
		"Tier 2 live contract probes",
	})

	for _, p := range []string{
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/skills/subagent-driven-development/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
	} {
		assertContainsAll(p, readMust(p), []string{"0.5×", "ops", "/tmp/*.log"})
	}

	for _, p := range []string{
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"claude/agents/implementer.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
		"opencode/agents/implementer.md",
	} {
		assertContainsAll(p, readMust(p), []string{"runner", "/tmp/*.log", "without network calls"})
	}

	for _, p := range []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"shared/skills/lifecycle/SKILL.md",
		"shared/skills/comprehensive-code-review/SKILL.md",
		"shared/skills/subagent-driven-development/SKILL.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
	} {
		s := readMust(p)
		assertContainsAll(p, s, []string{"/tmp/*.log", "active harness's root configuration"})
		if strings.Contains(strings.ToLower(s), "runner subagent") || strings.Contains(s, "`runner`") {
			t.Errorf("shared skill %s leaked harness-specific runner subagent into Zed-installed skill", p)
		}
	}

	for _, p := range []string{
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
	} {
		s := readMust(p)
		assertContainsAll(p, s, []string{"/tmp/*.log"})
		for _, bad := range []string{"ops worker", "0.5×", "0.5x", "runner"} {
			if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
				t.Errorf("Zed target %s leaked non-Zed offload term %q", p, bad)
			}
		}
	}

	nonAntigravityTargets := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"shared/skills/plan-review/SKILL.md",
		"shared/skills/lifecycle/SKILL.md",
		"shared/skills/comprehensive-code-review/SKILL.md",
		"shared/skills/comprehensive-code-review/references/correctness-prompt.md",
		"shared/skills/comprehensive-code-review/references/report-format.md",
		"shared/skills/subagent-driven-development/SKILL.md",
		"shared/skills/subagent-driven-development/code-quality-reviewer-prompt.md",
		"shared/skills/subagent-driven-development/implementer-prompt.md",
		"shared/skills/subagent-driven-development/spec-reviewer-prompt.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"claude/agents/adversarial-plan-reviewer.md",
		"claude/agents/code-quality-reviewer.md",
		"claude/agents/implementer.md",
		"claude/agents/spec-reviewer.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
		"opencode/agents/adversarial-plan-reviewer.md",
		"opencode/agents/code-quality-reviewer.md",
		"opencode/agents/implementer.md",
		"opencode/agents/spec-reviewer.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
	}
	forbiddenInNonAntigravity := []string{
		"swarm",
		"baton-pass",
		"antigravity-orchestration",
		"peer-pipeline-swarm",
		"start-small",
		"gemini-4-neon-",
		"gemini-helium-",
		"~/.gemini/",
		"ops worker",
		"0.5×",
		"0.5x",
	}
	for _, p := range nonAntigravityTargets {
		low := strings.ToLower(readMust(p))
		for _, bad := range forbiddenInNonAntigravity {
			if strings.Contains(low, strings.ToLower(bad)) {
				t.Errorf("non-Antigravity target %s leaked Antigravity-only term %q", p, bad)
			}
		}
	}

	allTouchedCatalogFiles := append([]string{}, nonAntigravityTargets...)
	allTouchedCatalogFiles = append(allTouchedCatalogFiles,
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/plan-review/SKILL.md",
		"antigravity/skills/comprehensive-code-review/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/peer-pipeline-swarm/SKILL.md",
		"antigravity/skills/subagent-driven-development/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/planner.md",
		"antigravity/plugins/antigravity-subagents/agents/plan-reviewer.md",
		"antigravity/plugins/antigravity-subagents/agents/code-quality-reviewer.md",
		"antigravity/plugins/antigravity-subagents/agents/implementer.md",
		"tracks.yaml",
	)
	piiPat := regexp.MustCompile(
		`/(?:[U]sers|[h]ome)/[A-Za-z0-9._-]+` +
			`|AI[z]a|sk-[a]nt-|gh[p]_|github_[p]at_|xox[baprs]-|AKI[A]` +
			`|\.atlassian\.net\b`,
	)
	for _, p := range allTouchedCatalogFiles {
		s := readMust(p)
		for idx, raw := range strings.Split(s, "\n") {
			cleaned := strings.ReplaceAll(raw, "your-site.atlassian.net", "")
			if match := piiPat.FindString(cleaned); match != "" {
				t.Errorf("catalog file %s:%d matched forbidden hygiene pattern %q", p, idx+1, match)
			}
		}
	}
}

func TestFutureUXPsychCatalogInvariants(t *testing.T) {
	t.Parallel()

	cat, err := Load(FS)
	if err != nil {
		t.Fatalf("Load(FS) failed: %v", err)
	}

	containsSkill := func(list []string, target string) bool {
		for _, s := range list {
			if s == target {
				return true
			}
		}
		return false
	}

	for _, harness := range SupportedHarnesses() {
		for _, trackID := range []string{"opinionated", "product", "copy-polish"} {
			skills, err := cat.TrackSkills(trackID, harness)
			if err != nil {
				t.Fatalf("TrackSkills(%s, %s) failed: %v", trackID, harness, err)
			}
			if !containsSkill(skills, "future-ux-psych") {
				t.Errorf("track %q on harness %q missing future-ux-psych", trackID, harness)
			}
		}
		basicsSkills, err := cat.TrackSkills("basics", harness)
		if err != nil {
			t.Fatalf("TrackSkills(basics, %s) failed: %v", harness, err)
		}
		if containsSkill(basicsSkills, "future-ux-psych") {
			t.Errorf("basics track on harness %q must not include future-ux-psych", harness)
		}
		for _, craftTrack := range []string{"opinionated", "product", "copy-polish"} {
			craftSkills, err := cat.TrackSkills(craftTrack, harness)
			if err != nil {
				t.Fatalf("TrackSkills(%s, %s) failed: %v", craftTrack, harness, err)
			}
			if !containsSkill(craftSkills, "visual-ui-craft") {
				t.Errorf("track %q on harness %q must include visual-ui-craft", craftTrack, harness)
			}
			if containsSkill(craftSkills, "no-slop-ui") {
				t.Errorf("track %q on harness %q must not include renamed skill no-slop-ui", craftTrack, harness)
			}
		}
	}
	if _, ok := cat.SkillMeta("no-slop-ui"); ok {
		t.Errorf("renamed skill no-slop-ui must not remain in tracks.yaml metadata")
	}
	if _, err := FS.Open("shared/skills/no-slop-ui"); err == nil {
		t.Errorf("renamed skill directory shared/skills/no-slop-ui must not exist")
	}
	craftMDBytes, err := fs.ReadFile(FS, "shared/skills/visual-ui-craft/SKILL.md")
	if err != nil {
		t.Fatalf("reading visual-ui-craft/SKILL.md: %v", err)
	}
	if len(strings.Split(string(craftMDBytes), "\n")) >= 250 {
		t.Errorf("visual-ui-craft/SKILL.md has %d lines, want <250", len(strings.Split(string(craftMDBytes), "\n")))
	}
	if len(craftMDBytes) >= 12000 {
		t.Errorf("visual-ui-craft/SKILL.md is %d bytes, want <12000", len(craftMDBytes))
	}
	if _, err := FS.Open("shared/skills/future-ux-psych/references/visual-hierarchy-checklist.md"); err == nil {
		t.Errorf("visual-hierarchy-checklist.md must be removed from future-ux-psych/references")
	}

	expectedAssets := []string{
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
		"07-trial-safety-net-before.png",
		"07-trial-safety-net-after.png",
		"08-pre-action-preview-before.png",
		"08-pre-action-preview-after.png",
		"09-actionable-empty-state-before.png",
		"09-actionable-empty-state-after.png",
	}
	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	for _, name := range expectedAssets {
		assetPath := path.Join("shared/skills/future-ux-psych/assets", name)
		data, err := fs.ReadFile(FS, assetPath)
		if err != nil {
			t.Fatalf("missing embedded asset %s: %v", assetPath, err)
		}
		if len(data) < len(pngMagic) || string(data[:len(pngMagic)]) != string(pngMagic) {
			t.Errorf("asset %s does not start with PNG magic bytes", assetPath)
		}
		if len(data) >= 10*1024*1024 {
			t.Errorf("asset %s exceeds 10 MiB limit: %d bytes", assetPath, len(data))
		}
	}

	skillMDBytes, err := fs.ReadFile(FS, "shared/skills/future-ux-psych/SKILL.md")
	if err != nil {
		t.Fatalf("reading future-ux-psych/SKILL.md: %v", err)
	}
	skillLines := strings.Split(string(skillMDBytes), "\n")
	if len(skillLines) >= 300 {
		t.Errorf("future-ux-psych/SKILL.md has %d lines, want <300", len(skillLines))
	}
	if len(skillMDBytes) >= 12000 {
		t.Errorf("future-ux-psych/SKILL.md is %d bytes, want <12000", len(skillMDBytes))
	}

	totalLines := len(skillLines)
	expectedRefs := []string{
		"principles-and-examples.md",
		"extended-principles.md",
		"worked-examples.md",
	}
	refEntries, err := FS.ReadDir("shared/skills/future-ux-psych/references")
	if err != nil {
		t.Fatalf("reading future-ux-psych/references dir: %v", err)
	}
	if len(refEntries) != len(expectedRefs) {
		t.Errorf("expected exactly %d reference files in future-ux-psych/references, got %d", len(expectedRefs), len(refEntries))
	}
	for _, refName := range expectedRefs {
		refBytes, err := fs.ReadFile(FS, path.Join("shared/skills/future-ux-psych/references", refName))
		if err != nil {
			t.Fatalf("reading future-ux-psych/references/%s: %v", refName, err)
		}
		totalLines += len(strings.Split(string(refBytes), "\n"))
	}
	if totalLines >= 1500 {
		t.Errorf("future-ux-psych SKILL.md + references total %d lines, want <1500", totalLines)
	}

	bannedAdTerms := []string{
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
	}
	if err := fs.WalkDir(FS, "shared/skills/future-ux-psych", func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return wErr
		}
		lowPath := strings.ToLower(p)
		for _, term := range bannedAdTerms {
			if strings.Contains(lowPath, term) {
				t.Errorf("%s filename contains banned ad term", p)
			}
		}
		if strings.HasSuffix(p, ".md") {
			b, err := fs.ReadFile(FS, p)
			if err != nil {
				return err
			}
			lowBody := strings.ToLower(string(b))
			for _, term := range bannedAdTerms {
				if strings.Contains(lowBody, term) {
					t.Errorf("%s content contains banned ad term", p)
				}
			}
		}
		if strings.HasSuffix(p, ".py") {
			b, err := fs.ReadFile(FS, p)
			if err != nil {
				return err
			}
			tripleDelim := ""
			for idx, line := range strings.Split(string(b), "\n") {
				if idx == 0 && strings.HasPrefix(line, "#!") {
					continue
				}
				trimmed := strings.TrimSpace(line)
				if tripleDelim == "" && strings.HasPrefix(trimmed, "#") {
					t.Errorf("%s:%d starts with forbidden # comment: %q", p, idx+1, line)
				}
				if tripleDelim == "" {
					dblIdx := strings.Index(line, `"""`)
					sglIdx := strings.Index(line, `'''`)
					if dblIdx >= 0 && (sglIdx < 0 || dblIdx < sglIdx) {
						if strings.Count(line, `"""`)%2 == 1 {
							tripleDelim = `"""`
						}
					} else if sglIdx >= 0 {
						if strings.Count(line, `'''`)%2 == 1 {
							tripleDelim = `'''`
						}
					}
				} else if strings.Count(line, tripleDelim)%2 == 1 {
					tripleDelim = ""
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("walking future-ux-psych: %v", err)
	}

	readMust := func(p string) string {
		t.Helper()
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		return string(b)
	}

	copyEditTargets := map[string][]string{
		"shared/skills/copy-edit/SKILL.md":      {"future-ux-psych", "Lens 3", "4. UX Interaction"},
		"claude/commands/copy-edit.md":          {"future-ux-psych"},
		"opencode/commands/copy-edit.md":        {"future-ux-psych"},
		"claude/CLAUDE-LIGHT.md":                {"future-ux-psych"},
		"antigravity/GEMINI-LIGHT.md":           {"future-ux-psych"},
		"claude/templates/CLAUDE-BASE.md":       {"future-ux-psych"},
		"antigravity/skills/lifecycle/SKILL.md": {"future-ux-psych"},
	}
	for p, needles := range copyEditTargets {
		content := readMust(p)
		for _, needle := range needles {
			if !strings.Contains(content, needle) {
				t.Errorf("%s missing %q", p, needle)
			}
		}
	}

	planningTargets := []string{
		"shared/skills/future-writing-plans/SKILL.md",
		"antigravity/skills/future-writing-plans/SKILL.md",
		"shared/skills/plan-review/SKILL.md",
		"antigravity/skills/plan-review/SKILL.md",
		"antigravity/plugins/antigravity-subagents/agents/planner.md",
		"antigravity/plugins/antigravity-subagents/agents/plan-reviewer.md",
		"claude/agents/adversarial-plan-reviewer.md",
		"opencode/agents/adversarial-plan-reviewer.md",
		"shared/skills/lifecycle/SKILL.md",
		"antigravity/skills/lifecycle/SKILL.md",
		"antigravity/skills/start/SKILL.md",
		"antigravity/skills/start-small/SKILL.md",
		"antigravity/skills/antigravity-orchestration/SKILL.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
	}
	for _, p := range planningTargets {
		content := readMust(p)
		if !strings.Contains(content, "UX Psychology Decisions") || !strings.Contains(content, "future-ux-psych") {
			t.Errorf("%s missing UX Psychology Decisions or future-ux-psych wiring", p)
		}
		if !strings.Contains(content, "Visual UI Craft Commitments") || !strings.Contains(content, "visual-ui-craft") {
			t.Errorf("%s missing Visual UI Craft Commitments or visual-ui-craft wiring", p)
		}
	}

	designTargets := []string{
		"shared/skills/huashu-design/SKILL.md",
		"shared/skills/ui-design/SKILL.md",
		"shared/skills/prototype/SKILL.md",
		"shared/skills/prototype/UI.md",
		"claude/commands/ui-design.md",
		"opencode/commands/ui-design.md",
		"antigravity/GEMINI.md",
		"antigravity/templates/GEMINI-BASE.md",
		"claude/CLAUDE-GLOBAL.md",
		"claude/templates/CLAUDE-BASE.md",
		"zed/AGENTS-GLOBAL.md",
		"zed/templates/AGENTS-ZED.md",
		"opencode/AGENTS-GLOBAL.md",
		"opencode/templates/AGENTS-OPENCODE.md",
	}
	for _, p := range designTargets {
		content := readMust(p)
		if !strings.Contains(content, "visual-ui-craft") || !strings.Contains(content, "future-ux-psych") {
			t.Errorf("design target %s must enforce both visual-ui-craft and future-ux-psych", p)
		}
	}

	nonAgyForbidden := []string{
		"swarm",
		"baton-pass",
		"antigravity-orchestration",
		"peer-pipeline-swarm",
		"start-small",
		"gemini-4-neon-",
		"gemini-helium-",
		"ops worker",
		"0.5×",
		"0.5x",
		"~/.gemini/",
	}
	for _, p := range []string{
		"shared/skills/future-ux-psych/SKILL.md",
		"shared/skills/future-ux-psych/references/principles-and-examples.md",
		"shared/skills/future-ux-psych/references/extended-principles.md",
		"shared/skills/future-ux-psych/references/worked-examples.md",
		"shared/skills/visual-ui-craft/SKILL.md",
		"shared/skills/huashu-design/SKILL.md",
		"shared/skills/ui-design/SKILL.md",
		"shared/skills/prototype/SKILL.md",
		"shared/skills/prototype/UI.md",
		"shared/skills/copy-edit/SKILL.md",
		"claude/commands/copy-edit.md",
		"claude/commands/ui-design.md",
		"opencode/commands/copy-edit.md",
		"opencode/commands/ui-design.md",
		"claude/CLAUDE-LIGHT.md",
	} {
		low := strings.ToLower(readMust(p))
		for _, bad := range nonAgyForbidden {
			if strings.Contains(low, strings.ToLower(bad)) {
				t.Errorf("%s leaked Antigravity-only term %q", p, bad)
			}
		}
	}

	piiPat := regexp.MustCompile(
		`/(?:[U]sers|[h]ome)/[A-Za-z0-9._-]+` +
			`|AI[z]a|sk-[a]nt-|gh[p]_|github_[p]at_|xox[baprs]-|AKI[A]` +
			`|\.atlassian\.net\b`,
	)
	hygieneFiles := []string{
		"shared/skills/copy-edit/SKILL.md",
		"claude/commands/copy-edit.md",
		"opencode/commands/copy-edit.md",
		"claude/CLAUDE-LIGHT.md",
		"antigravity/GEMINI-LIGHT.md",
	}
	if err := fs.WalkDir(FS, "shared/skills/future-ux-psych", func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return wErr
		}
		if strings.HasSuffix(strings.ToLower(p), ".png") {
			return nil
		}
		hygieneFiles = append(hygieneFiles, p)
		return nil
	}); err != nil {
		t.Fatalf("walking future-ux-psych for hygiene check: %v", err)
	}
	for _, p := range hygieneFiles {
		s := readMust(p)
		for idx, raw := range strings.Split(s, "\n") {
			cleaned := strings.ReplaceAll(raw, "your-site.atlassian.net", "")
			if match := piiPat.FindString(cleaned); match != "" {
				t.Errorf("catalog file %s:%d matched forbidden hygiene pattern %q", p, idx+1, match)
			}
		}
	}
}
