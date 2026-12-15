package merge

import (
	"testing"

	"craftland/internal/generation"
)

// REA (GetIFuncCallerFuncTypeID @0x83fce0): FuncCaller.Type at a call site
// is profile-stable (API ID by name, or fixed caller-kind tags
// 55/56/1012-1015) and never generation-allocated. A non-identity pair in
// call context is therefore always wrong evidence and must fail the plan.
// Declared-function Type fields carry func-point type IDs whose stable
// identity is the define name (name-keyed type tree, redefinition fatal).
func TestBuildRemapPlanSigtypeIdentity(t *testing.T) {
	plan := func(idx *mergeIndexes, obs idObservation) (*remapPlan, error) {
		return idx.buildRemapPlan([]changedInfo{{rel: "A.fcg", observations: []idObservation{obs}}})
	}
	empty := &mergeIndexes{}

	t.Run("call context non-identity rejected", func(t *testing.T) {
		if _, err := plan(empty, idObservation{space: "sigtype", from: 1061, to: 95, field: "Func K/Params/FuncValue/Type"}); err == nil {
			t.Fatal("polluted call sigtype pair accepted")
		}
	})
	t.Run("rule caller non-identity rejected", func(t *testing.T) {
		if _, err := plan(empty, idObservation{space: "sigtype", from: 1014, to: 1012, field: "Rule.Caller/Type"}); err == nil {
			t.Fatal("caller-kind tag change accepted as pair evidence")
		}
	})
	t.Run("call context identity accepted", func(t *testing.T) {
		p, err := plan(empty, idObservation{space: "sigtype", from: 1061, to: 1061, field: "Func K/Sub/Type"})
		if err != nil || p.ids["sigtype"][1061] != 1061 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("declared func-point type remaps by define name", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "FnSig"}}},
		}
		p, err := plan(idx, idObservation{space: "sigtype", from: 100301, to: 100401, field: "Func K/Type", declared: true})
		if err != nil || p.ids["sigtype"][100301] != 100401 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("declared func-point name mismatch rejected", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "OtherSig"}}},
		}
		if _, err := plan(idx, idObservation{space: "sigtype", from: 100301, to: 100401, field: "Func K/Type", declared: true}); err == nil {
			t.Fatal("declared sigtype name mismatch accepted")
		}
	})
	// Regression (P3a): real member keys embed slash-bearing source
	// paths. The former strings.Count(field, "/") == 1 heuristic
	// classified these declared Type fields as call sites and
	// rejected legitimate func-point remaps. The typed declared
	// flag is the decider now, in both directions.
	t.Run("declared with real path-shaped key remaps", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "FnSig"}}},
		}
		obs := idObservation{space: "sigtype", from: 100301, to: 100401,
			field: "Func ./Assets/Scripts/Combat/ChHit.fcg|OnHit/Type", declared: true}
		p, err := plan(idx, obs)
		if err != nil || p.ids["sigtype"][100301] != 100401 {
			t.Fatalf("real-shaped declared observation rejected: plan=%v err=%v", p, err)
		}
	})
	t.Run("real-shaped field without typed flag still rejected", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "FnSig"}}},
		}
		obs := idObservation{space: "sigtype", from: 100301, to: 100401,
			field: "Func ./Assets/Scripts/Combat/ChHit.fcg|OnHit/Type"}
		if _, err := plan(idx, obs); err == nil {
			t.Fatal("untyped non-identity sigtype pair accepted")
		}
	})
}
