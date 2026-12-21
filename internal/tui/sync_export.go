package tui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/futuregerald/future-ai-sdlc/internal/syncbundle"
)

type exportStep int

const (
	expScopeChoice exportStep = iota
	expPrismProjects
	expSubsetChecklist
	expHistoryProjects
	expOutputAndPassword
	expDone
)

type exportChecklistItem struct {
	isOptIn   bool
	key       string
	label     string
	detail    string
	badge     string
	sensitive bool
}

type exportWizardState struct {
	step                    exportStep
	discovery               *syncbundle.DiscoveryResult
	discoverErr             string
	scopeIdx                int
	subsetMode              bool
	selectedFlows           map[string]bool
	selectedOptIns          map[string]bool
	selectedPrism           map[string]bool
	selectedHistoryProjects map[string]bool
	prismMode               string
	prismCursor             int
	checklistCursor         int
	historyCursor           int
	outputPath              string
	password                string
	confirmPassword         string
	fieldIdx                int
	errMsg                  string
	result                  *syncbundle.ExportResult
}

func (m *Model) initExportWizard() {
	outPath := strings.TrimSpace(m.cfg.InitialOutputPath)
	if outPath == "" {
		outPath = fmt.Sprintf("sdlc-setup-%s.sdlc-sync", time.Now().Format("20060102-150405"))
	}
	st := &exportWizardState{
		step:                    expScopeChoice,
		selectedFlows:           make(map[string]bool),
		selectedOptIns:          make(map[string]bool),
		selectedPrism:           make(map[string]bool),
		selectedHistoryProjects: make(map[string]bool),
		prismMode:               syncbundle.PrismModePortable,
		outputPath:              outPath,
	}
	disc, err := syncbundle.Discover(m.cfg.Env)
	if err != nil {
		st.discoverErr = err.Error()
	} else {
		st.discovery = disc
		for _, df := range disc.Flows {
			if df.Detected {
				st.selectedFlows[df.Def.ID] = true
			}
		}
		for _, p := range disc.PrismProjects {
			st.selectedPrism[p.Name] = true
		}
		for _, p := range disc.PortableHistoryProjects {
			st.selectedHistoryProjects[p.Name] = true
		}
	}
	m.exportState = st
}

func (m Model) exportEditingText() bool {
	return m.exportState != nil && m.exportState.step == expOutputAndPassword
}

func (st *exportWizardState) prismDetected() bool {
	if st == nil || st.discovery == nil {
		return false
	}
	for _, df := range st.discovery.Flows {
		if df.Def.ID == syncbundle.FlowIDPrism && df.Detected {
			return true
		}
	}
	return false
}

func (st *exportWizardState) matchingHistoryProjects() []syncbundle.PortableHistoryProjectInfo {
	if st == nil || st.discovery == nil || !st.subsetMode {
		return nil
	}
	projMap := make(map[string]*syncbundle.PortableHistoryProjectInfo)
	projHarnesses := make(map[string]map[string]bool)
	for _, df := range st.discovery.Flows {
		if !st.selectedFlows[df.Def.ID] {
			continue
		}
		if !st.selectedOptIns[df.Def.ID+":"+syncbundle.OptInPortableHistory] {
			continue
		}
		for _, opt := range df.OptIns {
			if opt.Group.ID != syncbundle.OptInPortableHistory {
				continue
			}
			for _, p := range opt.ProjectInfos {
				agg, ok := projMap[p.Name]
				if !ok {
					agg = &syncbundle.PortableHistoryProjectInfo{Name: p.Name}
					projMap[p.Name] = agg
					projHarnesses[p.Name] = make(map[string]bool)
				}
				agg.TranscriptCount += p.TranscriptCount
				agg.EstimatedBytes += p.EstimatedBytes
				if p.Harness != "" {
					projHarnesses[p.Name][p.Harness] = true
				}
			}
		}
	}
	if len(projMap) == 0 {
		return nil
	}
	out := make([]syncbundle.PortableHistoryProjectInfo, 0, len(projMap))
	for name, info := range projMap {
		if hs := projHarnesses[name]; len(hs) == 1 {
			for h := range hs {
				info.Harness = h
			}
		}
		out = append(out, *info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func (st *exportWizardState) checklistItems() []exportChecklistItem {
	if st == nil || st.discovery == nil {
		return nil
	}
	var items []exportChecklistItem
	for _, df := range st.discovery.Flows {
		if !df.Detected {
			continue
		}
		detail := fmt.Sprintf("%d files · %s", len(df.Files), formatBytes(df.TotalBytes))
		if df.Def.ID == syncbundle.FlowIDPrism {
			detail = fmt.Sprintf("%d project(s) · %s mode · %s", len(st.discovery.PrismProjects), st.prismMode, formatBytes(df.TotalBytes))
		}
		items = append(items, exportChecklistItem{
			key:    df.Def.ID,
			label:  df.Def.Name,
			detail: detail,
		})
		for _, opt := range df.OptIns {
			badge := "[OPT-IN · large]"
			optDetail := fmt.Sprintf("%d files · %s", len(opt.Files), formatBytes(opt.TotalBytes))
			if opt.Group.ID == syncbundle.OptInPortableHistory {
				badge = "[OPT-IN · portable]"
				optDetail = fmt.Sprintf("%d transcripts · %d project(s) · %s", opt.ItemCount, len(opt.Projects), formatBytes(opt.TotalBytes))
			} else if opt.Group.Sensitive {
				badge = "[OPT-IN · sensitive]"
			}
			items = append(items, exportChecklistItem{
				isOptIn:   true,
				key:       df.Def.ID + ":" + opt.Group.ID,
				label:     fmt.Sprintf("%s — %s", df.Def.ID, opt.Group.Name),
				detail:    optDetail,
				badge:     badge,
				sensitive: opt.Group.Sensitive || opt.Group.ID == syncbundle.OptInPortableHistory,
			})
		}
	}
	return items
}

func (st *exportWizardState) clearSecrets() {
	if st != nil {
		st.password = ""
		st.confirmPassword = ""
	}
}

func (m Model) updateExportTextKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	st := m.exportState
	switch msg.Type {
	case tea.KeyCtrlC:
		st.clearSecrets()
		return m, tea.Quit
	case tea.KeyEsc:
		st.errMsg = ""
		if st.subsetMode {
			if len(st.matchingHistoryProjects()) > 0 {
				st.step = expHistoryProjects
			} else {
				st.step = expSubsetChecklist
			}
		} else if st.prismDetected() {
			st.step = expPrismProjects
		} else {
			st.step = expScopeChoice
		}
		return m, nil
	case tea.KeyTab, tea.KeyDown:
		st.fieldIdx = (st.fieldIdx + 1) % 3
		return m, nil
	case tea.KeyShiftTab, tea.KeyUp:
		st.fieldIdx = (st.fieldIdx + 2) % 3
		return m, nil
	case tea.KeyCtrlU:
		setExportField(st, "")
		st.errMsg = ""
		return m, nil
	case tea.KeyBackspace, tea.KeyDelete:
		cur := getExportField(st)
		r := []rune(cur)
		if len(r) > 0 {
			setExportField(st, string(r[:len(r)-1]))
		}
		st.errMsg = ""
		return m, nil
	case tea.KeySpace:
		setExportField(st, getExportField(st)+" ")
		st.errMsg = ""
		return m, nil
	case tea.KeyRunes:
		setExportField(st, getExportField(st)+string(msg.Runes))
		st.errMsg = ""
		return m, nil
	case tea.KeyEnter:
		if st.fieldIdx < 2 {
			st.fieldIdx++
			return m, nil
		}
		return m.submitExport()
	}
	return m, nil
}

func getExportField(st *exportWizardState) string {
	switch st.fieldIdx {
	case 0:
		return st.outputPath
	case 1:
		return st.password
	default:
		return st.confirmPassword
	}
}

func setExportField(st *exportWizardState, val string) {
	switch st.fieldIdx {
	case 0:
		st.outputPath = val
	case 1:
		st.password = val
	default:
		st.confirmPassword = val
	}
}

func (m Model) submitExport() (tea.Model, tea.Cmd) {
	st := m.exportState
	outPath := strings.TrimSpace(st.outputPath)
	if outPath == "" {
		st.errMsg = "Please enter an output bundle path."
		return m, nil
	}
	if len(st.password) == 0 {
		st.errMsg = "Please enter an encryption password."
		return m, nil
	}
	if st.password != st.confirmPassword {
		st.errMsg = "Passwords do not match. Re-enter and try again."
		return m, nil
	}

	cwd, err := os.Getwd()
	if err != nil || cwd == "" {
		cwd = m.cfg.ProjectDir
	}
	resolvedOut := m.cfg.Env.ExpandPath(outPath, cwd)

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
		if len(flows) == 0 {
			st.errMsg = "Select at least one flow to export."
			return m, nil
		}
		matchingHist := st.matchingHistoryProjects()
		if len(matchingHist) > 0 {
			for _, p := range matchingHist {
				if st.selectedHistoryProjects[p.Name] {
					historyProjects = append(historyProjects, p.Name)
				}
			}
			if len(historyProjects) == 0 {
				st.errMsg = "Select at least one history project to export, or press Esc to uncheck portable-history."
				return m, nil
			}
		}
	}

	if st.prismDetected() && st.prismMode == syncbundle.PrismModePortable {
		if !st.subsetMode || st.selectedFlows[syncbundle.FlowIDPrism] {
			for name, on := range st.selectedPrism {
				if on {
					prismProjects = append(prismProjects, name)
				}
			}
			if len(st.discovery.PrismProjects) > 0 && len(prismProjects) == 0 {
				if st.subsetMode {
					var filtered []string
					for _, id := range flows {
						if id != syncbundle.FlowIDPrism {
							filtered = append(filtered, id)
						}
					}
					flows = filtered
					if len(flows) == 0 {
						st.errMsg = "Select at least one Prism project or another flow to export."
						return m, nil
					}
				} else {
					st.errMsg = "Select at least one Prism project or switch to full mode."
					return m, nil
				}
			}
		}
	}

	var kdf syncbundle.KDFParams
	if m.cfg.ExportKDFParams != nil {
		kdf = *m.cfg.ExportKDFParams
	}

	pwBytes := []byte(st.password)
	defer clear(pwBytes)

	res, err := syncbundle.Export(context.Background(), m.cfg.Env, syncbundle.ExportOptions{
		OutputPath:      resolvedOut,
		Password:        pwBytes,
		KDFParams:       kdf,
		SDLCVersion:     m.cfg.Version,
		Flows:           flows,
		IncludeOptIn:    optIns,
		PrismProjects:   prismProjects,
		PrismMode:       st.prismMode,
		HistoryProjects: historyProjects,
	})
	if err != nil {
		st.errMsg = err.Error()
		return m, nil
	}

	st.clearSecrets()
	st.errMsg = ""
	st.result = res
	st.step = expDone
	return m, nil
}

func (m Model) updateExportScreen(key string) (tea.Model, tea.Cmd) {
	if m.exportState == nil {
		m.initExportWizard()
	}
	st := m.exportState

	switch st.step {
	case expScopeChoice:
		switch key {
		case "esc", "backspace":
			st.clearSecrets()
			m.screen = screenHome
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
			if st.prismDetected() {
				st.prismCursor = 0
				st.step = expPrismProjects
			} else if st.subsetMode {
				st.checklistCursor = 0
				st.step = expSubsetChecklist
			} else {
				st.fieldIdx = 0
				st.step = expOutputAndPassword
			}
		}
	case expPrismProjects:
		projs := st.discovery.PrismProjects
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			st.step = expScopeChoice
		case "up", "k":
			if st.prismCursor > 0 {
				st.prismCursor--
			}
		case "down", "j":
			if st.prismCursor < len(projs)-1 {
				st.prismCursor++
			}
		case "m":
			if st.prismMode == syncbundle.PrismModePortable {
				st.prismMode = syncbundle.PrismModeFull
			} else {
				st.prismMode = syncbundle.PrismModePortable
			}
			st.errMsg = ""
		case " ":
			if st.prismMode == syncbundle.PrismModePortable && st.prismCursor >= 0 && st.prismCursor < len(projs) {
				name := projs[st.prismCursor].Name
				st.selectedPrism[name] = !st.selectedPrism[name]
				st.errMsg = ""
			}
		case "enter":
			if !st.subsetMode && st.prismMode == syncbundle.PrismModePortable && len(projs) > 0 && countSelectedMap(st.selectedPrism) == 0 {
				st.errMsg = "Select at least one Prism project or press 'm' to switch to full mode."
				return m, nil
			}
			st.errMsg = ""
			if st.subsetMode {
				st.checklistCursor = 0
				st.step = expSubsetChecklist
			} else {
				st.fieldIdx = 0
				st.step = expOutputAndPassword
			}
		}
	case expSubsetChecklist:
		items := st.checklistItems()
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			if st.prismDetected() {
				st.step = expPrismProjects
			} else {
				st.step = expScopeChoice
			}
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
				if it.isOptIn {
					st.selectedOptIns[it.key] = !st.selectedOptIns[it.key]
				} else {
					st.selectedFlows[it.key] = !st.selectedFlows[it.key]
				}
				st.errMsg = ""
			}
		case "enter":
			if countSelectedMap(st.selectedFlows) == 0 {
				st.errMsg = "Select at least one flow to export."
				return m, nil
			}
			st.errMsg = ""
			if len(st.matchingHistoryProjects()) > 0 {
				st.historyCursor = 0
				st.step = expHistoryProjects
			} else {
				st.fieldIdx = 0
				st.step = expOutputAndPassword
			}
		}
	case expHistoryProjects:
		projs := st.matchingHistoryProjects()
		switch key {
		case "esc", "backspace":
			st.errMsg = ""
			st.step = expSubsetChecklist
		case "up", "k":
			if st.historyCursor > 0 {
				st.historyCursor--
			}
		case "down", "j":
			if st.historyCursor < len(projs)-1 {
				st.historyCursor++
			}
		case " ":
			if st.historyCursor >= 0 && st.historyCursor < len(projs) {
				name := projs[st.historyCursor].Name
				st.selectedHistoryProjects[name] = !st.selectedHistoryProjects[name]
				st.errMsg = ""
			}
		case "enter":
			selected := 0
			for _, p := range projs {
				if st.selectedHistoryProjects[p.Name] {
					selected++
				}
			}
			if selected == 0 {
				st.errMsg = "Select at least one history project to export, or press Esc to uncheck portable-history."
				return m, nil
			}
			st.errMsg = ""
			st.fieldIdx = 0
			st.step = expOutputAndPassword
		}
	case expDone:
		switch key {
		case "esc", "enter", "backspace":
			st.clearSecrets()
			m.screen = screenHome
		}
	}
	return m, nil
}

func (m Model) viewExport() string {
	if m.exportState == nil {
		return ""
	}
	st := m.exportState
	switch st.step {
	case expScopeChoice:
		return m.viewExportScope(st)
	case expPrismProjects:
		return m.viewExportPrism(st)
	case expSubsetChecklist:
		return m.viewExportSubset(st)
	case expHistoryProjects:
		return m.viewExportHistoryProjects(st)
	case expOutputAndPassword:
		return m.viewExportOutputAndPassword(st)
	case expDone:
		return m.viewExportDone(st)
	default:
		return ""
	}
}

func (m Model) viewExportScope(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT SETUP BUNDLE · SCOPE",
		"Package your local AI setup into a password-encrypted .sdlc-sync file.\nPortable defaults are included automatically; sensitive auth & history stay opt-in."))

	if st.discoverErr != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render("Discovery error: "+st.discoverErr)) + "\n")
	} else if st.discovery != nil {
		var lines []string
		for _, df := range st.discovery.Flows {
			if !df.Detected {
				continue
			}
			summary := fmt.Sprintf("• %s (%d files · %s)", df.Def.Name, len(df.Files), formatBytes(df.TotalBytes))
			if df.Def.ID == syncbundle.FlowIDPrism {
				summary = fmt.Sprintf("• %s (%d project(s) · %s)", df.Def.Name, len(st.discovery.PrismProjects), formatBytes(df.TotalBytes))
			}
			lines = append(lines, summary)
		}
		if len(lines) == 0 {
			lines = append(lines, "No Antigravity, Claude, Prism, or custom flow files detected yet.")
		}
		b.WriteString(m.cardStyle(false).Render(StepEyebrowStyle.Render("DETECTED ON THIS MACHINE")+"\n"+strings.Join(lines, "\n")) + "\n")
	}

	opts := []struct {
		title string
		sub   string
	}{
		{"Everything (recommended portable defaults)", "Exports all detected flows & Prism projects; leaves opt-in auth/history unchecked"},
		{"Choose a subset", "Pick individual flows and opt-in auth/history groups"},
	}
	for i, opt := range opts {
		if i == st.scopeIdx {
			card := fmt.Sprintf("%s%s\n%s", StepPillStyle.Render("› "), TitleStyle.Render(opt.title), m.renderSubtext(opt.sub))
			b.WriteString(m.cardStyle(true).Render(card) + "\n")
		} else {
			b.WriteString(m.cardStyle(false).Render("  "+TitleStyle.Render(opt.title)) + "\n")
		}
	}

	b.WriteString(m.renderSimpleFooter("← Esc: Home", "Continue →", "export", "Up/Down: move  ·  Enter: continue  ·  Esc: back  ·  q: quit"))
	return b.String()
}

func (m Model) viewExportPrism(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT · PRISM MCP PROJECTS",
		"Choose which Prism projects to export and whether to use compact portable mode or a full DB snapshot."))

	modeLine := fmt.Sprintf("Mode (press m to toggle):  %s   %s",
		renderModeToggle("portable", st.prismMode == syncbundle.PrismModePortable),
		renderModeToggle("full", st.prismMode == syncbundle.PrismModeFull),
	)
	b.WriteString(m.cardStyle(false).Render(modeLine) + "\n")

	if st.prismMode == syncbundle.PrismModeFull {
		b.WriteString(m.cardStyle(true).Render(SubtitleStyle.Render("Full mode creates a consistent single-file SQLite snapshot of all projects, config, and media.")) + "\n")
	} else if st.discovery == nil || len(st.discovery.PrismProjects) == 0 {
		b.WriteString(m.cardStyle(false).Render(SubtitleStyle.Render("No project-scoped records discovered in Prism yet.")) + "\n")
	} else {
		for i, p := range st.discovery.PrismProjects {
			cursor := "  "
			if i == st.prismCursor {
				cursor = StepPillStyle.Render("› ")
			}
			box := "[ ]"
			if st.selectedPrism[p.Name] {
				box = SlashStyle.Render("[x]")
			}
			line := fmt.Sprintf("%s%s %s   (%d ledger · %d handoffs · %d knowledge · %d media)",
				cursor, box, TitleStyle.Render(p.Name), p.LedgerCount, p.HandoffCount, p.KnowledgeCount, p.MediaFiles)
			b.WriteString(m.cardStyle(i == st.prismCursor).Render(line) + "\n")
		}
	}

	if st.errMsg != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}
	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Continue →", "Prism: "+st.prismMode, "Up/Down: move  ·  Space: toggle project  ·  m: portable/full  ·  Enter: continue"))
	return b.String()
}

func (m Model) viewExportSubset(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT · CHOOSE FLOWS & OPT-IN GROUPS",
		"Toggle flows and optional sensitive/large groups with Space."))

	items := st.checklistItems()
	if len(items) == 0 {
		b.WriteString(m.cardStyle(false).Render("No flows detected to select.") + "\n")
	} else {
		for i, it := range items {
			cursor := "  "
			if i == st.checklistCursor {
				cursor = StepPillStyle.Render("› ")
			}
			checked := st.selectedFlows[it.key]
			if it.isOptIn {
				checked = st.selectedOptIns[it.key]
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
	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Continue →", "export subset", "Up/Down: move  ·  Space: toggle  ·  Enter: continue  ·  Esc: back"))
	return b.String()
}

func (m Model) viewExportHistoryProjects(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT · PORTABLE HISTORY PROJECTS",
		"Choose which projects to include as cross-machine Markdown transcripts (~/.config/sdlc/history/)."))

	projs := st.matchingHistoryProjects()
	if len(projs) == 0 {
		b.WriteString(m.cardStyle(false).Render(SubtitleStyle.Render("No portable history projects detected.")) + "\n")
	} else {
		for i, p := range projs {
			cursor := "  "
			if i == st.historyCursor {
				cursor = StepPillStyle.Render("› ")
			}
			box := "[ ]"
			if st.selectedHistoryProjects[p.Name] {
				box = SlashStyle.Render("[x]")
			}
			line := fmt.Sprintf("%s%s %s   (%d transcript(s) · %s)",
				cursor, box, TitleStyle.Render(p.Name), p.TranscriptCount, formatBytes(p.EstimatedBytes))
			b.WriteString(m.cardStyle(i == st.historyCursor).Render(line) + "\n")
		}
	}

	if st.errMsg != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}
	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Continue →", "portable-history", "Up/Down: move  ·  Space: toggle project  ·  Enter: continue  ·  Esc: back"))
	return b.String()
}

func (m Model) viewExportOutputAndPassword(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT · OUTPUT PATH & ENCRYPTION PASSWORD",
		"Choose where to save the encrypted bundle and set a strong password.\nYour password is never passed on the command line or saved to disk."))

	b.WriteString(m.renderInputCard(0 == st.fieldIdx, "Output bundle path", st.outputPath) + "\n")
	b.WriteString(m.renderInputCard(1 == st.fieldIdx, "Encryption password", maskSecret(st.password)) + "\n")
	b.WriteString(m.renderInputCard(2 == st.fieldIdx, "Confirm password", maskSecret(st.confirmPassword)) + "\n")

	if st.errMsg != "" {
		b.WriteString(m.cardStyle(false).Render(BadgeStyle.Render(st.errMsg)) + "\n")
	}

	b.WriteString(m.renderSimpleFooter("← Esc: Back", "Encrypt & Export →", "AES-256-GCM · Argon2id", "Tab/Up/Down: switch field  ·  Ctrl+U: clear  ·  Enter: next/export  ·  Esc: back"))
	return b.String()
}

func (m Model) viewExportDone(st *exportWizardState) string {
	var b strings.Builder
	b.WriteString(m.renderBotHeader("EXPORT COMPLETE",
		"Your encrypted setup bundle is ready to move to another machine."))

	if st.result != nil {
		res := st.result
		lines := []string{
			fmt.Sprintf("Bundle:  %s", res.OutputPath),
			fmt.Sprintf("SHA-256: %s", res.SHA256),
			fmt.Sprintf("Flows:   %d (%d files · %s)", len(res.Manifest.Flows), res.TotalFiles, formatBytes(res.TotalBytes)),
		}
		if res.Manifest.Prism != nil {
			lines = append(lines, fmt.Sprintf("Prism:   %s mode (%d project(s), %d media file(s))", res.Manifest.Prism.Mode, len(res.PrismProjects), res.Manifest.Prism.MediaFiles))
		}
		if res.PortableHistory != nil && res.PortableHistory.TranscriptCount > 0 {
			lines = append(lines, fmt.Sprintf("Portable history: %d transcript(s) across %d project(s) (%s)",
				res.PortableHistory.TranscriptCount, len(res.PortableHistory.Projects), formatBytes(res.PortableHistory.TotalBytes)))
		}
		if len(res.CustomFlows) > 0 {
			lines = append(lines, "Custom:  "+strings.Join(res.CustomFlows, ", "))
		}
		for _, w := range res.Warnings {
			lines = append(lines, "Warning: "+w)
		}
		b.WriteString(m.cardStyle(true).Render(SlashStyle.Render(strings.Join(lines, "\n"))) + "\n")
	}

	b.WriteString(m.renderSimpleFooter("← Esc: Home", "Done →", "export complete", "Enter/Esc: back to home  ·  q: quit"))
	return b.String()
}

func (m Model) renderInputCard(active bool, label, value string) string {
	cursor := ""
	if active {
		cursor = "█"
	}
	content := fmt.Sprintf("%s\n  %s%s", StepEyebrowStyle.Render(label), SlashStyle.Render(value), cursor)
	return m.cardStyle(active).Render(content)
}

func (m Model) renderSimpleFooter(backLabel, actionLabel, midLabel, keyHint string) string {
	totalW := CardWidth(m.width) + 2
	div := DividerStyle.Render(strings.Repeat("─", totalW)) + "\n"
	left := StepEyebrowStyle.Render(backLabel)
	mid := StepEyebrowStyle.Render(midLabel)
	right := PrimaryButtonStyle.Render(actionLabel)
	used := lipgloss.Width(left) + lipgloss.Width(mid) + lipgloss.Width(right)
	rem := totalW - used
	gap1 := 3
	gap2 := 3
	if rem > 6 {
		gap1 = rem / 2
		gap2 = rem - gap1
	}
	row := left + strings.Repeat(" ", gap1) + mid + strings.Repeat(" ", gap2) + right + "\n"
	return "\n" + div + row + FooterStyle.Render(keyHint)
}

func renderModeToggle(name string, active bool) string {
	if active {
		return SlashStyle.Render("[x] " + name)
	}
	return "[ ] " + name
}

func maskSecret(s string) string {
	n := len([]rune(s))
	if n == 0 {
		return ""
	}
	return strings.Repeat("•", n)
}

func countSelectedMap(m map[string]bool) int {
	n := 0
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

func formatBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	if b < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(b)/1024.0)
	}
	return fmt.Sprintf("%.1f MiB", float64(b)/(1024.0*1024.0))
}
