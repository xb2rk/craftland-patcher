package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func mustMkdirWork(t *testing.T, ctx string) string {
	t.Helper()
	if err := os.MkdirAll(ctx, 0o755); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func scenPlainCompile(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "plain"))
	proj := writeProject(t, work)
	proc := runFake(t, scenarioExe, proj, baseEnv(work, nil))
	if proc.code != 0 {
		t.Fatalf("exit=%d stderr=%q", proc.code, proc.stderr)
	}
	compiled := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
	manifestRaw, err := os.ReadFile(filepath.Join(compiled, "ScriptManifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		GraphID2Path map[string]string `json:"GraphID2Path"`
		ScriptDepend map[string]struct {
			Scripts []string `json:"Scripts"`
		} `json:"ScriptDepend"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range manifest.GraphID2Path {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	wantPaths := []string{"./Assets/Scripts/Client_A.fcg", "./Assets/Scripts/Client_B.fcg"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Fatalf("manifest paths=%v", paths)
	}
	var gidA, gidB string
	for g, p := range manifest.GraphID2Path {
		if strings.HasSuffix(p, "Client_A.fcg") {
			gidA = g
		}
		if strings.HasSuffix(p, "Client_B.fcg") {
			gidB = g
		}
	}
	if deps := manifest.ScriptDepend[gidA].Scripts; !reflect.DeepEqual(deps, []string{gidB}) {
		t.Fatalf("ScriptDepend A=%v want [%s]", deps, gidB)
	}
	entries, _ := os.ReadDir(compiled)
	var graphs, assemblies []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".fccb") {
			assemblies = append(assemblies, e.Name())
		} else if !strings.HasSuffix(e.Name(), ".json") {
			graphs = append(graphs, e.Name())
		}
	}
	if len(graphs) != 2 {
		t.Fatalf("graph blobs=%v", graphs)
	}
	if len(assemblies) < 1 {
		t.Fatalf("assembly blobs missing: %v", assemblies)
	}
	var decoded []string
	for _, n := range graphs {
		decoded = append(decoded, decodeBlobName(n))
	}
	sort.Strings(decoded)
	foundA := false
	for _, d := range decoded {
		if strings.Contains(d, "./Assets/Scripts/Client_A.fcg") {
			foundA = true
		}
	}
	if !foundA {
		t.Fatalf("blob names decode=%v", decoded)
	}
	if _, err := os.Stat(filepath.Join(compiled, "StringCollection.json")); err != nil {
		t.Fatal("StringCollection.json missing")
	}
	egen := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
	if _, err := os.Stat(filepath.Join(egen, "EditorGenLib.fcc")); err != nil {
		t.Fatal("EditorGenLib.fcc missing")
	}
	symText, _ := os.ReadFile(filepath.Join(egen, "EditorGenSymbol.json"))
	if !strings.Contains(string(symText), regPrefix+fixedSuffix) {
		t.Fatal("symbol missing registration ID")
	}
	sym := readJSONFile(t, filepath.Join(egen, "EditorGenSymbol.json"))
	eresOK := false
	hasERes := false
	walkJSON(sym, func(m map[string]any) {
		name, _ := m["Name"].(string)
		if strings.HasPrefix(name, "ERes") {
			if items, ok := m["Items"].([]any); ok && len(items) > 0 {
				hasERes = true
				allVal := true
				for _, it := range items {
					iobj, _ := it.(map[string]any)
					if iobj["Value"] == nil || iobj["Value"] == "" {
						allVal = false
					}
				}
				if allVal {
					eresOK = true
				}
			}
		}
	})
	if !hasERes || !eresOK {
		t.Fatal("ERes items must have values (symbolBad would be true)")
	}
	regBytes := []byte(regPrefix + fixedSuffix)
	blobHit := false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(compiled, e.Name()))
		if bytes.Contains(data, regBytes) {
			blobHit = true
		}
	}
	if !blobHit {
		t.Fatal("registration ID not embedded in any blob")
	}
	logs := readLog(t, filepath.Join(work, "invocations.jsonl"))
	if len(logs) != 1 {
		t.Fatalf("log lines=%d", len(logs))
	}
	wantHash := sha256.Sum256([]byte(strings.Join(canonArgs, "\x00")))
	if logs[0]["argsHash"] != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("argsHash=%v want %x", logs[0]["argsHash"], wantHash)
	}
	if logs[0]["exit"] != json.Number("0") && logs[0]["exit"] != float64(0) {
		// readLog decodes with UseNumber in the fallback path only;
		// accept either numeric representation.
		if v, ok := logs[0]["exit"].(json.Number); !ok || v.String() != "0" {
			t.Fatalf("log exit=%v", logs[0]["exit"])
		}
	}
}

func scenCompileTwice(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "twice"))
	proj := writeProject(t, work)
	env := baseEnv(work, nil)
	p1 := runFake(t, scenarioExe, proj, env)
	if p1.code != 0 {
		t.Fatalf("run1 exit=%d %q", p1.code, p1.stderr)
	}
	snap1 := snapshotTree(t, proj)
	p2 := runFake(t, scenarioExe, proj, env)
	if p2.code != 0 {
		t.Fatalf("run2 exit=%d %q", p2.code, p2.stderr)
	}
	snap2 := snapshotTree(t, proj)
	if !reflect.DeepEqual(snap1, snap2) {
		t.Fatalf("outputs differ: %v vs %v", snap1, snap2)
	}
	if p1.stdout != p2.stdout {
		t.Fatal("stdout differs between runs")
	}
}

func scenPreserveSuffix(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "preserve"))
	proj := writeProject(t, work)
	symPath := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json")
	sym := map[string]any{
		"NameSpace": map[string]any{"Name": "ns", "ID": 0, "UIDSeed": 100010},
		"FileSpaces": []any{map[string]any{
			"Path": "EditorGenLib.fcc",
			"Symbol": map[string]any{
				"Enums": []any{map[string]any{"Name": "EResKey", "Items": []any{map[string]any{"Value": "a"}}}},
				"Graphs": []any{map[string]any{
					"ID":    regPrefix + "editor123",
					"Name":  "Res",
					"Props": []any{map[string]any{"ID": "EDITOR_GEN_Resourceui", "Name": "UI"}},
				}},
			},
		}},
	}
	data, _ := json.Marshal(sym)
	if err := os.WriteFile(symPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	env := baseEnv(work, nil)
	delete(env, "FAKE_SESSION_SUFFIX")
	proc := runFake(t, scenarioExe, proj, env)
	if proc.code != 0 {
		t.Fatalf("exit=%d %q", proc.code, proc.stderr)
	}
	after, _ := os.ReadFile(symPath)
	if !strings.Contains(string(after), regPrefix+"editor123") {
		t.Fatal("incoming suffix not preserved")
	}
}

func scenStreamError(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "stream"))
	proj := writeProject(t, work)
	env := baseEnv(work, map[string]string{"FAKE_MODE": "stream-error-once"})
	p1 := runFake(t, scenarioExe, proj, env)
	if p1.code == 0 {
		t.Fatalf("first run should fail, exit=%d", p1.code)
	}
	if !strings.Contains(p1.stdout+p1.stderr, "new file stream error") {
		t.Fatalf("stream error substring missing: out=%q err=%q", p1.stdout, p1.stderr)
	}
	compiled := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
	if _, err := os.Stat(filepath.Join(compiled, "ScriptManifest.json")); !os.IsNotExist(err) {
		t.Fatal("manifest written on failed attempt")
	}
	p2 := runFake(t, scenarioExe, proj, env)
	if p2.code != 0 {
		t.Fatalf("retry exit=%d %q", p2.code, p2.stderr)
	}
	if _, err := os.Stat(filepath.Join(compiled, "ScriptManifest.json")); err != nil {
		t.Fatal("manifest missing after retry")
	}
	logs := readLog(t, filepath.Join(work, "invocations.jsonl"))
	if got := logExits(logs); !reflect.DeepEqual(got, []int64{1, 0}) {
		t.Fatalf("log exits=%v", got)
	}
}

func logExits(logs []map[string]any) []int64 {
	var out []int64
	for _, r := range logs {
		out = append(out, numVal(r["exit"]))
	}
	return out
}

func numVal(v any) int64 {
	switch t := v.(type) {
	case json.Number:
		n, _ := t.Int64()
		return n
	case float64:
		return int64(t)
	default:
		return -1
	}
}

func scenMissingSymbol(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "missing-symbol"))
	proj := writeProject(t, work)
	proc := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_SYMBOL_MODE": "missing"}))
	if proc.code != 0 {
		t.Fatalf("exit=%d %q", proc.code, proc.stderr)
	}
	if _, err := os.Stat(filepath.Join(proj, "Temp", "UGCLanguage", "compiled", "ScriptManifest.json")); err != nil {
		t.Fatal("manifest missing")
	}
	if _, err := os.Stat(filepath.Join(proj, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json")); !os.IsNotExist(err) {
		t.Fatal("symbol must be absent in missing mode")
	}
}

func scenFailMode(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "fail"))
	proj := writeProject(t, work)
	proc := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_MODE": "fail"}))
	if proc.code == 0 {
		t.Fatal("fail mode exit should be nonzero")
	}
	if _, err := os.Stat(filepath.Join(proj, "Temp", "UGCLanguage", "compiled", "ScriptManifest.json")); !os.IsNotExist(err) {
		t.Fatal("manifest written in fail mode")
	}
}

func scenPreviewWarning(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "warn"))
	proj := writeProject(t, work)
	proc := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_WARN_FILES": "Client_A.fcg=PlayerBehavior"}))
	if proc.code != 0 {
		t.Fatalf("exit=%d %q", proc.code, proc.stderr)
	}
	want := "Warning: The content of the preview state is not stable: PlayerBehavior, please use it with caution"
	if !strings.Contains(proc.stdout, want) {
		t.Fatalf("warning missing, stdout=%q", proc.stdout)
	}
}

func scenSymbolModes(t *testing.T, ctx string) {
	for _, mode := range []string{"truncated", "empty-eres"} {
		work := mustMkdirWork(t, filepath.Join(ctx, "symbol-"+mode))
		proj := writeProject(t, work)
		proc := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_SYMBOL_MODE": mode}))
		if proc.code != 0 {
			t.Fatalf("%s: exit=%d %q", mode, proc.code, proc.stderr)
		}
		symPath := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json")
		data, _ := os.ReadFile(symPath)
		if mode == "truncated" {
			var v any
			if err := json.Unmarshal(data, &v); err == nil {
				t.Fatal("truncated symbol unexpectedly parses as JSON")
			}
			continue
		}
		sym := readJSONFile(t, symPath)
		ok := false
		walkJSON(sym, func(m map[string]any) {
			name, _ := m["Name"].(string)
			if !strings.HasPrefix(name, "ERes") {
				return
			}
			items, _ := m["Items"].([]any)
			if len(items) == 0 {
				return
			}
			allEmpty := true
			for _, it := range items {
				iobj, _ := it.(map[string]any)
				if iobj["Value"] != nil && iobj["Value"] != "" {
					allEmpty = false
				}
			}
			if allEmpty {
				ok = true
			}
		})
		if !ok {
			t.Fatal("empty-eres: expected an ERes group with all-empty values")
		}
	}
}

func scenDelegateModes(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "delegate"))
	proj := writeProject(t, work)
	env := baseEnv(work, nil)
	pv := runFake(t, scenarioExe, proj, env, "-ver")
	if pv.code != 0 || !strings.Contains(pv.stdout, "1.13.1-fake") {
		t.Fatalf("-ver: exit=%d out=%q", pv.code, pv.stdout)
	}
	ph := runFake(t, scenarioExe, proj, env, "-h")
	if ph.code != 1 {
		t.Fatalf("-h: exit=%d want 1", ph.code)
	}
	pu := runFake(t, scenarioExe, proj, env, "-nope")
	if pu.code != 1 {
		t.Fatalf("unknown flag: exit=%d want 1", pu.code)
	}
}

func scenSlowMode(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "slow"))
	proj := writeProject(t, work)
	proc := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_MODE": "slow", "FAKE_SLEEP_MS": "300"}))
	if proc.code != 0 {
		t.Fatalf("exit=%d %q", proc.code, proc.stderr)
	}
	if proc.elapsed.Seconds() < 0.3 {
		t.Fatalf("slow mode too fast: %v < 0.3s", proc.elapsed)
	}
}

func scenIDDrift(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "id-drift"))
	proj := writeProject(t, work)
	symPath := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen", "EditorGenSymbol.json")
	compiled := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
	compiledHashes := func() map[string]string {
		out := map[string]string{}
		entries, _ := os.ReadDir(compiled)
		var names []string
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			data, _ := os.ReadFile(filepath.Join(compiled, n))
			sum := sha256.Sum256(data)
			out[n] = hex.EncodeToString(sum[:])
		}
		return out
	}
	env1 := baseEnv(work, map[string]string{"FAKE_ID_DRIFT": "1", "FAKE_DRIFT_SEED": "111111"})
	p1 := runFake(t, scenarioExe, proj, env1)
	if p1.code != 0 {
		t.Fatalf("run1 exit=%d %q", p1.code, p1.stderr)
	}
	bytes1, _ := os.ReadFile(symPath)
	skel1 := symbolSkeleton(readJSONFile(t, symPath))
	blobs1 := compiledHashes()

	env2 := baseEnv(work, map[string]string{"FAKE_ID_DRIFT": "1", "FAKE_DRIFT_SEED": "222222"})
	p2 := runFake(t, scenarioExe, proj, env2)
	if p2.code != 0 {
		t.Fatalf("run2 exit=%d %q", p2.code, p2.stderr)
	}
	bytes2, _ := os.ReadFile(symPath)
	skel2 := symbolSkeleton(readJSONFile(t, symPath))
	blobs2 := compiledHashes()
	_ = blobs2

	if bytes.Equal(bytes1, bytes2) {
		t.Fatal("symbol bytes identical under different drift seeds")
	}
	if !reflect.DeepEqual(skel1, skel2) {
		t.Fatalf("symbol skeleton differs under drift:\n%v\nvs\n%v", skel1, skel2)
	}
	logs := readLog(t, filepath.Join(work, "invocations.jsonl"))
	if len(logs) != 2 {
		t.Fatalf("log lines=%d want 2", len(logs))
	}
	var seeds []int64
	for _, r := range logs {
		seeds = append(seeds, numVal(r["driftSeed"]))
		if r["idDrift"] != true {
			t.Fatal("idDrift not logged true")
		}
	}
	if !reflect.DeepEqual(seeds, []int64{111111, 222222}) {
		t.Fatalf("logged driftSeeds=%v", seeds)
	}
	env3 := baseEnv(work, map[string]string{"FAKE_ID_DRIFT": "1"})
	p3 := runFake(t, scenarioExe, proj, env3)
	if p3.code != 0 {
		t.Fatalf("run3 (fresh seed) exit=%d %q", p3.code, p3.stderr)
	}
	skel3 := symbolSkeleton(readJSONFile(t, symPath))
	if !reflect.DeepEqual(skel3, skel1) {
		t.Fatal("skeleton differs under fresh-seed drift")
	}
	logs = readLog(t, filepath.Join(work, "invocations.jsonl"))
	if len(logs) != 3 {
		t.Fatalf("log lines=%d want 3", len(logs))
	}
	if _, ok := logs[2]["driftSeed"].(json.Number); !ok {
		if _, isFloat := logs[2]["driftSeed"].(float64); !isFloat {
			t.Fatalf("fresh driftSeed not recorded as int: %v", logs[2]["driftSeed"])
		}
	}
	_ = blobs1
}

func scenSCPoison(t *testing.T, ctx string) {
	work := mustMkdirWork(t, filepath.Join(ctx, "sc-poison"))
	proj := writeProject(t, work)
	scPath := filepath.Join(proj, "Temp", "UGCLanguage", "compiled", "StringCollection.json")
	readStrings := func() map[string]bool {
		doc := readJSONFile(t, scPath).(map[string]any)
		out := map[string]bool{}
		if arr, ok := doc["strings"].([]any); ok {
			for _, s := range arr {
				if str, ok := s.(string); ok {
					out[str] = true
				}
			}
		}
		return out
	}
	p1 := runFake(t, scenarioExe, proj, baseEnv(work, nil))
	if p1.code != 0 {
		t.Fatalf("clean run exit=%d %q", p1.code, p1.stderr)
	}
	clean := readStrings()
	p2 := runFake(t, scenarioExe, proj, baseEnv(work, map[string]string{"FAKE_SC_POISON": "1"}))
	if p2.code != 0 {
		t.Fatalf("poison run exit=%d %q", p2.code, p2.stderr)
	}
	poisoned := readStrings()
	want := map[string]bool{"__fake_sc_poison__": true}
	for k := range clean {
		want[k] = true
	}
	if !reflect.DeepEqual(poisoned, want) {
		t.Fatalf("poisoned SC = %v want clean+sentinel", poisoned)
	}
	p3 := runFake(t, scenarioExe, proj, baseEnv(work, nil))
	if p3.code != 0 {
		t.Fatalf("recovery run exit=%d %q", p3.code, p3.stderr)
	}
	if recovered := readStrings(); !reflect.DeepEqual(recovered, clean) {
		t.Fatal("SC did not return to clean set without the knob")
	}
}
