package main

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	mrand "math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// emit: source discovery, blob/manifest emission and output
// writing. Split from main.go (mechanical move).

// ---------- source discovery ----------

type sourceFile struct {
	abs      string
	relSlash string // path relative to cwd, slash-separated
	display  string // "./" + relSlash
	content  []byte
}

func discover(cwd, inDirsRaw string, exts map[string]bool) []sourceFile {
	seen := map[string]bool{}
	var out []sourceFile
	for _, d := range strings.Split(inDirsRaw, ";") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		root := resolvePath(cwd, d)
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			if !exts[strings.ToLower(filepath.Ext(e.Name()))] {
				return nil
			}
			absClean := filepath.Clean(p)
			if seen[absClean] {
				return nil
			}
			seen[absClean] = true
			rel := relSlash(cwd, absClean)
			content, rerr := os.ReadFile(absClean)
			if rerr != nil {
				content = nil
			}
			out = append(out, sourceFile{abs: absClean, relSlash: rel, display: "./" + rel, content: content})
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].relSlash != out[j].relSlash {
			return out[i].relSlash < out[j].relSlash
		}
		return out[i].abs < out[j].abs
	})
	return out
}

func relSlash(cwd, abs string) string {
	rel, err := filepath.Rel(cwd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Base(abs) // outside cwd: basename fallback (documented limitation)
	}
	return filepath.ToSlash(rel)
}

var graphNameRe = regexp.MustCompile(`(?m)^[ \t]*graph[ \t]+([A-Za-z0-9_]+)`)
var stringLitRe = regexp.MustCompile(`"([^"\\]*)"`)

func graphName(sf sourceFile) string {
	if m := graphNameRe.FindSubmatch(sf.content); m != nil {
		return string(m[1])
	}
	base := filepath.Base(sf.relSlash)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// parseImports resolves import "..." lines relative to the importing file.
// Line comments (//) are stripped naively; block comments are not (limitation).
func parseImports(sf sourceFile) []string {
	dir := ""
	if i := strings.LastIndex(sf.relSlash, "/"); i >= 0 {
		dir = sf.relSlash[:i]
	}
	var out []string
	for _, line := range strings.Split(string(sf.content), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		t := strings.TrimLeft(line, " \t\r")
		if !strings.HasPrefix(t, "import") {
			continue
		}
		rest := t[len("import"):]
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != '"' {
			continue
		}
		q1 := strings.IndexByte(rest, '"')
		if q1 < 0 {
			continue
		}
		rel2 := rest[q1+1:]
		q2 := strings.IndexByte(rel2, '"')
		if q2 < 0 {
			continue
		}
		imp := rel2[:q2]
		cand := imp
		if dir != "" {
			cand = dir + "/" + imp
		}
		var parts []string
		for _, seg := range strings.Split(cand, "/") {
			if seg == "." || seg == "" {
				continue
			}
			if seg == ".." {
				if len(parts) > 0 {
					parts = parts[:len(parts)-1]
				}
				continue
			}
			parts = append(parts, seg)
		}
		if n := strings.Join(parts, "/"); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// ---------- blob naming ----------

// blobToken returns the StdEncoding base64 token for display ("./Assets/...")
// with a short alphanumeric prefix, chosen so the token contains no '/'
// (NTFS-unsafe). wrapper findBlobKind decodes it and anchors on "./".
// Falls back to '/'->'_' sanitisation if no candidate avoids '/' (see README).
func blobToken(display string) string {
	for n := 0; n < 512; n++ {
		prefix := fmt.Sprintf("FK%04d", n) + strings.Repeat("0", n%3)
		enc := base64.StdEncoding.EncodeToString([]byte(prefix + display))
		if !strings.Contains(enc, "/") {
			return enc
		}
	}
	return strings.ReplaceAll(base64.StdEncoding.EncodeToString([]byte("FK"+display)), "/", "_")
}

// ---------- blob builders ----------

// freshGenOffset returns a per-invocation random offset for unnamed
// logic-type IDs (>= 100000). The genuine compiler allocates these
// from a generation-local counter seeded by map iteration, so two
// compilations of the same source produce different numeric IDs —
// exactly the nondeterminism the wrapper's canonical oracle must
// survive. Each fake invocation is its own "generation".
func freshGenOffset() uint64 {
	var b [4]byte
	if _, err := crand.Read(b[:]); err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d-%d", os.Getpid(), len(os.Args))))
		return uint64(binary.BigEndian.Uint32(sum[:4])) % 700000
	}
	return uint64(binary.BigEndian.Uint32(b[:])) % 700000
}

func graphBlobEx(sf sourceFile, regID string, logicTypes int, genOffset uint64, rng *mrand.Rand, appendNamed int, renameAppend bool) []byte {
	sum := sha256.Sum256(sf.content)
	hashInt := uint64(binary.BigEndian.Uint32(sum[:4]))
	name := graphName(sf)
	caller := &Msg{V: map[int][]any{
		1: {sf.display + ":OnStart:1:1"},
		2: {name},
		3: {uint64(1014)}, // local-caller tag (REA GetIFuncCallerFuncTypeID); the genuine compiler never emits other bare constants here
		4: {&Msg{V: map[int][]any{7: {regID}}}},
		// No ParamTypes/ReturnType fields: absent is the genuine shape for
		// a caller with no resolvable signature in the fake symbol, and
		// the generation validator must not be fed invented type IDs.
	}}
	rule := &Msg{V: map[int][]any{
		1: {uint64(1)},
		2: {caller},
	}}
	// VarDef ID must NOT embed the content hash: wrapper interface-set
	// pairing keys variables by ID, and stub/iso sources differ textually
	// from the prev generation. Content sensitivity lives in the value.
	varDef := &Msg{V: map[int][]any{
		1: {"fakevar_regID"},
		2: {"regID"},
		3: {uint64(5)},
		4: {&Msg{V: map[int][]any{5: {hashInt}, 7: {regID}}}},
	}}
	varDefs := []any{varDef}
	// Unnamed logic types: VarDefs whose TypeID (>= 100000) has no
	// TypeMap entry — the wrapper canon renders them "#<id>", and
	// the per-invocation genOffset makes those numbers differ
	// across stub/iso generations like the genuine compiler.
	for i := 0; i < logicTypes; i++ {
		logicID := uint64(100000) + genOffset + uint64(i)
		varDefs = append(varDefs, &Msg{V: map[int][]any{
			1: {fmt.Sprintf("logicvar_%d", i)},
			2: {fmt.Sprintf("logic%d", i)},
			3: {logicID},
		}})
	}
	// Appended members with a stable named type (TypeID 5): the M2
	// staging stand-in for "new variable of an existing named type".
	for i := 0; i < appendNamed; i++ {
		name := fmt.Sprintf("appended%d", i)
		if renameAppend {
			name = fmt.Sprintf("renamed%d", i)
		}
		varDefs = append(varDefs, &Msg{V: map[int][]any{
			1: {fmt.Sprintf("appendvar_%d", i)},
			2: {name},
			3: {uint64(5)},
		}})
	}
	if rng != nil && len(varDefs) > 1 {
		rng.Shuffle(len(varDefs), func(a, b int) { varDefs[a], varDefs[b] = varDefs[b], varDefs[a] })
	}
	graph := &Msg{V: map[int][]any{
		1: {sf.display},
		2: {rule},
		3: varDefs,
		5: {name},
	}}
	return wrapBlob(encodeMsg(graph, "Graph"))
}

func assemblyBlob(originalPath, regID string) []byte {
	ugcComp := &Msg{V: map[int][]any{
		1: {uint64(0)},
		2: {[]uint64{5}},
		3: {[]uint64{5}},
		4: {uint64(100001)},
		5: {"FakeComp"},
	}}
	// No named TypeMap entry for ID 5: wrapper walkVV derives an enum
	// space name from TypeByID[VarDef.TypeID]; a named entry here would
	// create a bogus enum space (fallback-enum-missing) for int values.
	typeProp := &Msg{V: map[int][]any{
		1: {uint64(100008)},
		2: {uint64(5)},
		3: {&Msg{V: map[int][]any{7: {regID}}}},
		5: {"Arg0"},
	}}
	typeComp := &Msg{V: map[int][]any{
		1: {uint64(100001)},
		2: {[]uint64{100008}},
	}}
	typeTree := &Msg{V: map[int][]any{
		1: {ugcComp},
		2: {typeProp},
		3: {typeComp},
	}}
	enumItem := func(name string, val uint64) *Msg {
		return &Msg{V: map[int][]any{
			1: {name},
			2: {&Msg{V: map[int][]any{5: {val}}}},
		}}
	}
	enumType := &Msg{V: map[int][]any{
		1: {uint64(100002)},
		2: {uint64(5)},
		3: {enumItem("FakeZero", 0), enumItem("FakeOne", 1)},
		4: {"FakeEnum"},
	}}
	event := &Msg{V: map[int][]any{
		1: {uint64(100003)},
		2: {"OnFake"},
		3: {[]uint64{5}},
		5: {"arg0"},
	}}
	api := &Msg{V: map[int][]any{
		2: {uint64(100004)},
		3: {"FakeAPI"},
		5: {uint64(5)},
	}}
	asm := &Msg{V: map[int][]any{
		1: {typeTree},
		2: {enumType},
		3: {event},
		4: {api},
		5: {originalPath},
	}}
	return wrapBlob(encodeMsg(asm, "Assembly"))
}

// ---------- warnings ----------

// emitWarnings prints preview-state warnings to stdout. Token forms:
// "<match>[=<label>]" where match is a rel path, display path, basename or
// substring matched against sources. Without "=", label is the graph name
// for file matches, or the token itself when nothing matches.
func emitWarnings(cfg fakeConfig, sources []sourceFile) {
	for _, tok := range cfg.warnTokens {
		matchPart, label, hasEq := tok, "", false
		if i := strings.Index(tok, "="); i >= 0 {
			matchPart = strings.TrimSpace(tok[:i])
			label = strings.TrimSpace(tok[i+1:])
			hasEq = true
			if label == "" {
				label = matchPart
			}
		}
		var matched []sourceFile
		for _, sf := range sources {
			if matchPart == sf.relSlash || matchPart == sf.display ||
				matchPart == filepath.Base(sf.relSlash) || strings.Contains(sf.relSlash, matchPart) {
				matched = append(matched, sf)
			}
		}
		printWarn := func(lbl string) {
			fmt.Fprintf(os.Stdout, "Warning: The content of the preview state is not stable: %s, please use it with caution\n", lbl)
		}
		if len(matched) > 0 {
			for _, sf := range matched {
				lbl := label
				if !hasEq {
					lbl = graphName(sf)
				}
				printWarn(lbl)
			}
		} else if !hasEq {
			printWarn(tok)
		}
	}
}

// ---------- file helpers ----------

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

// clearCompiledIfOurs mirrors the wrapper guard: only clear a dir named
// "compiled" that already looks like compiler output.
func clearCompiledIfOurs(outAbs string) {
	if filepath.Base(outAbs) != "compiled" {
		return
	}
	if _, err := os.Stat(filepath.Join(outAbs, "ScriptManifest.json")); err != nil {
		return
	}
	entries, err := os.ReadDir(outAbs)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(outAbs, e.Name()))
	}
}

// ---------- main flow ----------
