package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"craftland/internal/asar"
	"craftland/internal/asarbuild"
	"craftland/internal/specs"
)

func writeGateFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gateStockAsar hand-builds a minimal stock asar holding blobs
// (js/<file> leaves only, as used by the gate fixtures) so the
// aux gates can be exercised through asarbuild.Build.
func gateStockAsar(t *testing.T, blobs map[string][]byte) []byte {
	t.Helper()
	var order []string
	for p := range blobs {
		order = append(order, p)
	}
	sort.Strings(order)
	jsFiles := asar.NewObject()
	for _, p := range order {
		parts := strings.Split(p, "/")
		if len(parts) != 2 || parts[0] != "js" {
			t.Fatalf("gate fixture leaf %s: only js/<file> leaves supported", p)
		}
		jsFiles.Set(parts[1], asar.NewObject())
	}
	jsObj := asar.NewObject()
	jsObj.Set("files", jsFiles)
	filesObj := asar.NewObject()
	filesObj.Set("js", jsObj)
	header := asar.NewObject()
	header.Set("files", filesObj)
	data, err := asar.Build(header, order, blobs, nil)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// buildWithGateStock builds a candidate from specsDir over a
// hand-built stock holding blobs, with production aux gates on.
func buildWithGateStock(t *testing.T, specsDir string, blobs map[string][]byte, synthetic bool) error {
	t.Helper()
	work := t.TempDir()
	stockPath := filepath.Join(work, "stock.asar")
	if err := os.WriteFile(stockPath, gateStockAsar(t, blobs), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := asarbuild.Build(asarbuild.Options{
		Root:         filepath.Dir(specsDir),
		BasePath:     stockPath,
		SpecsDir:     specsDir,
		OutPath:      filepath.Join(work, "out.asar"),
		SyntaxCheck:  false,
		Synthetic:    synthetic,
		EnforceGates: true,
		Log:          func(string) {},
	})
	return err
}

// The production candidate path enforces B7/B1 whenever the aux files
// are present beside the specs (staging copies them through), and
// stays permissive for ad-hoc spec dirs that lack them. Exercised
// through asarbuild.Build, which owns the moved gate implementation.
func TestEnforceAuxSpecGates(t *testing.T) {
	dir := t.TempDir()
	writeGateFile(t, dir, "s.spec.json", `{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"MARKERTOKEN","replace":"r","count":1}]}]}`)
	chunk := `77677:(e,t,n)=>{return "MARKERTOKEN"};`
	blobs := map[string][]byte{"js/a.js": []byte(chunk)}

	// No aux files: legacy permissive behavior.
	if err := buildWithGateStock(t, dir, blobs, false); err != nil {
		t.Fatalf("no aux files must pass: %v", err)
	}

	// B1 present and satisfied (declared patched, find inside span).
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"patched"}]}`)
	if err := buildWithGateStock(t, dir, blobs, false); err != nil {
		t.Fatalf("satisfied B1 must pass: %v", err)
	}
	// B1 present but the disposition names a chunk the hit does not
	// live in: hit goes missing and the entry goes stale -> fail.
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/other.js","moduleId":77677,"disposition":"patched"}]}`)
	if err := buildWithGateStock(t, dir, blobs, false); err == nil {
		t.Fatal("mis-addressed disposition accepted")
	}
	writeGateFile(t, dir, "signatures.json", `{"signatures":[{"id":"dc","moduleIds":[77677],"markers":["MARKERTOKEN"]}],"dispositions":[{"signature":"dc","chunk":"js/a.js","moduleId":77677,"disposition":"accepted-miss","reason":"documented"}]}`)

	// B7 present: correct hash passes, wrong hash fails. The find is
	// 11 chars (< 40), so the lint applies.
	writeGateFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256("MARKERTOKEN")+`","reason":"test"}]}`)
	if err := buildWithGateStock(t, dir, blobs, false); err != nil {
		t.Fatalf("allowlisted short find must pass: %v", err)
	}
	writeGateFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+specs.FindSHA256("OTHER")+`","reason":"stale entry"}]}`)
	if err := buildWithGateStock(t, dir, blobs, false); err == nil {
		t.Fatal("unallowlisted short find accepted")
	}
}
