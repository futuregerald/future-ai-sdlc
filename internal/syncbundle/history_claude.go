package syncbundle

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/futuregerald/future-ai-sdlc/internal/platform"
)

type claudeJSONLRecord struct {
	Type        string `json:"type"`
	SessionID   string `json:"sessionId"`
	CWD         string `json:"cwd"`
	Timestamp   any    `json:"timestamp"`
	IsMeta      bool   `json:"isMeta"`
	IsSidechain bool   `json:"isSidechain"`
	CustomTitle string `json:"customTitle"`
	AITitle     string `json:"aiTitle"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Message     *struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

func readBoundedJSONLLine(r *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var buf []byte
	oversized := false
	for {
		frag, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			if !oversized {
				if len(buf)+len(frag) > maxBytes {
					oversized = true
					buf = nil
				} else {
					buf = append(buf, frag...)
				}
			}
			continue
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, oversized, err
		}
		if !oversized {
			if len(buf)+len(frag) > maxBytes {
				oversized = true
				buf = nil
			} else if len(frag) > 0 {
				buf = append(buf, frag...)
			}
		}
		if oversized {
			return nil, true, err
		}
		buf = bytes.TrimRight(buf, "\r\n")
		return buf, false, err
	}
}

func extractClaudeMessageText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil {
			return strings.TrimSpace(s)
		}
		return ""
	}
	if trimmed[0] == '[' {
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(trimmed, &blocks); err != nil {
			return ""
		}
		var parts []string
		for _, blk := range blocks {
			if blk.Type == "text" {
				if t := strings.TrimSpace(blk.Text); t != "" {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

func claudeRecordTimestamp(raw any) (time.Time, bool) {
	if raw == nil {
		return time.Time{}, false
	}
	switch v := raw.(type) {
	case string:
		return parseFlexibleTimestamp(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return time.Time{}, false
		}
		return parseFlexibleTimestamp(strconv.FormatFloat(v, 'f', -1, 64))
	default:
		return parseFlexibleTimestamp(fmt.Sprint(v))
	}
}

func isASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func isEncodedHomeSep(b byte) bool {
	return b == '-' || b == '_' || b == '.' || b == '/' || b == '\\' || b == ':'
}

func splitHomeTokens(homeDir string) []string {
	var tokens []string
	start := -1
	for i := 0; i < len(homeDir); i++ {
		if isASCIIAlnum(homeDir[i]) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			tokens = append(tokens, homeDir[start:i])
			start = -1
		}
	}
	if start >= 0 {
		tokens = append(tokens, homeDir[start:])
	}
	return tokens
}

func stripEncodedHomePrefix(encoded, homeDir, goos string) string {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" || isRootOrEmptyHome(homeDir) {
		return trimmed
	}
	homeTokens := splitHomeTokens(homeDir)
	if len(homeTokens) == 0 {
		return trimmed
	}
	caseInsensitive := isCaseInsensitiveOS(goos)
	pos := 0
	for pos < len(trimmed) && isEncodedHomeSep(trimmed[pos]) {
		pos++
	}
	for idx, tok := range homeTokens {
		if idx > 0 {
			sepStart := pos
			for pos < len(trimmed) && isEncodedHomeSep(trimmed[pos]) {
				pos++
			}
			if pos == sepStart {
				return trimmed
			}
		}
		if pos+len(tok) > len(trimmed) {
			return trimmed
		}
		seg := trimmed[pos : pos+len(tok)]
		if caseInsensitive {
			if !strings.EqualFold(seg, tok) {
				return trimmed
			}
		} else if seg != tok {
			return trimmed
		}
		pos += len(tok)
	}
	if pos < len(trimmed) && !isEncodedHomeSep(trimmed[pos]) {
		return trimmed
	}
	for pos < len(trimmed) && isEncodedHomeSep(trimmed[pos]) {
		pos++
	}
	return trimmed[pos:]
}

func resolveClaudeProjectSlug(cwd, encodedParentDir, homeDir, goos string) string {
	if base := workspaceBasename(cwd); base != "" {
		if slug := sanitizeHistorySlug(base, 64, ""); slug != "" {
			return slug
		}
	}
	if stripped := stripEncodedHomePrefix(encodedParentDir, homeDir, goos); stripped != "" {
		if slug := sanitizeHistorySlug(stripped, 64, ""); slug != "" {
			return slug
		}
	}
	return "general"
}

func extractCWDFromRawPrefix(prefix []byte) string {
	key := []byte(`"cwd"`)
	offset := 0
	for {
		idx := bytes.Index(prefix[offset:], key)
		if idx < 0 {
			return ""
		}
		pos := offset + idx + len(key)
		for pos < len(prefix) && (prefix[pos] == ' ' || prefix[pos] == '\t' || prefix[pos] == '\r' || prefix[pos] == '\n') {
			pos++
		}
		if pos >= len(prefix) || prefix[pos] != ':' {
			offset = offset + idx + len(key)
			continue
		}
		pos++
		for pos < len(prefix) && (prefix[pos] == ' ' || prefix[pos] == '\t' || prefix[pos] == '\r' || prefix[pos] == '\n') {
			pos++
		}
		if pos >= len(prefix) || prefix[pos] != '"' {
			offset = pos
			continue
		}
		start := pos
		pos++
		escaped := false
		for pos < len(prefix) {
			b := prefix[pos]
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				var val string
				if err := json.Unmarshal(prefix[start:pos+1], &val); err == nil {
					if trimmed := strings.TrimSpace(val); trimmed != "" {
						return trimmed
					}
				}
				break
			}
			pos++
		}
		offset = pos + 1
		if offset >= len(prefix) {
			return ""
		}
	}
}

func walkClaudeJSONLFiles(projectsDir string, fn func(fullPath, parentEncoded string, fi os.FileInfo) error) error {
	if err := rejectSymlinkDir(projectsDir); err != nil {
		return err
	}
	info, err := os.Lstat(projectsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(projectsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != projectsDir && strings.EqualFold(d.Name(), "subagents") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			return nil
		}
		fi, lErr := os.Lstat(p)
		if lErr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		parentEncoded := ""
		if rel, rErr := filepath.Rel(projectsDir, p); rErr == nil {
			segs := strings.Split(filepath.ToSlash(rel), "/")
			if len(segs) >= 2 {
				parentEncoded = segs[0]
			}
		}
		return fn(p, parentEncoded, fi)
	})
}

func discoverClaudePortableHistory(env platform.Env) ([]PortableHistoryProjectInfo, int, int64, error) {
	if env.HomeDir == "" {
		return nil, 0, 0, nil
	}
	projectsDir := filepath.Join(env.HomeDir, ".claude", "projects")
	goos := env.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	projMap := make(map[string]*PortableHistoryProjectInfo)
	totalItems := 0
	var totalBytes int64

	const scanPrefixBytes = 32 * 1024
	err := walkClaudeJSONLFiles(projectsDir, func(fullPath, parentEncoded string, fi os.FileInfo) error {
		f, oErr := os.Open(fullPath)
		if oErr != nil {
			return nil
		}
		defer f.Close()

		prefix, _ := io.ReadAll(io.LimitReader(f, scanPrefixBytes))

		fullRead := fi.Size() <= int64(len(prefix))
		cwd := ""
		hasUsableTurn := false
		sawNonSidechain := false
		sawAnyRecord := false

		processLine := func(rawLine []byte) {
			line := bytes.TrimSpace(rawLine)
			if len(line) == 0 {
				return
			}
			var rec claudeJSONLRecord
			if uErr := json.Unmarshal(line, &rec); uErr != nil {
				return
			}
			sawAnyRecord = true
			if cwd == "" && strings.TrimSpace(rec.CWD) != "" {
				cwd = strings.TrimSpace(rec.CWD)
			}
			if rec.IsSidechain {
				return
			}
			sawNonSidechain = true
			if rec.IsMeta {
				return
			}
			role := rec.Type
			if rec.Message != nil && rec.Message.Role != "" {
				role = rec.Message.Role
			}
			if (role == "user" || role == "assistant") && rec.Message != nil {
				if extractClaudeMessageText(rec.Message.Content) != "" {
					hasUsableTurn = true
				}
			}
		}

		lastNL := bytes.LastIndexByte(prefix, '\n')
		completePrefix := prefix
		var tail []byte
		if !fullRead {
			if lastNL >= 0 {
				completePrefix = prefix[:lastNL]
				tail = prefix[lastNL+1:]
			} else {
				completePrefix = nil
				tail = prefix
			}
		}
		if len(completePrefix) > 0 {
			for _, rawLine := range bytes.Split(completePrefix, []byte("\n")) {
				processLine(rawLine)
			}
		}

		if !fullRead && (cwd == "" || !sawAnyRecord) && len(tail) > 0 {
			br := bufio.NewReaderSize(io.MultiReader(bytes.NewReader(tail), f), 64*1024)
			fullLine, oversized, _ := readBoundedJSONLLine(br, MaxClaudeJSONLLineBytes)
			if !oversized && len(fullLine) > 0 {
				processLine(fullLine)
			}
		}
		if cwd == "" {
			cwd = extractCWDFromRawPrefix(prefix)
		}

		if fullRead && !hasUsableTurn {
			return nil
		}
		if !fullRead && sawAnyRecord && !sawNonSidechain {
			return nil
		}

		projSlug := resolveClaudeProjectSlug(cwd, parentEncoded, env.HomeDir, goos)
		p, ok := projMap[projSlug]
		if !ok {
			p = &PortableHistoryProjectInfo{Name: projSlug, Harness: FlowIDClaude}
			projMap[projSlug] = p
		}
		p.TranscriptCount++
		est := fi.Size()
		if est > MaxTranscriptBytes {
			est = MaxTranscriptBytes
		}
		p.EstimatedBytes += est
		totalItems++
		totalBytes += est
		return nil
	})
	if err != nil {
		return nil, 0, 0, err
	}

	out := make([]PortableHistoryProjectInfo, 0, len(projMap))
	for _, p := range projMap {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, totalItems, totalBytes, nil
}

func extractClaudePortableHistory(env platform.Env, includes, excludes []string) ([]portableHistoryRecord, []string, error) {
	if env.HomeDir == "" {
		return nil, nil, nil
	}
	projectsDir := filepath.Join(env.HomeDir, ".claude", "projects")
	goos := env.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	var recs []portableHistoryRecord
	var warnings []string

	err := walkClaudeJSONLFiles(projectsDir, func(fullPath, parentEncoded string, fi os.FileInfo) error {
		f, oErr := os.Open(fullPath)
		if oErr != nil {
			warnings = append(warnings, fmt.Sprintf("skipping claude transcript %s: %v", filepath.Base(fullPath), oErr))
			return nil
		}
		defer f.Close()

		reader := bufio.NewReaderSize(f, 64*1024)
		var sessionID, cwd string
		var customTitle, aiTitle, summaryTitle, firstUserSnippet string
		var createdAt, updatedAt time.Time
		var turns []portableHistoryTurn
		turnBytes := 0
		turnsCapped := false
		oversizedLines := 0

		for {
			line, oversized, rErr := readBoundedJSONLLine(reader, MaxClaudeJSONLLineBytes)
			if oversized {
				oversizedLines++
			} else if len(bytes.TrimSpace(line)) > 0 {
				var rec claudeJSONLRecord
				if uErr := json.Unmarshal(line, &rec); uErr == nil {
					if sessionID == "" && strings.TrimSpace(rec.SessionID) != "" {
						sessionID = strings.TrimSpace(rec.SessionID)
					}
					if cwd == "" && strings.TrimSpace(rec.CWD) != "" {
						cwd = strings.TrimSpace(rec.CWD)
						earlySlug := resolveClaudeProjectSlug(cwd, parentEncoded, env.HomeDir, goos)
						if !matchHistoryProject(earlySlug, includes, excludes) {
							return nil
						}
					}
					if ts, ok := claudeRecordTimestamp(rec.Timestamp); ok {
						if createdAt.IsZero() || ts.Before(createdAt) {
							createdAt = ts
						}
						if updatedAt.IsZero() || ts.After(updatedAt) {
							updatedAt = ts
						}
					}

					switch strings.ToLower(strings.TrimSpace(rec.Type)) {
					case "custom-title":
						if t := strings.TrimSpace(firstNonEmpty(rec.CustomTitle, rec.Title)); t != "" {
							customTitle = t
						}
					case "ai-title":
						if t := strings.TrimSpace(firstNonEmpty(rec.AITitle, rec.Title)); t != "" {
							aiTitle = t
						}
					case "summary":
						if t := strings.TrimSpace(rec.Summary); t != "" {
							summaryTitle = t
						}
					}

					if !rec.IsMeta && !rec.IsSidechain {
						role := strings.ToLower(strings.TrimSpace(rec.Type))
						if role != "user" && role != "assistant" && rec.Message != nil {
							role = strings.ToLower(strings.TrimSpace(rec.Message.Role))
						}
						if (role == "user" || role == "assistant") && rec.Message != nil {
							text := extractClaudeMessageText(rec.Message.Content)
							if text != "" {
								if role == "user" && firstUserSnippet == "" {
									firstUserSnippet = firstSnippetLine(text, 80)
								}
								if !turnsCapped {
									remaining := maxExtractedTextBytes - turnBytes
									if remaining <= 0 {
										turnsCapped = true
									} else if len(text) > remaining {
										trimmed, _ := truncateUTF8(text, remaining)
										if strings.TrimSpace(trimmed) != "" {
											turns = append(turns, portableHistoryTurn{
												Role: role,
												Text: trimmed,
											})
											turnBytes += len(trimmed)
										}
										turnsCapped = true
									} else {
										turns = append(turns, portableHistoryTurn{
											Role: role,
											Text: text,
										})
										turnBytes += len(text)
									}
								}
							}
						}
					}
				}
			}
			if errors.Is(rErr, io.EOF) {
				break
			}
			if rErr != nil {
				warnings = append(warnings, fmt.Sprintf("reading claude transcript %s: %v", filepath.Base(fullPath), rErr))
				break
			}
		}

		projSlug := resolveClaudeProjectSlug(cwd, parentEncoded, env.HomeDir, goos)
		if !matchHistoryProject(projSlug, includes, excludes) {
			return nil
		}

		if oversizedLines > 0 {
			warnings = append(warnings, fmt.Sprintf("skipped %d oversized JSONL line(s) (>32 MiB) in %s", oversizedLines, filepath.Base(fullPath)))
		}
		if len(turns) == 0 {
			return nil
		}

		if sessionID == "" {
			sessionID = strings.TrimSuffix(filepath.Base(fullPath), filepath.Ext(fullPath))
		}
		if !isValidHistoryTime(updatedAt) {
			if isValidHistoryTime(fi.ModTime()) {
				updatedAt = fi.ModTime().UTC()
			} else {
				updatedAt = time.Unix(0, 0).UTC()
			}
		}

		title := truncateRunes(firstNonEmpty(customTitle, aiTitle, summaryTitle, firstUserSnippet, "Untitled Session"), MaxHistoryTitleRunes)
		if title == "" {
			title = "Untitled Session"
		}
		normWS := normalizeWorkspaceHome(cwd, env.HomeDir, goos)

		recs = append(recs, portableHistoryRecord{
			Harness:         FlowIDClaude,
			ConversationID:  sessionID,
			Project:         projSlug,
			Title:           title,
			CreatedAt:       createdAt,
			UpdatedAt:       updatedAt,
			SourceWorkspace: normWS,
			Turns:           turns,
		})
		return nil
	})
	if err != nil {
		return nil, warnings, err
	}
	return recs, warnings, nil
}
