package wrapper

import (
	"path/filepath"

	"craftland/internal/generation"
)

// GateInput carries everything HIT gates need, memoized once per
// spawn (generation.RegFingerprint / generation.EgenFingerprint / remap pair / snapBad are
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
		in.regHashCurrent = generation.RegFingerprint(in.Cwd, in.EgenAbs)
	}
	return in.regHashCurrent
}

func (in *GateInput) symbolPartsNow() (string, string) {
	if !in.symPartsDone {
		in.symStable, in.symToken = generation.SymbolPartsOfEgen(in.EgenAbs)
		in.symPartsDone = true
	}
	return in.symStable, in.symToken
}

func (in *GateInput) snapSymbolPartsNow() (string, string) {
	if !in.snapPartsDone {
		in.snapStable, in.snapToken = generation.SymbolPartsOfEgen(in.SnapEgen)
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
	if !generation.SymbolPartsParseable(liveStable, liveToken) {
		return false
	}
	// Note: a matching live token used to short-circuit false here
	// ("no restore needed"). The cure path below also covers the
	// token-equal-but-live-bad case, so token equality alone no
	// longer decides; non-bad token-equal still returns false at
	// the end because the cure branch requires in.Bad.
	snapStable, snapToken := in.snapSymbolPartsNow()
	if !generation.SymbolPartsParseable(snapStable, snapToken) {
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
		liveCore, lok := generation.SymbolCoreOfEgen(in.EgenAbs)
		snapCore, sok := generation.SymbolCoreOfEgen(in.SnapEgen)
		return lok && sok && liveCore == snapCore
	}
	return false
}

// regGateOKNow is the hit.reggate predicate (REA two-part guard,
// docs/audits/regid-permutation.md section 5): it passes iff the
// registrable path-set AND the stable symbol hash both match
// (encoded in Meta.RegHash vs the current generation.RegFingerprint) AND either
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
	if !generation.SymbolPartsParseable(stable, token) {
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
		in.egenFPCurrent = generation.EgenFingerprint(in.EgenAbs)
		in.egenFPComputed = true
	}
	return in.egenFPCurrent
}

func (in *GateInput) exactHUDHit() bool {
	if in.Meta.ExactHUDInput == "" || in.Meta.GraphSeal == "" || !in.Meta.SymbolBad || !in.snapBadNow() {
		return false
	}
	_, _, remap, blocked := in.remapPair()
	return !remap && !blocked && !in.regTokenRestoreEligible() && in.Meta.ExactHUDInput == exactHUDInput(in.EgenAbs, in.OutAbs)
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
		in.sameGen = generation.EgenFingerprint(in.SnapEgen) == in.currentEgenFP()
		in.sameGenDone = true
	}
	return in.sameGen
}

func (in *GateInput) remapPair() (string, string, bool, bool) {
	if !in.remapDone {
		in.oldID, in.newID, in.doRemap, in.remapBlocked = generation.RegistrationRemapPair(in.SnapEgen, in.EgenAbs)
		in.remapDone = true
	}
	return in.oldID, in.newID, in.doRemap, in.remapBlocked
}

// buildGateInput loads the snapshot meta for inv's key and pre-fills
// paths. bad is the post-entry-wait symbol state computed by the caller.
func buildGateInput(inv Invocation, key string, hashes map[string]string, hashesComplete, bad bool) *GateInput {
	cacheDir := snapshotPath(inv.CacheRoot, key)
	meta, ok := loadMeta(cacheDir)
	ok = ok && meta.Key == key && compatibleSnapshot(cacheDir, meta)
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
	cur := generation.CompilerHashOf(realExe)
	return cur != "" && meta.CompilerHash != "" && meta.CompilerHash == cur
}

// compilerHashOKForDir is compilerHashGateOK for a snapshot directory,
// loading its meta first. A missing/unparseable meta never passes.
func compilerHashOKForDir(prevDir, realExe string) bool {
	pm, ok := loadMeta(prevDir)
	if !ok {
		return false
	}
	return compatibleSnapshot(prevDir, pm) && compilerHashGateOK(pm, realExe)
}

// regInputOK checks the registrable-input fingerprint, REA two-part
// STRICT form (docs/audits/regid-permutation.md section 5): it passes
// iff Meta.RegHash equals the current generation.RegFingerprint (sorted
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
	stable, token := generation.SymbolPartsOfEgen(egenAbs)
	if !generation.SymbolPartsParseable(stable, token) || token != meta.GenerationToken {
		return false
	}
	return meta.RegHash == generation.RegFingerprint(cwd, egenAbs)
}
