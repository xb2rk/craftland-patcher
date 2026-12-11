package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// stage: stub generation and stub staging for merge-serve — the FCG
// lexer/stubifier (stripComments, scanEnumTypes, safeWitness, makeStubGen)
// from fccompile-wrapper/stubgen.go (v1), plus stageAndCompileStub from
// fccompile-wrapper/stubshadow.go (v1). Ported per
// docs/audits/v2-wrapper-design.md section 1.1 (stub.go role);
// mechanically split out of stubserve.go, bodies v1-verbatim.
// makeStubGen's padding to original line positions is load-bearing
// (member IDs embed :line:col) and is preserved exactly. The real
// compiler path is an explicit parameter instead of v1's
// realExePath() re-resolution.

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

// makeStubGen ports the sig-ret-noinitpad stub generator: keeps imports,
// graph declaration and member signatures with synthesized bodies, drops
// variable initializers (except typeless vars whose type is inferred from
// the initializer), and pads blank lines so every member starts on its
// original source line (member IDs embed path:line:col).
func makeStubGen(text string, enumTypes map[string]bool) string {
	clean := stripComments(text)
	starts := []int{0}
	for i := 0; i < len(clean); i++ {
		if clean[i] == 10 {
			starts = append(starts, i+1)
		}
	}
	lineOf := func(pos int) int {
		return sort.Search(len(starts), func(i int) bool { return starts[i] > pos })
	}
	srcLines := strings.Split(clean, nlStr)
	var imports []string
	var importLines []int
	for idx, line := range srcLines {
		ln := idx + 1
		t := strings.TrimLeft(line, string([]byte{32, 9, 13}))
		isImp := strings.HasPrefix(t, "import") && (len(t) == 6 || !isWordByte(t[6]))
		if isImp {
			imports = append(imports, strings.TrimSpace(line))
			importLines = append(importLines, ln)
		} else if len(imports) > 0 && strings.TrimSpace(line) == "" {
			continue
		} else if len(imports) > 0 {
			break
		}
	}
	gname := ""
	gmStart := -1
	bracePos := -1
	for search := 0; search < len(clean); {
		idx := strings.Index(clean[search:], "graph")
		if idx < 0 {
			break
		}
		idx += search
		search = idx + 5
		if idx > 0 && isWordByte(clean[idx-1]) {
			continue
		}
		j := idx + 5
		if j >= len(clean) || !isSpaceByte(clean[j]) {
			continue
		}
		for j < len(clean) && isSpaceByte(clean[j]) {
			j++
		}
		ns := j
		for j < len(clean) && isWordByte(clean[j]) {
			j++
		}
		if j == ns {
			continue
		}
		name := clean[ns:j]
		for j < len(clean) && isSpaceByte(clean[j]) {
			j++
		}
		if j < len(clean) && clean[j] == '{' {
			gname = name
			gmStart = idx
			bracePos = j
			break
		}
	}
	if gmStart < 0 {
		return strings.Join(imports, nlStr) + nlStr
	}
	prefix := clean[:gmStart]
	attr := ""
	if ai := strings.Index(prefix, "[platform_"); ai >= 0 {
		if rel := strings.Index(prefix[ai:], "]"); rel >= 0 {
			inner := prefix[ai+1 : ai+rel]
			rest := strings.TrimPrefix(inner, "platform_")
			if rest != "" && isWordOnly(rest) {
				attr = prefix[ai : ai+rel+1]
			}
		}
	}
	isStatic := false
	trimmedRight := strings.TrimRight(prefix, string([]byte{32, 9, 13, 10, 11, 12}))
	if strings.HasSuffix(trimmedRight, "static") {
		before := len(trimmedRight) - 6
		isStatic = before == 0 || !isWordByte(trimmedRight[before-1])
	}
	bodyStart := bracePos
	bodyEnd := matchBraceAt(clean, bodyStart)
	var members []string
	var memberLines []int
	i := bodyStart + 1
	for i < bodyEnd {
		for i < bodyEnd && isSpaceByte(clean[i]) {
			i++
		}
		if i >= bodyEnd {
			break
		}
		if clean[i] == '}' {
			break
		}
		memberLine := lineOf(i)
		memberPrefix := ""
		for i < bodyEnd && clean[i] == '[' {
			j := strings.Index(clean[i:bodyEnd], "]")
			if j < 0 || i+j > bodyEnd {
				break
			}
			memberPrefix += clean[i:i+j+1] + " "
			i = i + j + 1
			for i < bodyEnd && isSpaceByte(clean[i]) {
				i++
			}
		}
		rest := clean[i:bodyEnd]
		isFunc := false
		p := 0
		if strings.HasPrefix(rest[p:], "async") {
			q := p + 5
			if q < len(rest) && isSpaceByte(rest[q]) {
				for q < len(rest) && isSpaceByte(rest[q]) {
					q++
				}
				if strings.HasPrefix(rest[q:], "func") {
					isFunc = true
				}
			}
		}
		if !isFunc {
			for _, kw := range []string{"func", "event"} {
				if strings.HasPrefix(rest[p:], kw) {
					after := p + len(kw)
					if after < len(rest) && isSpaceByte(rest[after]) {
						// require at least one space then a name then (
						r := after
						for r < len(rest) && isSpaceByte(rest[r]) {
							r++
						}
						ns := r
						for r < len(rest) && isWordByte(rest[r]) {
							r++
						}
						if r > ns {
							for r < len(rest) && isSpaceByte(rest[r]) {
								r++
							}
							if r < len(rest) && rest[r] == '(' {
								isFunc = true
							}
						}
					}
					break
				}
			}
		}
		if isFunc {
			j := i
			pdepth := 0
			sigEnd := -1
			for j < bodyEnd {
				c := clean[j]
				if c == '"' {
					j = skipStringAt(clean, j)
					continue
				}
				if c == '(' {
					pdepth++
				} else if c == ')' {
					pdepth--
				} else if c == '{' && pdepth == 0 {
					sigEnd = j
					break
				}
				j++
			}
			if sigEnd < 0 {
				break
			}
			sig := collapseWS(clean[i:sigEnd])
			bend := matchBraceAt(clean, sigEnd)
			isEvent := strings.HasPrefix(sig, "event")
			body := "{}"
			if !isEvent {
				rt := returnTypeOf(sig)
				var stmts []string
				for _, op := range parseOutParams(sig) {
					e := safeWitness(clean[sigEnd:bend+1], op[0])
					if e == "" {
						e = defaultExpr(op[1])
						if e == "nil" && enumTypes[op[1]] {
							e = "0 as " + op[1]
						}
					}
					if e != "" {
						stmts = append(stmts, op[0]+" = "+e)
					}
				}
				if rt != "" {
					returnExpr := defaultExpr(rt)
					if returnExpr == "nil" && enumTypes[rt] {
						returnExpr = "0 as " + rt
					}
					stmts = append(stmts, "return "+returnExpr)
				}
				if len(stmts) > 0 {
					var sb strings.Builder
					sb.WriteString("{ ")
					for _, s := range stmts {
						sb.WriteString(s + "; ")
					}
					sb.WriteString("}")
					body = sb.String()
				}
			}
			members = append(members, memberPrefix+sig+" "+body)
			memberLines = append(memberLines, memberLine)
			i = bend + 1
			continue
		}
		j := i
		bdepth, pdepth, kdepth := 0, 0, 0
		end := -1
		for j < bodyEnd {
			c := clean[j]
			if c == '"' {
				j = skipStringAt(clean, j)
				continue
			}
			if c == '{' {
				bdepth++
			} else if c == '}' {
				if bdepth == 0 {
					end = j
					break
				}
				bdepth--
			} else if c == '(' {
				pdepth++
			} else if c == ')' {
				pdepth--
			} else if c == '[' {
				kdepth++
			} else if c == ']' {
				kdepth--
			} else if c == 10 && bdepth == 0 && pdepth == 0 && kdepth == 0 {
				end = j
				break
			}
			j++
		}
		if end < 0 {
			end = bodyEnd
		}
		decl := strings.TrimSpace(clean[i:end])
		if decl != "" {
			eq := strings.Index(decl, "=")
			lhs := decl
			if eq >= 0 {
				lhs = strings.TrimSpace(decl[:eq])
			}
			collapsedLHS := collapseWS(lhs)
			if eq >= 0 && !strings.Contains(collapsedLHS, " ") {
				d := decl
				if strings.Contains(d, nlStr) {
					d = collapseWS(d)
				}
				members = append(members, memberPrefix+d)
			} else {
				members = append(members, memberPrefix+collapsedLHS)
			}
			memberLines = append(memberLines, memberLine)
		}
		if end < bodyEnd {
			i = end + 1
		} else {
			i = bodyEnd
		}
	}
	var lines []string
	place := func(text string, atLine int) {
		for atLine > 0 && len(lines)+1 < atLine {
			lines = append(lines, "")
		}
		lines = append(lines, text)
	}
	for idx, imp := range imports {
		place(imp, importLines[idx])
	}
	if attr != "" {
		place(attr, 0)
	}
	graphLine := "graph " + gname + " {"
	if isStatic {
		graphLine = "static " + graphLine
	}
	place(graphLine, 0)
	for idx, m := range members {
		place("  "+m, memberLines[idx])
	}
	place("}", 0)
	return strings.Join(lines, nlStr) + nlStr
}

// stubDirSeq makes stub staging dirs unique when parallel shard workers
// stage concurrently (paralleliso.go); UnixNano alone can collide.
var stubDirSeq uint64

// stageAndCompileStub stages an isolated compile where every dependency
// graph except the changed ones is replaced by a signature-only stub, then
// runs the real compiler. The caller owns stubDir cleanup. On compile
// failure the returned buffers hold compiler output and err is non-nil.
func stageAndCompileStub(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string) (string, string, []byte, []byte, float64, error) {
	ts := time.Now().UnixNano()
	seq := atomic.AddUint64(&stubDirSeq, 1)
	stubDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-stub-%d-%d-%d", os.Getppid(), ts, seq))
	enumTypes := scanEnumTypes([]string{filepath.Join(cwd, assetsDirName), egenAbs})
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		cleanRel := strings.TrimPrefix(rel, "./")
		src := filepath.Join(cwd, filepath.FromSlash(cleanRel))
		dst := filepath.Join(stubDir, filepath.FromSlash(cleanRel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		data, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		if changedGIDSet[gid] || !strings.HasSuffix(strings.ToLower(cleanRel), ".fcg") {
			_ = os.WriteFile(dst, data, 0o644)
		} else {
			_ = os.WriteFile(dst, []byte(makeStubGen(string(data), enumTypes)), 0o644)
		}
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(stubDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			dst := filepath.Join(stubDir, rel)
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			if data, err2 := os.ReadFile(p); err2 == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
		return nil
	})
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(stubDir, librariesDirName))
	if data, err := os.ReadFile(filepath.Join(cwd, fcConfigName)); err == nil {
		_ = os.WriteFile(filepath.Join(stubDir, fcConfigName), data, 0o644)
	}
	stubEgen := filepath.Join(stubDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(egenAbs, stubEgen)
	created := prepRoot(stubDir, stubEgen)
	defer cleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = stubDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := cmd.Run()
	sec := time.Since(t0).Seconds()
	stubCompiled := filepath.Join(stubDir, compiledDirName)
	if runErr != nil {
		return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, runErr
	}
	return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, nil
}
