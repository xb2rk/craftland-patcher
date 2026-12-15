# rea-compiler-id-determinism — gốc rễ ID/incremental/parallel trong fccompile_external.real.exe (2026-12-15)

## TL;DR verdicts

1. **Cross-file NEW IDs are nondeterministic across processes.** `_TopologicalSort`
   (CompileSchedule.go:88) seeds Kahn's zero-indegree queue by ranging the
   `fccLibDAG` **map** (with `runtime_fastrand` map-iterator randomisation) and
   never sorts. Per-file parse order therefore permutes across runs whenever
   topological ties exist; `GenCustomUID` (FCBaseCompiler.go:72, `++counter`)
   then allocates type/event/prop/func-type IDs in that permuted order.
   Within-file allocation order is stable (blocks permute, interiors don't).
2. **Empirically confirmed on PVZ (two identical full compiles):** type IDs
   differ for 101/101 names, event IDs 131/131, qualified prop IDs 14/14;
   builtin **sigtype IDs are identical in 307/307 graphs**; raw graph blobs
   differ in 232/307 (map-order slice emission + permuted embedded IDs).
3. **No incremental mode and no app-level parallelism in the compiler.**
   `main` chain is sequential (Preprocessing → PreCompiler → Compiler), each
   phase re-parses and re-sorts; 0 hits for `incremental`/`up-to-date`/
   `UpToDate` in the Ghidra-defined string/procedure inventories. Prior
   exhaustive scans (same SHA-256) found 0 app callers of `runtime.newproc`.
   Incremental serving and parallel iso-compiles exist only in the wrapper.
4. **Editor-owned IDs are the stable skeleton.** Component/prop/event/enum IDs
   in EditorGenSymbol are persisted `IntValue`s read verbatim by the editor
   generator and by the compiler (`LoadFCCSymbol`); the compiler allocates
   only IDs ≥ UIDSeed. Partial props on builtin components (e.g.
   UIWidgetButton.Arg0=100006, Collider.Arg0=100009 in PVZ) are editor-owned
   and stable across regenerations unless the settings asset is rewritten.
   The volatile per-generation part is only ERes/EResKey/Res (editor
   `Math.random`), already covered by regid-permutation.md.

## Artifacts and methods

- Compiler: `fccompile_external.real.exe`, 11,980,288 bytes,
  SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`,
  Go 1.21.13 (`inspect_go_binary`, ev_4268a6d9…/parent ev_d6665756…).
  Same hash as regid-permutation.md / rea-parallel-safety.md, so their
  evidence carries over; the items marked NEW below close caveats those
  audits left open.
- REA/Ghidra 12.2: `open_binary` (startup deadline raised 330000 → 1800000 ms
  via `update_analysis_settings` after a first `provider_timeout`),
  `binary_overview` (ev_7c0a31bc…, 24,372 procedures, image base 0x400000),
  `procedure_pseudo_code` / `procedure_assembly` / callers / callees /
  inventory searches listed per finding.
- Runtime probe (temporary Go test, removed after use): stage PVZ once
  (Assets `.fcc/.fcg/.fcgt/.meta` + Libraries + editorGen + fcconfig, same
  staging rules as `compileProjectCopy`), run the real compiler twice with
  identical argv (`-o compiled` renamed aside between runs), compare
  name→ID maps (`genMaps`, `propNameIndex`, `eventIndexByID`) and per-graph
  FuncCaller `(name, sigtype)` multisets between outputs A and B.

## 1. NEW — `_TopologicalSort` tie-breaking is map-random (closes rea-parallel-safety §2.1 caveat)

`(*CompileSchedule)._TopologicalSort` @0x83AC40, CompileSchedule.go:88,
REA ev_804f1477… (pseudocode read in full):

- Builds indegrees by ranging `self->fccLibDAG` (`map[string][]string`):
  `for node, deps := range dag { for dep := range deps { indeg[dep]++ } }`
  via `runtime_mapiterinit/mapiternext` ×2, with one `runtime_fastrand`
  call feeding the iterator randomisation.
- Seeds the zero-indegree queue by a **second map range** over
  `fccLibDAG` keys — no `sort.*` call exists anywhere in `_TopologicalSort`
  (callees are mapassign/mapaccess/growslice/newobject/typedslicecopy/
  Fatalalln only). Queue order for tied roots is Go map iteration order,
  randomised per process.
- Kahn loop pops a queued node, appends it to the result, decrements
  indegrees along that node's adjacency slice (slice order itself is
  deterministic), and appends newly-zero nodes to the queue. Every later
  tie still ultimately derives from the randomised seed order.
- `PushFile2Schedule` @0x83A420 (CompileSchedule.go:39) appends
  `dag[file] = append(dag[file], other)` via `mapassign` — discovery order
  (`filepath.Walk`, lexical) survives only inside each adjacency slice;
  the node/key set is a map, so walk order cannot stabilise ties.
- Callers (REA `procedure_callers`, ev_e59002a1…): `main.Preprocessing`
  @0x8958E0, `main.PreCompiler` @0x896100, `main.Compiler` @0x898B20
  (plus @0x85F8E0). The schedule runs once per phase.

Consequence: file processing order is a valid topological order but not a
deterministic one. Any ID whose allocation happens inside per-file
ANTLR listener callbacks inherits this permutation **across files**.

## 2. NEW — allocator chain for the ID spaces the wrapper remaps

- `LoadSymbolFile` @0x837460 (CompileHelper.go:16), REA ev_885912c7…:
  `NameSpace.UIDSeed` (float64) → counter global `0xF054C8`, clamped to
  floor `0xF054C0`, snapshot `0xF054D0 = counter`. Read-only w.r.t. the
  symbol file (re-verified; cf. regid-permutation.md §2.1).
- `(*FCBaseCompiler).GenCustomUID` @0x85CAE0 (FCBaseCompiler.go:72):
  `DAT_00f054c8++; return DAT_00f054c8` (fresh pseudocode this session).
- `(*FCCompiler).EnterDefineFuncPointType` @0x862120: assembly shows the
  same global load/inc/store triplet at 0x86230A–0x862314
  (REA ev_5b8a1721…) — func-point (sigtype) IDs are allocated in listener
  encounter order, from the same counter, no map iteration in the body.
- Editor-owned IDs (< seed snapshot) are registered verbatim by
  `LoadFCCSymbol` @0x823E00 and emitted by `GenPreCompileAssembly`
  @0x8967A0 when `id >= seedSnapshot` splits compiler-generated from
  editor-owned (regid-permutation.md §2.3–2.4, unchanged binary).

So the wrapper's ID spaces split into two regimes:

| Space | Origin | Stable across identical-input runs? |
|---|---|---|
| Type / event / custom-prop IDs defined in project `.fcc` | `GenCustomUID` during scheduled per-file parse | **No** — cross-file blocks permute (§1, §3) |
| Builtin sigtype IDs (FuncCaller Type) | builtin-lib preprocessing, fixed file set/order, before project schedule | Yes in practice (§3: 307/307 graphs) — but still only equal when seed + builtin set are equal |
| Component/prop/event/enum IDs from EditorGenSymbol (incl. partial props ≥100000) | editor-persisted `IntValue`s, read verbatim | Yes, per symbol generation; ERes/EResKey/Res randomised per editor generation (editor side) |

## 3. NEW — runtime determinism probe (PVZ, 2× identical full compile)

Same staged tree, same argv, back-to-back runs (~50 s each). Results:

- Types: **101/101 names have different IDs** (e.g. `AccessKey` A=100772
  B=100654). Differences are block shifts (whole files' definitions move
  together), interiors intact.
- Events: **131/131 differ** (consistent +15-style block offsets).
- Qualified props (`propNameIndex`): **14/14 differ** (`ZombieStateComp.*`
  block A=100950..100963 vs B=100709..100722).
- Sigtypes: per-graph `(caller name, Type ID)` multisets identical for
  **307/307 graphs** (`Invoke Arithmetic` sigtype is in the builtin-stable
  regime, §2).
- Raw unwrapped graph bytes: 75 identical, **232 differ** — slice emission
  order from map ranges (`GenPreCompileAssembly`,
  `CompileFCGFileInfo2GraphData`, rea-parallel-safety §2.2) plus embedded
  permuted type/event/prop IDs.

This is the runtime counterpart of §1: even full-vs-full across processes
needs name-keyed remapping for type/event/prop spaces. Raw-ID or raw-byte
equality across compilations is never a valid gate.

## 4. Incremental / parallelism inside the compiler: none (re-verified bounds)

- `search_strings`/`search_procedures` (Ghidra-defined inventories,
  30,572 strings / 24,372 procedures): `incremental` 0/0,
  `up-to-date` 0, `UpToDate` 0 (ev_c3da3cec…, ev_9896f981…,
  ev_56289c4d…, ev_3fdd687d…). Bounded negative: covers defined
  strings/procedures, not every byte pattern.
- `main.main` chain (prior REA + pclntab scans on this hash): sequential
  `InitCompilerArgs → CheckOutputEnv → LoadSymbolFile → Preprocessing →
  PreCompiler/Compiler → os.Exit`; 0 app callers of `runtime.newproc`;
  no `sync.WaitGroup/Mutex` in app logic. Three parse passes per `.fcg`
  (Preprocessing/PreCompiler/Compiler) and three `_TopologicalSort` runs.
- Hidden flags (prior doc, re-verified by usage strings): `-ver -agent
  -elog -session -c -k -m -beta` — none is a cache/incremental/parallel
  control. `GOMAXPROCS/GOGC` only affect GC workers.

Implication: wrapper-side incremental (iso merge) and parallel-shard
processes are the *only* incremental/parallel mechanisms in the system.
Their correctness ceiling is set by §1–§2: compiler processes are
independent and deterministic **per file**, but their ID assignment is
schedule-permuted **across files** and slice-order-perturbed on emission.
Parallel iso-compiles must keep per-process cwd/output roots separate
(`ExportMessage2File` Stat→Remove→WriteFile; `writeCompileEvent` appends
to `Temp/UGCLanguage/compileEvents/<date>.jsonl` under cwd), gate on
canonical name-space content (never byte hashes), and expect no sublinear
win when closures are small — each shard re-pays the 3-pass parse of its
closure (measured on PVZ: 2 workers ≈9.0 s vs sequential ≈3.0 s median).

## 5. What this means for the wrapper bugs (R1.10 context)

- **Positional paired-walk evidence is unsound by construction.** The
  compiler itself offers no cross-compilation positional stability:
  occurrence index in iso vs prev graphs corresponds only through the
  *source structure of the same file*, and any edit that inserts a new
  expression (slotIndex → slotIndex+1) breaks index correspondence at
  the edit site. Evidence must be name/structural (same caller name +
  canonically equal operands), with mismatch = no evidence (fail-closed
  to fallback), never positional inheritance. The `acd4bd0` guard removal
  in `walkFunc` is the right direction; the remaining positional sites
  (`pairSubs` name-group index, `walkVV` list/map index,
  `pairField17IDs` index, rule-group index) should be audited under the
  same principle: identical canonical subtrees may witness, shifted
  indices must not.
- **`addPair` must record identities.** Identity pairs are currently
  dropped from `pairs`, which made a single polluted non-identity pair
  the sole entry for a sigtype and silently rewrote every occurrence.
  Recording identity evidence (as the `evidence` map already does) and
  treating `iso → {identity, other}` as a conflict closes this class.
- **PropID-only validation cannot see sigtype/type-space corruption.**
  `validateReplication` checks membership of field-17 prop IDs in the
  manifest `allowed` set; it says nothing about sigtype/type/event
  spaces. The full-compile canonical-graph comparison is the correct
  oracle and should remain the gate for logic edits.
- **Partial props:** identity-only proof (`stablePartial`) matches the
  binary facts — editor-owned IDs are persisted and read verbatim, so
  (owner, name, ID) equality across the two staged symbol copies is the
  expected case; ID drift would mean the settings asset changed, in
  which case fallback is correct and a manifest-only remap would still
  need graph-operand rewriting to be sound. Keying by bare prop name
  (`Arg0`) is unsound; keying by (component name, prop name) with the
  owner ID checked against the builtin table is the sound form.
- **Generation pairing remains as in regid-permutation.md §5:** serve
  only with the preserved symbol copy whose volatile token (ERes/EResKey
  name→ID pairs + Res graph ID) matches the compile that produced the
  blobs; never pair snapshot blobs with the live Temp symbol.

## 6. Limitations

- Static findings are Ghidra 12.2 decompilation of a Go 1.21.13 binary
  (pseudocode, not source); symbol-derived names/lines are from pclntab.
- §4 negatives are bounded to Ghidra-defined inventories plus the prior
  exhaustive E8/pclntab scans on the identical SHA-256.
- §3 is one project (PVZ), two runs, one machine. It proves permutation
  *can* happen at scale (101/101 types) but does not measure its
  frequency on smaller projects; within-file stability is inferred from
  block structure of the diffs, not from a second project.
- The queue pop discipline inside `_TopologicalSort` (LIFO vs FIFO) was
  not fully resolved from decompiler output; it does not affect the
  conclusion, since the seed set order is already map-randomised.
- No editor-side runs were performed; editor ID persistence claims rest
  on regid-permutation.md's static JS analysis of the same Studio build
  family (stock asar hash recorded there).

## Evidence reference (this session)

- §1: `procedure_pseudo_code 0x83AC40` ev_804f1477…;
  `procedure_callers 0x83AC40` ev_e59002a1… (Preprocessing @0x8958E0,
  PreCompiler @0x896100, Compiler @0x898B20).
- §2: `procedure_pseudo_code 0x837460` ev_885912c7…;
  `procedure_assembly 0x862120` ev_5b8a1721… (counter inc @0x86230A);
  `GenCustomUID` @0x85CAE0, `PushFile2Schedule` @0x83A420 pseudocode.
- §4: inventory searches ev_c3da3cec…, ev_9896f981…, ev_56289c4d…,
  ev_3fdd687d…; `binary_overview` ev_7c0a31bc….
- §3: runtime probe output quoted in-session (temporary test, removed;
  method reproduced from `compileProjectCopy` staging in
  `internal/wrapper/pvz_parity_test.go`).