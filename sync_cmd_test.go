package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/futuregerald/future-ai-sdlc/internal/syncbundle"
)

func isolateSyncEnv(t *testing.T, home string) (xdg string, prismDir string) {
	t.Helper()
	xdg = filepath.Join(home, ".xdg")
	prismDir = filepath.Join(home, ".prism-mcp")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("APPDATA", xdg)
	t.Setenv("PRISM_DATA_DIR", prismDir)
	t.Setenv("SDLC_PASSWORD", "")
	return xdg, prismDir
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	root := buildRootCommand()
	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SetArgs(args)
	err = root.Execute()
	return outBuf.String(), errBuf.String(), err
}

func TestExportImportNoPasswordFlag(t *testing.T) {
	root := buildRootCommand()
	for _, name := range []string{"export", "import"} {
		sub, _, err := root.Find([]string{name})
		if err != nil || sub == nil || sub.Name() != name {
			t.Fatalf("expected subcommand %q registered, got sub=%v err=%v", name, sub, err)
		}
		if f := sub.Flags().Lookup("password"); f != nil {
			t.Fatalf("subcommand %q must not expose cleartext --password flag", name)
		}
		if f := sub.PersistentFlags().Lookup("password"); f != nil {
			t.Fatalf("subcommand %q must not expose persistent cleartext --password flag", name)
		}
	}
}

func TestExportImportEndToEndMergeAndRestore(t *testing.T) {
	srcHome := t.TempDir()
	isolateSyncEnv(t, srcHome)

	if err := os.MkdirAll(filepath.Join(srcHome, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	srcSettings := `{"theme":"dark","mcpServers":{"alpha":{"command":"` + srcHome + `/bin/alpha"}}}`
	if err := os.WriteFile(filepath.Join(srcHome, ".gemini", "settings.json"), []byte(srcSettings), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcHome, ".gemini", "GEMINI.md"), []byte("source gemini instructions\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcHome, ".claude"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcHome, ".claude", "CLAUDE.md"), []byte("source claude instructions\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcHome, ".claude", ".credentials.json"), []byte(`{"token":"secret"}`), 0600); err != nil {
		t.Fatal(err)
	}

	pwDir := t.TempDir()
	pwFile := filepath.Join(pwDir, "pw.txt")
	if err := os.WriteFile(pwFile, []byte("s3cr3t-passphrase!\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(t.TempDir(), "setup.sdlc-sync")

	expOut, _, err := runCLI(t, "export", bundlePath, "--all", "--yes", "--password-file", pwFile)
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if !strings.Contains(expOut, "Exported encrypted bundle:") || !strings.Contains(expOut, "SHA-256:") {
		t.Fatalf("unexpected export output:\n%s", expOut)
	}
	if _, err := os.Stat(bundlePath); err != nil {
		t.Fatalf("expected bundle at %s: %v", bundlePath, err)
	}

	dstHome := t.TempDir()
	isolateSyncEnv(t, dstHome)

	dstGeminiDir := filepath.Join(dstHome, ".gemini")
	if err := os.MkdirAll(dstGeminiDir, 0755); err != nil {
		t.Fatal(err)
	}
	origSettings := `{"localOnly":true,"mcpServers":{"local":{"command":"local-bin"}}}`
	dstSettingsPath := filepath.Join(dstGeminiDir, "settings.json")
	if err := os.WriteFile(dstSettingsPath, []byte(origSettings), 0644); err != nil {
		t.Fatal(err)
	}
	origGeminiMD := "original target gemini\n"
	dstGeminiMDPath := filepath.Join(dstGeminiDir, "GEMINI.md")
	if err := os.WriteFile(dstGeminiMDPath, []byte(origGeminiMD), 0644); err != nil {
		t.Fatal(err)
	}

	impOut, _, err := runCLI(t, "import", bundlePath, "--all", "--yes", "--conflict", "merge", "--password-file", pwFile)
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if !strings.Contains(impOut, "Safety backup snapshot:") {
		t.Fatalf("expected snapshot ID in import output:\n%s", impOut)
	}

	mergedSettings, err := os.ReadFile(dstSettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	ms := string(mergedSettings)
	if !strings.Contains(ms, `"localOnly": true`) || !strings.Contains(ms, `"theme": "dark"`) || !strings.Contains(ms, `"local"`) || !strings.Contains(ms, `"alpha"`) {
		t.Fatalf("expected merged JSON settings, got:\n%s", ms)
	}
	if !strings.Contains(ms, dstHome+"/bin/alpha") && !strings.Contains(ms, filepath.ToSlash(dstHome)+"/bin/alpha") {
		t.Fatalf("expected HOME expanded to %s, got:\n%s", dstHome, ms)
	}

	if _, err := os.Stat(filepath.Join(dstHome, ".claude", ".credentials.json")); !os.IsNotExist(err) {
		t.Fatalf("expected opt-in auth credentials excluded when --include-opt-in not passed")
	}

	re := regexp.MustCompile(`Safety backup snapshot:\s+(\S+)`)
	match := re.FindStringSubmatch(impOut)
	if len(match) < 2 {
		t.Fatalf("could not extract snapshot ID from:\n%s", impOut)
	}
	snapID := match[1]

	resetGlobals()
	t.Cleanup(resetGlobals)
	if _, _, err := runCLI(t, "restore", snapID, "--yes"); err != nil {
		t.Fatalf("sdlc restore %s --yes failed: %v", snapID, err)
	}
	restoredMD, err := os.ReadFile(dstGeminiMDPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredMD) != origGeminiMD {
		t.Fatalf("expected GEMINI.md rolled back to %q, got %q", origGeminiMD, string(restoredMD))
	}
	restoredSettings, err := os.ReadFile(dstSettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredSettings) != origSettings {
		t.Fatalf("expected settings.json rolled back to %q, got %q", origSettings, string(restoredSettings))
	}
}

func TestExportImportEnvPasswordAndPermissionWarning(t *testing.T) {
	srcHome := t.TempDir()
	isolateSyncEnv(t, srcHome)
	if err := os.MkdirAll(filepath.Join(srcHome, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcHome, ".gemini", "GEMINI.md"), []byte("env pw test\n"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SDLC_PASSWORD", "env-passphrase-123")
	bundlePath := filepath.Join(t.TempDir(), "env.sdlc-sync")
	if _, _, err := runCLI(t, "export", bundlePath, "--all", "--yes"); err != nil {
		t.Fatalf("export with SDLC_PASSWORD failed: %v", err)
	}

	dstHome := t.TempDir()
	isolateSyncEnv(t, dstHome)
	t.Setenv("SDLC_PASSWORD", "env-passphrase-123")
	if _, _, err := runCLI(t, "import", bundlePath, "--all", "--yes"); err != nil {
		t.Fatalf("import with SDLC_PASSWORD failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dstHome, ".gemini", "GEMINI.md"))
	if err != nil || string(got) != "env pw test\n" {
		t.Fatalf("expected restored GEMINI.md from SDLC_PASSWORD import, got %q err=%v", string(got), err)
	}

	if runtime.GOOS != "windows" {
		loosePW := filepath.Join(t.TempDir(), "loose.pass")
		if err := os.WriteFile(loosePW, []byte("env-passphrase-123\n"), 0644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SDLC_PASSWORD", "")
		_, stderr, err := runCLI(t, "import", bundlePath, "--all", "--yes", "--conflict", "skip", "--password-file", loosePW)
		if err != nil {
			t.Fatalf("import with loose password file failed: %v", err)
		}
		if !strings.Contains(stderr, "permissions") {
			t.Fatalf("expected permission warning on stderr for 0644 password file, got %q", stderr)
		}
	}
}

func TestExportImportDryRunAndLegacyMigrationDeferred(t *testing.T) {
	home := t.TempDir()
	xdg, _ := isolateSyncEnv(t, home)

	legacyDir := filepath.Join(xdg, "skill-installer")
	canonicalDir := filepath.Join(xdg, "sdlc")
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "state.json"), []byte(`{"receipts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini", "GEMINI.md"), []byte("dry run doc\n"), 0644); err != nil {
		t.Fatal(err)
	}

	bundleDry := filepath.Join(t.TempDir(), "should-not-exist.sdlc-sync")
	expDryOut, _, err := runCLI(t, "export", bundleDry, "--all", "--dry-run")
	if err != nil {
		t.Fatalf("export --dry-run failed: %v", err)
	}
	if !strings.Contains(expDryOut, "Dry run:") {
		t.Fatalf("expected Dry run output, got:\n%s", expDryOut)
	}
	if _, err := os.Stat(bundleDry); !os.IsNotExist(err) {
		t.Fatalf("expected dry-run export to write zero files")
	}
	if _, err := os.Lstat(legacyDir); err != nil {
		t.Fatalf("expected legacy dir untouched after export --dry-run: %v", err)
	}
	if _, err := os.Lstat(canonicalDir); !os.IsNotExist(err) {
		t.Fatalf("expected canonical dir absent after export --dry-run")
	}

	realBundle := filepath.Join(t.TempDir(), "real.sdlc-sync")
	t.Setenv("SDLC_PASSWORD", "dry-run-pass")
	if _, _, err := runCLI(t, "export", realBundle, "--all", "--yes"); err != nil {
		t.Fatalf("real export failed: %v", err)
	}
	if _, err := os.Lstat(legacyDir); err != nil {
		t.Fatalf("expected legacy dir untouched after real export: %v", err)
	}
	if _, err := os.Lstat(canonicalDir); !os.IsNotExist(err) {
		t.Fatalf("expected canonical dir absent after real export")
	}

	dstHome := t.TempDir()
	dstXDG, _ := isolateSyncEnv(t, dstHome)
	dstLegacy := filepath.Join(dstXDG, "skill-installer")
	dstCanonical := filepath.Join(dstXDG, "sdlc")
	if err := os.MkdirAll(dstLegacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstLegacy, "state.json"), []byte(`{"receipts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SDLC_PASSWORD", "dry-run-pass")

	impDryOut, _, err := runCLI(t, "import", realBundle, "--all", "--dry-run")
	if err != nil {
		t.Fatalf("import --dry-run failed: %v", err)
	}
	if !strings.Contains(impDryOut, "Dry run:") {
		t.Fatalf("expected Dry run output on import, got:\n%s", impDryOut)
	}
	if _, err := os.Stat(filepath.Join(dstHome, ".gemini", "GEMINI.md")); !os.IsNotExist(err) {
		t.Fatalf("expected import --dry-run to write zero files")
	}
	if _, err := os.Lstat(dstLegacy); err != nil {
		t.Fatalf("expected legacy dir untouched after import --dry-run: %v", err)
	}
	if _, err := os.Lstat(dstCanonical); !os.IsNotExist(err) {
		t.Fatalf("expected canonical dir absent after import --dry-run")
	}

	if _, _, err := runCLI(t, "import", realBundle, "--all", "--yes"); err != nil {
		t.Fatalf("real import failed: %v", err)
	}
	if _, err := os.Lstat(dstLegacy); !os.IsNotExist(err) {
		t.Fatalf("expected legacy dir migrated away after real import")
	}
	if _, err := os.Stat(filepath.Join(dstCanonical, "state.json")); err != nil {
		t.Fatalf("expected canonical state.json after real import: %v", err)
	}
}

func TestImportNonInteractiveValidationErrors(t *testing.T) {
	isolateSyncEnv(t, t.TempDir())
	if _, _, err := runCLI(t, "import", "--yes"); err == nil {
		t.Fatalf("expected error when bundle-file is omitted in non-interactive mode")
	}
	if _, _, err := runCLI(t, "import", "bundle.sdlc-sync", "--conflict", "invalid", "--yes"); err == nil {
		t.Fatalf("expected error on invalid --conflict mode")
	}
	if _, err := syncbundle.PreviewImport(filepath.Join(t.TempDir(), "missing.sdlc-sync"), []byte("pw")); err == nil {
		t.Fatalf("expected error previewing missing bundle")
	}
}

func TestExportImportCLIPortableHistoryFlagsAndSummary(t *testing.T) {
	expCmd := newExportCommand()
	if expCmd.Flags().Lookup("history-projects") == nil || expCmd.Flags().Lookup("history-exclude") == nil {
		t.Fatalf("export command missing --history-projects or --history-exclude flags")
	}
	if !strings.Contains(expCmd.Flags().Lookup("include-opt-in").Usage, "portable-history") {
		t.Fatalf("export --include-opt-in usage must mention portable-history")
	}
	impCmd := newImportCommand()
	if impCmd.Flags().Lookup("history-projects") == nil || impCmd.Flags().Lookup("history-exclude") == nil {
		t.Fatalf("import command missing --history-projects or --history-exclude flags")
	}
	if !strings.Contains(impCmd.Flags().Lookup("include-opt-in").Usage, "portable-history") {
		t.Fatalf("import --include-opt-in usage must mention portable-history")
	}

	if shouldLaunchExportTUI(expCmd, &exportFlags{historyProjects: []string{"my-app"}}) {
		t.Fatalf("shouldLaunchExportTUI must return false when --history-projects is set")
	}
	if shouldLaunchExportTUI(expCmd, &exportFlags{historyExclude: []string{"secret-*"}}) {
		t.Fatalf("shouldLaunchExportTUI must return false when --history-exclude is set")
	}
	if shouldLaunchImportTUI(impCmd, &importFlags{historyProjects: []string{"my-app"}}) {
		t.Fatalf("shouldLaunchImportTUI must return false when --history-projects is set")
	}
	if shouldLaunchImportTUI(impCmd, &importFlags{historyExclude: []string{"secret-*"}}) {
		t.Fatalf("shouldLaunchImportTUI must return false when --history-exclude is set")
	}

	srcHome := t.TempDir()
	isolateSyncEnv(t, srcHome)
	projDir := filepath.Join(srcHome, ".claude", "projects", "-Users-dev-all")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "s1.jsonl"), []byte(`{"type":"user","sessionId":"s1","cwd":"/work/all","timestamp":"2026-04-07T10:00:00Z","message":{"role":"user","content":"Literal project named all"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "s2.jsonl"), []byte(`{"type":"user","sessionId":"s2","cwd":"/work/other-app","timestamp":"2026-04-07T11:00:00Z","message":{"role":"user","content":"Other project"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SDLC_PASSWORD", "cli-ph-pass")
	bundlePath := filepath.Join(t.TempDir(), "ph-cli.sdlc-sync")

	_, warnStderr, err := runCLI(t, "export", bundlePath, "--all", "--yes", "--history-projects", "all")
	if err != nil {
		t.Fatalf("export without portable-history opt-in failed: %v", err)
	}
	if !strings.Contains(warnStderr, "portable-history") {
		t.Fatalf("expected warning on stderr when --history-projects passed without opt-in, got %q", warnStderr)
	}

	expOut, _, err := runCLI(t, "export", bundlePath, "--all", "--yes", "--include-opt-in", "portable-history", "--history-projects", "all")
	if err != nil {
		t.Fatalf("portable-history CLI export failed: %v", err)
	}
	if !strings.Contains(expOut, "Portable history: 1 transcript(s)") {
		t.Fatalf("expected only literal 'all' project exported (not normalized to wildcard), got:\n%s", expOut)
	}

	dstHome := t.TempDir()
	dstXDG, _ := isolateSyncEnv(t, dstHome)
	t.Setenv("SDLC_PASSWORD", "cli-ph-pass")
	impOut, _, err := runCLI(t, "import", bundlePath, "--all", "--yes", "--include-opt-in", "portable-history", "--history-projects", "all")
	if err != nil {
		t.Fatalf("portable-history CLI import failed: %v", err)
	}
	if !strings.Contains(impOut, "Portable history: 1 transcript(s)") {
		t.Fatalf("expected portable history summary on import, got:\n%s", impOut)
	}
	idxPath := filepath.Join(dstXDG, "sdlc", "history", "INDEX.md")
	idxData, err := os.ReadFile(idxPath)
	if err != nil || !strings.Contains(string(idxData), "| all |") {
		t.Fatalf("expected rebuilt INDEX.md with project 'all', err=%v content=%q", err, string(idxData))
	}
}
