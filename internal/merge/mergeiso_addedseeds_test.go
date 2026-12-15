package merge

import (
	"testing"

	"craftland/internal/generation"
)

// addedTypeSeeds (mergeiso added-graph seeding): stable IDs seed
// identity, named custom IDs seed by name, unnamed custom IDs must
// never silently alias a prev-space number.
func TestAddedTypeSeeds(t *testing.T) {
	pinLegacyProfile(t)
	isoTypes := map[uint64]string{100001: "FakeComp", 100050: "OnlyInIso"}
	prevByName := map[string]uint64{"FakeComp": 100007}

	// Stable registry + named custom by name; named-but-absent in prev
	// stays unseeded without conflict.
	seeds, conflict := addedTypeSeedsFor(generation.ProcessGeneration.Load(), "vartype",
		map[uint64]bool{5: true, 100001: true, 100050: true},
		isoTypes, prevByName, false, map[uint64]bool{})
	if conflict {
		t.Fatal("unexpected conflict")
	}
	if seeds[5] != 5 {
		t.Errorf("stable id 5 must seed identity, got %v", seeds)
	}
	if seeds[100001] != 100007 {
		t.Errorf("named custom id must seed by name (100001->100007), got %v", seeds)
	}
	if _, ok := seeds[100050]; ok {
		t.Errorf("named-but-absent custom id must stay unseeded, got %v", seeds)
	}

	// Unnamed custom ID claimed in prev space: hard conflict (identity
	// seeding would alias a different prev type).
	if _, conflict := addedTypeSeedsFor(generation.ProcessGeneration.Load(), "vartype",
		map[uint64]bool{100099: true}, isoTypes, prevByName, false,
		map[uint64]bool{100099: true}); !conflict {
		t.Error("unnamed custom id claimed in prev space must conflict")
	}

	// Unnamed custom ID unclaimed: unseeded, no conflict (transform
	// will report it unmapped and the caller falls back, fail-closed).
	seeds, conflict = addedTypeSeedsFor(generation.ProcessGeneration.Load(), "vartype",
		map[uint64]bool{100099: true}, isoTypes, prevByName, false,
		map[uint64]bool{100007: true})
	if conflict {
		t.Fatal("unclaimed unnamed custom id must not conflict")
	}
	if _, ok := seeds[100099]; ok {
		t.Errorf("unnamed custom id must stay unseeded, got %v", seeds)
	}

	// Ambiguous prev name index + named custom ID: conflict.
	if _, conflict := addedTypeSeedsFor(generation.ProcessGeneration.Load(), "vartype",
		map[uint64]bool{100001: true}, isoTypes, prevByName, true,
		map[uint64]bool{}); !conflict {
		t.Error("ambiguous prev name index must conflict on named custom ids")
	}
}
