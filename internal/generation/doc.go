// Package generation computes generation identity for the wrapper:
// the input fingerprint index (FpIndex/Fingerprinter), the symbol
// two-part stable/volatile split (SymbolFingerprintParts and friends),
// and compiled-generation type/enum maps (BuildGenMaps).
//
// This is a leaf package: it depends only on the standard library,
// internal/compwire (for .fccb parsing in genmaps.go), internal/gen
// (the declaration parser), internal/store (registration ID remap),
// and internal/pathutil, and never on internal/wrapper. The
// generation-identity constants in config.go are the single source
// of truth; internal/wrapper/config.go aliases them.
//
// The generationContext/registry core (Context, Registry, the
// reviewed toolchain profiles in profiles.json, manifest reading,
// candidate validation, and the shared graph walkers) lives here
// too; internal/wrapper reaches it through the temporary shim in
// internal/wrapper/genalias.go. Wrapper-only store types (Meta)
// stay in the wrapper.
package generation
