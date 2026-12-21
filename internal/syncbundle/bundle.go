package syncbundle

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
)

const (
	ManifestArchivePath       = "manifest.json"
	ManifestVersion           = 1
	MaxManifestBytes          = 16 * 1024 * 1024
	DefaultMaxEntryBytes      = 64 * 1024 * 1024
	MaxPortableDumpBytes      = 512 * 1024 * 1024
	MaxFullDBEntryBytes       = int64(4) * 1024 * 1024 * 1024
	DefaultMaxTotalBytes      = int64(6) * 1024 * 1024 * 1024
	DefaultMaxEntryCount      = 100000
	maxVerifyEOFTrailingDrain = int64(1024 * 1024)
)

type Manifest struct {
	Version         int                      `json:"version"`
	CreatedAt       string                   `json:"created_at"`
	SourceOS        string                   `json:"source_os"`
	SourceArch      string                   `json:"source_arch"`
	SDLCVersion     string                   `json:"sdlc_version"`
	Flows           []ManifestFlow           `json:"flows"`
	Files           []ManifestFile           `json:"files"`
	Prism           *PrismManifest           `json:"prism,omitempty"`
	PortableHistory *PortableHistoryManifest `json:"portable_history,omitempty"`
	CustomFlows     []string                 `json:"custom_flows,omitempty"`
}

type PortableHistoryManifest struct {
	Harnesses       []string                     `json:"harnesses,omitempty"`
	Projects        []PortableHistoryProjectInfo `json:"projects,omitempty"`
	TranscriptCount int                          `json:"transcript_count"`
	TotalBytes      int64                        `json:"total_bytes"`
	TruncatedCount  int                          `json:"truncated_count,omitempty"`
}

type PortableHistoryProjectInfo struct {
	Name            string `json:"name"`
	Harness         string `json:"harness,omitempty"`
	TranscriptCount int    `json:"transcript_count"`
	EstimatedBytes  int64  `json:"estimated_bytes,omitempty"`
}

type ManifestFlow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Builtin     bool     `json:"builtin"`
	FileCount   int      `json:"file_count"`
	TotalBytes  int64    `json:"total_bytes"`
	OptInGroups []string `json:"opt_in_groups,omitempty"`
}

type ManifestFile struct {
	ArchivePath    string `json:"archive_path"`
	FlowID         string `json:"flow_id"`
	Category       string `json:"category,omitempty"`
	OptInGroup     string `json:"opt_in_group,omitempty"`
	TargetRel      string `json:"target_rel"`
	Mode           uint32 `json:"mode"`
	Size           int64  `json:"size"`
	SHA256         string `json:"sha256"`
	HomeNormalized bool   `json:"home_normalized,omitempty"`
	Sensitive      bool   `json:"sensitive,omitempty"`
	JSONMerge      bool   `json:"json_merge,omitempty"`
}

type PrismManifest struct {
	Mode        string                `json:"mode"`
	Projects    []PrismProjectSummary `json:"projects,omitempty"`
	HasConfigDB bool                  `json:"has_config_db,omitempty"`
	MediaFiles  int                   `json:"media_files,omitempty"`
}

type PrismProjectSummary struct {
	Name         string `json:"name"`
	LedgerCount  int    `json:"ledger_count,omitempty"`
	HandoffCount int    `json:"handoff_count,omitempty"`
	Knowledge    int    `json:"knowledge_count,omitempty"`
	MediaFiles   int    `json:"media_files,omitempty"`
}

func ValidateArchivePath(p string) error {
	if p == "" || p == "." || p == ".." {
		return fmt.Errorf("invalid archive path %q", p)
	}
	if strings.ContainsRune(p, '\x00') {
		return fmt.Errorf("archive path contains nul byte")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return fmt.Errorf("archive path %q must be relative with forward slashes", p)
	}
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) {
		return fmt.Errorf("archive path %q must not contain drive letter", p)
	}
	segs := strings.Split(p, "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("archive path %q contains invalid segment %q", p, seg)
		}
	}
	if path.Clean(p) != p {
		return fmt.Errorf("archive path %q is not canonical", p)
	}
	return nil
}

type BundleWriter struct {
	tw   *tar.Writer
	seen map[string]bool
}

func (bw *BundleWriter) WriteBytes(archivePath string, data []byte, mode int64) error {
	if err := bw.prepareEntry(archivePath); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0644
	}
	hdr := &tar.Header{
		Name:     archivePath,
		Mode:     mode,
		Size:     int64(len(data)),
		Typeflag: tar.TypeReg,
	}
	if err := bw.tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := bw.tw.Write(data)
	return err
}

func (bw *BundleWriter) WriteStream(archivePath string, r io.Reader, size int64, mode int64) error {
	if size < 0 {
		return fmt.Errorf("negative archive entry size for %q", archivePath)
	}
	if err := bw.prepareEntry(archivePath); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0644
	}
	hdr := &tar.Header{
		Name:     archivePath,
		Mode:     mode,
		Size:     size,
		Typeflag: tar.TypeReg,
	}
	if err := bw.tw.WriteHeader(hdr); err != nil {
		return err
	}
	n, err := io.CopyN(bw.tw, r, size)
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("short stream write for %q: wrote %d of %d", archivePath, n, size)
	}
	return nil
}

func (bw *BundleWriter) WriteFile(archivePath, srcPath string, mode int64) error {
	info, err := os.Lstat(srcPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to archive non-regular file %s", srcPath)
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if mode == 0 {
		mode = int64(info.Mode().Perm())
	}
	return bw.WriteStream(archivePath, f, info.Size(), mode)
}

func (bw *BundleWriter) WriteFileVerified(archivePath, srcPath string, expectedSize int64, expectedSHA256 string, mode int64) error {
	if expectedSize < 0 {
		return fmt.Errorf("negative expected size for %q", archivePath)
	}
	if err := backup.RejectSymlinkInChain(srcPath); err != nil {
		return err
	}
	info, err := os.Lstat(srcPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to archive non-regular file %s", srcPath)
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("file %s changed during export: size %d != expected %d", srcPath, info.Size(), expectedSize)
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := bw.prepareEntry(archivePath); err != nil {
		return err
	}
	if mode == 0 {
		mode = int64(info.Mode().Perm())
	}
	hdr := &tar.Header{
		Name:     archivePath,
		Mode:     mode,
		Size:     expectedSize,
		Typeflag: tar.TypeReg,
	}
	if err := bw.tw.WriteHeader(hdr); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.CopyN(io.MultiWriter(bw.tw, h), f, expectedSize)
	if err != nil {
		return fmt.Errorf("file %s changed during export: %w", srcPath, err)
	}
	if n != expectedSize {
		return fmt.Errorf("file %s truncated during export: wrote %d of %d", srcPath, n, expectedSize)
	}
	var extra [1]byte
	en, eErr := f.Read(extra[:])
	if en > 0 {
		return fmt.Errorf("file %s grew during export", srcPath)
	}
	if eErr != nil && !errors.Is(eErr, io.EOF) {
		return eErr
	}
	actualSHA := hex.EncodeToString(h.Sum(nil))
	if expectedSHA256 != "" && !strings.EqualFold(actualSHA, expectedSHA256) {
		return fmt.Errorf("file %s modified during export: sha256 mismatch (expected %s, got %s)", srcPath, expectedSHA256, actualSHA)
	}
	return nil
}

func (bw *BundleWriter) prepareEntry(archivePath string) error {
	if err := ValidateArchivePath(archivePath); err != nil {
		return err
	}
	if archivePath == ManifestArchivePath {
		return fmt.Errorf("reserved archive path %q", archivePath)
	}
	if bw.seen[archivePath] {
		return fmt.Errorf("duplicate archive path %q", archivePath)
	}
	bw.seen[archivePath] = true
	return nil
}

func CreateBundle(bundlePath string, password []byte, params KDFParams, manifest Manifest, writePayloads func(*BundleWriter) error) (string, error) {
	if bundlePath == "" {
		return "", errors.New("empty bundle output path")
	}
	if err := backup.RejectSymlinkInChain(bundlePath); err != nil {
		return "", err
	}
	if info, err := os.Lstat(bundlePath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing to overwrite symlink %s", bundlePath)
		}
		if info.IsDir() {
			return "", fmt.Errorf("refusing to overwrite directory %s", bundlePath)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}

	if manifest.Version == 0 {
		manifest.Version = ManifestVersion
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encoding manifest: %w", err)
	}
	manifestBytes = append(manifestBytes, '\n')
	if len(manifestBytes) > MaxManifestBytes {
		return "", fmt.Errorf("manifest size %d exceeds limit %d", len(manifestBytes), MaxManifestBytes)
	}

	parentDir := filepath.Dir(bundlePath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(parentDir, ".sdlc-sync-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName)
		}
	}()

	hasher := sha256.New()
	mw := io.MultiWriter(tmp, hasher)
	encW, err := NewEncryptWriter(mw, password, params)
	if err != nil {
		_ = tmp.Close()
		return "", err
	}
	gzW := gzip.NewWriter(encW)
	tarW := tar.NewWriter(gzW)

	if err := tarW.WriteHeader(&tar.Header{
		Name:     ManifestArchivePath,
		Mode:     0600,
		Size:     int64(len(manifestBytes)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if _, err := tarW.Write(manifestBytes); err != nil {
		_ = tmp.Close()
		return "", err
	}

	bw := &BundleWriter{
		tw:   tarW,
		seen: map[string]bool{ManifestArchivePath: true},
	}
	if writePayloads != nil {
		if err := writePayloads(bw); err != nil {
			_ = tmp.Close()
			return "", err
		}
	}

	if err := tarW.Close(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := gzW.Close(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := encW.Close(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0600); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, bundlePath); err != nil {
		return "", err
	}
	removeTmp = false
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

type BundleEntry struct {
	ArchivePath string
	Size        int64
	Mode        int64
	Reader      io.Reader
}

type BundleReader struct {
	Manifest       Manifest
	file           *os.File
	decReader      io.Reader
	plainReader    *bufio.Reader
	gzReader       *gzip.Reader
	tarReader      *tar.Reader
	seen           map[string]bool
	eofReached     bool
	verifiedEOF    bool
	closed         bool
	maxEntryBytes  int64
	maxTotalBytes  int64
	maxEntries     int
	totalBytesRead int64
	entryCount     int
}

func OpenBundle(bundlePath string, password []byte) (*BundleReader, error) {
	f, err := os.Open(bundlePath)
	if err != nil {
		return nil, err
	}
	decR, _, err := NewDecryptReader(f, password)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	plainR := bufio.NewReader(decR)
	gzR, err := gzip.NewReader(plainR)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	gzR.Multistream(false)
	tarR := tar.NewReader(gzR)

	hdr, err := tarR.Next()
	if err != nil {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("reading bundle manifest header: %w", err)
	}
	if hdr.Typeflag != tar.TypeReg || hdr.Name != ManifestArchivePath {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("first bundle entry must be regular file %q, got %q (type %q)", ManifestArchivePath, hdr.Name, hdr.Typeflag)
	}
	if hdr.Size < 0 || hdr.Size > MaxManifestBytes {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("manifest entry size %d exceeds limit %d", hdr.Size, MaxManifestBytes)
	}
	manifestBytes, err := io.ReadAll(io.LimitReader(tarR, MaxManifestBytes+1))
	if err != nil {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("reading bundle manifest: %w", err)
	}
	if int64(len(manifestBytes)) > MaxManifestBytes {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("manifest exceeds limit %d", MaxManifestBytes)
	}
	var mf Manifest
	if err := json.Unmarshal(manifestBytes, &mf); err != nil {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("parsing bundle manifest: %w", err)
	}
	if mf.Version != ManifestVersion {
		_ = gzR.Close()
		_ = f.Close()
		return nil, fmt.Errorf("unsupported manifest version %d", mf.Version)
	}

	return &BundleReader{
		Manifest:       mf,
		file:           f,
		decReader:      decR,
		plainReader:    plainR,
		gzReader:       gzR,
		tarReader:      tarR,
		seen:           map[string]bool{ManifestArchivePath: true},
		maxEntryBytes:  DefaultMaxEntryBytes,
		maxTotalBytes:  DefaultMaxTotalBytes,
		maxEntries:     DefaultMaxEntryCount,
		totalBytesRead: hdr.Size,
		entryCount:     1,
	}, nil
}

func InspectBundle(bundlePath string, password []byte) (*Manifest, error) {
	br, err := OpenBundle(bundlePath, password)
	if err != nil {
		return nil, err
	}
	defer br.Close()
	mf := br.Manifest
	return &mf, nil
}

func (br *BundleReader) SetMaxEntryBytes(limit int64) {
	br.maxEntryBytes = limit
}

func (br *BundleReader) SetMaxTotalBytes(limit int64) {
	br.maxTotalBytes = limit
}

func (br *BundleReader) SetMaxEntries(limit int) {
	br.maxEntries = limit
}

func (br *BundleReader) maxBytesForEntry(archivePath string) int64 {
	switch archivePath {
	case "prism/full/data.db", "prism/full/prism-config.db":
		return MaxFullDBEntryBytes
	case "prism/portable/dump.json":
		return MaxPortableDumpBytes
	case "history/INDEX.md":
		if br.maxEntryBytes > 0 && br.maxEntryBytes < MaxManifestBytes {
			return br.maxEntryBytes
		}
		return MaxManifestBytes
	default:
		if strings.HasPrefix(archivePath, "history/") {
			if br.maxEntryBytes > 0 && br.maxEntryBytes < MaxTranscriptBytes {
				return br.maxEntryBytes
			}
			return MaxTranscriptBytes
		}
		return br.maxEntryBytes
	}
}

func (br *BundleReader) Next() (*BundleEntry, error) {
	if br.eofReached {
		return nil, io.EOF
	}
	hdr, err := br.tarReader.Next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			br.eofReached = true
			return nil, io.EOF
		}
		return nil, err
	}
	if hdr.Typeflag != tar.TypeReg {
		return nil, fmt.Errorf("unsupported non-regular tar entry %q (type %q)", hdr.Name, hdr.Typeflag)
	}
	if err := ValidateArchivePath(hdr.Name); err != nil {
		return nil, err
	}
	if br.seen[hdr.Name] {
		return nil, fmt.Errorf("duplicate archive entry %q", hdr.Name)
	}
	br.seen[hdr.Name] = true
	br.entryCount++
	if br.maxEntries > 0 && br.entryCount > br.maxEntries {
		return nil, fmt.Errorf("archive entry count %d exceeds maximum %d", br.entryCount, br.maxEntries)
	}
	if hdr.Size < 0 {
		return nil, fmt.Errorf("negative entry size for %q", hdr.Name)
	}
	entryLimit := br.maxBytesForEntry(hdr.Name)
	if entryLimit > 0 && hdr.Size > entryLimit {
		return nil, fmt.Errorf("entry %q size %d exceeds maximum %d", hdr.Name, hdr.Size, entryLimit)
	}
	if br.maxTotalBytes > 0 && hdr.Size > br.maxTotalBytes-br.totalBytesRead {
		return nil, fmt.Errorf("archive total size exceeds maximum %d", br.maxTotalBytes)
	}
	br.totalBytesRead += hdr.Size
	return &BundleEntry{
		ArchivePath: hdr.Name,
		Size:        hdr.Size,
		Mode:        hdr.Mode,
		Reader:      br.tarReader,
	}, nil
}

func (br *BundleReader) VerifyEOF() error {
	if br.verifiedEOF {
		return nil
	}
	for !br.eofReached {
		if _, err := br.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		if _, err := io.Copy(io.Discard, br.tarReader); err != nil {
			return err
		}
	}
	if _, err := io.CopyN(io.Discard, br.gzReader, maxVerifyEOFTrailingDrain+1); err == nil {
		return fmt.Errorf("%w: excess trailing decompressed data after tar EOF", ErrTrailingData)
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	if err := br.gzReader.Close(); err != nil {
		return err
	}
	var extra [1]byte
	n, err := io.ReadFull(br.plainReader, extra[:])
	if n > 0 {
		return fmt.Errorf("%w: unexpected trailing data after gzip member", ErrTrailingData)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	br.verifiedEOF = true
	return nil
}

func (br *BundleReader) Close() error {
	if br.closed {
		return nil
	}
	br.closed = true
	_ = br.gzReader.Close()
	return br.file.Close()
}
