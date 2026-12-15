// Package generation computes generation identity for the wrapper:
// the input fingerprint index (FpIndex/Fingerprinter), the symbol
// two-part stable/volatile split (SymbolFingerprintParts and friends),
// and compiled-generation type/enum maps (BuildGenMaps).
//
// This is a leaf package: it depends only on the standard library and
// internal/compwire (for .fccb parsing in genmaps.go) and
// internal/pathutil, and never on internal/wrapper. The
// generation-identity constants in config.go are the single source
// of truth; internal/wrapper/config.go aliases them.
//
// The generationContext/registry core deliberately stays in
// internal/wrapper until its accessor surface is extracted as a
// follow-up increment; the wrapper reaches this leaf through the
// temporary shim in internal/wrapper/genalias.go.
package generation
