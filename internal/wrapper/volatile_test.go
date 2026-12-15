package wrapper

import "testing"

// Volatile EResKey IDs live in type positions (VarDef.TypeID,
// FuncCaller Type/ReturnType/ParamTypes). A numeric literal that merely
// equals an old volatile ID must never be rewritten.
func TestRemapVolatileIDsTypeFieldsOnly(t *testing.T) {
	pairs := map[uint64]uint64{369742: 694094}
	g := msgOf(map[int][]any{
		graphFieldVariables: {msgOf(map[int][]any{
			varDefFieldTypeID: {uint64(369742)},
			varDefFieldValue: {msgOf(map[int][]any{
				varValueFieldInt64Value: {uint64(369742)}, // literal: untouched
			})},
		})},
		graphFieldFunctions: {msgOf(map[int][]any{
			funcCallerFieldType:       {uint64(369742)},
			funcCallerFieldReturnType: {uint64(369742)},
			funcCallerFieldParamTypes: {[]uint64{369742, 5}},
		})},
	})
	if !remapVolatileIDs(g, "Graph", pairs) {
		t.Fatal("expected a rewrite")
	}
	vd := msgList(g, graphFieldVariables)[0]
	if id, _ := msgVar(vd, varDefFieldTypeID); id != 694094 {
		t.Fatalf("VarDef.TypeID = %d, want 694094", id)
	}
	if v := msgFirst(vd, varDefFieldValue); v == nil {
		t.Fatal("missing literal value")
	} else if lit, _ := msgVar(v, varValueFieldInt64Value); lit != 369742 {
		t.Fatalf("literal rewritten to %d, want untouched 369742", lit)
	}
	fn := msgList(g, graphFieldFunctions)[0]
	if id, _ := msgVar(fn, funcCallerFieldType); id != 694094 {
		t.Fatalf("FuncCaller.Type = %d, want 694094", id)
	}
	if id, _ := msgVar(fn, funcCallerFieldReturnType); id != 694094 {
		t.Fatalf("FuncCaller.ReturnType = %d, want 694094", id)
	}
	pts := msgPacked(fn, funcCallerFieldParamTypes)
	if len(pts) != 2 || pts[0] != 694094 || pts[1] != 5 {
		t.Fatalf("ParamTypes = %v, want [694094 5]", pts)
	}
}

func TestRemapVolatileManifestEntriesSkip(t *testing.T) {
	in := []byte(`{"GraphID2Path":{"g1":"./A.fcg","g2":"./B.fcg"},"ScriptDepend":{"g1":{"ComponentItems":[369742,100518]},"g2":{"EnumItems":[369742]}}}`)
	out := remapVolatileManifestEntries(in, map[uint64]uint64{369742: 694094}, map[string]bool{"g1": true})
	want := `{"GraphID2Path":{"g1":"./A.fcg","g2":"./B.fcg"},"ScriptDepend":{"g1":{"ComponentItems":[369742,100518]},"g2":{"EnumItems":[694094]}}}`
	if string(out) != want {
		t.Fatalf("out = %s\nwant %s", out, want)
	}
}
