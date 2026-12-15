package wrapper

import (
	"strings"
	"testing"
)

// In-process unit tests for collectPairs/transformGraph. These pure
// transforms were previously covered only via subprocess staging tests
// (which contribute 0% to the in-process coverage profile). Fixtures are
// built directly as Msg values using the field constants in message.go.

func msgOf(fields map[int][]any) *Msg { return &Msg{V: fields} }

func varDef(id, name string, typeID uint64, intVals ...uint64) *Msg {
	vv := msgOf(map[int][]any{varValueFieldIntValue: {}})
	for _, x := range intVals {
		vv.V[varValueFieldIntValue] = append(vv.V[varValueFieldIntValue], x)
	}
	return msgOf(map[int][]any{
		varDefFieldID:     {id},
		varDefFieldName:   {name},
		varDefFieldTypeID: {typeID},
		varDefFieldValue:  {vv},
	})
}

func TestCollectPairsVariableTypeAndEnum(t *testing.T) {
	iso := msgOf(map[int][]any{graphFieldVariables: {varDef("v1", "x", 100, 7)}})
	prev := msgOf(map[int][]any{graphFieldVariables: {varDef("v1", "x", 200, 9)}})
	mapsI := GenMaps{TypeByID: map[uint64]string{100: "MyEnum"}, EnumByTID: map[uint64]EnumInfo{}}
	pairs, prevVals, conflicts := collectPairs(processGeneration.Load(), iso, prev, mapsI, nil, nil)
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if !pairs["vartype"][100][200] {
		t.Errorf("vartype pair 100->200 missing: %v", pairs["vartype"])
	}
	if !pairs["enum:MyEnum"][7][9] {
		t.Errorf("enum pair 7->9 missing: %v", pairs["enum:MyEnum"])
	}
	if !prevVals["vartype"][200] {
		t.Errorf("prevVals vartype should contain 200: %v", prevVals)
	}
}

func TestCollectPairsConflict(t *testing.T) {
	// Same iso type ID paired to two different prev type IDs via two
	// same-typed variables must surface as a conflict.
	iso := msgOf(map[int][]any{graphFieldVariables: {
		varDef("a", "x", 100), varDef("b", "y", 100),
	}})
	prev := msgOf(map[int][]any{graphFieldVariables: {
		varDef("a", "x", 200), varDef("b", "y", 201),
	}})
	_, _, conflicts := collectPairs(processGeneration.Load(), iso, prev, GenMaps{}, nil, nil)
	joined := strings.Join(conflicts, ";")
	if !strings.Contains(joined, "multiple prev") {
		t.Errorf("expected multiple-prev conflict, got %v", conflicts)
	}
}

func TestCollectPairsFuncSignatureSpaces(t *testing.T) {
	mkFunc := func(typ, ret uint64, pt uint64) *Msg {
		return msgOf(map[int][]any{
			funcCallerFieldID: {"f1"}, funcCallerFieldName: {"Foo"},
			funcCallerFieldType: {typ}, funcCallerFieldReturnType: {ret},
			funcCallerFieldParamTypes: {[]uint64{pt}},
		})
	}
	iso := msgOf(map[int][]any{graphFieldFunctions: {mkFunc(10, 11, 30)}})
	prev := msgOf(map[int][]any{graphFieldFunctions: {mkFunc(20, 21, 40)}})
	pairs, _, conflicts := collectPairs(processGeneration.Load(), iso, prev, GenMaps{}, nil, nil)
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if !pairs["sigtype"][10][20] || !pairs["rtype"][11][21] || !pairs["defparam"][30][40] {
		t.Errorf("signature pairs missing: sig=%v ret=%v def=%v",
			pairs["sigtype"], pairs["rtype"], pairs["defparam"])
	}
}

func TestCollectPairsNilAndEmpty(t *testing.T) {
	pairs, prevVals, conflicts := collectPairs(processGeneration.Load(), nil, nil, GenMaps{}, nil, nil)
	if len(pairs) != 0 || len(prevVals) != 0 || len(conflicts) != 0 {
		t.Errorf("nil graphs: pairs=%v prevVals=%v conflicts=%v, want all empty",
			pairs, prevVals, conflicts)
	}
}

func TestTransformGraphTypeSpacesAndUnmapped(t *testing.T) {
	fn := msgOf(map[int][]any{
		funcCallerFieldID: {"f1"}, funcCallerFieldName: {"Foo"},
		funcCallerFieldType: {uint64(10)}, funcCallerFieldReturnType: {uint64(99)},
	})
	iso := msgOf(map[int][]any{
		graphFieldVariables: {varDef("v1", "x", 100, 7)},
		graphFieldFunctions: {fn},
	})
	flat := flatMaps{
		"vartype":     {100: 200},
		"sigtype":     {10: 20},
		"enum:MyEnum": {7: 9},
	}
	mapsI := GenMaps{TypeByID: map[uint64]string{100: "MyEnum"}}
	out, unmapped := transformGraph(processGeneration.Load(), iso, flat, mapsI, nil, nil)
	vars := msgList(out, graphFieldVariables)
	if len(vars) != 1 {
		t.Fatalf("transformed variables = %d, want 1", len(vars))
	}
	if tid, _ := msgVar(vars[0], varDefFieldTypeID); tid != 200 {
		t.Errorf("VarDef.TypeID = %d, want remapped 200", tid)
	}
	vv := msgFirst(vars[0], varDefFieldValue)
	if got := vv.V[varValueFieldIntValue][0]; got != uint64(9) {
		t.Errorf("enum IntValue = %v, want remapped 9", got)
	}
	fns := msgList(out, graphFieldFunctions)
	if typ, _ := msgVar(fns[0], funcCallerFieldType); typ != 20 {
		t.Errorf("Func.Type = %d, want remapped 20", typ)
	}
	if ret, _ := msgVar(fns[0], funcCallerFieldReturnType); ret != 99 {
		t.Errorf("Func.ReturnType = %d, want untouched 99 (unmapped)", ret)
	}
	joined := strings.Join(unmapped, ";")
	if !strings.Contains(joined, "rtype 99") {
		t.Errorf("expected unmapped rtype 99, got %v", unmapped)
	}
	// Transform must not mutate the input graph.
	if tid, _ := msgVar(msgList(iso, graphFieldVariables)[0], varDefFieldTypeID); tid != 100 {
		t.Errorf("input mutated: TypeID = %d, want original 100", tid)
	}
}

func TestTransformGraphField17PropSpace(t *testing.T) {
	pinLegacyProfile(t)
	mkCall := func(ids ...uint64) *Msg {
		param := msgOf(map[int][]any{varValueFieldInt64Value: {}})
		for _, id := range ids {
			param.V[varValueFieldInt64Value] = append(param.V[varValueFieldInt64Value], id)
		}
		return msgOf(map[int][]any{
			funcCallerFieldName:   {"Entity.GetReplicationData"},
			funcCallerFieldParams: {&Msg{}, param},
		})
	}
	// 55 is a known iso prop ID (remapped), 77 is unknown (passes through).
	iso := msgOf(map[int][]any{graphFieldFunctions: {mkCall(55, 77)}})
	out, unmapped := transformGraph(processGeneration.Load(), iso,
		flatMaps{"prop": {55: 66}},
		GenMaps{},
		map[uint64]string{55: "Comp.prop"},
		nil)
	params := msgList(msgList(out, graphFieldFunctions)[0], funcCallerFieldParams)
	vals := params[1].V[varValueFieldInt64Value]
	if vals[0] != uint64(66) || vals[1] != uint64(77) {
		t.Errorf("field17 values = %v, want [66 77]", vals)
	}
	if len(unmapped) != 0 {
		t.Errorf("unexpected unmapped: %v", unmapped)
	}
	// Known prop ID without a flat mapping must be reported unmapped.
	_, unmapped2 := transformGraph(processGeneration.Load(), iso, flatMaps{}, GenMaps{},
		map[uint64]string{55: "Comp.prop"}, nil)
	if !strings.Contains(strings.Join(unmapped2, ";"), "prop 55") {
		t.Errorf("expected unmapped prop 55, got %v", unmapped2)
	}
}

func TestInterfaceAppendOnly(t *testing.T) {
	// Production classification (mergeiso_pairs.go) via interface delta,
	// guarded by the same graph-identity precondition the old helper had.
	appendOnlyOf := func(prev, iso *Msg) (bool, int) {
		if msgStr(prev, graphFieldID) != msgStr(iso, graphFieldID) || msgStr(prev, graphFieldName) != msgStr(iso, graphFieldName) {
			return false, 0
		}
		d := computeInterfaceDelta(processGeneration.Load(), prev, iso, GenMaps{}, GenMaps{})
		return len(d.appendedKeys) > 0 && !d.hasDeleteOrRename(), len(d.appendedKeys)
	}
	mkGraph := func(vars []string, funcs []string) *Msg {
		m := &Msg{V: map[int][]any{graphFieldID: {"g1"}, graphFieldName: {"G"}}}
		for _, n := range vars {
			m.V[graphFieldVariables] = append(m.V[graphFieldVariables],
				msgOf(map[int][]any{varDefFieldID: {"id-" + n}, varDefFieldName: {n}}))
		}
		for _, n := range funcs {
			m.V[graphFieldFunctions] = append(m.V[graphFieldFunctions],
				msgOf(map[int][]any{funcCallerFieldID: {"id-" + n}, funcCallerFieldName: {n}}))
		}
		return m
	}
	prev := mkGraph([]string{"a"}, []string{"F"})
	// Pure append in both lists.
	iso := mkGraph([]string{"a", "b"}, []string{"F", "G"})
	if ok, added := appendOnlyOf(prev, iso); !ok || added != 2 {
		t.Errorf("append-only = (%v,%d), want (true,2)", ok, added)
	}
	// Equal sets are not append.
	if ok, _ := appendOnlyOf(prev, prev); ok {
		t.Error("identical interfaces must not classify as append-only")
	}
	// Removal is not append.
	isoRemoved := mkGraph([]string{}, []string{"F"})
	if ok, _ := appendOnlyOf(prev, isoRemoved); ok {
		t.Error("removal must not classify as append-only")
	}
	// Rename (same count, different name) is not append.
	isoRenamed := mkGraph([]string{"a"}, []string{"F2"})
	if ok, _ := appendOnlyOf(prev, isoRenamed); ok {
		t.Error("rename must not classify as append-only")
	}
	// Different graph identity is never append.
	other := mkGraph([]string{"a", "b"}, []string{"F"})
	other.V[graphFieldName] = []any{"Other"}
	if ok, _ := appendOnlyOf(prev, other); ok {
		t.Error("different graph name must not classify as append-only")
	}
}

func TestInterfaceSetsEqual(t *testing.T) {
	a := msgOf(map[int][]any{
		graphFieldVariables: {varDef("v1", "x", 1)},
		graphFieldFunctions: {msgOf(map[int][]any{funcCallerFieldID: {"f"}, funcCallerFieldName: {"Foo"}})},
	})
	b := msgOf(map[int][]any{
		graphFieldVariables: {varDef("v1", "x", 2)},
		graphFieldFunctions: {msgOf(map[int][]any{funcCallerFieldID: {"f"}, funcCallerFieldName: {"Foo"}})},
	})
	if !interfaceSetsEqual(a, b) {
		t.Error("identical member sets (diff type IDs) should be equal")
	}
	c := msgOf(map[int][]any{graphFieldVariables: {varDef("v1", "y", 1)}})
	if interfaceSetsEqual(a, c) {
		t.Error("differing member sets should not be equal")
	}
	if !interfaceSetsEqual(nil, nil) {
		t.Error("nil graphs should compare equal")
	}
}

func TestChangedCallerCannotRemapOtherArithmetic(t *testing.T) {
	w := pairWalker{pairs: map[string]pairSpace{}, prevVals: map[string]map[uint64]bool{}}
	call := func(name string, id uint64) *Msg {
		return msgOf(map[int][]any{funcCallerFieldName: {name}, funcCallerFieldType: {id}})
	}
	arith := call("Invoke Arithmetic", 1061)
	w.walkFunc(arith, arith, "unchanged")
	w.walkFunc(arith, call("Get Variable", 95), "edited")
	if len(w.pairs["sigtype"][1061]) != 0 || !w.prevVals["sigtype"][1061] {
		t.Fatalf("changed caller polluted signature evidence: %v", w.pairs)
	}
}
