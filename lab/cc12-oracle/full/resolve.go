package main

// Phase 1 resolver spike (feasibility gate for rewriting the compiler
// backend without vendor source).
//
// Question it answers with evidence: given the reconstructed parser
// trees plus the vendor builtin .fcc files, how many identifier
// occurrences in real PVZ sources can be resolved to a concrete
// declaration (project decl / builtin decl / local), and what do the
// unresolved ones look like (grouped by name and syntactic context)?
//
// Resolution is deliberately naive-scope: imports map alias->file,
// unqualified names search own file, then imported files, then
// builtin packages by basename, then locals/params of the enclosing
// function, then same-graph/store member names by bare name. It does
// NOT do type inference or overload disambiguation proof; matches by
// name only. Unresolved groups are the deliverable: a small number of
// explainable groups means "proceed", a long tail of unrelated names
// means "stop".

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/antlr/antlr4/runtime/Go/antlr"

	gen "craftland/lab/cc12-oracle/full/gen"
	lex "craftland/lab/cc12-oracle/full/lexer"
)

// ---- positioned tokens (resolve phase needs order; gnode keeps only
// rule structure, token index comes from a parallel flat stream) ----

type tokInfo struct {
	Text string
	Type int
	Pos  int // index into channel-0 stream
	Line int
}

func parsePositioned(src string) (*gnode, []tokInfo, int) {
	lexer := lex.NewFCGLexer(antlr.NewInputStream(src))
	stream := antlr.NewCommonTokenStream(lexer, 0)
	parser := gen.NewFCGParser(stream)
	el := &errListener{}
	parser.RemoveErrorListeners()
	parser.AddErrorListener(el)
	lexErrs := &errListener{}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(lexErrs)
	tree := parser.SourceFile()
	root := dumpTree(tree)
	// assign positions in channel-0 order matching allChan0 traversal
	pos := 0
	var toks []tokInfo
	var assign func(n *gnode)
	assign = func(n *gnode) {
		if n == nil {
			return
		}
		if n.Rule == "" {
			if n.Channel == 0 {
				toks = append(toks, tokInfo{Text: n.Tok, Type: n.TokType, Pos: pos})
				pos++
			}
			return
		}
		for _, c := range n.Children {
			assign(c)
		}
	}
	assign(root)
	// store position back by pointer identity via TokPos side table
	tokPos = map[*gnode]int{}
	var fill func(n *gnode)
	p := 0
	fill = func(n *gnode) {
		if n == nil {
			return
		}
		if n.Rule == "" {
			if n.Channel == 0 {
				tokPos[n] = p
				p++
			}
			return
		}
		for _, c := range n.Children {
			fill(c)
		}
	}
	fill(root)
	return root, toks, len(el.msgs) + len(lexErrs.msgs)
}

var tokPos map[*gnode]int

func posOf(t *gnode) int {
	if v, ok := tokPos[t]; ok {
		return v
	}
	return -1
}

// ---- declaration universe ----

type declInfo struct {
	Name   string // simple name
	Kind   string // graph|component|type|enum|tuple|alias|funcpoint|func|event
	File   string
	Origin string // project|builtin
}

type universe struct {
	byFileImports map[string]map[string]string // file -> alias -> fileKey
	declsByName   map[string][]declInfo
	declsByFile   map[string][]declInfo        // fileKey -> decls
	memberIndex   map[string]map[string]string // declName -> memberName -> memberKind
	fileKeys      map[string]string            // normalized slash path -> key
	parseErrFiles int
}

func fileKeyOf(p string) string { return filepath.ToSlash(p) }

func buildUniverse(projectRoot, builtinDir string) (*universe, error) {
	u := &universe{
		byFileImports: map[string]map[string]string{},
		declsByName:   map[string][]declInfo{},
		declsByFile:   map[string][]declInfo{},
		memberIndex:   map[string]map[string]string{},
		fileKeys:      map[string]string{},
	}
	addDir := func(dir, origin string) error {
		return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			ext := filepath.Ext(p)
			if ext != ".fcg" && ext != ".fcc" && ext != ".fcgt" {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			key := origin + ":" + fileKeyOf(p)
			if origin == "builtin" {
				key = "builtin:" + filepath.Base(p)
			}
			u.fileKeys[fileKeyOf(p)] = key
			fi := indexFile(key, string(data))
			if fi.ParseErrs > 0 {
				u.parseErrFiles++
			}
			impMap := map[string]string{}
			for _, im := range fi.Imports {
				impMap[im.Alias] = im.Target
			}
			u.byFileImports[key] = impMap
			for _, d := range fi.Decls {
				di := declInfo{Name: d.Name, Kind: d.Kind, File: key, Origin: origin}
				u.declsByName[d.Name] = append(u.declsByName[d.Name], di)
				u.declsByFile[key] = append(u.declsByFile[key], di)
				if u.memberIndex[d.Name] == nil {
					u.memberIndex[d.Name] = map[string]string{}
				}
				for _, m := range d.Members {
					u.memberIndex[d.Name][m.Name] = m.Kind
				}
			}
			return nil
		})
	}
	if err := addDir(projectRoot, "project"); err != nil {
		return nil, err
	}
	if builtinDir != "" {
		if err := addDir(builtinDir, "builtin"); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (u *universe) resolveImport(fromFile, target string) string {
	// target may be a bare builtin name ("StdLibrary.fcc") or relative path
	base := pathBase(target)
	// relative resolution against fromFile dir (project keys are slash paths)
	fromSlash := strings.TrimPrefix(fromFile, "project:")
	joined := cleanSlash(pathDir(fromSlash) + "/" + target)
	if k, ok := u.fileKeys[joined]; ok {
		return k
	}
	// builtin by basename
	if k, ok := u.fileKeys[base]; ok && strings.HasPrefix(k, "builtin:") {
		return k
	}
	// project by basename (unique)
	found := ""
	for fk, k := range u.fileKeys {
		if pathBase(fk) == base {
			if found != "" {
				return ""
			}
			found = k
		}
	}
	return found
}

// ---- occurrence classification ----

type occurrence struct {
	File    string
	Pos     int
	Name    string
	Context string // type|call|value|member|decorator|decl
}

func collectOccurrences(key string, root *gnode) []occurrence {
	var out []occurrence
	var visit func(n *gnode, ctx string)
	visit = func(n *gnode, ctx string) {
		if n == nil {
			return
		}
		switch n.Rule {
		case "general_identifier_token":
			if ctx == "decorator" {
				return // decorator names are strings, not references
			}
			out = append(out, occurrence{File: key, Pos: posOf(firstTok(n)), Name: identOf(n), Context: ctx})
			return
		case "domainType", "type_":
			ctx = "type"
		case "decoratorCustomDecl":
			ctx = "decorator"
		}
		for _, c := range n.Children {
			visit(c, ctx)
		}
	}
	visit(root, "value")
	return out
}

func firstTok(n *gnode) *gnode {
	if n == nil {
		return nil
	}
	if n.Rule == "" {
		return n
	}
	for _, c := range n.Children {
		if t := firstTok(c); t != nil {
			return t
		}
	}
	return nil
}

// localsOf returns local/parameter names declared inside one funcDecl/eventDecl subtree
// (parameterDecl, parameterWithOutDecl, localVarDecl, forClause/rangeClause vars).
func localsOf(fn *gnode) map[string]bool {
	locals := map[string]bool{}
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n == nil {
			return
		}
		switch n.Rule {
		case "parameterDecl", "parameterWithOutDecl", "localVarDecl":
			if q := findChild(n, "qualifiedIdent"); q != nil {
				locals[identOf(q)] = true
			}
		case "forClause", "rangeClause":
			for _, q := range findChildren(n, "qualifiedIdent") {
				locals[identOf(q)] = true
			}
		case "anonFuncDecl":
			return // nested anon func has own scope; skipped in v1 spike
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(fn)
	return locals
}

// funcScopes maps token pos ranges of funcDecl/codeBlock subtrees to locals.
// Simpler: for each funcDecl subtree, record [startPos,endPos] span.
type funcScope struct {
	lo, hi  int
	locals  map[string]bool
	enclose string // enclosing decl name (graph/component) if known
}

func collectScopes(root *gnode) []funcScope {
	var scopes []funcScope
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n == nil {
			return
		}
		if n.Rule == "funcDecl" || n.Rule == "eventDecl" {
			toks := allChan0(n)
			if len(toks) > 0 {
				lo := posOf(toks[0])
				hi := posOf(toks[len(toks)-1])
				scopes = append(scopes, funcScope{lo: lo, hi: hi, locals: localsOf(n)})
			}
			return // do not descend for nested scopes in v1
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return scopes
}

func scopeFor(scopes []funcScope, pos int) *funcScope {
	for i := range scopes {
		if pos >= scopes[i].lo && pos <= scopes[i].hi {
			return &scopes[i]
		}
	}
	return nil
}

// ---- resolution ----

type resolveStats struct {
	Total        int
	Resolved     int
	ByOrigin     map[string]int
	Unresolved   map[string]*unresEntry
	ParseErrFile int
}

type unresEntry struct {
	Name    string
	Context string
	Count   int
	Files   map[string]bool
	Sample  string
}

var genericBuiltinTypes = map[string]bool{
	"List": true, "Map": true, "entity": true,
}

func (u *universe) resolveName(name, fromFile string, scopes []funcScope, pos int, ctx string) (string, bool) {
	// 0. import alias head (List.New, StdLibrary.X, ui<...>) resolves to the imported file
	if imps, ok := u.byFileImports[fromFile]; ok {
		if _, isAlias := imps[name]; isAlias {
			return "import-alias", true
		}
	}
	// 0b. generic builtin type constructors
	if genericBuiltinTypes[name] {
		return "builtin:generic", true
	}
	// 1. local / parameter
	if sc := scopeFor(scopes, pos); sc != nil && sc.locals[name] {
		return "local", true
	}
	// 1b. import alias (must win over a same-project decl of the same name:
	// `Lib.GetCount()` means the imported file, not a local Lib graph)
	if imps, ok := u.byFileImports[fromFile]; ok {
		if _, isAlias := imps[name]; isAlias {
			return "import-alias", true
		}
	}
	// 2. own file decls
	for _, d := range u.declsByFile[fromFile] {
		if d.Name == name {
			return d.Origin + ":" + d.Kind, true
		}
	}
	// 3. imported files (alias names are not decl names; imported decls by simple name)
	if imps, ok := u.byFileImports[fromFile]; ok {
		for alias, target := range imps {
			_ = alias
			fk := u.resolveImport(fromFile, target)
			if fk == "" {
				continue
			}
			for _, d := range u.declsByFile[fk] {
				if d.Name == name {
					return d.Origin + ":" + d.Kind, true
				}
			}
		}
	}
	// 4. builtin by simple name (any builtin file)
	for _, d := range u.declsByName[name] {
		if d.Origin == "builtin" {
			return "builtin:" + d.Kind, true
		}
	}
	// 5. project decl anywhere (same project, unqualified cross-file)
	for _, d := range u.declsByName[name] {
		if d.Origin == "project" {
			return "project:" + d.Kind, true
		}
	}
	// 6. member name anywhere (bare member access inside owner)
	for declName, members := range u.memberIndex {
		if kind, ok := members[name]; ok {
			return "member:" + declName + "." + kind, true
		}
	}
	return "", false
}

func runResolve(projectRoot, builtinDir string) {
	u, err := buildUniverse(projectRoot, builtinDir)
	if err != nil {
		panic(err)
	}
	stats := &resolveStats{
		ByOrigin:   map[string]int{},
		Unresolved: map[string]*unresEntry{},
	}
	// re-walk project files parsing positioned trees
	err = filepath.WalkDir(projectRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := filepath.Ext(p)
		if ext != ".fcg" && ext != ".fcc" && ext != ".fcgt" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		root, _, perr := parsePositioned(string(data))
		if perr > 0 {
			stats.ParseErrFile++
		}
		key := "project:" + fileKeyOf(p)
		scopes := collectScopes(root)
		for _, occ := range collectOccurrences(key, root) {
			stats.Total++
			origin, ok := u.resolveName(occ.Name, key, scopes, occ.Pos, occ.Context)
			if ok {
				stats.Resolved++
				stats.ByOrigin[origin]++
			} else {
				k := occ.Context + ":" + occ.Name
				e := stats.Unresolved[k]
				if e == nil {
					e = &unresEntry{Name: occ.Name, Context: occ.Context, Files: map[string]bool{}, Sample: key}
					stats.Unresolved[k] = e
				}
				e.Count++
				e.Files[key] = true
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	type row struct {
		Name    string `json:"name"`
		Context string `json:"context"`
		Count   int    `json:"count"`
		Files   int    `json:"files"`
	}
	var rows []row
	totUnres := 0
	for _, e := range stats.Unresolved {
		rows = append(rows, row{e.Name, e.Context, e.Count, len(e.Files)})
		totUnres += e.Count
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Count > rows[j].Count })
	report := map[string]any{
		"total":         stats.Total,
		"resolved":      stats.Resolved,
		"unresolved":    totUnres,
		"resolvedPct":   pct(stats.Resolved, stats.Total),
		"byOrigin":      stats.ByOrigin,
		"parseErrFiles": stats.ParseErrFile,
		"universeDecls": len(u.declsByName),
		"universeFiles": len(u.fileKeys),
		"topUnresolved": rows,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(report)
}

func pct(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) * 100 / float64(d)
}
