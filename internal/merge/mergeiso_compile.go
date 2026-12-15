package merge

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
	"craftland/internal/runtimecfg"
	"craftland/internal/store"
	"craftland/internal/strutil"
)

// stubServeEnabled reports whether the stub-isolated compile is the
// primary merge path. Enabled by default; set FCC_STUB_SERVE=0 to fall
// back to full isolated compiles only. (Was wrapper stubserve.go;
// only the merge cluster calls it.)
func stubServeEnabled() bool { return runtimecfg.StubServeEnabled() }

// tryEarlyServeAttempts runs the adaptive skip check, then the
// parallel-iso and stub-slice attempts. handled=true means the
// caller must return (dir, out, isoErr, verdict) immediately;
// handled=false falls through to the full isolated compile.
func TryEarlyServeAttempts(ctx *generation.Context, opts Options, pre *PreGateResult, cwd string, vals map[string]string, hasFlags map[string]bool, realExe, prevDir string, detail map[string]any) (bool, string, []byte, []byte, string, RegRemapIDs) {
	k := Bucket(len(pre.Closure), len(pre.Added) > 0)
	if runtimecfg.AdaptiveEnabled() && history(pre.CacheRoot, cwd).Avoid(k, time.Now().Unix()) {
		detail["skipReason"] = "adaptive-" + k
		return true, "", nil, nil, "fallback-adaptive", RegRemapIDs{}
	}
	detail["costBucket"] = k
	if opts.ParallelEnabled {
		if mergedDirP, outP, errP, verdictP, idsP, okP := tryParallelIsoServe(ctx, opts, opts.Workers, cwd, vals, hasFlags, pre.CompileEgen, realExe, pre.CacheRoot, prevDir, pre.PrevManifest, pre.G2p, pre.ChangedGIDSet, pre.Modified, pre.ChangedGIDs, pre.Added, detail); okP {
			return true, mergedDirP, outP, errP, verdictP, idsP
		}
		// detail["parallelIsoFallback"] records why; fall through to the
		// sequential stub/full isolated compile below.
	}
	if stubServeEnabled() && opts.StubAttempt != nil {
		if mergedDirS, outS, errS, verdictS, idsS, okS := opts.StubAttempt(ctx, cwd, vals, hasFlags, pre.CompileEgen, realExe, pre.CacheRoot, pre.Closure, pre.ChangedGIDSet, pre.G2p, pre.Modified, pre.ChangedGIDs, pre.Added, prevDir, pre.PrevManifest, detail); okS {
			return true, mergedDirS, outS, errS, verdictS, idsS
		}
		if v, _ := detail["stubAttemptVerdict"].(string); v != "" {
			semantic := false
			switch v {
			case VerdictFallbackGenerationValidation, VerdictFallbackCanonMismatch, VerdictFallbackInterfaceChanged, VerdictFallbackUnknownField, VerdictFallbackConflicts, VerdictFallbackPairUnstable, VerdictFallbackPairNameMismatch, VerdictFallbackEnumMissing, VerdictFallbackEnumPairMismatch, VerdictFallbackUnmapped, VerdictFallbackAssemblyChanged:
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
			if v == VerdictFallbackUnmapped {
				if s, _ := detail["stubUnmappedSample"].(string); strings.HasPrefix(s, "rtype ") {
					semantic = false
					detail["stubRetryFullIsoForRtype"] = true
				}
			}
			if semantic {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, v, RegRemapIDs{}
			}
		}
		if se, _ := detail["stubServeErr"].(string); se != "" {
			if SkipLargeRetry(len(pre.Closure), se) {
				detail["stubSkipFullIso"] = true
				detail["skipReason"] = "large-closure-stringcollection"
				return true, "", nil, nil, VerdictFallbackStringCollection, RegRemapIDs{}
			}
			skip := strings.Contains(se, "does not exist")
			if !skip {
				for _, rel := range append(append([]string{}, pre.Modified...), pre.Added...) {
					if strings.Contains(se, rel) {
						skip = true
						break
					}
				}
			}
			if skip {
				detail["stubSkipFullIso"] = true
				return true, "", nil, nil, VerdictFallbackIsolatedFailed, RegRemapIDs{}
			}
		}
	}
	return false, "", nil, nil, "", RegRemapIDs{}
}

// runIsolatedCompile stages the closure subset, runs the real
// compiler in isolation, and checks the StringCollection. The
// caller owns isoDir cleanup (it must live across mergeFromIso). A
// non-empty verdict is terminal.
func RunIsolatedCompile(ctx *generation.Context, opts Options, pre *PreGateResult, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe string, detail map[string]any) (string, string, map[string]any, []byte, []byte, string) {
	isoDir, stageErr := os.MkdirTemp(pre.CacheRoot, ".i-")
	if stageErr != nil {
		return "", "", nil, nil, nil, VerdictFallbackMergeCopy
	}
	for gid := range pre.Closure {
		rel := pre.G2p[gid]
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
	for _, rel := range pre.Added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(isoDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, generation.AssetsDirName), func(p string, e os.DirEntry, err error) error {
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
	_ = store.CopyTreeDir(filepath.Join(cwd, generation.LibrariesDirName), filepath.Join(isoDir, generation.LibrariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, generation.FCConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, generation.FCConfigName), data, 0o644)
	}
	opts.copyTempFCConfig(cwd, isoDir)
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", generation.EditorGenDirName)
	_ = store.CopyTreeDir(pre.CompileEgen, isoEgen)
	created := opts.prepRoot(isoDir, isoEgen)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = generation.DefaultBoundary
	}
	isoArgs := []string{"-i", generation.AssetsDirName, "-o", generation.CompiledDirName, "-e", "Temp/UGCLanguage/" + generation.EditorGenDirName, "-s", "Temp/UGCLanguage/" + generation.EditorGenDirName + "/" + generation.EditorGenSymbolName, "-g", "-bnd", bnd}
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
	runErr := opts.runCompiler(cmd)
	if runErr != nil && bgCtx.Err() == context.DeadlineExceeded {
		detail["isoRetryTimeoutMs"] = isoRetryLimit.Milliseconds()
	}
	isoSec := time.Since(t0).Seconds()
	opts.cleanRoot(created)
	detail["isoSec"] = strutil.Round1(isoSec)
	if runErr != nil {
		detail["isoErr"] = strutil.TruncateStr(isoErr.String()+isoOut.String(), 300)
		return isoDir, "", nil, nil, nil, VerdictFallbackIsolatedFailed
	}
	if os.Getenv(generation.EnvStubShadow) == "1" && opts.StubShadow != nil {
		opts.StubShadow(ctx, cwd, vals, hasFlags, egenAbs, filepath.Join(isoDir, generation.CompiledDirName), realExe, pre.CacheRoot, pre.Closure, pre.ChangedGIDSet, pre.G2p, pre.Modified, pre.Added, detail)
	}
	isoCompiled := filepath.Join(isoDir, generation.CompiledDirName)
	isoManifest, err2 := generation.LoadManifest(filepath.Join(isoCompiled, generation.ScriptManifestName))
	if err2 != nil {
		return isoDir, "", nil, nil, nil, VerdictFallbackIsoManifestLoad
	}
	if pb, err3 := os.ReadFile(filepath.Join(pre.PrevCompiled, generation.StringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(isoCompiled, generation.StringCollectionName))
		mode := SameCollection(pb, ib)
		detail["isoCollection"] = mode
		if err4 != nil || mode == "different" {
			return isoDir, "", nil, nil, nil, VerdictFallbackStringCollection
		}
	}
	return isoDir, isoCompiled, isoManifest, isoOut.Bytes(), isoErr.Bytes(), ""
}
