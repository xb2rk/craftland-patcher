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
		if _, err := plan(empty, idObservation{"sigtype", 1061, 95, "Func K/Params/FuncValue/Type"}); err == nil {
			t.Fatal("polluted call sigtype pair accepted")
		}
	})
	t.Run("rule caller non-identity rejected", func(t *testing.T) {
		if _, err := plan(empty, idObservation{"sigtype", 1014, 1012, "Rule.Caller/Type"}); err == nil {
			t.Fatal("caller-kind tag change accepted as pair evidence")
		}
	})
	t.Run("call context identity accepted", func(t *testing.T) {
		p, err := plan(empty, idObservation{"sigtype", 1061, 1061, "Func K/Sub/Type"})
		if err != nil || p.ids["sigtype"][1061] != 1061 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("declared func-point type remaps by define name", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "FnSig"}}},
		}
		p, err := plan(idx, idObservation{"sigtype", 100301, 100401, "Func K/Type"})
		if err != nil || p.ids["sigtype"][100301] != 100401 {
			t.Fatalf("plan=%v err=%v", p, err)
		}
	})
	t.Run("declared func-point name mismatch rejected", func(t *testing.T) {
		idx := &mergeIndexes{
			iso:  generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100301: "FnSig"}}},
			prev: generationIndex{types: generation.GenMaps{TypeByID: map[uint64]string{100401: "OtherSig"}}},
		}
		if _, err := plan(idx, idObservation{"sigtype", 100301, 100401, "Func K/Type"}); err == nil {
			t.Fatal("declared sigtype name mismatch accepted")
		}
	})
}
