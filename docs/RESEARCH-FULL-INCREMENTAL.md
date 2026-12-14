# Full incremental serving (delete / rename / refactor): research & plan

Status: **implemented behind `FCC_V2_FULL_INCREMENTAL=1` (default OFF),
2026-12-13.** This doc records the evidence and the serving design;
M2 append-only serving is the subset documented in `M2-DESIGN.md`.

## Question

Merge-serve historically covered logic-only edits. Interface edits —
append (M2, done), **delete**, **rename**, and refactors composed of
them — fell back to full compile (~60–85s). Can all edit kinds serve
incrementally without risking silently inconsistent output?

## Evidence gathered

### Empirical (real compiler, differential probes)

Member identity in compiled blobs is position-based
(`Assets/<path>.fcg:<line>:<col>` strings; wrapper normalizes with
`normMemberID`). Probe series (2026-12-12/13, scripts in session
transcripts):

- **Delete middle member**: surviving members keep normalized identity;
  only line:col of members below drift (normalization absorbs it).
- **Delete trailing func**: all remaining IDs byte-identical.
- **Rename member**: declaration IDs identical; expression reference
  columns shift only by name length. Name is a separate field.
- **Append member**: existing IDs unchanged; new member at its position.
- **Cross-graph references embed the defining member's position ID**:
  `Client_ZombieVisual`'s compiled blob contains
  `Assets/Scripts/Data/Client_SpecialZombieData.fcg:75:7` for
  `GetEffectKey`, and also the name string. So a reverse index over
  prev blobs (member raw ID -> referencing graphs) is buildable from
  compiled output alone — no source analysis needed.

### REA (Ghidra 12.1.4, fccompile_external.real.exe a5d003dd…)

- `(*FCCompiler).GenCustomUID` @0x881b80 and
  `(*FCPrecompiler).GenCustomUID` @0x890040 are both a bare global
  bump counter (`DAT_00f054c8++; return DAT_00f054c8`). No reuse, no
  hashing: deleted numbers are never reallocated within a process;
  new allocations continue from the seeded snapshot counter. This
  matches the earlier REA finding (seedSnapshot filter in
  `GenPreCompileAssembly` @0x8967A0).
- Consequence: numeric type-ID drift across generations is real but
  positional pairing (collectPairs) + name resolution already governs
  it via the per-space pair gates; no allocator change is needed or
  possible from the wrapper side.

## Design as implemented

Classification (`computeInterfaceDelta` in `wrapper/graphpair.go`):
appended / deleted / renamed member sets from normalized keys and raw
position IDs.

Serving rules (all behind `FCC_V2_FULL_INCREMENTAL=1`, which implies
M2 append serving):

1. **Append-only** — M2 path (unchanged).
2. **Delete** — allowed iff the reverse reference index over prev
   blobs shows no referrer outside the changed set. Same-graph
   dangling references are caught by the isolated compile itself.
3. **Rename** — pairing extension in `collectPairs` (unique raw-ID
   match), same reference gate applied conservatively to the old
   raw ID (references embed position IDs, so referrers would keep
   working — the gate still blocks renames with external referrers
   until a build proves otherwise; fallback is a correct full compile).
4. **Mixed delta** (append+delete+rename in one edit) — all gates
   compose; appended members seed by name as in M2.

Oracles: existing per-space pair gates + post-transform canonical
preservation check (`canonPrevMembersPreserved`) with the prev canon
adjusted for the delta (deleted lines dropped, renamed keys
rewritten) via `canonAdjustForDelta`.

Explicitly still fallback (fail-closed): retypes of existing members
(pair-gate name mismatches), contract changes, added/deleted files,
graphs with unknown blob fields, members whose types are unnamed
custom types introduced by the edit, and any dangling reference.

## Verification performed

- Unit: `computeInterfaceDelta` classification matrix;
  `collectMemberRefs` + `danglingDeltaRefs` with fabricated blobs;
  `canonAdjustForDelta`.
- Staging (fake compiler, `FAKE_APPEND_NAMED` / `FAKE_RENAME_APPEND`):
  delete on/off, rename on/off, append on/off, unnamed-append
  fail-closed — all PASS with correct served output in fallback legs.
- Real-compiler A/B on staged PVZ copy: see commit history for the
  recorded verdicts/timings (delete unreferenced member → merge PASS;
  rename widely-referenced member → reference-gate fallback with
  correct full-compile output).

## Follow-up probes (2026-12-13, staged PVZ copy, genuine compiler)

- **Rename with external referrers — gate loosened.** Renaming
  `GetEffectKey` (called from `Client_ZombieVisual`) and recompiling
  both sides changed the referrer blob by exactly one string
  (`Invoke GetEffectKey` -> `Invoke GetEffectKeyProbe`); the embedded
  position ID `...fcg:75:7` was identical. References are
  ID-addressed with the name carried alongside. The reference gate
  therefore no longer blocks renames; external referrer count is
  recorded (`renameExternalRefs`) for live-trial confirmation.
  Deleting the definition alone still fails the full compile at the
  dangling call site, as expected.
- **Retype (int -> string field)** — initially documented fallback
  (`fallback-pair-unstable`, `vartype iso 5 -> prev 3`); **now
  served** for VarDef members: builtin scalar IDs (bool=2, int=3,
  float=4, string=5 — measured from real blobs and cross-checked
  against the shipped `BuiltinSymbol.json`, now generated in full
  into `wrapper/builtin_types.go`) resolve names that `TypeByID`
  lacks, the pair gate exempts classified retype pairs, and the
  flat map reseeds the iso type ID to the prev-space ID of the new
  type name. Real-compiler A/B: retype string->int merge **PASS**
  14.2s; int->Vector3 (builtin table) PASS. Function-signature
  retypes (sigtype/rtype/defparam) serve the same way (see
  follow-up probes).
- **Big refactor in one spawn** (rename own field + append new
  function + logic edit): merge **PASS** 14.3s.
- **Added graph** (new file importing and calling an existing graph):
  merge falls back `fallback-unmapped` (`rtype 100943`) because iso
  compilations allocate a custom UID for the new function's string
  return type instead of builtin 5. Manual subset replication with
  the live editorGen gives rtype=5, so the allocator divergence is
  specific to wrapper iso staging (stub slicing / snapshot egen
  symbol lacking builtin registrations); Temp fcconfig staging and
  live-egen preference were added and retested — the full-iso
  retry allocates the same unnamed ID, so the fallback stands.
  Output correct via full compile; safe direction, documented
  limitation with zero observed live frequency.
- **Function-signature retypes**: return-type and parameter-type
  changes (named/builtin on both sides) serve like VarDef retypes
  (pair-gate exemption per space, flat reseeding by name,
  canon type-segment rewrite, reference gate on the function).
  Real-compiler A/B: return int->string PASS, param int->string
  PASS. Builtin type names now come from a generated table
  (`wrapper/internal/wrapper/builtin_types.go`, generated by
  `crafttool gen builtin-types` from the shipped
  `BuiltinSymbol.json` — byte-identical in editor and VS Code
  extension installs; empirically cross-checked against measured
  VarDef.TypeID values, e.g. Vector3=6, LocString=149, entity=240).
- **Non-code asset touch** (.prefab byte change): fingerprint key
  unchanged -> HIT. The fingerprint covers compiler inputs only;
  prefabs/assets are read live by the editor/runtime, so serving
  the script snapshot remains correct.
- **Rename combined with line drift above the member**: raw
  position ID changes; classified by unique-candidate matching
  (one deleted + one appended with the same named type in the same
  graph/field) and reference-gated on the PREV raw ID like a
  deletion. Real-compiler A/B (rename + insert pad field above):
  merge **PASS** 13.9s. Ambiguous candidates stay delete+append
  and hit the reference gate, fail-closed.

## Live frequency check (2026-12-13, 41 shadow records)

Live serve cache at decision time: HIT 21, delegate-direct 12,
full-nostore 5, gate-blocked 2 (both the pre-fix `merge:reggate`
trial edits), baseline-stored 1. Zero `interfaceAppendOnly`, zero
pair-unstable (retype), zero unmapped (added-graph) records.
Sample is small and HIT-dominated, but there is currently **no
observed live demand** for retype serving or added-graph stub
seeding. Both stay documented fail-closed fallbacks until shadow
data shows otherwise — implementing them speculatively would add
risk to the transform path for unmeasured benefit. Revisit when
`stubPairMismatch` (retype) or added-graph `fallback-unmapped`
records accumulate in live logs.

## Remaining before default-enable

1. Live-editor trial (rename/delete edits in daily use) — shadow
   detail fields: `danglingRef`, `fullIncrementalRefsChecked`,
   `renameExternalRefs`.
2. Frequency data for delete/rename fallbacks (same instrumentation
   pattern as M2).
3. Added-graph seeding by name in the stub iso TypeMap — documented
   fallback above; revisit only with blob-level evidence and
   observed frequency (see check above). (VarDef and function-
   signature retypes now serve; see follow-up probes.)
