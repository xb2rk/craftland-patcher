package merge

import (
	"testing"

	"craftland/internal/generation"
)

func TestMergeIndexSpaces(t *testing.T) {
	pinLegacyProfile(t)
	// The same isolated ID denotes a property and an unrelated event.
	idx := mergeIndexes{ctx: generation.ProcessGeneration.Load(),
		iso:  generationIndex{props: map[uint64]string{100873: "ZombieStateComp._Owner"}, events: map[uint64]string{100873: "Spawn"}},
		prev: generationIndex{props: map[uint64]string{100882: "ZombieStateComp._Owner"}, events: map[uint64]string{100911: "Spawn"}},
	}
	pairs := map[string]map[uint64]map[uint64]bool{
		"prop":  {100873: {100882: true}},
		"event": {100873: {100911: true}},
	}
	detail := generation.NewDetail()
	if v := idx.validatePairSpaces(nil, pairs, detail); v != "" {
		t.Fatal(v, detail)
	}
	plan, err := idx.buildRemapPlan([]changedInfo{{rel: "fixture.fcg", observations: []idObservation{{space: "prop", from: 100873, to: 100882, field: "operand"}, {space: "event", from: 100873, to: 100911, field: "operand"}}}})
	if err != nil {
		t.Fatal(err)
	}
	flat := plan.ids
	if flat["prop"][100873] != 100882 || flat["event"][100873] != 100911 {
		t.Fatal(flat)
	}
	for _, bad := range []map[uint64]string{{100882: "Other._Owner"}, nil} {
		idx.prev.props = bad
		if v := idx.validatePairSpaces(nil, pairs, detail); v != VerdictFallbackPairNameMismatch {
			t.Fatal(v, detail)
		}
	}
}

func TestIndexIDsByName(t *testing.T) {
	ids, bad := indexIDsByName(map[uint64]string{0: "zero", 100873: "owner"})
	if bad || len(ids) != 2 || ids["owner"] != 100873 {
		t.Fatal(ids, bad)
	}
	if _, bad = indexIDsByName(map[uint64]string{0: "owner", 100873: "owner"}); !bad {
		t.Fatal("duplicate name accepted")
	}
	if ids, bad = indexIDsByName(nil); bad || ids == nil || len(ids) != 0 {
		t.Fatal("expected initialized empty index")
	}
}
