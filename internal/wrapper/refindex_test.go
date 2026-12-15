package wrapper

import (
	"strings"
	"testing"
)

func deltaVar(id, name string) *Msg {
	return msgOf(map[int][]any{
		varDefFieldID:     {id},
		varDefFieldName:   {name},
		varDefFieldTypeID: {uint64(5)},
	})
}

func deltaFunc(id, name string) *Msg {
	return msgOf(map[int][]any{
		funcCallerFieldID:   {id},
		funcCallerFieldName: {name},
		funcCallerFieldType: {uint64(5)},
	})
}

func deltaGraph(vars, funcs []*Msg) *Msg {
	vv := make([]any, len(vars))
	for i, v := range vars {
		vv[i] = v
	}
	ff := make([]any, len(funcs))
	for i, f := range funcs {
		ff[i] = f
	}
	return msgOf(map[int][]any{
		graphFieldID:        {"g1"},
		graphFieldName:      {"G"},
		graphFieldVariables: vv,
		graphFieldFunctions: ff,
	})
}

func TestComputeInterfaceDelta(t *testing.T) {
	pinLegacyProfile(t)
	prev := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A"), deltaVar("Assets/G.fcg:5:2", "B")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo")},
	)
	iso := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A"), deltaVar("Assets/G.fcg:5:2", "Beta")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo"), deltaFunc("Assets/G.fcg:9:7", "Bar")},
	)
	d := computeInterfaceDelta(processGeneration.Load(), prev, iso, GenMaps{}, GenMaps{})
	if len(d.appendedKeys) != 1 || !strings.HasSuffix(d.appendedKeys[0], "|Bar") {
		t.Fatalf("appended = %v, want [..|Bar]", d.appendedKeys)
	}
	if len(d.deletedKeys) != 0 || len(d.deletedRawIDs) != 0 {
		t.Fatalf("deleted = %v %v, want empty (rename is not delete)", d.deletedKeys, d.deletedRawIDs)
	}
	if len(d.renames) != 1 || d.renames[0].RawID != "Assets/G.fcg:5:2" || d.renames[0].OldName != "B" || d.renames[0].NewName != "Beta" {
		t.Fatalf("renames = %+v", d.renames)
	}
	if !d.hasDeleteOrRename() || !d.hasChanges() {
		t.Fatal("rename must count as change")
	}

	isoDel := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo")},
	)
	d2 := computeInterfaceDelta(processGeneration.Load(), prev, isoDel, GenMaps{}, GenMaps{})
	if len(d2.deletedKeys) != 1 || !strings.HasSuffix(d2.deletedKeys[0], "|B") {
		t.Fatalf("deletedKeys = %v", d2.deletedKeys)
	}
	if len(d2.deletedRawIDs) != 1 || d2.deletedRawIDs[0] != "Assets/G.fcg:5:2" {
		t.Fatalf("deletedRawIDs = %v", d2.deletedRawIDs)
	}
	if len(d2.appendedKeys) != 0 || len(d2.renames) != 0 {
		t.Fatalf("delete-only delta polluted: %+v", d2)
	}

	d3 := computeInterfaceDelta(processGeneration.Load(), prev, prev, GenMaps{}, GenMaps{})
	if d3.hasChanges() {
		t.Fatalf("identical graphs must have empty delta: %+v", d3)
	}

	// Retype: same key, named type changes int -> string. The new
	// type must also exist in prev space (prev ID 9) for the serving
	// classification to engage; absent there it stays pair-gate
	// fallback by design.
	mapsP := GenMaps{TypeByID: map[uint64]string{5: "IntT", 9: "StrT"}}
	mapsI := GenMaps{TypeByID: map[uint64]string{6: "StrT"}}
	retyped := deltaVar("Assets/G.fcg:4:2", "A")
	retyped.V[varDefFieldTypeID] = []any{uint64(6)}
	isoRt := deltaGraph([]*Msg{retyped}, []*Msg{})
	prevRt := deltaGraph([]*Msg{deltaVar("Assets/G.fcg:4:2", "A")}, []*Msg{})
	d4 := computeInterfaceDelta(processGeneration.Load(), prevRt, isoRt, mapsI, mapsP)
	if len(d4.retypes) != 1 || d4.retypes[0].OldTypeName != "IntT" || d4.retypes[0].NewTypeName != "StrT" {
		t.Fatalf("retypes = %+v, want one IntT->StrT", d4.retypes)
	}
	if d4.retypes[0].NewTypePrevID == 0 || d4.retypes[0].NewTypeRendered == "" {
		t.Fatalf("retype must carry prev-space target: %+v", d4.retypes[0])
	}

	// Builtin scalar retype: int(3) -> string(5), neither in TypeByID.
	mkVar := func(tid uint64) *Msg {
		return msgOf(map[int][]any{
			varDefFieldID:     {"Assets/G.fcg:4:2"},
			varDefFieldName:   {"A"},
			varDefFieldTypeID: {tid},
		})
	}
	prevB := deltaGraph([]*Msg{mkVar(3)}, []*Msg{})
	isoB := deltaGraph([]*Msg{mkVar(5)}, []*Msg{})
	d6 := computeInterfaceDelta(processGeneration.Load(), prevB, isoB, GenMaps{}, GenMaps{})
	if len(d6.retypes) != 1 || d6.retypes[0].OldTypeName != "int" || d6.retypes[0].NewTypeName != "string" {
		t.Fatalf("builtin retypes = %+v, want int->string", d6.retypes)
	}
	if d6.retypes[0].NewTypePrevID != 5 || d6.retypes[0].NewTypeRendered != "#5" {
		t.Fatalf("builtin retype prev target = %+v, want prevID 5 rendered #5", d6.retypes[0])
	}
	if len(d4.appendedKeys) != 0 || len(d4.deletedKeys) != 0 {
		t.Fatalf("pure retype must not appear as append/delete: %+v", d4)
	}

	// Drifted rename: B renamed to Beta AND moved down (raw ID
	// changed), unique same-type candidate -> drifted rename pair.
	isoDrift := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A"), deltaVar("Assets/G.fcg:9:2", "Beta")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo")},
	)
	d5 := computeInterfaceDelta(processGeneration.Load(), prev, isoDrift, mapsP, mapsP)
	foundDrift := false
	for _, r := range d5.renames {
		if r.Drifted && r.OldName == "B" && r.NewName == "Beta" && r.RawID == "Assets/G.fcg:5:2" {
			foundDrift = true
		}
	}
	if !foundDrift || len(d5.deletedKeys) != 0 || len(d5.appendedKeys) != 0 {
		t.Fatalf("drifted rename not classified: %+v", d5)
	}
	if len(d5.driftedPrevRawIDs) != 1 || d5.driftedPrevRawIDs[0] != "Assets/G.fcg:5:2" {
		t.Fatalf("driftedPrevRawIDs = %v", d5.driftedPrevRawIDs)
	}
}

func TestFuncRetypeClassificationAndCanon(t *testing.T) {
	pinLegacyProfile(t)
	mkFunc := func(typ, ret uint64, defType, defOut uint64) *Msg {
		return msgOf(map[int][]any{
			funcCallerFieldID:            {"Assets/G.fcg:7:7"},
			funcCallerFieldName:          {"Foo"},
			funcCallerFieldType:          {typ},
			funcCallerFieldReturnType:    {ret},
			funcCallerFieldDefParamInfos: {msgOf(map[int][]any{1: {uint64(0)}, 2: {defType}, 3: {defOut}})},
		})
	}
	prev := deltaGraph(nil, []*Msg{mkFunc(3, 5, 3, 5)})
	iso := deltaGraph(nil, []*Msg{mkFunc(5, 3, 5, 3)})
	d := computeInterfaceDelta(processGeneration.Load(), prev, iso, GenMaps{}, GenMaps{})
	kinds := map[string]bool{}
	for _, rt := range d.retypes {
		kinds[rt.Kind+"/"+rt.NewTypeName] = true
	}
	for _, want := range []string{"sigtype/string", "rtype/int", "defparam/string", "defparam/int"} {
		if !kinds[want] {
			t.Fatalf("missing func retype %q in %+v", want, d.retypes)
		}
	}
	// Canon: F-line type segments rewritten to new rendered types.
	prevCanon := "F Assets/G.fcg|Foo=F(Assets/G.fcg:7:7|Foo|T#3|R#5|U-|D[0|#3|#5]|P[]|S[])\n"
	adjusted := canonAdjustForDelta(prevCanon, d)
	if !strings.Contains(adjusted, "|T#5|") || !strings.Contains(adjusted, "|R#3|") || !strings.Contains(adjusted, "D[0|#5|#3]") {
		t.Fatalf("func retype canon rewrite wrong:\n%s", adjusted)
	}
}

func TestCollectMemberRefsAndDanglingGate(t *testing.T) {
	const targetID = "Assets/G1.fcg:4:2"
	caller := msgOf(map[int][]any{
		funcCallerFieldID:   {targetID},
		funcCallerFieldName: {"Foo"},
		funcCallerFieldType: {uint64(5)},
	})
	g2 := msgOf(map[int][]any{
		graphFieldID:        {"g2"},
		graphFieldName:      {"G2"},
		graphFieldVariables: {msgOf(map[int][]any{varDefFieldID: {"Assets/G2.fcg:4:2"}, varDefFieldName: {"x"}})},
		graphFieldFunctions: {caller},
	})
	refs := collectMemberRefs(g2)
	if !refs[targetID] {
		t.Fatalf("refs must contain callee member ID %q, got %v", targetID, refs)
	}
	index := map[string]map[string]bool{
		targetID: {"Assets/G2.fcg": true, "Assets/G1.fcg": true},
	}
	delta := interfaceDelta{deletedRawIDs: []string{targetID}}
	if who, bad, _ := danglingDeltaRefs(index, delta, map[string]bool{"Assets/G1.fcg": true}); !bad || !strings.Contains(who, "G2") {
		t.Fatalf("unchanged referrer must block: who=%q bad=%v", who, bad)
	}
	if _, bad, _ := danglingDeltaRefs(index, delta, map[string]bool{"Assets/G1.fcg": true, "Assets/G2.fcg": true}); bad {
		t.Fatal("referrers inside the changed set must not block")
	}
	// Renames do not block (references are ID-addressed; the rename
	// preserves the position ID) but external referrers are counted.
	renameDelta := interfaceDelta{renamedRawIDs: []string{targetID}}
	_, bad, ext := danglingDeltaRefs(index, renameDelta, map[string]bool{"Assets/G1.fcg": true})
	if bad {
		t.Fatal("rename with external referrers must not block (ID-addressed refs)")
	}
	if ext != 1 {
		t.Fatalf("external rename referrers = %d, want 1 (G2)", ext)
	}
	if _, bad, ext := danglingDeltaRefs(index, renameDelta, map[string]bool{"Assets/G1.fcg": true, "Assets/G2.fcg": true}); bad || ext != 0 {
		t.Fatalf("rename with referrers only inside changed set: bad=%v ext=%d, want false/0", bad, ext)
	}
}

func TestCanonAdjustForDelta(t *testing.T) {
	prev := "G|G\nV Assets/G.fcg|A=#5=IntValue=1\nV Assets/G.fcg|B=#5=IntValue=2\nF Assets/G.fcg|Foo=F(x)\n"
	d := interfaceDelta{
		deletedKeys: []string{"Assets/G.fcg|B"},
		renames:     []interfaceRename{{RawID: "Assets/G.fcg:4:2", OldName: "A", NewName: "Alpha"}},
	}
	adjusted := canonAdjustForDelta(prev, d)
	if strings.Contains(adjusted, "|B=") {
		t.Fatalf("deleted member line must be dropped:\n%s", adjusted)
	}
	if !strings.Contains(adjusted, "V Assets/G.fcg|Alpha=#5=") {
		t.Fatalf("renamed member key must be rewritten:\n%s", adjusted)
	}
	if !strings.Contains(adjusted, "F Assets/G.fcg|Foo=") {
		t.Fatalf("untouched func line must survive:\n%s", adjusted)
	}

	// Retype: prev type segment rewritten to the new rendered type.
	rt := interfaceDelta{retypes: []interfaceRetype{{Key: "Assets/G.fcg|A", Kind: "vartype", NewTypeRendered: "#5"}}}
	adjusted2 := canonAdjustForDelta("V Assets/G.fcg|A=#3=IntValue=1\n", rt)
	if !strings.Contains(adjusted2, "V Assets/G.fcg|A=#5=") {
		t.Fatalf("retyped type segment must be rewritten:\n%s", adjusted2)
	}
}
