package wrapper

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Per-project cache lock: <cacheRoot>/locks/<lockNameForCwd(cwd)>.
// Same naming and O_EXCL create protocol as v1 (acquireCacheLock).
//
// cacheLock is a heartbeat-refreshed file lock (v1 parity): the holder
// touches the lock mtime every lockHeartbeatInterval from a goroutine
// so waiters can distinguish a live holder from an orphaned lock
// (holder killed without cleanup) within staleLockAge, and never
// reclaim a live holder's lock however long the compile runs.

type cacheLock struct {
	path     string
	once     sync.Once
	released bool
	stop     chan struct{}
	done     chan struct{}
}

// Release stops the heartbeat goroutine (closing stop and waiting for
// done), then removes the lock file. It is idempotent: runCanonical
// releases explicitly before delegating in shadow mode and also defers
// a release as a safety net. (v1's Release is not idempotent; v2 keeps
// its sync.Once guard so the double-release paths above cannot panic
// on a second close of stop.)
func (l *cacheLock) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		if l.stop != nil {
			close(l.stop)
		}
		if l.done != nil {
			<-l.done
		}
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
// when no heartbeat has touched it for staleLockAge, giving up after
// lockWaitTimeout. Returns the lock, the waited duration, and success.
func acquireCacheLock(lockPath string) (*cacheLock, time.Duration, bool) {
	return acquireCacheLockTimeout(lockPath, lockWaitTimeout, staleLockAge, lockPollInterval)
}

// acquireCacheLockTimeout is acquireCacheLock with explicit bounds, so
// tests can exercise timeout/stale behaviour without real waits.
func acquireCacheLockTimeout(lockPath string, timeout, staleAge, poll time.Duration) (*cacheLock, time.Duration, bool) {
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o755)
	if poll <= 0 {
		poll = lockAcquireDefaultPoll
	}
	start := time.Now()
	deadline := start.Add(timeout)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, time.Now().Format(time.RFC3339))
			f.Close()
			lk := &cacheLock{path: lockPath, stop: make(chan struct{}), done: make(chan struct{})}
			// Capture the interval here (not inside the goroutine) so a
			// test shortening lockHeartbeatInterval and restoring it
			// right after acquire races with nothing and the running
			// heartbeat keeps the interval it was started with. v1
			// reads the var inside the goroutine; production behaviour
			// (10s ticker) is identical either way.
			interval := lockHeartbeatInterval
			if interval <= 0 {
				// v1 would panic in time.NewTicker; fall back to the
				// production default instead of crashing the holder.
				interval = 10 * time.Second
			}
			go func() {
				defer close(lk.done)
				ticker := time.NewTicker(interval)
				defer ticker.Stop()
				for {
					select {
					case <-lk.stop:
						return
					case now := <-ticker.C:
						_ = os.Chtimes(lk.path, now, now)
					}
				}
			}()
			return lk, time.Since(start), true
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

// Only cold Editor/Preview compiles compete. Prefer a short wait for a
// finishing sibling over blocking interactive Run behind an entire build.
func fullSlot(root, kind string) (*cacheLock, time.Duration, bool) {
	if (kind != "preview" && kind != "editor") || os.Getenv("FCC_FULL_COORDINATION") == "0" {
		return nil, 0, false
	}
	path := filepath.Join(root, lockDirName, "full-compiler.slot")
	budget := time.Second
	if kind == "editor" {
		budget = 8 * time.Second
	}
	if b, err := os.ReadFile(path); err == nil {
		if started, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b))); err == nil && time.Since(started) > 20*time.Second {
			budget = 10 * time.Second
		}
	}
	lk, wait, ok := acquireCacheLockTimeout(path, budget, staleLockAge, 100*time.Millisecond)
	return lk, wait, !ok
}
