# rea-compiler-coupling — inventory các điểm dính compiler trong wrapper và hướng generic hoá (2026-12-15)

Companion to rea-compiler-id-determinism-2026-12-15.md (ID spaces, schedule
nondeterminism). This audit inventories every place the wrapper encodes a
compiler/editor fact as a constant, checks the fact against the shipped
binary (same SHA-256 a5d003dd…, Go 1.21.13) with REA/Ghidra 12.2, and gives
the generic replacement for each. Failure modes are classified:
SILENT = can corrupt/serve wrong output after a compiler update,
FALLBACK = degrades to full compile (safe, slow),
COSMETIC = diagnostics only.

## REA facts established this round

- The compiler **never reads `BuiltinSymbol.json`**: 0 defined-string rows
  for `BuiltinSymbol` (ev_43a87cb1…) and for `BuiltinSymbol.json`
  (ev_b0aea259…), bounded to the Ghidra defined-string inventory
  (30,572 strings, ev_7c0a31bc…). The file is an editor-side mirror.
- Compiler truth for builtins is the **47 `.fcc` files shipped beside the
  exe**: `PreprocessingBuiltinLib` @0x837CC0 (ev_3c0776d4…) takes
  `GetExecFilePath()` as root, `filepath.Walk`s it, and explicitly
  processes `StdLibrary.fcc` (string literal + memequal special-case).
  The walk callback (CompileHelper.go:76, @0x837F20, ev_981c2f5f…)
  collects paths whose lower-cased extension is `.fcc` into a slice in
  walk (lexical) order. Builtin allocation order is therefore fixed for a
  fixed file set — mechanically explaining the sigtype stability regime.
- FuncCaller `Type` IDs for builtin calls are **BuiltinSymbol API IDs**,
  verified locally against the shipped BuiltinSymbol.json (900 APIs):
  `LogInfo`=12 (the sigtype 12 of the teleport replay), replication APIs
  `SetReplicationData`=2000 / `GetReplicationData`=2001, event APIs
  `BroadcastCustomEvent`=152 / `DispatchEventToEntity`=153 — and also
  `DispatchEvent`=1019 / `DispatchEventWithPlatform`=1043, which the
  wrapper does **not** classify today.
- The compiler special-cases replication codegen:
  `GenGetReplicationDataCaller` / `GenSetReplicationDataCaller`,
  `Get/SetReplicationDataHeaderDecl` exist as app functions; the 48
  `ReplicationData` defined strings are protobuf type names
  (`UGCCustomReplicationData*`) plus those functions (ev_76e74034…).
  `DispatchEventToEntity`/`BroadcastCustomEvent` have 0 defined-string
  rows (weak bounded negative — API names arrive from `.fcc` text).
- No procedures named `*MemberID*` (0 rows, ev_4afe6748…): member raw IDs
  are built inline in ANTLR listeners (token positions), not via a named
  helper a REA pass can pin.

## Inventory: coupling → failure mode → generic replacement

### 1. Builtin registry pinned to one BuiltinSymbol.json hash — FALLBACK (and stale-table risk)

`internal/wrapper/builtin_calls.go` `apiRegistry` requires the runtime
`BuiltinSymbol.json` SHA-256 to equal one baked constant
(`14239433…`), and `builtin_types.go` bakes 418 scalar/component IDs from
one generation of that file. Any Studio update that changes the file
silently disables the API registry (more fallbacks); a stale scalar table
can resolve a reused ID to a wrong name in retype classification.

Generic form: the registry travels **with the snapshot**. At store time,
copy the registry extract (BuiltinSymbol.json, or tables harvested from
the 47 `.fcc` files) into the snapshot and record its SHA in meta.
Runtime selects the registry paired with the snapshot generation and
checks it against the snapshot's compiler hash — never against a baked
constant and never against whatever happens to be installed now. Unknown
compiler hash ⇒ harvest tables from that compiler's shipped `.fcc` set
(same parser the gen tool uses) or via the probe corpus (§4), i.e.
registry derivation becomes a build/run-time procedure, not an edit.

### 2. Replication/event space classification by hardcoded substrings — SILENT (missed families)

`replSpaceOfFunc` string-matches `ReplicationData`,
`DispatchEventToEntity`, `BroadcastCustomEvent` in graphpair.go,
graphpair_transform.go and canon.go, plus `bytes.Contains(b,
"ReplicationData")` fast paths in replication.go/graphonly.go.
Already incomplete today: `DispatchEvent` (1019) and
`DispatchEventWithPlatform` (1043) are not classified, so their field-17
operands are not paired/transformed as event IDs.

Generic form: space is a property of the **API**, derived at harvest time
from the registry (API name patterns over the harvested 900 names —
replication family / dispatch family), stored in the registry table, and
consumed by all call sites through one function. New APIs enter by
harvest, not by patch. Probe corpus verifies by compiling calls to each
family member and asserting field-17 pairing behaviour.

### 3. The 100000 threshold (~25 sites) — SILENT/FALLBACK depending on site

Wrapper code repeatedly splits "stable registry IDs" from
"generation-local IDs" at 100000 (`builtin_calls.go`,
`mergeiso_*.go`, `partialprops.go`, `replication.go`, `manifestphase.go`,
`MaxBuiltinID` in internal/gen). REA truth: the compiler's own split is
the **UIDSeed snapshot** read from the staged symbol file
(LoadSymbolFile, ev_885912c7 in the previous audit); 100000 is the
editor's counter start (CustomTypeManager `__startTypeId`, prior JS REA),
i.e. two different mechanisms that currently coincide numerically.

Generic form: replace the constant with per-generation facts —
(1) membership in the generation's registry tables (BuiltinSymbol copy,
symbol name maps), and (2) `id < UIDSeed(generation)` read from that
generation's staged EditorGenSymbol NameSpace. No numeric constant
remains; if editor and compiler ranges ever diverge, the wrapper follows
each side's own stated boundary.

### 4. Protobuf schema field numbers (wire.go `Schemas` + schemas.go) — SILENT on renumber

~480 lines mirror the compiler's protobuf layout (Graph/VarDef/
FuncCaller/VarValue/Assembly/type-tree…). Added fields fail closed
(unknown-field gates); **renumbered** fields would be misread silently.
REA's `recover_protobuf_descriptors` covers .NET assemblies only, not
this Go binary; Go descriptor blobs live in rodata and are not offered
by REA.

Generic form, two layers:
(a) **Schema registry keyed by compiler SHA-256** — multiple schema
versions coexist; the wrapper selects by the actual exe hash at spawn.
(b) **Probe-compile validation on first sight of a new compiler hash**:
compile a small synthetic corpus exercising every message type, decode
with the candidate schema, assert structural expectations (Graph field 3
holds VarDefs with string names, FuncCaller name/type shapes, zero
unknown fields). Mismatch ⇒ transparent passthrough mode (wrapper
proxies a full compile and never transforms) until the schema is updated.
Stretch goal: a regen tool extracting gzipped FileDescriptorProto blobs
from the Go binary's rodata to derive `Schemas` automatically.

### 5. Member raw-ID format `file:line:col` (normMemberID) — FALLBACK

`normMemberID` strips two trailing `:digits` groups. Format change ⇒
normalization becomes a no-op ⇒ rename pairing is lost ⇒ fallback.
Generic form: learn the ID shape from the probe corpus (harvest member
IDs from compiled graphs, detect the trailing-position pattern), or stop
parsing IDs entirely and pair renamed members by canonical structural
context (name + type + value shape), which the evidence-v2 redesign
needs anyway.

### 6. Symbol-token literals: registration prefix, `ERes*`, `Res`, `EResUI` — FALLBACK/COSMETIC

`registrationIDPrefix = "EDITOR_GEN_RESOURCE_REGISTERATION_ID"` is found
by raw text search; volatile detection is name-pattern based
(`ERes` prefix, `name == "Res"`); `EResUI` is special-cased for a HUD
digest in gate_symbol.go (diagnostics only). All are editor-generator
conventions (prior JS REA). Renames degrade to full-compile fallback.
Generic form: derive the generation token from the **parsed** symbol —
the `Res` graph entry's ID string as-is (no literal prefix, no textual
search); keep the volatile name patterns but centralise them as the
single registry of editor conventions, regenerated/verified against the
editor bundle by the gen tooling. Accepted residual coupling, but with
safe failure modes and one place to change.

### 7. Fake compiler fidelity (cmd/fakefc) — SILENT (test-level)

fakefc hardcodes its own ID allocation (logic types ≥100000 + offset,
synthetic single-component symbol). It mimics *observed* behaviour, so
staging tests can stay green while the real compiler drifts.
Generic form: drive fakefc from the same registry/schema tables as the
wrapper (shared internal/gen), and treat the **real-compiler replay
corpus** (probe compiles of synthetic projects + PVZ edits, canonical
comparison) as the compatibility contract run on every compiler change.

### 8. Already-generic parts to keep (do not regress)

- Name-keyed remap/canonical rendering as the correctness core.
- `discover` parsing the editor's real spawn argv (boundary string is
  only a fallback default).
- Centralised constants in config.go (filenames, extensions, timeouts).
- Unknown-field fail-closed gates; compiler-hash in snapshot meta;
  adaptive symbol waits.

## Proposed transformation order

1. **Registry liberation** (§1–§3): snapshot-carried registry, runtime
   selection by paired compiler hash, space classification from harvested
   API tables, UIDSeed/membership replacing 100000. Removes the baked
   BuiltinSymbol SHA entirely; a Studio update then requires a harvest,
   not a code patch.
2. **Self-verification** (§4–§5): compiler-keyed schema registry,
   probe-compile validation with transparent-passthrough fallback,
   ID-format learning from corpus. The wrapper detects model drift
   itself instead of corrupting silently.
3. **Token/pattern hygiene** (§6–§7): parse-based Res token, single
   editor-convention registry, fakefc driven by shared tables, replay
   corpus as the standing compatibility contract.

Net effect: a compiler update changes *data* (registry tables, schema
version, probe results) that tooling refreshes, instead of changing
*code* in a dozen places. The only remaining hand-edits are genuine
protocol changes (new field semantics), which the probe is designed to
surface loudly.