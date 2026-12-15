# fcwrap — compiler cache wrapper v2

The v2 reimplementation of the `fccompile` cache wrapper, structured per
`docs/history/audits/v2-wrapper-design.md`, lives in `internal/wrapper`
with its entry point in `cmd/fcwrap`. The flow is discover → indexed
fingerprint → per-project lock → HIT gate pipeline → HIT serve /
merge-serve (stub or isolated compile + paired transform into prev
space) / full-compile+store → shadow logs. Parallel iso-compile for
disjoint changed-graph sets is ported behind an opt-in env flag
(below); the content-addressed blob store is **not ported yet** (see
"Intentionally not implemented"). v1 source is frozen at
git tag `v1.0.22` on GitHub and is only used for
rollback (see git tag `v1.0.22`); this module is the one `go run ./cmd/crafttool build` builds and
stamps with `-X main.wrapperVersion=<VERSION>`.

## Modes (`FCC_WRAPPER_V2`)

| Value                               | Behaviour                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| unset / anything else (**default**) | Safe off: `delegateDirect` to the real compiler for every invocation. Writes nothing. Exit code is the real compiler's.                                                                                                                                                                                                                                                                                                                                                                                                  |
| `shadow`                            | Computes fingerprint + lock + HIT gates, appends one decision line to `<cacheRoot>/shadow-v2.jsonl` (verdict it _would_ take, gate trace, `hashMs`/`lockMs`/`gateMs`/`serveMs`), then always `delegateDirect`. Never serves, never stores; canonical decisions write no `shadow-log.jsonl` (delegate-shaped spawns excepted, see below).                                                                                                                                                                                 |
| `serve`                             | Executes the v2 decision: HIT serve when all HIT gates pass, else merge-serve (prev-space incremental merge; stub-isolated compile first, full isolated compile as fallback) with store-on-success, else full compile (captured) + atomic snapshot store — but only when the symbol is good after the post-compile 2s recheck (1.0.20); still bad means no store, `full-nostore`/`bad-symbol`. Writes both `shadow-v2.jsonl` (decision) and `shadow-log.jsonl` (v1-shaped verdict trail, incl. v1 merge detail records). |

Delegate-shaped argument lists (`-h`, `-ver`, `-agent`, `-session`,
`-elog`, missing flag values, unknown flags, positionals, missing
`-i/-o/-e/-s`) delegate directly in **every** mode. In `shadow` mode
they emit a `delegate-direct` record (joined args truncated to 240
bytes, v1 convention) to both `shadow-v2.jsonl` and, v1-shaped,
`shadow-log.jsonl`; in `serve`/off mode they write no record (a
known gap vs v1, which logs delegate-direct in all modes). A missing real compiler
(`fccompile_external.real.exe`, fallback `fccompile.exe`, beside the
wrapper exe) prints an error and exits `3` before anything else, as
in v1.

## Architecture: v1 → v2 mapping

Thin `cmd/fcwrap` main (forwards ldflags-stamped version/mode) +
one `internal/wrapper` package, one file per module (design doc
§1.1: splitting subpackages would force exporting nearly everything
for no gain). `Run()`/`runCanonical()` orchestrate in phases:
discover → fingerprint → lock → gates → serve (HIT/merge) → full
compile+store → observe.

| v2 file                    | Owns                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Ported from (v1)                                                                                                                                                                                        |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `discover.go`              | Args parsing with the delegate/value/bool flag behaviour as a **data table** (`flagSpecs`); single real-exe resolver; cache-root resolution (`FCC_CACHE_DIR` abs → `UserCacheDir/craftland-fccompile-cache` → `<exeDir>/.fc-cache`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | `run()` arg parsing + `realExePath` (serve.go) — the two resolvers are merged into `resolveRealExe`                                                                                                     |
| `fingerprint.go`           | Pure hashing: `hashFileHex`, `compilerHashOf` (in-process cache), `computeKey`, `egenFingerprint` (`.fcc` only), registration suffix/pair, `normalizeSymbolBytes`, `symbolFingerprintParts` (REA two-part stable hash + generation token), `regFingerprint` (registrable path-set + stable hash), `remapIDInBytes`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | main.go for the byte-for-byte parts; `symbolFingerprintParts` and the `regFingerprint` symbol line are a deliberate v2 divergence (see Symbol fingerprint below); `computeKey` stays byte-identical     |
| `fpindex.go`               | Incremental index `<cacheRoot>/fpindex/<sha256(cwd)[:8]>.json`: rel → `{size, mtimeNs, sha256}` + checksum; stat-walk → index hits reused, misses hashed by a worker pool (`min(8, NumCPU)`); missing/corrupt/version/cwd/checksum mismatch discards the whole index and full-rehashes; atomic tmp+rename save                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | **New.** Replaces v1's re-hash-everything `fileHashes` (kept here too, parallel, same map output)                                                                                                       |
| `gates.go`                 | HIT pipeline as ordered data (`hitGateDefs`) returning `[]GateResult{Name, Pass, Reason}`; stops at first failure (v1 switch semantics). Implements `compilerHash`, HIT `reggate` (REA two-part: path-set + stable hash via `RegHash`, plus generation token vs `Meta.GenerationToken` -- exact match, or a token-only mismatch that is restore-eligible via the preserved snapshot copy, see Symbol fingerprint below), merge `regInputOK` (strict form: exact live-token match required, since merge compiles against the live generation), `symbolBad`, `egenFingerprint` (a restore-eligible token mismatch passes provisionally: the whole-dir restore replaces the `.fcc` stream too), `snapSymbolServeOK` (1.0.20: no allowance -- a bad snapshot always blocks HIT with `hit:symbol-bad-snapshot`), `waitGoodSymbol`, manifest load. Memoizes reg/egen fingerprints, live+snapshot symbol parts + remap pair once per spawn | main.go HIT switch + `compilerHashGateOK`/`regInputOK`/`snapSymbolServeOK` helpers (reg predicate is the REA two-part form, not v1)                                                                     |
| `lock.go`                  | Per-project lock `<cacheRoot>/locks/<sha256(cwd)[:8]>.lock`, `O_EXCL` create, stale reclaim after 60s, 240s wait, **heartbeat goroutine** touches mtime every `lockHeartbeatInterval` while held (live holders are never reclaimed)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | main.go `acquireCacheLock` (v1 heartbeat ported; Release is idempotent — v2-only guard)                                                                                                                 |
| `store.go`                 | Snapshot store, v1 layout (`compiled/`, `editorGen/`, `meta.json` incl. `SymbolBad`, `GenerationToken`, `hashes.json`, `stdout.bin`/`stderr.bin`, optional `contracts-normalized.json`); atomic commit via unique stage dir → park old → rename → drop old, one 500ms retry; **scoped prune** after commit keeps the newest `snapshotPruneKeepPerCwd` (3) snapshots per project and drops only this key's own stage/old leftovers                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | main.go `storeSnapshot` — stage name is now unique per process (v1's fixed `.stage`); prune is scoped per project (v1's global prune could delete another project's in-flight stage — design §0.9/§5.4) |
| `serve.go`                 | HIT execution only: when needed, restore the snapshot's preserved editorGen over the live one BEFORE serving (token-mismatch restore and/or equal-length suffix remap; remap then operates on the preserved copy), clear+copy compiled out, byte-remap registration IDs in the output, verify manifest, replay captured stdout/stderr; v1 reasons `hit:egen-restore` / `hit:copy-failed` / `hit:copy-manifest-load`, plus v2-only `hit:regtoken-restore-failed` (and reuse of `hit:reggate` for a non-restorable token mismatch on direct serve calls)                                                                                                                                                                                                                                                                                                                                                                              | main.go HIT tail + `remapIDInDir`                                                                                                                                                                       |
| `merge.go`                 | Merge-serve orchestration (design §1.1 mergeiso role): `tryMergeServe` pre-gates P1–P10, stub attempt, isolated compile, `mergeFromIso` post-gates + manifest rewrite, `mergeEligibility` (M1–M5), contract-norm/diff helpers; v1 verdicts and detail fields verbatim                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | serve.go `tryMergeServe`/`mergeFromIso` + main.go contract/diff helpers (real-exe path threaded explicitly, design §1.3)                                                                                |
| `mergeiso.go`              | `tryMergeServe` orchestration split into phases (`mergePreGates`, contract-reuse, `tryEarlyServeAttempts`, `runIsolatedCompile`) and `mergeFromIso` split into phases (`collectChangedPairs`, `checkFullIncrementalRefGate`, `validatePairSpaces`, `buildFlatMaps`, `seedAppendSpaces`, `transformAndWriteGraphs`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | serve.go `tryMergeServe`/`mergeFromIso` (split mechanically; bodies behavior-preserving)                                                                                                                |
| `stage.go`                 | Stub generation (`makeStubGen`, `trimStubImports`) + `stageAndCompileStub`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | stubgen.go + stubshadow.go                                                                                                                                                                              |
| `manifestphase.go`         | Manifest-rewrite phase of `mergeFromIso` (`manifestPhaseCtx.run`) + `appendedDependencies` + resource-key IDs                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | mergeFromIso manifest section (extracted mechanically)                                                                                                                                                  |
| `graphpair.go`             | Paired-walk ID mapping (`collectPairs`), interface-set equality + append-only classification (`interfaceAppendOnly`, shadow-detail observability for future M2)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | merge.go verbatim                                                                                                                                                                                       |
| `graphpair_transform.go`   | Iso→prev graph transform (`transformGraph`, `flatMaps`) — mechanical split from graphpair.go                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | merge.go verbatim                                                                                                                                                                                       |
| `stage_parse.go`           | Pure FCG text parsers for stub generation (comment stripping, signature parsing, safe-witness, enum scan) — mechanical split from stage.go                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | stubgen.go verbatim                                                                                                                                                                                     |
| `paralleliso_plan.go`      | Shard partitioning (`buildIsoShardPlans`) + canonical manifest oracle helpers — mechanical split from paralleliso.go                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | **New**                                                                                                                                                                                                 |
| `stubserve.go`             | Stub-sliced isolated compile: `makeStubGen`, canonical-form comparators, `stageAndCompileStub`, `tryStubServeAttempt`, `runStubShadow` probe                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | stubgen.go + stubshadow.go                                                                                                                                                                              |
| `paralleliso.go`           | Opt-in parallel isolated compiles for disjoint changed-graph sets (design §4 / research §3.4 M4): connected-component partitioning over transitive `ScriptDepend` reachability, bounded concurrent shard compiles (stub-sliced or full), per-shard `mergeFromIso` gates, prev-space union of blobs + manifest entries, canonical oracle with sequential fallback (see "Parallel isolated compile" below)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | **New.** Reuses `stageAndCompileStub` (stage.go), `mergeFromIso` (mergeiso.go), `closureBFS` (manifest.go) and `canonGraphStr` (canon.go) unchanged in behaviour                                        |
| `message.go` / `schemas.go`   | Protobuf wire codec + field tables — the protocol definition, **byte-identical to v1** (attribution header only)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | unchanged                                                                                                                                                                                               |
| `runner.go`                | `Runner` interface (`Direct` streams stdio; `Capture` streams + captures); `prepRoot`/`cleanRoot`; full compile with the `"new file stream error"` 1s/2.5s retry                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | main.go `delegateDirect`/`delegateCapture`/`fullCompile`/`prepRoot`                                                                                                                                     |
| `observe.go`               | `FCC_WRAPPER_DEBUG` logf; v1-shaped `shadow-log.jsonl` via `observer` (serve mode); new `shadow-v2.jsonl` records (`appendShadowV2`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | main.go `logShadow` + globals `runStartTime`/`lockWaitMs` become explicit `observer` state                                                                                                              |
| `verdict.go` / `config.go` | Verdict strings and env/file/timeout constants **verbatim from v1** (external contract — do not rename values)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | unchanged                                                                                                                                                                                               |
| `cmd/fcwrap/main.go`       | Thin entrypoint: forwards ldflags version/mode into `internal/wrapper.Run` and propagates its exit code                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | the ~270-line v1 `run()` shrinks to orchestration                                                                                                                                                       |
| `*_test.go`                | Table tests for discover, gates (order, first-failure reasons, snapshot-bad always blocks), fingerprint/index (hit/miss/corrupt-fallback), normalize, locks (name uniqueness/format, timeout, stale reclaim), HIT serve with fake dirs (incl. equal-length remap and preserved-copy token restore: restore+remap ordering, bad/non-restorable blocks, restore-failure reason in gate detail), store round-trip, shadow/serve integration with a fake runner, merge pre-gates/eligibility, wire round-trips, and fake-compiler binary staging tests (baseline store, no-change HIT, logic-edit PASS, interface-edit fallback, and ID-drift token restore with zero compiler invocations on the HIT run)                                                                                                                                                                                                                              | —                                                                                                                                                                                                       |

Frozen contracts kept byte-identical to v1: all verdict strings
(`verdict.go`), all v1 `hit:*` gate reasons, `computeKey` inputs,
snapshot file names/layout, lock naming, delegate argument
semantics. Deliberate exceptions, changed with this fingerprint
work: the `regFingerprint` symbol line (see Symbol fingerprint
below), the new `Meta.GenerationToken` field, and one v2-only
serve-step reason, `hit:regtoken-restore-failed` (a failed
preserved-copy restore on the token-mismatch HIT path; the pure
`hit:*` gate reasons are unchanged). Changing any
frozen contract is a keyspace/log-contract change and must be a
deliberate, separately-gated step -- the RegHash break below was
gated on the REA audit (docs/history/audits/regid-permutation.md section 5).

One evidence note: the design doc's gate table lists the entry
symbol-wait as 6s, but live v1 HEAD waits 20s (`entrySymbolWaitTimeout`).
Shadow parity must reproduce v1's decision, so the code value wins;
revisit explicitly at cutover.

### Symbol fingerprint (REA two-part guard)

`EditorGenSymbol.json` is fingerprinted in two parts
(`symbolFingerprintParts`, computed over `normalizeSymbolBytes`
output, so a registration-suffix-only change moves neither part):

- **Stable hash** -- `NameSpace.Name`+`NameSpace.ID` (not `UIDSeed`),
  plus per FileSpace (sorted by `Path`) and section (sorted):
  non-ERes entries contribute `(Name, ID, member (collection, Name,
ID) triples)`; `ERes*`/`EResKey*` entries contribute `(Name, sorted
Items (Name, Value) pairs)` and never their IDs. The editor assigns
  stable-section IDs from persisted IntValues but rerandomizes
  ERes/EResKey/Res IDs on every regeneration (`Math.random`), so this
  half is generation-independent. It is the symbol line of
  `regFingerprint`: `Meta.RegHash` equality = registrable path-set
  equality + stable-hash equality.
- **Generation token** -- `generation:<sha256>` over the sorted
  `(Name, ID)` pairs of all `ERes*`/`EResKey*`/`Res` entries. It is
  persisted in snapshot meta (`Meta.GenerationToken`) at store time
  from the symbol copy stored in the snapshot's `editorGen`. The HIT
  reg gate (`hit.reggate`) accepts an exact live-token match, or --
  when stable+paths still match -- a token-only mismatch that is
  restore-eligible (below). The merge pre-gates via `regInputOK`
  remain strict and require the live token to match exactly (merge
  compiles against the live generation). An empty stored token
  (pre-field snapshot) or an unparseable symbol (fallback markers,
  never valid-as-equal) blocks.

HIT serve therefore proceeds only paired with the preserved symbol
copy from the snapshot's compile generation -- never with a live
regenerated symbol. When stable+paths match but the generation
token differs (the editor regenerated the volatile section), the
HIT reg gate passes provisionally iff the preserved copy is
restore-eligible: the snapshot was stored from a good symbol
(`Meta.SymbolBad` false), the preserved symbol is parseable with
token == stored token, and its stable hash == the live stable hash.
`serveHit` then restores the WHOLE preserved `editorGen` directory
over the live one before copying/serving any compiled blob, and
only afterwards applies the equal-length registration-suffix remap
(so the remap operates on the preserved copy; the live symbol
afterwards equals that copy modulo the suffix remap). Blocking
cases keep explicit reasons: stable/RegHash mismatch or a bad
stored snapshot (`Meta.SymbolBad`) -> `hit:reggate`; an actually
bad preserved symbol -> `hit:symbol-bad-snapshot` when its
stable/token still match (bad forms that move stable/token, e.g.
emptied ERes Items, fail earlier at `hit:reggate`); unequal suffix
lengths -> `hit:regid-length` (no byte-safe remap); a failed restore
-> `hit:regtoken-restore-failed` as the failing `hit.serve` gate in
the shadow-v2 record, then merge/full-compile fallback (merge
itself still requires a strict live-token match). Shadow mode
evaluates the same provisional pass but never performs the restore
(it delegates instead).

Intentional divergences from v1.0.21 canonical RegHash (the
whole-symbol canonical hash with all IDs in production v1
`wrapper/`): the two-part gate is outcome-equivalent for
stable ID churn (stable churn blocks via the stable hash; ERes-only
churn no longer blocks HIT -- it is cured by the preserved-copy
restore above, whereas canonical RegHash blocks on any ID churn),
but it is not byte-subsumed -- (1) RegHash values
differ, so v1.0.17-skeleton and v1.0.21-canonical snapshots mismatch
v2 and re-baseline with one full compile per project/key (and
v2-stored snapshots likewise do not HIT-match a v1 binary);
(2) UIDSeed-only changes pass v2 (excluded by design; canonical
blocks); (3) changes confined to fields outside the projection
(unknown top-level/entry/member keys, non-ERes member `Value`s
without IDs) pass v2 (canonical blocks). Conversely, the
decomposition is what the preserved-copy serve uses: it distinguishes
'same stable content, new volatile generation' (token only: restore
the preserved copy and serve) from a stable change (must
full-compile), which a single canonical hash cannot. Remaining
divergence vs the REA recommendation: merge-serve still requires a
strict live-token match (it compiles against the live generation
rather than restoring first), and the optional REA hardening --
canonicalizing ERes IDs by name in the compiler input before
compiling -- is not implemented.

## Source map

All paths below are relative to `internal/wrapper`.

| Stage                                              | Files                                                                                                              |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Ordered HIT decisions                              | `gates.go`, `gate_input.go`, `gate_symbol.go`                                                                      |
| Incremental orchestration and isolated compile     | `mergeiso.go`, `mergeiso_pre.go`, `mergeiso_compile.go`                                                            |
| Pair collection and interface comparison           | `mergeiso_pairs.go`, `graphpair.go`, `graphpair_interface.go`                                                      |
| Validate mappings and seed appended IDs            | `mergeiso_validate.go`, `mergeiso_scan.go`, `mergeiso_seed.go`                                                     |
| Write previous-space graphs and manifest           | `mergeiso_transform.go`, `graphpair_transform.go`, `manifestphase.go`                                              |
| Parallel staging, merge and canonical verification | `paralleliso.go`, `paralleliso_plan.go`, `paralleliso_compile.go`, `paralleliso_merge.go`, `paralleliso_verify.go` |
| Cache integrity                                    | `store.go`, `serve.go`, `replication.go`, `graphonly.go`                                                           |

## Build & test

Run from the repository root. See [integration tests](TESTING.md)
for full compiler and graph-only snapshot checks.

```bat
go vet ./internal/wrapper
go test ./internal/wrapper
go build -o out/bin/fccompile_wrapper.exe ./cmd/fcwrap
```

## Extension guide (how to grow this module without touching the orchestrator)

Every growth point is data, not control flow — adding one must not require
editing `runCanonical`'s decision order:

- **New HIT gate**: append one entry to `hitGateDefs` in `gates.go`
  (name, predicate over `GateInput`, reason string) and add its row to
  `gates_test.go`. The pipeline stops at the first failure, in table order.
- **New compiler flag**: append one row to `flagSpecs` in `discover.go`
  (value/bool/delegate classification is derived from the table) and a
  case in `discover_test.go`.
- **New pure transform** (merge/canon/graphpair): put it in the file that
  owns its layer and add an in-process unit test there — `stage_parse_test.go`,
  `graphpair_test.go`, `scunion_test.go` are the templates. Pure helpers
  must stay process-free so they are testable without the fake compiler.
- **Message-dispatch parameters**: when a merge/stage function needs one
  more input, bundle it into a context struct (the `manifestPhaseCtx`
  pattern in `manifestphase.go`) instead of lengthening the parameter list.
- **New env knob**: declare the name in `config.go` and read it through a
  small predicate there (the `stubServeEnabled`/`parallelIsoEnabled`
  pattern); do not scatter `os.Getenv` through serve/merge code.
- **Frozen contracts** (do not change without a separately-gated,
  shadow-measured step): verdict strings in `verdict.go`, `hit:*` reasons,
  `computeKey` inputs, snapshot layout/file names, lock naming, and the
  `message.go`/`schemas.go` + compwire `Schemas` protocol tables (byte-identical to v1; change
  only together with a compiler-protocol measurement, see
  `docs/UPDATE-COMPILER.md`).

## Test coverage note

`go test -cover` reports in-process coverage only. The staging tests
(`TestMergeServeStagingWithFakeCompiler`, `TestParallelIsoStagingWithFakeCompiler`,
`TestRestoreServeStagingWithFakeCompilerDrift`) drive the wrapper as a
**subprocess** against the fake compiler, so the merge/parallel/restore
paths they exercise (`mergeFromIso`, `tryParallelIsoServe`,
`stageAndCompileFullShard`, `runStubShadow`) show 0% in-process while
being behaviorally covered. Read coverage per layer instead: pure helpers
(parsers, graphpair, canon, scunion, wire) should be ≥90% in-process;
gates/fingerprint/store/lock ≥85%; the subprocess-only paths are covered
by the staging tests, not by the percentage.

## Running side-by-side with v1 (shadow parity)

The editor spawns exactly one wrapper binary, so side-by-side means:
a staging directory holding the v2 exe **beside the real compiler**
(real-exe resolution is relative to the wrapper's own directory),
pointed at the same cache the v1 binary uses. Point the editor (or a
manual spawn) at the v2 exe in staging for shadow runs, and at the
production v1 exe for v1 runs. Never point both at one spawn — the
env var rides on the editor process environment, so restart the
editor after changing it.

```bat
:: staging: v2 exe + real compiler side by side (hardlink avoids a copy)
mkdir C:\stage-fcwrap2
go build -o C:\stage-fcwrap2\fccompile-wrapper.exe ./cmd/fcwrap
mklink /H C:\stage-fcwrap2\fccompile_external.real.exe <dir-of-real-fccompile>\fccompile_external.real.exe

:: manual shadow spawn in a project dir (canonical shape):
set FCC_WRAPPER_V2=shadow
set FCC_CACHE_DIR=%LOCALAPPDATA%\craftland-fccompile-cache
C:\stage-fcwrap2\fccompile-wrapper.exe -i Assets -o compiled -e Temp/UGCLanguage/editorGen -s <args>
```

`%LOCALAPPDATA%\craftland-fccompile-cache` is the same cache root v1
uses (`UserCacheDir` on Windows), so keys/snapshots are shared and
directly comparable. The v2-only extras in that root are
`shadow-v2.jsonl` and `fpindex/` (safe to delete anytime; deletion
only costs one full rehash). Because v2 serve stores snapshots in the
v1 layout, a v1 binary can also read v2-served snapshots. V2 serve
stores `contracts-normalized.json` on every successful store (full
compile and merge), as v1 does, so a v1 merge attempt against a
v2-stored snapshot passes the contract gate.

### Parity comparison procedure

Shadow mode records the decision v2 _would_ take for the spawn it
delegated; it does not produce v1's verdict for that same spawn. To
compare like-for-like, replay the same spawn state under both
binaries:

1. **Freeze state.** With the project saved and the editor idle, copy
   the whole cache root (or at least the project's snapshots) and the
   project tree to a backup. State that changes between runs
   (a full compile storing a new snapshot, the editor rewriting
   `editorGen`) changes the decision itself.
2. **v1 run.** Spawn with the production v1 binary (no
   `FCC_WRAPPER_V2`). Record the last `shadow-log.jsonl` line for the
   key: `verdict`, `exit`-equivalent (HIT returns meta exit; read it
   from the line/return code), and `reasons` when `gate-blocked`.
3. **Restore** the backup (project + cache) exactly.
4. **v2 shadow run.** Spawn the staging v2 exe with
   `FCC_WRAPPER_V2=shadow`. Read the new `shadow-v2.jsonl` line:
   `verdict`/`wouldVerdict`, `reasons`, `gates`, and the phased
   timings (`hashMs` shows the index effect; `serveMs` is 0 by
   design in shadow — nothing was served).
5. **Classify:**
   - `exact` — same verdict and (for HIT) same would-be exit.
   - `equiv` (known, by design) — v1 verdict is `PASS` or a
     `fallback-*` merge verdict: shadow mode cannot predict the
     merge outcome without running the side-effectful isolated
     compile, so it predicts the full-path family
     (`baseline-stored`/`gate-blocked`) where v1 merged. Serve mode
     executes the ported merge path; count shadow `equiv` spawns
     separately (they are not mismatches).
   - `mismatch` — anything else (e.g. v1 `HIT` vs v2 predicts
     `gate-blocked`, differing `hit:*` reason, differing key).
     Each mismatch must be explained before counting shadow spawns
     toward cutover (design doc §6.4: ≥100 consecutive shadow spawns
     with 0 unexplained mismatches, incl. ≥10 HITs, ≥2 projects,
     ≥1 editor restart for the cross-session remap path).
6. **Restore state again** before real work; delete staging/`fpindex`
   if anything looks off. Rollback at any time = unset
   `FCC_WRAPPER_V2` (binary delegates directly) or simply stop
   pointing the editor at the staging exe.

## Parallel isolated compile (opt-in, default OFF)

Set `FCC_V2_PARALLEL_ISO=1` to enable parallel isolated compiles in
merge-serve (serve mode only; unset or any other value keeps the
sequential stub/full path exactly as before).

> **Real-project A/B verdict (2026-12-12, PVZ staging copy, see
> `docs/REA-2026-12-12.md` §3): DO NOT enable by default.** On two
> disjoint real file pairs the canonical oracle rejected the parallel
> result 3/3 times (`canon-mismatch`, traced to unnamed logic-type IDs
> ≥100000 whose `#<num>` canonical form is generation-local) and the
> spawn fell back to sequential, costing +47–66% wall time. The
> fake-compiler staging test passes the oracle because the fake has no
> unnamed logic types. Set `FCC_V2_PARALLEL_ISO_DEBUG=1` to dump both
> canonical forms to `<cacheRoot>/parallel-canon-debug/` on rejection. Worker bound:
> `parallelIsoWorkers() = min(maxParallelIsoWorkers, NumCPU)` with
> `maxParallelIsoWorkers = 4` (config const) — each shard is a separate
> compiler OS process (the real compiler is single-threaded internally),
> staged in its own temp dir with its own `editorGen` copy.

**Partitioning.** The changed-graph set is split into connected
components over transitive `ScriptDepend` reachability between
changed graphs (either direction, possibly through unchanged graphs;
`buildIsoShardPlans` in `paralleliso.go`, reusing `closureBFS`).
Shards are therefore disjoint and cover the changed set, with no
dependency path between shards; closures may share _unchanged_
dependencies, which are stub-sliced (stub path) or staged real (full
path) in every shard exactly as sequential iso does. Linked changed
graphs are never split across shards.

**Compile + merge.** One iso-compile per shard runs concurrently
(bounded workers): stub-sliced staging when stub serve is enabled
(`FCC_STUB_SERVE`, the default), full-isolated staging otherwise.
Each shard is merged through the existing `mergeFromIso` gates in its
own generation's ID space (pairs are per-shard; shard ID spaces are
never mixed), then the per-shard prev-space results are unioned:
changed blobs overlaid onto the prev copy, `ScriptDepend` entries
copied per shard GID into a manifest rebuilt from prev. Registration
remap pairs must agree across shards.

**Verification oracle (canonical, never raw bytes).** Compiler
generations allocate IDs in map-iteration order, so byte equality
across generations is meaningless. Before a parallel result is served:
per-graph canonical equality (`canonGraphStr`: transformed graph in
prev-space names vs shard iso graph in shard-space names),
`StringCollection.json` byte-equal to prev (the existing I7 gate,
per shard), blob file-set equal to prev, and manifest entries compared
via `canonicalManifestString` (sorted keys/lists, duplicate-aware
multiset projection; `GraphID2Path` must equal prev's). The staging
test additionally runs a full sequential spawn and requires the
parallel manifest and per-graph canonical forms to equal the
sequential baseline canonically. On **any** mismatch or shard failure
the parallel attempt is discarded, `detail["parallelIsoFallback"]`
records the reason, and merge-serve falls through to the sequential
path. Success records carry `parallelIso`, `parallelIsoShards`,
`parallelIsoWorkers` and `parallelIsoSec`.

**Fallback conditions** (all fail-closed to sequential):
added graphs present; fewer than two changed graphs; a single
dependency component (the common hub/single-file edit); any
dependency/coverage violation in partitioning; any shard compile,
manifest-load or `StringCollection` failure; any per-shard
`mergeFromIso` verdict (semantic or not — sequential re-derives it);
registration-remap disagreement; duplicate/missing output blobs;
blob-set mismatch; canonical graph or manifest mismatch; panic in
the parallel attempt.

**Honest gain bound.** Fixed per-shard overhead (compiler start,
stub/contract/`editorGen` staging) is paid once per shard, so
parallel wall time vs the single sequential stub compile is often
~neutral (the staging test logs both walls; timing is reported, not
asserted). The win vs _sequential per-shard_ compiles is bounded by
(sum − max) of shard compile times, ~2–4 s on multi-file edits at
real scale per the research doc; it converts no verdict by itself.

## Intentionally NOT implemented yet

- **Merge prediction in shadow mode**: serve executes merge-serve
  (stub/isolation + paired transform + manifest rewrite, with
  `contracts-normalized.json` stored on success), but shadow mode
  still predicts only the full-path family for merge-eligible
  spawns (see Parity `equiv` above) — predicting `PASS` would
  require running the isolated compile shadow is forbidden to run.
- **Content-addressed blob store** (design §5): snapshots still use
  the v1 tree layout (copy-efficient later; layout-compatible now).
- **Blob-store GC**: scoped snapshot pruning IS implemented (newest 3
  per project after each successful store, plus this key's own
  stage/old leftovers — see `store.go:pruneSnapshots`). What remains
  deferred with the content-addressed blob store is dedup/GC of
  individual blobs.
- **Lock heartbeat**: implemented — the holder touches the lock mtime
  every `lockHeartbeatInterval` from a goroutine, so a live holder is
  never reclaimed however long the compile runs; only an orphaned
  lock (holder killed without cleanup) is reclaimed after
  `staleLockAge`. (Earlier drafts of this README said "not ported";
  that was stale.)
- **Parallel iso-compile in shadow mode**: the opt-in path above runs
  only in serve mode's merge attempt; shadow still never compiles.
- Post-lock fingerprint revalidation race (design §3.4.1), `hashMs`
  in the _v1_ log (v2 records carry it in `shadow-v2.jsonl`), and
  the `store-failed` record's `ms`/`lockMs` fields (the skeleton
  shim has no spawn timing state).

## Limitations

- Serve mode is HIT → merge-serve → full-compile, mirroring v1's
  path order and verdicts. Shadow mode exists to measure the
  decision gap before trusting serve; its merge predictions stay
  in the full-path family (isolated compiles are side-effectful).
- The fingerprint index trusts `(size, mtimeNs)` across processes
  (same risk class as v1's in-process compiler-hash cache and as
  `make`): a writer that restores content while resetting mtime
  would serve a stale hash. Any index doubt falls back to a full
  rehash; validate with the §6.4.5-style fast-vs-full spot checks
  before enabling serve broadly.
- Entry symbol-wait uses v1 HEAD's 20s (see evidence note above).
- Preserved-copy restore applies to HIT serve only: merge-serve still
  requires a strict live generation-token match (it isolated-compiles
  against the live `editorGen` instead of restoring first), and shadow
  mode predicts the restore-HIT without performing it. Canonicalizing
  ERes IDs by name in the compiler input (REA optional hardening) is
  not implemented.

## Repository layout (file map, 2026-12-14)

Cấu trúc sau đợt refactor-structure: entrypoint mỏng ở gốc module, toàn bộ logic trong internal/wrapper, oracle StringCollection thuần túy tách riêng ở internal/scunion.

| Nhóm                  | File chính                                                                                                           | Trách nhiệm                                                                                              |
| --------------------- | -------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| Entrypoint            | main.go (gốc)                                                                                                        | Nhận version/mode từ ldflags (-X main.*) rồi gọi logic.Run()                                             |
| Entry/orchestration   | internal/wrapper/entry.go, discover.go, runner.go, retry.go, observe.go, lock.go                                     | Khám phá invocation, chạy compiler thật, ghi shadow-log, khoá theo project + heartbeat, retry            |
| Fingerprint/REA guard | fingerprint.go, fpindex.go, symbolparts.go, refindex.go                                                              | Khoá cache theo nội dung (fpindex warm), symbol fingerprint + generation token                           |
| Gates/serve           | gates.go, serve.go, config.go, verdict.go                                                                            | Cổng HIT (snapshot/cwd/symbol/compiler-hash/reggate/egen), phát lại snapshot và stdout/stderr đã lưu     |
| Merge-serve           | mergeiso.go, manifestphase.go, graphpair.go, graphpair_transform.go, message.go, genmaps.go, manifest.go, canon.go | Iso-compile tập đã đổi, paired-walk remap ID về prev-space, viết lại manifest                            |
| Stub serve            | stubserve.go, stage.go, stage_parse.go                                                                               | Cắt lát stub cho closure, biên dịch cô lập rồi qua cổng StringCollection                                 |
| Parallel iso          | paralleliso.go, paralleliso_plan.go                                                                                  | Chia shard theo thành phần liên thông ScriptDepend, oracle canonical + SC hợp tập (opt-in, mặc định tắt) |
| SC oracle             | internal/scunion (Parse/UnionCheck/ExtractSource/Key)                                                                | Kiểm tra tập literal StringCollection ở mức tập hợp cho shard song song                                  |
| Wire/schema           | message.go, schemas.go, builtin_types.go (sinh tự động, đừng sửa tay)                                                   | Codec protobuf không thứ tự, định nghĩa field, bảng builtin                                              |
| Test                  | internal/wrapper/*_test.go, testdata/fuzz                                                                            | Test cùng package để truy cập nội bộ; corpus fuzz FuzzWireRoundTrip đi kèm                               |
