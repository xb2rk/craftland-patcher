// adaptive: per-project EWMA cost history for merge attempts. Advice
// may only skip merge work in favour of a full compile; it is never a
// source of candidate bytes or a reason to accept a merge. Compiler
// launch counting and the cache-bypass predicate live in runner.go
// and entry.go respectively (their only consumers' neighbourhoods).
package merge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"craftland/internal/pathutil"
	"craftland/internal/runtimecfg"
)

// Per-project bounded EWMA. Advice may only skip work in favor of full.
// Never a source of candidate bytes or a reason to accept a merge.
type Sample struct {
	Attempts, Failures int
	MeanMS             int64
	Until              int64
}
type AdaptiveHistory struct {
	FullMS  int64
	Buckets map[string]Sample
}

// Bucket classifies a merge attempt by changed-graph count (and a
// whether new graphs were added) for the adaptive history key.
func Bucket(n int, added bool) string {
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

// historyPath is the per-project adaptive history JSON path.
func historyPath(root, cwd string) string {
	return filepath.Join(root, "adaptive-"+pathutil.LockNameForCwd(cwd)+".json")
}

// history loads the bounded adaptive history for a project; any
// doubt (missing, oversized, corrupt, too many buckets) yields a
// fresh empty history.
func history(root, cwd string) AdaptiveHistory {
	var h AdaptiveHistory
	data, err := os.ReadFile(historyPath(root, cwd))
	if err != nil || len(data) > 8192 || json.Unmarshal(data, &h) != nil || h.Buckets == nil || len(h.Buckets) > 6 {
		return AdaptiveHistory{Buckets: map[string]Sample{}}
	}
	return h
}

// avg is the EWMA update (3:1 old:new) for timing samples.
func avg(old, ms int64) int64 {
	if old <= 0 {
		return ms
	}
	return (3*old + ms) / 4
}

// avoid reports whether Bucket k is currently inside its
// learned avoid window (advice only: skip to a full compile).
func (h AdaptiveHistory) Avoid(k string, now int64) bool {
	s := h.Buckets[k]
	return s.Until > now && s.Until <= now+600
}

// observe folds one attempt outcome into the history and arms the
// avoid window when failures dominate or the Bucket costs more
// than a full compile.
func (h *AdaptiveHistory) Observe(k string, ms int64, failed bool, now int64) {
	if k == "" {
		h.FullMS = avg(h.FullMS, ms)
		return
	}
	s := h.Buckets[k]
	if s.Until > 0 && s.Until <= now {
		s = Sample{}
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
		s = Sample{}
	}
	h.Buckets[k] = s
}

// RecordCost persists one attempt outcome unless FCC_ADAPTIVE=0.
func RecordCost(root, cwd, k string, start time.Time, failed bool) {
	if !runtimecfg.AdaptiveEnabled() {
		return
	}
	h := history(root, cwd)
	h.Observe(k, time.Since(start).Milliseconds(), failed, time.Now().Unix())
	if b, err := json.Marshal(h); err == nil {
		_ = os.WriteFile(historyPath(root, cwd), b, 0600)
	}
}
