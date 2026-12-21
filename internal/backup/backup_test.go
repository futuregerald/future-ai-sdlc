package backup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCreateListRestoreAndPrune(t *testing.T) {
	root := t.TempDir()
	backupsDir := filepath.Join(root, "backups")
	stateFile := filepath.Join(root, "state.json")
	initialState := `{"version":1,"receipts":[{"id":"claude:project","harness":"claude","scope":"project","track":"basics"}]}`
	if err := os.WriteFile(stateFile, []byte(initialState), 0600); err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(projDir, ".claude", "skills", "start"), 0755); err != nil {
		t.Fatal(err)
	}
	existingConfig := filepath.Join(projDir, "CLAUDE.md")
	if err := os.WriteFile(existingConfig, []byte("original claude config"), 0644); err != nil {
		t.Fatal(err)
	}
	dotfileTarget := filepath.Join(root, "dotfiles-gemini.md")
	if err := os.WriteFile(dotfileTarget, []byte("dotfile content"), 0644); err != nil {
		t.Fatal(err)
	}
	symlinkConfig := filepath.Join(projDir, "GEMINI.md")
	if err := os.Symlink(dotfileTarget, symlinkConfig); err != nil {
		t.Fatal(err)
	}
	newSkillFile := filepath.Join(projDir, ".claude", "skills", "start", "SKILL.md")
	localNote := filepath.Join(projDir, ".claude", "skills", "start", "notes.local.md")

	mgr := NewManager(backupsDir)
	mf, err := mgr.CreateSnapshot("claude", "project", "opinionated", []string{existingConfig, symlinkConfig, newSkillFile}, stateFile)
	if err != nil {
		t.Fatalf("CreateSnapshot error: %v", err)
	}
	if !mf.HasStateBackup {
		t.Errorf("expected HasStateBackup=true")
	}
	for _, entry := range mf.Entries {
		if strings.Contains(entry.BlobID, ":") || strings.Contains(entry.BlobID, "/") || strings.Contains(entry.BlobID, `\`) {
			t.Errorf("BlobID %q must be NTFS-safe indexed ID without colons or slashes", entry.BlobID)
		}
	}

	if err := os.WriteFile(existingConfig, []byte("overwritten claude config"), 0644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(symlinkConfig)
	if err := os.WriteFile(symlinkConfig, []byte("replaced symlink with regular file"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newSkillFile, []byte("newly installed skill"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localNote, []byte("keep my local note"), 0644); err != nil {
		t.Fatal(err)
	}
	afterState := `{"version":1,"receipts":[{"id":"claude:project:` + filepath.ToSlash(projDir) + `/.claude","harness":"claude","scope":"project","root_dir":` + `"` + filepath.ToSlash(projDir) + `/.claude"` + `,"track":"opinionated"},{"id":"claude:project:/repoB/.claude","harness":"claude","scope":"project","root_dir":"/repoB/.claude","track":"product"},{"id":"zed:global","harness":"zed","scope":"global","track":"product"}]}`
	if err := os.WriteFile(stateFile, []byte(afterState), 0600); err != nil {
		t.Fatal(err)
	}

	res, err := mgr.RestoreSnapshot(mf.ID, stateFile)
	if err != nil {
		t.Fatalf("RestoreSnapshot error: %v", err)
	}
	if len(res.RestoredFiles) != 2 || len(res.RemovedFiles) != 1 || !res.StateRestored {
		t.Errorf("unexpected RestoreResult: %+v", res)
	}

	gotCfg, _ := os.ReadFile(existingConfig)
	if string(gotCfg) != "original claude config" {
		t.Errorf("ConfigFile not restored: %q", string(gotCfg))
	}
	linkInfo, err := os.Lstat(symlinkConfig)
	if err != nil || linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Errorf("expected symlinkConfig to be restored as symlink, got %v", err)
	}
	linkDest, _ := os.Readlink(symlinkConfig)
	if linkDest != dotfileTarget {
		t.Errorf("expected symlink target %q, got %q", dotfileTarget, linkDest)
	}
	if _, err := os.Stat(newSkillFile); !os.IsNotExist(err) {
		t.Errorf("expected newSkillFile to be removed on restore")
	}
	if _, err := os.Stat(localNote); err != nil {
		t.Errorf("expected localNote (*.local.md) to be preserved on restore: %v", err)
	}
	gotState, _ := os.ReadFile(stateFile)
	if !strings.Contains(string(gotState), `"track": "basics"`) || !strings.Contains(string(gotState), `"/repoB/.claude"`) || !strings.Contains(string(gotState), `"zed"`) {
		t.Errorf("expected claude repoA receipt restored to basics while preserving repoB and zed receipts, got:\n%s", string(gotState))
	}

	deepSymlinkParent := filepath.Join(root, "deep-link")
	if err := os.Symlink(projDir, deepSymlinkParent); err != nil {
		t.Fatal(err)
	}
	deepPath := filepath.Join(deepSymlinkParent, "a", "b", "c", "d", "file.md")
	if err := RejectSymlinkInChain(deepPath); err == nil {
		t.Errorf("expected RejectSymlinkInChain to catch symlinked ancestor 5 levels up")
	}

	for i := 0; i < 12; i++ {
		if _, err := mgr.CreateSnapshot("claude", "project", "basics", []string{existingConfig}, ""); err != nil {
			t.Fatal(err)
		}
	}
	snaps, err := mgr.ListSnapshots("claude")
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 10 {
		t.Errorf("expected PruneOld to cap snapshots at 10, got %d", len(snaps))
	}

	if _, err := mgr.RestoreSnapshot("../evil", ""); err == nil {
		t.Errorf("expected path traversal snapshot ID to be rejected")
	}
}

func TestStreamingBackupPermsAndNonRegularSkip(t *testing.T) {
	root := t.TempDir()
	backupsDir := filepath.Join(root, "backups")
	srcDir := filepath.Join(root, "src")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}

	largePayload := bytes.Repeat([]byte("0123456789abcdef"), 128*1024)
	secretFile := filepath.Join(srcDir, "secret.db")
	if err := os.WriteFile(secretFile, largePayload, 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(secretFile, 0600); err != nil {
			t.Fatal(err)
		}
	}

	targets := []string{secretFile}
	fifoPath := filepath.Join(srcDir, "pipe.fifo")
	hasFIFO := false
	if runtime.GOOS != "windows" {
		if mkfifoBin, err := exec.LookPath("mkfifo"); err == nil {
			if err := exec.Command(mkfifoBin, fifoPath).Run(); err == nil {
				hasFIFO = true
				targets = append(targets, fifoPath)
			}
		}
	}

	mgr := NewManager(backupsDir)
	mf, err := mgr.CreateSnapshot("sync", "global", "export", targets, "")
	if err != nil {
		t.Fatalf("CreateSnapshot error: %v", err)
	}
	if len(mf.Entries) != 1 {
		t.Fatalf("expected 1 regular file entry (FIFO skipped), got %d", len(mf.Entries))
	}

	blobPath := filepath.Join(backupsDir, mf.ID, "files", mf.Entries[0].BlobID)
	blobInfo, err := os.Stat(blobPath)
	if err != nil {
		t.Fatalf("stat blob: %v", err)
	}
	if runtime.GOOS != "windows" && blobInfo.Mode().Perm() != 0600 {
		t.Errorf("blob perms = %o, want 0600", blobInfo.Mode().Perm())
	}

	if err := os.WriteFile(secretFile, []byte("clobbered"), 0644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(secretFile, 0644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := mgr.RestoreSnapshot(mf.ID, ""); err != nil {
		t.Fatalf("RestoreSnapshot error: %v", err)
	}
	restored, err := os.ReadFile(secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, largePayload) {
		t.Errorf("restored payload mismatch: got %d bytes, want %d bytes", len(restored), len(largePayload))
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(secretFile)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0600 {
			t.Errorf("restored secretFile perms = %o, want 0600", st.Mode().Perm())
		}
	}

	if err := os.WriteFile(secretFile, []byte("clobbered2"), 0644); err != nil {
		t.Fatal(err)
	}
	ok, err := mgr.RestoreSingleFile(mf.ID, secretFile)
	if err != nil || !ok {
		t.Fatalf("RestoreSingleFile failed: ok=%v err=%v", ok, err)
	}
	restoredSingle, err := os.ReadFile(secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restoredSingle, largePayload) {
		t.Errorf("RestoreSingleFile payload mismatch")
	}

	if hasFIFO {
		if _, err := os.Lstat(fifoPath); err != nil {
			t.Errorf("expected FIFO to remain untouched after snapshot+restore: %v", err)
		}
		if err := copyFileStream(fifoPath, filepath.Join(root, "out"), 0600); err == nil {
			t.Errorf("expected copyFileStream to reject non-regular FIFO")
		}
	}
}
