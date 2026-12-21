package syncbundle

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMergeJSONBytes(t *testing.T) {
	existing := []byte(`{
  "localOnly": true,
  "theme": "light",
  "bigNum": 9007199254740993,
  "mcpServers": {
    "local-tool": {"command": "local-bin", "args": ["--flag"]},
    "shared": {"command": "old-stdio", "args": ["--old"], "env": {"FOO": "1"}}
  }
}`)
	incoming := []byte(`{
  "theme": "dark",
  "newKey": "added",
  "mcpServers": {
    "shared": {"url": "https://example.com/sse?a=1&b=2"},
    "remote-tool": {"command": "npx", "args": ["-y", "remote"]}
  }
}`)

	merged, err := MergeJSONBytes(existing, incoming)
	if err != nil {
		t.Fatalf("MergeJSONBytes error: %v", err)
	}
	if !strings.HasSuffix(string(merged), "\n") {
		t.Errorf("expected trailing newline in merged JSON")
	}
	if strings.Contains(string(merged), `\u0026`) {
		t.Errorf("expected unescaped & in URL, got: %s", merged)
	}

	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(merged))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("merged JSON invalid: %v\n%s", err, merged)
	}
	if doc["localOnly"] != true {
		t.Errorf("expected localOnly preserved, got %v", doc["localOnly"])
	}
	if doc["theme"] != "dark" {
		t.Errorf("expected incoming theme to win, got %v", doc["theme"])
	}
	if doc["newKey"] != "added" {
		t.Errorf("expected newKey added, got %v", doc["newKey"])
	}
	if num, ok := doc["bigNum"].(json.Number); !ok || num.String() != "9007199254740993" {
		t.Errorf("expected bigNum preserved exactly, got %#v", doc["bigNum"])
	}

	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("expected mcpServers object, got %T", doc["mcpServers"])
	}
	if _, ok := servers["local-tool"]; !ok {
		t.Errorf("expected local-tool preserved in mcpServers")
	}
	if _, ok := servers["remote-tool"]; !ok {
		t.Errorf("expected remote-tool added to mcpServers")
	}
	shared, ok := servers["shared"].(map[string]any)
	if !ok {
		t.Fatalf("expected shared server object")
	}
	if shared["url"] != "https://example.com/sse?a=1&b=2" {
		t.Errorf("unexpected shared url: %v", shared["url"])
	}
	if _, stale := shared["command"]; stale {
		t.Errorf("expected atomic server replacement without stale command key: %+v", shared)
	}
	if _, stale := shared["args"]; stale {
		t.Errorf("expected atomic server replacement without stale args key: %+v", shared)
	}
}

func TestMergeJSONBytes_InvalidInputs(t *testing.T) {
	validObj := []byte(`{"a":1}`)
	badInputs := [][]byte{
		[]byte(`{invalid`),
		[]byte(`null`),
		[]byte(`[1,2,3]`),
		[]byte(`"just a string"`),
		[]byte(`{"a":1} {"b":2}`),
	}
	for _, bad := range badInputs {
		if _, err := MergeJSONBytes(bad, validObj); err == nil {
			t.Errorf("expected error for invalid existing JSON %q", string(bad))
		}
		if _, err := MergeJSONBytes(validObj, bad); err == nil {
			t.Errorf("expected error for invalid incoming JSON %q", string(bad))
		}
	}
}

func TestWriteFileAtomicAndSymlinkRejection(t *testing.T) {
	tmp := t.TempDir()
	secretPath := filepath.Join(tmp, "private", "creds.json")

	if err := WriteFileAtomic(secretPath, []byte(`{"token":"v1"}`), 0644); err != nil {
		t.Fatalf("initial WriteFileAtomic error: %v", err)
	}
	if err := WriteFileAtomic(secretPath, []byte(`{"token":"v2"}`), 0600); err != nil {
		t.Fatalf("overwrite WriteFileAtomic error: %v", err)
	}
	got, err := os.ReadFile(secretPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"token":"v2"}` {
		t.Errorf("got %q, want v2", string(got))
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(secretPath)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0600 {
			t.Errorf("expected 0600 perms after overwrite, got %o", st.Mode().Perm())
		}
	}

	dirTarget := filepath.Join(tmp, "adir")
	if err := os.MkdirAll(dirTarget, 0755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(dirTarget, []byte("x"), 0644); err == nil {
		t.Errorf("expected WriteFileAtomic to reject directory target")
	}

	if runtime.GOOS != "windows" {
		outsideFile := filepath.Join(tmp, "outside.txt")
		if err := os.WriteFile(outsideFile, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		symFile := filepath.Join(tmp, "link.json")
		if err := os.Symlink(outsideFile, symFile); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomic(symFile, []byte("pwned"), 0600); err == nil {
			t.Errorf("expected WriteFileAtomic to reject symlink target")
		}
		kept, _ := os.ReadFile(outsideFile)
		if string(kept) != "keep" {
			t.Errorf("symlink target was modified: %q", string(kept))
		}

		realParent := filepath.Join(tmp, "real-parent")
		if err := os.MkdirAll(realParent, 0755); err != nil {
			t.Fatal(err)
		}
		symParent := filepath.Join(tmp, "sym-parent")
		if err := os.Symlink(realParent, symParent); err != nil {
			t.Fatal(err)
		}
		if err := WriteFileAtomic(filepath.Join(symParent, "sub", "file.json"), []byte("x"), 0600); err == nil {
			t.Errorf("expected WriteFileAtomic to reject symlinked parent")
		}
	}
}
