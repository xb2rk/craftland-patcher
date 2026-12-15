package cli

import (
	"testing"

	"craftland/internal/specs"
)

// The dupscan gate enforces only when dupscan-allowlist.json sits
// beside the specs (production staging copies it through).
func TestEnforceAuxSpecGatesDupscan(t *testing.T) {
	dir := t.TempDir()
	writeGateFile(t, dir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"x(\"MARKERTOKEN\")","replace":"r","count":1}]}]}`)
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{
		"js/a.js": []byte(`x("MARKERTOKEN")`),
		"js/b.js": []byte(`y("MARKERTOKEN")`),
	}
	// No aux files: gate skipped.
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err != nil {
		t.Fatalf("no aux files must pass: %v", err)
	}
	// Present but empty: the uncovered candidate in js/b.js fails.
	writeGateFile(t, dir, "dupscan-allowlist.json", `{"entries":[]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err == nil {
		t.Fatal("unallowlisted uncovered candidate accepted")
	}
	// Recorded with a reason: passes (leaf spelling matched).
	writeGateFile(t, dir, "dupscan-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256(`x("MARKERTOKEN")`)+`","candidateChunk":"js/b.js","reason":"documented copy"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err != nil {
		t.Fatalf("allowlisted candidate must pass: %v", err)
	}
	// A different chunk recorded does not cover js/b.js.
	writeGateFile(t, dir, "dupscan-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256(`x("MARKERTOKEN")`)+`","candidateChunk":"js/c.js","reason":"wrong chunk"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err == nil {
		t.Fatal("wrong-chunk entry accepted as coverage")
	}
}

// Synthetic inputs skip the span-based gates (signatures/dupscan):
// fixture stocks carry find strings only, so every disposition would
// otherwise read stale. The same input must fail in production mode.
func TestEnforceAuxSpecGatesSyntheticSkipsSpanGates(t *testing.T) {
	dir := t.TempDir()
	writeGateFile(t, dir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"MARKERTOKEN","replace":"r","count":1}]}]}`)
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	// No webpack module span: the dc disposition can never hit.
	blobs := map[string][]byte{"js/a.js": []byte("MARKERTOKEN")}
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"patched"}]}`)
	writeGateFile(t, dir, "dupscan-allowlist.json", `{"entries":[]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, true); err != nil {
		t.Fatalf("synthetic mode must skip span gates: %v", err)
	}
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err == nil {
		t.Fatal("production mode must enforce span gates on spanless input")
	}
}
