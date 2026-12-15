package wrapper

import (
	"bytes"
	"craftland/internal/generation"
	"craftland/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Optional local trial. Only read the snapshot, write both variants to Temp.
func TestSnapshotCopyParity(t *testing.T) {
	src := os.Getenv("FCC_TEST_COPY_SNAPSHOT")
	if src == "" {
		t.Skip("no local snapshot")
	}
	old := generation.RegistrationIDOf(filepath.Join(src, editorGenDirName))
	if old == "" {
		t.Fatal("missing registration ID")
	}
	next := []byte(old)
	next[len(next)-1] ^= 1
	for round := 0; round < 4; round++ {
		root := t.TempDir()
		legacy, fused := filepath.Join(root, "legacy"), filepath.Join(root, "fused")
		var elapsed [2]time.Duration
		var count [2]int
		for j := 0; j < 2; j++ {
			mode := (round + j) % 2
			start := time.Now()
			r := &store.CopyRemap{OldID: old, NewID: string(next)}
			for _, name := range []string{editorGenDirName, compiledDirName} {
				from := filepath.Join(src, name)
				if mode == 0 {
					dst := filepath.Join(legacy, name)
					if err := store.CopyTreeDir(from, dst); err != nil {
						t.Fatal(err)
					}
					count[0] += store.RemapIDInDir(dst, old, string(next))
				} else if err := store.CopyTreeWithRemap(from, filepath.Join(fused, name), r); err != nil {
					t.Fatal(err)
				}
			}
			elapsed[mode] = time.Since(start)
			if mode == 1 {
				count[1] = r.Count
			}
		}
		if count[0] == 0 || count[0] != count[1] {
			t.Fatal(count)
		}
		err := filepath.WalkDir(legacy, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(legacy, p)
			if err != nil {
				return err
			}
			a, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(filepath.Join(fused, rel))
			if err != nil {
				return err
			}
			if !bytes.Equal(a, b) {
				t.Fatalf("output mismatch %s", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("replacements=%d legacy=%v fused=%v", count[0], elapsed[0], elapsed[1])
	}
}

func TestCopyRemapParity(t *testing.T) {
	root := t.TempDir()
	src, legacy, dst := filepath.Join(root, "source"), filepath.Join(root, "legacy"), filepath.Join(root, "new")
	if err := os.MkdirAll(filepath.Join(src, "inner"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"inner/a.bin": "\x00oldold\xff", "unchanged": "data", "empty": "", "id": "old"}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(src, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CopyTreeDir(src, legacy); err != nil {
		t.Fatal(err)
	}
	want := store.RemapIDInDir(legacy, "old", "new")
	remap := &store.CopyRemap{OldID: "old", NewID: "new"}
	if err := store.CopyTreeWithRemap(src, dst, remap); err != nil {
		t.Fatal(err)
	}
	if remap.Count != want || want != 3 {
		t.Fatal(remap.Count, want)
	}
	read := func(dir, name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, data := range files {
		if !bytes.Equal(read(dst, name), read(legacy, name)) || string(read(src, name)) != data {
			t.Fatal(name)
		}
	}
}
