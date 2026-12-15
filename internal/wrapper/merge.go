package wrapper

import (
	"path/filepath"

	"craftland/internal/generation"
)

// merge: remaining wrapper-side merge-gate helper - mergeEligibility (the v1 run()
// Contract-normalization/diff helpers live in internal/merge
// (merge.go there); wrapper callers use the mergealias.go aliases.
// MERGE-eligibility switch, design 2.2 M1-M5). Ported from
// wrapper/serve.go + main.go (v1); bodies v1-verbatim.

// ---------- merge eligibility (v1 run() switch, pure) ----------

// mergeEligibility evaluates the v1 MERGE-eligibility switch (design
// 2.2 M1-M5) in order. On failure it returns the exact v1 reason
// (merge:*) and ok=false; ok=true means tryMergeServe may run.
func mergeEligibility(inv Invocation, in *GateInput, prevDir string, hasPrev, bad bool) (string, bool) {
	if hasPrev {
		if prev, ok := loadMeta(prevDir); ok && prev.GraphSeal != "" {
			return "merge:graph-only", false
		}
	}
	switch {
	case !hasPrev:
		return "merge:no-prev", false
	case symbolBad(filepath.Join(prevDir, generation.EditorGenDirName)):
		return "merge:symbol-bad-prev", false
	default:
		// Snapshot-generation path: when the preserved editorGen
		// passes regInputOK and the live generation is the same
		// registrations (stable equal, or core-equal while
		// live-bad), the isolated compile runs against the
		// preserved copy (see compileEgenForMerge) — live token
		// drift, .fcc-stream regeneration and live badness no
		// longer block merge. This is the live-editor norm: the
		// editor regenerates editorGen before most spawns.
		if _, snapChosen, _ := compileEgenForMerge(prevDir, inv.Cwd, inv.EgenAbs); snapChosen {
			return "", true
		}
		if bad {
			return "merge:symbol-bad-current", false
		}
		fp := generation.EgenFingerprint(filepath.Join(prevDir, generation.EditorGenDirName))
		if fp == "" || fp != in.currentEgenFP() {
			return "merge:egen-fingerprint", false
		}
		if !regInputOK(prevDir, inv.Cwd, inv.EgenAbs) {
			return "merge:reggate", false
		}
	}
	return "", true
}
