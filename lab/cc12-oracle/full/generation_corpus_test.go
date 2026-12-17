package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"craftland/internal/generation"
	"craftland/lab/cc12-oracle/full/wire"
)

func TestGenerationCorpus(t *testing.T) {
	assets, stockDir, editorGen := os.Getenv("FC_TEST_INDEX_ROOT"), os.Getenv("FC_PHASE3_STOCK_DIR"), os.Getenv("FC_PHASE3_EDITORGEN")
	if assets == "" || stockDir == "" || editorGen == "" {
		t.Skip("set FC_TEST_INDEX_ROOT, FC_PHASE3_STOCK_DIR and FC_PHASE3_EDITORGEN")
	}
	compareGenerationCorpus(t, assets, stockDir, editorGen, os.Getenv("FC_PHASE3_CANDIDATE_DIR"))
}

func TestGenerationProjectCorpus(t *testing.T) {
	root := os.Getenv("FC_PHASE3_PROJECT_ROOT")
	if root == "" {
		t.Skip("set FC_PHASE3_PROJECT_ROOT to a Craftland project with paired EditorGen")
	}
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" {
		t.Fatal("set FC_TEST_COMPILER to the reviewed stock compiler")
	}
	editorGen := os.Getenv("FC_PHASE3_EDITORGEN")
	if editorGen == "" {
		editorGen = filepath.Join(root, "Temp", "UGCLanguage", "editorGen")
	}
	assets := filepath.Join(root, "Assets")
	staged, stockDir, stagedGen := compileStockSources(t, exe, assets, editorGen)
	compareGenerationCorpus(t, staged, stockDir, stagedGen, "")
}

func compareGenerationCorpus(t *testing.T, assets, stockDir, editorGen, candidateDir string) {
	t.Helper()
	e, bs, roles := loadBundleToolchain(t, editorGen)
	idx := mustIndex(t, assets)
	var b *labBundle
	if candidateDir != "" {
		b = readWrittenBundle(t, candidateDir, editorGen, idx, e, bs)
	} else {
		var err error
		b, err = generateBundleMode(idx, assets, bs, e, roles, os.Getenv("FC_PHASE3_DEBUG") == "1")
		if err != nil {
			t.Fatal("candidate bundle:", err)
		}
	}
	stored := readScriptManifest(t, stockDir)
	asms := stockAssemblies(t, stockDir)
	stockIDs, err := assemblyBindings(asms)
	if err != nil {
		t.Fatal("stock bindings:", err)
	}
	if err = bindEditorIDs(stockIDs, e); err != nil {
		t.Fatal("stock EditorGen bindings:", err)
	}
	if err = bindAssemblyGenerics(asms, stockIDs, bs); err != nil {
		t.Fatal("stock generic declarations:", err)
	}
	if err = bs.bindPropertyNames(stockIDs); err != nil {
		t.Fatal("stock builtin property bindings:", err)
	}
	if err = bindStockEventTypes(idx, asms, stockIDs, e.profile.Symbol.Seed); err != nil {
		// A rejected witness is an independent failure, but preserve the
		// rest of the differential report for diagnosis.
		t.Error("stock type witnesses:", err)
	}
	want := canonicalizer{stockIDs, roles, map[string]bool{}}
	got := canonicalizer{b.bindings, roles, map[string]bool{}}
	assembly := compareCorpus(t, "Assembly", b.assemblies, asms, got, want)
	graphs := corpusGraphs(t, stockDir, stored)
	emitted := map[string]*wire.Msg{}
	for p, g := range b.graphs {
		emitted[sourcePath(displayPath(p))] = g
	}
	if err := bindStockReceiverTypes(graphs, stockIDs, e.profile.Symbol.Seed); err != nil {
		t.Error("stock receiver witness:", err)
	}
	if err := bindStockReturnTypes(graphs, idx, bs, e, stockIDs); err != nil {
		t.Error("stock return-type witness:", err)
	}
	graph := compareCorpus(t, "Graph", emitted, graphs, got, want)
	deps, err := buildDependencyIndex(b.assemblies, e, b.bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePropertyRows(b.manifest, deps); err != nil {
		t.Fatal(err)
	}
	stockDeps, err := buildDependencyIndex(asms, e, stockIDs)
	if err != nil {
		t.Fatal(err)
	}
	if err = validatePropertyRows(stored, stockDeps); err != nil {
		t.Error("stock manifest owner checks:", err)
	}
	propertyPass, propertyDiff, propertyMissing := comparePropertyManifests(stored, b.manifest, stockDeps, deps)
	rowPass, rowDiff, rowMissing := compareDependencyManifests(stored, b.manifest, stockDeps, deps, stockIDs, b.bindings)
	modules := sameStrings(stored.ModuleDepend, b.manifest.ModuleDepend)
	force := reflect.DeepEqual(stored.ForceExportScripts, b.manifest.ForceExportScripts)
	resources := sameElementValues(stored.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs)
	t.Logf("paired seed=%d editor-properties=%d derived-types=%d diagnostics=%d", e.profile.Symbol.Seed, len(e.props), len(b.alloc.derived), len(b.diagnostics))
	t.Logf("assembly canonical: stock=%d candidate=%d %+v", len(asms), len(b.assemblies), assembly)
	t.Logf("graph canonical: stock=%d candidate=%d %+v unproved operands stock=%d candidate=%d", len(graphs), len(emitted), graph, len(want.unproven), len(got.unproven))
	t.Logf("manifest property rows: matched=%d different=%d missing=%d candidate-edges=%d stock-edges=%d", propertyPass, propertyDiff, propertyMissing, len(propertyRows(b.manifest)), len(propertyRows(stored)))
	t.Logf("manifest dependency rows: matched=%d different=%d missing=%d module-parity=%t force-export-parity=%t resource-parity=%t", rowPass, rowDiff, rowMissing, modules, force, resources)
	if candidateDir != "" {
		verifyWrittenPropertySites(t, stored, graphs, emitted, stockDeps, deps, e)
	}
	if os.Getenv("FC_PHASE3_GAP_REPORT") == "1" {
		reportCorpusGaps(t, b, graphs, emitted, stored, stockDeps, deps, stockIDs, roles)
	}
	if graph.failures()+assembly.failures()+propertyDiff+propertyMissing+rowDiff+rowMissing+len(b.diagnostics)+len(want.unproven)+len(got.unproven) != 0 || !modules || !force || !resources {
		t.Fatal("generation parity gate failed")
	}
}

func corpusGraphs(t *testing.T, dir string, manifest scriptManifest) map[string]*wire.Msg {
	t.Helper()
	graphs := map[string]*wire.Msg{}
	for id, path := range manifest.GraphID2Path {
		p := sourcePath(path)
		if !filepath.IsLocal(id) || filepath.Base(id) != id || generation.BlobSourcePath(id) != path || graphs[p] != nil {
			t.Fatalf("unproved graph binding %s in %s: %s", id, dir, path)
		}
		g := decodeFixture(t, filepath.Join(dir, id), "Graph")
		if wire.MsgStr(g, wire.GraphFieldID) != id {
			t.Fatalf("graph ID differs from manifest in %s: %s", dir, p)
		}
		graphs[p] = g
	}
	return graphs
}

func sameStrings(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func comparePropertyManifests(stock, candidate scriptManifest, before, after dependencyIndex) (matched, different, missing int) {
	byPath := map[string]dependencyRow{}
	for graph, p := range candidate.GraphID2Path {
		byPath[sourcePath(p)] = candidate.ScriptDepend[graph]
	}
	// Count an added property row as a difference too.
	for id, path := range stock.GraphID2Path {
		row, has := byPath[sourcePath(path)]
		a := stock.ScriptDepend[id].PartialPropItems
		if len(a) == 0 && len(row.PartialPropItems) == 0 {
			continue
		}
		if !has {
			missing++
			continue
		}
		expected, validA := namedProps(a, before)
		got, validB := namedProps(row.PartialPropItems, after)
		if !validA || !validB || !slices.Equal(expected, got) {
			different++
		} else {
			matched++
		}
		delete(byPath, sourcePath(path))
	}
	for _, row := range byPath {
		if len(row.PartialPropItems) > 0 {
			different++
		}
	}
	return
}

func namedProps(in map[string][]uint64, d dependencyIndex) ([]string, bool) {
	var props []string
	for name, ids := range in {
		owner, e := strconv.ParseUint(name, 10, 64)
		if e != nil {
			return nil, false
		}
		for _, id := range ids {
			p, ok := d.props[id]
			if !ok || p.owner != owner {
				return nil, false
			}
			props = append(props, p.ownerName+"."+p.name)
		}
	}
	slices.Sort(props)
	return props, true
}

type canonicalDependency struct {
	scripts, componentTypes, props, enums, events []string
}

func (d canonicalDependency) equal(other canonicalDependency) bool {
	return slices.Equal(d.scripts, other.scripts) &&
		slices.Equal(d.componentTypes, other.componentTypes) &&
		slices.Equal(d.props, other.props) &&
		slices.Equal(d.enums, other.enums) &&
		slices.Equal(d.events, other.events)
}

func canonicalDependencyRow(r dependencyRow, d dependencyIndex, ids bindings) (canonicalDependency, bool) {
	var result canonicalDependency
	var ok bool
	result.props, ok = namedProps(r.PartialPropItems, d)
	if !ok {
		return result, false
	}
	for _, id := range r.Scripts {
		path := generation.BlobSourcePath(id)
		if path == "" {
			return result, false
		}
		result.scripts = append(result.scripts, sourcePath(path))
	}
	slices.Sort(result.scripts)
	result.scripts = slices.Compact(result.scripts)
	for _, group := range []struct {
		values []uint64
		names  map[uint64]string
		output *[]string
	}{
		{r.ComponentItems, ids[typeSpace], &result.componentTypes},
		{r.EnumItems, ids[typeSpace], &result.enums},
		{r.EventItems, ids[eventSpace], &result.events},
	} {
		for _, id := range group.values {
			n := group.names[id]
			if n == "" {
				return result, false
			}
			*group.output = append(*group.output, n)
		}
		slices.Sort(*group.output)
	}
	return result, true
}

func compareDependencyManifests(stock, candidate scriptManifest, before, after dependencyIndex, stockIDs, candidateIDs bindings) (matched, different, missing int) {
	rows := map[string]dependencyRow{}
	for id, row := range candidate.ScriptDepend {
		rows[sourcePath(generation.BlobSourcePath(id))] = row
	}
	for id, row := range stock.ScriptDepend {
		p := sourcePath(generation.BlobSourcePath(id))
		actual, ok := rows[p]
		if !ok {
			missing++
			continue
		}
		a, aOK := canonicalDependencyRow(row, before, stockIDs)
		b, bOK := canonicalDependencyRow(actual, after, candidateIDs)
		if !aOK || !bOK || !a.equal(b) {
			different++
		} else {
			matched++
		}
		delete(rows, p)
	}
	different += len(rows)
	return
}
