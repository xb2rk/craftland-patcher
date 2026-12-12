package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Staging test for M2 append-interface serving (FCC_V2_M2_APPEND=1,
// docs/M2-DESIGN.md) against the fake compiler:
//
//   - named append + M2 ON:  merge PASS, appended member present in
//     output, pre-existing members canon-equal to prev (subset check
//     is internal; here we assert the appended line exists and the
//     untouched Keep graph stays byte-identical).
//   - named append + M2 OFF: fallback (no merge PASS), append
//     classification recorded in shadow detail.
//   - unnamed append + M2 ON: fallback (unseeded custom types stay
//     fail-closed) but the served output is still a correct full
//     compile containing the new members.

func TestMergeAppendOnlyStagingWithFakeCompiler(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fakeDir := filepath.Join(wd, "..", "fake-compiler")
	fakeExe := filepath.Join(fakeDir, "fccompile_external.real.exe")
	if _, err := os.Stat(fakeExe); err != nil {
		build := exec.Command("go", "build", "-o", fakeExe, ".")
		build.Dir = fakeDir
		if out, berr := build.CombinedOutput(); berr != nil {
			t.Skipf("fake compiler missing and build failed: %v\n%s", berr, out)
		}
	}
	stageRoot := t.TempDir()
	wrapperExe := filepath.Join(stageRoot, "fccompile-wrapper.exe")
	build := exec.Command("go", "build", "-o", wrapperExe, ".")
	build.Dir = wd
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("build v2 wrapper: %v\n%s", berr, out)
	}
	fakeBytes, err := os.ReadFile(fakeExe)
	if err != nil {
		t.Fatal(err)
	}
	// The wrapper resolves the real compiler beside its own exe.
	if err := os.WriteFile(filepath.Join(stageRoot, realExePrimaryName), fakeBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	type scenario struct {
		name       string
		appendMode string // "named" | "unnamed"
		m2         bool
		wantPass   bool
	}
	scenarios := []scenario{
		{"named-append-m2-on", "named", true, true},
		{"named-append-m2-off", "named", false, false},
		{"unnamed-append-m2-on", "unnamed", true, false},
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
			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "Keep.fcg"),
				"graph KeepG {\n  text = \"keep\"\n}\n")
			writeTestFile(t, filepath.Join(proj, "Assets", "Contracts", "Contract_K.fcc"),
				"contract FakeContract {\n  int x = 1\n}\n")
			writeTestFile(t, filepath.Join(proj, "fcconfig.json"), "{}\n")
			egenAbs := filepath.Join(proj, "Temp", "UGCLanguage", "editorGen")
			makeGoodEgen(t, egenAbs, "fake00001")
			compiledLive := filepath.Join(proj, "Temp", "UGCLanguage", "compiled")
			if err := os.MkdirAll(compiledLive, 0o755); err != nil {
				t.Fatal(err)
			}
			cacheRoot := filepath.Join(stage, "cache")
			logPath := filepath.Join(stage, "invocations.jsonl")
			baseEnv := append(append([]string{}, os.Environ()...),
				"FCC_WRAPPER_V2=serve",
				"FCC_CACHE_DIR="+cacheRoot,
				"FCC_STUB_SERVE=1",
				"FAKE_SESSION_SUFFIX=fake00001",
				"FAKE_ID_DRIFT=0",
				"FAKE_LOGIC_TYPES=0",
				"FAKE_APPEND_NAMED=0",
				"FAKE_LOG="+logPath,
				"FAKE_STATE="+filepath.Join(stage, "fake-state.json"))
			// M2 must start from a clean slate in the OFF scenario even
			// if the outer environment enables it.
			filtered := baseEnv[:0]
			for _, e := range baseEnv {
				if !strings.HasPrefix(e, "FCC_V2_M2_APPEND=") {
					filtered = append(filtered, e)
				}
			}
			baseEnv = filtered
			mergeEnv := append(append([]string{}, baseEnv...), "FAKE_SHUFFLE=1")
			switch sc.appendMode {
			case "named":
				mergeEnv = append(mergeEnv, "FAKE_APPEND_NAMED=2")
			case "unnamed":
				mergeEnv = append(mergeEnv, "FAKE_LOGIC_TYPES=2")
			}
			if sc.m2 {
				mergeEnv = append(mergeEnv, "FCC_V2_M2_APPEND=1")
			}
			args := []string{"-i", "Assets", "-o", "Temp/UGCLanguage/compiled",
				"-e", "Temp/UGCLanguage/editorGen",
				"-s", "Temp/UGCLanguage/editorGen/EditorGenSymbol.json",
				"-g", "-bnd", "-----------boundary-----------", "-d"}
			run := func(step string, env []string) {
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
			blobBytes := func(rel string) []byte {
				t.Helper()
				pp := findBlobKind(compiledLive, rel, false)
				if pp == "" {
					t.Fatalf("%s: blob for %s missing", sc.name, rel)
				}
				b, err := os.ReadFile(pp)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			canonOf := func(rel string) string {
				t.Helper()
				pp := findBlobKind(compiledLive, rel, false)
				if pp == "" {
					t.Fatalf("%s: blob for %s missing (canon)", sc.name, rel)
				}
				g := decodeMsg(unwrapBlob(readFileBytes(pp)), "Graph")
				return canonGraphStr(g, genMaps(compiledLive), propNameIndex(compiledLive), eventIndexByID(compiledLive))
			}

			run("baseline", baseEnv)
			keepBaseline := blobBytes("Assets/Scripts/Keep.fcg")

			writeTestFile(t, filepath.Join(proj, "Assets", "Scripts", "G1.fcg"),
				"graph G1 {\n  text = \"g1-v2\"\n}\n")
			run("merge", mergeEnv)

			recordsV2 := readJSONLines(t, filepath.Join(cacheRoot, shadowV2LogName))
			if len(recordsV2) == 0 {
				t.Fatalf("%s: no shadow-v2 records", sc.name)
			}
			rec := recordsV2[len(recordsV2)-1]
			recordsV1 := readJSONLines(t, filepath.Join(cacheRoot, shadowLogName))
			sawAppendClass := false
			for _, r := range recordsV1 {
				if r["interfaceAppendOnly"] == true {
					sawAppendClass = true
				}
			}
			if !sawAppendClass {
				t.Fatalf("%s: expected interfaceAppendOnly classification in shadow detail: %v", sc.name, recordsV1)
			}
			gotPass := rec["verdict"] == verdictPass
			if gotPass != sc.wantPass {
				t.Fatalf("%s: verdict=%v wantPass=%v record=%v", sc.name, rec["verdict"], sc.wantPass, rec)
			}
			if sc.wantPass {
				// Merge detail (incl. m2AppendGraphs) lands in the v1
				// shadow log via the observer merge fields.
				sawM2 := false
				for _, r := range recordsV1 {
					if r["m2AppendGraphs"] == float64(1) {
						sawM2 = true
					}
				}
				if !sawM2 {
					t.Fatalf("%s: expected m2AppendGraphs=1 in shadow detail: %v", sc.name, recordsV1)
				}
				canon := canonOf("Assets/Scripts/G1.fcg")
				if !strings.Contains(canon, "appendvar_0") {
					t.Fatalf("%s: appended member missing from served canon:\n%s", sc.name, canon)
				}
				if !bytes.Equal(blobBytes("Assets/Scripts/Keep.fcg"), keepBaseline) {
					t.Fatalf("%s: untouched Keep blob changed", sc.name)
				}
			} else {
				// Fallback must still serve correct output: appended
				// members present via the full compile.
				canon := canonOf("Assets/Scripts/G1.fcg")
				wantMember := "appendvar_0"
				if sc.appendMode == "unnamed" {
					wantMember = "logicvar_0"
				}
				if !strings.Contains(canon, wantMember) {
					t.Fatalf("%s: fallback output missing %s:\n%s", sc.name, wantMember, canon)
				}
			}
		})
	}
}
