package release

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFindStockAsar mirrors the Python TestStockAsar cases: missing ->
// nil when allowed, patched live file rejected, pinned backup accepted
// (with a test prefix, since a file matching the production prefix
// cannot be forged).
func TestFindStockAsar(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CRAFTLAND_STUDIO_DIR", tmp)
	t.Setenv("CRAFTLAND_STOCK_ASAR", "")

	got, err := FindStockAsar(true)
	if err != nil || got != "" {
		t.Fatalf("empty studio: got %q err %v, want \"\", nil", got, err)
	}

	res := filepath.Join(tmp, "resources")
	if err := os.MkdirAll(res, 0o755); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(res, "app.asar")
	if err := os.WriteFile(live, []byte("patched"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := FindStockAsar(true); err == nil || !strings.Contains(err.Error(), "original app.asar") {
		t.Fatalf("patched live must be rejected, err=%v", err)
	}

	sum := sha256.Sum256([]byte("original"))
	pin := hex.EncodeToString(sum[:])[:16]
	backup := filepath.Join(res, "app.asar.pre-"+pin[:8])
	if err := os.WriteFile(backup, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = findStockAsarWithPrefix(pin, true)
	if err != nil {
		t.Fatalf("find with test pin: %v", err)
	}
	absBackup, _ := filepath.Abs(backup)
	if got != absBackup {
		t.Fatalf("got %q, want %q", got, absBackup)
	}
	// Env override pointing at the patched live file: that candidate is
	// rejected on hash, and lookup falls through to the pinned backup
	// (mirrors the Python env-pin case).
	t.Setenv("CRAFTLAND_STOCK_ASAR", live)
	got, err = findStockAsarWithPrefix(pin, false)
	if err != nil || got != absBackup {
		t.Fatalf("env patched live must fall through to backup: got %q err %v, want %q", got, err, absBackup)
	}
}
