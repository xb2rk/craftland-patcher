package specs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSpec(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const validSpec = `{
  "id": "demo-spec",
  "title": "Demo",
  "risk": "low",
  "files": [
    {"path": "js/b.js", "replacements": [
      {"find": "ANCHOR", "replace": "PATCHED", "count": 2}
    ]}
  ]
}`

func TestValidateDirValidAndInvalid(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "demo.spec.json", validSpec)
	if errs := ValidateDir(dir); len(errs) != 0 {
		t.Fatalf("valid spec must pass, got %v", errs)
	}

	cases := map[string]string{
		"missing title": `{"id":"x","risk":"low","files":[{"path":"a","replacements":[{"find":"f","replace":"r","count":1}]}]}`,
		"empty find":    `{"id":"x","title":"t","risk":"low","files":[{"path":"a","replacements":[{"find":"","replace":"r","count":1}]}]}`,
		"missing count": `{"id":"x","title":"t","risk":"low","files":[{"path":"a","replacements":[{"find":"f","replace":"r"}]}]}`,
		"zero count":    `{"id":"x","title":"t","risk":"low","files":[{"path":"a","replacements":[{"find":"f","replace":"r","count":0}]}]}`,
		"both kinds":    `{"id":"x","title":"t","risk":"low","files":[{"path":"a","replacements":[{"find":"f","replace":"r","count":1}],"replace_file":{"source":"s","sha256":"h"}}]}`,
		"dup find":      `{"id":"x","title":"t","risk":"low","files":[{"path":"a","replacements":[{"find":"f","replace":"r","count":1},{"find":"f","replace":"r2","count":1}]}]}`,
	}
	for name, body := range cases {
		sub := t.TempDir()
		writeSpec(t, sub, "x.spec.json", body)
		if errs := ValidateDir(sub); len(errs) == 0 {
			t.Fatalf("%s: expected validation errors, got none", name)
		}
	}

	// Duplicate ids across files.
	dup := t.TempDir()
	writeSpec(t, dup, "a.spec.json", validSpec)
	writeSpec(t, dup, "b.spec.json", validSpec)
	errs := ValidateDir(dup)
	joined := strings.Join(errs, ";")
	if !strings.Contains(joined, "duplicate spec id") {
		t.Fatalf("duplicate id not reported: %v", errs)
	}
	// Same find in *different* file paths of one spec is allowed.
	okDir := t.TempDir()
	writeSpec(t, okDir, "x.spec.json", `{"id":"x","title":"t","risk":"low","files":[
		{"path":"a.js","replacements":[{"find":"f","replace":"r","count":1}]},
		{"path":"b.js","replacements":[{"find":"f","replace":"r","count":1}]}
	]}`)
	if errs := ValidateDir(okDir); len(errs) != 0 {
		t.Fatalf("same find across different paths must pass: %v", errs)
	}
}

func TestLoadSelectApply(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "b-demo.spec.json", validSpec)
	writeSpec(t, dir, "a-cache.spec.json", `{
	  "id": "cache-server-v2", "title": "Rejected", "risk": "high",
	  "files": [{"path": "js/b.js", "replacements": [{"find": "x", "replace": "y", "count": 1}]}]
	}`)
	all, err := LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if IDs(all)[0] != "cache-server-v2" {
		t.Fatalf("load order must be sorted by filename, got %v", IDs(all))
	}
	selected, skipped, err := Select(all, nil, []string{"cache-server-v2"})
	if err != nil || len(selected) != 1 || selected[0].ID != "demo-spec" {
		t.Fatalf("select exclude = %v skipped %v err %v", IDs(selected), skipped, err)
	}
	if len(DeniedSelected(all)) != 1 {
		t.Fatal("deny-list must flag cache-server-v2")
	}
	if _, _, err := Select(all, []string{"nope"}, nil); err == nil {
		t.Fatal("unknown id must error")
	}

	blobs := map[string][]byte{"js/b.js": []byte("ANCHOR x ANCHOR")}
	repls, patched, perSpec, err := Apply(selected, blobs, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(repls["js/b.js"]) != "PATCHED x PATCHED" {
		t.Fatalf("applied = %q", repls["js/b.js"])
	}
	if len(patched) != 1 || perSpec[0].Expected != 2 {
		t.Fatalf("patched=%v perSpec=%+v", patched, perSpec)
	}
	// Count mismatch surfaces the spec context.
	bad := []*Spec{{ID: "demo-spec", Files: []FileEntry{{Path: "js/b.js", Replacements: []Replacement{{Find: "ANCHOR", Replace: "P", Count: ptrInt(5)}}}}}}
	if _, _, _, err := Apply(bad, blobs, dir, nil); err == nil || !strings.Contains(err.Error(), "[demo-spec] js/b.js") {
		t.Fatalf("count mismatch error = %v", err)
	}
	// Unknown leaf path.
	ghost := []*Spec{{ID: "demo-spec", Files: []FileEntry{{Path: "js/nope.js", Replacements: []Replacement{{Find: "a", Replace: "b"}}}}}}
	if _, _, _, err := Apply(ghost, blobs, dir, nil); err == nil || !strings.Contains(err.Error(), "path not in stock asar") {
		t.Fatalf("unknown path error = %v", err)
	}
}

func ptrInt(n int) *int { return &n }

func TestApplyReplaceFilePin(t *testing.T) {
	repo := t.TempDir()
	srcRel := "blob.js"
	content := []byte("replacement blob bytes")
	if err := os.WriteFile(filepath.Join(repo, srcRel), content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	pin := hex.EncodeToString(sum[:])
	mkSpec := func(pin string) *Spec {
		return &Spec{ID: "rf", Files: []FileEntry{{Path: "js/b.js", ReplaceFile: &ReplaceFile{Source: srcRel, SHA256: pin}}}}
	}
	blobs := map[string][]byte{"js/b.js": []byte("stock")}
	repls, _, _, err := Apply([]*Spec{mkSpec(pin)}, blobs, repo, nil)
	if err != nil || string(repls["js/b.js"]) != string(content) {
		t.Fatalf("replace_file ok path = %q err %v", repls["js/b.js"], err)
	}
	if _, _, _, err := Apply([]*Spec{mkSpec("00" + pin[2:])}, blobs, repo, nil); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("bad pin must fail: %v", err)
	}
	if _, _, _, err := Apply([]*Spec{mkSpec("")}, blobs, repo, nil); err == nil || !strings.Contains(err.Error(), "pin missing") {
		t.Fatalf("missing pin must fail: %v", err)
	}
}

func TestSpecFormatVersioning(t *testing.T) {
	// Absent format and format 1 are accepted; future formats refuse.
	for name, body := range map[string]string{
		"absent":  validSpec,
		"format1": strings.Replace(validSpec, `"id":`, `"format":1,"id":`, 1),
	} {
		dir := t.TempDir()
		writeSpec(t, dir, "x.spec.json", body)
		if errs := ValidateDir(dir); len(errs) != 0 {
			t.Fatalf("%s must validate: %v", name, errs)
		}
		if _, err := LoadSpecs(dir); err != nil {
			t.Fatalf("%s must load: %v", name, err)
		}
	}
	dir := t.TempDir()
	writeSpec(t, dir, "x.spec.json", strings.Replace(validSpec, `"id":`, `"format":2,"id":`, 1))
	if errs := ValidateDir(dir); len(errs) == 0 {
		t.Fatal("format 2 must fail validation")
	}
	if _, err := LoadSpecs(dir); err == nil {
		t.Fatal("format 2 must fail load")
	}
}

func TestSpecJSONRoundTripShape(t *testing.T) {
	// Guards the wire shape the builder consumes (replacement count is
	// a pointer so absence stays distinguishable from 0).
	var s Spec
	if err := json.Unmarshal([]byte(validSpec), &s); err != nil {
		t.Fatal(err)
	}
	if s.Files[0].Replacements[0].CountOrDefault() != 2 {
		t.Fatal("count not decoded")
	}
	var s2 Spec
	if err := json.Unmarshal([]byte(`{"id":"x","files":[{"path":"a","replacements":[{"find":"f","replace":"r"}]}]}`), &s2); err != nil {
		t.Fatal(err)
	}
	if s2.Files[0].Replacements[0].Count != nil {
		t.Fatal("absent count must stay nil")
	}
	if s2.Files[0].ReplaceFile != nil {
		t.Fatal("absent replace_file must stay nil")
	}
}
