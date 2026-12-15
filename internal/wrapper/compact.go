package wrapper

import (
	"os"
	"path/filepath"

	"craftland/internal/store"
)

// The compact archive backend lives in internal/store (see its package
// doc for the benchmark behind the choice). These aliases keep the
// wrapper call sites unchanged; migrateLegacy stays here because it
// orchestrates GateInput-shaped serve state.
func metaKeyOf(dir string) (string, bool) {
	m, ok := loadMeta(dir)
	return m.Key, ok
}

const blobArchive = store.BlobArchive

type copyRemap = store.CopyRemap

func compactSlots(key string) []string { return store.CompactSlots(key) }

func compactPath(root, key string) string {
	return store.CompactPath(root, key, metaKeyOf)
}

func snapshotPath(root, key string) string {
	return store.SnapshotPath(root, key, metaKeyOf)
}

var packCompiled = store.PackCompiled

func unpackCompiled(src, dst string, m Meta, remap *copyRemap) error {
	return store.UnpackCompiled(src, dst, m.ArchiveSHA, m.Key, remap)
}

func expandPrevious(dir string, m Meta) (string, error) {
	return store.ExpandPrevious(dir, m.ArchiveSHA, m.Key)
}

func migrateLegacy(in *GateInput) {
	dst := compactPath(in.CacheRoot, in.Key)
	if dst == in.CacheDir {
		return
	}
	m := in.Meta
	m.fullCompile = m.GraphSeal != ""
	out, e1 := os.ReadFile(filepath.Join(in.CacheDir, snapshotStdoutName))
	errOut, e2 := os.ReadFile(filepath.Join(in.CacheDir, snapshotStderrName))
	hashes := loadHashes(in.CacheDir)
	if e1 != nil || e2 != nil || len(hashes) == 0 {
		return
	}
	_ = storeSnapshotOnce(dst, m, hashes, in.SnapCompiled, in.SnapEgen, out, errOut, loadContractNorm(in.CacheDir))
}
