package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/store"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// CC12.8 oracle check (lab, opt-in): compile PVZ baseline with the
// genuine compiler, apply one signature mutation, compile again, and
// compare the set of files whose canonical graph changed against the
// invalidate set predicted by the CC12.8 indexer
// (lab/cc12-oracle/full). Env: FC_TEST_COMPILER, FC_TEST_PROJECT,
// FC_TEST_INDEX_BIN (built fulltest.exe path).
func TestCC12OracleInvalidate(t *testing.T) {
	compiler := os.Getenv("FC_TEST_COMPILER")
	project := os.Getenv("FC_TEST_PROJECT")
	indexBin := os.Getenv("FC_TEST_INDEX_BIN")
	if compiler == "" || project == "" || indexBin == "" {
		t.Skip("set FC_TEST_COMPILER, FC_TEST_PROJECT, FC_TEST_INDEX_BIN")
	}
	base := compileProjectCopy(t, project)
	eg := filepath.Join(base, "Temp/UGCLanguage/editorGen")
	if generation.ProcessGeneration.Load() == nil {
		ctx, err := generation.NewGeneration(compiler, eg)
		if err != nil {
			t.Fatal(err)
		}
		if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
			t.Fatal("generation already active")
		}
		defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	}
	cleanDir := filepath.Join(base, compiledDirName)
	baseline := replayRead(t, cleanDir, "", nil)
	// Snapshot the pre-mutation Assets tree for the indexer (the
	// in-place mutation below would otherwise make prev == new).
	prevAssetsSnapshot := filepath.Join(t.TempDir(), "prevAssets", "Assets")
	if err := store.CopyTreeDir(filepath.Join(base, "Assets"), prevAssetsSnapshot); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(base, "Assets", "Scripts", "UI", "Client_PopupService.fcg")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	anchor := "itemId int, quantity int"
	if strings.Count(string(src), anchor) != 1 {
		t.Fatal("mutation anchor changed")
	}
	// Parameter reorder is a genuine signature change that keeps the
	// body type-valid (callers passing positionally now bind swapped).
	edited := strings.Replace(string(src), anchor, "quantity int, itemId int", 1)
	if err := os.WriteFile(srcPath, []byte(edited), 0644); err != nil {
		t.Fatal(err)
	}
	secondCopy := compileEditedCopy(t, base, nil)
	fullDir := filepath.Join(secondCopy, compiledDirName)
	after := replayRead(t, fullDir, "", nil)
	changed := map[string]bool{}
	for k, v := range baseline {
		if ov, ok := after[k]; !ok || ov != v {
			changed[k] = true
		}
	}
	for k := range after {
		if _, ok := baseline[k]; !ok {
			changed[k] = true
		}
	}
	// Normalize canonical keys ("./Assets/...") to indexer form ("Assets/...").
	for k := range changed {
		if strings.HasPrefix(k, "./") {
			changed[strings.TrimPrefix(k, "./")] = true
			delete(changed, k)
		}
	}
	changedList := sortedKeysBool(changed)
	t.Logf("canonical changed files (%d): %v", len(changedList), changedList)

	inv := runIndexerInvalidate(t, indexBin, prevAssetsSnapshot, filepath.Join(base, "Assets"))
	t.Logf("indexer predicted: %v", inv)
	t.Logf("COVERAGE: every canonical-changed file in predicted set? %v", coversAll(changed, inv))
	t.Logf("EXACT: sets equal? %v", equalSets(changed, inv))
}

func sortedKeysBool(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func equalSets(a map[string]bool, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func coversAll(need, have map[string]bool) bool {
	for k := range need {
		if !have[k] {
			return false
		}
	}
	return true
}

func editedFilesDir(t *testing.T, base string) string { return base }

// runIndexerInvalidate runs the CC12.8 indexer binary (prevAssets,
// newAssetsCopy) and returns the predicted invalidate set converted
// to replay canonical keys ("Assets/..." paths).
func runIndexerInvalidate(t *testing.T, bin, prevAssets, newCopyRoot string) map[string]bool {
	t.Helper()
	out, err := exec.Command(bin, "invalidate", prevAssets, newCopyRoot).CombinedOutput()
	if err != nil {
		t.Fatalf("indexer invalidate: %v\n%s", err, truncateStr(string(out), 800))
	}
	var res struct {
		Invalidate []string            `json:"invalidate"`
		Reasons    map[string][]string `json:"reasons"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("indexer json: %v", err)
	}
	set := map[string]bool{}
	for _, p := range res.Invalidate {
		set["Assets/"+filepath.ToSlash(p)] = true
	}
	return set
}
