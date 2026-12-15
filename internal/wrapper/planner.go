package wrapper

import (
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
	// late fallbacks, or "" when no such failure is predictable. It is
	// observational only in this phase (logged, never acted on).
	Late string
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
	if decision.Pass {
		_, _, doRemap, _ := in.remapPair()
		if doRemap || in.regTokenRestoreEligible() {
			return preflightPrediction{Route: routeRebindHit, Reason: "hit:rebind"}
		}
		return preflightPrediction{Route: routeExactHit, Reason: "hit:exact"}
	}
	hitReason := "hit:fail"
	if len(decision.Reasons) > 0 {
		hitReason = decision.Reasons[0]
	}
	if why, eligible := mergeEligibility(inv, in, prevDir, hasPrev, bad); eligible {
		return preflightPrediction{Route: routeMerge, Reason: "hit-fail:" + hitReason, Late: predictLateFailure(inv, in, prevDir)}
	} else {
		return preflightPrediction{Route: routeFull, Reason: why}
	}
}

// predictLateFailure returns the first CERTAIN-class post-spawn failure
// mergeFromIso would hit, in mergeFromIso's own check order, using only
// pre-spawn facts: registration-ID length block, prev-side enum index,
// and prev blob presence for modified graphs. Anything requiring the
// isolated compile output (interface delta, pair conflicts, manifest
// items) is deliberately not predicted in this phase.
func predictLateFailure(inv Invocation, in *GateInput, prevDir string) string {
	resolveEgen, _, _ := compileEgenForMerge(prevDir, inv.Cwd, inv.EgenAbs)
	if _, _, _, blocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), resolveEgen); blocked {
		return verdictFallbackRegistrationIDLength
	}
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	if _, ok := enumIndexByName(genMaps(prevCompiled)); !ok {
		return verdictFallbackEnumIndex
	}
	modified, _, _ := diffHashes(in.Hashes, loadHashes(prevDir))
	for _, rel := range modified {
		if strings.HasSuffix(strings.ToLower(rel), ".meta") {
			continue
		}
		if strings.HasSuffix(strings.ToLower(rel), ".fcg") && findBlobKind(prevCompiled, rel, false) == "" {
			return verdictFallbackBlobMissing
		}
	}
	return ""
}
