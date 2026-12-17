package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestWrittenStockGenerationBindings(t *testing.T) {
	dir, editorGen := os.Getenv("FC_PHASE3_STOCK_DIR"), os.Getenv("FC_PHASE3_EDITORGEN")
	if dir == "" || editorGen == "" {
		t.Skip("set FC_PHASE3_STOCK_DIR and FC_PHASE3_EDITORGEN")
	}
	editor, _, _ := loadBundleToolchain(t, editorGen)
	if err := editor.validateOutput(dir, editorGen); err != nil {
		t.Fatal("stock on-disk bindings:", err)
	}
}

// Compare the bundle that was timed on disk. The existing in-memory
// replay does not exercise the emitter's file encoding and publication.
func readWrittenBundle(t *testing.T, dir, editorGen string, idx *ProjectIndex, e *editorSnapshot, bs *builtinSymbol) *labBundle {
	t.Helper()
	var identity struct {
		Profile string
		Seed    uint64
		Files   map[string]string
		Types   []derivedType
		Sources map[string]string
		Debug   bool
	}
	if err := json.Unmarshal(mustRead(filepath.Join(dir, "LabGeneration.json")), &identity); err != nil {
		t.Fatal("candidate generation metadata:", err)
	}
	if identity.Profile != e.profile.ProfileHash || identity.Debug != (os.Getenv("FC_PHASE3_DEBUG") == "1") ||
		identity.Seed != allocateWithEditor(idx, e.profile.Symbol.Seed, e).SeedEff ||
		!maps.Equal(identity.Files, e.files) || len(identity.Sources) != len(idx.Files) {
		t.Fatal("candidate generation inputs do not match the corpus")
	}
	for file, source := range idx.Files {
		if identity.Sources[file] != source.sourceDigest {
			t.Fatalf("candidate source digest differs for %s", file)
		}
	}
	if err := e.validateOutput(dir, editorGen); err != nil {
		t.Fatal("candidate on-disk bindings:", err)
	}
	b := &labBundle{
		editor: e, alloc: &allocResult{derived: map[string]derivedType{}},
		graphs: map[string]*wire.Msg{}, assemblies: stockAssemblies(t, dir),
		manifest: readScriptManifest(t, dir),
	}
	for path, graph := range corpusGraphs(t, dir, b.manifest) {
		b.graphs[strings.TrimPrefix(path, "Assets/")] = graph
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(b.graphs)+len(b.assemblies)+2 {
		t.Fatal("unexpected extra output in candidate bundle")
	}
	b.bindings, err = assemblyBindings(b.assemblies)
	if err != nil {
		t.Fatal("candidate assembly bindings:", err)
	}
	if err := bindEditorIDs(b.bindings, e); err != nil {
		t.Fatal("candidate EditorGen bindings:", err)
	}
	if err := bindAssemblyGenerics(b.assemblies, b.bindings, bs); err != nil {
		t.Fatal("candidate assembly generic types:", err)
	}
	if err := bs.bindPropertyNames(b.bindings); err != nil {
		t.Fatal("candidate builtin property bindings:", err)
	}
	for _, typ := range identity.Types {
		if typ.Key == "" || typ.ID < identity.Seed || b.alloc.derived[typ.Key].ID != 0 {
			t.Fatalf("invalid or duplicate candidate derived type: %+v", typ)
		}
		if err := b.bindings.bind(typeSpace, typ.ID, "struct:"+typ.Key); err != nil {
			t.Fatal("candidate derived type bindings:", err)
		}
		b.alloc.derived[typ.Key] = typ
	}
	if err := b.validateGraphLinks(); err != nil {
		t.Fatal("candidate graph links:", err)
	}
	t.Log("candidate decoded from timed output directory")
	return b
}

func verifyWrittenPropertySites(t *testing.T, manifest scriptManifest, stock, candidate map[string]*wire.Msg, before, after dependencyIndex, e *editorSnapshot) {
	t.Helper()
	seen, matched := 0, 0
	for id, raw := range manifest.GraphID2Path {
		p := sourcePath(raw)
		edges, ok := namedProps(manifest.ScriptDepend[id].PartialPropItems, before)
		if !ok {
			t.Fatalf("unproved stock property edges for %s", p)
		}
		for _, edge := range edges {
			if len(propertySites(stock[p], before, edge, e)) == 0 {
				continue
			}
			seen++
			if len(propertySites(candidate[p], after, edge, e)) == 0 {
				t.Errorf("candidate wire has no operand for %s in %s", edge, p)
				continue
			}
			matched++
		}
	}
	t.Logf("candidate wire owner/PropID edges: %d/%d", matched, seen)
}
