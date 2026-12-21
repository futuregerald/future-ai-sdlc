package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolvePaths_24CellMatrix(t *testing.T) {
	winEnv := Env{
		GOOS:    "windows",
		GOARCH:  "amd64",
		HomeDir: `C:\Users\alice`,
		AppData: `C:\Users\alice\AppData\Roaming`,
	}
	macEnv := Env{
		GOOS:    "darwin",
		GOARCH:  "arm64",
		HomeDir: "/Users/alice",
	}
	linuxEnv := Env{
		GOOS:          "linux",
		GOARCH:        "amd64",
		HomeDir:       "/home/alice",
		XDGConfigHome: "/home/alice/.xdg",
	}

	tests := []struct {
		name       string
		env        Env
		harness    string
		scope      string
		proj       string
		wantSkills string
		wantAgents string
		wantCmds   string
		wantConfig string
		wantHooks  string
	}{
		{
			name:       "claude project darwin",
			env:        macEnv,
			harness:    "claude",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.claude/skills",
			wantAgents: "/work/app/.claude/agents",
			wantCmds:   "/work/app/.claude/commands",
			wantConfig: "/work/app/CLAUDE.md",
		},
		{
			name:       "claude project linux",
			env:        linuxEnv,
			harness:    "claude",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.claude/skills",
			wantAgents: "/work/app/.claude/agents",
			wantCmds:   "/work/app/.claude/commands",
			wantConfig: "/work/app/CLAUDE.md",
		},
		{
			name:       "claude project windows",
			env:        winEnv,
			harness:    "claude",
			scope:      "project",
			proj:       `C:\work\app`,
			wantSkills: `C:\work\app\.claude\skills`,
			wantAgents: `C:\work\app\.claude\agents`,
			wantCmds:   `C:\work\app\.claude\commands`,
			wantConfig: `C:\work\app\CLAUDE.md`,
		},
		{
			name:       "claude global darwin",
			env:        macEnv,
			harness:    "claude",
			scope:      "global",
			wantSkills: "/Users/alice/.claude/skills",
			wantAgents: "/Users/alice/.claude/agents",
			wantCmds:   "/Users/alice/.claude/commands",
			wantConfig: "/Users/alice/.claude/CLAUDE.md",
		},
		{
			name:       "claude global linux",
			env:        linuxEnv,
			harness:    "claude",
			scope:      "global",
			wantSkills: "/home/alice/.claude/skills",
			wantAgents: "/home/alice/.claude/agents",
			wantCmds:   "/home/alice/.claude/commands",
			wantConfig: "/home/alice/.claude/CLAUDE.md",
		},
		{
			name:       "claude global windows",
			env:        winEnv,
			harness:    "claude",
			scope:      "global",
			wantSkills: `C:\Users\alice\.claude\skills`,
			wantAgents: `C:\Users\alice\.claude\agents`,
			wantCmds:   `C:\Users\alice\.claude\commands`,
			wantConfig: `C:\Users\alice\.claude\CLAUDE.md`,
		},
		{
			name:       "antigravity project darwin",
			env:        macEnv,
			harness:    "antigravity",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.agents/skills",
			wantAgents: "/work/app/.agents/agents",
			wantConfig: "/work/app/GEMINI.md",
		},
		{
			name:       "antigravity project linux",
			env:        linuxEnv,
			harness:    "antigravity",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.agents/skills",
			wantAgents: "/work/app/.agents/agents",
			wantConfig: "/work/app/GEMINI.md",
		},
		{
			name:       "antigravity project windows",
			env:        winEnv,
			harness:    "antigravity",
			scope:      "project",
			proj:       `C:\work\app`,
			wantSkills: `C:\work\app\.agents\skills`,
			wantAgents: `C:\work\app\.agents\agents`,
			wantConfig: `C:\work\app\GEMINI.md`,
		},
		{
			name:       "antigravity global darwin",
			env:        macEnv,
			harness:    "antigravity",
			scope:      "global",
			wantSkills: "/Users/alice/.gemini/config/skills",
			wantAgents: "/Users/alice/.gemini/config/plugins/antigravity-subagents/agents",
			wantConfig: "/Users/alice/.gemini/GEMINI.md",
			wantHooks:  "/Users/alice/.gemini/config/hooks.json",
		},
		{
			name:       "antigravity global linux",
			env:        linuxEnv,
			harness:    "antigravity",
			scope:      "global",
			wantSkills: "/home/alice/.gemini/config/skills",
			wantAgents: "/home/alice/.gemini/config/plugins/antigravity-subagents/agents",
			wantConfig: "/home/alice/.gemini/GEMINI.md",
			wantHooks:  "/home/alice/.gemini/config/hooks.json",
		},
		{
			name:       "antigravity global windows",
			env:        winEnv,
			harness:    "antigravity",
			scope:      "global",
			wantSkills: `C:\Users\alice\.gemini\config\skills`,
			wantAgents: `C:\Users\alice\.gemini\config\plugins\antigravity-subagents\agents`,
			wantConfig: `C:\Users\alice\.gemini\GEMINI.md`,
			wantHooks:  `C:\Users\alice\.gemini\config\hooks.json`,
		},
		{
			name:       "zed project darwin",
			env:        macEnv,
			harness:    "zed",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.agents/skills",
			wantConfig: "/work/app/AGENTS.md",
		},
		{
			name:       "zed project linux",
			env:        linuxEnv,
			harness:    "zed",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.agents/skills",
			wantConfig: "/work/app/AGENTS.md",
		},
		{
			name:       "zed project windows",
			env:        winEnv,
			harness:    "zed",
			scope:      "project",
			proj:       `C:\work\app`,
			wantSkills: `C:\work\app\.agents\skills`,
			wantConfig: `C:\work\app\AGENTS.md`,
		},
		{
			name:       "zed global darwin",
			env:        macEnv,
			harness:    "zed",
			scope:      "global",
			wantSkills: "/Users/alice/.agents/skills",
			wantConfig: "/Users/alice/.config/zed/AGENTS.md",
		},
		{
			name:       "zed global linux xdg",
			env:        linuxEnv,
			harness:    "zed",
			scope:      "global",
			wantSkills: "/home/alice/.agents/skills",
			wantConfig: "/home/alice/.xdg/zed/AGENTS.md",
		},
		{
			name:       "zed global windows appdata",
			env:        winEnv,
			harness:    "zed",
			scope:      "global",
			wantSkills: `C:\Users\alice\.agents\skills`,
			wantConfig: `C:\Users\alice\AppData\Roaming\Zed\AGENTS.md`,
		},
		{
			name:       "opencode project darwin",
			env:        macEnv,
			harness:    "opencode",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.opencode/skills",
			wantAgents: "/work/app/.opencode/agents",
			wantCmds:   "/work/app/.opencode/commands",
			wantConfig: "/work/app/AGENTS.md",
		},
		{
			name:       "opencode project linux",
			env:        linuxEnv,
			harness:    "opencode",
			scope:      "project",
			proj:       "/work/app",
			wantSkills: "/work/app/.opencode/skills",
			wantAgents: "/work/app/.opencode/agents",
			wantCmds:   "/work/app/.opencode/commands",
			wantConfig: "/work/app/AGENTS.md",
		},
		{
			name:       "opencode project windows",
			env:        winEnv,
			harness:    "opencode",
			scope:      "project",
			proj:       `C:\work\app`,
			wantSkills: `C:\work\app\.opencode\skills`,
			wantAgents: `C:\work\app\.opencode\agents`,
			wantCmds:   `C:\work\app\.opencode\commands`,
			wantConfig: `C:\work\app\AGENTS.md`,
		},
		{
			name:       "opencode global darwin",
			env:        macEnv,
			harness:    "opencode",
			scope:      "global",
			wantSkills: "/Users/alice/.config/opencode/skills",
			wantAgents: "/Users/alice/.config/opencode/agents",
			wantCmds:   "/Users/alice/.config/opencode/commands",
			wantConfig: "/Users/alice/.config/opencode/AGENTS.md",
		},
		{
			name:       "opencode global linux xdg",
			env:        linuxEnv,
			harness:    "opencode",
			scope:      "global",
			wantSkills: "/home/alice/.xdg/opencode/skills",
			wantAgents: "/home/alice/.xdg/opencode/agents",
			wantCmds:   "/home/alice/.xdg/opencode/commands",
			wantConfig: "/home/alice/.xdg/opencode/AGENTS.md",
		},
		{
			name:       "opencode global windows",
			env:        winEnv,
			harness:    "opencode",
			scope:      "global",
			wantSkills: `C:\Users\alice\.config\opencode\skills`,
			wantAgents: `C:\Users\alice\.config\opencode\agents`,
			wantCmds:   `C:\Users\alice\.config\opencode\commands`,
			wantConfig: `C:\Users\alice\.config\opencode\AGENTS.md`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.env.ResolvePaths(tc.harness, tc.scope, tc.proj)
			if err != nil {
				t.Fatalf("ResolvePaths error: %v", err)
			}
			if got.SkillsDir != tc.wantSkills {
				t.Errorf("SkillsDir = %q, want %q", got.SkillsDir, tc.wantSkills)
			}
			if got.AgentsDir != tc.wantAgents {
				t.Errorf("AgentsDir = %q, want %q", got.AgentsDir, tc.wantAgents)
			}
			if got.CommandsDir != tc.wantCmds {
				t.Errorf("CommandsDir = %q, want %q", got.CommandsDir, tc.wantCmds)
			}
			if got.ConfigFile != tc.wantConfig {
				t.Errorf("ConfigFile = %q, want %q", got.ConfigFile, tc.wantConfig)
			}
			if tc.wantHooks != "" && got.HooksJSON != tc.wantHooks {
				t.Errorf("HooksJSON = %q, want %q", got.HooksJSON, tc.wantHooks)
			}
		})
	}
}

func TestAppStateDirAndRejectedHarnesses(t *testing.T) {
	tmp := t.TempDir()
	winHome := `C:\Users\alice`
	winAppData := `C:\Users\alice\AppData\Roaming`
	if runtime.GOOS == "windows" {
		winHome = tmp
		winAppData = filepath.Join(tmp, "AppData", "Roaming")
	}
	winEnv := Env{GOOS: "windows", HomeDir: winHome, AppData: winAppData}
	wantWin := winAppData + `\sdlc`
	if got := winEnv.AppStateDir(); got != wantWin {
		t.Errorf("windows AppStateDir = %q, want %q", got, wantWin)
	}
	wantWinLegacy := winAppData + `\skill-installer`
	if got := winEnv.LegacyAppStateDir(); got != wantWinLegacy {
		t.Errorf("windows LegacyAppStateDir = %q, want %q", got, wantWinLegacy)
	}

	linuxHome := "/home/alice"
	linuxXDG := "/home/alice/.xdg"
	if runtime.GOOS == "linux" {
		linuxHome = tmp
		linuxXDG = filepath.Join(tmp, ".xdg")
	}
	linuxEnv := Env{GOOS: "linux", HomeDir: linuxHome, XDGConfigHome: linuxXDG}
	wantLinux := linuxXDG + "/sdlc"
	if got := linuxEnv.AppStateDir(); got != wantLinux {
		t.Errorf("linux AppStateDir = %q, want %q", got, wantLinux)
	}
	wantLinuxLegacy := linuxXDG + "/skill-installer"
	if got := linuxEnv.LegacyAppStateDir(); got != wantLinuxLegacy {
		t.Errorf("linux LegacyAppStateDir = %q, want %q", got, wantLinuxLegacy)
	}

	macHome := "/Users/alice"
	if runtime.GOOS == "darwin" {
		macHome = tmp
	}
	macEnv := Env{GOOS: "darwin", HomeDir: macHome}
	wantMac := macHome + "/.config/sdlc"
	if got := macEnv.AppStateDir(); got != wantMac {
		t.Errorf("darwin AppStateDir = %q, want %q", got, wantMac)
	}
	wantMacLegacy := macHome + "/.config/skill-installer"
	if got := macEnv.LegacyAppStateDir(); got != wantMacLegacy {
		t.Errorf("darwin LegacyAppStateDir = %q, want %q", got, wantMacLegacy)
	}

	for _, bad := range []string{"copilot", "cursor", "vscode", "claude-desktop", "gemini"} {
		if _, err := macEnv.ResolvePaths(bad, "project", "."); err == nil {
			t.Errorf("expected error for retired harness %q", bad)
		}
	}
}

func TestAppStateDirFallbackAndMigration(t *testing.T) {
	setupEnv := func(t *testing.T) (string, string, Env) {
		t.Helper()
		tmp := t.TempDir()
		xdg := filepath.Join(tmp, ".xdg")
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("XDG_CONFIG_HOME", xdg)
		t.Setenv("APPDATA", xdg)
		return tmp, xdg, Env{GOOS: runtime.GOOS, HomeDir: tmp, AppData: xdg, XDGConfigHome: xdg}
	}

	t.Run("falls back to legacy dir when only legacy exists", func(t *testing.T) {
		_, xdg, env := setupEnv(t)
		legacy := filepath.Join(xdg, "skill-installer")
		if err := os.MkdirAll(legacy, 0700); err != nil {
			t.Fatal(err)
		}
		if got := env.AppStateDir(); got != legacy {
			t.Fatalf("AppStateDir = %q, want legacy %q", got, legacy)
		}
	})

	t.Run("prefers canonical sdlc dir when both exist", func(t *testing.T) {
		_, xdg, env := setupEnv(t)
		canonical := filepath.Join(xdg, "sdlc")
		legacy := filepath.Join(xdg, "skill-installer")
		if err := os.MkdirAll(canonical, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(legacy, 0700); err != nil {
			t.Fatal(err)
		}
		if got := env.AppStateDir(); got != canonical {
			t.Fatalf("AppStateDir = %q, want canonical %q", got, canonical)
		}
		if err := env.MigrateLegacyStateDir(); err != nil {
			t.Fatalf("MigrateLegacyStateDir error: %v", err)
		}
		if _, err := os.Stat(legacy); err != nil {
			t.Fatalf("expected legacy dir untouched when canonical exists: %v", err)
		}
	})

	t.Run("refuses symlinked legacy dir and symlinked parent", func(t *testing.T) {
		tmp, xdg, env := setupEnv(t)
		target := filepath.Join(tmp, "outside")
		if err := os.MkdirAll(xdg, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
		legacyLink := filepath.Join(xdg, "skill-installer")
		if err := os.Symlink(target, legacyLink); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink creation unavailable on Windows: %v", err)
			}
			t.Fatal(err)
		}
		canonical := filepath.Join(xdg, "sdlc")
		if got := env.AppStateDir(); got != canonical {
			t.Fatalf("AppStateDir followed symlinked legacy dir: got %q, want %q", got, canonical)
		}
		if err := env.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to refuse symlinked legacy dir")
		}

		realParent := filepath.Join(tmp, "real-xdg")
		symParent := filepath.Join(tmp, "sym-xdg")
		if err := os.MkdirAll(filepath.Join(realParent, "skill-installer"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realParent, symParent); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink creation unavailable on Windows: %v", err)
			}
			t.Fatal(err)
		}
		symEnv := Env{GOOS: runtime.GOOS, HomeDir: tmp, AppData: symParent, XDGConfigHome: symParent}
		if got := symEnv.AppStateDir(); got != filepath.Join(symParent, "sdlc") {
			t.Fatalf("AppStateDir followed symlinked parent: got %q", got)
		}
		if err := symEnv.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to refuse symlinked parent")
		}
	})

	t.Run("refuses symlinked or non-directory canonical path", func(t *testing.T) {
		tmp, xdg, env := setupEnv(t)
		target := filepath.Join(tmp, "outside")
		if err := os.MkdirAll(xdg, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
		canonical := filepath.Join(xdg, "sdlc")
		if err := os.Symlink(target, canonical); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink creation unavailable on Windows: %v", err)
			}
			t.Fatal(err)
		}
		if err := env.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to refuse symlinked canonical dir")
		}

		_, fileXDG, fileEnv := setupEnv(t)
		if err := os.MkdirAll(fileXDG, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fileXDG, "sdlc"), []byte("not a dir"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := fileEnv.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to refuse non-directory canonical path")
		}
	})

	t.Run("rejects relative and dot-dot bases", func(t *testing.T) {
		tmp, _, _ := setupEnv(t)
		emptyRel := Env{GOOS: runtime.GOOS, HomeDir: "", AppData: "relative/dir", XDGConfigHome: "relative/dir"}
		if got := emptyRel.AppStateDir(); got != "" {
			t.Fatalf("expected empty AppStateDir for relative base with empty home, got %q", got)
		}
		if err := emptyRel.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to reject relative base with empty home")
		}

		sep := string(os.PathSeparator)
		rawDotDot := tmp + sep + "a" + sep + ".." + sep + "b"
		dotDot := Env{GOOS: runtime.GOOS, HomeDir: tmp + sep + ".." + sep + "escape", AppData: rawDotDot, XDGConfigHome: rawDotDot}
		if got := dotDot.AppStateDir(); got != "" {
			t.Fatalf("expected empty AppStateDir when all bases contain .., got %q", got)
		}
		if err := dotDot.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to reject .. segments")
		}

		fallbackEnv := Env{GOOS: runtime.GOOS, HomeDir: tmp, AppData: "relative/dir", XDGConfigHome: "relative/dir"}
		wantFallback := filepath.Join(tmp, ".config", "sdlc")
		if runtime.GOOS == "windows" {
			wantFallback = filepath.Join(tmp, "AppData", "Roaming", "sdlc")
		}
		if got := fallbackEnv.AppStateDir(); got != wantFallback {
			t.Fatalf("AppStateDir = %q, want fallback %q", got, wantFallback)
		}

		dotDotBackslash := Env{GOOS: "windows", HomeDir: "", AppData: `C:\Users\alice\..\bob`}
		if got := dotDotBackslash.AppStateDir(); got != "" {
			t.Fatalf("expected empty AppStateDir for windows backslash .. segment, got %q", got)
		}

		if runtime.GOOS != "windows" {
			posixWin := Env{GOOS: "windows", HomeDir: tmp, AppData: filepath.Join(tmp, "AppData", "Roaming")}
			wantPosixWin := filepath.Join(tmp, "AppData", "Roaming", "sdlc")
			if got := posixWin.AppStateDir(); got != wantPosixWin {
				t.Fatalf("windows env with POSIX temp path returned %q, want %q", got, wantPosixWin)
			}
		}
	})

	t.Run("migrates real legacy dir atomically", func(t *testing.T) {
		_, xdg, env := setupEnv(t)
		legacy := filepath.Join(xdg, "skill-installer")
		canonical := filepath.Join(xdg, "sdlc")
		if err := os.MkdirAll(legacy, 0700); err != nil {
			t.Fatal(err)
		}
		stateFile := filepath.Join(legacy, "state.json")
		if err := os.WriteFile(stateFile, []byte(`{"version":"4"}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := env.MigrateLegacyStateDir(); err != nil {
			t.Fatalf("MigrateLegacyStateDir error: %v", err)
		}
		if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
			t.Fatalf("expected legacy dir moved away, err=%v", err)
		}
		gotBytes, err := os.ReadFile(filepath.Join(canonical, "state.json"))
		if err != nil {
			t.Fatalf("expected migrated state.json: %v", err)
		}
		if string(gotBytes) != `{"version":"4"}` {
			t.Fatalf("unexpected migrated state.json content: %q", string(gotBytes))
		}
	})

	t.Run("ignores non-existent legacy dir", func(t *testing.T) {
		_, _, env := setupEnv(t)
		if err := env.MigrateLegacyStateDir(); err != nil {
			t.Fatalf("expected nil error when legacy dir absent, got %v", err)
		}
	})

	t.Run("refuses non-directory legacy path", func(t *testing.T) {
		_, xdg, env := setupEnv(t)
		if err := os.MkdirAll(xdg, 0700); err != nil {
			t.Fatal(err)
		}
		legacyFile := filepath.Join(xdg, "skill-installer")
		if err := os.WriteFile(legacyFile, []byte("not a dir"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := env.AppStateDir(); got != filepath.Join(xdg, "sdlc") {
			t.Fatalf("AppStateDir fell back to regular file: %q", got)
		}
		if err := env.MigrateLegacyStateDir(); err == nil {
			t.Fatal("expected MigrateLegacyStateDir to refuse non-directory legacy path")
		}
	})
}

func TestWindowsPythonHookCommandAndSweep(t *testing.T) {
	cmd := WindowsPythonHookCommand(`C:\Users\alice\.gemini`, func(name string) (string, error) {
		if name == "py" {
			return `C:\Windows\py.exe`, nil
		}
		return "", errors.New("not found")
	})
	want := `"C:/Windows/py.exe" -3 "C:/Users/alice/.gemini/config/hooks/autonomous_breaker.py"`
	if cmd != want {
		t.Errorf("WindowsPythonHookCommand = %q, want %q", cmd, want)
	}

	sanitized := WindowsPythonHookCommand(`C:\Users\alice"%$foo\.gemini`, func(name string) (string, error) {
		return "", errors.New("not found")
	})
	if strings.ContainsAny(sanitized, "%$`") {
		t.Errorf("expected unsafe shell chars stripped from WindowsPythonHookCommand, got %q", sanitized)
	}

	tmp := t.TempDir()
	exe := filepath.Join(tmp, "sdlc.exe")
	oldExe := exe + ".old"
	if err := os.WriteFile(oldExe, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	SweepStaleExecutable(exe)
	if _, err := os.Stat(oldExe); !os.IsNotExist(err) {
		t.Errorf("expected %s to be removed by SweepStaleExecutable", oldExe)
	}
}

func TestExpandPath_CrossOSAndTilde(t *testing.T) {
	macEnv := Env{GOOS: "darwin", HomeDir: "/Users/alice"}
	if got := macEnv.ExpandPath("~", "/work"); got != "/Users/alice" {
		t.Errorf("ExpandPath(~) = %q, want /Users/alice", got)
	}
	if got := macEnv.ExpandPath("~/dev/my-app", "/work"); got != "/Users/alice/dev/my-app" {
		t.Errorf("ExpandPath(~/dev/my-app) = %q, want /Users/alice/dev/my-app", got)
	}
	if got := macEnv.ExpandPath(`"~/dev/my-app"`, "/work"); got != "/Users/alice/dev/my-app" {
		t.Errorf("ExpandPath(quoted) = %q, want /Users/alice/dev/my-app", got)
	}
	if got := macEnv.ExpandPath("sub/repo", "/work"); got != "/work/sub/repo" {
		t.Errorf("ExpandPath(relative) = %q, want /work/sub/repo", got)
	}
	if got := macEnv.ExpandPath(".", "/work"); got != "/work" {
		t.Errorf("ExpandPath(.) = %q, want /work", got)
	}

	winEnv := Env{GOOS: "windows", HomeDir: `C:\Users\alice`}
	if got := winEnv.ExpandPath(`~\repos\app`, `C:\work`); got != `C:\Users\alice\repos\app` {
		t.Errorf("windows ExpandPath(~\\repos\\app) = %q, want C:\\Users\\alice\\repos\\app", got)
	}
	if got := winEnv.ExpandPath(`sub\repo`, `C:\work`); got != `C:\work\sub\repo` {
		t.Errorf("windows ExpandPath(sub\\repo) = %q, want C:\\work\\sub\\repo", got)
	}
	if got := winEnv.ExpandPath(`D:\other\repo`, `C:\work`); got != `D:\other\repo` {
		t.Errorf("windows ExpandPath(abs) = %q, want D:\\other\\repo", got)
	}
}

func TestFlowsDirAndPrismDataDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PRISM_DATA_DIR", filepath.Join(tmp, "env-prism"))

	macEnv := Env{GOOS: "darwin", HomeDir: "/Users/alice"}
	if runtime.GOOS == "darwin" {
		macEnv.HomeDir = tmp
	}
	wantFlows := macEnv.AppStateDir() + "/flows"
	if got := macEnv.FlowsDir(); got != wantFlows {
		t.Errorf("FlowsDir = %q, want %q", got, wantFlows)
	}
	wantDefaultPrism := macEnv.HomeDir + "/.prism-mcp"
	if got := macEnv.PrismDataDir(); got != wantDefaultPrism {
		t.Errorf("PrismDataDir without override must ignore PRISM_DATA_DIR env var: got %q, want %q", got, wantDefaultPrism)
	}

	overridePath := filepath.Join(tmp, "custom-prism")
	macOverride := Env{GOOS: "darwin", HomeDir: macEnv.HomeDir, PrismDataDirOverride: overridePath + "/"}
	if got := macOverride.PrismDataDir(); got != filepath.Clean(overridePath) {
		t.Errorf("PrismDataDir with abs override = %q, want %q", got, filepath.Clean(overridePath))
	}

	relOverride := Env{GOOS: "darwin", HomeDir: macEnv.HomeDir, PrismDataDirOverride: "relative/prism"}
	if got := relOverride.PrismDataDir(); got != wantDefaultPrism {
		t.Errorf("PrismDataDir with relative override = %q, want fallback %q", got, wantDefaultPrism)
	}

	dotDotOverride := Env{GOOS: "darwin", HomeDir: macEnv.HomeDir, PrismDataDirOverride: "/Users/alice/../escape"}
	if got := dotDotOverride.PrismDataDir(); got != wantDefaultPrism {
		t.Errorf("PrismDataDir with .. override = %q, want fallback %q", got, wantDefaultPrism)
	}

	emptyHome := Env{GOOS: "darwin", HomeDir: "", PrismDataDirOverride: "relative/prism"}
	if got := emptyHome.PrismDataDir(); got != "" {
		t.Errorf("PrismDataDir with invalid override and empty home = %q, want empty", got)
	}
	if got := emptyHome.FlowsDir(); got != "" {
		t.Errorf("FlowsDir with empty home = %q, want empty", got)
	}

	winEnv := Env{GOOS: "windows", HomeDir: `C:\Users\alice`, AppData: `C:\Users\alice\AppData\Roaming`}
	if runtime.GOOS != "windows" {
		if got := winEnv.FlowsDir(); got != `C:\Users\alice\AppData\Roaming\sdlc\flows` {
			t.Errorf("windows FlowsDir = %q", got)
		}
		if got := winEnv.PrismDataDir(); got != `C:\Users\alice\.prism-mcp` {
			t.Errorf("windows PrismDataDir default = %q", got)
		}
		winOverride := Env{GOOS: "windows", HomeDir: `C:\Users\alice`, PrismDataDirOverride: `D:\prism\data\`}
		if got := winOverride.PrismDataDir(); got != `D:\prism\data` {
			t.Errorf("windows PrismDataDir override = %q, want D:\\prism\\data", got)
		}
		winBadOverride := Env{GOOS: "windows", HomeDir: `C:\Users\alice`, PrismDataDirOverride: `D:\prism\..\escape`}
		if got := winBadOverride.PrismDataDir(); got != `C:\Users\alice\.prism-mcp` {
			t.Errorf("windows PrismDataDir .. override = %q, want fallback", got)
		}
		winPosixTmp := Env{GOOS: "windows", HomeDir: tmp, PrismDataDirOverride: filepath.Join(tmp, "prism-posix")}
		if got := winPosixTmp.PrismDataDir(); got != filepath.Join(tmp, "prism-posix") {
			t.Errorf("windows PrismDataDir with POSIX temp path = %q, want %q", got, filepath.Join(tmp, "prism-posix"))
		}
	}

	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	fromOS := EnvFromOS()
	if fromOS.PrismDataDirOverride != filepath.Join(tmp, "env-prism") {
		t.Errorf("EnvFromOS PrismDataDirOverride = %q, want %q", fromOS.PrismDataDirOverride, filepath.Join(tmp, "env-prism"))
	}
	if got := fromOS.PrismDataDir(); got != filepath.Join(tmp, "env-prism") {
		t.Errorf("EnvFromOS PrismDataDir = %q, want %q", got, filepath.Join(tmp, "env-prism"))
	}
}

func TestHistoryDirCrossOS(t *testing.T) {
	tmp := t.TempDir()

	macEnv := Env{GOOS: "darwin", HomeDir: filepath.Join(tmp, "mac-home")}
	wantMac := filepath.Join(tmp, "mac-home", ".config", "sdlc", "history")
	if got := macEnv.HistoryDir(); got != wantMac {
		t.Errorf("darwin HistoryDir = %q, want %q", got, wantMac)
	}

	linuxXDG := Env{GOOS: "linux", HomeDir: filepath.Join(tmp, "lin-home"), XDGConfigHome: filepath.Join(tmp, "lin-xdg")}
	wantLinux := filepath.Join(tmp, "lin-xdg", "sdlc", "history")
	if got := linuxXDG.HistoryDir(); got != wantLinux {
		t.Errorf("linux XDG HistoryDir = %q, want %q", got, wantLinux)
	}

	emptyEnv := Env{GOOS: "darwin", HomeDir: ""}
	if got := emptyEnv.HistoryDir(); got != "" {
		t.Errorf("empty HomeDir HistoryDir = %q, want empty", got)
	}

	winEnv := Env{GOOS: "windows", HomeDir: `C:\Users\alice`, AppData: `C:\Users\alice\AppData\Roaming`}
	if runtime.GOOS != "windows" {
		wantWin := `C:\Users\alice\AppData\Roaming\sdlc\history`
		if got := winEnv.HistoryDir(); got != wantWin {
			t.Errorf("windows HistoryDir = %q, want %q", got, wantWin)
		}
		winFallback := Env{GOOS: "windows", HomeDir: `C:\Users\alice`}
		if got := winFallback.HistoryDir(); got != wantWin {
			t.Errorf("windows fallback HistoryDir = %q, want %q", got, wantWin)
		}
	}
}
