package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"path/filepath"
	"strings"
)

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
	snapEgenAbs := filepath.Join(prevDir, generation.EditorGenDirName)
	if regInputOK(prevDir, cwd, snapEgenAbs) {
		liveStable, _ := generation.SymbolPartsOfEgen(liveEgenAbs)
		snapStable, _ := generation.SymbolPartsOfEgen(snapEgenAbs)
		snapEligible := false
		if liveStable == snapStable && liveStable != generation.SymbolStableUnparseable {
			snapEligible = true
		} else if symbolBad(liveEgenAbs) {
			liveCore, lok := generation.SymbolCoreOfEgen(liveEgenAbs)
			snapCore, sok := generation.SymbolCoreOfEgen(snapEgenAbs)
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
			liveStableNow, liveTokenNow := generation.SymbolPartsOfEgen(liveEgenAbs)
			if generation.SymbolPartsParseable(liveStableNow, liveTokenNow) {
				return liveEgenAbs, true, true
			}
			return snapEgenAbs, true, true
		}
	}
	return liveEgenAbs, false, regInputOK(prevDir, cwd, liveEgenAbs)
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
func mergePreGates(cwd string, hasFlags map[string]bool, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string, detail *generation.Detail) preGateResult {
	cacheRoot := filepath.Dir(prevDir)
	modified, added, deleted := merge.DiffHashes(hashes, prevHashes)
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
	detail.SetExtra("changed", modified)
	detail.SetExtra("added", added)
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
		snapshot := filepath.Join(prevDir, generation.EditorGenDirName)
		if fp := generation.EgenFingerprint(egenAbs); fp != "" && fp == generation.EgenFingerprint(snapshot) && !symbolBad(snapshot) {
			compileEgen = snapshot
		}
	}
	if compileEgen != egenAbs {
		detail.SetExtra("compileEgenSnapshot", true)
	}
	if !eligible {
		return preGateResult{verdict: merge.VerdictFallbackRegistrationChanged}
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
		prevNorm := merge.LoadContractNorm(prevDir)
		for _, rel := range modified {
			if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
				curHash := merge.NormalizedContractHash(cwd, rel)
				if curHash == "" || prevNorm[rel] != curHash {
					detail.SetExtra("contractFile", rel)
					return preGateResult{verdict: merge.VerdictFallbackAssemblyChanged}
				}
			}
		}
	}
	if hasFlags["-m"] || hasFlags["-k"] || hasFlags["-beta"] || hasFlags["-c"] {
		return preGateResult{verdict: verdictFallbackSpecialMode}
	}
	prevCompiled := filepath.Join(prevDir, generation.CompiledDirName)
	prevManifest, err := generation.LoadManifest(filepath.Join(prevCompiled, scriptManifestName))
	if err != nil {
		return preGateResult{verdict: verdictFallbackManifestLoad}
	}
	g2p := generation.GraphID2Path(prevManifest)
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
	// A full graph replacement has no previous body to reuse. Avoid a
	// redundant isolated compiler launch and the subsequent union.
	if reason := preflightGraphs(prevCompiled, changedGIDs, len(g2p)); reason != "" {
		detail.SkipReason = reason
		return preGateResult{verdict: "fallback-preflight"}
	}
	seeds := append([]string{}, changedGIDs...)
	for _, rel := range added {
		seeds = append(seeds, generation.ImportedGIDs(cwd, rel, path2gid)...)
	}
	closure := generation.ClosureBFS(prevManifest, seeds)
	detail.SetExtra("closureGraphs", len(closure))
	if rel := merge.ChangedLiteralFile(cwd, prevCompiled, modified); rel != "" {
		detail.SetExtra("literalChanged", rel)
		return preGateResult{verdict: merge.VerdictFallbackStringCollection}
	}
	return preGateResult{modified: modified, added: added, compileEgen: compileEgen, prevCompiled: prevCompiled, prevManifest: prevManifest, g2p: g2p, changedGIDs: changedGIDs, changedGIDSet: changedGIDSet, closure: closure, cacheRoot: cacheRoot}
}

func preflightGraphs(dir string, changed []string, total int) string {
	if total >= 32 && len(changed) == total {
		return "all-graphs-modified"
	}
	for _, gid := range changed {
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			return "invalid-baseline-path"
		}
		b := pathutil.ReadFileBytes(filepath.Join(dir, gid))
		if len(b) == 0 {
			return "missing-baseline-graph"
		}
	}
	return ""
}
