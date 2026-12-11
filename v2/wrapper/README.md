# fcwrap2 — wrapper v2 skeleton (fccompile-wrapper successor, in progress)

A **skeleton** reimplementation of the `fccompile` cache wrapper,
structured per `docs/audits/v2-wrapper-design.md`, living beside v1 in
`v2/wrapper/` (own module `fcwrap2`). It implements the HIT and merge-serve slices: discover → indexed
fingerprint → per-project lock → HIT gate pipeline → HIT serve /
merge-serve (stub or isolated compile + paired transform into prev
space) / full-compile+store → shadow logs. Parallel iso-compile and
the content-addressed blob store are **not ported yet** (see
"Intentionally not implemented"). Nothing here is shipped: v1
(`fccompile-wrapper/`) is untouched and remains the production binary.

## Modes (`FCC_WRAPPER_V2`)

| Value | Behaviour |
|---|---|
| unset / anything else (**default**) | Safe off: `delegateDirect` to the real compiler for every invocation. Writes nothing. Exit code is the real compiler's. |
| `shadow` | Computes fingerprint + lock + HIT gates, appends one decision line to `<cacheRoot>/shadow-v2.jsonl` (verdict it *would* take, gate trace, `hashMs`/`lockMs`/`gateMs`/`serveMs`), then always `delegateDirect`. Never serves, never stores; canonical decisions write no `shadow-log.jsonl` (delegate-shaped spawns excepted, see below). |
| `serve` | Executes the v2 decision: HIT serve when all HIT gates pass, else merge-serve (prev-space incremental merge; stub-isolated compile first, full isolated compile as fallback) with store-on-success, else full compile (captured) + atomic snapshot store — but only when the symbol is good after the post-compile 2s recheck (1.0.20); still bad means no store, `full-nostore`/`bad-symbol`. Writes both `shadow-v2.jsonl` (decision) and `shadow-log.jsonl` (v1-shaped verdict trail, incl. v1 merge detail records). |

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

One `package main`, one file per module (design doc §1.1: splitting
subpackages would force exporting nearly everything for no gain).
`run()` is a thin orchestrator: discover → fingerprint → lock →
gates.Decide → serve/runner/store → observe.

| v2 file | Owns | Ported from (v1) |
|---|---|---|
| `discover.go` | Args parsing with the delegate/value/bool flag behaviour as a **data table** (`flagSpecs`); single real-exe resolver; cache-root resolution (`FCC_CACHE_DIR` abs → `UserCacheDir/craftland-fccompile-cache` → `<exeDir>/.fc-cache`) | `run()` arg parsing + `realExePath` (serve.go) — the two resolvers are merged into `resolveRealExe` |
| `fingerprint.go` | Pure hashing: `hashFileHex`, `compilerHashOf` (in-process cache), `computeKey`, `egenFingerprint` (`.fcc` only), registration suffix/pair, `normalizeSymbolBytes`, `symbolFingerprintParts` (REA two-part stable hash + generation token), `regFingerprint` (registrable path-set + stable hash), `remapIDInBytes` | main.go for the byte-for-byte parts; `symbolFingerprintParts` and the `regFingerprint` symbol line are a deliberate v2 divergence (see Symbol fingerprint below); `computeKey` stays byte-identical |
| `fpindex.go` | Incremental index `<cacheRoot>/fpindex/<sha256(cwd)[:8]>.json`: rel → `{size, mtimeNs, sha256}` + checksum; stat-walk → index hits reused, misses hashed by a worker pool (`min(8, NumCPU)`); missing/corrupt/version/cwd/checksum mismatch discards the whole index and full-rehashes; atomic tmp+rename save | **New.** Replaces v1's re-hash-everything `fileHashes` (kept here too, parallel, same map output) |
| `gates.go` | HIT pipeline as ordered data (`hitGateDefs`) returning `[]GateResult{Name, Pass, Reason}`; stops at first failure (v1 switch semantics). Implements `compilerHash`, `regInput` (REA two-part: path-set + stable hash via `RegHash`, plus generation token vs `Meta.GenerationToken`), `symbolBad`, `egenFingerprint`, `snapSymbolServeOK` (1.0.20: no allowance -- a bad snapshot always blocks HIT with `hit:symbol-bad-snapshot`), `waitGoodSymbol`, manifest load. Memoizes reg/egen fingerprints, symbol parts + remap pair once per spawn | main.go HIT switch + `compilerHashGateOK`/`regInputOK`/`snapSymbolServeOK` helpers (reg predicate is the REA two-part form, not v1) |
| `lock.go` | Per-project lock `<cacheRoot>/locks/<sha256(cwd)[:8]>.lock`, `O_EXCL` create, stale reclaim after 60s, 240s wait | main.go `acquireCacheLock` — **simplified: no heartbeat goroutine yet** (`lockHeartbeatInterval` constant + TODO kept; see limitations) |
| `store.go` | Snapshot store, v1 layout (`compiled/`, `editorGen/`, `meta.json` incl. `SymbolBad`, `GenerationToken`, `hashes.json`, `stdout.bin`/`stderr.bin`, optional `contracts-normalized.json`); atomic commit via unique stage dir → park old → rename → drop old, one 500ms retry | main.go `storeSnapshot` — stage name is now unique per process (v1's fixed `.stage`); **no prune sweep** (v1's global prune could delete another project's in-flight stage — design §0.9/§5.4) |
| `serve.go` | HIT execution only: restore snapshot editorGen + byte-remap registration IDs in egen and output when lengths are equal, clear+copy compiled out, verify manifest, replay captured stdout/stderr; v1 reasons `hit:egen-restore` / `hit:copy-failed` / `hit:copy-manifest-load` | main.go HIT tail + `remapIDInDir` |
| `merge.go` | Merge-serve orchestration (design §1.1 mergeiso role): `tryMergeServe` pre-gates P1–P10, stub attempt, isolated compile, `mergeFromIso` post-gates + manifest rewrite, `mergeEligibility` (M1–M5), contract-norm/diff helpers; v1 verdicts and detail fields verbatim | serve.go `tryMergeServe`/`mergeFromIso` + main.go contract/diff helpers (real-exe path threaded explicitly, design §1.3) |
| `graphpair.go` | Paired-walk ID mapping (`collectPairs`) and iso→prev graph transform (`transformGraph`), generation maps, interface-set equality | merge.go verbatim |
| `stubserve.go` | Stub-sliced isolated compile: `makeStubGen`, canonical-form comparators, `stageAndCompileStub`, `tryStubServeAttempt`, `runStubShadow` probe | stubgen.go + stubshadow.go |
| `wire.go` / `schemas.go` | Protobuf wire codec + field tables — the protocol definition, **byte-identical to v1** (attribution header only) | unchanged |
| `runner.go` | `Runner` interface (`Direct` streams stdio; `Capture` streams + captures); `prepRoot`/`cleanRoot`; full compile with the `"new file stream error"` 1s/2.5s retry | main.go `delegateDirect`/`delegateCapture`/`fullCompile`/`prepRoot` |
| `observe.go` | `FCC_WRAPPER_DEBUG` logf; v1-shaped `shadow-log.jsonl` via `observer` (serve mode); new `shadow-v2.jsonl` records (`appendShadowV2`) | main.go `logShadow` + globals `runStartTime`/`lockWaitMs` become explicit `observer` state |
| `verdict.go` / `config.go` | Verdict strings and env/file/timeout constants **verbatim from v1** (external contract — do not rename values) | unchanged |
| `main.go` | `run()` orchestration + mode dispatch | the ~270-line v1 `run()` shrinks to orchestration |
| `*_test.go` | Table tests for discover, gates (order, first-failure reasons, snapshot-bad always blocks), fingerprint/index (hit/miss/corrupt-fallback), normalize, locks (name uniqueness/format, timeout, stale reclaim), HIT serve with fake dirs (incl. equal-length remap), store round-trip, shadow/serve integration with a fake runner, merge pre-gates/eligibility, wire round-trips, and a fake-compiler binary staging test (baseline store, no-change HIT, logic-edit PASS, interface-edit fallback) | — |

Frozen contracts kept byte-identical to v1: all verdict strings
(`verdict.go`), all `hit:*` gate reasons, `computeKey` inputs,
snapshot file names/layout, lock naming, delegate argument
semantics. One deliberate exception, changed with this fingerprint
work: the `regFingerprint` symbol line (see Symbol fingerprint
below) and the new `Meta.GenerationToken` field. Changing any
frozen contract is a keyspace/log-contract change and must be a
deliberate, separately-gated step -- the RegHash break below was
gated on the REA audit (docs/audits/regid-permutation.md section 5).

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
  from the symbol copy stored in the snapshot's `editorGen`, and the
  reg gate (`hit.reggate`, also the merge pre-gates via `regInputOK`)
  requires it to match the live symbol's token exactly. An empty
  stored token (pre-field snapshot) or an unparseable symbol
  (fallback markers, never valid-as-equal) blocks.

HIT serve therefore proceeds only when the live symbol is the same
editor generation the snapshot was compiled from. A token mismatch
with stable+paths equal fails `hit.reggate` and falls through to
merge eligibility / full compile against the live symbol. Restoring
the preserved snapshot symbol over the live editorGen on token
mismatch and serving with that copy is a documented future trial --
not implemented here (the only egen restore on the HIT path remains
the equal-length suffix remap in `serveHit`, which runs after the
token gate passes).

Intentional divergences from v1.0.21 canonical RegHash (the
whole-symbol canonical hash with all IDs in production v1
`fccompile-wrapper/`): the two-part gate is outcome-equivalent for
ID churn (ERes churn blocks via the token, stable churn via the
stable hash), but it is not byte-subsumed -- (1) RegHash values
differ, so v1.0.17-skeleton and v1.0.21-canonical snapshots mismatch
v2 and re-baseline with one full compile per project/key (and
v2-stored snapshots likewise do not HIT-match a v1 binary);
(2) UIDSeed-only changes pass v2 (excluded by design; canonical
blocks); (3) changes confined to fields outside the projection
(unknown top-level/entry/member keys, non-ERes member `Value`s
without IDs) pass v2 (canonical blocks). Conversely, the
decomposition is what a future preserved-copy serve needs: it can
distinguish 'same stable content, new volatile generation' (token
only) from a stable change (must full-compile), which a single
canonical hash cannot.

## Build & test

```bat
cd "D:\Craftland Projects\_patch-sources\v2\wrapper"
go vet ./...
go test ./...
go build -o fccompile-wrapper-v2.exe .
```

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
go build -o C:\stage-fcwrap2\fccompile-wrapper-v2.exe .
mklink /H C:\stage-fcwrap2\fccompile_external.real.exe <dir-of-real-fccompile>\fccompile_external.real.exe

:: manual shadow spawn in a project dir (canonical shape):
set FCC_WRAPPER_V2=shadow
set FCC_CACHE_DIR=%LOCALAPPDATA%\craftland-fccompile-cache
C:\stage-fcwrap2\fccompile-wrapper-v2.exe -i Assets -o compiled -e Temp/UGCLanguage/editorGen -s <args>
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

Shadow mode records the decision v2 *would* take for the spawn it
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

## Intentionally NOT implemented yet

- **Merge prediction in shadow mode**: serve executes merge-serve
  (stub/isolation + paired transform + manifest rewrite, with
  `contracts-normalized.json` stored on success), but shadow mode
  still predicts only the full-path family for merge-eligible
  spawns (see Parity `equiv` above) — predicting `PASS` would
  require running the isolated compile shadow is forbidden to run.
- **Content-addressed blob store** (design §5): snapshots still use
  the v1 tree layout (copy-efficient later; layout-compatible now).
- **Scoped prune/GC**: no snapshot pruning at all in the skeleton
  (disk grows by one snapshot per key until the v2 store lands).
- **Lock heartbeat**: constant kept, goroutine not ported — a lock
  held longer than `staleLockAge` (60s) can be reclaimed by a waiter.
  Do not use serve mode for long compiles until this lands.
- **Parallel iso-compile** (design §4): seam only in the design;
  nothing here compiles in isolation.
- Post-lock fingerprint revalidation race (design §3.4.1), `hashMs`
  in the *v1* log (v2 records carry it in `shadow-v2.jsonl`), and
  the `store-failed` record's `ms`/`lockMs` fields (the skeleton
  shim has no spawn timing state).

## Limitations of the skeleton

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