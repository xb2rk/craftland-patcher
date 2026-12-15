package wrapper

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
// (mergeiso*.go) and serve (serve.go) emit these strings today; keep
// the spellings identical across every path that can produce them.
const (
	verdictHit            = "HIT"
	verdictPass           = "PASS"
	verdictBaselineStored = "baseline-stored"

	verdictFallbackEgenRestore              = "fallback-egen-restore"
	verdictFallbackMergeCopyOut             = "fallback-merge-copy-out"
	verdictFallbackMergeCopy                = "fallback-merge-copy"
	verdictFallbackRegistrationChanged      = "fallback-registration-changed"
	verdictFallbackCompilerChanged          = "fallback-compiler-changed"
	verdictStoreFailed                      = "store-failed"
	verdictGateBlocked                      = "gate-blocked"
	verdictLockTimeoutFallback              = "lock-timeout-fallback"
	verdictHashIncomplete                   = "hash-incomplete"
	verdictFullStored                       = "full-stored"
	verdictFullNoStore                      = "full-nostore"
	verdictDelegateDirect                   = "delegate-direct"
	verdictFallbackRegistrationIDLength     = "fallback-registration-id-length"
	verdictFallbackAddedDeleted             = "fallback-added-deleted"
	verdictFallbackAddedContract            = "fallback-added-contract"
	verdictFallbackNoChange                 = "fallback-nochange"
	verdictFallbackContractOrDelete         = "fallback-contract-or-delete"
	verdictFallbackAssemblyChanged          = "fallback-assembly-changed"
	verdictFallbackSpecialMode              = "fallback-special-mode"
	verdictFallbackManifestLoad             = "fallback-manifest-load"
	verdictFallbackChangedNotInPrevManifest = "fallback-changed-not-in-prev-manifest"
	verdictFallbackIsolatedFailed           = "fallback-isolated-failed"
	verdictFallbackIsoManifestLoad          = "fallback-iso-manifest-load"
	verdictFallbackStringCollection         = "fallback-stringcollection"
	verdictFallbackEnumIndex                = "fallback-enum-index"
	verdictFallbackBlobMissing              = "fallback-blob-missing"
	verdictFallbackInterfaceChanged         = "fallback-interface-changed"
	verdictFallbackCanonMismatch            = "fallback-canon-mismatch"
	verdictFallbackUnknownField             = "fallback-unknown-field"
	verdictFallbackConflicts                = "fallback-conflicts"
	verdictFallbackPairUnstable             = "fallback-pair-unstable"
	verdictFallbackPairNameMismatch         = "fallback-pair-name-mismatch"
	verdictFallbackEnumMissing              = "fallback-enum-missing"
	verdictFallbackEnumPairMismatch         = "fallback-enum-pair-mismatch"
	verdictFallbackGenerationValidation     = "fallback-generation-validation"
	verdictFallbackUnmapped                 = "fallback-unmapped"
	verdictFallbackWriteBlob                = "fallback-write-blob"
	verdictFallbackManifestCopy             = "fallback-manifest-copy"
	verdictFallbackManifestShape            = "fallback-manifest-shape"
	verdictFallbackManifestEntryMissing     = "fallback-manifest-entry-missing"
	verdictFallbackManifestScripts          = "fallback-manifest-scripts"
	verdictFallbackManifestItemsChanged     = "fallback-manifest-items-changed"
	verdictFallbackManifestMarshal          = "fallback-manifest-marshal"
	verdictFallbackManifestWrite            = "fallback-manifest-write"
)
