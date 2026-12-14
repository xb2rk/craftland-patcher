package wrapper

import (
	"os"
	"path/filepath"
	"strings"
)

// stage_parse: pure FCG text parsers split out of stage.go (mechanical
// move; bodies v1-verbatim). Owns: byte classes, comment stripping,
// brace/paren matching, signature parsing, safe-witness extraction and
// enum scanning. No compiler execution and no file writes happen here
// (scanEnumTypes only reads); stub generation stays in stage.go.
// Tests: stage_parse_test.go.
//
// Frozen contract: stripComments/matchBraceAt preserve newline and
// line positions exactly - makeStubGen padding depends on it.

var nlStr = string(rune(10))

// isWordByte reports whether b can appear in an FCG identifier.
func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// isSpaceByte reports whether b is FCG whitespace (space, tab, CR or LF).
func isSpaceByte(b byte) bool {
	return b == ' ' || b == 9 || b == 13 || b == 10
}

// skipStringAt returns the index just past the string literal starting at i (len(text) if unterminated).
func skipStringAt(text string, i int) int {
	j := i + 1
	n := len(text)
	for j < n {
		if text[j] == 92 {
			j += 2
			continue
		}
		if text[j] == '"' {
			return j + 1
		}
		j++
	}
	return n
}

// stripComments removes // and /* */ comments while preserving string
// literals and newline positions (block comments become spaces except
// newlines, line comments become a single space).
func stripComments(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	i := 0
	n := len(text)
	for i < n {
		c := text[i]
		if c == '"' {
			j := skipStringAt(text, i)
			b.WriteString(text[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < n && text[i+1] == '/' {
			j := strings.IndexByte(text[i:], 10)
			end := n
			if j >= 0 {
				end = i + j
			}
			b.WriteByte(' ')
			i = end
			continue
		}
		if c == '/' && i+1 < n && text[i+1] == '*' {
			rel := strings.Index(text[i+2:], "*/")
			end := n
			if rel >= 0 {
				end = i + 2 + rel + 2
			}
			for k := i; k < end; k++ {
				if text[k] == 10 {
					b.WriteByte(10)
				} else {
					b.WriteByte(' ')
				}
			}
			i = end
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// matchBraceAt returns the index of the brace matching the opening brace at i, skipping string literals.
func matchBraceAt(text string, i int) int {
	depth := 0
	n := len(text)
	for i < n {
		c := text[i]
		if c == '"' {
			i = skipStringAt(text, i)
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return n - 1
}

// defaultExpr returns a synthesized default value expression for a stub of the given type.
func defaultExpr(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return ""
	}
	switch t {
	case "int":
		return "0"
	case "float":
		return "0.0"
	case "bool":
		return "false"
	case "string":
		return string([]byte{34, 34})
	case "object":
		return "nil"
	case "Vector3":
		return "Vector3{0.0, 0.0, 0.0}"
	case "Vector2":
		return "Vector2{0.0, 0.0}"
	case "Color":
		return "#FFFFFF"
	case "Quaternion":
		return "Quaternion{0.0, 0.0, 0.0, 1.0}"
	}
	if strings.HasPrefix(t, "List<") || strings.HasPrefix(t, "Map<") {
		return t + "{}"
	}
	if strings.HasPrefix(t, "entity<") {
		return "nil"
	}
	return "nil"
}

// splitParamsTop splits a parameter list on top-level commas, nesting-aware.
func splitParamsTop(params string) []string {
	var parts []string
	d := 0
	cur := strings.Builder{}
	for i := 0; i < len(params); i++ {
		ch := params[i]
		if ch == '<' || ch == '(' || ch == '[' || ch == '{' {
			d++
		} else if ch == '>' || ch == ')' || ch == ']' || ch == '}' {
			d--
		}
		if ch == ',' && d == 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		} else {
			cur.WriteByte(ch)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		parts = append(parts, cur.String())
	}
	return parts
}

// parenSpan returns the span of the first parenthesised group in sig.
func parenSpan(sig string) (int, int) {
	i := strings.Index(sig, "(")
	if i < 0 {
		return -1, -1
	}
	depth := 0
	for j := i; j < len(sig); j++ {
		if sig[j] == '(' {
			depth++
		} else if sig[j] == ')' {
			depth--
			if depth == 0 {
				return i, j
			}
		}
	}
	return i, len(sig)
}

// parseOutParams extracts (name, type) pairs of out-var parameters from a signature.
func parseOutParams(sig string) [][2]string {
	a, b := parenSpan(sig)
	if a < 0 {
		return nil
	}
	var outs [][2]string
	for _, p := range splitParamsTop(sig[a+1 : b]) {
		t := strings.TrimSpace(p)
		if !strings.HasPrefix(t, "out") {
			continue
		}
		i := 3
		if i >= len(t) || !isSpaceByte(t[i]) {
			continue
		}
		for i < len(t) && isSpaceByte(t[i]) {
			i++
		}
		if !strings.HasPrefix(t[i:], "var") {
			continue
		}
		i += 3
		if i >= len(t) || !isSpaceByte(t[i]) {
			continue
		}
		for i < len(t) && isSpaceByte(t[i]) {
			i++
		}
		ns := i
		for i < len(t) && isWordByte(t[i]) {
			i++
		}
		if i == ns {
			continue
		}
		name := t[ns:i]
		if i >= len(t) || !isSpaceByte(t[i]) {
			continue
		}
		for i < len(t) && isSpaceByte(t[i]) {
			i++
		}
		typ := strings.TrimSpace(t[i:])
		if typ == "" {
			continue
		}
		outs = append(outs, [2]string{name, typ})
	}
	return outs
}

// returnTypeOf returns the trimmed return-type text after the parameter list (empty if none).
func returnTypeOf(sig string) string {
	_, b := parenSpan(sig)
	if b < 0 {
		return ""
	}
	return strings.TrimSpace(sig[b+1:])
}

// scanEnumTypes collects enum type names declared in .fcc files under the given roots.
func scanEnumTypes(roots []string) map[string]bool {
	out := map[string]bool{}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") {
				return nil
			}
			data, err2 := os.ReadFile(p)
			if err2 != nil {
				return nil
			}
			text := string(data)
			for search := 0; ; {
				idx := strings.Index(text[search:], "enum")
				if idx < 0 {
					break
				}
				idx += search
				search = idx + 4
				if idx > 0 && isWordByte(text[idx-1]) {
					continue
				}
				j := idx + 4
				if j >= len(text) || !isSpaceByte(text[j]) {
					continue
				}
				for j < len(text) && isSpaceByte(text[j]) {
					j++
				}
				ns := j
				for j < len(text) && isWordByte(text[j]) {
					j++
				}
				if j > ns {
					out[text[ns:j]] = true
				}
			}
			return nil
		})
	}
	return out
}

// isDigitsOnly reports whether s is non-empty all-digits text.
func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isWordOnly reports whether s is a single identifier token.
func isWordOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isWordByte(s[i]) {
			return false
		}
	}
	return true
}

// safeWitness extracts a literal previously assigned to name in body when safely reusable in a stub.
func safeWitness(body, name string) string {
	pos := 0
	for {
		idx := strings.Index(body[pos:], name)
		if idx < 0 {
			return ""
		}
		p := pos + idx
		if p > 0 && (isWordByte(body[p-1]) || body[p-1] == '.') {
			pos = p + len(name)
			continue
		}
		j := p + len(name)
		for j < len(body) && isSpaceByte(body[j]) {
			j++
		}
		if j >= len(body) || body[j] != '=' {
			pos = p + len(name)
			continue
		}
		j++
		if j < len(body) && body[j] == '=' {
			pos = p + len(name)
			continue
		}
		for j < len(body) && isSpaceByte(body[j]) {
			j++
		}
		start := j
		for j < len(body) && body[j] != 10 && body[j] != ';' {
			j++
		}
		rhs := strings.TrimSpace(body[start:j])
		if rhs == "" {
			pos = p + len(name)
			continue
		}
		d := 0
		for i := 0; i < len(rhs); i++ {
			switch rhs[i] {
			case '{', '(', '[':
				d++
			case '}', ')', ']':
				d--
			}
		}
		if d != 0 {
			return ""
		}
		if rhs == "nil" || rhs == "true" || rhs == "false" {
			return rhs
		}
		num := rhs
		if strings.HasPrefix(num, "-") {
			num = num[1:]
		}
		if isDigitsOnly(num) {
			return rhs
		}
		if dot := strings.Index(num, "."); dot > 0 && isDigitsOnly(num[:dot]) && isDigitsOnly(num[dot+1:]) {
			return rhs
		}
		if len(rhs) >= 2 && rhs[0] == 34 && rhs[len(rhs)-1] == 34 && !strings.Contains(rhs[1:len(rhs)-1], string([]byte{34})) {
			return rhs
		}
		if dot := strings.Index(rhs, "."); dot > 0 && dot == len(rhs)-1 {
			// not a dotted pair
		} else if dot > 0 && strings.Count(rhs, ".") == 1 {
			left, right := rhs[:dot], rhs[dot+1:]
			if isWordOnly(left) && isWordOnly(right) {
				return rhs
			}
		}
		if strings.HasPrefix(rhs, "#") && isWordOnly(rhs[1:]) {
			return rhs
		}
		if bi := strings.Index(rhs, "{"); bi > 0 && strings.HasSuffix(rhs, "}") {
			prefix := rhs[:bi]
			okPref := true
			for i := 0; i < len(prefix); i++ {
				if !isWordByte(prefix[i]) && prefix[i] != '<' && prefix[i] != '>' {
					okPref = false
					break
				}
			}
			if okPref {
				return rhs
			}
			if isWordOnly(prefix) && !strings.Contains(rhs[bi+1:len(rhs)-1], "}") {
				return rhs
			}
		}
		return ""
	}
}

// collapseWS joins whitespace-separated fields with single spaces.
func collapseWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
