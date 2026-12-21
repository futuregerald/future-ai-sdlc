package syncbundle

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBundleCreateInspectOpenAndVerifyEOF(t *testing.T) {
	tmp := t.TempDir()
	bundlePath := filepath.Join(tmp, "out", "setup.sdlc-sync")
	password := []byte("bundle-pass-123")
	params := testKDFParams(4096)

	mf := Manifest{
		Version:     ManifestVersion,
		CreatedAt:   "2026-12-21T15:00:00Z",
		SourceOS:    "darwin",
		SourceArch:  "arm64",
		SDLCVersion: "4.0.0",
		Flows: []ManifestFlow{
			{ID: "antigravity", Name: "Antigravity", Builtin: true, FileCount: 1, TotalBytes: 12},
		},
		Files: []ManifestFile{
			{
				ArchivePath: "files/antigravity/GEMINI.md",
				FlowID:      "antigravity",
				TargetRel:   "{{HOME}}/.gemini/GEMINI.md",
				Mode:        0644,
				Size:        12,
			},
		},
	}

	gotHash, err := CreateBundle(bundlePath, password, params, mf, func(bw *BundleWriter) error {
		if err := bw.WriteBytes("files/antigravity/GEMINI.md", []byte("hello gemini"), 0644); err != nil {
			return err
		}
		return bw.WriteBytes("flows/custom.yaml", []byte("version: 1\n"), 0600)
	})
	if err != nil {
		t.Fatalf("CreateBundle error: %v", err)
	}

	rawBytes, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatalf("ReadFile bundle: %v", err)
	}
	sum := sha256.Sum256(rawBytes)
	wantHash := hex.EncodeToString(sum[:])
	if gotHash != wantHash {
		t.Errorf("bundle SHA-256 = %q, want %q", gotHash, wantHash)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(bundlePath)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0600 {
			t.Errorf("bundle perms = %o, want 0600", st.Mode().Perm())
		}
	}

	inspected, err := InspectBundle(bundlePath, password)
	if err != nil {
		t.Fatalf("InspectBundle error: %v", err)
	}
	if inspected.SourceOS != "darwin" || len(inspected.Files) != 1 {
		t.Fatalf("unexpected inspected manifest: %+v", inspected)
	}

	br, err := OpenBundle(bundlePath, password)
	if err != nil {
		t.Fatalf("OpenBundle error: %v", err)
	}
	defer br.Close()

	entries := make(map[string]string)
	for {
		entry, err := br.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Next error: %v", err)
		}
		data, err := io.ReadAll(entry.Reader)
		if err != nil {
			t.Fatalf("reading entry %s: %v", entry.ArchivePath, err)
		}
		entries[entry.ArchivePath] = string(data)
	}
	if err := br.VerifyEOF(); err != nil {
		t.Fatalf("VerifyEOF error: %v", err)
	}
	if entries["files/antigravity/GEMINI.md"] != "hello gemini" {
		t.Errorf("unexpected GEMINI.md entry: %q", entries["files/antigravity/GEMINI.md"])
	}
	if entries["flows/custom.yaml"] != "version: 1\n" {
		t.Errorf("unexpected custom.yaml entry: %q", entries["flows/custom.yaml"])
	}
}

func TestBundleVerifyEOFCatchesTruncationAndTrailingBytes(t *testing.T) {
	tmp := t.TempDir()
	bundlePath := filepath.Join(tmp, "setup.sdlc-sync")
	password := []byte("bundle-pass-123")
	params := testKDFParams(1024)

	mf := Manifest{Version: ManifestVersion, SourceOS: "linux"}
	incompressible := make([]byte, 8192)
	if _, err := io.ReadFull(rand.Reader, incompressible); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateBundle(bundlePath, password, params, mf, func(bw *BundleWriter) error {
		return bw.WriteBytes("files/claude/payload.bin", incompressible, 0644)
	}); err != nil {
		t.Fatal(err)
	}

	origBytes, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}

	trailingPath := filepath.Join(tmp, "trailing.sdlc-sync")
	if err := os.WriteFile(trailingPath, append(append([]byte(nil), origBytes...), 0x99), 0600); err != nil {
		t.Fatal(err)
	}
	brTrail, err := OpenBundle(trailingPath, password)
	if err != nil {
		t.Fatalf("OpenBundle trailing error: %v", err)
	}
	defer brTrail.Close()
	if err := brTrail.VerifyEOF(); !errors.Is(err, ErrTrailingData) {
		t.Errorf("VerifyEOF on trailing bundle = %v, want ErrTrailingData", err)
	}

	truncPath := filepath.Join(tmp, "trunc.sdlc-sync")
	if err := os.WriteFile(truncPath, origBytes[:len(origBytes)-20], 0600); err != nil {
		t.Fatal(err)
	}
	brTrunc, err := OpenBundle(truncPath, password)
	if err != nil {
		t.Fatalf("OpenBundle trunc error (expected OpenBundle to read manifest before VerifyEOF catches tail truncation): %v", err)
	}
	defer brTrunc.Close()
	if err := brTrunc.VerifyEOF(); !errors.Is(err, ErrTruncatedStream) {
		t.Errorf("VerifyEOF on truncated bundle = %v, want ErrTruncatedStream", err)
	}
}

func writeCraftedBundle(t *testing.T, path string, password []byte, writeTar func(*tar.Writer) error) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ew, err := NewEncryptWriter(f, password, testKDFParams(4096))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(ew)
	tw := tar.NewWriter(gz)
	if err := writeTar(tw); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ew.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBundleHardeningRejections(t *testing.T) {
	tmp := t.TempDir()
	password := []byte("pw")
	mfBytes, _ := json.Marshal(Manifest{Version: ManifestVersion})

	writeManifest := func(tw *tar.Writer) error {
		if err := tw.WriteHeader(&tar.Header{Name: ManifestArchivePath, Mode: 0600, Size: int64(len(mfBytes)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err := tw.Write(mfBytes)
		return err
	}

	cases := []struct {
		name string
		fn   func(*tar.Writer) error
	}{
		{
			name: "missing_manifest_first",
			fn: func(tw *tar.Writer) error {
				if err := tw.WriteHeader(&tar.Header{Name: "files/a.txt", Mode: 0644, Size: 2, Typeflag: tar.TypeReg}); err != nil {
					return err
				}
				_, err := tw.Write([]byte("hi"))
				return err
			},
		},
		{
			name: "tar_slip_dotdot",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				if err := tw.WriteHeader(&tar.Header{Name: "../evil.txt", Mode: 0644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
					return err
				}
				_, err := tw.Write([]byte("x"))
				return err
			},
		},
		{
			name: "abs_path",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				if err := tw.WriteHeader(&tar.Header{Name: "/etc/passwd", Mode: 0644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
					return err
				}
				_, err := tw.Write([]byte("x"))
				return err
			},
		},
		{
			name: "windows_drive_letter",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				if err := tw.WriteHeader(&tar.Header{Name: "C:/Windows/evil.txt", Mode: 0644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
					return err
				}
				_, err := tw.Write([]byte("x"))
				return err
			},
		},
		{
			name: "backslash_path",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				if err := tw.WriteHeader(&tar.Header{Name: `files\evil.txt`, Mode: 0644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
					return err
				}
				_, err := tw.Write([]byte("x"))
				return err
			},
		},
		{
			name: "symlink_entry",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				return tw.WriteHeader(&tar.Header{Name: "files/link", Mode: 0777, Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
			},
		},
		{
			name: "hardlink_entry",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				return tw.WriteHeader(&tar.Header{Name: "files/hlink", Mode: 0644, Typeflag: tar.TypeLink, Linkname: "manifest.json"})
			},
		},
		{
			name: "duplicate_entry",
			fn: func(tw *tar.Writer) error {
				if err := writeManifest(tw); err != nil {
					return err
				}
				for i := 0; i < 2; i++ {
					if err := tw.WriteHeader(&tar.Header{Name: "files/dup.txt", Mode: 0644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
						return err
					}
					if _, err := tw.Write([]byte("x")); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(tmp, tc.name+".sdlc-sync")
			writeCraftedBundle(t, p, password, tc.fn)
			br, err := OpenBundle(p, password)
			if err != nil {
				return
			}
			defer br.Close()
			var gotErr error
			for {
				_, nErr := br.Next()
				if errors.Is(nErr, io.EOF) {
					break
				}
				if nErr != nil {
					gotErr = nErr
					break
				}
			}
			if gotErr == nil {
				t.Fatalf("expected %s to be rejected", tc.name)
			}
		})
	}

	capPath := filepath.Join(tmp, "cap.sdlc-sync")
	if _, err := CreateBundle(capPath, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, func(bw *BundleWriter) error {
		if err := bw.WriteBytes("prism/full/data.db", make([]byte, 200), 0600); err != nil {
			return err
		}
		return bw.WriteBytes("files/antigravity/big.json", make([]byte, 200), 0644)
	}); err != nil {
		t.Fatal(err)
	}
	brCap, err := OpenBundle(capPath, password)
	if err != nil {
		t.Fatal(err)
	}
	defer brCap.Close()
	brCap.SetMaxEntryBytes(100)
	dbEntry, err := brCap.Next()
	if err != nil || dbEntry.ArchivePath != "prism/full/data.db" {
		t.Fatalf("expected prism/full/data.db to bypass non-DB cap, got entry=%v err=%v", dbEntry, err)
	}
	if _, err := io.Copy(io.Discard, dbEntry.Reader); err != nil {
		t.Fatal(err)
	}
	if _, err := brCap.Next(); err == nil {
		t.Fatalf("expected oversized non-DB entry to be rejected")
	}

	if runtime.GOOS != "windows" {
		realTarget := filepath.Join(tmp, "real.sdlc-sync")
		if err := os.WriteFile(realTarget, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		symTarget := filepath.Join(tmp, "sym.sdlc-sync")
		if err := os.Symlink(realTarget, symTarget); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateBundle(symTarget, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, nil); err == nil {
			t.Fatalf("expected CreateBundle to reject symlink target")
		}
		realDir := filepath.Join(tmp, "realdir")
		if err := os.MkdirAll(realDir, 0755); err != nil {
			t.Fatal(err)
		}
		symDir := filepath.Join(tmp, "symdir")
		if err := os.Symlink(realDir, symDir); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateBundle(filepath.Join(symDir, "out.sdlc-sync"), password, testKDFParams(4096), Manifest{Version: ManifestVersion}, nil); err == nil {
			t.Fatalf("expected CreateBundle to reject symlinked parent")
		}
	}
}

func TestBundleSizeCapsMultistreamAndVerifiedWrite(t *testing.T) {
	tmp := t.TempDir()
	password := []byte("cap-secret")

	bombPath := filepath.Join(tmp, "bomb.sdlc-sync")
	if _, err := CreateBundle(bombPath, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, func(bw *BundleWriter) error {
		if err := bw.WriteBytes("prism/portable/dump.json", make([]byte, 200), 0600); err != nil {
			return err
		}
		if err := bw.WriteBytes("prism/full/prism-config.db", make([]byte, 200), 0600); err != nil {
			return err
		}
		return bw.WriteBytes("prism/full/bomb.db", make([]byte, 200), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	brBomb, err := OpenBundle(bombPath, password)
	if err != nil {
		t.Fatal(err)
	}
	defer brBomb.Close()
	if got := brBomb.maxBytesForEntry("prism/portable/dump.json"); got != MaxPortableDumpBytes {
		t.Fatalf("dump.json cap = %d, want %d", got, MaxPortableDumpBytes)
	}
	if got := brBomb.maxBytesForEntry("prism/full/data.db"); got != MaxFullDBEntryBytes {
		t.Fatalf("data.db cap = %d, want %d", got, MaxFullDBEntryBytes)
	}
	brBomb.SetMaxEntryBytes(100)
	e1, err := brBomb.Next()
	if err != nil || e1.ArchivePath != "prism/portable/dump.json" {
		t.Fatalf("expected prism/portable/dump.json allowed above default cap, got entry=%v err=%v", e1, err)
	}
	if _, err := io.Copy(io.Discard, e1.Reader); err != nil {
		t.Fatal(err)
	}
	e2, err := brBomb.Next()
	if err != nil || e2.ArchivePath != "prism/full/prism-config.db" {
		t.Fatalf("expected prism/full/prism-config.db allowed above default cap, got entry=%v err=%v", e2, err)
	}
	if _, err := io.Copy(io.Discard, e2.Reader); err != nil {
		t.Fatal(err)
	}
	if _, err := brBomb.Next(); err == nil {
		t.Fatal("expected prism/full/bomb.db to be rejected by entry size cap")
	}

	multiPath := filepath.Join(tmp, "multistream.sdlc-sync")
	mfBytes, _ := json.Marshal(Manifest{Version: ManifestVersion})
	f, err := os.Create(multiPath)
	if err != nil {
		t.Fatal(err)
	}
	ew, err := NewEncryptWriter(f, password, testKDFParams(4096))
	if err != nil {
		t.Fatal(err)
	}
	gz1 := gzip.NewWriter(ew)
	tw1 := tar.NewWriter(gz1)
	if err := tw1.WriteHeader(&tar.Header{Name: ManifestArchivePath, Mode: 0600, Size: int64(len(mfBytes)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw1.Write(mfBytes); err != nil {
		t.Fatal(err)
	}
	if err := tw1.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz1.Close(); err != nil {
		t.Fatal(err)
	}
	gz2 := gzip.NewWriter(ew)
	if _, err := gz2.Write([]byte("second-gzip-member-payload")); err != nil {
		t.Fatal(err)
	}
	if err := gz2.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ew.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	brMulti, err := OpenBundle(multiPath, password)
	if err != nil {
		t.Fatalf("OpenBundle multistream error: %v", err)
	}
	defer brMulti.Close()
	if err := brMulti.VerifyEOF(); !errors.Is(err, ErrTrailingData) {
		t.Fatalf("expected VerifyEOF to reject trailing multistream gzip member with ErrTrailingData, got: %v", err)
	}

	budgetPath := filepath.Join(tmp, "budget.sdlc-sync")
	if _, err := CreateBundle(budgetPath, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, func(bw *BundleWriter) error {
		if err := bw.WriteBytes("files/antigravity/a.txt", make([]byte, 300), 0644); err != nil {
			return err
		}
		if err := bw.WriteBytes("files/antigravity/b.txt", make([]byte, 300), 0644); err != nil {
			return err
		}
		return bw.WriteBytes("files/antigravity/c.txt", make([]byte, 300), 0644)
	}); err != nil {
		t.Fatal(err)
	}

	brTotal, err := OpenBundle(budgetPath, password)
	if err != nil {
		t.Fatal(err)
	}
	defer brTotal.Close()
	brTotal.SetMaxTotalBytes(500)
	if err := brTotal.VerifyEOF(); err == nil {
		t.Fatal("expected total decompressed bytes budget to reject archive")
	}

	brCount, err := OpenBundle(budgetPath, password)
	if err != nil {
		t.Fatal(err)
	}
	defer brCount.Close()
	brCount.SetMaxEntries(2)
	if err := brCount.VerifyEOF(); err == nil {
		t.Fatal("expected entry count cap to reject archive")
	}

	liveFile := filepath.Join(tmp, "live.txt")
	origData := []byte("original-data-1234")
	if err := os.WriteFile(liveFile, origData, 0644); err != nil {
		t.Fatal(err)
	}
	origSum := sha256Bytes(origData)
	if err := os.WriteFile(liveFile, []byte("mutated!-data-1234"), 0644); err != nil {
		t.Fatal(err)
	}
	toctouOut := filepath.Join(tmp, "toctou.sdlc-sync")
	if _, err := CreateBundle(toctouOut, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, func(bw *BundleWriter) error {
		return bw.WriteFileVerified("files/antigravity/live.txt", liveFile, int64(len(origData)), origSum, 0644)
	}); err == nil {
		t.Fatal("expected WriteFileVerified to fail fast when file content mutated mid-export")
	}
	if _, err := os.Stat(toctouOut); !os.IsNotExist(err) {
		t.Fatal("failed CreateBundle must not leave output bundle behind")
	}

	if err := os.WriteFile(liveFile, []byte("original-data-1234-grew"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateBundle(toctouOut, password, testKDFParams(4096), Manifest{Version: ManifestVersion}, func(bw *BundleWriter) error {
		return bw.WriteFileVerified("files/antigravity/live.txt", liveFile, int64(len(origData)), origSum, 0644)
	}); err == nil {
		t.Fatal("expected WriteFileVerified to fail fast when file grew mid-export")
	}
}
