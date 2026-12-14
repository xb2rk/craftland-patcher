package wrapper

import (
	"bytes"
	"craftland/internal/scunion"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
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

var parallelIsoDirSeq uint64

// stageAndCompileFullShard stages one shard's full isolated compile:
// the shard closure staged real (no stubbing) plus contracts,
// Libraries, fcconfig.json and its own editorGen copy, mirroring the
// sequential full-iso staging in tryMergeServe. Caller owns isoDir cleanup.
func stageAndCompileFullShard(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure map[string]bool, g2p map[string]string) (string, string, []byte, []byte, float64, error) {
	ts := time.Now().UnixNano()
	seq := atomic.AddUint64(&parallelIsoDirSeq, 1)
	isoDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-iso-%d-%d-%d", os.Getppid(), ts, seq))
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
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(isoDir, librariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, fcConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, fcConfigName), data, 0o644)
	}
	copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(egenAbs, isoEgen)
	created := prepRoot(isoDir, isoEgen)
	defer cleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = isoDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := runCompiler(cmd)
	sec := time.Since(t0).Seconds()
	compiled := filepath.Join(isoDir, compiledDirName)
	if runErr != nil {
		return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, runErr
	}
	return compiled, isoDir, outBuf.Bytes(), errBuf.Bytes(), sec, nil
}

type shardCompileResult struct {
	compiledDir string
	stageDir    string
	out, errB   []byte
	sec         float64
	runErr      error
}

// compileShardsConcurrently runs one isolated compile per shard with at
// most parallelIsoWorkers() compiler processes in flight. Results are
// indexed by shard position (deterministic order regardless of finish
// order). Each shard stages in its own temp dir with its own editorGen
// copy inside stageAndCompileStub/stageAndCompileFullShard.
func compileShardsConcurrently(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, plans []isoShardPlan, g2p map[string]string, useStub bool) []shardCompileResult {
	results := make([]shardCompileResult, len(plans))
	workers := parallelIsoWorkers()
	if workers > len(plans) {
		workers = len(plans)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				func() {
					defer func() {
						if r := recover(); r != nil {
							results[idx].runErr = fmt.Errorf("panic %v", r)
						}
					}()
					plan := plans[idx]
					if useStub {
						compiled, dir, out, errB, sec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, plan.ChangedGIDSet, g2p, nil, nil)
						results[idx] = shardCompileResult{compiledDir: compiled, stageDir: dir, out: out, errB: errB, sec: sec, runErr: runErr}
					} else {
						compiled, dir, out, errB, sec, runErr := stageAndCompileFullShard(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plan.Closure, g2p)
						results[idx] = shardCompileResult{compiledDir: compiled, stageDir: dir, out: out, errB: errB, sec: sec, runErr: runErr}
					}
				}()
			}
		}()
	}
	for i := range plans {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

// dumpCanonDebug writes both canonical forms of a rejected graph to
// <cacheRoot>/parallel-canon-debug/ for offline diffing, but only when
// FCC_V2_PARALLEL_ISO_DEBUG=1. Best-effort: failures are silent and the
// verdict path is unaffected. Added after the real-project A/B showed
// canon-mismatch on every parallel attempt (2026-12-12 measurement)
// while the fake-compiler staging test passes the same oracle.
func dumpCanonDebug(cacheRoot, rel, finalCanon, isoCanon string) {
	if os.Getenv(envParallelIsoDebug) != "1" {
		return
	}
	dir := filepath.Join(cacheRoot, "parallel-canon-debug")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	base := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(rel)
	_ = os.WriteFile(filepath.Join(dir, base+".final.txt"), []byte(finalCanon), 0o644)
	_ = os.WriteFile(filepath.Join(dir, base+".iso.txt"), []byte(isoCanon), 0o644)
}

// dirFileNames returns the sorted non-dir entry names of dir.
func dirFileNames(dir string) ([]string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	out := []string{}
	for _, e := range entries {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, true
}

// tryParallelIsoServe attempts the parallel partition iso-compile. On
// success it returns a merged dir in prev space (the caller serves and
// removes it, exactly like the sequential paths) plus verdict PASS. On
// any failure it records detail["parallelIsoFallback"] <reason> and
// returns ok=false so tryMergeServe falls through to the sequential
// stub/full isolated compile.
// shardMerged is one shard's merged result carried into the union
// and oracle stages.
type shardMerged struct {
	plan      isoShardPlan
	result    shardCompileResult
	mergedDir string
	detail    map[string]any
	manifest  map[string]any
	isoCanon  map[string]string
}

func tryParallelIsoServe(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, prevDir string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, changedGIDs, added []string, detail map[string]any) (mergedDir string, outB, errB []byte, verdict string, ok bool) {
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
	workers := parallelIsoWorkers()
	detail["parallelIsoWorkers"] = workers
	useStub := stubServeEnabled()
	t0 := time.Now()
	results := compileShardsConcurrently(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, plans, g2p, useStub)
	for i, res := range results {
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
	infos, addedTemps, mergeReason := mergeShards(plans, results, shardManifests, prevDir, egenAbs, prevManifest, g2p, cacheRoot, prevCompiled, detail)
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
	var unionReason string
	finalDir, unionReason = unionShardResults(infos, prevManifest, g2p, cacheRoot, hasPrevSC, prevStringCollection, detail)
	if unionReason != "" {
		return fail(unionReason)
	}
	if oracleReason := checkCanonicalOracle(infos, finalDir, prevCompiled, prevManifest, mapsP, prevPropNames, prevEventByID, cacheRoot); oracleReason != "" {
		return fail(oracleReason)
	}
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
	return keepFinal, bytes.Join(outAll, nil), bytes.Join(errAll, nil), verdictPass, true
}

// checkShardCoverage verifies the shard plans cover exactly the
// changed GID set, returning a fail reason or "".
func checkShardCoverage(plans []isoShardPlan, changedGIDSet map[string]bool) string {
	covered := map[string]bool{}
	for _, plan := range plans {
		for _, gid := range plan.ChangedGIDs {
			if covered[gid] || !changedGIDSet[gid] {
				return "coverage-mismatch:" + gid
			}
			covered[gid] = true
		}
	}
	if len(covered) != len(changedGIDSet) {
		return "coverage-incomplete"
	}
	return ""
}

// loadAndCheckShardSCs loads shard manifests and enforces the
// sequential StringCollection contract at set level (union oracle)
// before any shard is merged. Returns the shard manifests or a fail
// reason for the caller's fail() path.
func loadAndCheckShardSCs(plans []isoShardPlan, results []shardCompileResult, cwd string, g2p map[string]string, hasPrevSC bool, prevSCEntries []scunion.Entry, prevSCFake bool, detail map[string]any) ([]map[string]any, string) {
	// First pass: load each shard manifest (reused by the merge loop
	// below) and, when prev has an SC, read+parse each shard SC and
	// collect its staged files (its closure, in normalized form).
	// The union oracle then enforces the sequential SC contract at
	// set level before any shard is merged.
	shardManifests := make([]map[string]any, len(plans))
	var shardSCs [][]scunion.Entry
	var scMissing []bool
	var stagedFiles []map[string]bool
	for i, plan := range plans {
		res := results[i]
		shardManifest, err2 := loadManifest(filepath.Join(res.compiledDir, scriptManifestName))
		if err2 != nil {
			return nil, fmt.Sprintf("shard-%d-manifest-load", i)
		}
		shardManifests[i] = shardManifest
		if !hasPrevSC {
			continue
		}
		ib, err4 := os.ReadFile(filepath.Join(res.compiledDir, stringCollectionName))
		var entries []scunion.Entry
		scMiss := false
		switch {
		case err4 != nil && os.IsNotExist(err4):
			// A shard whose staged graphs contain no string literals
			// produces no SC file at all: treat as the empty set.
			scMiss = true
		case err4 != nil:
			detail["parallelIsoScErr"] = truncateStr(fmt.Sprintf("shard-%d read: %v", i, err4), 300)
			return nil, fmt.Sprintf("shard-%d-stringcollection", i)
		case len(bytes.TrimSpace(ib)) == 0:
			// Empty SC file: the empty set, same as a missing one.
			scMiss = true
		default:
			parsed, fake, err5 := scunion.Parse(ib)
			if err5 != nil || fake != prevSCFake {
				detail["parallelIsoScErr"] = truncateStr(fmt.Sprintf("shard-%d parse: %v fake=%v prevFake=%v", i, err5, fake, prevSCFake), 300)
				return nil, fmt.Sprintf("shard-%d-stringcollection", i)
			}
			entries = parsed
		}
		shardSCs = append(shardSCs, entries)
		scMissing = append(scMissing, scMiss)
		staged := map[string]bool{}
		for gid := range plan.Closure {
			if rel := scunion.NormalizeFile(g2p[gid]); rel != "" {
				staged[rel] = true
			}
		}
		stagedFiles = append(stagedFiles, staged)
	}
	if hasPrevSC {
		for i, plan := range plans {
			if i >= len(scMissing) || !scMissing[i] {
				continue
			}
			var ex []scunion.Entry
			for gid := range plan.Closure {
				rel := g2p[gid]
				if rel == "" {
					continue
				}
				data, errR := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(scunion.NormalizeFile(rel))))
				if errR != nil {
					continue
				}
				ex = append(ex, scunion.ExtractSource(data, rel)...)
			}
			shardSCs[i] = ex
		}
		badShard, scReason, scSample := scunion.UnionCheck(prevSCEntries, prevSCFake, shardSCs, stagedFiles)
		if scSample != "" {
			detail["parallelIsoScBad"] = truncateStr(scSample, 300)
		}
		switch scReason {
		case "":
		case "subset":
			return nil, fmt.Sprintf("shard-%d-stringcollection", badShard)
		default:
			return nil, "sc-union-mismatch"
		}
	}

	return shardManifests, ""
}

// mergeShards merges each shard against prev via mergeFromIso and
// precomputes each shard graph's canonical form in prev space.
// addedTempDirs lists merged dirs created (for caller cleanup even
// on failure); a non-empty reason is a fail() reason.
func mergeShards(plans []isoShardPlan, results []shardCompileResult, shardManifests []map[string]any, prevDir, egenAbs string, prevManifest map[string]any, g2p map[string]string, cacheRoot, prevCompiled string, detail map[string]any) ([]shardMerged, []string, string) {
	addedTempDirs := []string{}
	var infos []shardMerged
	for i, plan := range plans {
		res := results[i]
		shardManifest := shardManifests[i]
		d2 := make(map[string]any, len(detail))
		for k, v := range detail {
			d2[k] = v
		}
		mDir, _, _, v3, _ := mergeFromIso(res.compiledDir, shardManifest, prevDir, egenAbs, prevManifest, g2p, plan.ChangedGIDSet, plan.Modified, plan.ChangedGIDs, nil, cacheRoot, res.out, res.errB, d2)
		if mDir == "" {
			return nil, addedTempDirs, fmt.Sprintf("shard-%d-%s", i, v3)
		}
		addedTempDirs = append(addedTempDirs, mDir)
		// Canonical form of each shard iso graph, computed in the
		// shard generation's own name space (kept for the oracle below).
		// Unnamed type IDs (>= 100000) are translated iso -> prev via
		// the collectPairs correspondence so canon comparison happens
		// in prev space (canonGraphStrTr); without this, generation-
		// local allocation makes "#<id>" renderings never match.
		mapsI := genMaps(res.compiledDir)
		propI := propNameIndex(res.compiledDir)
		evI := eventIndexByID(res.compiledDir)
		isoCanon := map[string]string{}
		for _, rel := range plan.Modified {
			p := findBlobKind(res.compiledDir, rel, false)
			if p == "" {
				return nil, addedTempDirs, fmt.Sprintf("shard-%d-blob-missing:%s", i, rel)
			}
			gi := decodeMsg(unwrapBlob(readFileBytes(p)), "Graph")
			var typeTr map[uint64]uint64
			if pp := findBlobKind(prevCompiled, rel, false); pp != "" {
				prevG := decodeMsg(unwrapBlob(readFileBytes(pp)), "Graph")
				pairs, _, _ := collectPairs(gi, prevG, mapsI, propI, evI)
				typeTr = map[uint64]uint64{}
				for _, sp := range []string{"sigtype", "rtype", "defparam", "vartype", "event"} {
					for iv, fvs := range pairs[sp] {
						if len(fvs) == 1 {
							for fv := range fvs {
								typeTr[iv] = fv
							}
						}
					}
				}
			}
			isoCanon[rel] = canonGraphStrTr(gi, mapsI, propI, evI, typeTr)
		}
		mManifest, err2 := loadManifest(filepath.Join(mDir, scriptManifestName))
		if err2 != nil {
			return nil, addedTempDirs, fmt.Sprintf("shard-%d-merged-manifest-load", i)
		}
		infos = append(infos, shardMerged{plan: plan, result: res, mergedDir: mDir, detail: d2, manifest: mManifest, isoCanon: isoCanon})
	}

	return infos, addedTempDirs, ""
}

// regRemapAgreement checks every shard's detail agrees on the
// registration remap pair, returning the agreed pair or a fail reason.
func regRemapAgreement(infos []shardMerged) (string, string, string) {
	regOld, regNew := "", ""
	for _, info := range infos {
		o, _ := info.detail["regIDOld"].(string)
		n, _ := info.detail["regIDNew"].(string)
		if o != "" {
			if regOld == "" {
				regOld, regNew = o, n
			} else if o != regOld || n != regNew {
				return "", "", "reg-remap-disagreement"
			}
		}
	}

	return regOld, regNew, ""
}

// unionShardResults builds the final prev-space directory: shard 0's
// merged dir as the base, other shards' changed blobs copied in
// (disjoint by partition), prev StringCollection bytes written
// explicitly, and the final manifest rebuilt from prev ScriptDepend
// plus each shard's remapped entries. Returns (finalDir, failReason).
func unionShardResults(infos []shardMerged, prevManifest map[string]any, g2p map[string]string, cacheRoot string, hasPrevSC bool, prevStringCollection []byte, detail map[string]any) (string, string) {
	finalDir := ""
	// Union the per-shard prev-space results. The final dir starts as a
	// copy of shard 0's merged dir (prev blobs byte-identical plus its
	// transformed graphs, registration remap already applied); other
	// shards contribute only their own changed blobs, which are disjoint
	// by partition. The manifest is rebuilt from prev by copying each
	// shard's remapped ScriptDepend entries for its own GIDs.
	ts := time.Now().UnixNano()
	seq := atomic.AddUint64(&parallelIsoDirSeq, 1)
	finalDir = filepath.Join(cacheRoot, fmt.Sprintf("shadow-merged-%d-%d-%d", os.Getppid(), ts, seq))
	if err := copyTreeDir(infos[0].mergedDir, finalDir); err != nil {
		return finalDir, verdictFallbackMergeCopy
	}
	// Final SC is the prev bytes: shard 0's merged dir nominally
	// already carries them (mergeFromIso copies prevCompiled), but
	// write them explicitly so the final SC never depends on a
	// shard merged dir's provenance.
	if hasPrevSC {
		if err := os.WriteFile(filepath.Join(finalDir, stringCollectionName), prevStringCollection, 0o644); err != nil {
			return finalDir, verdictFallbackWriteBlob
		}
	}
	writtenBlob := map[string]bool{}
	for _, rel := range infos[0].plan.Modified {
		writtenBlob[rel] = true
	}
	for _, info := range infos[1:] {
		for _, rel := range info.plan.Modified {
			if writtenBlob[rel] {
				return finalDir, "duplicate-output:" + rel
			}
			writtenBlob[rel] = true
			src := findBlobKind(info.mergedDir, rel, false)
			if src == "" {
				return finalDir, "blob-missing:" + rel
			}
			data, err2 := os.ReadFile(src)
			if err2 != nil {
				return finalDir, "blob-read:" + rel
			}
			if err := os.WriteFile(filepath.Join(finalDir, filepath.Base(src)), data, 0o644); err != nil {
				return finalDir, verdictFallbackWriteBlob
			}
		}
	}
	finalManifestCopy, errC := deepCopyManifestValue(prevManifest)
	if errC != nil {
		return finalDir, verdictFallbackManifestCopy
	}
	finalManifest, _ := finalManifestCopy.(map[string]any)
	finalSD := manifestSD(finalManifest)
	if finalSD == nil {
		return finalDir, verdictFallbackManifestShape
	}
	for infoIdx, info := range infos {
		sd := manifestSD(info.manifest)
		if sd == nil {
			return finalDir, verdictFallbackManifestShape
		}
		g2pInfo := graphID2Path(info.manifest)
		for _, gid := range info.plan.ChangedGIDs {
			entry, has := sd[gid].(map[string]any)
			if !has {
				// Singleton graphs (no ScriptDepend edges) have no entry
				// in prev, iso or merged manifests alike: nothing to copy.
				// Absent only here while present in the final manifest is
				// a real inconsistency and still fails closed below.
				if _, hasFinal := finalSD[gid]; !hasFinal {
					continue
				}
				keys := make([]string, 0, len(sd))
				for k := range sd {
					keys = append(keys, k)
					if len(keys) >= 6 {
						break
					}
				}
				detail["parallelIsoManifestMiss"] = truncateStr(fmt.Sprintf("info=%d gid=%q sdKeys=%v total=%d", infoIdx, gid, keys, len(sd)), 300)
				return finalDir, verdictFallbackManifestEntryMissing
			}
			if pInfo, ok := g2pInfo[gid]; ok && pInfo != g2p[gid] {
				return finalDir, "graphid2path-mismatch:" + gid
			}
			entryCopy, errC := deepCopyManifestValue(entry)
			if errC != nil {
				return finalDir, verdictFallbackManifestCopy
			}
			m, _ := entryCopy.(map[string]any)
			finalSD[gid] = m
		}
	}
	mergedManifestBytes, err3 := json.Marshal(finalManifest)
	if err3 != nil {
		return finalDir, verdictFallbackManifestMarshal
	}
	if err := os.WriteFile(filepath.Join(finalDir, scriptManifestName), mergedManifestBytes, 0o644); err != nil {
		return finalDir, verdictFallbackManifestWrite
	}

	return finalDir, ""
}

// checkCanonicalOracle applies the three canonical checks over the
// unioned result (blob set, per-graph canonical equality, manifest
// canonical projection). Returns a fail reason or "".
func checkCanonicalOracle(infos []shardMerged, finalDir, prevCompiled string, prevManifest map[string]any, mapsP GenMaps, prevPropNames, prevEventByID map[uint64]string, cacheRoot string) string {
	// ---- canonical oracle (never raw bytes across generations) ----
	// 1) Blob set: parallel output must contain exactly the prev files
	// (added graphs are excluded from partitioning by construction).
	finalNames, okF := dirFileNames(finalDir)
	prevNames, okP := dirFileNames(prevCompiled)
	if !okF || !okP || strings.Join(finalNames, "\x00") != strings.Join(prevNames, "\x00") {
		return "blob-set-mismatch"
	}
	// 2) Per-graph canonical equality: transformed graph in prev space
	// vs shard iso graph in shard space (design 3.7 output check).
	for _, info := range infos {
		for _, rel := range info.plan.Modified {
			p := findBlobKind(finalDir, rel, false)
			if p == "" {
				return "canon-blob-missing:" + rel
			}
			gf := decodeMsg(unwrapBlob(readFileBytes(p)), "Graph")
			canonFinal := canonGraphStr(gf, mapsP, prevPropNames, prevEventByID)
			if canonFinal != info.isoCanon[rel] {
				dumpCanonDebug(cacheRoot, rel, canonFinal, info.isoCanon[rel])
				return "canon-mismatch:" + rel
			}
		}
	}
	// 3) Manifest canonical check: the written final manifest, reloaded
	// from disk, must canonically carry each shard's remapped entry for
	// its own GIDs (sorted-list projection), and GraphID2Path must equal
	// prev's exactly as a map.
	finalLoaded, err2 := loadManifest(filepath.Join(finalDir, scriptManifestName))
	if err2 != nil {
		return "final-manifest-load"
	}
	finalLoadedSD := manifestSD(finalLoaded)
	if finalLoadedSD == nil {
		return "final-manifest-shape"
	}
	for _, info := range infos {
		sd := manifestSD(info.manifest)
		for _, gid := range info.plan.ChangedGIDs {
			if canonicalManifestString(finalLoadedSD[gid]) != canonicalManifestString(sd[gid]) {
				return "manifest-canon-mismatch:" + gid
			}
		}
	}
	if canonicalManifestString(graphID2Path(finalLoaded)) != canonicalManifestString(graphID2Path(prevManifest)) {
		return "graphid2path-canon-mismatch"
	}

	return ""
}
