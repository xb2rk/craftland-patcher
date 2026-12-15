package merge

// Verdict strings returned by the merge paths and written to the
// "verdict" field of shadow-log.jsonl by the wrapper. These
// spellings are an external contract: log readers and
// investigations grep for them. Values are byte-for-byte the
// wrapper verdict.go values; do not rename the values.
//
// Merge-serve emits the fallback-manifest-* and
// fallback-transform-* verdict families, matched by prefix in
// wrapper code; keep spellings identical across every producer.
const (
	VerdictPass                         = "PASS"
	VerdictFallbackMergeCopy            = "fallback-merge-copy"
	VerdictFallbackRegistrationChanged  = "fallback-registration-changed"
	VerdictFallbackRegistrationIDLength = "fallback-registration-id-length"
	VerdictFallbackAssemblyChanged      = "fallback-assembly-changed"
	VerdictFallbackIsolatedFailed       = "fallback-isolated-failed"
	VerdictFallbackIsoManifestLoad      = "fallback-iso-manifest-load"
	VerdictFallbackStringCollection     = "fallback-stringcollection"
	VerdictFallbackEnumIndex            = "fallback-enum-index"
	VerdictFallbackBlobMissing          = "fallback-blob-missing"
	VerdictFallbackInterfaceChanged     = "fallback-interface-changed"
	VerdictFallbackCanonMismatch        = "fallback-canon-mismatch"
	VerdictFallbackUnknownField         = "fallback-unknown-field"
	VerdictFallbackConflicts            = "fallback-conflicts"
	VerdictFallbackPairUnstable         = "fallback-pair-unstable"
	VerdictFallbackPairNameMismatch     = "fallback-pair-name-mismatch"
	VerdictFallbackEnumMissing          = "fallback-enum-missing"
	VerdictFallbackEnumPairMismatch     = "fallback-enum-pair-mismatch"
	VerdictFallbackGenerationValidation = "fallback-generation-validation"
	VerdictFallbackUnmapped             = "fallback-unmapped"
	VerdictFallbackWriteBlob            = "fallback-write-blob"
	VerdictFallbackManifestCopy         = "fallback-manifest-copy"
	VerdictFallbackManifestShape        = "fallback-manifest-shape"
	VerdictFallbackManifestEntryMissing = "fallback-manifest-entry-missing"
	VerdictFallbackManifestScripts      = "fallback-manifest-scripts"
	VerdictFallbackManifestItemsChanged = "fallback-manifest-items-changed"
	VerdictFallbackManifestMarshal      = "fallback-manifest-marshal"
	VerdictFallbackManifestWrite        = "fallback-manifest-write"
)
