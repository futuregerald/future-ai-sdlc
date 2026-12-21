package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/futuregerald/future-ai-sdlc/internal/syncbundle"
)

type importStep int

const (
	impBundleAndPassword importStep = iota
	impPreview
	impSubsetChecklist
	impConflictMode
	impDone
)

type importChecklistKind int

const (
	impKindFlow importChecklistKind = iota
	impKindOptIn
	impKindPrismProject
	impKindHistoryProject
)

type importChecklistItem struct {
	kind      importChecklistKind
	key       string
	label     string
	detail    string
	badge     string
	sensitive bool
}

type importWizardState struct {
	step                    importStep
	bundlePath              string
	password                string
	fieldIdx                int
	preview                 *syncbundle.ImportPreview
	scopeIdx                int
	subsetMode              bool
	selectedFlows           map[string]bool
	selectedOptIns          map[string]bool
	selectedPrism           map[string]bool
	selectedHistoryProjects map[string]bool
	checklistCursor         int
	conflictIdx             int
	createBackup            bool
	errMsg                  string
	result                  *syncbundle.ImportResult
}

func (m *Model) initImportWizard() {
	st := &importWizardState{
		step:                    impBundleAndPassword,
		bundlePath:              strings.TrimSpace(m.cfg.InitialBundlePath),
		selectedFlows:           make(map[string]bool),
		selectedOptIns:          make(map[string]bool),
		selectedPrism:           make(map[string]bool),
		selectedHistoryProjects: make(map[string]bool),
		createBackup:            true,
	}
	if st.bundlePath != "" {
		st.fieldIdx = 1
	}
	m.importState = st
}

func (m Model) importEditingText() bool {
	return m.importState != nil && m.importState.step == impBundleAndPassword
}

func (st *importWizardState) clearSecrets() {
	if st != nil {
		st.password = ""
	}
}

func (st *importWizardState) checklistItems() []importChecklistItem {
	if st == nil || st.preview == nil {
		return nil
	}
	var items []importChecklistItem
	for _, f := range st.preview.Flows {
		items = append(items, importChecklistItem{
			kind:   impKindFlow,
			key:    f.ID,
			label:  f.Name,
			detail: fmt.Sprintf("%d files · %s", f.FileCount, formatBytes(f.TotalBytes)),
		})
		for _, grp := range f.OptInGroups {
			badge := "[OPT-IN · large]"
			sensitive := false
			if strings.EqualFold(grp, "auth") {
				badge = "[OPT-IN · sensitive]"
				sensitive = true
			} else if strings.EqualFold(grp, syncbundle.OptInPortableHistory) {
				badge = "[OPT-IN · portable]"
				sensitive = true
			}
			items = append(items, importChecklistItem{
				kind:      impKindOptIn,
				key:       f.ID + ":" + grp,
				label:     fmt.Sprintf("%s — %s", f.ID, grp),
				detail:    "opt-in group inside bundle",
				badge:     badge,
				sensitive: sensitive,
			})
		}
	}
	if st.preview.Prism != nil && st.preview.Prism.Mode == syncbundle.PrismModePortable {
		for _, p := range st.preview.Prism.Projects {
			items = append(items, importChecklistItem{
				kind:   impKindPrismProject,
				key:    p.Name,
				label:  "Prism project: " + p.Name,
				detail: fmt.Sprintf("%d ledger · %d handoffs · %d media", p.LedgerCount, p.HandoffCount, p.MediaFiles),
			})
		}
	}
	if st.preview.PortableHistory != nil && len(st.preview.PortableHistory.Projects) > 0 {
		for _, p := range st.preview.PortableHistory.Projects {
			if !syncbundle.IsValidHistoryProjectName(p.Name) {
				continue
			}
			items = append(items, importChecklistItem{
				kind:   impKindHistoryProject,
				key:    p.Name,
				label:  "History project: " + p.Name,
				detail: fmt.Sprintf("%d transcript(s) · %s", p.TranscriptCount, formatBytes(p.EstimatedBytes)),
			})
		}
	}
	return items
}

func (m Model) updateImportTextKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	st := m.importState
	switch msg.Type {
	case tea.KeyCtrlC:
		st.clearSecrets()
		return m, tea.Quit
	case tea.KeyEsc:
		st.clearSecrets()
		m.screen = screenHome
		return m, nil
	case tea.KeyTab, tea.KeyDown, tea.KeyShiftTab, tea.KeyUp:
		if st.fieldIdx == 0 {
			st.fieldIdx = 1
		} else {
			st.fieldIdx = 0
		}
		return m, nil
	case tea.KeyCtrlU:
		if st.fieldIdx == 0 {
			st.bundlePath = ""
		} else {
			st.password = ""
		}
		st.errMsg = ""
		return m, nil
	case tea.KeyBackspace, tea.KeyDelete:
		if st.fieldIdx == 0 {
			r := []rune(st.bundlePath)
			if len(r) > 0 {
				st.bundlePath = string(r[:len(r)-1])
			}
		} else {
			r := []rune(st.password)
			if len(r) > 0 {
				st.password = string(r[:len(r)-1])
			}
		}
		st.errMsg = ""
		return m, nil
	case tea.KeySpace:
		if st.fieldIdx == 0 {
			st.bundlePath += " "
		} else {
			st.password += " "
		}
		st.errMsg = ""
		return m, nil
	case tea.KeyRunes:
		if st.fieldIdx == 0 {
			st.bundlePath += string(msg.Runes)
		} else {
			st.password += string(msg.Runes)
		}
		st.errMsg = ""
		return m, nil
	case tea.KeyEnter:
		if st.fieldIdx == 0 {
			st.fieldIdx = 1
			return m, nil
		}
		return m.submitImportPreview()
	}
	return m, nil
}

func (m Model) submitImportPreview() (tea.Model, tea.Cmd) {
	st := m.importState
	rawPath := strings.TrimSpace(st.bundlePath)
	if rawPath == "" {
		st.errMsg = "Please enter the path to a .sdlc-sync bundle."
		return m, nil
	}
	if len(st.password) == 0 {
		st.errMsg = "Please enter the decryption password."
		return m, nil
	}
	cwd, err := os.Getwd()
	if err != nil || cwd == "" {
		cwd = m.cfg.ProjectDir
	}
	resolved := m.cfg.Env.ExpandPath(rawPath, cwd)

	pwBytes := []byte(st.password)
	defer clear(pwBytes)

	prev, err := syncbundle.PreviewImport(resolved, pwBytes)
	if err != nil {
		st.errMsg = err.Error()
		return m, nil
	}

	st.bundlePath = resolved
	st.preview = prev
	st.selectedFlows = make(map[string]bool)
	st.selectedOptIns = make(map[string]bool)
	st.selectedPrism = make(map[string]bool)
	st.selectedHistoryProjects = make(map[string]bool)
	for _, f := range prev.Flows {
		st.selectedFlows[f.ID] = true
		for _, grp := range f.OptInGroups {
			st.selectedOptIns[f.ID+":"+grp] = true
		}
	}
	if prev.Prism != nil {
		for _, p := range prev.Prism.Projects {
			st.selectedPrism[p.Name] = true
		}
	}
	if prev.PortableHistory != nil {
		for _, p := range prev.PortableHistory.Projects {
			if syncbundle.IsValidHistoryProjectName(p.Name) {
				st.selectedHistoryProjects[p.Name] = true
			}
		}
	}
	st.scopeIdx = 0
	st.errMsg = ""
	st.step = impPreview
	return m, nil
}

func (m Model) updateImportScreen(key string) (tea.Model, tea.Cmd) {
	if m.importState == nil {
		m.initImportWizard()
	}
	st := m.importState

	switch st.step {
	case impPreview:
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			st.fieldIdx = 1
			st.step = impBundleAndPassword
		case "up", "k":
			if st.scopeIdx > 0 {
				st.scopeIdx--
			}
		case "down", "j":
			if st.scopeIdx < 1 {
				st.scopeIdx++
			}
		case "enter":
			st.errMsg = ""
			st.subsetMode = st.scopeIdx == 1
			if st.subsetMode {
				st.checklistCursor = 0
				st.step = impSubsetChecklist
			} else {
				st.conflictIdx = 0
				st.step = impConflictMode
			}
		}
	case impSubsetChecklist:
		items := st.checklistItems()
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			st.step = impPreview
		case "up", "k":
			if st.checklistCursor > 0 {
				st.checklistCursor--
			}
		case "down", "j":
			if st.checklistCursor < len(items)-1 {
				st.checklistCursor++
			}
		case " ":
			if st.checklistCursor >= 0 && st.checklistCursor < len(items) {
				it := items[st.checklistCursor]
				switch it.kind {
				case impKindFlow:
					st.selectedFlows[it.key] = !st.selectedFlows[it.key]
				case impKindOptIn:
					st.selectedOptIns[it.key] = !st.selectedOptIns[it.key]
				case impKindPrismProject:
					st.selectedPrism[it.key] = !st.selectedPrism[it.key]
				case impKindHistoryProject:
					st.selectedHistoryProjects[it.key] = !st.selectedHistoryProjects[it.key]
				}
				st.errMsg = ""
			}
		case "enter":
			if countSelectedMap(st.selectedFlows) == 0 {
				st.errMsg = "Select at least one flow to import."
				return m, nil
			}
			st.errMsg = ""
			st.conflictIdx = 0
			st.step = impConflictMode
		}
	case impConflictMode:
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			if st.subsetMode {
				st.step = impSubsetChecklist
			} else {
				st.step = impPreview
			}
		case "up", "k":
			if st.conflictIdx > 0 {
				st.conflictIdx--
			}
		case "down", "j":
			if st.conflictIdx < 2 {
				st.conflictIdx++
			}
		case "b":
			st.createBackup = !st.createBackup
		case "enter":
			return m.submitImport()
		}
	case impDone:
		switch key {
		case "esc", "enter", "backspace":
			st.clearSecrets()
			m.screen = screenHome
		}
	}
	return m, nil
}

func (m Model) submitImport() (tea.Model, tea.Cmd) {
	st := m.importState
	modes := []string{syncbundle.ConflictOverwrite, syncbundle.ConflictMerge, syncbundle.ConflictSkip}
	mode := modes[st.conflictIdx]

	var flows []string
	var optIns []string
	var prismProjects []string
	var historyProjects []string

	if st.subsetMode {
		for id, on := range st.selectedFlows {
			if on {
				flows = append(flows, id)
			}
		}
		for k, on := range st.selectedOptIns {
			if on {
				optIns = append(optIns, k)
			}
		}
		if st.preview != nil && st.preview.Prism != nil && st.preview.Prism.Mode == syncbundle.PrismModePortable {
			for name, on := range st.selectedPrism {
				if on {
					prismProjects = append(prismProjects, name)
				}
			}
			if len(st.preview.Prism.Projects) > 0 && len(prismProjects) == 0 && st.selectedFlows[syncbundle.FlowIDPrism] {
				var filtered []string
				for _, id := range flows {
					if id != syncbundle.FlowIDPrism {
						filtered = append(filtered, id)
					}
				}
				flows = filtered
				if len(flows) == 0 {
					st.errMsg = "Select at least one Prism project or another flow to import."
					return m, nil
				}
			}
		}
		if st.preview != nil && st.preview.PortableHistory != nil && len(st.preview.PortableHistory.Projects) > 0 {
			hasPortable := false
			for _, k := range optIns {
				if strings.HasSuffix(k, ":"+syncbundle.OptInPortableHistory) {
					hasPortable = true
					break
				}
			}
			if hasPortable {
				for _, p := range st.preview.PortableHistory.Projects {
					if syncbundle.IsValidHistoryProjectName(p.Name) && st.selectedHistoryProjects[p.Name] {
						historyProjects = append(historyProjects, p.Name)
					}
				}
				if len(historyProjects) == 0 {
					var filteredOptIns []string
					for _, k := range optIns {
						if !strings.HasSuffix(k, ":"+syncbundle.OptInPortableHistory) {
							filteredOptIns = append(filteredOptIns, k)
						}
					}
					optIns = filteredOptIns
				}
			}
		}
	} else {
		optIns = []string{"all"}
	}

	pwBytes := []byte(st.password)
	defer clear(pwBytes)

	res, err := syncbundle.Import(context.Background(), m.cfg.Env, syncbundle.ImportOptions{
		BundlePath:      st.bundlePath,
		Password:        pwBytes,
		Flows:           flows,
		IncludeOptIn:    optIns,
		PrismProjects:   prismProjects,
		HistoryProjects: historyProjects,
		ConflictMode:    mode,
		NoBackup:        !st.createBackup,
	})
	if err != nil {
		st.errMsg = err.Error()
		return m, nil
	}

	st.clearSecrets()
	st.errMsg = ""
	st.result = res
	st.step = impDone
	return m, nil
}

func (m Model) viewImport() string {
	if m.importState == nil {
		return ""
	}
	st := m.importState
	switch st.step {
	case impBundleAndPassword:
		return m.viewImportOpen(st)
	case impPreview:
		return m.viewImportPreview(st)
	case impSubsetChecklist:
		return m.viewImportSubset(st)
	case impConflictMode:
		return m.viewImportConflict(st)
	case impDone:
		return m.viewImportDone(st)
	default:
		return ""
	}
}

func (m Model) viewImportOpen(st *importWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("IMPORT SETUP BUNDLE · UNLOCK",
		"Enter the path to your encrypted .sdlc-sync bundle and its decryption password.\nNothing on this machine is modified until you confirm."))

	b.WriteString(m.renderInputCard(st.fieldIdx == 0, "Bundle file path (.sdlc-sync)", st.bundlePath) + "\n")
	b.WriteString(m.renderInputCard(st.fieldIdx == 1, "Decryption password", maskSecret(st.password)) + "\n")

	if st.errMsg != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}
	b.WriteString(m.renderSimpleFooter("← Esc: Home", "Decrypt & Preview →", "import", "Tab/Up/Down: switch field  ·  Ctrl+U: clear  ·  Enter: preview bundle  ·  Esc: back"))
	return b.String()
}

func (m Model) viewImportPreview(st *importWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("IMPORT · BUNDLE PREVIEW",
		"Review what is inside this bundle before choosing what to restore."))

	if st.preview != nil {
		p := st.preview
		lines := []string{
			fmt.Sprintf("Source:  %s/%s   Created: %s   sdlc: %s", p.Manifest.SourceOS, p.Manifest.SourceArch, p.Manifest.CreatedAt, p.Manifest.SDLCVersion),
			fmt.Sprintf("Totals:  %d flow(s) · %d file(s) · %s", len(p.Flows), p.TotalFiles, formatBytes(p.TotalBytes)),
		}
		for _, f := range p.Flows {
			extra := ""
			if len(f.OptInGroups) > 0 {
				extra = " [opt-in: " + strings.Join(f.OptInGroups, ", ") + "]"
			}
			lines = append(lines, fmt.Sprintf("  • %s (%d files · %s)%s", f.Name, f.FileCount, formatBytes(f.TotalBytes), extra))
		}
		if p.Prism != nil {
			names := make([]string, 0, len(p.Prism.Projects))
			for _, pr := range p.Prism.Projects {
				names = append(names, pr.Name)
			}
			lines = append(lines, fmt.Sprintf("  • Prism mode: %s (%s)", p.Prism.Mode, strings.Join(names, ", ")))
		}
		if p.PortableHistory != nil && p.PortableHistory.TranscriptCount > 0 {
			names := make([]string, 0, len(p.PortableHistory.Projects))
			for _, hp := range p.PortableHistory.Projects {
				names = append(names, hp.Name)
			}
			lines = append(lines, fmt.Sprintf("  • Portable history: %d transcript(s) (%s)", p.PortableHistory.TranscriptCount, strings.Join(names, ", ")))
		}
		b.WriteString(m.cardStyle(false).Render(StepEyebrowStyle.Render("BUNDLE CONTENTS")+"\n"+strings.Join(lines, "\n")) + "\n")
	}

	opts := []struct {
		title string
		sub   string
	}{
		{"Import everything in bundle", "Restore all flows, opt-in items, and Prism data present in this bundle"},
		{"Choose a subset", "Toggle individual flows, opt-in groups, and Prism projects"},
	}
	for i, opt := range opts {
		if i == st.scopeIdx {
			card := fmt.Sprintf("%s%s\n%s", StepPillStyle.Render("› "), TitleStyle.Render(opt.title), m.renderSubtext(opt.sub))
			b.WriteString(m.cardStyle(true).Render(card) + "\n")
		} else {
			b.WriteString(m.cardStyle(false).Render("  "+TitleStyle.Render(opt.title)) + "\n")
		}
	}

	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Continue →", "import preview", "Up/Down: move  ·  Enter: continue  ·  Esc: back  ·  q: quit"))
	return b.String()
}

func (m Model) viewImportSubset(st *importWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("IMPORT · CHOOSE SUBSET",
		"Toggle flows, opt-in groups, and Prism projects with Space."))

	items := st.checklistItems()
	if len(items) == 0 {
		b.WriteString(m.cardStyle(false).Render("No items available in this bundle.") + "\n")
	} else {
		for i, it := range items {
			cursor := "  "
			if i == st.checklistCursor {
				cursor = StepPillStyle.Render("› ")
			}
			checked := false
			switch it.kind {
			case impKindFlow:
				checked = st.selectedFlows[it.key]
			case impKindOptIn:
				checked = st.selectedOptIns[it.key]
			case impKindPrismProject:
				checked = st.selectedPrism[it.key]
			case impKindHistoryProject:
				checked = st.selectedHistoryProjects[it.key]
			}
			box := "[ ]"
			if checked {
				box = SlashStyle.Render("[x]")
			}
			badge := ""
			if it.badge != "" {
				badge = " " + BadgeStyle.Render(it.badge)
			}
			line := fmt.Sprintf("%s%s %s%s   %s", cursor, box, TitleStyle.Render(it.label), badge, SubtitleStyle.Render(it.detail))
			b.WriteString(m.cardStyle(i == st.checklistCursor).Render(line) + "\n")
		}
	}

	if st.errMsg != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}
	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Continue →", "import subset", "Up/Down: move  ·  Space: toggle  ·  Enter: continue  ·  Esc: back"))
	return b.String()
}

func (m Model) viewImportConflict(st *importWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("IMPORT · CONFLICT MODE & SAFETY BACKUP",
		"Choose how to handle files and Prism databases that already exist on this machine."))

	opts := []struct {
		title string
		sub   string
		rec   bool
	}{
		{"overwrite (recommended with backup)", "Replace existing files with bundle contents after saving a safety snapshot", true},
		{"merge", "Merge JSON mcpServers/top-level keys and merge Prism projects into existing DB", false},
		{"skip", "Keep existing local files untouched and only write missing files", false},
	}
	for i, opt := range opts {
		if i == st.conflictIdx {
			card := fmt.Sprintf("%s%s\n%s", StepPillStyle.Render("› "), TitleStyle.Render(opt.title), m.renderSubtext(opt.sub))
			b.WriteString(m.backupCardStyle(true, opt.rec).Render(card) + "\n")
		} else {
			b.WriteString(m.cardStyle(false).Render("  "+TitleStyle.Render(opt.title)) + "\n")
		}
	}

	backupBox := "[ ]"
	if st.createBackup {
		backupBox = SlashStyle.Render("[x]")
	}
	b.WriteString("\n" + StepEyebrowStyle.Render("Safety snapshot (press b to toggle):") + "  " + backupBox + " Save automatic backup before writing (restorable via sdlc restore)\n")

	if st.errMsg != "" {
		b.WriteString("\n" + m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}
	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Import Now →", "conflict handling", "Up/Down: choose mode  ·  b: toggle backup  ·  Enter: import  ·  Esc: back"))
	return b.String()
}

func (m Model) viewImportDone(st *importWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("IMPORT COMPLETE",
		"Your setup bundle has been restored onto this machine."))

	if st.result != nil {
		res := st.result
		lines := []string{
			fmt.Sprintf("Restored: %d file(s)", len(res.WrittenFiles)),
			fmt.Sprintf("Merged:   %d file(s)", len(res.MergedFiles)),
			fmt.Sprintf("Skipped:  %d file(s)", len(res.SkippedFiles)),
		}
		if res.PrismMode != "" {
			if res.PrismStats != nil {
				lines = append(lines, fmt.Sprintf("Prism (%s): %d project(s), %d ledger, %d handoff(s), %d knowledge",
					res.PrismMode, res.PrismStats.ProjectsImported, res.PrismStats.LedgerImported, res.PrismStats.HandoffsImported, res.PrismStats.KnowledgeImported))
			} else {
				lines = append(lines, fmt.Sprintf("Prism (%s): imported", res.PrismMode))
			}
		}
		if res.PortableHistoryFiles > 0 {
			lines = append(lines, fmt.Sprintf("Portable history: %d transcript(s) across %d project(s) -> %s",
				res.PortableHistoryFiles, len(res.PortableHistoryProjects), m.cfg.Env.HistoryDir()))
		}
		if len(res.CustomFlows) > 0 {
			lines = append(lines, "Custom flows: "+strings.Join(res.CustomFlows, ", "))
		}
		if res.SnapshotID != "" {
			lines = append(lines, fmt.Sprintf("Safety backup snapshot: %s (rollback: sdlc restore %s)", res.SnapshotID, res.SnapshotID))
		}
		for _, w := range res.Warnings {
			lines = append(lines, "Warning: "+w)
		}
		b.WriteString(m.cardStyle(true).Render(SlashStyle.Render(strings.Join(lines, "\n"))) + "\n")
	}

	b.WriteString(m.renderSimpleFooter("← Esc: Home", "Done →", "import complete", "Enter/Esc: back to home  ·  q: quit"))
	return b.String()
}
