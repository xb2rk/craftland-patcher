package wrapper

import "craftland/internal/store"

// Snapshot path adapters. The compact archive backend (paths, zip
// pack/unpack, tree copy) lives in internal/store; these thin wrappers
// bind the wrapper's Meta/loadMeta policy into store's key callback
// and Meta-shaped parameters. Everything else store-shaped is called
// as store.<Name> directly at the call sites.

func metaKeyOf(dir string) (string, bool) {
	m, ok := loadMeta(dir)
	return m.Key, ok
}

func compactPath(root, key string) string {
	return store.CompactPath(root, key, metaKeyOf)
}

func snapshotPath(root, key string) string {
	return store.SnapshotPath(root, key, metaKeyOf)
}

func unpackCompiled(src, dst string, m Meta, remap *store.CopyRemap) error {
	return store.UnpackCompiled(src, dst, m.ArchiveSHA, m.Key, remap)
}

func expandPrevious(dir string, m Meta) (string, error) {
	return store.ExpandPrevious(dir, m.ArchiveSHA, m.Key)
}
