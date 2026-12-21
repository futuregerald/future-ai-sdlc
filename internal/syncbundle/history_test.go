package syncbundle

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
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

	recs, warnings, err := extractAntigravityPortableHistory(env)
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

		walRecs, _, err := extractAntigravityPortableHistory(walEnv)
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

	recs, _, err := extractAntigravityPortableHistory(env)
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

	recs, _, err := extractClaudePortableHistory(env)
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
