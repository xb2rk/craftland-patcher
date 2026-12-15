package wrapper

import (
	"os"
	"path/filepath"
)

// tryMergeServe attempts the previous-space incremental merge: the previous
// snapshot's compiled output is served byte-identical except for the graphs
// of modified files, which are recompiled in isolation and remapped from the
// isolated generation's ID space into the snapshot's ID space via paired
// walks. The caller restores the snapshot's editorGen so registration IDs
// stay in the same space. Any doubt -> fallback to a full compile.
func tryMergeServe(cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, map[string]any) {
	detail := map[string]any{}
	if m, ok := loadMeta(prevDir); ok && m.ArchiveSHA != "" {
		tmp, err := expandPrevious(prevDir, m)
		if err != nil {
			detail["archiveError"] = err.Error()
			return "", nil, nil, verdictFallbackMergeCopy, detail
		}
		defer os.RemoveAll(tmp)
		prevDir = tmp
	}
	pre := mergePreGates(cwd, hasFlags, egenAbs, prevDir, realExe, prevHashes, hashes, detail)
	if pre.verdict != "" {
		return "", nil, nil, pre.verdict, detail
	}

	// A normalized-only contract edit has no graph to transform. Avoid
	// introducing a second compiler generation or rewriting ScriptDepend.
	if len(pre.changedGIDs) == 0 && len(pre.added) == 0 {
		if _, _, remap, blocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), pre.compileEgen); remap || blocked {
			return "", nil, nil, verdictFallbackRegistrationChanged, detail
		}
		dir, err := os.MkdirTemp(pre.cacheRoot, ".c-")
		if err != nil {
			return "", nil, nil, verdictFallbackMergeCopy, detail
		}
		out, e1 := os.ReadFile(filepath.Join(prevDir, snapshotStdoutName))
		stderr, e2 := os.ReadFile(filepath.Join(prevDir, snapshotStderrName))
		if e1 != nil || e2 != nil || copyTreeDir(pre.prevCompiled, dir) != nil {
			_ = os.RemoveAll(dir)
			return "", nil, nil, verdictFallbackMergeCopy, detail
		}
		if err := validateCandidate(dir, pre.prevCompiled, filepath.Join(prevDir, editorGenDirName), nil, "", "", nil); err != nil {
			_ = os.RemoveAll(dir)
			detail["validationError"] = truncateStr(err.Error(), 300)
			return "", nil, nil, verdictFallbackGenerationValidation, detail
		}
		detail["contractReuse"] = true
		return dir, out, stderr, verdictPass, detail
	}
	if handled, dir, outB, errB, verdict := pre.tryEarlyServeAttempts(cwd, vals, hasFlags, realExe, prevDir, detail); handled {
		return dir, outB, errB, verdict, detail
	}
	isoDir, isoCompiled, isoManifest, isoOutB, isoErrB, isoVerdict := pre.runIsolatedCompile(cwd, vals, hasFlags, egenAbs, realExe, detail)
	if isoDir != "" {
		defer os.RemoveAll(isoDir)
	}
	if isoVerdict != "" {
		return "", nil, nil, isoVerdict, detail
	}
	return mergeFromIso(isoCompiled, isoManifest, prevDir, pre.compileEgen, pre.prevManifest, pre.g2p, pre.changedGIDSet, pre.modified, pre.added, pre.cacheRoot, isoOutB, isoErrB, detail)
}

// mergeFromIso is the core prev-space merge: paired walks, gates, ID remapping and manifest rewrite; any doubt returns a fallback verdict.
func mergeFromIso(isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, added []string, cacheRoot string, isoOut, isoErr []byte, detail map[string]any) (string, []byte, []byte, string, map[string]any) {
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	oldRegID, newRegID, regRemap, regBlocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), egenAbs)
	if regBlocked {
		return "", nil, nil, verdictFallbackRegistrationIDLength, detail
	}
	indexes, ok := loadMergeIndexes(isoCompiled, prevCompiled)
	if !ok {
		return "", nil, nil, verdictFallbackEnumIndex, detail
	}
	// Paired walks over changed files: interface + assembly gates, ID pairs.
	changed, moves, globalPairs, globalPrevVals, verdict := indexes.collectChangedPairs(modified, detail)
	if verdict != "" {
		return "", nil, nil, verdict, detail
	}
	if v := checkFullIncrementalRefGate(changed, prevCompiled, g2p, detail); v != "" {
		return "", nil, nil, v, detail
	}
	if v := indexes.validatePairSpaces(changed, globalPairs, detail); v != "" {
		return "", nil, nil, v, detail
	}
	// Per-space iso->prev maps for graph transforms. Spaces were validated
	// above (stable registries: identity only; custom return/event IDs:
	// same-name pairs). The same numeric ID in different spaces is fine
	// because transformGraph applies the map of the position's space.
	plan, err := indexes.buildRemapPlan(changed)
	if err != nil {
		detail["pairMismatch"] = truncateStr(err.Error(), 300)
		return "", nil, nil, verdictFallbackConflicts, detail
	}
	flat := plan.ids
	// M2 append serving: seed IDs used only by appended members.
	// Pre-existing members are covered by the pair-derived flat maps
	// above; appended members have no prev counterpart, so their
	// type/prop/event IDs seed by resolved name (stable small IDs
	// identity). Anything left unseeded surfaces as unmapped in
	// transformGraph and falls back fail-closed.
	if v := indexes.seedAppendSpaces(changed, plan, globalPrevVals, detail); v != "" {
		return "", nil, nil, v, detail
	}
	files := map[string][]byte{}
	if v := indexes.planGraphs(changed, added, plan, globalPrevVals, files, detail); v != "" {
		return "", nil, nil, v, detail
	}
	if n, ok := refreshCallers(prevCompiled, g2p, changedGIDSet, moves, files); !ok {
		detail["conflicts"] = "unverified caller position"
		return "", nil, nil, verdictFallbackConflicts, detail
	} else if n > 0 {
		detail["callerRefsUpdated"] = n
	}
	phase := &manifestPhaseCtx{
		prevManifest: prevManifest, isoManifest: isoManifest,
		changedGIDSet: changedGIDSet, added: added,
		isoCompiled: isoCompiled, prevCompiled: prevCompiled,
		mapsI: indexes.iso.types, mapsP: indexes.prev.types,
		flat: flat, prevEventByID: indexes.prev.events,
		isoEventByID: indexes.iso.events,
	}
	mv, nameMapped := phase.run()
	if mv != "" {
		return "", nil, nil, mv, detail
	}
	files[scriptManifestName] = phase.encoded
	mergedDir, err := os.MkdirTemp(cacheRoot, ".m-")
	if err != nil {
		return "", nil, nil, verdictFallbackMergeCopy, detail
	}
	fail := func(verdict string) (string, []byte, []byte, string, map[string]any) {
		_ = os.RemoveAll(mergedDir)
		return "", nil, nil, verdict, detail
	}
	if err := copyTreeDir(prevCompiled, mergedDir); err != nil {
		return fail(verdictFallbackMergeCopy)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(mergedDir, name), data, 0644); err != nil {
			return fail(verdictFallbackWriteBlob)
		}
	}
	pairInfo := map[string]any{}
	for sp, m := range globalPairs {
		pairInfo[sp] = len(m)
	}
	detail["pairs"] = pairInfo
	detail["componentNameMapped"] = nameMapped
	detail["transformed"] = len(changed) + len(added)
	// Anchor volatile editor IDs (EResKey enums, rerandomized per symbol
	// generation) to the live generation by unique enum name, in blobs
	// and manifest alike. Compiler-generated IDs stay in prev space.
	var volatilePairs map[uint64]uint64
	if pairs, nFiles := volatileRemapDir(mergedDir, filepath.Join(prevDir, editorGenDirName), egenAbs, files); len(pairs) > 0 {
		volatilePairs = pairs
		detail["volatileEnumPairs"] = len(pairs)
		detail["volatileEnumFiles"] = nFiles
	}
	if regRemap {
		n := remapIDInDir(mergedDir, oldRegID, newRegID)
		detail["regIDOld"] = oldRegID
		detail["regIDNew"] = newRegID
		detail["regIDRemappedFiles"] = n
	}
	if err := validateCandidate(mergedDir, prevCompiled, filepath.Join(prevDir, editorGenDirName), files, oldRegID, newRegID, volatileNewSet(volatilePairs)); err != nil {
		detail["validationError"] = truncateStr(err.Error(), 300)
		return fail(verdictFallbackGenerationValidation)
	}
	return mergedDir, isoOut, isoErr, verdictPass, detail
}
