# fcwrap2 — wrapper v2 skeleton (fccompile-wrapper successor, in progress)

A **skeleton** reimplementation of the `fccompile` cache wrapper,
structured per `docs/audits/v2-wrapper-design.md`, living beside v1 in
`v2/wrapper/` (own module `fcwrap2`). It deliberately implements only
the HIT slice: discover → indexed fingerprint → per-project lock →
HIT gate pipeline → HIT serve / full-compile+store → shadow logs.
Merge-serve, stub serving, the wire/protocol codec, parallel iso and
the content-addressed blob store are **not ported yet** (see
"Intentionally not implemented"). Nothing here is shipped: v1
(`fccompile-wrapper/`) is untouched and remains the production binary.

## Modes (`FCC_WRAPPER_V2`)

| Value | Behaviour |
|---|---|
| unset / anything else (**default**) | Safe off: `delegateDirect` to the real compiler for every invocation. Writes nothing. Exit code is the real compiler's. |
| `shadow` | Computes fingerprint + lock + HIT gates, appends one decision line to `<cacheRoot>/shadow-v2.jsonl` (verdict it *would* take, gate trace, `hashMs`/`lockMs`/`gateMs`/`serveMs`), then always `delegateDirect`. Never serves, never stores; canonical decisions write no `shadow-log.jsonl` (delegate-shaped spawns excepted, see below). |
| `serve` | Executes the v2 decision: HIT serve when all HIT gates pass, otherwise full compile (captured) + atomic snapshot store — but only when the symbol is good after the post-compile 2s recheck (1.0.20); still bad means no store, `full-nostore`/`bad-symbol`. Writes both `shadow-v2.jsonl` (decision) and `shadow-log.jsonl` (v1-shaped verdict trail). **No merge path** — gate failures go straight to full compile. |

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
| `fingerprint.go` | Pure hashing: `hashFileHex`, `compilerHashOf` (in-process cache), `computeKey`, `egenFingerprint` (`.fcc` only), registration suffix/pair, `normalizeSymbolBytes`, symbol skeleton hash, `regFingerprint` (registrable path-set + symbol skeleton), `remapIDInBytes` | main.go, byte-for-byte (keys and RegHash interoperate with v1 snapshots) |
| `fpindex.go` | Incremental index `<cacheRoot>/fpindex/<sha256(cwd)[:8]>.json`: rel → `{size, mtimeNs, sha256}` + checksum; stat-walk → index hits reused, misses hashed by a worker pool (`min(8, NumCPU)`); missing/corrupt/version/cwd/checksum mismatch discards the whole index and full-rehashes; atomic tmp+rename save | **New.** Replaces v1's re-hash-everything `fileHashes` (kept here too, parallel, same map output) |
| `gates.go` | HIT pipeline as ordered data (`hitGateDefs`) returning `[]GateResult{Name, Pass, Reason}`; stops at first failure (v1 switch semantics). Implements `compilerHash`, `regInput`, `symbolBad`, `egenFingerprint`, `snapSymbolServeOK` (1.0.20: no allowance — a bad snapshot always blocks HIT with `hit:symbol-bad-snapshot`), `waitGoodSymbol`, manifest load. Memoizes reg/egen fingerprints + remap pair once per spawn | main.go HIT switch + `compilerHashGateOK`/`regInputOK`/`snapSymbolServeOK` helpers |
| `lock.go` | Per-project lock `<cacheRoot>/locks/<sha256(cwd)[:8]>.lock`, `O_EXCL` create, stale reclaim after 60s, 240s wait | main.go `acquireCacheLock` — **simplified: no heartbeat goroutine yet** (`lockHeartbeatInterval` constant + TODO kept; see limitations) |
| `store.go` | Snapshot store, v1 layout (`compiled/`, `editorGen/`, `meta.json` incl. `SymbolBad`, `hashes.json`, `stdout.bin`/`stderr.bin`, optional `contracts-normalized.json`); atomic commit via unique stage dir → park old → rename → drop old, one 500ms retry | main.go `storeSnapshot` — stage name is now unique per process (v1's fixed `.stage`); **no prune sweep** (v1's global prune could delete another project's in-flight stage — design §0.9/§5.4) |
| `serve.go` | HIT execution only: restore snapshot editorGen + byte-remap registration IDs in egen and output when lengths are equal, clear+copy compiled out, verify manifest, replay captured stdout/stderr; v1 reasons `hit:egen-restore` / `hit:copy-failed` / `hit:copy-manifest-load` | main.go HIT tail + `remapIDInDir` |
| `runner.go` | `Runner` interface (`Direct` streams stdio; `Capture` streams + captures); `prepRoot`/`cleanRoot`; full compile with the `"new file stream error"` 1s/2.5s retry | main.go `delegateDirect`/`delegateCapture`/`fullCompile`/`prepRoot` |
| `observe.go` | `FCC_WRAPPER_DEBUG` logf; v1-shaped `shadow-log.jsonl` via `observer` (serve mode); new `shadow-v2.jsonl` records (`appendShadowV2`) | main.go `logShadow` + globals `runStartTime`/`lockWaitMs` become explicit `observer` state |
| `verdict.go` / `config.go` | Verdict strings and env/file/timeout constants **verbatim from v1** (external contract — do not rename values) | unchanged |
| `main.go` | `run()` orchestration + mode dispatch | the ~270-line v1 `run()` shrinks to orchestration |
| `*_test.go` | Table tests for discover, gates (order, first-failure reasons, snapshot-bad always blocks), fingerprint/index (hit/miss/corrupt-fallback), normalize, locks (name uniqueness/format, timeout, stale reclaim), HIT serve with fake dirs (incl. equal-length remap), store round-trip, and shadow/serve integration with a fake runner | — |

Frozen contracts kept byte-identical to v1: all verdict strings
(`verdict.go`), all `hit:*` gate reasons, `computeKey` inputs,
`regFingerprint` ("reg3" path-set + symbol skeleton over
`normalizeSymbolBytes`), snapshot file names/layout, lock naming,
delegate argument semantics. Changing any of these is a keyspace/
log-contract change and must be a deliberate, separately-gated step.

One evidence note: the design doc's gate table lists the entry
symbol-wait as 6s, but live v1 HEAD waits 20s (`entrySymbolWaitTimeout`).
Shadow parity must reproduce v1's decision, so the code value wins;
revisit explicitly at cutover.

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
v1 layout, a v1 binary can also read v2-served snapshots — one
exception: v2 serve currently stores no `contracts-normalized.json`,
so a v1 merge attempt against a v2-stored snapshot fails its contract
gate and full-compiles. Safe, just slower (expected until merge is
ported).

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
   - `equiv` (known, expected in the skeleton) — v1 verdict is
     `PASS` or a `fallback-*` merge verdict: merge-serve is not
     ported, so v2 predicts the full-path family
     (`baseline-stored`/`gate-blocked`) where v1 merged. Count these
     separately; they become real mismatches only if they persist
     after the merge port.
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

- **Merge-serve** (v1 `PASS` path): iso-compile, paired-walk
  transform, manifest rewrite, stub-serve/shadow. All their verdict
  strings are carried in `verdict.go`, but no code emits them.
  `contracts-normalized.json` is therefore not written by v2 serve
  (store accepts the map; the full path passes `nil`).
- **Wire/protocol codec** (`wire.go`/`schemas.go` in v1): not needed
  until merge/stub land.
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

- Serve mode is a HIT-or-full-compile cache only. Expect more full
  compiles than v1 on edit-one-file workflows (that is exactly the
  gap merge-serve fills later) — shadow mode exists to measure the
  decision gap before trusting serve.
- The fingerprint index trusts `(size, mtimeNs)` across processes
  (same risk class as v1's in-process compiler-hash cache and as
  `make`): a writer that restores content while resetting mtime
  would serve a stale hash. Any index doubt falls back to a full
  rehash; validate with the §6.4.5-style fast-vs-full spot checks
  before enabling serve broadly.
- Entry symbol-wait uses v1 HEAD's 20s (see evidence note above).