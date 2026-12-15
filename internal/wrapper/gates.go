package wrapper

import (
	"path/filepath"
)

// gates: the HIT gate pipeline as an ordered data table returning
// []GateResult. Order and reason strings are v1's exactly (v1 run()
// HIT switch, main.go hit:* reasons); evaluation stops at the first
// failure, mirroring v1's switch semantics -- only one hit:* reason
// is ever recorded per spawn, later gates depending on earlier state
// (snapshot meta) are not evaluated. Side-effectful HIT steps
// (egen-restore / regtoken-restore / copy / copy-manifest
// verification, v1 reasons hit:egen-restore, hit:copy-failed,
// hit:copy-manifest-load, plus v2-only hit:regtoken-restore-failed)
// run in serveHit (serve.go) after this pure pipeline passes; they
// are not gates here because they cannot be evaluated without
// mutating disk. The reggate is nevertheless restore-aware: a
// token-only mismatch passes provisionally when the preserved
// snapshot copy is eligible for restore (see
// regTokenRestoreEligible), and serveHit performs that restore
// before serving or remapping anything.
//
// Merge-eligibility (M1-M5) lives with merge-serve (merge.go:
// mergeEligibility); merge post-gates are in mergeFromIso.

// GateResult is one gate's outcome. Reason is empty on pass and the
// exact v1 reason string on failure.
type GateResult struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Reason string `json:"reason,omitempty"`
}

// gateDef is one row of a gate pipeline: stable name, exact v1 reason
// on failure, and the check itself.
type gateDef struct {
	Name   string
	Reason string
	Run    func(in *GateInput) bool
}

// hitGateDefs is the HIT pipeline in exact v1 evaluation order
// (design doc P-HIT H1..H9; H10..H12 are serve steps, see serve.go).
var hitGateDefs = []gateDef{
	{"hit.snapshot", "hit:no-snapshot-for-key", func(in *GateInput) bool { return in.MetaOK }},
	{"hit.cwd", "hit:cwd", func(in *GateInput) bool { return in.Meta.Cwd == in.Cwd }},
	// Live symbol bad blocks UNLESS the preserved snapshot copy is
	// restore-eligible (serveHit restores it over the live editorGen
	// before serving, curing a mid-regeneration bad live symbol).
	{"hit.symbol-bad", "hit:symbol-bad", func(in *GateInput) bool {
		return !in.Bad || in.regTokenRestoreEligible()
	}},
	{"hit.compiler-hash", "hit:compiler-hash", func(in *GateInput) bool {
		return compilerHashGateOK(in.Meta, in.CompilerExe)
	}},
	{"hit.reggate", "hit:reggate", func(in *GateInput) bool {
		return in.regGateOKNow()
	}},
	{"hit.regid-length", "hit:regid-length", func(in *GateInput) bool {
		_, _, _, blocked := in.remapPair()
		return !blocked
	}},
	// 1.0.20: bad snapshot always blocks (no allowance); see snapSymbolServeOK.
	{"hit.symbol-bad-snapshot", "hit:symbol-bad-snapshot", func(in *GateInput) bool {
		_, _, doRemap, _ := in.remapPair()
		return snapSymbolServeOK(in.snapBadNow(), in.Meta.SymbolBad, in.Bad, in.sameGenNow(), doRemap)
	}},
	{"hit.egen-fingerprint", "hit:egen-fingerprint", func(in *GateInput) bool {
		if in.sameGenNow() {
			return true
		}
		// A restore-eligible token mismatch is cured by the restore
		// itself: serveHit replaces the whole live editorGen (the
		// .fcc stream files included) with the preserved copy before
		// serving, so a .fcc divergence caused by the same editor
		// regeneration does not block. With a matching token there
		// is no restore and a .fcc mismatch still blocks (v1).
		return in.regTokenRestoreEligible()
	}},
	{"hit.manifest-load", "hit:manifest-load", func(in *GateInput) bool {
		_, err := loadManifest(filepath.Join(in.SnapCompiled, scriptManifestName))
		return err == nil
	}},
}

// runGatePipeline evaluates defs in order, appending one GateResult
// per gate, stopping after (and including) the first failure -- v1
// switch semantics.
func runGatePipeline(defs []gateDef, in *GateInput) []GateResult {
	out := []GateResult{}
	for _, d := range defs {
		if d.Run(in) {
			out = append(out, GateResult{Name: d.Name, Pass: true})
		} else {
			out = append(out, GateResult{Name: d.Name, Pass: false, Reason: d.Reason})
			break
		}
	}
	return out
}

// hitGates evaluates the HIT pipeline against in.
func hitGates(in *GateInput) []GateResult {
	return runGatePipeline(hitGateDefs, in)
}

// allGatesPass reports whether every evaluated gate passed.
func allGatesPass(results []GateResult) bool {
	for _, r := range results {
		if !r.Pass {
			return false
		}
	}
	return true
}

// hitDecisionPass is true only when the full HIT pipeline ran and
// every gate passed.
func hitDecisionPass(results []GateResult) bool {
	return len(results) == len(hitGateDefs) && allGatesPass(results)
}

// gateReasons extracts the failure reasons (v1 gateReasons content).
func gateReasons(results []GateResult) []string {
	var out []string
	for _, r := range results {
		if !r.Pass && r.Reason != "" {
			out = append(out, r.Reason)
		}
	}
	return out
}

// Decision is the pure outcome of gate evaluation: no side effects
// have happened yet when a Decision is produced.
type Decision struct {
	Pass         bool   // HIT gates all passed
	Path         string // "hit" | "full"
	Verdict      string // verdict this decision leads with (HIT or gate-blocked)
	WouldVerdict string // same as Verdict from decideHit; runCanonical refines for no-prev
	Gates        []GateResult
	Reasons      []string
}

// decideHit runs the HIT pipeline and maps it to a Decision. On gate
// failure the skeleton path is "full" (merge is not ported) with the
// gate-blocked family verdict; runCanonical substitutes
// baseline-stored when there is no previous snapshot, mirroring v1's
// final-verdict selection for the full path.
func decideHit(in *GateInput) Decision {
	results := hitGates(in)
	pass := hitDecisionPass(results)
	d := Decision{Pass: pass, Gates: results, Reasons: gateReasons(results)}
	if pass {
		d.Path = "hit"
		d.Verdict = verdictHit
	} else {
		d.Path = "full"
		d.Verdict = verdictGateBlocked
	}
	d.WouldVerdict = d.Verdict
	return d
}

// wouldVerdict predicts the final v1-style verdict of the skeleton
// serve path assuming a successful full compile: HIT when gates
// pass, baseline-stored when no previous snapshot exists, else
// gate-blocked. (Merge PASS is never predicted: not ported.)
func wouldVerdict(gatesPass, hasPrev bool) string {
	if gatesPass {
		return verdictHit
	}
	if !hasPrev {
		return verdictBaselineStored
	}
	return verdictGateBlocked
}
