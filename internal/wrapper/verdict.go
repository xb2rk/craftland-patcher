package wrapper

// Verdict strings written to the "verdict" field of shadow-log.jsonl
// (and returned by the merge/serve paths). These spellings are an
// external contract: log readers and investigations grep for them.
// Copied verbatim from wrapper/verdict.go (v1) -- do not
// rename the values; rename only the identifiers if needed.
//
// The prefix literals "fallback-manifest-" and "fallback-transform-"
// match whole verdict families by prefix in merge code; keep the
// spellings identical across every producer.
//
// Verdicts produced by the merge engine live in internal/merge
// (merge.Verdict*, used directly by callers). The constants below are
// the wrapper-local verdicts only.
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
