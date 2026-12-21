package syncbundle

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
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
		return parseFlexibleTimestamp(fmt.Sprintf("%.0f", v))
	default:
		return parseFlexibleTimestamp(fmt.Sprint(v))
	}
}

func resolveClaudeProjectSlug(cwd, encodedParentDir string) string {
	if base := workspaceBasename(cwd); base != "" {
		if slug := sanitizeHistorySlug(base, 64, ""); slug != "" {
			return slug
		}
	}
	if trimmed := strings.TrimSpace(encodedParentDir); trimmed != "" {
		if slug := sanitizeHistorySlug(trimmed, 64, ""); slug != "" {
			return slug
		}
	}
	return "general"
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
	projMap := make(map[string]*PortableHistoryProjectInfo)
	totalItems := 0
	var totalBytes int64

	const scanPrefixBytes = 32 * 1024
	err := walkClaudeJSONLFiles(projectsDir, func(fullPath, parentEncoded string, fi os.FileInfo) error {
		f, oErr := os.Open(fullPath)
		if oErr != nil {
			return nil
		}
		prefix, _ := io.ReadAll(io.LimitReader(f, scanPrefixBytes))
		_ = f.Close()

		fullRead := fi.Size() <= int64(len(prefix))
		cwd := ""
		hasUsableTurn := false
		sawNonSidechain := false
		sawAnyRecord := false

		for _, rawLine := range bytes.Split(prefix, []byte("\n")) {
			line := bytes.TrimSpace(rawLine)
			if len(line) == 0 {
				continue
			}
			var rec claudeJSONLRecord
			if uErr := json.Unmarshal(line, &rec); uErr != nil {
				continue
			}
			sawAnyRecord = true
			if cwd == "" && strings.TrimSpace(rec.CWD) != "" {
				cwd = strings.TrimSpace(rec.CWD)
			}
			if rec.IsMeta || rec.IsSidechain {
				continue
			}
			sawNonSidechain = true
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

		if fullRead && !hasUsableTurn {
			return nil
		}
		if !fullRead && sawAnyRecord && !sawNonSidechain {
			return nil
		}

		projSlug := resolveClaudeProjectSlug(cwd, parentEncoded)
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

func extractClaudePortableHistory(env platform.Env) ([]portableHistoryRecord, []string, error) {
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
								turns = append(turns, portableHistoryTurn{
									Role: role,
									Text: text,
								})
								if role == "user" && firstUserSnippet == "" {
									firstUserSnippet = firstSnippetLine(text, 80)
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

		if oversizedLines > 0 {
			warnings = append(warnings, fmt.Sprintf("skipped %d oversized JSONL line(s) (>32 MiB) in %s", oversizedLines, filepath.Base(fullPath)))
		}
		if len(turns) == 0 {
			return nil
		}

		if sessionID == "" {
			sessionID = strings.TrimSuffix(filepath.Base(fullPath), filepath.Ext(fullPath))
		}
		if updatedAt.IsZero() {
			if !fi.ModTime().IsZero() && fi.ModTime().Year() > 1 {
				updatedAt = fi.ModTime().UTC()
			} else {
				updatedAt = time.Unix(0, 0).UTC()
			}
		}

		title := firstNonEmpty(customTitle, aiTitle, summaryTitle, firstUserSnippet, "Untitled Session")
		projSlug := resolveClaudeProjectSlug(cwd, parentEncoded)
		normWS := cwd
		if normWS != "" {
			if normBytes, changed := NormalizeHome([]byte(normWS), env.HomeDir, goos); changed {
				normWS = string(normBytes)
			}
		}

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
