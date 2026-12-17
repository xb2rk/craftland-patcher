package wrapper

import (
	"archive/zip"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/store"
	"os"
	"path/filepath"
	"strings"
)

// Preflight planner (G6, observational phase): predicts the route the
// executor will take using only facts available before any compiler
// spawn — the evaluated HIT gates, the pinned generation context, and
// merge eligibility. The prediction is logged on shadow-v2 records
// (plannerRoute/plannerReason) but never changes behavior in this
// phase; a later phase may use CERTAIN-class predictions (registration
// remap blocked, prev enum index broken, prev blob missing, prev
// manifest shape) to skip doomed isolated spawns. A prediction must
// never authorize serving: every post-spawn check still runs whenever
// a spawn occurs (see docs/architecture/RC4-GENERIC-COMPILER-DESIGN.md
// §4.2 capability table and §6 planner rules).
type preflightPrediction struct {
	Route  string
	Reason string
	// Late is the predicted post-spawn failure verdict for CERTAIN-class
	// late fallbacks, or "" when no such failure is predictable.
	Late string
	// Changed/Added carry the meta-stripped hash diff predictLateFailure
	// computed, so a suppressed merge emits the same v1 detail keys
	// (changed/added) the real attempt would have.
	Changed, Added []string
	// Trial is the CC12 shadow-only delta/lex probe (cc12trial.go);
	// nil unless FCC_CC12_TRIAL=1. It never affects Route/Late.
	Trial *cc12TrialResult
}

// plannerSuppressEnv gates CERTAIN-class spawn suppression. It is on
// by default since the 2026-12-15 soak simulation (cold/HIT/merge/
// broken-blob runs: predictions matched actual outcomes, including
// the suppressed record carrying the predicted verdict); set
// FCC_PLANNER_SUPPRESS=0 to opt out. A false prediction costs one
// forgone merge attempt and falls back to the same full compile the
// real failure would have reached, so the downside is bounded to
// latency, never correctness.
const plannerSuppressEnv = "FCC_PLANNER_SUPPRESS"

func plannerSuppressed(pred preflightPrediction, envVal string) bool {
	return envVal != "0" && pred.Route == routeMerge && pred.Late != ""
}

func suppressedDetail(pred preflightPrediction) *generation.Detail {
	d := generation.NewDetail()
	d.SetExtra("changed", pred.Changed)
	d.SetExtra("added", pred.Added)
	d.SetExtra("plannerSuppressed", true)
	return d
}

const (
	routeExactHit  = "exact-hit"
	routeRebindHit = "rebind-hit"
	routeMerge     = "merge"
	routeFull      = "full"
)

// classifyPreflight mirrors the executor's routing order in runCanonical:
// HIT gates first (exact vs rebind distinguished by token restore /
// registration suffix remap), then merge eligibility, then full compile.
// mergeEligibility reasons already carry the "merge:" prefix.
func classifyPreflight(inv Invocation, in *GateInput, decision Decision, prevDir string, hasPrev, bad bool) preflightPrediction {
	var pred preflightPrediction
	if decision.Pass {
		_, _, doRemap, _ := in.remapPair()
		if doRemap || in.regTokenRestoreEligible() {
			pred = preflightPrediction{Route: routeRebindHit, Reason: "hit:rebind"}
		} else {
			pred = preflightPrediction{Route: routeExactHit, Reason: "hit:exact"}
		}
	} else {
		hitReason := "hit:fail"
		if len(decision.Reasons) > 0 {
			hitReason = decision.Reasons[0]
		}
		if why, eligible := mergeEligibility(inv, in, prevDir, hasPrev, bad); eligible {
			late, changed, added := predictLateFailure(inv, in, prevDir)
			pred = preflightPrediction{Route: routeMerge, Reason: "hit-fail:" + hitReason, Late: late, Changed: changed, Added: added}
		} else {
			pred = preflightPrediction{Route: routeFull, Reason: why}
		}
	}
	// CC12 shadow trial: observational facts only, attached after
	// the route is fully decided so it cannot influence it.
	if hasPrev && cc12TrialEnabled(os.Getenv(cc12TrialEnv)) {
		pred.Trial = runCC12Trial(inv, in, prevDir)
	}
	return pred
}

// prevBlobPresent answers blob presence for a modified graph without
// expanding a compact snapshot: directory snapshots are searched on
// disk, compact ones via the graphs.zip central directory.
func prevBlobPresent(prevDir, prevCompiled, rel string) bool {
	if generation.FindBlobKind(prevCompiled, rel, false) != "" {
		return true
	}
	z, err := zip.OpenReader(filepath.Join(prevDir, store.BlobArchive))
	if err != nil {
		return false
	}
	defer z.Close()
	for _, f := range z.File {
		ds := generation.BlobSourcePath(f.Name)
		if ds == "./"+rel || ds == rel {
			return true
		}
	}
	return false
}

// predictLateFailure returns the first CERTAIN-class post-spawn failure
// mergeFromIso would hit, in mergeFromIso's own check order, using only
// pre-spawn facts: registration-ID length block, prev-side enum index,
// and prev blob presence for modified graphs. Anything requiring the
// isolated compile output (interface delta, pair conflicts, manifest
// items) is deliberately not predicted in this phase.
func predictLateFailure(inv Invocation, in *GateInput, prevDir string) (string, []string, []string) {
	modified, added, _ := merge.DiffHashes(in.Hashes, loadHashes(prevDir))
	keep := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, rel := range list {
			if !strings.HasSuffix(strings.ToLower(rel), ".meta") {
				out = append(out, rel)
			}
		}
		return out
	}
	modified, added = keep(modified), keep(added)
	resolveEgen, _, _ := compileEgenForMerge(prevDir, inv.Cwd, inv.EgenAbs)
	if _, _, _, blocked := generation.RegistrationRemapPair(filepath.Join(prevDir, editorGenDirName), resolveEgen); blocked {
		return merge.VerdictFallbackRegistrationIDLength, modified, added
	}
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	if _, ok := generation.EnumIndexByName(generation.BuildGenMaps(prevCompiled)); !ok {
		return merge.VerdictFallbackEnumIndex, modified, added
	}
	for _, rel := range modified {
		if strings.HasSuffix(strings.ToLower(rel), ".fcg") && !prevBlobPresent(prevDir, prevCompiled, rel) {
			return merge.VerdictFallbackBlobMissing, modified, added
		}
	}
	return "", modified, added
}
