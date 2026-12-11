package main

import "testing"

// Wire codec smoke tests for the ported v1 protocol layer: graph
// encode/decode round-trips and unknown-field preservation (the
// hasUnknownFields gate depends on the latter).

func TestWireGraphRoundTrip(t *testing.T) {
	g := &Msg{V: map[int][]any{
		1: {"./Assets/Scripts/A.fcg"},
		5: {"GraphA"},
		3: {&Msg{V: map[int][]any{
			1: {"fakevar_regID"},
			2: {"regID"},
			3: {uint64(5)},
			4: {&Msg{V: map[int][]any{5: {uint64(42)}, 7: {"reg-1"}}}},
		}}},
	}}
	b := wrapBlob(encodeMsg(g, "Graph"))
	g2 := decodeMsg(unwrapBlob(b), "Graph")
	if msgStr(g2, graphFieldID) != "./Assets/Scripts/A.fcg" {
		t.Fatalf("ID = %q", msgStr(g2, graphFieldID))
	}
	if msgStr(g2, graphFieldName) != "GraphA" {
		t.Fatalf("Name = %q", msgStr(g2, graphFieldName))
	}
	vars := msgList(g2, graphFieldVariables)
	if len(vars) != 1 {
		t.Fatalf("variables = %d, want 1", len(vars))
	}
	if id, ok := msgVar(vars[0], varDefFieldTypeID); !ok || id != 5 {
		t.Fatalf("var TypeID = %d ok=%v, want 5", id, ok)
	}
	if hasUnknownFields(g2) {
		t.Fatal("round-tripped schema graph must have no unknown fields")
	}
}

func TestWireUnknownFieldPreservedAndDetected(t *testing.T) {
	g := &Msg{V: map[int][]any{1: {"./x.fcg"}, 5: {"X"}}}
	raw := append(encodeMsg(g, "Graph"), encodeFields([]RawField{{Num: 99, Wire: 0, Var: 7}})...)
	g2 := decodeMsg(raw, "Graph")
	if !hasUnknownFields(g2) {
		t.Fatal("field 99 must land in Msg.U (hasUnknownFields)")
	}
	if len(g2.U) != 1 || g2.U[0].Num != 99 || g2.U[0].Var != 7 {
		t.Fatalf("unknown field not preserved verbatim: %+v", g2.U)
	}
	// Re-encode keeps the unknown field (verbatim re-emission).
	g3 := decodeMsg(encodeMsg(g2, "Graph"), "Graph")
	if len(g3.U) != 1 || g3.U[0].Num != 99 {
		t.Fatalf("unknown field lost on re-encode: %+v", g3.U)
	}
}
