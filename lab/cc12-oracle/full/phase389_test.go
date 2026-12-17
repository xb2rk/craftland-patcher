package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"craftland/internal/generation"
	"craftland/lab/cc12-oracle/full/wire"
)

func loadBundleToolchain(t *testing.T, dir string) (*editorSnapshot, *builtinSymbol, map[uint64]operandRole) {
	t.Helper()
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" || dir == "" {
		t.Skip("set FC_TEST_COMPILER and the EditorGen fixture directory")
	}
	e, err := readEditorSnapshot(exe, dir)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := loadBuiltinSymbol(filepath.Join(filepath.Dir(exe), "BuiltinSymbol.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = loadCallables(filepath.Dir(exe), bs); err != nil {
		t.Fatal(err)
	}
	roles, err := bs.operandRoles(profileOperandRoles(e.profile))
	if err != nil {
		t.Fatal(err)
	}
	return e, bs, roles
}

func readScriptManifest(t *testing.T, dir string) scriptManifest {
	t.Helper()
	var m scriptManifest
	if err := json.Unmarshal(mustRead(filepath.Join(dir, generation.ScriptManifestName)), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStockGenerationBundle(t *testing.T) {
	editorGen := os.Getenv("FC_TEST_PVZ_EDITORGEN")
	e, bs, roles := loadBundleToolchain(t, editorGen)
	assets := filepath.Join("testdata", "generation")
	stockDir := compileLabFixture(t, assets)
	idx := mustIndex(t, assets)
	b, err := generateBundle(idx, assets, bs, e, roles)
	if err != nil || len(b.diagnostics) != 0 {
		t.Fatalf("emission: %v, %v", err, b.diagnostics)
	}
	stock := stockAssemblies(t, stockDir)
	ids, err := assemblyBindings(stock)
	if err != nil {
		t.Fatal(err)
	}
	if err := bindEditorIDs(ids, e); err != nil {
		t.Fatal(err)
	}
	if err := bindStockEventTypes(idx, stock, ids, e.profile.Symbol.Seed); err != nil {
		t.Fatal(err)
	}
	if r := compareCorpus(t, "Assembly", b.assemblies, stock, canonicalizer{ids: b.bindings, roles: roles}, canonicalizer{ids: ids, roles: roles}); r.matched != 1 || r.failures() != 0 {
		t.Fatalf("assembly parity: %+v", r)
	}
	m := readScriptManifest(t, stockDir)
	if !reflect.DeepEqual(m.GraphID2Path, b.manifest.GraphID2Path) {
		t.Fatalf("graph inventory diff: %v vs %v", m.GraphID2Path, b.manifest.GraphID2Path)
	}
	if !slices.Equal(propertyRows(m), propertyRows(b.manifest)) {
		t.Fatalf("property rows: %v vs %v", propertyRows(m), propertyRows(b.manifest))
	}
	if !reflect.DeepEqual(m.ForceExportScripts, b.manifest.ForceExportScripts) ||
		!sameElementValues(m.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs) {
		t.Fatalf("resource/forced export tables differ: %v / %v", m, b.manifest)
	}
	slices.Sort(m.ModuleDepend)
	if !slices.Equal(m.ModuleDepend, b.manifest.ModuleDepend) {
		t.Fatalf("modules: %v vs %v", m.ModuleDepend, b.manifest.ModuleDepend)
	}
	for id, path := range m.GraphID2Path {
		f := sourcePath(path)
		got := canonicalizer{ids: b.bindings, roles: roles}
		want := canonicalizer{ids: ids, roles: roles}
		a, errA := got.key(b.graphs[f[len("Assets/"):]], "Graph", "")
		v, errB := want.key(decodeFixture(t, filepath.Join(stockDir, id), "Graph"), "Graph", "")
		if errA != nil || errB != nil || !bytes.Equal(a, v) {
			t.Fatalf("graph parity failed for %s: %v / %v\ngot %s\nwant %s", path, errA, errB, a, v)
		}
	}
	destination := filepath.Join(t.TempDir(), "bundle")
	if err := b.writeBundle(destination, editorGen); err != nil {
		t.Fatal(err)
	}
	// Mutate only the owner of one property reference, keeping a valid
	// property ID for the other component in the row.
	d, err := buildDependencyIndex(b.assemblies, e, b.bindings)
	if err != nil {
		t.Fatal(err)
	}
	a, okA := e.findProp("Collider", "Arg0")
	other, okB := e.findProp("UIWidgetButton", "Arg0")
	if !okA || !okB || a.owner == other.owner || a.id == other.id {
		t.Fatal("missing independent property owners")
	}
	bad := newManifest()
	bad.ScriptDepend["graph"] = dependencyRow{PartialPropItems: map[string][]uint64{generation.U64s(other.owner): {a.id}}}
	if err := validatePropertyRows(bad, d); err == nil {
		t.Fatal("wrong EditorGen owner accepted")
	}
	facts := &graphFacts{properties: map[boundProperty]bool{{owner: other.owner, id: a.id}: true}}
	if _, err := d.graphRow(b.graphs["PartialProbe.fcg"], roles, e, facts); err == nil {
		t.Fatal("source dependency with a mismatched EditorGen owner accepted")
	}
	stockDep, err := buildDependencyIndex(stock, e, ids)
	if err != nil {
		t.Fatal(err)
	}
	if same, diff, missing := compareDependencyManifests(m, b.manifest, stockDep, d, ids, b.bindings); same != 1 || diff != 0 || missing != 0 {
		t.Fatalf("dependency rows differ: stock %v, candidate %v", m.ScriptDepend, b.manifest.ScriptDepend)
	}
	g := b.graphs["PartialProbe.fcg"]
	fns := wire.MsgList(g, wire.GraphFieldFunctions)
	stmts := wire.MsgList(fns[0], wire.FuncCallerFieldSubCallerData)
	read := wire.MsgFirst(wire.MsgList(stmts[0], wire.FuncCallerFieldParams)[1], wire.VarValueFieldFuncValue)
	prop := wire.MsgList(read, wire.FuncCallerFieldParams)[1]
	compare := canonicalizer{ids: b.bindings, roles: roles}
	old, _ := compare.key(g, "Graph", "")
	prop.V[wire.VarValueFieldInt64Value] = v64(other.id)
	mutated, _ := compare.key(g, "Graph", "")
	if bytes.Equal(old, mutated) {
		t.Fatal("substituting a valid Arg0 from another owner escaped the graph oracle")
	}
}

func TestDerivedIDsDoNotReusePinnedSlots(t *testing.T) {
	a := allocateWithEditor(&ProjectIndex{}, 100010, &editorSnapshot{reserved: map[uint64]bool{100011: true}})
	x := a.internType("List[int]", "List", []uint64{3})
	y := a.internType("List[string]", "List", []uint64{5})
	if x != 100012 || y != 100013 || x != a.internType("List[int]", "List", []uint64{3}) {
		t.Fatalf("bad derived IDs: %d %d", x, y)
	}
}

func TestStockEditorEvent(t *testing.T) {
	editorGen := os.Getenv("FC_TEST_DIG_EDITORGEN")
	e, bs, roles := loadBundleToolchain(t, editorGen)
	t.Setenv("FC_TEST_PVZ_EDITORGEN", editorGen)
	var name string
	var signature listenerSignature
	for _, candidate := range slices.Sorted(maps.Keys(e.events)) {
		sig := e.events[candidate]
		if len(sig.params) == 0 {
			name, signature = candidate, sig
			break
		}
	}
	if name == "" {
		t.Fatal("expected a zero-parameter EditorGen event for the stock fixture")
	}
	var enumName, member string
	for _, typ := range slices.Sorted(maps.Keys(e.enums)) {
		if e.enumTypes[e.types[typ]] != typ {
			continue
		}
		for _, item := range slices.Sorted(maps.Keys(e.enums[typ])) {
			if !e.enums[typ][item].isString {
				enumName, member = typ, item
				break
			}
		}
		if member != "" {
			break
		}
	}
	if member == "" {
		t.Fatal("expected a numeric EditorGen enum for the stock fixture")
	}
	assets := t.TempDir()
	code := fmt.Sprintf(`import "StdLibrary.fcc" as Standard
import %q as Generated
[platform_server]
static graph Probe {
  event %s() {}
  func Send() {
    BroadcastCustomEvent(Generated.%s, PlatformType.Server, List<object>{})
    BroadcastCustomEvent(Generated.%s, PlatformType.Server, List<object>{17})
  }
  func Choose(value int) string {
    if value == Generated.%s.%s {
      return VFXType.FrozenGrenade as string
    }
    return VFXType.Thunder as string
  }
}
`, signature.module, name, name, name, enumName, member)
	if err := os.WriteFile(filepath.Join(assets, "Probe.fcg"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Bare":       fmt.Sprintf("func Read() int { return %s.%s as int }", enumName, member),
		"Annotation": fmt.Sprintf("func Use(value %s) {}", enumName),
	}
	for _, id := range slices.Sorted(maps.Keys(e.enumTypes)) {
		typ := e.enumTypes[id]
		if id >= e.profile.Profile.Floor || e.enumStorage[typ] != scalarString {
			continue
		}
		items := slices.Sorted(maps.Keys(e.enums[typ]))
		if len(items) > 0 {
			cases["BelowFloor"] = fmt.Sprintf("func Read() string { return %s.%s as string }", typ, items[0])
			break
		}
	}
	for file, body := range cases {
		src := fmt.Sprintf("import %q as Generated\nstatic graph %s {\n  %s\n}\n", signature.module, file, body)
		if err := os.WriteFile(filepath.Join(assets, file+".fcg"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	stock := compileLabFixture(t, assets)
	b, err := generateBundle(mustIndex(t, assets), assets, bs, e, roles)
	if err != nil || len(b.diagnostics) != 0 {
		t.Fatalf("emit EditorGen event: %v diagnostics=%v", err, b.diagnostics)
	}
	gid, err := e.blobID("Probe.fcg")
	if err != nil {
		t.Fatal(err)
	}
	want := readScriptManifest(t, stock)
	got := b.manifest.ScriptDepend[gid].EventItems
	if !slices.Equal(got, []uint64{signature.id}) || !slices.Equal(got, want.ScriptDepend[gid].EventItems) {
		t.Fatalf("EditorGen events differ: candidate %v stock %v", got, want.ScriptDepend[gid].EventItems)
	}
	enumIDs := b.manifest.ScriptDepend[gid].EnumItems
	if !slices.Equal(enumIDs, []uint64{e.types[enumName]}) || !slices.Equal(enumIDs, want.ScriptDepend[gid].EnumItems) ||
		len(want.ElementEnumValueIDs) == 0 || !sameElementValues(want.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs) {
		t.Fatal("EditorGen enum dependency or dependent effect resources differ")
	}
	graphs := map[string]*wire.Msg{}
	files := append(slices.Sorted(maps.Keys(cases)), "Probe")
	for _, name := range files {
		file := name + ".fcg"
		id, err := e.blobID(file)
		if err != nil {
			t.Fatal(err)
		}
		graphs[file] = decodeFixture(t, filepath.Join(stock, id), "Graph")
		a, z := b.manifest.ScriptDepend[id], want.ScriptDepend[id]
		if !slices.Equal(a.ComponentItems, z.ComponentItems) || !slices.Equal(a.EnumItems, z.EnumItems) {
			t.Fatalf("%s compiler type references differ: candidate %v stock %v", file, a, z)
		}
	}
	canon := canonicalizer{ids: b.bindings, roles: roles}
	stats := compareCorpus(t, "Graph", b.graphs, graphs, canon, canon)
	if stats.matched != len(graphs) || stats.failures() != 0 {
		t.Fatalf("EditorGen event graph: %+v", stats)
	}
	if err := b.writeBundle(filepath.Join(t.TempDir(), "compiled"), editorGen); err != nil {
		t.Fatal("write bundle with paired EditorGen enum and event:", err)
	}
	code = strings.Replace(code, "Generated."+name+",", "Generated.NoSuchBodyIREvent,", 1)
	if err := os.WriteFile(filepath.Join(assets, "Probe.fcg"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	b, err = generateBundle(mustIndex(t, assets), assets, bs, e, roles)
	if err != nil || len(b.diagnostics) == 0 {
		t.Fatalf("unresolved EditorGen event identity escaped the binder: %v", err)
	}
}
