package isocompile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/gen"
)

// Unit tests for the pure FCG text parsers in stage.go. These helpers were
// previously only exercised indirectly through subprocess staging tests
// (0% in-process coverage); pinning them here makes stub-generation
// regressions fail fast and localises them to the exact parser.

// TestStripCommentsExact is ported from v1 (stubgen_test.go) — bodies are
// v1-verbatim, so the expectations must be too.
func TestStripCommentsExact(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"line comment", "a // comment\nb", "a  \nb"},
		{"block comment keeps newline positions", "a/*one\ntwo*/b", "a     \n     b"},
		{"block comment inline", "a /*x*/ b", "a       b"},
		{"comment markers inside string kept", "\"// keep /* keep */\" x", "\"// keep /* keep */\" x"},
		{"unterminated block comment", "a /* x\ny", "a     \n "},
		{"line comment at EOF without newline", "a //x", "a  "},
		{"lone slash is not a comment", "a / b", "a / b"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripComments(tc.in); got != tc.want {
				t.Errorf("stripComments(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
	// An escaped quote must not end the string literal.
	q := string(rune(34))
	bs := string(rune(92))
	escaped := q + "a" + bs + q + " // keep" + q + " tail"
	if got := stripComments(escaped); got != escaped {
		t.Errorf("stripComments(%q) = %q, want unchanged", escaped, got)
	}
}

func TestSkipStringAtAndMatchBraceAt(t *testing.T) {
	q := string(rune(34))
	bs := string(rune(92))
	text := q + "a" + bs + q + "b" + q + " tail"
	if got := gen.SkipStringAt(text, 0); got != 6 {
		t.Errorf("SkipStringAt escaped-quote = %d, want 6", got)
	}
	if got := gen.SkipStringAt(q+"abc", 0); got != 4 {
		t.Errorf("SkipStringAt unterminated = %d, want len 4", got)
	}
	if got := matchBraceAt("{ a { b } c }", 0); got != 12 {
		t.Errorf("matchBraceAt nested = %d, want 12", got)
	}
	// A brace inside a string literal must not affect nesting depth.
	s := "{" + q + "}" + q + "}"
	if got := matchBraceAt(s, 0); got != len(s)-1 {
		t.Errorf("matchBraceAt string-brace = %d, want %d", got, len(s)-1)
	}
}

func TestDefaultExprTable(t *testing.T) {
	cases := map[string]string{
		"": "", "int": "0", "float": "0.0", "bool": "false",
		"string": string([]byte{34, 34}), "object": "nil",
		"Vector3": "Vector3{0.0, 0.0, 0.0}", "Vector2": "Vector2{0.0, 0.0}",
		"Color": "#FFFFFF", "Quaternion": "Quaternion{0.0, 0.0, 0.0, 1.0}",
		"List<int>": "List<int>{}", "Map<string, int>": "Map<string, int>{}",
		"entity<Thing>": "nil", "SomeCustomType": "nil", " int ": "0",
	}
	for in, want := range cases {
		if got := defaultExpr(in); got != want {
			t.Errorf("defaultExpr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitParamsTopNesting(t *testing.T) {
	parts := splitParamsTop("int a, List<List<int>> xs, float f(x, y), string s")
	if len(parts) != 4 {
		t.Fatalf("splitParamsTop = %v, want 4 parts", parts)
	}
	if strings.TrimSpace(parts[1]) != "List<List<int>> xs" {
		t.Errorf("part[1] = %q, want nested generics intact", parts[1])
	}
	if got := splitParamsTop(""); len(got) != 0 {
		t.Errorf("splitParamsTop empty = %v, want none", got)
	}
	if got := splitParamsTop("int a"); len(got) != 1 {
		t.Errorf("splitParamsTop single = %v, want 1", got)
	}
}

func TestParenSpanAndReturnType(t *testing.T) {
	if a, b := parenSpan("f(int a) bool"); a != 1 || b != 7 {
		t.Errorf("parenSpan = (%d,%d), want (1,7)", a, b)
	}
	if a, b := parenSpan("f"); a != -1 || b != -1 {
		t.Errorf("parenSpan no-paren = (%d,%d), want (-1,-1)", a, b)
	}
	if a, b := parenSpan("f(int a"); a != 1 || b != 7 {
		t.Errorf("parenSpan unterminated = (%d,%d), want (1,7)", a, b)
	}
	if got := returnTypeOf("void M(int a) float"); got != "float" {
		t.Errorf("returnTypeOf = %q, want float", got)
	}
	if got := returnTypeOf("void M(int a)"); got != "" {
		t.Errorf("returnTypeOf none = %q, want empty", got)
	}
}

func TestParseOutParams(t *testing.T) {
	got := parseOutParams("void M(int a, out var res float, string s, out var name string)")
	want := [][2]string{{"res", "float"}, {"name", "string"}}
	if len(got) != len(want) {
		t.Fatalf("parseOutParams = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("parseOutParams[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	if got := parseOutParams("no parens here"); len(got) != 0 {
		t.Errorf("parseOutParams no-paren = %v, want none", got)
	}
	if got := parseOutParams("void M(outvar x int)"); len(got) != 0 {
		t.Errorf("parseOutParams outvar-not-out = %v, want none", got)
	}
}

func TestSafeWitnessForms(t *testing.T) {
	q := string(rune(34))
	cases := []struct{ body, name, want string }{
		{"x = 42;", "x", "42"},
		{"x = -3;", "x", "-3"},
		{"x = 1.5;", "x", "1.5"},
		{"x = true;", "x", "true"},
		{"x = " + q + "hi" + q + ";", "x", q + "hi" + q},
		{"x = Some.Thing;", "x", "Some.Thing"},
		{"x = #FF00FF;", "x", "#FF00FF"},
		{"x = foo();", "x", ""},
		{"x = foo( ;", "x", ""},
		{"xx = 42;", "x", ""},
		{"y = nil;", "y", "nil"},
		{"absent = 1;", "x", ""},
	}
	for _, tc := range cases {
		if got := safeWitness(tc.body, tc.name); got != tc.want {
			t.Errorf("safeWitness(%q,%q) = %q, want %q", tc.body, tc.name, got, tc.want)
		}
	}
}

func TestCollapseWSAndWordHelpers(t *testing.T) {
	if got := collapseWS(" a  b\tc\n d "); got != "a b c d" {
		t.Errorf("collapseWS = %q, want %q", got, "a b c d")
	}
	if !isDigitsOnly("123") || isDigitsOnly("") || isDigitsOnly("12a") {
		t.Error("isDigitsOnly table mismatch")
	}
	if !isWordOnly("Ab_9") || isWordOnly("") || isWordOnly("a-b") {
		t.Error("isWordOnly table mismatch")
	}
}

func TestScanEnumTypes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.fcc"),
		[]byte("enum Color { Red }\nenummy NotEnum\nenum Size\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"),
		[]byte("enum Ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := scanEnumTypes([]string{dir})
	if !got["Color"] || !got["Size"] || got["NotEnum"] || got["Ignored"] {
		t.Errorf("scanEnumTypes = %v, want {Color, Size} only", got)
	}
	if got := scanEnumTypes([]string{filepath.Join(dir, "missing")}); len(got) != 0 {
		t.Errorf("scanEnumTypes missing root = %v, want empty", got)
	}
}

// TestMakeStubGenKeepsSignatureAndLine pins the two load-bearing stub
// properties: the member signature survives, the body does not, and the
// member stays on its original source line (IDs embed path:line:col).
func TestMakeStubGenKeepsSignatureAndLine(t *testing.T) {
	src := "import \"B.fcg\"\ngraph A {\n  func Foo(int x) int {\n    return x + 1;\n  }\n}\n"
	out := MakeStubGen(src, nil)
	if !strings.Contains(out, "graph A") {
		t.Errorf("stub missing graph decl:\n%s", out)
	}
	if !strings.Contains(out, "Foo") {
		t.Errorf("stub missing member Foo:\n%s", out)
	}
	if strings.Contains(out, "x + 1") {
		t.Errorf("stub leaked original body:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	found := -1
	for i, ln := range lines {
		if strings.Contains(ln, "Foo") {
			found = i
			break
		}
	}
	if found != 2 {
		t.Errorf("Foo at output line index %d, want 2 (original line 3):\n%s", found, out)
	}
	// No graph generation.Declaration: only the import block survives.
	if got := MakeStubGen("import \"B.fcg\"\ntext = 1;\n", nil); !strings.Contains(got, "import") {
		t.Errorf("MakeStubGen no-graph = %q, want import kept", got)
	}
}
