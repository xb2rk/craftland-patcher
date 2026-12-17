package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/store"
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
// written by this binary (storeSnapshotOnce stamps it on every
// stored snapshot). Versions 1..current-1 and any higher version
// fail closed in loadMeta. Version 0 (absent field) stays readable
// only as temp-dir fixture tolerance: hand-built test fixtures and
// pre-versioning metas in temp dirs carry no version, while
// production cache dirs are additionally gated by the 64-char
// full-key reject and the s- slot checks in loadMeta (a Version 0
// meta in an s- dir still needs ArchiveSHA + a 64-hex key matching
// the slot).
const (
	pairedMergeMetaVersion = 4
	currentMetaVersion     = pairedMergeMetaVersion
)

type Meta struct {
	Generation    *generation.Record `json:",omitempty"`
	parent        string
	ArchiveSHA    string `json:",omitempty"`
	Version       int    `json:"version,omitempty"`
	fullCompile   bool
	ExactHUDInput string            `json:",omitempty"`
	GraphSeal     string            `json:",omitempty"`
	verified      *replicationProof // ephemeral input to staging, never serialized
	editorSymbol  string            // hash of native compilation's resulting symbol
	Key           string
	Cwd           string
	ParentPID     int
	Time          string
	Exit          int
	RegHash       string
	CompilerHash  string
	// GenerationToken is the volatile half of the symbol fingerprint
	// (generation.SymbolFingerprintParts): sha256 over the sorted (Name, ID) pairs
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
// Legacy full-key dirs (64-char base name) and Version 1..3 metas
// are rejected fail-closed (see currentMetaVersion for the
// Version 0 temp-dir tolerance).
func loadMeta(cacheDir string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(cacheDir, snapshotMetaName))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	if m.Version > currentMetaVersion || (m.Version >= 1 && m.Version < currentMetaVersion) || len(filepath.Base(cacheDir)) == 64 || (strings.HasPrefix(filepath.Base(cacheDir), "s-") && len(filepath.Base(cacheDir)) == 26 && (m.ArchiveSHA == "" || len(m.Key) != 64)) {
		return m, false
	}
	if base := filepath.Base(cacheDir); len(base) == 26 && strings.HasPrefix(base, "s-") {
		for _, slot := range store.CompactSlots(m.Key) {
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

// Tree-copy primitives live in internal/store (compact archive seam);
// call sites use store.CopyTreeDir / CopyTreeWithRemap / RemapIDInBytes
// directly.

// restoreEgen replaces the live editorGen directory with the snapshot
// copy (registration-space consistency for remapped HIT serves).
func restoreEgen(src, dst string) error {
	return restoreEgenWithRemap(src, dst, nil)
}

func restoreEgenWithRemap(src, dst string, remap *store.CopyRemap) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return store.CopyTreeWithRemap(src, dst, remap)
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
// content-addressed blob-store GC remains deferred. Stage
// creation, aux-file writes, and park/publish mechanics live in
// internal/store; Meta sealing/versioning, eligibility, and the
// scoped prune stay here.
func storeSnapshotOnce(cacheDir string, meta Meta, hashes map[string]string, outAbs, egenAbs string, outBuf, errBuf []byte, contractNorm map[string]string) error {
	if meta.CompilerHash == "" {
		meta.CompilerHash = generation.CompilerHashOf(realExePath())
	}
	if meta.GenerationToken == "" {
		// From the exact symbol copy about to be stored as this
		// snapshot's editorGen (egenAbs is the copy source), so the
		// token always describes the preserved generation the
		// compiled outputs were produced from.
		meta.GenerationToken = generation.GenerationTokenOfEgen(egenAbs)
	}
	parent := filepath.Dir(cacheDir)
	stageDir, err := store.StageSnapshot(cacheDir)
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := store.CopyTreeDir(outAbs, filepath.Join(stageDir, compiledDirName)); err != nil {
		return fmt.Errorf("copy compiled: %w", err)
	}
	if err := store.CopyTreeDir(egenAbs, filepath.Join(stageDir, editorGenDirName)); err != nil {
		return fmt.Errorf("copy editorGen: %w", err)
	}
	dir := filepath.Join(stageDir, compiledDirName)
	if meta.editorSymbol != "" {
		paired, err := generation.HashFileHex(filepath.Join(stageDir, editorGenDirName, generation.EditorGenSymbolName))
		if err != nil || paired != meta.editorSymbol {
			return fmt.Errorf("EditorGen symbol changed before snapshot")
		}
	}
	meta.GraphSeal = ""
	// Single pin read for this store attempt, shared by the replication
	// branches below and the generation seal at the end of staging.
	c := generation.ProcessGeneration.Load()
	if meta.fullCompile && graphOnlyOutput(dir, hashes) {
		if _, err := checkGraphOnly(c, dir, "", nil); err != nil {
			return fmt.Errorf("graph replication: %w", err)
		}
		seal, err := graphSeal(meta.Key, dir, filepath.Join(stageDir, editorGenDirName))
		if err != nil {
			return err
		}
		meta.GraphSeal = seal
	} else {
		proof, _, err := verifyReplication(c, dir, filepath.Join(stageDir, editorGenDirName), meta.verified)
		if err != nil {
			return fmt.Errorf("assembly replication: %w", err)
		}
		saveProof(stageDir, proof)
	}
	if err := store.WriteStageFiles(stageDir, map[string][]byte{snapshotStdoutName: outBuf, snapshotStderrName: errBuf}); err != nil {
		return err
	}
	if c != nil {
		if err := sealContext(c, stageDir, &meta); err != nil {
			return err
		}
	}
	meta.ArchiveSHA = ""
	if strings.HasPrefix(filepath.Base(cacheDir), "s-") && len(meta.Key) == 64 {
		if cacheDir != compactPath(parent, meta.Key) {
			return fmt.Errorf("snapshot prefix collision")
		}
		digest, err := store.PackCompiled(stageDir, meta.Key)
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
		if err := store.WriteStageFiles(stageDir, map[string][]byte{name: b}); err != nil {
			return err
		}
	}
	if contractNorm != nil {
		if b, err := json.Marshal(contractNorm); err == nil {
			_ = store.WriteStageFiles(stageDir, map[string][]byte{contractsNormalizedName: b})
		}
	}
	// Refuse to replace a compact snapshot holding a different key:
	// policy that stays in wrapper, checked just before publish
	// exactly as the old inline park block checked it. PublishStage
	// parks the previous snapshot instead of deleting it outright, so
	// a failed rename cannot leave the cache empty for this key, and
	// restores the parked copy on failure.
	if _, err := os.Stat(cacheDir); err == nil && len(meta.Key) == 64 {
		if existing, ok := loadMeta(cacheDir); !ok || existing.Key != meta.Key {
			return fmt.Errorf("refuse to replace foreign snapshot")
		}
	}
	if err := store.PublishStage(stageDir, cacheDir); err != nil {
		return err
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
