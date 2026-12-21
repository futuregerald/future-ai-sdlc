package syncbundle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

type ExportOptions struct {
	OutputPath       string
	Password         []byte
	KDFParams        KDFParams
	SDLCVersion      string
	Flows            []string
	IncludeOptIn     []string
	PrismProjects    []string
	PrismMode        string
	HistoryProjects  []string
	HistoryExclude   []string
	AllowCustomHooks bool
	DryRun           bool
}

type ExportResult struct {
	OutputPath      string
	SHA256          string
	Manifest        Manifest
	TotalFiles      int
	TotalBytes      int64
	PrismMode       string
	PrismProjects   []string
	PortableHistory *PortableHistoryManifest
	CustomFlows     []string
	HooksExecuted   []string
	Warnings        []string
	DryRun          bool
}

type ImportOptions struct {
	BundlePath       string
	Password         []byte
	Flows            []string
	IncludeOptIn     []string
	PrismProjects    []string
	HistoryProjects  []string
	HistoryExclude   []string
	ConflictMode     string
	NoBackup         bool
	AllowCustomHooks bool
	DryRun           bool
}

type ImportPreview struct {
	Manifest        Manifest
	Flows           []ManifestFlow
	Prism           *PrismManifest
	PortableHistory *PortableHistoryManifest
	CustomFlows     []string
	TotalFiles      int
	TotalBytes      int64
}

type ImportResult struct {
	Manifest                Manifest
	SnapshotID              string
	WrittenFiles            []string
	MergedFiles             []string
	SkippedFiles            []string
	CustomFlows             []string
	PrismStats              *PrismImportStats
	PrismMode               string
	PortableHistoryFiles    int
	PortableHistoryProjects []string
	HooksExecuted           []string
	Warnings                []string
	DryRun                  bool
}

func ResolvePassword(passwordFile string, envGetter func(string) string, promptFn func(confirm bool) ([]byte, error), warnWriter io.Writer) ([]byte, error) {
	if passwordFile != "" {
		info, err := os.Stat(passwordFile)
		if err != nil {
			return nil, fmt.Errorf("reading password file %s: %w", passwordFile, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("password file %s is a directory", passwordFile)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 && warnWriter != nil {
			_, _ = fmt.Fprintf(warnWriter, "warning: password file %s has permissions %04o (recommend 0600)\n", passwordFile, info.Mode().Perm())
		}
		raw, err := os.ReadFile(passwordFile)
		if err != nil {
			return nil, fmt.Errorf("reading password file %s: %w", passwordFile, err)
		}
		if bytes.HasSuffix(raw, []byte("\r\n")) {
			raw = raw[:len(raw)-2]
		} else if bytes.HasSuffix(raw, []byte("\n")) {
			raw = raw[:len(raw)-1]
		}
		if len(raw) == 0 {
			return nil, ErrEmptyPassword
		}
		return raw, nil
	}

	if envGetter != nil {
		if val := envGetter("SDLC_PASSWORD"); val != "" {
			return []byte(val), nil
		}
	}

	if promptFn != nil {
		pw, err := promptFn(false)
		if err != nil {
			return nil, err
		}
		if len(pw) == 0 {
			return nil, ErrEmptyPassword
		}
		return pw, nil
	}

	return nil, ErrEmptyPassword
}

func optInSelected(includeOptIn []string, flowID, groupID string) bool {
	if groupID == "" {
		return true
	}
	scoped := strings.ToLower(flowID + ":" + groupID)
	plain := strings.ToLower(groupID)
	for _, raw := range includeOptIn {
		item := strings.ToLower(strings.TrimSpace(raw))
		if item == "all" || item == plain || item == scoped {
			return true
		}
	}
	return false
}

func makeStringSet(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	out := make(map[string]bool, len(items))
	for _, it := range items {
		trimmed := strings.TrimSpace(it)
		if trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

func sha256File(filePath string) (string, int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func isJSONPath(p string) bool {
	return strings.HasSuffix(strings.ToLower(p), ".json")
}

type exportPayload struct {
	archivePath string
	mode        int64
	data        []byte
	srcFilePath string
	size        int64
	expectedSHA string
}

func collectHookOutFiles(outDir, flowID string) ([]exportPayload, []ManifestFile, error) {
	if err := backup.RejectSymlinkInChain(outDir); err != nil {
		return nil, nil, err
	}
	var payloads []exportPayload
	var mfFiles []ManifestFile
	err := filepath.WalkDir(outDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink %s inside hook output directory", p)
		}
		if d.IsDir() {
			return nil
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular file %s inside hook output directory", p)
		}
		rel, err := filepath.Rel(outDir, p)
		if err != nil {
			return err
		}
		slashed := filepath.ToSlash(rel)
		archivePath := "files/" + flowID + "/_hook/" + slashed
		if err := ValidateArchivePath(archivePath); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		mode := uint32(fi.Mode().Perm())
		if mode == 0 {
			mode = 0600
		}
		payloads = append(payloads, exportPayload{
			archivePath: archivePath,
			mode:        int64(mode),
			data:        data,
			size:        int64(len(data)),
		})
		mfFiles = append(mfFiles, ManifestFile{
			ArchivePath: archivePath,
			FlowID:      flowID,
			Category:    "hook",
			TargetRel:   "_hook/" + slashed,
			Mode:        mode,
			Size:        int64(len(data)),
			SHA256:      sha256Bytes(data),
		})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return payloads, mfFiles, nil
}

func Export(ctx context.Context, env platform.Env, opts ExportOptions) (*ExportResult, error) {
	prismMode := strings.ToLower(strings.TrimSpace(opts.PrismMode))
	if prismMode == "" {
		prismMode = PrismModePortable
	}
	if prismMode != PrismModePortable && prismMode != PrismModeFull {
		return nil, fmt.Errorf("invalid prism mode %q (expected portable or full)", opts.PrismMode)
	}
	if err := validateHistoryGlobs(opts.HistoryProjects); err != nil {
		return nil, err
	}
	if err := validateHistoryGlobs(opts.HistoryExclude); err != nil {
		return nil, err
	}
	if !opts.DryRun {
		if len(opts.Password) == 0 {
			return nil, ErrEmptyPassword
		}
		if strings.TrimSpace(opts.OutputPath) == "" {
			return nil, errors.New("empty export output path")
		}
	}

	params := opts.KDFParams
	if params.Time == 0 && params.MemoryKiB == 0 && params.Threads == 0 && params.ChunkSize == 0 {
		params = DefaultKDFParams()
	}

	disc, err := Discover(env)
	if err != nil {
		return nil, err
	}

	flowFilter := makeStringSet(opts.Flows)
	knownFlowIDs := make(map[string]bool, len(disc.Flows))
	for _, df := range disc.Flows {
		knownFlowIDs[df.Def.ID] = true
	}
	for reqID := range flowFilter {
		if !knownFlowIDs[reqID] {
			return nil, fmt.Errorf("unknown flow id %q", reqID)
		}
	}

	goos := env.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := env.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	manifest := Manifest{
		Version:     ManifestVersion,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		SourceOS:    goos,
		SourceArch:  goarch,
		SDLCVersion: opts.SDLCVersion,
	}

	var payloads []exportPayload
	var warnings []string
	warnings = append(warnings, disc.Warnings...)
	var hooksExecuted []string

	var fullStageDir string
	defer func() {
		if fullStageDir != "" {
			_ = os.RemoveAll(fullStageDir)
		}
	}()

	var historyStageDir string
	defer func() {
		if historyStageDir != "" {
			_ = os.RemoveAll(historyStageDir)
		}
	}()

	var exportedPrismProjects []string
	var portableHistoryHarnesses []string
	flowDefsByID := make(map[string]FlowDef, len(disc.Flows))
	for _, df := range disc.Flows {
		flowDefsByID[df.Def.ID] = df.Def
	}

	for _, df := range disc.Flows {
		if len(flowFilter) > 0 && !flowFilter[df.Def.ID] {
			continue
		}
		if len(flowFilter) == 0 && !df.Detected {
			continue
		}

		if df.Def.ID == FlowIDPrism {
			if !df.Detected {
				continue
			}
			prismMf, prismFiles, prismPayloads, projNames, pErr := buildPrismExport(env, disc, opts, prismMode, &fullStageDir)
			if pErr != nil {
				return nil, pErr
			}
			manifest.Prism = prismMf
			manifest.Files = append(manifest.Files, prismFiles...)
			payloads = append(payloads, prismPayloads...)
			exportedPrismProjects = projNames

			var flowBytes int64
			for _, f := range prismFiles {
				flowBytes += f.Size
			}
			manifest.Flows = append(manifest.Flows, ManifestFlow{
				ID:         df.Def.ID,
				Name:       df.Def.Name,
				Builtin:    df.Def.Builtin,
				FileCount:  len(prismFiles),
				TotalBytes: flowBytes,
			})
			continue
		}

		var selectedFiles []DiscoveredFile
		selectedFiles = append(selectedFiles, df.Files...)
		var includedGroups []string
		for _, opt := range df.OptIns {
			if opt.Synthetic {
				continue
			}
			if optInSelected(opts.IncludeOptIn, df.Def.ID, opt.Group.ID) {
				selectedFiles = append(selectedFiles, opt.Files...)
				includedGroups = append(includedGroups, opt.Group.ID)
			}
		}
		if (df.Def.ID == FlowIDAntigravity || df.Def.ID == FlowIDClaude) && optInSelected(opts.IncludeOptIn, df.Def.ID, OptInPortableHistory) {
			portableHistoryHarnesses = append(portableHistoryHarnesses, df.Def.ID)
		}

		flowCount := 0
		var flowBytes int64
		for _, f := range selectedFiles {
			if err := backup.RejectSymlinkInChain(f.AbsPath); err != nil {
				return nil, err
			}
			info, err := os.Lstat(f.AbsPath)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			var mfEntry ManifestFile
			if f.NormalizeHome {
				raw, err := os.ReadFile(f.AbsPath)
				if err != nil {
					return nil, err
				}
				norm, changed := NormalizeHome(raw, env.HomeDir, goos)
				mfEntry = ManifestFile{
					ArchivePath:    f.ArchivePath,
					FlowID:         f.FlowID,
					OptInGroup:     f.OptInGroup,
					TargetRel:      f.TargetRel,
					Mode:           f.Mode,
					Size:           int64(len(norm)),
					SHA256:         sha256Bytes(norm),
					HomeNormalized: changed,
					Sensitive:      f.Sensitive,
					JSONMerge:      f.JSONMerge,
				}
				if !opts.DryRun {
					payloads = append(payloads, exportPayload{
						archivePath: f.ArchivePath,
						mode:        int64(f.Mode),
						data:        norm,
						size:        int64(len(norm)),
					})
				}
			} else {
				var sum string
				sz := info.Size()
				if !opts.DryRun {
					sum, sz, err = sha256File(f.AbsPath)
					if err != nil {
						return nil, err
					}
					payloads = append(payloads, exportPayload{
						archivePath: f.ArchivePath,
						mode:        int64(f.Mode),
						srcFilePath: f.AbsPath,
						size:        sz,
						expectedSHA: sum,
					})
				}
				mfEntry = ManifestFile{
					ArchivePath: f.ArchivePath,
					FlowID:      f.FlowID,
					OptInGroup:  f.OptInGroup,
					TargetRel:   f.TargetRel,
					Mode:        f.Mode,
					Size:        sz,
					SHA256:      sum,
					Sensitive:   f.Sensitive,
					JSONMerge:   f.JSONMerge,
				}
			}

			manifest.Files = append(manifest.Files, mfEntry)
			if df.Def.ID == FlowIDCustomFlows {
				manifest.CustomFlows = append(manifest.CustomFlows, filepath.Base(f.AbsPath))
			}
			flowCount++
			flowBytes += mfEntry.Size
		}

		if !df.Def.Builtin && df.Def.Hooks != nil && len(df.Def.Hooks.ExportCmd) > 0 {
			if opts.AllowCustomHooks {
				if !opts.DryRun {
					outDir, err := os.MkdirTemp("", "sdlc-hook-out-*")
					if err != nil {
						return nil, err
					}
					if err := os.Chmod(outDir, 0700); err != nil {
						_ = os.RemoveAll(outDir)
						return nil, err
					}
					_, hErr := RunApprovedHook(ctx, df.Def.Hooks.ExportCmd, nil, map[string]string{
						"OUT_DIR": outDir,
						"HOME":    env.HomeDir,
						"FLOW_ID": df.Def.ID,
					})
					if hErr != nil {
						_ = os.RemoveAll(outDir)
						return nil, fmt.Errorf("custom export hook for flow %s failed: %w", df.Def.ID, hErr)
					}
					hPayloads, hFiles, cErr := collectHookOutFiles(outDir, df.Def.ID)
					_ = os.RemoveAll(outDir)
					if cErr != nil {
						return nil, cErr
					}
					payloads = append(payloads, hPayloads...)
					manifest.Files = append(manifest.Files, hFiles...)
					for _, hf := range hFiles {
						flowCount++
						flowBytes += hf.Size
					}
					hooksExecuted = append(hooksExecuted, df.Def.ID)
				}
			} else {
				warnings = append(warnings, fmt.Sprintf("skipped custom export hook for flow %s (requires AllowCustomHooks)", df.Def.ID))
			}
		}

		if flowCount > 0 || len(includedGroups) > 0 {
			manifest.Flows = append(manifest.Flows, ManifestFlow{
				ID:          df.Def.ID,
				Name:        df.Def.Name,
				Builtin:     df.Def.Builtin,
				FileCount:   flowCount,
				TotalBytes:  flowBytes,
				OptInGroups: includedGroups,
			})
		}
	}

	if len(portableHistoryHarnesses) > 0 {
		phManifest, phFiles, phPayloads, phWarns, phErr := buildPortableHistoryExport(env, portableHistoryHarnesses, opts, &historyStageDir)
		warnings = append(warnings, phWarns...)
		if phErr != nil {
			return nil, phErr
		}
		if phManifest != nil && len(phFiles) > 0 {
			manifest.PortableHistory = phManifest
			manifest.Files = append(manifest.Files, phFiles...)
			payloads = append(payloads, phPayloads...)

			flowIdxByID := make(map[string]int, len(manifest.Flows))
			for idx, mfFlow := range manifest.Flows {
				flowIdxByID[mfFlow.ID] = idx
			}
			for _, pf := range phFiles {
				idx, exists := flowIdxByID[pf.FlowID]
				if !exists {
					def := flowDefsByID[pf.FlowID]
					manifest.Flows = append(manifest.Flows, ManifestFlow{
						ID:      pf.FlowID,
						Name:    def.Name,
						Builtin: def.Builtin,
					})
					idx = len(manifest.Flows) - 1
					flowIdxByID[pf.FlowID] = idx
				}
				manifest.Flows[idx].FileCount++
				manifest.Flows[idx].TotalBytes += pf.Size
				hasGroup := false
				for _, g := range manifest.Flows[idx].OptInGroups {
					if g == OptInPortableHistory {
						hasGroup = true
						break
					}
				}
				if !hasGroup {
					manifest.Flows[idx].OptInGroups = append(manifest.Flows[idx].OptInGroups, OptInPortableHistory)
				}
			}
		}
	} else if (len(opts.HistoryProjects) > 0 || len(opts.HistoryExclude) > 0) &&
		!optInSelected(opts.IncludeOptIn, FlowIDAntigravity, OptInPortableHistory) &&
		!optInSelected(opts.IncludeOptIn, FlowIDClaude, OptInPortableHistory) {
		warnings = append(warnings, "--history-projects / --history-exclude ignored because portable-history opt-in is not enabled")
	}

	sort.Strings(manifest.CustomFlows)

	var totalBytes int64
	for _, f := range manifest.Files {
		totalBytes += f.Size
	}

	res := &ExportResult{
		OutputPath:      opts.OutputPath,
		Manifest:        manifest,
		TotalFiles:      len(manifest.Files),
		TotalBytes:      totalBytes,
		PrismMode:       prismMode,
		PrismProjects:   exportedPrismProjects,
		PortableHistory: manifest.PortableHistory,
		CustomFlows:     manifest.CustomFlows,
		HooksExecuted:   hooksExecuted,
		Warnings:        warnings,
		DryRun:          opts.DryRun,
	}

	if opts.DryRun {
		return res, nil
	}

	bundleSHA, err := CreateBundle(opts.OutputPath, opts.Password, params, manifest, func(bw *BundleWriter) error {
		for _, p := range payloads {
			if p.srcFilePath != "" {
				if err := bw.WriteFileVerified(p.archivePath, p.srcFilePath, p.size, p.expectedSHA, p.mode); err != nil {
					return err
				}
			} else {
				if err := bw.WriteBytes(p.archivePath, p.data, p.mode); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	res.SHA256 = bundleSHA
	return res, nil
}

func buildPrismExport(
	env platform.Env,
	disc *DiscoveryResult,
	opts ExportOptions,
	prismMode string,
	fullStageDir *string,
) (*PrismManifest, []ManifestFile, []exportPayload, []string, error) {
	prismDir := env.PrismDataDir()
	if err := rejectSymlinkDir(prismDir); err != nil {
		return nil, nil, nil, nil, err
	}
	var mfFiles []ManifestFile
	var payloads []exportPayload
	var summaries []PrismProjectSummary
	var projNames []string

	infoByProj := make(map[string]PrismProjectInfo, len(disc.PrismProjects))
	for _, p := range disc.PrismProjects {
		infoByProj[p.Name] = p
	}

	if prismMode == PrismModePortable {
		dump, mediaRels, err := ExportPrismPortable(prismDir, opts.PrismProjects, env)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		projNames = append(projNames, dump.Projects...)
		for _, name := range dump.Projects {
			if info, ok := infoByProj[name]; ok {
				summaries = append(summaries, PrismProjectSummary{
					Name:         info.Name,
					LedgerCount:  info.LedgerCount,
					HandoffCount: info.HandoffCount,
					Knowledge:    info.KnowledgeCount,
					MediaFiles:   info.MediaFiles,
				})
			} else {
				summaries = append(summaries, PrismProjectSummary{Name: name})
			}
		}

		dumpBytes, err := json.Marshal(dump)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("marshaling prism portable dump: %w", err)
		}
		dumpArchive := "prism/portable/dump.json"
		mfFiles = append(mfFiles, ManifestFile{
			ArchivePath: dumpArchive,
			FlowID:      FlowIDPrism,
			Category:    "prism-portable-dump",
			TargetRel:   PrismDataPlaceholder + "/portable/dump.json",
			Mode:        0600,
			Size:        int64(len(dumpBytes)),
			SHA256:      sha256Bytes(dumpBytes),
			Sensitive:   true,
		})
		if !opts.DryRun {
			payloads = append(payloads, exportPayload{
				archivePath: dumpArchive,
				mode:        0600,
				data:        dumpBytes,
				size:        int64(len(dumpBytes)),
			})
		}

		for _, rel := range mediaRels {
			abs := filepath.Join(prismDir, "media", filepath.FromSlash(rel))
			fi, err := os.Lstat(abs)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			var sum string
			sz := fi.Size()
			if !opts.DryRun {
				sum, sz, err = sha256File(abs)
				if err != nil {
					return nil, nil, nil, nil, err
				}
				payloads = append(payloads, exportPayload{
					archivePath: "prism/media/" + rel,
					mode:        int64(fi.Mode().Perm()),
					srcFilePath: abs,
					size:        sz,
					expectedSHA: sum,
				})
			}
			mfFiles = append(mfFiles, ManifestFile{
				ArchivePath: "prism/media/" + rel,
				FlowID:      FlowIDPrism,
				Category:    "prism-media",
				TargetRel:   PrismDataPlaceholder + "/media/" + rel,
				Mode:        uint32(fi.Mode().Perm()),
				Size:        sz,
				SHA256:      sum,
			})
		}

		pm := &PrismManifest{
			Mode:        PrismModePortable,
			Projects:    summaries,
			HasConfigDB: len(dump.ConfigSettings) > 0,
			MediaFiles:  len(mediaRels),
		}
		return pm, mfFiles, payloads, projNames, nil
	}

	for _, p := range disc.PrismProjects {
		projNames = append(projNames, p.Name)
		summaries = append(summaries, PrismProjectSummary{
			Name:         p.Name,
			LedgerCount:  p.LedgerCount,
			HandoffCount: p.HandoffCount,
			Knowledge:    p.KnowledgeCount,
			MediaFiles:   p.MediaFiles,
		})
	}

	var stagedDataDB, stagedCfgDB string
	var mediaRels []string
	var err error
	if opts.DryRun {
		mediaRels, err = collectPrismMediaFiles(prismDir, nil)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if fi, sErr := os.Lstat(filepath.Join(prismDir, "data.db")); sErr == nil && fi.Mode().IsRegular() {
			mfFiles = append(mfFiles, ManifestFile{
				ArchivePath: "prism/full/data.db",
				FlowID:      FlowIDPrism,
				Category:    "prism-full-db",
				TargetRel:   PrismDataPlaceholder + "/data.db",
				Mode:        0600,
				Size:        fi.Size(),
				Sensitive:   true,
			})
		}
		if fi, sErr := os.Lstat(filepath.Join(prismDir, "prism-config.db")); sErr == nil && fi.Mode().IsRegular() {
			mfFiles = append(mfFiles, ManifestFile{
				ArchivePath: "prism/full/prism-config.db",
				FlowID:      FlowIDPrism,
				Category:    "prism-full-config-db",
				TargetRel:   PrismDataPlaceholder + "/prism-config.db",
				Mode:        0600,
				Size:        fi.Size(),
				Sensitive:   true,
			})
		}
	} else {
		dir, mkErr := os.MkdirTemp("", "sdlc-prism-full-*")
		if mkErr != nil {
			return nil, nil, nil, nil, mkErr
		}
		if err := os.Chmod(dir, 0700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, nil, nil, nil, err
		}
		*fullStageDir = dir
		stagedDataDB, stagedCfgDB, mediaRels, err = ExportPrismFull(prismDir, dir)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if stagedDataDB != "" {
			sum, sz, sErr := sha256File(stagedDataDB)
			if sErr != nil {
				return nil, nil, nil, nil, sErr
			}
			mfFiles = append(mfFiles, ManifestFile{
				ArchivePath: "prism/full/data.db",
				FlowID:      FlowIDPrism,
				Category:    "prism-full-db",
				TargetRel:   PrismDataPlaceholder + "/data.db",
				Mode:        0600,
				Size:        sz,
				SHA256:      sum,
				Sensitive:   true,
			})
			payloads = append(payloads, exportPayload{
				archivePath: "prism/full/data.db",
				mode:        0600,
				srcFilePath: stagedDataDB,
				size:        sz,
				expectedSHA: sum,
			})
		}
		if stagedCfgDB != "" {
			sum, sz, sErr := sha256File(stagedCfgDB)
			if sErr != nil {
				return nil, nil, nil, nil, sErr
			}
			mfFiles = append(mfFiles, ManifestFile{
				ArchivePath: "prism/full/prism-config.db",
				FlowID:      FlowIDPrism,
				Category:    "prism-full-config-db",
				TargetRel:   PrismDataPlaceholder + "/prism-config.db",
				Mode:        0600,
				Size:        sz,
				SHA256:      sum,
				Sensitive:   true,
			})
			payloads = append(payloads, exportPayload{
				archivePath: "prism/full/prism-config.db",
				mode:        0600,
				srcFilePath: stagedCfgDB,
				size:        sz,
				expectedSHA: sum,
			})
		}
	}

	for _, rel := range mediaRels {
		abs := filepath.Join(prismDir, "media", filepath.FromSlash(rel))
		fi, lErr := os.Lstat(abs)
		if lErr != nil || !fi.Mode().IsRegular() {
			continue
		}
		var sum string
		sz := fi.Size()
		if !opts.DryRun {
			sum, sz, lErr = sha256File(abs)
			if lErr != nil {
				return nil, nil, nil, nil, lErr
			}
			payloads = append(payloads, exportPayload{
				archivePath: "prism/media/" + rel,
				mode:        int64(fi.Mode().Perm()),
				srcFilePath: abs,
				size:        sz,
				expectedSHA: sum,
			})
		}
		mfFiles = append(mfFiles, ManifestFile{
			ArchivePath: "prism/media/" + rel,
			FlowID:      FlowIDPrism,
			Category:    "prism-media",
			TargetRel:   PrismDataPlaceholder + "/media/" + rel,
			Mode:        uint32(fi.Mode().Perm()),
			Size:        sz,
			SHA256:      sum,
		})
	}

	pm := &PrismManifest{
		Mode:        PrismModeFull,
		Projects:    summaries,
		HasConfigDB: stagedCfgDB != "" || disc.PrismHasCfg,
		MediaFiles:  len(mediaRels),
	}
	return pm, mfFiles, payloads, projNames, nil
}

func PreviewImport(bundlePath string, password []byte) (*ImportPreview, error) {
	if len(password) == 0 {
		return nil, ErrEmptyPassword
	}
	mf, err := InspectBundle(bundlePath, password)
	if err != nil {
		return nil, err
	}
	if mf.PortableHistory != nil {
		for _, p := range mf.PortableHistory.Projects {
			if !IsValidHistoryProjectName(p.Name) {
				return nil, fmt.Errorf("invalid portable-history project name %q in manifest", p.Name)
			}
		}
	}

	flowByID := make(map[string]*ManifestFlow, len(mf.Flows))
	flowOrder := make([]string, 0, len(mf.Flows))
	flowOptInSets := make(map[string]map[string]bool, len(mf.Flows))
	for _, fl := range mf.Flows {
		if _, exists := flowByID[fl.ID]; exists {
			continue
		}
		cp := ManifestFlow{
			ID:      fl.ID,
			Name:    fl.Name,
			Builtin: fl.Builtin,
		}
		flowByID[fl.ID] = &cp
		flowOrder = append(flowOrder, fl.ID)
		flowOptInSets[fl.ID] = make(map[string]bool)
	}

	phHarnessSet := make(map[string]bool)
	phProjMap := make(map[string]*PortableHistoryProjectInfo)
	phProjHarnesses := make(map[string]map[string]bool)
	phTranscriptCount := 0
	var phTotalBytes int64

	var totalBytes int64
	for _, f := range mf.Files {
		if f.Size < 0 {
			return nil, fmt.Errorf("manifest entry %q has negative size %d", f.ArchivePath, f.Size)
		}
		totalBytes += f.Size

		fl, exists := flowByID[f.FlowID]
		if !exists {
			name := f.FlowID
			builtin := false
			if def, ok := builtinFlowDefByID(f.FlowID); ok {
				name = def.Name
				builtin = def.Builtin
			}
			fl = &ManifestFlow{
				ID:      f.FlowID,
				Name:    name,
				Builtin: builtin,
			}
			flowByID[f.FlowID] = fl
			flowOrder = append(flowOrder, f.FlowID)
			flowOptInSets[f.FlowID] = make(map[string]bool)
		}
		fl.FileCount++
		fl.TotalBytes += f.Size
		if f.OptInGroup != "" {
			if !validFlowIDPattern.MatchString(f.OptInGroup) {
				return nil, fmt.Errorf("invalid opt_in_group %q on manifest entry %q", f.OptInGroup, f.ArchivePath)
			}
			flowOptInSets[f.FlowID][f.OptInGroup] = true
		}

		isHistory := strings.HasPrefix(f.ArchivePath, "history/") ||
			f.Category == CategoryPortableHistory ||
			f.Category == CategoryPortableHistoryIndex
		if isHistory {
			proj, isIdx, pErr := validatePortableHistoryArchivePath(f.ArchivePath, f.FlowID)
			if pErr != nil {
				return nil, pErr
			}
			flowOptInSets[f.FlowID][OptInPortableHistory] = true
			if !isIdx {
				if !IsValidHistoryProjectName(proj) {
					return nil, fmt.Errorf("invalid portable-history project name %q in %q", proj, f.ArchivePath)
				}
				phTranscriptCount++
				phTotalBytes += f.Size
				phHarnessSet[f.FlowID] = true
				pInfo, ok := phProjMap[proj]
				if !ok {
					pInfo = &PortableHistoryProjectInfo{Name: proj}
					phProjMap[proj] = pInfo
					phProjHarnesses[proj] = make(map[string]bool)
				}
				pInfo.TranscriptCount++
				pInfo.EstimatedBytes += f.Size
				phProjHarnesses[proj][f.FlowID] = true
			}
		}
	}

	reconciledFlows := make([]ManifestFlow, 0, len(flowOrder))
	for _, id := range flowOrder {
		fl := flowByID[id]
		if optSet := flowOptInSets[id]; len(optSet) > 0 {
			groups := make([]string, 0, len(optSet))
			for g := range optSet {
				groups = append(groups, g)
			}
			sort.Strings(groups)
			fl.OptInGroups = groups
		}
		reconciledFlows = append(reconciledFlows, *fl)
	}

	var reconciledPH *PortableHistoryManifest
	if phTranscriptCount > 0 {
		harnesses := make([]string, 0, len(phHarnessSet))
		for h := range phHarnessSet {
			harnesses = append(harnesses, h)
		}
		sort.Strings(harnesses)

		projList := make([]PortableHistoryProjectInfo, 0, len(phProjMap))
		for name, info := range phProjMap {
			if hs := phProjHarnesses[name]; len(hs) == 1 {
				for h := range hs {
					info.Harness = h
				}
			}
			projList = append(projList, *info)
		}
		sort.Slice(projList, func(i, j int) bool {
			return projList[i].Name < projList[j].Name
		})

		truncatedCount := 0
		if mf.PortableHistory != nil && mf.PortableHistory.TruncatedCount > 0 {
			truncatedCount = mf.PortableHistory.TruncatedCount
		}
		reconciledPH = &PortableHistoryManifest{
			Harnesses:       harnesses,
			Projects:        projList,
			TranscriptCount: phTranscriptCount,
			TotalBytes:      phTotalBytes,
			TruncatedCount:  truncatedCount,
		}
	}

	return &ImportPreview{
		Manifest:        *mf,
		Flows:           reconciledFlows,
		Prism:           mf.Prism,
		PortableHistory: reconciledPH,
		CustomFlows:     mf.CustomFlows,
		TotalFiles:      len(mf.Files),
		TotalBytes:      totalBytes,
	}, nil
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func builtinFlowDefByID(id string) (FlowDef, bool) {
	for _, f := range BuiltinFlows() {
		if f.ID == id {
			return f, true
		}
	}
	return FlowDef{}, false
}

func matchBuiltinFlowRel(def FlowDef, rel string) (optInGroup string, sensitive bool, ok bool) {
	if matchesAnyGlob(def.Exclude, rel) {
		return "", false, false
	}
	if matchesAnyGlob(def.Include, rel) {
		return "", false, true
	}
	for _, grp := range def.OptIn {
		if matchesAnyGlob(grp.Include, rel) {
			return grp.ID, grp.Sensitive, true
		}
	}
	return "", false, false
}

func isSensitiveHomeRel(rel string) bool {
	lower := strings.ToLower(strings.TrimPrefix(filepath.ToSlash(rel), "/"))
	switch lower {
	case ".ssh", ".gnupg", ".aws", "library/launchagents", ".config/autostart",
		".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".profile", ".zshenv":
		return true
	}
	for _, prefix := range []string{
		".ssh/",
		".gnupg/",
		".aws/",
		"library/launchagents/",
		".config/autostart/",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func isProtectedAppStateRel(rel string) bool {
	lower := strings.ToLower(strings.TrimPrefix(filepath.ToSlash(rel), "/"))
	if lower == "flows" || strings.HasPrefix(lower, "flows/") {
		return true
	}
	if lower == "backups" || strings.HasPrefix(lower, "backups/") {
		return true
	}
	if lower == "history" || strings.HasPrefix(lower, "history/") {
		return true
	}
	if lower == "state.json" {
		return true
	}
	return false
}

func targetMapKey(targetPath, goos string) string {
	clean := filepath.Clean(targetPath)
	if isCaseInsensitiveOS(goos) {
		return strings.ToLower(clean)
	}
	return clean
}

func isPathInProtectedAppState(resolved string, env platform.Env) bool {
	for _, stateDir := range []string{env.CanonicalAppStateDir(), env.AppStateDir(), env.LegacyAppStateDir()} {
		if stateDir == "" {
			continue
		}
		rel, ok := relWithinBaseDirForOS(stateDir, resolved, env.GOOS)
		if !ok {
			continue
		}
		if isProtectedAppStateRel(rel) {
			return true
		}
	}
	return false
}

func resolveBaseTargetRel(raw string, env platform.Env) (string, string, string, error) {
	if raw == "" || strings.ContainsRune(raw, '\x00') || pathHasDotDot(raw) {
		return "", "", "", fmt.Errorf("invalid target_rel %q", raw)
	}
	var placeholder, base, rel string
	switch {
	case strings.HasPrefix(raw, HomePlaceholder+"/"):
		placeholder = HomePlaceholder
		base = env.HomeDir
		rel = raw[len(HomePlaceholder)+1:]
	case strings.HasPrefix(raw, AppStatePlaceholder+"/"):
		placeholder = AppStatePlaceholder
		base = env.AppStateDir()
		rel = raw[len(AppStatePlaceholder)+1:]
	case strings.HasPrefix(raw, PrismDataPlaceholder+"/"):
		placeholder = PrismDataPlaceholder
		base = env.PrismDataDir()
		rel = raw[len(PrismDataPlaceholder)+1:]
	default:
		return "", "", "", fmt.Errorf("target_rel %q must start with a recognized root placeholder", raw)
	}
	if base == "" {
		return "", "", "", fmt.Errorf("target base directory is empty for %q", raw)
	}
	if err := ValidateArchivePath(rel); err != nil {
		return "", "", "", fmt.Errorf("invalid target relative path in %q: %w", raw, err)
	}
	resolved := filepath.Clean(filepath.Join(base, filepath.FromSlash(rel)))
	if !isWithinBaseDir(base, resolved) {
		return "", "", "", fmt.Errorf("target path %q escapes root directory", raw)
	}
	return resolved, placeholder, rel, nil
}

func resolveImportTargetPath(mf ManifestFile, env platform.Env, opts ImportOptions, preExistingByID map[string]FlowDef) (string, bool, error) {
	if err := ValidateArchivePath(mf.ArchivePath); err != nil {
		return "", false, err
	}
	if strings.HasPrefix(mf.ArchivePath, "history/") || mf.Category == CategoryPortableHistory || mf.Category == CategoryPortableHistoryIndex {
		if mf.FlowID != FlowIDAntigravity && mf.FlowID != FlowIDClaude {
			return "", false, fmt.Errorf("portable-history entry %q is only allowed for antigravity or claude, got %q", mf.ArchivePath, mf.FlowID)
		}
		if mf.OptInGroup != OptInPortableHistory {
			return "", false, fmt.Errorf("portable-history entry %q must have opt_in_group %q, got %q", mf.ArchivePath, OptInPortableHistory, mf.OptInGroup)
		}
		if !optInSelected(opts.IncludeOptIn, mf.FlowID, OptInPortableHistory) {
			return "", false, fmt.Errorf("portable-history entry %q requires opt-in group %q", mf.ArchivePath, OptInPortableHistory)
		}
		_, isIndex, err := validatePortableHistoryArchivePath(mf.ArchivePath, mf.FlowID)
		if err != nil {
			return "", false, err
		}
		wantTarget := AppStatePlaceholder + "/" + mf.ArchivePath
		if mf.TargetRel != wantTarget {
			return "", false, fmt.Errorf("portable-history entry %q target_rel %q does not match required %q", mf.ArchivePath, mf.TargetRel, wantTarget)
		}
		if mf.JSONMerge {
			return "", false, fmt.Errorf("portable-history entry %q cannot set json_merge", mf.ArchivePath)
		}
		if mf.HomeNormalized {
			return "", false, fmt.Errorf("portable-history entry %q cannot set home_normalized", mf.ArchivePath)
		}
		if isIndex {
			if mf.Category != CategoryPortableHistoryIndex {
				return "", false, fmt.Errorf("portable-history index %q must have category %q", mf.ArchivePath, CategoryPortableHistoryIndex)
			}
			return "", true, nil
		}
		if mf.Category != CategoryPortableHistory {
			return "", false, fmt.Errorf("portable-history transcript %q must have category %q", mf.ArchivePath, CategoryPortableHistory)
		}
		resolved, _, _, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		return resolved, true, nil
	}
	switch mf.FlowID {
	case FlowIDAntigravity:
		prefix := "files/antigravity/"
		if !strings.HasPrefix(mf.ArchivePath, prefix) {
			return "", false, fmt.Errorf("antigravity entry %q must have prefix %q", mf.ArchivePath, prefix)
		}
		rel := mf.ArchivePath[len(prefix):]
		if err := ValidateArchivePath(rel); err != nil {
			return "", false, err
		}
		wantTarget := HomePlaceholder + "/.gemini/" + rel
		if mf.TargetRel != wantTarget {
			return "", false, fmt.Errorf("antigravity entry %q target_rel %q does not match required %q", mf.ArchivePath, mf.TargetRel, wantTarget)
		}
		agDef, _ := builtinFlowDefByID(FlowIDAntigravity)
		optGrp, forcedSens, ok := matchBuiltinFlowRel(agDef, rel)
		if !ok {
			return "", false, fmt.Errorf("antigravity entry %q is outside built-in allowed paths", mf.ArchivePath)
		}
		if optGrp != "" {
			if mf.OptInGroup != optGrp {
				return "", false, fmt.Errorf("antigravity opt-in entry %q has mismatched opt_in_group %q (expected %q)", mf.ArchivePath, mf.OptInGroup, optGrp)
			}
			if !optInSelected(opts.IncludeOptIn, FlowIDAntigravity, optGrp) {
				return "", false, fmt.Errorf("antigravity opt-in entry %q requires opt-in group %q", mf.ArchivePath, optGrp)
			}
		}
		resolved, _, _, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		return resolved, mf.Sensitive || forcedSens, nil

	case FlowIDClaude:
		prefix := "files/claude/"
		if !strings.HasPrefix(mf.ArchivePath, prefix) {
			return "", false, fmt.Errorf("claude entry %q must have prefix %q", mf.ArchivePath, prefix)
		}
		rel := mf.ArchivePath[len(prefix):]
		if err := ValidateArchivePath(rel); err != nil {
			return "", false, err
		}
		wantTarget := HomePlaceholder + "/" + rel
		if mf.TargetRel != wantTarget {
			return "", false, fmt.Errorf("claude entry %q target_rel %q does not match required %q", mf.ArchivePath, mf.TargetRel, wantTarget)
		}
		clDef, _ := builtinFlowDefByID(FlowIDClaude)
		optGrp, forcedSens, ok := matchBuiltinFlowRel(clDef, rel)
		if !ok {
			return "", false, fmt.Errorf("claude entry %q is outside built-in allowed paths", mf.ArchivePath)
		}
		if optGrp != "" {
			if mf.OptInGroup != optGrp {
				return "", false, fmt.Errorf("claude opt-in entry %q has mismatched opt_in_group %q (expected %q)", mf.ArchivePath, mf.OptInGroup, optGrp)
			}
			if !optInSelected(opts.IncludeOptIn, FlowIDClaude, optGrp) {
				return "", false, fmt.Errorf("claude opt-in entry %q requires opt-in group %q", mf.ArchivePath, optGrp)
			}
		}
		resolved, _, _, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		return resolved, mf.Sensitive || forcedSens, nil

	case FlowIDPrism:
		switch mf.ArchivePath {
		case "prism/portable/dump.json":
			if mf.TargetRel != "" && mf.TargetRel != PrismDataPlaceholder+"/portable/dump.json" {
				return "", false, fmt.Errorf("prism portable dump target_rel %q is invalid", mf.TargetRel)
			}
			return "", true, nil
		case "prism/full/data.db":
			if mf.TargetRel != "" && mf.TargetRel != PrismDataPlaceholder+"/data.db" {
				return "", false, fmt.Errorf("prism full data.db target_rel %q is invalid", mf.TargetRel)
			}
			return "", true, nil
		case "prism/full/prism-config.db":
			if mf.TargetRel != "" && mf.TargetRel != PrismDataPlaceholder+"/prism-config.db" {
				return "", false, fmt.Errorf("prism full prism-config.db target_rel %q is invalid", mf.TargetRel)
			}
			return "", true, nil
		}
		if !strings.HasPrefix(mf.ArchivePath, "prism/media/") {
			return "", false, fmt.Errorf("disallowed prism archive path %q", mf.ArchivePath)
		}
		rest := mf.ArchivePath[len("prism/media/"):]
		idx := strings.IndexByte(rest, '/')
		if idx <= 0 || idx >= len(rest)-1 {
			return "", false, fmt.Errorf("invalid prism media archive path %q", mf.ArchivePath)
		}
		proj := rest[:idx]
		if err := validatePrismProjectName(proj); err != nil {
			return "", false, fmt.Errorf("invalid prism media project in %q: %w", mf.ArchivePath, err)
		}
		wantTarget := PrismDataPlaceholder + "/media/" + rest
		if mf.TargetRel != wantTarget {
			return "", false, fmt.Errorf("prism media entry %q target_rel %q does not match required %q", mf.ArchivePath, mf.TargetRel, wantTarget)
		}
		resolved, _, _, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		return resolved, mf.Sensitive, nil

	case FlowIDCustomFlows:
		if !strings.HasPrefix(mf.ArchivePath, "flows/") {
			return "", false, fmt.Errorf("custom-flows entry %q must have prefix flows/", mf.ArchivePath)
		}
		name := mf.ArchivePath[len("flows/"):]
		lower := strings.ToLower(name)
		if strings.Contains(name, "/") || (!strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml")) {
			return "", false, fmt.Errorf("invalid custom flow archive path %q", mf.ArchivePath)
		}
		wantTarget := AppStatePlaceholder + "/flows/" + name
		if mf.TargetRel != wantTarget {
			return "", false, fmt.Errorf("custom flow %q target_rel %q does not match required %q", mf.ArchivePath, mf.TargetRel, wantTarget)
		}
		resolved, _, _, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		return resolved, mf.Sensitive, nil

	default:
		if !validFlowIDPattern.MatchString(mf.FlowID) || isReservedBuiltinFlowID(mf.FlowID) {
			return "", false, fmt.Errorf("invalid custom flow_id %q", mf.FlowID)
		}
		if strings.HasPrefix(mf.ArchivePath, "prism/") || strings.HasPrefix(mf.ArchivePath, "flows/") || strings.HasPrefix(mf.ArchivePath, "history/") {
			return "", false, fmt.Errorf("custom flow %q cannot reference reserved archive prefix %q", mf.FlowID, mf.ArchivePath)
		}
		if mf.Category == "hook" {
			hookPrefix := "files/" + mf.FlowID + "/_hook/"
			if !strings.HasPrefix(mf.ArchivePath, hookPrefix) {
				return "", false, fmt.Errorf("hook entry %q does not match flow %q", mf.ArchivePath, mf.FlowID)
			}
			rel := mf.ArchivePath[len(hookPrefix):]
			if err := ValidateArchivePath(rel); err != nil {
				return "", false, err
			}
			if mf.TargetRel != "_hook/"+rel {
				return "", false, fmt.Errorf("hook entry %q target_rel %q mismatch", mf.ArchivePath, mf.TargetRel)
			}
			return "", mf.Sensitive, nil
		}
		flowPrefix := "files/" + mf.FlowID + "/"
		if !strings.HasPrefix(mf.ArchivePath, flowPrefix) || strings.HasPrefix(mf.ArchivePath, flowPrefix+"_hook/") {
			return "", false, fmt.Errorf("custom flow entry %q must have prefix %q", mf.ArchivePath, flowPrefix)
		}
		resolved, placeholder, rel, err := resolveBaseTargetRel(mf.TargetRel, env)
		if err != nil {
			return "", false, err
		}
		if placeholder == PrismDataPlaceholder {
			return "", false, fmt.Errorf("custom flow %q cannot target %s", mf.FlowID, PrismDataPlaceholder)
		}
		if placeholder == AppStatePlaceholder && isProtectedAppStateRel(rel) {
			return "", false, fmt.Errorf("custom flow %q cannot target protected app state path %q", mf.FlowID, mf.TargetRel)
		}
		if placeholder == HomePlaceholder && isSensitiveHomeRel(rel) {
			return "", false, fmt.Errorf("custom flow %q cannot target sensitive home path %q", mf.FlowID, mf.TargetRel)
		}
		if isPathInProtectedAppState(resolved, env) {
			return "", false, fmt.Errorf("custom flow %q cannot target protected app state path %q", mf.FlowID, mf.TargetRel)
		}
		if pf, exists := preExistingByID[mf.FlowID]; exists && pf.Root != "" {
			pfRoot, _, rErr := resolveFlowRoot(pf.Root, env)
			if rErr != nil {
				return "", false, fmt.Errorf("resolving pre-installed custom flow %q root: %w", mf.FlowID, rErr)
			}
			if !isWithinBaseDir(pfRoot, resolved) {
				return "", false, fmt.Errorf("custom flow %q target %q escapes pre-installed root %q", mf.FlowID, mf.TargetRel, pfRoot)
			}
		}
		return resolved, mf.Sensitive, nil
	}
}

func prismMediaProjectFromArchive(archivePath string) string {
	if !strings.HasPrefix(archivePath, "prism/media/") {
		return ""
	}
	rest := archivePath[len("prism/media/"):]
	idx := strings.IndexByte(rest, '/')
	if idx <= 0 {
		return ""
	}
	return rest[:idx]
}

func selectManifestFiles(mf Manifest, opts ImportOptions, env platform.Env, preExistingByID map[string]FlowDef) ([]ManifestFile, map[string]ManifestFile, error) {
	flowFilter := makeStringSet(opts.Flows)
	projFilter := makeStringSet(opts.PrismProjects)
	for p := range projFilter {
		if err := validatePrismDBProjectName(p); err != nil {
			return nil, nil, err
		}
	}

	var selected []ManifestFile
	byArchive := make(map[string]ManifestFile, len(mf.Files))
	seenArchive := make(map[string]bool, len(mf.Files))
	seenTargets := make(map[string]bool, len(mf.Files))
	portableHistoryCount := 0
	var portableHistoryTotalBytes int64

	for _, f := range mf.Files {
		if err := ValidateArchivePath(f.ArchivePath); err != nil {
			return nil, nil, err
		}
		if f.Size < 0 {
			return nil, nil, fmt.Errorf("manifest entry %q has negative size %d", f.ArchivePath, f.Size)
		}
		if seenArchive[f.ArchivePath] {
			return nil, nil, fmt.Errorf("duplicate manifest file entry %q", f.ArchivePath)
		}
		seenArchive[f.ArchivePath] = true

		if len(flowFilter) > 0 && !flowFilter[f.FlowID] {
			continue
		}
		if f.OptInGroup != "" && !optInSelected(opts.IncludeOptIn, f.FlowID, f.OptInGroup) {
			continue
		}
		if f.FlowID == FlowIDPrism && strings.HasPrefix(f.ArchivePath, "prism/media/") && len(projFilter) > 0 {
			if mf.Prism == nil || mf.Prism.Mode == PrismModePortable {
				proj := prismMediaProjectFromArchive(f.ArchivePath)
				if !projFilter[proj] {
					continue
				}
			}
		}
		if (f.FlowID == FlowIDAntigravity || f.FlowID == FlowIDClaude) &&
			f.OptInGroup == OptInPortableHistory &&
			f.Category == CategoryPortableHistory &&
			(len(opts.HistoryProjects) > 0 || len(opts.HistoryExclude) > 0) {
			if proj, isIdx, pErr := validatePortableHistoryArchivePath(f.ArchivePath, f.FlowID); pErr == nil && !isIdx {
				if !matchHistoryProject(proj, opts.HistoryProjects, opts.HistoryExclude) {
					continue
				}
			}
		}
		if !isValidSHA256Hex(f.SHA256) {
			return nil, nil, fmt.Errorf("manifest entry %q has missing or invalid sha256 digest", f.ArchivePath)
		}
		targetPath, forcedSens, err := resolveImportTargetPath(f, env, opts, preExistingByID)
		if err != nil {
			return nil, nil, err
		}
		if f.Category == CategoryPortableHistoryIndex || f.ArchivePath == "history/INDEX.md" {
			if f.Size > MaxManifestBytes {
				return nil, nil, fmt.Errorf("portable-history index %q size %d exceeds maximum %d", f.ArchivePath, f.Size, MaxManifestBytes)
			}
		} else if f.Category == CategoryPortableHistory {
			if f.Size > MaxTranscriptBytes {
				return nil, nil, fmt.Errorf("portable-history entry %q size %d exceeds maximum %d", f.ArchivePath, f.Size, MaxTranscriptBytes)
			}
			portableHistoryCount++
			if portableHistoryCount > MaxPortableHistoryEntries {
				return nil, nil, fmt.Errorf("portable-history entry count %d exceeds maximum %d", portableHistoryCount, MaxPortableHistoryEntries)
			}
			if f.Size > MaxPortableHistoryTotalBytes-portableHistoryTotalBytes {
				return nil, nil, fmt.Errorf("portable-history total size exceeds maximum %d", MaxPortableHistoryTotalBytes)
			}
			portableHistoryTotalBytes += f.Size
		}
		if forcedSens {
			f.Sensitive = true
		}
		if isRegularFileTarget(f) {
			if targetPath == "" {
				return nil, nil, fmt.Errorf("manifest entry %q resolved to empty target path", f.ArchivePath)
			}
			tKey := targetMapKey(targetPath, env.GOOS)
			if seenTargets[tKey] {
				return nil, nil, fmt.Errorf("duplicate resolved target path %q in manifest", targetPath)
			}
			seenTargets[tKey] = true
		}
		selected = append(selected, f)
		byArchive[f.ArchivePath] = f
	}
	return selected, byArchive, nil
}

func isRegularFileTarget(mf ManifestFile) bool {
	if mf.Category == "hook" || mf.Category == CategoryPortableHistoryIndex || mf.ArchivePath == "history/INDEX.md" {
		return false
	}
	if mf.ArchivePath == "prism/portable/dump.json" ||
		mf.ArchivePath == "prism/full/data.db" ||
		mf.ArchivePath == "prism/full/prism-config.db" {
		return false
	}
	return true
}

func Import(ctx context.Context, env platform.Env, opts ImportOptions) (*ImportResult, error) {
	if strings.TrimSpace(opts.BundlePath) == "" {
		return nil, errors.New("empty bundle path")
	}
	if len(opts.Password) == 0 {
		return nil, ErrEmptyPassword
	}
	conflictMode, err := validateConflictMode(opts.ConflictMode)
	if err != nil {
		return nil, err
	}
	if err := validateHistoryGlobs(opts.HistoryProjects); err != nil {
		return nil, err
	}
	if err := validateHistoryGlobs(opts.HistoryExclude); err != nil {
		return nil, err
	}

	preExistingFlows, _, _ := LoadUserFlows(env.FlowsDir(), env)
	preExistingByID := make(map[string]FlowDef, len(preExistingFlows))
	for _, pf := range preExistingFlows {
		preExistingByID[pf.ID] = pf
	}

	br, err := OpenBundle(opts.BundlePath, opts.Password)
	if err != nil {
		return nil, err
	}
	defer br.Close()

	manifest := br.Manifest
	selectedList, selectedMap, err := selectManifestFiles(manifest, opts, env, preExistingByID)
	if err != nil {
		return nil, err
	}

	var stageDir string
	if !opts.DryRun {
		stageDir, err = os.MkdirTemp("", "sdlc-import-stage-*")
		if err != nil {
			return nil, err
		}
		if err := os.Chmod(stageDir, 0700); err != nil {
			_ = os.RemoveAll(stageDir)
			return nil, err
		}
		defer os.RemoveAll(stageDir)
	}

	stagedPaths := make(map[string]string, len(selectedMap))
	verifiedEntries := make(map[string]bool, len(selectedMap))
	entryIdx := 0
	var actualPortableHistoryBytes int64

	for {
		entry, nextErr := br.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nil, nextErr
		}
		mfEntry, wanted := selectedMap[entry.ArchivePath]
		if !wanted {
			if _, err := io.Copy(io.Discard, entry.Reader); err != nil {
				return nil, err
			}
			continue
		}

		if entry.Size != mfEntry.Size {
			return nil, fmt.Errorf("archive entry %q size %d does not match manifest size %d", entry.ArchivePath, entry.Size, mfEntry.Size)
		}

		isIndexEntry := mfEntry.Category == CategoryPortableHistoryIndex || mfEntry.ArchivePath == "history/INDEX.md"
		h := sha256.New()
		var copiedBytes int64
		if opts.DryRun || isIndexEntry {
			var copyErr error
			copiedBytes, copyErr = io.Copy(h, entry.Reader)
			if copyErr != nil {
				return nil, copyErr
			}
		} else {
			entryIdx++
			stageFile := filepath.Join(stageDir, fmt.Sprintf("entry-%06d", entryIdx))
			outF, err := os.OpenFile(stageFile, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			if err != nil {
				return nil, err
			}
			var copyErr error
			copiedBytes, copyErr = io.Copy(io.MultiWriter(outF, h), entry.Reader)
			closeErr := outF.Close()
			if copyErr != nil {
				return nil, copyErr
			}
			if closeErr != nil {
				return nil, closeErr
			}
			stagedPaths[entry.ArchivePath] = stageFile
		}

		if copiedBytes != mfEntry.Size {
			return nil, fmt.Errorf("archive entry %q read %d bytes, expected manifest size %d", entry.ArchivePath, copiedBytes, mfEntry.Size)
		}
		if isIndexEntry {
			if copiedBytes > MaxManifestBytes {
				return nil, fmt.Errorf("portable-history index %q size %d exceeds maximum %d", entry.ArchivePath, copiedBytes, MaxManifestBytes)
			}
		} else if mfEntry.Category == CategoryPortableHistory {
			if copiedBytes > MaxTranscriptBytes {
				return nil, fmt.Errorf("portable-history entry %q size %d exceeds maximum %d", entry.ArchivePath, copiedBytes, MaxTranscriptBytes)
			}
			if copiedBytes > MaxPortableHistoryTotalBytes-actualPortableHistoryBytes {
				return nil, fmt.Errorf("portable-history total imported size exceeds maximum %d", MaxPortableHistoryTotalBytes)
			}
			actualPortableHistoryBytes += copiedBytes
		}

		actualSHA := hex.EncodeToString(h.Sum(nil))
		if !isValidSHA256Hex(mfEntry.SHA256) || !strings.EqualFold(actualSHA, mfEntry.SHA256) {
			return nil, fmt.Errorf("sha256 mismatch for archive entry %q: expected %s, got %s", entry.ArchivePath, mfEntry.SHA256, actualSHA)
		}
		verifiedEntries[entry.ArchivePath] = true
	}

	for _, mfEntry := range selectedList {
		if !verifiedEntries[mfEntry.ArchivePath] {
			return nil, fmt.Errorf("manifest entry %q missing from bundle archive", mfEntry.ArchivePath)
		}
	}

	if err := br.VerifyEOF(); err != nil {
		return nil, err
	}
	_ = br.Close()

	res := &ImportResult{
		Manifest: manifest,
		DryRun:   opts.DryRun,
	}
	if (len(opts.HistoryProjects) > 0 || len(opts.HistoryExclude) > 0) &&
		!optInSelected(opts.IncludeOptIn, FlowIDAntigravity, OptInPortableHistory) &&
		!optInSelected(opts.IncludeOptIn, FlowIDClaude, OptInPortableHistory) {
		res.Warnings = append(res.Warnings, "--history-projects / --history-exclude ignored because portable-history opt-in is not enabled")
	}
	if manifest.Prism != nil {
		if _, ok := selectedMap["prism/portable/dump.json"]; ok {
			res.PrismMode = PrismModePortable
		} else if _, ok := selectedMap["prism/full/data.db"]; ok {
			res.PrismMode = PrismModeFull
		} else if _, ok := selectedMap["prism/full/prism-config.db"]; ok {
			res.PrismMode = PrismModeFull
		}
	}

	if opts.DryRun {
		willRebuildHistoryIndex := false
		phProjSet := make(map[string]bool)
		for _, mfEntry := range selectedList {
			if !isRegularFileTarget(mfEntry) {
				continue
			}
			targetPath, _, rErr := resolveImportTargetPath(mfEntry, env, opts, preExistingByID)
			if rErr != nil {
				return nil, rErr
			}
			_, statErr := os.Lstat(targetPath)
			existed := statErr == nil
			if existed && conflictMode == ConflictSkip {
				res.SkippedFiles = append(res.SkippedFiles, targetPath)
			} else if existed && conflictMode == ConflictMerge && mfEntry.JSONMerge {
				res.MergedFiles = append(res.MergedFiles, targetPath)
			} else {
				res.WrittenFiles = append(res.WrittenFiles, targetPath)
				if mfEntry.Category == CategoryPortableHistory {
					willRebuildHistoryIndex = true
					res.PortableHistoryFiles++
					if proj, isIdx, pErr := validatePortableHistoryArchivePath(mfEntry.ArchivePath, mfEntry.FlowID); pErr == nil && !isIdx {
						phProjSet[proj] = true
					}
				}
			}
			if mfEntry.FlowID == FlowIDCustomFlows {
				res.CustomFlows = append(res.CustomFlows, path.Base(mfEntry.ArchivePath))
			}
		}
		if willRebuildHistoryIndex {
			for p := range phProjSet {
				res.PortableHistoryProjects = append(res.PortableHistoryProjects, p)
			}
			sort.Strings(res.PortableHistoryProjects)
			indexPath := filepath.Join(env.HistoryDir(), "INDEX.md")
			if _, statErr := os.Lstat(indexPath); statErr == nil {
				res.MergedFiles = append(res.MergedFiles, indexPath)
			} else {
				res.WrittenFiles = append(res.WrittenFiles, indexPath)
			}
		}
		return res, nil
	}

	preWillRebuildHistoryIndex := false
	for _, mfEntry := range selectedList {
		if !isRegularFileTarget(mfEntry) {
			continue
		}
		preTarget, _, err := resolveImportTargetPath(mfEntry, env, opts, preExistingByID)
		if err != nil {
			return nil, err
		}
		if err := backup.RejectSymlinkInChain(preTarget); err != nil {
			return nil, err
		}
		preExisted := false
		if info, lErr := os.Lstat(preTarget); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("refusing to write through symlink target %s", preTarget)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("refusing to overwrite directory %s", preTarget)
			}
			preExisted = true
		} else if !os.IsNotExist(lErr) {
			return nil, lErr
		}
		if mfEntry.Category == CategoryPortableHistory && !(preExisted && conflictMode == ConflictSkip) {
			preWillRebuildHistoryIndex = true
		}
	}

	if preWillRebuildHistoryIndex {
		preHistoryDir := env.HistoryDir()
		if preHistoryDir == "" {
			return nil, errors.New("empty portable history directory")
		}
		if err := rejectSymlinkDir(preHistoryDir); err != nil {
			return nil, err
		}
		preIndexPath := filepath.Join(preHistoryDir, "INDEX.md")
		if err := backup.RejectSymlinkInChain(preIndexPath); err != nil {
			return nil, err
		}
		if info, lErr := os.Lstat(preIndexPath); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("refusing to write through symlink target %s", preIndexPath)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("refusing to overwrite directory %s", preIndexPath)
			}
		} else if !os.IsNotExist(lErr) {
			return nil, lErr
		}
	}

	stagedDumpPath := stagedPaths["prism/portable/dump.json"]
	stagedFullDataDB := stagedPaths["prism/full/data.db"]
	stagedFullConfigDB := stagedPaths["prism/full/prism-config.db"]
	willMutatePrism := stagedDumpPath != "" || stagedFullDataDB != "" || stagedFullConfigDB != ""

	prismDir := env.PrismDataDir()
	if willMutatePrism {
		if prismDir == "" {
			return nil, errors.New("empty prism data directory")
		}
		if err := rejectSymlinkDir(prismDir); err != nil {
			return nil, err
		}
		dataDBPath := filepath.Join(prismDir, "data.db")
		cfgDBPath := filepath.Join(prismDir, "prism-config.db")
		if err := rejectSymlinkDBFiles(dataDBPath); err != nil {
			return nil, err
		}
		if err := rejectSymlinkDBFiles(cfgDBPath); err != nil {
			return nil, err
		}
		if err := CheckPrismDaemonActive(prismDir); err != nil {
			return nil, err
		}
	}

	if err := env.MigrateLegacyStateDir(); err != nil {
		return nil, fmt.Errorf("migrating legacy state directory: %w", err)
	}

	type resolvedWrite struct {
		mf         ManifestFile
		targetPath string
		stagePath  string
		sensitive  bool
	}
	var writes []resolvedWrite
	var backupTargets []string
	seenFinalTargets := make(map[string]bool, len(selectedList))
	willRebuildHistoryIndex := false

	for _, mfEntry := range selectedList {
		if !isRegularFileTarget(mfEntry) {
			continue
		}
		targetPath, forcedSens, err := resolveImportTargetPath(mfEntry, env, opts, preExistingByID)
		if err != nil {
			return nil, err
		}
		tKey := targetMapKey(targetPath, env.GOOS)
		if seenFinalTargets[tKey] {
			return nil, fmt.Errorf("duplicate resolved target path %q", targetPath)
		}
		seenFinalTargets[tKey] = true
		if err := backup.RejectSymlinkInChain(targetPath); err != nil {
			return nil, err
		}
		existed := false
		if info, lErr := os.Lstat(targetPath); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("refusing to write through symlink target %s", targetPath)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("refusing to overwrite directory %s", targetPath)
			}
			existed = true
		} else if !os.IsNotExist(lErr) {
			return nil, lErr
		}
		writes = append(writes, resolvedWrite{
			mf:         mfEntry,
			targetPath: targetPath,
			stagePath:  stagedPaths[mfEntry.ArchivePath],
			sensitive:  mfEntry.Sensitive || forcedSens,
		})
		if !(existed && conflictMode == ConflictSkip) {
			backupTargets = append(backupTargets, targetPath)
			if mfEntry.Category == CategoryPortableHistory {
				willRebuildHistoryIndex = true
			}
		}
	}

	var historyIndexPath string
	historyIndexPreExisted := false
	if willRebuildHistoryIndex {
		historyDir := env.HistoryDir()
		if historyDir == "" {
			return nil, errors.New("empty portable history directory")
		}
		if err := rejectSymlinkDir(historyDir); err != nil {
			return nil, err
		}
		historyIndexPath = filepath.Join(historyDir, "INDEX.md")
		if err := backup.RejectSymlinkInChain(historyIndexPath); err != nil {
			return nil, err
		}
		if info, lErr := os.Lstat(historyIndexPath); lErr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("refusing to write through symlink target %s", historyIndexPath)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("refusing to overwrite directory %s", historyIndexPath)
			}
			historyIndexPreExisted = true
		} else if !os.IsNotExist(lErr) {
			return nil, lErr
		}
		backupTargets = append(backupTargets, historyIndexPath)
	}

	if willMutatePrism {
		dataDBPath := filepath.Join(prismDir, "data.db")
		cfgDBPath := filepath.Join(prismDir, "prism-config.db")
		backupTargets = append(backupTargets,
			dataDBPath, dataDBPath+"-wal", dataDBPath+"-shm",
			cfgDBPath, cfgDBPath+"-wal", cfgDBPath+"-shm",
		)
	}

	if !opts.NoBackup && len(backupTargets) > 0 {
		if willMutatePrism {
			checkpointPrismDBPassive(filepath.Join(prismDir, "data.db"))
			checkpointPrismDBPassive(filepath.Join(prismDir, "prism-config.db"))
		}
		bm := backup.NewManager(env.BackupsDir())
		snap, bErr := bm.CreateSnapshotWithRoot("sync-import", "global", env.HomeDir, "sync", backupTargets, "")
		if bErr != nil {
			return nil, fmt.Errorf("creating safety snapshot: %w", bErr)
		}
		res.SnapshotID = snap.ID
	}

	targetOS := env.GOOS
	if targetOS == "" {
		targetOS = runtime.GOOS
	}

	importedHistoryProjs := make(map[string]bool)
	for _, w := range writes {
		_, statErr := os.Lstat(w.targetPath)
		existed := statErr == nil
		if existed && conflictMode == ConflictSkip {
			res.SkippedFiles = append(res.SkippedFiles, w.targetPath)
			continue
		}

		mode := os.FileMode(w.mf.Mode) & 0777
		if w.sensitive {
			mode = 0600
		} else if mode == 0 {
			mode = 0644
		}

		needsBytes := w.mf.HomeNormalized || (existed && conflictMode == ConflictMerge && w.mf.JSONMerge)
		if !needsBytes {
			inF, err := os.Open(w.stagePath)
			if err != nil {
				return nil, err
			}
			err = WriteStreamAtomic(w.targetPath, inF, mode)
			_ = inF.Close()
			if err != nil {
				return nil, fmt.Errorf("writing %s: %w", w.targetPath, err)
			}
			res.WrittenFiles = append(res.WrittenFiles, w.targetPath)
		} else {
			data, err := os.ReadFile(w.stagePath)
			if err != nil {
				return nil, err
			}
			if w.mf.HomeNormalized {
				data, _ = ExpandHome(data, env.HomeDir, targetOS, isJSONPath(w.mf.TargetRel))
			}
			if existed && conflictMode == ConflictMerge && w.mf.JSONMerge {
				existing, rErr := os.ReadFile(w.targetPath)
				if rErr != nil {
					return nil, rErr
				}
				merged, mErr := MergeJSONBytes(existing, data)
				if mErr != nil {
					return nil, fmt.Errorf("merging JSON for %s: %w", w.targetPath, mErr)
				}
				if err := WriteFileAtomic(w.targetPath, merged, mode); err != nil {
					return nil, fmt.Errorf("writing merged %s: %w", w.targetPath, err)
				}
				res.MergedFiles = append(res.MergedFiles, w.targetPath)
			} else {
				if err := WriteFileAtomic(w.targetPath, data, mode); err != nil {
					return nil, fmt.Errorf("writing %s: %w", w.targetPath, err)
				}
				res.WrittenFiles = append(res.WrittenFiles, w.targetPath)
			}
		}

		if w.mf.Category == CategoryPortableHistory {
			res.PortableHistoryFiles++
			if proj, isIdx, pErr := validatePortableHistoryArchivePath(w.mf.ArchivePath, w.mf.FlowID); pErr == nil && !isIdx {
				importedHistoryProjs[proj] = true
			}
		}

		if w.mf.FlowID == FlowIDCustomFlows {
			res.CustomFlows = append(res.CustomFlows, path.Base(w.mf.ArchivePath))
		}
	}

	if willRebuildHistoryIndex && res.PortableHistoryFiles > 0 {
		for p := range importedHistoryProjs {
			res.PortableHistoryProjects = append(res.PortableHistoryProjects, p)
		}
		sort.Strings(res.PortableHistoryProjects)
		indexBytes, _, rErr := RebuildHistoryIndex(env.HistoryDir())
		if rErr != nil {
			return nil, fmt.Errorf("rebuilding history index: %w", rErr)
		}
		if err := WriteFileAtomic(historyIndexPath, indexBytes, 0600); err != nil {
			return nil, fmt.Errorf("writing %s: %w", historyIndexPath, err)
		}
		if historyIndexPreExisted {
			res.MergedFiles = append(res.MergedFiles, historyIndexPath)
		} else {
			res.WrittenFiles = append(res.WrittenFiles, historyIndexPath)
		}
	}

	if stagedDumpPath != "" {
		dumpBytes, err := os.ReadFile(stagedDumpPath)
		if err != nil {
			return nil, err
		}
		var dump PrismPortableDump
		if err := json.Unmarshal(dumpBytes, &dump); err != nil {
			return nil, fmt.Errorf("parsing prism portable dump: %w", err)
		}
		stats, err := ImportPrismPortable(prismDir, &dump, opts.PrismProjects, conflictMode, env)
		if err != nil {
			return nil, err
		}
		res.PrismStats = stats
		res.PrismMode = PrismModePortable
	} else if stagedFullDataDB != "" || stagedFullConfigDB != "" {
		if err := ImportPrismFull(prismDir, stagedFullDataDB, stagedFullConfigDB, conflictMode, env); err != nil {
			return nil, err
		}
		res.PrismMode = PrismModeFull
	}

	if opts.AllowCustomHooks && len(preExistingByID) > 0 {
		flowFilter := makeStringSet(opts.Flows)
		preIDs := make([]string, 0, len(preExistingByID))
		for id := range preExistingByID {
			preIDs = append(preIDs, id)
		}
		sort.Strings(preIDs)

		for _, id := range preIDs {
			pf := preExistingByID[id]
			if pf.Hooks == nil || len(pf.Hooks.ImportCmd) == 0 {
				continue
			}
			if len(flowFilter) > 0 && !flowFilter[id] {
				continue
			}
			inDir, err := os.MkdirTemp("", "sdlc-hook-in-*")
			if err != nil {
				return nil, err
			}
			if err := os.Chmod(inDir, 0700); err != nil {
				_ = os.RemoveAll(inDir)
				return nil, err
			}
			prefix := "files/" + id + "/_hook/"
			hasHookFiles := false
			for _, mfEntry := range selectedList {
				if mfEntry.FlowID == id && mfEntry.Category == "hook" && strings.HasPrefix(mfEntry.ArchivePath, prefix) {
					rel := mfEntry.ArchivePath[len(prefix):]
					if err := ValidateArchivePath(rel); err != nil {
						_ = os.RemoveAll(inDir)
						return nil, err
					}
					dst := filepath.Join(inDir, filepath.FromSlash(rel))
					if !isWithinBaseDir(inDir, dst) {
						_ = os.RemoveAll(inDir)
						return nil, fmt.Errorf("hook input path %q escapes staging directory", rel)
					}
					f, oErr := os.Open(stagedPaths[mfEntry.ArchivePath])
					if oErr != nil {
						_ = os.RemoveAll(inDir)
						return nil, fmt.Errorf("opening staged hook file %s: %w", mfEntry.ArchivePath, oErr)
					}
					wErr := WriteStreamAtomic(dst, f, 0600)
					_ = f.Close()
					if wErr != nil {
						_ = os.RemoveAll(inDir)
						return nil, fmt.Errorf("staging hook input file %s: %w", rel, wErr)
					}
					hasHookFiles = true
				}
			}
			flowPresent := hasHookFiles
			if !flowPresent {
				for _, mfFlow := range manifest.Flows {
					if mfFlow.ID == id {
						flowPresent = true
						break
					}
				}
			}
			if !flowPresent {
				_ = os.RemoveAll(inDir)
				continue
			}
			_, hErr := RunApprovedHook(ctx, pf.Hooks.ImportCmd, nil, map[string]string{
				"IN_DIR":  inDir,
				"HOME":    env.HomeDir,
				"FLOW_ID": id,
			})
			_ = os.RemoveAll(inDir)
			if hErr != nil {
				return nil, fmt.Errorf("custom import hook for flow %s failed: %w", id, hErr)
			}
			res.HooksExecuted = append(res.HooksExecuted, id)
		}
	}

	return res, nil
}
