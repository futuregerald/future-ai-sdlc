package tui

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/futuregerald/future-ai-sdlc/internal/catalog"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
	"github.com/futuregerald/future-ai-sdlc/internal/syncbundle"
)

func testFastKDF() *syncbundle.KDFParams {
	return &syncbundle.KDFParams{
		Time:      1,
		MemoryKiB: 64,
		Threads:   1,
		ChunkSize: 4096,
	}
}

func makeTestEnv(t *testing.T) platform.Env {
	t.Helper()
	home := t.TempDir()
	xdg := filepath.Join(home, ".xdg")
	prism := filepath.Join(home, ".prism-mcp")
	return platform.Env{
		GOOS:                 runtime.GOOS,
		GOARCH:               runtime.GOARCH,
		HomeDir:              home,
		XDGConfigHome:        xdg,
		AppData:              xdg,
		PrismDataDirOverride: prism,
	}
}

func seedTestPrismDB(t *testing.T, prismDir string) {
	t.Helper()
	if err := os.MkdirAll(prismDir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(prismDir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE session_ledger (
			id TEXT PRIMARY KEY,
			project TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			summary TEXT NOT NULL
		);
		INSERT INTO session_ledger (id, project, conversation_id, user_id, role, summary)
		VALUES
			('l1', 'proj-alpha', 'c1', 'u1', 'dev', 'alpha memory'),
			('l2', 'proj-beta', 'c2', 'u1', 'dev', 'beta memory');
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func sendKeyRunes(m Model, s string) (Model, tea.Cmd) {
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	return u.(Model), cmd
}

func sendKeyType(m Model, kt tea.KeyType) (Model, tea.Cmd) {
	u, cmd := m.Update(tea.KeyMsg{Type: kt})
	return u.(Model), cmd
}

func TestHomeTopNav80ColsAndExportImportEntries(t *testing.T) {
	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(Config{
		Env:     makeTestEnv(t),
		Catalog: cat,
		Version: "4.0.0",
	})
	u, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m = u.(Model)

	view := m.View()
	lines := strings.Split(view, "\n")
	navIdx := -1
	for i, line := range lines {
		if strings.Contains(line, "sdlc v4.0") {
			navIdx = i
			break
		}
	}
	if navIdx == -1 || navIdx+1 >= len(lines) {
		t.Fatalf("could not find top nav line in view:\n%s", view)
	}
	navLine := lines[navIdx]
	divLine := lines[navIdx+1]
	for _, mode := range []string{"install", "guide", "update", "restore", "export", "import", "uninstall"} {
		if !strings.Contains(navLine, mode) {
			t.Fatalf("expected top nav line to include %q at 80 cols, got %q", mode, navLine)
		}
	}
	if !strings.Contains(divLine, "────") {
		t.Fatalf("expected divider immediately after single-line top nav, got %q", divLine)
	}
	if gotW := lipgloss.Width(strings.TrimSpace(navLine)); gotW > CardWidth(80)+2 {
		t.Fatalf("top nav width %d exceeds card frame width %d", gotW, CardWidth(80)+2)
	}

	m0 := m
	m0, _ = sendKeyType(m0, tea.KeyEnter)
	if m0.screen != screenHarness {
		t.Fatalf("expected index 0 to stay screenHarness, got %v", m0.screen)
	}

	mExp := m
	for i := 0; i < 4; i++ {
		mExp, _ = sendKeyType(mExp, tea.KeyDown)
	}
	mExp, _ = sendKeyType(mExp, tea.KeyEnter)
	if mExp.screen != screenExport {
		t.Fatalf("expected index 4 to open screenExport, got %v", mExp.screen)
	}

	mImp := m
	for i := 0; i < 5; i++ {
		mImp, _ = sendKeyType(mImp, tea.KeyDown)
	}
	mImp, _ = sendKeyType(mImp, tea.KeyEnter)
	if mImp.screen != screenImport {
		t.Fatalf("expected index 5 to open screenImport, got %v", mImp.screen)
	}

	mUni := m
	for i := 0; i < 6; i++ {
		mUni, _ = sendKeyType(mUni, tea.KeyDown)
	}
	mUni, _ = sendKeyType(mUni, tea.KeyEnter)
	if mUni.screen != screenUninstall {
		t.Fatalf("expected index 6 to open screenUninstall, got %v", mUni.screen)
	}
}

func TestExportWizardEverythingSubsetPrismAndPasswordGuard(t *testing.T) {
	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	srcEnv := makeTestEnv(t)
	if err := os.MkdirAll(filepath.Join(srcEnv.HomeDir, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcEnv.HomeDir, ".gemini", "GEMINI.md"), []byte("wizard gemini\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcEnv.HomeDir, ".gemini", "oauth_creds.json"), []byte(`{"k":"v"}`), 0600); err != nil {
		t.Fatal(err)
	}
	seedTestPrismDB(t, srcEnv.PrismDataDir())

	outAll := filepath.Join(t.TempDir(), "all.sdlc-sync")
	m := NewModel(Config{
		Env:               srcEnv,
		Catalog:           cat,
		StartInExport:     true,
		InitialOutputPath: outAll,
		ExportKDFParams:   testFastKDF(),
		Version:           "4.0.0",
	})
	if m.screen != screenExport || m.exportState.step != expScopeChoice {
		t.Fatalf("expected export wizard starting at expScopeChoice")
	}

	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expPrismProjects {
		t.Fatalf("expected expPrismProjects when Prism detected, got %v", m.exportState.step)
	}
	prismView := m.View()
	if !strings.Contains(prismView, "proj-alpha") || !strings.Contains(prismView, "proj-beta") {
		t.Fatalf("expected Prism projects listed:\n%s", prismView)
	}
	m, _ = sendKeyRunes(m, "m")
	if m.exportState.prismMode != syncbundle.PrismModeFull {
		t.Fatalf("expected 'm' to toggle to full mode")
	}
	m, _ = sendKeyRunes(m, "m")
	if m.exportState.prismMode != syncbundle.PrismModePortable {
		t.Fatalf("expected 'm' to toggle back to portable mode")
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expOutputAndPassword {
		t.Fatalf("expected expOutputAndPassword, got %v", m.exportState.step)
	}

	m, cmd := sendKeyRunes(m, "q")
	if cmd != nil || m.screen != screenExport {
		t.Fatalf("typing 'q' into output path must not quit or leave export screen")
	}
	m, cmd = sendKeyRunes(m, "?")
	if cmd != nil || m.screen != screenExport {
		t.Fatalf("typing '?' into output path must not open guide")
	}
	m, _ = sendKeyType(m, tea.KeyCtrlU)
	m, _ = sendKeyRunes(m, outAll)

	m, _ = sendKeyType(m, tea.KeyEnter)
	m, cmd = sendKeyRunes(m, "q?pw1")
	if cmd != nil || m.screen != screenExport {
		t.Fatalf("typing 'q' and '?' into password must not quit or open guide")
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	m, _ = sendKeyRunes(m, "mismatch")
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expOutputAndPassword || !strings.Contains(m.exportState.errMsg, "do not match") {
		t.Fatalf("expected inline mismatch error, step=%v err=%q", m.exportState.step, m.exportState.errMsg)
	}
	if strings.Contains(m.View(), "q?pw1") {
		t.Fatalf("password must be masked in rendered view")
	}
	m, _ = sendKeyType(m, tea.KeyCtrlU)
	m, _ = sendKeyRunes(m, "q?pw1")
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expDone {
		t.Fatalf("expected expDone after valid export, got %v (err=%s)", m.exportState.step, m.exportState.errMsg)
	}
	doneView := m.View()
	if !strings.Contains(doneView, "EXPORT COMPLETE") || !strings.Contains(doneView, "SHA-256:") {
		t.Fatalf("unexpected export done view:\n%s", doneView)
	}
	if _, err := os.Stat(outAll); err != nil {
		t.Fatalf("expected exported bundle at %s: %v", outAll, err)
	}

	outSub := filepath.Join(t.TempDir(), "sub.sdlc-sync")
	ms := NewModel(Config{
		Env:               srcEnv,
		Catalog:           cat,
		StartInExport:     true,
		InitialOutputPath: outSub,
		ExportKDFParams:   testFastKDF(),
		Version:           "4.0.0",
	})
	ms, _ = sendKeyType(ms, tea.KeyDown)
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	if ms.exportState.step != expPrismProjects {
		t.Fatalf("expected expPrismProjects in subset flow")
	}
	ms, _ = sendKeyType(ms, tea.KeySpace)
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	if ms.exportState.step != expSubsetChecklist {
		t.Fatalf("expected expSubsetChecklist, got %v", ms.exportState.step)
	}
	subView := ms.View()
	if !strings.Contains(subView, "[OPT-IN · sensitive]") {
		t.Fatalf("expected sensitive opt-in badge in subset checklist:\n%s", subView)
	}
	ms, _ = sendKeyType(ms, tea.KeyDown)
	ms, _ = sendKeyType(ms, tea.KeySpace)
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	if ms.exportState.step != expOutputAndPassword {
		t.Fatalf("expected expOutputAndPassword after subset checklist, got %v", ms.exportState.step)
	}
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	ms, _ = sendKeyRunes(ms, "sub-pass")
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	ms, _ = sendKeyRunes(ms, "sub-pass")
	ms, _ = sendKeyType(ms, tea.KeyEnter)
	if ms.exportState.step != expDone {
		t.Fatalf("expected expDone on subset export, got %v (err=%s)", ms.exportState.step, ms.exportState.errMsg)
	}
	if _, err := os.Stat(outSub); err != nil {
		t.Fatalf("expected subset bundle at %s: %v", outSub, err)
	}
	prev, err := syncbundle.PreviewImport(outSub, []byte("sub-pass"))
	if err != nil {
		t.Fatalf("preview subset bundle failed: %v", err)
	}
	if prev.Prism == nil || len(prev.Prism.Projects) != 1 || prev.Prism.Projects[0].Name != "proj-beta" {
		t.Fatalf("expected only proj-beta in subset bundle, got %+v", prev.Prism)
	}
}

func TestImportWizardWrongPasswordPreviewSubsetConflictAndGuard(t *testing.T) {
	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	srcEnv := makeTestEnv(t)
	if err := os.MkdirAll(filepath.Join(srcEnv.HomeDir, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcEnv.HomeDir, ".gemini", "GEMINI.md"), []byte("imported gemini\n"), 0644); err != nil {
		t.Fatal(err)
	}
	seedTestPrismDB(t, srcEnv.PrismDataDir())

	bundlePath := filepath.Join(t.TempDir(), "imp.sdlc-sync")
	if _, err := syncbundle.Export(t.Context(), srcEnv, syncbundle.ExportOptions{
		OutputPath:  bundlePath,
		Password:    []byte("q?correct"),
		KDFParams:   *testFastKDF(),
		SDLCVersion: "4.0.0",
		PrismMode:   syncbundle.PrismModePortable,
	}); err != nil {
		t.Fatal(err)
	}

	dstEnv := makeTestEnv(t)
	if err := os.MkdirAll(filepath.Join(dstEnv.HomeDir, ".gemini"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstEnv.HomeDir, ".gemini", "GEMINI.md"), []byte("existing target\n"), 0644); err != nil {
		t.Fatal(err)
	}

	m := NewModel(Config{
		Env:           dstEnv,
		Catalog:       cat,
		StartInImport: true,
		Version:       "4.0.0",
	})
	m, cmd := sendKeyRunes(m, "q?")
	if cmd != nil || m.screen != screenImport {
		t.Fatalf("typing 'q?' in bundle path must not quit or open guide")
	}
	m, _ = sendKeyType(m, tea.KeyCtrlU)
	m, _ = sendKeyRunes(m, bundlePath)
	m, _ = sendKeyType(m, tea.KeyEnter)

	m, cmd = sendKeyRunes(m, "wrong")
	if cmd != nil || m.screen != screenImport {
		t.Fatalf("typing into import password must not quit")
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.importState.step != impBundleAndPassword || m.importState.errMsg == "" {
		t.Fatalf("expected inline error on wrong password, got step=%v err=%q", m.importState.step, m.importState.errMsg)
	}

	m, _ = sendKeyType(m, tea.KeyCtrlU)
	m, _ = sendKeyRunes(m, "q?correct")
	if m.screen != screenImport {
		t.Fatalf("typing 'q?' in password must not quit or open guide")
	}
	if strings.Contains(m.View(), "q?correct") {
		t.Fatalf("import password must be masked in rendered view")
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.importState.step != impPreview {
		t.Fatalf("expected impPreview after valid password, got %v (err=%s)", m.importState.step, m.importState.errMsg)
	}
	prevView := m.View()
	if !strings.Contains(prevView, "BUNDLE CONTENTS") || !strings.Contains(prevView, "proj-alpha") {
		t.Fatalf("unexpected import preview:\n%s", prevView)
	}

	m, _ = sendKeyType(m, tea.KeyDown)
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.importState.step != impSubsetChecklist {
		t.Fatalf("expected impSubsetChecklist, got %v", m.importState.step)
	}
	items := m.importState.checklistItems()
	for i, it := range items {
		if it.kind == impKindPrismProject && it.key == "proj-beta" {
			m.importState.checklistCursor = i
			m, _ = sendKeyType(m, tea.KeySpace)
			break
		}
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.importState.step != impConflictMode {
		t.Fatalf("expected impConflictMode, got %v", m.importState.step)
	}
	m, _ = sendKeyType(m, tea.KeyDown)
	m, _ = sendKeyRunes(m, "b")
	if m.importState.createBackup {
		t.Fatalf("expected 'b' to toggle backup off")
	}
	m, _ = sendKeyRunes(m, "b")
	if !m.importState.createBackup {
		t.Fatalf("expected 'b' to toggle backup back on")
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.importState.step != impDone {
		t.Fatalf("expected impDone after import, got %v (err=%s)", m.importState.step, m.importState.errMsg)
	}
	doneView := m.View()
	if !strings.Contains(doneView, "IMPORT COMPLETE") || !strings.Contains(doneView, "Safety backup snapshot:") {
		t.Fatalf("unexpected import done view:\n%s", doneView)
	}
	gotGemini, err := os.ReadFile(filepath.Join(dstEnv.HomeDir, ".gemini", "GEMINI.md"))
	if err != nil || string(gotGemini) != "imported gemini\n" {
		t.Fatalf("expected GEMINI.md imported, got %q err=%v", string(gotGemini), err)
	}
	if m.importState.result == nil || m.importState.result.PrismStats == nil || m.importState.result.PrismStats.ProjectsImported != 1 {
		t.Fatalf("expected 1 Prism project imported (proj-alpha), got %+v", m.importState.result)
	}
}

func TestExportImportWizardPortableHistoryFlow(t *testing.T) {
	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	srcEnv := makeTestEnv(t)
	claudeProj := filepath.Join(srcEnv.HomeDir, ".claude", "projects", "-Users-dev-tui")
	if err := os.MkdirAll(claudeProj, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claudeProj, "s1.jsonl"), []byte(`{"type":"user","sessionId":"s1","cwd":"/work/proj-one","timestamp":"2026-04-08T10:00:00Z","message":{"role":"user","content":"Hello one"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claudeProj, "s2.jsonl"), []byte(`{"type":"user","sessionId":"s2","cwd":"/work/proj-two","timestamp":"2026-04-08T11:00:00Z","message":{"role":"user","content":"Hello two"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	outDefault := filepath.Join(t.TempDir(), "tui-default.sdlc-sync")
	md := NewModel(Config{
		Env:               srcEnv,
		Catalog:           cat,
		StartInExport:     true,
		InitialOutputPath: outDefault,
		ExportKDFParams:   testFastKDF(),
		Version:           "4.0.0",
	})
	md, _ = sendKeyType(md, tea.KeyEnter)
	if md.exportState.step != expOutputAndPassword {
		t.Fatalf("expected Everything scope to go straight to expOutputAndPassword, got %v", md.exportState.step)
	}
	md, _ = sendKeyType(md, tea.KeyEnter)
	md, _ = sendKeyRunes(md, "pw-def")
	md, _ = sendKeyType(md, tea.KeyEnter)
	md, _ = sendKeyRunes(md, "pw-def")
	md, _ = sendKeyType(md, tea.KeyEnter)
	if md.exportState.step != expDone {
		t.Fatalf("expected expDone for Everything export, got %v err=%q", md.exportState.step, md.exportState.errMsg)
	}
	if md.exportState.result.PortableHistory != nil {
		t.Fatalf("Everything export must not enable portable-history or pass pre-populated HistoryProjects")
	}
	if len(md.exportState.result.Warnings) > 0 {
		t.Fatalf("Everything export must not emit history-projects warning when unchecked, got %v", md.exportState.result.Warnings)
	}

	outPH := filepath.Join(t.TempDir(), "tui-ph.sdlc-sync")
	m := NewModel(Config{
		Env:               srcEnv,
		Catalog:           cat,
		StartInExport:     true,
		InitialOutputPath: outPH,
		ExportKDFParams:   testFastKDF(),
		Version:           "4.0.0",
	})
	m, _ = sendKeyType(m, tea.KeyDown)
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expSubsetChecklist {
		t.Fatalf("expected expSubsetChecklist, got %v", m.exportState.step)
	}
	subView := m.View()
	if !strings.Contains(subView, "[OPT-IN · portable]") {
		t.Fatalf("expected [OPT-IN · portable] badge in subset checklist:\n%s", subView)
	}
	items := m.exportState.checklistItems()
	for i, it := range items {
		if it.isOptIn && strings.HasSuffix(it.key, ":"+syncbundle.OptInPortableHistory) {
			m.exportState.checklistCursor = i
			m, _ = sendKeyType(m, tea.KeySpace)
			break
		}
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expHistoryProjects {
		t.Fatalf("expected expHistoryProjects step when portable-history checked, got %v", m.exportState.step)
	}

	m, _ = sendKeyType(m, tea.KeySpace)
	m, _ = sendKeyType(m, tea.KeyDown)
	m, _ = sendKeyType(m, tea.KeySpace)
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expHistoryProjects || m.exportState.errMsg == "" {
		t.Fatalf("expected Enter blocked when 0 history projects checked, step=%v err=%q", m.exportState.step, m.exportState.errMsg)
	}

	m, _ = sendKeyType(m, tea.KeySpace)
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expOutputAndPassword {
		t.Fatalf("expected expOutputAndPassword after selecting 1 history project, got %v", m.exportState.step)
	}

	m, _ = sendKeyType(m, tea.KeyEsc)
	if m.exportState.step != expHistoryProjects {
		t.Fatalf("expected Esc from expOutputAndPassword to return to expHistoryProjects, got %v", m.exportState.step)
	}
	m, _ = sendKeyType(m, tea.KeyEnter)
	m, _ = sendKeyType(m, tea.KeyEnter)
	m, _ = sendKeyRunes(m, "tui-ph-pass")
	m, _ = sendKeyType(m, tea.KeyEnter)
	m, _ = sendKeyRunes(m, "tui-ph-pass")
	m, _ = sendKeyType(m, tea.KeyEnter)
	if m.exportState.step != expDone {
		t.Fatalf("expected expDone after portable-history export, got %v err=%q", m.exportState.step, m.exportState.errMsg)
	}
	if m.exportState.result.PortableHistory == nil || m.exportState.result.PortableHistory.TranscriptCount != 1 {
		t.Fatalf("expected 1 exported transcript (proj-two), got %+v", m.exportState.result.PortableHistory)
	}
	if !strings.Contains(m.View(), "Portable history:") {
		t.Fatalf("expected Portable history summary in export done view:\n%s", m.View())
	}

	dstEnv := makeTestEnv(t)
	mi := NewModel(Config{
		Env:               dstEnv,
		Catalog:           cat,
		StartInImport:     true,
		InitialBundlePath: outPH,
		Version:           "4.0.0",
	})
	mi, _ = sendKeyRunes(mi, "tui-ph-pass")
	mi, _ = sendKeyType(mi, tea.KeyEnter)
	if mi.importState.step != impPreview {
		t.Fatalf("expected impPreview, got %v err=%q", mi.importState.step, mi.importState.errMsg)
	}
	if !strings.Contains(mi.View(), "Portable history:") {
		t.Fatalf("expected Portable history in import preview:\n%s", mi.View())
	}
	mi, _ = sendKeyType(mi, tea.KeyDown)
	mi, _ = sendKeyType(mi, tea.KeyEnter)
	if mi.importState.step != impSubsetChecklist {
		t.Fatalf("expected impSubsetChecklist, got %v", mi.importState.step)
	}
	impSubView := mi.View()
	if !strings.Contains(impSubView, "[OPT-IN · portable]") || !strings.Contains(impSubView, "History project: proj-two") {
		t.Fatalf("expected portable badge and history project in import subset view:\n%s", impSubView)
	}

	impItems := mi.importState.checklistItems()
	for i, it := range impItems {
		if it.kind == impKindHistoryProject && it.key == "proj-two" {
			mi.importState.checklistCursor = i
			mi, _ = sendKeyType(mi, tea.KeySpace)
			break
		}
	}
	mi, _ = sendKeyType(mi, tea.KeyEnter)
	mi, _ = sendKeyType(mi, tea.KeyEnter)
	if mi.importState.step != impDone {
		t.Fatalf("expected impDone when 0 history projects selected (dropping portable-history), got %v err=%q", mi.importState.step, mi.importState.errMsg)
	}
	if mi.importState.result.PortableHistoryFiles != 0 {
		t.Fatalf("expected 0 portable history files imported when 0 history projects selected, got %d", mi.importState.result.PortableHistoryFiles)
	}
}

func TestExportWizardMatchingHistoryProjectsPerHarnessAggregation(t *testing.T) {
	cat, err := catalog.Load(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	env := makeTestEnv(t)

	agDir := filepath.Join(env.HomeDir, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(agDir, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, updated_at TEXT);
		INSERT INTO conversation_summaries VALUES
			('ag-1', 'AG Shared 1', 'p1', 'file:///work/shared-app', '2026-04-01T00:00:00Z'),
			('ag-2', 'AG Shared 2', 'p2', 'file:///work/shared-app', '2026-04-02T00:00:00Z'),
			('ag-3', 'AG Only', 'p3', 'file:///work/ag-only', '2026-04-03T00:00:00Z');
	`)
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}

	clDir := filepath.Join(env.HomeDir, ".claude", "projects", "-work-shared-app")
	if err := os.MkdirAll(clDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clDir, "c1.jsonl"), []byte(`{"type":"user","sessionId":"c1","cwd":"/work/shared-app","timestamp":"2026-04-04T00:00:00Z","message":{"role":"user","content":"Hi"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clDir, "c2.jsonl"), []byte(`{"type":"user","sessionId":"c2","cwd":"/work/cl-only","timestamp":"2026-04-04T00:00:00Z","message":{"role":"user","content":"Hi"}}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	m := NewModel(Config{
		Env:           env,
		Catalog:       cat,
		StartInExport: true,
		Version:       "4.0.0",
	})
	st := m.exportState
	st.subsetMode = true
	st.selectedFlows[syncbundle.FlowIDAntigravity] = true
	st.selectedFlows[syncbundle.FlowIDClaude] = true
	st.selectedOptIns[syncbundle.FlowIDClaude+":"+syncbundle.OptInPortableHistory] = true

	clOnlyProjs := st.matchingHistoryProjects()
	if len(clOnlyProjs) != 2 {
		t.Fatalf("expected 2 claude projects (cl-only, shared-app), got %+v", clOnlyProjs)
	}
	for _, p := range clOnlyProjs {
		if p.Name == "ag-only" {
			t.Fatalf("unchecked antigravity project must not appear: %+v", clOnlyProjs)
		}
		if p.Name == "shared-app" && p.TranscriptCount != 1 {
			t.Fatalf("expected shared-app TranscriptCount=1 when only claude checked, got %d", p.TranscriptCount)
		}
	}

	st.selectedOptIns[syncbundle.FlowIDAntigravity+":"+syncbundle.OptInPortableHistory] = true
	bothProjs := st.matchingHistoryProjects()
	if len(bothProjs) != 3 {
		t.Fatalf("expected 3 projects when both harnesses checked, got %+v", bothProjs)
	}
	for _, p := range bothProjs {
		if p.Name == "shared-app" && p.TranscriptCount != 3 {
			t.Fatalf("expected shared-app TranscriptCount=3 when both checked, got %d", p.TranscriptCount)
		}
	}
}
