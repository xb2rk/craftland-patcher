package isocompile

import (
	"bytes"
	"craftland/internal/generation"
	"craftland/internal/store"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"craftland/internal/gen"
)

// stage: stub generation and stub staging for merge-serve — makeStubGen
// from wrapper/stubgen.go (v1), plus stageAndCompileStub from
// wrapper/stubshadow.go (v1). The pure FCG text parsers it relies on live
// in stage_parse.go. Ported per
// docs/history/audits/v2-wrapper-design.md section 1.1 (stub.go role);
// mechanically split out of stubserve.go, bodies v1-verbatim.
// makeStubGen's padding to original line positions is load-bearing
// (member IDs embed :line:col) and is preserved exactly. The real
// compiler path is an explicit parameter instead of v1's
// realExePath() re-resolution.

// makeStubGen ports the sig-ret-noinitpad stub generator: keeps imports,
// graph generation.Declaration and member signatures with synthesized bodies, drops
// variable initializers (except typeless vars whose type is inferred from
// the initializer), and pads blank lines so every member starts on its
// original source line (member IDs embed path:line:col).
func MakeStubGen(text string, enumTypes map[string]bool) string {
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
	imports, importLines := collectStubImports(srcLines)
	gname, gmStart, bracePos := findGraphDecl(clean)
	if gmStart < 0 {
		return strings.Join(imports, nlStr) + nlStr
	}
	attr, isStatic := stubGraphPrefix(clean, gmStart)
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
		member, memberLine, next, have := parseStubMember(clean, i, bodyEnd, lineOf, enumTypes)
		if have {
			members = append(members, member)
			memberLines = append(memberLines, memberLine)
		}
		i = next
	}
	return assembleStub(imports, importLines, attr, gname, isStatic, members, memberLines)
}

// Only generated stubs may lose imports. Keep line numbers and retain
// unaliased, package and contract imports even if they look unused.
func TrimStubImports(stub string) string {
	lines := strings.Split(stub, nlStr)
	// Test only the retained declarations. A filename often contains its
	// own alias, and the other imports cannot themselves use this alias.
	start := 0
	for start < len(lines) && (strings.TrimSpace(lines[start]) == "" || strings.HasPrefix(lines[start], "import ")) {
		start++
	}
	if start == 0 || start == len(lines) {
		return stub
	}
	body := strings.Join(lines[start:], nlStr)
	for i, line := range lines[:start] {
		if !strings.HasPrefix(line, "import ") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 4 || f[2] != "as" || !strings.HasPrefix(f[1], `"`) || !strings.HasSuffix(f[1], `.fcg"`) || !isWordOnly(f[3]) || f[3] == "_" {
			continue
		}
		if !strings.Contains(body, f[3]) {
			lines[i] = ""
		}
	}
	return strings.Join(lines, nlStr)
}

// stageAndCompileStub stages an isolated compile where every dependency
// graph except the changed ones is replaced by a signature-only stub, then
// runs the real compiler. The caller owns stubDir cleanup. On compile
// failure the returned buffers hold compiler output and err is non-nil.
// StageStubCompile stages an isolated stub compile (exported for the
// merge engine via Compiler.StageStub).
func StageStubCompile(c Compiler, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string, detail *generation.Detail) (string, string, []byte, []byte, float64, error) {
	stubDir, stageErr := os.MkdirTemp(cacheRoot, ".b-")
	if stageErr != nil {
		return "", "", nil, nil, 0, stageErr
	}
	enumTypes := scanEnumTypes([]string{filepath.Join(cwd, generation.AssetsDirName), egenAbs})
	slim := detail != nil && len(added) == 0 && len(changedGIDSet) > 0 && os.Getenv("FCC_STUB_SLIM") != "0"
	var queue []string
	paths := map[string]string{}
	for gid := range closure {
		if !slim || changedGIDSet[gid] {
			queue = append(queue, gid)
		}
		if slim {
			paths[g2p[gid]] = gid
		}
	}
	seen := map[string]bool{}
	for len(queue) > 0 {
		gid := queue[0]
		queue = queue[1:]
		if seen[gid] {
			continue
		}
		seen[gid] = true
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
		if !changedGIDSet[gid] && strings.HasSuffix(strings.ToLower(cleanRel), ".fcg") {
			stub := MakeStubGen(string(data), enumTypes)
			if slim {
				stub = TrimStubImports(stub)
			}
			data = []byte(stub)
		}
		if slim {
			queue = append(queue, generation.SourceImportGIDs(stripComments(string(data)), cleanRel, paths)...)
		}
		_ = os.WriteFile(dst, data, 0o644)
	}
	if slim {
		detail.SetExtra("stagedGraphs", len(seen))
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(stubDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, generation.AssetsDirName), func(p string, e os.DirEntry, err error) error {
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
	_ = store.CopyTreeDir(filepath.Join(cwd, generation.LibrariesDirName), filepath.Join(stubDir, generation.LibrariesDirName))
	if data, err := os.ReadFile(filepath.Join(cwd, generation.FCConfigName)); err == nil {
		_ = os.WriteFile(filepath.Join(stubDir, generation.FCConfigName), data, 0o644)
	}
	c.CopyTempFCConfig(cwd, stubDir)
	stubEgen := filepath.Join(stubDir, "Temp", "UGCLanguage", generation.EditorGenDirName)
	_ = store.CopyTreeDir(egenAbs, stubEgen)
	created := c.PrepRoot(stubDir, stubEgen)
	defer c.CleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = generation.DefaultBoundary
	}
	isoArgs := []string{"-i", generation.AssetsDirName, "-o", generation.CompiledDirName, "-e", "Temp/UGCLanguage/" + generation.EditorGenDirName, "-s", "Temp/UGCLanguage/" + generation.EditorGenDirName + "/" + generation.EditorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = stubDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := c.RunCompiler(cmd)
	sec := time.Since(t0).Seconds()
	stubCompiled := filepath.Join(stubDir, generation.CompiledDirName)
	if runErr != nil {
		return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, runErr
	}
	return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, nil
}

// collectStubImports gathers the leading import block (with original
// line numbers) from comment-stripped source lines.
func collectStubImports(srcLines []string) ([]string, []int) {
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
	return imports, importLines
}

// findGraphDecl locates `graph <name> {` in comment-stripped source,
// returning the graph name, the index of the "graph" keyword, and the
// index of the opening brace (-1s when absent).
func findGraphDecl(clean string) (string, int, int) {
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
	return gname, gmStart, bracePos
}

// stubGraphPrefix extracts the [platform_X] attribute and the static
// modifier from the text before the graph generation.Declaration.
func stubGraphPrefix(clean string, gmStart int) (string, bool) {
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
	return attr, isStatic
}

// assembleStub lays imports, the graph header, and members onto
// their original source lines (padding with blank lines), because
// member IDs embed path:line:col.
func assembleStub(imports []string, importLines []int, attr, gname string, isStatic bool, members []string, memberLines []int) string {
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

// parseStubMember parses one graph member (function signature with a
// synthesized body, or a variable generation.Declaration) starting at i.
// It returns the stub member text, its original line, and the index
// to continue scanning from. next == bodyEnd stops the caller loop.
func parseStubMember(clean string, i, bodyEnd int, lineOf func(int) int, enumTypes map[string]bool) (string, int, int, bool) {
	memberLine := lineOf(i)
	member := ""
	have := false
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
				j = gen.SkipStringAt(clean, j)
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
			return "", memberLine, bodyEnd, false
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
		member = memberPrefix + sig + " " + body
		return member, memberLine, bend + 1, true
	}
	j := i
	bdepth, pdepth, kdepth := 0, 0, 0
	end := -1
	for j < bodyEnd {
		c := clean[j]
		if c == '"' {
			j = gen.SkipStringAt(clean, j)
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
			member = memberPrefix + d
		} else {
			member = memberPrefix + collapsedLHS
		}
		have = true
	}
	nextI := bodyEnd
	if end < bodyEnd {
		nextI = end + 1
	}
	return member, memberLine, nextI, have
}
