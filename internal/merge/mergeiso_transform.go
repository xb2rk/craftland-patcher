package merge

import (
	"path/filepath"
	"strings"

	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"craftland/internal/strutil"
)

// builtinPlanAdapter exposes the merge remap plan through
// generation.BuiltinPlan for SeedBuiltinCalls. (Moved from the
// wrapper generation_shim adapter, which existed only for this
// call site; the remap plan now lives in this package.)
type builtinPlanAdapter struct{ plan *remapPlan }

func (a builtinPlanAdapter) Add(space string, from, to uint64, origin string) error {
	return a.plan.add(space, from, to, origin)
}

func (a builtinPlanAdapter) IDs() map[string]map[uint64]uint64 { return a.plan.ids }

func seedBuiltinCalls(ctx *generation.Context, ch changedInfo, dir string, plan *remapPlan) error {
	return generation.SeedBuiltinCalls(ctx, ch.bodyPairs, ch.isoG, ch.rel, dir, builtinPlanAdapter{plan})
}

// planGraphs prepares the transformed blobs before writing a candidate.
func (idx *mergeIndexes) planGraphs(changed []changedInfo, added []string, plan *remapPlan, globalPrevVals map[string]map[uint64]bool, files map[string][]byte, detail map[string]any) string {
	flat := plan.ids
	for _, ch := range changed {
		mapping := flat
		if ch.bodyPairs != nil {
			prevIDs := invokeIDs(idx.ctx, ch.prevG)
			for name, id := range invokeIDs(idx.ctx, ch.isoG) {
				if id == 0 || !idx.ctx.ReservedID(id) || prevIDs[name] != id || flat["sigtype"][id] != id {
					continue
				}
				if _, ok := ch.bodyPairs["sigtype"][id]; !ok {
					if ch.bodyPairs["sigtype"] == nil {
						ch.bodyPairs["sigtype"] = map[uint64]uint64{}
					}
					ch.bodyPairs["sigtype"][id] = id
				}
			}
			if err := seedBuiltinCalls(idx.ctx, ch, idx.prev.dir, plan); err != nil {
				detail["pairMismatch"] = err.Error()
				return VerdictFallbackConflicts
			}
			if !ch.bodyPairs.agreesWith(flat) {
				detail["conflictGraph"] = ch.rel
				return VerdictFallbackConflicts
			}
			mapping = ch.bodyPairs
		}
		out, unmapped := TransformGraph(idx.ctx, ch.isoG, mapping, idx.iso.types, idx.iso.props, idx.iso.events)
		if !generation.SameReplication(idx.ctx, ch.isoG, out, idx.iso.props, idx.prev.props) {
			detail["conflictGraph"] = ch.rel
			return VerdictFallbackCanonMismatch
		}
		if len(unmapped) > 0 {
			detail["unmappedSample"] = strutil.TruncateStr(strings.Join(unmapped[:min(5, len(unmapped))], ";"), 300)
			if ch.bodyPairs != nil {
				detail["conflictGraph"] = ch.rel
				return VerdictFallbackConflicts
			}
			return VerdictFallbackUnmapped
		}
		if ch.bodyPairs != nil {
			tr, ok := mapping.canonicalTypes()
			expected := CanonGraphStrTr(idx.ctx, ch.isoG, idx.iso.types, idx.iso.props, idx.iso.events, tr)
			if !ok || expected != CanonGraphStr(idx.ctx, out, idx.prev.types, idx.prev.props, idx.prev.events) {
				detail["conflictGraph"] = ch.rel
				return VerdictFallbackCanonMismatch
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
			prevCanon := CanonGraphStr(idx.ctx, ch.prevG, idx.prev.types, idx.prev.props, idx.prev.events)
			if ch.delta.hasDeleteOrRename() {
				prevCanon = canonAdjustForDelta(prevCanon, ch.delta)
			}
			newCanon := CanonGraphStr(idx.ctx, out, idx.prev.types, idx.prev.props, idx.prev.events)
			if !canonPrevMembersPreserved(prevCanon, newCanon) {
				return VerdictFallbackCanonMismatch
			}
		}
		pp := generation.FindBlobKind(idx.prev.dir, ch.rel, false)
		if pp == "" {
			return VerdictFallbackBlobMissing
		}
		data := compwire.WrapBlob(compwire.EncodeMsg(out, "Graph"))
		files[filepath.Base(pp)] = data
	}
	if len(added) > 0 {
		prevTypeByName, prevTypeAmbiguous := indexIDsByName(idx.prev.types.TypeByID)
		prevEventByName, prevEventAmbiguous := indexIDsByName(idx.prev.events)
		prevPropByName, prevPropAmbiguous := indexIDsByName(idx.prev.props)
		for _, rel := range added {
			addFlatSeed := func(space string, iv, fv uint64) bool {
				return plan.add(space, iv, fv, rel+" added declaration") == nil
			}
			pi := generation.FindBlobKind(idx.iso.dir, rel, false)
			if pi == "" {
				return VerdictFallbackBlobMissing
			}
			gi := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pi)), "Graph")
			if generation.HasUnknownFields(gi) {
				return VerdictFallbackUnknownField
			}
			sets := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(idx.ctx, gi, sets, idx.iso.props, idx.iso.events)
			conflict := false
			for _, sp := range []string{"sigtype", "vartype", "defparam"} {
				seeds, bad := addedTypeSeedsFor(idx.ctx, sp, sets[sp], idx.iso.types.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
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
				if idx.ctx.StableOperand("rtype", id) {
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
				if idx.ctx.StableOperand("event", id) {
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
				return VerdictFallbackConflicts
			}
			out, unmapped := TransformGraph(idx.ctx, gi, flat, idx.iso.types, idx.iso.props, idx.iso.events)
			if !generation.SameReplication(idx.ctx, gi, out, idx.iso.props, idx.prev.props) {
				detail["conflictGraph"] = rel
				return VerdictFallbackCanonMismatch
			}
			if len(unmapped) > 0 {
				detail["unmappedSample"] = strutil.TruncateStr(strings.Join(unmapped[:min(5, len(unmapped))], ";"), 300)
				return VerdictFallbackUnmapped
			}
			data := compwire.WrapBlob(compwire.EncodeMsg(out, "Graph"))
			files[filepath.Base(pi)] = data
		}
	}
	return ""
}
