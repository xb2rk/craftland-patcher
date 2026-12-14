package loader

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSyncFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func syncFixture(t *testing.T) (src, live string) {
	t.Helper()
	src = t.TempDir()
	live = t.TempDir()
	writeSyncFile(t, filepath.Join(src, "manifest.json"),
		`{"version":1,"stockPackage":"1.19.4689915","modules":[{"id":"warn-off","file":"modules/warn-off.js","contexts":["renderer"]}]}`)
	writeSyncFile(t, filepath.Join(src, "modules", "warn-off.js"), "warn-off-code")
	writeSyncFile(t, filepath.Join(src, "modules", "extra.js"), "orphan-code")
	return src, live
}

func TestSyncDryRunWritesNothing(t *testing.T) {
	src, live := syncFixture(t)
	dest := filepath.Join(t.TempDir(), "patchmods")
	var out bytes.Buffer
	err := SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: dest, LiveInstall: live, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("dry-run must not create dest dir, stat err=%v", err)
	}
	text := out.String()
	if !strings.Contains(text, "DRY-RUN") || !strings.Contains(text, "CREATE") {
		t.Fatalf("plan output missing dry-run/create:\n%s", text)
	}
	if !strings.Contains(text, "NOTE: modules/*.js not listed in manifest") {
		t.Fatalf("orphan note missing:\n%s", text)
	}
}

func TestSyncApplyAndPreserve(t *testing.T) {
	src, live := syncFixture(t)
	dest := filepath.Join(t.TempDir(), "patchmods")
	writeSyncFile(t, filepath.Join(dest, "DISABLE"), "")
	writeSyncFile(t, filepath.Join(dest, "modules", "stale.js"), "stale")
	writeSyncFile(t, filepath.Join(dest, "modules", "warn-off.js"), "old-content")

	var out bytes.Buffer
	err := SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: dest, LiveInstall: live, Apply: true, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "modules", "warn-off.js"))
	if string(got) != "warn-off-code" {
		t.Fatalf("synced content = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "DISABLE")); err != nil {
		t.Fatal("DISABLE must be preserved")
	}
	if data, _ := os.ReadFile(filepath.Join(dest, "modules", "stale.js")); string(data) != "stale" {
		t.Fatal("stale module must be preserved untouched")
	}
	if !strings.Contains(out.String(), "SYNC OK") || !strings.Contains(out.String(), "PRESERVE") {
		t.Fatalf("output missing SYNC OK/PRESERVE:\n%s", out.String())
	}
	// Second run: unchanged actions, still verifies OK.
	out.Reset()
	if err := SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: dest, LiveInstall: live, Apply: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "UNCHANGED") {
		t.Fatalf("second run must report UNCHANGED:\n%s", out.String())
	}
}

func TestSyncLiveGuardAndRefusals(t *testing.T) {
	src, live := syncFixture(t)
	dest := filepath.Join(live, "resources", "_patchmods")
	err := SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: dest, LiveInstall: live, Out: &bytes.Buffer{}})
	if !errors.Is(err, ErrSyncUsage) {
		t.Fatalf("live dest without allow-live must be usage error, got %v", err)
	}
	if err := SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: src, LiveInstall: live, AllowLive: true, Out: &bytes.Buffer{}}); !errors.Is(err, ErrSyncUsage) {
		t.Fatalf("dest==source must be usage error, got %v", err)
	}
	if err := SyncPatchmods(SyncOptions{SourceRoot: src, LiveInstall: live, Out: &bytes.Buffer{}}); !errors.Is(err, ErrSyncUsage) {
		t.Fatalf("missing dest must be usage error, got %v", err)
	}
	// Manifest listing a missing file.
	writeSyncFile(t, filepath.Join(src, "manifest.json"), `{"version":1,"modules":[{"file":"modules/ghost.js"}]}`)
	err = SyncPatchmods(SyncOptions{SourceRoot: src, DestRoot: filepath.Join(t.TempDir(), "p"), LiveInstall: live, Out: &bytes.Buffer{}})
	if !errors.Is(err, ErrSyncUsage) || !strings.Contains(err.Error(), "ghost.js") {
		t.Fatalf("ghost module must error: %v", err)
	}
}
