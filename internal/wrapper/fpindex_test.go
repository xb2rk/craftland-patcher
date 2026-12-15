package wrapper

import (
	"craftland/internal/generation"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func fpIndexProject(t *testing.T) (cwd, cacheRoot string, files []string) {
	t.Helper()
	cwd = t.TempDir()
	cacheRoot = t.TempDir()
	for i := 0; i < 3; i++ {
		rel := fmt.Sprintf("Assets/G%d.fcg", i)
		writeTestFile(t, filepath.Join(cwd, filepath.FromSlash(rel)), fmt.Sprintf("content-%d", i))
		files = append(files, rel)
	}
	writeTestFile(t, filepath.Join(cwd, "Assets", "G0.fcg.meta"), "meta")
	files = append(files, "Assets/G0.fcg.meta")
	writeTestFile(t, filepath.Join(cwd, "Assets", "ignored.txt"), "nope")
	return cwd, cacheRoot, files
}

func hashOf(t *testing.T, cwd, rel string) string {
	t.Helper()
	h, err := generation.HashFileHex(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestFpIndexMissThenSaveLoad(t *testing.T) {
	cwd, cacheRoot, files := fpIndexProject(t)

	// Cold: no index file.
	fp := generation.NewFingerprinter(cacheRoot, cwd)
	if fp.Loaded {
		t.Fatal("cold fingerprinter must report Loaded=false")
	}
	hashes, complete := fp.FileHashes([]string{"Assets"})
	if !complete {
		t.Fatal("hashing a healthy tree must be complete")
	}
	if len(hashes) != len(files) {
		t.Fatalf("hashes = %v, want keys %v", sortedKeys(hashes), files)
	}
	for _, rel := range files {
		if hashes[rel] != hashOf(t, cwd, rel) {
			t.Fatalf("hash mismatch for %s", rel)
		}
		if _, ok := fp.Index.Entries[rel]; !ok {
			t.Fatalf("index entry missing for %s", rel)
		}
	}
	if err := fp.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	idx, ok := generation.LoadFpIndex(cacheRoot, cwd)
	if !ok {
		t.Fatal("saved index must load valid")
	}
	if idx.Checksum != generation.FingerprintChecksum(idx.Entries) {
		t.Fatal("saved checksum must verify")
	}
	if _, err := os.Stat(generation.FpIndexPath(cacheRoot, cwd)); err != nil {
		t.Fatalf("index file missing: %v", err)
	}
	// Warm: second fingerprinter loads and agrees.
	fp2 := generation.NewFingerprinter(cacheRoot, cwd)
	if !fp2.Loaded {
		t.Fatal("warm fingerprinter must report Loaded=true")
	}
	h2, complete2 := fp2.FileHashes([]string{"Assets"})
	if !complete2 || len(h2) != len(hashes) {
		t.Fatalf("warm hashes complete=%v n=%d", complete2, len(h2))
	}
	for rel, h := range hashes {
		if h2[rel] != h {
			t.Fatalf("warm hash drift for %s", rel)
		}
	}
}

func TestFpIndexHitUsesCachedHash(t *testing.T) {
	cwd, cacheRoot, _ := fpIndexProject(t)
	rel := "Assets/G1.fcg"
	abs := filepath.Join(cwd, filepath.FromSlash(rel))

	fp := generation.NewFingerprinter(cacheRoot, cwd)
	first, _ := fp.FileHashes([]string{"Assets"})
	oldHash := first[rel]
	if err := fp.Save(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatal(err)
	}
	origMtime := info.ModTime()

	// Same-size content change with mtime restored: the index must
	// serve the cached (now stale) hash -- this is the documented
	// mtime-trust semantics, and proves no re-read happened.
	writeTestFile(t, abs, "CONTENT-1") // same length as "content-1"
	if err := os.Chtimes(abs, origMtime, origMtime); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(abs); st.ModTime().UnixNano() != origMtime.UnixNano() {
		t.Skip("filesystem did not preserve mtime exactly; cannot test index hit reliably")
	}

	fp2 := generation.NewFingerprinter(cacheRoot, cwd)
	second, _ := fp2.FileHashes([]string{"Assets"})
	if second[rel] != oldHash {
		t.Fatalf("index hit expected cached hash %s, got %s (real hash %s)",
			oldHash, second[rel], hashOf(t, cwd, rel))
	}
	if hashOf(t, cwd, rel) == oldHash {
		t.Fatal("test setup broken: content change did not change real hash")
	}
}

func TestFpIndexMissOnMtimeAndSizeChange(t *testing.T) {
	cwd, cacheRoot, _ := fpIndexProject(t)
	rel := "Assets/G2.fcg"
	abs := filepath.Join(cwd, filepath.FromSlash(rel))

	fp := generation.NewFingerprinter(cacheRoot, cwd)
	first, _ := fp.FileHashes([]string{"Assets"})
	if err := fp.Save(); err != nil {
		t.Fatal(err)
	}

	// Mtime change (even same size/content length) => miss => rehash.
	writeTestFile(t, abs, "content-X")
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(abs, later, later); err != nil {
		t.Fatal(err)
	}
	fp2 := generation.NewFingerprinter(cacheRoot, cwd)
	second, _ := fp2.FileHashes([]string{"Assets"})
	if second[rel] != hashOf(t, cwd, rel) || second[rel] == first[rel] {
		t.Fatalf("mtime-change miss failed: got %s want real %s (old %s)",
			second[rel], hashOf(t, cwd, rel), first[rel])
	}

	// Size change => miss.
	writeTestFile(t, abs, "content-X-but-longer")
	fp3 := generation.NewFingerprinter(cacheRoot, cwd)
	// Note: fp3 loads the index saved before the mtime test; entries
	// for G2 carry the original stat, so size mismatch forces rehash.
	third, _ := fp3.FileHashes([]string{"Assets"})
	if third[rel] != hashOf(t, cwd, rel) {
		t.Fatalf("size-change miss failed: got %s want %s", third[rel], hashOf(t, cwd, rel))
	}
}

func TestFpIndexDeletedFileDropsOut(t *testing.T) {
	cwd, cacheRoot, files := fpIndexProject(t)
	fp := generation.NewFingerprinter(cacheRoot, cwd)
	if _, complete := fp.FileHashes([]string{"Assets"}); !complete {
		t.Fatal("expected complete")
	}
	if err := fp.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cwd, "Assets", "G0.fcg.meta")); err != nil {
		t.Fatal(err)
	}
	fp2 := generation.NewFingerprinter(cacheRoot, cwd)
	hashes, _ := fp2.FileHashes([]string{"Assets"})
	if _, present := hashes["Assets/G0.fcg.meta"]; present {
		t.Fatal("deleted file must not appear in hashes")
	}
	if _, present := fp2.Index.Entries["Assets/G0.fcg.meta"]; present {
		t.Fatal("deleted file must drop out of the index")
	}
	if len(hashes) != len(files)-1 {
		t.Fatalf("hashes n=%d want %d", len(hashes), len(files)-1)
	}
}

func TestFpIndexCorruptFallback(t *testing.T) {
	cases := []struct {
		name    string
		corrupt func(t *testing.T, cacheRoot, cwd string)
	}{
		{"garbage bytes", func(t *testing.T, cacheRoot, cwd string) {
			writeTestFile(t, generation.FpIndexPath(cacheRoot, cwd), "not json at all {{{")
		}},
		{"checksum mismatch", func(t *testing.T, cacheRoot, cwd string) {
			p := generation.FpIndexPath(cacheRoot, cwd)
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var idx generation.FpIndex
			if err := json.Unmarshal(data, &idx); err != nil {
				t.Fatal(err)
			}
			for k, e := range idx.Entries {
				e.Hash = "0000deadbeef"
				idx.Entries[k] = e
				break
			}
			b, _ := json.Marshal(idx)
			writeTestFile(t, p, string(b))
		}},
		{"wrong cwd", func(t *testing.T, cacheRoot, cwd string) {
			idx := generation.EmptyFpIndex("/some/other/project")
			idx.Checksum = generation.FingerprintChecksum(idx.Entries)
			b, _ := json.Marshal(idx)
			writeTestFile(t, generation.FpIndexPath(cacheRoot, cwd), string(b))
		}},
		{"unknown version", func(t *testing.T, cacheRoot, cwd string) {
			idx := generation.EmptyFpIndex(cwd)
			idx.Version = 99
			idx.Checksum = generation.FingerprintChecksum(idx.Entries)
			b, _ := json.Marshal(idx)
			writeTestFile(t, generation.FpIndexPath(cacheRoot, cwd), string(b))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd, cacheRoot, files := fpIndexProject(t)
			fp := generation.NewFingerprinter(cacheRoot, cwd)
			if _, complete := fp.FileHashes([]string{"Assets"}); !complete {
				t.Fatal("seed hashing incomplete")
			}
			if err := fp.Save(); err != nil {
				t.Fatal(err)
			}
			tc.corrupt(t, cacheRoot, cwd)

			if _, ok := generation.LoadFpIndex(cacheRoot, cwd); ok {
				t.Fatal("corrupt index must not load as valid")
			}
			fp2 := generation.NewFingerprinter(cacheRoot, cwd)
			if fp2.Loaded {
				t.Fatal("corrupt index must yields Loaded=false")
			}
			hashes, complete := fp2.FileHashes([]string{"Assets"})
			if !complete {
				t.Fatal("recovery hashing incomplete")
			}
			for _, rel := range files {
				if hashes[rel] != hashOf(t, cwd, rel) {
					t.Fatalf("after corruption, hash for %s = %s want %s",
						rel, hashes[rel], hashOf(t, cwd, rel))
				}
			}
			// And the rewritten index is valid again.
			if err := fp2.Save(); err != nil {
				t.Fatal(err)
			}
			if _, ok := generation.LoadFpIndex(cacheRoot, cwd); !ok {
				t.Fatal("rewritten index after corruption must be valid")
			}
		})
	}
}

func TestFpIndexParallelMatchesPlain(t *testing.T) {
	cwd := t.TempDir()
	cacheRoot := t.TempDir()
	want := map[string]string{}
	for i := 0; i < 24; i++ {
		rel := fmt.Sprintf("Assets/G%02d.fcg", i)
		body := fmt.Sprintf("graph-body-%d-%s", i, string(make([]byte, i*37)))
		writeTestFile(t, filepath.Join(cwd, filepath.FromSlash(rel)), body)
		h, err := generation.HashFileHex(filepath.Join(cwd, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		want[rel] = h
	}
	plain, complete := fileHashes(cwd, []string{"Assets"})
	if !complete || len(plain) != len(want) {
		t.Fatalf("fileHashes complete=%v n=%d want %d", complete, len(plain), len(want))
	}
	for rel, h := range want {
		if plain[rel] != h {
			t.Fatalf("parallel hash mismatch %s", rel)
		}
	}
	fp := generation.NewFingerprinter(cacheRoot, cwd)
	fp.Workers = 1 // also exercise the single-worker path
	indexed, complete := fp.FileHashes([]string{"Assets"})
	if !complete || len(indexed) != len(want) {
		t.Fatalf("indexed complete=%v n=%d", complete, len(indexed))
	}
	for rel, h := range want {
		if indexed[rel] != h {
			t.Fatalf("indexed hash mismatch %s", rel)
		}
	}
	if got := generation.DefaultWorkers(); got < 1 || got > 8 {
		t.Fatalf("generation.DefaultWorkers = %d, want 1..8", got)
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
