# M2 — Append-interface serving: design doc

Status: **implemented behind `FCC_V2_M2_APPEND=1` (default OFF),
2026-12-12.** Frequency measurement at implementation time: live shadow
logs held 0 `interfaceAppendOnly` occurrences (24 records in the local
serve cache), below this doc's default-enable threshold — so the path
ships env-gated and default-enable still requires the frequency gate
below plus a live trial. A/B on a staged PVZ copy with the genuine
compiler: append named member + M2 on → merge **PASS** wall 15,4s;
same edit + M2 off → fallback full compile wall 65,8s (classification
recorded in both legs). Staging coverage:
`wrapper/mergeappend_staging_test.go` (named append on/off, unnamed
append fail-closed) against the honest fake (`FAKE_APPEND_NAMED`,
`FAKE_LOGIC_TYPES`, `FAKE_SHUFFLE`).

The merge gate falls back to a full compile whenever a graph's
interface set differs from the snapshot (`interfaceSetsEqual` in
`wrapper/graphpair.go`), except append-only growth under the flag.
Instrumentation records the signal either way:
`interfaceAppendOnly` / `interfaceAddedMembers` shadow-detail fields
are emitted on every interface-change fallback (`wrapper/mergeiso.go`,
classification in `interfaceAppendOnly`).

## Problem

Adding a member (variable/function) to an existing graph changes its
interface set, so merge-serve rejects and the editor pays a full compile
(~55–86s on the dev machine) for what is semantically an additive change.
REAs and production data suggest appends are the common interface change
(editors add features by adding members; deletions/renames are rarer and
remain out of scope — see Non-goals).

## Evidence this can work (REA 2026-12-12, `docs/REA-2026-12-12.md` §1)

1. **Member identity is position-based.** When `VarID` is empty the
   compiler synthesizes `file:line:col` (`CompilePropDef2VarDefData`
   @0x83FA00). Appending a member does not renumber existing members;
   inserting above shifts `:line:col` of members below — the wrapper
   already normalizes this away (`normMemberID`, used by `memberSet` and
   by `collectPairs` VarDef/Func pairing keys).
2. **Pre-existing numeric IDs are seed-stable.** IDs present in the seed
   snapshot are read back unchanged; only `>= seedSnapshot` entries are
   append-allocated (`GenPreCompileAssembly` @0x8967A0 filters
   `>= seedSnapshot` and appends in map-iteration order — entry *order*
   varies, ID *values* of pre-existing entries do not).
3. **Map iteration only reorders.** Three map-iteration sites in
   `GenPreCompileAssembly` reference no counter and call no
   `GenCustomUID`: values are stable, `.fccb` entry order is not. All
   cross-generation comparisons must stay canonical, never raw bytes
   (already the house rule).

Conclusion from REA: append serving is feasible because identity is
positional + old IDs are seed-stable — *not* because the compiler hashes
paths into numbers (it does not; numeric IDs are counter + seed-map).

## Proposed serving path (when enabled)

Gate change in `mergeFromIso`'s paired-walk phase: replace the binary
`interfaceSetsEqual` rejection with three-way classification:

1. **Equal** — today's path, unchanged.
2. **Append-only** (`interfaceAppendOnly(prev, iso) == true`): proceed
   through the existing pair/transform machinery with the additions below.
3. **Anything else** (deletion, rename, retype, graph ID/name change):
   fallback, unchanged. Deletions/renames are explicitly *not* enabled
   by this design (REA condition 4: they need a reference index).

Append-specific rules:

- **Existing members**: paired by normalized key exactly as today
  (`collectPairs`); per-space pair gates unchanged (stable registries
  identity-only; custom IDs ≥100000 by resolved name / both-unnamed
  positional evidence, per the `rtype` rule extended in P1).
- **Appended members' string IDs**: normalized keys are generation-stable
  by construction, so the iso string ID carries into prev space verbatim.
- **Appended members' type IDs**: must be **name-resolvable** in prev
  space (REA condition 1). Seed via prev TypeByID-by-name (the
  `addedTypeSeeds` pattern from P1b): named → map by name (ambiguous
  name index → fallback); unnamed → do not guess a prev number
  (transform reports unmapped → fallback). This deliberately excludes
  brand-new unnamed custom types on appended members from M2 serving.
- **Field-17 replication IDs inside appended members** (`prop`/`event`
  spaces): resolve by name through the iso/prev indexes, mirroring the
  `rtype` seeding; unresolved → unmapped → fallback.
- **Next-free bookkeeping** (REA condition 2): after a successful
  append-merge, the stored snapshot must record the allocation watermark
  so consecutive appends cannot collide. Design: persist `uidNext` in
  snapshot meta at store time (max custom ID handed out in prev space,
  including appends); the next append-merge allocates from
  `max(uidNext, prevTypeByID max) + 1` and updates it. Until this lands,
  each append-serve is a one-shot that still stores a fresh snapshot —
  consecutive appends then pair against the *new* snapshot, which is
  safe but must be verified by test (see Test plan).
- **Oracle**: extend the existing canonical checks — transformed graph's
  pre-existing members must canon-equal prev's (today's implicit
  invariant via pair gates), and appended members must canon-equal
  between transformed-prev-space rendering and iso rendering translated
  through the pair correspondence (same pattern as the parallel-iso
  oracle step in `wrapper/paralleliso.go`, `canonGraphStrTr`).

## Non-goals

- Deletions and renames (even rename-detected-as-delete+append).
- Appended members whose types are new unnamed custom types.
- Changing compiler ID allocation or the snapshot format beyond the
  `uidNext` meta field.
- Enabling by default: rollout is env-gated (`FCC_V2_M2_APPEND=1`)
  behind a live trial, mirroring the v2.0.0 serve rollout.

## Decision gate (frequency)

Instrumentation has recorded `interfaceAppendOnly` since 2026-12-12. Do
not implement until shadow logs over a representative window (suggest:
≥2 weeks of daily PVZ builds) show append-caused full compiles are a
material share — working threshold: ≥5% of full-compile fallbacks or
≥3/week, whichever is larger. A one-off count from a single session is
not sufficient (the 2026-12-12 signal was 0 observed cases).

## Test plan (when implementing)

1. **Fake-compiler**: scenario emitting an appended member between
   generations (new VarDef/Func with normalized-key identity, named type
   resolvable in prev, plus an unnamed-new-type variant that must fall
   back). Staging must show: append-named → PASS via merge; append-unnamed
   → fallback full compile with correct output.
2. **Unit**: `interfaceAppendOnly` classification matrix (equal / append /
   delete / rename / retype / ID-or-name change) — partially exists via
   `graphpair_test.go`; extend for the serving branch decisions.
3. **Consecutive appends**: two sequential append-merges against the
   evolving snapshot (exercises `uidNext`).
4. **A/B on PVZ copy** with the real compiler (crafttool spawn staging):
   append a member to a real graph, merge must PASS and HUD-equivalent
   output must canon-equal a full compile.
5. **Live trial**: install serve build with `FCC_V2_M2_APPEND=1` on the
   dev machine, run daily builds ≥1 week, watch shadow detail for
   `interfaceAppendOnly` served vs fallback reasons; rollback = env off.

## Open questions

- Stored-`VarID` branch (non-empty VarID synthesis path) was not pinned
  by REA — needs one real output sample to confirm identity formation
  before relying on it for appended members with explicit IDs.
- Whether `uidNext` belongs in snapshot meta vs recomputed from
  TypeByID max at merge time (recompute is simpler; meta is cheaper).
  Decide during implementation; either must be collision-free against
  unnamed prev IDs, which TypeByID does not list — meta watermark is
  the conservative choice.
- Interaction with parallel-iso partitioning: appended-interface graphs
  are dependencies of their closure; shard planning must treat an
  append-changed graph like any changed graph (no special casing
  expected, verify in staging).
