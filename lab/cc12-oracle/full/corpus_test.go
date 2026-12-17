package main

import (
	"craftland/lab/cc12-oracle/full/wire"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type corpusCounts struct {
	matched, mismatched, missing, extra, invalid int
}

func (s corpusCounts) failures() int {
	return s.mismatched + s.missing + s.extra + s.invalid
}

func TestEmitGraphCorpus(t *testing.T) {
	assets, stockDir, builtin := os.Getenv("FC_TEST_INDEX_ROOT"), os.Getenv("FC_PHASE3_STOCK_DIR"), os.Getenv("FC_TEST_BUILTIN_SYMBOL")
	if assets == "" || stockDir == "" || builtin == "" {
		t.Skip("set FC_TEST_INDEX_ROOT, FC_PHASE3_STOCK_DIR, FC_TEST_BUILTIN_SYMBOL")
	}
	idx := mustIndex(t, assets)
	bs, err := loadBuiltinSymbol(builtin)
	if err != nil {
		t.Fatal(err)
	}
	if err := loadCallables(filepath.Dir(builtin), bs); err != nil {
		t.Fatal(err)
	}
	roles, err := bs.operandRoles(corpusProfileRoles(t, builtin))
	if err != nil {
		t.Fatal(err)
	}
	alloc := allocate(idx, 100010)
	unresolved := map[string]bool{}
	emit := &emitCtx{alloc: alloc, bs: bs, unresolved: unresolved}
	candidate := map[string]*wire.Msg{}
	for _, path := range idx.Order {
		emit.file = path
		if asm := emitAssemblyForFile(idx.Files[path], emit); asm != nil {
			blob, err := encodeCandidate(asm, "Assembly")
			if err != nil {
				t.Fatalf("invalid assembly %s: %v", path, err)
			}
			candidate[path] = wire.DecodeMsg(blob, "Assembly")
		}
	}
	stock := stockAssemblies(t, stockDir)
	stockIDs, err := assemblyBindings(stock)
	if err != nil {
		t.Fatal("stock bindings:", err)
	}
	candidateIDs, err := assemblyBindings(candidate)
	if err != nil {
		t.Fatal("candidate bindings:", err)
	}
	want := canonicalizer{stockIDs, roles, map[string]bool{}}
	got := canonicalizer{candidateIDs, roles, map[string]bool{}}
	propBindingsMatch := sameBindingNames(stockIDs[propSpace], candidateIDs[propSpace])
	asms := compareCorpus(t, "Assembly", candidate, stock, got, want)

	m := struct{ GraphID2Path map[string]string }{}
	if err := json.Unmarshal(mustRead(filepath.Join(stockDir, "ScriptManifest.json")), &m); err != nil || len(m.GraphID2Path) == 0 {
		t.Fatal("missing or invalid stock manifest", err)
	}
	stockGraphs := map[string]*wire.Msg{}
	for id, path := range m.GraphID2Path {
		path = sourcePath(path)
		if !filepath.IsLocal(id) || filepath.Base(id) != id || !strings.HasPrefix(path, "Assets/") || stockGraphs[path] != nil {
			t.Fatalf("invalid or duplicate graph identity %q at %q", id, path)
		}
		g := decodeFixture(t, filepath.Join(stockDir, id), "Graph")
		if wire.MsgStr(g, wire.GraphFieldID) != id {
			t.Fatalf("stock graph ID disagrees with manifest: %q", id)
		}
		stockGraphs[path] = g
	}

	graphs := map[string]*wire.Msg{}
	invalid := 0
	for _, file := range idx.Order {
		if filepath.Ext(file) != ".fcg" {
			continue
		}
		root, _, errors := parsePositioned(string(mustRead(filepath.Join(assets, filepath.FromSlash(file)))))
		if errors != 0 {
			invalid++
			continue
		}
		path := sourcePath(displayPath(file))
		g := emitGraphFile(idx.Files[file], root, alloc, bs, idx, unresolved)
		if g == nil || wire.MsgStr(g, wire.GraphFieldID) != graphRegistrationID(file) {
			invalid++
			continue
		}
		// Compare the wire output, including encode/decode behavior.
		blob, err := encodeCandidate(g, "Graph")
		if err != nil {
			invalid++
			if invalid <= 3 {
				t.Logf("invalid graph %s: %v", file, err)
			}
			continue
		}
		graphs[path] = wire.DecodeMsg(blob, "Graph")
	}
	results := compareCorpus(t, "Graph", graphs, stockGraphs, got, want)
	results.invalid = invalid
	t.Logf("assembly canonical: stock=%d emitted=%d %+v", len(stock), len(candidate), asms)
	t.Logf("declared owner.property: stock=%d emitted=%d names_match=%t", len(stockIDs[propSpace]), len(candidateIDs[propSpace]), propBindingsMatch)
	t.Logf("graph canonical: stock=%d emitted=%d %+v unresolved=%d", len(stockGraphs), len(graphs), results, len(unresolved))
	t.Logf("unproven generation operands in compared graphs: stock=%d emitted=%d", len(want.unproven), len(got.unproven))
	if os.Getenv("FC_PHASE3_REPORT_ONLY") == "1" {
		t.Log("REPORT ONLY: parity is not a test verdict")
		return
	}
	if results.failures()+asms.failures() != 0 || len(unresolved)+len(want.unproven)+len(got.unproven) != 0 || !propBindingsMatch {
		t.Fatal("emitter parity gate failed")
	}
}

func sameBindingNames(a, b map[uint64]string) bool {
	names := func(in map[uint64]string) map[string]bool {
		out := map[string]bool{}
		for _, name := range in {
			out[name] = true
		}
		return out
	}
	return reflect.DeepEqual(names(a), names(b))
}

func stockAssemblies(t *testing.T, dir string) map[string]*wire.Msg {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.fccb"))
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]*wire.Msg{}
	for _, p := range paths {
		asm := decodeFixture(t, p, "Assembly")
		key := strings.TrimPrefix(sourcePath(wire.MsgStr(asm, 5)), "Assets/")
		if key == "" || result[key] != nil {
			t.Fatalf("assembly path missing or duplicated: %s", p)
		}
		result[key] = asm
	}
	return result
}

func corpusProfileRoles(t *testing.T, builtin string) map[string]operandRole {
	t.Helper()
	// Consume the same compiler contract as the wrapper without vendoring
	// a second table of API names or numeric opcodes inside the lab module.
	var profiles []struct {
		Toolchain struct{ Mirror string }
		Roles     map[string]operandRole
	}
	data := mustRead("../../../internal/generation/profiles.json")
	if err := json.Unmarshal(data, &profiles); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(mustRead(builtin)))
	for _, profile := range profiles {
		if profile.Toolchain.Mirror == digest {
			return profile.Roles
		}
	}
	t.Fatalf("unreviewed builtin mirror: %s", digest)
	return nil
}

func decodeFixture(t *testing.T, path, schema string) *wire.Msg {
	t.Helper()
	data := wire.UnwrapBlob(mustRead(path))
	if len(data) == 0 || !reflect.DeepEqual(wire.EncodeFields(wire.ParseFields(data)), data) {
		t.Fatalf("invalid %s blob: %s", schema, path)
	}
	return wire.DecodeMsg(data, schema)
}

func compareCorpus(t *testing.T, schema string, generated, stock map[string]*wire.Msg, got, want canonicalizer) corpusCounts {
	t.Helper()
	stats := corpusCounts{}
	var families map[string]int
	if os.Getenv("FC_PHASE3_GAP_REPORT") == "1" {
		families = map[string]int{}
	}
	for _, path := range slices.Sorted(maps.Keys(stock)) {
		expected := stock[path]
		actual, ok := generated[path]
		if !ok {
			stats.missing++
			continue
		}
		a, errA := got.key(actual, schema, "")
		b, errB := want.key(expected, schema, "")
		if errA != nil || errB != nil {
			t.Fatalf("%s %q canonicalization: %v / %v", schema, path, errA, errB)
		}
		if !reflect.DeepEqual(a, b) {
			stats.mismatched++
			if families != nil {
				families[firstCanonicalDifference(b, a, schema)]++
			}
			if stats.mismatched <= 3 || families != nil && os.Getenv("FC_PHASE3_GAP_SITES") == "1" {
				t.Logf("%s differs: %s (%d vs %d canonical bytes)", schema, path, len(a), len(b))
			}
			if families != nil && os.Getenv("FC_PHASE3_GAP_SITES") == "1" {
				t.Logf("first difference at %s: %s", path, canonicalDifference(b, a, schema, true))
			}
		} else {
			stats.matched++
		}
	}
	for path := range generated {
		if stock[path] == nil {
			stats.extra++
		}
	}
	if families != nil {
		t.Logf("first %s mismatch by schema and field: %v", schema, mostFrequent(families, 16))
	}
	return stats
}
