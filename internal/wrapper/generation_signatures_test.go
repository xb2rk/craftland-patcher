package wrapper

import "craftland/internal/generation"

import "craftland/internal/compwire"

import "testing"

// Signature-space validation follows the compiler's own assignment rules
// (REA GetIFuncCallerFuncTypeID): call Type is an API ID, a caller-kind
// tag, or a named func-point type; return/param types resolve by name.
func TestValidateGraphSignatures(t *testing.T) {
	ctx := &generation.Context{Profile: generation.Compatibility{Floor: 100000}, Registry: generation.Registry{
		Types:       map[uint64]string{5: "string", 3: "int"},
		TypeAliases: map[uint64][]string{13: {"UIWidget", "AliasWidget"}},
		Enums:       map[uint64]string{453: "RenderQualityType", 31: ""}, // 31: alias-conflicted, blanked at harvest
		APIIDs:      map[uint64]bool{12: true},
	}}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	types := generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}
	graph := func(call *compwire.Msg) []byte {
		decl := msgOf(map[int][]any{
			compwire.FuncCallerFieldID:            {"f:1:1"},
			compwire.FuncCallerFieldName:          {"F"},
			compwire.FuncCallerFieldSubCallerData: {call},
		})
		g := msgOf(map[int][]any{compwire.GraphFieldFunctions: {decl}})
		return compwire.WrapBlob(compwire.EncodeMsg(g, "Graph"))
	}
	call := func(typ, ret uint64, params []uint64) *compwire.Msg {
		return msgOf(map[int][]any{
			compwire.FuncCallerFieldName:       {"Invoke X"},
			compwire.FuncCallerFieldType:       {typ},
			compwire.FuncCallerFieldReturnType: {ret},
			compwire.FuncCallerFieldParamTypes: {params},
		})
	}
	cases := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"api id type with string return", graph(call(12, 5, []uint64{3})), true},
		{"aliased builtin return type resolves", graph(call(12, 13, nil)), true},
		{"named enum return type resolves", graph(call(12, 453, nil)), true},
		{"alias-blanked enum return type resolves", graph(call(12, 31, nil)), true},
		{"caller-kind tag type", graph(call(1014, ^uint64(1), nil)), true},
		{"named func-point type", graph(call(100301, 5, nil)), true},
		{"unknown caller type rejected", graph(call(999999, 5, nil)), false},
		{"unresolved reserved-range return type rejected", graph(call(12, 9999, nil)), false},
		{"anonymous custom return type allowed", graph(call(12, 777777, nil)), true},
		{"unresolved reserved-range param type rejected", graph(call(12, 5, []uint64{9998})), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := generation.ValidateGraphSignatures(tc.data, types, ctx)
			if tc.ok && err != nil {
				t.Fatalf("rejected valid graph: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("accepted unresolved signature reference")
			}
		})
	}
}
