package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLockNameForCwdUniquenessAndFormat(t *testing.T) {
	a1 := lockNameForCwd(`C:\Projects\Alpha`)
	a2 := lockNameForCwd(`C:\Projects\Alpha`)
	b := lockNameForCwd(`C:\Projects\Beta`)
	if a1 != a2 {
		t.Fatalf("same cwd must give same lock name: %q vs %q", a1, a2)
	}
	if a1 == b {
		t.Fatalf("different cwds must give different lock names, both %q", a1)
	}
	// Case-different and trailing-separator cwds are different keys
	// (v1 hashes the raw cwd string; callers pass a normalized cwd).
	c := lockNameForCwd(a1)
	_ = c
	if lockNameForCwd(`C:\Projects\Alpha\`) == a1 {
		t.Fatal("trailing separator must be a different lock name (raw-string hash)")
	}
	if !strings.HasSuffix(a1, ".lock") {
		t.Fatalf("lock name %q lacks .lock suffix", a1)
	}
	hexPart := strings.TrimSuffix(a1, ".lock")
	if len(hexPart) != 16 {
		t.Fatalf("lock name hex part = %d chars, want 16 (sha256[:8])", len(hexPart))
	}
	if _, err := hex.DecodeString(hexPart); err != nil {
		t.Fatalf("lock name hex part not hex: %v", err)
	}
	// Known vector: sha256("") =
	// e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855,
	// first 8 bytes hex = e3b0c44298fc1c14.
	if got := lockNameForCwd(""); got != "e3b0c44298fc1c14.lock" {
		t.Fatalf("lockNameForCwd(\"\") = %q, want e3b0c44298fc1c14.lock", got)
	}
}

func TestAcquireReleaseLock(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, lockNameForCwd(`C:\Projects\Alpha`))
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok || lk == nil {
		t.Fatal("first acquire must succeed")
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("lock file should exist while held: %v", err)
	}
	// Contended acquire times out quickly with explicit bounds.
	if _, waited, ok2 := acquireCacheLockTimeout(lockPath, 60*time.Millisecond, time.Minute, 5*time.Millisecond); ok2 {
		t.Fatal("second acquire must fail while held")
	} else if waited < 50*time.Millisecond {
		t.Fatalf("waited = %v, want >= ~timeout", waited)
	}
	lk.Release()
	lk.Release() // idempotent
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("lock file should be removed after Release, stat err = %v", err)
	}
	lk2, _, ok3 := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok3 {
		t.Fatal("acquire after release must succeed")
	}
	lk2.Release()
}

func TestAcquireStaleLockReclaim(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, "stale.lock")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(lockPath, past, past); err != nil {
		t.Fatal(err)
	}
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok {
		t.Fatal("stale lock must be reclaimed")
	}
	lk.Release()
}
