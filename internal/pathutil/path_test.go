package pathutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveMissingOutput(t *testing.T) {
	root := t.TempDir()
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	check := func(parent string) {
		t.Helper()
		got := Resolve(filepath.Join(parent, "out", "nested", "app.asar"))
		want := filepath.Join(canonical, "out", "nested", "app.asar")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	check(root)
	t.Run("symlink", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(root, link); err != nil {
			t.Skip(err)
		}
		check(link)
	})
}
