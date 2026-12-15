package merge

import (
	"os"
	"path/filepath"

	"craftland/internal/generation"
	"craftland/internal/store"
	"craftland/internal/strutil"
)

// MergeFromIso is the core prev-space merge: paired walks, gates, ID remapping and manifest rewrite; any doubt returns a fallback verdict.
// opts is threaded for uniformity with the compile paths; the core
// merge itself invokes no compiler/stub hooks (those live in
// TryEarlyServeAttempts/RunIsolatedCompile).
func MergeFromIso(ctx *generation.Context, opts Options, isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, added []string, cacheRoot string, isoOut, isoErr []byte, detail map[string]any) (string, []byte, []byte, string, map[string]any, RegRemapIDs) {
	prevCompiled := filepath.Join(prevDir, generation.CompiledDirName)
	oldRegID, newRegID, regRemap, regBlocked := generation.RegistrationRemapPair(filepath.Join(prevDir, generation.EditorGenDirName), egenAbs)
	if regBlocked {
		return "", nil, nil, VerdictFallbackRegistrationIDLength, detail, RegRemapIDs{}
	}
	indexes, ok := loadMergeIndexes(ctx, isoCompiled, prevCompiled)
	if !ok {
		return "", nil, nil, VerdictFallbackEnumIndex, detail, RegRemapIDs{}
	}
	// Paired walks over changed files: interface + assembly gates, ID pairs.
	changed, moves, globalPairs, globalPrevVals, verdict := indexes.collectChangedPairs(modified, detail)
	if verdict != "" {
		return "", nil, nil, verdict, detail, RegRemapIDs{}
	}
	if v := checkFullIncrementalRefGate(changed, prevCompiled, g2p, detail); v != "" {
		return "", nil, nil, v, detail, RegRemapIDs{}
	}
	if v := indexes.validatePairSpaces(changed, globalPairs, detail); v != "" {
		return "", nil, nil, v, detail, RegRemapIDs{}
	}
	// Per-space iso->prev maps for graph transforms. Spaces were validated
	// above (stable registries: identity only; custom return/event IDs:
	// same-name pairs). The same numeric ID in different spaces is fine
	// because transformGraph applies the map of the position's space.
	plan, err := indexes.buildRemapPlan(changed)
	if err != nil {
		detail["pairMismatch"] = strutil.TruncateStr(err.Error(), 300)
		return "", nil, nil, VerdictFallbackConflicts, detail, RegRemapIDs{}
	}
	flat := plan.ids
	// M2 append serving: seed IDs used only by appended members.
	// Pre-existing members are covered by the pair-derived flat maps
	// above; appended members have no prev counterpart, so their
	// type/prop/event IDs seed by resolved name (stable small IDs
	// identity). Anything left unseeded surfaces as unmapped in
	// transformGraph and falls back fail-closed.
	if v := indexes.seedAppendSpaces(changed, plan, globalPrevVals, detail); v != "" {
		return "", nil, nil, v, detail, RegRemapIDs{}
	}
	files := map[string][]byte{}
	if v := indexes.planGraphs(changed, added, plan, globalPrevVals, files, detail); v != "" {
		return "", nil, nil, v, detail, RegRemapIDs{}
	}
	if n, ok := refreshCallers(prevCompiled, g2p, changedGIDSet, moves, files); !ok {
		detail["conflicts"] = "unverified caller position"
		return "", nil, nil, VerdictFallbackConflicts, detail, RegRemapIDs{}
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
		return "", nil, nil, mv, detail, RegRemapIDs{}
	}
	files[generation.ScriptManifestName] = phase.Encoded
	mergedDir, err := os.MkdirTemp(cacheRoot, ".m-")
	if err != nil {
		return "", nil, nil, VerdictFallbackMergeCopy, detail, RegRemapIDs{}
	}
	fail := func(verdict string) (string, []byte, []byte, string, map[string]any, RegRemapIDs) {
		_ = os.RemoveAll(mergedDir)
		return "", nil, nil, verdict, detail, RegRemapIDs{}
	}
	if err := store.CopyTreeDir(prevCompiled, mergedDir); err != nil {
		return fail(VerdictFallbackMergeCopy)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(mergedDir, name), data, 0644); err != nil {
			return fail(VerdictFallbackWriteBlob)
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
	regIDs := RegRemapIDs{}
	if regRemap {
		n := store.RemapIDInDir(mergedDir, oldRegID, newRegID)
		regIDs = RegRemapIDs{Old: oldRegID, New: newRegID}
		// detail keys kept for observability (logged via mergeFields
		// in entry.go); regIDs is the typed carrier to staging.
		detail["regIDOld"] = oldRegID
		detail["regIDNew"] = newRegID
		detail["regIDRemappedFiles"] = n
	}
	if err := generation.ValidateCandidate(mergedDir, prevCompiled, filepath.Join(prevDir, generation.EditorGenDirName), files, oldRegID, newRegID, ctx); err != nil {
		detail["validationError"] = strutil.TruncateStr(err.Error(), 300)
		return fail(VerdictFallbackGenerationValidation)
	}
	return mergedDir, isoOut, isoErr, VerdictPass, detail, regIDs
}
