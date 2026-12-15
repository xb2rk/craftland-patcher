package asarbuild_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"craftland/internal/asarbuild"
)

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func specJSON(id, find string) string {
	return `{"id":"` + id + `","title":"t","risk":"low","files":[{"path":"js/` + id + `.js","replacements":[{"find":"` + find + `","replace":"r","count":1}]}]}`
}

func catalogRoot(t *testing.T, active string) string {
	t.Helper()
	root := t.TempDir()
	specsDir := filepath.Join(root, "asar-patches", "specs")
	writeFixtureFile(t, filepath.Join(specsDir, "active.json"), active)
	writeFixtureFile(t, filepath.Join(specsDir, "demo.spec.json"), specJSON("demo", "demoMarkerToken"))
	writeFixtureFile(t, filepath.Join(specsDir, "anchor-allowlist.json"), `{"entries":[]}`)
	writeFixtureFile(t, filepath.Join(specsDir, "trials", "trial-thing.spec.json"), specJSON("trial-thing", "trialMarkerToken"))
	writeFixtureFile(t, filepath.Join(specsDir, "trials", "extra-trial.spec.json"), specJSON("extra-trial", "extraMarkerToken"))
	writeFixtureFile(t, filepath.Join(root, "asar-loader", "specs", "loader.spec.json"), specJSON("loader", "loaderMarkerToken"))
	return root
}

func TestStageCombinedCatalog(t *testing.T) {
	root := catalogRoot(t, `{"selected":["demo","trial-thing","loader"]}`)
	work := t.TempDir()
	staging, err := asarbuild.StageCombined(root, work)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(work, "_specs"); staging != want {
		t.Fatalf("staging = %s, want %s", staging, want)
	}
	for _, name := range []string{
		"active.json", "demo.spec.json", "anchor-allowlist.json",
		"trial-thing.spec.json", "extra-trial.spec.json", "loader.spec.json",
	} {
		if _, err := os.Stat(filepath.Join(staging, name)); err != nil {
			t.Fatalf("staged catalog missing %s: %v", name, err)
		}
	}
	ids, err := asarbuild.SelectedIDs(staging)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"demo", "trial-thing", "loader"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("SelectedIDs = %v, want active order %v (extra-trial must stay unselected)", ids, want)
	}

	// Trial staging drops active.json so every staged spec applies.
	trialStaging, err := asarbuild.StageTrial(root, staging)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(trialStaging, "active.json")); !os.IsNotExist(err) {
		t.Fatalf("trial staging kept active.json (stat err: %v)", err)
	}
	trialIDs, err := asarbuild.SelectedIDs(trialStaging)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"demo", "trial-thing", "extra-trial", "loader"} {
		found := false
		for _, id := range trialIDs {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("trial selection %v missing %s", trialIDs, want)
		}
	}
}

func TestStageCombinedCatalogMissingID(t *testing.T) {
	root := catalogRoot(t, `{"selected":["demo","ghost-id","loader"]}`)
	_, err := asarbuild.StageCombined(root, t.TempDir())
	if err == nil {
		t.Fatal("active.json naming a missing spec must fail catalog validation")
	}
	if !strings.Contains(err.Error(), "ghost-id") {
		t.Fatalf("catalog error must name the missing id, got: %v", err)
	}
}

func TestStageCombinedMissingLoaderSpec(t *testing.T) {
	root := catalogRoot(t, `{"selected":["demo"]}`)
	if err := os.Remove(filepath.Join(root, "asar-loader", "specs", "loader.spec.json")); err != nil {
		t.Fatal(err)
	}
	_, err := asarbuild.StageCombined(root, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "loader spec not found") {
		t.Fatalf("missing loader spec must fail, got: %v", err)
	}
}

func TestStageRuntimePatchmods(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "asar-loader", "manifest.json"), `{"version":1}`)
	writeFixtureFile(t, filepath.Join(root, "asar-loader", "modules", "a.js"), "aaa")
	writeFixtureFile(t, filepath.Join(root, "asar-loader", "modules", "sub", "b.js"), "bbbb")

	outPath := filepath.Join(t.TempDir(), "out", "app.candidate.asar")
	dir, inv, err := asarbuild.StageRuntimePatchmods(root, outPath)
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(filepath.Dir(outPath), "staging", "_patchmods")
	if dir != wantDir {
		t.Fatalf("RuntimeDir = %s, want %s", dir, wantDir)
	}
	var paths []string
	for _, f := range inv {
		paths = append(paths, f.Path)
		if f.Size == 0 || f.SHA256 == "" {
			t.Fatalf("inventory entry incomplete: %+v", f)
		}
	}
	if want := []string{"manifest.json", "modules/a.js", "modules/sub/b.js"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("inventory paths = %v, want sorted %v", paths, want)
	}
	for _, rel := range paths {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("staged runtime file %s missing: %v", rel, err)
		}
	}

	// No asar-loader in root: silent skip, no inventory, no error.
	dir, inv, err = asarbuild.StageRuntimePatchmods(t.TempDir(), outPath)
	if err != nil || dir != "" || inv != nil {
		t.Fatalf("missing manifest must skip silently, got dir=%q inv=%v err=%v", dir, inv, err)
	}
}
