package main

import (
	"os"
	"testing"
)

func TestModernAssemblyAndIndexedUpdate(t *testing.T) {
	exe := os.Getenv("FC_TEST_COMPILER")
	egen := os.Getenv("FC_TEST_PVZ_EDITORGEN")
	if exe == "" || egen == "" {
		t.Skip("set FC_TEST_COMPILER and FC_TEST_PVZ_EDITORGEN for stock replay")
	}
	_, contract, err := compilerContract(exe, egen)
	if err != nil {
		t.Fatal(err)
	}
	if !contract.TupleAssembly || !contract.IndexedUpdate {
		t.Skip("stock toolchain predates the modern assembly and indexed update ABI")
	}
	assets, output, editor := compileStockSources(t, exe, "testdata/modern_assembly", egen)
	compareGenerationCorpus(t, assets, output, editor, "")
}
