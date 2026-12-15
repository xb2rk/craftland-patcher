package wrapper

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
			return preflightPrediction{routeRebindHit, "hit:rebind"}
		}
		return preflightPrediction{routeExactHit, "hit:exact"}
	}
	hitReason := "hit:fail"
	if len(decision.Reasons) > 0 {
		hitReason = decision.Reasons[0]
	}
	if why, eligible := mergeEligibility(inv, in, prevDir, hasPrev, bad); eligible {
		return preflightPrediction{routeMerge, "hit-fail:" + hitReason}
	} else {
		return preflightPrediction{routeFull, why}
	}
}
