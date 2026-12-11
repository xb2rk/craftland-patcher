package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Per-project cache lock: <cacheRoot>/locks/<lockNameForCwd(cwd)>.
// Same naming and O_EXCL create protocol as v1 (acquireCacheLock).
//
// TODO(skeleton): no heartbeat goroutine (see lockHeartbeatInterval in
// config.go). v1 refreshed the lock mtime every 10s so waiters could
// reclaim an orphaned lock after staleLockAge without ever stealing a
// live holder's lock. Without it, a holder running longer than
// staleLockAge (e.g. a slow full compile) can lose its lock to a
// waiter. Accepted for the skeleton only; port the v1 heartbeat before
// any live serve use.

type cacheLock struct {
	path     string
	once     sync.Once
	released bool
}

// Release removes the lock file. It is idempotent: runCanonical
// releases explicitly before delegating in shadow mode and also defers
// a release as a safety net.
func (l *cacheLock) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		_ = os.Remove(l.path)
		l.released = true
	})
}

// lockNameForCwd is v1's lock file name: hex of the first 8 bytes of
// sha256(cwd), plus ".lock" (16 hex chars + suffix).
func lockNameForCwd(cwd string) string {
	sum := sha256.Sum256([]byte(cwd))
	return hex.EncodeToString(sum[:8]) + ".lock"
}

// acquireCacheLock waits for the per-project lock file, reclaiming it
// when its mtime is older than staleLockAge, giving up after
// lockWaitTimeout. Returns the lock, the waited duration, and success.
func acquireCacheLock(lockPath string) (*cacheLock, time.Duration, bool) {
	return acquireCacheLockTimeout(lockPath, lockWaitTimeout, staleLockAge, lockPollInterval)
}

// acquireCacheLockTimeout is acquireCacheLock with explicit bounds, so
// tests can exercise timeout/stale behaviour without real waits.
func acquireCacheLockTimeout(lockPath string, timeout, staleAge, poll time.Duration) (*cacheLock, time.Duration, bool) {
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o755)
	if poll <= 0 {
		poll = 10 * time.Millisecond
	}
	start := time.Now()
	deadline := start.Add(timeout)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, time.Now().Format(time.RFC3339))
			f.Close()
			return &cacheLock{path: lockPath}, time.Since(start), true
		}
		if staleAge > 0 {
			if info, err2 := os.Stat(lockPath); err2 == nil && time.Since(info.ModTime()) > staleAge {
				_ = os.Remove(lockPath)
				continue
			}
		}
		if !time.Now().Before(deadline) {
			return nil, time.Since(start), false
		}
		time.Sleep(poll)
	}
}
