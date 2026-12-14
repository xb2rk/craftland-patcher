package loader

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateSpecShape(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "snippets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snippets", "s.js"), []byte("\n  SNIP();  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := GenerateSpec(dir, []Anchor{{Path: "background.js", Find: "ANCHOR", SnippetFile: "snippets/s.js", Label: "M1"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		ID    string `json:"id"`
		Files []struct {
			Path         string `json:"path"`
			Replacements []struct {
				Find    string `json:"find"`
				Replace string `json:"replace"`
				Count   int    `json:"count"`
			} `json:"replacements"`
		} `json:"files"`
	}
	if err := json.Unmarshal(out, &spec); err != nil {
		t.Fatal(err)
	}
	if spec.ID != "loader" || len(spec.Files) != 1 {
		t.Fatalf("spec = %+v", spec)
	}
	r := spec.Files[0].Replacements[0]
	if r.Find != "ANCHOR" || r.Replace != "SNIP();;ANCHOR" || r.Count != 1 {
		t.Fatalf("replacement = %+v", r)
	}
	if !strings.HasSuffix(string(out), "}\n") || strings.Contains(string(out), `\u003c`) {
		t.Fatal("output must be indent-2 JSON with HTML escaping off and trailing newline")
	}
}

func TestGenerateSpecMissingSnippet(t *testing.T) {
	if _, err := GenerateSpec(t.TempDir(), DefaultAnchors, nil); err == nil {
		t.Fatal("missing snippet must error")
	}
}
