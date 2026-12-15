package wrapper

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
