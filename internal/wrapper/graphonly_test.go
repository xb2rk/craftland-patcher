package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/store"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGraphOnlyGuard(t *testing.T) {
	d := t.TempDir()
	hashes := map[string]string{"Assets/a.fcg": "1"}
	if !graphOnlyOutput(d, hashes) {
		t.Fatal("graph layout missed")
	}
	hashes["Assets/x.fcc"] = "2"
	if graphOnlyOutput(d, hashes) {
		t.Fatal("missing assembly accepted")
	}
	delete(hashes, "Assets/x.fcc")
	if err := os.WriteFile(filepath.Join(d, "a.fccb"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if graphOnlyOutput(d, hashes) {
		t.Fatal("assembly layout misclassified")
	}
}

func TestGraphOnlyCanonical(t *testing.T) {
	f := baseRunFixture(t, false)
	r := &fakeRunner{}
	for i := 0; i < 3; i++ {
		if code := runCanonical(f.inv, modeServe, r, io.Discard, io.Discard); code != 0 {
			t.Fatal(code)
		}
	}
	if r.captureCalls != 1 || r.directCalls != 0 {
		t.Fatalf("expected one full compile: %+v", r)
	}
	records := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(records) != 3 || records[0]["verdict"] != verdictBaselineStored || records[1]["path"] != "hit" || records[2]["path"] != "hit" {
		t.Fatal(records)
	}
}

func TestGraphOnlyStoreFailure(t *testing.T) {
	f := baseRunFixture(t, false)
	writeTestFile(t, filepath.Join(f.inv.OutAbs, scriptManifestName), `{"GraphID2Path":{"missing":"./Assets/A.fcg"},"ScriptDepend":{}}`)
	if code := runCanonical(f.inv, modeServe, &fakeRunner{}, io.Discard, io.Discard); code != 0 {
		t.Fatal(code)
	}
	for _, file := range []string{shadowLogName, shadowV2LogName} {
		records := readJSONLines(t, filepath.Join(f.inv.CacheRoot, file))
		if len(records) != 1 || records[0]["verdict"] != verdictStoreFailed {
			t.Fatal(file, records)
		}
	}
}

func TestGraphOnlySnapshot(t *testing.T) {
	root := os.Getenv("FC_GRAPH_ROOT")
	if root == "" {
		t.Skip("requires compiled and editorGen directories")
	}
	checkGraphSnapshot(t, filepath.Join(root, "compiled"), filepath.Join(root, "editorGen"))
}

func checkGraphSnapshot(t *testing.T, src, egen string) {
	t.Helper()
	ctx := pinIntegrationGeneration(t, egen)
	stats, err := checkGraphOnly(ctx, src, "", nil)
	if err != nil || stats.Checked == 0 {
		t.Fatal(stats, err)
	}
	t.Log("bindings", stats.Checked)
	tmp := t.TempDir()
	cache, out, live := filepath.Join(tmp, "cache"), filepath.Join(tmp, "out"), filepath.Join(tmp, "live")
	if err := store.CopyTreeDir(egen, live); err != nil {
		t.Fatal(err)
	}
	meta := Meta{Key: "fixture", Cwd: tmp, fullCompile: true, CompilerHash: ctx.Profile.Toolchain.Compiler}
	hashes := map[string]string{"Assets/a.fcg": "x"}
	if err := storeSnapshotOnce(cache, meta, hashes, src, egen, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	m, ok := loadMeta(cache)
	if !ok || m.GraphSeal == "" {
		t.Fatal("no seal")
	}
	if why, ok := mergeEligibility(Invocation{}, &GateInput{}, cache, true, false); ok || why != "merge:graph-only" {
		t.Fatal(why)
	}
	hit := func() ServeResult { return serveHitDirs(cache, out, live, m, io.Discard, io.Discard) }
	start := time.Now()
	if r := hit(); !r.Served {
		t.Fatal(r.Reasons)
	}
	t.Log("restore", time.Since(start))
	seal, err := graphSeal(m.Key, out, live)
	if err != nil || seal != m.GraphSeal {
		t.Fatal("restored bytes differ", err)
	}
	old := generation.RegistrationIDOf(live)
	if len(old) > 0 {
		newID := old[:len(old)-1] + "X"
		if newID == old {
			newID = old[:len(old)-1] + "Y"
		}
		store.RemapIDInDir(live, old, newID)
		r := hit()
		if !r.Served || !r.DoRemap || r.RemapFiles == 0 {
			t.Fatal("registration", r)
		}
		t.Log("remapped files", r.RemapFiles)
	}
	path := filepath.Join(cache, compiledDirName, scriptManifestName)
	// Simulate a full compiler output with dangling custom operands.
	manifest, err := generation.LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	manifest["ScriptDepend"] = map[string]any{}
	broken, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, scriptManifestName), broken, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := checkGraphOnly(ctx, out, "", nil); err == nil {
		t.Fatal("unbound custom property accepted")
	} else {
		t.Log("rejected", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, ' '), 0644); err != nil {
		t.Fatal(err)
	}
	if r := hit(); r.Served || len(r.Reasons) == 0 || r.Reasons[0] != "hit:graph-seal" {
		t.Fatal(r)
	}
}
