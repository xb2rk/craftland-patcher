package merge

import (
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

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
	generation.ManifestSD(m)["b"] = map[string]any{"Scripts": []any{"root"}}
	if ok(after, false) {
		t.Fatal("cycle")
	}
}

func TestCallerMovesOnlyKnownReference(t *testing.T) {
	const old = "./Assets/Test.fcg:3:7"
	const next = "./Assets/Test.fcg:14:7"
	g := func(id string) *compwire.Msg { return deltaGraph(nil, []*compwire.Msg{deltaFunc(id, "Warp")}) }
	moves := map[string]memberMove{}
	if !recordMemberMoves(g(old), g(next), moves) {
		t.Fatal("position shift rejected")
	}
	for _, name := range []string{"Invoke Warp", "Invoke Other"} {
		ref := msgOf(map[int][]any{compwire.VarValueFieldStringValue: {old}})
		literal := msgOf(map[int][]any{compwire.VarValueFieldStringValue: {old}})
		caller := deltaFunc("local", name)
		caller.V[compwire.FuncCallerFieldParams] = []any{literal, msgOf(nil), ref}
		n, ok := moveCallerRefs(caller, "FuncCaller", moves)
		if name == "Invoke Warp" && (!ok || n != 1 || compwire.MsgStr(ref, compwire.VarValueFieldStringValue) != next) {
			t.Fatal("stale reference")
		}
		if name == "Invoke Other" && ok {
			t.Fatal("wrong target")
		}
		if compwire.MsgStr(literal, compwire.VarValueFieldStringValue) != old {
			t.Fatal("literal overwritten")
		}
	}
}

func TestInvokeIDsRejectOverload(t *testing.T) {
	a, b := deltaFunc("A", "Invoke Foo"), deltaFunc("B", "Invoke Foo")
	b.V[compwire.FuncCallerFieldType] = []any{uint64(7)}
	if invokeIDs(generation.ProcessGeneration.Load(), deltaGraph(nil, []*compwire.Msg{a, b}))["Invoke Foo"] != 0 {
		t.Fatal("ambiguous invoke")
	}
}

func TestLineShiftIsNotRename(t *testing.T) {
	g := func(a, b string) *compwire.Msg {
		return msgOf(map[int][]any{compwire.GraphFieldVariables: {
			varDef(a, "one", 39), varDef(b, "two", 40),
		}})
	}
	if d := computeInterfaceDelta(generation.ProcessGeneration.Load(), g("g:1:2", "g:2:2"), g("g:2:2", "g:3:2"), generation.GenMaps{}, generation.GenMaps{}); d.hasChanges() {
		t.Fatalf("line shift classified as change: %+v", d)
	}
}

func TestBodyGroupRequiresObservedPairs(t *testing.T) {
	fn := func(name string, id uint64, subs ...any) *compwire.Msg {
		return msgOf(map[int][]any{compwire.FuncCallerFieldID: {name}, compwire.FuncCallerFieldName: {name}, compwire.FuncCallerFieldType: {id}, compwire.FuncCallerFieldSubCallerData: subs})
	}
	graph := func(id uint64, subs ...any) *compwire.Msg {
		return msgOf(map[int][]any{compwire.GraphFieldFunctions: {fn("root", id, subs...)}})
	}
	prev := graph(11, fn("CodeBlock", 11))
	for _, id := range []uint64{10, 11, 99} {
		iso := graph(10, fn("CodeBlock", 10), fn("CodeBlock", id))
		_, _, strict := CollectPairs(generation.ProcessGeneration.Load(), iso, prev, generation.GenMaps{}, nil, nil)
		if len(strict) != 1 || !strings.Contains(strict[0], "prev=1 iso=2") {
			t.Fatal(strict)
		}
		m := FlatMaps{}
		_, _, conflicts := walkPairs(generation.ProcessGeneration.Load(), iso, prev, generation.GenMaps{}, nil, nil, m)
		if len(conflicts) > 0 || !m.agreesWith(FlatMaps{"sigtype": {10: 11, 11: 11}}) {
			t.Fatal(m, conflicts)
		}
		out, missing := TransformGraph(generation.ProcessGeneration.Load(), iso, m, generation.GenMaps{}, nil, nil)
		if (len(missing) == 0) != (id == 10) {
			t.Fatal(id, missing)
		}
		if id == 10 && CanonGraphStrTr(generation.ProcessGeneration.Load(), iso, generation.GenMaps{}, nil, nil, m["sigtype"]) != CanonGraphStr(generation.ProcessGeneration.Load(), out, generation.GenMaps{}, nil, nil) {
			t.Fatal("body changed")
		}
	}
	collision := FlatMaps{"sigtype": {1: 1, 2: 1}}
	if collision.agreesWith(collision) {
		t.Fatal("identity collision")
	}
	if _, ok := (FlatMaps{"sigtype": {1: 2}, "rtype": {1: 3}}).canonicalTypes(); ok {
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
		writeTestFile(t, filepath.Join(dir, generation.EditorGenSymbolName), `{"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[`+tc.items+`]}}]}`)
		if got := generation.ResourceKeyIDs(dir)[17]; got != tc.want {
			t.Fatalf("%s: got %q", tc.items, got)
		}
	}
}
