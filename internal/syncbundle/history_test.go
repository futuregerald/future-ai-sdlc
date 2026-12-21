package syncbundle

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	"gopkg.in/yaml.v3"
)

func TestPortableHistorySlugAndArchiveValidation(t *testing.T) {
	slugCases := []struct {
		raw      string
		maxLen   int
		fallback string
		want     string
	}{
		{"My App++", 64, "general", "my-app"},
		{"..weird..name..", 64, "general", "weird-name"},
		{"CON", 64, "general", "p-con"},
		{"nul.txt", 64, "general", "p-nul.txt"},
		{"COM1", 64, "general", "p-com1"},
		{"lpt9.md", 64, "general", "p-lpt9.md"},
		{"___leading", 64, "general", "leading"},
		{"   ", 64, "general", "general"},
		{strings.Repeat("a", 80), 64, "general", strings.Repeat("a", 64)},
	}
	for _, tc := range slugCases {
		if got := sanitizeHistorySlug(tc.raw, tc.maxLen, tc.fallback); got != tc.want {
			t.Errorf("sanitizeHistorySlug(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	h1 := conversationIDHash8("01950000-0000-7000-8000-000000000001")
	h2 := conversationIDHash8("01950000-0000-7000-8000-000000000002")
	if len(h1) != 8 || len(h2) != 8 || h1 == h2 {
		t.Fatalf("expected distinct 8-char sha256 hashes, got %q and %q", h1, h2)
	}

	proj, isIdx, err := validatePortableHistoryArchivePath("history/INDEX.md", FlowIDAntigravity)
	if err != nil || !isIdx || proj != "" {
		t.Fatalf("expected valid INDEX.md, got proj=%q isIdx=%v err=%v", proj, isIdx, err)
	}
	proj, isIdx, err = validatePortableHistoryArchivePath("history/claude/my.app/2026-04-01-fix-bug-a1b2c3d4.md", FlowIDClaude)
	if err != nil || isIdx || proj != "my.app" {
		t.Fatalf("expected valid transcript path, got proj=%q isIdx=%v err=%v", proj, isIdx, err)
	}

	badPaths := []struct {
		p      string
		flowID string
	}{
		{"history/INDEX.md", FlowIDPrism},
		{"history/antigravity/my-app/2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/MyApp/2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/con/2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/my..app/2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/my-app./2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/my-app/sub/2026-04-01-fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/my-app/2026-04-01-Fix-a1b2c3d4.md", FlowIDClaude},
		{"history/claude/my-app/not-dated.md", FlowIDClaude},
		{"history/claude/my-app/2026-04-01-fix.txt", FlowIDClaude},
	}
	for _, tc := range badPaths {
		if _, _, err := validatePortableHistoryArchivePath(tc.p, tc.flowID); err == nil {
			t.Errorf("expected error for invalid archive path %q (flow %q)", tc.p, tc.flowID)
		}
	}
}

func TestHistoryGlobsValidationAndMatching(t *testing.T) {
	if err := validateHistoryGlobs([]string{"my-*", "api-?"}); err != nil {
		t.Fatalf("unexpected error on valid globs: %v", err)
	}
	if err := validateHistoryGlobs([]string{"[bad"}); err == nil {
		t.Fatalf("expected error on malformed glob")
	}

	if !matchHistoryProject("my-app", []string{"my-*"}, nil) {
		t.Fatalf("expected include glob match")
	}
	if matchHistoryProject("my-app", []string{"my-*"}, []string{"my-app"}) {
		t.Fatalf("expected exclude to win over include")
	}
	if matchHistoryProject("my-app", []string{"all"}, nil) {
		t.Fatalf("literal 'all' must not act as wildcard")
	}
	if !matchHistoryProject("all", []string{"all"}, nil) {
		t.Fatalf("literal 'all' must match project named 'all'")
	}
	if !matchHistoryProject("api-v2", []string{"API-*"}, nil) {
		t.Fatalf("expected case-insensitive matching")
	}
}

func seedAntigravityTestDB(t *testing.T, env platform.Env, walMode bool) string {
	t.Helper()
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if walMode {
		if _, err := db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
			t.Fatal(err)
		}
	}

	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (
			id TEXT PRIMARY KEY,
			title TEXT,
			preview TEXT,
			workspace_uris TEXT,
			project_id TEXT,
			created_at TEXT,
			updated_at TEXT,
			last_user_input_time TEXT
		);
		CREATE TABLE conversations_fts (
			conversation_id TEXT,
			chunk_index TEXT,
			content TEXT,
			workspace TEXT,
			project TEXT
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	wsURI := "file://" + filepath.ToSlash(filepath.Join(env.HomeDir, "code", "my%20c++%20app")) + "/"
	wsArray, _ := json.Marshal([]string{wsURI})

	_, err = db.Exec(`
		INSERT INTO conversation_summaries (id, title, preview, workspace_uris, project_id, created_at, updated_at, last_user_input_time)
		VALUES
			('conv-1', 'Fix: "Auth" --- bug', 'Resolved login edge case', ?, '00000000-0000-0000-0000-000000000000', '2026-04-01T10:00:00Z', '2026-04-01T12:00:00Z', '2026-04-01T11:55:00Z'),
			('conv-win', 'Windows Repo', 'Win preview', 'file:///C:/Users/alice/win-repo/', '', '2026-03-01 09:00:00', '0001-01-01T00:00:00Z', '2026-03-02 14:30:00'),
			('conv-fts-proj', NULL, 'FTS fallback', '', '11111111-1111-1111-1111-111111111111', '', '1712000000', ''),
			('conv-pid', 'Project ID fallback', 'PID preview', '', 'custom-proj', '', '1712000000000', ''),
			('conv-ghost', 'Ghost Empty', '', '', '', '', '2026-04-01T00:00:00Z', '');
	`, string(wsArray))
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
		INSERT INTO conversations_fts (conversation_id, chunk_index, content, workspace, project)
		VALUES
			('conv-1', '10', 'CHUNK_TEN', '', ''),
			('conv-1', '2', 'CHUNK_TWO', '', ''),
			('conv-1', '1', 'CHUNK_ONE', '', ''),
			('conv-fts-proj', '0', 'FTS body here', '', 'fts-named-proj');
	`)
	if err != nil {
		t.Fatal(err)
	}

	brainDir := filepath.Join(agDir, "brain", "conv-1")
	if err := os.MkdirAll(brainDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, "task.md"), []byte("- [x] Done task\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, "walkthrough.md"), []byte(strings.Repeat("W", MaxBrainArtifactBytes+1024)), 0644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		secretFile := filepath.Join(t.TempDir(), "secret.txt")
		_ = os.WriteFile(secretFile, []byte("TOP SECRET"), 0600)
		_ = os.Symlink(secretFile, filepath.Join(brainDir, "implementation_plan.md"))
	}

	return dbPath
}

func TestAntigravityExtractorChunksBrainAndWALFallback(t *testing.T) {
	env := testEnvForTempHome(t)
	seedAntigravityTestDB(t, env, false)

	recs, warnings, err := extractAntigravityPortableHistory(env, nil, nil)
	if err != nil {
		t.Fatalf("extractAntigravityPortableHistory failed: %v (warnings=%v)", err, warnings)
	}
	if len(recs) != 4 {
		t.Fatalf("expected 4 non-ghost records, got %d", len(recs))
	}

	byID := make(map[string]portableHistoryRecord, len(recs))
	for _, r := range recs {
		byID[r.ConversationID] = r
	}

	c1, ok := byID["conv-1"]
	if !ok {
		t.Fatalf("missing conv-1")
	}
	if c1.Project != "my-c-app" {
		t.Fatalf("conv-1 project = %q, want %q", c1.Project, "my-c-app")
	}
	if !strings.HasPrefix(c1.SourceWorkspace, HomePlaceholder+"/code/my c++ app") {
		t.Fatalf("conv-1 source_workspace = %q, expected normalized HOME with preserved ++", c1.SourceWorkspace)
	}
	i1 := strings.Index(c1.Transcript, "CHUNK_ONE")
	i2 := strings.Index(c1.Transcript, "CHUNK_TWO")
	i10 := strings.Index(c1.Transcript, "CHUNK_TEN")
	if !(i1 >= 0 && i2 > i1 && i10 > i2) {
		t.Fatalf("chunks not sorted numerically: %q", c1.Transcript)
	}
	if len(c1.Artifacts) != 2 {
		t.Fatalf("expected 2 regular brain artifacts (symlinks skipped), got %d", len(c1.Artifacts))
	}
	for _, a := range c1.Artifacts {
		if a.Name == "implementation_plan.md" {
			t.Fatalf("symlinked brain artifact must be skipped")
		}
		if a.Name == "walkthrough.md" && !strings.Contains(a.Content, "Truncated") {
			t.Fatalf("expected oversized walkthrough.md to be truncated")
		}
	}

	mdBytes, _, err := renderTranscriptMarkdown(c1)
	if err != nil {
		t.Fatalf("renderTranscriptMarkdown failed: %v", err)
	}
	fm, ok := parseFrontmatterPrefix(mdBytes)
	if !ok || fm.Title != c1.Title || fm.Project != c1.Project {
		t.Fatalf("frontmatter round-trip failed: ok=%v fm=%+v", ok, fm)
	}

	if byID["conv-win"].Project != "win-repo" {
		t.Fatalf("conv-win project = %q, want win-repo", byID["conv-win"].Project)
	}
	if byID["conv-win"].UpdatedAt.Format("2006-01-02") != "2026-03-02" {
		t.Fatalf("conv-win UpdatedAt = %v, expected fallback to last_user_input_time 2026-03-02", byID["conv-win"].UpdatedAt)
	}
	if byID["conv-fts-proj"].Project != "fts-named-proj" {
		t.Fatalf("conv-fts-proj project = %q, want fts-named-proj", byID["conv-fts-proj"].Project)
	}
	if byID["conv-pid"].Project != "custom-proj" {
		t.Fatalf("conv-pid project = %q, want custom-proj", byID["conv-pid"].Project)
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		walEnv := testEnvForTempHome(t)
		dbPath := seedAntigravityTestDB(t, walEnv, true)
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(`PRAGMA wal_autocheckpoint=0; INSERT INTO conversation_summaries (id, title, preview, workspace_uris, updated_at) VALUES ('conv-wal', 'WAL Row', 'Uncheckpointed WAL', 'file:///tmp/wal-proj', '2026-05-01T00:00:00Z');`)
		if err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
		_ = db.Close()
		_ = os.Remove(dbPath + "-shm")
		agDir := filepath.Dir(dbPath)
		if err := os.Chmod(agDir, 0555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(agDir, 0755) })

		walRecs, _, err := extractAntigravityPortableHistory(walEnv, nil, nil)
		if err != nil {
			t.Fatalf("WAL read-only dir fallback failed: %v", err)
		}
		foundWAL := false
		for _, r := range walRecs {
			if r.ConversationID == "conv-wal" && r.Project == "wal-proj" {
				foundWAL = true
			}
		}
		if !foundWAL {
			t.Fatalf("expected uncheckpointed WAL row via temp-copy fallback, got %d records", len(walRecs))
		}
	}
}

func TestAntigravityExtractorFTSContentFallback(t *testing.T) {
	env := testEnvForTempHome(t)
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		INSERT INTO conversation_summaries VALUES ('c-fb', 'Fallback', '', 'file:///work/fb-app', '2026-04-02T00:00:00Z');
		CREATE TABLE conversations_fts_content (id INTEGER PRIMARY KEY, c0 TEXT, c1 TEXT, c2 TEXT);
		INSERT INTO conversations_fts_content VALUES (1, 'c-fb', '0', 'SHADOW_BODY_CONTENT');
	`)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	recs, _, err := extractAntigravityPortableHistory(env, nil, nil)
	if err != nil {
		t.Fatalf("extractAntigravityPortableHistory fallback failed: %v", err)
	}
	if len(recs) != 1 || !strings.Contains(recs[0].Transcript, "SHADOW_BODY_CONTENT") {
		t.Fatalf("expected shadow content fallback, got %+v", recs)
	}
}

func TestClaudeExtractorStreamingFilteringAndTitles(t *testing.T) {
	env := testEnvForTempHome(t)
	projDir := filepath.Join(env.HomeDir, ".claude", "projects", "-Users-dev-myapp")
	subDir := filepath.Join(projDir, "nested", "subagents")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	cwdPath := filepath.Join(env.HomeDir, "work", "my-service")
	s1Lines := []string{
		`{"type":"user","sessionId":"sess-1","cwd":` + mustJSONStr(cwdPath) + `,"timestamp":"2026-04-05T10:00:00Z","isMeta":true,"message":{"role":"user","content":"meta ignored"}}`,
		`{"type":"user","sessionId":"sess-1","cwd":` + mustJSONStr(cwdPath) + `,"timestamp":"2026-04-05T10:01:00Z","isSidechain":true,"message":{"role":"user","content":"sidechain ignored"}}`,
		`{"type":"user","sessionId":"sess-1","cwd":` + mustJSONStr(cwdPath) + `,"timestamp":"2026-04-05T10:02:00Z","message":{"role":"user","content":"Please fix the cache bug"}}`,
		`{"type":"assistant","sessionId":"sess-1","cwd":` + mustJSONStr(cwdPath) + `,"timestamp":"2026-04-05T10:03:00Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"secret thoughts"},{"type":"image","source":{"data":"base64"}},{"type":"tool_use","name":"bash"},{"type":"tool_result","content":"ok"},{"type":"text","text":"Fixed the cache invalidation."}]}}`,
		`{"type":"assistant","sessionId":"sess-1","timestamp":"2026-04-05T10:04:00Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"read"}]}}`,
		`{"type":"summary","summary":"Summary Title"}`,
		`{"type":"ai-title","aiTitle":"AI Title"}`,
		`{"type":"custom-title","customTitle":"Custom Priority Title"}`,
		`{not valid json`,
	}
	if err := os.WriteFile(filepath.Join(projDir, "sess-1.jsonl"), []byte(strings.Join(s1Lines, "\n")), 0644); err != nil {
		t.Fatal(err)
	}

	s2Lines := []string{
		`{"type":"user","sessionId":"sess-2","timestamp":"2026-04-04T09:00:00Z","message":{"role":"user","content":"First line snippet\nSecond line"}}`,
		`{"type":"assistant","sessionId":"sess-2","timestamp":"2026-04-04T09:05:00Z","message":{"role":"assistant","content":"Done"}}`,
	}
	if err := os.WriteFile(filepath.Join(projDir, "sess-2.jsonl"), []byte(strings.Join(s2Lines, "\n")), 0644); err != nil {
		t.Fatal(err)
	}

	emptyLines := `{"type":"user","sessionId":"sess-empty","isSidechain":true,"message":{"role":"user","content":"ignored"}}` + "\n"
	if err := os.WriteFile(filepath.Join(projDir, "sess-empty.jsonl"), []byte(emptyLines), 0644); err != nil {
		t.Fatal(err)
	}

	subLines := `{"type":"user","sessionId":"sess-sub","message":{"role":"user","content":"subagent message"}}` + "\n"
	if err := os.WriteFile(filepath.Join(subDir, "sub.jsonl"), []byte(subLines), 0644); err != nil {
		t.Fatal(err)
	}

	recs, _, err := extractClaudePortableHistory(env, nil, nil)
	if err != nil {
		t.Fatalf("extractClaudePortableHistory failed: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 claude sessions (skipping subagents and empty), got %d", len(recs))
	}

	byID := make(map[string]portableHistoryRecord, len(recs))
	for _, r := range recs {
		byID[r.ConversationID] = r
	}

	r1 := byID["sess-1"]
	if r1.Title != "Custom Priority Title" {
		t.Fatalf("sess-1 title = %q, want Custom Priority Title", r1.Title)
	}
	if r1.Project != "my-service" {
		t.Fatalf("sess-1 project = %q, want my-service", r1.Project)
	}
	if !strings.HasPrefix(r1.SourceWorkspace, HomePlaceholder+"/work/my-service") {
		t.Fatalf("sess-1 source_workspace = %q, expected HOME normalized", r1.SourceWorkspace)
	}
	if len(r1.Turns) != 2 {
		t.Fatalf("expected 2 non-empty turns (skipping meta/sidechain/tool-only), got %d: %+v", len(r1.Turns), r1.Turns)
	}
	if strings.Contains(r1.Turns[1].Text, "secret thoughts") || strings.Contains(r1.Turns[1].Text, "base64") {
		t.Fatalf("thinking/image blocks leaked into turn text: %q", r1.Turns[1].Text)
	}

	r2 := byID["sess-2"]
	if r2.Title != "First line snippet" {
		t.Fatalf("sess-2 title = %q, want First line snippet", r2.Title)
	}

	oversizedInput := strings.Repeat("x", 100) + "\n" + `{"ok":true}`
	br := bufio.NewReaderSize(strings.NewReader(oversizedInput), 16)
	line1, over1, err1 := readBoundedJSONLLine(br, 32)
	if err1 != nil || !over1 || len(line1) != 0 {
		t.Fatalf("expected first line oversized and drained cleanly, got len=%d over=%v err=%v", len(line1), over1, err1)
	}
	line2, over2, err2 := readBoundedJSONLLine(br, 32)
	if err2 != io.EOF || over2 || string(line2) != `{"ok":true}` {
		t.Fatalf("expected trailing EOF line without newline preserved, got %q over=%v err=%v", string(line2), over2, err2)
	}
}

func TestPortableHistoryEndToEndExportImportDryRunRollbackAndSecurity(t *testing.T) {
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("portable-history-secret")

	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "GEMINI.md"), "# Gemini\n", 0644)
	seedAntigravityTestDB(t, srcEnv, false)

	claudeProj := filepath.Join(srcEnv.HomeDir, ".claude", "projects", "-Users-dev-alpha")
	if err := os.MkdirAll(claudeProj, 0755); err != nil {
		t.Fatal(err)
	}
	clLine := `{"type":"user","sessionId":"cl-1","cwd":"/work/alpha-app","timestamp":"2026-04-06T08:00:00Z","message":{"role":"user","content":"Hello Claude"}}` + "\n"
	if err := os.WriteFile(filepath.Join(claudeProj, "cl-1.jsonl"), []byte(clLine), 0644); err != nil {
		t.Fatal(err)
	}

	disc, err := Discover(srcEnv)
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	foundAGOpt := false
	foundCLOpt := false
	for _, df := range disc.Flows {
		for _, opt := range df.OptIns {
			if opt.Group.ID == OptInPortableHistory {
				if df.Def.ID == FlowIDAntigravity && opt.Synthetic && opt.ItemCount == 4 {
					foundAGOpt = true
				}
				if df.Def.ID == FlowIDClaude && opt.Synthetic && opt.ItemCount == 1 {
					foundCLOpt = true
				}
			}
		}
	}
	if !foundAGOpt || !foundCLOpt {
		t.Fatalf("expected synthetic portable-history opt-ins discovered (ag=%v cl=%v)", foundAGOpt, foundCLOpt)
	}

	defaultBundle := filepath.Join(t.TempDir(), "default.sdlc-sync")
	defRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:      defaultBundle,
		Password:        pw,
		KDFParams:       fastTestKDFParams(),
		HistoryProjects: []string{"alpha-*"},
	})
	if err != nil {
		t.Fatalf("default Export failed: %v", err)
	}
	if defRes.PortableHistory != nil {
		t.Fatalf("portable-history must remain disabled by default")
	}
	if len(defRes.Warnings) == 0 {
		t.Fatalf("expected warning when --history-projects set without portable-history opt-in")
	}

	phBundle := filepath.Join(t.TempDir(), "ph.sdlc-sync")
	dryRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:      phBundle,
		Password:        pw,
		KDFParams:       fastTestKDFParams(),
		IncludeOptIn:    []string{OptInPortableHistory},
		HistoryProjects: []string{"my-c-app", "alpha-app", "win-repo"},
		HistoryExclude:  []string{"win-*"},
		DryRun:          true,
	})
	if err != nil {
		t.Fatalf("dry-run Export failed: %v", err)
	}
	if dryRes.PortableHistory == nil || dryRes.PortableHistory.TranscriptCount != 2 {
		t.Fatalf("expected 2 transcripts in dry-run, got %+v", dryRes.PortableHistory)
	}

	expRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:      phBundle,
		Password:        pw,
		KDFParams:       fastTestKDFParams(),
		IncludeOptIn:    []string{OptInPortableHistory},
		HistoryProjects: []string{"my-c-app", "alpha-app", "win-repo"},
		HistoryExclude:  []string{"win-*"},
	})
	if err != nil {
		t.Fatalf("portable-history Export failed: %v", err)
	}
	if expRes.PortableHistory == nil || expRes.PortableHistory.TranscriptCount != 2 {
		t.Fatalf("expected 2 exported transcripts, got %+v", expRes.PortableHistory)
	}

	prev, err := PreviewImport(phBundle, pw)
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	if prev.PortableHistory == nil || prev.PortableHistory.TranscriptCount != 2 {
		t.Fatalf("expected PortableHistory in ImportPreview, got %+v", prev.PortableHistory)
	}

	dstEnv := testEnvForTempHome(t)
	existingMD := filepath.Join(dstEnv.HistoryDir(), "claude", "local-proj", "2026-01-01-local-11223344.md")
	mustWriteTestFile(t, existingMD, "---\nharness: claude\nconversation_id: loc1\nproject: local-proj\ntitle: Local | [Existing]\nupdated_at: \"2026-01-01T00:00:00Z\"\n---\n\n# Local\n", 0600)
	existingIdx := filepath.Join(dstEnv.HistoryDir(), "INDEX.md")
	mustWriteTestFile(t, existingIdx, "# Old Index\n", 0600)

	impDry, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   phBundle,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
		DryRun:       true,
	})
	if err != nil {
		t.Fatalf("dry-run Import failed: %v", err)
	}
	foundIdxMerged := false
	for _, m := range impDry.MergedFiles {
		if m == existingIdx {
			foundIdxMerged = true
		}
	}
	if !foundIdxMerged {
		t.Fatalf("expected existing INDEX.md reported in DryRun MergedFiles, got merged=%v written=%v", impDry.MergedFiles, impDry.WrittenFiles)
	}

	impRes, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   phBundle,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
	})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if impRes.PortableHistoryFiles != 2 || len(impRes.PortableHistoryProjects) != 2 {
		t.Fatalf("unexpected PortableHistory import counts: files=%d projects=%v", impRes.PortableHistoryFiles, impRes.PortableHistoryProjects)
	}

	idxBytes, err := os.ReadFile(existingIdx)
	if err != nil {
		t.Fatalf("reading rebuilt INDEX.md failed: %v", err)
	}
	idxStr := string(idxBytes)
	if !strings.Contains(idxStr, "local-proj") || !strings.Contains(idxStr, "my-c-app") || !strings.Contains(idxStr, "alpha-app") {
		t.Fatalf("rebuilt INDEX.md missing local or imported projects:\n%s", idxStr)
	}
	if !strings.Contains(idxStr, `Local \| \[Existing\]`) {
		t.Fatalf("expected escaped table cell in INDEX.md:\n%s", idxStr)
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Lstat(existingIdx)
		if err != nil || fi.Mode().Perm() != 0600 {
			t.Fatalf("expected INDEX.md mode 0600, got %v err=%v", fi, err)
		}
	}

	bm := backup.NewManager(dstEnv.BackupsDir())
	if _, err := bm.RestoreSnapshot(impRes.SnapshotID, ""); err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	rolledIdx, err := os.ReadFile(existingIdx)
	if err != nil || string(rolledIdx) != "# Old Index\n" {
		t.Fatalf("expected INDEX.md rolled back to original content, got %q err=%v", string(rolledIdx), err)
	}
}

func TestResolveImportTargetPathPortableHistorySecurity(t *testing.T) {
	env := testEnvForTempHome(t)
	validOpts := ImportOptions{IncludeOptIn: []string{OptInPortableHistory}}

	cases := []struct {
		name string
		mf   ManifestFile
		opts ImportOptions
	}{
		{
			name: "opt-in smuggling empty OptInGroup",
			mf: ManifestFile{
				ArchivePath: "history/antigravity/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDAntigravity,
				Category:    CategoryPortableHistory,
				OptInGroup:  "",
				TargetRel:   AppStatePlaceholder + "/history/antigravity/proj/2026-04-01-x-a1b2c3d4.md",
			},
			opts: ImportOptions{},
		},
		{
			name: "harness mismatch",
			mf: ManifestFile{
				ArchivePath: "history/antigravity/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/antigravity/proj/2026-04-01-x-a1b2c3d4.md",
			},
			opts: validOpts,
		},
		{
			name: "target_rel mismatch",
			mf: ManifestFile{
				ArchivePath: "history/claude/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   HomePlaceholder + "/.bashrc",
			},
			opts: validOpts,
		},
		{
			name: "json_merge forbidden",
			mf: ManifestFile{
				ArchivePath: "history/claude/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/proj/2026-04-01-x-a1b2c3d4.md",
				JSONMerge:   true,
			},
			opts: validOpts,
		},
		{
			name: "home_normalized forbidden",
			mf: ManifestFile{
				ArchivePath:    "history/claude/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:         FlowIDClaude,
				Category:       CategoryPortableHistory,
				OptInGroup:     OptInPortableHistory,
				TargetRel:      AppStatePlaceholder + "/history/claude/proj/2026-04-01-x-a1b2c3d4.md",
				HomeNormalized: true,
			},
			opts: validOpts,
		},
		{
			name: "custom flow history prefix forbidden",
			mf: ManifestFile{
				ArchivePath: "history/custom/proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      "my-custom",
				TargetRel:   AppStatePlaceholder + "/history/custom/proj/2026-04-01-x-a1b2c3d4.md",
			},
			opts: validOpts,
		},
		{
			name: "custom flow targeting protected APP_STATE history forbidden",
			mf: ManifestFile{
				ArchivePath: "files/my-custom/evil.md",
				FlowID:      "my-custom",
				TargetRel:   AppStatePlaceholder + "/history/INDEX.md",
			},
			opts: validOpts,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := resolveImportTargetPath(tc.mf, env, tc.opts, nil); err == nil {
				t.Fatalf("expected security rejection for case %q", tc.name)
			}
		})
	}

	goodMF := ManifestFile{
		ArchivePath: "history/claude/proj/2026-04-01-x-a1b2c3d4.md",
		FlowID:      FlowIDClaude,
		Category:    CategoryPortableHistory,
		OptInGroup:  OptInPortableHistory,
		TargetRel:   AppStatePlaceholder + "/history/claude/proj/2026-04-01-x-a1b2c3d4.md",
	}
	resolved, forcedSens, err := resolveImportTargetPath(goodMF, env, validOpts, nil)
	if err != nil || !forcedSens || resolved == "" {
		t.Fatalf("expected valid portable-history target with forcedSens=true, got resolved=%q sens=%v err=%v", resolved, forcedSens, err)
	}
}

func TestRebuildHistoryIndexEscapingAndSymlinkSafety(t *testing.T) {
	dir := t.TempDir()
	hDir := filepath.Join(dir, "history")
	pDir := filepath.Join(hDir, "antigravity", "proj-a")
	if err := os.MkdirAll(pDir, 0700); err != nil {
		t.Fatal(err)
	}

	var fmBuf bytes.Buffer
	enc := yaml.NewEncoder(&fmBuf)
	_ = enc.Encode(transcriptFrontmatter{
		Harness:        FlowIDAntigravity,
		ConversationID: "id-1",
		Project:        "proj-a",
		Title:          "Title | with [brackets]\nnewline",
		UpdatedAt:      time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC).Format(time.RFC3339),
	})
	_ = enc.Close()
	doc := "---\n" + fmBuf.String() + "---\n\n# Body\n"
	if err := os.WriteFile(filepath.Join(pDir, "2026-04-10-title-12345678.md"), []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		outside := filepath.Join(dir, "outside.md")
		_ = os.WriteFile(outside, []byte("---\ntitle: Evil\n---\n"), 0600)
		_ = os.Symlink(outside, filepath.Join(pDir, "2026-04-11-evil-99999999.md"))
	}

	idxBytes, count, err := RebuildHistoryIndex(hDir)
	if err != nil {
		t.Fatalf("RebuildHistoryIndex failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 regular transcript indexed (symlinks skipped), got %d", count)
	}
	s := string(idxBytes)
	if strings.Contains(s, "Evil") {
		t.Fatalf("symlinked transcript leaked into INDEX.md")
	}
	if !strings.Contains(s, `Title \| with \[brackets\] newline`) {
		t.Fatalf("expected escaped table cell, got:\n%s", s)
	}
	if !strings.Contains(s, "(antigravity/proj-a/2026-04-10-title-12345678.md)") {
		t.Fatalf("expected forward-slash relative link, got:\n%s", s)
	}
}

func mustJSONStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestPortableHistoryUTF8TruncationAndConflictSkipAndSymlinkRejection(t *testing.T) {
	ctx := context.Background()

	huge := strings.Repeat("é", MaxTranscriptBytes)
	mdBytes, truncated, err := renderTranscriptMarkdown(portableHistoryRecord{
		Harness:        FlowIDClaude,
		ConversationID: "utf8-conv",
		Project:        "utf8-proj",
		Title:          "UTF8 Truncation",
		UpdatedAt:      time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC),
		Transcript:     huge,
	})
	if err != nil {
		t.Fatalf("renderTranscriptMarkdown failed: %v", err)
	}
	if !truncated || len(mdBytes) > MaxTranscriptBytes || !utf8.Valid(mdBytes) {
		t.Fatalf("invalid UTF-8 truncation: truncated=%v len=%d validUTF8=%v", truncated, len(mdBytes), utf8.Valid(mdBytes))
	}
	if _, ok := parseFrontmatterPrefix(mdBytes); !ok {
		t.Fatalf("frontmatter corrupted after truncation")
	}

	srcEnv := testEnvForTempHome(t)
	pw := []byte("edge-case-pass")
	claudeProj := filepath.Join(srcEnv.HomeDir, ".claude", "projects", "-Users-dev-skip")
	if err := os.MkdirAll(claudeProj, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claudeProj, "s1.jsonl"), []byte(`{"type":"user","sessionId":"dup-id","cwd":"/work/skip-proj","timestamp":"2026-04-12T10:00:00Z","message":{"role":"user","content":"First"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claudeProj, "s2.jsonl"), []byte(`{"type":"user","sessionId":"dup-id","cwd":"/work/skip-proj","timestamp":"2026-04-12T10:00:00Z","message":{"role":"user","content":"First"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	bundlePath := filepath.Join(t.TempDir(), "dup.sdlc-sync")
	expRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:   bundlePath,
		Password:     pw,
		KDFParams:    fastTestKDFParams(),
		IncludeOptIn: []string{OptInPortableHistory},
	})
	if err != nil {
		t.Fatalf("Export duplicate IDs failed: %v", err)
	}
	if expRes.PortableHistory == nil || expRes.PortableHistory.TranscriptCount != 2 {
		t.Fatalf("expected 2 deduplicated transcripts, got %+v", expRes.PortableHistory)
	}
	foundDedupSuffix := false
	for _, f := range expRes.Manifest.Files {
		if strings.HasSuffix(f.ArchivePath, "-2.md") {
			foundDedupSuffix = true
		}
	}
	if !foundDedupSuffix {
		t.Fatalf("expected -2.md dedup suffix in archive paths: %+v", expRes.Manifest.Files)
	}

	dstEnv := testEnvForTempHome(t)
	if _, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
	}); err != nil {
		t.Fatalf("initial Import failed: %v", err)
	}
	idxPath := filepath.Join(dstEnv.HistoryDir(), "INDEX.md")
	sentinel := "# Custom Sentinel Index\n"
	if err := os.WriteFile(idxPath, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	skipRes, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
		ConflictMode: ConflictSkip,
	})
	if err != nil {
		t.Fatalf("ConflictSkip Import failed: %v", err)
	}
	if skipRes.PortableHistoryFiles != 0 {
		t.Fatalf("expected 0 written transcripts under ConflictSkip, got %d", skipRes.PortableHistoryFiles)
	}
	gotIdx, _ := os.ReadFile(idxPath)
	if string(gotIdx) != sentinel {
		t.Fatalf("INDEX.md must not be overwritten when all transcripts are skipped")
	}

	if runtime.GOOS != "windows" {
		symEnv := testEnvForTempHome(t)
		legacyDir := symEnv.LegacyAppStateDir()
		if err := os.MkdirAll(filepath.Join(legacyDir, "history"), 0700); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "outside.md")
		_ = os.WriteFile(outside, []byte("keep"), 0600)
		if err := os.Symlink(outside, filepath.Join(legacyDir, "history", "INDEX.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := Import(ctx, symEnv, ImportOptions{
			BundlePath:   bundlePath,
			Password:     pw,
			IncludeOptIn: []string{OptInPortableHistory},
		}); err == nil {
			t.Fatalf("expected Import to reject symlinked INDEX.md before legacy migration")
		}
		if _, err := os.Lstat(legacyDir); err != nil {
			t.Fatalf("legacy state dir must remain unmigrated when pre-flight symlink check fails: %v", err)
		}
	}
}

func TestCanonicalAppStateDirAndCaseInsensitiveProtection(t *testing.T) {
	home := t.TempDir()
	envDarwin := platform.Env{
		GOOS:    "darwin",
		GOARCH:  "arm64",
		HomeDir: home,
	}
	legacyDir := envDarwin.LegacyAppStateDir()
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatal(err)
	}
	canonical := envDarwin.CanonicalAppStateDir()
	if !strings.HasSuffix(filepath.ToSlash(canonical), "/.config/sdlc") {
		t.Fatalf("unexpected CanonicalAppStateDir: %q", canonical)
	}
	if runtime.GOOS == "darwin" && envDarwin.AppStateDir() != legacyDir {
		t.Fatalf("expected AppStateDir to return legacy pre-migration dir %q, got %q", legacyDir, envDarwin.AppStateDir())
	}

	upperCanonicalTarget := filepath.Join(home, ".config", "SDLC", "history", "INDEX.md")
	if !isPathInProtectedAppState(upperCanonicalTarget, envDarwin) {
		t.Fatalf("expected case-variant canonical app state path %q to be protected on darwin", upperCanonicalTarget)
	}
	lowerCanonicalTarget := filepath.Join(home, ".config", "sdlc", "history", "INDEX.md")
	if !isPathInProtectedAppState(lowerCanonicalTarget, envDarwin) {
		t.Fatalf("expected canonical app state path %q to be protected even pre-migration", lowerCanonicalTarget)
	}

	envWin := platform.Env{
		GOOS:    "windows",
		GOARCH:  "amd64",
		HomeDir: `C:\Users\Alice`,
	}
	winUpper := `C:\Users\Alice\AppData\Roaming\SDLC\history\INDEX.md`
	if !isPathInProtectedAppState(winUpper, envWin) {
		t.Fatalf("expected case-variant Windows app state path %q to be protected", winUpper)
	}

	envLinux := platform.Env{
		GOOS:    "linux",
		GOARCH:  "amd64",
		HomeDir: home,
	}
	if isPathInProtectedAppState(upperCanonicalTarget, envLinux) {
		t.Fatalf("linux path comparison should remain case-sensitive")
	}

	payload := []byte("abc")
	sum := sha256Bytes(payload)
	mf := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "files/custom-a/f1.txt",
				FlowID:      "custom-a",
				TargetRel:   HomePlaceholder + "/.shared/Foo.txt",
				Mode:        0644,
				Size:        int64(len(payload)),
				SHA256:      sum,
			},
			{
				ArchivePath: "files/custom-b/f2.txt",
				FlowID:      "custom-b",
				TargetRel:   HomePlaceholder + "/.shared/foo.txt",
				Mode:        0644,
				Size:        int64(len(payload)),
				SHA256:      sum,
			},
		},
	}
	if _, _, err := selectManifestFiles(mf, ImportOptions{}, envDarwin, nil); err == nil {
		t.Fatalf("expected case-colliding target paths to be rejected on darwin")
	}
	if _, _, err := selectManifestFiles(mf, ImportOptions{}, envWin, nil); err == nil {
		t.Fatalf("expected case-colliding target paths to be rejected on windows")
	}
	if _, _, err := selectManifestFiles(mf, ImportOptions{}, envLinux, nil); err != nil {
		t.Fatalf("expected distinct-case targets to be allowed on linux, got %v", err)
	}
}

func TestPortableHistoryImportCapsManifestSizeAndNoIndexStaging(t *testing.T) {
	ctx := context.Background()
	env := testEnvForTempHome(t)
	pw := []byte("caps-pass")

	br := &BundleReader{maxEntryBytes: DefaultMaxEntryBytes}
	if got := br.maxBytesForEntry("history/INDEX.md"); got != MaxManifestBytes {
		t.Fatalf("history/INDEX.md limit = %d, want %d", got, MaxManifestBytes)
	}
	if got := br.maxBytesForEntry("history/claude/app/2026-04-01-x-a1b2c3d4.md"); got != MaxTranscriptBytes {
		t.Fatalf("history transcript limit = %d, want %d", got, MaxTranscriptBytes)
	}

	validOpts := ImportOptions{IncludeOptIn: []string{OptInPortableHistory}}
	validSum := sha256Bytes([]byte("x"))

	negMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/claude/app/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/app/2026-04-01-x-a1b2c3d4.md",
				Size:        -1,
				SHA256:      validSum,
			},
		},
	}
	if _, _, err := selectManifestFiles(negMF, validOpts, env, nil); err == nil {
		t.Fatalf("expected negative manifest size to be rejected")
	}

	oversizedTranscriptMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/claude/app/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/app/2026-04-01-x-a1b2c3d4.md",
				Size:        MaxTranscriptBytes + 1,
				SHA256:      validSum,
			},
		},
	}
	if _, _, err := selectManifestFiles(oversizedTranscriptMF, validOpts, env, nil); err == nil {
		t.Fatalf("expected transcript size > MaxTranscriptBytes to be rejected in selectManifestFiles")
	}

	oversizedIdxMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/INDEX.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistoryIndex,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/INDEX.md",
				Size:        MaxManifestBytes + 1,
				SHA256:      validSum,
			},
		},
	}
	if _, _, err := selectManifestFiles(oversizedIdxMF, validOpts, env, nil); err == nil {
		t.Fatalf("expected index size > MaxManifestBytes to be rejected in selectManifestFiles")
	}

	totalBytesFiles := make([]ManifestFile, 0, 260)
	for i := 0; i < 257; i++ {
		ap := fmt.Sprintf("history/claude/app/2026-04-01-s%d-a1b2c3d4.md", i)
		totalBytesFiles = append(totalBytesFiles, ManifestFile{
			ArchivePath: ap,
			FlowID:      FlowIDClaude,
			Category:    CategoryPortableHistory,
			OptInGroup:  OptInPortableHistory,
			TargetRel:   AppStatePlaceholder + "/" + ap,
			Size:        MaxTranscriptBytes,
			SHA256:      validSum,
		})
	}
	if _, _, err := selectManifestFiles(Manifest{Version: ManifestVersion, Files: totalBytesFiles}, validOpts, env, nil); err == nil {
		t.Fatalf("expected total portable-history bytes > MaxPortableHistoryTotalBytes to be rejected")
	}

	tooManyFiles := make([]ManifestFile, 0, MaxPortableHistoryEntries+1)
	for i := 0; i < MaxPortableHistoryEntries+1; i++ {
		ap := fmt.Sprintf("history/claude/app/2026-04-01-e%d-a1b2c3d4.md", i)
		tooManyFiles = append(tooManyFiles, ManifestFile{
			ArchivePath: ap,
			FlowID:      FlowIDClaude,
			Category:    CategoryPortableHistory,
			OptInGroup:  OptInPortableHistory,
			TargetRel:   AppStatePlaceholder + "/" + ap,
			Size:        10,
			SHA256:      validSum,
		})
	}
	if _, _, err := selectManifestFiles(Manifest{Version: ManifestVersion, Files: tooManyFiles}, validOpts, env, nil); err == nil {
		t.Fatalf("expected portable-history count > MaxPortableHistoryEntries to be rejected")
	}

	body := []byte("real content")
	mismatchPath := filepath.Join(t.TempDir(), "size-mismatch.sdlc-sync")
	mismatchMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/claude/app/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/app/2026-04-01-x-a1b2c3d4.md",
				Mode:        0600,
				Size:        int64(len(body)) + 5,
				SHA256:      sha256Bytes(body),
			},
		},
	}
	if _, err := CreateBundle(mismatchPath, pw, fastTestKDFParams(), mismatchMF, func(bw *BundleWriter) error {
		return bw.WriteBytes("history/claude/app/2026-04-01-x-a1b2c3d4.md", body, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(ctx, env, ImportOptions{
		BundlePath:   mismatchPath,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
	}); err == nil {
		t.Fatalf("expected Import to reject archive entry size != manifest size")
	}

	idxOnlyPath := filepath.Join(t.TempDir(), "idx-hash.sdlc-sync")
	idxData := []byte("# Bundled Index\n")
	idxMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/INDEX.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistoryIndex,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/INDEX.md",
				Mode:        0600,
				Size:        int64(len(idxData)),
				SHA256:      sha256Bytes([]byte("wrong")),
			},
		},
	}
	if _, err := CreateBundle(idxOnlyPath, pw, fastTestKDFParams(), idxMF, func(bw *BundleWriter) error {
		return bw.WriteBytes("history/INDEX.md", idxData, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(ctx, env, ImportOptions{
		BundlePath:   idxOnlyPath,
		Password:     pw,
		IncludeOptIn: []string{OptInPortableHistory},
	}); err == nil {
		t.Fatalf("expected Import to reject sha256 mismatch on history/INDEX.md even without staging")
	}

	over2MiB := bytes.Repeat([]byte("Z"), MaxTranscriptBytes+64)
	overPath := filepath.Join(t.TempDir(), "over-2mib.sdlc-sync")
	overMF := Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "history/claude/app/2026-04-01-big-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/app/2026-04-01-big-a1b2c3d4.md",
				Mode:        0600,
				Size:        int64(len(over2MiB)),
				SHA256:      sha256Bytes(over2MiB),
			},
		},
	}
	if _, err := CreateBundle(overPath, pw, fastTestKDFParams(), overMF, func(bw *BundleWriter) error {
		return bw.WriteBytes("history/claude/app/2026-04-01-big-a1b2c3d4.md", over2MiB, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	rOver, err := OpenBundle(overPath, pw)
	if err != nil {
		t.Fatalf("OpenBundle failed: %v", err)
	}
	defer rOver.Close()
	if _, err := rOver.Next(); err == nil {
		t.Fatalf("expected BundleReader.Next to reject history transcript > MaxTranscriptBytes")
	}
}

func TestHistoryIndexMarkdownEscapingAnchoredFrontmatterAndLinkEncoding(t *testing.T) {
	escaped := escapeMarkdownTableCell(`foo \| [Click](https://evil.test) <script>a</script>` + "\nbar")
	if !strings.Contains(escaped, `\\\|`) {
		t.Fatalf("backslash must be escaped before pipe, got %q", escaped)
	}
	if !strings.Contains(escaped, `\[Click\]`) {
		t.Fatalf("brackets must be escaped, got %q", escaped)
	}
	if !strings.Contains(escaped, `\<script\>a\</script\>`) {
		t.Fatalf("angle brackets must be escaped, got %q", escaped)
	}
	if strings.Contains(escaped, "\n") {
		t.Fatalf("newlines must be collapsed, got %q", escaped)
	}

	dir := t.TempDir()
	hDir := filepath.Join(dir, "history")
	pDir := filepath.Join(hDir, "antigravity", "real-proj")
	if err := os.MkdirAll(pDir, 0700); err != nil {
		t.Fatal(err)
	}

	longTitle := strings.Repeat("T", 260)
	var fmBuf bytes.Buffer
	enc := yaml.NewEncoder(&fmBuf)
	_ = enc.Encode(transcriptFrontmatter{
		Harness:        FlowIDClaude,
		ConversationID: "spoof-1",
		Project:        "spoofed-proj",
		Title:          longTitle,
		UpdatedAt:      time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
	})
	_ = enc.Close()
	manualName := "my (note) | 1.md"
	if err := os.WriteFile(filepath.Join(pDir, manualName), []byte("---\n"+fmBuf.String()+"---\n\n# Body\n"), 0600); err != nil {
		t.Fatal(err)
	}

	idxBytes, count, err := RebuildHistoryIndex(hDir)
	if err != nil {
		t.Fatalf("RebuildHistoryIndex failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 entry, got %d", count)
	}
	s := string(idxBytes)
	if strings.Contains(s, "spoofed-proj") {
		t.Fatalf("frontmatter project must not override directory project:\n%s", s)
	}
	if !strings.Contains(s, "| antigravity | real-proj |") {
		t.Fatalf("expected harness/project anchored to directory path:\n%s", s)
	}
	if strings.Contains(s, strings.Repeat("T", 201)) {
		t.Fatalf("title must be capped at 200 runes:\n%s", s)
	}
	if !strings.Contains(s, "(antigravity/real-proj/my%20%28note%29%20%7C%201.md)") {
		t.Fatalf("expected percent-encoded markdown link target:\n%s", s)
	}
}

func TestPortableHistoryExtractorProjectFilterAndBoundedBuffering(t *testing.T) {
	env := testEnvForTempHome(t)
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		CREATE TABLE conversations_fts (conversation_id TEXT, chunk_index TEXT, content TEXT);
		INSERT INTO conversation_summaries VALUES
			('keep-1', 'Keep Huge', 'Summary', 'file:///work/keep-proj', '2026-04-01T00:00:00Z'),
			('skip-1', 'Skip Me', 'Summary', 'file:///work/skip-proj', '2026-04-01T00:00:00Z');
	`)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	bigChunk := strings.Repeat("A", 512*1024)
	for i := 0; i < 6; i++ {
		if _, err := db.Exec(`INSERT INTO conversations_fts VALUES ('keep-1', ?, ?)`, i, bigChunk); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
	}
	_ = db.Close()

	skipBrain := filepath.Join(agDir, "brain", "skip-1")
	if err := os.MkdirAll(skipBrain, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skipBrain, "task.md"), []byte("should not be loaded"), 0644); err != nil {
		t.Fatal(err)
	}

	agRecs, _, err := extractAntigravityPortableHistory(env, []string{"keep-*"}, nil)
	if err != nil {
		t.Fatalf("extractAntigravityPortableHistory failed: %v", err)
	}
	if len(agRecs) != 1 || agRecs[0].Project != "keep-proj" {
		t.Fatalf("expected only keep-proj extracted, got %+v", agRecs)
	}
	if len(agRecs[0].Transcript) > maxExtractedTextBytes {
		t.Fatalf("expected bounded Antigravity FTS transcript <= %d, got %d", maxExtractedTextBytes, len(agRecs[0].Transcript))
	}
	mdBytes, truncated, err := renderTranscriptMarkdown(agRecs[0])
	if err != nil || !truncated || len(mdBytes) > MaxTranscriptBytes {
		t.Fatalf("expected truncated markdown <= MaxTranscriptBytes, truncated=%v len=%d err=%v", truncated, len(mdBytes), err)
	}

	clDir := filepath.Join(env.HomeDir, ".claude", "projects", "-work-keep-cl")
	if err := os.MkdirAll(clDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnText := strings.Repeat("B", 512*1024)
	var clKeepBuf bytes.Buffer
	for i := 0; i < 6; i++ {
		clKeepBuf.WriteString(`{"type":"user","sessionId":"cl-keep","cwd":"/work/keep-cl","timestamp":"2026-04-01T00:00:00Z","message":{"role":"user","content":"` + turnText + `"}}` + "\n")
	}
	if err := os.WriteFile(filepath.Join(clDir, "keep.jsonl"), clKeepBuf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clDir, "skip.jsonl"), []byte(`{"type":"user","sessionId":"cl-skip","cwd":"/work/skip-cl","timestamp":"2026-04-01T00:00:00Z","message":{"role":"user","content":"ignored"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	clRecs, _, err := extractClaudePortableHistory(env, []string{"keep-*"}, nil)
	if err != nil {
		t.Fatalf("extractClaudePortableHistory failed: %v", err)
	}
	if len(clRecs) != 1 || clRecs[0].Project != "keep-cl" {
		t.Fatalf("expected only keep-cl extracted, got %+v", clRecs)
	}
	totalTurnBytes := 0
	for _, tr := range clRecs[0].Turns {
		totalTurnBytes += len(tr.Text)
	}
	if totalTurnBytes > maxExtractedTextBytes {
		t.Fatalf("expected bounded Claude turn buffer <= %d, got %d", maxExtractedTextBytes, totalTurnBytes)
	}
	clMD, clTrunc, err := renderTranscriptMarkdown(clRecs[0])
	if err != nil || !clTrunc || len(clMD) > MaxTranscriptBytes {
		t.Fatalf("expected truncated Claude markdown <= MaxTranscriptBytes, truncated=%v len=%d err=%v", clTrunc, len(clMD), err)
	}
}

func TestPreviewImportReconcilesManifestFilesAndRejectsInvalidHistoryProjects(t *testing.T) {
	pw := []byte("preview-reconcile-pass")
	body := []byte("# Transcript\n")
	sum := sha256Bytes(body)

	hiddenPath := filepath.Join(t.TempDir(), "hidden-history.sdlc-sync")
	hiddenMF := Manifest{
		Version: ManifestVersion,
		Flows: []ManifestFlow{
			{ID: FlowIDClaude, Name: "Claude Code (~/.claude)", Builtin: true, FileCount: 0, OptInGroups: nil},
		},
		Files: []ManifestFile{
			{
				ArchivePath: "history/claude/hidden-proj/2026-04-01-x-a1b2c3d4.md",
				FlowID:      FlowIDClaude,
				Category:    CategoryPortableHistory,
				OptInGroup:  OptInPortableHistory,
				TargetRel:   AppStatePlaceholder + "/history/claude/hidden-proj/2026-04-01-x-a1b2c3d4.md",
				Mode:        0600,
				Size:        int64(len(body)),
				SHA256:      sum,
			},
		},
		PortableHistory: nil,
	}
	if _, err := CreateBundle(hiddenPath, pw, fastTestKDFParams(), hiddenMF, func(bw *BundleWriter) error {
		return bw.WriteBytes("history/claude/hidden-proj/2026-04-01-x-a1b2c3d4.md", body, 0600)
	}); err != nil {
		t.Fatal(err)
	}

	prev, err := PreviewImport(hiddenPath, pw)
	if err != nil {
		t.Fatalf("PreviewImport on reconciled hidden history failed: %v", err)
	}
	if prev.PortableHistory == nil || prev.PortableHistory.TranscriptCount != 1 || len(prev.PortableHistory.Projects) != 1 || prev.PortableHistory.Projects[0].Name != "hidden-proj" {
		t.Fatalf("expected PreviewImport to reconcile hidden portable-history from mf.Files, got %+v", prev.PortableHistory)
	}
	foundOptIn := false
	for _, fl := range prev.Flows {
		if fl.ID == FlowIDClaude {
			for _, g := range fl.OptInGroups {
				if g == OptInPortableHistory {
					foundOptIn = true
				}
			}
		}
	}
	if !foundOptIn {
		t.Fatalf("expected PreviewImport to reconcile portable-history into flow OptInGroups: %+v", prev.Flows)
	}

	for _, badProj := range []string{"*", "[bad", "\x1b[31mred", "../escape"} {
		badPath := filepath.Join(t.TempDir(), "bad-proj.sdlc-sync")
		badMF := Manifest{
			Version: ManifestVersion,
			PortableHistory: &PortableHistoryManifest{
				Projects:        []PortableHistoryProjectInfo{{Name: badProj, TranscriptCount: 1}},
				TranscriptCount: 1,
			},
		}
		if _, err := CreateBundle(badPath, pw, fastTestKDFParams(), badMF, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := PreviewImport(badPath, pw); err == nil {
			t.Fatalf("expected PreviewImport to reject invalid/glob/ANSI project name %q", badProj)
		}
	}
}

func TestClaudeEncodedHomePrefixStrippingAndCaseInsensitiveWorkspaceRedaction(t *testing.T) {
	if got := resolveClaudeProjectSlug("", "-Users-alice-Documents-dev-myapp", "/Users/alice", "darwin"); got != "documents-dev-myapp" {
		t.Fatalf("expected stripped home prefix slug, got %q", got)
	}
	if got := resolveClaudeProjectSlug("", "-USERS-ALICE-code-api", "/Users/alice", "darwin"); got != "code-api" {
		t.Fatalf("expected case-insensitive darwin stripped home prefix slug, got %q", got)
	}
	if got := resolveClaudeProjectSlug("", "-Users-alice", "/Users/alice", "darwin"); got != "general" {
		t.Fatalf("expected empty remainder after home strip to fallback to general, got %q", got)
	}
	if got := resolveClaudeProjectSlug("", "C--Users-Alice-work-repo", `C:\Users\alice`, "windows"); got != "work-repo" {
		t.Fatalf("expected windows stripped home prefix slug, got %q", got)
	}
	if got := resolveClaudeProjectSlug("", "-Users-alice2-work-repo", "/Users/alice", "darwin"); got != "users-alice2-work-repo" {
		t.Fatalf("must not strip partial username match, got %q", got)
	}

	if got := normalizeWorkspaceHome("/users/alice/code/MyApp", "/Users/Alice", "darwin"); got != HomePlaceholder+"/code/MyApp" {
		t.Fatalf("darwin case-variant workspace redaction failed: got %q", got)
	}
	if got := normalizeWorkspaceHome("c:/users/alice/win-repo", `C:\Users\Alice`, "windows"); got != HomePlaceholder+"/win-repo" {
		t.Fatalf("windows case-variant workspace redaction failed: got %q", got)
	}
	if got := normalizeWorkspaceHome("/users/alice/code/MyApp", "/Users/Alice", "linux"); got != "/users/alice/code/MyApp" {
		t.Fatalf("linux workspace redaction must remain case-sensitive: got %q", got)
	}
}

func TestParseFlexibleTimestampEpochsSpecialFloatsYearCapAndTitleCap(t *testing.T) {
	for _, bad := range []string{"NaN", "+Inf", "-Inf", "Inf", "1e308", "1e20", "10000-01-01T00:00:00Z", "99999-01-01T00:00:00Z"} {
		if ts, ok := parseFlexibleTimestamp(bad); ok {
			t.Fatalf("expected %q rejected, got %v", bad, ts)
		}
	}
	if _, ok := claudeRecordTimestamp(math.NaN()); ok {
		t.Fatalf("expected NaN float rejected")
	}
	if _, ok := claudeRecordTimestamp(math.Inf(1)); ok {
		t.Fatalf("expected +Inf float rejected")
	}

	epochCases := []string{
		"1712000000",
		"1712000000.5",
		"1712000000000",
		"1712000000000000",
		"1712000000000000000",
	}
	for _, raw := range epochCases {
		ts, ok := parseFlexibleTimestamp(raw)
		if !ok || ts.Format("2006-01-02") != "2024-04-01" {
			t.Fatalf("parseFlexibleTimestamp(%q) = (%v, %v), want 2024-04-01", raw, ts, ok)
		}
	}

	mdBytes, _, err := renderTranscriptMarkdown(portableHistoryRecord{
		Harness:        FlowIDClaude,
		ConversationID: "year-cap",
		Project:        "proj",
		Title:          strings.Repeat("X", 250),
		UpdatedAt:      time.Date(12000, 1, 1, 0, 0, 0, 0, time.UTC),
		Transcript:     "body",
	})
	if err != nil {
		t.Fatalf("renderTranscriptMarkdown failed: %v", err)
	}
	fm, ok := parseFrontmatterPrefix(mdBytes)
	if !ok {
		t.Fatalf("frontmatter parse failed")
	}
	if len([]rune(fm.Title)) != MaxHistoryTitleRunes {
		t.Fatalf("expected title capped to %d runes, got %d", MaxHistoryTitleRunes, len([]rune(fm.Title)))
	}
	if !strings.HasPrefix(fm.UpdatedAt, "1970-01-01") {
		t.Fatalf("expected year>9999 fallback to epoch, got %q", fm.UpdatedAt)
	}
}

func TestClaudeDiscoveryIsMetaOrderingAndOversizedFirstLineCWD(t *testing.T) {
	env := testEnvForTempHome(t)
	projDir := filepath.Join(env.HomeDir, ".claude", "projects", "-Users-dev-fallback")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}

	var metaBuf bytes.Buffer
	metaLine := `{"type":"user","sessionId":"meta-heavy","cwd":"/work/meta-proj","isMeta":true,"message":{"role":"user","content":"` + strings.Repeat("m", 1024) + `"}}` + "\n"
	for i := 0; i < 40; i++ {
		metaBuf.WriteString(metaLine)
	}
	metaBuf.WriteString(`{"type":"user","sessionId":"meta-heavy","cwd":"/work/meta-proj","message":{"role":"user","content":"real turn after 32KiB"}}` + "\n")
	if err := os.WriteFile(filepath.Join(projDir, "meta-heavy.jsonl"), metaBuf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}

	var sideBuf bytes.Buffer
	sideLine := `{"type":"user","sessionId":"side-only","cwd":"/work/side-proj","isSidechain":true,"message":{"role":"user","content":"` + strings.Repeat("s", 1024) + `"}}` + "\n"
	for i := 0; i < 40; i++ {
		sideBuf.WriteString(sideLine)
	}
	if err := os.WriteFile(filepath.Join(projDir, "side-only.jsonl"), sideBuf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}

	bigFirstLine := `{"type":"user","sessionId":"big-first","message":{"role":"user","content":"` + strings.Repeat("z", 40*1024) + `"},"cwd":"/work/giant-first-line"}` + "\n"
	if err := os.WriteFile(filepath.Join(projDir, "big-first.jsonl"), []byte(bigFirstLine), 0644); err != nil {
		t.Fatal(err)
	}

	projs, count, _, err := discoverClaudePortableHistory(env)
	if err != nil {
		t.Fatalf("discoverClaudePortableHistory failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 discovered sessions (meta-heavy + big-first, skipping side-only), got %d (%+v)", count, projs)
	}
	foundMeta := false
	foundGiant := false
	for _, p := range projs {
		if p.Name == "meta-proj" {
			foundMeta = true
		}
		if p.Name == "giant-first-line" {
			foundGiant = true
		}
	}
	if !foundMeta || !foundGiant {
		t.Fatalf("expected meta-proj and giant-first-line discovered, got %+v", projs)
	}
}

func TestAntigravityFTSFallbackResetErrorPropagationAndNonEmptyIDsOnly(t *testing.T) {
	env := testEnvForTempHome(t)
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		INSERT INTO conversation_summaries VALUES
			('ws-only', 'WS Only', '', 'file:///work/ws-proj', '2026-04-01T00:00:00Z'),
			('real-fts', 'Real', '', 'file:///work/real-proj', '2026-04-01T00:00:00Z');
		CREATE TABLE conversations_fts (conversation_id TEXT, chunk_index TEXT, content TEXT);
		INSERT INTO conversations_fts VALUES
			('ws-only', '0', '   ' || char(9) || char(10)),
			('real-fts', '0', 'Actual body');
	`)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	_ = db.Close()

	projs, count, _, err := discoverAntigravityPortableHistory(env)
	if err != nil {
		t.Fatalf("discoverAntigravityPortableHistory failed: %v", err)
	}
	if count != 1 || len(projs) != 1 || projs[0].Name != "real-proj" {
		t.Fatalf("expected whitespace-only FTS row ignored in discovery, got count=%d projs=%+v", count, projs)
	}

	errEnv := testEnvForTempHome(t)
	errAgDir := filepath.Join(errEnv.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(errAgDir, 0755); err != nil {
		t.Fatal(err)
	}
	errDBPath := filepath.Join(errAgDir, "conversation_summaries.db")
	errDB, err := sql.Open("sqlite", errDBPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = errDB.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		INSERT INTO conversation_summaries VALUES ('c1', 'Has Summary', 'Summary body', 'file:///work/sum-proj', '2026-04-01T00:00:00Z');
		CREATE VIRTUAL TABLE conversations_fts USING fts5(conversation_id, content, content='missing_external_table');
	`)
	if err != nil {
		_ = errDB.Close()
		t.Fatal(err)
	}
	_ = errDB.Close()

	if _, _, _, dErr := discoverAntigravityPortableHistory(errEnv); dErr == nil {
		t.Fatalf("expected discovery error when conversations_fts query fails without shadow fallback")
	}
	recs, warnings, eErr := extractAntigravityPortableHistory(errEnv, nil, nil)
	if eErr != nil {
		t.Fatalf("extractAntigravityPortableHistory should still export summaries on FTS error, got %v", eErr)
	}
	if len(recs) != 1 || len(warnings) == 0 {
		t.Fatalf("expected 1 summary record and FTS warning, got recs=%d warnings=%v", len(recs), warnings)
	}

	fbEnv := testEnvForTempHome(t)
	fbAgDir := filepath.Join(fbEnv.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(fbAgDir, 0755); err != nil {
		t.Fatal(err)
	}
	fbDB, err := sql.Open("sqlite", filepath.Join(fbAgDir, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = fbDB.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		INSERT INTO conversation_summaries VALUES ('c-fb2', 'Shadow FB', '', 'file:///work/fb2-proj', '2026-04-01T00:00:00Z');
		CREATE VIRTUAL TABLE conversations_fts USING fts5(conversation_id, content, content='missing_external_table');
		CREATE TABLE conversations_fts_content (id INTEGER PRIMARY KEY, c0 TEXT, c1 TEXT);
		INSERT INTO conversations_fts_content VALUES (1, 'c-fb2', 'FALLBACK_SHADOW_TEXT');
	`)
	_ = fbDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	fbRecs, fbWarns, fbErr := extractAntigravityPortableHistory(fbEnv, nil, nil)
	if fbErr != nil || len(fbWarns) != 0 || len(fbRecs) != 1 || !strings.Contains(fbRecs[0].Transcript, "FALLBACK_SHADOW_TEXT") {
		t.Fatalf("expected clean fallback to conversations_fts_content, recs=%+v warns=%v err=%v", fbRecs, fbWarns, fbErr)
	}
}

func TestSanitizeHistorySlugPostSliceWindowsReserved(t *testing.T) {
	cases := []struct {
		raw    string
		maxLen int
	}{
		{"con-extra", 4},
		{"lpt1.extra", 5},
		{"aux..abc", 4},
		{"nul-12345", 4},
	}
	for _, tc := range cases {
		got := sanitizeHistorySlug(tc.raw, tc.maxLen, "general")
		if isWindowsReservedName(got) {
			t.Fatalf("sanitizeHistorySlug(%q, %d) produced Windows reserved name %q", tc.raw, tc.maxLen, got)
		}
		if len(got) > tc.maxLen {
			t.Fatalf("sanitizeHistorySlug(%q, %d) = %q exceeded maxLen", tc.raw, tc.maxLen, got)
		}
	}
}

func TestAntigravitySafeSegmentAndBrainArtifactSymlinkChain(t *testing.T) {
	for _, bad := range []string{"foo:bar", "CON", "nul.txt", "COM1", "a/b", ".."} {
		if isSafeSingleSegment(bad) {
			t.Fatalf("expected isSafeSingleSegment(%q) == false", bad)
		}
	}
	if !isSafeSingleSegment("conv-123") {
		t.Fatalf("expected conv-123 to be safe single segment")
	}

	dir := t.TempDir()
	if err := copyRegularFileToTemp(dir, filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatalf("expected copyRegularFileToTemp to reject directory")
	}

	if runtime.GOOS != "windows" {
		brainRoot := filepath.Join(dir, "brain")
		convDir := filepath.Join(brainRoot, "conv-sym")
		if err := os.MkdirAll(convDir, 0755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(dir, "outside.md")
		_ = os.WriteFile(outside, []byte("secret"), 0600)
		_ = os.Symlink(outside, filepath.Join(convDir, "task.md"))
		if hasAntigravityBrainArtifacts(brainRoot, "conv-sym") {
			t.Fatalf("hasAntigravityBrainArtifacts must reject symlinked artifact")
		}
	}
}

func TestExportHistoryFilterWarningOnlyWhenOptInDisabled(t *testing.T) {
	ctx := context.Background()
	env := testEnvForTempHome(t)
	mustWriteTestFile(t, filepath.Join(env.FlowsDir(), "myflow.yaml"), "version: 1\nid: myflow\nname: MyFlow\nroot: \"~/.myflow\"\ninclude: [\"a.txt\"]\n", 0600)
	mustWriteTestFile(t, filepath.Join(env.HomeDir, ".myflow", "a.txt"), "hello", 0644)

	res, err := Export(ctx, env, ExportOptions{
		Flows:           []string{FlowIDCustomFlows},
		IncludeOptIn:    []string{OptInPortableHistory},
		HistoryProjects: []string{"my-app"},
		DryRun:          true,
	})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "portable-history opt-in is not enabled") {
			t.Fatalf("must not emit opt-in disabled warning when portable-history is selected: %v", res.Warnings)
		}
	}
}
