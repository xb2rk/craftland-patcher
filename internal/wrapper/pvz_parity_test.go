package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"craftland/internal/store"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// compileProjectCopy keeps generated files and editorGen changes off the
// source project. The returned tree belongs to the current test.
func compileProjectCopy(t *testing.T, cwd string) string {
	t.Helper()
	return compileEditedCopy(t, cwd, nil)
}
func compileEditedCopy(t *testing.T, cwd string, edit func(string)) string {
	t.Helper()
	if os.Getenv("FC_TEST_COMPILER") == "" {
		t.Fatal("set FC_TEST_COMPILER to the genuine compiler")
	}
	dir := t.TempDir()
	err := filepath.WalkDir(filepath.Join(cwd, "Assets"), func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".fcc", ".fcg", ".fcgt", ".meta":
		default:
			return nil
		}
		rel, _ := filepath.Rel(cwd, p)
		dst := filepath.Join(dir, rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Libraries", "Temp/UGCLanguage/editorGen"} {
		if _, err := os.Stat(filepath.Join(cwd, name)); err == nil {
			if err := store.CopyTreeDir(filepath.Join(cwd, name), filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(cwd, fcConfigName)); err == nil {
		if err = os.WriteFile(filepath.Join(dir, fcConfigName), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	copyTempFCConfig(cwd, dir)
	eg := "Temp/UGCLanguage/editorGen"
	if edit != nil {
		edit(dir)
	}
	prepRoot(dir, filepath.Join(dir, eg))
	cmd := exec.Command(os.Getenv("FC_TEST_COMPILER"), "-i", "Assets", "-o", "compiled", "-e", eg, "-s", eg+"/EditorGenSymbol.json", "-g", "-bnd", defaultBoundary)
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, truncateStr(string(b), 400))
	}
	return dir
}

func TestCleanGraphOnlySnapshot(t *testing.T) {
	project := os.Getenv("FC_GRAPH_PROJECT")
	if project == "" {
		t.Skip("optional graph-only full compile")
	}
	dir := compileProjectCopy(t, project)
	hashes, complete := fileHashes(dir, []string{"Assets"})
	if !complete || !graphOnlyOutput(filepath.Join(dir, "compiled"), hashes) {
		t.Fatal("expected a complete graph-only project")
	}
	checkGraphSnapshot(t, filepath.Join(dir, "compiled"), filepath.Join(dir, "Temp/UGCLanguage/editorGen"))
}

func TestPVZCleanReplication(t *testing.T) {
	cwd := os.Getenv("FC_TEST_PROJECT")
	if cwd == "" {
		t.Skip("optional PVZ integration")
	}
	dir := compileProjectCopy(t, cwd)
	eg := "Temp/UGCLanguage/editorGen"
	clean := filepath.Join(dir, "compiled")
	if generation.ProcessGeneration.Load() == nil {
		if ctx, err := generation.NewGeneration(os.Getenv("FC_TEST_COMPILER"), filepath.Join(dir, eg)); err == nil && generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
			defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
		}
	}
	if err := validateReplication(clean); err != nil {
		t.Fatal(err)
	}
	t.Run("proof", func(t *testing.T) { checkReplicationProof(t, clean) })
	// Compare in name space because compiler IDs are generation-local.
	names := func(d string) string {
		m, err := generation.LoadManifest(filepath.Join(d, scriptManifestName))
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		props := generation.PropNameIndex(d)
		for gid, rel := range generation.GraphID2Path(m) {
			if !strings.HasSuffix(rel, ".fcg") {
				continue
			}
			g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(d, gid))), "Graph")
			generation.ScanGraphIDs(generation.ProcessGeneration.Load(), g, nil, nil, nil, func(f *compwire.Msg) {
				if generation.ProcessGeneration.Load().RoleOf(f).Space != "prop" {
					return
				}
				args := compwire.MsgList(f, compwire.FuncCallerFieldParams)
				if len(args) < 2 {
					t.Fatal(rel)
				}
				id, _ := compwire.MsgVar(args[1], compwire.VarValueFieldInt64Value)
				if props[id] != "" {
					rows = append(rows, fmt.Sprint(rel, " ", compwire.MsgStr(f, compwire.FuncCallerFieldName), " ", props[id]))
				}
			})
		}
		sort.Strings(rows)
		t.Log(d, len(rows))
		return strings.Join(rows, "\n")
	}
	// Each replay starts from its own snapshot. Inventory must actually merge.
	for _, tc := range []struct {
		file     string
		contract bool
		logic    bool
	}{
		{file: "Contracts/CustomConfig.fcc", contract: true}, {file: "UI/Server_UIInventory.fcg"}, {file: "UI/Server_UIInventory.fcg", logic: true},
	} {
		label := tc.file
		if tc.logic {
			label += "/logic"
		}
		t.Run(label, func(t *testing.T) {
			prev := filepath.Join(t.TempDir(), "baseline")
			egen := filepath.Join(dir, eg)
			compiler := os.Getenv("FC_TEST_COMPILER")
			hashes, complete := fileHashes(dir, []string{"Assets"})
			if !complete {
				t.Fatal("hashes incomplete")
			}
			meta := Meta{Cwd: dir, Key: "baseline", RegHash: generation.RegFingerprint(dir, egen), CompilerHash: generation.CompilerHashOf(compiler), GenerationToken: generation.GenerationTokenOfEgen(egen)}
			if err := storeWithRetry(prev, meta, hashes, clean, egen, nil, nil, merge.NormalizedContractHashes(dir)); err != nil {
				t.Fatal("store baseline", err)
			}
			cfg := filepath.Join(dir, "Assets", "Scripts", filepath.FromSlash(tc.file))
			b, err := os.ReadFile(cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(cfg, b, 0644); err != nil {
					t.Error(err)
				}
			})
			edited := string(b) + "\n// R1.10 replay\n"
			if tc.logic {
				const call = "HandleGridItemClicked(slotIndex, isDoubleClick)"
				if strings.Count(string(b), call) != 1 {
					t.Fatal("inventory fixture changed")
				}
				edited = strings.Replace(string(b), call, "HandleGridItemClicked(slotIndex + 1, isDoubleClick)", 1)
			}
			if err := os.WriteFile(cfg, []byte(edited), 0644); err != nil {
				t.Fatal(err)
			}
			current, complete := fileHashes(dir, []string{"Assets"})
			if !complete {
				t.Fatal("rehash incomplete")
			}
			merged, _, _, verdict, detail := tryMergeServe(generation.ProcessGeneration.Load(), dir, nil, nil, clean, egen, prev, compiler, hashes, current)
			if verdict != merge.VerdictPass || (detail.Extra["contractReuse"] == true) != tc.contract || (!tc.contract && detail.Transformed != 1) {
				t.Fatal(verdict, detail.Fields())
			}
			if err := validateReplication(merged); err != nil {
				t.Fatal(err)
			}
			expected := clean
			if tc.logic {
				expected = filepath.Join(compileProjectCopy(t, dir), compiledDirName)
				if err := validateReplication(expected); err != nil {
					t.Fatal(err)
				}
				canonical := func(base string) string {
					path := generation.FindBlobKind(base, "Assets/Scripts/"+tc.file, false)
					if path == "" {
						t.Fatal("missing graph", tc.file)
					}
					graph := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(path)), "Graph")
					return merge.CanonGraphStr(generation.ProcessGeneration.Load(), graph, generation.BuildGenMaps(base), generation.PropNameIndex(base), generation.EventIndexByID(base))
				}
				want := canonical(expected)
				if want == canonical(clean) {
					t.Fatal("logic edit not reflected")
				}
				if want != canonical(merged) {
					t.Fatal("inventory logic differs from full compile")
				}
			}
			if names(expected) != names(merged) {
				t.Fatal("custom property references differ")
			}
		})
	}
}
