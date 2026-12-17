// CC12 full-grammar equivalence driver: parse corpus files with the
// reconstructed Go lexer+parser and compare canonical tree hashes
// against the JS oracle (treehash.js). Canonical form (must match
// the JS side exactly):
//
//	rule node:  R<ruleName>[child,child,...]
//	terminal:   T<tokenType>:<json-quoted text>
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/antlr/antlr4/runtime/Go/antlr"

	gen "craftland/lab/cc12-oracle/full/gen"
	lex "craftland/lab/cc12-oracle/full/lexer"
)

type errListener struct{ msgs []string }

func (e *errListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol any, line, col int, msg string, ex antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("%d:%d %s", line, col, msg))
}
func (e *errListener) ReportAmbiguity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, exact bool, ambigAlts *antlr.BitSet, configs antlr.ATNConfigSet) {
}
func (e *errListener) ReportAttemptingFullContext(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, conflictingAlts *antlr.BitSet, configs antlr.ATNConfigSet) {
}
func (e *errListener) ReportContextSensitivity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, prediction int, configs antlr.ATNConfigSet) {
}

func ruleName(t antlr.Tree) string {
	name := reflect.TypeOf(t).String()
	name = name[strings.LastIndex(name, ".")+1:]
	name = strings.TrimPrefix(name, "*")
	name = strings.TrimSuffix(name, "Context")
	if name == "" {
		return "?"
	}
	return strings.ToLower(name[:1]) + name[1:]
}

func canonical(sb *strings.Builder, t antlr.Tree) {
	if tn, ok := t.(antlr.TerminalNode); ok {
		sym := tn.GetSymbol()
		// Match JS JSON.stringify exactly (no HTML escaping of <>&).
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(sym.GetText())
		textJSON := bytes.TrimRight(buf.Bytes(), "\n")
		fmt.Fprintf(sb, "T%d:%s", sym.GetTokenType(), textJSON)
		return
	}
	rc, ok := t.(antlr.RuleContext)
	if !ok {
		fmt.Fprintf(sb, "U%s", reflect.TypeOf(t).String())
		return
	}
	fmt.Fprintf(sb, "R%s[", ruleName(t))
	for i := 0; i < rc.GetChildCount(); i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		canonical(sb, rc.GetChild(i))
	}
	sb.WriteString("]")
}

func main() {
	if s := os.Getenv("FULL_SNIPPET"); s != "" {
		lexer := lex.NewFCGLexer(antlr.NewInputStream(s))
		stream := antlr.NewCommonTokenStream(lexer, 0)
		parser := gen.NewFCGParser(stream)
		el := &errListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(el)
		tree := parser.SourceFile()
		var sb strings.Builder
		canonical(&sb, tree)
		fmt.Println("ERRS:", el.msgs)
		fmt.Println("TREE:", sb.String())
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "preview-pin":
			if len(os.Args) != 3 {
				os.Exit(2)
			}
			pin, err := previewSourcePin(os.Args[2])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(pin)
			return
		case "studio-preview-only":
			if len(os.Args) < 4 {
				os.Exit(2)
			}
			os.Exit(studioPreviewOnly(os.Args[2], os.Args[3:]))
		case "studio-preview":
			exe, err := os.Executable()
			if err != nil || len(os.Args) < 4 {
				os.Exit(2)
			}
			os.Exit(studioPreview(filepath.Dir(exe), os.Args[2], os.Args[3:]))
		case "index":
			runIndex(os.Args[2])
			return
		case "delta":
			runDeltaInvalidate(os.Args[2], os.Args[3], false)
			return
		case "invalidate":
			runDeltaInvalidate(os.Args[2], os.Args[3], true)
			return
		case "alloc":
			// alloc <projectRoot> <seed> [groundTruth.json]
			idx, err := indexProject(os.Args[2])
			if err != nil {
				panic(err)
			}
			var seed uint64
			fmt.Sscan(os.Args[3], &seed)
			res := allocate(idx, seed)
			if len(os.Args) > 4 {
				gt := readGroundTruth(os.Args[4])
				fmt.Println(compareAllocVsGroundTruth(res, gt.Types, gt.Props, gt.Events))
			} else {
				enc := json.NewEncoder(os.Stdout)
				enc.SetEscapeHTML(false)
				_ = enc.Encode(map[string]any{
					"seedEff": res.SeedEff, "types": len(res.Types),
					"props": len(res.Props), "events": len(res.Events),
					"order": res.Order,
				})
			}
			return
		case "emit":
			// emit <projectRoot> <BuiltinSymbol.json> <outDir> <seed>
			var seed uint64 = 100010
			if len(os.Args) > 5 {
				fmt.Sscan(os.Args[5], &seed)
			}
			runEmit(os.Args[2], os.Args[3], os.Args[4], seed)
			return
		case "emit-bundle":
			if len(os.Args) < 6 {
				fmt.Fprintln(os.Stderr, "usage: emit-bundle <assets> <stock compiler> <editorGen> <output> [--debug] [--parse-workers=N]")
				os.Exit(2)
			}
			options := flag.NewFlagSet("emit-bundle", flag.ExitOnError)
			debug := options.Bool("debug", false, "emit debug graphs")
			workers := options.Int("parse-workers", 1, "maximum number of source parser workers")
			_ = options.Parse(os.Args[6:])
			if options.NArg() != 0 || *workers < 1 {
				fmt.Fprintln(os.Stderr, "emit-bundle requires options only after output and a positive parse-worker count")
				os.Exit(2)
			}
			if err := runEmitBundleWithWorkers(os.Args[2], os.Args[3], os.Args[4], os.Args[5], *debug, *workers); err != nil {
				fmt.Fprintln(os.Stderr, err)
				if report, ok := err.(*previewDiagnostics); ok {
					report.write(os.Stderr, "")
				}
				os.Exit(1)
			}
			return
		case "emit-graph":
			var seed uint64 = 100010
			if len(os.Args) > 5 {
				fmt.Sscan(os.Args[5], &seed)
			}
			runEmitGraph(os.Args[2], os.Args[3], os.Args[4], seed)
			return
		case "resolve":
			builtin := ""
			if len(os.Args) > 3 {
				builtin = os.Args[3]
			}
			runResolve(os.Args[2], builtin)
			return
		case "parseerr":
			data, err := os.ReadFile(os.Args[2])
			if err != nil {
				panic(err)
			}
			lexer := lex.NewFCGLexer(antlr.NewInputStream(string(data)))
			stream := antlr.NewCommonTokenStream(lexer, 0)
			parser := gen.NewFCGParser(stream)
			el := &errListener{}
			parser.RemoveErrorListeners()
			parser.AddErrorListener(el)
			_ = parser.SourceFile()
			for _, m := range el.msgs {
				fmt.Println(m)
			}
			return
		}
	}
	root, oracleTSV := os.Args[1], os.Args[2]
	maxShow := 15
	if len(os.Args) > 3 {
		fmt.Sscan(os.Args[3], &maxShow)
	}
	oracle := map[string]string{}
	if data, err := os.ReadFile(oracleTSV); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			parts := strings.Split(line, "\t")
			if len(parts) == 3 {
				oracle[parts[0]] = parts[1] + "\t" + parts[2]
			}
		}
	}
	var files []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(p, ".fcg") || strings.HasSuffix(p, ".fcc") || strings.HasSuffix(p, ".fcgt")) {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	pass, fail, parseErrFiles := 0, 0, 0
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		srcBytes, _ := os.ReadFile(f)
		src := string(srcBytes)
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
		var sb strings.Builder
		canonical(&sb, tree)
		if outDir := os.Getenv("FULL_CANON_OUT"); outDir != "" {
			os.MkdirAll(outDir, 0o755)
			os.WriteFile(filepath.Join(outDir, filepath.Base(f)+".canon"), []byte(sb.String()), 0o644)
		}
		sum := sha256.Sum256([]byte(sb.String()))
		hash := hex.EncodeToString(sum[:])
		errCount := len(el.msgs) + len(lexErrs.msgs)
		if errCount > 0 {
			parseErrFiles++
		}
		want, ok := oracle[rel]
		wantHash, wantErrs := "", "?"
		if ok {
			parts := strings.SplitN(want, "\t", 2)
			wantHash, wantErrs = parts[0], parts[1]
		}
		if ok && wantHash == hash && wantErrs == fmt.Sprint(errCount) {
			pass++
		} else {
			fail++
			if fail <= maxShow {
				fmt.Printf("DIFF %s errGot=%d errWant=%s hashMatch=%v\n  firstErr: %s\n", rel, errCount, wantErrs, wantHash == hash, firstOr(el.msgs, lexErrs.msgs))
			}
		}
	}
	fmt.Printf("TOTAL files=%d pass=%d fail=%d filesWithParseErrors=%d\n", len(files), pass, fail, parseErrFiles)
}

func firstOr(a, b []string) string {
	if len(a) > 0 {
		return a[0]
	}
	if len(b) > 0 {
		return b[0]
	}
	return ""
}
