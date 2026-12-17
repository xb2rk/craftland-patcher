package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestEmitGraphSynthetic(t *testing.T) {
	dir := writeSynth(t, synthPrev)
	idx := mustIndex(t, dir)
	bs := &builtinSymbol{TypesByName: map[string]uint64{"int": 3}}
	root, _, errs := parsePositioned(string(mustRead(filepath.Join(dir, "Lib.fcg"))))
	if errs != 0 {
		t.Fatalf("parse errors: %d", errs)
	}
	unresolved := map[string]bool{}
	g := emitGraphFile(idx.Files["Lib.fcg"], root, allocate(idx, 100010), bs, idx, unresolved)
	if g == nil || wire.MsgStr(g, wire.GraphFieldName) != "Lib" || len(unresolved) != 0 {
		t.Fatalf("invalid graph or unresolved operands: %v", unresolved)
	}
	vars := wire.MsgList(g, wire.GraphFieldVariables)
	if len(vars) != 1 || wire.MsgStr(vars[0], wire.VarDefFieldName) != "Count" {
		t.Fatal("missing Count variable")
	}
	fns := wire.MsgList(g, wire.GraphFieldFunctions)
	if len(fns) != 2 || wire.MsgStr(fns[1], wire.FuncCallerFieldName) != "SetCount" {
		t.Fatal("missing SetCount")
	}
	body := wire.MsgList(fns[1], wire.FuncCallerFieldSubCallerData)
	if len(body) != 1 || wire.MsgStr(body[0], wire.FuncCallerFieldName) != "Invoke SetSelfGraphProperty" {
		t.Fatal("missing resolved property assignment")
	}
	expectWireRoundTrip(t, g, "Graph", canonicalizer{})
}

func expectWireRoundTrip(t *testing.T, m *wire.Msg, schema string, c canonicalizer) {
	t.Helper()
	data, err := encodeCandidate(m, schema)
	if err != nil {
		t.Fatal(err)
	}
	a, errA := c.key(m, schema, "")
	b, errB := c.key(wire.DecodeMsg(data, schema), schema, "")
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		t.Fatalf("%s wire round trip differs: %v/%v", schema, errA, errB)
	}
}

func mustRead(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return b
}
