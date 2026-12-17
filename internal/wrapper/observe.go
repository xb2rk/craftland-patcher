package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"craftland/internal/strutil"
)

// Observation: debug logging, the v1 shadow-log.jsonl trail (serve mode
// only, unchanged record shape), and the new v2 shadow-v2.jsonl trail.

var debugLog = os.Getenv(envWrapperDebug) != ""

// logf writes a debug line to stderr only when FCC_WRAPPER_DEBUG is set.
func logf(format string, a ...interface{}) {
	if debugLog {
		fmt.Fprintf(os.Stderr, "[fcwrap2] "+format+"\n", a...)
	}
}

// key12 returns the first 12 characters of s (the whole string when
// shorter). v1 slices meta.Key[:12] unguarded; the guard here keeps a
// malformed short key from panicking the wrapper.
func key12(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// round1 rounds f to one decimal for log/detail fields.
func round1(f float64) float64 { return strutil.Round1(f) }

// delegateArgsMaxLen caps the args string recorded on a
// delegate-direct shadow record (v1 main.go delegate path: joined
// args truncated to the first 240 bytes).
const delegateArgsMaxLen = 240

// truncateStr caps s at n bytes for log/detail fields (v1 serve.go
// helper, ported for the delegate-direct args record).
func truncateStr(s string, n int) string { return strutil.TruncateStr(s, n) }

// observer carries the per-spawn timing state that v1 kept in the
// runStartTime/lockWaitMs globals, and appends v1-shaped records to
// shadow-log.jsonl. Fields are exactly v1's: ts, ms (when Start is set),
// lockMs (when HasLockWait), key (callers pass key12 themselves),
// wrapper (auto-filled when absent).
type observer struct {
	CacheRoot   string
	Start       time.Time
	LockWaitMs  int64
	HasLockWait bool
}

// Emit appends one JSON record {verdict, ...fields} to shadow-log.jsonl.
// Errors are swallowed: logging must never break a compile.
func (o observer) Emit(verdict string, fields map[string]any) {
	rec := map[string]any{}
	for k, v := range fields {
		rec[k] = v
	}
	rec["verdict"] = verdict
	if _, ok := rec["wrapper"]; !ok {
		rec["wrapper"] = WrapperVersion
	}
	rec["ts"] = time.Now().Format("15:04:05")
	if !o.Start.IsZero() {
		rec["ms"] = time.Since(o.Start).Milliseconds()
		if o.HasLockWait {
			rec["lockMs"] = o.LockWaitMs
		}
	}
	_ = o.CacheRoot
	if o.CacheRoot == "" {
		return
	}
	_ = appendJSONLine(filepath.Join(o.CacheRoot, shadowLogName), rec)
}

// shadowLogMaxBytes bounds each shadow log file. At the cap the file
// is rotated to "<path>.1" (previous backup replaced) before the next
// append. It is a var so tests can shrink it.
var shadowLogMaxBytes int64 = 4 << 20

func appendJSONLine(path string, rec any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Size() >= shadowLogMaxBytes {
		// Best-effort rotation: concurrent spawns are serialized by
		// the editor's spawn rhythm and (for canonical spawns) the
		// cache lock; a lost race here at worst drops the rename and
		// appends to the oversized file, never blocks the compile.
		_ = os.Remove(path + ".1")
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

// ShadowV2Record is one line of shadow-v2.jsonl: the verdict v2 WOULD
// take (shadow mode) or DID take (serve mode), the gate trace, and the
// phased timings hashMs/lockMs/gateMs/serveMs. Exit is -1 when the v2
// decision does not determine an exit code (shadow mode delegates
// execution elsewhere; pre-gate terminal verdicts likewise).
type ShadowV2Record struct {
	CompilerCalls int32        `json:"compilerCalls"`
	BuildKind     string       `json:"buildKind,omitempty"`
	TS            string       `json:"ts"`
	Key           string       `json:"key,omitempty"`
	Key12         string       `json:"key12,omitempty"`
	Wrapper       string       `json:"wrapper"`
	WrapperV2     string       `json:"wrapperV2,omitempty"`
	Mode          string       `json:"mode"` // "shadow" | "serve"
	Verdict       string       `json:"verdict"`
	WouldVerdict  string       `json:"wouldVerdict,omitempty"`
	Path          string       `json:"path,omitempty"` // "hit" | "full" | "pre-gate"
	Exit          int          `json:"exit"`
	HashMs        int64        `json:"hashMs"`
	LockMs        int64        `json:"lockMs"`
	GateMs        int64        `json:"gateMs"`
	ServeMs       int64        `json:"serveMs"`
	Reasons       []string     `json:"reasons,omitempty"`
	Gates         []GateResult `json:"gates,omitempty"`
	Args          string       `json:"args,omitempty"` // delegate-direct only: joined args, truncated to 240 bytes (v1)
	// RegTokenRestored is true only on an actual serve-mode HIT whose
	// preserved editorGen was restored over the live one because of a
	// generation-token mismatch (omitted otherwise; shadow mode never
	// restores, so it never sets this).
	RegTokenRestored bool `json:"regTokenRestored,omitempty"`
	// PlannerRoute/PlannerReason carry the observational preflight
	// prediction (planner.go); empty on paths computed before the
	// gate phase (delegate-direct, release-direct, profile-passthrough).
	PlannerRoute  string `json:"plannerRoute,omitempty"`
	PlannerReason string `json:"plannerReason,omitempty"`
	// PlannerLate is the CERTAIN-class late-failure prediction (planner.go).
	PlannerLate string `json:"plannerLate,omitempty"`
	// CC12 trial fields (cc12trial.go): present only when
	// FCC_CC12_TRIAL=1 ran for this spawn. All omitempty.
	PlannerDeltaKind     string `json:"plannerDeltaKind,omitempty"`
	PlannerDeltaModified int    `json:"plannerDeltaModified,omitempty"`
	PlannerDeltaAdded    int    `json:"plannerDeltaAdded,omitempty"`
	PlannerDeltaDeleted  int    `json:"plannerDeltaDeleted,omitempty"`
	PlannerDeltaMeta     int    `json:"plannerDeltaMeta,omitempty"`
	PlannerDeltaFCG      int    `json:"plannerDeltaFCG,omitempty"`
	PlannerDeltaOther    int    `json:"plannerDeltaOther,omitempty"`
	PlannerLexFiles      int    `json:"plannerLexFiles,omitempty"`
	PlannerLexErrs       int    `json:"plannerLexErrs,omitempty"`
	PlannerLexWorkers    int    `json:"plannerLexWorkers,omitempty"`
	PlannerLexMs         int64  `json:"plannerLexMs,omitempty"`
	PlannerLexMsSeq      int64  `json:"plannerLexMsSeq,omitempty"`
	PlannerLexMatch      string `json:"plannerLexMatch,omitempty"` // "match" | "MISMATCH"
	PlannerLexTrunc      bool   `json:"plannerLexTrunc,omitempty"`
}

// appendShadowV2 fills default fields (ts, wrapper, key12) and appends
// one JSON line to <cacheRoot>/shadow-v2.jsonl.
func appendShadowV2(cacheRoot string, rec ShadowV2Record) error {
	if rec.TS == "" {
		rec.TS = time.Now().Format(time.RFC3339)
	}
	if rec.Wrapper == "" {
		rec.Wrapper = WrapperVersion
	}
	if rec.WrapperV2 == "" {
		rec.WrapperV2 = WrapperVersion
	}
	if rec.Key12 == "" {
		rec.Key12 = key12(rec.Key)
	}
	if rec.WouldVerdict == "" {
		rec.WouldVerdict = rec.Verdict
	}
	return appendJSONLine(filepath.Join(cacheRoot, shadowV2LogName), rec)
}

// logShadowV2 appends a shadow-v2 record, swallowing errors: shadow
// bookkeeping must never break or delay the delegate path beyond the
// write itself.
func logShadowV2(cacheRoot string, rec ShadowV2Record) {
	rec.CompilerCalls = launches.Load()
	rec.BuildKind = os.Getenv("FCC_BUILD_KIND")
	_ = appendShadowV2(cacheRoot, rec)
}
