package wrapper

import "testing"

// Characterization: transformGraph through nested containers (map keys
// and values, list entries, a FuncValue nested in a list) preserving
// structure and non-Msg entries while remapping the prop operand.
func TestTransformGraphNestedContainers(t *testing.T) {
	pinLegacyProfile(t)
	ctx := processGeneration.Load()
	nested := msgOf(map[int][]any{
		funcCallerFieldName: {"Invoke Nested"},
		funcCallerFieldType: {uint64(100501)},
	})
	listVal := msgOf(map[int][]any{varValueFieldListValue: {msgOf(map[int][]any{varValueFieldFuncValue: {nested}})}})
	mapContainer := msgOf(map[int][]any{
		mapValueFieldKeys:   {msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700001)}})},
		mapValueFieldValues: {listVal},
	})
	mapVal := msgOf(map[int][]any{varValueFieldMapValue: {mapContainer}})
	caller := msgOf(map[int][]any{
		funcCallerFieldName:   {"Invoke GetReplicationData"},
		funcCallerFieldParams: {msgOf(nil), mapVal},
	})
	iso := msgOf(map[int][]any{graphFieldFunctions: {caller}})
	flat := flatMaps{"prop": {700001: 700101}}
	propByID := map[uint64]string{700001: "T._p"}
	out, unmapped := transformGraph(ctx, iso, flat, GenMaps{}, propByID, nil)
	// Only the nested caller's sigtype is unmapped (no flat entry);
	// the prop operand remaps cleanly.
	if len(unmapped) != 1 || unmapped[0] != "sigtype 100501" {
		t.Fatalf("unmapped = %v", unmapped)
	}
	fns := msgList(out, graphFieldFunctions)
	if len(fns) != 1 {
		t.Fatalf("functions = %d", len(fns))
	}
	params := msgList(fns[0], funcCallerFieldParams)
	if len(params) != 2 {
		t.Fatalf("params = %d", len(params))
	}
	mv := msgFirst(params[1], varValueFieldMapValue)
	if mv == nil {
		t.Fatal("map container lost")
	}
	keys, values := msgList(mv, mapValueFieldKeys), msgList(mv, mapValueFieldValues)
	if len(keys) != 1 || len(values) != 1 {
		t.Fatalf("map parts keys=%d values=%d", len(keys), len(values))
	}
	if id, _ := msgVar(keys[0], varValueFieldInt64Value); id != 700101 {
		t.Fatalf("map key prop remap = %d, want 700101", id)
	}
	inner := msgList(values[0], varValueFieldListValue)
	if len(inner) != 1 {
		t.Fatalf("nested list entries = %d", len(inner))
	}
	nc := msgFirst(inner[0], varValueFieldFuncValue)
	if nc == nil || msgStr(nc, funcCallerFieldName) != "Invoke Nested" {
		t.Fatalf("nested caller lost: %+v", nc)
	}
	// Input graph must not be mutated.
	if id, _ := msgVar(msgList(mapContainer, mapValueFieldKeys)[0], varValueFieldInt64Value); id != 700001 {
		t.Fatalf("input mutated: key = %d, want 700001", id)
	}
}
