package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertNoLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".s-") || strings.Contains(e.Name(), SnapshotOldPrefix) {
			t.Fatalf("leftover temp dir after publish: %s", e.Name())
		}
	}
}

func TestStageSnapshotUniqueBesideDest(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache", "snap")
	a, err := StageSnapshot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(a)
	b, err := StageSnapshot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(b)
	if a == b {
		t.Fatalf("stage dirs must be unique, both %q", a)
	}
	for _, stage := range []string{a, b} {
		if dir := filepath.Dir(stage); dir != filepath.Dir(cacheDir) {
			t.Fatalf("stage %q is in %q, want beside dest in %q", stage, dir, filepath.Dir(cacheDir))
		}
		if name := filepath.Base(stage); !strings.HasPrefix(name, ".s-") {
			t.Fatalf("stage name %q must keep the .s- pattern", name)
		}
		if info, err := os.Stat(stage); err != nil || !info.IsDir() {
			t.Fatalf("stage %q stat: info=%v err=%v", stage, info, err)
		}
	}
}

func TestWriteStageFilesExactBytes(t *testing.T) {
	stage := t.TempDir()
	want := map[string][]byte{
		"stdout.bin": []byte{'o', 0x00, 0xff, 't'},
		"meta.json":  []byte("{\"k\":1}\n"),
		"empty":      {},
	}
	if err := WriteStageFiles(stage, want); err != nil {
		t.Fatal(err)
	}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(stage, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("%s = %q, want exact bytes %q", name, got, data)
		}
	}
	// Writing into a path that is a file, not a dir, must fail.
	fileStage := filepath.Join(stage, "a-file")
	writeFile(t, fileStage, "not a dir")
	if err := WriteStageFiles(fileStage, map[string][]byte{"x": []byte("y")}); err == nil {
		t.Fatal("WriteStageFiles into a file path must fail")
	}
}

func TestPublishStageIntoEmptyDest(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "cache", "snap")
	stage, err := StageSnapshot(dest)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(stage, "new.txt"), "new-content")
	if err := PublishStage(stage, dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "new.txt")); err != nil || string(b) != "new-content" {
		t.Fatalf("published content = %q err=%v", b, err)
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatalf("stage path must be moved away after publish, stat err=%v", err)
	}
	assertNoLeftovers(t, filepath.Dir(dest))
}

func TestPublishStageReplacesExistingDest(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "cache", "snap")
	writeFile(t, filepath.Join(dest, "old.txt"), "old-content")
	writeFile(t, filepath.Join(dest, "stale.txt"), "stale")
	stage, err := StageSnapshot(dest)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(stage, "new.txt"), "new-content")
	if err := PublishStage(stage, dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "new.txt")); err != nil || string(b) != "new-content" {
		t.Fatalf("published content = %q err=%v", b, err)
	}
	for _, gone := range []string{"old.txt", "stale.txt"} {
		if _, err := os.Stat(filepath.Join(dest, gone)); !os.IsNotExist(err) {
			t.Fatalf("replaced dest must not keep %s, stat err=%v", gone, err)
		}
	}
	// The parked previous copy is removed after a successful swap.
	assertNoLeftovers(t, filepath.Dir(dest))
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "snap" {
		t.Fatalf("parent entries = %v, want only the published dest", entries)
	}
}

func TestPublishStageRollbackOnRenameFailure(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "cache", "snap")
	writeFile(t, filepath.Join(dest, "old.txt"), "old-intact")
	stage, err := StageSnapshot(dest)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(stage, "new.txt"), "new-content")
	// Portable fault injection: the stage disappears before the
	// rename, so renaming it into place must fail on any platform
	// (no chmod or read-only fixtures, which behave differently on
	// Windows). PublishStage must park, fail, and roll the park back.
	if err := os.RemoveAll(stage); err != nil {
		t.Fatal(err)
	}
	if err := PublishStage(stage, dest); err == nil {
		t.Fatal("publish of a missing stage must fail")
	}
	if b, err := os.ReadFile(filepath.Join(dest, "old.txt")); err != nil || string(b) != "old-intact" {
		t.Fatalf("previous dest must survive failed publish, content = %q err=%v", b, err)
	}
	assertNoLeftovers(t, filepath.Dir(dest))
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "snap" {
		t.Fatalf("parent entries = %v, want only the intact dest", entries)
	}
}
