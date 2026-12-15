package wrapper

import "craftland/internal/merge"

// Strangler shim: the merge engine (paired walks, transforms,
// isolated/parallel/stub compile orchestration, manifest rewrite,
// adaptive/retry helpers, contract-diff helpers) lives in
// internal/merge. These aliases keep existing wrapper callers and
// staying wrapper tests compiling unchanged; they go away as
// wrapper code migrates to the merge package directly.

// ---------- types ----------
type (
	regRemapIDs     = merge.RegRemapIDs
	flatMaps        = merge.FlatMaps
	adaptiveHistory = merge.AdaptiveHistory
	sample          = merge.Sample
)

// ---------- canonical / transform / pair walks ----------
var (
	canonGraphStr           = merge.CanonGraphStr
	canonGraphStrTr         = merge.CanonGraphStrTr
	transformGraph          = merge.TransformGraph
	collectPairs            = merge.CollectPairs
	walkPairsFull           = merge.WalkPairsFull
	canonicalManifestString = merge.CanonicalManifestString
	reprVarLocal            = merge.ReprVarLocal
)

// ---------- contract diff (merge.go split) ----------
var (
	diffHashes               = merge.DiffHashes
	normalizedContractHash   = merge.NormalizedContractHash
	normalizedContractHashes = merge.NormalizedContractHashes
	loadContractNorm         = merge.LoadContractNorm
)

// ---------- adaptive / retry ----------
var (
	recordCost         = merge.RecordCost
	bucket             = merge.Bucket
	sameCollection     = merge.SameCollection
	changedLiteralFile = merge.ChangedLiteralFile
	skipLargeRetry     = merge.SkipLargeRetry
)

// ---------- merge Options wiring ----------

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

// defaultMergeOptions builds the merge.Options the wrapper
// supplies at every MergeFromIso/compile-path entry: parallel
// settings resolved here (ldflags defaults stay in config.go),
// compiler/project-root hooks from runner.go, and the stub hooks
// from stubserve.go/stage.go. tryStubServeAttempt clears
// StubAttempt on the copy it passes to its inner MergeFromIso
// call so the core merge never re-enters the stub hook.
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
