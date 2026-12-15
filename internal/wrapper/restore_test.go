package wrapper

import (
	"bytes"
	"craftland/internal/generation"
	"craftland/internal/store"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Preserved-copy restore on HIT serve (REA section 5): when the
// stable hash + registrable path-set still match but the live
// generation token differs (editor regenerated the volatile ERes*
// section), serveHit restores the snapshot's preserved editorGen
// over the live one BEFORE serving compiled blobs, and only then
// applies the equal-length registration-suffix remap -- so the remap
// operates on the preserved copy and the live symbol afterwards
// equals that copy modulo the suffix remap.

func permutedRichLive(t *testing.T, f hitFixture) {
	t.Helper()
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) {
			o.eresID = -987654
			o.eresKeyID = 4321
			o.suffix = "BBB222"
		})))
}

func TestServeHitTokenMismatchRestoresPreservedWithRemap(t *testing.T) {
	f := richRegFixture(t)
	preservedSym, err := os.ReadFile(filepath.Join(f.snapEgen, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	preservedEgen, err := os.ReadFile(filepath.Join(f.snapEgen, "stream.fcc"))
	if err != nil {
		t.Fatal(err)
	}
	oldID := registrationIDPrefix + "AAA111"
	newID := registrationIDPrefix + "BBB222"
	writeTestFile(t, filepath.Join(f.snapCompiled, "blob.txt"), "blob-with-"+oldID)

	permutedRichLive(t, f)
	// The same regeneration also rewrites the .fcc stream: the
	// egen-fingerprint gate must pass provisionally because the
	// restore replaces the whole live editorGen.
	writeTestFile(t, filepath.Join(f.egenAbs, "stream.fcc"), "regen-stream-different\n")

	in := f.gateInput()
	if results := hitGates(in); !hitDecisionPass(results) {
		t.Fatalf("token-mismatch fixture must pass HIT gates provisionally: %+v", results)
	}

	var out, errb bytes.Buffer
	res := serveHit(in, &out, &errb)
	if !res.Served {
		t.Fatalf("expected served via restore, reasons=%v", res.Reasons)
	}
	if !res.RegTokenRestored {
		t.Fatal("RegTokenRestored must be true on the token-restore path")
	}
	if !res.DoRemap || res.OldID != oldID || res.NewID != newID {
		t.Fatalf("remap pair = doRemap=%v %q -> %q, want %q -> %q", res.DoRemap, res.OldID, res.NewID, oldID, newID)
	}

	// Live symbol afterwards equals the preserved copy modulo the
	// suffix remap (restore first, remap second).
	liveSym, err := os.ReadFile(filepath.Join(f.egenAbs, editorGenSymbolName))
	if err != nil {
		t.Fatal(err)
	}
	wantSym := strings.ReplaceAll(string(preservedSym), oldID, newID)
	if string(liveSym) != wantSym {
		t.Fatalf("live symbol after restore+remap mismatch:\n got %s\nwant %s", liveSym, wantSym)
	}
	// Whole-dir restore: the diverged .fcc stream is the preserved one.
	liveEgen, err := os.ReadFile(filepath.Join(f.egenAbs, "stream.fcc"))
	if err != nil {
		t.Fatal(err)
	}
	if string(liveEgen) != string(preservedEgen) {
		t.Fatalf("live .fcc after restore = %q, want preserved %q", liveEgen, preservedEgen)
	}
	// Its token now equals the stored token (modulo suffix
	// normalization, which the token already ignores).
	if tok := generation.GenerationTokenOfEgen(f.egenAbs); tok != f.meta.GenerationToken {
		t.Fatalf("restored live token = %q, want stored %q", tok, f.meta.GenerationToken)
	}
	// Compiled blob was copied out and remapped too.
	blob, err := os.ReadFile(filepath.Join(f.outAbs, "blob.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(blob) != "blob-with-"+newID {
		t.Fatalf("copied blob = %q, want remapped to %q", blob, newID)
	}
}

func TestTokenMismatchBlocksWhenNotRestorable(t *testing.T) {
	cases := []struct {
		name            string
		mutate          func(t *testing.T, f *hitFixture)
		wantGateReason  string // failing HIT gate reason
		wantServeReason string
	}{
		{
			name: "snapshot stored bad (Meta.SymbolBad)",
			mutate: func(t *testing.T, f *hitFixture) {
				f.meta.SymbolBad = true
			},
			wantGateReason:  "hit:reggate",
			wantServeReason: "hit:reggate",
		},
		{
			name: "preserved symbol actually bad",
			mutate: func(t *testing.T, f *hitFixture) {
				// A bad ERes group OUTSIDE the fingerprint projection
				// (top-level extra key): symbolBad walks the whole
				// document and flags it, while stable/token still
				// match -- so the block must come from
				// hit:symbol-bad-snapshot, not the reggate.
				bad := `{"BadTop":{"Name":"EResBad","Items":[{"Name":"a","Value":""}]},` +
					richSymbolJSON(baseRichOpts())[1:]
				writeTestFile(t, filepath.Join(f.snapEgen, editorGenSymbolName), bad)
			},
			wantGateReason:  "hit:symbol-bad-snapshot",
			wantServeReason: "hit:symbol-bad-snapshot",
		},
		{
			name: "stable also differs",
			mutate: func(t *testing.T, f *hitFixture) {
				// Overrides the common permutation below.
			},
			wantGateReason:  "hit:reggate",
			wantServeReason: "hit:reggate",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := richRegFixture(t)
			if tc.name == "stable also differs" {
				writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
					richSymbolJSON(richOptsMut(func(o *richSymbolOpts) {
						o.stableEnumID = 100002
						o.eresID = -987654
					})))
			} else {
				writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
					richSymbolJSON(richOptsMut(func(o *richSymbolOpts) {
						o.eresID = -987654
						o.eresKeyID = 4321
					})))
			}
			tc.mutate(t, &f)

			liveBefore, err := os.ReadFile(filepath.Join(f.egenAbs, editorGenSymbolName))
			if err != nil {
				t.Fatal(err)
			}

			results := hitGates(f.gateInput())
			if hitDecisionPass(results) {
				t.Fatalf("not-restorable token mismatch must not pass HIT gates: %+v", results)
			}
			last := results[len(results)-1]
			if last.Pass || last.Reason != tc.wantGateReason {
				t.Fatalf("last gate = %+v, want failing reason %q", last, tc.wantGateReason)
			}

			// Direct serveHit (gates bypassed) must also refuse,
			// without restoring or copying anything out.
			var out, errb bytes.Buffer
			res := serveHit(f.gateInput(), &out, &errb)
			if res.Served {
				t.Fatal("not-restorable token mismatch must never be served")
			}
			if res.RegTokenRestored {
				t.Fatal("nothing may be restored on a blocked token mismatch")
			}
			if len(res.Reasons) != 1 || res.Reasons[0] != tc.wantServeReason {
				t.Fatalf("serve reasons = %v, want [%s]", res.Reasons, tc.wantServeReason)
			}
			liveAfter, err := os.ReadFile(filepath.Join(f.egenAbs, editorGenSymbolName))
			if err != nil {
				t.Fatal(err)
			}
			if string(liveAfter) != string(liveBefore) {
				t.Fatal("blocked serve must not mutate the live symbol")
			}
			if _, err := os.Stat(filepath.Join(f.outAbs, "blob.txt")); !os.IsNotExist(err) {
				t.Fatalf("blocked serve must not copy compiled blobs out (stat err=%v)", err)
			}
		})
	}
}

func TestServeHitTokenRestoreFailureReason(t *testing.T) {
	f := richRegFixture(t)
	writeTestFile(t, filepath.Join(f.egenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) { o.eresID = -987654; o.eresKeyID = 4321 })))

	prev := restoreEgenFn
	restoreEgenFn = func(src, dst string, _ *store.CopyRemap) error { return errors.New("forced restore failure") }
	defer func() { restoreEgenFn = prev }()

	in := f.gateInput()
	if results := hitGates(in); !hitDecisionPass(results) {
		t.Fatalf("setup: token-mismatch fixture must pass gates provisionally: %+v", results)
	}
	var out, errb bytes.Buffer
	res := serveHit(in, &out, &errb)
	if res.Served {
		t.Fatal("a failed preserved-copy restore must not serve")
	}
	if res.RegTokenRestored {
		t.Fatal("a failed restore must not report RegTokenRestored")
	}
	if len(res.Reasons) != 1 || res.Reasons[0] != "hit:regtoken-restore-failed" {
		t.Fatalf("reasons = %v, want [hit:regtoken-restore-failed]", res.Reasons)
	}
	if _, err := os.Stat(filepath.Join(f.outAbs, "blob.txt")); !os.IsNotExist(err) {
		t.Fatalf("compiled blobs must not be copied out after a failed restore (stat err=%v)", err)
	}
}

// TestRunServeTokenRestoreFailureGateDetail pins the explicit gate
// detail end-to-end (serve mode): the restore failure surfaces as a
// failing hit.serve gate plus a hit:regtoken-restore-failed reason in
// the shadow-v2 record, and the spawn falls through to a full compile.
func TestRunServeTokenRestoreFailureGateDetail(t *testing.T) {
	f := baseRunFixture(t, true)
	cacheDir := snapshotPath(f.inv.CacheRoot, f.key)
	sym := richSymbolJSON(baseRichOpts())
	writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName), sym)
	writeTestFile(t, filepath.Join(cacheDir, editorGenDirName, editorGenSymbolName), sym)
	meta, ok := loadMeta(cacheDir)
	if !ok {
		t.Fatal("setup: snapshot meta must load")
	}
	meta.RegHash = generation.RegFingerprint(f.inv.Cwd, f.inv.EgenAbs)
	meta.GenerationToken = generation.GenerationTokenOfEgen(f.inv.EgenAbs)
	meta.SymbolBad = false
	mb, _ := json.MarshalIndent(meta, "", "  ")
	writeTestFile(t, filepath.Join(cacheDir, snapshotMetaName), string(mb))

	// Editor regeneration: ERes-only permutation, token mismatch.
	writeTestFile(t, filepath.Join(f.inv.EgenAbs, editorGenSymbolName),
		richSymbolJSON(richOptsMut(func(o *richSymbolOpts) { o.eresID = -987654; o.eresKeyID = 4321 })))

	prev := restoreEgenFn
	restoreEgenFn = func(src, dst string, _ *store.CopyRemap) error { return errors.New("forced restore failure") }
	defer func() { restoreEgenFn = prev }()

	fr := &fakeRunner{captureCode: 0}
	var out, errb bytes.Buffer
	code := runCanonical(f.inv, modeServe, fr, &out, &errb)
	if code != 0 {
		t.Fatalf("failed HIT restore must fall through to a full compile, code=%d", code)
	}
	if fr.captureCalls != 1 || fr.directCalls != 0 {
		t.Fatalf("expected exactly one full-compile capture, calls=%+v", fr)
	}

	recs := readJSONLines(t, filepath.Join(f.inv.CacheRoot, shadowV2LogName))
	if len(recs) != 1 {
		t.Fatalf("shadow-v2 lines = %d, want 1 (%v)", len(recs), recs)
	}
	rec := recs[0]
	if _, present := rec["regTokenRestored"]; present {
		t.Fatalf("failed restore must not set regTokenRestored: %v", rec)
	}
	reasons, _ := rec["reasons"].([]any)
	foundReason := false
	for _, r := range reasons {
		if r == "hit:regtoken-restore-failed" {
			foundReason = true
		}
	}
	if !foundReason {
		t.Fatalf("shadow-v2 reasons = %v, want hit:regtoken-restore-failed", reasons)
	}
	gates, _ := rec["gates"].([]any)
	foundGate := false
	for _, g := range gates {
		gm, _ := g.(map[string]any)
		if gm["name"] == "hit.serve" && gm["pass"] == false && gm["reason"] == "hit:regtoken-restore-failed" {
			foundGate = true
		}
	}
	if !foundGate {
		t.Fatalf("shadow-v2 gates must carry failing hit.serve/hit:regtoken-restore-failed: %v", gates)
	}
}
