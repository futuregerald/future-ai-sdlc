package syncbundle

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestIsLikelyText(t *testing.T) {
	if !IsLikelyText(nil) {
		t.Error("empty slice should be text")
	}
	if !IsLikelyText([]byte("hello world\n\t{\"path\":\"/Users/alice\"}\n")) {
		t.Error("plain JSON should be text")
	}
	if IsLikelyText([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}) {
		t.Error("PNG header with NUL should be binary")
	}
	if IsLikelyText([]byte{0xff, 0xfe, 0xfd}) {
		t.Error("invalid UTF-8 should be binary")
	}
	longUTF8 := append(bytes.Repeat([]byte("a"), 8190), []byte("🚀hello")...)
	if !IsLikelyText(longUTF8) {
		t.Error("valid UTF-8 split across 8192 sample boundary should be text")
	}
}

func TestNormalizeAndExpandHome_CrossOSRoundTrips(t *testing.T) {
	t.Run("macOS_to_Linux_JSON", func(t *testing.T) {
		src := []byte(`{"mcpServers":{"prism":{"args":["/Users/alice/.prism-mcp/bin/prism","--home","/Users/alice"]}}}`)
		norm, changed := NormalizeHome(src, "/Users/alice", "darwin")
		if !changed {
			t.Fatal("expected normalization change")
		}
		wantNorm := `{"mcpServers":{"prism":{"args":["{{HOME}}/.prism-mcp/bin/prism","--home","{{HOME}}"]}}}`
		if string(norm) != wantNorm {
			t.Fatalf("norm = %s, want %s", norm, wantNorm)
		}
		exp, expChanged := ExpandHome(norm, "/home/bob", "linux", true)
		if !expChanged {
			t.Fatal("expected expansion change")
		}
		if !json.Valid(exp) {
			t.Fatalf("expanded JSON invalid: %s", exp)
		}
		wantExp := `{"mcpServers":{"prism":{"args":["/home/bob/.prism-mcp/bin/prism","--home","/home/bob"]}}}`
		if string(exp) != wantExp {
			t.Fatalf("exp = %s, want %s", exp, wantExp)
		}
	})

	t.Run("macOS_to_Windows_JSON_and_nonJSON", func(t *testing.T) {
		srcJSON := []byte(`{"hook":"python \"/Users/alice/.gemini/config/hooks/breaker.py\"","dir":"/Users/alice/.gemini"}`)
		norm, changed := NormalizeHome(srcJSON, "/Users/alice", "darwin")
		if !changed {
			t.Fatal("expected normalization change")
		}
		expJSON, expChanged := ExpandHome(norm, `C:\Users\bob`, "windows", true)
		if !expChanged {
			t.Fatal("expected expansion change")
		}
		if !json.Valid(expJSON) {
			t.Fatalf("expanded Windows JSON invalid: %s", expJSON)
		}
		var parsed map[string]string
		if err := json.Unmarshal(expJSON, &parsed); err != nil {
			t.Fatalf("unmarshal expanded Windows JSON: %v", err)
		}
		wantHook := `python "C:\Users\bob\.gemini\config\hooks\breaker.py"`
		if parsed["hook"] != wantHook {
			t.Errorf("parsed hook = %q, want %q", parsed["hook"], wantHook)
		}
		if parsed["dir"] != `C:\Users\bob\.gemini` {
			t.Errorf("parsed dir = %q, want C:\\Users\\bob\\.gemini", parsed["dir"])
		}

		srcMD := []byte("Config lives at /Users/alice/.gemini/GEMINI.md and /Users/alice\n")
		normMD, _ := NormalizeHome(srcMD, "/Users/alice", "darwin")
		expMD, _ := ExpandHome(normMD, `C:\Users\bob`, "windows", false)
		wantMD := "Config lives at C:\\Users\\bob\\.gemini\\GEMINI.md and C:\\Users\\bob\n"
		if string(expMD) != wantMD {
			t.Errorf("expMD = %q, want %q", string(expMD), wantMD)
		}
	})

	t.Run("Windows_variants_to_macOS", func(t *testing.T) {
		srcJSON := []byte(`{"escaped":"C:\\Users\\alice\\.gemini\\settings.json","fwd":"C:/Users/alice/.gemini/hooks/run.py","lower":"c:\\Users\\alice\\.claude"}`)
		norm, changed := NormalizeHome(srcJSON, `C:\Users\alice`, "windows")
		if !changed {
			t.Fatal("expected Windows normalization change")
		}
		if strings.Contains(string(norm), "alice") {
			t.Fatalf("expected all Windows home variants normalized, got: %s", norm)
		}
		expJSON, expChanged := ExpandHome(norm, "/Users/bob", "darwin", true)
		if !expChanged {
			t.Fatal("expected macOS expansion change")
		}
		if !json.Valid(expJSON) {
			t.Fatalf("expanded macOS JSON invalid: %s", expJSON)
		}
		var parsed map[string]string
		if err := json.Unmarshal(expJSON, &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed["escaped"] != "/Users/bob/.gemini/settings.json" {
			t.Errorf("escaped = %q", parsed["escaped"])
		}
		if parsed["fwd"] != "/Users/bob/.gemini/hooks/run.py" {
			t.Errorf("fwd = %q", parsed["fwd"])
		}
		if parsed["lower"] != "/Users/bob/.claude" {
			t.Errorf("lower = %q", parsed["lower"])
		}

		srcPlain := []byte(`path=C:\Users\alice\.gemini\GEMINI.md` + "\n")
		normPlain, ok := NormalizeHome(srcPlain, `C:\Users\alice`, "windows")
		if !ok || string(normPlain) != "path={{HOME}}\\.gemini\\GEMINI.md\n" {
			t.Fatalf("normPlain = %q (ok=%v)", string(normPlain), ok)
		}
		expPlain, ok := ExpandHome(normPlain, "/Users/bob", "darwin", false)
		if !ok || string(expPlain) != "path=/Users/bob/.gemini/GEMINI.md\n" {
			t.Fatalf("expPlain = %q (ok=%v)", string(expPlain), ok)
		}
	})

	t.Run("prefix_username_boundary", func(t *testing.T) {
		src := []byte(`{"other":"/Users/alice/.gemini","self":"/Users/al/.gemini","exact":"/Users/al"}`)
		norm, changed := NormalizeHome(src, "/Users/al", "darwin")
		if !changed {
			t.Fatal("expected change for /Users/al")
		}
		want := `{"other":"/Users/alice/.gemini","self":"{{HOME}}/.gemini","exact":"{{HOME}}"}`
		if string(norm) != want {
			t.Fatalf("norm = %s, want %s", norm, want)
		}

		winSrc := []byte(`{"other":"C:\\Users\\alice\\.gemini","self":"C:\\Users\\al\\.gemini"}`)
		winNorm, winChanged := NormalizeHome(winSrc, `C:\Users\al`, "windows")
		if !winChanged {
			t.Fatal("expected change for C:\\Users\\al")
		}
		wantWin := `{"other":"C:\\Users\\alice\\.gemini","self":"{{HOME}}\\.gemini"}`
		if string(winNorm) != wantWin {
			t.Fatalf("winNorm = %s, want %s", winNorm, wantWin)
		}
	})

	t.Run("rejects_root_and_empty_home_and_binary", func(t *testing.T) {
		text := []byte("/etc/hosts C:\\Windows\\System32")
		for _, badHome := range []string{"", "/", `\\`, `\`, `C:\`, `C:/`} {
			got, changed := NormalizeHome(text, badHome, "darwin")
			if changed || !bytes.Equal(got, text) {
				t.Errorf("NormalizeHome with root/empty home %q modified data: changed=%v", badHome, changed)
			}
		}
		bin := []byte{0x00, 0x01, '/', 'U', 's', 'e', 'r', 's', '/', 'a', 'l', 'i', 'c', 'e'}
		gotBin, changed := NormalizeHome(bin, "/Users/alice", "darwin")
		if changed || !bytes.Equal(gotBin, bin) {
			t.Errorf("NormalizeHome modified binary data")
		}
		binPlaceholder := []byte{0x00, '{', '{', 'H', 'O', 'M', 'E', '}', '}'}
		gotExpBin, expChanged := ExpandHome(binPlaceholder, "/Users/bob", "darwin", false)
		if expChanged || !bytes.Equal(gotExpBin, binPlaceholder) {
			t.Errorf("ExpandHome modified binary data")
		}
	})

	t.Run("leading_boundary_preserves_urls_and_volume_paths", func(t *testing.T) {
		src := []byte(`{"url":"https://example.com/Users/alice/x","vol":"/Volumes/Backup/Users/alice/x","ok":"/Users/alice/x","env":"HOME=/Users/alice/y"}`)
		norm, changed := NormalizeHome(src, "/Users/alice", "darwin")
		if !changed {
			t.Fatal("expected change for standalone /Users/alice paths")
		}
		want := `{"url":"https://example.com/Users/alice/x","vol":"/Volumes/Backup/Users/alice/x","ok":"{{HOME}}/x","env":"HOME={{HOME}}/y"}`
		if string(norm) != want {
			t.Fatalf("norm = %s, want %s", norm, want)
		}
	})
}
