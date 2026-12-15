package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Keep the library root separate from project and cache .fcc files.
// Embed the exact fake compiler fingerprint only in this disposable build.
// Production has no runtime flag for accepting unreviewed executables.
func stageTestCompilers(t *testing.T) (stage, wrapperExe string) {
	t.Helper()
	stage = t.TempDir()
	bin := filepath.Join(stage, "bin")
	wrapperExe = filepath.Join(bin, "fccompile-wrapper.exe")
	build := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", append([]string{"build"}, args...)...)
		cmd.Dir = filepath.Join("..", "..")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %v: %v\n%s", args, err, b)
		}
	}
	fake := filepath.Join(bin, realExePrimaryName)
	writeTestFile(t, filepath.Join(bin, "StdLibrary.fcc"), "event StageStart()\nfunc StageCall()\n")
	build("-o", fake, "./cmd/fakefc")
	if err := os.WriteFile(filepath.Join(stage, realExePrimaryName), readFileBytes(fake), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(bin, "BuiltinSymbol.json"), `{"FileSpaces":[{"Path":"StdLibrary.fcc","Symbol":{"Components":[{"ID":0,"Name":"object"},{"ID":3,"Name":"int"},{"ID":5,"Name":"string"}],"Events":[{"ID":1,"Name":"StageStart"}],"APIs":[{"ID":1,"Name":"StageCall"}]}}]}`)
	tc, _, _, err := readToolchain(fake)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(stage, "profile.go")
	writeTestFile(t, src, fmt.Sprintf("package wrapper\nfunc init(){profiles=append(profiles,compatibility{Toolchain:toolchain{%q,%q,%q},Floor:100000,Adapter:\"fcc-v1\",Schema:\"fixture\"})}\n", tc.Compiler, tc.Libraries, tc.Mirror))
	dest, err := filepath.Abs("staging_profile.go")
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(stage, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{dest: src}})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, overlay, string(data))
	build("-overlay", overlay, "-o", wrapperExe, "./cmd/fcwrap")
	return stage, wrapperExe
}
func makeStagedEgen(t *testing.T, dir, suffix string) {
	makeGoodEgen(t, dir, suffix)
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), strings.Replace(goodSymbolJSON(suffix), `"Name":"NS"`, `"Name":"NS","UIDSeed":100010`, 1))
}
