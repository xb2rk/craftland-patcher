package wrapper

import (
	"fmt"
)

// seedAppendSpaces seeds flat-map entries for IDs used only by
// appended members (M2 append serving), by resolved name. Returns a
// terminal verdict or "".
func (idx *mergeIndexes) seedAppendSpaces(changed []changedInfo, plan *remapPlan, globalPrevVals map[string]map[uint64]bool, detail map[string]any) string {
	appendGraphs := 0
	{
		var prevTypeByName, prevEventByName, prevPropByName map[string]uint64
		var prevTypeAmbiguous, prevEventAmbiguous, prevPropAmbiguous bool
		seedNamed := func(sp string, diff map[uint64]bool, isoByID map[uint64]string, prevByName map[string]uint64, ambiguous bool, rel string) bool {
			for id := range diff {
				var fv uint64
				var seeded bool
				switch {
				case idx.ctx.stableOperand(sp, id):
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
				if seeded && plan.add(sp, id, fv, rel+" appended declaration") != nil {
					return true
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
			collectGraphSpaceIDs(idx.ctx, ch.isoG, setsI, idx.iso.props, idx.iso.events)
			setsP := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(idx.ctx, ch.prevG, setsP, idx.prev.props, idx.prev.events)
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
				seeds, bad := addedTypeSeedsFor(idx.ctx, sp, diffOf(sp), idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
				if bad {
					detail["pairMismatch"] = fmt.Sprintf("m2 append seed conflict in %s (%s)", sp, ch.rel)
					return verdictFallbackConflicts
				}
				for iv, fv := range seeds {
					if err := plan.add(sp, iv, fv, ch.rel+" appended type"); err != nil {
						detail["pairMismatch"] = err.Error()
						return verdictFallbackConflicts
					}
				}
			}
			if seedNamed("rtype", diffOf("rtype"), idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous, ch.rel) ||
				seedNamed("event", diffOf("event"), idx.iso.events, prevEventByName, prevEventAmbiguous, ch.rel) ||
				seedNamed("prop", diffOf("prop"), idx.iso.props, prevPropByName, prevPropAmbiguous, ch.rel) {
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
