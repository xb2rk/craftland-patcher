package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"craftland/internal/strutil"
	"fmt"
	"path/filepath"
	"strings"
)

// generationIndex keeps the names and IDs of one compiler output together.
// Numeric IDs are only meaningful within their own generation and space.
type generationIndex struct {
	dir           string
	types         GenMaps
	props, events map[uint64]string
	resourceTypes map[uint64]string
	enums         map[string]EnumInfo
}

type mergeIndexes struct {
	iso, prev generationIndex
	// ctx is the pinned generation context threaded in by the caller
	// at index load; all registry accessors below take it explicitly
	// instead of re-reading the pin.
	ctx *generation.Context
}

func loadMergeIndexes(ctx *generation.Context, isoDir, prevDir string) (*mergeIndexes, bool) {
	idx := &mergeIndexes{ctx: ctx}
	idx.iso.dir, idx.prev.dir = isoDir, prevDir
	idx.iso.types, idx.prev.types = generation.BuildGenMaps(isoDir), generation.BuildGenMaps(prevDir)
	idx.iso.resourceTypes = generation.ResourceKeyIDs(filepath.Join(filepath.Dir(isoDir), "Temp", "UGCLanguage", generation.EditorGenDirName))
	idx.prev.resourceTypes = generation.ResourceKeyIDs(filepath.Join(filepath.Dir(prevDir), generation.EditorGenDirName))
	idx.iso.props, idx.prev.props = propNameIndex(isoDir), propNameIndex(prevDir)
	idx.iso.events, idx.prev.events = eventIndexByID(isoDir), eventIndexByID(prevDir)
	var isoOK, prevOK bool
	idx.iso.enums, isoOK = enumIndexByName(idx.iso.types)
	idx.prev.enums, prevOK = enumIndexByName(idx.prev.types)
	return idx, isoOK && prevOK
}

// changedInfo is one changed graph's paired-walk outcome.
type changedInfo struct {
	bodyPairs    flatMaps
	observations []idObservation
	rel          string
	isoG         *compwire.Msg
	prevG        *compwire.Msg
	isoPath      string
	appendOnly   bool
	delta        interfaceDelta
}

// collectChangedPairs runs the paired walks over changed files
// (interface + assembly gates, ID pairs, global pair accumulation).
// A non-empty returned verdict is terminal for the merge (detail has
// already been populated exactly as the inline loop did).
func (idx *mergeIndexes) collectChangedPairs(modified []string, detail map[string]any) ([]changedInfo, map[string]memberMove, map[string]map[uint64]map[uint64]bool, map[string]map[uint64]bool, string) {
	globalPairs := map[string]map[uint64]map[uint64]bool{}
	globalPrevVals := map[string]map[uint64]bool{}
	var changed []changedInfo
	moves := map[string]memberMove{}
	for _, rel := range modified {
		if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
			// Already validated by the normalized-text gate in tryMergeServe:
			// semantically unchanged contracts keep the snapshot assembly.
			continue
		}
		pg := findBlobKind(idx.iso.dir, rel, false)
		pp := findBlobKind(idx.prev.dir, rel, false)
		if pg == "" || pp == "" {
			return nil, nil, nil, nil, verdictFallbackBlobMissing
		}
		gi := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pg)), "Graph")
		ga := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pp)), "Graph")
		if !recordMemberMoves(ga, gi, moves) {
			return nil, nil, nil, nil, verdictFallbackConflicts
		}
		isAppend := false
		delta := computeInterfaceDelta(idx.ctx, ga, gi, idx.iso.types, idx.prev.types)
		if !interfaceSetsEqual(gi, ga) || len(delta.retypes) > 0 {
			// Classification is always recorded in shadow detail.
			// Append-only growth serves under M2 (docs/M2-DESIGN.md);
			// deletions/renames/retypes serve only under full-
			// incremental (docs/RESEARCH-FULL-INCREMENTAL.md) and
			// additionally pass the reference gate after this loop.
			// Anything else stays fail-closed.
			appendOnly := len(delta.appendedKeys) > 0 && !delta.hasDeleteOrRename()
			if appendOnly {
				detail["interfaceAppendOnly"] = true
				detail["interfaceAddedMembers"] = len(delta.appendedKeys)
			}
			serving := (appendOnly && appendServingEnabled()) ||
				(fullIncrementalEnabled() && delta.hasChanges())
			if !serving {
				return nil, nil, nil, nil, verdictFallbackInterfaceChanged
			}
			isAppend = appendOnly
		}
		if hasUnknownFields(gi) {
			return nil, nil, nil, nil, verdictFallbackUnknownField
		}
		var observations []idObservation
		pairs, prevVals, conflicts := walkPairsFull(idx.ctx, gi, ga, idx.iso.types, idx.prev.types, idx.iso.props, idx.prev.props, idx.iso.events, idx.prev.events, true, nil, &observations)
		var bodyPairs flatMaps
		bodyMismatch := ""
		for _, c := range conflicts {
			if strings.HasPrefix(c, "subcaller group size mismatch") || strings.HasPrefix(c, "subcaller canonical mismatch") {
				bodyMismatch = c
				break
			}
		}
		if bodyMismatch != "" {
			detail["bodyGroupMismatch"] = strutil.TruncateStr(rel+" "+bodyMismatch, 300)
			if !delta.hasChanges() && interfaceSetsEqual(gi, ga) {
				bodyPairs = flatMaps{}
				observations = nil
				pairs, prevVals, conflicts = walkPairsFull(idx.ctx, gi, ga, idx.iso.types, idx.prev.types, idx.iso.props, idx.prev.props, idx.iso.events, idx.prev.events, true, bodyPairs, &observations)
			}
		}
		if len(conflicts) > 0 {
			detail["conflictGraph"] = rel
			detail["conflicts"] = strutil.TruncateStr(fmt.Sprint(conflicts[:min(3, len(conflicts))]), 300)
			return nil, nil, nil, nil, verdictFallbackConflicts
		}
		for sp, m := range pairs {
			if globalPairs[sp] == nil {
				globalPairs[sp] = map[uint64]map[uint64]bool{}
			}
			for iv, fvs := range m {
				if globalPairs[sp][iv] == nil {
					globalPairs[sp][iv] = map[uint64]bool{}
				}
				for fv := range fvs {
					globalPairs[sp][iv][fv] = true
				}
				if len(globalPairs[sp][iv]) > 1 {
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d -> multiple prev values", sp, iv)
					return nil, nil, nil, nil, verdictFallbackConflicts
				}
			}
		}
		for sp, set := range prevVals {
			if globalPrevVals[sp] == nil {
				globalPrevVals[sp] = map[uint64]bool{}
			}
			for v := range set {
				globalPrevVals[sp][v] = true
			}
		}
		changed = append(changed, changedInfo{rel: rel, isoG: gi, prevG: ga, isoPath: pg, appendOnly: isAppend, delta: delta, bodyPairs: bodyPairs, observations: observations})
	}
	return changed, moves, globalPairs, globalPrevVals, ""
}

// checkFullIncrementalRefGate applies the full-incremental reference
// gate: deleted/renamed members must not be referenced by graphs
// outside the changed set. Returns a terminal verdict or "".
func checkFullIncrementalRefGate(changed []changedInfo, prevCompiled string, g2p map[string]string, detail map[string]any) string {
	// Full-incremental reference gate: deleted/renamed members must
	// not be referenced by any graph outside the changed set (those
	// graphs serve prev blobs byte-identical; a dangling reference
	// would pair a stale referrer with output that no longer defines
	// the member — the compiler would reject this in a full compile,
	// but the isolated compile of the changed graph cannot see it).
	if fullIncrementalEnabled() {
		changedRelSet := map[string]bool{}
		needRefGate := false
		for _, ch := range changed {
			changedRelSet[ch.rel] = true
			if ch.delta.hasDeleteOrRename() {
				needRefGate = true
			}
		}
		if needRefGate {
			refIndex := buildMemberReferenceIndex(prevCompiled, g2p)
			externalRenames := 0
			for _, ch := range changed {
				who, bad, extRenames := danglingDeltaRefs(refIndex, ch.delta, changedRelSet)
				externalRenames += extRenames
				if bad {
					detail["danglingRef"] = strutil.TruncateStr(who, 300)
					return verdictFallbackInterfaceChanged
				}
			}
			detail["fullIncrementalRefsChecked"] = true
			if externalRenames > 0 {
				detail["renameExternalRefs"] = externalRenames
			}
		}
	}
	return ""
}
