package merge

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftland/internal/generation"
	"craftland/internal/isocompile"
	"craftland/internal/runtimecfg"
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
func TryEarlyServeAttempts(ctx *generation.Context, opts Options, pre *PreGateResult, cwd string, vals map[string]string, hasFlags map[string]bool, realExe, prevDir string, detail *generation.Detail) (bool, string, []byte, []byte, string, RegRemapIDs) {
	k := Bucket(len(pre.Closure), len(pre.Added) > 0)
	if runtimecfg.AdaptiveEnabled() && history(pre.CacheRoot, cwd).Avoid(k, time.Now().Unix()) {
		detail.SkipReason = "adaptive-" + k
		return true, "", nil, nil, "fallback-adaptive", RegRemapIDs{}
	}
	detail.CostBucket = k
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
		if v := detail.StubAttempt; v != "" {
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
				if strings.HasPrefix(detail.StubUnmapped, "rtype ") {
					semantic = false
					detail.StubRetryRtype = true
				}
			}
			if semantic {
				detail.StubSkipFull = true
				return true, "", nil, nil, v, RegRemapIDs{}
			}
		}
		if se := detail.StubServeErr; se != "" {
			if SkipLargeRetry(len(pre.Closure), se) {
				detail.StubSkipFull = true
				detail.SkipReason = "large-closure-stringcollection"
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
				detail.StubSkipFull = true
				return true, "", nil, nil, VerdictFallbackIsolatedFailed, RegRemapIDs{}
			}
		}
	}
	return false, "", nil, nil, "", RegRemapIDs{}
}

// RunIsolatedCompile stages the closure subset via
// isocompile.StageProjectTree, runs the real compiler in isolation,
// optionally shadows with a stub compile, and checks the
// StringCollection. The caller owns isoDir cleanup (it must live
// across MergeFromIso). A non-empty verdict is terminal.
func RunIsolatedCompile(ctx *generation.Context, opts Options, pre *PreGateResult, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe string, detail *generation.Detail) (string, string, map[string]any, []byte, []byte, string) {
	if opts.Compiler == nil {
		return "", "", nil, nil, nil, VerdictFallbackMergeCopy
	}
	var timeout time.Duration
	if stubServeEnabled() {
		timeout = isocompile.IsoRetryLimit
	}
	isoDir, isoCompiled, outBuf, errBuf, isoSec, timedOut, runErr := isocompile.StageProjectTree(opts.Compiler, cwd, vals, hasFlags, pre.CompileEgen, realExe, pre.CacheRoot, ".i-", pre.Closure, pre.G2p, pre.Added, nil, timeout)
	if runErr != nil && timedOut {
		detail.IsoRetryTimeoutMs = isoRetryLimit.Milliseconds()
	}
	detail.IsoSec = strutil.Round1(isoSec)
	if runErr != nil {
		if isoDir == "" {
			return "", "", nil, nil, nil, VerdictFallbackMergeCopy
		}
		detail.IsoErr = strutil.TruncateStr(string(errBuf)+string(outBuf), 300)
		return isoDir, "", nil, nil, nil, VerdictFallbackIsolatedFailed
	}
	if os.Getenv(generation.EnvStubShadow) == "1" && opts.StubShadow != nil {
		opts.StubShadow(ctx, cwd, vals, hasFlags, egenAbs, isoCompiled, realExe, pre.CacheRoot, pre.Closure, pre.ChangedGIDSet, pre.G2p, pre.Modified, pre.Added, detail)
	}
	isoManifest, err2 := generation.LoadManifest(filepath.Join(isoCompiled, generation.ScriptManifestName))
	if err2 != nil {
		return isoDir, "", nil, nil, nil, VerdictFallbackIsoManifestLoad
	}
	if pb, err3 := os.ReadFile(filepath.Join(pre.PrevCompiled, generation.StringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(isoCompiled, generation.StringCollectionName))
		mode := SameCollection(pb, ib)
		detail.IsoCollection = mode
		if err4 != nil || mode == "different" {
			return isoDir, "", nil, nil, nil, VerdictFallbackStringCollection
		}
	}
	return isoDir, isoCompiled, isoManifest, outBuf, errBuf, ""
}
