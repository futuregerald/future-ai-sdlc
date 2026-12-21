package syncbundle

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	sqlite "modernc.org/sqlite"
)

const (
	PrismModePortable = "portable"
	PrismModeFull     = "full"
)

type PrismProjectInfo struct {
	Name           string `json:"name"`
	LedgerCount    int    `json:"ledger_count"`
	HandoffCount   int    `json:"handoff_count"`
	KnowledgeCount int    `json:"knowledge_count"`
	MediaFiles     int    `json:"media_files"`
}

type PrismLedgerRow struct {
	ID                   string   `json:"id"`
	Project              string   `json:"project"`
	ConversationID       string   `json:"conversation_id"`
	UserID               string   `json:"user_id"`
	Role                 string   `json:"role"`
	Summary              string   `json:"summary"`
	Title                *string  `json:"title,omitempty"`
	AgentName            *string  `json:"agent_name,omitempty"`
	Todos                *string  `json:"todos,omitempty"`
	FilesChanged         *string  `json:"files_changed,omitempty"`
	Decisions            *string  `json:"decisions,omitempty"`
	Keywords             *string  `json:"keywords,omitempty"`
	IsRollup             *int64   `json:"is_rollup,omitempty"`
	RollupCount          *int64   `json:"rollup_count,omitempty"`
	ArchivedAt           *string  `json:"archived_at,omitempty"`
	SessionDate          *string  `json:"session_date,omitempty"`
	CreatedAt            *string  `json:"created_at,omitempty"`
	DeletedAt            *string  `json:"deleted_at,omitempty"`
	DeletedReason        *string  `json:"deleted_reason,omitempty"`
	EventType            *string  `json:"event_type,omitempty"`
	ConfidenceScore      *int64   `json:"confidence_score,omitempty"`
	Importance           *int64   `json:"importance,omitempty"`
	EmbeddingCompressed  *string  `json:"embedding_compressed,omitempty"`
	EmbeddingFormat      *string  `json:"embedding_format,omitempty"`
	EmbeddingTurboRadius *float64 `json:"embedding_turbo_radius,omitempty"`
	LastAccessedAt       *string  `json:"last_accessed_at,omitempty"`
}

type PrismHandoffRow struct {
	ID              string  `json:"id"`
	Project         string  `json:"project"`
	UserID          string  `json:"user_id"`
	Role            string  `json:"role"`
	LastSummary     *string `json:"last_summary,omitempty"`
	PendingTodo     *string `json:"pending_todo,omitempty"`
	ActiveDecisions *string `json:"active_decisions,omitempty"`
	Keywords        *string `json:"keywords,omitempty"`
	KeyContext      *string `json:"key_context,omitempty"`
	ActiveBranch    *string `json:"active_branch,omitempty"`
	Version         int64   `json:"version"`
	Metadata        *string `json:"metadata,omitempty"`
	CreatedAt       *string `json:"created_at,omitempty"`
	UpdatedAt       *string `json:"updated_at,omitempty"`
}

type PrismHandoffHistoryRow struct {
	ID        string  `json:"id"`
	Project   string  `json:"project"`
	UserID    string  `json:"user_id"`
	Version   int64   `json:"version"`
	Snapshot  string  `json:"snapshot"`
	Branch    string  `json:"branch"`
	CreatedAt *string `json:"created_at,omitempty"`
}

type PrismSemanticKnowledgeRow struct {
	ID              string   `json:"id"`
	Project         string   `json:"project"`
	UserID          string   `json:"user_id"`
	Concept         string   `json:"concept"`
	Description     string   `json:"description"`
	Confidence      *float64 `json:"confidence,omitempty"`
	Instances       *int64   `json:"instances,omitempty"`
	RelatedEntities *string  `json:"related_entities,omitempty"`
	CreatedAt       *string  `json:"created_at,omitempty"`
	UpdatedAt       *string  `json:"updated_at,omitempty"`
}

type PrismSDMStateRow struct {
	Project        string  `json:"project"`
	Counters       []byte  `json:"counters"`
	UpdatedAt      *string `json:"updated_at,omitempty"`
	AddressVersion *int64  `json:"address_version,omitempty"`
}

type PrismAgentRegistryRow struct {
	ID                      string  `json:"id"`
	Project                 string  `json:"project"`
	UserID                  string  `json:"user_id"`
	Role                    string  `json:"role"`
	AgentName               *string `json:"agent_name,omitempty"`
	Status                  string  `json:"status"`
	CurrentTask             *string `json:"current_task,omitempty"`
	LastHeartbeat           *string `json:"last_heartbeat,omitempty"`
	CreatedAt               *string `json:"created_at,omitempty"`
	TaskStartTime           *string `json:"task_start_time,omitempty"`
	ExpectedDurationMinutes *int64  `json:"expected_duration_minutes,omitempty"`
	TaskHash                *string `json:"task_hash,omitempty"`
	LoopCount               *int64  `json:"loop_count,omitempty"`
}

type PrismPipelineRow struct {
	ID              string  `json:"id"`
	Project         string  `json:"project"`
	UserID          string  `json:"user_id"`
	Status          string  `json:"status"`
	CurrentStep     string  `json:"current_step"`
	Iteration       int64   `json:"iteration"`
	EvalRevisions   *int64  `json:"eval_revisions,omitempty"`
	StartedAt       string  `json:"started_at"`
	UpdatedAt       string  `json:"updated_at"`
	Spec            string  `json:"spec"`
	Error           *string `json:"error,omitempty"`
	LastHeartbeat   *string `json:"last_heartbeat,omitempty"`
	ContractPayload *string `json:"contract_payload,omitempty"`
	Notes           *string `json:"notes,omitempty"`
}

type PrismVerificationHarnessRow struct {
	RubricHash     string  `json:"rubric_hash"`
	Project        string  `json:"project"`
	ConversationID string  `json:"conversation_id"`
	CreatedAt      string  `json:"created_at"`
	MinPassRate    float64 `json:"min_pass_rate"`
	Tests          string  `json:"tests"`
	Metadata       *string `json:"metadata,omitempty"`
	UserID         string  `json:"user_id"`
}

type PrismVerificationRunRow struct {
	ID               string  `json:"id"`
	RubricHash       string  `json:"rubric_hash"`
	Project          string  `json:"project"`
	ConversationID   string  `json:"conversation_id"`
	RunAt            string  `json:"run_at"`
	Passed           int64   `json:"passed"`
	PassRate         float64 `json:"pass_rate"`
	CriticalFailures int64   `json:"critical_failures"`
	CoverageScore    float64 `json:"coverage_score"`
	ResultJSON       string  `json:"result_json"`
	GateAction       string  `json:"gate_action"`
	GateOverride     *int64  `json:"gate_override,omitempty"`
	OverrideReason   *string `json:"override_reason,omitempty"`
	UserID           string  `json:"user_id"`
}

type PrismMemoryLinkRow struct {
	SourceID        string   `json:"source_id"`
	TargetID        string   `json:"target_id"`
	LinkType        string   `json:"link_type"`
	Strength        *float64 `json:"strength,omitempty"`
	Metadata        *string  `json:"metadata,omitempty"`
	CreatedAt       *string  `json:"created_at,omitempty"`
	LastTraversedAt *string  `json:"last_traversed_at,omitempty"`
}

type PrismMemoryAccessLogRow struct {
	EntryID     string  `json:"entry_id"`
	AccessedAt  string  `json:"accessed_at"`
	ContextHash *string `json:"context_hash,omitempty"`
}

type PrismHDCDictionaryRow struct {
	ConceptName string `json:"concept_name"`
	Vector      []byte `json:"vector"`
	PRNGVersion *int64 `json:"prng_version,omitempty"`
}

type PrismConfigSetting struct {
	Key       string  `json:"key"`
	Value     string  `json:"value"`
	UpdatedAt *string `json:"updated_at,omitempty"`
}

type PrismPortableDump struct {
	Version               int                           `json:"version"`
	Projects              []string                      `json:"projects"`
	SessionLedger         []PrismLedgerRow              `json:"session_ledger,omitempty"`
	SessionHandoffs       []PrismHandoffRow             `json:"session_handoffs,omitempty"`
	SessionHandoffHistory []PrismHandoffHistoryRow      `json:"session_handoffs_history,omitempty"`
	SemanticKnowledge     []PrismSemanticKnowledgeRow   `json:"semantic_knowledge,omitempty"`
	SDMState              []PrismSDMStateRow            `json:"sdm_state,omitempty"`
	AgentRegistry         []PrismAgentRegistryRow       `json:"agent_registry,omitempty"`
	DarkFactoryPipelines  []PrismPipelineRow            `json:"dark_factory_pipelines,omitempty"`
	VerificationHarnesses []PrismVerificationHarnessRow `json:"verification_harnesses,omitempty"`
	VerificationRuns      []PrismVerificationRunRow     `json:"verification_runs,omitempty"`
	MemoryLinks           []PrismMemoryLinkRow          `json:"memory_links,omitempty"`
	MemoryAccessLog       []PrismMemoryAccessLogRow     `json:"memory_access_log,omitempty"`
	HDCDictionary         []PrismHDCDictionaryRow       `json:"hdc_dictionary,omitempty"`
	ConfigSettings        []PrismConfigSetting          `json:"config_settings,omitempty"`
}

type PrismImportStats struct {
	ProjectsImported     int
	LedgerImported       int
	HandoffsImported     int
	HistoryImported      int
	KnowledgeImported    int
	SDMImported          int
	AgentsImported       int
	PipelinesImported    int
	HarnessesImported    int
	RunsImported         int
	LinksImported        int
	AccessLogsImported   int
	HDCDictImported      int
	ConfigSettingsMerged int
}

type sqliteBackupConn interface {
	NewBackup(dstURI string) (*sqlite.Backup, error)
}

func sqliteFileURI(dbPath, params string) string {
	slashed := filepath.ToSlash(dbPath)
	escaped := strings.ReplaceAll(slashed, "%", "%25")
	escaped = strings.ReplaceAll(escaped, "?", "%3F")
	escaped = strings.ReplaceAll(escaped, "#", "%23")
	if params == "" {
		return "file:" + escaped
	}
	return "file:" + escaped + "?" + params
}

func validatePrismProjectName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid prism project name %q", name)
	}
	if strings.ContainsRune(name, '\x00') || strings.Contains(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid prism project name %q", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid prism project name %q", name)
		}
	}
	return nil
}

func validatePrismDBProjectName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid prism project name %q", name)
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, `\`) {
		return fmt.Errorf("invalid prism project name %q", name)
	}
	if len(name) >= 2 && name[1] == ':' && ((name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z')) {
		return fmt.Errorf("invalid prism project name %q", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid prism project name %q", name)
		}
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("invalid prism project name %q", name)
		}
	}
	return nil
}

func validatePrismDumpProjects(dump *PrismPortableDump) error {
	for _, p := range dump.Projects {
		if err := validatePrismDBProjectName(p); err != nil {
			return err
		}
	}
	for _, r := range dump.SessionLedger {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.SessionHandoffs {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.SessionHandoffHistory {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.SemanticKnowledge {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.SDMState {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.AgentRegistry {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.DarkFactoryPipelines {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.VerificationHarnesses {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	for _, r := range dump.VerificationRuns {
		if err := validatePrismDBProjectName(r.Project); err != nil {
			return err
		}
	}
	return nil
}

func rejectSymlinkDir(dir string) error {
	if dir == "" {
		return nil
	}
	if err := backup.RejectSymlinkInChain(dir); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlinked directory %s", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("path %s is not a directory", dir)
	}
	return nil
}

func rejectSymlinkDBFiles(dbPath string) error {
	if err := backup.RejectSymlinkInChain(dbPath); err != nil {
		return err
	}
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if fi, err := os.Lstat(p); err == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("refusing symlinked sqlite file %s", p)
			}
			if fi.IsDir() {
				return fmt.Errorf("refusing directory at sqlite path %s", p)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func ensureSecureDBFile(dbPath string) (bool, error) {
	if err := rejectSymlinkDBFiles(dbPath); err != nil {
		return false, err
	}
	if fi, err := os.Lstat(dbPath); err == nil {
		if !fi.Mode().IsRegular() {
			return false, fmt.Errorf("refusing non-regular sqlite file %s", dbPath)
		}
		return true, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		if os.IsExist(err) {
			if err := rejectSymlinkDBFiles(dbPath); err != nil {
				return false, err
			}
			return true, nil
		}
		return false, err
	}
	if err := f.Close(); err != nil {
		return false, err
	}
	if err := os.Chmod(dbPath, 0600); err != nil {
		return false, err
	}
	return false, nil
}

func chmodSQLiteFiles0600(dbPath string) error {
	if fi, err := os.Lstat(dbPath); err == nil && fi.Mode().IsRegular() {
		if err := os.Chmod(dbPath, 0600); err != nil {
			return err
		}
	}
	for _, sidecar := range []string{dbPath + "-wal", dbPath + "-shm"} {
		if fi, err := os.Lstat(sidecar); err == nil && fi.Mode().IsRegular() {
			_ = os.Chmod(sidecar, 0600)
		}
	}
	return nil
}

func CheckPrismDaemonActive(prismDir string) error {
	if prismDir == "" {
		return nil
	}
	if err := rejectSymlinkDir(prismDir); err != nil {
		return err
	}
	if err := probePrismSocket(filepath.Join(prismDir, "prismd.sock")); err != nil {
		return err
	}

	lockPath := filepath.Join(prismDir, "prismd.lock")
	if info, err := os.Lstat(lockPath); err == nil && info.Mode().IsRegular() {
		if raw, rErr := os.ReadFile(lockPath); rErr == nil {
			var doc struct {
				PID int `json:"pid"`
			}
			pid := 0
			if json.Unmarshal(raw, &doc) == nil && doc.PID > 0 {
				pid = doc.PID
			} else if n, pErr := strconv.Atoi(strings.TrimSpace(string(raw))); pErr == nil && n > 0 {
				pid = n
			}
			if pid > 0 && isProcessAlive(pid) {
				return fmt.Errorf("prism daemon is running (pid %d in %s); stop Prism daemon before importing", pid, lockPath)
			}
		}
	}

	dataDBPath := filepath.Join(prismDir, "data.db")
	if err := rejectSymlinkDBFiles(dataDBPath); err != nil {
		return err
	}
	if info, err := os.Lstat(dataDBPath); err == nil && info.Mode().IsRegular() {
		db, err := sql.Open("sqlite", sqliteFileURI(dataDBPath, "_pragma=busy_timeout(500)"))
		if err != nil {
			return fmt.Errorf("opening prism data.db for lock check: %w", err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		conn, err := db.Conn(context.Background())
		if err != nil {
			return fmt.Errorf("acquiring sqlite connection for lock check: %w", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
			return fmt.Errorf("prism data.db is locked by an active process; stop Prism MCP before importing: %w", err)
		}
		_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
	}

	return nil
}

func sqliteTableExists(db *sql.DB, name string) (bool, error) {
	var found int
	err := db.QueryRow("SELECT 1 FROM sqlite_master WHERE type='table' AND name = ?", name).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func sqliteIndexExists(tx *sql.Tx, name string) (bool, error) {
	var found int
	err := tx.QueryRow("SELECT 1 FROM sqlite_master WHERE type='index' AND name = ?", name).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func sqliteTableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

func sqliteTableExistsTx(tx *sql.Tx, name string) (bool, error) {
	var found int
	err := tx.QueryRow("SELECT 1 FROM sqlite_master WHERE type='table' AND name = ?", name).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func sqliteTableColumnsTx(tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

func colExpr(cols map[string]bool, name string, fallback string) string {
	if cols[name] {
		return name
	}
	return fallback
}

func colExprNotNull(cols map[string]bool, name string, fallback string) string {
	if cols[name] {
		return "COALESCE(" + name + ", " + fallback + ")"
	}
	return fallback
}

func makeInClause(values []string) (string, []any) {
	placeholders := make([]string, len(values))
	args := make([]any, len(values))
	for i, v := range values {
		placeholders[i] = "?"
		args[i] = v
	}
	return "(" + strings.Join(placeholders, ",") + ")", args
}

func DiscoverPrismProjects(prismDir string) ([]PrismProjectInfo, error) {
	if prismDir == "" {
		return nil, nil
	}
	if err := rejectSymlinkDir(prismDir); err != nil {
		return nil, err
	}
	projects := make(map[string]*PrismProjectInfo)
	ensureProject := func(name string) *PrismProjectInfo {
		if name == "" {
			return nil
		}
		p, ok := projects[name]
		if !ok {
			p = &PrismProjectInfo{Name: name}
			projects[name] = p
		}
		return p
	}

	dataDBPath := filepath.Join(prismDir, "data.db")
	if err := rejectSymlinkDBFiles(dataDBPath); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(dataDBPath); err == nil && info.Mode().IsRegular() {
		db, err := sql.Open("sqlite", sqliteFileURI(dataDBPath, "mode=ro&_pragma=busy_timeout(5000)"))
		if err != nil {
			return nil, fmt.Errorf("opening prism data.db: %w", err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)

		projectTables := []string{
			"session_ledger",
			"session_handoffs",
			"session_handoffs_history",
			"semantic_knowledge",
			"sdm_state",
			"agent_registry",
			"dark_factory_pipelines",
			"verification_harnesses",
			"verification_runs",
		}
		for _, tbl := range projectTables {
			exists, err := sqliteTableExists(db, tbl)
			if err != nil {
				return nil, err
			}
			if !exists {
				continue
			}
			cols, err := sqliteTableColumns(db, tbl)
			if err != nil || !cols["project"] {
				continue
			}
			rows, err := db.Query("SELECT project, COUNT(*) FROM " + tbl + " WHERE project IS NOT NULL AND project != '' GROUP BY project")
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var proj string
				var cnt int
				if err := rows.Scan(&proj, &cnt); err != nil {
					_ = rows.Close()
					return nil, err
				}
				info := ensureProject(proj)
				if info == nil {
					continue
				}
				switch tbl {
				case "session_ledger":
					info.LedgerCount = cnt
				case "session_handoffs":
					info.HandoffCount = cnt
				case "semantic_knowledge":
					info.KnowledgeCount = cnt
				}
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return nil, err
			}
			_ = rows.Close()
		}
	}

	mediaDir := filepath.Join(prismDir, "media")
	if err := backup.RejectSymlinkInChain(mediaDir); err == nil {
		if info, err := os.Lstat(mediaDir); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			entries, rErr := os.ReadDir(mediaDir)
			if rErr == nil {
				for _, entry := range entries {
					projName := entry.Name()
					if validatePrismProjectName(projName) != nil {
						continue
					}
					projDir := filepath.Join(mediaDir, projName)
					pi, lErr := os.Lstat(projDir)
					if lErr != nil || !pi.IsDir() || pi.Mode()&os.ModeSymlink != 0 {
						continue
					}
					fileCnt := 0
					_ = filepath.WalkDir(projDir, func(p string, d fs.DirEntry, wErr error) error {
						if wErr != nil {
							return nil
						}
						if d.Type()&os.ModeSymlink != 0 {
							if d.IsDir() {
								return filepath.SkipDir
							}
							return nil
						}
						if !d.IsDir() {
							if fi, fErr := os.Lstat(p); fErr == nil && fi.Mode().IsRegular() {
								fileCnt++
							}
						}
						return nil
					})
					if fileCnt > 0 {
						p := ensureProject(projName)
						if p != nil {
							p.MediaFiles = fileCnt
						}
					}
				}
			}
		}
	}

	out := make([]PrismProjectInfo, 0, len(projects))
	for _, p := range projects {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func ExportPrismPortable(prismDir string, projects []string, env platform.Env) (*PrismPortableDump, []string, error) {
	if err := rejectSymlinkDir(prismDir); err != nil {
		return nil, nil, err
	}
	selected := make([]string, 0, len(projects))
	seenProj := make(map[string]bool)
	if len(projects) == 0 {
		discovered, err := DiscoverPrismProjects(prismDir)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range discovered {
			if !seenProj[p.Name] {
				seenProj[p.Name] = true
				selected = append(selected, p.Name)
			}
		}
	} else {
		for _, p := range projects {
			if err := validatePrismDBProjectName(p); err != nil {
				return nil, nil, err
			}
			if !seenProj[p] {
				seenProj[p] = true
				selected = append(selected, p)
			}
		}
	}
	sort.Strings(selected)

	dump := &PrismPortableDump{
		Version:  1,
		Projects: selected,
	}

	dataDBPath := filepath.Join(prismDir, "data.db")
	if err := rejectSymlinkDBFiles(dataDBPath); err != nil {
		return nil, nil, err
	}
	if info, err := os.Lstat(dataDBPath); err == nil && info.Mode().IsRegular() {
		db, err := sql.Open("sqlite", sqliteFileURI(dataDBPath, "mode=ro&_pragma=busy_timeout(5000)"))
		if err != nil {
			return nil, nil, fmt.Errorf("opening prism data.db: %w", err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)

		ledgerIDs := make(map[string]bool)
		if len(selected) > 0 {
			inClause, args := makeInClause(selected)

			if err := exportLedgerRows(db, inClause, args, dump, ledgerIDs); err != nil {
				return nil, nil, err
			}
			if err := exportHandoffRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportHandoffHistoryRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportSemanticKnowledgeRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportSDMStateRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportAgentRegistryRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportPipelineRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportVerificationRows(db, inClause, args, dump); err != nil {
				return nil, nil, err
			}
			if err := exportMemoryLinksRows(db, ledgerIDs, dump); err != nil {
				return nil, nil, err
			}
			if err := exportMemoryAccessLogRows(db, ledgerIDs, dump); err != nil {
				return nil, nil, err
			}
		}
		if err := exportHDCDictionaryRows(db, dump); err != nil {
			return nil, nil, err
		}
	}

	cfgDBPath := filepath.Join(prismDir, "prism-config.db")
	if err := rejectSymlinkDBFiles(cfgDBPath); err != nil {
		return nil, nil, err
	}
	if info, err := os.Lstat(cfgDBPath); err == nil && info.Mode().IsRegular() {
		if err := exportPrismConfigSettings(cfgDBPath, env, dump); err != nil {
			return nil, nil, err
		}
	}

	mediaRels, err := collectPrismMediaFiles(prismDir, selected)
	if err != nil {
		return nil, nil, err
	}

	return dump, mediaRels, nil
}

func exportLedgerRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump, ledgerIDs map[string]bool) error {
	exists, err := sqliteTableExists(db, "session_ledger")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "session_ledger")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM session_ledger WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "conversation_id", "''"),
		colExprNotNull(cols, "user_id", "'default'"),
		colExprNotNull(cols, "role", "'global'"),
		colExprNotNull(cols, "summary", "''"),
		colExpr(cols, "title", "NULL"),
		colExpr(cols, "agent_name", "NULL"),
		colExpr(cols, "todos", "'[]'"),
		colExpr(cols, "files_changed", "'[]'"),
		colExpr(cols, "decisions", "'[]'"),
		colExpr(cols, "keywords", "'[]'"),
		colExpr(cols, "is_rollup", "0"),
		colExpr(cols, "rollup_count", "0"),
		colExpr(cols, "archived_at", "NULL"),
		colExpr(cols, "session_date", "NULL"),
		colExpr(cols, "created_at", "NULL"),
		colExpr(cols, "deleted_at", "NULL"),
		colExpr(cols, "deleted_reason", "NULL"),
		colExpr(cols, "event_type", "'session'"),
		colExpr(cols, "confidence_score", "NULL"),
		colExpr(cols, "importance", "0"),
		colExpr(cols, "embedding_compressed", "NULL"),
		colExpr(cols, "embedding_format", "NULL"),
		colExpr(cols, "embedding_turbo_radius", "NULL"),
		colExpr(cols, "last_accessed_at", "NULL"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismLedgerRow
		if err := rows.Scan(
			&r.ID, &r.Project, &r.ConversationID, &r.UserID, &r.Role, &r.Summary,
			&r.Title, &r.AgentName, &r.Todos, &r.FilesChanged, &r.Decisions, &r.Keywords,
			&r.IsRollup, &r.RollupCount, &r.ArchivedAt, &r.SessionDate, &r.CreatedAt,
			&r.DeletedAt, &r.DeletedReason, &r.EventType, &r.ConfidenceScore, &r.Importance,
			&r.EmbeddingCompressed, &r.EmbeddingFormat, &r.EmbeddingTurboRadius, &r.LastAccessedAt,
		); err != nil {
			return err
		}
		ledgerIDs[r.ID] = true
		dump.SessionLedger = append(dump.SessionLedger, r)
	}
	return rows.Err()
}

func exportHandoffRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "session_handoffs")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "session_handoffs")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM session_handoffs WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "user_id", "'default'"),
		colExprNotNull(cols, "role", "'global'"),
		colExpr(cols, "last_summary", "NULL"),
		colExpr(cols, "pending_todo", "'[]'"),
		colExpr(cols, "active_decisions", "'[]'"),
		colExpr(cols, "keywords", "'[]'"),
		colExpr(cols, "key_context", "NULL"),
		colExpr(cols, "active_branch", "NULL"),
		colExprNotNull(cols, "version", "1"),
		colExpr(cols, "metadata", "'{}'"),
		colExpr(cols, "created_at", "NULL"),
		colExpr(cols, "updated_at", "NULL"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismHandoffRow
		if err := rows.Scan(
			&r.ID, &r.Project, &r.UserID, &r.Role, &r.LastSummary, &r.PendingTodo,
			&r.ActiveDecisions, &r.Keywords, &r.KeyContext, &r.ActiveBranch,
			&r.Version, &r.Metadata, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return err
		}
		dump.SessionHandoffs = append(dump.SessionHandoffs, r)
	}
	return rows.Err()
}

func exportHandoffHistoryRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "session_handoffs_history")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "session_handoffs_history")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s FROM session_handoffs_history WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "user_id", "'default'"),
		colExprNotNull(cols, "version", "1"),
		colExprNotNull(cols, "snapshot", "'{}'"),
		colExprNotNull(cols, "branch", "'main'"),
		colExpr(cols, "created_at", "NULL"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismHandoffHistoryRow
		if err := rows.Scan(&r.ID, &r.Project, &r.UserID, &r.Version, &r.Snapshot, &r.Branch, &r.CreatedAt); err != nil {
			return err
		}
		dump.SessionHandoffHistory = append(dump.SessionHandoffHistory, r)
	}
	return rows.Err()
}

func exportSemanticKnowledgeRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "semantic_knowledge")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "semantic_knowledge")
	if err != nil {
		return err
	}
	descExpr := colExprNotNull(cols, "description", "''")
	if !cols["description"] && cols["rule"] {
		descExpr = "COALESCE(rule, '')"
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM semantic_knowledge WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "user_id", "''"),
		colExprNotNull(cols, "concept", "''"),
		descExpr,
		colExpr(cols, "confidence", "0.5"),
		colExpr(cols, "instances", "1"),
		colExpr(cols, "related_entities", "'[]'"),
		colExpr(cols, "created_at", "NULL"),
		colExpr(cols, "updated_at", "NULL"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismSemanticKnowledgeRow
		if err := rows.Scan(&r.ID, &r.Project, &r.UserID, &r.Concept, &r.Description, &r.Confidence, &r.Instances, &r.RelatedEntities, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return err
		}
		dump.SemanticKnowledge = append(dump.SemanticKnowledge, r)
	}
	return rows.Err()
}

func exportSDMStateRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "sdm_state")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "sdm_state")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s FROM sdm_state WHERE project IN %s ORDER BY project",
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "counters", "X''"),
		colExpr(cols, "updated_at", "NULL"),
		colExpr(cols, "address_version", "1"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismSDMStateRow
		if err := rows.Scan(&r.Project, &r.Counters, &r.UpdatedAt, &r.AddressVersion); err != nil {
			return err
		}
		if r.Counters == nil {
			r.Counters = []byte{}
		}
		dump.SDMState = append(dump.SDMState, r)
	}
	return rows.Err()
}

func exportAgentRegistryRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "agent_registry")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "agent_registry")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM agent_registry WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "user_id", "'default'"),
		colExprNotNull(cols, "role", "''"),
		colExpr(cols, "agent_name", "NULL"),
		colExprNotNull(cols, "status", "'active'"),
		colExpr(cols, "current_task", "NULL"),
		colExpr(cols, "last_heartbeat", "NULL"),
		colExpr(cols, "created_at", "NULL"),
		colExpr(cols, "task_start_time", "NULL"),
		colExpr(cols, "expected_duration_minutes", "NULL"),
		colExpr(cols, "task_hash", "NULL"),
		colExpr(cols, "loop_count", "0"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismAgentRegistryRow
		if err := rows.Scan(
			&r.ID, &r.Project, &r.UserID, &r.Role, &r.AgentName, &r.Status,
			&r.CurrentTask, &r.LastHeartbeat, &r.CreatedAt, &r.TaskStartTime,
			&r.ExpectedDurationMinutes, &r.TaskHash, &r.LoopCount,
		); err != nil {
			return err
		}
		dump.AgentRegistry = append(dump.AgentRegistry, r)
	}
	return rows.Err()
}

func exportPipelineRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "dark_factory_pipelines")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "dark_factory_pipelines")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM dark_factory_pipelines WHERE project IN %s ORDER BY id",
		colExprNotNull(cols, "id", "''"),
		colExprNotNull(cols, "project", "''"),
		colExprNotNull(cols, "user_id", "'default'"),
		colExprNotNull(cols, "status", "''"),
		colExprNotNull(cols, "current_step", "''"),
		colExprNotNull(cols, "iteration", "0"),
		colExpr(cols, "eval_revisions", "0"),
		colExprNotNull(cols, "started_at", "''"),
		colExprNotNull(cols, "updated_at", "''"),
		colExprNotNull(cols, "spec", "''"),
		colExpr(cols, "error", "NULL"),
		colExpr(cols, "last_heartbeat", "NULL"),
		colExpr(cols, "contract_payload", "NULL"),
		colExpr(cols, "notes", "NULL"),
		inClause,
	)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismPipelineRow
		if err := rows.Scan(
			&r.ID, &r.Project, &r.UserID, &r.Status, &r.CurrentStep, &r.Iteration,
			&r.EvalRevisions, &r.StartedAt, &r.UpdatedAt, &r.Spec, &r.Error,
			&r.LastHeartbeat, &r.ContractPayload, &r.Notes,
		); err != nil {
			return err
		}
		dump.DarkFactoryPipelines = append(dump.DarkFactoryPipelines, r)
	}
	return rows.Err()
}

func exportVerificationRows(db *sql.DB, inClause string, args []any, dump *PrismPortableDump) error {
	runsExist, err := sqliteTableExists(db, "verification_runs")
	if err != nil {
		return err
	}
	if runsExist {
		cols, err := sqliteTableColumns(db, "verification_runs")
		if err != nil {
			return err
		}
		query := fmt.Sprintf(
			"SELECT %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s FROM verification_runs WHERE project IN %s ORDER BY id",
			colExprNotNull(cols, "id", "''"),
			colExprNotNull(cols, "rubric_hash", "''"),
			colExprNotNull(cols, "project", "''"),
			colExprNotNull(cols, "conversation_id", "''"),
			colExprNotNull(cols, "run_at", "''"),
			colExprNotNull(cols, "passed", "0"),
			colExprNotNull(cols, "pass_rate", "0.0"),
			colExprNotNull(cols, "critical_failures", "0"),
			colExprNotNull(cols, "coverage_score", "0.0"),
			colExprNotNull(cols, "result_json", "'{}'"),
			colExprNotNull(cols, "gate_action", "''"),
			colExpr(cols, "gate_override", "NULL"),
			colExpr(cols, "override_reason", "NULL"),
			colExprNotNull(cols, "user_id", "'default'"),
			inClause,
		)
		rows, err := db.Query(query, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r PrismVerificationRunRow
			if err := rows.Scan(
				&r.ID, &r.RubricHash, &r.Project, &r.ConversationID, &r.RunAt,
				&r.Passed, &r.PassRate, &r.CriticalFailures, &r.CoverageScore,
				&r.ResultJSON, &r.GateAction, &r.GateOverride, &r.OverrideReason, &r.UserID,
			); err != nil {
				_ = rows.Close()
				return err
			}
			dump.VerificationRuns = append(dump.VerificationRuns, r)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
	}

	harnessesExist, err := sqliteTableExists(db, "verification_harnesses")
	if err != nil || !harnessesExist {
		return err
	}
	hCols, err := sqliteTableColumns(db, "verification_harnesses")
	if err != nil {
		return err
	}
	whereClause := "project IN " + inClause
	queryArgs := append([]any(nil), args...)
	if runsExist {
		whereClause = whereClause + " OR rubric_hash IN (SELECT DISTINCT rubric_hash FROM verification_runs WHERE project IN " + inClause + " AND rubric_hash IS NOT NULL AND rubric_hash != '')"
		queryArgs = append(queryArgs, args...)
	}
	hQuery := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s FROM verification_harnesses WHERE %s ORDER BY rubric_hash",
		colExprNotNull(hCols, "rubric_hash", "''"),
		colExprNotNull(hCols, "project", "''"),
		colExprNotNull(hCols, "conversation_id", "''"),
		colExprNotNull(hCols, "created_at", "''"),
		colExprNotNull(hCols, "min_pass_rate", "0.0"),
		colExprNotNull(hCols, "tests", "'[]'"),
		colExpr(hCols, "metadata", "NULL"),
		colExprNotNull(hCols, "user_id", "'default'"),
		whereClause,
	)
	hRows, err := db.Query(hQuery, queryArgs...)
	if err != nil {
		return err
	}
	defer hRows.Close()
	for hRows.Next() {
		var r PrismVerificationHarnessRow
		if err := hRows.Scan(&r.RubricHash, &r.Project, &r.ConversationID, &r.CreatedAt, &r.MinPassRate, &r.Tests, &r.Metadata, &r.UserID); err != nil {
			return err
		}
		dump.VerificationHarnesses = append(dump.VerificationHarnesses, r)
	}
	return hRows.Err()
}

func exportMemoryLinksRows(db *sql.DB, ledgerIDs map[string]bool, dump *PrismPortableDump) error {
	if len(ledgerIDs) == 0 {
		return nil
	}
	exists, err := sqliteTableExists(db, "memory_links")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "memory_links")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s FROM memory_links ORDER BY source_id, target_id, link_type",
		colExprNotNull(cols, "source_id", "''"),
		colExprNotNull(cols, "target_id", "''"),
		colExprNotNull(cols, "link_type", "''"),
		colExpr(cols, "strength", "1.0"),
		colExpr(cols, "metadata", "NULL"),
		colExpr(cols, "created_at", "NULL"),
		colExpr(cols, "last_traversed_at", "NULL"),
	)
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismMemoryLinkRow
		if err := rows.Scan(&r.SourceID, &r.TargetID, &r.LinkType, &r.Strength, &r.Metadata, &r.CreatedAt, &r.LastTraversedAt); err != nil {
			return err
		}
		if ledgerIDs[r.SourceID] && ledgerIDs[r.TargetID] {
			dump.MemoryLinks = append(dump.MemoryLinks, r)
		}
	}
	return rows.Err()
}

func exportMemoryAccessLogRows(db *sql.DB, ledgerIDs map[string]bool, dump *PrismPortableDump) error {
	if len(ledgerIDs) == 0 {
		return nil
	}
	exists, err := sqliteTableExists(db, "memory_access_log")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "memory_access_log")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s FROM memory_access_log ORDER BY entry_id, accessed_at",
		colExprNotNull(cols, "entry_id", "''"),
		colExprNotNull(cols, "accessed_at", "''"),
		colExpr(cols, "context_hash", "NULL"),
	)
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismMemoryAccessLogRow
		if err := rows.Scan(&r.EntryID, &r.AccessedAt, &r.ContextHash); err != nil {
			return err
		}
		if ledgerIDs[r.EntryID] {
			dump.MemoryAccessLog = append(dump.MemoryAccessLog, r)
		}
	}
	return rows.Err()
}

func exportHDCDictionaryRows(db *sql.DB, dump *PrismPortableDump) error {
	exists, err := sqliteTableExists(db, "hdc_dictionary")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "hdc_dictionary")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s FROM hdc_dictionary ORDER BY concept_name",
		colExprNotNull(cols, "concept_name", "''"),
		colExprNotNull(cols, "vector", "X''"),
		colExpr(cols, "prng_version", "1"),
	)
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r PrismHDCDictionaryRow
		if err := rows.Scan(&r.ConceptName, &r.Vector, &r.PRNGVersion); err != nil {
			return err
		}
		if r.Vector == nil {
			r.Vector = []byte{}
		}
		dump.HDCDictionary = append(dump.HDCDictionary, r)
	}
	return rows.Err()
}

func exportPrismConfigSettings(cfgDBPath string, env platform.Env, dump *PrismPortableDump) error {
	if err := rejectSymlinkDBFiles(cfgDBPath); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", sqliteFileURI(cfgDBPath, "mode=ro&_pragma=busy_timeout(5000)"))
	if err != nil {
		return fmt.Errorf("opening prism-config.db: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exists, err := sqliteTableExists(db, "system_settings")
	if err != nil || !exists {
		return err
	}
	cols, err := sqliteTableColumns(db, "system_settings")
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		"SELECT %s, %s, %s FROM system_settings ORDER BY key",
		colExprNotNull(cols, "key", "''"),
		colExprNotNull(cols, "value", "''"),
		colExpr(cols, "updated_at", "NULL"),
	)
	rows, err := db.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s PrismConfigSetting
		if err := rows.Scan(&s.Key, &s.Value, &s.UpdatedAt); err != nil {
			return err
		}
		if norm, changed := NormalizeHome([]byte(s.Value), env.HomeDir, env.GOOS); changed {
			s.Value = string(norm)
		}
		dump.ConfigSettings = append(dump.ConfigSettings, s)
	}
	return rows.Err()
}

func collectPrismMediaFiles(prismDir string, projects []string) ([]string, error) {
	mediaDir := filepath.Join(prismDir, "media")
	if err := backup.RejectSymlinkInChain(mediaDir); err != nil {
		return nil, err
	}
	info, err := os.Lstat(mediaDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil
	}

	hasFilter := len(projects) > 0
	filterSet := make(map[string]bool, len(projects))
	for _, p := range projects {
		if validatePrismProjectName(p) != nil {
			continue
		}
		filterSet[p] = true
	}

	var rels []string
	entries, err := os.ReadDir(mediaDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		projName := entry.Name()
		if validatePrismProjectName(projName) != nil {
			continue
		}
		if hasFilter && !filterSet[projName] {
			continue
		}
		projDir := filepath.Join(mediaDir, projName)
		pi, lErr := os.Lstat(projDir)
		if lErr != nil || !pi.IsDir() || pi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		_ = filepath.WalkDir(projDir, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			fi, fErr := os.Lstat(p)
			if fErr != nil || !fi.Mode().IsRegular() {
				return nil
			}
			rel, rErr := filepath.Rel(mediaDir, p)
			if rErr != nil {
				return nil
			}
			slashed := filepath.ToSlash(rel)
			if ValidateArchivePath("prism/media/"+slashed) == nil {
				rels = append(rels, slashed)
			}
			return nil
		})
	}
	sort.Strings(rels)
	return rels, nil
}

func isSQLiteBusyError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") || strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_locked")
}

func backupSQLiteOnline(srcPath, dstPath string) error {
	if err := rejectSymlinkDBFiles(srcPath); err != nil {
		return err
	}
	if _, err := ensureSecureDBFile(dstPath); err != nil {
		return err
	}
	srcDB, err := sql.Open("sqlite", sqliteFileURI(srcPath, "mode=ro&_pragma=busy_timeout(5000)"))
	if err != nil {
		return fmt.Errorf("opening source sqlite %s: %w", srcPath, err)
	}
	defer srcDB.Close()
	srcDB.SetMaxOpenConns(1)

	conn, err := srcDB.Conn(context.Background())
	if err != nil {
		return fmt.Errorf("getting sqlite conn for %s: %w", srcPath, err)
	}
	defer conn.Close()

	dstURI := sqliteFileURI(dstPath, "")
	err = conn.Raw(func(driverConn any) error {
		bc, ok := driverConn.(sqliteBackupConn)
		if !ok {
			return errors.New("sqlite driver connection does not support online backup")
		}
		b, err := bc.NewBackup(dstURI)
		if err != nil {
			return err
		}
		finished := false
		defer func() {
			if !finished {
				_ = b.Finish()
			}
		}()
		busyRetries := 0
		for {
			more, stepErr := b.Step(256)
			if stepErr != nil {
				if isSQLiteBusyError(stepErr) && busyRetries < 500 {
					busyRetries++
					time.Sleep(10 * time.Millisecond)
					continue
				}
				return stepErr
			}
			busyRetries = 0
			if !more {
				break
			}
		}
		finished = true
		return b.Finish()
	})
	if err != nil {
		return fmt.Errorf("online sqlite backup of %s: %w", srcPath, err)
	}
	return chmodSQLiteFiles0600(dstPath)
}

func ExportPrismFull(prismDir string, stagingDir string) (string, string, []string, error) {
	if err := rejectSymlinkDir(prismDir); err != nil {
		return "", "", nil, err
	}
	if err := rejectSymlinkDir(stagingDir); err != nil {
		return "", "", nil, err
	}
	if err := os.MkdirAll(stagingDir, 0700); err != nil {
		return "", "", nil, err
	}

	var stagedDataDB, stagedConfigDB string
	dataSrc := filepath.Join(prismDir, "data.db")
	if err := rejectSymlinkDBFiles(dataSrc); err != nil {
		return "", "", nil, err
	}
	if fi, err := os.Lstat(dataSrc); err == nil && fi.Mode().IsRegular() {
		dst := filepath.Join(stagingDir, "data.db")
		if err := backupSQLiteOnline(dataSrc, dst); err != nil {
			return "", "", nil, err
		}
		stagedDataDB = dst
	}

	cfgSrc := filepath.Join(prismDir, "prism-config.db")
	if err := rejectSymlinkDBFiles(cfgSrc); err != nil {
		return "", "", nil, err
	}
	if fi, err := os.Lstat(cfgSrc); err == nil && fi.Mode().IsRegular() {
		dst := filepath.Join(stagingDir, "prism-config.db")
		if err := backupSQLiteOnline(cfgSrc, dst); err != nil {
			return "", "", nil, err
		}
		stagedConfigDB = dst
	}

	mediaRels, err := collectPrismMediaFiles(prismDir, nil)
	if err != nil {
		return "", "", nil, err
	}
	return stagedDataDB, stagedConfigDB, mediaRels, nil
}

const prismTablesDDL = `
CREATE TABLE IF NOT EXISTS session_ledger (
  id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
  project TEXT NOT NULL,
  conversation_id TEXT NOT NULL DEFAULT '',
  user_id TEXT NOT NULL DEFAULT 'default',
  role TEXT NOT NULL DEFAULT 'global',
  summary TEXT NOT NULL DEFAULT '',
  title TEXT DEFAULT NULL,
  agent_name TEXT DEFAULT NULL,
  todos TEXT DEFAULT '[]',
  files_changed TEXT DEFAULT '[]',
  decisions TEXT DEFAULT '[]',
  keywords TEXT DEFAULT '[]',
  embedding F32_BLOB(768),
  is_rollup INTEGER DEFAULT 0,
  rollup_count INTEGER DEFAULT 0,
  archived_at TEXT DEFAULT NULL,
  session_date TEXT DEFAULT NULL,
  created_at TEXT DEFAULT (datetime('now')),
  deleted_at TEXT DEFAULT NULL,
  deleted_reason TEXT DEFAULT NULL,
  event_type TEXT DEFAULT 'session',
  confidence_score INTEGER DEFAULT NULL,
  importance INTEGER DEFAULT 0,
  embedding_compressed TEXT DEFAULT NULL,
  embedding_format TEXT DEFAULT NULL,
  embedding_turbo_radius REAL DEFAULT NULL,
  last_accessed_at TEXT DEFAULT NULL
);

CREATE TABLE IF NOT EXISTS session_handoffs (
  id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
  project TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT 'default',
  role TEXT NOT NULL DEFAULT 'global',
  last_summary TEXT DEFAULT NULL,
  pending_todo TEXT DEFAULT '[]',
  active_decisions TEXT DEFAULT '[]',
  keywords TEXT DEFAULT '[]',
  key_context TEXT DEFAULT NULL,
  active_branch TEXT DEFAULT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  metadata TEXT DEFAULT '{}',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now')),
  UNIQUE(project, user_id, role)
);

CREATE TABLE IF NOT EXISTS session_handoffs_history (
  id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
  project TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT 'default',
  version INTEGER NOT NULL,
  snapshot TEXT NOT NULL,
  branch TEXT NOT NULL DEFAULT 'main',
  created_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS semantic_knowledge (
  id TEXT PRIMARY KEY,
  project TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT '',
  concept TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  confidence REAL DEFAULT 0.5,
  instances INTEGER DEFAULT 1,
  related_entities TEXT DEFAULT '[]',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS sdm_state (
  project TEXT PRIMARY KEY,
  counters BLOB NOT NULL,
  updated_at TEXT DEFAULT (datetime('now')),
  address_version INTEGER DEFAULT 1
);

CREATE TABLE IF NOT EXISTS agent_registry (
  id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
  project TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT 'default',
  role TEXT NOT NULL,
  agent_name TEXT DEFAULT NULL,
  status TEXT NOT NULL DEFAULT 'active',
  current_task TEXT DEFAULT NULL,
  last_heartbeat TEXT DEFAULT (datetime('now')),
  created_at TEXT DEFAULT (datetime('now')),
  task_start_time TEXT DEFAULT NULL,
  expected_duration_minutes INTEGER DEFAULT NULL,
  task_hash TEXT DEFAULT NULL,
  loop_count INTEGER DEFAULT 0,
  UNIQUE(project, user_id, role)
);

CREATE TABLE IF NOT EXISTS dark_factory_pipelines (
  id TEXT PRIMARY KEY,
  project TEXT NOT NULL,
  user_id TEXT NOT NULL DEFAULT 'default',
  status TEXT NOT NULL,
  current_step TEXT NOT NULL,
  iteration INTEGER NOT NULL,
  eval_revisions INTEGER DEFAULT 0,
  started_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  spec TEXT NOT NULL,
  error TEXT,
  last_heartbeat TEXT,
  contract_payload TEXT,
  notes TEXT
);

CREATE TABLE IF NOT EXISTS verification_harnesses (
  rubric_hash TEXT PRIMARY KEY,
  project TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  min_pass_rate REAL NOT NULL,
  tests TEXT NOT NULL,
  metadata TEXT,
  user_id TEXT NOT NULL DEFAULT 'default'
);

CREATE TABLE IF NOT EXISTS verification_runs (
  id TEXT PRIMARY KEY,
  rubric_hash TEXT NOT NULL,
  project TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  run_at TEXT NOT NULL,
  passed INTEGER NOT NULL,
  pass_rate REAL NOT NULL,
  critical_failures INTEGER NOT NULL,
  coverage_score REAL NOT NULL,
  result_json TEXT NOT NULL,
  gate_action TEXT NOT NULL,
  gate_override INTEGER,
  override_reason TEXT,
  user_id TEXT NOT NULL DEFAULT 'default',
  FOREIGN KEY(rubric_hash) REFERENCES verification_harnesses(rubric_hash)
);

CREATE TABLE IF NOT EXISTS memory_links (
  source_id TEXT NOT NULL,
  target_id TEXT NOT NULL,
  link_type TEXT NOT NULL,
  strength REAL DEFAULT 1.0 CHECK (strength >= 0.0 AND strength <= 1.0),
  metadata TEXT,
  created_at TEXT DEFAULT (datetime('now')),
  last_traversed_at TEXT DEFAULT (datetime('now')),
  PRIMARY KEY (source_id, target_id, link_type),
  FOREIGN KEY (source_id) REFERENCES session_ledger(id) ON DELETE CASCADE,
  FOREIGN KEY (target_id) REFERENCES session_ledger(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS memory_access_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  entry_id TEXT NOT NULL,
  accessed_at TEXT NOT NULL DEFAULT (datetime('now')),
  context_hash TEXT DEFAULT NULL,
  FOREIGN KEY (entry_id) REFERENCES session_ledger(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS hdc_dictionary (
  concept_name TEXT PRIMARY KEY,
  vector BLOB NOT NULL,
  prng_version INTEGER DEFAULT 1
);

CREATE VIRTUAL TABLE IF NOT EXISTS ledger_fts USING fts5(
  project,
  summary,
  decisions,
  keywords,
  content='session_ledger',
  content_rowid='rowid'
);
`

const prismIndexesAndTriggersDDL = `
CREATE INDEX IF NOT EXISTS idx_ledger_project ON session_ledger(project);
CREATE INDEX IF NOT EXISTS idx_ledger_user ON session_ledger(user_id);
CREATE INDEX IF NOT EXISTS idx_ledger_created ON session_ledger(created_at);
CREATE INDEX IF NOT EXISTS idx_ledger_archived ON session_ledger(archived_at);
CREATE INDEX IF NOT EXISTS idx_ledger_deleted ON session_ledger(deleted_at);
CREATE INDEX IF NOT EXISTS idx_ledger_role ON session_ledger(role);
CREATE INDEX IF NOT EXISTS idx_ledger_event_type ON session_ledger(event_type);
CREATE INDEX IF NOT EXISTS idx_ledger_importance ON session_ledger(importance DESC);
CREATE INDEX IF NOT EXISTS idx_session_ledger_last_accessed ON session_ledger(last_accessed_at);
CREATE INDEX IF NOT EXISTS idx_history_project ON session_handoffs_history(project, user_id);
CREATE INDEX IF NOT EXISTS idx_history_version ON session_handoffs_history(project, version);
CREATE INDEX IF NOT EXISTS idx_registry_project ON agent_registry(project, user_id);
CREATE INDEX IF NOT EXISTS idx_semantic_project ON semantic_knowledge(project);
CREATE INDEX IF NOT EXISTS idx_mem_links_target ON memory_links(target_id);
CREATE INDEX IF NOT EXISTS idx_mem_links_type ON memory_links(link_type);
CREATE INDEX IF NOT EXISTS idx_mem_links_traversed ON memory_links(last_traversed_at);
CREATE INDEX IF NOT EXISTS idx_access_log_entry_time ON memory_access_log(entry_id, accessed_at DESC);
CREATE INDEX IF NOT EXISTS idx_access_log_time ON memory_access_log(accessed_at);
CREATE INDEX IF NOT EXISTS idx_pipelines_status ON dark_factory_pipelines(user_id, project, status);
CREATE INDEX IF NOT EXISTS idx_verification_runs_project ON verification_runs(project, run_at DESC);
CREATE INDEX IF NOT EXISTS idx_verification_runs_user ON verification_runs(user_id, project);

CREATE TRIGGER IF NOT EXISTS ledger_fts_insert AFTER INSERT ON session_ledger BEGIN
  INSERT INTO ledger_fts(rowid, project, summary, decisions, keywords)
  VALUES (new.rowid, new.project, new.summary, new.decisions, new.keywords);
END;

CREATE TRIGGER IF NOT EXISTS ledger_fts_delete AFTER DELETE ON session_ledger BEGIN
  INSERT INTO ledger_fts(ledger_fts, rowid, project, summary, decisions, keywords)
  VALUES ('delete', old.rowid, old.project, old.summary, old.decisions, old.keywords);
END;

CREATE TRIGGER IF NOT EXISTS ledger_fts_update AFTER UPDATE ON session_ledger BEGIN
  INSERT INTO ledger_fts(ledger_fts, rowid, project, summary, decisions, keywords)
  VALUES ('delete', old.rowid, old.project, old.summary, old.decisions, old.keywords);
  INSERT INTO ledger_fts(rowid, project, summary, decisions, keywords)
  VALUES (new.rowid, new.project, new.summary, new.decisions, new.keywords);
END;
`

const prismFullSchemaDDL = prismTablesDDL + "\n" + prismIndexesAndTriggersDDL

func ensurePrismTargetColumns(tx *sql.Tx) error {
	alterChecks := []struct {
		table string
		col   string
		ddl   string
	}{
		{"session_ledger", "conversation_id", "ALTER TABLE session_ledger ADD COLUMN conversation_id TEXT NOT NULL DEFAULT ''"},
		{"session_ledger", "user_id", "ALTER TABLE session_ledger ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"session_ledger", "role", "ALTER TABLE session_ledger ADD COLUMN role TEXT NOT NULL DEFAULT 'global'"},
		{"session_ledger", "summary", "ALTER TABLE session_ledger ADD COLUMN summary TEXT NOT NULL DEFAULT ''"},
		{"session_ledger", "title", "ALTER TABLE session_ledger ADD COLUMN title TEXT DEFAULT NULL"},
		{"session_ledger", "agent_name", "ALTER TABLE session_ledger ADD COLUMN agent_name TEXT DEFAULT NULL"},
		{"session_ledger", "todos", "ALTER TABLE session_ledger ADD COLUMN todos TEXT DEFAULT '[]'"},
		{"session_ledger", "files_changed", "ALTER TABLE session_ledger ADD COLUMN files_changed TEXT DEFAULT '[]'"},
		{"session_ledger", "decisions", "ALTER TABLE session_ledger ADD COLUMN decisions TEXT DEFAULT '[]'"},
		{"session_ledger", "keywords", "ALTER TABLE session_ledger ADD COLUMN keywords TEXT DEFAULT '[]'"},
		{"session_ledger", "embedding", "ALTER TABLE session_ledger ADD COLUMN embedding F32_BLOB(768)"},
		{"session_ledger", "is_rollup", "ALTER TABLE session_ledger ADD COLUMN is_rollup INTEGER DEFAULT 0"},
		{"session_ledger", "rollup_count", "ALTER TABLE session_ledger ADD COLUMN rollup_count INTEGER DEFAULT 0"},
		{"session_ledger", "archived_at", "ALTER TABLE session_ledger ADD COLUMN archived_at TEXT DEFAULT NULL"},
		{"session_ledger", "session_date", "ALTER TABLE session_ledger ADD COLUMN session_date TEXT DEFAULT NULL"},
		{"session_ledger", "created_at", "ALTER TABLE session_ledger ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"session_ledger", "deleted_at", "ALTER TABLE session_ledger ADD COLUMN deleted_at TEXT DEFAULT NULL"},
		{"session_ledger", "deleted_reason", "ALTER TABLE session_ledger ADD COLUMN deleted_reason TEXT DEFAULT NULL"},
		{"session_ledger", "event_type", "ALTER TABLE session_ledger ADD COLUMN event_type TEXT DEFAULT 'session'"},
		{"session_ledger", "confidence_score", "ALTER TABLE session_ledger ADD COLUMN confidence_score INTEGER DEFAULT NULL"},
		{"session_ledger", "importance", "ALTER TABLE session_ledger ADD COLUMN importance INTEGER DEFAULT 0"},
		{"session_ledger", "embedding_compressed", "ALTER TABLE session_ledger ADD COLUMN embedding_compressed TEXT DEFAULT NULL"},
		{"session_ledger", "embedding_format", "ALTER TABLE session_ledger ADD COLUMN embedding_format TEXT DEFAULT NULL"},
		{"session_ledger", "embedding_turbo_radius", "ALTER TABLE session_ledger ADD COLUMN embedding_turbo_radius REAL DEFAULT NULL"},
		{"session_ledger", "last_accessed_at", "ALTER TABLE session_ledger ADD COLUMN last_accessed_at TEXT DEFAULT NULL"},
		{"session_handoffs", "user_id", "ALTER TABLE session_handoffs ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"session_handoffs", "role", "ALTER TABLE session_handoffs ADD COLUMN role TEXT NOT NULL DEFAULT 'global'"},
		{"session_handoffs", "last_summary", "ALTER TABLE session_handoffs ADD COLUMN last_summary TEXT DEFAULT NULL"},
		{"session_handoffs", "pending_todo", "ALTER TABLE session_handoffs ADD COLUMN pending_todo TEXT DEFAULT '[]'"},
		{"session_handoffs", "active_decisions", "ALTER TABLE session_handoffs ADD COLUMN active_decisions TEXT DEFAULT '[]'"},
		{"session_handoffs", "keywords", "ALTER TABLE session_handoffs ADD COLUMN keywords TEXT DEFAULT '[]'"},
		{"session_handoffs", "key_context", "ALTER TABLE session_handoffs ADD COLUMN key_context TEXT DEFAULT NULL"},
		{"session_handoffs", "active_branch", "ALTER TABLE session_handoffs ADD COLUMN active_branch TEXT DEFAULT NULL"},
		{"session_handoffs", "version", "ALTER TABLE session_handoffs ADD COLUMN version INTEGER NOT NULL DEFAULT 1"},
		{"session_handoffs", "metadata", "ALTER TABLE session_handoffs ADD COLUMN metadata TEXT DEFAULT '{}'"},
		{"session_handoffs", "created_at", "ALTER TABLE session_handoffs ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"session_handoffs", "updated_at", "ALTER TABLE session_handoffs ADD COLUMN updated_at TEXT DEFAULT NULL"},
		{"session_handoffs_history", "branch", "ALTER TABLE session_handoffs_history ADD COLUMN branch TEXT NOT NULL DEFAULT 'main'"},
		{"session_handoffs_history", "created_at", "ALTER TABLE session_handoffs_history ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"agent_registry", "user_id", "ALTER TABLE agent_registry ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"agent_registry", "agent_name", "ALTER TABLE agent_registry ADD COLUMN agent_name TEXT DEFAULT NULL"},
		{"agent_registry", "current_task", "ALTER TABLE agent_registry ADD COLUMN current_task TEXT DEFAULT NULL"},
		{"agent_registry", "last_heartbeat", "ALTER TABLE agent_registry ADD COLUMN last_heartbeat TEXT DEFAULT NULL"},
		{"agent_registry", "created_at", "ALTER TABLE agent_registry ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"agent_registry", "task_start_time", "ALTER TABLE agent_registry ADD COLUMN task_start_time TEXT DEFAULT NULL"},
		{"agent_registry", "expected_duration_minutes", "ALTER TABLE agent_registry ADD COLUMN expected_duration_minutes INTEGER DEFAULT NULL"},
		{"agent_registry", "task_hash", "ALTER TABLE agent_registry ADD COLUMN task_hash TEXT DEFAULT NULL"},
		{"agent_registry", "loop_count", "ALTER TABLE agent_registry ADD COLUMN loop_count INTEGER DEFAULT 0"},
		{"sdm_state", "updated_at", "ALTER TABLE sdm_state ADD COLUMN updated_at TEXT DEFAULT NULL"},
		{"sdm_state", "address_version", "ALTER TABLE sdm_state ADD COLUMN address_version INTEGER DEFAULT 1"},
		{"hdc_dictionary", "prng_version", "ALTER TABLE hdc_dictionary ADD COLUMN prng_version INTEGER DEFAULT 1"},
		{"semantic_knowledge", "user_id", "ALTER TABLE semantic_knowledge ADD COLUMN user_id TEXT NOT NULL DEFAULT ''"},
		{"semantic_knowledge", "description", "ALTER TABLE semantic_knowledge ADD COLUMN description TEXT NOT NULL DEFAULT ''"},
		{"semantic_knowledge", "confidence", "ALTER TABLE semantic_knowledge ADD COLUMN confidence REAL DEFAULT 0.5"},
		{"semantic_knowledge", "instances", "ALTER TABLE semantic_knowledge ADD COLUMN instances INTEGER DEFAULT 1"},
		{"semantic_knowledge", "related_entities", "ALTER TABLE semantic_knowledge ADD COLUMN related_entities TEXT DEFAULT '[]'"},
		{"semantic_knowledge", "created_at", "ALTER TABLE semantic_knowledge ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"semantic_knowledge", "updated_at", "ALTER TABLE semantic_knowledge ADD COLUMN updated_at TEXT DEFAULT NULL"},
		{"dark_factory_pipelines", "user_id", "ALTER TABLE dark_factory_pipelines ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"dark_factory_pipelines", "eval_revisions", "ALTER TABLE dark_factory_pipelines ADD COLUMN eval_revisions INTEGER DEFAULT 0"},
		{"dark_factory_pipelines", "error", "ALTER TABLE dark_factory_pipelines ADD COLUMN error TEXT"},
		{"dark_factory_pipelines", "last_heartbeat", "ALTER TABLE dark_factory_pipelines ADD COLUMN last_heartbeat TEXT"},
		{"dark_factory_pipelines", "contract_payload", "ALTER TABLE dark_factory_pipelines ADD COLUMN contract_payload TEXT"},
		{"dark_factory_pipelines", "notes", "ALTER TABLE dark_factory_pipelines ADD COLUMN notes TEXT"},
		{"verification_harnesses", "metadata", "ALTER TABLE verification_harnesses ADD COLUMN metadata TEXT"},
		{"verification_harnesses", "user_id", "ALTER TABLE verification_harnesses ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"verification_runs", "gate_override", "ALTER TABLE verification_runs ADD COLUMN gate_override INTEGER"},
		{"verification_runs", "override_reason", "ALTER TABLE verification_runs ADD COLUMN override_reason TEXT"},
		{"verification_runs", "user_id", "ALTER TABLE verification_runs ADD COLUMN user_id TEXT NOT NULL DEFAULT 'default'"},
		{"memory_links", "strength", "ALTER TABLE memory_links ADD COLUMN strength REAL DEFAULT 1.0"},
		{"memory_links", "metadata", "ALTER TABLE memory_links ADD COLUMN metadata TEXT"},
		{"memory_links", "created_at", "ALTER TABLE memory_links ADD COLUMN created_at TEXT DEFAULT NULL"},
		{"memory_links", "last_traversed_at", "ALTER TABLE memory_links ADD COLUMN last_traversed_at TEXT DEFAULT NULL"},
		{"memory_access_log", "context_hash", "ALTER TABLE memory_access_log ADD COLUMN context_hash TEXT DEFAULT NULL"},
	}
	colCache := make(map[string]map[string]bool)
	for _, chk := range alterChecks {
		cols, ok := colCache[chk.table]
		if !ok {
			exists, err := sqliteTableExistsTx(tx, chk.table)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
			cols, err = sqliteTableColumnsTx(tx, chk.table)
			if err != nil {
				return err
			}
			colCache[chk.table] = cols
		}
		if !cols[chk.col] {
			if _, err := tx.Exec(chk.ddl); err != nil {
				return err
			}
			cols[chk.col] = true
			if chk.table == "semantic_knowledge" && chk.col == "description" && cols["rule"] {
				if _, err := tx.Exec("UPDATE semantic_knowledge SET description = rule WHERE description = '' AND rule IS NOT NULL"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateConflictMode(mode string) (string, error) {
	if mode == "" {
		return ConflictOverwrite, nil
	}
	switch mode {
	case ConflictOverwrite, ConflictSkip, ConflictMerge:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid conflict mode %q (expected overwrite, skip, or merge)", mode)
	}
}

func ImportPrismPortable(prismDir string, dump *PrismPortableDump, selectedProjects []string, conflictMode string, env platform.Env) (*PrismImportStats, error) {
	if dump == nil {
		return &PrismImportStats{}, nil
	}
	mode, err := validateConflictMode(conflictMode)
	if err != nil {
		return nil, err
	}
	if err := validatePrismDumpProjects(dump); err != nil {
		return nil, err
	}
	if err := rejectSymlinkDir(prismDir); err != nil {
		return nil, err
	}

	projFilter := make(map[string]bool, len(selectedProjects))
	for _, p := range selectedProjects {
		if err := validatePrismDBProjectName(p); err != nil {
			return nil, err
		}
		projFilter[p] = true
	}
	projectAllowed := func(p string) bool {
		if len(projFilter) == 0 {
			return true
		}
		return projFilter[p]
	}

	if err := CheckPrismDaemonActive(prismDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		return nil, err
	}

	dataDBPath := filepath.Join(prismDir, "data.db")
	existed, err := ensureSecureDBFile(dataDBPath)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", sqliteFileURI(dataDBPath, "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"))
	if err != nil {
		return nil, fmt.Errorf("opening target prism data.db: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if !existed {
		if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
			return nil, err
		}
		if _, err := db.Exec("PRAGMA synchronous=FULL"); err != nil {
			return nil, err
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if existed {
		hasVecIdx, idxErr := sqliteIndexExists(tx, "idx_ledger_embedding")
		if idxErr != nil {
			return nil, idxErr
		}
		if hasVecIdx {
			if _, err := tx.Exec("DROP INDEX IF EXISTS idx_ledger_embedding"); err != nil {
				return nil, fmt.Errorf("dropping libsql vector index: %w", err)
			}
			if _, err := tx.Exec("DROP TABLE IF EXISTS idx_ledger_embedding_shadow"); err != nil {
				return nil, fmt.Errorf("dropping libsql vector shadow table: %w", err)
			}
			if _, err := tx.Exec("DROP TABLE IF EXISTS libsql_vector_meta_shadow"); err != nil {
				return nil, fmt.Errorf("dropping libsql vector meta table: %w", err)
			}
		}
	}

	if _, err := tx.Exec(prismTablesDDL); err != nil {
		return nil, fmt.Errorf("ensuring prism tables: %w", err)
	}
	if err := ensurePrismTargetColumns(tx); err != nil {
		return nil, fmt.Errorf("ensuring prism columns: %w", err)
	}
	if _, err := tx.Exec(prismIndexesAndTriggersDDL); err != nil {
		return nil, fmt.Errorf("ensuring prism indexes and triggers: %w", err)
	}

	stats := &PrismImportStats{}
	importedProjects := make(map[string]bool)
	allowedLedgerIDs := make(map[string]bool)

	for _, r := range dump.SessionLedger {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		allowedLedgerIDs[r.ID] = true
		var stmt string
		if mode == ConflictSkip {
			stmt = `INSERT OR IGNORE INTO session_ledger (
				id, project, conversation_id, user_id, role, summary, title, agent_name,
				todos, files_changed, decisions, keywords, is_rollup, rollup_count,
				archived_at, session_date, created_at, deleted_at, deleted_reason,
				event_type, confidence_score, importance, embedding_compressed,
				embedding_format, embedding_turbo_radius, last_accessed_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		} else {
			stmt = `INSERT INTO session_ledger (
				id, project, conversation_id, user_id, role, summary, title, agent_name,
				todos, files_changed, decisions, keywords, is_rollup, rollup_count,
				archived_at, session_date, created_at, deleted_at, deleted_reason,
				event_type, confidence_score, importance, embedding_compressed,
				embedding_format, embedding_turbo_radius, last_accessed_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				project = excluded.project,
				conversation_id = excluded.conversation_id,
				user_id = excluded.user_id,
				role = excluded.role,
				summary = excluded.summary,
				title = excluded.title,
				agent_name = excluded.agent_name,
				todos = excluded.todos,
				files_changed = excluded.files_changed,
				decisions = excluded.decisions,
				keywords = excluded.keywords,
				is_rollup = excluded.is_rollup,
				rollup_count = excluded.rollup_count,
				archived_at = excluded.archived_at,
				session_date = excluded.session_date,
				created_at = excluded.created_at,
				deleted_at = excluded.deleted_at,
				deleted_reason = excluded.deleted_reason,
				event_type = excluded.event_type,
				confidence_score = excluded.confidence_score,
				importance = excluded.importance,
				embedding_compressed = excluded.embedding_compressed,
				embedding_format = excluded.embedding_format,
				embedding_turbo_radius = excluded.embedding_turbo_radius,
				last_accessed_at = excluded.last_accessed_at`
		}
		res, err := tx.Exec(
			stmt,
			r.ID, r.Project, r.ConversationID, r.UserID, r.Role, r.Summary, r.Title, r.AgentName,
			r.Todos, r.FilesChanged, r.Decisions, r.Keywords, r.IsRollup, r.RollupCount,
			r.ArchivedAt, r.SessionDate, r.CreatedAt, r.DeletedAt, r.DeletedReason,
			r.EventType, r.ConfidenceScore, r.Importance, r.EmbeddingCompressed,
			r.EmbeddingFormat, r.EmbeddingTurboRadius, r.LastAccessedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("importing session_ledger %s: %w", r.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.LedgerImported++
		}
	}

	for _, r := range dump.SessionHandoffs {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		changed, err := upsertSessionHandoff(tx, r, mode)
		if err != nil {
			return nil, fmt.Errorf("importing session_handoffs %s: %w", r.ID, err)
		}
		if changed {
			stats.HandoffsImported++
		}
	}

	for _, r := range dump.SessionHandoffHistory {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		stmt := `INSERT OR IGNORE INTO session_handoffs_history (id, project, user_id, version, snapshot, branch, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO session_handoffs_history (id, project, user_id, version, snapshot, branch, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET project=excluded.project, user_id=excluded.user_id, version=excluded.version, snapshot=excluded.snapshot, branch=excluded.branch, created_at=excluded.created_at`
		}
		res, err := tx.Exec(stmt, r.ID, r.Project, r.UserID, r.Version, r.Snapshot, r.Branch, r.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("importing session_handoffs_history %s: %w", r.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.HistoryImported++
		}
	}

	for _, r := range dump.SemanticKnowledge {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		stmt := `INSERT OR IGNORE INTO semantic_knowledge (id, project, user_id, concept, description, confidence, instances, related_entities, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO semantic_knowledge (id, project, user_id, concept, description, confidence, instances, related_entities, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET project=excluded.project, user_id=excluded.user_id, concept=excluded.concept, description=excluded.description, confidence=excluded.confidence, instances=excluded.instances, related_entities=excluded.related_entities, created_at=excluded.created_at, updated_at=excluded.updated_at`
		}
		res, err := tx.Exec(stmt, r.ID, r.Project, r.UserID, r.Concept, r.Description, r.Confidence, r.Instances, r.RelatedEntities, r.CreatedAt, r.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("importing semantic_knowledge %s: %w", r.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.KnowledgeImported++
		}
	}

	for _, r := range dump.SDMState {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		counters := r.Counters
		if counters == nil {
			counters = []byte{}
		}
		stmt := `INSERT OR IGNORE INTO sdm_state (project, counters, updated_at, address_version) VALUES (?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO sdm_state (project, counters, updated_at, address_version) VALUES (?, ?, ?, ?)
			ON CONFLICT(project) DO UPDATE SET counters=excluded.counters, updated_at=excluded.updated_at, address_version=excluded.address_version`
		}
		res, err := tx.Exec(stmt, r.Project, counters, r.UpdatedAt, r.AddressVersion)
		if err != nil {
			return nil, fmt.Errorf("importing sdm_state %s: %w", r.Project, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.SDMImported++
		}
	}

	for _, r := range dump.AgentRegistry {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		changed, err := upsertAgentRegistry(tx, r, mode)
		if err != nil {
			return nil, fmt.Errorf("importing agent_registry %s: %w", r.ID, err)
		}
		if changed {
			stats.AgentsImported++
		}
	}

	for _, r := range dump.DarkFactoryPipelines {
		if !projectAllowed(r.Project) {
			continue
		}
		importedProjects[r.Project] = true
		stmt := `INSERT OR IGNORE INTO dark_factory_pipelines (id, project, user_id, status, current_step, iteration, eval_revisions, started_at, updated_at, spec, error, last_heartbeat, contract_payload, notes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO dark_factory_pipelines (id, project, user_id, status, current_step, iteration, eval_revisions, started_at, updated_at, spec, error, last_heartbeat, contract_payload, notes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET project=excluded.project, user_id=excluded.user_id, status=excluded.status, current_step=excluded.current_step, iteration=excluded.iteration, eval_revisions=excluded.eval_revisions, started_at=excluded.started_at, updated_at=excluded.updated_at, spec=excluded.spec, error=excluded.error, last_heartbeat=excluded.last_heartbeat, contract_payload=excluded.contract_payload, notes=excluded.notes`
		}
		res, err := tx.Exec(stmt, r.ID, r.Project, r.UserID, r.Status, r.CurrentStep, r.Iteration, r.EvalRevisions, r.StartedAt, r.UpdatedAt, r.Spec, r.Error, r.LastHeartbeat, r.ContractPayload, r.Notes)
		if err != nil {
			return nil, fmt.Errorf("importing dark_factory_pipelines %s: %w", r.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.PipelinesImported++
		}
	}

	neededRubrics := make(map[string]bool)
	for _, run := range dump.VerificationRuns {
		if projectAllowed(run.Project) && run.RubricHash != "" {
			neededRubrics[run.RubricHash] = true
		}
	}

	for _, h := range dump.VerificationHarnesses {
		if !projectAllowed(h.Project) && !neededRubrics[h.RubricHash] {
			continue
		}
		if projectAllowed(h.Project) {
			importedProjects[h.Project] = true
		}
		stmt := `INSERT OR IGNORE INTO verification_harnesses (rubric_hash, project, conversation_id, created_at, min_pass_rate, tests, metadata, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO verification_harnesses (rubric_hash, project, conversation_id, created_at, min_pass_rate, tests, metadata, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(rubric_hash) DO UPDATE SET project=excluded.project, conversation_id=excluded.conversation_id, created_at=excluded.created_at, min_pass_rate=excluded.min_pass_rate, tests=excluded.tests, metadata=excluded.metadata, user_id=excluded.user_id`
		}
		res, err := tx.Exec(stmt, h.RubricHash, h.Project, h.ConversationID, h.CreatedAt, h.MinPassRate, h.Tests, h.Metadata, h.UserID)
		if err != nil {
			return nil, fmt.Errorf("importing verification_harnesses %s: %w", h.RubricHash, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.HarnessesImported++
		}
	}

	for _, run := range dump.VerificationRuns {
		if !projectAllowed(run.Project) {
			continue
		}
		importedProjects[run.Project] = true
		var harnessFound int
		if err := tx.QueryRow("SELECT 1 FROM verification_harnesses WHERE rubric_hash = ?", run.RubricHash).Scan(&harnessFound); err != nil {
			continue
		}
		stmt := `INSERT OR IGNORE INTO verification_runs (id, rubric_hash, project, conversation_id, run_at, passed, pass_rate, critical_failures, coverage_score, result_json, gate_action, gate_override, override_reason, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO verification_runs (id, rubric_hash, project, conversation_id, run_at, passed, pass_rate, critical_failures, coverage_score, result_json, gate_action, gate_override, override_reason, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET rubric_hash=excluded.rubric_hash, project=excluded.project, conversation_id=excluded.conversation_id, run_at=excluded.run_at, passed=excluded.passed, pass_rate=excluded.pass_rate, critical_failures=excluded.critical_failures, coverage_score=excluded.coverage_score, result_json=excluded.result_json, gate_action=excluded.gate_action, gate_override=excluded.gate_override, override_reason=excluded.override_reason, user_id=excluded.user_id`
		}
		res, err := tx.Exec(stmt, run.ID, run.RubricHash, run.Project, run.ConversationID, run.RunAt, run.Passed, run.PassRate, run.CriticalFailures, run.CoverageScore, run.ResultJSON, run.GateAction, run.GateOverride, run.OverrideReason, run.UserID)
		if err != nil {
			return nil, fmt.Errorf("importing verification_runs %s: %w", run.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.RunsImported++
		}
	}

	for _, link := range dump.MemoryLinks {
		if len(projFilter) > 0 && (!allowedLedgerIDs[link.SourceID] || !allowedLedgerIDs[link.TargetID]) {
			continue
		}
		if !ledgerIDExists(tx, link.SourceID) || !ledgerIDExists(tx, link.TargetID) {
			continue
		}
		stmt := `INSERT OR IGNORE INTO memory_links (source_id, target_id, link_type, strength, metadata, created_at, last_traversed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO memory_links (source_id, target_id, link_type, strength, metadata, created_at, last_traversed_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source_id, target_id, link_type) DO UPDATE SET strength=excluded.strength, metadata=excluded.metadata, created_at=excluded.created_at, last_traversed_at=excluded.last_traversed_at`
		}
		res, err := tx.Exec(stmt, link.SourceID, link.TargetID, link.LinkType, link.Strength, link.Metadata, link.CreatedAt, link.LastTraversedAt)
		if err != nil {
			return nil, fmt.Errorf("importing memory_links: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.LinksImported++
		}
	}

	for _, al := range dump.MemoryAccessLog {
		if len(projFilter) > 0 && !allowedLedgerIDs[al.EntryID] {
			continue
		}
		if !ledgerIDExists(tx, al.EntryID) {
			continue
		}
		var dup int
		err := tx.QueryRow(
			`SELECT 1 FROM memory_access_log WHERE entry_id = ? AND accessed_at = ? AND COALESCE(context_hash, '') = COALESCE(?, '') LIMIT 1`,
			al.EntryID, al.AccessedAt, al.ContextHash,
		).Scan(&dup)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		res, err := tx.Exec(
			`INSERT INTO memory_access_log (entry_id, accessed_at, context_hash) VALUES (?, ?, ?)`,
			al.EntryID, al.AccessedAt, al.ContextHash,
		)
		if err != nil {
			return nil, fmt.Errorf("importing memory_access_log: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.AccessLogsImported++
		}
	}

	for _, hdc := range dump.HDCDictionary {
		vec := hdc.Vector
		if vec == nil {
			vec = []byte{}
		}
		stmt := `INSERT OR IGNORE INTO hdc_dictionary (concept_name, vector, prng_version) VALUES (?, ?, ?)`
		if mode != ConflictSkip {
			stmt = `INSERT INTO hdc_dictionary (concept_name, vector, prng_version) VALUES (?, ?, ?)
			ON CONFLICT(concept_name) DO UPDATE SET vector=excluded.vector, prng_version=excluded.prng_version`
		}
		res, err := tx.Exec(stmt, hdc.ConceptName, vec, hdc.PRNGVersion)
		if err != nil {
			return nil, fmt.Errorf("importing hdc_dictionary %s: %w", hdc.ConceptName, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			stats.HDCDictImported++
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing prism import: %w", err)
	}
	committed = true
	if err := chmodSQLiteFiles0600(dataDBPath); err != nil {
		return nil, err
	}
	stats.ProjectsImported = len(importedProjects)

	if len(dump.ConfigSettings) > 0 {
		merged, err := importPrismConfigSettings(prismDir, dump.ConfigSettings, mode, env)
		if err != nil {
			return nil, err
		}
		stats.ConfigSettingsMerged = merged
	}

	return stats, nil
}

func ledgerIDExists(tx *sql.Tx, id string) bool {
	var found int
	return tx.QueryRow("SELECT 1 FROM session_ledger WHERE id = ? LIMIT 1", id).Scan(&found) == nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func parsePrismTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func comparePrismTimestamps(cur, inc string) int {
	c := strings.TrimSpace(cur)
	i := strings.TrimSpace(inc)
	if c == "" && i == "" {
		return 0
	}
	if c != "" && i == "" {
		return 1
	}
	if c == "" && i != "" {
		return -1
	}
	tc, okC := parsePrismTimestamp(c)
	ti, okI := parsePrismTimestamp(i)
	if okC && okI {
		if tc.After(ti) {
			return 1
		}
		if tc.Before(ti) {
			return -1
		}
		return 0
	}
	return strings.Compare(c, i)
}

func randomHexID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func upsertSessionHandoff(tx *sql.Tx, r PrismHandoffRow, mode string) (bool, error) {
	var existID string
	var existVer int64
	var existUpdated sql.NullString
	err := tx.QueryRow(
		"SELECT id, version, updated_at FROM session_handoffs WHERE project = ? AND user_id = ? AND role = ?",
		r.Project, r.UserID, r.Role,
	).Scan(&existID, &existVer, &existUpdated)
	if err == nil {
		if mode == ConflictSkip {
			return false, nil
		}
		if mode == ConflictMerge {
			cmp := comparePrismTimestamps(existUpdated.String, derefStr(r.UpdatedAt))
			if cmp > 0 {
				return false, nil
			}
			if cmp == 0 && existVer >= r.Version {
				return false, nil
			}
		}
		_, err := tx.Exec(
			`UPDATE session_handoffs SET last_summary=?, pending_todo=?, active_decisions=?, keywords=?, key_context=?, active_branch=?, version=?, metadata=?, created_at=?, updated_at=? WHERE id=?`,
			r.LastSummary, r.PendingTodo, r.ActiveDecisions, r.Keywords, r.KeyContext, r.ActiveBranch, r.Version, r.Metadata, r.CreatedAt, r.UpdatedAt, existID,
		)
		return err == nil, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	insertID := r.ID
	if insertID == "" {
		var genErr error
		insertID, genErr = randomHexID()
		if genErr != nil {
			return false, genErr
		}
	} else {
		var collision int
		idErr := tx.QueryRow("SELECT 1 FROM session_handoffs WHERE id = ?", insertID).Scan(&collision)
		if idErr == nil {
			var genErr error
			insertID, genErr = randomHexID()
			if genErr != nil {
				return false, genErr
			}
		} else if !errors.Is(idErr, sql.ErrNoRows) {
			return false, idErr
		}
	}

	_, err = tx.Exec(
		`INSERT INTO session_handoffs (id, project, user_id, role, last_summary, pending_todo, active_decisions, keywords, key_context, active_branch, version, metadata, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		insertID, r.Project, r.UserID, r.Role, r.LastSummary, r.PendingTodo, r.ActiveDecisions, r.Keywords, r.KeyContext, r.ActiveBranch, r.Version, r.Metadata, r.CreatedAt, r.UpdatedAt,
	)
	return err == nil, err
}

func upsertAgentRegistry(tx *sql.Tx, r PrismAgentRegistryRow, mode string) (bool, error) {
	var existID string
	var existHB sql.NullString
	err := tx.QueryRow(
		"SELECT id, last_heartbeat FROM agent_registry WHERE project = ? AND user_id = ? AND role = ?",
		r.Project, r.UserID, r.Role,
	).Scan(&existID, &existHB)
	if err == nil {
		if mode == ConflictSkip {
			return false, nil
		}
		if mode == ConflictMerge {
			if comparePrismTimestamps(existHB.String, derefStr(r.LastHeartbeat)) >= 0 {
				return false, nil
			}
		}
		_, err := tx.Exec(
			`UPDATE agent_registry SET agent_name=?, status=?, current_task=?, last_heartbeat=?, created_at=?, task_start_time=?, expected_duration_minutes=?, task_hash=?, loop_count=? WHERE id=?`,
			r.AgentName, r.Status, r.CurrentTask, r.LastHeartbeat, r.CreatedAt, r.TaskStartTime, r.ExpectedDurationMinutes, r.TaskHash, r.LoopCount, existID,
		)
		return err == nil, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	insertID := r.ID
	if insertID == "" {
		var genErr error
		insertID, genErr = randomHexID()
		if genErr != nil {
			return false, genErr
		}
	} else {
		var collision int
		idErr := tx.QueryRow("SELECT 1 FROM agent_registry WHERE id = ?", insertID).Scan(&collision)
		if idErr == nil {
			var genErr error
			insertID, genErr = randomHexID()
			if genErr != nil {
				return false, genErr
			}
		} else if !errors.Is(idErr, sql.ErrNoRows) {
			return false, idErr
		}
	}

	_, err = tx.Exec(
		`INSERT INTO agent_registry (id, project, user_id, role, agent_name, status, current_task, last_heartbeat, created_at, task_start_time, expected_duration_minutes, task_hash, loop_count) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		insertID, r.Project, r.UserID, r.Role, r.AgentName, r.Status, r.CurrentTask, r.LastHeartbeat, r.CreatedAt, r.TaskStartTime, r.ExpectedDurationMinutes, r.TaskHash, r.LoopCount,
	)
	return err == nil, err
}

func importPrismConfigSettings(prismDir string, settings []PrismConfigSetting, mode string, env platform.Env) (int, error) {
	if err := rejectSymlinkDir(prismDir); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		return 0, err
	}
	cfgDBPath := filepath.Join(prismDir, "prism-config.db")
	if _, err := ensureSecureDBFile(cfgDBPath); err != nil {
		return 0, err
	}
	db, err := sql.Open("sqlite", sqliteFileURI(cfgDBPath, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, fmt.Errorf("opening prism-config.db: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS system_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return 0, err
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	count := 0
	for _, s := range settings {
		val := s.Value
		trimmed := strings.TrimSpace(val)
		isJSON := len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed))
		if expanded, changed := ExpandHome([]byte(val), env.HomeDir, env.GOOS, isJSON); changed {
			val = string(expanded)
		}
		stmt := `INSERT OR IGNORE INTO system_settings (key, value, updated_at) VALUES (?, ?, COALESCE(?, CURRENT_TIMESTAMP))`
		if mode != ConflictSkip {
			stmt = `INSERT INTO system_settings (key, value, updated_at) VALUES (?, ?, COALESCE(?, CURRENT_TIMESTAMP))
			ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=COALESCE(excluded.updated_at, CURRENT_TIMESTAMP)`
		}
		res, err := tx.Exec(stmt, s.Key, val, s.UpdatedAt)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			count++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	committed = true
	if err := chmodSQLiteFiles0600(cfgDBPath); err != nil {
		return count, err
	}
	return count, nil
}

func removeSQLiteSidecars(dbPath string) {
	for _, sidecar := range []string{dbPath + "-wal", dbPath + "-shm"} {
		if fi, err := os.Lstat(sidecar); err == nil && fi.Mode().IsRegular() {
			_ = os.Remove(sidecar)
		}
	}
}

func installDBFileAtomic(srcPath, dstPath string) error {
	if err := rejectSymlinkDBFiles(dstPath); err != nil {
		return err
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := WriteStreamAtomic(dstPath, f, 0600); err != nil {
		return err
	}
	removeSQLiteSidecars(dstPath)
	return nil
}

func ImportPrismFull(prismDir string, stagedDataDB, stagedConfigDB string, conflictMode string, env platform.Env) error {
	mode, err := validateConflictMode(conflictMode)
	if err != nil {
		return err
	}
	if err := rejectSymlinkDir(prismDir); err != nil {
		return err
	}
	if err := CheckPrismDaemonActive(prismDir); err != nil {
		return err
	}
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		return err
	}

	targetDataDB := filepath.Join(prismDir, "data.db")
	if err := rejectSymlinkDBFiles(targetDataDB); err != nil {
		return err
	}
	targetDataExists := false
	if fi, err := os.Lstat(targetDataDB); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular sqlite file at %s", targetDataDB)
		}
		targetDataExists = true
	} else if !os.IsNotExist(err) {
		return err
	}

	targetCfgDB := filepath.Join(prismDir, "prism-config.db")
	if err := rejectSymlinkDBFiles(targetCfgDB); err != nil {
		return err
	}
	targetCfgExists := false
	if fi, err := os.Lstat(targetCfgDB); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular sqlite file at %s", targetCfgDB)
		}
		targetCfgExists = true
	} else if !os.IsNotExist(err) {
		return err
	}

	if mode == ConflictMerge && targetDataExists && stagedDataDB != "" {
		tmpExtractDir, err := os.MkdirTemp("", "sdlc-prism-merge-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmpExtractDir)
		if err := installDBFileAtomic(stagedDataDB, filepath.Join(tmpExtractDir, "data.db")); err != nil {
			return err
		}
		if stagedConfigDB != "" {
			if err := installDBFileAtomic(stagedConfigDB, filepath.Join(tmpExtractDir, "prism-config.db")); err != nil {
				return err
			}
		}
		dump, _, err := ExportPrismPortable(tmpExtractDir, nil, env)
		if err != nil {
			return fmt.Errorf("extracting staged full prism DB for merge: %w", err)
		}
		_, err = ImportPrismPortable(prismDir, dump, nil, ConflictMerge, env)
		return err
	}

	if stagedDataDB != "" {
		if mode == ConflictSkip && targetDataExists {
		} else {
			if err := installDBFileAtomic(stagedDataDB, targetDataDB); err != nil {
				return err
			}
		}
	}

	if stagedConfigDB != "" {
		if mode == ConflictSkip && targetCfgExists {
		} else if mode == ConflictMerge && targetCfgExists {
			var cfgDump PrismPortableDump
			if err := exportPrismConfigSettings(stagedConfigDB, env, &cfgDump); err != nil {
				return fmt.Errorf("extracting staged prism-config.db for merge: %w", err)
			}
			if _, err := importPrismConfigSettings(prismDir, cfgDump.ConfigSettings, ConflictMerge, env); err != nil {
				return err
			}
		} else {
			if err := installDBFileAtomic(stagedConfigDB, targetCfgDB); err != nil {
				return err
			}
		}
	}

	return nil
}

func checkpointPrismDBPassive(dbPath string) {
	if err := rejectSymlinkDBFiles(dbPath); err != nil {
		return
	}
	if fi, err := os.Lstat(dbPath); err != nil || !fi.Mode().IsRegular() {
		return
	}
	db, err := sql.Open("sqlite", sqliteFileURI(dbPath, "_pragma=busy_timeout(500)"))
	if err != nil {
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec("PRAGMA wal_checkpoint(PASSIVE)")
	_ = chmodSQLiteFiles0600(dbPath)
}
