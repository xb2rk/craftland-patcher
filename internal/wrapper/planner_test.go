package wrapper

import (
	"archive/zip"
	"bytes"
	"craftland/internal/merge"
	"craftland/internal/store"
	"encoding/base64"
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
func TestPlannerSuppressed(t *testing.T) {
	pred := preflightPrediction{Route: routeMerge, Late: merge.VerdictFallbackBlobMissing, Changed: []string{"Assets/A.fcg"}}
	if plannerSuppressed(pred, "1") != true {
		t.Fatal("env=1 with CERTAIN prediction must suppress")
	}
	if plannerSuppressed(pred, "") != true {
		t.Fatal("default (unset env) must suppress after soak")
	}
	if plannerSuppressed(pred, "0") {
		t.Fatal("env=0 must opt out")
	}
	if plannerSuppressed(preflightPrediction{Route: routeMerge}, "1") {
		t.Fatal("empty Late must not suppress")
	}
	if plannerSuppressed(preflightPrediction{Route: routeExactHit, Late: merge.VerdictFallbackBlobMissing}, "1") {
		t.Fatal("non-merge route must not suppress")
	}
	d := suppressedDetail(pred)
	if d.Extra["plannerSuppressed"] != true || len(d.Extra["changed"].([]string)) != 1 {
		t.Fatalf("detail = %v", d.Fields())
	}
}

func TestPrevBlobPresentCompactZip(t *testing.T) {
	prevDir := t.TempDir()
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	if err := os.MkdirAll(prevCompiled, 0o755); err != nil {
		t.Fatal(err)
	}
	gid := base64.StdEncoding.EncodeToString([]byte("./Assets/Scripts/G1.fcg"))
	var buf bytes.Buffer
	yw := zip.NewWriter(&buf)
	w, err := yw.Create(gid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("blob")); err != nil {
		t.Fatal(err)
	}
	if err := yw.Close(); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(prevDir, store.BlobArchive), string(buf.Bytes()))
	if !prevBlobPresent(prevDir, prevCompiled, "Assets/Scripts/G1.fcg") {
		t.Fatal("zip-listed blob reported missing")
	}
	if prevBlobPresent(prevDir, prevCompiled, "Assets/Scripts/G2.fcg") {
		t.Fatal("absent blob reported present")
	}
}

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
		if got, _, _ := predictLateFailure(inv, &GateInput{}, prevDir); got != merge.VerdictFallbackRegistrationIDLength {
			t.Fatalf("late = %q, want %q", got, merge.VerdictFallbackRegistrationIDLength)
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
		if got, changed, _ := predictLateFailure(inv, in, prevDir); got != merge.VerdictFallbackBlobMissing || len(changed) != 1 || changed[0] != "Assets/Scripts/G1.fcg" {
			t.Fatalf("late = %q, want %q", got, merge.VerdictFallbackBlobMissing)
		}
	})
}
