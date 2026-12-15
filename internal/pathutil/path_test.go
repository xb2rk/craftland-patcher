package pathutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "exists.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !FileExists(file) {
		t.Errorf("FileExists(%q) = false, want true for an existing file", file)
	}
	if FileExists(filepath.Join(dir, "missing.txt")) {
		t.Errorf("FileExists(missing) = true, want false")
	}
	if FileExists(dir) {
		t.Errorf("FileExists(%q) = true, want false for a directory", dir)
	}
}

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
