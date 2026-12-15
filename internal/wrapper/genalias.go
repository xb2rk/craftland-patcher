package wrapper

import "craftland/internal/generation"

// Temporary strangler shim: the generation-identity leaf (fingerprint
// index, symbol parts, generation maps) now lives in
// internal/generation. These aliases keep existing wrapper callers and
// tests compiling unchanged while they migrate incrementally; the
// generationContext/registry extraction is the follow-up increment,
// after which this shim goes away.

type (
	FpEntry       = generation.FpEntry
	FpIndex       = generation.FpIndex
	Fingerprinter = generation.Fingerprinter
	EnumInfo      = generation.EnumInfo
	GenMaps       = generation.GenMaps
	candidateFile = generation.CandidateFile
)

const (
	symbolStableUnparseable     = generation.SymbolStableUnparseable
	symbolGenerationUnparseable = generation.SymbolGenerationUnparseable
)

var (
	NewFingerprinter       = generation.NewFingerprinter
	emptyFpIndex           = generation.EmptyFpIndex
	fpIndexPath            = generation.FpIndexPath
	fingerprintChecksum    = generation.FingerprintChecksum
	loadFpIndex            = generation.LoadFpIndex
	defaultWorkers         = generation.DefaultWorkers
	collectInputFiles      = generation.CollectInputFiles
	hashCandidatesParallel = generation.HashCandidatesParallel
	genMaps                = generation.BuildGenMaps
	hashFileHex            = generation.HashFileHex
	compilerHashOf         = generation.CompilerHashOf
	computeKey             = generation.ComputeKey
	egenFingerprint        = generation.EgenFingerprint
	registrationSuffix     = generation.RegistrationSuffix
	registrationIDOf       = generation.RegistrationIDOf
	registrationRemapPair  = generation.RegistrationRemapPair
	regFingerprint         = generation.RegFingerprint
	symbolFingerprintParts = generation.SymbolFingerprintParts
	symbolCoreOfEgen       = generation.SymbolCoreOfEgen
	symbolPartsParseable   = generation.SymbolPartsParseable
	symbolPartsOfEgen      = generation.SymbolPartsOfEgen
	generationTokenOfEgen  = generation.GenerationTokenOfEgen
	normalizeSymbolBytes   = generation.NormalizeSymbolBytes
)
