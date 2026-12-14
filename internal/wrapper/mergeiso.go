package wrapper

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// mergeiso: previous-space merge-serve orchestration — tryMergeServe
// (pre-gates P1-P10, stub attempt, isolated compile) and mergeFromIso
// (post gates, with its manifest-rewrite phase extracted to manifestphase.go).
// Ported from wrapper/serve.go (v1) per
// docs/audits/v2-wrapper-design.md section 1.1 (mergeiso.go role) and
// section 2.2 (P-MERGE-PRE / P-ISO / P-MERGE-POST); mechanically split
// out of merge.go with bodies v1-verbatim. Gate order, verdict strings
// and detail-map fields are v1's exactly. The real compiler path is an
// explicit parameter (the single resolveRealExe result, design 1.3)
// instead of v1's realExePath() re-resolution. Manifest/blob/index
// helpers live in manifest.go; the field-17 replication-space logic in
// collectPairs/transformGraph (graphpair.go) is deliberately not
// unified with replSpaceOfFunc (canon.go).

// tryMergeServe attempts the previous-space incremental merge: the previous
// snapshot's compiled output is served byte-identical except for the graphs
// of modified files, which are recompiled in isolation and remapped from the
// isolated generation's ID space into the snapshot's ID space via paired
// walks. The caller restores the snapshot's editorGen so registration IDs
// stay in the same space. Any doubt -> fallback to a full compile.
func tryMergeServe(cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, map[string]any) {
	detail := map[string]any{}
	pre := mergePreGates(cwd, hasFlags, egenAbs, prevDir, realExe, prevHashes, hashes, detail)
	if pre.verdict != "" {
		return "", nil, nil, pre.verdict, detail
	}
	modified, added := pre.modified, pre.added
	compileEgen := pre.compileEgen
	prevCompiled := pre.prevCompiled
	prevManifest := pre.prevManifest
	g2p := pre.g2p
	changedGIDs := pre.changedGIDs
	changedGIDSet := pre.changedGIDSet
	closure := pre.closure
	cacheRoot := pre.cacheRoot
	// A normalized-only contract edit has no graph to transform. Avoid
	// introducing a second compiler generation or rewriting ScriptDepend.
	if len(changedGIDs) == 0 && len(added) == 0 {
		if _, _, remap, blocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), compileEgen); remap || blocked {
			return "", nil, nil, verdictFallbackRegistrationChanged, detail
		}
		dir, err := os.MkdirTemp(cacheRoot, "contract-reuse-")
		if err != nil {
			return "", nil, nil, verdictFallbackMergeCopy, detail
		}
		out, e1 := os.ReadFile(filepath.Join(prevDir, snapshotStdoutName))
		stderr, e2 := os.ReadFile(filepath.Join(prevDir, snapshotStderrName))
		if e1 != nil || e2 != nil || copyTreeDir(prevCompiled, dir) != nil {
			_ = os.RemoveAll(dir)
			return "", nil, nil, verdictFallbackMergeCopy, detail
		}
		detail["contractReuse"] = true
		return dir, out, stderr, verdictPass, detail
	}
	if handled, dir, outB, errB, verdict := tryEarlyServeAttempts(cwd, vals, hasFlags, compileEgen, realExe, cacheRoot, prevDir, prevManifest, g2p, closure, changedGIDSet, modified, changedGIDs, added, detail); handled {
		return dir, outB, errB, verdict, detail
	}
	isoDir, isoCompiled, isoManifest, isoOutB, isoErrB, isoVerdict := runIsolatedCompile(cwd, vals, hasFlags, egenAbs, compileEgen, realExe, cacheRoot, closure, changedGIDSet, g2p, modified, added, prevCompiled, detail)
	if isoDir != "" {
		defer os.RemoveAll(isoDir)
	}
	if isoVerdict != "" {
		return "", nil, nil, isoVerdict, detail
	}
	return mergeFromIso(isoCompiled, isoManifest, prevDir, compileEgen, prevManifest, g2p, changedGIDSet, modified, changedGIDs, added, cacheRoot, isoOutB, isoErrB, detail)
}

// collectGraphSpaceIDs gathers generation-local ID values used by a graph
// per position space, for seeding identity/name maps when transforming a
// newly added graph that has no previous counterpart.
func collectGraphSpaceIDs(g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string) {
	scanGraphIDs(g, sets, isoPropByID, isoEventByID, nil)
}

// A missing signature may use identity only when the same Invoke name
// has exactly that one ID in both graphs. The merge also checks flat.
func invokeIDs(g *Msg) map[string]uint64 {
	ids := map[string]uint64{}
	scanGraphIDs(g, nil, nil, nil, func(f *Msg) {
		name := msgStr(f, funcCallerFieldName)
		if !strings.HasPrefix(name, "Invoke ") {
			return
		}
		id, _ := msgVar(f, funcCallerFieldType)
		if old, ok := ids[name]; ok && old != id {
			id = 0
		}
		ids[name] = id
	})
	return ids
}

func scanGraphIDs(g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string, visit func(*Msg)) {
	add := func(space string, id uint64) {
		if sets == nil {
			return
		}
		if sets[space] == nil {
			sets[space] = map[uint64]bool{}
		}
		sets[space][id] = true
	}
	addAll := func(space string, m *Msg, field int) {
		for _, x := range m.V[field] {
			if u, ok := x.(uint64); ok {
				add(space, u)
			}
			if lst, ok := x.([]uint64); ok {
				for _, u := range lst {
					add(space, u)
				}
			}
		}
	}
	var walkVV func(v *Msg)
	var walkFunc func(f *Msg)
	walkVV = func(v *Msg) {
		if v == nil {
			return
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			walkVV(x)
		}
		for _, x := range msgList(v, varValueFieldFuncValue) {
			walkFunc(x)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				walkVV(x)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				walkVV(x)
			}
		}
	}
	var collect17 func(v *Msg, space string, idx map[uint64]string)
	collect17 = func(v *Msg, space string, idx map[uint64]string) {
		if v == nil {
			return
		}
		for _, x := range v.V[varValueFieldInt64Value] {
			if u, ok := x.(uint64); ok {
				if _, known := idx[u]; known {
					add(space, u)
				}
			}
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			collect17(x, space, idx)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				collect17(x, space, idx)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				collect17(x, space, idx)
			}
		}
	}
	walkFunc = func(f *Msg) {
		if f == nil {
			return
		}
		if visit != nil {
			visit(f)
		}
		addAll("sigtype", f, funcCallerFieldType)
		addAll("rtype", f, funcCallerFieldReturnType)
		for _, x := range msgPacked(f, funcCallerFieldParamTypes) {
			add("defparam", x)
		}
		for _, d := range msgList(f, funcCallerFieldDefParamInfos) {
			addAll("defparam", d, funcDefParamFieldType)
			addAll("defparam", d, funcDefParamFieldOutType)
		}
		rs := replSpaceOfFunc(f)
		if rs == "prop" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "prop", isoPropByID)
			}
		} else if rs == "event" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "event", isoEventByID)
			}
		}
		for _, p2 := range msgList(f, funcCallerFieldParams) {
			walkVV(p2)
		}
		for _, s2 := range msgList(f, funcCallerFieldSubCallerData) {
			walkFunc(s2)
		}
	}
	for _, r := range msgList(g, graphFieldRules) {
		addAll("event", r, ruleFieldEventType)
		if c := msgFirst(r, ruleFieldCallerData); c != nil {
			walkFunc(c)
		}
	}
	for _, v := range msgList(g, graphFieldVariables) {
		addAll("vartype", v, varDefFieldTypeID)
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			walkVV(fv)
		}
	}
	for _, f := range msgList(g, graphFieldFunctions) {
		walkFunc(f)
	}
}

// addedTypeSeeds computes iso->prev seeds for custom type IDs used by
// a newly added graph (no prev counterpart to pair against):
//   - stable-registry IDs (< 100000, or negative sentinels) seed identity;
//   - named custom IDs (>= 100000) seed by resolved name — identity
//     seeding would silently alias a different prev type when the
//     numbering drifted between generations;
//   - unnamed custom IDs seed nothing: if the number is already
//     claimed in prev space that is a hard conflict, otherwise the
//     transform reports the ID unmapped and the caller falls back
//     (fail-closed rather than allocating a guessed prev number).
//
// The second result reports a hard conflict.
func addedTypeSeeds(ids map[uint64]bool, isoTypeByID map[uint64]string, prevTypeByName map[string]uint64, prevTypeAmbiguous bool, prevSpaceVals map[uint64]bool) (map[uint64]uint64, bool) {
	seeds := map[uint64]uint64{}
	for id := range ids {
		switch {
		case id < 100000 || int64(id) < 0:
			seeds[id] = id
		default:
			if nm, ok := isoTypeByID[id]; ok {
				if prevTypeAmbiguous {
					return nil, true
				}
				if pid, ok2 := prevTypeByName[nm]; ok2 {
					seeds[id] = pid
				}
				// Named but absent in prev: leave unseeded so the
				// transform reports it unmapped (fallback), rather
				// than keeping an iso number that may mean a
				// different type in prev space.
			} else if prevSpaceVals[id] {
				return nil, true
			}
		}
	}
	return seeds, false
}

// compileEgenForMerge picks the generation the isolated compile
// runs against. The editor regenerates editorGen (new volatile
// token, sometimes rewritten .fcc streams) before most live spawns,
// so the strict live regInputOK almost never holds in the live
// editor and merge was effectively dead there (2026-12-13 trial:
// every edit gate-blocked at merge:reggate -> full compile).
//
// When the snapshot's preserved editorGen itself passes regInputOK
// AND the live generation is the same registrations (stable hash
// equal, or core-equal while live-bad mid-regeneration), the
// isolated compile runs against the preserved copy: its token
// matches the snapshot meta by construction, pair-transform stays
// in prev space, and the merge-serve success path already restores
// the preserved copy over the live one before serving. A genuine
// stable divergence keeps the live-generation path (and its strict
// reggate), so user registration changes are never silently
// restored over.
//
// Returns (chosenDir, snapshotChosen, eligible).
func compileEgenForMerge(prevDir, cwd, liveEgenAbs string) (string, bool, bool) {
	snapEgenAbs := filepath.Join(prevDir, editorGenDirName)
	if regInputOK(prevDir, cwd, snapEgenAbs) {
		liveStable, _ := symbolPartsOfEgen(liveEgenAbs)
		snapStable, _ := symbolPartsOfEgen(snapEgenAbs)
		snapEligible := false
		if liveStable == snapStable && liveStable != symbolStableUnparseable {
			snapEligible = true
		} else if symbolBad(liveEgenAbs) {
			liveCore, lok := symbolCoreOfEgen(liveEgenAbs)
			snapCore, sok := symbolCoreOfEgen(snapEgenAbs)
			snapEligible = lok && sok && liveCore == snapCore
		}
		if snapEligible {
			// Prefer the LIVE generation whenever its symbol is
			// parseable: the editor-generated symbol carries the
			// builtin type registrations (string=5 etc.), while
			// the snapshot's compiler-output symbol does not — iso
			// compiles against the snapshot copy allocate custom
			// UIDs for builtin types (measured: rtype 100943 for
			// string, breaking added-graph seeding; 2026-12-13).
			// "Bad" in the ERes sense (values not yet written) is
			// fine: the compiler tolerates and completes it (direct
			// compiles against such symbols succeed). Only an
			// unparseable live symbol falls back to the snapshot
			// copy. Eligibility (second result) is about the
			// snapshot path being valid, independent of choice.
			liveStableNow, liveTokenNow := symbolPartsOfEgen(liveEgenAbs)
			if symbolPartsParseable(liveStableNow, liveTokenNow) {
				return liveEgenAbs, true, true
			}
			return snapEgenAbs, true, true
		}
	}
	return liveEgenAbs, false, regInputOK(prevDir, cwd, liveEgenAbs)
}

// mergeFromIso is the core prev-space merge: paired walks, gates, ID remapping and manifest rewrite; any doubt returns a fallback verdict.
// changedInfo is one changed graph's paired-walk outcome.
type changedInfo struct {
	bodyPairs  flatMaps
	rel        string
	isoG       *Msg
	prevG      *Msg
	isoPath    string
	appendOnly bool
	delta      interfaceDelta
}

func mergeFromIso(isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, changedGIDs, added []string, cacheRoot string, isoOut, isoErr []byte, detail map[string]any) (string, []byte, []byte, string, map[string]any) {
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	oldRegID, newRegID, regRemap, regBlocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), egenAbs)
	if regBlocked {
		return "", nil, nil, verdictFallbackRegistrationIDLength, detail
	}
	ts := time.Now().UnixNano()
	mergedDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-merged-%d-%d", os.Getppid(), ts))
	mapsI := genMaps(isoCompiled)
	mapsP := genMaps(prevCompiled)
	isoPropNames := propNameIndex(isoCompiled)
	prevPropNames := propNameIndex(prevCompiled)
	isoEventByID := eventIndexByID(isoCompiled)
	prevEventByID := eventIndexByID(prevCompiled)
	enumsI, enumsIOk := enumIndexByName(mapsI)
	enumsP, enumsPOk := enumIndexByName(mapsP)
	if !enumsIOk || !enumsPOk {
		return "", nil, nil, verdictFallbackEnumIndex, detail
	}
	// Paired walks over changed files: interface + assembly gates, ID pairs.
	changed, moves, globalPairs, globalPrevVals, verdict := collectChangedPairs(modified, isoCompiled, prevCompiled, mapsI, mapsP, isoPropNames, isoEventByID, detail)
	if verdict != "" {
		return "", nil, nil, verdict, detail
	}
	if v := checkFullIncrementalRefGate(changed, prevCompiled, g2p, detail); v != "" {
		return "", nil, nil, v, detail
	}
	if v := validatePairSpaces(changed, globalPairs, mapsI, mapsP, isoEventByID, prevEventByID, isoPropNames, prevPropNames, enumsI, enumsP, detail); v != "" {
		return "", nil, nil, v, detail
	}
	// Per-space iso->prev maps for graph transforms. Spaces were validated
	// above (stable registries: identity only; custom return/event IDs:
	// same-name pairs). The same numeric ID in different spaces is fine
	// because transformGraph applies the map of the position's space.
	flat := buildFlatMaps(globalPairs, globalPrevVals, changed)
	// M2 append serving: seed IDs used only by appended members.
	// Pre-existing members are covered by the pair-derived flat maps
	// above; appended members have no prev counterpart, so their
	// type/prop/event IDs seed by resolved name (stable small IDs
	// identity). Anything left unseeded surfaces as unmapped in
	// transformGraph and falls back fail-closed.
	if v := seedAppendSpaces(changed, flat, mapsI, mapsP, isoPropNames, prevPropNames, isoEventByID, prevEventByID, globalPrevVals, detail); v != "" {
		return "", nil, nil, v, detail
	}
	// Merged output starts from the previous snapshot byte-identical.
	if err := copyTreeDir(prevCompiled, mergedDir); err != nil {
		return "", nil, nil, verdictFallbackMergeCopy, detail
	}
	fail := func(verdict string) (string, []byte, []byte, string, map[string]any) {
		_ = os.RemoveAll(mergedDir)
		return "", nil, nil, verdict, detail
	}
	if v := transformAndWriteGraphs(changed, added, flat, mapsI, mapsP, isoPropNames, prevPropNames, isoEventByID, prevEventByID, enumsP, globalPrevVals, isoCompiled, prevCompiled, mergedDir, detail); v != "" {
		return fail(v)
	}
	if n, ok := refreshCallers(mergedDir, g2p, changedGIDSet, moves); !ok {
		detail["conflicts"] = "unverified caller position"
		return fail(verdictFallbackConflicts)
	} else if n > 0 {
		detail["callerRefsUpdated"] = n
	}
	phase := &manifestPhaseCtx{
		prevManifest: prevManifest, isoManifest: isoManifest,
		changedGIDSet: changedGIDSet, added: added,
		isoCompiled: isoCompiled, prevCompiled: prevCompiled,
		mergedDir: mergedDir, mapsI: mapsI, mapsP: mapsP,
		flat: flat, prevEventByID: prevEventByID,
		isoEventByID: isoEventByID,
	}
	mv, nameMapped := phase.run()
	if mv != "" {
		return fail(mv)
	}
	pairInfo := map[string]any{}
	for sp, m := range globalPairs {
		pairInfo[sp] = len(m)
	}
	detail["pairs"] = pairInfo
	detail["componentNameMapped"] = nameMapped
	detail["transformed"] = len(changed) + len(added)
	if regRemap {
		n := remapIDInDir(mergedDir, oldRegID, newRegID)
		detail["regIDOld"] = oldRegID
		detail["regIDNew"] = newRegID
		detail["regIDRemappedFiles"] = n
	}
	return mergedDir, isoOut, isoErr, verdictPass, detail
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// collectChangedPairs runs the paired walks over changed files
// (interface + assembly gates, ID pairs, global pair accumulation).
// A non-empty returned verdict is terminal for the merge (detail has
// already been populated exactly as the inline loop did).
func collectChangedPairs(modified []string, isoCompiled, prevCompiled string, mapsI, mapsP GenMaps, isoPropNames map[uint64]string, isoEventByID map[uint64]string, detail map[string]any) ([]changedInfo, map[string]memberMove, map[string]map[uint64]map[uint64]bool, map[string]map[uint64]bool, string) {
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
		pg := findBlobKind(isoCompiled, rel, false)
		pp := findBlobKind(prevCompiled, rel, false)
		if pg == "" || pp == "" {
			return nil, nil, nil, nil, verdictFallbackBlobMissing
		}
		gi := decodeMsg(unwrapBlob(readFileBytes(pg)), "Graph")
		ga := decodeMsg(unwrapBlob(readFileBytes(pp)), "Graph")
		if !recordMemberMoves(ga, gi, moves) {
			return nil, nil, nil, nil, verdictFallbackConflicts
		}
		isAppend := false
		delta := computeInterfaceDelta(ga, gi, mapsI, mapsP)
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
		pairs, prevVals, conflicts := collectPairs(gi, ga, mapsI, isoPropNames, isoEventByID)
		var bodyPairs flatMaps
		if len(conflicts) > 0 && strings.HasPrefix(conflicts[0], "subcaller group size mismatch") {
			detail["bodyGroupMismatch"] = truncateStr(rel+" "+conflicts[0], 300)
			if !delta.hasChanges() && interfaceSetsEqual(gi, ga) {
				bodyPairs = flatMaps{}
				pairs, prevVals, conflicts = walkPairs(gi, ga, mapsI, isoPropNames, isoEventByID, bodyPairs)
			}
		}
		if len(conflicts) > 0 {
			detail["conflictGraph"] = rel
			detail["conflicts"] = truncateStr(fmt.Sprint(conflicts[:minInt(3, len(conflicts))]), 300)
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
		changed = append(changed, changedInfo{rel: rel, isoG: gi, prevG: ga, isoPath: pg, appendOnly: isAppend, delta: delta, bodyPairs: bodyPairs})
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
					detail["danglingRef"] = truncateStr(who, 300)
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

// validatePairSpaces applies the per-space pair gates over the
// accumulated global pairs (stable registries identity-only, custom
// IDs same-name, sigtype positional allowance, retype exemption). A
// non-empty return is a terminal verdict; detail is populated as before.
func validatePairSpaces(changed []changedInfo, globalPairs map[string]map[uint64]map[uint64]bool, mapsI, mapsP GenMaps, isoEventByID, prevEventByID, isoPropNames, prevPropNames map[uint64]string, enumsI, enumsP map[string]EnumInfo, detail map[string]any) string {
	// Per-space pair gates. The double-compile experiment proved the small
	// registries (VarDef.TypeID, DefParam types, Func.Type, and the small
	// ranges of ReturnType/EventType) are stable across generations, so a
	// non-identity pair there means the declaration itself changed.
	// Custom (>= 100000) type IDs drift per generation and must keep the
	// same resolved name — that allowance historically covered only
	// rtype/event, but unnamed logic types also appear as VarDef.TypeID
	// (vartype), Func.Type (sigtype) and DefParam types (defparam) on
	// real projects (parallel-iso A/B rejected 3/3 there). Apply the
	// rtype rule to all type spaces: both sides >= 100000 with matching
	// resolved names (or both unnamed, positional pairing as evidence)
	// is accepted; a name asymmetry or a small-registry change is not.
	// Retype pairs (vartype only): same member, type changed to a
	// different NAMED type. Exempt from the stable-registry identity
	// rule; flat seeding below remaps the iso type ID to the prev
	// ID of the NEW type name instead of the positional prev ID.
	retypePairs := map[string]bool{}
	for _, ch := range changed {
		for _, rt := range ch.delta.retypes {
			retypePairs[rt.Kind+"/"+u64s(rt.IsoTypeID)+"/"+u64s(rt.PrevTypeID)] = true
		}
	}
	for _, sp := range []string{"sigtype", "vartype", "defparam"} {
		for iv, fvs := range globalPairs[sp] {
			for fv := range fvs {
				ni, okI := mapsI.TypeByID[iv]
				np, okP := mapsP.TypeByID[fv]
				if retypePairs[sp+"/"+u64s(iv)+"/"+u64s(fv)] {
					_, namedI := typeNameOf(mapsI, iv)
					_, namedP := typeNameOf(mapsP, fv)
					if !(namedI && namedP) {
						detail["pairMismatch"] = fmt.Sprintf("%s retype iso %d -> prev %d (unnamed side)", sp, iv, fv)
						return verdictFallbackPairNameMismatch
					}
					continue
				}
				// Sigtype IDs live in their own generation-allocated
				// numbering (measured: same signature shape is 95 in
				// one generation, 1011/1069 in another; never in
				// TypeByID). Identity is therefore the wrong test:
				// both-sides-unnamed pairs pass on positional pairing
				// evidence, mirroring the rtype unnamed allowance —
				// shape changes are still caught by the defparam and
				// rtype gates plus classified retypes above.
				if sp == "sigtype" {
					_, okI := mapsI.TypeByID[iv]
					_, okP := mapsP.TypeByID[fv]
					if !okI && !okP {
						continue
					}
				}
				switch {
				case iv < 100000 || fv < 100000:
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d -> prev %d (stable registry)", sp, iv, fv)
					return verdictFallbackPairUnstable
				case okI && okP && ni != np:
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d (%s) -> prev %d (%s)", sp, iv, ni, fv, np)
					return verdictFallbackPairNameMismatch
				case okI != okP:
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d (%s) -> prev %d (%s)", sp, iv, ni, fv, np)
					return verdictFallbackPairNameMismatch
				}
				// Both unnamed (>= 100000, no TypeMap entry on either
				// side): positional pairing is the only evidence,
				// mirroring the rtype handling below.
			}
		}
	}
	for iv, fvs := range globalPairs["rtype"] {
		for fv := range fvs {
			if retypePairs["rtype/"+u64s(iv)+"/"+u64s(fv)] {
				if _, namedI := typeNameOf(mapsI, iv); namedI {
					if _, namedP := typeNameOf(mapsP, fv); namedP {
						continue
					}
				}
			}
			ni, okI := mapsI.TypeByID[iv]
			np, okP := mapsP.TypeByID[fv]
			if iv < 100000 || fv < 100000 {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d -> prev %d (stable registry)", iv, fv)
				return verdictFallbackPairUnstable
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			// Both names unknown: compiler/library-generated type IDs have no
			// assembly definition; positional pairing is the only evidence.
		}
	}
	for iv, fvs := range globalPairs["event"] {
		for fv := range fvs {
			ni, okI := isoEventByID[iv]
			np, okP := prevEventByID[fv]
			if iv < 100000 || fv < 100000 {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d -> prev %d (stable registry)", iv, fv)
				return verdictFallbackPairUnstable
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
		}
	}
	for sp, m := range globalPairs {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		ename := strings.TrimPrefix(sp, "enum:")
		ei, okI := enumsI[ename]
		ep, okP := enumsP[ename]
		if !okI || !okP {
			return verdictFallbackEnumMissing
		}
		for iv, fvs := range m {
			itemI, iok := ei.Rev[iv]
			for fv := range fvs {
				itemP, pok := ep.Rev[fv]
				if !iok || !pok || itemI != itemP {
					detail["pairMismatch"] = fmt.Sprintf("enum %s iso %d (%s) -> prev %d (%s)", ename, iv, itemI, fv, itemP)
					return verdictFallbackEnumPairMismatch
				}
			}
		}
	}
	for iv, fvs := range globalPairs["prop"] {
		for fv := range fvs {
			ni, okI := isoPropNames[iv]
			np, okP := prevPropNames[fv]
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
		}
	}
	return ""
}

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
func seedAppendSpaces(changed []changedInfo, flat flatMaps, mapsI, mapsP GenMaps, isoPropNames, prevPropNames, isoEventByID, prevEventByID map[uint64]string, globalPrevVals map[string]map[uint64]bool, detail map[string]any) string {
	appendGraphs := 0
	{
		var prevTypeByName, prevEventByName, prevPropByName map[string]uint64
		var prevTypeAmbiguous, prevEventAmbiguous, prevPropAmbiguous bool
		buildByName := func() {
			prevTypeByName = map[string]uint64{}
			for pid, nm := range mapsP.TypeByID {
				if existing, dup := prevTypeByName[nm]; dup && existing != pid {
					prevTypeAmbiguous = true
				}
				prevTypeByName[nm] = pid
			}
			prevEventByName = map[string]uint64{}
			for pid, nm := range prevEventByID {
				if existing, dup := prevEventByName[nm]; dup && existing != pid {
					prevEventAmbiguous = true
				}
				prevEventByName[nm] = pid
			}
			prevPropByName = map[string]uint64{}
			for pid, nm := range prevPropNames {
				if existing, dup := prevPropByName[nm]; dup && existing != pid {
					prevPropAmbiguous = true
				}
				prevPropByName[nm] = pid
			}
		}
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
				buildByName()
			}
			setsI := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(ch.isoG, setsI, isoPropNames, isoEventByID)
			setsP := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(ch.prevG, setsP, prevPropNames, prevEventByID)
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
				seeds, bad := addedTypeSeeds(diffOf(sp), mapsI.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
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
			if seedNamed("rtype", diffOf("rtype"), mapsI.TypeByID, prevTypeByName, prevTypeAmbiguous) ||
				seedNamed("event", diffOf("event"), isoEventByID, prevEventByName, prevEventAmbiguous) ||
				seedNamed("prop", diffOf("prop"), isoPropNames, prevPropByName, prevPropAmbiguous) {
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

// transformAndWriteGraphs transforms each changed graph (and each
// added graph, seeding its IDs by name first) into prev space and
// writes the blobs into mergedDir. A non-empty return is a terminal
// verdict; the caller removes mergedDir and returns via its fail path.
func transformAndWriteGraphs(changed []changedInfo, added []string, flat flatMaps, mapsI, mapsP GenMaps, isoPropNames, prevPropNames, isoEventByID, prevEventByID map[uint64]string, enumsP map[string]EnumInfo, globalPrevVals map[string]map[uint64]bool, isoCompiled, prevCompiled, mergedDir string, detail map[string]any) string {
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
			if !ch.bodyPairs.agreesWith(flat) {
				detail["conflictGraph"] = ch.rel
				return verdictFallbackConflicts
			}
			mapping = ch.bodyPairs
		}
		out, unmapped := transformGraph(ch.isoG, mapping, mapsI, isoPropNames, isoEventByID)
		if !sameReplication(ch.isoG, out, isoPropNames, prevPropNames) {
			detail["conflictGraph"] = ch.rel
			return verdictFallbackCanonMismatch
		}
		if len(unmapped) > 0 {
			detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:minInt(5, len(unmapped))], ";"), 300)
			if ch.bodyPairs != nil {
				detail["conflictGraph"] = ch.rel
				return verdictFallbackConflicts
			}
			return verdictFallbackUnmapped
		}
		if ch.bodyPairs != nil {
			tr, ok := mapping.canonicalTypes()
			expected := canonGraphStrTr(ch.isoG, mapsI, isoPropNames, isoEventByID, tr)
			if !ok || expected != canonGraphStr(out, mapsP, prevPropNames, prevEventByID) {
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
			prevCanon := canonGraphStr(ch.prevG, mapsP, prevPropNames, prevEventByID)
			if ch.delta.hasDeleteOrRename() {
				prevCanon = canonAdjustForDelta(prevCanon, ch.delta)
			}
			newCanon := canonGraphStr(out, mapsP, prevPropNames, prevEventByID)
			if !canonPrevMembersPreserved(prevCanon, newCanon) {
				return verdictFallbackCanonMismatch
			}
		}
		pp := findBlobKind(prevCompiled, ch.rel, false)
		if pp == "" {
			return verdictFallbackBlobMissing
		}
		data := wrapBlob(encodeMsg(out, "Graph"))
		if err := os.WriteFile(filepath.Join(mergedDir, filepath.Base(pp)), data, 0o644); err != nil {
			return verdictFallbackWriteBlob
		}
	}
	if len(added) > 0 {
		prevTypeByName := map[string]uint64{}
		prevTypeAmbiguous := false
		for pid, nm := range mapsP.TypeByID {
			if existing, dup := prevTypeByName[nm]; dup && existing != pid {
				prevTypeAmbiguous = true
			}
			prevTypeByName[nm] = pid
		}
		prevEventByName := map[string]uint64{}
		prevEventAmbiguous := false
		for pid, nm := range prevEventByID {
			if existing, dup := prevEventByName[nm]; dup && existing != pid {
				prevEventAmbiguous = true
			}
			prevEventByName[nm] = pid
		}
		prevPropByName := map[string]uint64{}
		prevPropAmbiguous := false
		for pid, nm := range prevPropNames {
			if existing, dup := prevPropByName[nm]; dup && existing != pid {
				prevPropAmbiguous = true
			}
			prevPropByName[nm] = pid
		}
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
			pi := findBlobKind(isoCompiled, rel, false)
			if pi == "" {
				return verdictFallbackBlobMissing
			}
			gi := decodeMsg(unwrapBlob(readFileBytes(pi)), "Graph")
			if hasUnknownFields(gi) {
				return verdictFallbackUnknownField
			}
			sets := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(gi, sets, isoPropNames, isoEventByID)
			conflict := false
			for _, sp := range []string{"sigtype", "vartype", "defparam"} {
				seeds, bad := addedTypeSeeds(sets[sp], mapsI.TypeByID, prevTypeByName, prevTypeAmbiguous, globalPrevVals[sp])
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
					if nm, ok := mapsI.TypeByID[id]; ok {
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
					if nm, ok := isoEventByID[id]; ok {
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
					if nm, ok := isoPropNames[id]; ok {
						if pid, ok2 := prevPropByName[nm]; ok2 {
							if !addFlatSeed("prop", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			for _, info := range mapsI.EnumByTID {
				prevInfo, ok := enumsP[info.Name]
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
			out, unmapped := transformGraph(gi, flat, mapsI, isoPropNames, isoEventByID)
			if !sameReplication(gi, out, isoPropNames, prevPropNames) {
				detail["conflictGraph"] = rel
				return verdictFallbackCanonMismatch
			}
			if len(unmapped) > 0 {
				detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:minInt(5, len(unmapped))], ";"), 300)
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

// preGateResult carries the validated merge inputs out of
// mergePreGates. A non-empty verdict is terminal for the merge.
type preGateResult struct {
	modified      []string
	added         []string
	compileEgen   string
	prevCompiled  string
	prevManifest  map[string]any
	g2p           map[string]string
	changedGIDs   []string
	changedGIDSet map[string]bool
	closure       map[string]bool
	cacheRoot     string
	verdict       string
}

// mergePreGates runs the P1-P10 pre-gates: hash diff, compiler-hash
// gate, compile-generation selection, deleted/added/modified shape
// checks, normalized-contract gate, special-mode gate, manifest
// load, changed-GID derivation, closure BFS, and the literal-file
// StringCollection gate. detail is populated exactly as inline.
func mergePreGates(cwd string, hasFlags map[string]bool, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string, detail map[string]any) preGateResult {
	cacheRoot := filepath.Dir(prevDir)
	modified, added, deleted := diffHashes(hashes, prevHashes)
	// Script .meta sidecars do not affect compiler output; ignore them
	// for merge eligibility (a .meta-only change falls back below).
	keepNonMeta := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, rel := range list {
			if strings.HasSuffix(strings.ToLower(rel), ".meta") {
				continue
			}
			out = append(out, rel)
		}
		return out
	}
	modified = keepNonMeta(modified)
	added = keepNonMeta(added)
	deleted = keepNonMeta(deleted)
	detail["changed"] = modified
	detail["added"] = added
	if !compilerHashOKForDir(prevDir, realExe) {
		return preGateResult{verdict: verdictFallbackCompilerChanged}
	}
	// Compile-generation selection (live-editor reggate fix): the
	// editor regenerates editorGen (new volatile token) before most
	// spawns, so the strict live regInputOK almost never holds in
	// the live editor and merge was effectively dead there
	// (2026-12-13 trial: merge:reggate on every edit). When the
	// snapshot's preserved editorGen itself passes regInputOK, run
	// the isolated compile against THAT generation instead: its
	// token matches the snapshot meta by construction, pair
	// transform stays in prev space, and the merge-serve success
	// path already restores the preserved copy over the live one
	// before serving (runCanonical), maintaining the pairing
	// invariant. Path-set/stable mismatches still block via the
	// same regInputOK check.
	compileEgen, snapshotOK, eligible := compileEgenForMerge(prevDir, cwd, egenAbs)
	if snapshotOK && len(added) == 0 && inspectSymbol(egenAbs).emptyHUD > 0 {
		snapshot := filepath.Join(prevDir, editorGenDirName)
		if fp := egenFingerprint(egenAbs); fp != "" && fp == egenFingerprint(snapshot) && !symbolBad(snapshot) {
			compileEgen = snapshot
		}
	}
	if compileEgen != egenAbs {
		detail["compileEgenSnapshot"] = true
	}
	if !eligible {
		return preGateResult{verdict: verdictFallbackRegistrationChanged}
	}
	if len(deleted) > 0 {
		return preGateResult{verdict: verdictFallbackAddedDeleted}
	}
	for _, a := range added {
		if !strings.HasSuffix(a, ".fcg") {
			return preGateResult{verdict: verdictFallbackAddedContract}
		}
	}
	if len(modified) == 0 && len(added) == 0 {
		return preGateResult{verdict: verdictFallbackNoChange}
	}
	for _, c := range modified {
		if strings.HasSuffix(c, ".fcc") || strings.HasSuffix(c, ".fcgt") {
			continue
		}
		if !strings.HasSuffix(c, ".fcg") {
			return preGateResult{verdict: verdictFallbackContractOrDelete}
		}
	}
	// Contract files (.fcc/.fcgt): allow only edits that are no-ops after
	// comment stripping and whitespace normalization, recorded in the
	// snapshot at store time. Anything else must go through a full
	// compile because contract defaults are embedded into consumer
	// graphs at compile time.
	{
		prevNorm := loadContractNorm(prevDir)
		for _, rel := range modified {
			if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
				curHash := normalizedContractHash(cwd, rel)
				if curHash == "" || prevNorm[rel] != curHash {
					detail["contractFile"] = rel
					return preGateResult{verdict: verdictFallbackAssemblyChanged}
				}
			}
		}
	}
	if hasFlags["-m"] || hasFlags["-k"] || hasFlags["-beta"] || hasFlags["-c"] {
		return preGateResult{verdict: verdictFallbackSpecialMode}
	}
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	prevManifest, err := loadManifest(filepath.Join(prevCompiled, scriptManifestName))
	if err != nil {
		return preGateResult{verdict: verdictFallbackManifestLoad}
	}
	g2p := graphID2Path(prevManifest)
	path2gid := map[string]string{}
	for gid, p := range g2p {
		path2gid[p] = gid
	}
	changedGIDs := []string{}
	changedGIDSet := map[string]bool{}
	for _, rel := range modified {
		gid := path2gid["./"+rel]
		if gid == "" {
			if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
				continue
			}
			return preGateResult{verdict: verdictFallbackChangedNotInPrevManifest}
		}
		changedGIDs = append(changedGIDs, gid)
		changedGIDSet[gid] = true
	}
	seeds := append([]string{}, changedGIDs...)
	for _, rel := range added {
		seeds = append(seeds, importedGIDs(cwd, rel, path2gid)...)
	}
	closure := closureBFS(prevManifest, seeds)
	detail["closureGraphs"] = len(closure)
	if rel := changedLiteralFile(cwd, prevCompiled, modified); rel != "" {
		detail["literalChanged"] = rel
		return preGateResult{verdict: verdictFallbackStringCollection}
	}
	return preGateResult{modified: modified, added: added, compileEgen: compileEgen, prevCompiled: prevCompiled, prevManifest: prevManifest, g2p: g2p, changedGIDs: changedGIDs, changedGIDSet: changedGIDSet, closure: closure, cacheRoot: cacheRoot}
}

// tryEarlyServeAttempts runs the adaptive skip check, then the
// parallel-iso and stub-slice attempts. handled=true means the
// caller must return (dir, out, isoErr, verdict) immediately;
// handled=false falls through to the full isolated compile.
func tryEarlyServeAttempts(cwd string, vals map[string]string, hasFlags map[string]bool, compileEgen, realExe, cacheRoot, prevDir string, prevManifest map[string]any, g2p map[string]string, closure, changedGIDSet map[string]bool, modified, changedGIDs, added []string, detail map[string]any) (bool, string, []byte, []byte, string) {
	k := bucket(len(closure), len(added) > 0)
	if os.Getenv("FCC_ADAPTIVE") != "0" && history(cacheRoot, cwd).avoid(k, time.Now().Unix()) {
		detail["skipReason"] = "adaptive-" + k
		return true, "", nil, nil, "fallback-adaptive"
	}
	detail["costBucket"] = k
	if parallelIsoEnabled() {
		if mergedDirP, outP, errP, verdictP, okP := tryParallelIsoServe(cwd, vals, hasFlags, compileEgen, realExe, cacheRoot, prevDir, prevManifest, g2p, changedGIDSet, modified, changedGIDs, added, detail); okP {
			return true, mergedDirP, outP, errP, verdictP
		}
		// detail["parallelIsoFallback"] records why; fall through to the
		// sequential stub/full isolated compile below.
	}
	if stubServeEnabled() {
		if mergedDirS, outS, errS, verdictS, okS := tryStubServeAttempt(cwd, vals, hasFlags, compileEgen, realExe, cacheRoot, closure, changedGIDSet, g2p, modified, changedGIDs, added, prevDir, prevManifest, detail); okS {
			return true, mergedDirS, outS, errS, verdictS
		}
		if v, _ := detail["stubAttemptVerdict"].(string); v != "" {
			semantic := false
			switch v {
			case verdictFallbackCanonMismatch, verdictFallbackInterfaceChanged, verdictFallbackUnknownField, verdictFallbackConflicts, verdictFallbackPairUnstable, verdictFallbackPairNameMismatch, verdictFallbackEnumMissing, verdictFallbackEnumPairMismatch, verdictFallbackUnmapped, verdictFallbackAssemblyChanged:
				semantic = true
			}
			if strings.HasPrefix(v, "fallback-manifest-") || strings.HasPrefix(v, "fallback-transform-") {
				semantic = true
			}
			// Added-graph stub seeding gap: the stub generation
			// allocates custom IDs for builtin return types that
			// its sliced TypeMap cannot name, so added-graph
			// seeding leaves them unmapped. That is a stub artifact,
			// not a semantic change — retry via the full isolated
			// compile below, whose generation resolves the names.
			if v == verdictFallbackUnmapped {
				if s, _ := detail["stubUnmappedSample"].(string); strings.HasPrefix(s, "rtype ") {
					semantic = false
					detail["stubRetryFullIsoForRtype"] = true
				}
			}
			if semantic {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, v
			}
		}
		if se, _ := detail["stubServeErr"].(string); se != "" {
			if skipLargeRetry(len(closure), se) {
				detail["stubSkipFullIso"] = true
				detail["skipReason"] = "large-closure-stringcollection"
				return true, "", nil, nil, verdictFallbackStringCollection
			}
			skip := strings.Contains(se, "does not exist")
			if !skip {
				for _, rel := range append(append([]string{}, modified...), added...) {
					if strings.Contains(se, rel) {
						skip = true
						break
					}
				}
			}
			if skip {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, verdictFallbackIsolatedFailed
			}
		}
	}
	return false, "", nil, nil, ""
}

// runIsolatedCompile stages the closure subset, runs the real
// compiler in isolation, and checks the StringCollection. The
// caller owns isoDir cleanup (it must live across mergeFromIso). A
// non-empty verdict is terminal.
func runIsolatedCompile(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, compileEgen, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, prevCompiled string, detail map[string]any) (string, string, map[string]any, []byte, []byte, string) {
	ts := time.Now().UnixNano()
	isoDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-iso-%d-%d", os.Getppid(), ts))
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		src := filepath.Join(cwd, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
		dst := filepath.Join(isoDir, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(isoDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			dst := filepath.Join(isoDir, rel)
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			if data, err2 := os.ReadFile(p); err2 == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
		return nil
	})
	// The compiler reads project-root inputs (Libraries, fcconfig.json) in a
	// full compile; mirror them into the isolated staging dir.
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(isoDir, librariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, fcConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, fcConfigName), data, 0o644)
	}
	copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(compileEgen, isoEgen)
	created := prepRoot(isoDir, isoEgen)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	t0 := time.Now()
	ctx := context.Background()
	if stubServeEnabled() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, isoRetryLimit)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, realExe, isoArgs...)
	cmd.Dir = isoDir
	var isoOut, isoErr bytes.Buffer
	cmd.Stdout = &isoOut
	cmd.Stderr = &isoErr
	runErr := runCompiler(cmd)
	if runErr != nil && ctx.Err() == context.DeadlineExceeded {
		detail["isoRetryTimeoutMs"] = isoRetryLimit.Milliseconds()
	}
	isoSec := time.Since(t0).Seconds()
	cleanRoot(created)
	detail["isoSec"] = round1(isoSec)
	if runErr != nil {
		detail["isoErr"] = truncateStr(isoErr.String()+isoOut.String(), 300)
		return isoDir, "", nil, nil, nil, verdictFallbackIsolatedFailed
	}
	if os.Getenv(envStubShadow) == "1" {
		runStubShadow(cwd, vals, hasFlags, egenAbs, filepath.Join(isoDir, compiledDirName), realExe, cacheRoot, closure, changedGIDSet, g2p, modified, added, detail)
	}
	isoCompiled := filepath.Join(isoDir, compiledDirName)
	isoManifest, err2 := loadManifest(filepath.Join(isoCompiled, scriptManifestName))
	if err2 != nil {
		return isoDir, "", nil, nil, nil, verdictFallbackIsoManifestLoad
	}
	if pb, err3 := os.ReadFile(filepath.Join(prevCompiled, stringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(isoCompiled, stringCollectionName))
		mode := sameCollection(pb, ib)
		detail["isoCollection"] = mode
		if err4 != nil || mode == "different" {
			return isoDir, "", nil, nil, nil, verdictFallbackStringCollection
		}
	}
	return isoDir, isoCompiled, isoManifest, isoOut.Bytes(), isoErr.Bytes(), ""
}
