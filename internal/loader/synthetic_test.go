package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/asar"
	"craftland/internal/specs"
)

func TestGenerateSyntheticStockBuilds(t *testing.T) {
	dir := t.TempDir()
	specBody := `{
	  "id": "demo", "title": "Demo", "risk": "low",
	  "files": [
	    {"path": "js/a.js", "replacements": [
	      {"find": "alphaMarkerOne", "replace": "ALPHA", "count": 2},
	      {"find": "betaMarkerTwo", "replace": "BETA", "count": 1}
	    ]},
	    {"path": "js/b.js", "replacements": [
	      {"find": "gammaMarker", "replace": "GAMMA", "count": 1}
	    ]}
	  ]
	}`
	if err := os.WriteFile(filepath.Join(dir, "demo.spec.json"), []byte(specBody), 0o644); err != nil {
		t.Fatal(err)
	}
	stock, err := GenerateSyntheticStock(dir)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := asar.Parse(stock)
	if err != nil {
		t.Fatalf("synthetic stock must parse: %v", err)
	}
	blobs, err := parsed.ExtractBlobs(stock)
	if err != nil {
		t.Fatal(err)
	}
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	repls, _, _, err := specs.Apply(all, blobs, dir, nil)
	if err != nil {
		t.Fatalf("applying specs to synthetic stock must succeed: %v", err)
	}
	if !strings.Contains(string(repls["js/a.js"]), "ALPHA") || !strings.Contains(string(repls["js/a.js"]), "BETA") {
		t.Fatalf("replaced leaf missing markers: %q", repls["js/a.js"])
	}
	if !strings.Contains(string(repls["js/b.js"]), "GAMMA") {
		t.Fatalf("second leaf not replaced: %q", repls["js/b.js"])
	}
}

func TestGenerateSyntheticStockRejectsReplaceFile(t *testing.T) {
	dir := t.TempDir()
	body := `{"id":"rf","title":"t","risk":"low","files":[{"path":"js/a.js","replace_file":{"source":"x.js","sha256":"00"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "rf.spec.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateSyntheticStock(dir); err == nil || !strings.Contains(err.Error(), "replace_file") {
		t.Fatalf("replace_file must be refused, got %v", err)
	}
}
