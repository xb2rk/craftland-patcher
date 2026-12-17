package main

import (
	"os"
	"testing"
)

func TestAllocateDeterministic(t *testing.T) {
	dir := writeSynth(t, synthPrev)
	idx := mustIndex(t, dir)
	a := allocate(idx, 100010)
	b := allocate(idx, 100010)
	if len(a.Order) != len(b.Order) {
		t.Fatalf("nondeterministic: %d vs %d allocations", len(a.Order), len(b.Order))
	}
	for i := range a.Order {
		if a.Order[i] != b.Order[i] {
			t.Fatalf("order[%d] %q vs %q", i, a.Order[i], b.Order[i])
		}
	}
	if a.SeedEff != 100010 {
		t.Fatalf("seedEff = %d", a.SeedEff)
	}
	// floor: seed below 100000 clamps to floor, first ID is floor+1
	c := allocate(idx, 42)
	if c.SeedEff != 100000 {
		t.Fatalf("floor seedEff = %d", c.SeedEff)
	}
	min := uint64(^uint64(0))
	for _, id := range c.Types {
		if id < min {
			min = id
		}
	}
	if min != 100001 {
		t.Fatalf("first type id = %d, want 100001", min)
	}
	// expected spaces from synthPrev: component Widget + alias MyInt are
	// types (graph names are not type IDs in stock); props are component
	// fields only (Widget.Value/Label); Lib.Count is a graph local.
	if len(a.Types) != 2 {
		t.Fatalf("types = %v", a.Types)
	}
	if len(a.Props) != 2 {
		t.Fatalf("props = %v", a.Props)
	}
	if len(a.Events) != 0 {
		t.Fatalf("events = %v", a.Events)
	}
	if _, ok := a.Props["Lib.Count"]; ok {
		t.Fatalf("graph local Lib.Count must not be a prop: %v", a.Props)
	}
	if _, ok := a.Props["Widget.Value"]; !ok {
		t.Fatalf("missing Widget.Value in %v", a.Props)
	}
}

func TestAllocateCorpusCoverage(t *testing.T) {
	root := os.Getenv("FC_TEST_INDEX_ROOT")
	gtPath := os.Getenv("FC_PHASE2_GT")
	if root == "" || gtPath == "" {
		t.Skip("set FC_TEST_INDEX_ROOT and FC_PHASE2_GT")
	}
	idx := mustIndex(t, root)
	res := allocate(idx, 100010)
	gt := readGroundTruth(gtPath)
	report := compareAllocVsGroundTruth(res, gt.Types, gt.Props, gt.Events)
	t.Log("\n" + report)
	// Coverage gate: allocator must at least cover the stock name sets
	// (extra names from header-only decls are acceptable and reported).
	for name := range gt.Props {
		if _, ok := res.Props[name]; !ok {
			t.Fatalf("prop %s in stock but not allocated", name)
		}
	}
	for name := range gt.Events {
		if _, ok := res.Events[name]; !ok {
			t.Fatalf("event %s in stock but not allocated", name)
		}
	}
}
