package wrapper

import (
	"bytes"
	"craftland/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serveFixture builds a snapshot cache dir + live dirs for serveHitDirs.
type serveFixture struct {
	cacheDir string
	outAbs   string
	egenAbs  string
	meta     Meta
}

func baseServeFixture(t *testing.T, snapSuffix, liveSuffix string) serveFixture {
	t.Helper()
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache", "key123")
	snapCompiled := filepath.Join(cacheDir, compiledDirName)
	snapEgen := filepath.Join(cacheDir, editorGenDirName)
	oldID := registrationIDPrefix + snapSuffix
	writeTestFile(t, filepath.Join(snapCompiled, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(snapCompiled, "blob.txt"), "compiled-with-"+oldID)
	makeGoodEgen(t, snapEgen, snapSuffix)
	writeTestFile(t, filepath.Join(cacheDir, snapshotStdoutName), "snap-stdout")
	writeTestFile(t, filepath.Join(cacheDir, snapshotStderrName), "snap-stderr")

	egenAbs := filepath.Join(root, "proj", "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egenAbs, liveSuffix)
	outAbs := filepath.Join(root, "proj", "compiled")
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(outAbs, "stale.txt"), "stale")

	return serveFixture{
		cacheDir: cacheDir, outAbs: outAbs, egenAbs: egenAbs,
		meta: Meta{Key: "key123", Exit: 7},
	}
}

func TestServeHitNoRemap(t *testing.T) {
	f := baseServeFixture(t, "AAA111", "AAA111")
	var out, errb bytes.Buffer
	res := serveHitDirs(f.cacheDir, f.outAbs, f.egenAbs, f.meta, &out, &errb)
	if !res.Served {
		t.Fatalf("expected served, reasons=%v", res.Reasons)
	}
	if res.Exit != 7 {
		t.Fatalf("exit = %d, want snapshot meta exit 7", res.Exit)
	}
	if res.DoRemap {
		t.Fatal("identical suffixes must not remap")
	}
	blob, err := os.ReadFile(filepath.Join(f.outAbs, "blob.txt"))
	if err != nil || string(blob) == "" || !strings.Contains(string(blob), "compiled-with-") {
		t.Fatalf("blob not copied correctly: %q err=%v", blob, err)
	}
	if _, err := os.Stat(filepath.Join(f.outAbs, "stale.txt")); !os.IsNotExist(err) {
		t.Fatalf("stale output must be cleared before copy, stat err=%v", err)
	}
	if out.String() != "snap-stdout" || errb.String() != "snap-stderr" {
		t.Fatalf("replayed streams = %q/%q", out.String(), errb.String())
	}
	// No remap => live editorGen untouched (suffix still AAA111).
	sym, _ := os.ReadFile(filepath.Join(f.egenAbs, editorGenSymbolName))
	if !strings.Contains(string(sym), registrationIDPrefix+"AAA111") {
		t.Fatalf("live egen must be untouched without remap: %q", sym)
	}
}

func TestServeHitRemapEqualLength(t *testing.T) {
	f := baseServeFixture(t, "AAA111", "BBB222")
	var out, errb bytes.Buffer
	res := serveHitDirs(f.cacheDir, f.outAbs, f.egenAbs, f.meta, &out, &errb)
	if !res.Served {
		t.Fatalf("expected served, reasons=%v", res.Reasons)
	}
	if !res.DoRemap || res.RemapFiles == 0 {
		t.Fatalf("expected remap with replacements, got %+v", res)
	}
	oldID := registrationIDPrefix + "AAA111"
	newID := registrationIDPrefix + "BBB222"
	if res.OldID != oldID || res.NewID != newID {
		t.Fatalf("remap pair = %q -> %q", res.OldID, res.NewID)
	}
	// Live editorGen was replaced by the snapshot's and remapped to
	// the current session ID.
	sym, _ := os.ReadFile(filepath.Join(f.egenAbs, editorGenSymbolName))
	if !strings.Contains(string(sym), newID) || strings.Contains(string(sym), oldID) {
		t.Fatalf("egen not remapped: %q", sym)
	}
	// Copied compiled output remapped too.
	blob, _ := os.ReadFile(filepath.Join(f.outAbs, "blob.txt"))
	if !strings.Contains(string(blob), newID) || strings.Contains(string(blob), oldID) {
		t.Fatalf("compiled blob not remapped: %q", blob)
	}
	if _, err := os.Stat(filepath.Join(f.outAbs, scriptManifestName)); err != nil {
		t.Fatalf("manifest must be copied: %v", err)
	}
}

func TestServeHitCopyFailedReason(t *testing.T) {
	f := baseServeFixture(t, "AAA111", "AAA111")
	// Remove the snapshot compiled tree: copy must fail with the
	// exact v1 reason.
	if err := os.RemoveAll(filepath.Join(f.cacheDir, compiledDirName)); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	res := serveHitDirs(f.cacheDir, f.outAbs, f.egenAbs, f.meta, &out, &errb)
	if res.Served {
		t.Fatal("must not serve without a compiled tree")
	}
	if len(res.Reasons) != 1 || res.Reasons[0] != "hit:copy-failed" {
		t.Fatalf("reasons = %v, want [hit:copy-failed]", res.Reasons)
	}
}

func TestServeHitBadSnapshotNeverServed(t *testing.T) {
	f := baseServeFixture(t, "AAA111", "AAA111")
	// Snapshot symbol bad: serveHit must refuse even when called
	// directly (gates bypassed), with the exact v1 reason, and must
	// not copy anything out.
	writeTestFile(t, filepath.Join(f.cacheDir, editorGenDirName, editorGenSymbolName), badSymbolJSON())
	var out, errb bytes.Buffer
	res := serveHitDirs(f.cacheDir, f.outAbs, f.egenAbs, f.meta, &out, &errb)
	if res.Served {
		t.Fatal("bad snapshot must never be served")
	}
	if len(res.Reasons) != 1 || res.Reasons[0] != "hit:symbol-bad-snapshot" {
		t.Fatalf("reasons = %v, want [hit:symbol-bad-snapshot]", res.Reasons)
	}
	if _, err := os.Stat(filepath.Join(f.outAbs, "blob.txt")); !os.IsNotExist(err) {
		t.Fatalf("bad snapshot blob must not be copied out (stat err=%v)", err)
	}
}

func TestServeHitCopyManifestLoadReason(t *testing.T) {
	f := baseServeFixture(t, "AAA111", "AAA111")
	// Snapshot compiled tree exists (copy succeeds) but carries no
	// manifest: post-copy verification must fail.
	if err := os.Remove(filepath.Join(f.cacheDir, compiledDirName, scriptManifestName)); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	res := serveHitDirs(f.cacheDir, f.outAbs, f.egenAbs, f.meta, &out, &errb)
	if res.Served {
		t.Fatal("must not serve when copied manifest does not load")
	}
	if len(res.Reasons) != 1 || res.Reasons[0] != "hit:copy-manifest-load" {
		t.Fatalf("reasons = %v, want [hit:copy-manifest-load]", res.Reasons)
	}
}

func TestRemapIDInBytes(t *testing.T) {
	in := []byte("a OLD b OLD c")
	out, n := store.RemapIDInBytes(in, "OLD", "NEW")
	if n != 2 || string(out) != "a NEW b NEW c" {
		t.Fatalf("got %q n=%d", out, n)
	}
	out, n = store.RemapIDInBytes(in, "absent", "NEW")
	if n != 0 || string(out) != string(in) {
		t.Fatalf("absent ID must be a no-op, got %q n=%d", out, n)
	}
}
