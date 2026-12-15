package wrapper

import (
	"craftland/internal/generation"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMetaVersionGate(t *testing.T) {
	dir := t.TempDir()
	// Legacy meta without a version field stays readable.
	writeTestFile(t, filepath.Join(dir, snapshotMetaName), `{"Key":"k1"}`)
	if m, ok := loadMeta(dir); !ok || m.Key != "k1" || m.Version != 0 {
		t.Fatalf("legacy meta: ok=%v meta=%+v", ok, m)
	}
	// Current version readable.
	writeTestFile(t, filepath.Join(dir, snapshotMetaName), fmt.Sprintf(`{"Key":"k1","version":%d}`, currentMetaVersion))
	if _, ok := loadMeta(dir); !ok {
		t.Fatal("current-version meta must load")
	}
	// Older versioned metas (1..current-1) fail closed; only the
	// Version 0 temp-dir tolerance above remains.
	for v := 1; v < currentMetaVersion; v++ {
		writeTestFile(t, filepath.Join(dir, snapshotMetaName), fmt.Sprintf(`{"Key":"k1","version":%d}`, v))
		if _, ok := loadMeta(dir); ok {
			t.Fatalf("version %d meta must not load", v)
		}
	}
	// Future version fails closed.
	writeTestFile(t, filepath.Join(dir, snapshotMetaName), `{"Key":"k1","version":99}`)
	if _, ok := loadMeta(dir); ok {
		t.Fatal("future-version meta must not load")
	}
}

func TestStoreSnapshotRoundTrip(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache", "keyABC123")
	outAbs := filepath.Join(root, "proj", "compiled")
	egenAbs := filepath.Join(root, "proj", "Temp", "UGCLanguage", "editorGen")
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(outAbs, "blob.bin"), "blob-v1")
	makeGoodEgen(t, egenAbs, "AAA111")

	meta := Meta{
		Key: "keyABC1234567890", Cwd: filepath.Join(root, "proj"),
		Time: "2026-01-01T00:00:00Z", Exit: 0,
		RegHash: "reghash", CompilerHash: "comphash", GenerationToken: "generation:preset00", SymbolBad: true,
	}
	hashes := map[string]string{"Assets/A.fcg": "h1"}
	ok := storeSnapshot(cacheDir, meta, hashes, outAbs, egenAbs,
		[]byte("out-bytes"), []byte("err-bytes"), map[string]string{"Assets/A.fcc": "n1"})
	if !ok {
		t.Fatal("storeSnapshot must succeed for healthy trees")
	}
	loaded, loadedOK := loadMeta(cacheDir)
	if !loadedOK {
		t.Fatal("loadMeta must round-trip")
	}
	if loaded.Key != meta.Key || loaded.RegHash != "reghash" ||
		loaded.CompilerHash != "comphash" || loaded.GenerationToken != "generation:preset00" || loaded.Exit != 0 {
		t.Fatalf("meta round-trip drift: %+v", loaded)
	}
	if !loaded.SymbolBad {
		t.Fatal("SymbolBad flag must persist in meta.json")
	}
	if loaded.Version != currentMetaVersion {
		t.Fatalf("stored meta version = %d, want stamped %d", loaded.Version, currentMetaVersion)
	}
	gotHashes := loadHashes(cacheDir)
	if gotHashes["Assets/A.fcg"] != "h1" {
		t.Fatalf("hashes round-trip: %v", gotHashes)
	}
	for name, want := range map[string]string{
		snapshotStdoutName: "out-bytes",
		snapshotStderrName: "err-bytes",
	} {
		b, err := os.ReadFile(filepath.Join(cacheDir, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s = %q err=%v, want %q", name, b, err, want)
		}
	}
	if b, err := os.ReadFile(filepath.Join(cacheDir, compiledDirName, "blob.bin")); err != nil || string(b) != "blob-v1" {
		t.Fatalf("compiled tree not stored: %q err=%v", b, err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, contractsNormalizedName)); err != nil {
		t.Fatalf("contracts-normalized.json must be stored when supplied: %v", err)
	}
	// No stage leftovers beside the snapshot.
	entries, err := os.ReadDir(filepath.Dir(cacheDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".stage-") || strings.Contains(e.Name(), ".old-") {
			t.Fatalf("leftover temp dir after store: %s", e.Name())
		}
	}

	// Overwrite: second store replaces atomically, old blob gone.
	writeTestFile(t, filepath.Join(outAbs, "blob.bin"), "blob-v2")
	meta2 := meta
	meta2.SymbolBad = false
	meta2.RegHash = "reghash2"
	if !storeSnapshot(cacheDir, meta2, hashes, outAbs, egenAbs, nil, nil, nil) {
		t.Fatal("second store must succeed")
	}
	loaded2, _ := loadMeta(cacheDir)
	if loaded2.RegHash != "reghash2" || loaded2.SymbolBad {
		t.Fatalf("overwrite drift: %+v", loaded2)
	}
	if b, _ := os.ReadFile(filepath.Join(cacheDir, compiledDirName, "blob.bin")); string(b) != "blob-v2" {
		t.Fatalf("overwritten blob = %q, want blob-v2", b)
	}
}

func TestStoreSnapshotFailureKeepsOld(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache", "keyXYZ")
	outAbs := filepath.Join(root, "proj", "compiled")
	egenAbs := filepath.Join(root, "proj", "egen")
	writeTestFile(t, filepath.Join(outAbs, "blob.bin"), "good")
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(egenAbs, "stream.fcc"), "egen")
	meta := Meta{Key: "keyXYZ123456", Cwd: root, RegHash: "r1", CompilerHash: "c1"}
	if !storeSnapshot(cacheDir, meta, map[string]string{}, outAbs, egenAbs, nil, nil, nil) {
		t.Fatal("seed store must succeed")
	}
	// Failing store (missing source tree) must leave the good
	// snapshot intact -- stage-then-swap means the old copy is only
	// parked once the new stage is complete.
	meta.RegHash = "r2"
	if storeSnapshot(cacheDir, meta, map[string]string{}, filepath.Join(root, "missing-out"), egenAbs, nil, nil, nil) {
		t.Fatal("store from missing source must fail")
	}
	loaded, ok := loadMeta(cacheDir)
	if !ok || loaded.RegHash != "r1" {
		t.Fatalf("old snapshot must survive failed store, got %+v ok=%v", loaded, ok)
	}
}
func TestStoreSnapshotGenerationToken(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache", "keyTOK")
	outAbs := filepath.Join(root, "proj", "compiled")
	egenAbs := filepath.Join(root, "proj", "Temp", "UGCLanguage", "editorGen")
	writeTestFile(t, filepath.Join(outAbs, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(outAbs, "blob.bin"), "blob")
	makeGoodEgen(t, egenAbs, "AAA111")

	// Absent token: store fills it from the exact symbol copy stored
	// in the snapshot's editorGen (egenAbs is the copy source).
	meta := Meta{Key: "keyTOK1234567890", Cwd: filepath.Join(root, "proj"),
		Time: "2026-01-01T00:00:00Z", Exit: 0, RegHash: "r", CompilerHash: "c"}
	if !storeSnapshot(cacheDir, meta, map[string]string{}, outAbs, egenAbs, nil, nil, nil) {
		t.Fatal("store must succeed")
	}
	loaded, ok := loadMeta(cacheDir)
	if !ok {
		t.Fatal("loadMeta must round-trip")
	}
	wantFromSource := generation.GenerationTokenOfEgen(egenAbs)
	wantFromStored := generation.GenerationTokenOfEgen(filepath.Join(cacheDir, editorGenDirName))
	if loaded.GenerationToken == "" || loaded.GenerationToken == generation.SymbolGenerationUnparseable {
		t.Fatalf("stored GenerationToken = %q, want a valid token", loaded.GenerationToken)
	}
	if loaded.GenerationToken != wantFromSource || loaded.GenerationToken != wantFromStored {
		t.Fatalf("GenerationToken = %q, want %q (source) / %q (stored copy)",
			loaded.GenerationToken, wantFromSource, wantFromStored)
	}

	// Explicit token is preserved verbatim (no recomputation overwrite).
	meta2 := meta
	meta2.GenerationToken = "generation:preset"
	if !storeSnapshot(cacheDir, meta2, map[string]string{}, outAbs, egenAbs, nil, nil, nil) {
		t.Fatal("second store must succeed")
	}
	loaded2, _ := loadMeta(cacheDir)
	if loaded2.GenerationToken != "generation:preset" {
		t.Fatalf("explicit GenerationToken overwritten: %q", loaded2.GenerationToken)
	}
}

func storeSnapshot(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	return storeWithRetry(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) == nil
}
