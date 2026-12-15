package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// R1.7 snapshots use a versioned metadata filename so earlier unchecked
// snapshots cannot enter either the HIT or incremental path.
// Commit is atomic: build in a per-process unique stage dir, park any
// previous snapshot, rename the stage into place, delete the parked
// copy (v1's park dance, with a unique stage name instead of v1's
// fixed ".stage" suffix). Snapshots under compact s- slots also pack
// blobs into graphs.zip (compact.go); a cross-snapshot
// content-addressed store is not implemented (RC4 design §8).

// currentMetaVersion is the snapshot metadata format version
// written by this binary. Version 0 (absent field) is the pre-
// versioning format and remains readable; a higher version means
// the snapshot was written by a newer binary and must not enter
// the HIT or merge paths here (fail closed, like the versioned
// meta filename above).
const currentMetaVersion = 3

type Meta struct {
	Generation   *generationRecord `json:",omitempty"`
	parent       string
	ArchiveSHA   string `json:",omitempty"`
	Version      int    `json:"version,omitempty"`
	fullCompile  bool
	GraphSeal    string            `json:",omitempty"`
	verified     *replicationProof // ephemeral input to staging, never serialized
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

// loadMeta loads only metadata for the current snapshot format.
func loadMeta(cacheDir string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(cacheDir, snapshotMetaName))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	if m.Version > currentMetaVersion || (strings.HasPrefix(filepath.Base(cacheDir), "s-") && len(filepath.Base(cacheDir)) == 26 && (m.ArchiveSHA == "" || len(m.Key) != 64)) {
		return m, false
	}
	if base := filepath.Base(cacheDir); len(base) == 26 && strings.HasPrefix(base, "s-") {
		for _, slot := range compactSlots(m.Key) {
			if base == "s-"+slot {
				return m, true
			}
		}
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
	return copyTreeWithRemap(src, dst, nil)
}

// Only the destination receives substitutions. Never mutate a cached snapshot.
type copyRemap struct {
	oldID, newID string
	count        int
}

func copyTreeWithRemap(src, dst string, remap *copyRemap) error {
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
		// WalkDir has already created the parent before visiting this file.
		var count int
		if remap != nil {
			data, count = remapIDInBytes(data, remap.oldID, remap.newID)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		if remap != nil {
			remap.count += count
		}
		return nil
	})
}

// restoreEgen replaces the live editorGen directory with the snapshot
// copy (registration-space consistency for remapped HIT serves).
func restoreEgen(src, dst string) error {
	return restoreEgenWithRemap(src, dst, nil)
}

func restoreEgenWithRemap(src, dst string, remap *copyRemap) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyTreeWithRemap(src, dst, remap)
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
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.Contains(e.Name(), ".stage-") || strings.Contains(e.Name(), snapshotOldPrefix) {
			continue
		}
		dir := filepath.Join(cacheRoot, e.Name())
		m, ok := loadMeta(dir)
		if !ok || m.Key == excludeKey || m.Cwd != cwd || !compatibleSnapshot(dir, m) {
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
// Production uses storeWithRetry to report one terminal verdict.
func storeSnapshot(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) bool {
	return storeWithRetry(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm) == nil
}

func storeWithRetry(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) error {
	if err := storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm); err == nil {
		return nil
	}
	time.Sleep(storeSnapshotRetrySleep)
	return storeSnapshotOnce(cacheDir, meta, hashes, outAbs, egenAbs, outBuf, errBuf, contractNorm)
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
// (design doc 0.9). Instead a scoped prune (pruneSnapshots) runs after
// a successful commit, limited to this project's snapshots. The
// content-addressed blob-store GC remains deferred.
func storeSnapshotOnce(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) error {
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
		return err
	}
	stageDir, err := os.MkdirTemp(parent, ".s-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := copyTreeDir(outAbs, filepath.Join(stageDir, compiledDirName)); err != nil {
		return fmt.Errorf("copy compiled: %w", err)
	}
	if err := copyTreeDir(egenAbs, filepath.Join(stageDir, editorGenDirName)); err != nil {
		return fmt.Errorf("copy editorGen: %w", err)
	}
	dir := filepath.Join(stageDir, compiledDirName)
	meta.GraphSeal = ""
	if meta.fullCompile && graphOnlyOutput(dir, hashes) {
		if _, err := checkGraphOnly(dir, "", nil); err != nil {
			return fmt.Errorf("graph replication: %w", err)
		}
		seal, err := graphSeal(meta.Key, dir, filepath.Join(stageDir, editorGenDirName))
		if err != nil {
			return err
		}
		meta.GraphSeal = seal
	} else {
		proof, _, err := verifyReplication(dir, meta.verified)
		if err != nil {
			return fmt.Errorf("assembly replication: %w", err)
		}
		saveProof(stageDir, proof)
	}
	for name, data := range map[string][]byte{snapshotStdoutName: outBuf, snapshotStderrName: errBuf} {
		if err := os.WriteFile(filepath.Join(stageDir, name), data, 0644); err != nil {
			return err
		}
	}
	if c := processGeneration.Load(); c != nil {
		if err := c.seal(stageDir, &meta); err != nil {
			return err
		}
	}
	meta.ArchiveSHA = ""
	if strings.HasPrefix(filepath.Base(cacheDir), "s-") && len(meta.Key) == 64 {
		if cacheDir != compactPath(parent, meta.Key) {
			return fmt.Errorf("snapshot prefix collision")
		}
		digest, err := packCompiled(stageDir, meta.Key)
		if err != nil {
			return err
		}
		meta.ArchiveSHA = digest
		meta.Version = currentMetaVersion
	}
	if meta.Version == 0 {
		meta.Version = currentMetaVersion
	}
	for name, value := range map[string]any{snapshotHashesName: hashes, snapshotMetaName: meta} {
		b, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stageDir, name), b, 0644); err != nil {
			return err
		}
	}
	if contractNorm != nil {
		if b, err := json.Marshal(contractNorm); err == nil {
			_ = os.WriteFile(filepath.Join(stageDir, contractsNormalizedName), b, 0644)
		}
	}
	// Park the previous snapshot instead of deleting it outright, so
	// a failed rename cannot leave the cache empty for this key.
	oldDir := ""
	hasOld := false
	if _, err := os.Stat(cacheDir); err == nil {
		if len(meta.Key) == 64 {
			if existing, ok := loadMeta(cacheDir); !ok || existing.Key != meta.Key {
				return fmt.Errorf("refuse to replace foreign snapshot")
			}
		}
		oldDir = fmt.Sprintf("%s%s%d", cacheDir, snapshotOldPrefix, time.Now().UnixNano())
		_ = os.RemoveAll(oldDir)
		if err := os.Rename(cacheDir, oldDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return err
		}
		hasOld = true
	}
	if err := os.Rename(stageDir, cacheDir); err != nil {
		if hasOld {
			_ = os.Rename(oldDir, cacheDir)
		}
		_ = os.RemoveAll(stageDir)
		return err
	}
	if hasOld {
		_ = os.RemoveAll(oldDir)
	}
	// Scoped prune: keep only the newest snapshotPruneKeepPerCwd
	// snapshots for this project (by Meta.Time), and drop this key's
	// own stage/old leftovers. Other projects' dirs are never touched,
	// unlike v1's global pruneOldSnapshots sweep.
	pruneSnapshots(parent, meta.Cwd, cacheDir, snapshotPruneKeepPerCwd)
	return nil
}

// pruneSnapshots removes all but the newest keep snapshots (by
// Meta.Time, ties broken by directory name) whose Meta.Cwd matches
// cwd, plus every "<cacheDir>.stage-*"/"<cacheDir>.old-*" leftover of
// the just-stored key. excludeDir (the just-stored snapshot) is never
// removed. Entries without a readable meta.json are left alone, so an
// in-flight stage of another key is never mistaken for a snapshot.
func pruneSnapshots(cacheRoot, cwd, excludeDir string, keep int) {
	if keep < 0 {
		keep = 0
	}
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		return
	}
	base := filepath.Base(excludeDir)
	type snap struct {
		dir  string
		name string
		time string
	}
	var snaps []snap
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(cacheRoot, e.Name())
		if strings.HasPrefix(e.Name(), base+".stage-") || strings.HasPrefix(e.Name(), base+snapshotOldPrefix) {
			if dir != excludeDir {
				_ = os.RemoveAll(dir)
			}
			continue
		}
		m, ok := loadMeta(dir)
		if !ok || m.Cwd != cwd {
			continue
		}
		snaps = append(snaps, snap{dir: dir, name: e.Name(), time: m.Time})
	}
	sort.Slice(snaps, func(i, j int) bool {
		if snaps[i].time != snaps[j].time {
			return snaps[i].time > snaps[j].time
		}
		return snaps[i].name > snaps[j].name
	})
	for i, s := range snaps {
		if i < keep || s.dir == excludeDir {
			continue
		}
		_ = os.RemoveAll(s.dir)
	}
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
