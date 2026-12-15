package specs

import (
	"strings"
	"testing"
)

func specWithFinds(id string, files map[string][]string) *Spec {
	s := &Spec{ID: id}
	// Deterministic entry order: callers pass single-entry maps in
	// these tests except where order is asserted via Index.
	for path, finds := range files {
		e := FileEntry{Path: path}
		for _, f := range finds {
			e.Replacements = append(e.Replacements, Replacement{Find: f, Replace: "r", Count: ptrInt(1)})
		}
		s.Files = append(s.Files, e)
	}
	return s
}

func TestExtractStringLiterals(t *testing.T) {
	find := "fn('a long enough literal', \"another long literal\") + `template ${x} segment here`"
	got := ExtractStringLiterals(find, 8)
	want := []string{"a long enough literal", "another long literal", "template ", " segment here"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
	// Short literals and duplicates are dropped; escapes stay raw.
	got = ExtractStringLiterals(`f('short', 'it\'s a longer one', 'it\'s a longer one')`, 8)
	if len(got) != 1 || !strings.HasPrefix(got[0], `it\'s`) {
		t.Fatalf("escape/dedup handling wrong: %q", got)
	}
	if got := ExtractStringLiterals("no quotes at all here", 8); len(got) != 0 {
		t.Fatalf("expected no literals, got %q", got)
	}
}

func TestIsWindowJS(t *testing.T) {
	if !IsWindowJS("js/a.js") || IsWindowJS("node_modules/x/a.js") || IsWindowJS("a.txt") {
		t.Fatal("window-js classification wrong")
	}
}

func TestScanDuplicatesDispositions(t *testing.T) {
	window := map[string]string{
		"js/target.js": "code 'distinctive literal one' and 'second literal here'",
		"js/copy.js":   "renamed 'distinctive literal one' and 'second literal here'",
		"js/lonely.js": "unrelated code",
	}
	find := "x('distinctive literal one');y('second literal here')"
	spec := specWithFinds("s1", map[string][]string{"js/target.js": {find}})

	results, _ := ScanDuplicates([]*Spec{spec}, window, 8, 6, nil)
	if len(results) != 1 || results[0].Disposition != "duplicate-found-unpatched" {
		t.Fatalf("uncovered copy must be duplicate-found-unpatched: %+v", results)
	}
	if len(results[0].Candidates) != 1 || results[0].Candidates[0].Chunk != "js/copy.js" {
		t.Fatalf("candidates = %+v", results[0].Candidates)
	}

	// A second spec targeting the copy chunk and sharing the literal
	// covers it -> patched-target.
	cover := specWithFinds("s2", map[string][]string{"js/copy.js": {"z('distinctive literal one');y('second literal here')"}})
	results, _ = ScanDuplicates([]*Spec{spec, cover}, window, 8, 6, nil)
	if results[0].Disposition != "patched-target" {
		t.Fatalf("covered copy must be patched-target: %+v", results[0])
	}

	// Unique: no other chunk shares anything.
	window2 := map[string]string{"js/target.js": window["js/target.js"], "js/lonely.js": "unrelated"}
	results, _ = ScanDuplicates([]*Spec{spec}, window2, 8, 6, nil)
	if results[0].Disposition != "unique" {
		t.Fatalf("want unique, got %+v", results[0])
	}
}

func TestScanDuplicatesGenericLiteral(t *testing.T) {
	// A literal present in more than maxChunks chunks is generic and
	// carries no signal on its own.
	window := map[string]string{
		"js/target.js": "code 'common vocabulary token'",
	}
	for i := 0; i < 8; i++ {
		window["js/other"+string(rune('a'+i))+".js"] = "x 'common vocabulary token'"
	}
	spec := specWithFinds("s1", map[string][]string{"js/target.js": {"f('common vocabulary token')"}})
	results, _ := ScanDuplicates([]*Spec{spec}, window, 8, 6, nil)
	if results[0].Disposition != "unique" || !strings.Contains(results[0].Reason, "generic") {
		t.Fatalf("generic literal disposition = %+v", results[0])
	}
}

func TestScanDuplicatesExactFind(t *testing.T) {
	find := "plainfindwithoutquotes"
	window := map[string]string{
		"js/a.js": "xx plainfindwithoutquotes yy",
		"js/b.js": "zz plainfindwithoutquotes ww",
	}
	spec := specWithFinds("s1", map[string][]string{"js/a.js": {find}})
	results, _ := ScanDuplicates([]*Spec{spec}, window, 8, 6, nil)
	if results[0].Disposition != "duplicate-found-unpatched" {
		t.Fatalf("exact find in other chunk must be a candidate: %+v", results[0])
	}
	if !results[0].Candidates[0].Exact {
		t.Fatalf("candidate must be marked exact: %+v", results[0].Candidates[0])
	}
}

func TestScanDuplicatesReplaceFileSkipped(t *testing.T) {
	spec := &Spec{ID: "rf", Files: []FileEntry{{Path: "js/a.js", ReplaceFile: &ReplaceFile{Source: "s", SHA256: "h"}}}}
	results, rf := ScanDuplicates([]*Spec{spec}, map[string]string{"js/a.js": "x"}, 8, 6, nil)
	if len(results) != 0 || len(rf) != 1 || rf[0].SpecID != "rf" {
		t.Fatalf("results=%v rf=%v", results, rf)
	}
}
