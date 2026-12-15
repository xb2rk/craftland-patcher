package wrapper

import "craftland/internal/merge"

// Verdict strings written to the "verdict" field of shadow-log.jsonl
// (and returned by the merge/serve paths). These spellings are an
// external contract: log readers and investigations grep for them.
// Copied verbatim from wrapper/verdict.go (v1) -- do not
// rename the values; rename only the identifiers if needed.
//
// The prefix literals "fallback-manifest-" and "fallback-transform-"
// checked with strings.HasPrefix in v1 tryMergeServe are intentionally
// not constants here: they match whole families of verdicts below
// (and any future fallback-manifest-* verdict) by prefix. Merge-serve
// (internal/merge) and serve (serve.go) emit these strings today; keep
// the spellings identical across every path that can produce them.
//
// Verdicts produced by the merge engine live in internal/merge
// (merge/verdict.go, exported names, same values); the aliases
// below keep wrapper callers/tests unchanged. Verdicts produced
// only outside the merge cluster stay defined here.
const (
	verdictHit                              = "HIT"
	verdictBaselineStored                   = "baseline-stored"
	verdictFallbackEgenRestore              = "fallback-egen-restore"
	verdictFallbackMergeCopyOut             = "fallback-merge-copy-out"
	verdictFallbackCompilerChanged          = "fallback-compiler-changed"
	verdictStoreFailed                      = "store-failed"
	verdictGateBlocked                      = "gate-blocked"
	verdictLockTimeoutFallback              = "lock-timeout-fallback"
	verdictHashIncomplete                   = "hash-incomplete"
	verdictFullStored                       = "full-stored"
	verdictFullNoStore                      = "full-nostore"
	verdictDelegateDirect                   = "delegate-direct"
	verdictFallbackAddedDeleted             = "fallback-added-deleted"
	verdictFallbackAddedContract            = "fallback-added-contract"
	verdictFallbackNoChange                 = "fallback-nochange"
	verdictFallbackContractOrDelete         = "fallback-contract-or-delete"
	verdictFallbackSpecialMode              = "fallback-special-mode"
	verdictFallbackManifestLoad             = "fallback-manifest-load"
	verdictFallbackChangedNotInPrevManifest = "fallback-changed-not-in-prev-manifest"
)

// Merge-cluster verdicts (defined in internal/merge/verdict.go).
const (
	verdictPass                         = merge.VerdictPass
	verdictFallbackMergeCopy            = merge.VerdictFallbackMergeCopy
	verdictFallbackRegistrationChanged  = merge.VerdictFallbackRegistrationChanged
	verdictFallbackRegistrationIDLength = merge.VerdictFallbackRegistrationIDLength
	verdictFallbackAssemblyChanged      = merge.VerdictFallbackAssemblyChanged
	verdictFallbackIsolatedFailed       = merge.VerdictFallbackIsolatedFailed
	verdictFallbackIsoManifestLoad      = merge.VerdictFallbackIsoManifestLoad
	verdictFallbackStringCollection     = merge.VerdictFallbackStringCollection
	verdictFallbackEnumIndex            = merge.VerdictFallbackEnumIndex
	verdictFallbackBlobMissing          = merge.VerdictFallbackBlobMissing
	verdictFallbackInterfaceChanged     = merge.VerdictFallbackInterfaceChanged
	verdictFallbackCanonMismatch        = merge.VerdictFallbackCanonMismatch
	verdictFallbackUnknownField         = merge.VerdictFallbackUnknownField
	verdictFallbackConflicts            = merge.VerdictFallbackConflicts
	verdictFallbackPairUnstable         = merge.VerdictFallbackPairUnstable
	verdictFallbackPairNameMismatch     = merge.VerdictFallbackPairNameMismatch
	verdictFallbackEnumMissing          = merge.VerdictFallbackEnumMissing
	verdictFallbackEnumPairMismatch     = merge.VerdictFallbackEnumPairMismatch
	verdictFallbackGenerationValidation = merge.VerdictFallbackGenerationValidation
	verdictFallbackUnmapped             = merge.VerdictFallbackUnmapped
	verdictFallbackWriteBlob            = merge.VerdictFallbackWriteBlob
	verdictFallbackManifestCopy         = merge.VerdictFallbackManifestCopy
	verdictFallbackManifestShape        = merge.VerdictFallbackManifestShape
	verdictFallbackManifestEntryMissing = merge.VerdictFallbackManifestEntryMissing
	verdictFallbackManifestScripts      = merge.VerdictFallbackManifestScripts
	verdictFallbackManifestItemsChanged = merge.VerdictFallbackManifestItemsChanged
	verdictFallbackManifestMarshal      = merge.VerdictFallbackManifestMarshal
	verdictFallbackManifestWrite        = merge.VerdictFallbackManifestWrite
)
