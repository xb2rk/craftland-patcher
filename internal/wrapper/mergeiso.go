package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/store"
	"craftland/internal/strutil"
	"os"
	"path/filepath"
)

// tryMergeServe recompiles changed graphs in isolation and maps them into
// the previous snapshot's namespace. The publisher restores that snapshot's
// EditorGen with the same registration suffix applied to the compiled files.
//
// The typed registration remap now travels as regRemapIDs (see
// tryMergeServeTyped); this wrapper keeps the pre-existing signature for
// callers that do not stage symbols.
func tryMergeServe(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, map[string]any) {
	dir, outB, errB, verdict, detail, _ := tryMergeServeTyped(ctx, cwd, vals, hasFlags, outAbs, egenAbs, prevDir, realExe, prevHashes, hashes)
	return dir, outB, errB, verdict, detail
}

// tryMergeServeTyped is tryMergeServe plus the typed registration remap
// pair (zero when no remap applies) for stageMergeSymbol.
func tryMergeServeTyped(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, map[string]any, regRemapIDs) {
	detail := map[string]any{}
	if m, ok := loadMeta(prevDir); ok && m.ArchiveSHA != "" {
		tmp, err := expandPrevious(prevDir, m)
		if err != nil {
			detail["archiveError"] = err.Error()
			return "", nil, nil, verdictFallbackMergeCopy, detail, regRemapIDs{}
		}
		defer os.RemoveAll(tmp)
		prevDir = tmp
	}
	pre := mergePreGates(cwd, hasFlags, egenAbs, prevDir, realExe, prevHashes, hashes, detail)
	if pre.verdict != "" {
		return "", nil, nil, pre.verdict, detail, regRemapIDs{}
	}

	// A normalized-only contract edit has no graph to transform. Avoid
	// introducing a second compiler generation or rewriting ScriptDepend.
	if len(pre.changedGIDs) == 0 && len(pre.added) == 0 {
		if _, _, remap, blocked := generation.RegistrationRemapPair(filepath.Join(prevDir, generation.EditorGenDirName), pre.compileEgen); remap || blocked {
			return "", nil, nil, verdictFallbackRegistrationChanged, detail, regRemapIDs{}
		}
		dir, err := os.MkdirTemp(pre.cacheRoot, ".c-")
		if err != nil {
			return "", nil, nil, verdictFallbackMergeCopy, detail, regRemapIDs{}
		}
		out, e1 := os.ReadFile(filepath.Join(prevDir, generation.SnapshotStdoutName))
		stderr, e2 := os.ReadFile(filepath.Join(prevDir, generation.SnapshotStderrName))
		if e1 != nil || e2 != nil || store.CopyTreeDir(pre.prevCompiled, dir) != nil {
			_ = os.RemoveAll(dir)
			return "", nil, nil, verdictFallbackMergeCopy, detail, regRemapIDs{}
		}
		if err := validateCandidate(dir, pre.prevCompiled, filepath.Join(prevDir, generation.EditorGenDirName), nil, "", "", ctx); err != nil {
			_ = os.RemoveAll(dir)
			detail["validationError"] = strutil.TruncateStr(err.Error(), 300)
			return "", nil, nil, verdictFallbackGenerationValidation, detail, regRemapIDs{}
		}
		detail["contractReuse"] = true
		return dir, out, stderr, verdictPass, detail, regRemapIDs{}
	}
	if handled, dir, outB, errB, verdict, ids := pre.tryEarlyServeAttempts(ctx, cwd, vals, hasFlags, realExe, prevDir, detail); handled {
		return dir, outB, errB, verdict, detail, ids
	}
	isoDir, isoCompiled, isoManifest, isoOutB, isoErrB, isoVerdict := pre.runIsolatedCompile(ctx, cwd, vals, hasFlags, egenAbs, realExe, detail)
	if isoDir != "" {
		defer os.RemoveAll(isoDir)
	}
	if isoVerdict != "" {
		return "", nil, nil, isoVerdict, detail, regRemapIDs{}
	}
	return mergeFromIso(ctx, isoCompiled, isoManifest, prevDir, pre.compileEgen, pre.prevManifest, pre.g2p, pre.changedGIDSet, pre.modified, pre.added, pre.cacheRoot, isoOutB, isoErrB, detail)
}

// mergeFromIso is the core prev-space merge: paired walks, gates, ID remapping and manifest rewrite; any doubt returns a fallback verdict.
func mergeFromIso(ctx *generation.Context, isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, added []string, cacheRoot string, isoOut, isoErr []byte, detail map[string]any) (string, []byte, []byte, string, map[string]any, regRemapIDs) {
	prevCompiled := filepath.Join(prevDir, generation.CompiledDirName)
	oldRegID, newRegID, regRemap, regBlocked := generation.RegistrationRemapPair(filepath.Join(prevDir, generation.EditorGenDirName), egenAbs)
	if regBlocked {
		return "", nil, nil, verdictFallbackRegistrationIDLength, detail, regRemapIDs{}
	}
	indexes, ok := loadMergeIndexes(ctx, isoCompiled, prevCompiled)
	if !ok {
		return "", nil, nil, verdictFallbackEnumIndex, detail, regRemapIDs{}
	}
	// Paired walks over changed files: interface + assembly gates, ID pairs.
	changed, moves, globalPairs, globalPrevVals, verdict := indexes.collectChangedPairs(modified, detail)
	if verdict != "" {
		return "", nil, nil, verdict, detail, regRemapIDs{}
	}
	if v := checkFullIncrementalRefGate(changed, prevCompiled, g2p, detail); v != "" {
		return "", nil, nil, v, detail, regRemapIDs{}
	}
	if v := indexes.validatePairSpaces(changed, globalPairs, detail); v != "" {
		return "", nil, nil, v, detail, regRemapIDs{}
	}
	// Per-space iso->prev maps for graph transforms. Spaces were validated
	// above (stable registries: identity only; custom return/event IDs:
	// same-name pairs). The same numeric ID in different spaces is fine
	// because transformGraph applies the map of the position's space.
	plan, err := indexes.buildRemapPlan(changed)
	if err != nil {
		detail["pairMismatch"] = strutil.TruncateStr(err.Error(), 300)
		return "", nil, nil, verdictFallbackConflicts, detail, regRemapIDs{}
	}
	flat := plan.ids
	// M2 append serving: seed IDs used only by appended members.
	// Pre-existing members are covered by the pair-derived flat maps
	// above; appended members have no prev counterpart, so their
	// type/prop/event IDs seed by resolved name (stable small IDs
	// identity). Anything left unseeded surfaces as unmapped in
	// transformGraph and falls back fail-closed.
	if v := indexes.seedAppendSpaces(changed, plan, globalPrevVals, detail); v != "" {
		return "", nil, nil, v, detail, regRemapIDs{}
	}
	files := map[string][]byte{}
	if v := indexes.planGraphs(changed, added, plan, globalPrevVals, files, detail); v != "" {
		return "", nil, nil, v, detail, regRemapIDs{}
	}
	if n, ok := refreshCallers(prevCompiled, g2p, changedGIDSet, moves, files); !ok {
		detail["conflicts"] = "unverified caller position"
		return "", nil, nil, verdictFallbackConflicts, detail, regRemapIDs{}
	} else if n > 0 {
		detail["callerRefsUpdated"] = n
	}
	phase := &manifestPhaseCtx{
		prevManifest: prevManifest, isoManifest: isoManifest,
		changedGIDSet: changedGIDSet, added: added,
		isoCompiled: isoCompiled, prevCompiled: prevCompiled,
		mapsI: indexes.iso.types, mapsP: indexes.prev.types,
		flat: flat, prevEventByID: indexes.prev.events,
		isoEventByID: indexes.iso.events, genCtx: ctx,
	}
	mv, nameMapped := phase.run()
	if mv != "" {
		return "", nil, nil, mv, detail, regRemapIDs{}
	}
	files[scriptManifestName] = phase.Encoded
	mergedDir, err := os.MkdirTemp(cacheRoot, ".m-")
	if err != nil {
		return "", nil, nil, verdictFallbackMergeCopy, detail, regRemapIDs{}
	}
	fail := func(verdict string) (string, []byte, []byte, string, map[string]any, regRemapIDs) {
		_ = os.RemoveAll(mergedDir)
		return "", nil, nil, verdict, detail, regRemapIDs{}
	}
	if err := store.CopyTreeDir(prevCompiled, mergedDir); err != nil {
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
	// The manifest remapper targets the snapshot resource IDs by name.
	// Keep that namespace in all blobs served with the preserved symbol.
	regIDs := regRemapIDs{}
	if regRemap {
		n := store.RemapIDInDir(mergedDir, oldRegID, newRegID)
		regIDs = regRemapIDs{Old: oldRegID, New: newRegID}
		// detail keys kept for observability (logged via mergeFields
		// in entry.go); regIDs is the typed carrier to staging.
		detail["regIDOld"] = oldRegID
		detail["regIDNew"] = newRegID
		detail["regIDRemappedFiles"] = n
	}
	if err := validateCandidate(mergedDir, prevCompiled, filepath.Join(prevDir, generation.EditorGenDirName), files, oldRegID, newRegID, ctx); err != nil {
		detail["validationError"] = strutil.TruncateStr(err.Error(), 300)
		return fail(verdictFallbackGenerationValidation)
	}
	return mergedDir, isoOut, isoErr, verdictPass, detail, regIDs
}
