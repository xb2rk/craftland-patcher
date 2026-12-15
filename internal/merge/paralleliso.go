package merge

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"craftland/internal/generation"
	"craftland/internal/scunion"
	"craftland/internal/strutil"
)

// paralleliso: parallel isolated compiles for disjoint changed-graph
// sets (docs/audits/v2-wrapper-design.md section 4 and
// docs/audits/compiler-incremental-research.md section 3.4, "M4").
//
// FROZEN (refactor P5, 2026-12-15): this feature is opt-in only
// (FCC_V2_PARALLEL_ISO=1 via runtimecfg) and defaults OFF. It is
// kept compiling and staging-tested but receives NO new investment
// until an A/B on a real project (PVZ) proves a wall-clock win over
// the sequential stub path. Do not extend it casually; any change
// here must re-run paralleliso_staging_test.go and the PVZ parity
// gate. Default OFF keeps the sequential stub/full isolated compile
// in tryMergeServe untouched.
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
// Verification is canonical only: per-graph CanonGraphStr equality
// between the shard iso graph (shard-space names) and the transformed
// graph (prev-space names), manifest entries compared with sorted
// lists (CanonicalManifestString), StringCollection held to the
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

func tryParallelIsoServe(ctx *generation.Context, opts Options, workers int, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, prevDir string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, changedGIDs, added []string, detail *generation.Detail) (mergedDir string, outB, errB []byte, verdict string, ids RegRemapIDs, ok bool) {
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
	fail := func(reason string) (string, []byte, []byte, string, RegRemapIDs, bool) {
		detail.ParallelIsoFallback = strutil.TruncateStr(reason, 300)
		cleanup()
		return "", nil, nil, "", RegRemapIDs{}, false
	}
	defer func() {
		if r := recover(); r != nil {
			detail.ParallelIsoFallback = strutil.TruncateStr(fmt.Sprintf("panic %v", r), 300)
			cleanup()
			mergedDir, outB, errB, verdict, ids, ok = "", nil, nil, "", RegRemapIDs{}, false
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
	detail.ParallelIsoShards = len(plans)
	workers = min(workers, len(plans))
	detail.ParallelIsoWorkers = workers
	useStub := stubServeEnabled()
	t0 := time.Now()
	results := compileShardsConcurrently(opts, workers, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plans, g2p, useStub)
	phase := time.Now()
	detail.ShardWallMs = phase.Sub(t0).Milliseconds()
	seconds := make([]float64, len(results))
	detail.ShardCompilerSec = seconds
	for i, res := range results {
		seconds[i] = strutil.Round1(res.sec)
		if res.stageDir != "" {
			tempDirs = append(tempDirs, res.stageDir)
		}
		if res.runErr != nil {
			return fail(fmt.Sprintf("shard-%d-compile-failed", i))
		}
	}

	prevCompiled := filepath.Join(prevDir, generation.CompiledDirName)
	mapsP := generation.BuildGenMaps(prevCompiled)
	prevPropNames := generation.PropNameIndex(prevCompiled)
	prevEventByID := generation.EventIndexByID(prevCompiled)
	prevStringCollection, scErr := os.ReadFile(filepath.Join(prevCompiled, generation.StringCollectionName))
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
	detail.ShardIndexMs = time.Since(phase).Milliseconds()
	phase = time.Now()
	infos, addedTemps, mergeReason := mergeShards(ctx, opts, plans, results, shardManifests, prevDir, egenAbs, prevManifest, g2p, cacheRoot, prevCompiled, detail)
	tempDirs = append(tempDirs, addedTemps...)
	if mergeReason != "" {
		return fail(mergeReason)
	}
	// Registration remap pair must agree across shards (it derives from
	// the same prev snapshot and live editorGen, so any disagreement
	// means a shard merged against different inputs).
	regIDs, regReason := regRemapAgreement(infos)
	if regReason != "" {
		return fail(regReason)
	}
	detail.ShardMergeMs = time.Since(phase).Milliseconds()
	phase = time.Now()
	var unionReason string
	writes := map[string][]byte{}
	finalDir, unionReason = unionShardResults(infos, prevManifest, g2p, cacheRoot, hasPrevSC, prevStringCollection, writes, detail)
	if unionReason != "" {
		return fail(unionReason)
	}
	detail.ShardUnionMs = time.Since(phase).Milliseconds()
	phase = time.Now()
	if oracleReason := checkCanonicalOracle(ctx, infos, finalDir, prevCompiled, prevManifest, mapsP, prevPropNames, prevEventByID, cacheRoot); oracleReason != "" {
		return fail(oracleReason)
	}
	if err := generation.ValidateCandidate(finalDir, infos[0].mergedDir, filepath.Join(prevDir, generation.EditorGenDirName), writes, "", "", ctx); err != nil {
		detail.ValidationError = strutil.TruncateStr(err.Error(), 300)
		return fail(VerdictFallbackGenerationValidation)
	}
	detail.ShardOracleMs = time.Since(phase).Milliseconds()
	phase = time.Now()
	// Success: aggregate detail fields in prev space, clean shard temps
	// (but not finalDir, which the caller owns now).
	totalTransformed := 0
	pairsAgg := map[string]any{}
	nameMapped := 0
	for _, info := range infos {
		totalTransformed += info.detail.Transformed
		nameMapped += info.detail.ComponentNameMapped
		for sp, cnt := range info.detail.Pairs {
			cur, _ := pairsAgg[sp].(int)
			c, _ := cnt.(int)
			pairsAgg[sp] = cur + c
		}
	}
	detail.Pairs = pairsAgg
	detail.ComponentNameMapped = nameMapped
	detail.Transformed = totalTransformed
	if regIDs.Old != "" {
		// detail keys kept for observability; regIDs (returned
		// below) is the typed carrier to staging.
		detail.RegIDOld = regIDs.Old
		detail.RegIDNew = regIDs.New
		detail.RegIDRemappedFiles = infos[0].detail.RegIDRemappedFiles
	}
	detail.ParallelIso = true
	detail.ParallelIsoSec = strutil.Round1(time.Since(t0).Seconds())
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
	detail.ShardCleanupMs = time.Since(phase).Milliseconds()
	return keepFinal, bytes.Join(outAll, nil), bytes.Join(errAll, nil), VerdictPass, regIDs, true
}
