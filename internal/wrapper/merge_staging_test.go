package wrapper

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// End-to-end merge-serve staging test (fake compiler binary): builds
// the v2 wrapper, stages it beside the v2 fake compiler
// (fccompile_external.real.exe) in a temp dir, and drives the four
// canonical spawns from the task spec against a mini project:
//
//	1. baseline store (full compile, snapshot + contracts stored)
//	2. no-change HIT (fake compiler NOT invoked again)
//	3. logic-only edit -> merge PASS (stub iso-compile only; changed
//	   blob rewritten, unchanged blob byte-identical to baseline)
//	4. interface edit (graph rename) -> fallback-interface-changed,
//	   then full compile (gate-blocked)
//
// FAKE_LOG counts real fake-compiler invocations, which pins exactly
// which paths ran: baseline=1, HIT=+0, stub-PASS=+1, fallback=+2.

func TestMergeServeStagingWithFakeCompiler(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// wd is internal/wrapper; the fake compiler main package lives
	// at cmd/fakefc (these helpers broke silently when the tests moved
	// from wrapper/ into internal/wrapper in the layout refactor:
	// every staging test skipped instead of failing).
	fakeDir := filepath.Join(wd, "..", "..", "cmd", "fakefc")
	fakeExe := filepath.Join(fakeDir, "fccompile_external.real.exe")
	if _, err := os.Stat(fakeExe); err != nil {
		build := exec.Command("go", "build", "-o", fakeExe, ".")
		build.Dir = fakeDir
		if out, berr := build.CombinedOutput(); berr != nil {
			t.Fatalf("fake compiler missing and build failed: %v\n%s", berr, out)
		}
	}
	stage := t.TempDir()
	wrapperExe := filepath.Join(stage, "fccompile-wrapper.exe")
	build := exec.Command("go", "build", "-o", wrapperExe, "./cmd/fcwrap")
	build.Dir = filepath.Join(wd, "..", "..") // repo root (module craftland)
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("build v2 wrapper: %v\n%s", berr, out)
	}
	fakeBytes, err := os.ReadFile(fakeExe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, realExePrimaryName), fakeBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	proj := filepath.Join(stage, "proj")
	writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Client_A.fcg"),
		"import \"Client_B.fcg\"\ngraph ClientA {\n  text = \"hello-a\"\n}\n")
	writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Client_B.fcg"),
		"graph ClientB {\n  text = \"hello-b\"\n}\n")
	writeTestFile(t, filepath.Join(proj, "Assets", "Contracts", "Contract_K.fcc"),
		"contract FakeContract {\n  int x = 1\n}\n")
	writeTestFile(t, filepath.Join(proj, "Assets", "Prefabs", "P.prefab"), "fake prefab\n")
	writeTestFile(t, filepath.Join(proj, "fcconfig.json"), "{}\n")
	egenAbs := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egenAbs, "fake00001")
	compiledLive := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
	if err := os.MkdirAll(compiledLive, 0o755); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(stage, "cache")
	logPath := filepath.Join(stage, "invocations.jsonl")
	env := append(append([]string{}, os.Environ()...),
		"FCC_WRAPPER_V2=serve",
		"FCC_CACHE_DIR="+cacheRoot,
		"FCC_STUB_SERVE=1",
		"FAKE_SESSION_SUFFIX=fake00001",
		"FAKE_LOG="+logPath,
		"FAKE_STATE="+filepath.Join(stage, "fake-state.json"))
	args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled",
		"-e", "Temp/UGCLanguage/editorGen",
		"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
		"-g", "-bnd", "-----------boundary-----------", "-d"}

	run := func(step string) {
		t.Helper()
		cmd := exec.Command(wrapperExe, args...)
		cmd.Dir = proj
		cmd.Env = env
		var so, se bytes.Buffer
		cmd.Stdout = &so
		cmd.Stderr = &se
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: wrapper exit err=%v stdout=%q stderr=%q", step, err, so.String(), se.String())
		}
	}
	fakeCalls := func() int {
		t.Helper()
		data, err := os.ReadFile(logPath)
		if err != nil {
			return 0
		}
		n := 0
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if strings.TrimSpace(line) != "" {
				n++
			}
		}
		return n
	}
	records := func() []map[string]any {
		t.Helper()
		path := filepath.Join(cacheRoot, shadowLogName)
		if _, err := os.Stat(path); err != nil {
			return nil
		}
		return readJSONLines(t, path)
	}
	snapshotDirs := func() map[string]Meta {
		t.Helper()
		entries, err := os.ReadDir(cacheRoot)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Meta{}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(cacheRoot, e.Name())
			m, ok := loadMeta(dir)
			if !ok || m.Cwd != proj {
				continue
			}
			out[dir] = m
		}
		if len(out) == 0 {
			t.Fatal("no snapshot stored under cache root")
		}
		return out
	}
	blobBytes := func(rel string) []byte {
		t.Helper()
		p := findBlobKind(compiledLive, rel, false)
		if p == "" {
			t.Fatalf("blob for %s not found in live compiled dir", rel)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	graphNameOf := func(rel string) string {
		t.Helper()
		p := findBlobKind(compiledLive, rel, false)
		if p == "" {
			t.Fatalf("blob for %s not found", rel)
		}
		g := decodeMsg(unwrapBlob(readFileBytes(p)), "Graph")
		return msgStr(g, graphFieldName)
	}

	// 1. Baseline: full compile + store.
	run("baseline")
	if got := fakeCalls(); got != 1 {
		t.Fatalf("baseline fake calls = %d, want 1", got)
	}
	snaps1 := snapshotDirs()
	if len(snaps1) != 1 {
		t.Fatalf("baseline must store exactly one snapshot, got %d", len(snaps1))
	}
	var snapDir string
	for d := range snaps1 {
		snapDir = d
	}
	if _, err := os.Stat(filepath.Join(snapDir, contractsNormalizedName)); err != nil {
		t.Fatalf("baseline snapshot must store contracts-normalized.json: %v", err)
	}
	recs := records()
	if len(recs) == 0 || recs[len(recs)-1]["verdict"] != verdictBaselineStored {
		t.Fatalf("baseline last verdict = %v, want %s (recs=%v)", recs, verdictBaselineStored, recs)
	}
	blobA1 := blobBytes("Assets/Scripts/Client_A.fcg")
	blobB1 := blobBytes("Assets/Scripts/Client_B.fcg")

	// 2. No-change: HIT, compiler not invoked.
	run("hit")
	if got := fakeCalls(); got != 1 {
		t.Fatalf("HIT must not invoke the fake compiler, calls = %d", got)
	}
	recs = records()
	if recs[len(recs)-1]["verdict"] != verdictHit {
		t.Fatalf("no-change verdict = %v, want HIT", recs[len(recs)-1])
	}

	// 3. Logic-only edit: merge PASS via stub iso-compile.
	writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Client_A.fcg"),
		"import \"Client_B.fcg\"\ngraph ClientA {\n  text = \"hello-a2\"\n}\n")
	run("logic-edit")
	if got := fakeCalls(); got != 2 {
		t.Fatalf("logic-edit fake calls = %d, want 2 (one stub iso-compile)", got)
	}
	recs = records()
	passRec := recs[len(recs)-1]
	if passRec["verdict"] != verdictPass {
		t.Fatalf("logic-edit verdict = %v, want PASS (recs=%v)", passRec["verdict"], recs)
	}
	if passRec["stubServe"] != true {
		t.Fatalf("PASS record must come from the stub path: %v", passRec)
	}
	changed, _ := passRec["changed"].([]any)
	foundChanged := false
	for _, c := range changed {
		if c == "Assets/Scripts/Client_A.fcg" {
			foundChanged = true
		}
	}
	if !foundChanged {
		t.Fatalf("PASS detail changed = %v, want Client_A.fcg", changed)
	}
	if _, ok := passRec["pairs"]; !ok {
		t.Fatalf("PASS detail must carry pairs: %v", passRec)
	}
	blobA2 := blobBytes("Assets/Scripts/Client_A.fcg")
	blobB2 := blobBytes("Assets/Scripts/Client_B.fcg")
	if bytes.Equal(blobA1, blobA2) {
		t.Fatal("logic edit must rewrite the changed graph blob")
	}
	if !bytes.Equal(blobB1, blobB2) {
		t.Fatal("unchanged graph blob must stay byte-identical (prev-space serve)")
	}
	snaps2 := snapshotDirs()
	if len(snaps2) != 2 {
		t.Fatalf("merge PASS must store a snapshot under the new key (2 total), got %d", len(snaps2))
	}
	newSnap := ""
	for d := range snaps2 {
		if d != snapDir {
			newSnap = d
		}
	}
	if newSnap == "" {
		t.Fatal("merge PASS snapshot dir not found beside baseline")
	}
	if _, err := os.Stat(filepath.Join(newSnap, contractsNormalizedName)); err != nil {
		t.Fatalf("merge PASS snapshot must store contracts-normalized.json: %v", err)
	}

	// 4. Interface edit (graph rename): stub semantic fallback, then
	// full compile. The fake log grows by stub-attempt + full = 2.
	writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Client_A.fcg"),
		"import \"Client_B.fcg\"\ngraph ClientZ {\n  text = \"hello-a2\"\n}\n")
	run("interface-edit")
	if got := fakeCalls(); got != 4 {
		t.Fatalf("interface-edit fake calls = %d, want 4 (stub attempt + full)", got)
	}
	recs = records()
	if len(recs) < 2 {
		t.Fatalf("interface-edit must log fallback + full records: %v", recs)
	}
	fb := recs[len(recs)-2]
	last := recs[len(recs)-1]
	if fb["verdict"] != verdictFallbackInterfaceChanged {
		t.Fatalf("second-last verdict = %v, want %s (recs=%v)", fb["verdict"], verdictFallbackInterfaceChanged, recs)
	}
	if fb["stubSkipFullIso"] != true {
		t.Fatalf("interface fallback must skip the full iso (semantic): %v", fb)
	}
	if last["verdict"] != verdictGateBlocked {
		t.Fatalf("last verdict = %v, want gate-blocked after full compile", last["verdict"])
	}
	if name := graphNameOf("Assets/Scripts/Client_A.fcg"); name != "ClientZ" {
		t.Fatalf("full compile after fallback must produce ClientZ graph, got %q", name)
	}

	// No isolated/merged leftovers in the cache root.
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		for _, pfx := range []string{"shadow-iso-", "shadow-stub-", "shadow-merged-"} {
			if strings.HasPrefix(e.Name(), pfx) {
				t.Fatalf("leftover temp dir after merge spawns: %s", e.Name())
			}
		}
	}
}
