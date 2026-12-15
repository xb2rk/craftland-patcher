package loader

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"craftland/internal/asar"
)

// makeStockAsar builds a synthetic stock asar from leaf contents.
func makeStockAsar(t *testing.T, leaves map[string][]byte) []byte {
	t.Helper()
	paths := make([]string, 0, len(leaves))
	for p := range leaves {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	rootFiles := asar.NewObject()
	for _, p := range paths {
		parts := strings.Split(p, "/")
		node := rootFiles
		for _, dir := range parts[:len(parts)-1] {
			child, ok := node.Get(dir).(*asar.Object)
			if !ok {
				child = asar.NewObject()
				child.Set("files", asar.NewObject())
				node.Set(dir, child)
			}
			node = child.Get("files").(*asar.Object)
		}
		leaf := asar.NewObject()
		leaf.Set("size", nil)
		leaf.Set("offset", "0")
		node.Set(parts[len(parts)-1], leaf)
	}
	header := asar.NewObject()
	header.Set("files", rootFiles)
	out, err := asar.Build(header, paths, leaves, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func loaderFixture(t *testing.T) (loaderDir, stockPath, specPath string) {
	t.Helper()
	loaderDir = t.TempDir()
	for name, content := range map[string]string{
		// Snippet fixtures carry the guard strings VerifyCandidate
		// asserts on, as comments (the real snippets carry them as code).
		"snippets/main-loader.js":     "/*main _patchmods manifest.json DISABLE manifest unparseable __patchLoaderMainV2 main: no _patchmods manifest found main: DISABLE present wrapProtocol*/\n(function(){})();\n",
		"snippets/renderer-loader.js": "/*renderer _patchmods manifest.json DISABLE manifest unparseable __patchLoaderRendererV2 __patchWR 987654 renderer: no _patchmods manifest found renderer: DISABLE present webpackChunkFE*/\n(function(){})();\n",
	} {
		p := filepath.Join(loaderDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	specBytes, err := GenerateSpec(loaderDir, DefaultAnchors, nil)
	if err != nil {
		t.Fatal(err)
	}
	specPath = filepath.Join(loaderDir, "specs", "loader.spec.json")
	if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, specBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	stock := makeStockAsar(t, map[string][]byte{
		"background.js":             []byte(DefaultAnchors[0].Find + "}}})();"),
		"js/editorview.fb057455.js": []byte(DefaultAnchors[1].Find + "}}})();"),
		"js/gameview.ca581945.js":   []byte(DefaultAnchors[2].Find + "}}})();"),
		"js/index.6f5d739f.js":      []byte(DefaultAnchors[3].Find + "}}})();"),
		"js/other.js":               []byte("var other = 1;"),
	})
	stockPath = filepath.Join(loaderDir, "stock.asar")
	if err := os.WriteFile(stockPath, stock, 0o644); err != nil {
		t.Fatal(err)
	}
	return loaderDir, stockPath, specPath
}

func TestBuildAndVerifyCandidate(t *testing.T) {
	loaderDir, stockPath, specPath := loaderFixture(t)
	studioDir := t.TempDir()
	candidate := filepath.Join(loaderDir, "out", "app.loader-dedupe.asar")
	var buildOut bytes.Buffer
	if err := BuildCandidate(BuildOptions{
		LoaderDir: loaderDir, BasePath: stockPath, SpecPath: specPath,
		OutPath: candidate, StudioDir: studioDir, Out: &buildOut,
	}); err != nil {
		t.Fatalf("BuildCandidate: %v\n%s", err, buildOut.String())
	}
	if !strings.Contains(buildOut.String(), "PATCH BUILD OK") {
		t.Fatalf("missing PATCH BUILD OK:\n%s", buildOut.String())
	}

	var anchorOut bytes.Buffer
	if err := VerifyAnchors(AnchorsOptions{StockPath: stockPath, SpecPath: specPath, Out: &anchorOut}); err != nil {
		t.Fatalf("VerifyAnchors: %v\n%s", err, anchorOut.String())
	}

	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not available for candidate verify")
	}
	report := filepath.Join(loaderDir, "out", "verify-report.json")
	var verifyOut bytes.Buffer
	if err := VerifyCandidate(VerifyOptions{
		LoaderDir: loaderDir, StockPath: stockPath, CandidatePath: candidate,
		SpecPath: specPath, ReportPath: report, Out: &verifyOut,
	}); err != nil {
		t.Fatalf("VerifyCandidate: %v\n%s", err, verifyOut.String())
	}
	if !strings.Contains(verifyOut.String(), "VERIFY-CANDIDATE2 OK: 19/19") {
		t.Fatalf("expected 11/11 checks:\n%s", verifyOut.String())
	}
	if _, err := os.Stat(report); err != nil {
		t.Fatalf("report not written: %v", err)
	}
}

func TestBuildCandidateGuards(t *testing.T) {
	loaderDir, stockPath, specPath := loaderFixture(t)
	studioDir := t.TempDir()
	opts := BuildOptions{LoaderDir: loaderDir, BasePath: stockPath, SpecPath: specPath, StudioDir: studioDir, Out: &bytes.Buffer{}}

	opts.OutPath = filepath.Join(studioDir, "resources", "app.asar")
	if err := BuildCandidate(opts); err == nil || !strings.Contains(err.Error(), "live install") {
		t.Fatalf("out inside studio must refuse, got %v", err)
	}
	opts.OutPath = filepath.Join(t.TempDir(), "escape.asar")
	if err := BuildCandidate(opts); err == nil || !strings.Contains(err.Error(), "outside prototype root") {
		t.Fatalf("out outside loader root must refuse, got %v", err)
	}
	// Non-loader spec id refuses.
	badSpec := filepath.Join(loaderDir, "specs", "bad.json")
	body := fmt.Sprintf(`{"id":"other","title":"t","risk":"low","files":[{"path":"background.js","replacements":[{"find":"%s","replace":"x","count":1}]}]}`, regexpEscape(DefaultAnchors[0].Find))
	if err := os.WriteFile(badSpec, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	opts.SpecPath = badSpec
	opts.OutPath = filepath.Join(loaderDir, "out", "x.asar")
	if err := BuildCandidate(opts); err == nil || !strings.Contains(err.Error(), "non-loader spec id") {
		t.Fatalf("non-loader spec must refuse, got %v", err)
	}
}

func regexpEscape(s string) string {
	// JSON-escape the anchor for embedding in the test spec body.
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return r.Replace(s)
}

func TestVerifyAnchorsFailure(t *testing.T) {
	loaderDir := t.TempDir()
	stock := makeStockAsar(t, map[string][]byte{
		"background.js": []byte(DefaultAnchors[0].Find + DefaultAnchors[0].Find),
	})
	stockPath := filepath.Join(loaderDir, "stock.asar")
	if err := os.WriteFile(stockPath, stock, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(loaderDir, "spec.json")
	find := regexpEscape(DefaultAnchors[0].Find)
	body := fmt.Sprintf(`{"id":"loader","title":"t","risk":"medium","files":[{"path":"background.js","replacements":[{"find":"%s","replace":"x","count":1}]}]}`, find)
	if err := os.WriteFile(specPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := VerifyAnchors(AnchorsOptions{StockPath: stockPath, SpecPath: specPath, Out: &out})
	if err == nil || !strings.Contains(err.Error(), "ANCHOR VERIFY FAILED") {
		t.Fatalf("duplicate anchor must fail verify, got %v\n%s", err, out.String())
	}
}
