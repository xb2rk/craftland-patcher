package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/store"
	"craftland/internal/strutil"
	"os"
	"path/filepath"
)

// tryMergeServe recompiles changed graphs in isolation and maps them into
// the previous snapshot's namespace. The publisher restores that snapshot's
// EditorGen with the same registration suffix applied to the compiled files.
//
// The typed registration remap now travels as merge.RegRemapIDs (see
// tryMergeServeTyped); this wrapper keeps the pre-existing signature for
// callers that do not stage symbols.
func tryMergeServe(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, *generation.Detail) {
	dir, outB, errB, verdict, detail, _ := tryMergeServeTyped(ctx, cwd, vals, hasFlags, outAbs, egenAbs, prevDir, realExe, prevHashes, hashes)
	return dir, outB, errB, verdict, detail
}

// tryMergeServeTyped is tryMergeServe plus the typed registration remap
// pair (zero when no remap applies) for stageMergeSymbol.
func tryMergeServeTyped(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, *generation.Detail, merge.RegRemapIDs) {
	detail := generation.NewDetail()
	if m, ok := loadMeta(prevDir); ok && m.ArchiveSHA != "" {
		tmp, err := expandPrevious(prevDir, m)
		if err != nil {
			detail.SetExtra("archiveError", err.Error())
			return "", nil, nil, merge.VerdictFallbackMergeCopy, detail, merge.RegRemapIDs{}
		}
		defer os.RemoveAll(tmp)
		prevDir = tmp
	}
	pre := mergePreGates(cwd, hasFlags, egenAbs, prevDir, realExe, prevHashes, hashes, detail)
	if pre.verdict != "" {
		return "", nil, nil, pre.verdict, detail, merge.RegRemapIDs{}
	}

	// A normalized-only contract edit has no graph to transform. Avoid
	// introducing a second compiler generation or rewriting ScriptDepend.
	if len(pre.changedGIDs) == 0 && len(pre.added) == 0 {
		if _, _, remap, blocked := generation.RegistrationRemapPair(filepath.Join(prevDir, generation.EditorGenDirName), pre.compileEgen); remap || blocked {
			return "", nil, nil, merge.VerdictFallbackRegistrationChanged, detail, merge.RegRemapIDs{}
		}
		dir, err := os.MkdirTemp(pre.cacheRoot, ".c-")
		if err != nil {
			return "", nil, nil, merge.VerdictFallbackMergeCopy, detail, merge.RegRemapIDs{}
		}
		out, e1 := os.ReadFile(filepath.Join(prevDir, generation.SnapshotStdoutName))
		stderr, e2 := os.ReadFile(filepath.Join(prevDir, generation.SnapshotStderrName))
		if e1 != nil || e2 != nil || store.CopyTreeDir(pre.prevCompiled, dir) != nil {
			_ = os.RemoveAll(dir)
			return "", nil, nil, merge.VerdictFallbackMergeCopy, detail, merge.RegRemapIDs{}
		}
		if err := generation.ValidateCandidate(dir, pre.prevCompiled, filepath.Join(prevDir, generation.EditorGenDirName), nil, "", "", ctx); err != nil {
			_ = os.RemoveAll(dir)
			detail.ValidationError = strutil.TruncateStr(err.Error(), 300)
			return "", nil, nil, merge.VerdictFallbackGenerationValidation, detail, merge.RegRemapIDs{}
		}
		detail.SetExtra("contractReuse", true)
		return dir, out, stderr, merge.VerdictPass, detail, merge.RegRemapIDs{}
	}
	opts := defaultMergeOptions()
	preM := merge.PreGateResult{Modified: pre.modified, Added: pre.added, CompileEgen: pre.compileEgen, PrevCompiled: pre.prevCompiled, PrevManifest: pre.prevManifest, G2p: pre.g2p, ChangedGIDs: pre.changedGIDs, ChangedGIDSet: pre.changedGIDSet, Closure: pre.closure, CacheRoot: pre.cacheRoot}
	if handled, dir, outB, errB, verdict, ids := merge.TryEarlyServeAttempts(ctx, opts, &preM, cwd, vals, hasFlags, realExe, prevDir, detail); handled {
		return dir, outB, errB, verdict, detail, ids
	}
	isoDir, isoCompiled, isoManifest, isoOutB, isoErrB, isoVerdict := merge.RunIsolatedCompile(ctx, opts, &preM, cwd, vals, hasFlags, egenAbs, realExe, detail)
	if isoDir != "" {
		defer os.RemoveAll(isoDir)
	}
	if isoVerdict != "" {
		return "", nil, nil, isoVerdict, detail, merge.RegRemapIDs{}
	}
	return merge.MergeFromIso(ctx, opts, isoCompiled, isoManifest, prevDir, pre.compileEgen, pre.prevManifest, pre.g2p, pre.changedGIDSet, pre.modified, pre.added, pre.cacheRoot, isoOutB, isoErrB, detail)
}
