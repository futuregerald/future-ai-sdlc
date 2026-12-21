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

func TestPrismSecuritySymlinksPermissionsAndProjectNames(t *testing.T) {
	if runtime.GOOS != "windows" {
		base := testEnvForTempHome(t)
		realDir := t.TempDir()
		seedFullPrismDB(t, realDir, base)
		symPrism := filepath.Join(base.HomeDir, "sym-prism")
		if err := os.Symlink(realDir, symPrism); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverPrismProjects(symPrism); err == nil {
			t.Fatal("DiscoverPrismProjects must reject symlinked prismDir")
		}
		if _, _, err := ExportPrismPortable(symPrism, nil, base); err == nil {
			t.Fatal("ExportPrismPortable must reject symlinked prismDir")
		}
		if _, _, _, err := ExportPrismFull(symPrism, t.TempDir()); err == nil {
			t.Fatal("ExportPrismFull must reject symlinked prismDir")
		}
		if _, err := ImportPrismPortable(symPrism, &PrismPortableDump{Version: 1}, nil, ConflictOverwrite, base); err == nil {
			t.Fatal("ImportPrismPortable must reject symlinked prismDir")
		}
		if err := ImportPrismFull(symPrism, filepath.Join(realDir, "data.db"), "", ConflictOverwrite, base); err == nil {
			t.Fatal("ImportPrismFull must reject symlinked prismDir")
		}

		walDir := filepath.Join(base.HomeDir, "wal-sym-prism")
		if err := os.MkdirAll(walDir, 0700); err != nil {
			t.Fatal(err)
		}
		outsideTarget := filepath.Join(t.TempDir(), "victim")
		if err := os.WriteFile(outsideTarget, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outsideTarget, filepath.Join(walDir, "data.db-wal")); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverPrismProjects(walDir); err == nil {
			t.Fatal("DiscoverPrismProjects must reject symlinked data.db-wal")
		}
		if _, err := ImportPrismPortable(walDir, &PrismPortableDump{Version: 1}, nil, ConflictOverwrite, base); err == nil {
			t.Fatal("ImportPrismPortable must reject symlinked data.db-wal")
		}
		if err := ImportPrismFull(walDir, filepath.Join(realDir, "data.db"), "", ConflictOverwrite, base); err == nil {
			t.Fatal("ImportPrismFull must reject symlinked data.db-wal")
		}
		_ = os.Remove(filepath.Join(walDir, "data.db-wal"))
		if err := os.Symlink(outsideTarget, filepath.Join(walDir, "data.db-shm")); err != nil {
			t.Fatal(err)
		}
		if _, err := ImportPrismPortable(walDir, &PrismPortableDump{Version: 1}, nil, ConflictOverwrite, base); err == nil {
			t.Fatal("ImportPrismPortable must reject symlinked data.db-shm")
		}
	}

	permEnv := testEnvForTempHome(t)
	permPrism := filepath.Join(permEnv.HomeDir, ".prism-mcp")
	dump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-sec"},
		SessionLedger: []PrismLedgerRow{
			{ID: "sec-1", Project: "proj-sec", ConversationID: "c1", UserID: "u1", Role: "global", Summary: "s"},
		},
		ConfigSettings: []PrismConfigSetting{
			{Key: "k1", Value: "v1"},
		},
	}
	if _, err := ImportPrismPortable(permPrism, dump, nil, ConflictOverwrite, permEnv); err != nil {
		t.Fatalf("ImportPrismPortable failed: %v", err)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"data.db", "prism-config.db", "data.db-wal", "data.db-shm"} {
			p := filepath.Join(permPrism, name)
			if fi, err := os.Lstat(p); err == nil {
				if fi.Mode().Perm() != 0600 {
					t.Errorf("%s mode = %04o, want 0600", name, fi.Mode().Perm())
				}
			}
		}
	}

	for _, badProj := range []string{"../../.ssh", "proj\x00bad", "/abs/proj", `C:\evil`, `a\b`, "a/../b", ""} {
		badDump := &PrismPortableDump{
			Version: 1,
			SessionLedger: []PrismLedgerRow{
				{ID: "bad-1", Project: badProj, ConversationID: "c", UserID: "u", Role: "global", Summary: "x"},
			},
		}
		if _, err := ImportPrismPortable(filepath.Join(t.TempDir(), "p"), badDump, nil, ConflictOverwrite, permEnv); err == nil {
			t.Errorf("expected ImportPrismPortable to reject project name %q", badProj)
		}
	}

	slashEnv := testEnvForTempHome(t)
	slashPrism := filepath.Join(slashEnv.HomeDir, ".prism-mcp")
	seedFullPrismDB(t, slashPrism, slashEnv)
	db, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(slashPrism, "data.db"), "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary) VALUES ('slash-1', 'owner/repo', 'c1', 'u1', 'global', 'slash project')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	slashDump, slashMedia, err := ExportPrismPortable(slashPrism, nil, slashEnv)
	if err != nil {
		t.Fatalf("ExportPrismPortable with owner/repo failed: %v", err)
	}
	foundSlash := false
	for _, r := range slashDump.SessionLedger {
		if r.Project == "owner/repo" {
			foundSlash = true
		}
	}
	if !foundSlash {
		t.Fatal("expected owner/repo row exported")
	}
	if len(slashMedia) == 0 {
		t.Fatal("expected single-segment media files still exported alongside owner/repo")
	}

	onlySlashDump, onlySlashMedia, err := ExportPrismPortable(slashPrism, []string{"owner/repo"}, slashEnv)
	if err != nil {
		t.Fatalf("ExportPrismPortable filtered to owner/repo failed: %v", err)
	}
	if len(onlySlashDump.SessionLedger) != 1 || onlySlashDump.SessionLedger[0].Project != "owner/repo" {
		t.Fatalf("unexpected filtered owner/repo dump: %+v", onlySlashDump.SessionLedger)
	}
	if len(onlySlashMedia) != 0 {
		t.Fatalf("filtering to owner/repo must not leak other projects media, got %v", onlySlashMedia)
	}
}

func TestPrismOlderSchemaMigrationAndSelectedProjectLinkIsolation(t *testing.T) {
	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	if err := os.MkdirAll(dstPrism, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dstPrism, "data.db")
	db, err := sql.Open("sqlite", sqliteFileURI(dbPath, "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE session_ledger (
			id TEXT PRIMARY KEY,
			project TEXT NOT NULL,
			conversation_id TEXT NOT NULL DEFAULT '',
			user_id TEXT NOT NULL DEFAULT 'default',
			summary TEXT NOT NULL DEFAULT '',
			decisions TEXT DEFAULT '[]',
			keywords TEXT DEFAULT '[]',
			created_at TEXT DEFAULT (datetime('now'))
		);
		CREATE TABLE semantic_knowledge (
			id TEXT PRIMARY KEY,
			project TEXT NOT NULL,
			user_id TEXT NOT NULL DEFAULT '',
			concept TEXT NOT NULL,
			rule TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO session_ledger (id, project, summary) VALUES ('old-1', 'proj-old', 'legacy row');
		INSERT INTO semantic_knowledge (id, project, concept, rule) VALUES ('sk-old', 'proj-old', 'legacy-concept', 'legacy rule text');
	`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	dump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-new"},
		SessionLedger: []PrismLedgerRow{
			{ID: "new-1", Project: "proj-new", ConversationID: "c1", UserID: "u1", Role: "dev", Summary: "fresh row"},
		},
		SemanticKnowledge: []PrismSemanticKnowledgeRow{
			{ID: "sk-new", Project: "proj-new", UserID: "u1", Concept: "c", Description: "desc"},
		},
	}
	if _, err := ImportPrismPortable(dstPrism, dump, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("ImportPrismPortable into older-schema DB failed: %v", err)
	}

	verifyDB, err := sql.Open("sqlite", sqliteFileURI(dbPath, "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer verifyDB.Close()
	var oldDesc string
	if err := verifyDB.QueryRow(`SELECT description FROM semantic_knowledge WHERE id = 'sk-old'`).Scan(&oldDesc); err != nil {
		t.Fatalf("querying migrated description failed: %v", err)
	}
	if oldDesc != "legacy rule text" {
		t.Fatalf("expected backfilled description from rule, got %q", oldDesc)
	}
	var newRole string
	if err := verifyDB.QueryRow(`SELECT role FROM session_ledger WHERE id = 'new-1'`).Scan(&newRole); err != nil {
		t.Fatalf("querying new row role failed: %v", err)
	}
	if newRole != "dev" {
		t.Fatalf("got role %q, want dev", newRole)
	}

	isoEnv := testEnvForTempHome(t)
	isoPrism := filepath.Join(isoEnv.HomeDir, ".prism-mcp")
	seedFullPrismDB(t, isoPrism, isoEnv)

	origStrength := 0.99
	filteredDump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-a", "proj-b"},
		SessionLedger: []PrismLedgerRow{
			{ID: "led-a1", Project: "proj-a", ConversationID: "c1", UserID: "u1", Role: "global", Summary: "updated a1"},
			{ID: "led-a2", Project: "proj-a", ConversationID: "c2", UserID: "u1", Role: "global", Summary: "updated a2"},
			{ID: "led-b1", Project: "proj-b", ConversationID: "c3", UserID: "u1", Role: "global", Summary: "should not import"},
		},
		MemoryLinks: []PrismMemoryLinkRow{
			{SourceID: "led-a1", TargetID: "led-a2", LinkType: "related_to", Strength: &origStrength},
			{SourceID: "led-a1", TargetID: "led-b1", LinkType: "related_to", Strength: &origStrength},
			{SourceID: "led-b1", TargetID: "led-b1", LinkType: "self_unselected", Strength: &origStrength},
		},
		MemoryAccessLog: []PrismMemoryAccessLogRow{
			{EntryID: "led-a1", AccessedAt: "2026-02-01T00:00:00Z"},
			{EntryID: "led-b1", AccessedAt: "2026-02-01T00:00:00Z"},
		},
	}
	if _, err := ImportPrismPortable(isoPrism, filteredDump, []string{"proj-a"}, ConflictOverwrite, isoEnv); err != nil {
		t.Fatalf("filtered ImportPrismPortable failed: %v", err)
	}

	isoDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(isoPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer isoDB.Close()

	var crossStrength float64
	if err := isoDB.QueryRow(`SELECT strength FROM memory_links WHERE source_id='led-a1' AND target_id='led-b1'`).Scan(&crossStrength); err != nil {
		t.Fatal(err)
	}
	if crossStrength != 0.5 {
		t.Fatalf("unselected proj-b link was mutated: strength=%v, want 0.5", crossStrength)
	}
	var selfCnt int
	if err := isoDB.QueryRow(`SELECT COUNT(*) FROM memory_links WHERE link_type='self_unselected'`).Scan(&selfCnt); err != nil {
		t.Fatal(err)
	}
	if selfCnt != 0 {
		t.Fatalf("unselected proj-b link was inserted: count=%d", selfCnt)
	}
	var bLogCnt int
	if err := isoDB.QueryRow(`SELECT COUNT(*) FROM memory_access_log WHERE entry_id='led-b1'`).Scan(&bLogCnt); err != nil {
		t.Fatal(err)
	}
	if bLogCnt != 1 {
		t.Fatalf("unselected proj-b access log was mutated: count=%d, want 1", bLogCnt)
	}
}

func TestPrismIDCollisionTimestampMergeNullDriftAndFullConfigMerge(t *testing.T) {
	dstEnv := testEnvForTempHome(t)
	dstPrism := filepath.Join(dstEnv.HomeDir, ".prism-mcp")
	seedFullPrismDB(t, dstPrism, dstEnv)

	otherSum := "proj-c handoff with colliding pk"
	spaceTS := "2026-01-05 11:30:00"
	newerSpaceTS := "2026-01-05 13:00:00"
	emptyTS := ""
	sumEmpty := "empty ts should not overwrite"
	sumOlderSpace := "older space ts should not overwrite"
	sumNewerSpace := "newer space ts should win"

	collisionDump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-c", "proj-a"},
		SessionHandoffs: []PrismHandoffRow{
			{ID: "ho-a1", Project: "proj-c", UserID: "u1", Role: "global", LastSummary: &otherSum, Version: 9, UpdatedAt: &newerSpaceTS},
			{ID: "ho-a1-e", Project: "proj-a", UserID: "u1", Role: "global", LastSummary: &sumEmpty, Version: 99, UpdatedAt: &emptyTS},
			{ID: "ho-a1-o", Project: "proj-a", UserID: "u1", Role: "global", LastSummary: &sumOlderSpace, Version: 99, UpdatedAt: &spaceTS},
		},
		AgentRegistry: []PrismAgentRegistryRow{
			{ID: "ag-a1", Project: "proj-c", UserID: "u1", Role: "impl", Status: "running", LastHeartbeat: &newerSpaceTS},
			{ID: "ag-a1-e", Project: "proj-a", UserID: "u1", Role: "impl", Status: "stale", LastHeartbeat: &emptyTS},
		},
	}
	if _, err := ImportPrismPortable(dstPrism, collisionDump, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("collision/timestamp merge failed: %v", err)
	}

	db, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	var sumA, sumC, stA, stC string
	if err := db.QueryRow(`SELECT last_summary FROM session_handoffs WHERE project='proj-a' AND user_id='u1' AND role='global'`).Scan(&sumA); err != nil {
		t.Fatal(err)
	}
	if sumA != "handoff alpha v2" {
		t.Fatalf("proj-a handoff clobbered or overwritten by empty/older space timestamp: got %q", sumA)
	}
	if err := db.QueryRow(`SELECT last_summary FROM session_handoffs WHERE project='proj-c' AND user_id='u1' AND role='global'`).Scan(&sumC); err != nil {
		t.Fatal(err)
	}
	if sumC != otherSum {
		t.Fatalf("proj-c handoff not inserted on PK collision: got %q", sumC)
	}
	if err := db.QueryRow(`SELECT status FROM agent_registry WHERE project='proj-a' AND user_id='u1' AND role='impl'`).Scan(&stA); err != nil {
		t.Fatal(err)
	}
	if stA != "active" {
		t.Fatalf("proj-a agent clobbered or overwritten by empty heartbeat: got %q", stA)
	}
	if err := db.QueryRow(`SELECT status FROM agent_registry WHERE project='proj-c' AND user_id='u1' AND role='impl'`).Scan(&stC); err != nil {
		t.Fatal(err)
	}
	if stC != "running" {
		t.Fatalf("proj-c agent not inserted on PK collision: got %q", stC)
	}
	_ = db.Close()

	newerDump := &PrismPortableDump{
		Version:  1,
		Projects: []string{"proj-a"},
		SessionHandoffs: []PrismHandoffRow{
			{ID: "ho-a1-n", Project: "proj-a", UserID: "u1", Role: "global", LastSummary: &sumNewerSpace, Version: 1, UpdatedAt: &newerSpaceTS},
		},
	}
	if _, err := ImportPrismPortable(dstPrism, newerDump, nil, ConflictMerge, dstEnv); err != nil {
		t.Fatalf("newer space-format merge failed: %v", err)
	}
	db2, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(dstPrism, "data.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db2.QueryRow(`SELECT last_summary FROM session_handoffs WHERE project='proj-a' AND user_id='u1' AND role='global'`).Scan(&sumA); err != nil {
		t.Fatal(err)
	}
	_ = db2.Close()
	if sumA != sumNewerSpace {
		t.Fatalf("expected newer SQLite space timestamp to beat RFC3339 timestamp, got %q", sumA)
	}

	driftEnv := testEnvForTempHome(t)
	driftPrism := filepath.Join(driftEnv.HomeDir, ".prism-mcp")
	if err := os.MkdirAll(driftPrism, 0700); err != nil {
		t.Fatal(err)
	}
	driftDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(driftPrism, "data.db"), "_pragma=busy_timeout(5000)"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := driftDB.Exec(`
		CREATE TABLE session_ledger (id TEXT PRIMARY KEY, project TEXT, conversation_id TEXT, user_id TEXT, role TEXT, summary TEXT);
		CREATE TABLE sdm_state (project TEXT PRIMARY KEY, counters BLOB);
		CREATE TABLE hdc_dictionary (concept_name TEXT PRIMARY KEY, vector BLOB);
		INSERT INTO session_ledger VALUES ('d1', 'proj-drift', NULL, NULL, NULL, NULL);
		INSERT INTO sdm_state VALUES ('proj-drift', NULL);
		INSERT INTO hdc_dictionary VALUES ('c-null', NULL);
	`); err != nil {
		t.Fatal(err)
	}
	_ = driftDB.Close()

	driftDump, _, err := ExportPrismPortable(driftPrism, nil, driftEnv)
	if err != nil {
		t.Fatalf("ExportPrismPortable on drifted nullable columns failed: %v", err)
	}
	driftDump.SDMState = append(driftDump.SDMState, PrismSDMStateRow{Project: "proj-nil-blob", Counters: nil})
	driftDump.HDCDictionary = append(driftDump.HDCDictionary, PrismHDCDictionaryRow{ConceptName: "c-nil-in", Vector: nil})
	driftTarget := filepath.Join(t.TempDir(), "drift-dst")
	if _, err := ImportPrismPortable(driftTarget, driftDump, nil, ConflictOverwrite, driftEnv); err != nil {
		t.Fatalf("ImportPrismPortable with drifted nulls and nil BLOBs failed: %v", err)
	}

	cfgOnlyEnv := testEnvForTempHome(t)
	cfgOnlyPrism := filepath.Join(cfgOnlyEnv.HomeDir, ".prism-mcp")
	if _, err := importPrismConfigSettings(cfgOnlyPrism, []PrismConfigSetting{{Key: "local_only", Value: "keep"}}, ConflictOverwrite, cfgOnlyEnv); err != nil {
		t.Fatal(err)
	}
	stagedCfgDir := t.TempDir()
	if _, err := importPrismConfigSettings(stagedCfgDir, []PrismConfigSetting{{Key: "incoming_key", Value: "added"}}, ConflictOverwrite, cfgOnlyEnv); err != nil {
		t.Fatal(err)
	}
	if err := ImportPrismFull(cfgOnlyPrism, "", filepath.Join(stagedCfgDir, "prism-config.db"), ConflictMerge, cfgOnlyEnv); err != nil {
		t.Fatalf("ImportPrismFull merge prism-config.db without data.db failed: %v", err)
	}
	cfgCheckDB, err := sql.Open("sqlite", sqliteFileURI(filepath.Join(cfgOnlyPrism, "prism-config.db"), "mode=ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer cfgCheckDB.Close()
	var vLocal, vInc string
	if err := cfgCheckDB.QueryRow(`SELECT value FROM system_settings WHERE key='local_only'`).Scan(&vLocal); err != nil || vLocal != "keep" {
		t.Fatalf("local_only config key lost during ImportPrismFull merge: val=%q err=%v", vLocal, err)
	}
	if err := cfgCheckDB.QueryRow(`SELECT value FROM system_settings WHERE key='incoming_key'`).Scan(&vInc); err != nil || vInc != "added" {
		t.Fatalf("incoming_key config key not merged during ImportPrismFull: val=%q err=%v", vInc, err)
	}
}
