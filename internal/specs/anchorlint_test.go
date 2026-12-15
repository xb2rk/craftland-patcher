package specs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func specWithShortFinds() []*Spec {
	s := &Spec{ID: "s1"}
	e := FileEntry{Path: "js/a.js"}
	e.Replacements = append(e.Replacements,
		Replacement{Find: "shortfind", Replace: "r", Count: ptrInt(1)},
		Replacement{Find: strings.Repeat("longenoughfind", 4), Replace: "r", Count: ptrInt(1)},
	)
	s.Files = []FileEntry{e}
	return []*Spec{s}
}

func TestLintAnchorsAllowlist(t *testing.T) {
	selected := specWithShortFinds()
	if got := CountShortAnchors(selected, AnchorLintMinLen); got != 1 {
		t.Fatalf("short count = %d, want 1", got)
	}
	// No allowlist: the short find is flagged, the long one is not.
	issues := LintAnchors(selected, nil, AnchorLintMinLen)
	if len(issues) != 1 || issues[0].SpecID != "s1" || issues[0].Index != 0 || issues[0].Length != 9 {
		t.Fatalf("issues = %+v", issues)
	}
	// Correct hash entry (keyed spec+path+sha256) clears it.
	allow := []AnchorAllowEntry{{SpecID: "s1", Path: "js/a.js", FindSHA256: FindSHA256("shortfind"), Reason: "test exemption"}}
	if issues := LintAnchors(selected, allow, AnchorLintMinLen); len(issues) != 0 {
		t.Fatalf("allowlisted find still flagged: %+v", issues)
	}
	// Editing the grandfathered anchor invalidates the entry: the new
	// text hashes differently and must be flagged again.
	edited := specWithShortFinds()
	edited[0].Files[0].Replacements[0].Find = "shortfind!"
	if issues := LintAnchors(edited, allow, AnchorLintMinLen); len(issues) != 1 {
		t.Fatalf("edited anchor inherited exemption: %+v", issues)
	}
	// Wrong path spelling also misses (entries bind authored path).
	badPath := []AnchorAllowEntry{{SpecID: "s1", Path: "js/other.js", FindSHA256: FindSHA256("shortfind"), Reason: "x"}}
	if issues := LintAnchors(selected, badPath, AnchorLintMinLen); len(issues) != 1 {
		t.Fatalf("wrong-path exemption accepted: %+v", issues)
	}
}

func writeAuxFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAnchorAllowlistValidation(t *testing.T) {
	dir := t.TempDir()
	if _, present, err := LoadAnchorAllowlist(dir); err != nil || present {
		t.Fatalf("missing file: present=%v err=%v", present, err)
	}
	writeAuxFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+FindSHA256("shortfind")+`","reason":"ok"}]}`)
	entries, present, err := LoadAnchorAllowlist(dir)
	if err != nil || !present || len(entries) != 1 {
		t.Fatalf("valid file: entries=%v present=%v err=%v", entries, present, err)
	}
	// Missing reason is a schema error (unexplained exemptions are
	// exactly what B7 exists to surface).
	writeAuxFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+FindSHA256("shortfind")+`"}]}`)
	if _, _, err := LoadAnchorAllowlist(dir); err == nil {
		t.Fatal("missing reason accepted")
	}
	// Bad hash shape and duplicates are errors.
	writeAuxFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"xyz","reason":"ok"}]}`)
	if _, _, err := LoadAnchorAllowlist(dir); err == nil {
		t.Fatal("bad hash accepted")
	}
	dup := `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"` + FindSHA256("shortfind") + `","reason":"ok"},{"specId":"s1","path":"js/a.js","findSha256":"` + FindSHA256("shortfind") + `","reason":"again"}]}`
	writeAuxFile(t, dir, "anchor-allowlist.json", dup)
	if _, _, err := LoadAnchorAllowlist(dir); err == nil {
		t.Fatal("duplicate entry accepted")
	}
	// Unknown fields are rejected so typos cannot disable the gate.
	writeAuxFile(t, dir, "anchor-allowlist.json", `{"entries":[{"specId":"s1","path":"js/a.js","findSha256":"`+FindSHA256("shortfind")+`","reason":"ok","bogus":1}]}`)
	if _, _, err := LoadAnchorAllowlist(dir); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestLoadSpecsSkipsAuxFiles(t *testing.T) {
	dir := t.TempDir()
	writeAuxFile(t, dir, "x.spec.json", `{"id":"x","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"abc","replace":"d","count":1}]}]}`)
	writeAuxFile(t, dir, "signatures.json", `{"signatures":[{"id":"s","moduleIds":[1],"markers":["m"]}],"dispositions":[]}`)
	writeAuxFile(t, dir, "anchor-allowlist.json", `{"entries":[]}`)
	writeAuxFile(t, dir, "dupscan-allowlist.json", `{"entries":[]}`)
	writeAuxFile(t, dir, "active.json", `{"selected":["x"]}`)
	all, err := LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].ID != "x" {
		t.Fatalf("LoadSpecs must skip aux json files, got %+v", IDs(all))
	}
	if errs := ValidateDir(dir); len(errs) != 0 {
		t.Fatalf("ValidateDir = %v", errs)
	}
}
