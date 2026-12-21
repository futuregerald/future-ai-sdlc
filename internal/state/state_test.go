package state

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/catalog"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
)

func TestStoreSaveFindAndUninstallPreservesUserAssetsAndHooks(t *testing.T) {
	tmp := t.TempDir()
	env := platform.Env{
		GOOS:    "darwin",
		GOARCH:  "arm64",
		HomeDir: tmp,
	}

	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatalf("catalog.Load error: %v", err)
	}

	paths, err := env.ResolvePaths("antigravity", "global", "")
	if err != nil {
		t.Fatal(err)
	}

	pluginSkillFile := filepath.Join(paths.SkillsDir, "start", "SKILL.md")
	localNoteFile := filepath.Join(paths.SkillsDir, "start", "references", "team.local.md")
	userSkillFile := filepath.Join(paths.SkillsDir, "my-custom-skill", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(localNoteFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(userSkillFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pluginSkillFile, []byte("# start"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localNoteFile, []byte("keep local"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userSkillFile, []byte("# user skill"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(paths.HooksDir, 0755); err != nil {
		t.Fatal(err)
	}
	breakerPy := filepath.Join(paths.HooksDir, "autonomous_breaker.py")
	if err := os.WriteFile(breakerPy, []byte("print('ok')"), 0644); err != nil {
		t.Fatal(err)
	}
	coTenantHooks := `{"impeccable-design-detector":{"enabled":true},"autonomous-circuit-breaker":{"enabled":true}}`
	if err := os.WriteFile(paths.HooksJSON, []byte(coTenantHooks), 0644); err != nil {
		t.Fatal(err)
	}

	store := NewStore(env.StateFilePath())
	legacy, ok := DiscoverLegacyReceipt(env, cat, "antigravity", "global", "")
	if !ok || legacy == nil {
		t.Fatalf("expected DiscoverLegacyReceipt to detect v3.x install")
	}
	if legacy.Track != "opinionated" || !legacy.HooksMerged {
		t.Errorf("unexpected legacy receipt: %+v", legacy)
	}

	if err := store.Upsert(*legacy); err != nil {
		t.Fatalf("store.Upsert error: %v", err)
	}
	found, exists, err := store.Find("antigravity", "global", paths.RootDir)
	if err != nil || !exists || found == nil {
		t.Fatalf("store.Find failed: %v, %v", exists, err)
	}

	res, err := Uninstall(env, cat, *found, backup.NewManager(env.BackupsDir()), false)
	if err != nil {
		t.Fatalf("Uninstall error: %v", err)
	}
	if !res.HooksCleaned {
		t.Errorf("expected HooksCleaned=true")
	}
	if _, err := os.Stat(pluginSkillFile); !os.IsNotExist(err) {
		t.Errorf("expected pluginSkillFile removed")
	}
	if _, err := os.Stat(localNoteFile); err != nil {
		t.Errorf("expected localNoteFile (*.local.md) preserved: %v", err)
	}
	if _, err := os.Stat(userSkillFile); err != nil {
		t.Errorf("expected user-authored my-custom-skill preserved: %v", err)
	}
	if _, err := os.Stat(breakerPy); !os.IsNotExist(err) {
		t.Errorf("expected autonomous_breaker.py removed")
	}
	hooksAfter, err := os.ReadFile(paths.HooksJSON)
	if err != nil {
		t.Fatalf("expected hooks.json preserved for co-tenant hook: %v", err)
	}
	if !strings.Contains(string(hooksAfter), "impeccable-design-detector") || strings.Contains(string(hooksAfter), "autonomous-circuit-breaker") {
		t.Errorf("unexpected hooks.json after uninstall:\n%s", string(hooksAfter))
	}

	symRepo := filepath.Join(t.TempDir(), "external-skills")
	if err := os.MkdirAll(filepath.Join(symRepo, "start"), 0755); err != nil {
		t.Fatal(err)
	}
	externalSkill := filepath.Join(symRepo, "start", "SKILL.md")
	if err := os.WriteFile(externalSkill, []byte("# external"), 0644); err != nil {
		t.Fatal(err)
	}
	symProj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(symProj, ".claude"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(symRepo, filepath.Join(symProj, ".claude", "skills")); err != nil {
		t.Fatal(err)
	}
	if _, ok := DiscoverLegacyReceipt(env, cat, "claude", "project", symProj); ok {
		t.Errorf("DiscoverLegacyReceipt must not follow symlinked .claude/skills directory")
	}
}

func TestDiscoverLegacyReceiptSweepsRetiredV3SkillsAndCommands(t *testing.T) {
	tmp := t.TempDir()
	env := platform.Env{
		GOOS:    "darwin",
		GOARCH:  "arm64",
		HomeDir: tmp,
	}

	v4FS := fstest.MapFS{
		"tracks.yaml": &fstest.MapFile{
			Data: []byte("version: \"4.0.0\"\ntracks:\n  - id: opinionated\n    name: Opinionated\n    skills: [start]\nskills:\n  - name: start\n    category: workflow\n    slash_command: /start\n    short: Start\n    long: Start workflow\n    starter_prompt: /start\n"),
		},
		"claude/commands/start.md": &fstest.MapFile{
			Data: []byte("# /start\n"),
		},
	}
	cat, err := catalog.Load(v4FS)
	if err != nil {
		t.Fatalf("catalog.Load(v4FS) error: %v", err)
	}

	projDir := filepath.Join(tmp, "legacy-proj")
	paths, err := env.ResolvePaths("claude", "project", projDir)
	if err != nil {
		t.Fatal(err)
	}

	activeSkillFile := filepath.Join(paths.SkillsDir, "start", "SKILL.md")
	retiredToTicketsFile := filepath.Join(paths.SkillsDir, "to-tickets", "SKILL.md")
	retiredImplementFile := filepath.Join(paths.SkillsDir, "implement", "SKILL.md")
	retiredLocalNote := filepath.Join(paths.SkillsDir, "implement", "references", "team.local.md")
	retiredCmdFile := filepath.Join(paths.CommandsDir, "to-tickets.md")
	userCustomCmdFile := filepath.Join(paths.CommandsDir, "my-custom.md")

	for _, f := range []string{activeSkillFile, retiredToTicketsFile, retiredImplementFile, retiredLocalNote, retiredCmdFile, userCustomCmdFile} {
		if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("legacy content"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	legacy, ok := DiscoverLegacyReceipt(env, cat, "claude", "project", projDir)
	if !ok || legacy == nil {
		t.Fatalf("expected DiscoverLegacyReceipt to detect legacy install")
	}

	for _, s := range legacy.Skills {
		if s == "to-tickets" || s == "implement" {
			t.Errorf("retired skill %q must not appear in Receipt.Skills: %v", s, legacy.Skills)
		}
	}
	if len(legacy.Skills) != 1 || legacy.Skills[0] != "start" {
		t.Errorf("expected Receipt.Skills=[start], got %v", legacy.Skills)
	}

	installedSet := make(map[string]bool, len(legacy.InstalledFiles))
	for _, f := range legacy.InstalledFiles {
		installedSet[filepath.Clean(f)] = true
	}
	for _, wantTracked := range []string{activeSkillFile, retiredToTicketsFile, retiredImplementFile, retiredCmdFile} {
		if !installedSet[filepath.Clean(wantTracked)] {
			t.Errorf("expected %s in InstalledFiles, got %v", wantTracked, legacy.InstalledFiles)
		}
	}
	if installedSet[filepath.Clean(retiredLocalNote)] {
		t.Errorf("expected *.local.md inside retired skill directory excluded from InstalledFiles")
	}
	if installedSet[filepath.Clean(userCustomCmdFile)] {
		t.Errorf("expected user custom command excluded from InstalledFiles")
	}

	if _, err := Uninstall(env, cat, *legacy, backup.NewManager(env.BackupsDir()), false); err != nil {
		t.Fatalf("Uninstall error: %v", err)
	}
	for _, wantGone := range []string{activeSkillFile, retiredToTicketsFile, retiredImplementFile, retiredCmdFile} {
		if _, err := os.Stat(wantGone); !os.IsNotExist(err) {
			t.Errorf("expected %s removed on Uninstall, err=%v", wantGone, err)
		}
	}
	if _, err := os.Stat(retiredLocalNote); err != nil {
		t.Errorf("expected %s preserved on Uninstall: %v", retiredLocalNote, err)
	}
	if _, err := os.Stat(userCustomCmdFile); err != nil {
		t.Errorf("expected %s preserved on Uninstall: %v", userCustomCmdFile, err)
	}
}

func TestManagedWorkflowSectionLegacyCompat(t *testing.T) {
	legacyDoc := []byte("# Custom Header\n\n" + LegacyManagedWorkflowBegin + "\nold rules\n" + LegacyManagedWorkflowEnd + "\n\n# Footer\n")
	if !HasManagedWorkflowSection(legacyDoc) {
		t.Fatal("expected HasManagedWorkflowSection to detect legacy block")
	}

	merged := string(MergeConfigContent(legacyDoc, []byte("new rules")))
	if strings.Contains(merged, LegacyManagedWorkflowBegin) || strings.Contains(merged, LegacyManagedWorkflowEnd) {
		t.Fatalf("expected legacy markers replaced on merge, got:\n%s", merged)
	}
	if strings.Count(merged, ManagedWorkflowBegin) != 1 || strings.Count(merged, ManagedWorkflowEnd) != 1 {
		t.Fatalf("expected exactly one SDLC managed block after merge, got:\n%s", merged)
	}
	if !strings.Contains(merged, "# Custom Header") || !strings.Contains(merged, "new rules") || !strings.Contains(merged, "# Footer") {
		t.Fatalf("expected surrounding content and incoming rules preserved, got:\n%s", merged)
	}

	strippedLegacy, ok := StripManagedWorkflowSection(legacyDoc)
	if !ok {
		t.Fatal("expected StripManagedWorkflowSection to strip legacy block")
	}
	if string(strippedLegacy) != "# Custom Header\n\n# Footer\n" {
		t.Fatalf("unexpected stripped legacy content: %q", string(strippedLegacy))
	}

	newDoc := []byte(ManagedWorkflowBegin + "\nsdlc rules\n" + ManagedWorkflowEnd + "\n")
	if !HasManagedWorkflowSection(newDoc) {
		t.Fatal("expected HasManagedWorkflowSection to detect SDLC block")
	}
	strippedNew, ok := StripManagedWorkflowSection(newDoc)
	if !ok || strippedNew != nil {
		t.Fatalf("expected empty nil result when stripping sole SDLC block, got ok=%v, content=%q", ok, string(strippedNew))
	}
}

func TestStoreRejectsSymlinkedStateFileAndParent(t *testing.T) {
	emptyStore := NewStore("")
	got, err := emptyStore.Load()
	if err != nil || got != nil {
		t.Fatalf("expected nil, nil for empty Store.FilePath, got %v, %v", got, err)
	}

	tmp := t.TempDir()
	realFile := filepath.Join(tmp, "real-state.json")
	if err := os.WriteFile(realFile, []byte(`{"receipts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	symFile := filepath.Join(tmp, "state.json")
	if err := os.Symlink(realFile, symFile); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on Windows: %v", err)
		}
		t.Fatal(err)
	}
	symStore := NewStore(symFile)
	if _, err := symStore.Load(); err == nil {
		t.Fatal("expected Store.Load to reject symlinked state.json")
	}
	if err := symStore.Save([]Receipt{{ID: "x"}}); err == nil {
		t.Fatal("expected Store.Save to reject symlinked state.json")
	}

	realDir := filepath.Join(tmp, "real-dir")
	if err := os.MkdirAll(realDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "state.json"), []byte(`{"receipts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	symDir := filepath.Join(tmp, "sym-dir")
	if err := os.Symlink(realDir, symDir); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on Windows: %v", err)
		}
		t.Fatal(err)
	}
	symParentStore := NewStore(filepath.Join(symDir, "state.json"))
	if _, err := symParentStore.Load(); err == nil {
		t.Fatal("expected Store.Load to reject symlinked parent directory")
	}
	if err := symParentStore.Save([]Receipt{{ID: "x"}}); err == nil {
		t.Fatal("expected Store.Save to reject symlinked parent directory")
	}
}

func TestManagedWorkflowSectionFencedProseAndDuplicates(t *testing.T) {
	proseAndFence := strings.Join([]string{
		"# Header",
		"",
		"Mention " + ManagedWorkflowBegin + " inline in prose.",
		"Mention " + ManagedWorkflowEnd + " inline in prose.",
		"",
		"```markdown",
		ManagedWorkflowBegin,
		"example backtick fence",
		ManagedWorkflowEnd,
		"```",
		"",
		"~~~markdown",
		LegacyManagedWorkflowBegin,
		"example tilde fence",
		LegacyManagedWorkflowEnd,
		"~~~",
		"",
	}, "\n")

	if HasManagedWorkflowSection([]byte(proseAndFence)) {
		t.Fatalf("expected inline prose and fenced markers not to match")
	}
	if stripped, ok := StripManagedWorkflowSection([]byte(proseAndFence)); ok || string(stripped) != proseAndFence {
		t.Fatalf("expected prose and fenced markers untouched on strip, ok=%v, got:\n%s", ok, string(stripped))
	}

	mergedFence := string(MergeConfigContent([]byte(proseAndFence), []byte("real rules")))
	if !strings.Contains(mergedFence, "example backtick fence") || !strings.Contains(mergedFence, "example tilde fence") {
		t.Fatalf("expected fenced examples preserved on merge, got:\n%s", mergedFence)
	}
	if strings.Count(mergedFence, "\n"+ManagedWorkflowBegin+"\n") != 2 {
		t.Fatalf("expected fenced marker line plus one real begin line, got:\n%s", mergedFence)
	}
	strippedFence, ok := StripManagedWorkflowSection([]byte(mergedFence))
	if !ok {
		t.Fatal("expected real managed section stripped while leaving fenced examples")
	}
	if !strings.Contains(string(strippedFence), "example backtick fence") || !strings.Contains(string(strippedFence), "example tilde fence") {
		t.Fatalf("expected fenced examples preserved after stripping real block, got:\n%s", string(strippedFence))
	}
	if strings.Contains(string(strippedFence), "real rules") {
		t.Fatalf("expected real rules removed after strip, got:\n%s", string(strippedFence))
	}

	coexisting := strings.Join([]string{
		"# Top",
		"",
		ManagedWorkflowBegin,
		"old sdlc",
		ManagedWorkflowEnd,
		"",
		"# Middle",
		"",
		LegacyManagedWorkflowBegin,
		"old legacy",
		LegacyManagedWorkflowEnd,
		"",
		"# Bottom",
		"",
	}, "\n")

	strippedBoth, ok := StripManagedWorkflowSection([]byte(coexisting))
	if !ok {
		t.Fatal("expected coexisting managed blocks stripped")
	}
	wantStripped := "# Top\n\n# Middle\n\n# Bottom\n"
	if string(strippedBoth) != wantStripped {
		t.Fatalf("unexpected stripped coexisting output: got %q, want %q", string(strippedBoth), wantStripped)
	}

	mergedBoth := string(MergeConfigContent([]byte(coexisting), []byte("fresh rules")))
	if strings.Count(mergedBoth, ManagedWorkflowBegin) != 1 || strings.Count(mergedBoth, ManagedWorkflowEnd) != 1 {
		t.Fatalf("expected exactly one SDLC block after merging coexisting blocks, got:\n%s", mergedBoth)
	}
	if strings.Contains(mergedBoth, LegacyManagedWorkflowBegin) || strings.Contains(mergedBoth, LegacyManagedWorkflowEnd) {
		t.Fatalf("expected legacy block removed after merging coexisting blocks, got:\n%s", mergedBoth)
	}
	if strings.Contains(mergedBoth, "old sdlc") || strings.Contains(mergedBoth, "old legacy") {
		t.Fatalf("expected stale rules removed after merge, got:\n%s", mergedBoth)
	}
	if !strings.Contains(mergedBoth, "# Top") || !strings.Contains(mergedBoth, "# Middle") || !strings.Contains(mergedBoth, "# Bottom") || !strings.Contains(mergedBoth, "fresh rules") {
		t.Fatalf("expected surrounding content and fresh rules preserved, got:\n%s", mergedBoth)
	}

	legacyFirst := strings.Join([]string{
		LegacyManagedWorkflowBegin,
		"legacy first",
		LegacyManagedWorkflowEnd,
		"",
		ManagedWorkflowBegin,
		"sdlc second",
		ManagedWorkflowEnd,
		"",
	}, "\n")
	mergedLegacyFirst := string(MergeConfigContent([]byte(legacyFirst), []byte("deduped rules")))
	if strings.Count(mergedLegacyFirst, ManagedWorkflowBegin) != 1 || strings.Contains(mergedLegacyFirst, LegacyManagedWorkflowBegin) {
		t.Fatalf("expected legacy-first coexisting blocks deduplicated, got:\n%s", mergedLegacyFirst)
	}
	strippedLegacyFirst, ok := StripManagedWorkflowSection([]byte(legacyFirst))
	if !ok || strippedLegacyFirst != nil {
		t.Fatalf("expected nil after stripping both coexisting blocks, got ok=%v, content=%q", ok, string(strippedLegacyFirst))
	}
}
