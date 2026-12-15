package wrapper

import (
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
			if err := copyTreeDir(filepath.Join(cwd, name), filepath.Join(dir, name)); err != nil {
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
	if err := validateReplication(clean); err != nil {
		t.Fatal(err)
	}
	// Compare in name space because compiler IDs are generation-local.
	names := func(d string) string {
		m, err := loadManifest(filepath.Join(d, scriptManifestName))
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		props := propNameIndex(d)
		for gid, rel := range graphID2Path(m) {
			if !strings.HasSuffix(rel, ".fcg") {
				continue
			}
			g := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(d, gid))), "Graph")
			scanGraphIDs(g, nil, nil, nil, func(f *Msg) {
				if replSpaceOfFunc(f) != "prop" {
					return
				}
				args := msgList(f, funcCallerFieldParams)
				if len(args) < 2 {
					t.Fatal(rel)
				}
				id, _ := msgVar(args[1], varValueFieldInt64Value)
				if props[id] != "" {
					rows = append(rows, fmt.Sprint(rel, " ", msgStr(f, funcCallerFieldName), " ", props[id]))
				}
			})
		}
		sort.Strings(rows)
		t.Log(d, len(rows))
		return strings.Join(rows, "\n")
	}
	// Replay the normalized-only CustomConfig change in a private cache.
	prev := filepath.Join(t.TempDir(), "baseline")
	egen := filepath.Join(dir, eg)
	compiler := os.Getenv("FC_TEST_COMPILER")
	hashes, complete := fileHashes(dir, []string{"Assets"})
	if !complete {
		t.Fatal("hashes incomplete")
	}
	meta := Meta{Cwd: dir, Key: "baseline", RegHash: regFingerprint(dir, egen), CompilerHash: compilerHashOf(compiler), GenerationToken: generationTokenOfEgen(egen)}
	if !storeSnapshot(prev, meta, hashes, os.Getenv("FC_TEST_FULL"), egen, nil, nil, normalizedContractHashes(dir)) {
		t.Fatal("store baseline")
	}
	cfg := filepath.Join(dir, "Assets", "Scripts", "Contracts", "CustomConfig.fcc")
	b, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(b, []byte("\n// R17 replay\n")...), 0644); err != nil {
		t.Fatal(err)
	}
	current, complete := fileHashes(dir, []string{"Assets"})
	if !complete {
		t.Fatal("rehash incomplete")
	}
	merged, _, _, verdict, detail := tryMergeServe(dir, nil, nil, clean, egen, prev, compiler, hashes, current)
	if verdict != verdictPass || detail["contractReuse"] != true {
		t.Fatal(verdict, detail)
	}
	if err := validateReplication(merged); err != nil {
		t.Fatal(err)
	}
	if names(clean) != names(merged) {
		t.Fatal("custom property references differ")
	}
}
