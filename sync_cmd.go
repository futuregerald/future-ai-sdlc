package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/futuregerald/future-ai-sdlc/internal/catalog"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	"github.com/futuregerald/future-ai-sdlc/internal/syncbundle"
	"github.com/futuregerald/future-ai-sdlc/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type exportFlags struct {
	all              bool
	flows            []string
	includeOptIn     []string
	prismProjects    []string
	prismMode        string
	historyProjects  []string
	historyExclude   []string
	passwordFile     string
	allowCustomHooks bool
	dryRun           bool
	nonInteract      bool
}

type importFlags struct {
	all              bool
	flows            []string
	includeOptIn     []string
	prismProjects    []string
	historyProjects  []string
	historyExclude   []string
	conflict         string
	noBackup         bool
	passwordFile     string
	allowCustomHooks bool
	dryRun           bool
	nonInteract      bool
}

func defaultExportFilename() string {
	return fmt.Sprintf("sdlc-setup-%s.sdlc-sync", time.Now().Format("20060102-150405"))
}

func normalizePrismProjectFlags(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	var out []string
	for _, raw := range items {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.EqualFold(trimmed, "all") {
			return nil
		}
		out = append(out, trimmed)
	}
	return out
}

func isTTYSession() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func makePasswordPrompter(errOut io.Writer, confirm bool) func(bool) ([]byte, error) {
	return func(_ bool) ([]byte, error) {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return nil, errors.New("no password provided; set SDLC_PASSWORD or pass --password-file in non-interactive mode")
		}
		_, _ = fmt.Fprint(errOut, "Encryption password: ")
		pw, err := term.ReadPassword(int(os.Stdin.Fd()))
		_, _ = fmt.Fprintln(errOut)
		if err != nil {
			return nil, fmt.Errorf("reading password: %w", err)
		}
		if len(pw) == 0 {
			return nil, syncbundle.ErrEmptyPassword
		}
		if confirm {
			_, _ = fmt.Fprint(errOut, "Confirm password: ")
			pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
			defer clear(pw2)
			_, _ = fmt.Fprintln(errOut)
			if err != nil {
				clear(pw)
				return nil, fmt.Errorf("reading password confirmation: %w", err)
			}
			if !bytes.Equal(pw, pw2) {
				clear(pw)
				return nil, errors.New("passwords do not match")
			}
		}
		return pw, nil
	}
}

func newExportCommand() *cobra.Command {
	flags := &exportFlags{}
	cmd := &cobra.Command{
		Use:   "export [output-file]",
		Short: "Export AI setup, Prism memory, and custom flows into an encrypted .sdlc-sync bundle",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExport(cmd, args, flags)
		},
	}
	cmd.Flags().BoolVar(&flags.all, "all", false, "Export all detected flows with portable defaults without launching the TUI")
	cmd.Flags().StringSliceVar(&flags.flows, "flows", nil, "Comma-separated flow IDs to export")
	cmd.Flags().StringSliceVar(&flags.includeOptIn, "include-opt-in", nil, "Opt-in groups to include (e.g. auth, history, portable-history, or flow:group)")
	cmd.Flags().StringSliceVar(&flags.prismProjects, "prism-projects", nil, "Prism project names to export (or 'all')")
	cmd.Flags().StringVar(&flags.prismMode, "prism-mode", syncbundle.PrismModePortable, "Prism export mode: portable or full")
	cmd.Flags().StringSliceVar(&flags.historyProjects, "history-projects", nil, "Project slug globs to include for portable-history (e.g. my-app,api-*)")
	cmd.Flags().StringSliceVar(&flags.historyExclude, "history-exclude", nil, "Project slug globs to exclude for portable-history (exclude wins)")
	cmd.Flags().StringVar(&flags.passwordFile, "password-file", "", "Read encryption password from a file (recommended chmod 0600)")
	cmd.Flags().BoolVar(&flags.allowCustomHooks, "allow-custom-hooks", false, "Allow executing locally defined custom flow export hooks")
	cmd.Flags().BoolVarP(&flags.dryRun, "dry-run", "n", false, "Preview export contents without writing a bundle file")
	cmd.Flags().BoolVarP(&flags.nonInteract, "yes", "y", false, "Run non-interactively without launching the TUI")
	cmd.Flags().BoolVar(&flags.nonInteract, "non-interactive", false, "Run non-interactively without launching the TUI")
	return cmd
}

func newImportCommand() *cobra.Command {
	flags := &importFlags{}
	cmd := &cobra.Command{
		Use:   "import [bundle-file]",
		Short: "Import or merge an encrypted .sdlc-sync setup bundle onto this machine",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImport(cmd, args, flags)
		},
	}
	cmd.Flags().BoolVar(&flags.all, "all", false, "Import all default items in the bundle without launching the TUI")
	cmd.Flags().StringSliceVar(&flags.flows, "flows", nil, "Comma-separated flow IDs to import")
	cmd.Flags().StringSliceVar(&flags.includeOptIn, "include-opt-in", nil, "Opt-in groups to import (e.g. auth, history, portable-history, or flow:group)")
	cmd.Flags().StringSliceVar(&flags.prismProjects, "prism-projects", nil, "Prism project names to import")
	cmd.Flags().StringSliceVar(&flags.historyProjects, "history-projects", nil, "Project slug globs to include for portable-history (e.g. my-app,api-*)")
	cmd.Flags().StringSliceVar(&flags.historyExclude, "history-exclude", nil, "Project slug globs to exclude for portable-history (exclude wins)")
	cmd.Flags().StringVar(&flags.conflict, "conflict", syncbundle.ConflictOverwrite, "Conflict mode: overwrite, skip, or merge")
	cmd.Flags().BoolVar(&flags.noBackup, "no-backup", false, "Skip creating an automatic safety backup snapshot before importing")
	cmd.Flags().StringVar(&flags.passwordFile, "password-file", "", "Read decryption password from a file (recommended chmod 0600)")
	cmd.Flags().BoolVar(&flags.allowCustomHooks, "allow-custom-hooks", false, "Allow executing locally pre-installed custom flow import hooks")
	cmd.Flags().BoolVarP(&flags.dryRun, "dry-run", "n", false, "Preview import actions without modifying files or migrating state")
	cmd.Flags().BoolVarP(&flags.nonInteract, "yes", "y", false, "Run non-interactively without launching the TUI")
	cmd.Flags().BoolVar(&flags.nonInteract, "non-interactive", false, "Run non-interactively without launching the TUI")
	return cmd
}

func shouldLaunchExportTUI(cmd *cobra.Command, flags *exportFlags) bool {
	if flags.nonInteract || flags.dryRun || flags.all || len(flags.flows) > 0 || len(flags.includeOptIn) > 0 || len(flags.prismProjects) > 0 || len(flags.historyProjects) > 0 || len(flags.historyExclude) > 0 || flags.passwordFile != "" || flags.allowCustomHooks {
		return false
	}
	if cmd != nil && cmd.Flags().Changed("prism-mode") {
		return false
	}
	return isTTYSession()
}

func shouldLaunchImportTUI(cmd *cobra.Command, flags *importFlags) bool {
	if flags.nonInteract || flags.dryRun || flags.all || len(flags.flows) > 0 || len(flags.includeOptIn) > 0 || len(flags.prismProjects) > 0 || len(flags.historyProjects) > 0 || len(flags.historyExclude) > 0 || flags.noBackup || flags.passwordFile != "" || flags.allowCustomHooks {
		return false
	}
	if cmd != nil && cmd.Flags().Changed("conflict") {
		return false
	}
	return isTTYSession()
}

func runExport(cmd *cobra.Command, args []string, flags *exportFlags) error {
	env := platform.EnvFromOS()
	outPath := ""
	if len(args) > 0 {
		outPath = args[0]
	} else {
		outPath = defaultExportFilename()
	}

	if shouldLaunchExportTUI(cmd, flags) {
		cat, err := catalog.Load(content)
		if err != nil {
			return fmt.Errorf("loading catalog: %w", err)
		}
		cwd, _ := os.Getwd()
		m := tui.NewModel(tui.Config{
			Env:               env,
			Catalog:           cat,
			StartInExport:     true,
			InitialOutputPath: outPath,
			ProjectDir:        cwd,
			Version:           version,
		})
		p := tea.NewProgram(m, tea.WithAltScreen())
		_, err = p.Run()
		return err
	}

	var password []byte
	if !flags.dryRun {
		var err error
		password, err = syncbundle.ResolvePassword(flags.passwordFile, os.Getenv, makePasswordPrompter(cmd.ErrOrStderr(), true), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		defer clear(password)
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	res, err := syncbundle.Export(ctx, env, syncbundle.ExportOptions{
		OutputPath:       outPath,
		Password:         password,
		SDLCVersion:      version,
		Flows:            flags.flows,
		IncludeOptIn:     flags.includeOptIn,
		PrismProjects:    normalizePrismProjectFlags(flags.prismProjects),
		PrismMode:        flags.prismMode,
		HistoryProjects:  flags.historyProjects,
		HistoryExclude:   flags.historyExclude,
		AllowCustomHooks: flags.allowCustomHooks,
		DryRun:           flags.dryRun,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if res.DryRun {
		_, _ = fmt.Fprintf(out, "Dry run: would export to %s\n", res.OutputPath)
	} else {
		_, _ = fmt.Fprintf(out, "Exported encrypted bundle: %s\n", res.OutputPath)
		_, _ = fmt.Fprintf(out, "SHA-256: %s\n", res.SHA256)
	}
	_, _ = fmt.Fprintf(out, "Flows (%d): %s\n", len(res.Manifest.Flows), joinManifestFlowIDs(res.Manifest.Flows))
	_, _ = fmt.Fprintf(out, "Files: %d (%d bytes)\n", res.TotalFiles, res.TotalBytes)
	if res.Manifest.Prism != nil {
		_, _ = fmt.Fprintf(out, "Prism (%s): %d project(s), %d media file(s)\n", res.Manifest.Prism.Mode, len(res.PrismProjects), res.Manifest.Prism.MediaFiles)
		if len(res.PrismProjects) > 0 {
			_, _ = fmt.Fprintf(out, "Prism projects: %s\n", strings.Join(res.PrismProjects, ", "))
		}
	}
	if res.PortableHistory != nil && res.PortableHistory.TranscriptCount > 0 {
		projNames := make([]string, 0, len(res.PortableHistory.Projects))
		for _, p := range res.PortableHistory.Projects {
			projNames = append(projNames, p.Name)
		}
		_, _ = fmt.Fprintf(out, "Portable history: %d transcript(s) across %d project(s) (%s)\n",
			res.PortableHistory.TranscriptCount, len(res.PortableHistory.Projects), strings.Join(projNames, ", "))
	}
	if len(res.CustomFlows) > 0 {
		_, _ = fmt.Fprintf(out, "Custom flows: %s\n", strings.Join(res.CustomFlows, ", "))
	}
	if len(res.HooksExecuted) > 0 {
		_, _ = fmt.Fprintf(out, "Hooks executed: %s\n", strings.Join(res.HooksExecuted, ", "))
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	return nil
}

func runImport(cmd *cobra.Command, args []string, flags *importFlags) error {
	env := platform.EnvFromOS()
	bundlePath := ""
	if len(args) > 0 {
		bundlePath = args[0]
	}

	if shouldLaunchImportTUI(cmd, flags) {
		cat, err := catalog.Load(content)
		if err != nil {
			return fmt.Errorf("loading catalog: %w", err)
		}
		cwd, _ := os.Getwd()
		m := tui.NewModel(tui.Config{
			Env:               env,
			Catalog:           cat,
			StartInImport:     true,
			InitialBundlePath: bundlePath,
			ProjectDir:        cwd,
			Version:           version,
		})
		p := tea.NewProgram(m, tea.WithAltScreen())
		_, err = p.Run()
		return err
	}

	if strings.TrimSpace(bundlePath) == "" {
		return errors.New("bundle file path is required in non-interactive mode (usage: sdlc import <bundle-file>)")
	}

	conflictMode := strings.ToLower(strings.TrimSpace(flags.conflict))
	if conflictMode == "" {
		conflictMode = syncbundle.ConflictOverwrite
	}
	switch conflictMode {
	case syncbundle.ConflictOverwrite, syncbundle.ConflictSkip, syncbundle.ConflictMerge:
	default:
		return fmt.Errorf("invalid --conflict mode %q (expected overwrite, skip, or merge)", flags.conflict)
	}

	password, err := syncbundle.ResolvePassword(flags.passwordFile, os.Getenv, makePasswordPrompter(cmd.ErrOrStderr(), false), cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	defer clear(password)

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	res, err := syncbundle.Import(ctx, env, syncbundle.ImportOptions{
		BundlePath:       bundlePath,
		Password:         password,
		Flows:            flags.flows,
		IncludeOptIn:     flags.includeOptIn,
		PrismProjects:    normalizePrismProjectFlags(flags.prismProjects),
		HistoryProjects:  flags.historyProjects,
		HistoryExclude:   flags.historyExclude,
		ConflictMode:     conflictMode,
		NoBackup:         flags.noBackup,
		AllowCustomHooks: flags.allowCustomHooks,
		DryRun:           flags.dryRun,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if res.DryRun {
		_, _ = fmt.Fprintf(out, "Dry run: previewed %s (from %s/%s, created %s)\n", bundlePath, res.Manifest.SourceOS, res.Manifest.SourceArch, res.Manifest.CreatedAt)
		_, _ = fmt.Fprintf(out, "Would write: %d, merge: %d, skip: %d\n", len(res.WrittenFiles), len(res.MergedFiles), len(res.SkippedFiles))
	} else {
		_, _ = fmt.Fprintf(out, "Imported %s (from %s/%s, conflict: %s)\n", bundlePath, res.Manifest.SourceOS, res.Manifest.SourceArch, conflictMode)
		_, _ = fmt.Fprintf(out, "Restored: %d, merged: %d, skipped: %d\n", len(res.WrittenFiles), len(res.MergedFiles), len(res.SkippedFiles))
	}
	if res.PrismMode != "" {
		if res.PrismStats != nil {
			_, _ = fmt.Fprintf(out, "Prism (%s): %d project(s), %d ledger, %d handoff(s), %d knowledge, %d config key(s)\n",
				res.PrismMode, res.PrismStats.ProjectsImported, res.PrismStats.LedgerImported, res.PrismStats.HandoffsImported, res.PrismStats.KnowledgeImported, res.PrismStats.ConfigSettingsMerged)
		} else {
			_, _ = fmt.Fprintf(out, "Prism (%s): processed\n", res.PrismMode)
		}
	}
	if res.PortableHistoryFiles > 0 {
		_, _ = fmt.Fprintf(out, "Portable history: %d transcript(s) across %d project(s) (%s) -> %s\n",
			res.PortableHistoryFiles, len(res.PortableHistoryProjects), strings.Join(res.PortableHistoryProjects, ", "), env.HistoryDir())
	}
	if len(res.CustomFlows) > 0 {
		_, _ = fmt.Fprintf(out, "Custom flows restored: %s\n", strings.Join(res.CustomFlows, ", "))
	}
	if len(res.HooksExecuted) > 0 {
		_, _ = fmt.Fprintf(out, "Hooks executed: %s\n", strings.Join(res.HooksExecuted, ", "))
	}
	if res.SnapshotID != "" {
		_, _ = fmt.Fprintf(out, "Safety backup snapshot: %s (rollback with: sdlc restore %s)\n", res.SnapshotID, res.SnapshotID)
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	return nil
}

func joinManifestFlowIDs(flows []syncbundle.ManifestFlow) string {
	if len(flows) == 0 {
		return "none"
	}
	ids := make([]string, 0, len(flows))
	for _, f := range flows {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, ", ")
}
