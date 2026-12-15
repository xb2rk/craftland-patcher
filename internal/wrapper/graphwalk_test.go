package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"slices"
	"strings"
	"testing"
)

// Characterization for the observation walkers (generation.ScanGraphIDs family and
// generation.ValidateGraphSignatures) before they were unified behind graphwalk.go.
// These tests lock traversal order, per-space collection gating, and the
// declared-function signature exemption.

func scanFixtureGraph() *compwire.Msg {
	propParam := msgOf(map[int][]any{
		compwire.VarValueFieldListValue: {msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700001)}}),
			msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700099)}})},
	})
	// GetReplicationData's prop operand sits at position 1 (registry role).
	dummy := msgOf(nil)
	nested := msgOf(map[int][]any{
		compwire.FuncCallerFieldName:       {"Invoke GetReplicationData"},
		compwire.FuncCallerFieldType:       {uint64(100901)},
		compwire.FuncCallerFieldReturnType: {uint64(100902)},
		compwire.FuncCallerFieldParams:     {dummy, msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700002)}})},
	})
	funcValParam := msgOf(map[int][]any{compwire.VarValueFieldFuncValue: {nested}})
	fnRoot := msgOf(map[int][]any{
		compwire.FuncCallerFieldName:          {"Invoke GetReplicationData"},
		compwire.FuncCallerFieldType:          {uint64(100501)},
		compwire.FuncCallerFieldReturnType:    {uint64(100502)},
		compwire.FuncCallerFieldParamTypes:    {[]uint64{100503, 100504}},
		compwire.FuncCallerFieldDefParamInfos: {msgOf(map[int][]any{compwire.FuncDefParamFieldType: {uint64(100505)}, compwire.FuncDefParamFieldOutType: {uint64(100506)}})},
		compwire.FuncCallerFieldParams:        {dummy, propParam, funcValParam},
		compwire.FuncCallerFieldSubCallerData: {msgOf(map[int][]any{
			compwire.FuncCallerFieldName:       {"Invoke Foo"},
			compwire.FuncCallerFieldType:       {uint64(100601)},
			compwire.FuncCallerFieldReturnType: {uint64(100602)},
			compwire.FuncCallerFieldParams:     {msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700003)}})},
		})},
	})
	varCaller := msgOf(map[int][]any{
		compwire.FuncCallerFieldName: {"Invoke VarGetter"},
		compwire.FuncCallerFieldType: {uint64(100801)},
	})
	varVal := msgOf(map[int][]any{compwire.VarValueFieldListValue: {msgOf(map[int][]any{compwire.VarValueFieldFuncValue: {varCaller}})}})
	varDef := msgOf(map[int][]any{
		compwire.VarDefFieldTypeID: {uint64(100777)},
		compwire.VarDefFieldValue:  {varVal},
	})
	ruleCaller := msgOf(map[int][]any{
		compwire.FuncCallerFieldName: {"Invoke Bar"},
		compwire.FuncCallerFieldType: {uint64(100701)},
		compwire.FuncCallerFieldParams: {msgOf(map[int][]any{compwire.VarValueFieldMapValue: {msgOf(map[int][]any{
			compwire.MapValueFieldKeys:   {msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700004)}})},
			compwire.MapValueFieldValues: {msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {uint64(700005)}})},
		})}})},
	})
	rule := msgOf(map[int][]any{
		compwire.RuleFieldEventType:  {uint64(555001)},
		compwire.RuleFieldCallerData: {ruleCaller},
	})
	return msgOf(map[int][]any{
		compwire.GraphFieldRules:     {rule},
		compwire.GraphFieldVariables: {varDef},
		compwire.GraphFieldFunctions: {fnRoot},
	})
}

func TestScanGraphIDsCharacterization(t *testing.T) {
	pinLegacyProfile(t)
	ctx := generation.ProcessGeneration.Load()
	g := scanFixtureGraph()
	isoPropByID := map[uint64]string{700001: "T._p1", 700002: "T._p2", 700004: "T._p4"}
	sets := map[string]map[uint64]bool{}
	var order []string
	generation.ScanGraphIDs(ctx, g, sets, isoPropByID, map[uint64]string{800001: "Ev"}, func(f *compwire.Msg) {
		order = append(order, compwire.MsgStr(f, compwire.FuncCallerFieldName))
	})
	// Entry order: rules, variables, functions; pre-order within a
	// caller: self, params (incl. FuncValue nests), subcallers.
	wantOrder := []string{"Invoke Bar", "Invoke VarGetter", "Invoke GetReplicationData", "Invoke GetReplicationData", "Invoke Foo"}
	if !slices.Equal(order, wantOrder) {
		t.Fatalf("visit order = %v, want %v", order, wantOrder)
	}
	check := func(space string, want ...uint64) {
		t.Helper()
		got := sets[space]
		for _, id := range want {
			if !got[id] {
				t.Errorf("%s: %d missing from %v", space, id, got)
			}
		}
	}
	check("sigtype", 100501, 100601, 100701, 100801, 100901)
	check("rtype", 100502, 100602, 100902)
	check("defparam", 100503, 100504, 100505, 100506)
	check("vartype", 100777)
	check("event", 555001)
	// collect17 is index-gated: 700099 (unknown prop) and params of
	// role-less callers (700003, map key/value 700004/700005) stay out,
	// while the FuncValue-nested replication call contributes 700002
	// through its own visit.
	check("prop", 700001, 700002)
	for _, id := range []uint64{700099, 700003, 700004, 700005} {
		if sets["prop"][id] {
			t.Errorf("prop: %d must not be collected (index/role gating), sets=%v", id, sets["prop"])
		}
	}
}

func TestValidateSignaturesDeclaredSkipsTypeCheck(t *testing.T) {
	ctx := &generation.Context{Profile: generation.Compatibility{Floor: 100000}, Registry: generation.Registry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	// A declared (top-level) function never takes the call-site Type
	// check: anonymous func-point types have no name to resolve.
	decl := msgOf(map[int][]any{
		compwire.FuncCallerFieldType:       {uint64(999999)},
		compwire.FuncCallerFieldReturnType: {uint64(5)},
	})
	g := msgOf(map[int][]any{compwire.GraphFieldFunctions: {decl}})
	if err := generation.ValidateGraphSignatures(compwire.WrapBlob(compwire.EncodeMsg(g, "Graph")), generation.GenMaps{}, ctx); err != nil {
		t.Fatalf("declared function must skip Type check: %v", err)
	}
	// The same shape as a nested FuncValue in a param is a call site
	// and must be checked (Type 999999 unresolved).
	param := msgOf(map[int][]any{compwire.VarValueFieldFuncValue: {decl}})
	root := msgOf(map[int][]any{compwire.FuncCallerFieldParams: {param}})
	g2 := msgOf(map[int][]any{compwire.GraphFieldFunctions: {root}})
	if err := generation.ValidateGraphSignatures(compwire.WrapBlob(compwire.EncodeMsg(g2, "Graph")), generation.GenMaps{}, ctx); err == nil {
		t.Fatal("nested FuncValue with unresolved Type accepted")
	}
}

func TestValidateSignaturesChecksEveryFuncValue(t *testing.T) {
	ctx := &generation.Context{Profile: generation.Compatibility{Floor: 100000}, Registry: generation.Registry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !generation.ProcessGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer generation.ProcessGeneration.CompareAndSwap(ctx, nil)
	good := msgOf(map[int][]any{
		compwire.FuncCallerFieldType:       {uint64(12)},
		compwire.FuncCallerFieldReturnType: {uint64(5)},
	})
	bad := msgOf(map[int][]any{
		compwire.FuncCallerFieldType:       {uint64(12)},
		compwire.FuncCallerFieldReturnType: {uint64(9999)},
		compwire.FuncCallerFieldName:       {"Invoke Bad"},
	})
	param := msgOf(map[int][]any{compwire.VarValueFieldFuncValue: {good, bad}})
	root := msgOf(map[int][]any{compwire.FuncCallerFieldParams: {param}})
	g := msgOf(map[int][]any{compwire.GraphFieldFunctions: {root}})
	err := generation.ValidateGraphSignatures(compwire.WrapBlob(compwire.EncodeMsg(g, "Graph")), generation.GenMaps{}, ctx)
	if err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("second FuncValue entry must be validated too, err = %v", err)
	}
}
