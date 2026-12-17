package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveSynthetic(t *testing.T) {
	prevDir := writeSynth(t, synthPrev)
	u, err := buildUniverse(prevDir, "")
	if err != nil {
		t.Fatal(err)
	}
	// Lib graph + members visible by simple name
	if len(u.declsByName["Lib"]) == 0 {
		t.Fatal("Lib decl missing from universe")
	}
	if _, ok := u.memberIndex["Lib"]["SetCount"]; !ok {
		t.Fatal("Lib.SetCount member missing")
	}
	// alias head resolves via import alias table of Main.fcg
	// (resolveName is positional; use a huge pos outside any scope).
	// Universe keys are "project:" + slash path as walked (absolute here).
	mainKey := "project:" + filepath.ToSlash(filepath.Join(prevDir, "Main.fcg"))
	origin, ok := u.resolveName("Lib", mainKey, nil, 1<<30, "value")
	if !ok || origin != "import-alias" {
		t.Fatalf("alias head resolve = %q,%v", origin, ok)
	}
	// In type position `Lib` is still the import alias head.
	if origin, ok := u.resolveName("Lib", mainKey, nil, 1<<30, "type"); !ok || origin != "import-alias" {
		t.Fatalf("Lib type-position resolve = %q,%v", origin, ok)
	}
	// Unqualified project decl with no alias shadowing it.
	usesKey := "project:" + filepath.ToSlash(filepath.Join(prevDir, "Uses.fcg"))
	if origin, ok := u.resolveName("Widget", usesKey, nil, 1<<30, "type"); !ok || origin != "project:component" {
		t.Fatalf("Widget resolve = %q,%v", origin, ok)
	}
}

func TestResolveCorpusGate(t *testing.T) {
	root := os.Getenv("FC_TEST_INDEX_ROOT")
	builtin := os.Getenv("FC_TEST_BUILTIN_DIR")
	if root == "" {
		t.Skip("FC_TEST_INDEX_ROOT unset")
	}
	u, err := buildUniverse(root, builtin)
	if err != nil {
		t.Fatal(err)
	}
	if u.parseErrFiles != 0 {
		t.Fatalf("parseErrFiles = %d, want 0", u.parseErrFiles)
	}
	if len(u.declsByName) < 1000 {
		t.Fatalf("universe decls = %d, want >= 1000", len(u.declsByName))
	}
	t.Logf("universe decls=%d files=%d parseErrFiles=%d", len(u.declsByName), len(u.fileKeys), u.parseErrFiles)
}
