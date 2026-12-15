package wrapper

import "craftland/internal/merge"

// Merge wiring: builds the merge.Options the wrapper supplies at
// every MergeFromIso/compile-path entry. The merge engine itself
// lives in internal/merge and is called directly (merge.<Name>);
// this file only adapts wrapper-owned hooks (compiler execution,
// project-root prep, stub staging) into merge.Options.
// tryStubServeAttempt clears StubAttempt on the copy it passes to
// its inner MergeFromIso call so the core merge never re-enters the
// stub hook.

// prepRootForMerge adapts wrapper prepRoot to the merge.Options
// opaque handle: the concrete []rootPrep token cannot be named by
// internal/merge, so it round-trips as any.
func prepRootForMerge(cwd, egenAbs string) any {
	return prepRoot(cwd, egenAbs)
}

func cleanRootForMerge(preps any) {
	if p, ok := preps.([]rootPrep); ok {
		cleanRoot(p)
	}
}

func defaultMergeOptions() merge.Options {
	enabled, workers := parallelSettings()
	return merge.Options{
		ParallelEnabled:  enabled,
		Workers:          workers,
		RunCompiler:      runCompiler,
		PrepRoot:         prepRootForMerge,
		CleanRoot:        cleanRootForMerge,
		CopyTempFCConfig: copyTempFCConfig,
		StubAttempt:      tryStubServeAttempt,
		StubShadow:       runStubShadow,
		StageStub:        stageAndCompileStub,
	}
}
