package merge

import (
	"strings"
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// In-process unit tests for CollectPairs/TransformGraph. These pure
// transforms were previously covered only via subprocess staging tests
// (which contribute 0% to the in-process coverage profile). Fixtures are
// built directly as compwire.Msg values using the field constants in message.go.

func msgOf(fields map[int][]any) *compwire.Msg { return &compwire.Msg{V: fields} }

func varDef(id, name string, typeID uint64, intVals ...uint64) *compwire.Msg {
	vv := msgOf(map[int][]any{compwire.VarValueFieldIntValue: {}})
	for _, x := range intVals {
		vv.V[compwire.VarValueFieldIntValue] = append(vv.V[compwire.VarValueFieldIntValue], x)
	}
	return msgOf(map[int][]any{
		compwire.VarDefFieldID:     {id},
		compwire.VarDefFieldName:   {name},
		compwire.VarDefFieldTypeID: {typeID},
		compwire.VarDefFieldValue:  {vv},
	})
}

func TestCollectPairsVariableTypeAndEnum(t *testing.T) {
	iso := msgOf(map[int][]any{compwire.GraphFieldVariables: {varDef("v1", "x", 100, 7)}})
	prev := msgOf(map[int][]any{compwire.GraphFieldVariables: {varDef("v1", "x", 200, 9)}})
	mapsI := generation.GenMaps{TypeByID: map[uint64]string{100: "MyEnum"}, EnumByTID: map[uint64]generation.EnumInfo{}}
	pairs, prevVals, conflicts := CollectPairs(generation.ProcessGeneration.Load(), iso, prev, mapsI, nil, nil)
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
	iso := msgOf(map[int][]any{compwire.GraphFieldVariables: {
		varDef("a", "x", 100), varDef("b", "y", 100),
	}})
	prev := msgOf(map[int][]any{compwire.GraphFieldVariables: {
		varDef("a", "x", 200), varDef("b", "y", 201),
	}})
	_, _, conflicts := CollectPairs(generation.ProcessGeneration.Load(), iso, prev, generation.GenMaps{}, nil, nil)
	joined := strings.Join(conflicts, ";")
	if !strings.Contains(joined, "multiple prev") {
		t.Errorf("expected multiple-prev conflict, got %v", conflicts)
	}
}

func TestCollectPairsFuncSignatureSpaces(t *testing.T) {
	mkFunc := func(typ, ret uint64, pt uint64) *compwire.Msg {
		return msgOf(map[int][]any{
			compwire.FuncCallerFieldID: {"f1"}, compwire.FuncCallerFieldName: {"Foo"},
			compwire.FuncCallerFieldType: {typ}, compwire.FuncCallerFieldReturnType: {ret},
			compwire.FuncCallerFieldParamTypes: {[]uint64{pt}},
		})
	}
	iso := msgOf(map[int][]any{compwire.GraphFieldFunctions: {mkFunc(10, 11, 30)}})
	prev := msgOf(map[int][]any{compwire.GraphFieldFunctions: {mkFunc(20, 21, 40)}})
	pairs, _, conflicts := CollectPairs(generation.ProcessGeneration.Load(), iso, prev, generation.GenMaps{}, nil, nil)
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	if !pairs["sigtype"][10][20] || !pairs["rtype"][11][21] || !pairs["defparam"][30][40] {
		t.Errorf("signature pairs missing: sig=%v ret=%v def=%v",
			pairs["sigtype"], pairs["rtype"], pairs["defparam"])
	}
}

func TestCollectPairsNilAndEmpty(t *testing.T) {
	pairs, prevVals, conflicts := CollectPairs(generation.ProcessGeneration.Load(), nil, nil, generation.GenMaps{}, nil, nil)
	if len(pairs) != 0 || len(prevVals) != 0 || len(conflicts) != 0 {
		t.Errorf("nil graphs: pairs=%v prevVals=%v conflicts=%v, want all empty",
			pairs, prevVals, conflicts)
	}
}

func TestTransformGraphTypeSpacesAndUnmapped(t *testing.T) {
	fn := msgOf(map[int][]any{
		compwire.FuncCallerFieldID: {"f1"}, compwire.FuncCallerFieldName: {"Foo"},
		compwire.FuncCallerFieldType: {uint64(10)}, compwire.FuncCallerFieldReturnType: {uint64(99)},
	})
	iso := msgOf(map[int][]any{
		compwire.GraphFieldVariables: {varDef("v1", "x", 100, 7)},
		compwire.GraphFieldFunctions: {fn},
	})
	flat := FlatMaps{
		"vartype":     {100: 200},
		"sigtype":     {10: 20},
		"enum:MyEnum": {7: 9},
	}
	mapsI := generation.GenMaps{TypeByID: map[uint64]string{100: "MyEnum"}}
	out, unmapped := TransformGraph(generation.ProcessGeneration.Load(), iso, flat, mapsI, nil, nil)
	vars := compwire.MsgList(out, compwire.GraphFieldVariables)
	if len(vars) != 1 {
		t.Fatalf("transformed variables = %d, want 1", len(vars))
	}
	if tid, _ := compwire.MsgVar(vars[0], compwire.VarDefFieldTypeID); tid != 200 {
		t.Errorf("VarDef.TypeID = %d, want remapped 200", tid)
	}
	vv := compwire.MsgFirst(vars[0], compwire.VarDefFieldValue)
	if got := vv.V[compwire.VarValueFieldIntValue][0]; got != uint64(9) {
		t.Errorf("enum IntValue = %v, want remapped 9", got)
	}
	fns := compwire.MsgList(out, compwire.GraphFieldFunctions)
	if typ, _ := compwire.MsgVar(fns[0], compwire.FuncCallerFieldType); typ != 20 {
		t.Errorf("Func.Type = %d, want remapped 20", typ)
	}
	if ret, _ := compwire.MsgVar(fns[0], compwire.FuncCallerFieldReturnType); ret != 99 {
		t.Errorf("Func.ReturnType = %d, want untouched 99 (unmapped)", ret)
	}
	joined := strings.Join(unmapped, ";")
	if !strings.Contains(joined, "rtype 99") {
		t.Errorf("expected unmapped rtype 99, got %v", unmapped)
	}
	// Transform must not mutate the input graph.
	if tid, _ := compwire.MsgVar(compwire.MsgList(iso, compwire.GraphFieldVariables)[0], compwire.VarDefFieldTypeID); tid != 100 {
		t.Errorf("input mutated: TypeID = %d, want original 100", tid)
	}
}

func TestTransformGraphField17PropSpace(t *testing.T) {
	pinLegacyProfile(t)
	mkCall := func(ids ...uint64) *compwire.Msg {
		param := msgOf(map[int][]any{compwire.VarValueFieldInt64Value: {}})
		for _, id := range ids {
			param.V[compwire.VarValueFieldInt64Value] = append(param.V[compwire.VarValueFieldInt64Value], id)
		}
		return msgOf(map[int][]any{
			compwire.FuncCallerFieldName:   {"Entity.GetReplicationData"},
			compwire.FuncCallerFieldParams: {&compwire.Msg{}, param},
		})
	}
	// 55 is a known iso prop ID (remapped), 77 is unknown (passes through).
	iso := msgOf(map[int][]any{compwire.GraphFieldFunctions: {mkCall(55, 77)}})
	out, unmapped := TransformGraph(generation.ProcessGeneration.Load(), iso,
		FlatMaps{"prop": {55: 66}},
		generation.GenMaps{},
		map[uint64]string{55: "Comp.prop"},
		nil)
	params := compwire.MsgList(compwire.MsgList(out, compwire.GraphFieldFunctions)[0], compwire.FuncCallerFieldParams)
	vals := params[1].V[compwire.VarValueFieldInt64Value]
	if vals[0] != uint64(66) || vals[1] != uint64(77) {
		t.Errorf("field17 values = %v, want [66 77]", vals)
	}
	if len(unmapped) != 0 {
		t.Errorf("unexpected unmapped: %v", unmapped)
	}
	// Known prop ID without a flat mapping must be reported unmapped.
	_, unmapped2 := TransformGraph(generation.ProcessGeneration.Load(), iso, FlatMaps{}, generation.GenMaps{},
		map[uint64]string{55: "Comp.prop"}, nil)
	if !strings.Contains(strings.Join(unmapped2, ";"), "prop 55") {
		t.Errorf("expected unmapped prop 55, got %v", unmapped2)
	}
}

func TestInterfaceAppendOnly(t *testing.T) {
	// Production classification (mergeiso_pairs.go) via interface delta,
	// guarded by the same graph-identity precondition the old helper had.
	appendOnlyOf := func(prev, iso *compwire.Msg) (bool, int) {
		if compwire.MsgStr(prev, compwire.GraphFieldID) != compwire.MsgStr(iso, compwire.GraphFieldID) || compwire.MsgStr(prev, compwire.GraphFieldName) != compwire.MsgStr(iso, compwire.GraphFieldName) {
			return false, 0
		}
		d := computeInterfaceDelta(generation.ProcessGeneration.Load(), prev, iso, generation.GenMaps{}, generation.GenMaps{})
		return len(d.appendedKeys) > 0 && !d.hasDeleteOrRename(), len(d.appendedKeys)
	}
	mkGraph := func(vars []string, funcs []string) *compwire.Msg {
		m := &compwire.Msg{V: map[int][]any{compwire.GraphFieldID: {"g1"}, compwire.GraphFieldName: {"G"}}}
		for _, n := range vars {
			m.V[compwire.GraphFieldVariables] = append(m.V[compwire.GraphFieldVariables],
				msgOf(map[int][]any{compwire.VarDefFieldID: {"id-" + n}, compwire.VarDefFieldName: {n}}))
		}
		for _, n := range funcs {
			m.V[compwire.GraphFieldFunctions] = append(m.V[compwire.GraphFieldFunctions],
				msgOf(map[int][]any{compwire.FuncCallerFieldID: {"id-" + n}, compwire.FuncCallerFieldName: {n}}))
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
	other.V[compwire.GraphFieldName] = []any{"Other"}
	if ok, _ := appendOnlyOf(prev, other); ok {
		t.Error("different graph name must not classify as append-only")
	}
}

func TestInterfaceSetsEqual(t *testing.T) {
	a := msgOf(map[int][]any{
		compwire.GraphFieldVariables: {varDef("v1", "x", 1)},
		compwire.GraphFieldFunctions: {msgOf(map[int][]any{compwire.FuncCallerFieldID: {"f"}, compwire.FuncCallerFieldName: {"Foo"}})},
	})
	b := msgOf(map[int][]any{
		compwire.GraphFieldVariables: {varDef("v1", "x", 2)},
		compwire.GraphFieldFunctions: {msgOf(map[int][]any{compwire.FuncCallerFieldID: {"f"}, compwire.FuncCallerFieldName: {"Foo"}})},
	})
	if !interfaceSetsEqual(a, b) {
		t.Error("identical member sets (diff type IDs) should be equal")
	}
	c := msgOf(map[int][]any{compwire.GraphFieldVariables: {varDef("v1", "y", 1)}})
	if interfaceSetsEqual(a, c) {
		t.Error("differing member sets should not be equal")
	}
	if !interfaceSetsEqual(nil, nil) {
		t.Error("nil graphs should compare equal")
	}
}

func TestChangedCallerCannotRemapOtherArithmetic(t *testing.T) {
	w := pairWalker{pairs: map[string]PairSpace{}, prevVals: map[string]map[uint64]bool{}}
	call := func(name string, id uint64) *compwire.Msg {
		return msgOf(map[int][]any{compwire.FuncCallerFieldName: {name}, compwire.FuncCallerFieldType: {id}})
	}
	arith := call("Invoke Arithmetic", 1061)
	w.walkFunc(arith, arith, "unchanged", false)
	w.walkFunc(arith, call("Get Variable", 95), "edited", false)
	if len(w.pairs["sigtype"][1061]) != 0 || !w.prevVals["sigtype"][1061] {
		t.Fatalf("changed caller polluted signature evidence: %v", w.pairs)
	}
}

// The declared sigtype observation must carry the typed flag from the
// walker itself: real member keys embed slash-bearing source paths,
// so the diagnostic field string alone cannot classify it (P3a
// regression: "Func ./Assets/Scripts/.../Type" has many slashes).
func TestDeclaredSigtypeObservationIsTyped(t *testing.T) {
	member := func(sigType, subSigType uint64) *compwire.Msg {
		sub := msgOf(map[int][]any{
			compwire.FuncCallerFieldName: {"Invoke Arithmetic"},
			compwire.FuncCallerFieldType: {subSigType},
		})
		return msgOf(map[int][]any{
			compwire.FuncCallerFieldID:            {"./Assets/Scripts/Combat/ChHit.fcg:3:5"},
			compwire.FuncCallerFieldName:          {"OnHit"},
			compwire.FuncCallerFieldType:          {sigType},
			compwire.FuncCallerFieldSubCallerData: {sub},
		})
	}
	iso := msgOf(map[int][]any{compwire.GraphFieldFunctions: {member(100301, 1061)}})
	prev := msgOf(map[int][]any{compwire.GraphFieldFunctions: {member(100401, 1061)}})
	var observations []idObservation
	_, _, conflicts := WalkPairsFull(nil, iso, prev, generation.GenMaps{}, generation.GenMaps{}, nil, nil, nil, nil, false, nil, &observations)
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}
	var declared, nested *idObservation
	for i := range observations {
		o := &observations[i]
		if o.space != "sigtype" {
			continue
		}
		if o.from == 100301 {
			declared = o
		}
		if o.from == 1061 {
			nested = o
		}
	}
	if declared == nil {
		t.Fatalf("no sigtype observation for declared member type: %+v", observations)
	}
	if !declared.declared {
		t.Fatalf("declared member Type observation must carry typed flag, got field %q", declared.field)
	}
	if declared.to != 100401 {
		t.Fatalf("declared observation pair = %d -> %d, want 100301 -> 100401", declared.from, declared.to)
	}
	if nested == nil {
		t.Fatalf("no sigtype observation for nested subcaller: %+v", observations)
	}
	if nested.declared {
		t.Fatalf("nested subcaller observation must not be declared, field %q", nested.field)
	}
}
