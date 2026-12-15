package wrapper

import "craftland/internal/store"

// The compact archive backend lives in internal/store (see its package
// doc for the benchmark behind the choice). These aliases keep the
// wrapper call sites unchanged.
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
