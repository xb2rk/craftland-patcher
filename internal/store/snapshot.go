package store

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Snapshot staging and atomic-publish mechanics. Policy — Meta
// sealing and versioning, store eligibility, retry, the foreign-
// snapshot refusal, and prune-by-project scope — stays with the
// wrapper caller; this file knows only paths, bytes, and rename.

// SnapshotOldPrefix is appended to a destination path (followed by a
// UnixNano stamp) to park the previous snapshot during PublishStage.
const SnapshotOldPrefix = ".old-"

// stageDirPattern is the MkdirTemp pattern for snapshot stage dirs,
// created beside the destination so the publish rename stays on one
// volume.
const stageDirPattern = ".s-"

// StageSnapshot creates a unique stage directory beside cacheDir
// (creating the parent with 0o755 when missing) and returns its path.
// The caller owns the stage dir and should remove it on failure paths
// that never reach PublishStage.
func StageSnapshot(cacheDir string) (string, error) {
	parent := filepath.Dir(cacheDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, stageDirPattern)
}

// WriteStageFiles writes each named file's exact bytes into stage
// with 0o644 permissions.
func WriteStageFiles(stage string, files map[string][]byte) error {
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(stage, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// PublishStage swaps a completed stage dir into place at destDir:
// any existing destDir is parked under a ".old-<UnixNano>" name, the
// stage is renamed in, and the parked copy is removed. If the stage
// rename fails, the parked copy is renamed back and the stage is
// removed, leaving the previous destination intact. If parking the
// previous destination fails, the stage is removed and destDir is
// left untouched. On success the stage path no longer exists (it was
// moved); on failure it is removed.
func PublishStage(stage, destDir string) error {
	oldDir := ""
	hasOld := false
	if _, err := os.Stat(destDir); err == nil {
		oldDir = fmt.Sprintf("%s%s%d", destDir, SnapshotOldPrefix, time.Now().UnixNano())
		_ = os.RemoveAll(oldDir)
		if err := os.Rename(destDir, oldDir); err != nil {
			_ = os.RemoveAll(stage)
			return err
		}
		hasOld = true
	}
	if err := os.Rename(stage, destDir); err != nil {
		if hasOld {
			_ = os.Rename(oldDir, destDir)
		}
		_ = os.RemoveAll(stage)
		return err
	}
	if hasOld {
		_ = os.RemoveAll(oldDir)
	}
	return nil
}
