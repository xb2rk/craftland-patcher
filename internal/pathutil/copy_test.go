package pathutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCopyPreserve(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")
	want := []byte("preserve me\n")
	if err := os.WriteFile(src, want, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o640); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(src, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	if err := CopyPreserve(src, dst); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("bytes: got %q, want %q", got, want)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// Windows only honours the read-only bit, not the full Unix
		// permission bits, so a writable source must stay writable.
		if info.Mode().Perm()&0o200 == 0 {
			t.Fatalf("perm: got %v, want writable like source 0o640", info.Mode().Perm())
		}
	} else if info.Mode().Perm() != 0o640 {
		t.Fatalf("perm: got %v, want 0o640", info.Mode().Perm())
	}
	if info.ModTime().Unix() != mtime.Unix() {
		t.Fatalf("mtime: got %v, want %v", info.ModTime(), mtime)
	}
}

func TestCopyPreserveExistingDstPerm(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")
	if err := os.WriteFile(src, []byte("new\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old longer content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CopyPreserve(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new\n" {
		t.Fatalf("bytes: got %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatalf("existing-dst perm: got %v, want 0o640 (source)", info.Mode().Perm())
		}
	}
}

func TestCopyPreserveMissingSource(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "dst.txt")
	if err := CopyPreserve(filepath.Join(dir, "missing.txt"), dst); err == nil {
		t.Fatal("expected error for missing source, got nil")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("dst should not exist after failed copy, stat err: %v", err)
	}
}

func TestCopyPreserveDoesNotCreateParent(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(dir, "missing")
	if err := CopyPreserve(src, filepath.Join(parent, "dst.txt")); err == nil {
		t.Fatal("expected error for missing destination directory, got nil")
	}
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Fatalf("parent should not have been created, stat err: %v", err)
	}
}
