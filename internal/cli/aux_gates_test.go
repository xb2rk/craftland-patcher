package cli

import (
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/specs"
)

func writeGateFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The production candidate path enforces B7/B1 whenever the aux files
// are present beside the specs (staging copies them through), and
// stays permissive for ad-hoc spec dirs that lack them.
func TestEnforceAuxSpecGates(t *testing.T) {
	dir := t.TempDir()
	writeGateFile(t, dir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"MARKERTOKEN","replace":"r","count":1}]}]}`)
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	chunk := `77677:(e,t,n)=>{return "MARKERTOKEN"};`
	blobs := map[string][]byte{"js/a.js": []byte(chunk)}

	// No aux files: legacy permissive behavior.
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err != nil {
		t.Fatalf("no aux files must pass: %v", err)
	}

	// B1 present and satisfied (declared patched, find inside span).
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"patched"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err != nil {
		t.Fatalf("satisfied B1 must pass: %v", err)
	}
	// B1 present but the disposition names a chunk the hit does not
	// live in: hit goes missing and the entry goes stale -> fail.
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/other.js","moduleId":77677,"disposition":"patched"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err == nil {
		t.Fatal("mis-addressed disposition accepted")
	}
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"accepted-miss","reason":"documented"}]}`)

	// B7 present: correct hash passes, wrong hash fails. The find is
	// 11 chars (< 40), so the lint applies.
	writeGateFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256("MARKERTOKEN")+`","reason":"test"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err != nil {
		t.Fatalf("allowlisted short find must pass: %v", err)
	}
	writeGateFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256("OTHER")+`","reason":"stale entry"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false); err == nil {
		t.Fatal("unallowlisted short find accepted")
	}
}
