package wrapper

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestStableEmptyHUDNoStore(t *testing.T) {
	t.Setenv("FCC_EDITORGEN_READY", "1")
	f := baseRunFixture(t, false)
	p := filepath.Join(f.inv.EgenAbs, editorGenSymbolName)
	writeTestFile(t, p, strings.Replace(badSymbolJSON(), "EResThings", "EResUI", 1))
	var out, errb bytes.Buffer
	if runCanonical(f.inv, modeServe, &fakeRunner{}, &out, &errb) != 0 {
		t.Fatal("compile failed")
	}
	assertFullNoStoreBadSymbol(t, f)
	for _, r := range readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowLogName)) {
		if r["unchangedEmptyHUD"] == float64(1) {
			return
		}
	}
	t.Fatal("missing unchanged HUD diagnostic")
}

func TestSlimStubImports(t *testing.T) {
	src := `import "A.fcg" as Removed
import "B.fcg" as Keep
import "C.fcc" as Contract
import "Other.fcg"
import "D.fcg" as _
graph Test {
  x Keep.Value
}`
	got := trimStubImports(src)
	if got != src[strings.Index(src, "\n"):] {
		t.Fatal(got)
	}
}

func TestOnlyAppendExistingGraphDependency(t *testing.T) {
	m := map[string]any{"ScriptDepend": map[string]any{"b": map[string]any{}}, "GraphID2Path": map[string]any{"b": "./Assets/B.fcg"}}
	before := []any{"a", "a"}
	after := []any{"a", "b", "a", "b"}
	ok := func(next []any, changed bool) bool {
		return appendedDependencies("root", before, next, m, m, map[string]bool{"b": changed})
	}
	if !ok(after, false) || ok(after, true) || ok([]any{"a", "b", "b"}, false) || ok([]any{"a", "a", "unknown"}, false) {
		t.Fatal("unsafe script edge")
	}
	manifestSD(m)["b"] = map[string]any{"Scripts": []any{"root"}}
	if ok(after, false) {
		t.Fatal("cycle")
	}
}

func TestCallerMovesOnlyKnownReference(t *testing.T) {
	const old = "./Assets/Test.fcg:3:7"
	const next = "./Assets/Test.fcg:14:7"
	g := func(id string) *Msg { return deltaGraph(nil, []*Msg{deltaFunc(id, "Warp")}) }
	moves := map[string]memberMove{}
	if !recordMemberMoves(g(old), g(next), moves) {
		t.Fatal("position shift rejected")
	}
	for _, name := range []string{"Invoke Warp", "Invoke Other"} {
		ref := msgOf(map[int][]any{varValueFieldStringValue: {old}})
		literal := msgOf(map[int][]any{varValueFieldStringValue: {old}})
		caller := deltaFunc("local", name)
		caller.V[funcCallerFieldParams] = []any{literal, msgOf(nil), ref}
		n, ok := moveCallerRefs(caller, "FuncCaller", moves)
		if name == "Invoke Warp" && (!ok || n != 1 || msgStr(ref, varValueFieldStringValue) != next) {
			t.Fatal("stale reference")
		}
		if name == "Invoke Other" && ok {
			t.Fatal("wrong target")
		}
		if msgStr(literal, varValueFieldStringValue) != old {
			t.Fatal("literal overwritten")
		}
	}
}

func TestInvokeIDsRejectOverload(t *testing.T) {
	a, b := deltaFunc("A", "Invoke Foo"), deltaFunc("B", "Invoke Foo")
	b.V[funcCallerFieldType] = []any{uint64(7)}
	if invokeIDs(processGeneration.Load(), deltaGraph(nil, []*Msg{a, b}))["Invoke Foo"] != 0 {
		t.Fatal("ambiguous invoke")
	}
}

func TestLineShiftIsNotRename(t *testing.T) {
	g := func(a, b string) *Msg {
		return msgOf(map[int][]any{graphFieldVariables: {
			varDef(a, "one", 39), varDef(b, "two", 40),
		}})
	}
	if d := computeInterfaceDelta(processGeneration.Load(), g("g:1:2", "g:2:2"), g("g:2:2", "g:3:2"), GenMaps{}, GenMaps{}); d.hasChanges() {
		t.Fatalf("line shift classified as change: %+v", d)
	}
}

func TestBodyGroupRequiresObservedPairs(t *testing.T) {
	fn := func(name string, id uint64, subs ...any) *Msg {
		return msgOf(map[int][]any{funcCallerFieldID: {name}, funcCallerFieldName: {name}, funcCallerFieldType: {id}, funcCallerFieldSubCallerData: subs})
	}
	graph := func(id uint64, subs ...any) *Msg {
		return msgOf(map[int][]any{graphFieldFunctions: {fn("root", id, subs...)}})
	}
	prev := graph(11, fn("CodeBlock", 11))
	for _, id := range []uint64{10, 11, 99} {
		iso := graph(10, fn("CodeBlock", 10), fn("CodeBlock", id))
		_, _, strict := collectPairs(processGeneration.Load(), iso, prev, GenMaps{}, nil, nil)
		if len(strict) != 1 || !strings.Contains(strict[0], "prev=1 iso=2") {
			t.Fatal(strict)
		}
		m := flatMaps{}
		_, _, conflicts := walkPairs(processGeneration.Load(), iso, prev, GenMaps{}, nil, nil, m)
		if len(conflicts) > 0 || !m.agreesWith(flatMaps{"sigtype": {10: 11, 11: 11}}) {
			t.Fatal(m, conflicts)
		}
		out, missing := transformGraph(processGeneration.Load(), iso, m, GenMaps{}, nil, nil)
		if (len(missing) == 0) != (id == 10) {
			t.Fatal(id, missing)
		}
		if id == 10 && canonGraphStrTr(processGeneration.Load(), iso, GenMaps{}, nil, nil, m["sigtype"]) != canonGraphStr(processGeneration.Load(), out, GenMaps{}, nil, nil) {
			t.Fatal("body changed")
		}
	}
	collision := flatMaps{"sigtype": {1: 1, 2: 1}}
	if collision.agreesWith(collision) {
		t.Fatal("identity collision")
	}
	if _, ok := (flatMaps{"sigtype": {1: 2}, "rtype": {1: 3}}).canonicalTypes(); ok {
		t.Fatal("accepted conflicting numeric spaces")
	}
}

func TestResourceKeyIDs(t *testing.T) {
	dir := t.TempDir()
	const key = `{"Name":"EResKeyPrefab","ID":17,"Items":[]}`
	for _, tc := range []struct {
		items string
		want  string
	}{
		{key, "EResKeyPrefab"},
		{key + `,{"ID":22},{"ID":22}`, "EResKeyPrefab"},
		{key + `,{"ID":17,"Name":"Other"}`, ""},
		{key + `,{"ID":18,"Name":"EResKeyPrefab","Items":[]}`, ""},
		{strings.Replace(key, "[]", "[{}]", 1), ""},
		{strings.Replace(key, "EResKey", "ERes", 1), ""},
		{"invalid", ""},
	} {
		writeTestFile(t, filepath.Join(dir, editorGenSymbolName), `{"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[`+tc.items+`]}}]}`)
		if got := resourceKeyIDs(dir)[17]; got != tc.want {
			t.Fatalf("%s: got %q", tc.items, got)
		}
	}
}
