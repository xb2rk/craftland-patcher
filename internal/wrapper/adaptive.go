package wrapper

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Production invokes one wrapper process per request. Include parallel
// workers and stream retries in the count, excluding failed starts.
var launches atomic.Int32

func runCompiler(cmd *exec.Cmd) error {
	err := cmd.Run()
	if cmd.Process != nil {
		launches.Add(1)
	}
	return err
}

func bypassCache(kind string, flags map[string]bool) bool {
	if flags["-c"] {
		return true
	}
	switch kind {
	case "preview", "editor", "":
		return false
	}
	return true
}

// Per-project bounded EWMA. Advice may only skip work in favor of full.
// Never a source of candidate bytes or a reason to accept a merge.
type sample struct {
	Attempts, Failures int
	MeanMS             int64
	Until              int64
}
type adaptiveHistory struct {
	FullMS  int64
	Buckets map[string]sample
}

func bucket(n int, added bool) string {
	k := "small"
	if n >= 128 {
		k = "large"
	} else if n >= 32 {
		k = "medium"
	}
	if added {
		k += "-add"
	}
	return k
}
func historyPath(root, cwd string) string {
	return filepath.Join(root, "adaptive-"+lockNameForCwd(cwd)+".json")
}
func history(root, cwd string) adaptiveHistory {
	var h adaptiveHistory
	data, err := os.ReadFile(historyPath(root, cwd))
	if err != nil || len(data) > 8192 || json.Unmarshal(data, &h) != nil || h.Buckets == nil || len(h.Buckets) > 6 {
		return adaptiveHistory{Buckets: map[string]sample{}}
	}
	return h
}
func avg(old, ms int64) int64 {
	if old <= 0 {
		return ms
	}
	return (3*old + ms) / 4
}
func (h adaptiveHistory) avoid(k string, now int64) bool {
	s := h.Buckets[k]
	return s.Until > now && s.Until <= now+600
}
func (h *adaptiveHistory) observe(k string, ms int64, failed bool, now int64) {
	if k == "" {
		h.FullMS = avg(h.FullMS, ms)
		return
	}
	s := h.Buckets[k]
	if s.Until > 0 && s.Until <= now {
		s = sample{}
	}
	s.Attempts++
	s.MeanMS = avg(s.MeanMS, ms)
	if failed {
		s.Failures++
	}
	if s.Attempts >= 2 && (s.Failures == s.Attempts || h.FullMS > 0 && s.MeanMS+h.FullMS*int64(s.Failures)/int64(s.Attempts) >= h.FullMS) {
		s.Until = now + 600
	}
	if s.Attempts >= 12 && s.Until == 0 {
		s = sample{}
	}
	h.Buckets[k] = s
}
func recordCost(root, cwd, k string, start time.Time, failed bool) {
	if os.Getenv("FCC_ADAPTIVE") == "0" {
		return
	}
	h := history(root, cwd)
	h.observe(k, time.Since(start).Milliseconds(), failed, time.Now().Unix())
	if b, err := json.Marshal(h); err == nil {
		_ = os.WriteFile(historyPath(root, cwd), b, 0600)
	}
}
