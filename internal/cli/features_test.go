package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseFeatures(t *testing.T) {
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := stageCombinedSpecs(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, "trial-r16.spec.json")); err != nil {
		t.Fatal(err)
	}
	if checkFeatures(dir) == nil {
		t.Fatal("missing automatic HUD guard not rejected")
	}
}
