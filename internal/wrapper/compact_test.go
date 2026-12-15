package wrapper

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompactCollision(t *testing.T) {
	root := t.TempDir()
	key := strings.Repeat("a", 64)
	other := key[:24] + strings.Repeat("b", 40)
	put := func(dir, key string) {
		b, err := json.Marshal(Meta{Version: currentMetaVersion, Key: key, ArchiveSHA: "fixture"})
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(dir, snapshotMetaName), string(b))
	}
	first := compactPath(root, key)
	put(first, key)
	second := compactPath(root, other)
	if second == first || len(filepath.Base(second)) != 26 {
		t.Fatal(second)
	}
	put(second, other)
	if err := os.Rename(first, filepath.Join(root, "parked")); err != nil {
		t.Fatal(err)
	}
	if snapshotPath(root, other) != second {
		t.Fatal("earlier slot became free")
	}
	put(first, strings.Repeat("c", 64))
	if _, ok := loadMeta(first); ok {
		t.Fatal("accepted unrelated digest")
	}
	legacy := filepath.Join(root, key)
	put(legacy, key)
	if snapshotPath(root, key) != legacy {
		t.Fatal("legacy snapshot unreachable")
	}
}
func TestCompactRoundTrip(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("f", 64)
	name := strings.Repeat("G", 125) + "=="
	for _, n := range []string{scriptManifestName, name} {
		writeTestFile(t, filepath.Join(dir, compiledDirName, n), n)
	}
	sum, err := packCompiled(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	meta := Meta{Key: key, ArchiveSHA: sum}
	dst := t.TempDir()
	if err = unpackCompiled(dir, dst, meta, nil); err != nil {
		t.Fatal(err)
	}
	if string(readFileBytes(filepath.Join(dst, name))) != name {
		t.Fatal("graph drift")
	}
	if err = os.WriteFile(filepath.Join(dir, blobArchive), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if unpackCompiled(dir, t.TempDir(), meta, nil) == nil {
		t.Fatal("accepted corrupt archive")
	}
}

func TestCompactLazyMigration(t *testing.T) {
	f := baseRunFixture(t, true)
	legacy := filepath.Join(f.inv.CacheRoot, f.key)
	h, ok := fileHashes(f.inv.Cwd, f.inv.InDirs)
	if !ok || len(h) == 0 {
		t.Fatal("fixture")
	}
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(legacy, snapshotHashesName), string(b))
	runner := &fakeRunner{}
	for i := 0; i < 2; i++ {
		if status := runCanonical(f.inv, modeServe, runner, io.Discard, io.Discard); status != 3 || runner.captureCalls != 0 || runner.directCalls != 0 {
			t.Fatal(i, status, runner)
		}
		if string(readFileBytes(filepath.Join(f.inv.OutAbs, "blob.txt"))) != "snap-blob" {
			t.Fatal("restore mismatch")
		}
		dst := snapshotPath(f.inv.CacheRoot, f.key)
		if m, ok := loadMeta(dst); !ok || m.ArchiveSHA == "" || dst == legacy {
			t.Fatal("missing compact snapshot")
		}
		if !exists(filepath.Join(legacy, compiledDirName, "blob.txt")) {
			t.Fatal("migration destroyed legacy snapshot")
		}
	}
}
