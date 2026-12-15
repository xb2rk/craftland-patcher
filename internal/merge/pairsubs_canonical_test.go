package merge

import (
	"testing"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// Same-name subcallers swapped between generations must pair by canonical
// body, never by position: positional pairing would map each caller's
// param types onto the other's. In strict mode an edited body yields a
// canonical-mismatch conflict (triggering the evidence re-walk); in
// evidence mode the remainder pairs by relative order.
func TestPairSubsCanonicalMatching(t *testing.T) {
	sub := func(name string, sigtype, paramType, lit uint64) *compwire.Msg {
		return msgOf(map[int][]any{
			compwire.FuncCallerFieldID:            {name + ":1:1"},
			compwire.FuncCallerFieldName:          {name},
			compwire.FuncCallerFieldType:          {sigtype},
			compwire.FuncCallerFieldParamTypes:    {[]uint64{paramType}},
			compwire.FuncCallerFieldDefParamInfos: {msgOf(map[int][]any{compwire.FuncDefParamFieldType: {paramType}})},
			compwire.FuncCallerFieldParams: {msgOf(map[int][]any{
				compwire.VarValueFieldIsInt64:    {uint64(1)},
				compwire.VarValueFieldInt64Value: {lit},
			})},
		})
	}
	wrap := func(subs ...*compwire.Msg) *compwire.Msg {
		decl := msgOf(map[int][]any{
			compwire.FuncCallerFieldID:            {"f:1:1"},
			compwire.FuncCallerFieldName:          {"F"},
			compwire.FuncCallerFieldSubCallerData: {subs[0], subs[1]},
		})
		_ = subs
		return msgOf(map[int][]any{compwire.GraphFieldFunctions: {decl}})
	}
	isoG := wrap(
		sub("Invoke Alpha", 2001, 100301, 111),
		sub("Invoke Alpha", 2002, 100302, 222),
	)
	prevG := wrap(
		sub("Invoke Alpha", 2002, 100402, 222), // B first in prev
		sub("Invoke Alpha", 2001, 100401, 111), // A second in prev
	)
	emptyMaps := generation.GenMaps{TypeByID: map[uint64]string{}, EnumByTID: map[uint64]generation.EnumInfo{}}

	t.Run("reorder pairs by body in strict mode", func(t *testing.T) {
		pairs, _, conflicts := WalkPairsFull(generation.ProcessGeneration.Load(), isoG, prevG, emptyMaps, emptyMaps, nil, nil, nil, nil, true, nil)
		if len(conflicts) != 0 {
			t.Fatalf("conflicts: %v", conflicts)
		}
		// defparam space carries the distinguishing param types.
		if !pairs["defparam"][100301][100401] || !pairs["defparam"][100302][100402] {
			t.Fatalf("canonical pairs missing: %v", pairs["defparam"])
		}
		if pairs["defparam"][100301][100402] {
			t.Fatal("positional cross-pair recorded")
		}
	})

	t.Run("edited body conflicts in strict mode and pairs in evidence mode", func(t *testing.T) {
		editedPrev := wrap(
			sub("Invoke Alpha", 2002, 100402, 999), // B edited: literal changed
			sub("Invoke Alpha", 2001, 100401, 111),
		)
		_, _, conflicts := WalkPairsFull(generation.ProcessGeneration.Load(), isoG, editedPrev, emptyMaps, emptyMaps, nil, nil, nil, nil, true, nil)
		found := false
		for _, c := range conflicts {
			if len(c) >= 28 && c[:28] == "subcaller canonical mismatch" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected canonical mismatch conflict, got %v", conflicts)
		}
		pairs, _, conflicts := WalkPairsFull(generation.ProcessGeneration.Load(), isoG, editedPrev, emptyMaps, emptyMaps, nil, nil, nil, nil, true, FlatMaps{})
		for _, c := range conflicts {
			if len(c) >= 28 && c[:28] == "subcaller canonical mismatch" {
				t.Fatalf("evidence mode kept strict conflict: %v", conflicts)
			}
		}
		if !pairs["defparam"][100301][100401] || !pairs["defparam"][100302][100402] {
			t.Fatalf("evidence-mode pairs missing: %v", pairs["defparam"])
		}
	})
}
