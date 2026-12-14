package wrapper

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Incremental fingerprint index (design doc section 3, skeleton scope):
// <cacheRoot>/fpindex/<sha256(cwd)[:8] hex>.json holding
// rel-path -> {size, mtimeNs, sha256} plus a checksum over all entries.
// ADR-004 is preserved: the index stores stat + hash only, never file
// contents, and never crosses a process boundary except this file.
//
// Correctness argument and its honest limit: if (size, mtimeNs) are
// unchanged, the OS did not rewrite the file since it was hashed
// (assuming nobody restores content while resetting mtime). That is
// the same trust v1's in-process compilerHashCache already places in
// (size, mtime), extended across processes -- the same risk class as
// make. Any doubt (missing file, parse error, checksum mismatch,
// version or cwd mismatch) discards the whole index and falls back to
// a full parallel rehash, then rewrites the index. Worst case is one
// full hash, exactly like v1.

// FpEntry is one indexed file: stat identity plus content hash.
type FpEntry struct {
	Size    int64  `json:"size"`
	MtimeNs int64  `json:"mtimeNs"`
	Hash    string `json:"sha256"`
}

// FingerprintEntry / IndexEntry are readability aliases.
type FingerprintEntry = FpEntry
type IndexEntry = FpEntry

// FpIndex is the persisted index file schema.
type FpIndex struct {
	Version  int                `json:"version"`
	Cwd      string             `json:"cwd"`
	Entries  map[string]FpEntry `json:"entries"`
	Checksum string             `json:"checksum"`
}

// FingerprintIndex is a readability alias.
type FingerprintIndex = FpIndex

func emptyFpIndex(cwd string) FpIndex {
	return FpIndex{Version: fpIndexVersion, Cwd: cwd, Entries: map[string]FpEntry{}}
}

// fpIndexNameForCwd: hex of first 8 bytes of sha256(cwd) + ".json"
// (16 hex chars, same truncation family as lockNameForCwd).
func fpIndexNameForCwd(cwd string) string {
	sum := sha256.Sum256([]byte(cwd))
	return hex.EncodeToString(sum[:8]) + ".json"
}

// fpIndexPath returns <cacheRoot>/fpindex/<name>.
func fpIndexPath(cacheRoot, cwd string) string {
	return filepath.Join(cacheRoot, fpIndexDirName, fpIndexNameForCwd(cwd))
}

// fingerprintChecksum is sha256 over the canonical serialization of
// entries: keys sorted, one "rel:size:mtimeNs:hash\n" line each.
func fingerprintChecksum(entries map[string]FpEntry) string {
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		e := entries[k]
		fmt.Fprintf(h, "%s:%d:%d:%s\n", k, e.Size, e.MtimeNs, e.Hash)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// loadFpIndex reads and validates the index for cwd. ok=false on any
// problem (missing, unparseable, version/cwd mismatch, checksum
// mismatch) and the returned index is empty -- callers then full-hash
// and rewrite it. A partially-trusted index is never used.
func loadFpIndex(cacheRoot, cwd string) (FpIndex, bool) {
	data, err := os.ReadFile(fpIndexPath(cacheRoot, cwd))
	if err != nil {
		return emptyFpIndex(cwd), false
	}
	var idx FpIndex
	if json.Unmarshal(data, &idx) != nil {
		return emptyFpIndex(cwd), false
	}
	if idx.Version != fpIndexVersion || idx.Cwd != cwd {
		return emptyFpIndex(cwd), false
	}
	if idx.Entries == nil {
		idx.Entries = map[string]FpEntry{}
	}
	if idx.Checksum != fingerprintChecksum(idx.Entries) {
		return emptyFpIndex(cwd), false
	}
	return idx, true
}

// saveFpIndex writes the index atomically: tmp file in the same
// directory, then rename over the destination.
func saveFpIndex(cacheRoot string, idx *FpIndex) error {
	if idx.Entries == nil {
		idx.Entries = map[string]FpEntry{}
	}
	idx.Version = fpIndexVersion
	idx.Checksum = fingerprintChecksum(idx.Entries)
	dir := filepath.Join(cacheRoot, fpIndexDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	dst := fpIndexPath(cacheRoot, idx.Cwd)
	tmp := fmt.Sprintf("%s.tmp-%d-%d", dst, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// defaultWorkers is W = min(8, NumCPU) (design doc 3.5: a few streams
// saturate SSD SHA-256; the compiler/editor run alongside).
func defaultWorkers() int {
	n := runtime.NumCPU()
	if n > 8 {
		n = 8
	}
	if n < 1 {
		n = 1
	}
	return n
}

// candidateFile is one stat-ed input file awaiting a hash decision.
type candidateFile struct {
	Rel     string // slash path relative to cwd (hash-map key)
	Abs     string
	Size    int64
	MtimeNs int64
}

// isInputHashFile mirrors v1 fileHashes: inputHashExts plus their
// ".meta" sidecars (case-insensitive).
func isInputHashFile(name string) bool {
	low := strings.ToLower(name)
	if inputHashExts[filepath.Ext(low)] {
		return true
	}
	if strings.HasSuffix(low, ".meta") {
		return inputHashExts[filepath.Ext(strings.TrimSuffix(low, ".meta"))]
	}
	return false
}

// collectInputFiles walks the input dirs stat-only (no file opens).
// complete=false when any walk visits an error (v1 semantics).
func collectInputFiles(cwd string, inDirs []string) ([]candidateFile, bool) {
	var out []candidateFile
	complete := true
	for _, d := range inDirs {
		root := filepath.Join(cwd, d)
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				complete = false
				return nil
			}
			if e.IsDir() {
				return nil
			}
			if !isInputHashFile(e.Name()) {
				return nil
			}
			info, err2 := e.Info()
			if err2 != nil {
				complete = false
				return nil
			}
			rel, err3 := filepath.Rel(cwd, p)
			if err3 != nil {
				complete = false
				return nil
			}
			out = append(out, candidateFile{
				Rel:     filepath.ToSlash(rel),
				Abs:     p,
				Size:    info.Size(),
				MtimeNs: info.ModTime().UnixNano(),
			})
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, complete
}

type hashResult struct {
	rel     string
	hash    string
	size    int64
	mtimeNs int64
	err     error
}

// hashCandidatesParallel hashes candidates with a worker pool. Each
// file is re-stat-ed after hashing; a file that changed mid-hash is
// reported as an error (complete=false upstream, entry not indexed),
// matching the design doc's hardening over v1.
func hashCandidatesParallel(cands []candidateFile, workers int) (map[string]string, map[string]FpEntry, bool) {
	hashes := map[string]string{}
	entries := map[string]FpEntry{}
	if len(cands) == 0 {
		return hashes, entries, true
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(cands) {
		workers = len(cands)
	}
	jobs := make(chan candidateFile, len(cands))
	for _, c := range cands {
		jobs <- c
	}
	close(jobs)
	results := make(chan hashResult, len(cands))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				hx, err := hashFileHex(c.Abs)
				var sz, mt int64
				if err == nil {
					info, err2 := os.Stat(c.Abs)
					if err2 != nil {
						err = err2
					} else {
						sz = info.Size()
						mt = info.ModTime().UnixNano()
						if sz != c.Size || mt != c.MtimeNs {
							err = fmt.Errorf("file changed during hash: %s", c.Rel)
						}
					}
				}
				results <- hashResult{rel: c.Rel, hash: hx, size: sz, mtimeNs: mt, err: err}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	complete := true
	for r := range results {
		if r.err != nil {
			complete = false
			continue
		}
		hashes[r.rel] = r.hash
		entries[r.rel] = FpEntry{Size: r.size, MtimeNs: r.mtimeNs, Hash: r.hash}
	}
	return hashes, entries, complete
}

// fileHashes returns rel -> sha256 for every input file under inDirs,
// parallel-hashed with no persistent index. Signature and semantics
// are v1's (complete=false on any read failure); the map keys are
// identical to v1's, so computeKey output is unchanged.
func fileHashes(cwd string, inDirs []string) (map[string]string, bool) {
	cands, complete := collectInputFiles(cwd, inDirs)
	hashes, _, hashOK := hashCandidatesParallel(cands, defaultWorkers())
	return hashes, complete && hashOK
}

// Fingerprinter computes input hashes through the persistent index:
// stat every candidate, reuse index hashes whose (size, mtimeNs)
// still match, parallel-hash the rest. Save persists the updated
// index (callers save under the per-project lock).
type Fingerprinter struct {
	CacheRoot string
	Cwd       string
	Index     FpIndex
	Loaded    bool // index file was present and valid at construction
	Workers   int
	Dirty     bool // index contents differ from what was loaded
}

// NewFingerprinter loads the index for cwd from cacheRoot. A missing
// or corrupt index yields an empty index with Loaded=false (full
// rehash on first use, rewritten on Save).
func NewFingerprinter(cacheRoot, cwd string) *Fingerprinter {
	idx, ok := loadFpIndex(cacheRoot, cwd)
	return &Fingerprinter{
		CacheRoot: cacheRoot,
		Cwd:       cwd,
		Index:     idx,
		Loaded:    ok,
		Workers:   defaultWorkers(),
		Dirty:     !ok,
	}
}

// FileHashes returns the same map fileHashes would, using index hits
// where (size, mtimeNs) match. Deleted files drop out of the index;
// changed/new files are hashed (in parallel) and recorded.
func (f *Fingerprinter) FileHashes(inDirs []string) (map[string]string, bool) {
	cands, complete := collectInputFiles(f.Cwd, inDirs)
	hashes := map[string]string{}
	newEntries := map[string]FpEntry{}
	var toHash []candidateFile
	for _, c := range cands {
		if e, ok := f.Index.Entries[c.Rel]; ok && e.Size == c.Size && e.MtimeNs == c.MtimeNs && e.Hash != "" {
			hashes[c.Rel] = e.Hash
			newEntries[c.Rel] = e
		} else {
			toHash = append(toHash, c)
		}
	}
	got, entries, hashOK := hashCandidatesParallel(toHash, f.Workers)
	for rel, hx := range got {
		hashes[rel] = hx
	}
	for rel, e := range entries {
		newEntries[rel] = e
	}
	if len(toHash) > 0 {
		f.Dirty = true
	}
	if len(newEntries) != len(f.Index.Entries) {
		f.Dirty = true
	}
	f.Index.Entries = newEntries
	f.Index.Cwd = f.Cwd
	f.Index.Version = fpIndexVersion
	return hashes, complete && hashOK
}

// Hashes is a readability alias for FileHashes.
func (f *Fingerprinter) Hashes(inDirs []string) (map[string]string, bool) {
	return f.FileHashes(inDirs)
}

// Save persists the index atomically when it changed (or was never
// loaded). No-op success when clean and loaded.
func (f *Fingerprinter) Save() error {
	if f.Loaded && !f.Dirty {
		return nil
	}
	if err := saveFpIndex(f.CacheRoot, &f.Index); err != nil {
		return err
	}
	f.Loaded = true
	f.Dirty = false
	return nil
}
