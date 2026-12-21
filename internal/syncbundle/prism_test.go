package syncbundle

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	sqlite "modernc.org/sqlite"
)

var (
	libsqlTestDriverOnce sync.Once
	libsqlTestDriverName = "sqlite-libsql-udf-test"
)

func registerLibsqlTestDriver() {
	libsqlTestDriverOnce.Do(func() {
		var drv sqlite.Driver
		drv.MustRegisterDeterministicScalarFunction(
			"libsql_vector_idx",
			1,
			func(ctx *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				if len(args) == 0 {
					return nil, nil
				}
				return args[0], nil
			},
		)
		sql.Register(libsqlTestDriverName, &drv)
	})
}

func seedFullPrismDB(t *testing.T, prismDir string, env platform.Env) {
	t.Helper()
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(prismDir, "data.db")
	db, err := sql.Open("sqlite", sqliteFileURI(dbPath, "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(prismFullSchemaDDL); err != nil {
		t.Fatal(err)
	}

	rawEmb := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	sdmBlob := []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x00, 0x42}
	hdcBlob := []byte{0x10, 0x20, 0x30, 0x40}

	stmts := []struct {
		q    string
		args []any
	}{
		{
			`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary, decisions, keywords, embedding, embedding_compressed, embedding_format, embedding_turbo_radius, importance, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"led-a1", "proj-a", "conv-1", "u1", "global", "alpha auth refactor", `["use argon2id"]`, `["argon2","crypto"]`, rawEmb, "YWJjZA==", "turbo4", 1.25, 5, "2026-01-01T10:00:00Z"},
		},
		{
			`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary, decisions, keywords, embedding_compressed, embedding_format, importance, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"led-a2", "proj-a", "conv-2", "u1", "global", "alpha follow up", `["add tests"]`, `["testing"]`, "ZWZnaA==", "turbo4", 3, "2026-01-02T10:00:00Z"},
		},
		{
			`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary, decisions, keywords, importance, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"led-b1", "proj-b", "conv-3", "u1", "global", "beta private memory", `[]`, `["beta"]`, 2, "2026-01-03T10:00:00Z"},
		},
		{
			`INSERT INTO session_handoffs (id, project, user_id, role, last_summary, version, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"ho-a1", "proj-a", "u1", "global", "handoff alpha v2", 2, "2026-01-05T12:00:00Z"},
		},
		{
			`INSERT INTO session_handoffs (id, project, user_id, role, last_summary, version, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"ho-b1", "proj-b", "u1", "global", "handoff beta v1", 1, "2026-01-05T12:00:00Z"},
		},
		{
			`INSERT INTO session_handoffs_history (id, project, user_id, version, snapshot, branch) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{"hist-a1", "proj-a", "u1", 1, `{"v":1}`, "main"},
		},
		{
			`INSERT INTO semantic_knowledge (id, project, user_id, concept, description, confidence, instances) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"sk-a1", "proj-a", "u1", "cgo", "keep CGO_ENABLED=0", 0.95, 2},
		},
		{
			`INSERT INTO sdm_state (project, counters, address_version) VALUES (?, ?, ?)`,
			[]any{"proj-a", sdmBlob, 2},
		},
		{
			`INSERT INTO agent_registry (id, project, user_id, role, agent_name, status, last_heartbeat) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"ag-a1", "proj-a", "u1", "impl", "impl-bot", "active", "2026-01-05T11:00:00Z"},
		},
		{
			`INSERT INTO dark_factory_pipelines (id, project, user_id, status, current_step, iteration, started_at, updated_at, spec) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"pipe-a1", "proj-a", "u1", "running", "verify", 2, "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "spec-a"},
		},
		{
			`INSERT INTO verification_harnesses (rubric_hash, project, conversation_id, created_at, min_pass_rate, tests, user_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"rubric-shared", "proj-b", "conv-shared", "2026-01-01T00:00:00Z", 0.9, `["t1"]`, "u1"},
		},
		{
			`INSERT INTO verification_runs (id, rubric_hash, project, conversation_id, run_at, passed, pass_rate, critical_failures, coverage_score, result_json, gate_action, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"run-a1", "rubric-shared", "proj-a", "conv-1", "2026-01-02T00:00:00Z", 1, 1.0, 0, 0.9, `{}`, "allow", "u1"},
		},
		{
			`INSERT INTO memory_links (source_id, target_id, link_type, strength) VALUES (?, ?, ?, ?)`,
			[]any{"led-a1", "led-a2", "related_to", 0.8},
		},
		{
			`INSERT INTO memory_links (source_id, target_id, link_type, strength) VALUES (?, ?, ?, ?)`,
			[]any{"led-a1", "led-b1", "related_to", 0.5},
		},
		{
			`INSERT INTO memory_access_log (entry_id, accessed_at, context_hash) VALUES (?, ?, ?)`,
			[]any{"led-a1", "2026-01-02T09:00:00Z", "ctx-1"},
		},
		{
			`INSERT INTO memory_access_log (entry_id, accessed_at, context_hash) VALUES (?, ?, ?)`,
			[]any{"led-b1", "2026-01-02T09:00:00Z", "ctx-2"},
		},
		{
			`INSERT INTO hdc_dictionary (concept_name, vector, prng_version) VALUES (?, ?, ?)`,
			[]any{"concept-alpha", hdcBlob, 1},
		},
	}

	for _, s := range stmts {
		if _, err := db.Exec(s.q, s.args...); err != nil {
			t.Fatalf("seed query failed (%s): %v", s.q, err)
		}
	}

	cfgPath := filepath.Join(prismDir, "prism-config.db")
	cfgDB, err := sql.Open("sqlite", sqliteFileURI(cfgPath, "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	defer cfgDB.Close()
	if _, err := cfgDB.Exec(`CREATE TABLE system_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if _, err := cfgDB.Exec(`INSERT INTO system_settings (key, value) VALUES (?, ?), (?, ?)`,
		"workspace_path", filepath.Join(env.HomeDir, "work"),
		"theme", "dark",
	); err != nil {
		t.Fatal(err)
	}

	mustWriteTestFile(t, filepath.Join(prismDir, "media", "proj-a", "shot.png"), "PNGDATA", 0644)
	mustWriteTestFile(t, filepath.Join(prismDir, "media", "proj-b", "other.png"), "OTHER", 0644)
	mustWriteTestFile(t, filepath.Join(prismDir, "media", "media-only", "pic.png"), "MEDIAONLY", 0644)
}

func TestPrismPortableRoundTripFreshAndIdempotent(t *testing.T) {
	srcEnv := testEnvForTempHome(t)
	srcPrism := filepath.Join(srcEnv.HomeDir, ".prism-mcp")
	seedFullPrismDB(t, srcPrism, srcEnv)

	discovered, err := DiscoverPrismProjects(srcPrism)
	if err != nil {
		t.Fatalf("DiscoverPrismProjects failed: %v", err)
	}
	if len(discovered) != 3 {
		t.Fatalf("expected 3 discovered projects (media-only, proj-a, proj-b), got %+v", discovered)
	}

	dump, mediaRels, err := ExportPrismPortable(srcPrism, []string{"proj-a"}, srcEnv)
	if err != nil {
		t.Fatalf("ExportPrismPortable failed: %v", err)
	}
	if len(dump.SessionLedger) != 2 {
		t.Fatalf("expected 2 ledger rows for proj-a, got %d", len(dump.SessionLedger))
	}
	if len(dump.MemoryLinks) != 1 || dump.MemoryLinks[0].TargetID != "led-a2" {
		t.Fatalf("expected only intra-proj-a memory link, got %+v", dump.MemoryLinks)
	}
	if len(dump.MemoryAccessLog) != 1 || dump.MemoryAccessLog[0].EntryID != "led-a1" {
		t.Fatalf("expected only proj-a access log, got %+v", dump.MemoryAccessLog)
	}
	if len(dump.VerificationHarnesses) != 1 || dump.VerificationHarnesses[0].RubricHash != "rubric-shared" {
		t.Fatalf("expected cross-project referenced verification harness, got %+v", dump.VerificationHarnesses)
	}
	if len(mediaRels) != 1 || mediaRels[0] != "proj-a/shot.png" {
		t.Fatalf("expected only proj-a media, got %v", mediaRels)
	}

	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	stats, err := ImportPrismPortable(dstPrism, dump, nil, ConflictOverwrite, dstEnv)
	if err != nil {
		t.Fatalf("ImportPrismPortable failed: %v", err)
	}
	if stats.LedgerImported != 2 || stats.HarnessesImported != 1 || stats.RunsImported != 1 || stats.LinksImported != 1 || stats.AccessLogsImported != 1 {
		t.Fatalf("unexpected import stats: %+v", stats)
	}

	stats2, err := ImportPrismPortable(dstPrism, dump, nil, ConflictMerge, dstEnv)
	if err != nil {
		t.Fatalf("second ImportPrismPortable failed: %v", err)
	}
	if stats2.AccessLogsImported != 0 {
		t.Fatalf("expected 0 duplicate access logs on re-import, got %d", stats2.AccessLogsImported)
	}

	db, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var ftsID string
	if err := db.QueryRow(`SELECT l.id FROM ledger_fts f JOIN session_ledger l ON l.rowid = f.rowid WHERE ledger_fts MATCH 'argon2'`).Scan(&ftsID); err != nil {
		t.Fatalf("FTS5 query failed on imported DB: %v", err)
	}
	if ftsID != "led-a1" {
		t.Fatalf("FTS5 returned %q, want led-a1", ftsID)
	}

	var embComp string
	var embRaw []byte
	if err := db.QueryRow(`SELECT embedding_compressed, embedding FROM session_ledger WHERE id = 'led-a1'`).Scan(&embComp, &embRaw); err != nil {
		t.Fatal(err)
	}
	if embComp != "YWJjZA==" || len(embRaw) != 0 {
		t.Fatalf("unexpected embedding columns: comp=%q raw=%v", embComp, embRaw)
	}

	var sdmBytes []byte
	if err := db.QueryRow(`SELECT counters FROM sdm_state WHERE project = 'proj-a'`).Scan(&sdmBytes); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sdmBytes, []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x00, 0x42}) {
		t.Fatalf("sdm_state counters mismatch: %x", sdmBytes)
	}

	var hdcBytes []byte
	if err := db.QueryRow(`SELECT vector FROM hdc_dictionary WHERE concept_name = 'concept-alpha'`).Scan(&hdcBytes); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(hdcBytes, []byte{0x10, 0x20, 0x30, 0x40}) {
		t.Fatalf("hdc_dictionary vector mismatch: %x", hdcBytes)
	}

	var alCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM memory_access_log`).Scan(&alCount); err != nil {
		t.Fatal(err)
	}
	if alCount != 1 {
		t.Fatalf("expected 1 memory_access_log row after double import, got %d", alCount)
	}

	cfgDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "prism-config.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer cfgDB.Close()
	var wsPath string
	if err := cfgDB.QueryRow(`SELECT value FROM system_settings WHERE key = 'workspace_path'`).Scan(&wsPath); err != nil {
		t.Fatal(err)
	}
	wantWS := filepath.ToSlash(filepath.Join(dstEnv.HomeDir, "work"))
	if filepath.ToSlash(wsPath) != wantWS {
		t.Fatalf("expanded prism-config workspace_path = %q, want %q", wsPath, wantWS)
	}
}

func TestPrismMergeIntoPopulatedAndConflictResolution(t *testing.T) {
	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	seedFullPrismDB(t, dstPrism, dstEnv)

	oldTS := "2026-01-04T00:00:00Z"
	newTS := "2026-01-06T00:00:00Z"
	oldSummary := "older incoming handoff"
	newSummary := "newer incoming handoff"
	oldStatus := "idle"
	newStatus := "completed"
	oldHB := "2026-01-04T00:00:00Z"
	newHB := "2026-01-06T00:00:00Z"

	incomingOlder := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-a"},
		SessionHandoffs: []PrismHandoffRow{
			{
				ID:          "ho-different-pk",
				Project:     "proj-a",
				UserID:      "u1",
				Role:        "global",
				LastSummary: &oldSummary,
				Version:     1,
				UpdatedAt:   &oldTS,
			},
		},
		AgentRegistry: []PrismAgentRegistryRow{
			{
				ID:            "ag-different-pk",
				Project:       "proj-a",
				UserID:        "u1",
				Role:          "impl",
				Status:        oldStatus,
				LastHeartbeat: &oldHB,
			},
		},
	}

	if _, err := ImportPrismPortable(dstPrism, incomingOlder, nil, ConflictSkip, dstEnv); err != nil {
		t.Fatalf("skip import failed: %v", err)
	}
	if _, err := ImportPrismPortable(dstPrism, incomingOlder, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("merge older import failed: %v", err)
	}

	db, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var sum, st string
	if err := db.QueryRow(`SELECT last_summary FROM session_handoffs WHERE project='proj-a' AND user_id='u1' AND role='global'`).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	if sum != "handoff alpha v2" {
		t.Fatalf("merge should have kept newer existing handoff, got %q", sum)
	}
	if err := db.QueryRow(`SELECT status FROM agent_registry WHERE project='proj-a' AND user_id='u1' AND role='impl'`).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if st != "active" {
		t.Fatalf("merge should have kept newer existing agent, got %q", st)
	}

	var betaCnt int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_ledger WHERE project='proj-b'`).Scan(&betaCnt); err != nil {
		t.Fatal(err)
	}
	if betaCnt != 1 {
		t.Fatalf("unrelated proj-b touched: count=%d", betaCnt)
	}
	_ = db.Close()

	incomingNewer := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-a"},
		SessionHandoffs: []PrismHandoffRow{
			{
				ID:          "ho-different-pk-2",
				Project:     "proj-a",
				UserID:      "u1",
				Role:        "global",
				LastSummary: &newSummary,
				Version:     3,
				UpdatedAt:   &newTS,
			},
		},
		AgentRegistry: []PrismAgentRegistryRow{
			{
				ID:            "ag-different-pk-2",
				Project:       "proj-a",
				UserID:        "u1",
				Role:          "impl",
				Status:        newStatus,
				LastHeartbeat: &newHB,
			},
		},
	}
	if _, err := ImportPrismPortable(dstPrism, incomingNewer, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("merge newer import failed: %v", err)
	}

	db2, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	if err := db2.QueryRow(`SELECT last_summary FROM session_handoffs WHERE project='proj-a' AND user_id='u1' AND role='global'`).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	if sum != newSummary {
		t.Fatalf("merge should have updated to newer handoff, got %q", sum)
	}
	if err := db2.QueryRow(`SELECT status FROM agent_registry WHERE project='proj-a' AND user_id='u1' AND role='impl'`).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if st != newStatus {
		t.Fatalf("merge should have updated to newer agent status, got %q", st)
	}
}

func TestPrismLibsqlVectorExpressionIndexDropPreservesEmbeddings(t *testing.T) {
	registerLibsqlTestDriver()

	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	if err := os.MkdirAll(dstPrism, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dstPrism, "data.db")

	setupDB, err := sql.Open(libsqlTestDriverName, sqliteFileURI(dbPath, "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setupDB.Exec(prismFullSchemaDDL); err != nil {
		t.Fatal(err)
	}
	if _, err := setupDB.Exec(`CREATE INDEX idx_ledger_embedding ON session_ledger(libsql_vector_idx(embedding))`); err != nil {
		t.Fatalf("creating expression index failed: %v", err)
	}
	if _, err := setupDB.Exec(`CREATE TABLE idx_ledger_embedding_shadow (id INTEGER PRIMARY KEY, data BLOB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := setupDB.Exec(`CREATE TABLE libsql_vector_meta_shadow (name TEXT PRIMARY KEY, metadata BLOB)`); err != nil {
		t.Fatal(err)
	}
	nativeEmb := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0x11, 0x22, 0x33, 0x44}
	if _, err := setupDB.Exec(
		`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary, embedding) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"existing-1", "proj-a", "c1", "u1", "global", "original summary", nativeEmb,
	); err != nil {
		t.Fatal(err)
	}
	if err := setupDB.Close(); err != nil {
		t.Fatal(err)
	}

	dump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-a"},
		SessionLedger: []PrismLedgerRow{
			{
				ID:             "existing-1",
				Project:        "proj-a",
				ConversationID: "c1",
				UserID:         "u1",
				Role:           "global",
				Summary:        "updated summary without raw embedding",
			},
			{
				ID:             "incoming-2",
				Project:        "proj-a",
				ConversationID: "c2",
				UserID:         "u1",
				Role:           "global",
				Summary:        "brand new entry",
			},
		},
	}

	if _, err := ImportPrismPortable(dstPrism, dump, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("ImportPrismPortable failed on libsql-indexed target DB: %v", err)
	}

	verifyDB, err := sql.Open("sqlite", sqliteFileURI(dbPath, "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer verifyDB.Close()

	var idxCnt int
	if err := verifyDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('idx_ledger_embedding', 'idx_ledger_embedding_shadow', 'libsql_vector_meta_shadow')`).Scan(&idxCnt); err != nil {
		t.Fatal(err)
	}
	if idxCnt != 0 {
		t.Fatalf("expected libsql vector index and shadow tables dropped, found %d", idxCnt)
	}

	var gotSummary string
	var gotEmb []byte
	if err := verifyDB.QueryRow(`SELECT summary, embedding FROM session_ledger WHERE id = 'existing-1'`).Scan(&gotSummary, &gotEmb); err != nil {
		t.Fatal(err)
	}
	if gotSummary != "updated summary without raw embedding" {
		t.Fatalf("unexpected summary %q", gotSummary)
	}
	if !bytes.Equal(gotEmb, nativeEmb) {
		t.Fatalf("existing native embedding blob was clobbered: got %x, want %x", gotEmb, nativeEmb)
	}
}

func TestPrismFullOnlineBackupWALAndConflictModes(t *testing.T) {
	srcEnv := testEnvForTempHome(t)
	srcPrism := filepath.Join(srcEnv.HomeDir, "prism #special %dir")
	seedFullPrismDB(t, srcPrism, srcEnv)

	dbPath := filepath.Join(srcPrism, "data.db")
	walReader, err := sql.Open("sqlite", sqliteFileURI(dbPath, "mode=ro&_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	defer walReader.Close()
	rTx, err := walReader.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var cntBefore int
	if err := rTx.QueryRow(`SELECT COUNT(*) FROM session_ledger`).Scan(&cntBefore); err != nil {
		t.Fatal(err)
	}

	walWriter, err := sql.Open("sqlite", sqliteFileURI(dbPath, "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := walWriter.Exec(
		`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary) VALUES (?, ?, ?, ?, ?, ?)`,
		"led-wal-live", "proj-a", "conv-wal", "u1", "global", "uncheckpointed wal row",
	); err != nil {
		t.Fatal(err)
	}
	_ = walWriter.Close()

	stageDir := t.TempDir()
	stagedData, stagedCfg, mediaRels, err := ExportPrismFull(srcPrism, stageDir)
	_ = rTx.Rollback()
	if err != nil {
		t.Fatalf("ExportPrismFull failed: %v", err)
	}
	if stagedData == "" || stagedCfg == "" || len(mediaRels) != 3 {
		t.Fatalf("unexpected ExportPrismFull outputs: data=%q cfg=%q media=%v", stagedData, stagedCfg, mediaRels)
	}

	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	if err := os.MkdirAll(dstPrism, 0700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestFile(t, filepath.Join(dstPrism, "data.db-wal"), "stale-wal", 0600)
	mustWriteTestFile(t, filepath.Join(dstPrism, "data.db-shm"), "stale-shm", 0600)

	if err := ImportPrismFull(dstPrism, stagedData, stagedCfg, ConflictOverwrite, dstEnv); err != nil {
		t.Fatalf("ImportPrismFull overwrite failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstPrism, "data.db-wal")); !os.IsNotExist(err) {
		t.Fatal("expected stale data.db-wal to be removed on ImportPrismFull overwrite")
	}
	if _, err := os.Stat(filepath.Join(dstPrism, "data.db-shm")); !os.IsNotExist(err) {
		t.Fatal("expected stale data.db-shm to be removed on ImportPrismFull overwrite")
	}

	dstDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	var walSummary string
	if err := dstDB.QueryRow(`SELECT summary FROM session_ledger WHERE id = 'led-wal-live'`).Scan(&walSummary); err != nil {
		t.Fatalf("expected WAL row in full backup DB: %v", err)
	}
	if walSummary != "uncheckpointed wal row" {
		t.Fatalf("unexpected WAL row summary: %q", walSummary)
	}
	_ = dstDB.Close()

	dstWriteDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dstWriteDB.Exec(
		`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary) VALUES (?, ?, ?, ?, ?, ?)`,
		"led-local-only", "proj-local", "c-loc", "u1", "global", "local machine memory",
	); err != nil {
		t.Fatal(err)
	}
	_ = dstWriteDB.Close()

	if err := ImportPrismFull(dstPrism, stagedData, stagedCfg, ConflictSkip, dstEnv); err != nil {
		t.Fatalf("ImportPrismFull skip failed: %v", err)
	}
	if err := ImportPrismFull(dstPrism, stagedData, stagedCfg, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("ImportPrismFull merge failed: %v", err)
	}

	verifyMergeDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer verifyMergeDB.Close()
	var localCnt int
	if err := verifyMergeDB.QueryRow(`SELECT COUNT(*) FROM session_ledger WHERE id = 'led-local-only'`).Scan(&localCnt); err != nil {
		t.Fatal(err)
	}
	if localCnt != 1 {
		t.Fatal("ImportPrismFull merge lost local-only project row")
	}
}

func TestCheckPrismDaemonActive(t *testing.T) {
	prismDir := filepath.Join(t.TempDir(), "prism")
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		t.Fatal(err)
	}

	mustWriteTestFile(t, filepath.Join(prismDir, "prismd.lock"), `{"pid":99999999}`, 0600)
	if err := CheckPrismDaemonActive(prismDir); err != nil {
		t.Fatalf("stale prismd.lock with dead pid should be ignored, got: %v", err)
	}

	if runtime.GOOS != "windows" {
		mustWriteTestFile(t, filepath.Join(prismDir, "prismd.lock"), fmt.Sprintf(`{"pid":%d}`, os.Getpid()), 0600)
		if err := CheckPrismDaemonActive(prismDir); err == nil {
			t.Fatal("expected active pid in prismd.lock to block import")
		}
		_ = os.Remove(filepath.Join(prismDir, "prismd.lock"))

		sockDir, err := os.MkdirTemp("/tmp", "psock-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(sockDir)
		sockPath := filepath.Join(sockDir, "prismd.sock")
		ln, err := net.Listen("unix", sockPath)
		if err != nil {
			t.Fatalf("listen unix socket failed: %v", err)
		}
		defer ln.Close()
		if err := CheckPrismDaemonActive(sockDir); err == nil {
			t.Fatal("expected active prismd.sock listener to block import")
		}
	}
}
