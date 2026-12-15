package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"craftland/internal/store"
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
	// A legacy full-key dir is no longer resolved, even when it
	// holds a valid meta: SnapshotPath returns the compact slot and
	// loadMeta rejects the 64-char dir (fail closed -> full compile).
	root2 := t.TempDir()
	fullKey := strings.Repeat("0123456789abcdef", 4)
	fullKeyDir := filepath.Join(root2, fullKey)
	put(fullKeyDir, fullKey)
	if got := snapshotPath(root2, fullKey); got == fullKeyDir {
		t.Fatal("legacy full-key snapshot resolved")
	} else if want := filepath.Join(root2, "s-"+fullKey[:24]); got != want {
		t.Fatalf("store.SnapshotPath = %q, want first free compact slot %q", got, want)
	}
	if _, ok := loadMeta(fullKeyDir); ok {
		t.Fatal("loadMeta accepted 64-char full-key dir")
	}
}
func TestCompactRoundTrip(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("f", 64)
	name := strings.Repeat("G", 125) + "=="
	for _, n := range []string{scriptManifestName, name} {
		writeTestFile(t, filepath.Join(dir, compiledDirName, n), n)
	}
	sum, err := store.PackCompiled(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	meta := Meta{Key: key, ArchiveSHA: sum}
	dst := t.TempDir()
	if err = unpackCompiled(dir, dst, meta, nil); err != nil {
		t.Fatal(err)
	}
	if string(pathutil.ReadFileBytes(filepath.Join(dst, name))) != name {
		t.Fatal("graph drift")
	}
	if err = os.WriteFile(filepath.Join(dir, store.BlobArchive), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if unpackCompiled(dir, t.TempDir(), meta, nil) == nil {
		t.Fatal("accepted corrupt archive")
	}
}

func TestLegacyFullKeySnapshotMisses(t *testing.T) {
	f := baseRunFixture(t, false)
	legacy := filepath.Join(f.inv.CacheRoot, f.key)
	writeTestFile(t, filepath.Join(legacy, compiledDirName, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(legacy, compiledDirName, "blob.txt"), "snap-blob")
	makeGoodEgen(t, filepath.Join(legacy, editorGenDirName), "AAA111")
	writeTestFile(t, filepath.Join(legacy, snapshotStdoutName), "snap-out")
	writeTestFile(t, filepath.Join(legacy, snapshotStderrName), "snap-err")
	meta := Meta{
		Key: f.key, Cwd: f.inv.Cwd, Exit: 3, Time: "2026-01-01T00:00:00Z",
		RegHash:         generation.RegFingerprint(f.inv.Cwd, f.inv.EgenAbs),
		CompilerHash:    generation.CompilerHashOf(f.inv.RealExe),
		GenerationToken: generation.GenerationTokenOfEgen(f.inv.EgenAbs),
	}
	b, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(legacy, snapshotMetaName), string(b))
	h, ok := fileHashes(f.inv.Cwd, f.inv.InDirs)
	if !ok || len(h) == 0 {
		t.Fatal("fixture")
	}
	hb, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(legacy, snapshotHashesName), string(hb))
	// New contract: the legacy full-key dir is not resolved and its
	// meta is rejected, so the spawn misses and full-compiles.
	if got := snapshotPath(f.inv.CacheRoot, f.key); got == legacy {
		t.Fatal("legacy full-key snapshot resolved")
	}
	if _, ok := loadMeta(legacy); ok {
		t.Fatal("loadMeta accepted 64-char full-key dir")
	}
	runner := &fakeRunner{}
	if status := runCanonical(f.inv, modeServe, runner, io.Discard, io.Discard); status != 0 || runner.captureCalls != 1 || runner.directCalls != 0 {
		t.Fatal(status, runner)
	}
	if string(pathutil.ReadFileBytes(filepath.Join(f.inv.OutAbs, "blob.txt"))) != "live-blob" {
		t.Fatal("legacy snapshot served instead of full compile")
	}
	dst := snapshotPath(f.inv.CacheRoot, f.key)
	if m, ok := loadMeta(dst); !ok || m.ArchiveSHA == "" || dst == legacy {
		t.Fatal("missing compact snapshot after full compile")
	}
	if !exists(filepath.Join(legacy, compiledDirName, "blob.txt")) {
		t.Fatal("legacy snapshot destroyed")
	}
}
