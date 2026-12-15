package wrapper

import (
	"craftland/internal/generation"
	"path/filepath"
	"testing"
)

// richRegFixture is baseHitFixture with the rich REA test symbol in
// both the live and snapshot editorGen, and meta RegHash/token
// recomputed from it (the snapshot was "stored" against that symbol).
func richRegFixture(t *testing.T) hitFixture {
	t.Helper()
	f := baseHitFixture(t)
	sym := richSymbolJSON(baseRichOpts())
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName), sym)
	writeTestFile(t, filepath.Join(f.snapEgen, editorGenSymbolName), sym)
	f.meta.RegHash = generation.RegFingerprint(f.cwd, f.egenAbs)
	f.meta.GenerationToken = generation.GenerationTokenOfEgen(f.egenAbs)
	return f
}

func richOptsMut(fn func(o *richSymbolOpts)) richSymbolOpts {
	o := baseRichOpts()
	fn(&o)
	return o
}

// TestRegGateTokenMismatchPassesViaRestoreEligibility: an ERes-only
// ID permutation (editor regeneration) keeps path-set + stable
// equal, so only the generation token differs. The HIT reggate now
// passes provisionally (serveHit performs the preserved-copy restore
// before serving -- covered in restore_test.go), while the strict
// merge predicate regInputOKMeta must still block on the mismatch:
// merge compiles against the live generation, HIT restores.
func TestRegGateTokenMismatchPassesViaRestoreEligibility(t *testing.T) {
	f := richRegFixture(t)
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) { o.eresID = -987654; o.eresKeyID = 4321 })))

	baseStable, baseToken := generation.SymbolFingerprintParts([]byte(richSymbolJSON(baseRichOpts())))
	liveStable, liveToken := generation.SymbolPartsOfEgen(f.egenAbs)
	if liveStable != baseStable {
		t.Fatalf("setup: stable must be unchanged under ERes permutation (%q vs %q)", liveStable, baseStable)
	}
	if liveToken == baseToken || liveToken == f.meta.GenerationToken {
		t.Fatal("setup: token must differ under ERes permutation")
	}
	if regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("regInputOKMeta (merge predicate) must block on generation-token mismatch")
	}
	in := f.gateInput()
	if !in.regTokenRestoreEligible() {
		t.Fatal("token-only mismatch with a good preserved copy must be restore-eligible")
	}
	results := hitGates(in)
	if !hitDecisionPass(results) {
		t.Fatalf("token-only mismatch must pass all HIT gates provisionally: %+v", results)
	}
	d := decideHit(f.gateInput())
	if !d.Pass || d.Path != "hit" || len(d.Reasons) != 0 {
		t.Fatalf("decision = %+v, want hit with no reasons", d)
	}
	// Pure gates must not have mutated the live symbol: the restore
	// is serveHit's side-effectful step, not the gate pipeline's.
	_, liveAfterToken := generation.SymbolPartsOfEgen(f.egenAbs)
	if liveAfterToken != liveToken {
		t.Fatal("gate evaluation must not restore/mutate the live symbol")
	}
}

// TestRegGateBlocksOnStableChanges: stable-section ID change and
// member rename both move the stable hash (token unchanged) and must
// block at hit.reggate via the RegHash half of the predicate.
func TestRegGateBlocksOnStableChanges(t *testing.T) {
	cases := []struct {
		name string
		opts richSymbolOpts
	}{
		{"stable enum id change", richOptsMut(func(o *richSymbolOpts) { o.stableEnumID = 100002 })},
		{"member prop id change", richOptsMut(func(o *richSymbolOpts) { o.propID = 1409 })},
		{"member rename", richOptsMut(func(o *richSymbolOpts) { o.propName = "PropZ" })},
		// Stable AND token both moved: restore must not cure a stable change.
		{"stable+token both change", richOptsMut(func(o *richSymbolOpts) { o.stableEnumID = 100002; o.eresID = -987654 })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := richRegFixture(t)
			writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName), richSymbolJSON(tc.opts))
			if regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
				t.Fatal("regInputOKMeta must block on stable change")
			}
			results := hitGates(f.gateInput())
			last := results[len(results)-1]
			if last.Name != "hit.reggate" || last.Pass || last.Reason != "hit:reggate" {
				t.Fatalf("last gate = %+v, want failing hit.reggate (n=%d)", last, len(results))
			}
		})
	}
}

// TestRegGateSuffixOnlyPassesAll: a registration-suffix-only change
// (same length) leaves stable+token unchanged, so the full HIT
// pipeline passes (serveHit then byte-remaps the suffix).
func TestRegGateSuffixOnlyPassesAll(t *testing.T) {
	f := richRegFixture(t)
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) { o.suffix = "BBB222" })))
	if !regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("regInputOKMeta must pass on suffix-only change")
	}
	results := hitGates(f.gateInput())
	if !hitDecisionPass(results) {
		t.Fatalf("suffix-only change must pass all HIT gates: %+v", results)
	}
}

// TestRegGateEmptyTokenAndUnparseableBlock: a snapshot predating
// Meta.GenerationToken (empty stored token) never passes, and an
// unparseable current symbol never passes regInputOKMeta.
func TestRegGateEmptyTokenAndUnparseableBlock(t *testing.T) {
	f := richRegFixture(t)
	if !regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("setup: untouched rich fixture must pass regInputOKMeta")
	}
	meta := f.meta
	meta.GenerationToken = ""
	if regInputOKMeta(meta, f.cwd, f.egenAbs) {
		t.Fatal("empty stored GenerationToken must never pass")
	}
	in := f.gateInput()
	in.Meta.GenerationToken = ""
	results := hitGates(in)
	last := results[len(results)-1]
	if last.Name != "hit.reggate" || last.Pass {
		t.Fatalf("empty token: last gate = %+v, want failing hit.reggate", last)
	}
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName), "{not json")
	if regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("unparseable current symbol must never pass regInputOKMeta")
	}
}
