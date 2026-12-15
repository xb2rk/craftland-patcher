package merge

import (
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// Characterization: TransformGraph through nested containers (map keys
// and values, list entries, a FuncValue nested in a list) preserving
// structure and non-compwire.Msg entries while remapping the prop operand.
func TestTransformGraphNestedContainers(t *testing.T) {
	pinLegacyProfile(t)
	ctx := generation.ProcessGeneration.Load()
	nested := msgOf(map[int][]any{
		compwire.FuncCallerFieldName: {"Invoke Nested"},
		compwire.FuncCallerFieldType: {uint64(100501)},
	})
	listVal := msgOf(map[int][]any{compwire.VarValueFieldListValue: {msgOf(map[int][]any{compwire.VarValueFieldFuncValue: {nested}})}})
	mapContainer := msgOf(map[int][]any{
		compwire.MapValueFieldKeys:   {msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700001)}})},
		compwire.MapValueFieldValues: {listVal},
	})
	mapVal := msgOf(map[int][]any{compwire.VarValueFieldMapValue: {mapContainer}})
	caller := msgOf(map[int][]any{
		compwire.FuncCallerFieldName:   {"Invoke GetReplicationData"},
		compwire.FuncCallerFieldParams: {msgOf(nil), mapVal},
	})
	iso := msgOf(map[int][]any{compwire.GraphFieldFunctions: {caller}})
	flat := FlatMaps{"prop": {700001: 700101}}
	propByID := map[uint64]string{700001: "T._p"}
	out, unmapped := TransformGraph(ctx, iso, flat, generation.GenMaps{}, propByID, nil)
	// Only the nested caller's sigtype is unmapped (no flat entry);
	// the prop operand remaps cleanly.
	if len(unmapped) != 1 || unmapped[0] != "sigtype 100501" {
		t.Fatalf("unmapped = %v", unmapped)
	}
	fns := compwire.MsgList(out, compwire.GraphFieldFunctions)
	if len(fns) != 1 {
		t.Fatalf("functions = %d", len(fns))
	}
	params := compwire.MsgList(fns[0], compwire.FuncCallerFieldParams)
	if len(params) != 2 {
		t.Fatalf("params = %d", len(params))
	}
	mv := compwire.MsgFirst(params[1], compwire.VarValueFieldMapValue)
	if mv == nil {
		t.Fatal("map container lost")
	}
	keys, values := compwire.MsgList(mv, compwire.MapValueFieldKeys), compwire.MsgList(mv, compwire.MapValueFieldValues)
	if len(keys) != 1 || len(values) != 1 {
		t.Fatalf("map parts keys=%d values=%d", len(keys), len(values))
	}
	if id, _ := compwire.MsgVar(keys[0], compwire.VarValueFieldInt64Value); id != 700101 {
		t.Fatalf("map key prop remap = %d, want 700101", id)
	}
	inner := compwire.MsgList(values[0], compwire.VarValueFieldListValue)
	if len(inner) != 1 {
		t.Fatalf("nested list entries = %d", len(inner))
	}
	nc := compwire.MsgFirst(inner[0], compwire.VarValueFieldFuncValue)
	if nc == nil || compwire.MsgStr(nc, compwire.FuncCallerFieldName) != "Invoke Nested" {
		t.Fatalf("nested caller lost: %+v", nc)
	}
	// Input graph must not be mutated.
	if id, _ := compwire.MsgVar(compwire.MsgList(mapContainer, compwire.MapValueFieldKeys)[0], compwire.VarValueFieldInt64Value); id != 700001 {
		t.Fatalf("input mutated: key = %d, want 700001", id)
	}
}
