package wrapper

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"craftland/internal/scunion"
)

// paralleliso: parallel isolated compiles for disjoint changed-graph
// sets (docs/audits/v2-wrapper-design.md section 4 and
// docs/audits/compiler-incremental-research.md section 3.4, "M4").
//
// Opt-in only: FCC_V2_PARALLEL_ISO=1 (config.go). Default OFF keeps the
// sequential stub/full isolated compile in tryMergeServe untouched.
// When enabled, the changed-graph set is partitioned into connected
// components over transitive ScriptDepend reachability between changed
// graphs. Components are compiled in separate OS processes concurrently
// (bounded by parallelIsoWorkers = min(4, NumCPU)), each in its own
// staging dir with its own editorGen copy, using the same stub-slicing
// as the sequential stub path (or full-isolated staging when stub serve
// is disabled). Each shard is then merged through the existing
// mergeFromIso gates in its own generation's ID space; the per-shard
// prev-space results are unioned into one merged dir. Any doubt at any
// stage discards the parallel attempt, records
// detail["parallelIsoFallback"], and falls back to the sequential path.
//
// Determinism note: every shard iso is its own compiler generation with
// its own map-iteration ID allocation, so raw byte equality between
// shard outputs (or shards vs any sequential generation) is meaningless.
// Verification is canonical only: per-graph canonGraphStr equality
// between the shard iso graph (shard-space names) and the transformed
// graph (prev-space names), manifest entries compared with sorted
// lists (canonicalManifestString), StringCollection held to the
// set-level union oracle in scunion.go (subset shard compiles cannot
// byte-equal prev, but their union must reproduce the prev literal
// set exactly - the set-level form of gate I7), and a blob-set equality
// check. The staging test additionally compares a full parallel spawn
// against a full sequential spawn through the same canonical manifest
// projection and per-graph canonical forms.

// tryParallelIsoServe attempts the parallel partition iso-compile. On
// success it returns a merged dir in prev space (the caller serves and
// removes it, exactly like the sequential paths) plus verdict PASS. On
// any failure it records detail["parallelIsoFallback"] <reason> and
// returns ok=false so tryMergeServe falls through to the sequential
// stub/full isolated compile.

func tryParallelIsoServe(workers int, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, prevDir string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, changedGIDs, added []string, detail map[string]any) (mergedDir string, outB, errB []byte, verdict string, ok bool) {
	var tempDirs []string
	finalDir := ""
	cleanup := func() {
		for _, d := range tempDirs {
			_ = os.RemoveAll(d)
		}
		tempDirs = nil
		if finalDir != "" {
			_ = os.RemoveAll(finalDir)
			finalDir = ""
		}
	}
	fail := func(reason string) (string, []byte, []byte, string, bool) {
		detail["parallelIsoFallback"] = truncateStr(reason, 300)
		cleanup()
		return "", nil, nil, "", false
	}
	defer func() {
		if r := recover(); r != nil {
			detail["parallelIsoFallback"] = truncateStr(fmt.Sprintf("panic %v", r), 300)
			cleanup()
			mergedDir, outB, errB, verdict, ok = "", nil, nil, "", false
		}
	}()

	plans, reason := buildIsoShardPlans(prevManifest, changedGIDs, g2p, added)
	if reason != "" {
		return fail(reason)
	}
	_ = changedGIDSet // coverage is re-derived from plans below
	if reason := checkShardCoverage(plans, changedGIDSet); reason != "" {
		return fail(reason)
	}
	detail["parallelIsoShards"] = len(plans)
	workers = min(workers, len(plans))
	detail["parallelIsoWorkers"] = workers
	useStub := stubServeEnabled()
	t0 := time.Now()
	results := compileShardsConcurrently(workers, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plans, g2p, useStub)
	phase := time.Now()
	detail["shardWallMs"] = phase.Sub(t0).Milliseconds()
	seconds := make([]float64, len(results))
	detail["shardCompilerSec"] = seconds
	for i, res := range results {
		seconds[i] = round1(res.sec)
		if res.stageDir != "" {
			tempDirs = append(tempDirs, res.stageDir)
		}
		if res.runErr != nil {
			return fail(fmt.Sprintf("shard-%d-compile-failed", i))
		}
	}

	prevCompiled := filepath.Join(prevDir, compiledDirName)
	mapsP := genMaps(prevCompiled)
	prevPropNames := propNameIndex(prevCompiled)
	prevEventByID := eventIndexByID(prevCompiled)
	prevStringCollection, scErr := os.ReadFile(filepath.Join(prevCompiled, stringCollectionName))
	if scErr != nil && !os.IsNotExist(scErr) {
		// An unreadable (not absent) prev StringCollection must fail
		// closed: treating it as "no prev SC" would silently skip
		// the set-level SC oracle below.
		return fail("sc-prev-read")
	}
	hasPrevSC := scErr == nil
	var prevSCEntries []scunion.Entry
	prevSCFake := false
	if hasPrevSC {
		entries, fake, errP := scunion.Parse(prevStringCollection)
		if errP != nil {
			return fail("sc-union-mismatch")
		}
		prevSCEntries, prevSCFake = entries, fake
	}

	shardManifests, scReason := loadAndCheckShardSCs(plans, results, cwd, g2p, hasPrevSC, prevSCEntries, prevSCFake, detail)
	if scReason != "" {
		return fail(scReason)
	}
	detail["shardIndexMs"] = time.Since(phase).Milliseconds()
	phase = time.Now()
	infos, addedTemps, mergeReason := mergeShards(processGeneration.Load(), plans, results, shardManifests, prevDir, egenAbs, prevManifest, g2p, cacheRoot, prevCompiled, detail)
	tempDirs = append(tempDirs, addedTemps...)
	if mergeReason != "" {
		return fail(mergeReason)
	}
	// Registration remap pair must agree across shards (it derives from
	// the same prev snapshot and live editorGen, so any disagreement
	// means a shard merged against different inputs).
	regOld, regNew, regReason := regRemapAgreement(infos)
	if regReason != "" {
		return fail(regReason)
	}
	detail["shardMergeMs"] = time.Since(phase).Milliseconds()
	phase = time.Now()
	var unionReason string
	writes := map[string][]byte{}
	finalDir, unionReason = unionShardResults(infos, prevManifest, g2p, cacheRoot, hasPrevSC, prevStringCollection, writes, detail)
	if unionReason != "" {
		return fail(unionReason)
	}
	detail["shardUnionMs"] = time.Since(phase).Milliseconds()
	phase = time.Now()
	if oracleReason := checkCanonicalOracle(processGeneration.Load(), infos, finalDir, prevCompiled, prevManifest, mapsP, prevPropNames, prevEventByID, cacheRoot); oracleReason != "" {
		return fail(oracleReason)
	}
	// Shard merges already volatile-remapped their own blobs and
	// manifest entries; entries rebuilt from the prev manifest for
	// untouched graphs still carry prev-generation EResKey IDs.
	// Rewrite only those (skip shard-owned GIDs) so no pair applies twice.
	var volatilePairs map[uint64]uint64
	if pairs := volatileEnumPairs(filepath.Join(prevDir, editorGenDirName), egenAbs); len(pairs) > 0 {
		volatilePairs = pairs
		skip := map[string]bool{}
		for _, info := range infos {
			for _, gid := range info.plan.ChangedGIDs {
				skip[gid] = true
			}
		}
		if b, err := os.ReadFile(filepath.Join(finalDir, scriptManifestName)); err == nil {
			if out := remapVolatileManifestEntries(b, pairs, skip); string(out) != string(b) {
				writes[scriptManifestName] = out
				if err := os.WriteFile(filepath.Join(finalDir, scriptManifestName), out, 0o644); err != nil {
					return fail(verdictFallbackWriteBlob)
				}
				detail["volatileEnumPairs"] = len(pairs)
			}
		}
	}
	if err := validateCandidate(finalDir, infos[0].mergedDir, filepath.Join(prevDir, editorGenDirName), writes, "", "", volatileNewSet(volatilePairs)); err != nil {
		detail["validationError"] = truncateStr(err.Error(), 300)
		return fail(verdictFallbackGenerationValidation)
	}
	detail["shardOracleMs"] = time.Since(phase).Milliseconds()
	phase = time.Now()
	// Success: aggregate detail fields in prev space, clean shard temps
	// (but not finalDir, which the caller owns now).
	totalTransformed := 0
	pairsAgg := map[string]any{}
	nameMapped := 0
	for _, info := range infos {
		if n, ok := info.detail["transformed"].(int); ok {
			totalTransformed += n
		}
		if n, ok := info.detail["componentNameMapped"].(int); ok {
			nameMapped += n
		}
		if pm, ok := info.detail["pairs"].(map[string]any); ok {
			for sp, cnt := range pm {
				cur, _ := pairsAgg[sp].(int)
				c, _ := cnt.(int)
				pairsAgg[sp] = cur + c
			}
		}
	}
	detail["pairs"] = pairsAgg
	detail["componentNameMapped"] = nameMapped
	detail["transformed"] = totalTransformed
	if regOld != "" {
		detail["regIDOld"] = regOld
		detail["regIDNew"] = regNew
		if n, ok := infos[0].detail["regIDRemappedFiles"].(int); ok {
			detail["regIDRemappedFiles"] = n
		}
	}
	detail["parallelIso"] = true
	detail["parallelIsoSec"] = round1(time.Since(t0).Seconds())
	var outAll, errAll [][]byte
	for _, info := range infos {
		outAll = append(outAll, info.result.out)
		errAll = append(errAll, info.result.errB)
	}
	keepFinal := finalDir
	for _, d := range tempDirs {
		_ = os.RemoveAll(d)
	}
	tempDirs = nil
	finalDir = ""
	detail["shardCleanupMs"] = time.Since(phase).Milliseconds()
	return keepFinal, bytes.Join(outAll, nil), bytes.Join(errAll, nil), verdictPass, true
}
