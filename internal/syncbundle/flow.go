package syncbundle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	"gopkg.in/yaml.v3"
)

const (
	FlowIDAntigravity = "antigravity"
	FlowIDClaude      = "claude"
	FlowIDPrism       = "prism"
	FlowIDCustomFlows = "custom-flows"

	OptInPortableHistory         = "portable-history"
	CategoryPortableHistory      = "portable-history"
	CategoryPortableHistoryIndex = "portable-history-index"

	AppStatePlaceholder  = "{{APP_STATE}}"
	PrismDataPlaceholder = "{{PRISM_DATA}}"
)

var validFlowIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

type FlowDef struct {
	Version       int           `yaml:"version" json:"version"`
	ID            string        `yaml:"id" json:"id"`
	Name          string        `yaml:"name" json:"name"`
	Description   string        `yaml:"description,omitempty" json:"description,omitempty"`
	Builtin       bool          `yaml:"-" json:"builtin,omitempty"`
	SourceFile    string        `yaml:"-" json:"source_file,omitempty"`
	Detect        DetectRule    `yaml:"detect,omitempty" json:"detect,omitempty"`
	Root          string        `yaml:"root,omitempty" json:"root,omitempty"`
	Include       []string      `yaml:"include,omitempty" json:"include,omitempty"`
	Exclude       []string      `yaml:"exclude,omitempty" json:"exclude,omitempty"`
	NormalizeHome []string      `yaml:"normalize_home,omitempty" json:"normalize_home,omitempty"`
	JSONMerge     []string      `yaml:"json_merge,omitempty" json:"json_merge,omitempty"`
	OptIn         []OptInGroup  `yaml:"opt_in,omitempty" json:"opt_in,omitempty"`
	DynamicItems  *DynamicItems `yaml:"dynamic_items,omitempty" json:"dynamic_items,omitempty"`
	Hooks         *FlowHooks    `yaml:"hooks,omitempty" json:"hooks,omitempty"`
}

type DetectRule struct {
	Paths      []string `yaml:"paths,omitempty" json:"paths,omitempty"`
	Globs      []string `yaml:"globs,omitempty" json:"globs,omitempty"`
	MCPServers []string `yaml:"mcp_servers,omitempty" json:"mcp_servers,omitempty"`
}

type OptInGroup struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Sensitive   bool     `yaml:"sensitive,omitempty" json:"sensitive,omitempty"`
	Mode        uint32   `yaml:"mode,omitempty" json:"mode,omitempty"`
	Include     []string `yaml:"include,omitempty" json:"include,omitempty"`
}

type DynamicItems struct {
	Label     string   `yaml:"label" json:"label"`
	PromptCmd []string `yaml:"prompt_cmd,omitempty" json:"prompt_cmd,omitempty"`
}

type FlowHooks struct {
	ExportCmd []string `yaml:"export_cmd,omitempty" json:"export_cmd,omitempty"`
	ImportCmd []string `yaml:"import_cmd,omitempty" json:"import_cmd,omitempty"`
}

type DiscoveredFile struct {
	FlowID        string
	AbsPath       string
	RelPath       string
	TargetRel     string
	ArchivePath   string
	Size          int64
	Mode          uint32
	OptInGroup    string
	Sensitive     bool
	NormalizeHome bool
	JSONMerge     bool
}

type DiscoveredOptIn struct {
	Group        OptInGroup
	Files        []DiscoveredFile
	TotalBytes   int64
	Synthetic    bool
	ItemCount    int
	Projects     []string
	ProjectInfos []PortableHistoryProjectInfo
}

type DiscoveredFlow struct {
	Def        FlowDef
	RootDir    string
	Detected   bool
	Files      []DiscoveredFile
	TotalBytes int64
	OptIns     []DiscoveredOptIn
	HasHooks   bool
}

type DiscoveryResult struct {
	Flows                   []DiscoveredFlow
	PrismProjects           []PrismProjectInfo
	PrismHasData            bool
	PrismHasCfg             bool
	PrismMediaCnt           int
	PortableHistoryProjects []PortableHistoryProjectInfo
	MCPServers              []string
	Warnings                []string
}

func isReservedBuiltinFlowID(id string) bool {
	switch id {
	case FlowIDAntigravity, FlowIDClaude, FlowIDPrism, FlowIDCustomFlows:
		return true
	default:
		return false
	}
}

func BuiltinFlows() []FlowDef {
	return []FlowDef{
		{
			Version:     1,
			ID:          FlowIDAntigravity,
			Name:        "Antigravity (~/.gemini)",
			Description: "Antigravity global instructions, settings, MCP config, skills, rules, hooks, and plugins",
			Builtin:     true,
			Detect: DetectRule{
				Paths: []string{
					"~/.gemini/GEMINI.md",
					"~/.gemini/settings.json",
					"~/.gemini/mcp_config.json",
					"~/.gemini/antigravity/mcp_config.json",
					"~/.gemini/config",
				},
			},
			Root: "~/.gemini",
			Include: []string{
				"GEMINI.md",
				"settings.json",
				"mcp_config.json",
				"config/**",
				"antigravity/mcp_config.json",
			},
			Exclude: []string{
				"state/**",
				"metrics/**",
				"tmp/**",
				"cache/**",
				"**/*.log",
				"**/*.sock",
				"**/*.lock",
				"**/*.bak*",
				"**/__pycache__/**",
				"**/.venv/**",
				"**/venv/**",
				"**/node_modules/**",
				"**/ms-playwright/**",
				"**/.pytest_cache/**",
				"**/.git/**",
			},
			NormalizeHome: []string{
				"settings.json",
				"mcp_config.json",
				"config/mcp_config.json",
				"antigravity/mcp_config.json",
				"config/hooks.json",
				"config/plugins/**/plugin.json",
			},
			JSONMerge: []string{
				"settings.json",
				"mcp_config.json",
				"config/mcp_config.json",
				"antigravity/mcp_config.json",
				"config/hooks.json",
				"config/plugins/**/plugin.json",
			},
			OptIn: []OptInGroup{
				{
					ID:          "auth",
					Name:        "Authentication credentials",
					Description: "Local OAuth tokens and account state (restored 0600)",
					Sensitive:   true,
					Mode:        0600,
					Include: []string{
						"oauth_creds.json",
						"google_accounts.json",
						"antigravity/auth.json",
					},
				},
				{
					ID:          "history",
					Name:        "Session history & artifacts",
					Description: "Local Antigravity brain artifacts and conversation logs",
					Include: []string{
						"antigravity/brain/**",
						"antigravity/conversations/**",
					},
				},
				{
					ID:          OptInPortableHistory,
					Name:        "Portable Markdown chat transcripts",
					Description: "Cross-machine readable Markdown transcripts + INDEX.md (saved to ~/.config/sdlc/history/)",
				},
			},
		},
		{
			Version:     1,
			ID:          FlowIDClaude,
			Name:        "Claude Code (~/.claude)",
			Description: "Claude Code settings, MCP config, skills, agents, commands, rules, and hooks",
			Builtin:     true,
			Detect: DetectRule{
				Paths: []string{
					"~/.claude.json",
					"~/.claude/CLAUDE.md",
					"~/.claude/settings.json",
					"~/.claude/settings.local.json",
					"~/.claude/skills",
					"~/.claude/agents",
					"~/.claude/commands",
				},
			},
			Root: "~",
			Include: []string{
				".claude.json",
				".claude/CLAUDE.md",
				".claude/settings.json",
				".claude/settings.local.json",
				".claude/skills/**",
				".claude/agents/**",
				".claude/commands/**",
				".claude/rules/**",
				".claude/hooks/**",
			},
			Exclude: []string{
				".claude/debug/**",
				".claude/file-history/**",
				".claude/cache/**",
				"**/*.log",
				"**/*.tmp",
				"**/*.bak*",
				"**/*.sock",
				"**/*.lock",
				"**/__pycache__/**",
				"**/.venv/**",
				"**/venv/**",
				"**/node_modules/**",
				"**/ms-playwright/**",
				"**/.pytest_cache/**",
				"**/.git/**",
			},
			NormalizeHome: []string{
				".claude.json",
				".claude/settings.json",
				".claude/settings.local.json",
			},
			JSONMerge: []string{
				".claude.json",
				".claude/settings.json",
				".claude/settings.local.json",
			},
			OptIn: []OptInGroup{
				{
					ID:          "auth",
					Name:        "Authentication credentials",
					Description: "Local Claude credentials (restored 0600)",
					Sensitive:   true,
					Mode:        0600,
					Include: []string{
						".claude/.credentials.json",
						".claude/auth.json",
					},
				},
				{
					ID:          "history",
					Name:        "Session history & projects",
					Description: "Local Claude project transcripts, history, and todos",
					Include: []string{
						".claude/projects/**",
						".claude/history.jsonl",
						".claude/todos/**",
					},
				},
				{
					ID:          OptInPortableHistory,
					Name:        "Portable Markdown chat transcripts",
					Description: "Cross-machine readable Markdown transcripts + INDEX.md (saved to ~/.config/sdlc/history/)",
				},
			},
		},
		{
			Version:     1,
			ID:          FlowIDPrism,
			Name:        "Prism MCP (~/.prism-mcp)",
			Description: "Prism MCP persistent memory ledger, handoffs, knowledge, config, and media",
			Builtin:     true,
			Root:        PrismDataPlaceholder,
		},
		{
			Version:     1,
			ID:          FlowIDCustomFlows,
			Name:        "Custom YAML Flows",
			Description: "User-defined declarative YAML flows stored in sdlc config directory",
			Builtin:     true,
			Root:        AppStatePlaceholder + "/flows",
			Include:     []string{"*.yaml", "*.yml"},
		},
	}
}

func MatchGlob(pattern, relPath string) bool {
	p := normalizeGlobInput(pattern)
	r := normalizeGlobInput(relPath)
	if p == "" || r == "" {
		return false
	}
	patSegs := strings.Split(p, "/")
	pathSegs := strings.Split(r, "/")
	memo := make(map[int]bool)
	stride := len(pathSegs) + 1
	var match func(pi, si int) bool
	match = func(pi, si int) bool {
		key := pi*stride + si
		if v, ok := memo[key]; ok {
			return v
		}
		var res bool
		if pi == len(patSegs) {
			res = si == len(pathSegs)
		} else if patSegs[pi] == "**" {
			if pi == len(patSegs)-1 && pi > 0 {
				res = si < len(pathSegs)
			} else {
				res = match(pi+1, si) || (si < len(pathSegs) && match(pi, si+1))
			}
		} else if si < len(pathSegs) {
			ok, err := path.Match(patSegs[pi], pathSegs[si])
			if err == nil && ok {
				res = match(pi+1, si+1)
			}
		}
		memo[key] = res
		return res
	}
	return match(0, 0)
}

func normalizeGlobInput(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), `\`, "/")
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	s = strings.TrimRight(s, "/")
	return s
}

func matchesAnyGlob(patterns []string, relPath string) bool {
	for _, p := range patterns {
		if MatchGlob(p, relPath) {
			return true
		}
	}
	return false
}

func validateRelPattern(p string) error {
	if p == "" {
		return errors.New("empty pattern")
	}
	if strings.ContainsRune(p, '\x00') {
		return fmt.Errorf("pattern %q contains nul byte", p)
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return fmt.Errorf("pattern %q must be relative with forward slashes", p)
	}
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) {
		return fmt.Errorf("pattern %q must not contain drive letter", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("pattern %q contains invalid segment %q", p, seg)
		}
	}
	return nil
}

func validateHookArgv(argv []string, fieldName string) error {
	if len(argv) == 0 {
		return nil
	}
	if strings.TrimSpace(argv[0]) == "" {
		return fmt.Errorf("%s[0] must not be empty", fieldName)
	}
	if strings.Contains(argv[0], "{{") || strings.Contains(argv[0], "}}") {
		return fmt.Errorf("%s[0] must not contain template placeholders", fieldName)
	}
	for i, arg := range argv {
		if strings.ContainsRune(arg, '\x00') {
			return fmt.Errorf("%s[%d] contains nul byte", fieldName, i)
		}
	}
	return nil
}

func pathHasDotDot(p string) bool {
	slashed := strings.ReplaceAll(p, `\`, "/")
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func isCaseInsensitiveOS(goos string) bool {
	if goos == "" {
		goos = runtime.GOOS
	}
	return goos == "darwin" || goos == "windows"
}

func normalizePathForCompare(p, goos string) string {
	slashed := strings.ReplaceAll(p, `\`, "/")
	prefix := ""
	if len(slashed) >= 2 && slashed[1] == ':' && ((slashed[0] >= 'A' && slashed[0] <= 'Z') || (slashed[0] >= 'a' && slashed[0] <= 'z')) {
		prefix = slashed[:2]
		slashed = slashed[2:]
		if slashed == "" {
			slashed = "/"
		}
	}
	cleaned := prefix + path.Clean(slashed)
	if isCaseInsensitiveOS(goos) {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned
}

func relWithinBaseDirForOS(baseDir, candidate, goos string) (string, bool) {
	if baseDir == "" || candidate == "" {
		return "", false
	}
	b := normalizePathForCompare(baseDir, goos)
	c := normalizePathForCompare(candidate, goos)
	if b == c {
		return ".", true
	}
	prefix := strings.TrimRight(b, "/") + "/"
	if !strings.HasPrefix(c, prefix) {
		return "", false
	}
	return c[len(prefix):], true
}

func isWithinBaseDir(baseDir, candidate string) bool {
	if baseDir == "" || candidate == "" {
		return false
	}
	cleanBase := filepath.Clean(baseDir)
	cleanCand := filepath.Clean(candidate)
	rel, err := filepath.Rel(cleanBase, cleanCand)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	slashed := filepath.ToSlash(rel)
	return slashed != ".." && !strings.HasPrefix(slashed, "../") && !filepath.IsAbs(rel)
}

func resolveFlowRoot(rawRoot string, env platform.Env) (string, string, error) {
	trimmed := strings.TrimSpace(rawRoot)
	if trimmed == "" {
		return "", "", errors.New("flow root must not be empty")
	}
	if strings.ContainsRune(trimmed, '\x00') {
		return "", "", errors.New("flow root contains nul byte")
	}
	if pathHasDotDot(trimmed) {
		return "", "", fmt.Errorf("flow root %q must not contain '..'", rawRoot)
	}

	var resolved string
	var placeholder string
	switch {
	case trimmed == "~":
		if env.HomeDir == "" {
			return "", "", errors.New("empty home directory")
		}
		resolved = filepath.Clean(env.HomeDir)
		placeholder = HomePlaceholder
	case strings.HasPrefix(trimmed, "~/"):
		if env.HomeDir == "" {
			return "", "", errors.New("empty home directory")
		}
		resolved = filepath.Clean(filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[2:])))
		placeholder = HomePlaceholder
	case trimmed == HomePlaceholder:
		if env.HomeDir == "" {
			return "", "", errors.New("empty home directory")
		}
		resolved = filepath.Clean(env.HomeDir)
		placeholder = HomePlaceholder
	case strings.HasPrefix(trimmed, HomePlaceholder+"/"):
		if env.HomeDir == "" {
			return "", "", errors.New("empty home directory")
		}
		resolved = filepath.Clean(filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[len(HomePlaceholder)+1:])))
		placeholder = HomePlaceholder
	case trimmed == AppStatePlaceholder:
		appState := env.AppStateDir()
		if appState == "" {
			return "", "", errors.New("empty app state directory")
		}
		resolved = filepath.Clean(appState)
		placeholder = AppStatePlaceholder
	case strings.HasPrefix(trimmed, AppStatePlaceholder+"/"):
		appState := env.AppStateDir()
		if appState == "" {
			return "", "", errors.New("empty app state directory")
		}
		resolved = filepath.Clean(filepath.Join(appState, filepath.FromSlash(trimmed[len(AppStatePlaceholder)+1:])))
		placeholder = AppStatePlaceholder
	default:
		if !filepath.IsAbs(trimmed) {
			return "", "", fmt.Errorf("flow root %q must start with '~', '%s', '%s', or be an absolute path inside home/app state", rawRoot, HomePlaceholder, AppStatePlaceholder)
		}
		resolved = filepath.Clean(trimmed)
	}

	appState := env.AppStateDir()
	inHome := isWithinBaseDir(env.HomeDir, resolved)
	inAppState := isWithinBaseDir(appState, resolved)
	if !inHome && !inAppState {
		return "", "", fmt.Errorf("flow root %q resolves outside home and app state directories", rawRoot)
	}
	if placeholder == "" {
		if inAppState && !inHome {
			placeholder = AppStatePlaceholder
		} else {
			placeholder = HomePlaceholder
		}
	}

	if err := backup.RejectSymlinkInChain(resolved); err != nil {
		return "", "", err
	}
	if info, err := os.Lstat(resolved); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", "", fmt.Errorf("flow root %q must not be a symlink", resolved)
		}
	} else if !os.IsNotExist(err) {
		return "", "", err
	}

	return resolved, placeholder, nil
}

func validateDetectPattern(raw string, env platform.Env) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("detect path must not be empty")
	}
	if strings.ContainsRune(trimmed, '\x00') {
		return fmt.Errorf("detect path %q contains nul byte", raw)
	}
	if pathHasDotDot(trimmed) {
		return fmt.Errorf("detect path %q must not contain '..'", raw)
	}
	var resolved string
	switch {
	case trimmed == "~":
		if env.HomeDir == "" {
			return errors.New("empty home directory")
		}
		resolved = filepath.Clean(env.HomeDir)
	case strings.HasPrefix(trimmed, "~/"):
		if env.HomeDir == "" {
			return errors.New("empty home directory")
		}
		resolved = filepath.Clean(filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[2:])))
	case trimmed == HomePlaceholder:
		if env.HomeDir == "" {
			return errors.New("empty home directory")
		}
		resolved = filepath.Clean(env.HomeDir)
	case strings.HasPrefix(trimmed, HomePlaceholder+"/"):
		if env.HomeDir == "" {
			return errors.New("empty home directory")
		}
		resolved = filepath.Clean(filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[len(HomePlaceholder)+1:])))
	case trimmed == AppStatePlaceholder:
		appState := env.AppStateDir()
		if appState == "" {
			return errors.New("empty app state directory")
		}
		resolved = filepath.Clean(appState)
	case strings.HasPrefix(trimmed, AppStatePlaceholder+"/"):
		appState := env.AppStateDir()
		if appState == "" {
			return errors.New("empty app state directory")
		}
		resolved = filepath.Clean(filepath.Join(appState, filepath.FromSlash(trimmed[len(AppStatePlaceholder)+1:])))
	default:
		if !filepath.IsAbs(trimmed) {
			return fmt.Errorf("detect path %q must start with '~', '%s', '%s', or be an absolute path inside home/app state", raw, HomePlaceholder, AppStatePlaceholder)
		}
		resolved = filepath.Clean(trimmed)
	}
	if !isWithinBaseDir(env.HomeDir, resolved) && !isWithinBaseDir(env.AppStateDir(), resolved) {
		return fmt.Errorf("detect path %q resolves outside home and app state directories", raw)
	}
	return nil
}

func ValidateFlowDef(flow FlowDef, env platform.Env) (string, error) {
	if flow.Version != 1 {
		return "", fmt.Errorf("unsupported flow version %d (expected 1)", flow.Version)
	}
	if !validFlowIDPattern.MatchString(flow.ID) {
		return "", fmt.Errorf("invalid flow id %q", flow.ID)
	}
	if !flow.Builtin && isReservedBuiltinFlowID(flow.ID) {
		return "", fmt.Errorf("flow id %q collides with reserved built-in flow", flow.ID)
	}
	for _, p := range flow.Detect.Paths {
		if err := validateDetectPattern(p, env); err != nil {
			return "", fmt.Errorf("detect.paths: %w", err)
		}
	}
	for _, p := range flow.Detect.Globs {
		if err := validateDetectPattern(p, env); err != nil {
			return "", fmt.Errorf("detect.globs: %w", err)
		}
	}
	resolvedRoot := ""
	if flow.Root != "" || len(flow.Include) > 0 || len(flow.OptIn) > 0 {
		var err error
		resolvedRoot, _, err = resolveFlowRoot(flow.Root, env)
		if err != nil {
			return "", err
		}
	}
	for _, p := range flow.Include {
		if err := validateRelPattern(p); err != nil {
			return "", fmt.Errorf("include: %w", err)
		}
	}
	for _, p := range flow.Exclude {
		if err := validateRelPattern(p); err != nil {
			return "", fmt.Errorf("exclude: %w", err)
		}
	}
	for _, p := range flow.NormalizeHome {
		if err := validateRelPattern(p); err != nil {
			return "", fmt.Errorf("normalize_home: %w", err)
		}
	}
	for _, p := range flow.JSONMerge {
		if err := validateRelPattern(p); err != nil {
			return "", fmt.Errorf("json_merge: %w", err)
		}
	}
	seenOptIn := make(map[string]bool, len(flow.OptIn))
	for _, grp := range flow.OptIn {
		if !validFlowIDPattern.MatchString(grp.ID) {
			return "", fmt.Errorf("invalid opt_in id %q", grp.ID)
		}
		if seenOptIn[grp.ID] {
			return "", fmt.Errorf("duplicate opt_in id %q", grp.ID)
		}
		seenOptIn[grp.ID] = true
		for _, p := range grp.Include {
			if err := validateRelPattern(p); err != nil {
				return "", fmt.Errorf("opt_in %q include: %w", grp.ID, err)
			}
		}
	}
	if flow.DynamicItems != nil {
		if err := validateHookArgv(flow.DynamicItems.PromptCmd, "dynamic_items.prompt_cmd"); err != nil {
			return "", err
		}
	}
	if flow.Hooks != nil {
		if err := validateHookArgv(flow.Hooks.ExportCmd, "hooks.export_cmd"); err != nil {
			return "", err
		}
		if err := validateHookArgv(flow.Hooks.ImportCmd, "hooks.import_cmd"); err != nil {
			return "", err
		}
	}
	return resolvedRoot, nil
}

func LoadUserFlows(flowsDir string, env platform.Env) ([]FlowDef, []string, error) {
	if flowsDir == "" {
		return nil, nil, nil
	}
	if err := backup.RejectSymlinkInChain(flowsDir); err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(flowsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("refusing symlinked flows directory %s", flowsDir)
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("flows path %s is not a directory", flowsDir)
	}

	entries, err := os.ReadDir(flowsDir)
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	var flows []FlowDef
	var warnings []string
	seenIDs := make(map[string]string)

	for _, entry := range entries {
		name := entry.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
			continue
		}
		fullPath := filepath.Join(flowsDir, name)
		fi, lErr := os.Lstat(fullPath)
		if lErr != nil {
			warnings = append(warnings, fmt.Sprintf("skipping flow %s: %v", name, lErr))
			continue
		}
		if !fi.Mode().IsRegular() {
			warnings = append(warnings, fmt.Sprintf("skipping non-regular flow file %s", name))
			continue
		}
		data, rErr := os.ReadFile(fullPath)
		if rErr != nil {
			warnings = append(warnings, fmt.Sprintf("skipping flow %s: %v", name, rErr))
			continue
		}
		var def FlowDef
		if uErr := yaml.Unmarshal(data, &def); uErr != nil {
			warnings = append(warnings, fmt.Sprintf("invalid flow YAML %s: %v", name, uErr))
			continue
		}
		def.Builtin = false
		def.SourceFile = fullPath
		if strings.TrimSpace(def.Name) == "" {
			def.Name = def.ID
		}
		if _, vErr := ValidateFlowDef(def, env); vErr != nil {
			warnings = append(warnings, fmt.Sprintf("rejected flow %s: %v", name, vErr))
			continue
		}
		if prev, dup := seenIDs[def.ID]; dup {
			warnings = append(warnings, fmt.Sprintf("rejected duplicate flow id %q in %s (already defined in %s)", def.ID, name, prev))
			continue
		}
		seenIDs[def.ID] = name
		flows = append(flows, def)
	}

	return flows, warnings, nil
}

func RunApprovedHook(ctx context.Context, argv []string, envVars map[string]string, placeholders map[string]string) ([]byte, error) {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return nil, errors.New("hook argv must not be empty")
	}
	if err := validateHookArgv(argv, "hook"); err != nil {
		return nil, err
	}
	expanded := make([]string, 0, len(argv)-1)
	for _, arg := range argv[1:] {
		val := arg
		for k, v := range placeholders {
			val = strings.ReplaceAll(val, "{{"+k+"}}", v)
		}
		if strings.ContainsRune(val, '\x00') {
			return nil, errors.New("expanded hook argument contains nul byte")
		}
		expanded = append(expanded, val)
	}
	cmd := exec.CommandContext(ctx, argv[0], expanded...)
	rawEnv := os.Environ()
	envList := make([]string, 0, len(rawEnv)+len(envVars))
	for _, entry := range rawEnv {
		key := entry
		if idx := strings.IndexByte(entry, '='); idx >= 0 {
			key = entry[:idx]
		}
		if strings.EqualFold(key, "SDLC_PASSWORD") {
			continue
		}
		envList = append(envList, entry)
	}
	for k, v := range envVars {
		if strings.EqualFold(k, "SDLC_PASSWORD") {
			continue
		}
		envList = append(envList, k+"="+v)
	}
	cmd.Env = envList
	return cmd.CombinedOutput()
}

func discoverMCPServers(env platform.Env) []string {
	if env.HomeDir == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(env.HomeDir, ".gemini", "mcp_config.json"),
		filepath.Join(env.HomeDir, ".gemini", "antigravity", "mcp_config.json"),
		filepath.Join(env.HomeDir, ".gemini", "settings.json"),
		filepath.Join(env.HomeDir, ".claude.json"),
		filepath.Join(env.HomeDir, ".claude", "settings.json"),
		filepath.Join(env.HomeDir, ".claude", "settings.local.json"),
	}
	seen := make(map[string]bool)
	for _, p := range candidates {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			continue
		}
		if servers, ok := doc["mcpServers"].(map[string]any); ok {
			for name := range servers {
				if name != "" {
					seen[name] = true
				}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func isWildcardSegment(seg string) bool {
	return strings.ContainsAny(seg, "*?[")
}

func collectWalkTargets(patterns []string) (directFiles []string, walkDirs []string) {
	fileSeen := make(map[string]bool)
	dirSeen := make(map[string]bool)
	for _, raw := range patterns {
		p := normalizeGlobInput(raw)
		if p == "" {
			continue
		}
		segs := strings.Split(p, "/")
		firstWild := -1
		for i, seg := range segs {
			if isWildcardSegment(seg) {
				firstWild = i
				break
			}
		}
		if firstWild == -1 {
			if !fileSeen[p] {
				fileSeen[p] = true
				directFiles = append(directFiles, p)
			}
			continue
		}
		prefix := "."
		if firstWild > 0 {
			prefix = strings.Join(segs[:firstWild], "/")
		}
		if !dirSeen[prefix] {
			dirSeen[prefix] = true
			walkDirs = append(walkDirs, prefix)
		}
	}
	sort.Strings(directFiles)
	sort.Strings(walkDirs)
	return directFiles, walkDirs
}

func isDirExcluded(excludePatterns []string, relDir string) bool {
	if relDir == "" || relDir == "." {
		return false
	}
	for _, pat := range excludePatterns {
		norm := normalizeGlobInput(pat)
		if strings.HasSuffix(norm, "/**") {
			prefix := strings.TrimSuffix(norm, "/**")
			if relDir == prefix || strings.HasPrefix(relDir, prefix+"/") || MatchGlob(prefix, relDir) {
				return true
			}
		}
		if MatchGlob(norm, relDir) {
			return true
		}
	}
	return false
}

func makeTargetRel(absPath string, env platform.Env, preferredPlaceholder string) (string, error) {
	if preferredPlaceholder == AppStatePlaceholder {
		appState := env.AppStateDir()
		if isWithinBaseDir(appState, absPath) {
			rel, err := filepath.Rel(appState, absPath)
			if err != nil {
				return "", err
			}
			return AppStatePlaceholder + "/" + filepath.ToSlash(rel), nil
		}
	}
	if isWithinBaseDir(env.HomeDir, absPath) {
		rel, err := filepath.Rel(env.HomeDir, absPath)
		if err != nil {
			return "", err
		}
		return HomePlaceholder + "/" + filepath.ToSlash(rel), nil
	}
	appState := env.AppStateDir()
	if isWithinBaseDir(appState, absPath) {
		rel, err := filepath.Rel(appState, absPath)
		if err != nil {
			return "", err
		}
		return AppStatePlaceholder + "/" + filepath.ToSlash(rel), nil
	}
	return "", fmt.Errorf("path %s is outside home and app state directories", absPath)
}

func detectFlowRule(def FlowDef, env platform.Env, mcpSet map[string]bool) bool {
	for _, raw := range def.Detect.Paths {
		p := expandDetectPath(raw, env)
		if p == "" {
			continue
		}
		if err := backup.RejectSymlinkInChain(p); err != nil {
			continue
		}
		if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink == 0 {
			return true
		}
	}
	for _, raw := range def.Detect.Globs {
		p := expandDetectPath(raw, env)
		if p == "" {
			continue
		}
		matches, err := filepath.Glob(p)
		if err == nil && len(matches) > 0 {
			return true
		}
	}
	for _, srv := range def.Detect.MCPServers {
		if mcpSet[srv] {
			return true
		}
	}
	return false
}

func expandDetectPath(raw string, env platform.Env) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsRune(trimmed, '\x00') || pathHasDotDot(trimmed) {
		return ""
	}
	var resolved string
	switch {
	case trimmed == "~":
		resolved = env.HomeDir
	case strings.HasPrefix(trimmed, "~/"):
		if env.HomeDir == "" {
			return ""
		}
		resolved = filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[2:]))
	case trimmed == HomePlaceholder:
		resolved = env.HomeDir
	case strings.HasPrefix(trimmed, HomePlaceholder+"/"):
		if env.HomeDir == "" {
			return ""
		}
		resolved = filepath.Join(env.HomeDir, filepath.FromSlash(trimmed[len(HomePlaceholder)+1:]))
	case trimmed == AppStatePlaceholder:
		resolved = env.AppStateDir()
	case strings.HasPrefix(trimmed, AppStatePlaceholder+"/"):
		appState := env.AppStateDir()
		if appState == "" {
			return ""
		}
		resolved = filepath.Join(appState, filepath.FromSlash(trimmed[len(AppStatePlaceholder)+1:]))
	default:
		if !filepath.IsAbs(trimmed) {
			return ""
		}
		resolved = filepath.Clean(trimmed)
	}
	if resolved == "" {
		return ""
	}
	resolved = filepath.Clean(resolved)
	if !isWithinBaseDir(env.HomeDir, resolved) && !isWithinBaseDir(env.AppStateDir(), resolved) {
		return ""
	}
	return resolved
}

func discoverFileFlow(def FlowDef, env platform.Env, mcpSet map[string]bool) (DiscoveredFlow, error) {
	df := DiscoveredFlow{
		Def:      def,
		HasHooks: def.Hooks != nil && (len(def.Hooks.ExportCmd) > 0 || len(def.Hooks.ImportCmd) > 0),
	}
	if def.Root == "" {
		df.Detected = detectFlowRule(def, env, mcpSet)
		return df, nil
	}

	rootDir, placeholder, err := resolveFlowRoot(def.Root, env)
	if err != nil {
		return df, err
	}
	df.RootDir = rootDir

	allPatterns := make([]string, 0, len(def.Include))
	allPatterns = append(allPatterns, def.Include...)
	for _, grp := range def.OptIn {
		allPatterns = append(allPatterns, grp.Include...)
	}

	directFiles, walkDirs := collectWalkTargets(allPatterns)
	seenRel := make(map[string]os.FileInfo)

	addCandidate := func(rel string, info os.FileInfo) {
		norm := normalizeGlobInput(rel)
		if norm == "" || pathHasDotDot(norm) {
			return
		}
		if !info.Mode().IsRegular() {
			return
		}
		if matchesAnyGlob(def.Exclude, norm) {
			return
		}
		seenRel[norm] = info
	}

	for _, rel := range directFiles {
		abs := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := backup.RejectSymlinkInChain(abs); err != nil {
			continue
		}
		info, err := os.Lstat(abs)
		if err != nil {
			continue
		}
		addCandidate(rel, info)
	}

	rootExists := false
	if info, err := os.Lstat(rootDir); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		rootExists = true
	}

	if rootExists {
		for _, sub := range walkDirs {
			startDir := rootDir
			if sub != "." {
				startDir = filepath.Join(rootDir, filepath.FromSlash(sub))
			}
			if err := backup.RejectSymlinkInChain(startDir); err != nil {
				continue
			}
			info, err := os.Lstat(startDir)
			if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			_ = filepath.WalkDir(startDir, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				relFS, relErr := filepath.Rel(rootDir, p)
				if relErr != nil {
					return nil
				}
				relSlash := filepath.ToSlash(relFS)
				if d.IsDir() {
					if relSlash != "." && isDirExcluded(def.Exclude, relSlash) {
						return filepath.SkipDir
					}
					return nil
				}
				fi, fiErr := os.Lstat(p)
				if fiErr != nil {
					return nil
				}
				addCandidate(relSlash, fi)
				return nil
			})
		}
	}

	relList := make([]string, 0, len(seenRel))
	for rel := range seenRel {
		relList = append(relList, rel)
	}
	sort.Strings(relList)

	optInMap := make(map[string]*DiscoveredOptIn, len(def.OptIn))
	for _, grp := range def.OptIn {
		optInMap[grp.ID] = &DiscoveredOptIn{Group: grp}
	}

	for _, rel := range relList {
		info := seenRel[rel]
		abs := filepath.Join(rootDir, filepath.FromSlash(rel))
		targetRel, tErr := makeTargetRel(abs, env, placeholder)
		if tErr != nil {
			continue
		}
		archivePath := "files/" + def.ID + "/" + rel
		if def.ID == FlowIDCustomFlows {
			if strings.Contains(rel, "/") {
				continue
			}
			archivePath = "flows/" + rel
		}

		matchedDefault := matchesAnyGlob(def.Include, rel)
		if matchedDefault {
			mode := uint32(info.Mode().Perm())
			if mode == 0 {
				mode = 0644
			}
			df.Files = append(df.Files, DiscoveredFile{
				FlowID:        def.ID,
				AbsPath:       abs,
				RelPath:       rel,
				TargetRel:     targetRel,
				ArchivePath:   archivePath,
				Size:          info.Size(),
				Mode:          mode,
				NormalizeHome: matchesAnyGlob(def.NormalizeHome, rel),
				JSONMerge:     matchesAnyGlob(def.JSONMerge, rel),
			})
			df.TotalBytes += info.Size()
			continue
		}

		for _, grp := range def.OptIn {
			if !matchesAnyGlob(grp.Include, rel) {
				continue
			}
			mode := uint32(info.Mode().Perm())
			if grp.Mode != 0 {
				mode = grp.Mode
			} else if grp.Sensitive {
				mode = 0600
			} else if mode == 0 {
				mode = 0644
			}
			entry := DiscoveredFile{
				FlowID:        def.ID,
				AbsPath:       abs,
				RelPath:       rel,
				TargetRel:     targetRel,
				ArchivePath:   archivePath,
				Size:          info.Size(),
				Mode:          mode,
				OptInGroup:    grp.ID,
				Sensitive:     grp.Sensitive,
				NormalizeHome: matchesAnyGlob(def.NormalizeHome, rel),
				JSONMerge:     matchesAnyGlob(def.JSONMerge, rel),
			}
			bucket := optInMap[grp.ID]
			bucket.Files = append(bucket.Files, entry)
			bucket.TotalBytes += info.Size()
			break
		}
	}

	for _, grp := range def.OptIn {
		bucket := optInMap[grp.ID]
		if len(bucket.Files) > 0 {
			df.OptIns = append(df.OptIns, *bucket)
		}
	}

	df.Detected = len(df.Files) > 0 || len(df.OptIns) > 0 || detectFlowRule(def, env, mcpSet)
	return df, nil
}

func discoverPrismFlow(def FlowDef, env platform.Env) (DiscoveredFlow, []PrismProjectInfo, bool, bool, int, error) {
	df := DiscoveredFlow{Def: def}
	prismDir := env.PrismDataDir()
	df.RootDir = prismDir
	if prismDir == "" {
		return df, nil, false, false, 0, nil
	}
	if err := rejectSymlinkDir(prismDir); err != nil {
		return df, nil, false, false, 0, err
	}
	info, err := os.Lstat(prismDir)
	if err != nil {
		if os.IsNotExist(err) {
			return df, nil, false, false, 0, nil
		}
		return df, nil, false, false, 0, err
	}
	if !info.IsDir() {
		return df, nil, false, false, 0, fmt.Errorf("prism path %s is not a directory", prismDir)
	}

	var totalBytes int64
	hasData := false
	if fi, err := os.Lstat(filepath.Join(prismDir, "data.db")); err == nil && fi.Mode().IsRegular() {
		hasData = true
		totalBytes += fi.Size()
	}
	hasCfg := false
	if fi, err := os.Lstat(filepath.Join(prismDir, "prism-config.db")); err == nil && fi.Mode().IsRegular() {
		hasCfg = true
		totalBytes += fi.Size()
	}

	mediaFiles, mediaBytes := scanPrismMediaStats(prismDir)
	totalBytes += mediaBytes

	if !hasData && !hasCfg && mediaFiles == 0 {
		return df, nil, false, false, 0, nil
	}

	projects, err := DiscoverPrismProjects(prismDir)
	if err != nil {
		return df, nil, hasData, hasCfg, mediaFiles, err
	}
	df.Detected = true
	df.TotalBytes = totalBytes
	return df, projects, hasData, hasCfg, mediaFiles, nil
}

func scanPrismMediaStats(prismDir string) (int, int64) {
	mediaDir := filepath.Join(prismDir, "media")
	if err := backup.RejectSymlinkInChain(mediaDir); err != nil {
		return 0, 0
	}
	info, err := os.Lstat(mediaDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return 0, 0
	}
	count := 0
	var total int64
	_ = filepath.WalkDir(mediaDir, func(p string, d fs.DirEntry, walkErr error) error {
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
			return nil
		}
		fi, lErr := os.Lstat(p)
		if lErr == nil && fi.Mode().IsRegular() {
			count++
			total += fi.Size()
		}
		return nil
	})
	return count, total
}

func Discover(env platform.Env) (*DiscoveryResult, error) {
	res := &DiscoveryResult{}
	res.MCPServers = discoverMCPServers(env)
	mcpSet := make(map[string]bool, len(res.MCPServers))
	for _, s := range res.MCPServers {
		mcpSet[s] = true
	}

	phProjectMap := make(map[string]*PortableHistoryProjectInfo)
	phProjectHarnesses := make(map[string]map[string]bool)

	for _, def := range BuiltinFlows() {
		if def.ID == FlowIDPrism {
			df, projects, hasData, hasCfg, mediaCnt, err := discoverPrismFlow(def, env)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("prism discovery: %v", err))
			}
			res.PrismProjects = projects
			res.PrismHasData = hasData
			res.PrismHasCfg = hasCfg
			res.PrismMediaCnt = mediaCnt
			res.Flows = append(res.Flows, df)
			continue
		}
		df, err := discoverFileFlow(def, env, mcpSet)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("flow %s discovery: %v", def.ID, err))
		}
		if def.ID == FlowIDAntigravity || def.ID == FlowIDClaude {
			phOpt, phProjs, phWarn := discoverPortableHistoryForFlow(env, def)
			if phWarn != "" {
				res.Warnings = append(res.Warnings, phWarn)
			}
			if phOpt != nil && phOpt.ItemCount > 0 {
				df.OptIns = append(df.OptIns, *phOpt)
				df.Detected = true
				for _, p := range phProjs {
					agg, ok := phProjectMap[p.Name]
					if !ok {
						agg = &PortableHistoryProjectInfo{Name: p.Name}
						phProjectMap[p.Name] = agg
						phProjectHarnesses[p.Name] = make(map[string]bool)
					}
					agg.TranscriptCount += p.TranscriptCount
					agg.EstimatedBytes += p.EstimatedBytes
					if p.Harness != "" {
						phProjectHarnesses[p.Name][p.Harness] = true
					}
				}
			}
		}
		res.Flows = append(res.Flows, df)
	}

	if len(phProjectMap) > 0 {
		out := make([]PortableHistoryProjectInfo, 0, len(phProjectMap))
		for name, info := range phProjectMap {
			if hs := phProjectHarnesses[name]; len(hs) == 1 {
				for h := range hs {
					info.Harness = h
				}
			}
			out = append(out, *info)
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].Name < out[j].Name
		})
		res.PortableHistoryProjects = out
	}

	userFlows, loadWarnings, err := LoadUserFlows(env.FlowsDir(), env)
	res.Warnings = append(res.Warnings, loadWarnings...)
	if err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("custom flows: %v", err))
	}
	for _, def := range userFlows {
		df, fErr := discoverFileFlow(def, env, mcpSet)
		if fErr != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("flow %s discovery: %v", def.ID, fErr))
			continue
		}
		res.Flows = append(res.Flows, df)
	}

	return res, nil
}
