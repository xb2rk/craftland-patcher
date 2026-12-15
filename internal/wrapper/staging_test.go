package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"encoding/json"
	"fmt"
	"io"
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
	if err := os.WriteFile(filepath.Join(stage, realExePrimaryName), pathutil.ReadFileBytes(fake), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(bin, "BuiltinSymbol.json"), `{"FileSpaces":[{"Path":"StdLibrary.fcc","Symbol":{"Components":[{"ID":0,"Name":"object"},{"ID":3,"Name":"int"},{"ID":5,"Name":"string"}],"Events":[{"ID":1,"Name":"StageStart"}],"APIs":[{"ID":1,"Name":"StageCall"}]}}]}`)
	tc, _, _, err := generation.ReadToolchain(fake)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(stage, "profile.go")
	writeTestFile(t, src, fmt.Sprintf("package wrapper\nimport \"craftland/internal/generation\"\nfunc init(){generation.Profiles=append(generation.Profiles,generation.Compatibility{Toolchain:generation.Toolchain{%q,%q,%q},Floor:100000,Adapter:\"fcc-v1\",Schema:\"fixture\"})}\n", tc.Compiler, tc.Libraries, tc.Mirror))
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

// serveHitDirs is a convenience wrapper building a minimal GateInput
// from explicit dirs (used by tests and simple callers). The caller
// must have already established that serving is safe (gates passed);
// serveHit still applies its own defenses (bad snapshot symbol,
// non-restorable token mismatch when a stored token is supplied) and
// the remap-length logic via generation.RegistrationRemapPair.
func serveHitDirs(cacheDir, outAbs, egenAbs string, meta Meta, stdout, stderr io.Writer) ServeResult {
	in := &GateInput{
		CacheDir:     cacheDir,
		Key:          meta.Key,
		EgenAbs:      egenAbs,
		OutAbs:       outAbs,
		SnapEgen:     filepath.Join(cacheDir, editorGenDirName),
		SnapCompiled: filepath.Join(cacheDir, compiledDirName),
		Meta:         meta,
		MetaOK:       true,
	}
	return serveHit(in, stdout, stderr)
}

func fileHashes(cwd string, inDirs []string) (map[string]string, bool) {
	cands, complete := generation.CollectInputFiles(cwd, inDirs)
	hashes, _, hashOK := generation.HashCandidatesParallel(cands, generation.DefaultWorkers())
	return hashes, complete && hashOK
}

// pinLegacyProfile pins a generation context built from the reviewed
// profile[0] data for tests that exercise role/scalar resolution without
// a full generation.Toolchain fixture. It fails the test if a generation is already
// pinned, so accidental double-pins surface immediately.
// Optional integration tests must exercise the same registry-backed
// validators as the real wrapper.
func pinIntegrationGeneration(t *testing.T, editorGen string) *generation.Context {
	t.Helper()
	ctx, err := generation.NewGeneration(os.Getenv("FC_TEST_COMPILER"), editorGen)
	if err != nil {
		t.Fatalf("pin integration compiler (set FC_TEST_COMPILER): %v", err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already pinned")
	}
	t.Cleanup(func() { generation.ProcessGeneration.CompareAndSwap(ctx, nil) })
	return ctx
}

func pinLegacyProfile(t *testing.T) {
	t.Helper()
	prof := generation.Compatibility{Floor: 100000}
	if len(generation.Profiles) > 0 {
		prof = generation.Profiles[0]
	}
	aliases := make(map[uint64][]string, len(generation.BuiltinScalarTypeNames))
	for id, name := range generation.BuiltinScalarTypeNames {
		aliases[id] = []string{name}
	}
	ctx := &generation.Context{
		Profile: prof,
		Registry: generation.Registry{
			Types:       generation.BuiltinScalarTypeNames,
			TypeAliases: aliases,
			Roles:       prof.Roles,
		},
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	t.Cleanup(func() { generation.ProcessGeneration.CompareAndSwap(ctx, nil) })
}
