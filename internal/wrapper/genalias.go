package wrapper

import "craftland/internal/generation"

// Strangler shim: the generation core (fingerprint index, symbol
// parts, generation maps, and now the generationContext/registry
// core, manifest reading, candidate validation, and graph walkers)
// lives in internal/generation. These aliases keep existing wrapper
// callers and tests compiling unchanged; they go away as wrapper
// code migrates to the generation package directly. The generation
// seal and other Meta-coupled helpers stay wrapper-side in
// generation_shim.go.

type (
	FpEntry       = generation.FpEntry
	FpIndex       = generation.FpIndex
	Fingerprinter = generation.Fingerprinter
	EnumInfo      = generation.EnumInfo
	GenMaps       = generation.GenMaps
	candidateFile = generation.CandidateFile

	generationContext = generation.Context
	compatibility     = generation.Compatibility
	toolchain         = generation.Toolchain
	operandRole       = generation.OperandRole
	generationRecord  = generation.Record
	symbolIdentity    = generation.SymbolIdentity
	semanticRegistry  = generation.Registry
	apiEntry          = generation.APIEntry
	declaration       = generation.Declaration
	partialField      = generation.PartialField
	partialFields     = generation.PartialFields
	Manifest          = generation.Manifest
)

const (
	symbolStableUnparseable     = generation.SymbolStableUnparseable
	symbolGenerationUnparseable = generation.SymbolGenerationUnparseable
	registryFile                = generation.RegistryFile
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

// processGeneration is the wrapper's handle on the one pinned
// generation (generation.ProcessGeneration). Taking its address
// keeps Load/Store/CompareAndSwap call sites in entry, serve,
// store, verified, and the tests working unchanged.
var processGeneration = &generation.ProcessGeneration

var (
	loadManifest               = generation.LoadManifest
	graphID2Path               = generation.GraphID2Path
	manifestSD                 = generation.ManifestSD
	validateCandidate          = generation.ValidateCandidate
	validateGenerationBindings = generation.ValidateGenerationBindings
	validateDependencyRow      = generation.ValidateDependencyRow
	validateGraphSignatures    = generation.ValidateGraphSignatures
	validateGraphProps         = generation.ValidateGraphProps
	validateBindings           = generation.ValidateBindings
	hasPropertyCall            = generation.HasPropertyCall
	checkReplicationGraph      = generation.CheckReplicationGraph
	withResourceEnums          = generation.WithResourceEnums
	builtinCall                = generation.BuiltinCall
	apiKey                     = generation.APIKey
	digestBytes                = generation.DigestBytes
	jsonDigest                 = generation.JsonDigest
	walkFuncTree               = generation.WalkFuncTree
	walkVVTree                 = generation.WalkVVTree
	mapMsgEntries              = generation.MapMsgEntries
	zipMsgPairs                = generation.ZipMsgPairs
	vvMapParts                 = generation.VvMapParts
	scanGraphIDs               = generation.ScanGraphIDs
	builtinScalarTypeNames     = generation.BuiltinScalarTypeNames
	newGeneration              = generation.NewGeneration
	readIdentity               = generation.ReadIdentity
	readToolchain              = generation.ReadToolchain
	harvestRegistry            = generation.HarvestRegistry
	importedGIDs               = generation.ImportedGIDs
	sourceImportGIDs           = generation.SourceImportGIDs
	closureBFS                 = generation.ClosureBFS
	setsEqualAny               = generation.SetsEqualAny
	findBlobKind               = generation.FindBlobKind
	blobSourcePath             = generation.BlobSourcePath
	hasUnknownFields           = generation.HasUnknownFields
	enumIndexByName            = generation.EnumIndexByName
	propNameIndex              = generation.PropNameIndex
	eventIndexByID             = generation.EventIndexByID
	resourceKeyIDs             = generation.ResourceKeyIDs
	readPartialFields          = generation.ReadPartialFields
	dirFileNames               = generation.DirFileNames
	u64s                       = generation.U64s
)
