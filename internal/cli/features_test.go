package cli

import (
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/asarbuild"
)

func copyStagingFixture(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Staging must reject a tree missing a required (promoted) spec:
// the automatic HUD guard (trial-r16) is on the required-features
// list checked by asarbuild.StageCombined. Build a minimal fake
// repo root carrying every real spec except trial-r16 and require
// StageCombined to fail.
func TestReleaseFeatures(t *testing.T) {
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	fake := t.TempDir()
	specsSrc := filepath.Join(root, "asar-patches", "specs")
	specsDst := filepath.Join(fake, "asar-patches", "specs")
	entries, err := filepath.Glob(filepath.Join(specsSrc, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range entries {
		copyStagingFixture(t, src, filepath.Join(specsDst, filepath.Base(src)))
	}
	trials, err := filepath.Glob(filepath.Join(specsSrc, "trials", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range trials {
		if filepath.Base(src) == "trial-r16.spec.json" {
			continue
		}
		copyStagingFixture(t, src, filepath.Join(specsDst, "trials", filepath.Base(src)))
	}
	copyStagingFixture(t,
		filepath.Join(root, "asar-loader", "specs", "loader.spec.json"),
		filepath.Join(fake, "asar-loader", "specs", "loader.spec.json"))
	if _, err := asarbuild.StageCombined(fake, t.TempDir()); err == nil {
		t.Fatal("missing automatic HUD guard (trial-r16) not rejected by staging")
	}
}
