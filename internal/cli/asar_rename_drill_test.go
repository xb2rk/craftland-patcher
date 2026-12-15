package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"craftland/internal/asar"
	"craftland/internal/asarbuild"
	"craftland/internal/release"
)

func TestAsarBuildDefaultDryRunLoadsReleaseSpecs(t *testing.T) {
	stock, err := release.FindStockAsar(false)
	if err != nil {
		t.Skip("stock ASAR unavailable:", err)
	}
	work := t.TempDir()
	out, extracted := filepath.Join(work, "candidate.asar"), filepath.Join(work, "extracted")
	code := asarBuild([]string{"--dry-run", "--base", stock, "--out", out, "--extracted-dir", extracted})
	if code != 0 {
		t.Fatalf("production dry-run exited %d", code)
	}
	for _, path := range []string{out, extracted} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("dry-run wrote %s (stat error: %v)", path, err)
		}
	}
}

// P7 drill (partial): a Studio update that only rehashes chunk file
// names must not break the production build. Rename three leaves in a
// stock copy (including the webpack runtime hash strings that point at
// one of them), then build the candidate from the chunk-addressed
// specs: resolution must find the renamed leaves by identity, not by
// the old literal names.
func TestBuildCandidateRenamedChunkHashes(t *testing.T) {
	stock, err := release.FindStockAsar(false)
	if err != nil {
		t.Skip("stock asar not available:", err)
	}
	raw, err := os.ReadFile(stock)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := asar.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	blobs, err := parsed.ExtractBlobs(raw)
	if err != nil {
		t.Fatal(err)
	}
	renames := map[string]string{
		"js/editorview.fb057455.js": "js/editorview.00000000.js",
		"js/gameview.ca581945.js":   "js/gameview.11111111.js",
		"js/common~GD.78a09702.js":  "js/common~GD.22222222.js",
		"js/common~EGD.b50e4727.js": "js/common~EGD.33333333.js",
		"js/common~E.09b29c2c.js":   "js/common~E.44444444.js",
	}
	for oldPath, newPath := range renames {
		if _, ok := blobs[oldPath]; !ok {
			t.Skipf("stock layout changed: %s absent", oldPath)
		}
		parsed.Order, blobs = renameLeaf(t, parsed.Header, parsed.Order, blobs, oldPath, newPath)
	}
	// The webpack runtime hash maps are duplicated across entry
	// leaves; a real rehash rewrites every copy. Mirror that here.
	for key, data := range blobs {
		data = bytes.ReplaceAll(data, []byte("78a09702"), []byte("22222222"))
		data = bytes.ReplaceAll(data, []byte("09b29c2c"), []byte("44444444"))
		blobs[key] = data
	}
	renamed, err := asar.Build(parsed.Header, parsed.Order, blobs, nil)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	renamedStock := filepath.Join(work, "app.asar.renamed")
	if err := os.WriteFile(renamedStock, renamed, 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	staging, err := asarbuild.StageCombined(root, work)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(work, "app.candidate.asar")
	if _, err := asarbuild.Build(asarbuild.Options{
		Root:         root,
		BasePath:     renamedStock,
		SpecsDir:     staging,
		OutPath:      out,
		Exclude:      []string{"cache-server-v2"},
		SyntaxCheck:  true,
		EnforceGates: true,
		NodeCheck:    nodeCheck,
		Log:          func(s string) { fmt.Println(s) },
	}); err != nil {
		t.Fatalf("renamed-hash build failed: %v", err)
	}
	candRaw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	cand, err := asar.Parse(candRaw)
	if err != nil {
		t.Fatal(err)
	}
	candBlobs, err := cand.ExtractBlobs(candRaw)
	if err != nil {
		t.Fatal(err)
	}
	patched, ok := candBlobs["js/editorview.00000000.js"]
	if !ok {
		t.Fatal("renamed editorview leaf missing from candidate")
	}
	if bytes.Equal(patched, blobs["js/editorview.00000000.js"]) {
		t.Fatal("candidate editorview leaf is unpatched stock")
	}
}

func renameLeaf(t *testing.T, header *asar.Object, order []string, blobs map[string][]byte, oldPath, newPath string) ([]string, map[string][]byte) {
	t.Helper()
	parts := strings.Split(oldPath, "/")
	parent := header
	for _, dir := range parts[:len(parts)-1] {
		files, _ := parent.Get("files").(*asar.Object)
		if files == nil {
			t.Fatalf("header has no files object above %s", oldPath)
		}
		next, _ := files.Get(dir).(*asar.Object)
		if next == nil {
			t.Fatalf("header missing directory %s", dir)
		}
		parent = next
	}
	files, _ := parent.Get("files").(*asar.Object)
	oldBase := parts[len(parts)-1]
	newBase := parts[len(parts)-1]
	if idx := strings.LastIndex(newPath, "/"); idx >= 0 {
		newBase = newPath[idx+1:]
	}
	node, ok := files.Vals[oldBase]
	if !ok {
		t.Fatalf("header leaf %s not found", oldPath)
	}
	for i, k := range files.Keys {
		if k == oldBase {
			files.Keys[i] = newBase
		}
	}
	files.Vals[newBase] = node
	delete(files.Vals, oldBase)
	for i, p := range order {
		if p == oldPath {
			order[i] = newPath
		}
	}
	blobs[newPath] = blobs[oldPath]
	delete(blobs, oldPath)
	return order, blobs
}
