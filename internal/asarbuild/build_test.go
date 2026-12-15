package asarbuild_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"craftland/internal/asarbuild"
	"craftland/internal/loader"
)

const syntheticSpec = `{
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

// syntheticFixture builds a one-spec specs dir plus a synthetic stock
// asar for it (via internal/loader, as the cli verify drill does).
func syntheticFixture(t *testing.T) (root, specsDir, basePath string, stock []byte) {
	t.Helper()
	root = t.TempDir()
	specsDir = filepath.Join(root, "specs")
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(specsDir, "demo.spec.json"), syntheticSpec)
	stock, err := loader.GenerateSyntheticStock(specsDir)
	if err != nil {
		t.Fatal(err)
	}
	basePath = filepath.Join(root, "stock.asar")
	if err := os.WriteFile(basePath, stock, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, specsDir, basePath, stock
}

func TestBuildSynthetic(t *testing.T) {
	root, specsDir, basePath, stock := syntheticFixture(t)
	outPath := filepath.Join(root, "out", "app.candidate.asar")
	var logs []string
	res, err := asarbuild.Build(asarbuild.Options{
		Root:         root,
		BasePath:     basePath,
		SpecsDir:     specsDir,
		OutPath:      outPath,
		Synthetic:    true,
		EnforceGates: true,
		SyntaxCheck:  false,
		Log:          func(s string) { logs = append(logs, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	stockSum := sha256.Sum256(stock)
	if res.StockSHA256 != hex.EncodeToString(stockSum[:]) {
		t.Fatalf("StockSHA256 = %s", res.StockSHA256)
	}
	if want := []string{"demo"}; !reflect.DeepEqual(res.SpecIDs, want) {
		t.Fatalf("SpecIDs = %v, want %v", res.SpecIDs, want)
	}
	if len(res.PerSpec) != 1 || res.PerSpec[0].ID != "demo" || res.PerSpec[0].Expected != 4 {
		t.Fatalf("PerSpec = %+v", res.PerSpec)
	}
	if want := []string{"js/a.js", "js/b.js"}; !reflect.DeepEqual(res.PatchedLeaves, want) {
		t.Fatalf("PatchedLeaves = %v, want %v", res.PatchedLeaves, want)
	}
	if res.CandidatePath != outPath {
		t.Fatalf("CandidatePath = %s, want %s", res.CandidatePath, outPath)
	}
	cand, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	candSum := sha256.Sum256(cand)
	if res.CandidateSHA256 != hex.EncodeToString(candSum[:]) {
		t.Fatalf("CandidateSHA256 = %s, file hashes to %x", res.CandidateSHA256, candSum)
	}
	if res.ExtractedDir == "" {
		t.Fatal("ExtractedDir must be set on a real build")
	}
	extracted, err := os.ReadFile(filepath.Join(res.ExtractedDir, "js", "a.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(extracted), "ALPHA") || !strings.Contains(string(extracted), "BETA") {
		t.Fatalf("extracted leaf missing replacements: %q", extracted)
	}
	// Root fixture has no asar/runtime: runtime staging skips silently.
	if res.RuntimeDir != "" || len(res.Runtime) != 0 {
		t.Fatalf("expected empty runtime inventory without asar-loader, got dir=%q inv=%v", res.RuntimeDir, res.Runtime)
	}
}

func TestBuildSyntheticDryRunMatchesRealBuild(t *testing.T) {
	root, specsDir, basePath, _ := syntheticFixture(t)
	outPath := filepath.Join(root, "out", "app.candidate.asar")

	real, err := asarbuild.Build(asarbuild.Options{
		Root: root, BasePath: basePath, SpecsDir: specsDir, OutPath: outPath,
		Synthetic: true, EnforceGates: true, Log: func(string) {},
	})
	if err != nil {
		t.Fatal(err)
	}

	dryOut := filepath.Join(root, "dry", "app.candidate.asar")
	var gotLabel string
	var gotLeaves int
	dry, err := asarbuild.Build(asarbuild.Options{
		Root: root, BasePath: basePath, SpecsDir: specsDir, OutPath: dryOut,
		Synthetic: true, EnforceGates: false, DryRun: true, SyntaxCheck: true,
		Log: func(string) {},
		NodeCheck: func(repls map[string][]byte, label string) error {
			gotLabel = label
			gotLeaves = len(repls)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotLabel != "dry-run (in-memory)" {
		t.Fatalf("dry-run node check label = %q", gotLabel)
	}
	if gotLeaves == 0 {
		t.Fatal("dry-run node check received no patched leaves")
	}
	if dry.CandidateSHA256 != real.CandidateSHA256 {
		t.Fatalf("dry-run SHA %s != real build SHA %s", dry.CandidateSHA256, real.CandidateSHA256)
	}
	if dry.ExtractedDir != "" {
		t.Fatalf("dry-run ExtractedDir = %q, want empty", dry.ExtractedDir)
	}
	if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote candidate (stat err: %v)", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dryOut), "extracted")); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote extracted dir (stat err: %v)", err)
	}
}

// CLI-mode strict anchors: a short find without an allowlist entry
// fails with ErrStrictAnchors (the old exit-2 path), before any stock
// read.
func TestBuildCLIStrictAnchorsSentinel(t *testing.T) {
	root := t.TempDir()
	specsDir := filepath.Join(root, "specs")
	writeFixtureFile(t, filepath.Join(specsDir, "s.spec.json"),
		`{"id":"s1","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"shorty","replace":"r","count":1}]}]}`)
	writeFixtureFile(t, filepath.Join(specsDir, "anchor-allowlist.json"), `{"entries":[]}`)

	_, err := asarbuild.Build(asarbuild.Options{
		Root: root, BasePath: filepath.Join(root, "no-stock.asar"), SpecsDir: specsDir,
		OutPath: filepath.Join(root, "out.asar"), StrictAnchors: true, Log: func(string) {},
	})
	if !errors.Is(err, asarbuild.ErrStrictAnchors) {
		t.Fatalf("expected ErrStrictAnchors, got: %v", err)
	}
}

// CLI-mode deny-list: cache-server-v2 is refused unless AllowRejected.
func TestBuildCLIDenyList(t *testing.T) {
	root := t.TempDir()
	specsDir := filepath.Join(root, "specs")
	writeFixtureFile(t, filepath.Join(specsDir, "c.spec.json"),
		`{"id":"cache-server-v2","title":"t","risk":"low","files":[{"path":"js/a.js","replacements":[{"find":"cacheMarkerToken","replace":"r","count":1}]}]}`)

	_, err := asarbuild.Build(asarbuild.Options{
		Root: root, BasePath: filepath.Join(root, "no-stock.asar"), SpecsDir: specsDir,
		OutPath: filepath.Join(root, "out.asar"), Log: func(string) {},
	})
	if err == nil || !strings.Contains(err.Error(), "cache-server-v2") || !strings.Contains(err.Error(), "ADR-004") {
		t.Fatalf("deny-listed build must be refused naming the spec, got: %v", err)
	}
}
