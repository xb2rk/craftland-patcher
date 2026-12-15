package wrapper

import (
	"bytes"
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// Staging test for parallel isolated compiles (FCC_V2_PARALLEL_ISO=1)
// against the v2 fake compiler (FAKE_ID_DRIFT=0 explicitly, but with
// FAKE_LOGIC_TYPES/FAKE_SHUFFLE on: unnamed logic-type IDs differ per
// invocation generation and VarDef order shuffles, like the genuine
// compiler — the oracle must survive both via pair-map canon).
//
// Two independent harnesses run the same project through the same
// edit (four independent logic-only graph edits plus one untouched
// graph):
//
//   - sequential: parallel OFF (default), one stub iso-compile.
//   - parallel:   parallel ON, one stub iso-compile per disjoint
//     shard, concurrently (bounded workers), FAKE_SLEEP_MS makes
//     concurrency observable in the fake invocation log timestamps.
//
// Assertions: PASS verdict in both; parallel invocation count > 1
// (== shard count) with finish timestamps clustered tighter than any
// sequential spacing; parallel record carries parallelIso detail and
// no parallelIsoFallback; untouched graph blob byte-identical to
// baseline in both; parallel output manifest canonically equals the
// sequential baseline manifest (merge.CanonicalManifestString — sorted
// projection, never raw bytes) and per-graph canonical forms
// (merge.CanonGraphStr) match. Wall times are logged, not asserted.

type parallelScenarioResult struct {
	manifest   map[string]any
	canonByRel map[string]string
	record     map[string]any
	mergeCalls int
	mergeWall  time.Duration
	logSpan    time.Duration
	shards     float64
}

func TestParallelIsoStagingWithFakeCompiler(t *testing.T) {
	t.Setenv("FCC_V2_PARALLEL_WORKERS", "4")
	stageRoot, wrapperExe := stageTestCompilers(t)
	fakeBytes, err := os.ReadFile(filepath.Join(stageRoot, realExePrimaryName))
	if err != nil {
		t.Fatal(err)
	}

	graphNames := []string{"G1", "G2", "G3", "G4"}
	graphRels := []string{}
	for _, n := range graphNames {
		graphRels = append(graphRels, "Assets/Scripts/"+n+".fcg")
	}
	const keepRel = "Assets/Scripts/Keep.fcg"
	const sleepMS = 700

	runScenario := func(name string, parallel bool) parallelScenarioResult {
		stage := filepath.Join(stageRoot, name)
		if err := os.MkdirAll(stage, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stage, realExePrimaryName), fakeBytes, 0o755); err != nil {
			t.Fatal(err)
		}
		proj := filepath.Join(stage, "proj")
		for _, n := range graphNames {
			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", n+".fcg"),
				"graph "+n+" {\n  text = \""+strings.ToLower(n)+"-v1\"\n}\n")
		}
		writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Keep.fcg"),
			"graph KeepG {\n  text = \"keep\"\n}\n")
		writeTestFile(t, filepath.Join(proj, "Assets", "Contracts", "Contract_K.fcc"),
			"contract FakeContract {\n  int x = 1\n}\n")
		writeTestFile(t, filepath.Join(proj, "Assets", "Prefabs", "P.prefab"), "fake prefab\n")
		writeTestFile(t, filepath.Join(proj, "fcconfig.json"), "{}\n")
		egenAbs := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
		makeStagedEgen(t, egenAbs, "fake00001")
		compiledLive := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
		if err := os.MkdirAll(compiledLive, 0o755); err != nil {
			t.Fatal(err)
		}
		cacheRoot := filepath.Join(stage, "cache")
		logPath := filepath.Join(stage, "invocations.jsonl")
		// Do not inherit FCC_V2_* experiment flags from the developer
		// shell: the sequential leg must run with them OFF regardless
		// of ambient env (a machine with FCC_V2_PARALLEL_ISO=1 exported
		// otherwise turns the sequential leg parallel).
		var inherited []string
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "FCC_V2_PARALLEL_ISO=") ||
				strings.HasPrefix(kv, "FCC_V2_M2_APPEND=") ||
				strings.HasPrefix(kv, "FCC_V2_FULL_INCREMENTAL=") {
				continue
			}
			inherited = append(inherited, kv)
		}
		baseEnv := append(append([]string{}, inherited...),
			"FCC_WRAPPER_V2=serve",
			"FCC_CACHE_DIR="+cacheRoot,
			"FCC_STUB_SERVE=1",
			"FAKE_SESSION_SUFFIX=fake00001",
			"FAKE_ID_DRIFT=0",
			"FAKE_LOGIC_TYPES=3",
			"FAKE_SHUFFLE=1",
			"FAKE_LOG="+logPath,
			"FAKE_STATE="+filepath.Join(stage, "fake-state.json"))
		mergeEnv := append([]string{}, baseEnv...)
		mergeEnv = append(mergeEnv, "FAKE_SLEEP_MS=700")
		if parallel {
			mergeEnv = append(mergeEnv, "FCC_V2_PARALLEL_ISO=1")
		} else {
			mergeEnv = append(mergeEnv, "FCC_V2_PARALLEL_ISO=0")
		}
		args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled",
			"-e", "Temp/UGCLanguage/editorGen",
			"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
			"-g", "-bnd", "-----------boundary-----------", "-d"}

		run := func(step string, env []string) time.Duration {
			t.Helper()
			cmd := exec.Command(wrapperExe, args...)
			cmd.Dir = proj
			cmd.Env = env
			var so, se bytes.Buffer
			cmd.Stdout = &so
			cmd.Stderr = &se
			t0 := time.Now()
			err := cmd.Run()
			wall := time.Since(t0)
			if err != nil {
				t.Fatalf("%s/%s: wrapper exit err=%v stdout=%q stderr=%q", name, step, err, so.String(), se.String())
			}
			return wall
		}
		logLines := func() []map[string]any {
			t.Helper()
			data, err := os.ReadFile(logPath)
			if err != nil {
				return nil
			}
			var out []map[string]any
			for _, line := range strings.Split(string(data), "\n") {
				if strings.TrimSpace(line) == "" {
					continue
				}
				var rec map[string]any
				if err := json.Unmarshal([]byte(line), &rec); err != nil {
					t.Fatalf("%s: bad fake log line %q: %v", name, line, err)
				}
				out = append(out, rec)
			}
			return out
		}
		blobBytes := func(rel string) []byte {
			t.Helper()
			pp := generation.FindBlobKind(compiledLive, rel, false)
			if pp == "" {
				t.Fatalf("%s: blob for %s not found in live compiled dir", name, rel)
			}
			b, err := os.ReadFile(pp)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}

		// Baseline full compile + store (no sleep, no parallel flag).
		run("baseline", baseEnv)
		if got := len(logLines()); got != 1 {
			t.Fatalf("%s: baseline fake calls = %d, want 1", name, got)
		}
		keepBaseline := blobBytes(keepRel)
		changedBaseline := blobBytes(graphRels[0])

		// Logic-only edits to all four independent graphs.
		for _, n := range graphNames {
			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", n+".fcg"),
				"graph "+n+" {\n  text = \""+strings.ToLower(n)+"-v2\"\n}\n")
		}
		before := len(logLines())
		wall := run("merge", mergeEnv)
		mergeLogs := logLines()[before:]
		records := readJSONLines(t, filepath.Join(cacheRoot, shadowLogName))
		if len(records) == 0 {
			t.Fatalf("%s: no shadow records", name)
		}
		rec := records[len(records)-1]

		manifest, err := generation.LoadManifest(filepath.Join(compiledLive, scriptManifestName))
		if err != nil {
			t.Fatalf("%s: load live manifest: %v", name, err)
		}
		canonByRel := map[string]string{}
		mapsNow := generation.BuildGenMaps(compiledLive)
		propNow := generation.PropNameIndex(compiledLive)
		evNow := generation.EventIndexByID(compiledLive)
		for _, rel := range append(append([]string{}, graphRels...), keepRel) {
			pp := generation.FindBlobKind(compiledLive, rel, false)
			if pp == "" {
				t.Fatalf("%s: blob for %s missing after merge", name, rel)
			}
			g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pp)), "Graph")
			canonByRel[rel] = merge.CanonGraphStr(generation.ProcessGeneration.Load(), g, mapsNow, propNow, evNow)
		}
		// Untouched graph blob must stay byte-identical to baseline;
		// changed graph blobs must differ from baseline.
		if !bytes.Equal(blobBytes(keepRel), keepBaseline) {
			t.Fatalf("%s: untouched Keep graph blob changed", name)
		}
		if bytes.Equal(blobBytes(graphRels[0]), changedBaseline) {
			t.Fatalf("%s: edited %s blob did not change", name, graphRels[0])
		}
		// Finish-timestamp span of the merge invocations.
		var span time.Duration
		if len(mergeLogs) >= 2 {
			var tsList []time.Time
			for _, l := range mergeLogs {
				if s, ok := l["ts"].(string); ok {
					if tt, err := time.Parse(time.RFC3339Nano, s); err == nil {
						tsList = append(tsList, tt)
					}
				}
			}
			sort.Slice(tsList, func(i, j int) bool { return tsList[i].Before(tsList[j]) })
			if len(tsList) >= 2 {
				span = tsList[len(tsList)-1].Sub(tsList[0])
			}
		}
		// No leftover iso/stub/merged dirs in the cache root.
		entries, err := os.ReadDir(cacheRoot)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			for _, pfx := range []string{"shadow-iso-", "shadow-stub-", "shadow-merged-", ".m-", ".i-", ".b-", ".c-", ".view-"} {
				if strings.HasPrefix(e.Name(), pfx) {
					t.Fatalf("%s: leftover temp dir after merge spawn: %s", name, e.Name())
				}
			}
		}
		shards, _ := rec["parallelIsoShards"].(float64)
		return parallelScenarioResult{
			manifest: manifest, canonByRel: canonByRel, record: rec,
			mergeCalls: len(mergeLogs), mergeWall: wall, logSpan: span, shards: shards,
		}
	}

	seq := runScenario("sequential", false)
	par := runScenario("parallel", true)

	t.Logf("sequential merge: calls=%d wall=%v logSpan=%v verdict=%v", seq.mergeCalls, seq.mergeWall, seq.logSpan, seq.record["verdict"])
	t.Logf("parallel merge:   calls=%d wall=%v logSpan=%v verdict=%v shards=%v workers=%v parallelIsoSec=%v",
		par.mergeCalls, par.mergeWall, par.logSpan, par.record["verdict"], par.record["parallelIsoShards"], par.record["parallelIsoWorkers"], par.record["parallelIsoSec"])

	if seq.record["verdict"] != merge.VerdictPass {
		t.Fatalf("sequential verdict = %v, want PASS (%v)", seq.record["verdict"], seq.record)
	}
	if seq.mergeCalls != 1 {
		t.Fatalf("sequential merge fake calls = %d, want 1 (single stub iso)", seq.mergeCalls)
	}
	if _, present := seq.record["parallelIso"]; present {
		t.Fatalf("sequential record must not carry parallelIso: %v", seq.record)
	}

	if par.record["verdict"] != merge.VerdictPass {
		t.Fatalf("parallel verdict = %v, want PASS (%v)", par.record["verdict"], par.record)
	}
	if par.record["parallelIso"] != true {
		t.Fatalf("parallel record must carry parallelIso=true: %v", par.record)
	}
	if fb, present := par.record["parallelIsoFallback"]; present {
		t.Fatalf("parallel PASS must not carry parallelIsoFallback, got %v (%v)", fb, par.record)
	}
	if par.mergeCalls <= 1 {
		t.Fatalf("parallel merge fake calls = %d, want >1 concurrent shards", par.mergeCalls)
	}
	if int(par.shards) != len(graphNames) {
		t.Fatalf("parallelIsoShards = %v, want %d (one per independent graph)", par.record["parallelIsoShards"], len(graphNames))
	}
	if par.mergeCalls != int(par.shards) {
		t.Fatalf("parallel fake calls = %d, want == shards %v (no sequential fallback compile)", par.mergeCalls, par.shards)
	}
	// Concurrency evidence (generous bound, reported timing only
	// otherwise): with N shards each sleeping sleepMS, sequential
	// finishes would span at least (N-1)*sleepMS; concurrent finishes
	// cluster well inside that. Skipped when only one worker is
	// available on this machine (shards then legitimately serialize).
	if _, workers := parallelSettings(); workers > 1 && par.mergeCalls >= 2 {
		bound := time.Duration(par.mergeCalls-1) * time.Duration(sleepMS) * time.Millisecond
		if par.logSpan >= bound {
			t.Fatalf("parallel log span %v >= sequential bound %v; shards did not overlap (calls=%d)", par.logSpan, bound, par.mergeCalls)
		}
	}

	// Oracle: parallel output canonically equals sequential output.
	if merge.CanonicalManifestString(par.manifest) != merge.CanonicalManifestString(seq.manifest) {
		t.Fatalf("parallel manifest != sequential manifest canonically:\nparallel:  %s\nsequential: %s",
			merge.CanonicalManifestString(par.manifest), merge.CanonicalManifestString(seq.manifest))
	}
	if len(par.canonByRel) != len(seq.canonByRel) {
		t.Fatalf("canon rel counts differ: parallel %d sequential %d", len(par.canonByRel), len(seq.canonByRel))
	}
	for rel, want := range seq.canonByRel {
		got := par.canonByRel[rel]
		if got != want {
			// Cross-scenario generations allocate unnamed logic-type
			// IDs independently, so plain canon numbers legitimately
			// differ. Re-render the parallel graph through the
			// merge.CollectPairs correspondence into sequential space —
			// the same generation-neutral comparison the oracle
			// itself performs internally.
			parCompiled := filepath.Join(stageRoot, "parallel", "proj", "Temp", "UGCLanguage", "compiled")
			seqCompiled := filepath.Join(stageRoot, "sequential", "proj", "Temp", "UGCLanguage", "compiled")
			pp := generation.FindBlobKind(parCompiled, rel, false)
			sp := generation.FindBlobKind(seqCompiled, rel, false)
			if pp != "" && sp != "" {
				parG := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pp)), "Graph")
				seqG := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(sp)), "Graph")
				mapsPar := generation.BuildGenMaps(parCompiled)
				propPar := generation.PropNameIndex(parCompiled)
				evPar := generation.EventIndexByID(parCompiled)
				pairs, _, _ := merge.CollectPairs(generation.ProcessGeneration.Load(), parG, seqG, mapsPar, propPar, evPar)
				tr := map[uint64]uint64{}
				for _, spn := range []string{"sigtype", "rtype", "defparam", "vartype", "event"} {
					for iv, fvs := range pairs[spn] {
						if len(fvs) == 1 {
							for fv := range fvs {
								tr[iv] = fv
							}
						}
					}
				}
				got = merge.CanonGraphStrTr(generation.ProcessGeneration.Load(), parG, mapsPar, propPar, evPar, tr)
			}
		}
		if got != want {
			t.Fatalf("canon mismatch for %s:\nparallel:    %q\nsequential: %q", rel, par.canonByRel[rel], want)
		}
	}
}
