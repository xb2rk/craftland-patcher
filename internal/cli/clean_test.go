package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanOutputs(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"out/verify/run", "out/staging", "out/bin", "out/other", "releases", "lab"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(dir string, want bool) {
		t.Helper()
		_, err := os.Stat(filepath.Join(root, dir))
		if (err == nil) != want {
			t.Fatalf("%s: %v", dir, err)
		}
	}
	for _, step := range []struct{ all, dry bool }{{true, true}, {false, false}, {true, false}} {
		if err := cleanOutputs(root, step.all, step.dry); err != nil {
			t.Fatal(err)
		}
		check("out/verify", step.dry)
		check("out/bin", step.dry || !step.all)
		for _, dir := range []string{"releases", "lab", "out/other"} {
			check(dir, true)
		}
	}
	if err := os.Symlink(filepath.Join(root, "lab"), filepath.Join(root, "out", "verify")); err == nil && cleanOutputs(root, true, false) == nil {
		t.Fatal("accepted symlink")
	}
}
