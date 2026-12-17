package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewCacheKeysWholeGeneration(t *testing.T) {
	tool := t.TempDir()
	stock := filepath.Join(tool, "compiler.exe")
	lib := filepath.Join(tool, "StdLibrary.fcc")
	in := previewInvocation{editor: t.TempDir(), output: t.TempDir(), debug: true}
	editorFile := filepath.Join(in.editor, "EditorGenLib.fcc")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(stock, "compiler")
	write(lib, "builtin declarations")
	write(filepath.Join(tool, "BuiltinSymbol.json"), "{}")
	write(editorFile, "generation")
	c := previewCache{emitter: "one emitter"}
	base := c.inputKey(in, stock, "source")
	if base == "" {
		t.Fatal("input key was not computed")
	}
	assertChanged := func(changed string) {
		t.Helper()
		if changed == "" || changed == base {
			t.Fatal("changed input kept its original key")
		}
	}
	assertChanged(c.inputKey(in, stock, "changed source"))
	in.debug = false
	assertChanged(c.inputKey(in, stock, "source"))
	in.debug = true
	write(filepath.Join(in.output, "StringCollection.json"), "{}")
	if got := c.inputKey(in, stock, "source"); got != base {
		t.Fatal("the editor string collection changed emitter identity")
	}
	write(lib, "changed builtin declarations")
	assertChanged(c.inputKey(in, stock, "source"))
	write(lib, "builtin declarations")
	write(editorFile, "same generation semantics with different bytes")
	assertChanged(c.inputKey(in, stock, "source"))
}
