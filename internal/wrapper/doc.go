// Package wrapper is the fccompile_external stand-in spawned by Craftland
// Studio in place of the real compiler. It fingerprints project inputs,
// serves byte-identical snapshot generations on exact HIT, and otherwise
// attempts an incremental merge: an isolated compile of the changed
// closure is remapped into the snapshot generation by generation.Declaration name
// and structural evidence (remap_plan.go), validated as a whole
// generation (generation_validate.go), and only then committed.
// Unreviewed toolchains pass through to the real compiler untouched.
//
// Generation-local numeric IDs are never trusted across compilations:
// the compiler allocates them from a shared counter seeded by the
// symbol file, in an order that permutes across processes (REA audits
// in docs/history/audits/). Every cross-generation identity therefore
// resolves through names — registry, symbol tables, or the candidate's
// own assemblies — and any doubt fails closed to a full compile.
package wrapper
