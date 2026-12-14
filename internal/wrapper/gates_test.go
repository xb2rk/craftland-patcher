package wrapper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type hitFixture struct {
	cwd          string
	cacheRoot    string
	cacheDir     string
	key          string
	realExe      string
	egenAbs      string
	outAbs       string
	snapEgen     string
	snapCompiled string
	meta         Meta
}

func baseHitFixture(t *testing.T) hitFixture {
	t.Helper()
	cwd := t.TempDir()
	cacheRoot := t.TempDir()
	key := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	writeTestFile(t, filepath.Join(cwd, "Assets", "A.prefab"), "prefab")
	writeTestFile(t, filepath.Join(cwd, "Assets", "B.ui"), "ui")

	egenAbs := filepath.Join(cwd, "Temp", "UGCLanguage", "editorGen")
	makeGoodEgen(t, egenAbs, "AAA111")

	realExe := filepath.Join(t.TempDir(), realExePrimaryName)
	writeTestFile(t, realExe, "fake-compiler-binary")

	meta := Meta{
		Key: key, Cwd: cwd, Exit: 0, Time: "2026-01-01T00:00:00Z",
		RegHash:         regFingerprint(cwd, egenAbs),
		CompilerHash:    compilerHashOf(realExe),
		GenerationToken: generationTokenOfEgen(egenAbs),
	}
	cacheDir := filepath.Join(cacheRoot, key)
	snapEgen := filepath.Join(cacheDir, editorGenDirName)
	makeGoodEgen(t, snapEgen, "AAA111")
	snapCompiled := filepath.Join(cacheDir, compiledDirName)
	writeTestFile(t, filepath.Join(snapCompiled, scriptManifestName), "{}")
	writeTestFile(t, filepath.Join(snapCompiled, "blob.txt"), "snap-blob")
	b, _ := json.MarshalIndent(meta, "", "  ")
	writeTestFile(t, filepath.Join(cacheDir, snapshotMetaName), string(b))

	return hitFixture{
		cwd: cwd, cacheRoot: cacheRoot, cacheDir: cacheDir, key: key,
		realExe: realExe, egenAbs: egenAbs,
		outAbs:       filepath.Join(cwd, "compiled"),
		snapEgen:     snapEgen,
		snapCompiled: snapCompiled,
		meta:         meta,
	}
}

func (f hitFixture) gateInput() *GateInput {
	return &GateInput{
		Cwd: f.cwd, CacheRoot: f.cacheRoot, CacheDir: f.cacheDir, Key: f.key,
		RealExe: f.realExe, CompilerExe: f.realExe, EgenAbs: f.egenAbs, OutAbs: f.outAbs,
		SnapEgen: f.snapEgen, SnapCompiled: f.snapCompiled,
		Meta: f.meta, MetaOK: true,
	}
}

func TestHitGateOrderAllPass(t *testing.T) {
	f := baseHitFixture(t)
	results := hitGates(f.gateInput())
	if len(results) != len(hitGateDefs) {
		t.Fatalf("results n=%d want %d (%+v)", len(results), len(hitGateDefs), results)
	}
	wantNames := []string{
		"hit.snapshot", "hit.cwd", "hit.symbol-bad", "hit.compiler-hash",
		"hit.reggate", "hit.regid-length", "hit.symbol-bad-snapshot",
		"hit.egen-fingerprint", "hit.manifest-load",
	}
	for i, want := range wantNames {
		if results[i].Name != want {
			t.Fatalf("gate %d name = %q want %q", i, results[i].Name, want)
		}
		if !results[i].Pass || results[i].Reason != "" {
			t.Fatalf("gate %d (%s) = %+v, want clean pass", i, want, results[i])
		}
	}
	if !hitDecisionPass(results) {
		t.Fatal("all-pass pipeline must be a HIT decision")
	}
	d := decideHit(f.gateInput())
	if !d.Pass || d.Path != "hit" || d.Verdict != verdictHit || len(d.Reasons) != 0 {
		t.Fatalf("decideHit = %+v", d)
	}
}

func TestHitGateFirstFailureStopsWithExactReason(t *testing.T) {
	cases := []struct {
		name       string
		mutate     func(t *testing.T, f *hitFixture, in *GateInput)
		wantIndex  int // index of failing gate
		wantReason string
	}{
		{
			name: "no snapshot meta",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				in.MetaOK = false
				in.Meta = Meta{}
			},
			wantIndex: 0, wantReason: "hit:no-snapshot-for-key",
		},
		{
			name: "cwd mismatch",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				in.Meta.Cwd = "/some/other/project"
			},
			wantIndex: 1, wantReason: "hit:cwd",
		},
		{
			name: "current symbol bad",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				in.Bad = true
			},
			wantIndex: 2, wantReason: "hit:symbol-bad",
		},
		{
			name: "compiler hash mismatch",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				in.Meta.CompilerHash = "deadbeef"
			},
			wantIndex: 3, wantReason: "hit:compiler-hash",
		},
		{
			name: "compiler hash empty in meta never passes",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				in.Meta.CompilerHash = ""
			},
			wantIndex: 3, wantReason: "hit:compiler-hash",
		},
		{
			name: "reggate mismatch",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				// New registrable file changes regFingerprint.
				writeTestFile(t, filepath.Join(f.cwd, "Assets", "New.scene"), "s")
			},
			wantIndex: 4, wantReason: "hit:reggate",
		},
		{
			name: "regid length blocked",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				writeTestFile(t, filepath.Join(f.snapEgen, editorGenSymbolName), goodSymbolJSON("BB"))
			},
			wantIndex: 5, wantReason: "hit:regid-length",
		},
		{
			name: "snapshot bad symbol not allowed",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				writeTestFile(t, filepath.Join(f.snapEgen, editorGenSymbolName), badSymbolJSON())
				in.Meta.SymbolBad = false
			},
			wantIndex: 6, wantReason: "hit:symbol-bad-snapshot",
		},
		{
			name: "egen fingerprint mismatch",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				writeTestFile(t, filepath.Join(f.snapEgen, "extra.fcc"), "different generation")
			},
			wantIndex: 7, wantReason: "hit:egen-fingerprint",
		},
		{
			name: "snapshot manifest unloadable",
			mutate: func(t *testing.T, f *hitFixture, in *GateInput) {
				if err := os.Remove(filepath.Join(f.snapCompiled, scriptManifestName)); err != nil {
					t.Fatal(err)
				}
			},
			wantIndex: 8, wantReason: "hit:manifest-load",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := baseHitFixture(t)
			in := f.gateInput()
			tc.mutate(t, &f, in)
			results := hitGates(in)
			if len(results) != tc.wantIndex+1 {
				t.Fatalf("pipeline must stop at first failure: n=%d want %d (%+v)",
					len(results), tc.wantIndex+1, results)
			}
			last := results[len(results)-1]
			if last.Pass || last.Reason != tc.wantReason {
				t.Fatalf("failing gate = %+v, want reason %q", last, tc.wantReason)
			}
			for i := 0; i < tc.wantIndex; i++ {
				if !results[i].Pass {
					t.Fatalf("gate %d (%s) unexpectedly failed: %+v", i, results[i].Name, results[i])
				}
			}
			if hitDecisionPass(results) {
				t.Fatal("failed pipeline must not be a HIT decision")
			}
			d := decideHit(in)
			if d.Pass || d.Path != "full" || len(d.Reasons) != 1 || d.Reasons[0] != tc.wantReason {
				t.Fatalf("decision = %+v, want full with [%s]", d, tc.wantReason)
			}
		})
	}
}

// t lets table mutators (plain funcs) reach the subtest's *testing.T
// for fixture writes. Set/reset around each subtest above.
var t *testing.T

func badSymbolJSON() string {
	return `{"NameSpace":{"Name":"NS"},"FileSpaces":[],"x":{"Name":"EResThings","Items":[{"Name":"a","Value":""}]}}`
}

func TestHitGateSnapshotBadAlwaysBlocks(t *testing.T) {
	f := baseHitFixture(t)
	// Snapshot symbol is bad, meta was stored flagged bad, the
	// current symbol is good, generations match (.fcc unchanged --
	// the symbol file is not part of egenFingerprint), no remap:
	// every condition of the pre-1.0.20 allowance holds, yet the HIT
	// must still block at hit:symbol-bad-snapshot (v1.0.20 safety
	// revert, measurement section 52: bad snapshots are never served).
	writeTestFile(t, filepath.Join(f.snapEgen, editorGenSymbolName), badSymbolJSON())
	in := f.gateInput()
	in.Meta.SymbolBad = true
	results := hitGates(in)
	if hitDecisionPass(results) {
		t.Fatalf("bad snapshot must never pass HIT gates, got %+v", results)
	}
	last := results[len(results)-1]
	if last.Name != "hit.symbol-bad-snapshot" || last.Pass || last.Reason != "hit:symbol-bad-snapshot" {
		t.Fatalf("last gate = %+v, want failing hit.symbol-bad-snapshot", last)
	}
	if len(results) != 7 {
		t.Fatalf("pipeline must stop at symbol-bad-snapshot: n=%d (%+v)", len(results), results)
	}
}

// A live symbol that is bad only because the editor has not finished
// writing ERes values yet (mid-regeneration, parseable, core-identical
// to the snapshot generation) must not block HIT: serveHit restores
// the preserved copy over it. This is the first-spawn-after-launch
// cold-compile case (live record 2026-12-12: hit:symbol-bad at entry,
// HIT one spawn later once generation finished).
func TestHitGateLiveBadCuredByRestore(t *testing.T) {
	f := baseHitFixture(t)
	// Live symbol: bad (empty ERes value) but otherwise identical
	// projection to the snapshot's good symbol.
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		`{"NameSpace":{"Name":"NS"},"FileSpaces":[],"reg":"`+registrationIDPrefix+`AAA111","x":{"Name":"EResThings","Items":[{"Name":"a","Value":""}]}}`+"\n")
	if !symbolBad(f.egenAbs) {
		t.Fatal("fixture live symbol must be bad")
	}
	in := f.gateInput()
	in.Bad = true
	if !in.regTokenRestoreEligible() {
		t.Fatal("live-bad/core-equal must be restore-eligible")
	}
	results := hitGates(in)
	if !hitDecisionPass(results) {
		t.Fatalf("live-bad cured by restore must pass all HIT gates: %+v", results)
	}
}

// Same bad live symbol, but the core identity genuinely differs
// (extra FileSpace entry): restore must NOT cure it.
func TestHitGateLiveBadCoreMismatchBlocks(t *testing.T) {
	f := baseHitFixture(t)
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		`{"NameSpace":{"Name":"NS"},"FileSpaces":[{"Path":"EditorGenLib.fcc","Symbol":{"Enums":[{"ID":7,"Name":"EResThings","Items":[{"Name":"a","Value":""}]}]}}],"reg":"`+registrationIDPrefix+`AAA111"}`+"\n")
	if !symbolBad(f.egenAbs) {
		t.Fatal("fixture live symbol must be bad")
	}
	in := f.gateInput()
	in.Bad = true
	if in.regTokenRestoreEligible() {
		t.Fatal("core-mismatched bad live symbol must not be restore-eligible")
	}
	results := hitGates(in)
	last := results[len(results)-1]
	if hitDecisionPass(results) || last.Name != "hit.symbol-bad" || last.Pass || last.Reason != "hit:symbol-bad" {
		t.Fatalf("core-mismatched bad live must block at hit:symbol-bad: %+v", results)
	}
}

func TestSymbolBad(t *testing.T) {
	dir := t.TempDir()
	if !symbolBad(dir) {
		t.Fatal("missing symbol file must be bad")
	}
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), "not json")
	if !symbolBad(dir) {
		t.Fatal("unparseable symbol must be bad")
	}
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), goodSymbolJSON("AAA111"))
	if symbolBad(dir) {
		t.Fatal("well-formed symbol without ERes groups must be good")
	}
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), badSymbolJSON())
	if !symbolBad(dir) {
		t.Fatal("ERes group with all-empty Values must be bad")
	}
	goodERes := `{"x":{"Name":"EResThings","Items":[{"Name":"a","Value":"1"},{"Name":"b","Value":""}]}}`
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), goodERes)
	if symbolBad(dir) {
		t.Fatal("ERes group with a non-empty Value must be good")
	}
	emptyItems := `{"x":{"Name":"EResThings","Items":[]}}`
	writeTestFile(t, filepath.Join(dir, editorGenSymbolName), emptyItems)
	if symbolBad(dir) {
		t.Fatal("ERes group with no Items must be good (v1 semantics)")
	}
}

// Since 1.0.20 only snapBad matters: good snapshots always serve,
// bad snapshots never do, whatever the other inputs are.
func TestSnapSymbolServeOKTable(t *testing.T) {
	cases := []struct {
		snapBad, metaBad, curBad, sameGen, wouldRemap bool
		want                                          bool
	}{
		{false, false, false, false, false, true}, // good snapshot always ok
		{false, true, true, false, true, true},
		{true, true, false, true, false, false}, // ex-allowance combo: blocks since 1.0.20
		{true, false, false, true, false, false},
		{true, true, true, true, false, false},
		{true, true, false, false, false, false},
		{true, true, false, true, true, false},
	}
	for i, tc := range cases {
		got := snapSymbolServeOK(tc.snapBad, tc.metaBad, tc.curBad, tc.sameGen, tc.wouldRemap)
		if got != tc.want {
			t.Fatalf("case %d: snapSymbolServeOK(%v,%v,%v,%v,%v) = %v want %v",
				i, tc.snapBad, tc.metaBad, tc.curBad, tc.sameGen, tc.wouldRemap, got, tc.want)
		}
	}
}

func TestCompilerHashGateOKEdges(t *testing.T) {
	f := baseHitFixture(t)
	if !compilerHashOKForDir(f.cacheDir, f.realExe) {
		t.Fatal("compiler hash gate must pass for matching snapshot")
	}
	if compilerHashGateOK(f.meta, filepath.Join(t.TempDir(), "missing.exe")) {
		t.Fatal("unreadable current compiler must never pass")
	}
	if compilerHashOKForDir(filepath.Join(t.TempDir(), "no-meta"), f.realExe) {
		t.Fatal("missing meta must never pass")
	}
	if regInputOK(f.cacheDir, f.cwd, f.egenAbs) != true {
		t.Fatal("regInputOK must pass for untouched fixture")
	}
	if !regInputOKMeta(f.meta, f.cwd, f.egenAbs) {
		t.Fatal("regInputOKMeta must pass for untouched fixture")
	}
}

func TestWouldVerdict(t *testing.T) {
	if wouldVerdict(true, false) != verdictHit || wouldVerdict(true, true) != verdictHit {
		t.Fatal("passing gates must predict HIT")
	}
	if wouldVerdict(false, false) != verdictBaselineStored {
		t.Fatal("no prev + gate fail must predict baseline-stored")
	}
	if wouldVerdict(false, true) != verdictGateBlocked || verdictGateBlocked != "gate-blocked" {
		t.Fatal("prev + gate fail must predict gate-blocked")
	}
}
