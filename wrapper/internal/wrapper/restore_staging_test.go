package wrapper

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// End-to-end preserved-copy restore staging test (fake compiler
// binary): builds the v2 wrapper, stages it beside the v2 fake
// compiler (fccompile_external.real.exe) in a temp dir, and drives:
//
//  1. baseline store with FAKE_ID_DRIFT=1 seed 111111 (full compile,
//     snapshot + preserved editorGen stored);
//  2. a direct fake-compiler regeneration with seed 222222 -- the
//     stand-in for the editor rewriting EditorGenSymbol.json with a
//     fresh volatile ERes generation between spawns (this direct run
//     IS logged, so the count is snapshotted after it);
//  3. a wrapper run that must HIT via the restore path: stable parts
//     equal, generation token differs, snapshot stored good -> the
//     preserved editorGen is restored over the live one and the
//     snapshot compiled output is served with ZERO fake-compiler
//     invocations on the HIT run.
//
// Stub limitation, deliberately not asserted here: the fake
// compiler's compiled blobs stay byte-identical under FAKE_ID_DRIFT
// (drift rewrites only EditorGenSymbol.json; blob builders embed
// fixed constants, never the drifted ERes IDs -- unlike the real
// compiler). This test therefore asserts serve/restore behaviour
// (verdict, zero invocations, live symbol == preserved copy), NOT
// blob-ID correctness under drift.
//
// The initial symbol is crafted so drift permutes ONLY volatile
// IDs: every stable entry carries a string (non-numeric) ID, which
// the fake drift leaves untouched, while the six ERes*/EResKey*
// enums carry the only numeric IDs. The REA stable hash is thus
// identical across seeds and only the generation token moves --
// exactly the editor-regeneration shape the restore path exists for.
func TestRestoreServeStagingWithFakeCompilerDrift(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fakeDir := filepath.Join(wd, "..", "..", "..", "fake-compiler")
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
	build := exec.Command("go", "build", "-o", wrapperExe, ".")
	build.Dir = filepath.Join(wd, "..", "..") // wrapper module root (package main)
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("build v2 wrapper: %v\n%s", berr, out)
	}
	fakeBytes, err := os.ReadFile(fakeExe)
	if err != nil {
		t.Fatal(err)
	}
	stagedFake := filepath.Join(stage, realExePrimaryName)
	if err := os.WriteFile(stagedFake, fakeBytes, 0o755); err != nil {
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
	driftInitSymbol := `{"NameSpace":{"Name":"ns","ID":0,"UIDSeed":100010},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{` +
		`"Components":[{"Name":"FakeComp","ID":"comp-string","Props":[{"Name":"Arg0","ID":"prop-string"}]}],` +
		`"Events":[{"Name":"OnFake","ID":"evt-string"}],` +
		`"Enums":[{"Name":"EPhase","ID":"ephase-string","Items":[]},` +
		`{"Name":"EResUI","ID":-111111,"Items":[{"Name":"Hud","Value":"hud-res"},{"Name":"Menu","Value":"menu-res"}]},` +
		`{"Name":"EResScene","ID":-222222,"Items":[{"Name":"Main","Value":"main-res"}]},` +
		`{"Name":"EResKeyUI","ID":333333,"Items":[]},` +
		`{"Name":"EResKeyScene","ID":444444,"Items":[]},` +
		`{"Name":"EResWorld","ID":-555555,"Items":[{"Name":"Ground","Value":"ground-res"}]},` +
		`{"Name":"EResKeyWorld","ID":666666,"Items":[]}],` +
		`"Graphs":[{"Name":"MyGraph","ID":"graph-string","Props":[{"Name":"VarA","ID":"p1"}]},` +
		`{"Name":"Res","ID":"` + registrationIDPrefix + `fake00001","Props":[` +
		`{"Name":"UI","ID":"EDITOR_GEN_Resourceui"}]}]}}]}`
	writeTestFile(t, filepath.Join(egenAbs, editorGenSymbolName), driftInitSymbol)
	compiledLive := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
	if err := os.MkdirAll(compiledLive, 0o755); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(stage, "cache")
	logPath := filepath.Join(stage, "invocations.jsonl")
	envWithSeed := func(seed string) []string {
		env := append([]string{}, os.Environ()...)
		return append(env,
			"FCC_WRAPPER_V2=serve",
			"FCC_CACHE_DIR="+cacheRoot,
			"FCC_STUB_SERVE=1",
			"FAKE_SESSION_SUFFIX=fake00001",
			"FAKE_LOG="+logPath,
			"FAKE_STATE="+filepath.Join(stage, "fake-state.json"),
			"FAKE_ID_DRIFT=1",
			"FAKE_DRIFT_SEED="+seed,
		)
	}
	args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled",
		"-e", "Temp/UGCLanguage/editorGen",
		"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
		"-g", "-bnd", "-----------boundary-----------", "-d"}

	run := func(step string, exe, seed string) {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Dir = proj
		cmd.Env = envWithSeed(seed)
		var so, se bytes.Buffer
		cmd.Stdout = &so
		cmd.Stderr = &se
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: exit err=%v stdout=%q stderr=%q", step, err, so.String(), se.String())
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
	snapshotDir := func() string {
		t.Helper()
		entries, err := os.ReadDir(cacheRoot)
		if err != nil {
			t.Fatal(err)
		}
		found := ""
		n := 0
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(cacheRoot, e.Name())
			m, ok := loadMeta(dir)
			if !ok || m.Cwd != proj {
				continue
			}
			found = dir
			n++
		}
		if n != 1 {
			t.Fatalf("want exactly one snapshot for proj, got %d", n)
		}
		return found
	}

	// 1. Baseline: full compile with drift seed 111111 + store.
	run("baseline", wrapperExe, "111111")
	if got := fakeCalls(); got != 1 {
		t.Fatalf("baseline fake calls = %d, want 1", got)
	}
	snapDir := snapshotDir()
	snapEgen := filepath.Join(snapDir, editorGenDirName)
	preservedSym, err := os.ReadFile(filepath.Join(snapEgen, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	preservedMeta, ok := loadMeta(snapDir)
	if !ok {
		t.Fatal("baseline snapshot meta must load")
	}
	if preservedMeta.SymbolBad {
		t.Fatal("baseline snapshot must be stored from a good symbol")
	}
	if preservedMeta.GenerationToken == "" ||
		preservedMeta.GenerationToken != generationTokenOfEgen(snapEgen) {
		t.Fatalf("stored token = %q, want token of preserved copy %q",
			preservedMeta.GenerationToken, generationTokenOfEgen(snapEgen))
	}
	liveSym, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(liveSym, preservedSym) {
		t.Fatal("setup: live symbol after baseline must equal the preserved copy")
	}

	// 2. Editor-regeneration stand-in: direct fake compile, seed
	// 222222. Only the volatile ERes IDs move.
	run("regen-direct", stagedFake, "222222")
	if got := fakeCalls(); got != 2 {
		t.Fatalf("regen fake calls = %d, want 2 (baseline + direct regen)", got)
	}
	regenSym, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(regenSym, preservedSym) {
		t.Fatal("setup: drift seeds 111111/222222 must produce different symbol bytes")
	}
	liveStable, liveToken := symbolPartsOfEgen(egenAbs)
	snapStable, snapToken := symbolPartsOfEgen(snapEgen)
	if !symbolPartsParseable(liveStable, liveToken) || !symbolPartsParseable(snapStable, snapToken) {
		t.Fatalf("setup: both symbols must be parseable: live %q/%q snap %q/%q", liveStable, liveToken, snapStable, snapToken)
	}
	if liveStable != snapStable {
		t.Fatalf("setup: stable parts must be equal under ERes-only drift: live %q snap %q", liveStable, snapStable)
	}
	if liveToken == snapToken || liveToken == preservedMeta.GenerationToken {
		t.Fatal("setup: generation token must differ after regeneration")
	}

	// 3. Wrapper run: HIT via restore, zero compiler invocations.
	before := fakeCalls()
	run("hit-restore", wrapperExe, "222222")
	if got := fakeCalls(); got != before {
		t.Fatalf("HIT run must not invoke the fake compiler: calls %d -> %d", before, got)
	}
	v2recs := readJSONLines(t, filepath.Join(cacheRoot, shadowV2LogName))
	if len(v2recs) == 0 {
		t.Fatal("no shadow-v2 records")
	}
	last := v2recs[len(v2recs)-1]
	if last["verdict"] != verdictHit || last["path"] != "hit" {
		t.Fatalf("restored HIT verdict/path = %v/%v, want HIT/hit (rec=%v)", last["verdict"], last["path"], last)
	}
	if last["regTokenRestored"] != true {
		t.Fatalf("restored HIT must record regTokenRestored=true: %v", last)
	}
	if _, err := os.Stat(filepath.Join(compiledLive, scriptManifestName)); err != nil {
		t.Fatalf("HIT must serve the compiled manifest: %v", err)
	}
	// The live symbol afterwards is the preserved compile-generation
	// copy (same session suffix in this scenario, so no remap).
	afterSym, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(afterSym, preservedSym) {
		t.Fatalf("live symbol after HIT must equal preserved copy:\n got %s\nwant %s", afterSym, preservedSym)
	}
}
