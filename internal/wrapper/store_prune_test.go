package wrapper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Tests for the scoped post-store prune (pruneSnapshots): newest N per
// project kept, other projects untouched, just-stored dir never pruned,
// and only the just-stored key's stage/old leftovers removed.

func writeFakeSnapshot(t *testing.T, root, name, cwd, timeStr string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(Meta{Key: name, Cwd: cwd, Time: timeStr})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, snapshotMetaName), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestPruneSnapshotsKeepsNewestPerProject(t *testing.T) {
	root := t.TempDir()
	proj := "C:\\proj"
	other := "C:\\other"
	// Five snapshots for proj, times ascending; keep=3.
	for i, ts := range []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05"} {
		writeFakeSnapshot(t, root, "snap"+string(rune('a'+i)), proj, ts)
	}
	writeFakeSnapshot(t, root, "other1", other, "2025-01-01")
	justStored := writeFakeSnapshot(t, root, "just", proj, "2026-02-01")
	// Leftovers: just-stored key's stage/old (must go), another key's
	// stage (must stay — could be in-flight).
	if err := os.MkdirAll(filepath.Join(root, "just.stage-1-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "just.old-123"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "snape.stage-9-9"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A dir without meta.json must never be pruned as a snapshot.
	if err := os.MkdirAll(filepath.Join(root, "nometa"), 0o755); err != nil {
		t.Fatal(err)
	}

	pruneSnapshots(root, proj, justStored, 3)

	// Newest three for proj: just (02-01), snape (01-05), snapd (01-04).
	for _, name := range []string{"just", "snape", "snapd"} {
		if !exists(filepath.Join(root, name)) {
			t.Errorf("%s should be kept", name)
		}
	}
	for _, name := range []string{"snapc", "snapb", "snapa", "just.stage-1-2", "just.old-123"} {
		if exists(filepath.Join(root, name)) {
			t.Errorf("%s should have been pruned", name)
		}
	}
	if !exists(filepath.Join(root, "other1")) {
		t.Error("other project's snapshot must be untouched")
	}
	if !exists(filepath.Join(root, "snape.stage-9-9")) {
		t.Error("another key's in-flight stage dir must be untouched")
	}
	if !exists(filepath.Join(root, "nometa")) {
		t.Error("dir without meta.json must be untouched")
	}
}

func TestPruneSnapshotsNeverRemovesJustStoredOldest(t *testing.T) {
	root := t.TempDir()
	proj := "C:\\proj"
	justStored := writeFakeSnapshot(t, root, "just", proj, "2020-01-01") // oldest of all
	writeFakeSnapshot(t, root, "new1", proj, "2026-01-01")
	writeFakeSnapshot(t, root, "new2", proj, "2026-01-02")
	writeFakeSnapshot(t, root, "new3", proj, "2026-01-03")
	pruneSnapshots(root, proj, justStored, 3)
	if !exists(justStored) {
		t.Error("just-stored snapshot must survive pruning even when oldest")
	}
	// The three newest (new1..new3) fill the keep budget; the excluded
	// just-stored dir survives in addition to them.
	for _, name := range []string{"new1", "new2", "new3"} {
		if !exists(filepath.Join(root, name)) {
			t.Errorf("%s is within the newest-3 budget; should be kept", name)
		}
	}
}
