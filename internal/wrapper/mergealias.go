package wrapper

import (
	"craftland/internal/generation"
	"craftland/internal/isocompile"
	"craftland/internal/merge"
)

// Merge wiring: binds the isocompile Compiler and the merge engine
// into merge.Options. This is the one place that knows both
// packages (isocompile must not import merge, and vice versa for
// the stub attempt's inner MergeFromIso call).
// TryStubServeAttempt clears StubAttempt on the inner options copy
// so the core merge never re-enters the stub hook.

// defaultCompiler is the production isocompile.Compiler: compiler
// execution stays wrapper-owned (launch counting/profiling in
// runner.go); staging/prep lives in isocompile.
func defaultCompiler() isocompile.ExecCompiler {
	return isocompile.ExecCompiler{Run: runCompiler}
}

func defaultMergeOptions() merge.Options {
	enabled, workers := parallelSettings()
	comp := defaultCompiler()
	inner := merge.Options{
		ParallelEnabled: enabled,
		Workers:         workers,
		Compiler:        comp,
	}
	// Stub hooks bound with the core merge injected: the inner
	// attempt runs MergeFromIso with StubAttempt cleared.
	mergeCore := func(ctx *generation.Context, isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, added []string, cacheRoot string, isoOut, isoErr []byte, detail *generation.Detail) (string, []byte, []byte, string, *generation.Detail, generation.RegRemapIDs) {
		return merge.MergeFromIso(ctx, inner, isoCompiled, isoManifest, prevDir, egenAbs, prevManifest, g2p, changedGIDSet, modified, added, cacheRoot, isoOut, isoErr, detail)
	}
	opts := merge.Options{
		ParallelEnabled: enabled,
		Workers:         workers,
		Compiler:        comp,
		StubAttempt: func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail *generation.Detail) (string, []byte, []byte, string, generation.RegRemapIDs, bool) {
			return isocompile.TryStubServeAttempt(comp, mergeCore, ctx, cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, modified, changedGIDs, added, prevDir, prevManifest, detail)
		},
		StubShadow: func(ctx *generation.Context, cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, realExe, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail *generation.Detail) {
			isocompile.RunStubShadow(comp, merge.CanonGraphStr, ctx, cwd, vals, hasFlags, egenAbs, isoCompiledDir, realExe, cacheRoot, closure, changedGIDSet, g2p, modified, added, detail)
		},
	}
	return opts
}
