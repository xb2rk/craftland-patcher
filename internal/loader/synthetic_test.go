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

// Synthetic leaves are physical files resolvable through the
// production resolver (chunk:/name:/literal), with a minimal webpack
// runtime map published for chunk:<id> selectors.
func TestGenerateSyntheticStockResolvesSelectors(t *testing.T) {
	dir := t.TempDir()
	body := `{"id":"demo","title":"t","risk":"low","files":[
		{"path":"background.js","replacements":[{"find":"alphaMarkerOne","replace":"ALPHA","count":1}]},
		{"path":"chunk:4311","replacements":[{"find":"betaMarkerTwo","replace":"BETA","count":1}]},
		{"path":"name:editorview","replacements":[{"find":"gammaMarker","replace":"GAMMA","count":1}]}
	]}`
	if err := os.WriteFile(filepath.Join(dir, "demo.spec.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	stock, err := GenerateSyntheticStock(dir)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := asar.Parse(stock)
	if err != nil {
		t.Fatal(err)
	}
	blobs, err := parsed.ExtractBlobs(stock)
	if err != nil {
		t.Fatal(err)
	}
	chunks, err := specs.ChunkMap(blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) == 0 {
		t.Fatal("synthetic runtime map not published (ChunkMap empty)")
	}
	for _, authored := range []string{"background.js", "chunk:4311", "name:editorview"} {
		leaf, err := specs.ResolvePath(authored, blobs, chunks)
		if err != nil {
			t.Fatalf("ResolvePath(%s): %v", authored, err)
		}
		if _, ok := blobs[leaf]; !ok {
			t.Fatalf("resolved leaf %s for %s missing from synthetic blobs %v", leaf, authored, keysOf(blobs))
		}
		if strings.HasPrefix(authored, "chunk:") && !strings.HasPrefix(leaf, "js/") {
			t.Fatalf("chunk leaf must be physical js/ path, got %s", leaf)
		}
	}
	// The full builder pipeline applies cleanly over the fixture.
	all, err := specs.LoadSpecs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := specs.Apply(all, blobs, dir, nil); err != nil {
		t.Fatalf("Apply over synthetic fixture: %v", err)
	}
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Chained finds: the second spec's find is created by the first
// spec's replace plus the following stock text (trial-export ->
// trial-r16 shape). The generator must complete it by suffix only,
// or the first find would count twice at builder time.
func TestGenerateSyntheticStockChainedFinds(t *testing.T) {
	dir := t.TempDir()
	body := `{"id":"demo","title":"t","risk":"low","files":[
		{"path":"js/a.js","replacements":[
			{"find":"async Compile(e=!1,t=!0){","replace":"async __fcAuto(){return this.Compile(!1,!0)}async Compile(e=!1,t=!0){","count":1},
			{"find":"return this.Compile(!1,!0)}async Compile(e=!1,t=!0){if(this.isCompiling)return Ha.o6;","replace":"patched-r16","count":1}
		]}
	]}`
	if err := os.WriteFile(filepath.Join(dir, "demo.spec.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	stock, err := GenerateSyntheticStock(dir)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := asar.Parse(stock)
	if err != nil {
		t.Fatal(err)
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
		t.Fatalf("builder over chained synthetic stock: %v", err)
	}
	out := string(repls["js/a.js"])
	if !strings.Contains(out, "patched-r16") || !strings.Contains(out, "__fcAuto") {
		t.Fatalf("chained replaces missing in output: %q", out)
	}
}
