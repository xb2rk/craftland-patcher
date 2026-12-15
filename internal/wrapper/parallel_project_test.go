package wrapper

import (
	"bytes"
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Run explicitly with FC_BENCH_PROJECT. Both legs start from one pristine
// compiler snapshot and the same two comment edits. Measure the merge only.
func TestProjectParallelAB(t *testing.T) {
	project := os.Getenv("FC_BENCH_PROJECT")
	if project == "" {
		t.Skip("optional PVZ compiler benchmark")
	}
	cold := time.Now()
	dir := compileProjectCopy(t, project)
	t.Log("cold with staging", time.Since(cold))
	compiler := os.Getenv("FC_TEST_COMPILER")
	clean := filepath.Join(dir, compiledDirName)
	egen := filepath.Join(dir, "Temp", "UGCLanguage", editorGenDirName)
	prev := filepath.Join(t.TempDir(), "baseline")
	hashes, ok := fileHashes(dir, []string{"Assets"})
	if !ok {
		t.Fatal("hash inputs")
	}
	meta := Meta{Cwd: dir, Key: "bench", RegHash: generation.RegFingerprint(dir, egen), CompilerHash: generation.CompilerHashOf(compiler), GenerationToken: generation.GenerationTokenOfEgen(egen)}
	if !storeSnapshot(prev, meta, hashes, clean, egen, nil, nil, merge.NormalizedContractHashes(dir)) {
		t.Fatal("snapshot")
	}
	for _, name := range []string{"UI/Client_PopupService.fcg", "UI/Server_UIInventory.fcg"} {
		path := filepath.Join(dir, "Assets", "Scripts", name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(b, []byte("\n// parallel replay\n")...), 0644); err != nil {
			t.Fatal(err)
		}
	}
	now, ok := fileHashes(dir, []string{"Assets"})
	if !ok {
		t.Fatal("rehash")
	}
	t.Setenv("FCC_ADAPTIVE", "0")
	t.Setenv("FCC_V2_PARALLEL_WORKERS", "2")
	var reference map[string]string
	var refManifest map[string]any
	refRaw := map[string][]byte{}
	baselineProps := generation.PropNameIndex(clean)
	for _, mode := range []string{"0", "1", "1", "0", "0", "1"} {
		t.Setenv(envParallelIso, mode)
		start := time.Now()
		merged, _, _, v, d := tryMergeServe(generation.ProcessGeneration.Load(), dir, nil, nil, clean, egen, prev, compiler, hashes, now)
		t.Logf("parallel=%s wall=%v verdict=%s shards=%v used=%v fallback=%v", mode, time.Since(start), v, d["parallelIsoShards"], d["parallelIso"], d["parallelIsoFallback"])
		t.Logf("stub=%v iso=%v shardWallMs=%v compilersSec=%v indexMs=%v mergeMs=%v unionMs=%v oracleMs=%v cleanupMs=%v", d["stubSec"], d["isoSec"], d["shardWallMs"], d["shardCompilerSec"], d["shardIndexMs"], d["shardMergeMs"], d["shardUnionMs"], d["shardOracleMs"], d["shardCleanupMs"])
		if v != merge.VerdictPass || (mode == "1" && d["parallelIso"] != true) {
			t.Fatal(d)
		}
		if err := validateReplication(merged); err != nil {
			t.Fatal(err)
		}
		m, err := generation.LoadManifest(filepath.Join(merged, scriptManifestName))
		if err != nil {
			t.Fatal(err)
		}
		props := generation.PropNameIndex(merged)
		maps, events := generation.BuildGenMaps(merged), generation.EventIndexByID(merged)
		if refManifest == nil {
			refManifest = m
		} else if merge.CanonicalManifestString(m) != merge.CanonicalManifestString(refManifest) {
			t.Error("canonical manifest drift")
		}
		actual := map[string]string{}
		for gid, rel := range generation.GraphID2Path(m) {
			if filepath.Ext(rel) != ".fcg" {
				continue
			}
			data := compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(merged, gid)))
			before := compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(clean, gid)))
			if len(data) == 0 || len(before) == 0 {
				t.Fatalf("missing graph %s", rel)
			}
			if bytes.Equal(data, before) {
				actual[rel] = "unchanged"
				continue
			}
			if !sameReplication(generation.ProcessGeneration.Load(), compwire.DecodeMsg(data, "Graph"), compwire.DecodeMsg(before, "Graph"), props, baselineProps) {
				t.Fatalf("replication mismatch %s", rel)
			}

			actual[rel] = merge.CanonGraphStr(generation.ProcessGeneration.Load(), compwire.DecodeMsg(data, "Graph"), maps, props, events)
			if raw, ok := refRaw[rel]; !ok {
				refRaw[rel] = data
			} else if !bytes.Equal(raw, data) {
				a, b := compwire.ParseFields(raw), compwire.ParseFields(data)
				diff := map[int]bool{}
				for i, f := range a {
					if i >= len(b) || !reflect.DeepEqual(f, b[i]) {
						if !diff[f.Num] && f.Num == compwire.GraphFieldVariables && i < len(b) {
							av, bv := compwire.DecodeMsg(f.Data, "VarDef"), compwire.DecodeMsg(b[i].Data, "VarDef")
							t.Logf("variable %s vs %s, id %s vs %s, type %v vs %v", compwire.MsgStr(av, 2), compwire.MsgStr(bv, 2), compwire.MsgStr(av, 1), compwire.MsgStr(bv, 1), merge.ReprVarLocal(av, 3), merge.ReprVarLocal(bv, 3))
						}
						diff[f.Num] = true
					}
				}
				t.Log("raw delta", rel, len(raw), len(data), diff)
			}
		}
		if reference == nil {
			reference = actual
		} else {
			if len(reference) != len(actual) {
				t.Fatal("graph count drift")
			}
			for name, data := range reference {
				if data != actual[name] {
					t.Errorf("canonical output drift %s", name)
				}
			}
		}
	}
}
