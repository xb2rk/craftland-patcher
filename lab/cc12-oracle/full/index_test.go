package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSourceParserResetsBetweenFiles(t *testing.T) {
	const valid = "\nstatic graph Next {\n  func Run() { var x int = 1 }\n}\n"
	var parser sourceParser
	_, errs := parser.parse("static graph { $")
	if errs == 0 {
		t.Fatal("expected invalid input to report errors")
	}
	got, errs := parser.parse(valid)
	want, freshErrs := parseSourceTree(valid)
	if errs != 0 || freshErrs != 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("reused recognizers changed tree or diagnostics: reused=%d fresh=%d", errs, freshErrs)
	}
}

func TestProjectIndexParserWorkers(t *testing.T) {
	root := t.TempDir()
	for i, name := range []string{"A.fcg", "B.fcg", "C.fcg", "D.fcg", "E.fcg", "F.fcg"} {
		source := synthPrev["Main.fcg"]
		if i == 1 || i == 4 {
			source = "static graph { $"
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	serial, err := buildProjectIndex(root, true, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{2, 4} {
		parallel, err := buildProjectIndex(root, true, nil, workers)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(serial, parallel) {
			t.Errorf("%d workers changed index, parse tree or diagnostics", workers)
		}
	}
}

var synthPrev = map[string]string{
	"Lib.fcg": `import "StdLibrary.fcc" as StdLibrary

static graph Lib {
  Count int = 0

  func GetCount() int {
    return Count
  }

  func SetCount(v int) {
    Count = v
  }
}
`,
	"Main.fcg": `import "./Lib.fcg" as Lib

static graph Main {
  func Run() {
    var c int = Lib.GetCount()
    Lib.SetCount(c + 1)
  }
}
`,
	"Comp.fcc": `component Widget {
  Value int = 0
  Label string = ""
}
`,
	"Alias.fcc": `alias MyInt = int
`,
	"Uses.fcg": `import "./Comp.fcc" as Comp
import "./Alias.fcc" as Alias

static graph Uses {
  func F() {
    var x MyInt = 0
    var w Widget = nil
  }
}
`,
}

func writeSynth(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func clone(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func mustIndex(t *testing.T, dir string) *ProjectIndex {
	t.Helper()
	idx, err := indexProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	for p, f := range idx.Files {
		if f.ParseErrs != 0 {
			t.Fatalf("parse errors in %s: %d", p, f.ParseErrs)
		}
	}
	return idx
}

func catSet(changes []Change) map[string]bool {
	out := map[string]bool{}
	for _, c := range changes {
		out[c.Category+":"+c.File+":"+c.Decl+":"+c.Member] = true
	}
	return out
}

func TestIndexSynthetic(t *testing.T) {
	dir := writeSynth(t, synthPrev)
	idx := mustIndex(t, dir)
	lib := idx.Files["Lib.fcg"]
	if lib == nil || len(lib.Decls) != 1 || lib.Decls[0].Name != "Lib" {
		t.Fatalf("Lib decls = %+v", lib)
	}
	names := []string{}
	for _, m := range lib.Decls[0].Members {
		names = append(names, m.Kind+":"+m.Name)
	}
	if strings.Join(names, ",") != "field:Count,func:GetCount,func:SetCount" {
		t.Fatalf("Lib members = %v", names)
	}
	comp := idx.Files["Comp.fcc"]
	if comp == nil || len(comp.Decls) != 1 || comp.Decls[0].Name != "Widget" || len(comp.Decls[0].Members) != 2 {
		t.Fatalf("Comp decls = %+v", comp)
	}
	mainF := idx.Files["Main.fcg"]
	hasChain := false
	for _, c := range mainF.RefChains {
		if c == "Lib.SetCount" {
			hasChain = true
		}
	}
	if !hasChain {
		t.Fatalf("Main chains = %v", mainF.RefChains)
	}
}

func TestDeltaBodyOnlyInvalidatesNothing(t *testing.T) {
	prevDir := writeSynth(t, synthPrev)
	next := clone(synthPrev)
	next["Lib.fcg"] = strings.Replace(next["Lib.fcg"], "return Count", "return Count + 1", 1)
	newDir := writeSynth(t, next)
	changes := classifyDelta(mustIndex(t, prevDir), mustIndex(t, newDir))
	cats := catSet(changes)
	if !cats["body:Lib.fcg:Lib:GetCount"] {
		t.Fatalf("changes = %+v", changes)
	}
	if len(changes) != 1 {
		t.Fatalf("expected exactly 1 change, got %+v", changes)
	}
	affected, _ := computeInvalidate(mustIndex(t, prevDir), mustIndex(t, newDir), changes)
	if len(affected) != 0 {
		t.Fatalf("body-only invalidate = %v, want empty", affected)
	}
}

func TestDeltaSignatureInvalidatesConsumers(t *testing.T) {
	prevDir := writeSynth(t, synthPrev)
	next := clone(synthPrev)
	next["Lib.fcg"] = strings.Replace(next["Lib.fcg"], "SetCount(v int)", "SetCount(v string)", 1)
	newDir := writeSynth(t, next)
	prev, cur := mustIndex(t, prevDir), mustIndex(t, newDir)
	changes := classifyDelta(prev, cur)
	if !catSet(changes)["signature:Lib.fcg:Lib:SetCount"] {
		t.Fatalf("changes = %+v", changes)
	}
	affected, reasons := computeInvalidate(prev, cur, changes)
	if len(affected) != 1 || affected[0] != "Main.fcg" {
		t.Fatalf("affected = %v reasons=%v", affected, reasons)
	}
}

func TestDeltaAliasAndConstant(t *testing.T) {
	prevDir := writeSynth(t, synthPrev)
	prev := mustIndex(t, prevDir)

	// alias target change -> Uses (references MyInt) invalidated
	next := clone(synthPrev)
	next["Alias.fcc"] = "alias MyInt = string\n"
	cur := mustIndex(t, writeSynth(t, next))
	changes := classifyDelta(prev, cur)
	if !catSet(changes)["alias:Alias.fcc:MyInt:"] {
		t.Fatalf("alias changes = %+v", changes)
	}
	affected, _ := computeInvalidate(prev, cur, changes)
	if len(affected) != 1 || affected[0] != "Uses.fcg" {
		t.Fatalf("alias affected = %v", affected)
	}

	// constant change -> Lib only in changes; Main references Count? no.
	next2 := clone(synthPrev)
	next2["Lib.fcg"] = strings.Replace(next2["Lib.fcg"], "Count int = 0", "Count int = 5", 1)
	cur2 := mustIndex(t, writeSynth(t, next2))
	changes2 := classifyDelta(prev, cur2)
	if !catSet(changes2)["constant:Lib.fcg:Lib:Count"] {
		t.Fatalf("constant changes = %+v", changes2)
	}
	affected2, _ := computeInvalidate(prev, cur2, changes2)
	for _, a := range affected2 {
		if a == "Main.fcg" {
			t.Fatalf("constant change should not invalidate Main, got %v", affected2)
		}
	}
}

func TestDeltaComponentFieldType(t *testing.T) {
	prevDir := writeSynth(t, synthPrev)
	prev := mustIndex(t, prevDir)
	next := clone(synthPrev)
	next["Comp.fcc"] = strings.Replace(next["Comp.fcc"], "Value int = 0", "Value string = \"\"", 1)
	cur := mustIndex(t, writeSynth(t, next))
	changes := classifyDelta(prev, cur)
	if !catSet(changes)["signature:Comp.fcc:Widget:Value"] {
		t.Fatalf("changes = %+v", changes)
	}
	affected, _ := computeInvalidate(prev, cur, changes)
	found := false
	for _, a := range affected {
		if a == "Uses.fcg" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Uses should be invalidated via Widget reference, got %v", affected)
	}
}

// Corpus sanity (opt-in): FC_TEST_INDEX_ROOT=<Assets dir of PVZ copy>
func TestIndexCorpusSanity(t *testing.T) {
	root := os.Getenv("FC_TEST_INDEX_ROOT")
	if root == "" {
		t.Skip("FC_TEST_INDEX_ROOT unset")
	}
	idx := mustIndex(t, root)
	if len(idx.Files) < 200 {
		t.Fatalf("indexed only %d files", len(idx.Files))
	}
	// Measured on the PVZ Assets copy (2026-12-16): 282 graphs, 88 enums,
	// 53 tuples, 118 header events, 1 component, 0 defineType (types live
	// in Libraries/, outside the Assets walk root).
	counts := map[string]int{}
	for _, f := range idx.Files {
		for _, d := range f.Decls {
			counts[d.Kind]++
		}
	}
	want := map[string]int{"graph": 100, "enum": 50, "tuple": 20, "event": 50, "component": 1}
	for kind, min := range want {
		if counts[kind] < min {
			t.Fatalf("%s decls = %d, want >= %d (all: %v)", kind, counts[kind], min, counts)
		}
	}
	t.Logf("files=%d declCounts=%v", len(idx.Files), counts)
}
