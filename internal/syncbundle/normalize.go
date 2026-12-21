package syncbundle

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const HomePlaceholder = "{{HOME}}"

func IsLikelyText(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	sample := data
	truncated := false
	if len(sample) > 8192 {
		sample = sample[:8192]
		truncated = true
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return false
	}
	checkUTF8 := sample
	if truncated {
		for cut := 0; cut < 3 && len(checkUTF8) > 0 && !utf8.Valid(checkUTF8); cut++ {
			checkUTF8 = checkUTF8[:len(checkUTF8)-1]
		}
	}
	if !utf8.Valid(checkUTF8) {
		return false
	}
	ctrlCount := 0
	for _, b := range sample {
		if b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f' && b != '\b' {
			ctrlCount++
		}
	}
	return ctrlCount*100 <= len(sample)
}

func isRootOrEmptyHome(home string) bool {
	trimmed := strings.TrimSpace(home)
	if trimmed == "" {
		return true
	}
	slashed := strings.ReplaceAll(trimmed, `\`, "/")
	stripped := strings.TrimRight(slashed, "/")
	if stripped == "" {
		return true
	}
	if len(stripped) == 2 && stripped[1] == ':' && ((stripped[0] >= 'A' && stripped[0] <= 'Z') || (stripped[0] >= 'a' && stripped[0] <= 'z')) {
		return true
	}
	return false
}

func isHomeBoundaryByte(b byte) bool {
	switch b {
	case '/', '\\', '"', '\'', ' ', '\t', '\n', '\r', ',', ':', ';', ')', ']', '}':
		return true
	default:
		return false
	}
}

func isHomeLeadingDisallowedByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '-'
}

func homeCandidates(sourceHome, sourceOS string) []string {
	clean := strings.TrimRight(sourceHome, `/\`)
	if clean == "" {
		return nil
	}
	isWin := sourceOS == "windows" || strings.Contains(clean, `\`) || (len(clean) >= 2 && clean[1] == ':')
	var raw []string
	if isWin {
		backslash := strings.ReplaceAll(clean, "/", `\`)
		escaped := strings.ReplaceAll(backslash, `\`, `\\`)
		fwdslash := strings.ReplaceAll(clean, `\`, "/")
		raw = append(raw, escaped, backslash, fwdslash)
		if len(backslash) >= 2 && backslash[1] == ':' && ((backslash[0] >= 'A' && backslash[0] <= 'Z') || (backslash[0] >= 'a' && backslash[0] <= 'z')) {
			altDrive := strings.ToLower(backslash[:1])
			if backslash[0] >= 'a' && backslash[0] <= 'z' {
				altDrive = strings.ToUpper(backslash[:1])
			}
			altBack := altDrive + backslash[1:]
			altEsc := strings.ReplaceAll(altBack, `\`, `\\`)
			altFwd := altDrive + fwdslash[1:]
			raw = append(raw, altEsc, altBack, altFwd)
		}
	} else {
		posix := strings.ReplaceAll(clean, `\`, "/")
		raw = append(raw, posix)
	}

	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		if c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func NormalizeHome(data []byte, sourceHome, sourceOS string) ([]byte, bool) {
	if len(data) == 0 || !IsLikelyText(data) || isRootOrEmptyHome(sourceHome) {
		return data, false
	}
	candidates := homeCandidates(sourceHome, sourceOS)
	if len(candidates) == 0 {
		return data, false
	}

	s := string(data)
	var out strings.Builder
	changed := false
	i := 0
	for i < len(s) {
		matched := ""
		if i == 0 || !isHomeLeadingDisallowedByte(s[i-1]) {
			for _, cand := range candidates {
				if len(s)-i >= len(cand) && s[i:i+len(cand)] == cand {
					end := i + len(cand)
					if end == len(s) || isHomeBoundaryByte(s[end]) {
						matched = cand
						break
					}
				}
			}
		}
		if matched != "" {
			if !changed {
				out.Grow(len(s))
				out.WriteString(s[:i])
				changed = true
			}
			out.WriteString(HomePlaceholder)
			i += len(matched)
			continue
		}
		if changed {
			out.WriteByte(s[i])
		}
		i++
	}
	if !changed {
		return data, false
	}
	return []byte(out.String()), true
}

func jsonEscapeString(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return s
	}
	return string(b[1 : len(b)-1])
}

func isExpandStopByte(b byte) bool {
	switch b {
	case '"', '\'', ' ', '\t', '\n', '\r', ',', ':', ';', ')', ']', '}':
		return true
	default:
		return false
	}
}

func ExpandHome(data []byte, targetHome, targetOS string, isJSON bool) ([]byte, bool) {
	if len(data) == 0 || !IsLikelyText(data) || targetHome == "" {
		return data, false
	}
	s := string(data)
	if !strings.Contains(s, HomePlaceholder) {
		return data, false
	}

	cleanTarget := strings.TrimRight(targetHome, `/\`)
	if cleanTarget == "" {
		cleanTarget = targetHome
	}
	if targetOS == "windows" {
		cleanTarget = strings.ReplaceAll(cleanTarget, "/", `\`)
	} else {
		cleanTarget = strings.ReplaceAll(cleanTarget, `\`, "/")
	}

	replacement := cleanTarget
	if isJSON {
		replacement = jsonEscapeString(cleanTarget)
	}

	sep := "/"
	if targetOS == "windows" {
		if isJSON {
			sep = `\\`
		} else {
			sep = `\`
		}
	}

	var out strings.Builder
	out.Grow(len(s) + 64)
	i := 0
	for i < len(s) {
		idx := strings.Index(s[i:], HomePlaceholder)
		if idx < 0 {
			out.WriteString(s[i:])
			break
		}
		out.WriteString(s[i : i+idx])
		out.WriteString(replacement)
		i += idx + len(HomePlaceholder)

		hasPathSuffix := false
		if i < len(s) {
			if s[i] == '/' {
				hasPathSuffix = true
			} else if isJSON && i+1 < len(s) && s[i] == '\\' && (s[i+1] == '\\' || s[i+1] == '/') {
				hasPathSuffix = true
			} else if !isJSON && s[i] == '\\' {
				hasPathSuffix = true
			}
		}
		if !hasPathSuffix {
			continue
		}

		for i < len(s) {
			b := s[i]
			if isExpandStopByte(b) {
				break
			}
			if isJSON {
				if b == '\\' {
					if i+1 >= len(s) {
						break
					}
					next := s[i+1]
					if next == '\\' || next == '/' {
						out.WriteString(sep)
						i += 2
						continue
					}
					break
				}
				if b == '/' {
					out.WriteString(sep)
					i++
					continue
				}
				out.WriteByte(b)
				i++
				continue
			}

			if b == '/' || b == '\\' {
				out.WriteString(sep)
				i++
				continue
			}
			out.WriteByte(b)
			i++
		}
	}
	return []byte(out.String()), true
}
