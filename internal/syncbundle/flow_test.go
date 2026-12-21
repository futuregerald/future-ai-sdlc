package syncbundle

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/futuregerald/future-ai-sdlc/internal/platform"
)

func testEnvForTempHome(t *testing.T) platform.Env {
	t.Helper()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	xdg := filepath.Join(tmp, "xdg")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(xdg, 0700); err != nil {
		t.Fatal(err)
	}
	return platform.Env{
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		HomeDir:       home,
		XDGConfigHome: xdg,
		AppData:       xdg,
	}
}

func mustWriteTestFile(t *testing.T, p string, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinFlowsDefinition(t *testing.T) {
	flows := BuiltinFlows()
	if len(flows) != 4 {
		t.Fatalf("expected 4 builtin flows, got %d", len(flows))
	}
	byID := make(map[string]FlowDef, len(flows))
	for _, f := range flows {
		byID[f.ID] = f
	}

	ag, ok := byID[FlowIDAntigravity]
	if !ok {
		t.Fatal("missing antigravity builtin flow")
	}
	if ag.Root != "~/.gemini" {
		t.Fatalf("antigravity root = %q, want ~/.gemini", ag.Root)
	}
	if len(ag.OptIn) != 3 || ag.OptIn[0].ID != "auth" || !ag.OptIn[0].Sensitive || ag.OptIn[0].Mode != 0600 || ag.OptIn[1].ID != "history" || ag.OptIn[2].ID != OptInPortableHistory {
		t.Fatalf("unexpected antigravity opt-in config: %+v", ag.OptIn)
	}

	cl, ok := byID[FlowIDClaude]
	if !ok {
		t.Fatal("missing claude builtin flow")
	}
	if cl.Root != "~" {
		t.Fatalf("claude root = %q, want ~", cl.Root)
	}
	if len(cl.OptIn) != 3 || cl.OptIn[0].ID != "auth" || !cl.OptIn[0].Sensitive || cl.OptIn[0].Mode != 0600 || cl.OptIn[1].ID != "history" || cl.OptIn[2].ID != OptInPortableHistory {
		t.Fatalf("unexpected claude opt-in config: %+v", cl.OptIn)
	}

	if _, ok := byID[FlowIDPrism]; !ok {
		t.Fatal("missing prism builtin flow")
	}
	if _, ok := byID[FlowIDCustomFlows]; !ok {
		t.Fatal("missing custom-flows builtin flow")
	}
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"GEMINI.md", "GEMINI.md", true},
		{"GEMINI.md", "sub/GEMINI.md", false},
		{"config/**", "config/hooks.json", true},
		{"config/**", "config/skills/a/SKILL.md", true},
		{"config/**", "config", false},
		{"**/*.log", "app.log", true},
		{"**/*.log", "a/b/c.log", true},
		{"**/*.log", "a/b/c.txt", false},
		{"config/plugins/**/plugin.json", "config/plugins/plugin.json", true},
		{"config/plugins/**/plugin.json", "config/plugins/antigravity/plugin.json", true},
		{"config/plugins/**/plugin.json", "config/plugins/a/b/plugin.json", true},
		{"**/*.bak*", "settings.json.bak", true},
		{"**/*.bak*", "dir/settings.bak.1", true},
		{"**/__pycache__/**", "config/hooks/__pycache__/foo.pyc", true},
		{".claude/skills/**", ".claude/skills/foo/SKILL.md", true},
		{".claude/debug/**", ".claude/debug/trace.txt", true},
	}

	for _, tc := range cases {
		if got := MatchGlob(tc.pattern, tc.path); got != tc.want {
			t.Errorf("MatchGlob(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestLoadUserFlowsValidation(t *testing.T) {
	env := testEnvForTempHome(t)
	flowsDir := env.FlowsDir()
	if err := os.MkdirAll(flowsDir, 0700); err != nil {
		t.Fatal(err)
	}

	mustWriteTestFile(t, filepath.Join(flowsDir, "01-valid.yaml"), `version: 1
id: cursor-mcp
name: Cursor MCP
root: "~/.cursor"
include:
  - "mcp.json"
  - "rules/**"
exclude:
  - "**/*.log"
normalize_home:
  - "mcp.json"
json_merge:
  - "mcp.json"
opt_in:
  - id: auth
    name: Auth
    sensitive: true
    include:
      - "auth.json"
hooks:
  export_cmd: ["echo", "{{OUT_DIR}}"]
  import_cmd: ["echo", "{{IN_DIR}}"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "02-bad-version.yaml"), `version: 2
id: bad-ver
name: Bad Ver
root: "~/.foo"
include: ["a.json"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "03-collision.yaml"), `version: 1
id: antigravity
name: Hijack
root: "~/.gemini"
include: ["GEMINI.md"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "04-duplicate.yaml"), `version: 1
id: cursor-mcp
name: Duplicate Cursor
root: "~/.cursor"
include: ["mcp.json"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "05-root-escape.yaml"), `version: 1
id: escape-root
name: Escape
root: "/etc"
include: ["passwd"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "06-root-dotdot.yaml"), `version: 1
id: dotdot-root
name: DotDot
root: "~/../../etc"
include: ["passwd"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "07-include-dotdot.yaml"), `version: 1
id: bad-inc
name: Bad Include
root: "~/.cursor"
include: ["../secret"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "08-template-argv0.yaml"), `version: 1
id: bad-hook
name: Bad Hook
root: "~/.cursor"
include: ["mcp.json"]
hooks:
  export_cmd: ["{{OUT_DIR}}/evil", "--run"]
`, 0600)

	mustWriteTestFile(t, filepath.Join(flowsDir, "09-bad-id.yaml"), `version: 1
id: Bad_ID!
name: Bad ID
root: "~/.cursor"
include: ["mcp.json"]
`, 0600)

	if runtime.GOOS != "windows" {
		symRoot := filepath.Join(env.HomeDir, ".symroot")
		outside := t.TempDir()
		if err := os.Symlink(outside, symRoot); err != nil {
			t.Fatal(err)
		}
		mustWriteTestFile(t, filepath.Join(flowsDir, "10-symlink-root.yaml"), `version: 1
id: sym-flow
name: Symlink Root
root: "~/.symroot"
include: ["a.txt"]
`, 0600)
	}

	flows, warnings, err := LoadUserFlows(flowsDir, env)
	if err != nil {
		t.Fatalf("LoadUserFlows unexpected error: %v", err)
	}
	if len(flows) != 1 || flows[0].ID != "cursor-mcp" {
		t.Fatalf("expected only cursor-mcp valid flow, got %+v (warnings: %v)", flows, warnings)
	}
	if len(warnings) < 8 {
		t.Fatalf("expected warnings for all rejected flows, got %d: %v", len(warnings), warnings)
	}

	if runtime.GOOS != "windows" {
		symDir := filepath.Join(t.TempDir(), "sym-flows")
		if err := os.Symlink(flowsDir, symDir); err != nil {
			t.Fatal(err)
		}
		if _, _, err := LoadUserFlows(symDir, env); err == nil {
			t.Fatal("expected error for symlinked flows directory")
		}
	}
}

func TestDiscoverBuiltinAndCustomFlows(t *testing.T) {
	env := testEnvForTempHome(t)

	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "GEMINI.md"), "# Gemini\n", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "mcp_config.json"), `{"mcpServers":{"prism":{"command":"node"}}}`, 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "config", "hooks.json"), `{"hooks":[]}`, 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "oauth_creds.json"), `{"token":"secret"}`, 0600)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "antigravity", "brain", "conv1", "note.md"), "note", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "state", "ignore.json"), "ignore", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "config", "debug.log"), "ignore", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "config", "skills", "s1", ".venv", "bin", "python"), "ignore", 0755)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".gemini", "config", "skills", "s1", "node_modules", "pkg", "index.js"), "ignore", 0644)

	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude.json"), `{"mcpServers":{"github":{"command":"gh"}}}`, 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "CLAUDE.md"), "# Claude\n", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "skills", "s1", "SKILL.md"), "skill", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "skills", "seo", ".venv", "lib", "pkg.py"), "ignore", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "skills", "seo", "ms-playwright", "chromium", "chrome"), "ignore", 0755)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "skills", "seo", ".git", "HEAD"), "ignore", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "skills", "seo", "__pycache__", "a.pyc"), "ignore", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", ".credentials.json"), `{"cred":"x"}`, 0600)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "history.jsonl"), "{}\n", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".claude", "debug", "trace.log"), "debug", 0644)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, "unrelated.txt"), "do not include", 0644)

	if runtime.GOOS != "windows" {
		outside := filepath.Join(t.TempDir(), "secret.txt")
		mustWriteTestFile(t, outside, "secret", 0600)
		if err := os.Symlink(outside, filepath.Join(env.HomeDir, ".gemini", "config", "link.txt")); err != nil {
			t.Fatal(err)
		}
	}

	mustWriteTestFile(t, filepath.Join(env.FlowsDir(), "cursor.yaml"), `version: 1
id: cursor-mcp
name: Cursor MCP
detect:
  mcp_servers: ["prism"]
root: "~/.cursor"
include: ["mcp.json"]
`, 0600)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".cursor", "mcp.json"), `{"mcpServers":{}}`, 0644)

	res, err := Discover(env)
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}

	if len(res.MCPServers) != 2 || res.MCPServers[0] != "github" || res.MCPServers[1] != "prism" {
		t.Fatalf("unexpected MCPServers: %v", res.MCPServers)
	}

	flowByID := make(map[string]DiscoveredFlow)
	for _, f := range res.Flows {
		flowByID[f.Def.ID] = f
	}

	ag := flowByID[FlowIDAntigravity]
	if !ag.Detected {
		t.Fatal("expected antigravity to be detected")
	}
	if len(ag.Files) != 3 {
		t.Fatalf("expected 3 default antigravity files, got %d: %+v", len(ag.Files), ag.Files)
	}
	for _, f := range ag.Files {
		if strings.Contains(f.RelPath, "state/") || strings.HasSuffix(f.RelPath, ".log") || strings.Contains(f.RelPath, "link.txt") {
			t.Fatalf("excluded or symlink file leaked into antigravity: %+v", f)
		}
	}
	if len(ag.OptIns) != 2 {
		t.Fatalf("expected 2 antigravity opt-in groups, got %d", len(ag.OptIns))
	}

	cl := flowByID[FlowIDClaude]
	if !cl.Detected {
		t.Fatal("expected claude to be detected")
	}
	if len(cl.Files) != 3 {
		t.Fatalf("expected 3 default claude files, got %d: %+v", len(cl.Files), cl.Files)
	}
	for _, f := range cl.Files {
		if f.RelPath == "unrelated.txt" || strings.Contains(f.RelPath, "debug/") {
			t.Fatalf("unrelated or excluded file leaked into claude: %+v", f)
		}
	}
	if len(cl.OptIns) != 2 {
		t.Fatalf("expected 2 claude opt-in groups, got %d", len(cl.OptIns))
	}

	cf := flowByID[FlowIDCustomFlows]
	if !cf.Detected || len(cf.Files) != 1 {
		t.Fatalf("expected 1 custom-flows YAML file, got %+v", cf)
	}
	if cf.Files[0].ArchivePath != "flows/cursor.yaml" {
		t.Fatalf("custom-flows archive path = %q, want flows/cursor.yaml", cf.Files[0].ArchivePath)
	}
	if cf.Files[0].TargetRel != "{{APP_STATE}}/flows/cursor.yaml" {
		t.Fatalf("custom-flows target_rel = %q, want {{APP_STATE}}/flows/cursor.yaml", cf.Files[0].TargetRel)
	}

	cur := flowByID["cursor-mcp"]
	if !cur.Detected || len(cur.Files) != 1 {
		t.Fatalf("expected user flow cursor-mcp with 1 file, got %+v", cur)
	}
}

func TestRunApprovedHookSafety(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell-free argv test")
	}
	ctx := context.Background()

	if _, err := RunApprovedHook(ctx, []string{"{{BIN}}", "arg"}, nil, map[string]string{"BIN": "/bin/echo"}); err == nil {
		t.Fatal("expected error when argv[0] contains template placeholder")
	}

	marker := filepath.Join(t.TempDir(), "should-not-exist")
	out, err := RunApprovedHook(
		ctx,
		[]string{"/bin/echo", "{{MSG}}", "; touch " + marker},
		map[string]string{"TEST_HOOK_VAR": "1"},
		map[string]string{"MSG": "hello-world"},
	)
	if err != nil {
		t.Fatalf("RunApprovedHook failed: %v", err)
	}
	if !strings.Contains(string(out), "hello-world") {
		t.Fatalf("unexpected hook output: %q", string(out))
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("shell metacharacter executed — RunApprovedHook must not invoke a shell")
	}

	t.Setenv("SDLC_PASSWORD", "top-secret-password-should-not-leak")
	envOut, err := RunApprovedHook(ctx, []string{"/usr/bin/env"}, nil, nil)
	if err != nil {
		t.Fatalf("RunApprovedHook /usr/bin/env failed: %v", err)
	}
	if strings.Contains(string(envOut), "SDLC_PASSWORD") || strings.Contains(string(envOut), "top-secret-password-should-not-leak") {
		t.Fatalf("RunApprovedHook leaked SDLC_PASSWORD to subprocess env: %q", string(envOut))
	}
	envOut2, err := RunApprovedHook(ctx, []string{"/usr/bin/env"}, map[string]string{"SAFE_VAR": "ok", "SDLC_PASSWORD": "blocked"}, nil)
	if err != nil {
		t.Fatalf("RunApprovedHook /usr/bin/env with envVars failed: %v", err)
	}
	if strings.Contains(string(envOut2), "SDLC_PASSWORD") || !strings.Contains(string(envOut2), "SAFE_VAR=ok") {
		t.Fatalf("unexpected filtered subprocess env: %q", string(envOut2))
	}
}

func TestValidateFlowDefRejectsEscapingDetectAndDiscoversYml(t *testing.T) {
	env := testEnvForTempHome(t)

	badDetectCases := []struct {
		name string
		def  FlowDef
	}{
		{
			name: "abs_outside_path",
			def: FlowDef{
				Version: 1,
				ID:      "bad-detect-path",
				Detect:  DetectRule{Paths: []string{"/etc/passwd"}},
				Root:    "~/.ok",
				Include: []string{"a.json"},
			},
		},
		{
			name: "dotdot_path",
			def: FlowDef{
				Version: 1,
				ID:      "bad-detect-dotdot",
				Detect:  DetectRule{Paths: []string{"~/../../etc/passwd"}},
				Root:    "~/.ok",
				Include: []string{"a.json"},
			},
		},
		{
			name: "outside_glob",
			def: FlowDef{
				Version: 1,
				ID:      "bad-detect-glob",
				Detect:  DetectRule{Globs: []string{"/etc/*.conf"}},
				Root:    "~/.ok",
				Include: []string{"a.json"},
			},
		},
		{
			name: "dotdot_glob",
			def: FlowDef{
				Version: 1,
				ID:      "bad-detect-glob-dotdot",
				Detect:  DetectRule{Globs: []string{"{{HOME}}/../outside/*"}},
				Root:    "~/.ok",
				Include: []string{"a.json"},
			},
		},
	}
	for _, tc := range badDetectCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateFlowDef(tc.def, env); err == nil {
				t.Fatalf("expected ValidateFlowDef to reject %s", tc.name)
			}
		})
	}

	mustWriteTestFile(t, filepath.Join(env.FlowsDir(), "extra.yml"), `version: 1
id: extra-yml
name: Extra YML
root: "~/.extra"
include: ["a.txt"]
`, 0600)
	disc, err := Discover(env)
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	foundYml := false
	for _, df := range disc.Flows {
		if df.Def.ID == FlowIDCustomFlows {
			for _, f := range df.Files {
				if f.ArchivePath == "flows/extra.yml" && f.TargetRel == "{{APP_STATE}}/flows/extra.yml" {
					foundYml = true
				}
			}
		}
	}
	if !foundYml {
		t.Fatal("expected custom-flows to discover *.yml files")
	}

	if !isDirExcluded([]string{"**/__pycache__/**"}, "config/hooks/__pycache__") {
		t.Fatal("expected isDirExcluded to prune **/ __pycache__ /** directories")
	}
	if isDirExcluded([]string{"**/__pycache__/**"}, "config/hooks") {
		t.Fatal("did not expect non-matching dir config/hooks to be excluded")
	}
}
