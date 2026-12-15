package wrapper

import (
	"fmt"
	"strings"
)

// buildFlatMaps derives the per-space iso->prev maps for graph
// transforms from the validated global pairs, then applies the
// retype flat override (iso new-type ID maps to the prev-space ID of
// the new type name instead of the positional prev ID).
func buildFlatMaps(globalPairs map[string]map[uint64]map[uint64]bool, globalPrevVals map[string]map[uint64]bool, changed []changedInfo) flatMaps {
	retypePairs := map[string]bool{}
	for _, ch := range changed {
		for _, rt := range ch.delta.retypes {
			retypePairs[rt.Kind+"/"+u64s(rt.IsoTypeID)+"/"+u64s(rt.PrevTypeID)] = true
		}
	}
	flat := flatMaps{}
	for _, sp := range []string{"sigtype", "vartype", "defparam", "rtype", "event", "prop"} {
		m := map[uint64]uint64{}
		for v := range globalPrevVals[sp] {
			m[v] = v
		}
		for iv, fvs := range globalPairs[sp] {
			for fv := range fvs {
				m[iv] = fv
			}
		}
		flat[sp] = m
	}
	for sp, set := range globalPrevVals {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		if flat[sp] == nil {
			flat[sp] = map[uint64]uint64{}
		}
		for v := range set {
			flat[sp][v] = v
		}
	}
	for sp, m := range globalPairs {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		if flat[sp] == nil {
			flat[sp] = map[uint64]uint64{}
		}
		for iv, fvs := range m {
			for fv := range fvs {
				flat[sp][iv] = fv
			}
		}
	}
	// Retype flat override: positional pairing recorded
	// isoNewType -> prevOldType for retyped members; serving must
	// instead map the iso type ID to the PREV-space ID of the new
	// type name. Absent name in prev space -> fallback.
	if len(retypePairs) > 0 {
		for _, ch := range changed {
			for _, rt := range ch.delta.retypes {
				m := flat[rt.Kind]
				if m == nil {
					m = map[uint64]uint64{}
					flat[rt.Kind] = m
				}
				m[rt.IsoTypeID] = rt.NewTypePrevID
			}
		}
	}
	return flat
}

// seedAppendSpaces seeds flat-map entries for IDs used only by
// appended members (M2 append serving), by resolved name. Returns a
// terminal verdict or "".
func (idx *mergeIndexes) seedAppendSpaces(changed []changedInfo, flat flatMaps, globalPrevVals map[string]map[uint64]bool, detail map[string]any) string {
	appendGraphs := 0
	{
		var prevTypeByName, prevEventByName, prevPropByName map[string]uint64
		var prevTypeAmbiguous, prevEventAmbiguous, prevPropAmbiguous bool
		seedNamed := func(sp string, diff map[uint64]bool, isoByID map[uint64]string, prevByName map[string]uint64, ambiguous bool) bool {
			m := flat[sp]
			if m == nil {
				m = map[uint64]uint64{}
				flat[sp] = m
			}
			for id := range diff {
				var fv uint64
				var seeded bool
				switch {
				case id < 100000 || int64(id) < 0:
					fv, seeded = id, true
				default:
					nm, ok := isoByID[id]
					if !ok {
						if globalPrevVals[sp][id] {
							return true
						}
						continue
					}
					if ambiguous {
						return true
					}
					if pid, ok2 := prevByName[nm]; ok2 {
						fv, seeded = pid, true
					}
				}
				if seeded {
					if existing, exists := m[id]; exists && existing != fv {
						return true
					}
					m[id] = fv
				}
			}
			return false
		}
		for _, ch := range changed {
			if !ch.appendOnly && len(ch.delta.appendedKeys) == 0 {
				continue
			}
			appendGraphs++
			if prevTypeByName == nil {
				prevTypeByName, prevTypeAmbiguous = indexIDsByName(idx.prev.types.TypeByID)
				prevEventByName, prevEventAmbiguous = indexIDsByName(idx.prev.events)
				prevPropByName, prevPropAmbiguous = indexIDsByName(idx.prev.props)
			}
			setsI := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(ch.isoG, setsI, idx.iso.props, idx.iso.events)
			setsP := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(ch.prevG, setsP, idx.prev.props, idx.prev.events)
			diffOf := func(sp string) map[uint64]bool {
				out := map[uint64]bool{}
				for id := range setsI[sp] {
					if !setsP[sp][id] {
						out[id] = true
					}
				}
				return out
			}
			for _, sp := range []string{"sigtype", "vartype", "defparam"} {
				seeds, bad := addedTypeSeeds(diffOf(sp), idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
				if bad {
					detail["pairMismatch"] = fmt.Sprintf("m2 append seed conflict in %s (%s)", sp, ch.rel)
					return verdictFallbackConflicts
				}
				m := flat[sp]
				if m == nil {
					m = map[uint64]uint64{}
					flat[sp] = m
				}
				for iv, fv := range seeds {
					if existing, exists := m[iv]; exists && existing != fv {
						detail["pairMismatch"] = fmt.Sprintf("m2 append seed conflict in %s (%s)", sp, ch.rel)
						return verdictFallbackConflicts
					}
					m[iv] = fv
				}
			}
			if seedNamed("rtype", diffOf("rtype"), idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous) ||
				seedNamed("event", diffOf("event"), idx.iso.events, prevEventByName, prevEventAmbiguous) ||
				seedNamed("prop", diffOf("prop"), idx.iso.props, prevPropByName, prevPropAmbiguous) {
				detail["pairMismatch"] = fmt.Sprintf("m2 append seed conflict (%s)", ch.rel)
				return verdictFallbackConflicts
			}
		}
		if appendGraphs > 0 {
			detail["m2AppendGraphs"] = appendGraphs
		}
	}
	return ""
}

// indexIDsByName reports ambiguity for the entire space. Callers must
// never choose an ID by name when the space contains duplicate names.
func indexIDsByName(names map[uint64]string) (map[string]uint64, bool) {
	ids := make(map[string]uint64, len(names))
	ambiguous := false
	for id, name := range names {
		if _, exists := ids[name]; exists {
			ambiguous = true
		}
		ids[name] = id
	}
	return ids, ambiguous
}
