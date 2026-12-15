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
	// late fallbacks, or "" when no such failure is predictable.
	Late string
	// Changed/Added carry the meta-stripped hash diff predictLateFailure
	// computed, so a suppressed merge emits the same v1 detail keys
	// (changed/added) the real attempt would have.
	Changed, Added []string
}

// plannerSuppressEnv gates CERTAIN-class spawn suppression. It stays
// off until live soak data shows plannerLate predictions matching real
// late verdicts; when on, a suppressed merge falls through to the same
// full compile the real failure would have reached, with the predicted
// verdict recorded instead of a fresh merge failure.
const plannerSuppressEnv = "FCC_PLANNER_SUPPRESS"

func plannerSuppressed(pred preflightPrediction, envVal string) bool {
	return envVal == "1" && pred.Route == routeMerge && pred.Late != ""
}

func suppressedDetail(pred preflightPrediction) map[string]any {
	return map[string]any{
		"changed":           pred.Changed,
		"added":             pred.Added,
		"plannerSuppressed": true,
	}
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
		late, changed, added := predictLateFailure(inv, in, prevDir)
		return preflightPrediction{Route: routeMerge, Reason: "hit-fail:" + hitReason, Late: late, Changed: changed, Added: added}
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
func predictLateFailure(inv Invocation, in *GateInput, prevDir string) (string, []string, []string) {
	modified, added, _ := diffHashes(in.Hashes, loadHashes(prevDir))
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
	if _, _, _, blocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), resolveEgen); blocked {
		return verdictFallbackRegistrationIDLength, modified, added
	}
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	if _, ok := enumIndexByName(genMaps(prevCompiled)); !ok {
		return verdictFallbackEnumIndex, modified, added
	}
	for _, rel := range modified {
		if strings.HasSuffix(strings.ToLower(rel), ".fcg") && findBlobKind(prevCompiled, rel, false) == "" {
			return verdictFallbackBlobMissing, modified, added
		}
	}
	return "", modified, added
}
