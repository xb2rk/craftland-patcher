package wrapper

import (
	"os"
	"path/filepath"
	"testing"
)

// The observational planner must mirror the executor's routing exactly:
// HIT gate outcome first, then merge eligibility. These cases pin the
// route/reason vocabulary before any prediction gains authority.
func TestClassifyPreflight(t *testing.T) {
	passDec := Decision{Pass: true, Path: "hit"}
	failDec := Decision{Pass: false, Path: "full", Reasons: []string{"hit:no-snapshot-for-key"}}

	t.Run("exact hit", func(t *testing.T) {
		in := &GateInput{}
		pred := classifyPreflight(Invocation{}, in, passDec, "", false, false)
		if pred.Route != routeExactHit || pred.Reason != "hit:exact" {
			t.Fatalf("pred = %+v", pred)
		}
	})

	t.Run("rebind hit on registration suffix remap", func(t *testing.T) {
		root := t.TempDir()
		snap := filepath.Join(root, "snap", editorGenDirName)
		live := filepath.Join(root, "live", editorGenDirName)
		writeTestFile(t, filepath.Join(snap, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`aaaaaaaaa"}`)
		writeTestFile(t, filepath.Join(live, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`bbbbbbbbb"}`)
		in := &GateInput{SnapEgen: snap, EgenAbs: live}
		pred := classifyPreflight(Invocation{}, in, passDec, "", false, false)
		if pred.Route != routeRebindHit || pred.Reason != "hit:rebind" {
			t.Fatalf("pred = %+v", pred)
		}
	})

	t.Run("no prev falls to full with merge reason", func(t *testing.T) {
		in := &GateInput{}
		pred := classifyPreflight(Invocation{}, in, failDec, filepath.Join(t.TempDir(), "prev"), false, false)
		if pred.Route != routeFull || pred.Reason != "merge:no-prev" {
			t.Fatalf("pred = %+v", pred)
		}
	})

	t.Run("bad prev symbol falls to full", func(t *testing.T) {
		prevDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(prevDir, editorGenDirName), 0o755); err != nil {
			t.Fatal(err)
		}
		in := &GateInput{}
		pred := classifyPreflight(Invocation{}, in, failDec, prevDir, true, false)
		if pred.Route != routeFull || pred.Reason != "merge:symbol-bad-prev" {
			t.Fatalf("pred = %+v", pred)
		}
	})
}

// CERTAIN-class late-failure predictions mirror mergeFromIso's check
// order using pre-spawn facts only.
func TestPredictLateFailure(t *testing.T) {
	t.Run("registration length block", func(t *testing.T) {
		root := t.TempDir()
		prevDir := filepath.Join(root, "prev")
		liveEgen := filepath.Join(root, "live", editorGenDirName)
		writeTestFile(t, filepath.Join(prevDir, editorGenDirName, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`aaaaaaaaa"}`)
		writeTestFile(t, filepath.Join(liveEgen, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`bbbbbbb"}`)
		inv := Invocation{Cwd: root, EgenAbs: liveEgen}
		if got := predictLateFailure(inv, &GateInput{}, prevDir); got != verdictFallbackRegistrationIDLength {
			t.Fatalf("late = %q, want %q", got, verdictFallbackRegistrationIDLength)
		}
	})

	t.Run("missing prev blob", func(t *testing.T) {
		root := t.TempDir()
		prevDir := filepath.Join(root, "prev")
		liveEgen := filepath.Join(root, "live", editorGenDirName)
		writeTestFile(t, filepath.Join(prevDir, editorGenDirName, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`aaaaaaaaa"}`)
		writeTestFile(t, filepath.Join(liveEgen, editorGenSymbolName),
			`{"x":"`+registrationIDPrefix+`aaaaaaaaa"}`)
		writeTestFile(t, filepath.Join(prevDir, snapshotHashesName), `{"Assets/Scripts/G1.fcg":"old"}`)
		inv := Invocation{Cwd: root, EgenAbs: liveEgen}
		in := &GateInput{Hashes: map[string]string{"Assets/Scripts/G1.fcg": "abc"}}
		if got := predictLateFailure(inv, in, prevDir); got != verdictFallbackBlobMissing {
			t.Fatalf("late = %q, want %q", got, verdictFallbackBlobMissing)
		}
	})
}
