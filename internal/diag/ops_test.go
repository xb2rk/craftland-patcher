package diag

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectStatus(t *testing.T) {
	root := t.TempDir()
	studio := t.TempDir()
	cache := t.TempDir()

	wrapperBytes := []byte("wrapper-exe")
	candidateBytes := []byte("combined-candidate")
	realBytes := []byte("real-compiler")
	manifest := map[string]any{
		"version": "9.9.9-test",
		"artifacts": map[string]any{
			"fccompile_wrapper":  map[string]any{"file": "out/bin/fccompile_wrapper.exe", "sha256": shaHex(wrapperBytes)},
			"app_asar_candidate": map[string]any{"file": "x", "sha256": shaHex(candidateBytes)},
			"app_asar_loader":    map[string]any{"file": "y", "sha256": shaHex([]byte("loader"))},
		},
		"stock": map[string]any{
			"app_asar":       map[string]any{"file": "s", "sha256": shaHex([]byte("stock"))},
			"fccompile_real": map[string]any{"file": "r", "sha256": shaHex(realBytes)},
		},
	}
	manData, _ := json.Marshal(manifest)
	writeFile(t, filepath.Join(root, "VERSION"), []byte("9.9.9-test\n"))
	writeFile(t, filepath.Join(root, "releases", "v9.9.9-test.json"), manData)

	releaseDir := filepath.Join(studio, "resources", "LocalData", "Utilities", "UGCLanguage", "release")
	writeFile(t, filepath.Join(releaseDir, "fccompile_external.exe"), wrapperBytes)
	writeFile(t, filepath.Join(releaseDir, "fccompile_external.real.exe"), realBytes)
	writeFile(t, filepath.Join(studio, "resources", "app.asar"), candidateBytes)
	patchmods := filepath.Join(studio, "resources", "LocalData", "Utilities", "_patchmods")
	writeFile(t, filepath.Join(patchmods, "manifest.json"), []byte(`{"version":1,"modules":[{"id":"warn-off"},{"id":"compile-dedupe"}]}`))
	writeFile(t, filepath.Join(cache, "snapshots", "a.bin"), []byte("12345"))
	writeFile(t, filepath.Join(cache, "shadow-v2.jsonl"), []byte("123"))

	rep, err := CollectStatus(root, studio, cache)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Version != "9.9.9-test" {
		t.Fatalf("version = %q", rep.Version)
	}
	found := map[string]string{}
	for _, a := range rep.Artifacts {
		found[a.Name] = a.State
	}
	if found["fccompile_wrapper (live)"] != "match" || found["app.asar (live)"] != "match" {
		t.Fatalf("states = %v", found)
	}
	if rep.AppAsarLive != "combined candidate" {
		t.Fatalf("appAsarLive = %q", rep.AppAsarLive)
	}
	if rep.RealExeState != "stock-match" {
		t.Fatalf("realExeState = %q", rep.RealExeState)
	}
	if !strings.Contains(rep.Patchmods, "warn-off") {
		t.Fatalf("patchmods = %q", rep.Patchmods)
	}
	if !rep.CacheExists || rep.CacheBytes != 8 {
		t.Fatalf("cache bytes = %d exists=%v, want 8 true", rep.CacheBytes, rep.CacheExists)
	}

	// DISABLE kill switch wins over a present manifest.
	writeFile(t, filepath.Join(patchmods, "DISABLE"), nil)
	rep2, err := CollectStatus(root, studio, cache)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rep2.Patchmods, "DISABLED") {
		t.Fatalf("patchmods after DISABLE = %q", rep2.Patchmods)
	}

	// Unknown app.asar (older/other build) classification.
	writeFile(t, filepath.Join(studio, "resources", "app.asar"), []byte("something-else"))
	rep3, err := CollectStatus(root, studio, cache)
	if err != nil {
		t.Fatal(err)
	}
	if rep3.AppAsarLive != "unknown (older/other build)" {
		t.Fatalf("unknown classification = %q", rep3.AppAsarLive)
	}
}

func TestParseShadowTail(t *testing.T) {
	data := []byte(strings.Join([]string{
		`{"ts":"t1","key12":"aaa111","verdict":"HIT","mode":"serve"}`,
		`not json at all`,
		`{"ts":"t2","key12":"bbb222","verdict":"PASS","mode":"serve","gates":[{"name":"reggate","pass":false,"reason":"hit:reggate"}]}`,
		`{"ts":"t3","key12":"aaa333","verdict":"baseline-stored","mode":"serve"}`,
		``,
	}, "\n"))
	all := ParseShadowTail(data, "", 2)
	if len(all) != 2 || all[0].TS != "t2" || all[1].TS != "t3" {
		t.Fatalf("tail 2 = %+v", all)
	}
	filtered := ParseShadowTail(data, "aaa", 10)
	if len(filtered) != 2 || filtered[0].Key12 != "aaa111" {
		t.Fatalf("filtered = %+v", filtered)
	}
	if got := ParseShadowTail(data, "zzz", 10); len(got) != 0 {
		t.Fatalf("no-match must be empty, got %+v", got)
	}
}

func TestCollectStatusMissingManifest(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "VERSION"), []byte("0.0.0\n"))
	if _, err := CollectStatus(root, t.TempDir(), ""); err == nil {
		t.Fatal("missing manifest must error")
	}
}
