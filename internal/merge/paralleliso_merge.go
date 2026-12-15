package merge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
	"craftland/internal/store"
	"craftland/internal/strutil"
)

// shardMerged is one shard's merged result carried into the union
// and oracle stages.
type shardMerged struct {
	plan      isoShardPlan
	result    shardCompileResult
	mergedDir string
	detail    map[string]any
	regIDs    RegRemapIDs
	manifest  map[string]any
	isoCanon  map[string]string
}

// mergeShards merges each shard against prev via mergeFromIso and
// precomputes each shard graph's canonical form in prev space.
// addedTempDirs lists merged dirs created (for caller cleanup even
// on failure); a non-empty reason is a fail() reason.
func mergeShards(ctx *generation.Context, opts Options, plans []isoShardPlan, results []shardCompileResult, shardManifests []map[string]any, prevDir, egenAbs string, prevManifest map[string]any, g2p map[string]string, cacheRoot, prevCompiled string, detail map[string]any) ([]shardMerged, []string, string) {
	addedTempDirs := []string{}
	var infos []shardMerged
	for i, plan := range plans {
		res := results[i]
		shardManifest := shardManifests[i]
		d2 := make(map[string]any, len(detail))
		for k, v := range detail {
			d2[k] = v
		}
		mDir, _, _, v3, _, ids3 := MergeFromIso(ctx, opts, res.compiledDir, shardManifest, prevDir, egenAbs, prevManifest, g2p, plan.ChangedGIDSet, plan.Modified, nil, cacheRoot, res.out, res.errB, d2)
		if mDir == "" {
			return nil, addedTempDirs, fmt.Sprintf("shard-%d-%s", i, v3)
		}
		addedTempDirs = append(addedTempDirs, mDir)
		// Canonical form of each shard iso graph, computed in the
		// shard generation's own name space (kept for the oracle below).
		// Unnamed type IDs (>= 100000) are translated iso -> prev via
		// the CollectPairs correspondence so canon comparison happens
		// in prev space (CanonGraphStrTr); without this, generation-
		// local allocation makes "#<id>" renderings never match.
		mapsI := generation.BuildGenMaps(res.compiledDir)
		propI := generation.PropNameIndex(res.compiledDir)
		evI := generation.EventIndexByID(res.compiledDir)
		isoCanon := map[string]string{}
		for _, rel := range plan.Modified {
			p := generation.FindBlobKind(res.compiledDir, rel, false)
			if p == "" {
				return nil, addedTempDirs, fmt.Sprintf("shard-%d-blob-missing:%s", i, rel)
			}
			gi := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(p)), "Graph")
			var typeTr map[uint64]uint64
			if pp := generation.FindBlobKind(prevCompiled, rel, false); pp != "" {
				prevG := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(pp)), "Graph")
				pairs, _, _ := CollectPairs(ctx, gi, prevG, mapsI, propI, evI)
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
			isoCanon[rel] = CanonGraphStrTr(ctx, gi, mapsI, propI, evI, typeTr)
		}
		mManifest, err2 := generation.LoadManifest(filepath.Join(mDir, generation.ScriptManifestName))
		if err2 != nil {
			return nil, addedTempDirs, fmt.Sprintf("shard-%d-merged-manifest-load", i)
		}
		infos = append(infos, shardMerged{plan: plan, result: res, mergedDir: mDir, detail: d2, regIDs: ids3, manifest: mManifest, isoCanon: isoCanon})
	}

	return infos, addedTempDirs, ""
}

// regRemapAgreement checks every shard's typed regIDs agrees on the
// registration remap pair, returning the agreed pair (zero when no
// shard remapped) or a fail reason.
func regRemapAgreement(infos []shardMerged) (RegRemapIDs, string) {
	agreed := RegRemapIDs{}
	for _, info := range infos {
		if info.regIDs.Old != "" {
			if agreed.Old == "" {
				agreed = info.regIDs
			} else if info.regIDs != agreed {
				return RegRemapIDs{}, "reg-remap-disagreement"
			}
		}
	}

	return agreed, ""
}

// unionShardResults builds the final prev-space directory: shard 0's
// merged dir as the base, other shards' changed blobs copied in
// (disjoint by partition), prev StringCollection bytes written
// explicitly, and the final manifest rebuilt from prev ScriptDepend
// plus each shard's remapped entries. Returns (finalDir, failReason).
func unionShardResults(infos []shardMerged, prevManifest map[string]any, g2p map[string]string, cacheRoot string, hasPrevSC bool, prevStringCollection []byte, writes map[string][]byte, detail map[string]any) (string, string) {
	finalDir := ""
	// Union the per-shard prev-space results. The final dir starts as a
	// copy of shard 0's merged dir (prev blobs byte-identical plus its
	// transformed graphs, registration remap already applied); other
	// shards contribute only their own changed blobs, which are disjoint
	// by partition. The manifest is rebuilt from prev by copying each
	// shard's remapped ScriptDepend entries for its own GIDs.
	finalDir, stageErr := os.MkdirTemp(cacheRoot, ".m-")
	if stageErr != nil {
		return "", VerdictFallbackMergeCopy
	}
	if err := store.CopyTreeDir(infos[0].mergedDir, finalDir); err != nil {
		return finalDir, VerdictFallbackMergeCopy
	}
	// Final SC is the prev bytes: shard 0's merged dir nominally
	// already carries them (mergeFromIso copies prevCompiled), but
	// write them explicitly so the final SC never depends on a
	// shard merged dir's provenance.
	if hasPrevSC {
		if err := os.WriteFile(filepath.Join(finalDir, generation.StringCollectionName), prevStringCollection, 0o644); err != nil {
			return finalDir, VerdictFallbackWriteBlob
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
			src := generation.FindBlobKind(info.mergedDir, rel, false)
			if src == "" {
				return finalDir, "blob-missing:" + rel
			}
			data, err2 := os.ReadFile(src)
			if err2 != nil {
				return finalDir, "blob-read:" + rel
			}
			writes[filepath.Base(src)] = data
			if err := os.WriteFile(filepath.Join(finalDir, filepath.Base(src)), data, 0o644); err != nil {
				return finalDir, VerdictFallbackWriteBlob
			}
		}
	}
	finalManifestCopy, errC := deepCopyManifestValue(prevManifest)
	if errC != nil {
		return finalDir, VerdictFallbackManifestCopy
	}
	finalManifest, _ := finalManifestCopy.(map[string]any)
	finalSD := generation.ManifestSD(finalManifest)
	if finalSD == nil {
		return finalDir, VerdictFallbackManifestShape
	}
	for infoIdx, info := range infos {
		sd := generation.ManifestSD(info.manifest)
		if sd == nil {
			return finalDir, VerdictFallbackManifestShape
		}
		g2pInfo := generation.GraphID2Path(info.manifest)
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
				detail["parallelIsoManifestMiss"] = strutil.TruncateStr(fmt.Sprintf("info=%d gid=%q sdKeys=%v total=%d", infoIdx, gid, keys, len(sd)), 300)
				return finalDir, VerdictFallbackManifestEntryMissing
			}
			if pInfo, ok := g2pInfo[gid]; ok && pInfo != g2p[gid] {
				return finalDir, "graphid2path-mismatch:" + gid
			}
			entryCopy, errC := deepCopyManifestValue(entry)
			if errC != nil {
				return finalDir, VerdictFallbackManifestCopy
			}
			m, _ := entryCopy.(map[string]any)
			finalSD[gid] = m
		}
	}
	mergedManifestBytes, err3 := json.Marshal(finalManifest)
	if err3 != nil {
		return finalDir, VerdictFallbackManifestMarshal
	}
	writes[generation.ScriptManifestName] = mergedManifestBytes
	if err := os.WriteFile(filepath.Join(finalDir, generation.ScriptManifestName), mergedManifestBytes, 0o644); err != nil {
		return finalDir, VerdictFallbackManifestWrite
	}

	return finalDir, ""
}
