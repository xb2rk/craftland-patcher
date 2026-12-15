package wrapper

import (
	"os"
	"path/filepath"
	"strings"
)

// transformAndWriteGraphs transforms each changed graph (and each
// added graph, seeding its IDs by name first) into prev space and
// writes the blobs into mergedDir. A non-empty return is a terminal
// verdict; the caller removes mergedDir and returns via its fail path.
func (idx *mergeIndexes) transformAndWriteGraphs(changed []changedInfo, added []string, flat flatMaps, globalPrevVals map[string]map[uint64]bool, mergedDir string, detail map[string]any) string {
	for _, ch := range changed {
		mapping := flat
		if ch.bodyPairs != nil {
			prevIDs := invokeIDs(ch.prevG)
			for name, id := range invokeIDs(ch.isoG) {
				if id == 0 || id >= 100000 || prevIDs[name] != id || flat["sigtype"][id] != id {
					continue
				}
				if _, ok := ch.bodyPairs["sigtype"][id]; !ok {
					if ch.bodyPairs["sigtype"] == nil {
						ch.bodyPairs["sigtype"] = map[uint64]uint64{}
					}
					ch.bodyPairs["sigtype"][id] = id
				}
			}
			seedBuiltinCalls(ch, idx.prev.dir, flat)
			if !ch.bodyPairs.agreesWith(flat) {
				detail["conflictGraph"] = ch.rel
				return verdictFallbackConflicts
			}
			mapping = ch.bodyPairs
		}
		out, unmapped := transformGraph(ch.isoG, mapping, idx.iso.types, idx.iso.props, idx.iso.events)
		if !sameReplication(ch.isoG, out, idx.iso.props, idx.prev.props) {
			detail["conflictGraph"] = ch.rel
			return verdictFallbackCanonMismatch
		}
		if len(unmapped) > 0 {
			detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:min(5, len(unmapped))], ";"), 300)
			if ch.bodyPairs != nil {
				detail["conflictGraph"] = ch.rel
				return verdictFallbackConflicts
			}
			return verdictFallbackUnmapped
		}
		if ch.bodyPairs != nil {
			tr, ok := mapping.canonicalTypes()
			expected := canonGraphStrTr(ch.isoG, idx.iso.types, idx.iso.props, idx.iso.events, tr)
			if !ok || expected != canonGraphStr(out, idx.prev.types, idx.prev.props, idx.prev.events) {
				detail["conflictGraph"] = ch.rel
				return verdictFallbackCanonMismatch
			}
			detail["bodyGroupVerified"] = true
		}
		if ch.appendOnly || ch.delta.hasChanges() {
			// Every surviving pre-existing member's identity+type
			// must survive the transform in prev space (M2/full-
			// incremental oracle); values may legitimately differ
			// (that is the edit being served). Deleted members'
			// lines are dropped from the expectation and renamed
			// members' keys rewritten to their new names first.
			prevCanon := canonGraphStr(ch.prevG, idx.prev.types, idx.prev.props, idx.prev.events)
			if ch.delta.hasDeleteOrRename() {
				prevCanon = canonAdjustForDelta(prevCanon, ch.delta)
			}
			newCanon := canonGraphStr(out, idx.prev.types, idx.prev.props, idx.prev.events)
			if !canonPrevMembersPreserved(prevCanon, newCanon) {
				return verdictFallbackCanonMismatch
			}
		}
		pp := findBlobKind(idx.prev.dir, ch.rel, false)
		if pp == "" {
			return verdictFallbackBlobMissing
		}
		data := wrapBlob(encodeMsg(out, "Graph"))
		if err := os.WriteFile(filepath.Join(mergedDir, filepath.Base(pp)), data, 0o644); err != nil {
			return verdictFallbackWriteBlob
		}
	}
	if len(added) > 0 {
		prevTypeByName, prevTypeAmbiguous := indexIDsByName(idx.prev.types.TypeByID)
		prevEventByName, prevEventAmbiguous := indexIDsByName(idx.prev.events)
		prevPropByName, prevPropAmbiguous := indexIDsByName(idx.prev.props)
		addFlatSeed := func(space string, iv, fv uint64) bool {
			m := flat[space]
			if m == nil {
				m = map[uint64]uint64{}
				flat[space] = m
			}
			if existing, ok := m[iv]; ok && existing != fv {
				return false
			}
			m[iv] = fv
			return true
		}
		for _, rel := range added {
			pi := findBlobKind(idx.iso.dir, rel, false)
			if pi == "" {
				return verdictFallbackBlobMissing
			}
			gi := decodeMsg(unwrapBlob(readFileBytes(pi)), "Graph")
			if hasUnknownFields(gi) {
				return verdictFallbackUnknownField
			}
			sets := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(gi, sets, idx.iso.props, idx.iso.events)
			conflict := false
			for _, sp := range []string{"sigtype", "vartype", "defparam"} {
				seeds, bad := addedTypeSeeds(sets[sp], idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
				if bad {
					conflict = true
				}
				for iv, fv := range seeds {
					if !addFlatSeed(sp, iv, fv) {
						conflict = true
					}
				}
			}
			for id := range sets["rtype"] {
				if id < 100000 || int64(id) < 0 {
					if !addFlatSeed("rtype", id, id) {
						conflict = true
					}
					continue
				}
			}
			if !prevTypeAmbiguous {
				for id := range sets["rtype"] {
					if nm, ok := idx.iso.types.TypeByID[id]; ok {
						if pid, ok2 := prevTypeByName[nm]; ok2 {
							if !addFlatSeed("rtype", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			for id := range sets["event"] {
				if id < 100000 || int64(id) < 0 {
					if !addFlatSeed("event", id, id) {
						conflict = true
					}
					continue
				}
			}
			if !prevEventAmbiguous {
				for id := range sets["event"] {
					if nm, ok := idx.iso.events[id]; ok {
						if pid, ok2 := prevEventByName[nm]; ok2 {
							if !addFlatSeed("event", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			if !prevPropAmbiguous {
				for id := range sets["prop"] {
					if nm, ok := idx.iso.props[id]; ok {
						if pid, ok2 := prevPropByName[nm]; ok2 {
							if !addFlatSeed("prop", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			for _, info := range idx.iso.types.EnumByTID {
				prevInfo, ok := idx.prev.enums[info.Name]
				if !ok {
					continue
				}
				prevByItem := map[string]uint64{}
				for pv, item := range prevInfo.Rev {
					prevByItem[item] = pv
				}
				sp := "enum:" + info.Name
				for v, item := range info.Rev {
					if pv, ok2 := prevByItem[item]; ok2 {
						if !addFlatSeed(sp, v, pv) {
							conflict = true
						}
					}
				}
			}
			if conflict {
				return verdictFallbackConflicts
			}
			out, unmapped := transformGraph(gi, flat, idx.iso.types, idx.iso.props, idx.iso.events)
			if !sameReplication(gi, out, idx.iso.props, idx.prev.props) {
				detail["conflictGraph"] = rel
				return verdictFallbackCanonMismatch
			}
			if len(unmapped) > 0 {
				detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:min(5, len(unmapped))], ";"), 300)
				return verdictFallbackUnmapped
			}
			data := wrapBlob(encodeMsg(out, "Graph"))
			if err := os.WriteFile(filepath.Join(mergedDir, filepath.Base(pi)), data, 0o644); err != nil {
				return verdictFallbackWriteBlob
			}
		}
	}
	return ""
}
