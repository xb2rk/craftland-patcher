package wrapper

import (
	"bytes"
	"context"
	"craftland/internal/generation"
	"craftland/internal/store"
	"craftland/internal/strutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// tryEarlyServeAttempts runs the adaptive skip check, then the
// parallel-iso and stub-slice attempts. handled=true means the
// caller must return (dir, out, isoErr, verdict) immediately;
// handled=false falls through to the full isolated compile.
func (pre *preGateResult) tryEarlyServeAttempts(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, realExe, prevDir string, detail map[string]any) (bool, string, []byte, []byte, string, regRemapIDs) {
	k := bucket(len(pre.closure), len(pre.added) > 0)
	if os.Getenv("FCC_ADAPTIVE") != "0" && history(pre.cacheRoot, cwd).avoid(k, time.Now().Unix()) {
		detail["skipReason"] = "adaptive-" + k
		return true, "", nil, nil, "fallback-adaptive", regRemapIDs{}
	}
	detail["costBucket"] = k
	if enabled, workers := parallelSettings(); enabled {
		if mergedDirP, outP, errP, verdictP, idsP, okP := tryParallelIsoServe(ctx, workers, cwd, vals, hasFlags, pre.compileEgen, realExe, pre.cacheRoot, prevDir, pre.prevManifest, pre.g2p, pre.changedGIDSet, pre.modified, pre.changedGIDs, pre.added, detail); okP {
			return true, mergedDirP, outP, errP, verdictP, idsP
		}
		// detail["parallelIsoFallback"] records why; fall through to the
		// sequential stub/full isolated compile below.
	}
	if stubServeEnabled() {
		if mergedDirS, outS, errS, verdictS, idsS, okS := tryStubServeAttempt(ctx, cwd, vals, hasFlags, pre.compileEgen, realExe, pre.cacheRoot, pre.closure, pre.changedGIDSet, pre.g2p, pre.modified, pre.changedGIDs, pre.added, prevDir, pre.prevManifest, detail); okS {
			return true, mergedDirS, outS, errS, verdictS, idsS
		}
		if v, _ := detail["stubAttemptVerdict"].(string); v != "" {
			semantic := false
			switch v {
			case verdictFallbackGenerationValidation, verdictFallbackCanonMismatch, verdictFallbackInterfaceChanged, verdictFallbackUnknownField, verdictFallbackConflicts, verdictFallbackPairUnstable, verdictFallbackPairNameMismatch, verdictFallbackEnumMissing, verdictFallbackEnumPairMismatch, verdictFallbackUnmapped, verdictFallbackAssemblyChanged:
				semantic = true
			}
			if strings.HasPrefix(v, "fallback-manifest-") || strings.HasPrefix(v, "fallback-transform-") {
				semantic = true
			}
			// Added-graph stub seeding gap: the stub generation
			// allocates custom IDs for builtin return types that
			// its sliced TypeMap cannot name, so added-graph
			// seeding leaves them unmapped. That is a stub artifact,
			// not a semantic change — retry via the full isolated
			// compile below, whose generation resolves the names.
			if v == verdictFallbackUnmapped {
				if s, _ := detail["stubUnmappedSample"].(string); strings.HasPrefix(s, "rtype ") {
					semantic = false
					detail["stubRetryFullIsoForRtype"] = true
				}
			}
			if semantic {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, v, regRemapIDs{}
			}
		}
		if se, _ := detail["stubServeErr"].(string); se != "" {
			if skipLargeRetry(len(pre.closure), se) {
				detail["stubSkipFullIso"] = true
				detail["skipReason"] = "large-closure-stringcollection"
				return true, "", nil, nil, verdictFallbackStringCollection, regRemapIDs{}
			}
			skip := strings.Contains(se, "does not exist")
			if !skip {
				for _, rel := range append(append([]string{}, pre.modified...), pre.added...) {
					if strings.Contains(se, rel) {
						skip = true
						break
					}
				}
			}
			if skip {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, verdictFallbackIsolatedFailed, regRemapIDs{}
			}
		}
	}
	return false, "", nil, nil, "", regRemapIDs{}
}

// runIsolatedCompile stages the closure subset, runs the real
// compiler in isolation, and checks the StringCollection. The
// caller owns isoDir cleanup (it must live across mergeFromIso). A
// non-empty verdict is terminal.
func (pre *preGateResult) runIsolatedCompile(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe string, detail map[string]any) (string, string, map[string]any, []byte, []byte, string) {
	isoDir, stageErr := os.MkdirTemp(pre.cacheRoot, ".i-")
	if stageErr != nil {
		return "", "", nil, nil, nil, verdictFallbackMergeCopy
	}
	for gid := range pre.closure {
		rel := pre.g2p[gid]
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
	for _, rel := range pre.added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(isoDir, filepath.FromSlash(rel))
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
	// The compiler reads project-root inputs (Libraries, fcconfig.json) in a
	// full compile; mirror them into the isolated staging dir.
	_ = store.CopyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(isoDir, librariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, fcConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, fcConfigName), data, 0o644)
	}
	copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", generation.EditorGenDirName)
	_ = store.CopyTreeDir(pre.compileEgen, isoEgen)
	created := prepRoot(isoDir, isoEgen)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = generation.DefaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", generation.CompiledDirName, "-e", "Temp/UGCLanguage/" + generation.EditorGenDirName, "-s", "Temp/UGCLanguage/" + generation.EditorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	t0 := time.Now()
	bgCtx := context.Background()
	if stubServeEnabled() {
		var cancel context.CancelFunc
		bgCtx, cancel = context.WithTimeout(bgCtx, isoRetryLimit)
		defer cancel()
	}
	cmd := exec.CommandContext(bgCtx, realExe, isoArgs...)
	cmd.Dir = isoDir
	var isoOut, isoErr bytes.Buffer
	cmd.Stdout = &isoOut
	cmd.Stderr = &isoErr
	runErr := runCompiler(cmd)
	if runErr != nil && bgCtx.Err() == context.DeadlineExceeded {
		detail["isoRetryTimeoutMs"] = isoRetryLimit.Milliseconds()
	}
	isoSec := time.Since(t0).Seconds()
	cleanRoot(created)
	detail["isoSec"] = strutil.Round1(isoSec)
	if runErr != nil {
		detail["isoErr"] = strutil.TruncateStr(isoErr.String()+isoOut.String(), 300)
		return isoDir, "", nil, nil, nil, verdictFallbackIsolatedFailed
	}
	if os.Getenv(generation.EnvStubShadow) == "1" {
		runStubShadow(ctx, cwd, vals, hasFlags, egenAbs, filepath.Join(isoDir, generation.CompiledDirName), realExe, pre.cacheRoot, pre.closure, pre.changedGIDSet, pre.g2p, pre.modified, pre.added, detail)
	}
	isoCompiled := filepath.Join(isoDir, generation.CompiledDirName)
	isoManifest, err2 := loadManifest(filepath.Join(isoCompiled, scriptManifestName))
	if err2 != nil {
		return isoDir, "", nil, nil, nil, verdictFallbackIsoManifestLoad
	}
	if pb, err3 := os.ReadFile(filepath.Join(pre.prevCompiled, generation.StringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(isoCompiled, generation.StringCollectionName))
		mode := sameCollection(pb, ib)
		detail["isoCollection"] = mode
		if err4 != nil || mode == "different" {
			return isoDir, "", nil, nil, nil, verdictFallbackStringCollection
		}
	}
	return isoDir, isoCompiled, isoManifest, isoOut.Bytes(), isoErr.Bytes(), ""
}
