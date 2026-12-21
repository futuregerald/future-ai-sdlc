package syncbundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	"gopkg.in/yaml.v3"
)

const (
	MaxTranscriptBytes           = 2 * 1024 * 1024
	MaxPortableHistoryEntries    = 10000
	MaxPortableHistoryTotalBytes = 512 * 1024 * 1024
	MaxBrainArtifactBytes        = 256 * 1024
	MaxClaudeJSONLLineBytes      = 32 * 1024 * 1024
	MaxIndexFrontmatterScanBytes = 16 * 1024
	MaxHistoryTitleRunes         = 200
	maxExtractedTextBytes        = MaxTranscriptBytes + 4096
)

var (
	validHistoryProjectPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	validHistoryFilenamePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9_-]{0,120}\.md$`)
	uuidPattern                 = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

type portableHistoryArtifact struct {
	Name    string
	Content string
}

type portableHistoryTurn struct {
	Role string
	Text string
}

type portableHistoryRecord struct {
	Harness         string
	ConversationID  string
	Project         string
	Title           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	SourceWorkspace string
	Summary         string
	Transcript      string
	Turns           []portableHistoryTurn
	Artifacts       []portableHistoryArtifact
}

type transcriptFrontmatter struct {
	Harness         string   `yaml:"harness"`
	ConversationID  string   `yaml:"conversation_id"`
	Project         string   `yaml:"project"`
	Title           string   `yaml:"title"`
	CreatedAt       string   `yaml:"created_at,omitempty"`
	UpdatedAt       string   `yaml:"updated_at"`
	SourceWorkspace string   `yaml:"source_workspace,omitempty"`
	Artifacts       []string `yaml:"artifacts,omitempty"`
}

type historyIndexEntry struct {
	UpdatedAt time.Time
	Harness   string
	Project   string
	Title     string
	RelPath   string
}

func isWindowsReservedName(name string) bool {
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	upper := strings.ToUpper(base)
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}

func sanitizeHistorySlugInternal(raw string, maxLen int, fallback string, allowDots bool) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		allowed := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || (allowDots && r == '.')
		if allowed {
			if r == '-' {
				if prevDash {
					continue
				}
				prevDash = true
			} else {
				prevDash = false
			}
			b.WriteRune(r)
		} else {
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := b.String()
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", "-")
	}
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.TrimLeft(s, "-._")
	s = strings.TrimRight(s, "-.")
	if s == "" {
		return fallback
	}
	if isWindowsReservedName(s) {
		s = "p-" + s
	}
	if maxLen > 0 && len(s) > maxLen {
		s = s[:maxLen]
		s = strings.TrimRight(s, "-.")
	}
	s = strings.TrimLeft(s, "-._")
	if isWindowsReservedName(s) {
		s = "p-" + s
		if maxLen > 0 && len(s) > maxLen {
			s = strings.TrimRight(s[:maxLen], "-.")
		}
	}
	if s == "" {
		return fallback
	}
	return s
}

func IsValidHistoryProjectName(name string) bool {
	return validHistoryProjectPattern.MatchString(name) &&
		!strings.Contains(name, "..") &&
		!strings.HasSuffix(name, ".") &&
		!isWindowsReservedName(name)
}

func truncateRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(trimmed)
	if len(r) <= maxRunes {
		return trimmed
	}
	return strings.TrimSpace(string(r[:maxRunes]))
}

func isValidHistoryTime(t time.Time) bool {
	return !t.IsZero() && t.Year() > 1 && t.Year() <= 9999
}

func normalizeWorkspaceHome(ws, homeDir, goos string) string {
	if ws == "" {
		return ""
	}
	if normBytes, changed := NormalizeHome([]byte(ws), homeDir, goos); changed {
		return string(normBytes)
	}
	if !isCaseInsensitiveOS(goos) || isRootOrEmptyHome(homeDir) {
		return ws
	}
	normWS := strings.ReplaceAll(ws, `\`, "/")
	normHome := strings.TrimRight(strings.ReplaceAll(homeDir, `\`, "/"), "/")
	if normHome == "" {
		return ws
	}
	lowerWS := strings.ToLower(normWS)
	lowerHome := strings.ToLower(normHome)
	if strings.HasPrefix(lowerWS, lowerHome) && (len(normWS) == len(normHome) || normWS[len(normHome)] == '/') {
		return HomePlaceholder + normWS[len(normHome):]
	}
	return ws
}

func sanitizeHistorySlug(raw string, maxLen int, fallback string) string {
	return sanitizeHistorySlugInternal(raw, maxLen, fallback, true)
}

func sanitizeHistoryTitleSlug(raw string, maxLen int, fallback string) string {
	return sanitizeHistorySlugInternal(raw, maxLen, fallback, false)
}

func conversationIDHash8(conversationID string) string {
	sum := sha256.Sum256([]byte(conversationID))
	return hex.EncodeToString(sum[:])[:8]
}

func validatePortableHistoryArchivePath(archivePath, flowID string) (string, bool, error) {
	if err := ValidateArchivePath(archivePath); err != nil {
		return "", false, err
	}
	if flowID != FlowIDAntigravity && flowID != FlowIDClaude {
		return "", false, fmt.Errorf("portable-history is only supported for antigravity or claude, got flow %q", flowID)
	}
	if archivePath == "history/INDEX.md" {
		return "", true, nil
	}
	prefix := "history/" + flowID + "/"
	if !strings.HasPrefix(archivePath, prefix) {
		return "", false, fmt.Errorf("portable-history archive path %q must have prefix %q", archivePath, prefix)
	}
	rest := archivePath[len(prefix):]
	segs := strings.Split(rest, "/")
	if len(segs) != 2 {
		return "", false, fmt.Errorf("portable-history archive path %q must have format history/<harness>/<project>/<file>.md", archivePath)
	}
	project, filename := segs[0], segs[1]
	if !validHistoryProjectPattern.MatchString(project) || strings.Contains(project, "..") || strings.HasSuffix(project, ".") || isWindowsReservedName(project) {
		return "", false, fmt.Errorf("invalid portable-history project segment %q in %q", project, archivePath)
	}
	if !validHistoryFilenamePattern.MatchString(filename) || strings.Contains(filename, "..") || isWindowsReservedName(strings.TrimSuffix(filename, ".md")) {
		return "", false, fmt.Errorf("invalid portable-history filename %q in %q", filename, archivePath)
	}
	return project, false, nil
}

func validateHistoryGlobs(patterns []string) error {
	for _, raw := range patterns {
		pat := strings.ToLower(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		if _, err := path.Match(pat, "probe"); err != nil {
			return fmt.Errorf("invalid history project glob %q: %w", raw, err)
		}
	}
	return nil
}

func matchHistoryProject(project string, includes, excludes []string) bool {
	proj := strings.ToLower(strings.TrimSpace(project))
	for _, raw := range excludes {
		pat := strings.ToLower(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		if ok, err := path.Match(pat, proj); err == nil && ok {
			return false
		}
	}
	hasInclude := false
	for _, raw := range includes {
		pat := strings.ToLower(strings.TrimSpace(raw))
		if pat == "" {
			continue
		}
		hasInclude = true
		if ok, err := path.Match(pat, proj); err == nil && ok {
			return true
		}
	}
	return !hasInclude
}

func parseFlexibleTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			if isValidHistoryTime(t) {
				return t.UTC(), true
			}
			return time.Time{}, false
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		var t time.Time
		switch {
		case n >= 100000000000000000:
			t = time.Unix(0, n).UTC()
		case n >= 100000000000000:
			t = time.UnixMicro(n).UTC()
		case n >= 100000000000:
			t = time.UnixMilli(n).UTC()
		default:
			t = time.Unix(n, 0).UTC()
		}
		if isValidHistoryTime(t) {
			return t, true
		}
		return time.Time{}, false
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && f > 0 {
		var t time.Time
		switch {
		case f >= 1e17:
			if f >= float64(math.MaxInt64) {
				return time.Time{}, false
			}
			t = time.Unix(0, int64(f)).UTC()
		case f >= 1e14:
			t = time.UnixMicro(int64(f)).UTC()
		case f >= 1e11:
			t = time.UnixMilli(int64(f)).UTC()
		default:
			if f >= 253402300800 {
				return time.Time{}, false
			}
			sec := int64(f)
			nsec := int64((f - float64(sec)) * 1e9)
			t = time.Unix(sec, nsec).UTC()
		}
		if isValidHistoryTime(t) {
			return t, true
		}
		return time.Time{}, false
	}
	return time.Time{}, false
}

func truncateUTF8(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 {
		return "", len(s) > 0
	}
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func singleLineHeading(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func renderTranscriptMarkdown(rec portableHistoryRecord) ([]byte, bool, error) {
	title := truncateRunes(rec.Title, MaxHistoryTitleRunes)
	if title == "" {
		title = "Untitled Session"
	}
	updated := rec.UpdatedAt
	if !isValidHistoryTime(updated) {
		updated = time.Unix(0, 0).UTC()
	}

	fm := transcriptFrontmatter{
		Harness:         rec.Harness,
		ConversationID:  rec.ConversationID,
		Project:         rec.Project,
		Title:           title,
		UpdatedAt:       updated.UTC().Format(time.RFC3339),
		SourceWorkspace: rec.SourceWorkspace,
	}
	if isValidHistoryTime(rec.CreatedAt) {
		fm.CreatedAt = rec.CreatedAt.UTC().Format(time.RFC3339)
	}
	for _, art := range rec.Artifacts {
		fm.Artifacts = append(fm.Artifacts, art.Name)
	}

	fmBytes, err := yaml.Marshal(&fm)
	if err != nil {
		return nil, false, fmt.Errorf("marshaling transcript frontmatter: %w", err)
	}
	header := "---\n" + string(fmBytes) + "---\n\n"

	var body strings.Builder
	body.WriteString("# ")
	body.WriteString(singleLineHeading(title))
	body.WriteString("\n\n")

	if strings.TrimSpace(rec.Summary) != "" {
		body.WriteString("## Summary\n\n")
		body.WriteString(strings.TrimSpace(rec.Summary))
		body.WriteString("\n\n")
	}
	if strings.TrimSpace(rec.Transcript) != "" {
		body.WriteString("## Transcript\n\n")
		body.WriteString(strings.TrimSpace(rec.Transcript))
		body.WriteString("\n\n")
	}
	for _, turn := range rec.Turns {
		text := strings.TrimSpace(turn.Text)
		if text == "" {
			continue
		}
		heading := "## User\n\n"
		if strings.EqualFold(turn.Role, "assistant") {
			heading = "## Assistant\n\n"
		}
		body.WriteString(heading)
		body.WriteString(text)
		body.WriteString("\n\n")
	}
	for _, art := range rec.Artifacts {
		content := strings.TrimSpace(art.Content)
		if content == "" {
			continue
		}
		body.WriteString("## Artifact: ")
		body.WriteString(singleLineHeading(art.Name))
		body.WriteString("\n\n")
		body.WriteString(content)
		body.WriteString("\n\n")
	}

	full := header + body.String()
	if len(full) <= MaxTranscriptBytes {
		return []byte(full), false, nil
	}

	const notice = "\n\n> [Truncated: transcript exceeded 2 MiB limit]\n"
	allowedBody := MaxTranscriptBytes - len(header) - len(notice)
	if allowedBody > 0 {
		trimmedBody, _ := truncateUTF8(body.String(), allowedBody)
		return []byte(header + trimmedBody + notice), true, nil
	}
	trimmedFull, _ := truncateUTF8(full, MaxTranscriptBytes-len(notice))
	return []byte(trimmedFull + notice), true, nil
}

func escapeMarkdownTableCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "<", `\<`)
	s = strings.ReplaceAll(s, ">", `\>`)
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "[", `\[`)
	s = strings.ReplaceAll(s, "]", `\]`)
	return strings.TrimSpace(s)
}

func encodeMarkdownLinkPath(relPath string) string {
	slashed := filepath.ToSlash(relPath)
	segs := strings.Split(slashed, "/")
	for i, seg := range segs {
		escaped := url.PathEscape(seg)
		escaped = strings.ReplaceAll(escaped, "(", "%28")
		escaped = strings.ReplaceAll(escaped, ")", "%29")
		segs[i] = escaped
	}
	return strings.Join(segs, "/")
}

func renderHistoryIndex(entries []historyIndexEntry) []byte {
	sorted := make([]historyIndexEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].UpdatedAt.Equal(sorted[j].UpdatedAt) {
			return sorted[i].UpdatedAt.After(sorted[j].UpdatedAt)
		}
		if sorted[i].Harness != sorted[j].Harness {
			return sorted[i].Harness < sorted[j].Harness
		}
		if sorted[i].Project != sorted[j].Project {
			return sorted[i].Project < sorted[j].Project
		}
		return sorted[i].RelPath < sorted[j].RelPath
	})

	var b strings.Builder
	b.WriteString("# Portable Chat History Index\n\n")
	b.WriteString("Exported by `sdlc`. Transcripts are stored under `antigravity/` and `claude/` grouped by project.\n\n")
	b.WriteString("| Updated | Harness | Project | Title | Transcript |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, e := range sorted {
		dateStr := "1970-01-01"
		if isValidHistoryTime(e.UpdatedAt) {
			dateStr = e.UpdatedAt.UTC().Format("2006-01-02")
		}
		slashed := filepath.ToSlash(e.RelPath)
		linkPath := encodeMarkdownLinkPath(slashed)
		linkLabel := escapeMarkdownTableCell(path.Base(slashed))
		title := truncateRunes(e.Title, MaxHistoryTitleRunes)
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | [%s](%s) |\n",
			dateStr,
			escapeMarkdownTableCell(e.Harness),
			escapeMarkdownTableCell(e.Project),
			escapeMarkdownTableCell(title),
			linkLabel,
			linkPath,
		))
	}
	return []byte(b.String())
}

func parseFrontmatterPrefix(prefix []byte) (transcriptFrontmatter, bool) {
	var fm transcriptFrontmatter
	norm := bytes.ReplaceAll(prefix, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(norm, []byte("---\n")) {
		return fm, false
	}
	rest := norm[4:]
	endIdx := bytes.Index(rest, []byte("\n---\n"))
	if endIdx < 0 {
		if bytes.HasSuffix(rest, []byte("\n---")) {
			endIdx = len(rest) - 4
		} else {
			return fm, false
		}
	}
	if err := yaml.Unmarshal(rest[:endIdx], &fm); err != nil {
		return transcriptFrontmatter{}, false
	}
	return fm, true
}

func RebuildHistoryIndex(historyDir string) ([]byte, int, error) {
	if historyDir == "" {
		return renderHistoryIndex(nil), 0, nil
	}
	if err := rejectSymlinkDir(historyDir); err != nil {
		return nil, 0, err
	}
	if _, err := os.Lstat(historyDir); err != nil {
		if os.IsNotExist(err) {
			return renderHistoryIndex(nil), 0, nil
		}
		return nil, 0, err
	}

	var entries []historyIndexEntry
	for _, harness := range []string{FlowIDAntigravity, FlowIDClaude} {
		hDir := filepath.Join(historyDir, harness)
		if err := backup.RejectSymlinkInChain(hDir); err != nil {
			continue
		}
		hInfo, err := os.Lstat(hDir)
		if err != nil || !hInfo.IsDir() || hInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}
		projEntries, err := os.ReadDir(hDir)
		if err != nil {
			continue
		}
		for _, pe := range projEntries {
			pDir := filepath.Join(hDir, pe.Name())
			pInfo, lErr := os.Lstat(pDir)
			if lErr != nil || !pInfo.IsDir() || pInfo.Mode()&os.ModeSymlink != 0 {
				continue
			}
			fileEntries, rErr := os.ReadDir(pDir)
			if rErr != nil {
				continue
			}
			for _, fe := range fileEntries {
				if !strings.HasSuffix(strings.ToLower(fe.Name()), ".md") {
					continue
				}
				fullPath := filepath.Join(pDir, fe.Name())
				fi, fErr := os.Lstat(fullPath)
				if fErr != nil || !fi.Mode().IsRegular() {
					continue
				}
				f, oErr := os.Open(fullPath)
				if oErr != nil {
					continue
				}
				prefix, _ := io.ReadAll(io.LimitReader(f, MaxIndexFrontmatterScanBytes))
				_ = f.Close()

				relPath := harness + "/" + pe.Name() + "/" + fe.Name()
				entry := historyIndexEntry{
					UpdatedAt: fi.ModTime().UTC(),
					Harness:   harness,
					Project:   pe.Name(),
					Title:     truncateRunes(strings.TrimSuffix(fe.Name(), ".md"), MaxHistoryTitleRunes),
					RelPath:   relPath,
				}
				if fm, ok := parseFrontmatterPrefix(prefix); ok {
					if t := truncateRunes(fm.Title, MaxHistoryTitleRunes); t != "" {
						entry.Title = t
					}
					if ts, ok := parseFlexibleTimestamp(fm.UpdatedAt); ok {
						entry.UpdatedAt = ts
					}
				}
				entries = append(entries, entry)
			}
		}
	}

	return renderHistoryIndex(entries), len(entries), nil
}

func discoverPortableHistoryForFlow(env platform.Env, def FlowDef) (*DiscoveredOptIn, []PortableHistoryProjectInfo, string) {
	var grp OptInGroup
	found := false
	for _, g := range def.OptIn {
		if g.ID == OptInPortableHistory {
			grp = g
			found = true
			break
		}
	}
	if !found {
		return nil, nil, ""
	}

	var projs []PortableHistoryProjectInfo
	var itemCount int
	var totalBytes int64
	var err error

	switch def.ID {
	case FlowIDAntigravity:
		projs, itemCount, totalBytes, err = discoverAntigravityPortableHistory(env)
	case FlowIDClaude:
		projs, itemCount, totalBytes, err = discoverClaudePortableHistory(env)
	default:
		return nil, nil, ""
	}
	if err != nil {
		return nil, nil, fmt.Sprintf("portable-history discovery (%s): %v", def.ID, err)
	}
	if itemCount == 0 {
		return nil, nil, ""
	}
	projNames := make([]string, 0, len(projs))
	for _, p := range projs {
		projNames = append(projNames, p.Name)
	}
	sort.Strings(projNames)
	return &DiscoveredOptIn{
		Group:        grp,
		TotalBytes:   totalBytes,
		Synthetic:    true,
		ItemCount:    itemCount,
		Projects:     projNames,
		ProjectInfos: projs,
	}, projs, ""
}

func buildPortableHistoryExport(
	env platform.Env,
	harnesses []string,
	opts ExportOptions,
	stageDirOut *string,
) (*PortableHistoryManifest, []ManifestFile, []exportPayload, []string, error) {
	var allRecs []portableHistoryRecord
	var warnings []string

	for _, h := range harnesses {
		switch h {
		case FlowIDAntigravity:
			recs, w, err := extractAntigravityPortableHistory(env, opts.HistoryProjects, opts.HistoryExclude)
			warnings = append(warnings, w...)
			if err != nil {
				return nil, nil, nil, warnings, err
			}
			allRecs = append(allRecs, recs...)
		case FlowIDClaude:
			recs, w, err := extractClaudePortableHistory(env, opts.HistoryProjects, opts.HistoryExclude)
			warnings = append(warnings, w...)
			if err != nil {
				return nil, nil, nil, warnings, err
			}
			allRecs = append(allRecs, recs...)
		}
	}

	var filtered []portableHistoryRecord
	for _, rec := range allRecs {
		if matchHistoryProject(rec.Project, opts.HistoryProjects, opts.HistoryExclude) {
			filtered = append(filtered, rec)
		}
	}
	if len(filtered) == 0 {
		return nil, nil, nil, warnings, nil
	}

	sort.Slice(filtered, func(i, j int) bool {
		if !filtered[i].UpdatedAt.Equal(filtered[j].UpdatedAt) {
			return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
		}
		if filtered[i].Harness != filtered[j].Harness {
			return filtered[i].Harness < filtered[j].Harness
		}
		if filtered[i].Project != filtered[j].Project {
			return filtered[i].Project < filtered[j].Project
		}
		return filtered[i].ConversationID < filtered[j].ConversationID
	})

	var stageDir string
	if !opts.DryRun {
		dir, err := os.MkdirTemp("", "sdlc-history-stage-*")
		if err != nil {
			return nil, nil, nil, warnings, err
		}
		if err := os.Chmod(dir, 0700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, nil, nil, warnings, err
		}
		stageDir = dir
		*stageDirOut = dir
	}

	var mfFiles []ManifestFile
	var payloads []exportPayload
	var indexEntries []historyIndexEntry
	seenArchive := make(map[string]bool, len(filtered))
	harnessSet := make(map[string]bool)
	projMap := make(map[string]*PortableHistoryProjectInfo)
	projHarnesses := make(map[string]map[string]bool)

	var totalBytes int64
	truncatedCount := 0
	cappedByEntries := false
	cappedByBytes := false
	stageIdx := 0

	for _, rec := range filtered {
		if len(indexEntries) >= MaxPortableHistoryEntries {
			cappedByEntries = true
			break
		}
		mdBytes, truncated, err := renderTranscriptMarkdown(rec)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skipping transcript %s/%s: %v", rec.Harness, rec.ConversationID, err))
			continue
		}
		if totalBytes+int64(len(mdBytes)) > MaxPortableHistoryTotalBytes {
			cappedByBytes = true
			break
		}

		dateStr := "1970-01-01"
		if isValidHistoryTime(rec.UpdatedAt) {
			dateStr = rec.UpdatedAt.UTC().Format("2006-01-02")
		}
		projSlug := sanitizeHistorySlug(rec.Project, 64, "general")
		titleSlug := sanitizeHistoryTitleSlug(rec.Title, 60, "untitled")
		id8 := conversationIDHash8(rec.ConversationID)
		baseName := fmt.Sprintf("%s-%s-%s", dateStr, titleSlug, id8)
		archivePath := fmt.Sprintf("history/%s/%s/%s.md", rec.Harness, projSlug, baseName)
		if seenArchive[archivePath] {
			for suffix := 2; ; suffix++ {
				cand := fmt.Sprintf("history/%s/%s/%s-%d.md", rec.Harness, projSlug, baseName, suffix)
				if !seenArchive[cand] {
					archivePath = cand
					break
				}
			}
		}
		if _, _, err := validatePortableHistoryArchivePath(archivePath, rec.Harness); err != nil {
			warnings = append(warnings, fmt.Sprintf("skipping transcript with invalid path %q: %v", archivePath, err))
			continue
		}
		seenArchive[archivePath] = true

		size := int64(len(mdBytes))
		var sum string
		if opts.DryRun {
			sum = sha256Bytes(mdBytes)
		} else {
			stageIdx++
			stageFile := filepath.Join(stageDir, fmt.Sprintf("hist-%06d.md", stageIdx))
			outF, oErr := os.OpenFile(stageFile, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			if oErr != nil {
				return nil, nil, nil, warnings, oErr
			}
			h := sha256.New()
			_, wErr := io.MultiWriter(outF, h).Write(mdBytes)
			cErr := outF.Close()
			if wErr != nil {
				return nil, nil, nil, warnings, wErr
			}
			if cErr != nil {
				return nil, nil, nil, warnings, cErr
			}
			sum = hex.EncodeToString(h.Sum(nil))
			payloads = append(payloads, exportPayload{
				archivePath: archivePath,
				mode:        0600,
				srcFilePath: stageFile,
				size:        size,
				expectedSHA: sum,
			})
		}

		mfFiles = append(mfFiles, ManifestFile{
			ArchivePath: archivePath,
			FlowID:      rec.Harness,
			Category:    CategoryPortableHistory,
			OptInGroup:  OptInPortableHistory,
			TargetRel:   AppStatePlaceholder + "/" + archivePath,
			Mode:        0600,
			Size:        size,
			SHA256:      sum,
			Sensitive:   true,
		})

		relPath := strings.TrimPrefix(archivePath, "history/")
		indexEntries = append(indexEntries, historyIndexEntry{
			UpdatedAt: rec.UpdatedAt,
			Harness:   rec.Harness,
			Project:   projSlug,
			Title:     rec.Title,
			RelPath:   relPath,
		})

		totalBytes += size
		if truncated {
			truncatedCount++
		}
		harnessSet[rec.Harness] = true
		pInfo, ok := projMap[projSlug]
		if !ok {
			pInfo = &PortableHistoryProjectInfo{Name: projSlug}
			projMap[projSlug] = pInfo
			projHarnesses[projSlug] = make(map[string]bool)
		}
		pInfo.TranscriptCount++
		pInfo.EstimatedBytes += size
		projHarnesses[projSlug][rec.Harness] = true
	}

	if cappedByEntries {
		warnings = append(warnings, fmt.Sprintf("portable-history reached maximum entry limit (%d transcripts); older conversations omitted", MaxPortableHistoryEntries))
	}
	if cappedByBytes {
		warnings = append(warnings, fmt.Sprintf("portable-history reached maximum total size limit (%d bytes); older conversations omitted", MaxPortableHistoryTotalBytes))
	}
	if len(indexEntries) == 0 {
		return nil, nil, nil, warnings, nil
	}

	usedHarnesses := make([]string, 0, len(harnessSet))
	for h := range harnessSet {
		usedHarnesses = append(usedHarnesses, h)
	}
	sort.Strings(usedHarnesses)

	indexBytes := renderHistoryIndex(indexEntries)
	indexSHA := sha256Bytes(indexBytes)
	indexFlowID := usedHarnesses[0]
	mfFiles = append(mfFiles, ManifestFile{
		ArchivePath: "history/INDEX.md",
		FlowID:      indexFlowID,
		Category:    CategoryPortableHistoryIndex,
		OptInGroup:  OptInPortableHistory,
		TargetRel:   AppStatePlaceholder + "/history/INDEX.md",
		Mode:        0600,
		Size:        int64(len(indexBytes)),
		SHA256:      indexSHA,
		Sensitive:   true,
	})
	if !opts.DryRun {
		payloads = append(payloads, exportPayload{
			archivePath: "history/INDEX.md",
			mode:        0600,
			data:        indexBytes,
			size:        int64(len(indexBytes)),
		})
	}

	projList := make([]PortableHistoryProjectInfo, 0, len(projMap))
	for name, info := range projMap {
		if hs := projHarnesses[name]; len(hs) == 1 {
			for h := range hs {
				info.Harness = h
			}
		}
		projList = append(projList, *info)
	}
	sort.Slice(projList, func(i, j int) bool {
		return projList[i].Name < projList[j].Name
	})

	phManifest := &PortableHistoryManifest{
		Harnesses:       usedHarnesses,
		Projects:        projList,
		TranscriptCount: len(indexEntries),
		TotalBytes:      totalBytes,
		TruncatedCount:  truncatedCount,
	}
	return phManifest, mfFiles, payloads, warnings, nil
}
