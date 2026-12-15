package merge

import (
	"testing"

	"craftland/internal/generation"
)

func TestResourceTypePairsUseSymbolDeclarations(t *testing.T) {
	idx := mergeIndexes{
		iso:  generationIndex{resourceTypes: map[uint64]string{694094: "EResKeyPrefab"}},
		prev: generationIndex{resourceTypes: map[uint64]string{369742: "EResKeyPrefab", 754400: "EResKeySprite"}},
	}
	for _, role := range []string{"rtype", "defparam", "vartype"} {
		if !idx.sameDeclaration(role, 694094, 369742) || idx.sameDeclaration(role, 694094, 754400) {
			t.Errorf("%s did not use the resource's declaration", role)
		}
	}
}

// buildRemapPlan must authorize a type change only through a classified
// retype at the exact member/field that changed. These cases pin the
// per-field override: a matching field path remaps to the prev ID of the
// NEW type name, any other path keeps the positional prev ID and then
// fails the declaration check instead of silently renaming the type.
func TestBuildRemapPlanRetypePerField(t *testing.T) {
	makeIdx := func(iso, prev map[uint64]string) *mergeIndexes {
		return &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: iso}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: prev}},
		}
	}
	plan1 := func(t *testing.T, idx *mergeIndexes, rt interfaceRetype, obs idObservation) (*remapPlan, error) {
		t.Helper()
		return idx.buildRemapPlan([]changedInfo{{
			rel:          "A.fcg",
			delta:        interfaceDelta{retypes: []interfaceRetype{rt}},
			observations: []idObservation{obs},
		}})
	}

	t.Run("vartype matching field overrides to new type prev id", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100101: "NewT"}, map[uint64]string{100201: "OldT", 100202: "NewT"})
		p, err := plan1(t, idx,
			interfaceRetype{Key: "VarKey", Kind: "vartype", IsoTypeID: 100101, PrevTypeID: 100201, NewTypePrevID: 100202},
			idObservation{space: "vartype", from: 100101, to: 100201, field: "Var VarKey/TypeID"})
		if err != nil || p.ids["vartype"][100101] != 100202 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("vartype wrong field fails closed", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100101: "NewT"}, map[uint64]string{100201: "OldT", 100202: "NewT"})
		if _, err := plan1(t, idx,
			interfaceRetype{Key: "VarKey", Kind: "vartype", IsoTypeID: 100101, PrevTypeID: 100201, NewTypePrevID: 100202},
			idObservation{space: "vartype", from: 100101, to: 100201, field: "Var Other/TypeID"}); err == nil {
			t.Fatal("retype at wrong field accepted")
		}
	})
	t.Run("sigtype matching field overrides", func(t *testing.T) {
		idx := makeIdx(nil, nil)
		p, err := plan1(t, idx,
			interfaceRetype{Key: "FuncKey", Kind: "sigtype", IsoTypeID: 100301, PrevTypeID: 100401, NewTypePrevID: 100402},
			idObservation{space: "sigtype", from: 100301, to: 100401, field: "Func FuncKey/Type", declared: true})
		if err != nil || p.ids["sigtype"][100301] != 100402 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("rtype matching field overrides", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100501: "NewT"}, map[uint64]string{100601: "OldT", 100602: "NewT"})
		p, err := plan1(t, idx,
			interfaceRetype{Key: "FuncKey", Kind: "rtype", IsoTypeID: 100501, PrevTypeID: 100601, NewTypePrevID: 100602},
			idObservation{space: "rtype", from: 100501, to: 100601, field: "Func FuncKey/ReturnType"})
		if err != nil || p.ids["rtype"][100501] != 100602 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("defparam type at declared index overrides", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100501: "NewT"}, map[uint64]string{100601: "OldT", 100602: "NewT"})
		p, err := plan1(t, idx,
			interfaceRetype{Key: "FuncKey", Kind: "defparam", ParamIndex: 1, IsoTypeID: 100501, PrevTypeID: 100601, NewTypePrevID: 100602},
			idObservation{space: "defparam", from: 100501, to: 100601, field: "Func FuncKey/DefParam.Type/1"})
		if err != nil || p.ids["defparam"][100501] != 100602 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("defparam type at wrong index fails closed", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100501: "NewT"}, map[uint64]string{100601: "OldT", 100602: "NewT"})
		if _, err := plan1(t, idx,
			interfaceRetype{Key: "FuncKey", Kind: "defparam", ParamIndex: 1, IsoTypeID: 100501, PrevTypeID: 100601, NewTypePrevID: 100602},
			idObservation{space: "defparam", from: 100501, to: 100601, field: "Func FuncKey/DefParam.Type/0"}); err == nil {
			t.Fatal("retype at wrong param index accepted")
		}
	})
	t.Run("defparam out-param field overrides", func(t *testing.T) {
		idx := makeIdx(map[uint64]string{100501: "NewT"}, map[uint64]string{100601: "OldT", 100602: "NewT"})
		p, err := plan1(t, idx,
			interfaceRetype{Key: "FuncKey", Kind: "defparam", ParamIndex: 1, OutParam: true, IsoTypeID: 100501, PrevTypeID: 100601, NewTypePrevID: 100602},
			idObservation{space: "defparam", from: 100501, to: 100601, field: "Func FuncKey/DefParam.OutType/1"})
		if err != nil || p.ids["defparam"][100501] != 100602 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
}

// validatePairSpaces branch coverage: every verdict it can return, with
// fixtures that isolate one rule at a time.
func TestValidatePairSpacesBranches(t *testing.T) {
	pinLegacyProfile(t)
	makeIdx := func() *mergeIndexes {
		return &mergeIndexes{ctx: generation.ProcessGeneration.Load(),
			iso: generationIndex{
				types:  generation.GenMaps{TypeByID: map[uint64]string{100001: "A", 100003: "OnlyIso"}},
				events: map[uint64]string{100011: "EvA"},
				enums:  map[string]generation.EnumInfo{"E1": {Name: "E1", Rev: map[uint64]string{1: "X"}}},
			},
			prev: generationIndex{
				types:  generation.GenMaps{TypeByID: map[uint64]string{100002: "B", 100004: "PrevOnly"}},
				events: map[uint64]string{100012: "EvB"},
				enums:  map[string]generation.EnumInfo{"E1": {Name: "E1", Rev: map[uint64]string{1: "Y"}}},
			},
		}
	}
	cases := []struct {
		name  string
		pairs map[string]map[uint64]map[uint64]bool
		want  string
	}{
		{"vartype stable registry drift", map[string]map[uint64]map[uint64]bool{"vartype": {3: {5: true}}}, VerdictFallbackPairUnstable},
		{"vartype custom name mismatch", map[string]map[uint64]map[uint64]bool{"vartype": {100001: {100002: true}}}, VerdictFallbackPairNameMismatch},
		{"vartype name asymmetry", map[string]map[uint64]map[uint64]bool{"vartype": {100001: {100099: true}}}, VerdictFallbackPairNameMismatch},
		{"rtype stable registry drift", map[string]map[uint64]map[uint64]bool{"rtype": {5: {3: true}}}, VerdictFallbackPairUnstable},
		{"event stable registry drift", map[string]map[uint64]map[uint64]bool{"event": {16: {17: true}}}, VerdictFallbackPairUnstable},
		{"event custom name mismatch", map[string]map[uint64]map[uint64]bool{"event": {100011: {100012: true}}}, VerdictFallbackPairNameMismatch},
		{"enum absent on prev side", map[string]map[uint64]map[uint64]bool{"enum:Nope": {1: {1: true}}}, VerdictFallbackEnumMissing},
		{"enum item name mismatch", map[string]map[uint64]map[uint64]bool{"enum:E1": {1: {1: true}}}, VerdictFallbackEnumPairMismatch},
		{"sigtype both unnamed positional allowance", map[string]map[uint64]map[uint64]bool{"sigtype": {100301: {100401: true}}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := makeIdx().validatePairSpaces(nil, tc.pairs, generation.NewDetail()); got != tc.want {
				t.Fatalf("verdict = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("same custom name accepted", func(t *testing.T) {
		idx := makeIdx()
		idx.prev.types.TypeByID[100002] = "A"
		if got := idx.validatePairSpaces(nil, map[string]map[uint64]map[uint64]bool{"vartype": {100001: {100002: true}}}, generation.NewDetail()); got != "" {
			t.Fatalf("verdict = %q, want pass", got)
		}
	})
}

// ComponentItems also carry resource-key enum type IDs. After a symbol
// regeneration those resolve only through the candidate assemblies'
// EnumByTID, never through the prev symbol's key table.
func TestValidateDependencyRowComponentEnumResolution(t *testing.T) {
	types := generation.GenMaps{
		TypeByID:  map[uint64]string{},
		EnumByTID: map[uint64]generation.EnumInfo{241141: {Name: "EResKeyPrefab", Rev: map[uint64]string{}}},
	}
	entry := map[string]any{"ComponentItems": []any{float64(241141)}}
	if err := generation.ValidateDependencyRow(entry, map[string]string{}, t.TempDir(), types, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("enum-typed component item rejected: %v", err)
	}
	entry["ComponentItems"] = []any{float64(241142)}
	if err := generation.ValidateDependencyRow(entry, map[string]string{}, t.TempDir(), types, nil, nil, nil, nil, nil); err == nil || !contains(err.Error(), "no declaration") {
		t.Fatalf("unresolved component item accepted: %v", err)
	}
}

// The non-identity PartialPropItems branch remaps owner and property by
// resolved name when both generations drift numerically.
func TestRemapPartialByName(t *testing.T) {
	ctx := &manifestPhaseCtx{
		mapsI: generation.GenMaps{TypeByID: map[uint64]string{100041: "MyComp"}},
		mapsP: generation.GenMaps{TypeByID: map[uint64]string{100007: "MyComp"}},
		flat:  FlatMaps{},
	}
	idx := manifestIndexes{
		prevNameToID:     map[string]uint64{"MyComp": 100007},
		isoPropByID:      map[uint64]string{100006: "Arg0"},
		prevPropNameToID: map[string]uint64{"Arg0": 100099},
	}
	r := &manifestRemapper{c: ctx, idx: idx, genCtx: generation.ProcessGeneration.Load()}
	entryP := map[string]any{"PartialPropItems": map[string]any{"100007": []any{float64(100099)}}}
	entryI := map[string]any{"PartialPropItems": map[string]any{"100041": []any{float64(100006)}}}
	if !r.remapPartialPropItems(entryP, entryI) {
		t.Fatal("by-name partial remap rejected")
	}
	got := entryP["PartialPropItems"].(map[string]any)["100007"].([]any)
	if len(got) != 1 || got[0] != float64(100099) {
		t.Fatalf("mapped partial = %v, want [100099]", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return len(sub) == 0
}
