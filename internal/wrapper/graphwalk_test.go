package wrapper

import (
	"slices"
	"strings"
	"testing"
)

// Characterization for the observation walkers (scanGraphIDs family and
// validateGraphSignatures) before they were unified behind graphwalk.go.
// These tests lock traversal order, per-space collection gating, and the
// declared-function signature exemption.

func scanFixtureGraph() *Msg {
	propParam := msgOf(map[int][]any{
		varValueFieldListValue: {msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700001)}}),
			msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700099)}})},
	})
	// GetReplicationData's prop operand sits at position 1 (registry role).
	dummy := msgOf(nil)
	nested := msgOf(map[int][]any{
		funcCallerFieldName:       {"Invoke GetReplicationData"},
		funcCallerFieldType:       {uint64(100901)},
		funcCallerFieldReturnType: {uint64(100902)},
		funcCallerFieldParams:     {dummy, msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700002)}})},
	})
	funcValParam := msgOf(map[int][]any{varValueFieldFuncValue: {nested}})
	fnRoot := msgOf(map[int][]any{
		funcCallerFieldName:          {"Invoke GetReplicationData"},
		funcCallerFieldType:          {uint64(100501)},
		funcCallerFieldReturnType:    {uint64(100502)},
		funcCallerFieldParamTypes:    {[]uint64{100503, 100504}},
		funcCallerFieldDefParamInfos: {msgOf(map[int][]any{funcDefParamFieldType: {uint64(100505)}, funcDefParamFieldOutType: {uint64(100506)}})},
		funcCallerFieldParams:        {dummy, propParam, funcValParam},
		funcCallerFieldSubCallerData: {msgOf(map[int][]any{
			funcCallerFieldName:       {"Invoke Foo"},
			funcCallerFieldType:       {uint64(100601)},
			funcCallerFieldReturnType: {uint64(100602)},
			funcCallerFieldParams:     {msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700003)}})},
		})},
	})
	varCaller := msgOf(map[int][]any{
		funcCallerFieldName: {"Invoke VarGetter"},
		funcCallerFieldType: {uint64(100801)},
	})
	varVal := msgOf(map[int][]any{varValueFieldListValue: {msgOf(map[int][]any{varValueFieldFuncValue: {varCaller}})}})
	varDef := msgOf(map[int][]any{
		varDefFieldTypeID: {uint64(100777)},
		varDefFieldValue:  {varVal},
	})
	ruleCaller := msgOf(map[int][]any{
		funcCallerFieldName: {"Invoke Bar"},
		funcCallerFieldType: {uint64(100701)},
		funcCallerFieldParams: {msgOf(map[int][]any{varValueFieldMapValue: {msgOf(map[int][]any{
			mapValueFieldKeys:   {msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700004)}})},
			mapValueFieldValues: {msgOf(map[int][]any{varValueFieldInt64Value: {uint64(700005)}})},
		})}})},
	})
	rule := msgOf(map[int][]any{
		ruleFieldEventType:  {uint64(555001)},
		ruleFieldCallerData: {ruleCaller},
	})
	return msgOf(map[int][]any{
		graphFieldRules:     {rule},
		graphFieldVariables: {varDef},
		graphFieldFunctions: {fnRoot},
	})
}

func TestScanGraphIDsCharacterization(t *testing.T) {
	pinLegacyProfile(t)
	ctx := processGeneration.Load()
	g := scanFixtureGraph()
	isoPropByID := map[uint64]string{700001: "T._p1", 700002: "T._p2", 700004: "T._p4"}
	sets := map[string]map[uint64]bool{}
	var order []string
	scanGraphIDs(ctx, g, sets, isoPropByID, map[uint64]string{800001: "Ev"}, func(f *Msg) {
		order = append(order, msgStr(f, funcCallerFieldName))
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
	ctx := &generationContext{Profile: compatibility{Floor: 100000}, Registry: semanticRegistry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !processGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer processGeneration.CompareAndSwap(ctx, nil)
	// A declared (top-level) function never takes the call-site Type
	// check: anonymous func-point types have no name to resolve.
	decl := msgOf(map[int][]any{
		funcCallerFieldType:       {uint64(999999)},
		funcCallerFieldReturnType: {uint64(5)},
	})
	g := msgOf(map[int][]any{graphFieldFunctions: {decl}})
	if err := validateGraphSignatures(wrapBlob(encodeMsg(g, "Graph")), GenMaps{}, ctx); err != nil {
		t.Fatalf("declared function must skip Type check: %v", err)
	}
	// The same shape as a nested FuncValue in a param is a call site
	// and must be checked (Type 999999 unresolved).
	param := msgOf(map[int][]any{varValueFieldFuncValue: {decl}})
	root := msgOf(map[int][]any{funcCallerFieldParams: {param}})
	g2 := msgOf(map[int][]any{graphFieldFunctions: {root}})
	if err := validateGraphSignatures(wrapBlob(encodeMsg(g2, "Graph")), GenMaps{}, ctx); err == nil {
		t.Fatal("nested FuncValue with unresolved Type accepted")
	}
}

func TestValidateSignaturesChecksEveryFuncValue(t *testing.T) {
	ctx := &generationContext{Profile: compatibility{Floor: 100000}, Registry: semanticRegistry{
		Types:  map[uint64]string{5: "string"},
		APIIDs: map[uint64]bool{12: true},
	}}
	if !processGeneration.CompareAndSwap(nil, ctx) {
		t.Fatal("generation already active")
	}
	defer processGeneration.CompareAndSwap(ctx, nil)
	good := msgOf(map[int][]any{
		funcCallerFieldType:       {uint64(12)},
		funcCallerFieldReturnType: {uint64(5)},
	})
	bad := msgOf(map[int][]any{
		funcCallerFieldType:       {uint64(12)},
		funcCallerFieldReturnType: {uint64(9999)},
		funcCallerFieldName:       {"Invoke Bad"},
	})
	param := msgOf(map[int][]any{varValueFieldFuncValue: {good, bad}})
	root := msgOf(map[int][]any{funcCallerFieldParams: {param}})
	g := msgOf(map[int][]any{graphFieldFunctions: {root}})
	err := validateGraphSignatures(wrapBlob(encodeMsg(g, "Graph")), GenMaps{}, ctx)
	if err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("second FuncValue entry must be validated too, err = %v", err)
	}
}
