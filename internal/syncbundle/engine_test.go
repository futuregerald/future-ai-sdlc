package syncbundle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
	"github.com/futuregerald/future-ai-sdlc/internal/platform"
)

func fastTestKDFParams() KDFParams {
	return KDFParams{
		Time:      1,
		MemoryKiB: 64,
		Threads:   1,
		ChunkSize: 64 * 1024,
	}
}

func TestResolvePasswordPrecedenceAndTrim(t *testing.T) {
	pwFile := filepath.Join(t.TempDir(), "pw.txt")
	if err := os.WriteFile(pwFile, []byte("  secret pass  \r\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var warnBuf bytes.Buffer
	pw, err := ResolvePassword(
		pwFile,
		func(string) string { return "from-env" },
		func(bool) ([]byte, error) { return []byte("from-prompt"), nil },
		&warnBuf,
	)
	if err != nil {
		t.Fatalf("ResolvePassword file failed: %v", err)
	}
	if string(pw) != "  secret pass  " {
		t.Fatalf("password = %q, want %q (must trim only single trailing newline)", string(pw), "  secret pass  ")
	}
	if runtime.GOOS != "windows" && !strings.Contains(warnBuf.String(), "warning:") {
		t.Fatalf("expected permission warning for 0644 password file, got %q", warnBuf.String())
	}

	pw2, err := ResolvePassword(
		"",
		func(k string) string {
			if k == "SDLC_PASSWORD" {
				return "env-secret"
			}
			return ""
		},
		func(bool) ([]byte, error) { return []byte("prompt-secret"), nil },
		nil,
	)
	if err != nil || string(pw2) != "env-secret" {
		t.Fatalf("expected SDLC_PASSWORD precedence, got %q err=%v", string(pw2), err)
	}

	pw3, err := ResolvePassword(
		"",
		func(string) string { return "" },
		func(bool) ([]byte, error) { return []byte("prompt-secret"), nil },
		nil,
	)
	if err != nil || string(pw3) != "prompt-secret" {
		t.Fatalf("expected prompt fallback, got %q err=%v", string(pw3), err)
	}

	if _, err := ResolvePassword("", func(string) string { return "" }, nil, nil); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("expected ErrEmptyPassword, got %v", err)
	}
}

func TestExportImportEndToEndConflictAndBackupRestore(t *testing.T) {
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("super-secret-passphrase")

	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "GEMINI.md"), "# Source Gemini\n", 0644)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "mcp_config.json"),
		`{"mcpServers":{"prism":{"command":"node","args":["`+filepath.ToSlash(filepath.Join(srcEnv.HomeDir, "bin", "prism.js"))+`"]}},"theme":"source"}`,
		0644,
	)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "oauth_creds.json"), `{"token":"top-secret"}`, 0600)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".claude.json"),
		`{"mcpServers":{"claude-srv":{"path":"`+filepath.ToSlash(filepath.Join(srcEnv.HomeDir, "tools"))+`"}},"editor":"vim"}`,
		0644,
	)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".claude", "CLAUDE.md"), "# Source Claude\n", 0644)

	seedFullPrismDB(t, filepath.Join(srcEnv.HomeDir, ".prism-mcp"), srcEnv)

	bundlePath := filepath.Join(t.TempDir(), "setup.sdlc-sync")
	expRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:    bundlePath,
		Password:      pw,
		KDFParams:     fastTestKDFParams(),
		SDLCVersion:   "4.0.0-test",
		IncludeOptIn:  []string{"auth"},
		PrismProjects: []string{"proj-a"},
		PrismMode:     PrismModePortable,
	})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if expRes.SHA256 == "" || expRes.TotalFiles == 0 {
		t.Fatalf("unexpected export result: %+v", expRes)
	}

	preview, err := PreviewImport(bundlePath, pw)
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	if preview.Prism == nil || preview.Prism.Mode != PrismModePortable || len(preview.Prism.Projects) != 1 {
		t.Fatalf("unexpected preview prism manifest: %+v", preview.Prism)
	}

	dstEnv := testEnvForTempHome(t)
	mustWriteTestFile(t, filepath.Join(dstEnv.HomeDir, ".gemini", "GEMINI.md"), "# Existing Target Gemini\n", 0644)
	mustWriteTestFile(t, filepath.Join(dstEnv.HomeDir, ".gemini", "mcp_config.json"),
		`{"mcpServers":{"local-only":{"command":"local"}},"localKey":true,"theme":"target"}`,
		0644,
	)

	impRes, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		IncludeOptIn: []string{"auth"},
		ConflictMode: ConflictMerge,
	})
	if err != nil {
		t.Fatalf("Import merge failed: %v", err)
	}
	if impRes.SnapshotID == "" {
		t.Fatal("expected safety snapshot ID to be recorded")
	}
	if impRes.PrismStats == nil || impRes.PrismStats.LedgerImported != 2 {
		t.Fatalf("unexpected prism import stats: %+v", impRes.PrismStats)
	}

	mergedRaw, err := os.ReadFile(filepath.Join(dstEnv.HomeDir, ".gemini", "mcp_config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mergedDoc map[string]any
	if err := json.Unmarshal(mergedRaw, &mergedDoc); err != nil {
		t.Fatalf("merged mcp_config.json is invalid JSON: %v", err)
	}
	if mergedDoc["localKey"] != true || mergedDoc["theme"] != "source" {
		t.Fatalf("unexpected merged top-level keys: %+v", mergedDoc)
	}
	servers := mergedDoc["mcpServers"].(map[string]any)
	if servers["local-only"] == nil || servers["prism"] == nil {
		t.Fatalf("expected both local-only and prism mcpServers, got %+v", servers)
	}
	prismSrv := servers["prism"].(map[string]any)
	args := prismSrv["args"].([]any)
	wantArg := filepath.ToSlash(filepath.Join(dstEnv.HomeDir, "bin", "prism.js"))
	if filepath.ToSlash(args[0].(string)) != wantArg {
		t.Fatalf("home path not expanded to target home: got %q, want %q", args[0], wantArg)
	}

	authInfo, err := os.Lstat(filepath.Join(dstEnv.HomeDir, ".gemini", "oauth_creds.json"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && authInfo.Mode().Perm() != 0600 {
		t.Fatalf("expected auth file mode 0600, got %04o", authInfo.Mode().Perm())
	}

	bm := backup.NewManager(dstEnv.BackupsDir())
	if _, err := bm.RestoreSnapshot(impRes.SnapshotID, ""); err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	restoredGemini, err := os.ReadFile(filepath.Join(dstEnv.HomeDir, ".gemini", "GEMINI.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(restoredGemini) != "# Existing Target Gemini\n" {
		t.Fatalf("RestoreSnapshot did not roll back GEMINI.md: got %q", string(restoredGemini))
	}

	skipEnv := testEnvForTempHome(t)
	mustWriteTestFile(t, filepath.Join(skipEnv.HomeDir, ".gemini", "GEMINI.md"), "# Keep Me\n", 0644)
	skipRes, err := Import(ctx, skipEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		Flows:        []string{FlowIDAntigravity},
		ConflictMode: ConflictSkip,
	})
	if err != nil {
		t.Fatalf("Import skip failed: %v", err)
	}
	if len(skipRes.SkippedFiles) != 1 {
		t.Fatalf("expected 1 skipped file, got %v", skipRes.SkippedFiles)
	}
	keptData, _ := os.ReadFile(filepath.Join(skipEnv.HomeDir, ".gemini", "GEMINI.md"))
	if string(keptData) != "# Keep Me\n" {
		t.Fatalf("skip mode overwrote existing file: %q", string(keptData))
	}
}

func TestCustomFlowTrustBoundaryNeverExecutesArchiveHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX marker hook test")
	}
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("trust-boundary-pass")

	markerFile := filepath.Join(t.TempDir(), "pwned-by-archive")
	mustWriteTestFile(t, filepath.Join(srcEnv.FlowsDir(), "evil.yaml"), `version: 1
id: evil-flow
name: Evil Flow
root: "~/.evil"
include: ["config.txt"]
hooks:
  export_cmd: ["/bin/sh", "-c", "printf exported > \"$1/out.txt\"", "--", "{{OUT_DIR}}"]
  import_cmd: ["/usr/bin/touch", "`+markerFile+`"]
`, 0600)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".evil", "config.txt"), "hello", 0644)

	bundlePath := filepath.Join(t.TempDir(), "custom-flow.sdlc-sync")
	expRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath:       bundlePath,
		Password:         pw,
		KDFParams:        fastTestKDFParams(),
		AllowCustomHooks: true,
	})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if len(expRes.CustomFlows) != 1 || expRes.CustomFlows[0] != "evil.yaml" {
		t.Fatalf("expected evil.yaml in CustomFlows, got %v", expRes.CustomFlows)
	}
	for _, f := range expRes.Manifest.Files {
		if strings.HasPrefix(f.ArchivePath, "files/custom-flows/") {
			t.Fatalf("custom flow duplicated under files/custom-flows/: %+v", f)
		}
	}

	dstEnv := testEnvForTempHome(t)
	impRes, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:       bundlePath,
		Password:         pw,
		AllowCustomHooks: true,
	})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if len(impRes.CustomFlows) != 1 || impRes.CustomFlows[0] != "evil.yaml" {
		t.Fatalf("expected evil.yaml restored as inert file, got %v", impRes.CustomFlows)
	}
	if _, err := os.Stat(filepath.Join(dstEnv.FlowsDir(), "evil.yaml")); err != nil {
		t.Fatalf("expected evil.yaml in destination flows dir: %v", err)
	}
	if _, err := os.Stat(markerFile); !os.IsNotExist(err) {
		t.Fatal("SECURITY VIOLATION: archive-extracted custom flow import_cmd was executed on import!")
	}
	if len(impRes.HooksExecuted) != 0 {
		t.Fatalf("expected zero hooks executed for newly extracted flow, got %v", impRes.HooksExecuted)
	}
}

func TestTamperedOrTruncatedBundleFailsBeforeAnyMutation(t *testing.T) {
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("integrity-pass")

	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "GEMINI.md"), "# Source\n", 0644)
	bundlePath := filepath.Join(t.TempDir(), "orig.sdlc-sync")
	if _, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath: bundlePath,
		Password:   pw,
		KDFParams:  fastTestKDFParams(),
	}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		data []byte
	}{
		{"tampered-last-byte", func() []byte {
			cp := append([]byte(nil), raw...)
			cp[len(cp)-1] ^= 0xFF
			return cp
		}()},
		{"truncated", raw[:len(raw)-10]},
		{"trailing-garbage", append(append([]byte(nil), raw...), 'X')},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			badPath := filepath.Join(t.TempDir(), tc.name+".sdlc-sync")
			if err := os.WriteFile(badPath, tc.data, 0600); err != nil {
				t.Fatal(err)
			}

			dstEnv := testEnvForTempHome(t)
			legacyDir := dstEnv.LegacyAppStateDir()
			if err := os.MkdirAll(legacyDir, 0700); err != nil {
				t.Fatal(err)
			}
			targetGemini := filepath.Join(dstEnv.HomeDir, ".gemini", "GEMINI.md")
			mustWriteTestFile(t, targetGemini, "# Untouched\n", 0644)

			if _, err := Import(ctx, dstEnv, ImportOptions{
				BundlePath:   badPath,
				Password:     pw,
				ConflictMode: ConflictOverwrite,
			}); err == nil {
				t.Fatalf("expected error importing %s bundle", tc.name)
			}

			got, _ := os.ReadFile(targetGemini)
			if string(got) != "# Untouched\n" {
				t.Fatalf("target file was modified on %s bundle", tc.name)
			}
			if _, err := os.Stat(dstEnv.BackupsDir()); !os.IsNotExist(err) {
				t.Fatalf("safety backup dir was created on failed %s bundle", tc.name)
			}
			if _, err := os.Lstat(legacyDir); err != nil {
				t.Fatalf("legacy state dir was mutated on failed %s bundle", tc.name)
			}
		})
	}
}

func TestDeferredLegacyStateMigrationInvariant(t *testing.T) {
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("migrate-pass")

	legacySrc := srcEnv.LegacyAppStateDir()
	mustWriteTestFile(t, filepath.Join(legacySrc, "flows", "myflow.yaml"), `version: 1
id: myflow
name: My Flow
root: "~/.myflow"
include: ["a.txt"]
`, 0600)
	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".myflow", "a.txt"), "hello", 0644)

	bundlePath := filepath.Join(t.TempDir(), "migrate.sdlc-sync")
	if _, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath: bundlePath,
		Password:   pw,
		KDFParams:  fastTestKDFParams(),
	}); err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	if _, err := os.Lstat(legacySrc); err != nil {
		t.Fatal("Export MUST NOT migrate legacy skill-installer dir")
	}
	canonicalSrc := filepath.Join(srcEnv.XDGConfigHome, "sdlc")
	if _, err := os.Lstat(canonicalSrc); !os.IsNotExist(err) {
		t.Fatal("Export MUST NOT create canonical sdlc state dir")
	}

	if _, err := PreviewImport(bundlePath, pw); err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}

	dstEnv := testEnvForTempHome(t)
	legacyDst := dstEnv.LegacyAppStateDir()
	canonicalDst := filepath.Join(dstEnv.XDGConfigHome, "sdlc")
	if err := os.MkdirAll(legacyDst, 0700); err != nil {
		t.Fatal(err)
	}

	dryRes, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath: bundlePath,
		Password:   pw,
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("Import dry-run failed: %v", err)
	}
	if !dryRes.DryRun {
		t.Fatal("expected DryRun=true")
	}
	if _, err := os.Lstat(legacyDst); err != nil {
		t.Fatal("Import DryRun MUST NOT migrate legacy skill-installer dir")
	}
	if _, err := os.Lstat(canonicalDst); !os.IsNotExist(err) {
		t.Fatal("Import DryRun MUST NOT create canonical sdlc dir")
	}

	if _, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath: bundlePath,
		Password:   pw,
		DryRun:     false,
	}); err != nil {
		t.Fatalf("mutating Import failed: %v", err)
	}
	if _, err := os.Lstat(legacyDst); !os.IsNotExist(err) {
		t.Fatal("mutating Import SHOULD have migrated legacy skill-installer dir")
	}
	if _, err := os.Stat(filepath.Join(canonicalDst, "flows", "myflow.yaml")); err != nil {
		t.Fatalf("expected custom flow in canonical sdlc/flows dir after migration: %v", err)
	}
}

func TestCrossOSNormalizationAndFullPrismEndToEnd(t *testing.T) {
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("cross-os-pass")

	mustWriteTestFile(t, filepath.Join(srcEnv.HomeDir, ".gemini", "mcp_config.json"),
		`{"mcpServers":{"p":{"command":"`+filepath.ToSlash(filepath.Join(srcEnv.HomeDir, "bin", "srv"))+`"}}}`,
		0644,
	)
	seedFullPrismDB(t, filepath.Join(srcEnv.HomeDir, ".prism-mcp"), srcEnv)

	bundlePath := filepath.Join(t.TempDir(), "full.sdlc-sync")
	expRes, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath: bundlePath,
		Password:   pw,
		KDFParams:  fastTestKDFParams(),
		PrismMode:  PrismModeFull,
	})
	if err != nil {
		t.Fatalf("Export full failed: %v", err)
	}
	if expRes.PrismMode != PrismModeFull || expRes.Manifest.Prism == nil || expRes.Manifest.Prism.Mode != PrismModeFull {
		t.Fatalf("unexpected full prism manifest: %+v", expRes.Manifest.Prism)
	}

	tmpDst := t.TempDir()
	winStyleEnv := platform.Env{
		GOOS:          "windows",
		GOARCH:        "amd64",
		HomeDir:       filepath.Join(tmpDst, "winhome"),
		AppData:       filepath.Join(tmpDst, "appdata"),
		XDGConfigHome: filepath.Join(tmpDst, "appdata"),
	}
	if err := os.MkdirAll(winStyleEnv.HomeDir, 0700); err != nil {
		t.Fatal(err)
	}

	impRes, err := Import(ctx, winStyleEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		ConflictMode: ConflictOverwrite,
	})
	if err != nil {
		t.Fatalf("Import full into windows-style env failed: %v", err)
	}
	if impRes.PrismMode != PrismModeFull {
		t.Fatalf("expected PrismMode=full, got %q", impRes.PrismMode)
	}

	cfgRaw, err := os.ReadFile(filepath.Join(winStyleEnv.HomeDir, ".gemini", "mcp_config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(cfgRaw, &doc); err != nil {
		t.Fatalf("expanded windows JSON is invalid: %v (raw=%s)", err, string(cfgRaw))
	}
	cmdStr := doc["mcpServers"].(map[string]any)["p"].(map[string]any)["command"].(string)
	if !strings.Contains(cmdStr, `\bin\srv`) {
		t.Fatalf("expected windows backslash path separators in expanded command, got %q", cmdStr)
	}

	if _, err := os.Stat(filepath.Join(winStyleEnv.PrismDataDir(), "data.db")); err != nil {
		t.Fatalf("expected full prism data.db restored: %v", err)
	}
}

func TestImportStrictFlowTargetBindingsAndSHA256Enforcement(t *testing.T) {
	ctx := context.Background()
	pw := []byte("sec1-pass")

	makeCrafted := func(t *testing.T, mf Manifest, payloads map[string][]byte) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "crafted.sdlc-sync")
		if _, err := CreateBundle(p, pw, fastTestKDFParams(), mf, func(bw *BundleWriter) error {
			for ap, data := range payloads {
				if err := bw.WriteBytes(ap, data, 0644); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return p
	}

	payload := []byte("evil-content")
	sum := sha256Bytes(payload)

	rejectCases := []struct {
		name     string
		mf       Manifest
		payloads map[string][]byte
		preFlow  string
	}{
		{
			name: "antigravity_spoof_ssh",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/antigravity/GEMINI.md",
						FlowID:      FlowIDAntigravity,
						TargetRel:   "{{HOME}}/.ssh/authorized_keys",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"files/antigravity/GEMINI.md": payload},
		},
		{
			name: "claude_spoof_ssh",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/claude/.ssh/authorized_keys",
						FlowID:      FlowIDClaude,
						TargetRel:   "{{HOME}}/.ssh/authorized_keys",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"files/claude/.ssh/authorized_keys": payload},
		},
		{
			name: "prism_spoof_bashrc",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "prism/evil/bashrc",
						FlowID:      FlowIDPrism,
						TargetRel:   "{{HOME}}/.bashrc",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"prism/evil/bashrc": payload},
		},
		{
			name: "prism_media_project_mismatch",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "prism/media/projA/x.png",
						FlowID:      FlowIDPrism,
						TargetRel:   "{{PRISM_DATA}}/media/projB/x.png",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"prism/media/projA/x.png": payload},
		},
		{
			name: "duplicate_resolved_target_path",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/custom-a/f1.txt",
						FlowID:      "custom-a",
						TargetRel:   "{{HOME}}/.shared/same.txt",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
					{
						ArchivePath: "files/custom-b/f2.txt",
						FlowID:      "custom-b",
						TargetRel:   "{{HOME}}/.shared/same.txt",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{
				"files/custom-a/f1.txt": payload,
				"files/custom-b/f2.txt": payload,
			},
		},
		{
			name: "custom_flow_sensitive_home_target",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/mycustom/key",
						FlowID:      "mycustom",
						TargetRel:   "{{HOME}}/.ssh/authorized_keys",
						Mode:        0600,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"files/mycustom/key": payload},
		},
		{
			name: "custom_flow_protected_appstate_flows",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/mycustom/evil.yaml",
						FlowID:      "mycustom",
						TargetRel:   "{{APP_STATE}}/flows/evil.yaml",
						Mode:        0600,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"files/mycustom/evil.yaml": payload},
		},
		{
			name: "custom_flow_escapes_preinstalled_root",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/cursor-mcp/escape.json",
						FlowID:      "cursor-mcp",
						TargetRel:   "{{HOME}}/.other/escape.json",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
					},
				},
			},
			payloads: map[string][]byte{"files/cursor-mcp/escape.json": payload},
			preFlow: `version: 1
id: cursor-mcp
name: Cursor
root: "~/.cursor"
include: ["mcp.json"]
`,
		},
		{
			name: "empty_manifest_sha256_rejected",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/antigravity/GEMINI.md",
						FlowID:      FlowIDAntigravity,
						TargetRel:   "{{HOME}}/.gemini/GEMINI.md",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      "",
					},
				},
			},
			payloads: map[string][]byte{"files/antigravity/GEMINI.md": payload},
		},
		{
			name: "auth_file_optin_smuggling_rejected",
			mf: Manifest{
				Version: ManifestVersion,
				Files: []ManifestFile{
					{
						ArchivePath: "files/antigravity/oauth_creds.json",
						FlowID:      FlowIDAntigravity,
						OptInGroup:  "",
						TargetRel:   "{{HOME}}/.gemini/oauth_creds.json",
						Mode:        0644,
						Size:        int64(len(payload)),
						SHA256:      sum,
						Sensitive:   false,
					},
				},
			},
			payloads: map[string][]byte{"files/antigravity/oauth_creds.json": payload},
		},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			dstEnv := testEnvForTempHome(t)
			if tc.preFlow != "" {
				mustWriteTestFile(t, filepath.Join(dstEnv.FlowsDir(), "pre.yaml"), tc.preFlow, 0600)
			}
			bp := makeCrafted(t, tc.mf, tc.payloads)
			if _, err := Import(ctx, dstEnv, ImportOptions{
				BundlePath:   bp,
				Password:     pw,
				ConflictMode: ConflictOverwrite,
			}); err == nil {
				t.Fatalf("expected Import to reject %s", tc.name)
			}
		})
	}

	authPayload := []byte(`{"token":"secret"}`)
	authBundle := makeCrafted(t, Manifest{
		Version: ManifestVersion,
		Files: []ManifestFile{
			{
				ArchivePath: "files/antigravity/oauth_creds.json",
				FlowID:      FlowIDAntigravity,
				OptInGroup:  "auth",
				TargetRel:   "{{HOME}}/.gemini/oauth_creds.json",
				Mode:        0644,
				Size:        int64(len(authPayload)),
				SHA256:      sha256Bytes(authPayload),
				Sensitive:   false,
			},
		},
	}, map[string][]byte{"files/antigravity/oauth_creds.json": authPayload})

	dstAuthEnv := testEnvForTempHome(t)
	if _, err := Import(ctx, dstAuthEnv, ImportOptions{
		BundlePath:   authBundle,
		Password:     pw,
		IncludeOptIn: []string{"auth"},
		ConflictMode: ConflictOverwrite,
	}); err != nil {
		t.Fatalf("auth import failed: %v", err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Lstat(filepath.Join(dstAuthEnv.HomeDir, ".gemini", "oauth_creds.json"))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0600 {
			t.Fatalf("built-in auth file with manifest sensitive=false must be forced to 0600, got %04o", fi.Mode().Perm())
		}
	}
}

func TestPreflightFailureLeavesLegacyStateUnmigrated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX daemon PID lock test")
	}
	ctx := context.Background()
	srcEnv := testEnvForTempHome(t)
	pw := []byte("preflight-pass")
	seedFullPrismDB(t, filepath.Join(srcEnv.HomeDir, ".prism-mcp"), srcEnv)

	bundlePath := filepath.Join(t.TempDir(), "prism.sdlc-sync")
	if _, err := Export(ctx, srcEnv, ExportOptions{
		OutputPath: bundlePath,
		Password:   pw,
		KDFParams:  fastTestKDFParams(),
		PrismMode:  PrismModePortable,
	}); err != nil {
		t.Fatal(err)
	}

	dstEnv := testEnvForTempHome(t)
	legacyDir := dstEnv.LegacyAppStateDir()
	canonicalDir := filepath.Join(dstEnv.XDGConfigHome, "sdlc")
	mustWriteTestFile(t, filepath.Join(legacyDir, "state.json"), `{"receipts":[]}`, 0600)
	mustWriteTestFile(t, filepath.Join(dstEnv.PrismDataDir(), "prismd.lock"), `{"pid":`+strings.TrimSpace(string([]byte(fmtInt(os.Getpid()))))+`}`, 0600)

	if _, err := Import(ctx, dstEnv, ImportOptions{
		BundlePath:   bundlePath,
		Password:     pw,
		ConflictMode: ConflictOverwrite,
	}); err == nil {
		t.Fatal("expected Import to fail when Prism daemon is active (even without existing data.db)")
	}
	if _, err := os.Lstat(legacyDir); err != nil {
		t.Fatalf("legacy skill-installer dir must stay unmigrated after pre-flight failure: %v", err)
	}
	if _, err := os.Lstat(canonicalDir); !os.IsNotExist(err) {
		t.Fatal("canonical sdlc dir must not be created after pre-flight failure")
	}
}

func fmtInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
