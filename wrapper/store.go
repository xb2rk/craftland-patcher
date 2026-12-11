package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// store: snapshot persistence with the v1 on-disk layout
// (<cacheRoot>/<key>/{compiled,editorGen,meta.json,hashes.json,
// stdout.bin,stderr.bin[,contracts-normalized.json]}) so v1 and v2
// binaries interoperate on the same cache during shadow/serve trials.
// Commit is atomic: build in a per-process unique stage dir, park any
// previous snapshot, rename the stage into place, delete the parked
// copy (v1's park dance, with a unique stage name instead of v1's
// fixed ".stage" suffix). The content-addressed blob store from the
// design doc (section 5) is NOT implemented in the skeleton.

type Meta struct {
	Key          string
	Cwd          string
	ParentPID    int
	Time         string
	Exit         int
	RegHash      string
	CompilerHash string
	// GenerationToken is the volatile half of the symbol fingerprint
	// (symbolFingerprintParts): sha256 over the sorted (Name, ID) pairs
	// of every ERes*/EResKey*/Res entry in the symbol copy stored in
	// this snapshot's editorGen. The HIT reg gate requires it to match
	// the current live symbol's token, or -- when only the token
	// differs and this snapshot was stored from a good symbol -- to be
	// cured by restoring that preserved copy before serving (see
	// regTokenRestoreEligible); the merge pre-gates require an exact
	// live match. Empty (a snapshot predating this field) never passes
	// the reg gate, mirroring CompilerHash.
	GenerationToken string `json:",omitempty"`
	SymbolBad       bool   `json:",omitempty"`
}

// loadMeta loads meta.json from a snapshot directory.
func loadMeta(cacheDir string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(cacheDir, snapshotMetaName))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

// loadHashes loads hashes.json from a snapshot directory (empty map
// when absent).
func loadHashes(dir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(dir, snapshotHashesName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// copyTreeDir recursively copies src to dst (dirs 0o755, files 0o644).
func copyTreeDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// restoreEgen replaces the live editorGen directory with the snapshot
// copy (registration-space consistency for remapped HIT serves).
func restoreEgen(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyTreeDir(src, dst)
}

// clearCompiledDir removes stale outputs from the editor's compiled
// dir before serving a snapshot, so blobs from older generations
// cannot leak into this run. Guarded to dirs named compiled that look
// like compiler output (contain ScriptManifest.json).
func clearCompiledDir(dir string) {
	if filepath.Base(dir) != compiledDirName {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, scriptManifestName)); err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// latestPrevSnapshot finds the newest snapshot for cwd excluding the
// given key (v1 port; used for the baseline-stored vs gate-blocked
// verdict choice -- merge itself is not ported yet).
func latestPrevSnapshot(cacheRoot, cwd, excludeKey string) (string, Meta, bool) {
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		return "", Meta{}, false
	}
	bestDir := ""
	var best Meta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(cacheRoot, e.Name())
		m, ok := loadMeta(dir)
		if !ok || m.Key == excludeKey || m.Cwd != cwd {
			continue
		}
		if bestDir == "" || m.Time > best.Time {
			bestDir, best = dir, m
		}
	}
	return bestDir, best, bestDir != ""
}

// storeSnapshot stores a snapshot with one retry: freshly written
// compiler outputs can be momentarily locked by antivirus scanners.
// On final failure it emits the v1 double-record verdict
// "store-failed" to shadow-log.jsonl in Dir(cacheDir) (see observe.go
// for the skeleton's missing ms/lockMs fields on that record).
func storeSnapshot(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	if storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) {
		return true
	}
	time.Sleep(storeSnapshotRetrySleep)
	if storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) {
		return true
	}
	logShadow(filepath.Dir(cacheDir), map[string]any{"verdict": verdictStoreFailed, "key": key12(meta.Key)})
	return false
}

// storeSnapshotOnce builds the snapshot in a unique stage directory
// beside cacheDir (same volume), then parks the previous snapshot and
// renames the stage into place. A crash before the swap leaves the
// old snapshot intact; a failed swap restores the parked copy. The
// stage name is unique per process+timestamp, so concurrent stores
// for different keys never collide on staging (v1's fixed ".stage"
// suffix could). No global prune sweep is done here: v1's
// pruneOldSnapshots removed every ".stage"/".old-*" dir in the cache
// root, which could delete another project's in-flight stage
// (design doc 0.9). Scoped prune/GC is deferred with the blob store.
func storeSnapshotOnce(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	if meta.CompilerHash == "" {
		meta.CompilerHash = compilerHashOf(realExePath())
	}
	if meta.GenerationToken == "" {
		// From the exact symbol copy about to be stored as this
		// snapshot's editorGen (egenAbs is the copy source), so the
		// token always describes the preserved generation the
		// compiled outputs were produced from.
		meta.GenerationToken = generationTokenOfEgen(egenAbs)
	}
	parent := filepath.Dir(cacheDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return false
	}
	stageDir := fmt.Sprintf("%s.stage-%d-%d", cacheDir, os.Getpid(), time.Now().UnixNano())
	_ = os.RemoveAll(stageDir)
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return false
	}
	ok := copyTreeDir(outAbs, filepath.Join(stageDir, compiledDirName)) == nil &&
		copyTreeDir(egenAbs, filepath.Join(stageDir, editorGenDirName)) == nil
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, snapshotStdoutName), outBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		if err := os.WriteFile(filepath.Join(stageDir, snapshotStderrName), errBuf, 0o644); err != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.Marshal(hashes)
		if err != nil || os.WriteFile(filepath.Join(stageDir, snapshotHashesName), b, 0o644) != nil {
			ok = false
		}
	}
	if ok {
		b, err := json.MarshalIndent(meta, "", "  ")
		if err != nil || os.WriteFile(filepath.Join(stageDir, snapshotMetaName), b, 0o644) != nil {
			ok = false
		}
		if contractNorm != nil {
			if b, err := json.Marshal(contractNorm); err == nil {
				_ = os.WriteFile(filepath.Join(stageDir, contractsNormalizedName), b, 0o644)
			}
		}
	}
	if !ok {
		_ = os.RemoveAll(stageDir)
		return false
	}
	// Park the previous snapshot instead of deleting it outright, so
	// a failed rename cannot leave the cache empty for this key.
	oldDir := ""
	hasOld := false
	if _, err := os.Stat(cacheDir); err == nil {
		oldDir = fmt.Sprintf("%s%s%d", cacheDir, snapshotOldPrefix, time.Now().UnixNano())
		_ = os.RemoveAll(oldDir)
		if err := os.Rename(cacheDir, oldDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return false
		}
		hasOld = true
	}
	if err := os.Rename(stageDir, cacheDir); err != nil {
		if hasOld {
			_ = os.Rename(oldDir, cacheDir)
		}
		_ = os.RemoveAll(stageDir)
		return false
	}
	if hasOld {
		_ = os.RemoveAll(oldDir)
	}
	// TODO(skeleton): scoped prune (newest 3 per cwd, only this key's
	// stage/old leftovers) deferred with the v2 blob store.
	return true
}

// sortedKeys is a small determinism helper for tests/callers.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
