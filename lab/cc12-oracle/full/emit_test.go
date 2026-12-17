package main

import (
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestEmitAssemblySynthetic(t *testing.T) {
	idx := mustIndex(t, writeSynth(t, synthPrev))
	ctx := &emitCtx{
		file: "Comp.fcc", alloc: allocate(idx, 100010), unresolved: map[string]bool{},
		bs: &builtinSymbol{TypesByName: map[string]uint64{"int": 3, "string": 5}},
	}
	asm := emitAssemblyForFile(idx.Files["Comp.fcc"], ctx)
	if asm == nil || wire.MsgStr(asm, 5) != "./Assets/Comp.fcc" || len(ctx.unresolved) != 0 {
		t.Fatalf("invalid assembly or unresolved declarations: %v", ctx.unresolved)
	}
	tree := wire.MsgFirst(asm, wire.AssemblyFieldCustomTypeMap)
	types := wire.MsgList(tree, wire.TypeTreeFieldTypeMap)
	if len(types) != 1 || wire.MsgStr(types[0], wire.UgcTypeFieldName) != "Widget" {
		t.Fatal("missing Widget component type")
	}
	ids, err := assemblyBindings(map[string]*wire.Msg{"Comp.fcc": asm})
	if err != nil || !sameBindingNames(ids[propSpace], map[uint64]string{1: "Widget.Value", 2: "Widget.Label"}) {
		t.Fatalf("unexpected component properties: %v (%v)", ids, err)
	}
	expectWireRoundTrip(t, asm, "Assembly", canonicalizer{ids: ids})
}
