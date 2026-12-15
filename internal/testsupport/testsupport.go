// Package testsupport holds test-only helpers shared across packages
// after the wrapper alias shims were deleted (refactor P2). It is
// imported only by *_test.go files; production code never imports it.
//
// Kept here (used by wrapper, merge, compwire, store and scunion
// tests): file writing, compwire.Msg fixture builders, generation
// pinning, and the minimal good-editorGen symbol fixture. The
// generation package's own tests cannot import this package (it
// imports generation, so that would be a cycle in test builds);
// they keep small local copies instead. Wrapper-bound helpers
// (staging harness, run fixtures, serveHitDirs) stay in
// internal/wrapper tests where their types live.
package testsupport

import (
	"os"
	"path/filepath"
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// WriteTestFile writes content to path, creating parent directories.
func WriteTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// WriteTestBytes is WriteTestFile for binary payloads.
func WriteTestBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// MsgOf builds a compwire.Msg from a field map (test fixture shorthand).
func MsgOf(fields map[int][]any) *compwire.Msg { return &compwire.Msg{V: fields} }

// VarDef builds a VarDef-shaped Msg fixture.
func VarDef(id, name string, typeID uint64, intVals ...uint64) *compwire.Msg {
	vv := MsgOf(map[int][]any{compwire.VarValueFieldIntValue: {}})
	for _, x := range intVals {
		vv.V[compwire.VarValueFieldIntValue] = append(vv.V[compwire.VarValueFieldIntValue], x)
	}
	return MsgOf(map[int][]any{
		compwire.VarDefFieldID:     {id},
		compwire.VarDefFieldName:   {name},
		compwire.VarDefFieldTypeID: {typeID},
		compwire.VarDefFieldValue:  {vv},
	})
}

// GoodSymbolJSON is the minimal parseable EditorGenSymbol.json carrying
// the given registration suffix. (Generation-package tests keep a
// local copy: importing this package from them would cycle.)
func GoodSymbolJSON(suffix string) string {
	return `{"NameSpace":{"Name":"NS"},"FileSpaces":[],"reg":"` +
		generation.RegistrationIDPrefix + suffix + `"}` + "\n"
}

// MakeGoodEgen writes a minimal good editorGen directory: the symbol
// above plus one .fcc stream file.
func MakeGoodEgen(t *testing.T, dir, suffix string) {
	t.Helper()
	WriteTestFile(t, filepath.Join(dir, generation.EditorGenSymbolName), GoodSymbolJSON(suffix))
	WriteTestFile(t, filepath.Join(dir, "stream.fcc"), "egen-stream-v1\n")
}

// PinLegacyProfile pins a generation.Context built from the reviewed
// profile[0] (builtin scalar types + roles) for tests exercising
// role/scalar resolution without a full toolchain fixture. It fails
// the test if a generation is already pinned.
func PinLegacyProfile(t *testing.T) {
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

// PinIntegrationGeneration pins a generation built from the genuine
// compiler named by FC_TEST_COMPILER against the given editorGen.
// Optional integration tests use it to exercise the same
// registry-backed validators as production.
func PinIntegrationGeneration(t *testing.T, editorGen string) *generation.Context {
	t.Helper()
	ctx, err := generation.NewGeneration(os.Getenv("FC_TEST_COMPILER"), editorGen)
	if err != nil {
		t.Fatalf("pin integration compiler (set FC_TEST_COMPILER): %v", err)
	}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already pinned")
	}
	t.Cleanup(func() { generation.ProcessGeneration.CompareAndSwap(ctx, nil) })
	return ctx
}
