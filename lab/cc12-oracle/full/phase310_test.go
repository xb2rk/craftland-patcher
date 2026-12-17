package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestStockProjectLinksAndResources(t *testing.T) {
	for _, fixture := range []string{"links", "instances"} {
		t.Run(fixture, func(t *testing.T) { compareStockProjectLinks(t, fixture) })
	}
}

func compareStockProjectLinks(t *testing.T, fixture string) {
	editorGen := os.Getenv("FC_TEST_PVZ_EDITORGEN")
	e, bs, roles := loadBundleToolchain(t, editorGen)
	assets := filepath.Join("testdata", fixture)
	stock := compileLabFixture(t, assets)
	b, err := generateBundle(mustIndex(t, assets), assets, bs, e, roles)
	if err != nil || len(b.diagnostics) != 0 {
		t.Fatalf("emit linked fixture: %v diagnostics=%v", err, b.diagnostics)
	}
	asms := stockAssemblies(t, stock)
	ids, err := assemblyBindings(asms)
	if err != nil {
		t.Fatal(err)
	}
	if err = bindEditorIDs(ids, e); err != nil {
		t.Fatal(err)
	}
	manifest := readScriptManifest(t, stock)
	graphs := map[string]*wire.Msg{}
	for gid, path := range manifest.GraphID2Path {
		graphs[sourcePath(path)] = decodeFixture(t, filepath.Join(stock, gid), "Graph")
	}
	if len(graphs) != 2 || len(b.graphs) != 2 {
		t.Fatal("missing linked graphs")
	}
	if err = bindStockReceiverTypes(graphs, ids, e.profile.Symbol.Seed); err != nil {
		t.Fatal(err)
	}
	for file, g := range b.graphs {
		a, _ := (canonicalizer{ids: b.bindings, roles: roles}).key(g, "Graph", "")
		v, _ := (canonicalizer{ids: ids, roles: roles}).key(graphs[sourcePath(displayPath(file))], "Graph", "")
		if !bytes.Equal(a, v) {
			i := 0
			for i < len(a) && i < len(v) && a[i] == v[i] {
				i++
			}
			t.Fatalf("%s graph diff at %d:\n ours %s\nstock %s", file, i, a[max(0, i-70):min(len(a), i+315)], v[max(0, i-70):min(len(v), i+315)])
		}
	}
	from, _ := e.blobID("Probe.fcg")
	to, _ := e.blobID("Peer.fcg")
	if !slices.Contains(b.manifest.ScriptDepend[from].Scripts, to) || !slices.Contains(manifest.ScriptDepend[from].Scripts, to) {
		t.Fatal("missing cross-graph dependency")
	}
	if !slices.Equal(propertyRows(b.manifest), propertyRows(manifest)) {
		t.Fatal("linked graph changed the partial-property dependency")
	}
	stockDeps, err := buildDependencyIndex(asms, e, ids)
	if err != nil {
		t.Fatal(err)
	}
	candidateDeps, err := buildDependencyIndex(b.assemblies, e, b.bindings)
	if err != nil {
		t.Fatal(err)
	}
	want, validStock := canonicalDependencyRow(manifest.ScriptDepend[from], stockDeps, ids)
	got, validCandidate := canonicalDependencyRow(b.manifest.ScriptDepend[from], candidateDeps, b.bindings)
	if !validStock || !validCandidate || !want.equal(got) {
		t.Fatalf("linked dependency row mismatch: stock %+v, candidate %+v", want, got)
	}
	var operand *wire.Msg
	if err := walkCallers(b.graphs["Probe.fcg"], "Graph", func(f *wire.Msg) error {
		op, _ := wire.MsgVar(f, wire.FuncCallerFieldType)
		if op == opInvokeGraphFunc && operand == nil {
			operand = wire.MsgList(f, wire.FuncCallerFieldParams)[1]
		}
		return nil
	}); err != nil || operand == nil {
		t.Fatal("missing graph link", err)
	}
	// Even an allowed graph ID cannot be substituted while retaining the
	// original callee declaration. Permit the wrong edge to isolate that gate.
	row := b.manifest.ScriptDepend[from]
	row.Scripts = append(row.Scripts, from)
	b.manifest.ScriptDepend[from] = row
	operand.V[wire.VarValueFieldStringValue] = s1(from)
	if err := b.validateGraphLinks(); err == nil {
		t.Fatal("accepted valid graph ID for the wrong callee declaration")
	}
}

func TestStockCollectionsAndAssignments(t *testing.T) {
	for _, fixture := range []string{"collections", "collectionwrites", "outargs"} {
		t.Run(fixture, func(t *testing.T) { compareStockSingleGraph(t, fixture) })
	}
}

func compareStockSingleGraph(t *testing.T, fixture string) {
	e, bs, roles := loadBundleToolchain(t, os.Getenv("FC_TEST_PVZ_EDITORGEN"))
	assets := filepath.Join("testdata", fixture)
	stock := compileLabFixture(t, assets)
	b, err := generateBundle(mustIndex(t, assets), assets, bs, e, roles)
	if err != nil || len(b.diagnostics) != 0 {
		t.Fatalf("collection fixture: %v diagnostics=%v", err, b.diagnostics)
	}
	if len(b.graphs) != 1 {
		t.Fatal("expected one collection graph")
	}
	manifest := readScriptManifest(t, stock)
	if !sameElementValues(manifest.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs) {
		t.Fatalf("resource initializer dependencies differ: stock=%v candidate=%v", manifest.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs)
	}
	gid, err := e.blobID("Probe.fcg")
	if err != nil {
		t.Fatal(err)
	}
	stockGraph := decodeFixture(t, filepath.Join(stock, gid), "Graph")
	stockIDs := bindings{}
	if err := bindEditorIDs(stockIDs, e); err != nil {
		t.Fatal(err)
	}
	stockDeps, err := buildDependencyIndex(nil, e, stockIDs)
	if err != nil {
		t.Fatal(err)
	}
	candidateDeps, err := buildDependencyIndex(b.assemblies, e, b.bindings)
	if err != nil {
		t.Fatal(err)
	}
	if _, diff, missing := compareDependencyManifests(manifest, b.manifest, stockDeps, candidateDeps, stockIDs, b.bindings); diff != 0 || missing != 0 {
		t.Fatalf("collection dependency rows differ: stock=%v candidate=%v", manifest.ScriptDepend, b.manifest.ScriptDepend)
	}
	candidate := canonicalizer{ids: b.bindings, roles: roles}
	oracle := canonicalizer{ids: stockIDs, roles: roles}
	diff := compareCorpus(t, "Graph", b.graphs, map[string]*wire.Msg{"Probe.fcg": stockGraph}, candidate, oracle)
	if diff.matched != 1 || diff.failures() != 0 {
		graphKey, _ := candidate.key(b.graphs["Probe.fcg"], "Graph", "")
		stockKey, _ := oracle.key(stockGraph, "Graph", "")
		t.Logf("first graph difference: %s", firstCanonicalDifference(stockKey, graphKey, "Graph"))
		fields := map[string]*wire.Msg{}
		for _, f := range wire.MsgList(stockGraph, wire.GraphFieldVariables) {
			fields[wire.MsgStr(f, wire.VarDefFieldName)] = f
		}
		for _, f := range wire.MsgList(b.graphs["Probe.fcg"], wire.GraphFieldVariables) {
			name := wire.MsgStr(f, wire.VarDefFieldName)
			a, _ := candidate.key(f, "VarDef", "")
			z, _ := oracle.key(fields[name], "VarDef", "")
			if !bytes.Equal(a, z) {
				t.Logf("field %s differs: candidate %s, stock %s", name, a, z)
			}
		}
		want := map[string]*wire.Msg{}
		for _, f := range wire.MsgList(stockGraph, wire.GraphFieldFunctions) {
			want[wire.MsgStr(f, wire.FuncCallerFieldName)] = f
		}
		for _, f := range wire.MsgList(b.graphs["Probe.fcg"], wire.GraphFieldFunctions) {
			name := wire.MsgStr(f, wire.FuncCallerFieldName)
			a, _ := candidate.key(f, "FuncCaller", "")
			z, _ := oracle.key(want[name], "FuncCaller", "")
			if !bytes.Equal(a, z) {
				i := 0
				for i < min(len(a), len(z)) && a[i] == z[i] {
					i++
				}
				t.Logf("%s function differs at %s:\n candidate %s\n stock %s", name, firstCanonicalDifference(z, a, "FuncCaller"),
					a[max(i-65, 0):min(i+165, len(a))], z[max(i-65, 0):min(i+165, len(z))])
			}
		}
		t.Fatalf("collection graph does not match: %+v", diff)
	}
}
