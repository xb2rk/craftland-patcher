package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// shortenHeartbeatForTest sets lockHeartbeatInterval for the duration
// of one test and restores the production value afterwards. Tests
// using it must not call t.Parallel (the interval is package-global,
// exactly as in v1).
func shortenHeartbeatForTest(t *testing.T, d time.Duration) {
	t.Helper()
	orig := lockHeartbeatInterval
	lockHeartbeatInterval = d
	t.Cleanup(func() { lockHeartbeatInterval = orig })
}

// lockTiming constants must stay byte-identical to v1
// (fccompile-wrapper/config.go v1.0.15): 240s wait, 60s stale age.
func TestLockTimingConstantsMatchV1(t *testing.T) {
	if lockWaitTimeout != 240*time.Second {
		t.Fatalf("lockWaitTimeout = %v, want 240s (v1)", lockWaitTimeout)
	}
	if staleLockAge != 60*time.Second {
		t.Fatalf("staleLockAge = %v, want 60s (v1)", staleLockAge)
	}
	if lockPollInterval != 250*time.Millisecond {
		t.Fatalf("lockPollInterval = %v, want 250ms (v1)", lockPollInterval)
	}
}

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

// Heartbeat: while the lock is held, the goroutine touches the lock
// mtime every lockHeartbeatInterval (shortened here), so the mtime
// keeps advancing back to ~now even after we backdate it.
func TestLockHeartbeatAdvancesMtimeWhileHeld(t *testing.T) {
	shortenHeartbeatForTest(t, 10*time.Millisecond)
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, lockNameForCwd(`C:\Projects\Heartbeat`))
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok || lk == nil {
		t.Fatal("acquire must succeed")
	}
	defer lk.Release()

	// Backdate twice: the ticker must re-touch on both rounds (a
	// repeated ticker, not a one-shot touch at acquire time).
	for round := 0; round < 2; round++ {
		past := time.Now().Add(-10 * time.Second)
		if err := os.Chtimes(lockPath, past, past); err != nil {
			t.Fatalf("round %d: backdate lock: %v", round, err)
		}
		deadline := time.Now().Add(2 * time.Second)
		advanced := false
		for time.Now().Before(deadline) {
			info, err := os.Stat(lockPath)
			if err != nil {
				t.Fatalf("round %d: stat held lock: %v", round, err)
			}
			if info.ModTime().After(past.Add(5 * time.Second)) {
				advanced = true
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !advanced {
			t.Fatalf("round %d: heartbeat did not advance lock mtime within 2s of backdating to %v", round, past)
		}
	}
}

// Release must remove the file and stop the heartbeat goroutine.
// Release waits on the goroutine's done channel, so by the time it
// returns the goroutine is exiting; the NumGoroutine check (with a
// +2 tolerance for unrelated runtime goroutines) is a smoke check
// that no heartbeat goroutine leaks past Release.
func TestLockReleaseStopsHeartbeatAndRemovesFile(t *testing.T) {
	shortenHeartbeatForTest(t, 5*time.Millisecond)
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, lockNameForCwd(`C:\Projects\Release`))

	before := runtime.NumGoroutine()
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok || lk == nil {
		t.Fatal("acquire must succeed")
	}
	// Heartbeat goroutine should be visible while held.
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() < before+1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n < before+1 {
		t.Fatalf("heartbeat goroutine not running while held: NumGoroutine %d -> %d", before, n)
	}

	lk.Release()
	lk.Release() // idempotent in v2 (v1 would panic on double close)

	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("lock file should be removed after Release, stat err = %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		if n := runtime.NumGoroutine(); n <= before+2 {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("heartbeat goroutine leaked after Release: NumGoroutine %d -> %d (tolerance +2)", before, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A second acquire on a held lock must fail after its (short,
// test-supplied) deadline. No package-var timeout seam is needed:
// acquireCacheLockTimeout already takes explicit bounds, and the
// production default (lockWaitTimeout = 240s, via acquireCacheLock)
// is untouched.
func TestSecondAcquireOnHeldLockFailsWithShortDeadline(t *testing.T) {
	shortenHeartbeatForTest(t, 10*time.Millisecond)
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, lockNameForCwd(`C:\Projects\Contended`))
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, staleLockAge, 5*time.Millisecond)
	if !ok || lk == nil {
		t.Fatal("first acquire must succeed")
	}
	defer lk.Release()

	if _, waited, ok2 := acquireCacheLockTimeout(lockPath, 60*time.Millisecond, staleLockAge, 5*time.Millisecond); ok2 {
		t.Fatal("second acquire must fail while the lock is held")
	} else if waited < 50*time.Millisecond {
		t.Fatalf("second acquire waited = %v, want >= ~60ms deadline", waited)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("held lock file should still exist after failed second acquire: %v", err)
	}

	lk.Release()
	lk2, _, ok3 := acquireCacheLockTimeout(lockPath, time.Second, staleLockAge, 5*time.Millisecond)
	if !ok3 {
		t.Fatal("acquire after Release must succeed")
	}
	lk2.Release()
}

// The point of the heartbeat: a live holder held for longer than the
// waiter's stale age must NOT have its lock reclaimed, because the
// mtime keeps being refreshed. (TestAcquireStaleLockReclaim above
// covers the opposite side: an orphaned lock with an old mtime and
// no heartbeat IS reclaimed.)
func TestLiveHeartbeatPreventsStaleReclaim(t *testing.T) {
	shortenHeartbeatForTest(t, 10*time.Millisecond)
	dir := t.TempDir()
	lockPath := filepath.Join(dir, lockDirName, lockNameForCwd(`C:\Projects\LiveHolder`))
	lk, _, ok := acquireCacheLockTimeout(lockPath, time.Second, time.Minute, 5*time.Millisecond)
	if !ok || lk == nil {
		t.Fatal("acquire must succeed")
	}

	// Hold well past the waiter's 80ms stale age. Without the
	// heartbeat the mtime would age out and be reclaimed below.
	time.Sleep(250 * time.Millisecond)

	if _, _, ok2 := acquireCacheLockTimeout(lockPath, 60*time.Millisecond, 80*time.Millisecond, 5*time.Millisecond); ok2 {
		t.Fatal("waiter must not reclaim a live, heartbeating holder's lock")
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("live holder's lock file should still exist: %v", err)
	}

	lk.Release()
	lk2, _, ok3 := acquireCacheLockTimeout(lockPath, time.Second, 80*time.Millisecond, 5*time.Millisecond)
	if !ok3 {
		t.Fatal("acquire after live holder Release must succeed")
	}
	lk2.Release()
}
