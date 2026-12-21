package syncbundle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/futuregerald/future-ai-sdlc/internal/backup"
)

const (
	ConflictOverwrite = "overwrite"
	ConflictSkip      = "skip"
	ConflictMerge     = "merge"
)

func decodeJSONObject(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, errors.New("expected JSON object, got null")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("unexpected trailing tokens in JSON")
	}
	return obj, nil
}

func MergeJSONBytes(existing, incoming []byte) ([]byte, error) {
	existingObj, err := decodeJSONObject(existing)
	if err != nil {
		return nil, fmt.Errorf("parsing existing JSON object: %w", err)
	}
	incomingObj, err := decodeJSONObject(incoming)
	if err != nil {
		return nil, fmt.Errorf("parsing incoming JSON object: %w", err)
	}

	merged := make(map[string]any, len(existingObj)+len(incomingObj))
	for k, v := range existingObj {
		merged[k] = v
	}
	for k, v := range incomingObj {
		if k == "mcpServers" {
			existingServers, okExist := existingObj["mcpServers"].(map[string]any)
			incomingServers, okInc := v.(map[string]any)
			if okExist && okInc {
				mergedServers := make(map[string]any, len(existingServers)+len(incomingServers))
				for name, cfg := range existingServers {
					mergedServers[name] = cfg
				}
				for name, cfg := range incomingServers {
					mergedServers[name] = cfg
				}
				merged["mcpServers"] = mergedServers
				continue
			}
		}
		merged[k] = v
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(merged); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func WriteFileAtomic(targetPath string, data []byte, mode os.FileMode) error {
	return WriteStreamAtomic(targetPath, bytes.NewReader(data), mode)
}

func WriteStreamAtomic(targetPath string, r io.Reader, mode os.FileMode) error {
	if targetPath == "" {
		return errors.New("empty target path")
	}
	if err := backup.RejectSymlinkInChain(targetPath); err != nil {
		return err
	}
	if info, err := os.Lstat(targetPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write through symlink target %s", targetPath)
		}
		if info.IsDir() {
			return fmt.Errorf("refusing to overwrite directory %s", targetPath)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	if mode == 0 {
		mode = 0644
	}
	dirMode := os.FileMode(0755)
	if mode&0077 == 0 {
		dirMode = 0700
	}
	parentDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(parentDir, dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(parentDir, ".sdlc-atomic-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return err
	}
	removeTmp = false
	return nil
}
