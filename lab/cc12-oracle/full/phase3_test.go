package main

import (
	"bytes"
	"craftland/lab/cc12-oracle/full/wire"
	"testing"
)

func ownerFixture(base uint64) *wire.Msg {
	tree := msg(map[int][]any{
		1: {ugcTypeMsg(2, []uint64{164}, base, "First"), ugcTypeMsg(2, []uint64{164}, base+1, "Second")},
		2: {msg(map[int][]any{1: v64(base + 2), 2: v64(3), 3: sub(intVal(1)), 5: s1("HP")}),
			msg(map[int][]any{1: v64(base + 3), 2: v64(3), 3: sub(intVal(2)), 5: s1("HP")})},
		3: {msg(map[int][]any{1: v64(base), 2: {[]uint64{base + 2}}}),
			msg(map[int][]any{1: v64(base + 1), 2: {[]uint64{base + 3}}})},
	})
	return msg(map[int][]any{1: sub(tree), 5: s1("./Assets/Owners.fcc")})
}

func TestOwnerAndOperandParity(t *testing.T) {
	const getReplication uint64 = 730
	roles := map[uint64]operandRole{getReplication: {"prop", 1}}
	canon := func(a *wire.Msg) canonicalizer {
		t.Helper()
		ids, err := assemblyBindings(map[string]*wire.Msg{"Owners.fcc": a})
		if err != nil {
			t.Fatal(err)
		}
		return canonicalizer{ids: ids, roles: roles}
	}
	equal := func(a, b canonicalizer, m, n *wire.Msg, schema string) bool {
		t.Helper()
		aa, err := a.key(m, schema, "")
		if err != nil {
			t.Fatal(err)
		}
		bb, err := b.key(n, schema, "")
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Equal(aa, bb)
	}
	graph := func(id uint64, other uint64, x float64) *wire.Msg {
		return caller("path:1:1", "Invoke GetReplicationData", getReplication,
			[]*wire.Msg{
				msg(map[int][]any{17: v64(other)}),
				msg(map[int][]any{17: v64(id)}),
				vector3Value(x, 2, 3),
			}, nil)
	}
	a, b := ownerFixture(100), ownerFixture(200)
	first, second := canon(a), canon(b)
	if !equal(first, second, a, b, "Assembly") || !equal(first, second, graph(102, 9, 1), graph(202, 9, 1), "FuncCaller") {
		t.Fatal("consistent generation ID allocation must preserve the canonical binding")
	}
	for _, mutated := range []*wire.Msg{graph(203, 9, 1), graph(202, 10, 1), graph(202, 9, 4)} {
		if equal(first, second, graph(102, 9, 1), mutated, "FuncCaller") {
			t.Fatal("accepted wrong owner, changed literal or changed vector")
		}
	}
	components := wire.MsgList(wire.MsgFirst(b, 1), 3)
	components[0].V[2], components[1].V[2] = components[1].V[2], components[0].V[2]
	if equal(first, canon(b), a, b, "Assembly") {
		t.Fatal("accepted changed owner-to-default binding")
	}
	components[0].V[2] = []any{[]uint64{999}}
	if _, err := assemblyBindings(map[string]*wire.Msg{"Owners.fcc": b}); err == nil {
		t.Fatal("accepted dangling PropID")
	}
}

func TestCallBindingOwnerArityTypeAndScope(t *testing.T) {
	c := graphCtx{
		file: "G.fcg", display: "./Assets/G.fcg", owner: "G", scope: newValueScope(nil),
		idx: &ProjectIndex{Files: map[string]*FileIndex{"G.fcg": {Imports: []Import{{Alias: "Lib", Target: "Builtin.fcc"}}, Decls: []Decl{
			{Kind: "graph", Name: "G", Members: []Member{
				{Kind: "func", Name: "Run", Result: "int"},
				{Kind: "func", Name: "Run", Params: []Param{{Type: "int"}}, Result: "string", Line: 2},
			}},
		}}}},
		bs: &builtinSymbol{callables: map[string][]callable{"Run": {{file: "Builtin.fcc", name: "Run", builtin: true, apiID: 73}}}},
	}
	if x, ok := c.bindCall(callSyntax{name: "Run"}); !ok || x.target.builtin || x.target.result != "int" {
		t.Fatalf("local zero-argument binding: %+v %v", x, ok)
	}
	if x, ok := c.bindCall(callSyntax{name: "Run", mode: callStatement, qualifier: "Lib"}); !ok || x.target.apiID != 73 {
		t.Fatalf("qualified binding: %+v %v", x, ok)
	}
	if _, ok := c.bindCall(callSyntax{name: "Run", mode: callStatement, qualifier: "Unknown"}); ok {
		t.Fatal("qualified call escaped to a local or global candidate")
	}
	c.idx.Files[c.file].Imports[0].Target = "./missing/Builtin.fcc"
	if _, ok := c.bindCall(callSyntax{name: "Run", mode: callStatement, qualifier: "Lib"}); ok {
		t.Fatal("unresolved project import captured a builtin with the same basename")
	}
	c.idx.Files[c.file].Imports[0].Target = "Builtin.fcc"
	parent := c.scope
	c.scope = newValueScope(parent)
	c.declareSlot("Lib", "int", "local")
	if _, ok := c.bindCall(callSyntax{name: "Run", mode: callStatement, qualifier: "Lib"}); ok {
		t.Fatal("shadowed import resolved as an alias")
	}
	c.scope = parent
	if _, ok := c.bindCall(callSyntax{name: "Run", mode: callStatement, qualifier: "Lib"}); !ok {
		t.Fatal("local escaped lexical scope")
	}
	intLiteral := &gnode{Rule: "basicLit", Children: []*gnode{{Tok: "1"}}}
	if x, ok := c.bindCall(callSyntax{name: "Run", args: []*gnode{intLiteral}}); !ok || x.target.result != "string" {
		t.Fatalf("typed overload binding: %+v %v", x, ok)
	}
	c.declareSlot("Run", "int", "local")
	if _, ok := c.bindCall(callSyntax{name: "Run"}); ok {
		t.Fatal("called a function through a non-callable local")
	}
}

func TestRejectInvalidCandidate(t *testing.T) {
	g := msg(map[int][]any{wire.GraphFieldRules: {(*wire.Msg)(nil)}})
	if _, err := encodeCandidate(g, "Graph"); err == nil {
		t.Fatal("accepted typed nil rule")
	}
}

func TestBuiltinPackageAmbiguityPrecedesArgumentMatching(t *testing.T) {
	fi := &FileIndex{Imports: []Import{{Target: "List.fcc", Alias: "List"}, {Target: "Map.fcc", Alias: "Map"}}}
	c := graphCtx{bs: &builtinSymbol{callables: map[string][]callable{
		"Length": {
			{file: "List.fcc", name: "Length", params: []Param{{Type: "List<object>"}}},
			{file: "Map.fcc", name: "Length", params: []Param{{Type: "Map<object, object>"}}},
		},
	}}}
	if got := c.visibleBuiltinCalls(fi, "Length"); len(got) != 0 {
		t.Fatalf("ambiguous package resolved before qualification: %v", got)
	}
	fi.Imports = fi.Imports[:1]
	if got := c.visibleBuiltinCalls(fi, "Length"); len(got) != 1 || got[0].file != "List.fcc" {
		t.Fatalf("unique imported package was not selected: %v", got)
	}
}

func TestLowerBoundCallFromSource(t *testing.T) {
	dir := writeSynth(t, map[string]string{
		"G.fcg": `import "Engine.fcc" as API
static graph G {
  func Push(x int) {}
  func Send(x int) {
    API.Push(x)
    Push(x)
  }
}
`,
	})
	library := writeSynth(t, map[string]string{"Engine.fcc": "func Push(x int)\n"})
	idx := mustIndex(t, dir)
	src := mustRead(dir + "/G.fcg")
	root, _, errs := parsePositioned(string(src))
	if errs != 0 {
		t.Fatalf("fixture parse errors: %d", errs)
	}
	bs := &builtinSymbol{
		TypesByName: map[string]uint64{"int": 3},
		APIsByFile:  map[string]map[string]uint64{"Engine.fcc": {"Push": 73}},
	}
	if err := loadCallables(library, bs); err != nil {
		t.Fatal(err)
	}
	unresolved := map[string]bool{}
	g := emitGraphFile(idx.Files["G.fcg"], root, allocate(idx, 100010), bs, idx, unresolved)
	if len(unresolved) != 0 {
		t.Fatalf("expected bound calls, got %v", unresolved)
	}
	fn := wire.MsgList(g, wire.GraphFieldFunctions)
	if len(fn) != 2 || wire.MsgStr(fn[1], wire.FuncCallerFieldName) != "Send" {
		t.Fatal("missing Send")
	}
	body := wire.MsgList(fn[1], wire.FuncCallerFieldSubCallerData)
	if len(body) != 2 {
		t.Fatalf("wanted two calls, got %d", len(body))
	}
	first, _ := wire.MsgVar(body[0], wire.FuncCallerFieldType)
	second, _ := wire.MsgVar(body[1], wire.FuncCallerFieldType)
	if first != 73 || second != opInvokeLocalFunc {
		t.Fatalf("qualified call captured by graph-local function: %d / %d", first, second)
	}
	if _, err := encodeCandidate(g, "Graph"); err != nil {
		t.Fatal(err)
	}
}
