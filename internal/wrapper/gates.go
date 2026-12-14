package wrapper

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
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

// GateInput carries everything HIT gates need, memoized once per
// spawn (regFingerprint / egenFingerprint / remap pair / snapBad are
// computed at most once across gates, live and shadow alike).
type GateInput struct {
	Cwd            string
	CacheRoot      string
	CacheDir       string // <CacheRoot>/<key>
	Key            string
	RealExe        string
	CompilerExe    string
	EgenAbs        string
	OutAbs         string
	SnapEgen       string // <CacheDir>/editorGen
	SnapCompiled   string // <CacheDir>/compiled
	Hashes         map[string]string
	HashesComplete bool

	Meta   Meta
	MetaOK bool
	Bad    bool // current symbol bad, after the entry symbol-wait

	// Memoized derivations (zero value = not computed yet).
	regHashCurrent string
	egenFPCurrent  string
	egenFPComputed bool
	symStable      string
	symToken       string
	symPartsDone   bool
	snapStable     string
	snapToken      string
	snapPartsDone  bool
	snapBad        bool
	snapBadDone    bool
	sameGen        bool
	sameGenDone    bool
	oldID          string
	newID          string
	doRemap        bool
	remapBlocked   bool
	remapDone      bool
}

func (in *GateInput) regHash() string {
	if in.regHashCurrent == "" {
		in.regHashCurrent = regFingerprint(in.Cwd, in.EgenAbs)
	}
	return in.regHashCurrent
}

func (in *GateInput) symbolPartsNow() (string, string) {
	if !in.symPartsDone {
		in.symStable, in.symToken = symbolPartsOfEgen(in.EgenAbs)
		in.symPartsDone = true
	}
	return in.symStable, in.symToken
}

func (in *GateInput) snapSymbolPartsNow() (string, string) {
	if !in.snapPartsDone {
		in.snapStable, in.snapToken = symbolPartsOfEgen(in.SnapEgen)
		in.snapPartsDone = true
	}
	return in.snapStable, in.snapToken
}

// regTokenRestoreEligible reports whether a generation-token mismatch
// may be cured on the HIT path by restoring the snapshot's preserved
// editorGen over the live one before serving (REA section 5 serve
// invariant: compiled output is served only with the preserved symbol
// copy from its compile generation). All of these must hold:
//
//   - the snapshot was stored from a good symbol (Meta.SymbolBad is
//     false; a snapshot stored bad is never restored-and-served);
//   - a stored generation token and a parseable live symbol exist;
//   - the live token actually differs from the stored token (an
//     already-matching token needs no restore);
//   - the preserved snapshot symbol is parseable, its token equals
//     the stored token (it is the copy the meta describes), and its
//     stable hash equals the live stable hash (only the volatile
//     generation moved; a stable difference is a hard mismatch).
//
// Path-set equality is NOT checked here: it is the RegHash half of
// regGateOKNow. The preserved copy's actual badness (symbolBad) is
// also not checked here on purpose: when a bad preserved copy still
// matches on stable/token it is blocked later by
// hit:symbol-bad-snapshot (and serveHit's defense-in-depth check
// always blocks it with that reason); bad forms that move
// stable/token (e.g. emptied ERes Items) already fail eligibility
// above and block at hit:reggate. This predicate is pure: it reads
// files but never mutates the live editorGen, so shadow mode can
// evaluate it.
func (in *GateInput) regTokenRestoreEligible() bool {
	if in.Meta.SymbolBad || in.Meta.GenerationToken == "" {
		return false
	}
	liveStable, liveToken := in.symbolPartsNow()
	if !symbolPartsParseable(liveStable, liveToken) {
		return false
	}
	// Note: a matching live token used to short-circuit false here
	// ("no restore needed"). The cure path below also covers the
	// token-equal-but-live-bad case, so token equality alone no
	// longer decides; non-bad token-equal still returns false at
	// the end because the cure branch requires in.Bad.
	snapStable, snapToken := in.snapSymbolPartsNow()
	if !symbolPartsParseable(snapStable, snapToken) {
		return false
	}
	if snapToken != in.Meta.GenerationToken {
		return false
	}
	if liveToken != in.Meta.GenerationToken && snapStable == liveStable {
		return true
	}
	// Cure path: the live symbol is currently bad (mid-regeneration:
	// parseable JSON with not-yet-written ERes values) but its core
	// identity — everything except ERes Values — matches the
	// snapshot generation. Restoring the preserved copy repairs it
	// before serving (serveHit restores first), so the pair is
	// consistent. Requires the live file itself to verify bad, not
	// just the in.Bad flag, so synthetic flag-only states stay blocked.
	if in.Bad && symbolBad(in.EgenAbs) {
		liveCore, lok := symbolCoreOfEgen(in.EgenAbs)
		snapCore, sok := symbolCoreOfEgen(in.SnapEgen)
		return lok && sok && liveCore == snapCore
	}
	return false
}

// regGateOKNow is the hit.reggate predicate (REA two-part guard,
// docs/audits/regid-permutation.md section 5): it passes iff the
// registrable path-set AND the stable symbol hash both match
// (encoded in Meta.RegHash vs the current regFingerprint) AND either
// the current symbol's generation token equals the token stored in
// the snapshot meta at store time, or the mismatch is token-only and
// the preserved snapshot copy is eligible for restore
// (regTokenRestoreEligible: good stored symbol, preserved token ==
// stored token, preserved stable == live stable). In the latter case
// this gate passes provisionally and serveHit restores the whole
// preserved editorGen over the live one BEFORE serving compiled
// blobs or applying any suffix remap, so the output is paired with
// the symbol generation it was compiled from, never the live
// regenerated one; a restore failure there fails the serve with
// hit:regtoken-restore-failed. An empty stored token (a snapshot
// predating Meta.GenerationToken), an unparseable current symbol, a
// RegHash mismatch (path-set or stable change), or a bad stored
// snapshot (Meta.SymbolBad) never passes. This HIT predicate is
// deliberately broader than regInputOK/regInputOKMeta: those back
// the merge pre-gates, which compile against the LIVE generation and
// therefore still require an exact live-token match.
func (in *GateInput) regGateOKNow() bool {
	if in.Meta.RegHash == "" || in.Meta.GenerationToken == "" {
		return false
	}
	stable, token := in.symbolPartsNow()
	if !symbolPartsParseable(stable, token) {
		return false
	}
	if in.Meta.RegHash != in.regHash() {
		// Live-bad cure: a mid-regeneration symbol hashes differently
		// only through not-yet-written ERes values; eligibility has
		// already established core identity with the snapshot.
		return in.Bad && in.regTokenRestoreEligible()
	}
	if token == in.Meta.GenerationToken {
		return true
	}
	return in.regTokenRestoreEligible()
}

func (in *GateInput) currentEgenFP() string {
	if !in.egenFPComputed {
		in.egenFPCurrent = egenFingerprint(in.EgenAbs)
		in.egenFPComputed = true
	}
	return in.egenFPCurrent
}

func (in *GateInput) snapBadNow() bool {
	if !in.snapBadDone {
		in.snapBad = symbolBad(in.SnapEgen)
		in.snapBadDone = true
	}
	return in.snapBad
}

func (in *GateInput) sameGenNow() bool {
	if !in.sameGenDone {
		in.sameGen = egenFingerprint(in.SnapEgen) == in.currentEgenFP()
		in.sameGenDone = true
	}
	return in.sameGen
}

func (in *GateInput) remapPair() (string, string, bool, bool) {
	if !in.remapDone {
		in.oldID, in.newID, in.doRemap, in.remapBlocked = registrationRemapPair(in.SnapEgen, in.EgenAbs)
		in.remapDone = true
	}
	return in.oldID, in.newID, in.doRemap, in.remapBlocked
}

// buildGateInput loads the snapshot meta for inv's key and pre-fills
// paths. bad is the post-entry-wait symbol state computed by the caller.
func buildGateInput(inv Invocation, key string, hashes map[string]string, hashesComplete, bad bool) *GateInput {
	cacheDir := filepath.Join(inv.CacheRoot, key)
	meta, ok := loadMeta(cacheDir)
	return &GateInput{
		Cwd:            inv.Cwd,
		CacheRoot:      inv.CacheRoot,
		CacheDir:       cacheDir,
		Key:            key,
		RealExe:        inv.RealExe,
		CompilerExe:    inv.CompilerExe,
		EgenAbs:        inv.EgenAbs,
		OutAbs:         inv.OutAbs,
		SnapEgen:       filepath.Join(cacheDir, editorGenDirName),
		SnapCompiled:   filepath.Join(cacheDir, compiledDirName),
		Hashes:         hashes,
		HashesComplete: hashesComplete,
		Meta:           meta,
		MetaOK:         ok,
		Bad:            bad,
	}
}

// compilerHashGateOK reports whether meta was stored against the exact
// real compiler binary currently on disk. An empty CompilerHash (a
// snapshot predating this field) or an unreadable current binary hash
// never passes: the wrapper then falls back to a full compile, which
// re-establishes the hash. Gate name: compilerHash ("hit.compiler-hash").
func compilerHashGateOK(meta Meta, realExe string) bool {
	cur := compilerHashOf(realExe)
	return cur != "" && meta.CompilerHash != "" && meta.CompilerHash == cur
}

// compilerHashOKForDir is compilerHashGateOK for a snapshot directory,
// loading its meta first. A missing/unparseable meta never passes.
func compilerHashOKForDir(prevDir, realExe string) bool {
	pm, ok := loadMeta(prevDir)
	if !ok {
		return false
	}
	return compilerHashGateOK(pm, realExe)
}

// regInputOK checks the registrable-input fingerprint, REA two-part
// STRICT form (docs/audits/regid-permutation.md section 5): it passes
// iff Meta.RegHash equals the current regFingerprint (sorted
// registrable path-set + stable symbol hash) AND the current
// symbol's generation token equals Meta.GenerationToken, the token
// stored at store time from the snapshot's preserved symbol copy. An
// empty stored token or an unparseable current symbol never passes,
// and a token-only mismatch fails EVEN when the preserved copy could
// be restored: this predicate backs only the merge pre-gates, whose
// isolated compile runs against the live generation, so the live
// token must already match. The HIT reggate ((*GateInput).regGateOKNow)
// is broader -- it additionally accepts a restore-eligible token
// mismatch because serveHit restores the preserved copy before
// serving. Gate name (merge): "merge:reggate".
func regInputOK(prevDir, cwd, egenAbs string) bool {
	pm, ok := loadMeta(prevDir)
	if !ok {
		return false
	}
	return regInputOKMeta(pm, cwd, egenAbs)
}

// regInputOKMeta is regInputOK against an already-loaded meta.
func regInputOKMeta(meta Meta, cwd, egenAbs string) bool {
	if meta.RegHash == "" || meta.GenerationToken == "" {
		return false
	}
	stable, token := symbolPartsOfEgen(egenAbs)
	if !symbolPartsParseable(stable, token) || token != meta.GenerationToken {
		return false
	}
	return meta.RegHash == regFingerprint(cwd, egenAbs)
}

// symbolBad reports whether an editorGen generation cannot be trusted
// for cache/serve paths: EditorGenSymbol.json is missing/unparseable,
// or some ERes* group has Items but every item Value is empty (the
// editor wrote a half-generated resource table). A bad generation
// must never be served from a snapshot. Gate name: symbolBad
// ("hit.symbol-bad" for the current generation).
func symbolBad(egenAbs string) bool {
	return inspectSymbol(egenAbs).bad
}

type symbolState struct {
	bad      bool
	emptyHUD int
	digest   [sha256.Size]byte
}

func inspectSymbol(egenAbs string) symbolState {
	data, err := os.ReadFile(filepath.Join(egenAbs, editorGenSymbolName))
	if err != nil {
		return symbolState{bad: true}
	}
	var root interface{}
	if json.Unmarshal(data, &root) != nil {
		return symbolState{bad: true}
	}
	var state symbolState
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch t := v.(type) {
		case map[string]interface{}:
			if name, ok := t["Name"].(string); ok && strings.HasPrefix(name, "ERes") {
				if items, ok := t["Items"].([]interface{}); ok && len(items) > 0 {
					allEmpty := true
					for _, it := range items {
						if m, ok2 := it.(map[string]interface{}); ok2 {
							if v2, ok3 := m["Value"]; ok3 && v2 != nil {
								if sv, isStr := v2.(string); !isStr || sv != "" {
									allEmpty = false
								}
							}
						}
					}
					if allEmpty {
						state.bad = true
						if name == "EResUI" {
							state.emptyHUD += len(items)
						}
					}
				}
			}
			for _, val := range t {
				walk(val)
			}
		case []interface{}:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(root)
	if state.emptyHUD > 0 {
		state.digest = sha256.Sum256(data)
	}
	return state
}

// snapSymbolServeOK reports whether a snapshot may be HIT-served
// with respect to its symbol. Since the v1.0.20 safety revert
// (measurement section 52) there is NO allowance: a snapshot whose
// stored editorGen symbol is bad is never HIT-served, even when it
// was stored flagged bad, the current symbol is good, the .fcc
// generation matches and no remap is needed -- serving graphs
// compiled from an incomplete registration generation leaves HUD
// assets unregistered at runtime. So this returns !snapBad
// regardless of the other inputs. The extra parameters are retained
// for call-site/table compatibility and are deliberately ignored;
// remove them together with the call site when the gate table is
// next reshaped.
func snapSymbolServeOK(snapBad, metaBad, curBad, sameGen, wouldRemap bool) bool {
	_ = metaBad
	_ = curBad
	_ = sameGen
	_ = wouldRemap
	return !snapBad
}

// waitGoodSymbol polls symbolBad until the symbol file is present and
// well-formed (returns true) or the timeout elapses (returns false).
// The editor rewrites EditorGenSymbol.json around spawns (UI save /
// open); the compiler rewrites it during compile. Polling the
// predicate itself is more robust than watching mtimes, which keep
// moving while the editor finishes regeneration.
func waitGoodSymbol(egenAbs string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	start := time.Now()
	stable := 0
	prevSig := ""
	for {
		if !symbolBad(egenAbs) {
			return true
		}
		sig := egenSignature(egenAbs)
		if sig != "" && sig == prevSig {
			stable++
		} else {
			stable = 0
		}
		prevSig = sig
		// Bad but completely stable for waitGoodSymbolStablePolls polls and
		// at least waitGoodSymbolMinElapsed: semantic, not transient - stop early.
		if stable >= waitGoodSymbolStablePolls && time.Since(start) >= waitGoodSymbolMinElapsed {
			return false
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(waitStableEgenPoll)
	}
}

// egenSignature fingerprints the editorGen file set (names, sizes,
// mtimes).
func egenSignature(egenAbs string) string {
	entries, err := os.ReadDir(egenAbs)
	if err != nil {
		return ""
	}
	var parts []string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".fcc") || strings.EqualFold(e.Name(), editorGenSymbolName) {
			if info, err2 := e.Info(); err2 == nil {
				parts = append(parts, fmt.Sprintf("%s:%d:%d", e.Name(), info.Size(), info.ModTime().UnixNano()))
			}
		}
	}
	return strings.Join(parts, ";")
}

// loadManifest reads and JSON-decodes a ScriptManifest.json into a
// generic map (v1 serve.go helper, used by the HIT manifest gates).
func loadManifest(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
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
