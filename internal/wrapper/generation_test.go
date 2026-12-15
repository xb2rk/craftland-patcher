package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestInstalledGeneration(t *testing.T) {
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" {
		t.Skip("set FC_TEST_COMPILER")
	}
	for _, key := range []string{"FC_TEST_PROJECT", "FC_GRAPH_PROJECT"} {
		root := os.Getenv(key)
		if root == "" {
			t.Skip("set " + key)
		}
		c, err := generation.NewGeneration(exe, filepath.Join(root, "Temp/UGCLanguage/editorGen"))
		if err != nil {
			t.Fatal(key, err)
		}
		count := 0
		for _, a := range c.Registry.APIs {
			if len(a.Signatures) > 0 {
				count++
			}
		}
		t.Log(key, c.Profile.Version, c.Symbol.Seed, len(c.Registry.Types), len(c.Registry.APIs), count, len(c.Registry.Roles))
		if len(c.Registry.Types) == 0 || count == 0 {
			t.Fatal("incomplete harvest")
		}
	}
}

func generationFixture(t *testing.T) runFixture {
	t.Helper()
	t.Setenv("FCC_BUILD_KIND", "preview")
	f := baseRunFixture(t, false)
	root := filepath.Dir(f.inv.CompilerExe)
	writeTestFile(t, filepath.Join(root, "StdLibrary.fcc"), "func Announce(value EventID, data Map<int, List<object>>)\nfunc Display(s object) string\n")
	writeTestFile(t, filepath.Join(root, "BuiltinSymbol.json"), `{"FileSpaces":[{"Path":"StdLibrary.fcc","Symbol":{"Components":[{"ID":0,"Name":"object"},{"ID":8,"Name":"string"},{"ID":10,"Name":"Alias"},{"ID":10,"Name":"Alias2"}],"APIs":[{"Name":"Announce","ID":16},{"Name":"Display","ID":16}]}}]}`)
	writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), strings.Replace(goodSymbolJSON("AAA111"), `"Name":"NS"`, `"Name":"NS","UIDSeed":825`, 1))
	tc, _, _, err := generation.ReadToolchain(f.inv.CompilerExe)
	if err != nil {
		t.Fatal(err)
	}
	old := generation.Profiles
	generation.Profiles = append(generation.Profiles, generation.Compatibility{Toolchain: tc, Floor: 800, Adapter: "fcc-v1", Schema: "fixture", Roles: map[string]generation.OperandRole{"Announce": {Space: "event", Position: 0}}})
	t.Cleanup(func() { generation.Profiles = old })
	return f
}
func TestGenerationIdentity(t *testing.T) {
	f := generationFixture(t)
	c, err := generation.NewGeneration(f.inv.CompilerExe, f.inv.EgenAbs)
	if err != nil {
		t.Fatal(err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, c) {
		t.Fatal("busy")
	}
	defer generation.ProcessGeneration.CompareAndSwap(c, nil)
	if !c.ProtectedID(824) || c.ProtectedID(825) || c.ReservedID(824) || !c.ReservedID(799) || c.StableOperand("event", 16) {
		t.Fatal("seed or namespace confusion")
	}
	if !c.OwnerMatches(10, "Alias") || !c.OwnerMatches(10, "Alias2") || c.OwnerMatches(10, "Other") || c.OwnerMatches(8, "Alias") {
		t.Fatal("owner alias mismatch")
	}
	if len(c.Registry.TypeAliases[10]) != 2 || c.ScalarNames()[10] != "" {
		t.Fatal("ambiguous alias selected")
	}
	call := func(name string) *compwire.Msg {
		return msgOf(map[int][]any{compwire.FuncCallerFieldName: {"Invoke " + name}, compwire.FuncCallerFieldType: {uint64(16)}, compwire.FuncCallerFieldReturnType: {uint64(8)}, compwire.FuncCallerFieldParams: {&compwire.Msg{}}})
	}
	if id, _ := generation.BuiltinCall(generation.ProcessGeneration.Load(), call("Display")); id != 16 {
		t.Fatal("signature not resolved")
	}
	if id, _ := generation.BuiltinCall(generation.ProcessGeneration.Load(), call("Announce")); id != 0 {
		t.Fatal("operand call used as scalar")
	}
	if c.OperandSpace(call("Announce"), 0) != "event" || c.OperandSpace(call("Announce"), 1) != "" || c.OperandSpace(call("AnnounceOther"), 0) != "" {
		t.Fatal("bad role")
	}
	if sigs := c.Registry.APIs[generation.APIKey(16, "Announce")].Signatures; len(sigs) != 1 || len(sigs[0].Params) != 2 || sigs[0].Params[1] != "Map<int,List<object>>" {
		t.Fatal("generic parameter split", sigs)
	}
	changed := *c
	changed.Symbol.Seed++
	if changed.Input("same") == c.Input("same") {
		t.Fatal("seed omitted from key")
	}
}
func TestGenerationGate(t *testing.T) {
	f := generationFixture(t)
	runner := &fakeRunner{}
	run := func() {
		if code := runProfiled(f.inv, modeServe, runner, io.Discard, io.Discard); code != 0 {
			t.Fatal(code)
		}
	}
	run()
	run()
	if runner.captureCalls != 1 || runner.directCalls != 0 {
		t.Fatal("expected full then HIT", runner)
	}
	dir, m, ok := latestProfileFixture(t, f)
	if !ok || m.Generation == nil || m.Generation.ID == "" || m.Generation.EffectiveSeed != 825 {
		t.Fatal("missing record", m)
	}
	writeTestFile(t, filepath.Join(dir, generation.RegistryFile), "tampered")
	run()
	if runner.captureCalls != 2 {
		t.Fatal("served modified registry", runner)
	}
	_, next, ok := latestProfileFixture(t, f)
	if !ok || next.Generation.ID == m.Generation.ID {
		t.Fatal("generation reused")
	}
}
func latestProfileFixture(t *testing.T, f runFixture) (string, Meta, bool) {
	c, err := generation.NewGeneration(f.inv.CompilerExe, f.inv.EgenAbs)
	if err != nil {
		t.Fatal(err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, c) {
		t.Fatal("busy")
	}
	defer generation.ProcessGeneration.CompareAndSwap(c, nil)
	return latestPrevSnapshot(f.inv.CacheRoot, f.inv.Cwd, "")
}
func TestGenerationDrift(t *testing.T) {
	for _, file := range []string{"StdLibrary.fcc", "BuiltinSymbol.json", realExePrimaryName} {
		t.Run(file, func(t *testing.T) {
			f := generationFixture(t)
			p := filepath.Join(filepath.Dir(f.inv.CompilerExe), file)
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			st, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			b[0] ^= 1
			if err = os.WriteFile(p, b, 0644); err != nil {
				t.Fatal(err)
			}
			if err = os.Chtimes(p, st.ModTime(), st.ModTime()); err != nil {
				t.Fatal(err)
			}
			runner := &fakeRunner{directCode: 17}
			if status := runProfiled(f.inv, modeServe, runner, io.Discard, io.Discard); status != 17 || runner.directCalls != 1 || runner.captureCalls != 0 {
				t.Fatal("unknown generation.Toolchain was cached", runner)
			}
		})
	}
}

// Inventory only. Never promote a new generation.Toolchain just because it parsed.
func TestProfileCandidates(t *testing.T) {
	exe := os.Getenv("FC_TEST_COMPILER")
	if exe == "" {
		t.Skip("set FC_TEST_COMPILER")
	}
	tc, files, mirror, err := generation.ReadToolchain(exe)
	if err != nil {
		t.Fatal(err)
	}
	r, err := generation.HarvestRegistry(files, mirror, generation.Compatibility{})
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	withDecl, ambiguous := 0, 0
	for _, a := range r.APIs {
		if len(a.Signatures) > 0 {
			withDecl++
		}
		for _, d := range a.Signatures {
			for i, p := range d.Params {
				if p == "EventID" {
					roles = append(roles, a.Owner+"."+d.Name+"["+generation.U64s(uint64(i))+"]")
				}
			}
		}
	}
	for _, names := range r.TypeAliases {
		if len(names) > 1 {
			ambiguous++
		}
	}
	sort.Strings(roles)
	t.Logf("source %+v, libraries=%d types=%d ambiguous=%d APIs=%d withDeclaration=%d", tc, len(files), len(r.TypeAliases), ambiguous, len(r.APIs), withDecl)
	t.Log("EventID candidates (require graph witness)", roles)
}
func TestGenerationChangedWhileCompiling(t *testing.T) {
	f := generationFixture(t)
	run := &fakeRunner{captureHook: func() { writeTestFile(t, filepath.Join(f.inv.ExeDir, "late.fcc"), "func Changed()") }}
	if runProfiled(f.inv, modeServe, run, io.Discard, io.Discard) != 0 || run.captureCalls != 1 {
		t.Fatal("compile failed")
	}
	entries, err := os.ReadDir(f.inv.CacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, ok := loadMeta(filepath.Join(f.inv.CacheRoot, entry.Name())); ok {
			t.Fatal("published stale baseline")
		}
	}
}
func TestGenerationUntrustedRole(t *testing.T) {
	f := generationFixture(t)
	p := generation.Profiles[len(generation.Profiles)-1]
	_, files, mirror, err := generation.ReadToolchain(f.inv.CompilerExe)
	if err != nil {
		t.Fatal(err)
	}
	files["StdLibrary.fcc"] = []byte("func Announce(value int, data EventID)")
	if _, err = generation.HarvestRegistry(files, mirror, p); err == nil {
		t.Fatal("accepted changed role position")
	}
}
func TestGenerationSeedIsolation(t *testing.T) {
	f := generationFixture(t)
	r := &fakeRunner{}
	for _, seed := range []string{"825", "826", "826"} {
		writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), strings.Replace(goodSymbolJSON("AAA111"), `"Name":"NS"`, `"Name":"NS","UIDSeed":`+seed, 1))
		if runProfiled(f.inv, modeServe, r, io.Discard, io.Discard) != 0 {
			t.Fatal("run failed")
		}
	}
	if r.captureCalls != 2 || r.directCalls != 0 {
		t.Fatal("seed change must invalidate once", r)
	}
}
