package wrapper

import (
	"bytes"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"craftland/internal/scunion"
)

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

// checkCanonicalOracle applies the three canonical checks over the
// unioned result (blob set, per-graph canonical equality, manifest
// canonical projection). Returns a fail reason or "".
func checkCanonicalOracle(ctx *generationContext, infos []shardMerged, finalDir, prevCompiled string, prevManifest map[string]any, mapsP GenMaps, prevPropNames, prevEventByID map[uint64]string, cacheRoot string) string {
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
			canonFinal := canonGraphStr(ctx, gf, mapsP, prevPropNames, prevEventByID)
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
