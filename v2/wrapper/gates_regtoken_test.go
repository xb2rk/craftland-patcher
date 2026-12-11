package main

import (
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
	f.meta.RegHash = regFingerprint(f.cwd, f.egenAbs)
	f.meta.GenerationToken = generationTokenOfEgen(f.egenAbs)
	return f
}

func richOptsMut(fn func(o *richSymbolOpts)) richSymbolOpts {
	o := baseRichOpts()
	fn(&o)
	return o
}

// TestRegGateBlocksOnTokenMismatchOnly: an ERes-only ID permutation
// (editor regeneration) keeps path-set + stable equal, so only the
// generation token differs -- hit.reggate must FAIL and the decision
// must be the full path (no restore of the preserved symbol).
func TestRegGateBlocksOnTokenMismatchOnly(t *testing.T) {
	f := richRegFixture(t)
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) { o.eresID = -987654; o.eresKeyID = 4321 })))

	baseStable, baseToken := symbolFingerprintParts([]byte(richSymbolJSON(baseRichOpts())))
	liveStable, liveToken := symbolPartsOfEgen(f.egenAbs)
	if liveStable != baseStable {
		t.Fatalf("setup: stable must be unchanged under ERes permutation (%q vs %q)", liveStable, baseStable)
	}
	if liveToken == baseToken || liveToken == f.meta.GenerationToken {
		t.Fatal("setup: token must differ under ERes permutation")
	}
	if regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("regInputOKMeta must block on generation-token mismatch")
	}
	in := f.gateInput()
	results := hitGates(in)
	if len(results) != 5 {
		t.Fatalf("pipeline must stop at reggate: n=%d (%+v)", len(results), results)
	}
	last := results[len(results)-1]
	if last.Name != "hit.reggate" || last.Pass || last.Reason != "hit:reggate" {
		t.Fatalf("last gate = %+v, want failing hit.reggate", last)
	}
	d := decideHit(f.gateInput())
	if d.Pass || d.Path != "full" || len(d.Reasons) != 1 || d.Reasons[0] != "hit:reggate" {
		t.Fatalf("decision = %+v, want full with [hit:reggate]", d)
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
