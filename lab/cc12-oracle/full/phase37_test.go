package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestStockControlReplication(t *testing.T) {
	stockDir := os.Getenv("FC_PHASE3_PROBE_DIR")
	builtin := os.Getenv("FC_TEST_BUILTIN_SYMBOL")
	if builtin == "" {
		t.Skip("set FC_TEST_BUILTIN_SYMBOL")
	}
	if stockDir == "" {
		stockDir = compileControlFixture(t)
	}
	bs, err := loadBuiltinSymbol(builtin)
	if err != nil {
		t.Fatal(err)
	}
	if err = loadCallables(filepath.Dir(builtin), bs); err != nil {
		t.Fatal(err)
	}
	roles, err := bs.operandRoles(corpusProfileRoles(t, builtin))
	if err != nil {
		t.Fatal(err)
	}
	actual, assemblies, unresolved := emitControlFixture(t, bs)
	if len(unresolved) != 0 {
		t.Fatalf("unresolved fixture: %v", unresolved)
	}
	stock := stockAssemblies(t, stockDir)
	ids, err := assemblyBindings(stock)
	if err != nil {
		t.Fatal(err)
	}
	gen, err := assemblyBindings(assemblies)
	if err != nil {
		t.Fatal(err)
	}
	got := canonicalizer{ids: gen, roles: roles}
	want := canonicalizer{ids: ids, roles: roles}
	if r := compareCorpus(t, "Assembly", assemblies, stock, got, want); r.matched != 1 || r.failures() != 0 {
		t.Fatalf("assembly parity: %+v", r)
	}
	var m struct{ GraphID2Path map[string]string }
	if err := json.Unmarshal(mustRead(filepath.Join(stockDir, "ScriptManifest.json")), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.GraphID2Path) != 1 {
		t.Fatal("expected a single stock graph")
	}
	for id, location := range m.GraphID2Path {
		if location != "./Assets/Probe.fcg" {
			t.Fatalf("unexpected fixture: %q", location)
		}
		expected := decodeFixture(t, filepath.Join(stockDir, id), "Graph")
		a, errA := got.key(actual, "Graph", "")
		b, errB := want.key(expected, "Graph", "")
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if !bytes.Equal(a, b) {
			delta := 0
			for delta < len(a) && delta < len(b) && a[delta] == b[delta] {
				delta++
			}
			t.Fatalf("graph diff at %d:\n got %s\nwant %s", delta, a[max(0, delta-70):min(len(a), delta+310)], b[max(0, delta-70):min(len(b), delta+310)])
		}
	}
}

func compileControlFixture(t *testing.T) string {
	return compileLabFixture(t, filepath.Join("testdata", "control"))
}

func compileLabFixture(t *testing.T, assets string) string {
	t.Helper()
	exe, editorGen := os.Getenv("FC_TEST_COMPILER"), os.Getenv("FC_TEST_PVZ_EDITORGEN")
	if exe == "" || editorGen == "" {
		t.Skip("set FC_PHASE3_PROBE_DIR or configure FC_TEST_COMPILER and FC_TEST_PVZ_EDITORGEN")
	}
	_, stock, _ := compileStockSources(t, exe, assets, editorGen)
	return stock
}

func compileStockSources(t *testing.T, exe, assets, editorGen string) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	const egen = "Temp/UGCLanguage/editorGen"
	staged := filepath.Join(root, "Assets")
	if err := filepath.WalkDir(assets, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch filepath.Ext(path) {
		case ".fcc", ".fcg", ".fcgt":
		default:
			return nil
		}
		rel, err := filepath.Rel(assets, path)
		if err != nil {
			return err
		}
		target := filepath.Join(staged, rel)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(root, filepath.FromSlash(egen)), os.DirFS(editorGen)); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-i", "Assets", "-o", "compiled", "-e", egen, "-s", egen+"/EditorGenSymbol.json", "-g", "-bnd", "-----------boundary-----------")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stock fixture compile: %v\n%s", err, output)
	}
	return staged, filepath.Join(root, "compiled"), filepath.Join(root, filepath.FromSlash(egen))
}

func emitControlFixture(t *testing.T, bs *builtinSymbol) (*wire.Msg, map[string]*wire.Msg, map[string]bool) {
	t.Helper()
	dir := filepath.Join("testdata", "control")
	idx := mustIndex(t, dir)
	alloc := allocate(idx, 100010)
	root, _, errs := parsePositioned(string(mustRead(filepath.Join(dir, "Probe.fcg"))))
	if errs != 0 {
		t.Fatalf("fixture parse errors: %d", errs)
	}
	unresolved := map[string]bool{}
	graph := emitGraphFile(idx.Files["Probe.fcg"], root, alloc, bs, idx, unresolved)
	assembly := emitAssemblyForFile(idx.Files["Contract.fcc"], &emitCtx{alloc: alloc, bs: bs, file: "Contract.fcc", unresolved: unresolved})
	return graph, map[string]*wire.Msg{"Contract.fcc": assembly}, unresolved
}

func TestControlReplicationBinding(t *testing.T) {
	bs := &builtinSymbol{
		TypesByName: map[string]uint64{"int": 3, "bool": 2, "Number": 7, "entity": 240, "List<object>": 1, "Map<object, object>": 216},
		enumDecls:   map[string][]builtinEnum{"PlatformType": {{decl: Decl{Name: "PlatformType", Kind: "enum", Members: []Member{{Name: "Client", InitText: "1"}}}}}},
		APIsByFile: map[string]map[string]uint64{
			"StdLibrary.fcc": {"GetReplicationData": 2001, "SetReplicationData": 2000},
		},
		callables: map[string][]callable{
			"WaitForMillisecond":        {{file: "StdLibrary.fcc", name: "WaitForMillisecond", apiID: 1009, builtin: true, async: true, params: []Param{{Type: "int"}}}},
			"DispatchEvent":             {{file: "StdLibrary.fcc", name: "DispatchEvent", apiID: 1019, builtin: true, params: []Param{{Type: "EventID"}, {Type: "entity"}, {Type: "List<object>"}}}},
			"DispatchEventWithPlatform": {{file: "StdLibrary.fcc", name: "DispatchEventWithPlatform", apiID: 1043, builtin: true, params: []Param{{Type: "EventID"}, {Type: "entity"}, {Type: "PlatformType"}, {Type: "List<object>"}}}},
		},
	}
	g, asms, unresolved := emitControlFixture(t, bs)
	if len(unresolved) != 0 {
		t.Fatalf("fixture binding: %v", unresolved)
	}
	ids, err := assemblyBindings(asms)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := encodeCandidate(g, "Graph"); err != nil {
		t.Fatal(err)
	}
	fns := wire.MsgList(g, wire.GraphFieldFunctions)
	if len(fns) != 5 {
		t.Fatalf("expected five fixture functions, got %d", len(fns))
	}
	ops := wire.MsgList(fns[2], wire.FuncCallerFieldSubCallerData)
	want := []uint64{1007, 1002, 1020, 1015, 1014, 2004, 2000, 1019}
	if len(ops) != len(want) {
		t.Fatalf("unexpected Run body size %d", len(ops))
	}
	for i, m := range ops {
		actual, _ := wire.MsgVar(m, wire.FuncCallerFieldType)
		if actual != want[i] {
			t.Fatalf("body %d opcode %d, want %d", i, actual, want[i])
		}
	}
	read := wire.MsgFirst(wire.MsgList(ops[5], wire.FuncCallerFieldParams)[1], wire.VarValueFieldFuncValue)
	readID, _ := wire.MsgVar(wire.MsgList(read, wire.FuncCallerFieldParams)[1], wire.VarValueFieldInt64Value)
	writeID, _ := wire.MsgVar(wire.MsgList(ops[6], wire.FuncCallerFieldParams)[1], wire.VarValueFieldInt64Value)
	if ids[propSpace][readID] != "FirstState.Count" || ids[propSpace][writeID] != "SecondState.Count" || readID == writeID {
		t.Fatalf("owner mismatch: get %d, set %d, bindings %v", readID, writeID, ids[propSpace])
	}
}
