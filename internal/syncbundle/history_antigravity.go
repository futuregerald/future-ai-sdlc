package syncbundle

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
)

func copyRegularFileToTemp(srcPath, dstPath string) error {
	fi, err := os.Lstat(srcPath)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular file %s", srcPath)
	}
	inF, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer inF.Close()
	openInfo, err := inF.Stat()
	if err != nil {
		return err
	}
	if !openInfo.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular file %s", srcPath)
	}

	outF, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(outF, inF)
	closeErr := outF.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func probeSQLiteReadable(db *sql.DB) error {
	var one int
	err := db.QueryRow("SELECT 1 FROM sqlite_master LIMIT 1").Scan(&one)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

func openSQLiteReadOnlyWithFallback(dbPath string) (*sql.DB, func(), error) {
	if err := rejectSymlinkDBFiles(dbPath); err != nil {
		return nil, nil, err
	}
	db, err := sql.Open("sqlite", sqliteFileURI(dbPath, "mode=ro&_pragma=busy_timeout(5000)"))
	if err == nil {
		db.SetMaxOpenConns(1)
		if probeErr := probeSQLiteReadable(db); probeErr == nil {
			return db, func() { _ = db.Close() }, nil
		}
		_ = db.Close()
	}

	tmpDir, err := os.MkdirTemp("", "sdlc-sqlite-ro-*")
	if err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(tmpDir, 0700); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	tmpDB := filepath.Join(tmpDir, "copy.db")
	if err := copyRegularFileToTemp(dbPath, tmpDB); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	walPath := dbPath + "-wal"
	if fi, lErr := os.Lstat(walPath); lErr == nil && fi.Mode().IsRegular() {
		if err := copyRegularFileToTemp(walPath, tmpDB+"-wal"); err != nil {
			_ = os.RemoveAll(tmpDir)
			return nil, nil, err
		}
	}

	tmpConn, err := sql.Open("sqlite", sqliteFileURI(tmpDB, "_pragma=query_only(ON)&_pragma=busy_timeout(5000)"))
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	tmpConn.SetMaxOpenConns(1)
	if probeErr := probeSQLiteReadable(tmpConn); probeErr != nil {
		_ = tmpConn.Close()
		_ = os.RemoveAll(tmpDir)
		return nil, nil, probeErr
	}
	cleanup := func() {
		_ = tmpConn.Close()
		_ = os.RemoveAll(tmpDir)
	}
	return tmpConn, cleanup, nil
}

func sqliteTableColumnOrder(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func extractAntigravityWorkspace(rawURIs string) string {
	trimmed := strings.TrimSpace(rawURIs)
	if trimmed == "" {
		return ""
	}
	first := trimmed
	if strings.HasPrefix(trimmed, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			first = ""
			for _, item := range arr {
				if t := strings.TrimSpace(item); t != "" {
					first = t
					break
				}
			}
		}
	}
	if first == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(first), "file://") {
		first = first[len("file://"):]
		if strings.HasPrefix(strings.ToLower(first), "localhost/") {
			first = first[len("localhost"):]
		}
	}
	if decoded, err := url.PathUnescape(first); err == nil {
		first = decoded
	}
	first = strings.ReplaceAll(first, `\`, "/")
	if len(first) >= 4 && first[0] == '/' && ((first[1] >= 'A' && first[1] <= 'Z') || (first[1] >= 'a' && first[1] <= 'z')) && first[2] == ':' && first[3] == '/' {
		first = first[1:]
	}
	if len(first) > 1 {
		trimmedRight := strings.TrimRight(first, "/")
		if trimmedRight != "" {
			first = trimmedRight
		}
	}
	return first
}

func workspaceBasename(ws string) string {
	if ws == "" {
		return ""
	}
	norm := strings.ReplaceAll(strings.TrimSpace(ws), `\`, "/")
	norm = strings.TrimRight(norm, "/")
	if norm == "" || (len(norm) == 2 && norm[1] == ':') {
		return ""
	}
	base := path.Base(norm)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	return base
}

func resolveAntigravityProjectSlug(wsPath, ftsWorkspace, ftsProject, projectID string) string {
	if base := workspaceBasename(wsPath); base != "" {
		if slug := sanitizeHistorySlug(base, 64, ""); slug != "" {
			return slug
		}
	}
	if strings.TrimSpace(ftsProject) != "" {
		if slug := sanitizeHistorySlug(ftsProject, 64, ""); slug != "" {
			return slug
		}
	}
	if strings.TrimSpace(ftsWorkspace) != "" {
		extracted := extractAntigravityWorkspace(ftsWorkspace)
		if base := workspaceBasename(extracted); base != "" {
			if slug := sanitizeHistorySlug(base, 64, ""); slug != "" {
				return slug
			}
		}
		if slug := sanitizeHistorySlug(ftsWorkspace, 64, ""); slug != "" {
			return slug
		}
	}
	pid := strings.TrimSpace(projectID)
	if pid != "" && !uuidPattern.MatchString(pid) {
		if slug := sanitizeHistorySlug(pid, 64, ""); slug != "" {
			return slug
		}
	}
	return "general"
}

func isSafeSingleSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." {
		return false
	}
	if strings.ContainsRune(seg, '\x00') || strings.Contains(seg, "/") || strings.Contains(seg, `\`) || strings.Contains(seg, "..") || strings.Contains(seg, ":") {
		return false
	}
	if isWindowsReservedName(seg) {
		return false
	}
	return true
}

func readAntigravityBrainArtifacts(brainRoot, conversationID string) []portableHistoryArtifact {
	if brainRoot == "" || !isSafeSingleSegment(conversationID) {
		return nil
	}
	convDir := filepath.Join(brainRoot, conversationID)
	if !isWithinBaseDir(brainRoot, convDir) {
		return nil
	}
	if err := backup.RejectSymlinkInChain(convDir); err != nil {
		return nil
	}
	dInfo, err := os.Lstat(convDir)
	if err != nil || !dInfo.IsDir() || dInfo.Mode()&os.ModeSymlink != 0 {
		return nil
	}

	artifactNames := []string{"task.md", "implementation_plan.md", "walkthrough.md"}
	var out []portableHistoryArtifact
	for _, name := range artifactNames {
		artPath := filepath.Join(convDir, name)
		if !isWithinBaseDir(convDir, artPath) {
			continue
		}
		if err := backup.RejectSymlinkInChain(artPath); err != nil {
			continue
		}
		fi, lErr := os.Lstat(artPath)
		if lErr != nil || !fi.Mode().IsRegular() {
			continue
		}
		f, oErr := os.Open(artPath)
		if oErr != nil {
			continue
		}
		raw, rErr := io.ReadAll(io.LimitReader(f, MaxBrainArtifactBytes+1))
		_ = f.Close()
		if rErr != nil {
			continue
		}
		text := string(raw)
		if len(raw) > MaxBrainArtifactBytes {
			trimmed, _ := truncateUTF8(text, MaxBrainArtifactBytes)
			text = trimmed + "\n\n> [Truncated: artifact exceeded 256 KiB limit]\n"
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, portableHistoryArtifact{
			Name:    name,
			Content: text,
		})
	}
	return out
}

func hasAntigravityBrainArtifacts(brainRoot, conversationID string) bool {
	if brainRoot == "" || !isSafeSingleSegment(conversationID) {
		return false
	}
	convDir := filepath.Join(brainRoot, conversationID)
	if !isWithinBaseDir(brainRoot, convDir) {
		return false
	}
	if err := backup.RejectSymlinkInChain(convDir); err != nil {
		return false
	}
	dInfo, err := os.Lstat(convDir)
	if err != nil || !dInfo.IsDir() || dInfo.Mode()&os.ModeSymlink != 0 {
		return false
	}
	for _, name := range []string{"task.md", "implementation_plan.md", "walkthrough.md"} {
		artPath := filepath.Join(convDir, name)
		if !isWithinBaseDir(convDir, artPath) {
			continue
		}
		if err := backup.RejectSymlinkInChain(artPath); err != nil {
			continue
		}
		if fi, lErr := os.Lstat(artPath); lErr == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			return true
		}
	}
	return false
}

type agFTSData struct {
	chunks     []string
	totalBytes int
	capped     bool
	workspace  string
	project    string
}

func appendBoundedFTSChunk(entry *agFTSData, content string) {
	if entry.capped || strings.TrimSpace(content) == "" {
		return
	}
	sepLen := 0
	if len(entry.chunks) > 0 {
		sepLen = 2
	}
	remaining := maxExtractedTextBytes - entry.totalBytes - sepLen
	if remaining <= 0 {
		entry.capped = true
		return
	}
	if len(content) > remaining {
		trimmed, _ := truncateUTF8(content, remaining)
		if strings.TrimSpace(trimmed) != "" {
			entry.chunks = append(entry.chunks, trimmed)
			entry.totalBytes += sepLen + len(trimmed)
		}
		entry.capped = true
		return
	}
	entry.chunks = append(entry.chunks, content)
	entry.totalBytes += sepLen + len(content)
}

func loadAntigravityFTSData(db *sql.DB, idsOnly bool) (map[string]*agFTSData, error) {
	result := make(map[string]*agFTSData)

	ftsExists, err := sqliteTableExists(db, "conversations_fts")
	if err != nil {
		return nil, err
	}
	var ftsOrder []string
	if ftsExists {
		ftsOrder, _ = sqliteTableColumnOrder(db, "conversations_fts")
	}

	var ftsQueryErr error
	if ftsExists && len(ftsOrder) > 0 {
		cols := make(map[string]bool, len(ftsOrder))
		for _, c := range ftsOrder {
			cols[c] = true
		}
		if cols["conversation_id"] {
			ftsQueryErr = queryAntigravityFTSTable(db, cols, idsOnly, result)
			if ftsQueryErr == nil {
				return result, nil
			}
		}
	}

	result = make(map[string]*agFTSData)

	shadowExists, err := sqliteTableExists(db, "conversations_fts_content")
	if err != nil {
		return nil, err
	}
	if !shadowExists {
		if ftsQueryErr != nil {
			return nil, ftsQueryErr
		}
		return result, nil
	}
	shadowCols, err := sqliteTableColumns(db, "conversations_fts_content")
	if err != nil {
		return nil, err
	}

	colMap := make(map[string]string)
	if len(ftsOrder) > 0 {
		for idx, logicalName := range ftsOrder {
			cName := fmt.Sprintf("c%d", idx)
			if shadowCols[cName] {
				colMap[logicalName] = cName
			}
		}
	} else {
		if shadowCols["c0"] {
			colMap["conversation_id"] = "c0"
		}
		if shadowCols["c2"] {
			colMap["chunk_index"] = "c1"
			colMap["content"] = "c2"
		} else if shadowCols["c1"] {
			colMap["content"] = "c1"
		}
	}

	convCol := colMap["conversation_id"]
	if convCol == "" {
		if ftsQueryErr != nil {
			return nil, ftsQueryErr
		}
		return result, nil
	}
	contentCol := firstNonEmpty(colMap["content"], colMap["body"], colMap["text"])
	chunkCol := colMap["chunk_index"]
	wsCol := colMap["workspace"]
	projCol := colMap["project"]

	if idsOnly {
		if contentCol == "" {
			return result, nil
		}
		selWS := "''"
		if wsCol != "" {
			selWS = "COALESCE(" + wsCol + ", '')"
		}
		selProj := "''"
		if projCol != "" {
			selProj = "COALESCE(" + projCol + ", '')"
		}
		nonEmptyFilter := "TRIM(COALESCE(" + contentCol + ", ''), ' ' || char(9) || char(10) || char(13)) != ''"
		rows, qErr := db.Query("SELECT COALESCE(" + convCol + ", ''), " + selWS + ", " + selProj + " FROM conversations_fts_content WHERE " + convCol + " IS NOT NULL AND " + convCol + " != '' AND " + nonEmptyFilter)
		if qErr != nil {
			return nil, qErr
		}
		defer rows.Close()
		for rows.Next() {
			var cid, ws, proj string
			if sErr := rows.Scan(&cid, &ws, &proj); sErr == nil && cid != "" {
				entry, ok := result[cid]
				if !ok {
					entry = &agFTSData{}
					result[cid] = entry
				}
				if entry.workspace == "" && strings.TrimSpace(ws) != "" {
					entry.workspace = ws
				}
				if entry.project == "" && strings.TrimSpace(proj) != "" {
					entry.project = proj
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return result, nil
	}

	selContent := "''"
	if contentCol != "" {
		selContent = "COALESCE(" + contentCol + ", '')"
	}
	selWS := "''"
	if wsCol != "" {
		selWS = "COALESCE(" + wsCol + ", '')"
	}
	selProj := "''"
	if projCol != "" {
		selProj = "COALESCE(" + projCol + ", '')"
	}
	orderClause := "ORDER BY COALESCE(" + convCol + ", '') ASC, rowid ASC"
	if chunkCol != "" {
		orderClause = "ORDER BY COALESCE(" + convCol + ", '') ASC, CAST(COALESCE(" + chunkCol + ", '0') AS INTEGER) ASC, rowid ASC"
	}

	q := "SELECT COALESCE(" + convCol + ", ''), " + selContent + ", " + selWS + ", " + selProj + " FROM conversations_fts_content " + orderClause
	rows, qErr := db.Query(q)
	if qErr != nil {
		return nil, qErr
	}
	defer rows.Close()
	for rows.Next() {
		var cid, content, ws, proj string
		if sErr := rows.Scan(&cid, &content, &ws, &proj); sErr != nil {
			continue
		}
		if cid == "" {
			continue
		}
		entry, ok := result[cid]
		if !ok {
			entry = &agFTSData{}
			result[cid] = entry
		}
		appendBoundedFTSChunk(entry, content)
		if entry.workspace == "" && strings.TrimSpace(ws) != "" {
			entry.workspace = ws
		}
		if entry.project == "" && strings.TrimSpace(proj) != "" {
			entry.project = proj
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func queryAntigravityFTSTable(db *sql.DB, cols map[string]bool, idsOnly bool, out map[string]*agFTSData) error {
	contentCol := ""
	for _, cand := range []string{"content", "body", "text"} {
		if cols[cand] {
			contentCol = cand
			break
		}
	}
	if idsOnly {
		if contentCol == "" {
			return nil
		}
		selWS := colExprNotNull(cols, "workspace", "''")
		selProj := colExprNotNull(cols, "project", "''")
		nonEmptyFilter := "TRIM(COALESCE(" + contentCol + ", ''), ' ' || char(9) || char(10) || char(13)) != ''"
		rows, err := db.Query("SELECT COALESCE(conversation_id, ''), " + selWS + ", " + selProj + " FROM conversations_fts WHERE conversation_id IS NOT NULL AND conversation_id != '' AND " + nonEmptyFilter)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var cid, ws, proj string
			if sErr := rows.Scan(&cid, &ws, &proj); sErr == nil && cid != "" {
				entry, ok := out[cid]
				if !ok {
					entry = &agFTSData{}
					out[cid] = entry
				}
				if entry.workspace == "" && strings.TrimSpace(ws) != "" {
					entry.workspace = ws
				}
				if entry.project == "" && strings.TrimSpace(proj) != "" {
					entry.project = proj
				}
			}
		}
		return rows.Err()
	}

	selContent := "''"
	if contentCol != "" {
		selContent = "COALESCE(" + contentCol + ", '')"
	}
	selWS := colExprNotNull(cols, "workspace", "''")
	selProj := colExprNotNull(cols, "project", "''")
	orderClause := "ORDER BY COALESCE(conversation_id, '') ASC, rowid ASC"
	if cols["chunk_index"] {
		orderClause = "ORDER BY COALESCE(conversation_id, '') ASC, CAST(COALESCE(chunk_index, '0') AS INTEGER) ASC, rowid ASC"
	}

	q := "SELECT COALESCE(conversation_id, ''), " + selContent + ", " + selWS + ", " + selProj + " FROM conversations_fts " + orderClause
	rows, err := db.Query(q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, content, ws, proj string
		if sErr := rows.Scan(&cid, &content, &ws, &proj); sErr != nil {
			continue
		}
		if cid == "" {
			continue
		}
		entry, ok := out[cid]
		if !ok {
			entry = &agFTSData{}
			out[cid] = entry
		}
		appendBoundedFTSChunk(entry, content)
		if entry.workspace == "" && strings.TrimSpace(ws) != "" {
			entry.workspace = ws
		}
		if entry.project == "" && strings.TrimSpace(proj) != "" {
			entry.project = proj
		}
	}
	return rows.Err()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func discoverAntigravityPortableHistory(env platform.Env) ([]PortableHistoryProjectInfo, int, int64, error) {
	if env.HomeDir == "" {
		return nil, 0, 0, nil
	}
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	fi, err := os.Lstat(dbPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, 0, nil
		}
		return nil, 0, 0, err
	}
	if !fi.Mode().IsRegular() {
		return nil, 0, 0, nil
	}

	db, cleanup, err := openSQLiteReadOnlyWithFallback(dbPath)
	if err != nil {
		return nil, 0, 0, err
	}
	defer cleanup()

	exists, err := sqliteTableExists(db, "conversation_summaries")
	if err != nil || !exists {
		return nil, 0, 0, err
	}
	cols, err := sqliteTableColumns(db, "conversation_summaries")
	if err != nil || !cols["id"] {
		return nil, 0, 0, err
	}

	ftsIDs, err := loadAntigravityFTSData(db, true)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("loading antigravity FTS index: %w", err)
	}
	brainRoot := filepath.Join(agDir, "brain")

	q := "SELECT COALESCE(id, ''), " +
		colExprNotNull(cols, "preview", "''") + ", " +
		colExprNotNull(cols, "summary", "''") + ", " +
		colExprNotNull(cols, "workspace_uris", "''") + ", " +
		colExprNotNull(cols, "project_id", "''") +
		" FROM conversation_summaries"
	rows, err := db.Query(q)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	projMap := make(map[string]*PortableHistoryProjectInfo)
	totalItems := 0
	for rows.Next() {
		var id, preview, summary, wsURIs, projID string
		if sErr := rows.Scan(&id, &preview, &summary, &wsURIs, &projID); sErr != nil {
			continue
		}
		if id == "" {
			continue
		}
		ftsEntry := ftsIDs[id]
		hasFTS := ftsEntry != nil
		hasText := strings.TrimSpace(preview) != "" || strings.TrimSpace(summary) != ""
		if !hasText && !hasFTS && !hasAntigravityBrainArtifacts(brainRoot, id) {
			continue
		}
		ws := extractAntigravityWorkspace(wsURIs)
		ftsWS, ftsProj := "", ""
		if ftsEntry != nil {
			ftsWS = ftsEntry.workspace
			ftsProj = ftsEntry.project
		}
		projSlug := resolveAntigravityProjectSlug(ws, ftsWS, ftsProj, projID)
		p, ok := projMap[projSlug]
		if !ok {
			p = &PortableHistoryProjectInfo{Name: projSlug, Harness: FlowIDAntigravity}
			projMap[projSlug] = p
		}
		p.TranscriptCount++
		totalItems++
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, err
	}

	var estPerItem int64
	if totalItems > 0 {
		estPerItem = fi.Size() / int64(totalItems)
	}
	out := make([]PortableHistoryProjectInfo, 0, len(projMap))
	for _, p := range projMap {
		p.EstimatedBytes = estPerItem * int64(p.TranscriptCount)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, totalItems, fi.Size(), nil
}

func extractAntigravityPortableHistory(env platform.Env, includes, excludes []string) ([]portableHistoryRecord, []string, error) {
	if env.HomeDir == "" {
		return nil, nil, nil
	}
	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	fi, err := os.Lstat(dbPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("refusing non-regular antigravity db %s", dbPath)
	}
	dbMtime := fi.ModTime().UTC()

	db, cleanup, err := openSQLiteReadOnlyWithFallback(dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("opening antigravity conversation_summaries.db: %w", err)
	}
	defer cleanup()

	exists, err := sqliteTableExists(db, "conversation_summaries")
	if err != nil {
		return nil, nil, err
	}
	if !exists {
		return nil, nil, nil
	}
	cols, err := sqliteTableColumns(db, "conversation_summaries")
	if err != nil || !cols["id"] {
		return nil, nil, err
	}

	var warnings []string
	ftsMap, ftsErr := loadAntigravityFTSData(db, false)
	if ftsErr != nil {
		warnings = append(warnings, fmt.Sprintf("antigravity FTS transcript load failed (exporting summaries/artifacts only): %v", ftsErr))
		ftsMap = make(map[string]*agFTSData)
	}
	brainRoot := filepath.Join(agDir, "brain")
	goos := env.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	q := "SELECT COALESCE(id, ''), " +
		colExprNotNull(cols, "title", "''") + ", " +
		colExprNotNull(cols, "preview", "''") + ", " +
		colExprNotNull(cols, "summary", "''") + ", " +
		colExprNotNull(cols, "workspace_uris", "''") + ", " +
		colExprNotNull(cols, "project_id", "''") + ", " +
		colExprNotNull(cols, "created_at", "''") + ", " +
		colExprNotNull(cols, "updated_at", "''") + ", " +
		colExprNotNull(cols, "last_user_input_time", "''") +
		" FROM conversation_summaries"
	rows, err := db.Query(q)
	if err != nil {
		return nil, warnings, err
	}
	defer rows.Close()

	var recs []portableHistoryRecord
	for rows.Next() {
		var id, title, preview, summary, wsURIs, projID, createdRaw, updatedRaw, lastInputRaw string
		if sErr := rows.Scan(&id, &title, &preview, &summary, &wsURIs, &projID, &createdRaw, &updatedRaw, &lastInputRaw); sErr != nil {
			continue
		}
		if id == "" {
			continue
		}
		ftsEntry := ftsMap[id]
		delete(ftsMap, id)

		var ftsWS, ftsProj string
		if ftsEntry != nil {
			ftsWS = ftsEntry.workspace
			ftsProj = ftsEntry.project
		}
		ws := extractAntigravityWorkspace(wsURIs)
		projSlug := resolveAntigravityProjectSlug(ws, ftsWS, ftsProj, projID)
		if !matchHistoryProject(projSlug, includes, excludes) {
			continue
		}

		var transcript string
		if ftsEntry != nil {
			transcript = strings.TrimSpace(strings.Join(ftsEntry.chunks, "\n\n"))
		}
		summaryText := strings.TrimSpace(summary)
		if summaryText == "" {
			summaryText = strings.TrimSpace(preview)
		}
		artifacts := readAntigravityBrainArtifacts(brainRoot, id)
		if transcript == "" && summaryText == "" && len(artifacts) == 0 {
			continue
		}

		normWS := normalizeWorkspaceHome(ws, env.HomeDir, goos)

		createdAt, _ := parseFlexibleTimestamp(createdRaw)
		updatedAt, ok := parseFlexibleTimestamp(updatedRaw)
		if !ok {
			updatedAt, ok = parseFlexibleTimestamp(lastInputRaw)
		}
		if !ok && isValidHistoryTime(createdAt) {
			updatedAt = createdAt
			ok = true
		}
		if !ok {
			if isValidHistoryTime(dbMtime) {
				updatedAt = dbMtime
			} else {
				updatedAt = time.Unix(0, 0).UTC()
			}
		}

		finalTitle := truncateRunes(title, MaxHistoryTitleRunes)
		if finalTitle == "" {
			finalTitle = firstSnippetLine(summaryText, 80)
		}
		if finalTitle == "" {
			finalTitle = firstSnippetLine(transcript, 80)
		}
		if finalTitle == "" {
			finalTitle = "Untitled Session"
		}
		finalTitle = truncateRunes(finalTitle, MaxHistoryTitleRunes)

		recs = append(recs, portableHistoryRecord{
			Harness:         FlowIDAntigravity,
			ConversationID:  id,
			Project:         projSlug,
			Title:           finalTitle,
			CreatedAt:       createdAt,
			UpdatedAt:       updatedAt,
			SourceWorkspace: normWS,
			Summary:         summaryText,
			Transcript:      transcript,
			Artifacts:       artifacts,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, warnings, err
	}
	return recs, warnings, nil
}

func firstSnippetLine(text string, maxRunes int) string {
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		r := []rune(line)
		if maxRunes > 0 && len(r) > maxRunes {
			return strings.TrimSpace(string(r[:maxRunes]))
		}
		return line
	}
	return ""
}
