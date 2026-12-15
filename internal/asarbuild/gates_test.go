package asarbuild

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/specs"
)

func writeGateFile2(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Ported production-gate semantics: aux gates enforce when their files
// are present, synthetic inputs skip the span-based gates, and
// failures wrap the ErrStrict* sentinels.
func TestEnforceAuxSpecGatesSentinels(t *testing.T) {
	dir := t.TempDir()
	writeGateFile2(t, dir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"MARKERTOKEN","replace":"r","count":1}]}]}`)
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	chunk := `77677:(e,t,n)=>{return "MARKERTOKEN"};`
	blobs := map[string][]byte{"js/a.js": []byte(chunk)}

	// No aux files: legacy permissive behavior.
	if _, err := enforceAuxSpecGates(dir, all, blobs, false, &bytes.Buffer{}); err != nil {
		t.Fatalf("no aux files must pass: %v", err)
	}

	// B1 mis-addressed disposition: signature sentinel.
	writeGateFile2(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/other.js","moduleId":77677,"disposition":"patched"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false, &bytes.Buffer{}); !errors.Is(err, ErrStrictSignatures) {
		t.Fatalf("stale disposition must wrap ErrStrictSignatures, got: %v", err)
	}
	os.Remove(filepath.Join(dir, "signatures.json"))

	// B7 unallowlisted short find: anchor sentinel.
	writeGateFile2(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256("OTHER")+`","reason":"stale entry"}]}`)
	if _, err := enforceAuxSpecGates(dir, all, blobs, false, &bytes.Buffer{}); !errors.Is(err, ErrStrictAnchors) {
		t.Fatalf("unallowlisted short find must wrap ErrStrictAnchors, got: %v", err)
	}
	os.Remove(filepath.Join(dir, "anchor-allowlist.json"))

	// Dupscan uncovered candidate: dupes sentinel.
	dupDir := t.TempDir()
	writeGateFile2(t, dupDir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"x(\"MARKERTOKEN\")","replace":"r","count":1}]}]}`)
	dupAll, err := specs.LoadSpecs(dupDir)
	if err != nil {
		t.Fatal(err)
	}
	dupBlobs := map[string][]byte{
		"js/a.js": []byte(`x("MARKERTOKEN")`),
		"js/b.js": []byte(`y("MARKERTOKEN")`),
	}
	writeGateFile2(t, dupDir, "dupscan-allowlist.json", `{"entries":[]}`)
	if _, err := enforceAuxSpecGates(dupDir, dupAll, dupBlobs, false, &bytes.Buffer{}); !errors.Is(err, ErrStrictDupes) {
		t.Fatalf("uncovered candidate must wrap ErrStrictDupes, got: %v", err)
	}
	// Synthetic skips span gates on the same spanless input.
	synthDir := t.TempDir()
	writeGateFile2(t, synthDir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"MARKERTOKEN","replace":"r","count":1}]}]}`)
	synthAll, err := specs.LoadSpecs(synthDir)
	if err != nil {
		t.Fatal(err)
	}
	writeGateFile2(t, synthDir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"patched"}]}`)
	if _, err := enforceAuxSpecGates(synthDir, synthAll, map[string][]byte{"js/a.js": []byte("MARKERTOKEN")}, true, &bytes.Buffer{}); err != nil {
		t.Fatalf("synthetic must skip span gates: %v", err)
	}
}
