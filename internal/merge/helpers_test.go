package merge

import (
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/generation"
)

// Test helpers copied from the wrapper test suite (which keeps its
// own copies for the tests that stay there): writeTestFile was in
// wrapper fingerprint_test.go, pinLegacyProfile in wrapper
// staging_test.go. Adapted to internal/generation directly.

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pinLegacyProfile(t *testing.T) {
	t.Helper()
	prof := generation.Compatibility{Floor: 100000}
	if len(generation.Profiles) > 0 {
		prof = generation.Profiles[0]
	}
	aliases := make(map[uint64][]string, len(generation.BuiltinScalarTypeNames))
	for id, name := range generation.BuiltinScalarTypeNames {
		aliases[id] = []string{name}
	}
	ctx := &generation.Context{
		Profile: prof,
		Registry: generation.Registry{
			Types:       generation.BuiltinScalarTypeNames,
			TypeAliases: aliases,
			Roles:       prof.Roles,
		},
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	t.Cleanup(func() { generation.ProcessGeneration.CompareAndSwap(ctx, nil) })
}
