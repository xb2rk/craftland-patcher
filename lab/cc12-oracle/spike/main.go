// CC12 Phase-2 spike driver: parse each fixture expression with the
// regenerated Go parser (gen/) and compare the normalized operator
// shape against the JS oracle shape recorded in fixtures.json
// (extracted from the real ANTLR parser's tree over BigDecimal.fcg).
//
// Normalization mirrors extract-fixtures.js: non-expression subtrees
// collapse to ATOM(joined channel-0 token texts); expression nodes
// become {op,left,right} / {unary,arg} / {paren} / {seq}. This
// asserts operator precedence/associativity equivalence only —
// primary-form internals are deliberately below the assertion line.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/antlr/antlr4/runtime/Go/antlr"

	gen "cc12spike/gen"
	lex "cc12spike/lexer"
)

type fixture struct {
	Text  string          `json:"text"`
	Shape json.RawMessage `json:"shape"`
}

type gnode struct {
	Rule     string
	Tok      string
	TokType  int
	Channel  int
	Children []*gnode
}

func dumpTree(t antlr.Tree) *gnode {
	if tn, ok := t.(antlr.TerminalNode); ok {
		sym := tn.GetSymbol()
		return &gnode{Tok: sym.GetText(), TokType: sym.GetTokenType(), Channel: sym.GetChannel()}
	}
	rc, ok := t.(antlr.RuleContext)
	if !ok {
		return &gnode{Rule: reflect.TypeOf(t).String()}
	}
	name := reflect.TypeOf(t).String()
	name = name[strings.LastIndex(name, ".")+1:]
	name = strings.TrimPrefix(name, "*")
	name = strings.TrimSuffix(name, "Context")
	rule := strings.ToLower(name[:1]) + name[1:]
	n := &gnode{Rule: rule}
	for i := 0; i < rc.GetChildCount(); i++ {
		n.Children = append(n.Children, dumpTree(rc.GetChild(i)))
	}
	return n
}

func (n *gnode) tokensOf(out *[]*gnode) {
	if n.Tok != "" || n.Rule == "" {
		*out = append(*out, n)
		return
	}
	for _, c := range n.Children {
		c.tokensOf(out)
	}
}

func (n *gnode) atomText() string {
	var ts []*gnode
	n.tokensOf(&ts)
	parts := []string{}
	for _, t := range ts {
		if t.Channel == 0 {
			parts = append(parts, t.Tok)
		}
	}
	return strings.Join(parts, " ")
}

var binops = map[string]bool{
	"*": true, "/": true, "%": true, "+": true, "-": true, "&": true, "^": true,
	"|": true, "==": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true,
	"&&": true, "||": true, "as": true,
}

func isRule(n *gnode) bool { return n.Rule != "" }

func normalize(n *gnode) any {
	if !isRule(n) {
		return map[string]any{"tok": n.Tok}
	}
	if n.Rule != "expression" {
		return map[string]any{"atom": n.atomText()}
	}
	kids := n.Children
	if len(kids) >= 2 && !isRule(kids[0]) && isRule(kids[1]) {
		switch kids[0].Tok {
		case "!", "~", "+", "-":
			return map[string]any{"unary": kids[0].Tok, "arg": normalize(kids[1])}
		}
	}
	if len(kids) >= 3 && kids[0].Tok == "(" && kids[len(kids)-1].Tok == ")" {
		for _, k := range kids {
			if isRule(k) {
				return map[string]any{"paren": normalize(k)}
			}
		}
		return map[string]any{"paren": nil}
	}
	// index postfix is a rule node (vendor form: expression index)
	for i := 1; i < len(kids); i++ {
		k := kids[i]
		if isRule(k) && k.Rule == "index" {
			var right any = map[string]any{"atom": k.atomText()}
			for _, c := range k.Children {
				if isRule(c) {
					right = normalize(c)
					break
				}
			}
			return map[string]any{"op": "[", "left": normalize(kids[0]), "right": right}
		}
	}
	for i := 1; i < len(kids); i++ {
		k := kids[i]
		if !isRule(k) && k.Channel == 0 {
			op := k.Tok
			if binops[op] || op == "." || op == "(" || op == "[" || op == "<" {
				left := kids[0]
				rightKids := kids[i+1:]
				var right any
				if len(rightKids) == 1 && isRule(rightKids[0]) {
					right = normalize(rightKids[0])
				} else {
					parts := []string{}
					for _, c := range rightKids {
						if isRule(c) {
							parts = append(parts, c.atomText())
						} else {
							parts = append(parts, c.Tok)
						}
					}
					right = map[string]any{"atom": strings.Join(parts, " ")}
				}
				var lv any = map[string]any{"atom": left.atomText()}
				if isRule(left) {
					lv = normalize(left)
				}
				return map[string]any{"op": op, "left": lv, "right": right}
			}
		}
	}
	if len(kids) == 1 && isRule(kids[0]) {
		return normalize(kids[0])
	}
	seq := []any{}
	for _, c := range kids {
		if isRule(c) {
			seq = append(seq, normalize(c))
		} else {
			seq = append(seq, map[string]any{"tok": c.Tok})
		}
	}
	return map[string]any{"seq": seq}
}

type errListener struct{ msgs []string }

func (e *errListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol any, line, col int, msg string, ex antlr.RecognitionException) {
	e.msgs = append(e.msgs, msg)
}
func (e *errListener) ReportAmbiguity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, exact bool, ambigAlts *antlr.BitSet, configs antlr.ATNConfigSet) {
}
func (e *errListener) ReportAttemptingFullContext(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, conflictingAlts *antlr.BitSet, configs antlr.ATNConfigSet) {
}
func (e *errListener) ReportContextSensitivity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex, stopIndex int, prediction int, configs antlr.ATNConfigSet) {
}

func canonical(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: spike <fixtures.json>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var fixtures []fixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		panic(err)
	}
	pass, parseErr, shapeMismatch := 0, 0, 0
	for i, fx := range fixtures {
		input := antlr.NewInputStream(fx.Text)
		lexer := lex.NewFCGSpikeLexer(input)
		lexErrs := &errListener{}
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(lexErrs)
		stream := antlr.NewCommonTokenStream(lexer, 0)
		if os.Getenv("SPIKE_DUMP_TOKENS") != "" {
			stream.Fill()
			for _, t := range stream.GetAllTokens() {
				fmt.Fprintf(os.Stderr, "TOK type=%d ch=%d text=%q\n", t.GetTokenType(), t.GetChannel(), t.GetText())
			}
		}
		parser := gen.NewFCGSpikeParser(stream)
		parErrs := &errListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(parErrs)
		tree := parser.SourceExpr()
		errs := append(lexErrs.msgs, parErrs.msgs...)
		if len(errs) > 0 {
			parseErr++
			fmt.Printf("[%02d] PARSE-ERR %q :: %s\n", i, fx.Text, strings.Join(errs, "; "))
			continue
		}
		root := dumpTree(tree)
		// root = sourceExpr -> expression
		var exprNode *gnode
		for _, c := range root.Children {
			if c.Rule == "expression" {
				exprNode = c
				break
			}
		}
		if exprNode == nil {
			shapeMismatch++
			fmt.Printf("[%02d] NOEXPR %q\n", i, fx.Text)
			continue
		}
		gotRaw, _ := json.Marshal(normalize(exprNode))
		wantRaw := canonical(fx.Shape)
		// JS shape tok nodes carry {tok,name}; strip name keys by
		// re-marshalling both through the same key filter.
		got := stripNameKeys(string(gotRaw))
		want := stripNameKeys(wantRaw)
		if got == want {
			pass++
		} else {
			shapeMismatch++
			fmt.Printf("[%02d] SHAPE %q\n  want: %s\n  got:  %s\n", i, fx.Text, truncate(want, 400), truncate(got, 400))
		}
	}
	fmt.Printf("TOTAL %d pass=%d parseErr=%d shapeMismatch=%d\n", len(fixtures), pass, parseErr, shapeMismatch)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// stripNameKeys removes `"name":...` members from either side so
// JS {tok,name} leaves compare equal to Go {tok} leaves.
func stripNameKeys(s string) string {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	b, _ := json.Marshal(strip(v))
	return string(b)
}

func strip(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range t {
			if k == "name" {
				continue
			}
			out[k] = strip(val)
		}
		return out
	case []any:
		for i := range t {
			t[i] = strip(t[i])
		}
		return t
	default:
		return v
	}
}
