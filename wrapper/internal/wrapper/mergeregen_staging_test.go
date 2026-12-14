package wrapper

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Staging test for the compileEgen snapshot selection (mergeiso
// reggate fix): when the editor regenerates editorGen between
// spawns (volatile token changes, stable registrations identical),
// the isolated compile must run against the SNAPSHOT's preserved
// editorGen so merge-serve engages instead of dying at the strict
// live regInputOK gate (live-editor trial 2026-12-13:
// every edit fell back merge:reggate -> full compile).
//
// Control: a genuine stable divergence (component renamed in the
// live symbol) must still fall back.

func regenSymbolJSON(eresID, suffix, compName string) string {
	return fmt.Sprintf(`{"NameSpace":{"Name":"NS","ID":0},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Components":[{"ID":14,"Name":%q,"Props":[{"ID":100008,"Name":"Arg0"}]}],"Enums":[{"ID":%s,"Name":"EResKey","Items":[{"Name":"Res0","Value":"fake-res-0"}]}]}}],"reg":"EDITOR_GEN_RESOURCE_REGISTERATION_ID%s"}`+"\n",
		compName, eresID, suffix)
}

func TestMergeRegenTokenStagingWithFakeCompiler(t *testing.T) {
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
	stageRoot := t.TempDir()
	wrapperExe := filepath.Join(stageRoot, "fccompile-wrapper.exe")
	build := exec.Command("go", "build", "-o", wrapperExe, ".")
	build.Dir = filepath.Join(wd, "..", "..") // wrapper module root (package main)
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("build v2 wrapper: %v\n%s", berr, out)
	}
	fakeBytes, err := os.ReadFile(fakeExe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageRoot, realExePrimaryName), fakeBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	type scenario struct {
		name       string
		regenComp  string
		wantPass   bool
		wantSnapEg bool
	}
	scenarios := []scenario{
		// Live egen is good (only its token drifted): compile runs
		// against the live generation (full builtin registrations),
		// eligibility comes from the snapshot path — no snapshot-dir
		// compile needed, so compileEgenSnapshot stays absent.
		{"token-regen-same-stable", "FakeComp", true, false},
		{"stable-diverged", "OtherComp", false, false},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			stage := filepath.Join(stageRoot, sc.name)
			if err := os.MkdirAll(stage, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stage, realExePrimaryName), fakeBytes, 0o755); err != nil {
				t.Fatal(err)
			}
			proj := filepath.Join(stage, "proj")
			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "G1.fcg"),
				"graph G1 {\n  text = \"g1-v1\"\n}\n")
			writeTestFile(t, filepath.Join(proj, "Assets", "Contracts", "Contract_K.fcc"),
				"contract FakeContract {\n  int x = 1\n}\n")
			writeTestFile(t, filepath.Join(proj, "fcconfig.json"), "{}\n")
			egenAbs := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
			writeTestFile(t, filepath.Join(egenAbs, editorGenSymbolName), regenSymbolJSON("111", "AAA111AAA", "FakeComp"))
			writeTestFile(t, filepath.Join(egenAbs, "EditorGenLib.fcc"), "// fake egen lib\n")
			writeTestFile(t, filepath.Join(egenAbs, "stream.fcc"), "egen-stream-v1\n")
			compiledLive := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
			if err := os.MkdirAll(compiledLive, 0o755); err != nil {
				t.Fatal(err)
			}
			cacheRoot := filepath.Join(stage, "cache")
			env := append(append([]string{}, os.Environ()...),
				"FCC_WRAPPER_V2=serve",
				"FCC_CACHE_DIR="+cacheRoot,
				"FCC_STUB_SERVE=1",
				"FAKE_SESSION_SUFFIX=fake00001",
				"FAKE_ID_DRIFT=0",
				"FAKE_LOG="+filepath.Join(stage, "invocations.jsonl"),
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
					t.Fatalf("%s/%s: wrapper err=%v stdout=%q stderr=%q", sc.name, step, err, so.String(), se.String())
				}
			}

			run("baseline")

			// Simulate the editor regenerating editorGen before the
			// next spawn: volatile ERes ID + suffix change (token
			// drifts), stable registrations identical (unless the
			// control scenario renames the component).
			writeTestFile(t, filepath.Join(egenAbs, editorGenSymbolName), regenSymbolJSON("222", "BBB222BBB", sc.regenComp))
			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "G1.fcg"),
				"graph G1 {\n  text = \"g1-v2\"\n}\n")
			run("merge")

			recordsV2 := readJSONLines(t, filepath.Join(cacheRoot, shadowV2LogName))
			if len(recordsV2) == 0 {
				t.Fatalf("%s: no shadow-v2 records", sc.name)
			}
			rec := recordsV2[len(recordsV2)-1]
			gotPass := rec["verdict"] == verdictPass
			if gotPass != sc.wantPass {
				t.Fatalf("%s: verdict=%v wantPass=%v record=%v v1=%v", sc.name, rec["verdict"], sc.wantPass, rec, readJSONLines(t, filepath.Join(cacheRoot, shadowLogName)))
			}
			recordsV1 := readJSONLines(t, filepath.Join(cacheRoot, shadowLogName))
			sawSnapEgen := false
			for _, r := range recordsV1 {
				if r["compileEgenSnapshot"] == true {
					sawSnapEgen = true
				}
			}
			if sawSnapEgen != sc.wantSnapEg {
				t.Fatalf("%s: compileEgenSnapshot=%v want %v (all records: %v)", sc.name, sawSnapEgen, sc.wantSnapEg, recordsV1)
			}
		})
	}
}
