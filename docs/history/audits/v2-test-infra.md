> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# v2 Test Infrastructure — Audit & Design

> Status: DESIGN ONLY (no code changed by this document). Implementation is follow-up work.
> Repo: `D:\Craftland Projects\_patch-sources` · Date: 2026-12-11
> Scope: `wrapper/` (Go), `asar-patches/tests/harnesses/` (JS), `wrapper/tests/` (Python sandbox),
> `scripts/verify_all.py`, `fixtures/`. Companion: `docs/audits/code-audit-2026-12-11.md` §1–2 (this doc supersedes its test-infra items with evidence + concrete designs).

## 0. Executive summary

| Question | Answer (measured 2026-12-11) |
|---|---|
| Go test count | **23** top-level `Test*` funcs in 6 files (brief said 20 — stale; `main_test.go` alone has 11 incl. `TestRegFingerprintCanonical`) |
| Go coverage | **14.9%** statements (`go test -cover ./...`, 1.5–2.1 s) — brief said 12.5% (stale, pre-dates canonical-fingerprint tests). The uncovered 85% is exactly the serve/merge/stub core. |
| JS harnesses | 10 files, all exit 0 — **but print-only**: no `assert` anywhere; a wrong boolean still exits 0 (see §1.3). "All passing" is weak evidence today. |
| Sandbox scripts | `run_sandbox_suite.py`/`soak_test.py` are real (assertions, staging, restore) but need a Temp `projUi` fixture + real compiler + `editorGen-good` snapshot. `stability_check.py`/`remap_test.py` are print-only with absolute Temp paths. 4× `phase12_*.py` are superseded probes. |
| `verify_all.py` | Runs vet/test/validate_specs/asar-rebuild/COW/`node --check` — **and crashes on the current release manifest**: it indexes `artifacts.app_asar_final4`, but `releases/v1.0.15.json` (current `VERSION`) only has `fccompile_wrapper` + `app_asar_final12`. It does not run harnesses, `test_asar_tooling.py`, coverage gating, or any sandbox lane. |

**Bottom line:** the riskiest wrapper behavior — `run()` gate pipeline, `tryMergeServe`/`mergeFromIso`, stub-serve, delegation, store/prune under failure — has **0% Go coverage** and is only exercised by slow, nondeterministic, machine-local real-compiler sandbox runs. The fix designed here: (1) a deterministic **fake-compiler** PE stub + repo-local mini fixture so sandbox scenarios run in ms–s with count-based assertions; (2) a repaired/extended **one-command `verify_all.py`**; (3) **fuzz/property** targets for parsers and gate decisions.

---

## 1. Audit of existing test assets

### 1.1 Go unit tests — `wrapper/*_test.go` (23 tests)

All tests are `package main` white-box unit tests using `t.TempDir()` (no Temp-fixture paths — good). Table-driven cases are numerous.

| File (tests) | Covers | Explicitly does NOT cover |
|---|---|---|
| `main_test.go` (11): `TestDiffHashes`, `TestRegistrationSuffix`, `TestRegFingerprintExtFiltering`, `TestNormalizedContractHashStable`, `TestSymbolBad`, `TestWaitGoodSymbol`, `TestRegFingerprintV3`, `TestRegFingerprintCanonical`, `TestSnapSymbolServeOK`, `TestLockNameForCwd`, `TestAcquireCacheLockStaleAndHeartbeat` | Hash diff sets; suffix extraction (7 cases incl. first-occurrence-wins quirk); registrable-ext filtering (.prefab/.ui/.scene/.fab; media/.fcg excluded; path-set-only semantics); contract-hash comment/whitespace invariance; `symbolBad` (7 cases: missing/truncated/empty/ERes-all-empty/ERes-valued/non-ERes/no-Graphs); `waitGoodSymbol` (writer lands at 300 ms → true; permanently bad → false at timeout); `snapSymbolServeOK` truth table (6 combos); lock name stability/length; stale-lock reclaim + heartbeat mtime refresh + Release removes file | `run()` end-to-end; `computeKey`/`fileHashes`; lock **contention wait→acquire** and **timeout** (240 s const — untestable today); double-`Release()`; symbol flapping *during* `fullCompile`; `waitStableEgen`/`prepRoot`/`cleanRoot`; `restoreEgen`; `clearCompiledDir` guard |
| `refactor_test.go` (7): `TestCompilerHashOf`, `TestCompilerHashGate`, `TestStoreSnapshotRoundtrip`, `TestSchemaFieldConstants`, `TestEgenFingerprintIgnoresSymbolFile`, `TestRemapIDInBytes`, `TestRegistrationRemapPair` | Compiler-hash caching/invalidation/missing; `compilerHashGateOK` + `compilerHashOKForDir` (6 cases + meta-absent/no-hash/match/stale); `storeSnapshot` roundtrip + overwrite + no `.stage`/`.old-` leftovers; all `Schemas` field-number→name constants; egen fingerprint ignores symbol file; remap equal-length happy path + no-match; remap pair equal/remappable/shorter-blocked | Store **failure injection** (mid-copy failure, rename-failure rollback, retry path, `CompilerHash` auto-fill via `realExePath()`); prune keep-newest-3 semantics (see §1.6); remap missing/empty/unicode/longer-new cases; `remapIDInDir` on real tree |
| `serve_test.go` (1): `TestClosureBFS` (6 cases) | Transitive closure over `ScriptDepend`, cycles, unknown-start leaf, non-string entries ignored, nil/empty manifest | `tryMergeServe` (all gates), `mergeFromIso`, `loadManifest` ok/err, `graphID2Path`, `importedGIDs`, `findBlobKind`, `hasUnknownFields`, `enumIndexByName`, prop/event indexes, `setsEqualAny` |
| `merge_test.go` (1): `TestNormMemberID` (13 cases) | `:line:col` stripping edge cases | `collectPairs`, `transformGraph`, `genMaps`, `interfaceSetsEqual`, `msgVar/List/First/Packed` |
| `stubgen_test.go` (1): `TestStripComments` (8 cases + escaped-quote) | Line/block comments, string-literal preservation, unterminated block, EOF comment | `makeStubGen`, `scanEnumTypes`, `safeWitness`, `parseOutParams`, `splitParamsTop`, `parenSpan`, `matchBraceAt`, `defaultExpr`, `returnTypeOf`, `collapseWS` — i.e. the entire stub generator |
| `wire_test.go` (2): `TestWireRoundtrip`, `TestWireEmptyMsg` | Happy-path encode→decode→re-encode byte equality for Graph schema, unknown-field preservation, blob wrap/unwrap | Malformed input: truncated varint, over-long varint, bad wire types, length > remaining, truncated packed fields (decoder is 73–100%, all happy paths) |

**Per-function coverage extremes** (`go tool cover -func`, measured): 0% for `run`, `tryMergeServe`, `mergeFromIso`, `stageAndCompileStub`, `tryStubServeAttempt`, `runStubShadow`, `fullCompile`, `delegateCapture/Direct`, `prepRoot/cleanRoot`, `waitStableEgen`, `fileHashes`, `computeKey`, `latestPrevSnapshot`, `logShadow`, `restoreEgen`, `clearCompiledDir`, `regGateOK`, `regInputOK`, `registrationRemapBlocked`, `remapIDInDir`, `loadManifest`, `graphID2Path`, `importedGIDs`, `genMaps`, `collectPairs`, `transformGraph`, and every `stubgen.go` func except `stripComments`/`skipStringAt`. Near-100% islands: `symbolBad`, `registrationSuffix`, `regFingerprint`, `compilerHashGateOK`, `snapSymbolServeOK`, `diffHashes`, `normMemberID`, `stripComments`.

### 1.2 JS harnesses — `asar-patches/tests/harnesses/` (10 files, all exit 0, ~1.1 s total measured)

Each harness embeds a hand-copied snippet of patched chunk code + stubs, prints observed values, prints a `DONE` marker. **Critical weakness: no assertion library and no `assert` calls in any file.** 5 files (`startup`, `atlas_B/M/O`, `cachesever_diag`) have `.catch(... process.exit(1))` for *uncaught throws only*; the other 5 are synchronous print-only. A regression that flips a printed boolean from `true` to `false` still exits 0 — detection requires a human/grep over stdout, and nothing runs them today (`verify_all.py` doesn't; see §1.5).

| Harness | Patch area exercised | Cases printed (unchecked) | Notable uncovered branches |
|---|---|---|---|
| `harness_startup.js` | startup-cache `createScheme` (strict mode): stat-keyed cache hit, stat-change re-read (`reads should=1/2`), stat-throw bypass with 200 | hit / mtime-change / throw / body ok | >8 MiB no-cache path, >4096-entry clear, 404 on missing, content-type table |
| `harness_cachesever_diag.js` | cache-server `CACHEDIAG` logging: Range ignored (full body), torn-read s1≠s2 detection, stat-throw → `s1=-` | T1 diag / T2 range / T3 non-atlas silent / T4 throw / T5 torn | HEAD/404 paths, mime table, URL decode failures |
| `harness_atlas_B.js` | atlas-skip variant B: info.json unchanged + png exists + md5 match → skip crunch | B1 skip / B2 info-changed / B3 md5-mismatch / B4 png-missing / B5 new | Write-failure path, read-throw (vs mismatch) |
| `harness_atlas_M.js` | atlas-skip variant M: pvr-vs-png mtime gate | T1 forced-but-pvr-newer / T2 png-newer / T3 pvr-missing / T4 unforced-existing | Both-missing, stat-throw |
| `harness_atlas_O.js` | atlas-skip variant O: info.json equality gate | O1 skip / O2 changed / O3 png-missing / O4 no-info | — |
| `harness_dc_guard.js` | dc-guard (mtime+layout): spriteInfos count/layout match → skip full redraw | D1 skip / D2 source-newer / D3 count / D4 layout / D5 png-missing | Corrupt atlas.json JSON (catch→full-work) is the fallthrough, unprinted |
| `harness_dc_guard2.js` | dc-guard2 (md5-based): content hash match despite mtime | E1 skip / E2 content-changed / E3 layout / E4 no-md5Info | — |
| `harness_frame_guard.js` | frame-guard (GIF): fresh copy + frame count + atlas exists → cached | F1 cached / F2 stale / F3 count / F4 atlas-missing / F5 caller-flag | `ReaddirSync` throw |
| `harness_audio_guard.js` | audio-skip fast path: valid cache → skip without `CheckCacheUpToDate` call | A1 skip+0 calls / A2 source-newer / A3 webgl-missing / A4 info-older | Stat-throw (catch→check) |
| `harness_uptocheck2.js` | `CheckCacheUpToDate` patched (ED): mtime fast-path + snapshot md5 fallback + clean-on-stale | C1 up-to-date / C2 source-newer+clean / C3 output-missing / C4 no-snapshot | Corrupt `.info` JSON, `a===false` no-clean arg |

**Missing harnesses** (specs with no harness; from `asar-patches/specs/*.spec.json`, 15 active): `bus-else-parallel`, `mesh-parallel`, `mesh2collider-parallel`, `no-throttle`, `pvr-parallel`, `log-noise`, `warn-off` (7 — matches code-audit P0 item), plus `tier3-egd` (only `node --check`) and `scene-cow-p1`/`scene-gzip-stash-p2` (covered separately by `gen_cow_test.py`→`cow-test.mjs` in `verify_all.py`). Also: **snippet drift** — harnesses copy code text manually; nothing checks the embedded snippet still equals the spec's `replace` string.

`asar-patches/tests/test_asar_tooling.py` (stdlib unittest: `asar_io` parse/build/integrity/replacements + `validate_specs`) passes in 0.33 s measured but is **not wired into `verify_all.py`**.

### 1.3 Python sandbox scripts — `wrapper/tests/`

Canonical invocation for all: wrapper exe with `-i Assets -o Temp/UGCLanguage/compiled -e Temp/UGCLanguage/editorGen -s …/EditorGenSymbol.json -g -bnd -----------boundary----------- -d`, `LOCALAPPDATA` pointed at a test cache dir, verdicts read from `shadow-log.jsonl`.

| Script | Assertions? | Fixture/deps | What it actually proves |
|---|---|---|---|
| `stability_check.py` | **None** (prints verdict per run) | Hardcoded `BASE=C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf`, `projUi`, `subagents2/code-phase2/editorGen-good`, copies repo wrapper over `wrapper-test/release/fccompile_external.exe` (mutates staging dir) | S0 baseline / S1 HIT / S2 PASS on release binary — by eye only; exit 0 unless exception |
| `remap_test.py` | **None for outcomes** (only `assert` on fixture suffix length before spoiling) | Same hardcoded paths; modes A/B/C spoil the registration suffix in `editorGen-good` copy (equal-length only, hardcoded length-9 suffixes `eulk8cxax/ay`) and count old/new suffix hits in compiled blobs (printed, unchecked) | Cross-process suffix remap A/B/C — eyeballed counts |
| `run_sandbox_suite.py` | **Yes** — 8 steps, exit codes, verdict sets, manifest membership, backup/restore verify | Env-configurable (`FCC_WRAPPER_EXE/FIXTURE_DIR/TESTLOCAL/REAL_EXE/EDITORGEN_GOOD`) but defaults still Temp `projUi`; stages wrapper+real exe (+ `.fcc/.json/.bytes` siblings) beside fake… real compiler; needs `editorGen-good` snapshot or verdicts drift; per-run timeout 900 s | baseline→edit(.fcg)→touch(.prefab⇒full)→edit→add-clone(PASS/HIT+in manifest)→delete-clone(fallback/HIT)→syntax-error(exit≠0)→restore. Steps 2/4 accept `fallback-*` (documented nondeterminism: per-generation compiler IDs make name-pairing flaky, README-tests.md) |
| `soak_test.py` | **Yes** — per-cycle exit/verdict, fail-fast, restore | Same deps as suite; `--cycles` (def. 20), `--seed` (def. 42); ops: comment / prefab(≤2) / create_clone / delete_clone(≤1) | ≤4 full compiles ⇒ <10 min expected; verdict distribution printed |
| `phase12_bigprobe.py`, `phase12_bodyprobe2.py`, `phase12_newfile4.py`, `phase12_nocaptest.py` | None (historical probes, docstrings say superseded) | Same hardcoded Temp layout; `nocaptest` = baseline + 15-file simultaneous edit + BigDecimal | Archaeology only — archive, do not port |

`fixtures/bootstrap_fixture.py` (repo root) already exists and is sound: copies `Assets/`, `Libraries/`, `fcconfig.json` from a template project with empty `Temp/UGCLanguage/{editorGen,compiled}`, dry-run by default. It solves *real-compiler* fixture regeneration but not determinism (still needs real exe + a captured `editorGen-good`) — the mini-fixture in §2.7 complements it.

### 1.4 `scripts/verify_all.py` — current steps and defects

Current: `go vet` → `go test ./...` (no `-cover`, no `-count=1`) → `validate_specs.py` → unless `--skip-asar`: `build_asar.py --exclude cache-server-v2 --out out-spec2/app.verify.asar`, SHA-compare vs manifest, `gen_cow_test.py` + `node cow-test.mjs`, `node --check` on 6 hardcoded extracted chunk paths **if they exist**.

Defects:
1. **Broken pin (release-blocking):** line 28 reads `["artifacts"]["app_asar_final4"]["sha256"]`. Current `VERSION=1.0.15`, manifest keys are `fccompile_wrapper`, `app_asar_final12` → `KeyError` after the build step. Step label also says "final3". And `scripts/build_all.py` still writes `app.final4.asar`/`app_asar_final4` — so `build_all` would *regress* the manifest away from the shipped final12 lineage. Pin source-of-truth must be unified (§3).
2. Build relies on `build_asar.py` default base search; stock SHA (`d3105967…`, manifest `stock.app_asar.sha256`) is never asserted in verify (build_all asserts prefix only).
3. `node --check` list is hardcoded chunk filenames with silent skip-if-missing — a spec adding/renaming a chunk silently loses syntax coverage.
4. Missing entirely: JS harnesses (10), `test_asar_tooling.py`, `gofmt -l` (currently clean), `go test -cover` gate, `py_compile` of scripts, wrapper-build reproducibility vs manifest `fccompile_wrapper.sha256`, any sandbox lane (fake or real).

### 1.5 Gap matrix vs critical paths

| Critical path | Existing coverage | Gap / risk |
|---|---|---|
| **Serve gates** (`run()` HIT switch + merge preconditions, `regGateOK`/`regInputOK`/`compilerHashOKForDir` integration) | Unit: `compilerHashGateOK`, `snapSymbolServeOK`, `registrationSuffix` tables. Sandbox: steps 1–6 happy paths (real compiler) | `run()` 0%; gate *reason strings* (`hit:cwd/symbol-bad/compiler-hash/reggate/regid-length/egen-fingerprint/manifest-load`, `merge:no-prev/…`) never asserted; `regInputOK`/`regGateOK` 0% as units; no test that a *single* failing gate flips serve→full (monotonicity) |
| **`tryMergeServe` eligibility gates** (deleted⇒`fallback-added-deleted`, added non-.fcg⇒`fallback-added-contract`, no-change⇒`fallback-nochange`, contract semantic⇒`fallback-assembly-changed`, special flags `-m/-k/-beta/-c`⇒`fallback-special-mode`, prev-manifest load, changed-not-in-prev, StringCollection mismatch, stub-semantic classification incl. `fallback-manifest-*` prefix family) | Sandbox steps 2/5/6 indirectly; verdict nondeterminism documented | Function 0%. Every `fallback-*` verdict in `verdict.go` (35 constants) has no unit test; stub semantic-vs-retryable classification (serve.go ~468–501) untested |
| **`mergeFromIso` pair gates** (interface-changed, unknown-field, conflicts, pair-unstable/name-mismatch for sigtype/vartype/defparam/rtype/event/enum spaces, blob-missing, unmapped, manifest shape family) | None in Go; sandbox step 2/5 sometimes PASS | 0%. This is the correctness core of prev-space serving — a wrong pair/home-space mapping serves corrupted graphs silently |
| **Lock contention** | Stale reclaim + heartbeat + release (unit) | Live-holder wait→acquire-after-release untested; **timeout path untestable** — `lockWaitTimeout=240s` is a const (precedent: `lockHeartbeatInterval` already a `var` for tests); `lock-timeout-fallback` verdict path in `run()` untested; heartbeat-vs-Release race; double Release panics (close closed channel) |
| **Hash retry** (`fileHashes` incomplete → 3×700 ms retry → `hash-incomplete` verdict → uncached full compile) | None: `fileHashes`/`computeKey` 0% | No test for unreadable/locked input mid-walk, `.meta` sidecar hashing, `;`-split multi-`-i`, key sensitivity to Libraries/fcconfig/args/cwd, map-order independence |
| **symbolBad races** | `symbolBad` 100% (7 cases), `waitGoodSymbol` 2 cases | `waitStableEgen` 0% (feeds `prepRoot`); bad-at-store→flagged `SymbolBad`→next-spawn HIT integration (only the pure predicate is table-tested); flapping good→bad→good during compile; editor rewrites symbol after our exit (2 s recheck in `run()`) |
| **Manifest corruption** | `closureBFS` tolerates nil; sandbox never corrupts | `loadManifest` wrong-type/truncated/empty-`{}`/missing-section files 0%; HIT `manifest-load`/`copy-manifest-load` gates; merge manifest-shape gates; swapped `GraphID2Path` types. Note `symbolBad` truncated-case exists but that's the *symbol* file, not `ScriptManifest.json` |
| **Arg-parsing delegate table** (`run()` inline parser: valueFlags `-i/-o/-e/-s/-bnd/-c/-agent/-session`, bool `-d/-g/-k/-m/-beta`, delegate-on `-h/--help/-help/-ver/-agent/-session/-elog`/unknown-dash/positional/missing-value) | None (parser is inline in `run()`, 0%); real compiler flag table known from `compiler-deep-dive.md` §3.4 (`-ver`→`1.13.1` exit 0, `-h` exit 1…) | Suspicious entries to pin by tests first, then decide: `-elog:false` dead map entry; `-c` treated as *value* flag (consumes next arg) though real `-c` is boolean "collect string" — if editor ever passes bare `-c`, wrapper eats the following flag as its value; `-agent/-session` are in valueFlags but intercepted earlier as delegate-direct (dead). Special-mode gate uses `hasFlags["-c"]` — semantics must be pinned |
| **Remap length edge** | Pair: equal / equal-length-diff / shorter-new. Bytes: 1 happy + no-match | Missing file / empty suffix / exact-prefix-no-suffix on either side; **longer** new suffix; unicode suffix (suffix scan stops at first non-[A-Za-z0-9_-] byte → truncated ID → silent no-remap); `remapIDInBytes` with unequal lengths has **no guard** (relies on callers in `serve.go:706/1407` + HIT path checking `regBlocked` first) — a future caller bug corrupts `.fccb` offsets; empty `oldID` (`bytes.ReplaceAll` with empty needle inserts everywhere) |
| **Snapshot pruning** | Indirect: roundtrip test asserts no `.stage`/`.old-` leftovers after overwrite | `pruneOldSnapshots` keep-newest-**3**-per-cwd, other-cwd preservation, just-stored-always-kept (even with oldest/empty `Time`), corrupt-meta dirs skipped-not-deleted, `.stage`/`.old-` sweep on prune — none asserted. `latestPrevSnapshot` 0% (newest-by-Time, exclude-key, cwd filter) |
| **Store atomicity** | Roundtrip + overwrite (68.9% of `storeSnapshotOnce`) | Mid-copy failure (missing `outAbs`, locked file) leaves previous snapshot intact? Rename-failure rollback (park→rename-back) untested; `storeSnapshot` 500 ms retry + `store-failed` verdict; `CompilerHash` auto-fill branch; crash-between-park-and-rename simulated state; partial stage dir visibility to concurrent `loadMeta` |

Additional untested risk surfaces: `prepRoot/cleanRoot` (copies editorGen `.fcc` to project root, must restore/remove exactly — data-loss class), `restoreEgen` (`RemoveAll(dst)` then copy — destructive on failure), `clearCompiledDir` base-name+manifest guard, `fullCompile` stream-error retry (`new file stream error` substring → 1 s/2.5 s backoffs, output accumulation), `normalizedContractHashes` (plural collector), `logShadow` JSONL append, `stubServeEnabled` env semantics, `genMaps`/`enumIndexByName` duplicate-enum-name ambiguity.

---

## 2. Fake-compiler contract harness (design)

### 2.1 Principles & key constraint

- **It must be a Windows PE executable.** The wrapper locates the real compiler strictly as a sibling of its own exe — `fccompile_external.real.exe` (primary) or `fccompile.exe` (fallback) (`serve.go: realExePath()`, `main.go run()`); there is **no env override**. A `.py` script cannot be `exec.Command`-ed on Windows. → Implement the fake in **Go**, built to `<stage>/fccompile_external.real.exe` and staged beside a copy of the wrapper (reuse the staging logic already in `run_sandbox_suite.py: resolve_wrapper()` — it copies wrapper + real exe + `.fcc/.json/.bytes` siblings when no sibling exists).
- **Reuse the wrapper's wire codec by file copy, not by import.** `wire.go`+`schemas.go` are `package main`; the fake lives in its own dir (`wrapper/tests/fakecompiler/`) as `package main` with verbatim copies of those two files (plus a header comment "copied from ../../wire.go — keep in sync; guarded by TestWireRoundtrip parity run"). This makes fake blobs byte-valid for `decodeMsg(..., "Graph"/"Assembly")` and lets merge paths be exercised. Sync risk is acceptable and detectable (verify step runs both binaries' roundtrip tests).
- **Deterministic by default; nondeterminism opt-in per scenario** (per-invocation generation IDs, suffix spoiling, delays). All nondeterminism is env-controlled and logged.
- **Assertions are count-based, not wall/verdict-only.** Every fake invocation appends one JSONL record to `$FCC_FAKE_LOG`; the driver asserts invocation *counts per context* (HIT ⇒ 0 new invocations; PASS ⇒ exactly the iso/stub invocations; fallback ⇒ full-compile invocation present). This removes the documented PASS-vs-fallback flakiness of the real-compiler suite.
- No real compiler, no Temp fixtures, no editor. Everything generated inside the repo work area (§2.7).

### 2.2 CLI contract — three invocation contexts

The fake must accept the real compiler's flag surface (`-i -o -e -s -g -bnd -d` canonical; hidden: `-h/-ver/-agent/-elog/-session/-c/-k/-m/-beta` per `compiler-deep-dive.md` §3.4) because the wrapper invokes it in three distinct contexts:

| Context | Caller in wrapper | Args / cwd | Fake obligations |
|---|---|---|---|
| **A. Delegate-direct** | `delegateDirect()` when parser bails (unknown flag, positional, `-h/-ver/-agent/-session/-elog`, missing value, or any of `-i/-o/-e/-s` empty) | Original args untouched, project cwd, stdio attached | Echo behavior per mode table (§2.4); `-ver`→print `1.13.1-fake` exit 0; `-h`→usage to stdout/stderr exit 1 (mirroring real). Must **not** require canonical args |
| **B. Full compile** | `fullCompile()`→`delegateCapture()` (also lock-timeout/hash-incomplete fallbacks) | Canonical editor args, project cwd; wrapper ran `prepRoot` first (editorGen `*.fcc` copied to project root, restored after) | Produce `compiled/` + rewritten `editorGen/` (§2.3); stdout/stderr captured verbatim into snapshot (`stdout.bin`/`stderr.bin`) and replayed on HIT; stream-error retry semantics (§2.4) |
| **C. Isolated/stub compile** | `tryMergeServe` iso path and `stageAndCompileStub()` | Synthesized args `-i Assets -o compiled -e Temp/UGCLanguage/editorGen -s …/EditorGenSymbol.json -g -bnd <bnd> [-d]`, cwd = fresh iso/stub staging dir containing only closure sources (+ added files, all `.fcc/.fcgt` contracts, `Libraries/`, `fcconfig.json`, editorGen copy, root `.fcc` via `prepRoot`) | Must work with a *subset* source tree; assign generation-local IDs from seed (§2.3); emit `StringCollection.json` identical to prev generation unless drift mode says otherwise |

### 2.3 Output contract (what "compiled" means to the wrapper)

Given `-i <inDirs: ';'-separated> -o <outDir> -e <egenDir> -s <symbolPath>` (paths may be relative; `-o`/`-e` in iso context are `compiled` / `Temp/UGCLanguage/editorGen`):

1. **`<outDir>/ScriptManifest.json`** — JSON object with at least:
   - `GraphID2Path`: `{gid: "./Assets/.../X.fcg"}` for every `.fcg` under `-i` (wrapper inverts this; `g2p`).
   - `ScriptDepend`: `{gid: {"Scripts": [gid,…]}}` from `import "…"` lines resolved relative to the importing file (wrapper's `closureBFS`/`importedGIDs` semantics).
   - Fidelity extras (empty but present, mirroring a real manifest sample): `ModuleDepend: []`, `ForceExportScripts: {}`, `ElementEnumValueIDs: {}`.
   - GIDs: deterministic function of `(FCC_FAKE_GEN_SEED, generation counter, relPath)` — e.g. base64 of `seedprefix + "./"+relPath` truncated/padded like real GIDs (real GIDs decode to a constant prefix + `./Assets/…` path). `GEN_MODE=per-invocation` increments the counter (state file, §2.6) so each invocation mints a *new generation* — this is what makes merge pairing-by-name testable.
2. **Graph blobs** — one per `.fcg`, filename must satisfy `findBlobKind(dir, rel, assembly=false)`: filename (no `.fccb` suffix) base64-std-decodes (after padding to mult-of-4) to a string containing `./`+rel or equal to rel. Proposed fake scheme: `base64("FK01" + "./Assets/.../X.fcg")` (strip padding? keep canonical — decoder pads anyway). Content: `wrapBlob(encodeMsg(Graph))` with at minimum: field 1 = `./`-rel path ID string, field 5 = graph name parsed from `graph <Name> {`, one Rule (field 2) whose FuncCaller carries a generation-local ID derived from seed, one VarDef (field 3) with TypeID from a small stable registry (so `sigtype/vartype` pair gates see identity pairs by default). **Embed the current registration ID** as a schema-valid string value inside the graph (e.g. a VarDef `Value.StringValue`), never as trailing raw bytes and never as unknown fields (`hasUnknownFields` would trip `fallback-unknown-field`).
3. **Assembly blobs** — `<same naming scheme>.fccb` (at least one, named for a contract/assembly pseudo-path): `wrapBlob(encodeMsg(Assembly))` with `CustomTypeMap` (TypeMap entries so `genMaps`/`propNameIndex` work: a couple of types incl. one component with props) and `CustomEnumData` (one enum, e.g. `EResKey`-adjacent fixture enum, with valued items). Also embed registration ID here. Drift modes alter IDs/names in these blobs (§2.4).
4. **`<outDir>/StringCollection.json`** — deterministic bytes derived from source string literals; identical across generations by default (iso gate compares byte-equality vs prev); `drift` mode perturbs it.
5. **`<egenDir>/`** — rewrite `EditorGenSymbol.json`: preserve the incoming registration ID (prefix+suffix) and ERes items with non-empty `Value`s (⇒ `symbolBad==false`), keys in "compiler order" (deliberately different from the fixture's "editor order" so `egenFingerprint`-ignores-symbol and canonical-hash paths are exercised). Write `EditorGenLib.fcc` stream placeholder(s) (content = hash of contracts) — these are what `prepRoot` copies to project root; fake must tolerate their presence at root (mode `require-root-fcc` fails if absent, to test `prepRoot` integration).
6. **Stdout/stderr/exit** — per mode table. Default `ok`: exit 0, stdout = deterministic warning lines (`warn: <rel>: unused import` style, one per `FCC_FAKE_WARN_LINES` or per-file rule), stderr empty. Captured output must be byte-stable for identical inputs (HIT replay assertion).

### 2.4 Behavior matrix (env-driven; no new CLI flags — wrapper passes none)

All knobs are env vars read by the fake only (`FCC_FAKE_*`), so the *wrapper* invocation stays byte-identical to production. Driver sets them per run/scenario.

| Env | Values (default) | Effect |
|---|---|---|
| `FCC_FAKE_MODE` | `ok` (def) · `syntax-error` · `stream-error` · `partial` · `slow` · `no-manifest` · `corrupt-manifest` | `syntax-error`: exit 1, stderr `error: <file>:…`, write nothing (or partial per `partial`). `stream-error`: exit 1 with `new file stream error: …` in stderr for first `FCC_FAKE_STREAM_ERROR_TIMES` invocations (state counter), then ok — exercises `fullCompile` backoff retry (1 s + 2.5 s ⇒ scenario budget ≥4 s). `partial`: write half the blobs/manifest truncated, exit 1. `slow`: sleep `FCC_FAKE_SLEEP_MS` before writing (lock-contention scenario). `no-manifest`/`corrupt-manifest`: exit 0 but omit/truncate `ScriptManifest.json` (next-run HIT `manifest-load` gate) |
| `FCC_FAKE_EXIT` | int (mode-dependent) | Force exit code override (e.g. syntax-error⇒2) |
| `FCC_FAKE_STDOUT` / `FCC_FAKE_STDERR` | literal text or `@path` | Replace mode's default streams (HIT replay byte-equality tests) |
| `FCC_FAKE_SLEEP_MS` | `0` | Pre-write delay (also used with symbol delay below) |
| `FCC_FAKE_SYMBOL_MODE` | `preserve` (def) · `spoil-suffix` · `bad-eres` · `truncated` · `missing` · `delayed-good` | `spoil-suffix`: rewrite symbol with suffix from `FCC_FAKE_SPOIL_SUFFIX` (must be set; driver asserts length relations). `bad-eres`: ERes items all `""` ⇒ `symbolBad==true` at store ⇒ snapshot stored flagged. `truncated`: write half the JSON. `missing`: delete symbol. `delayed-good`: write bad symbol, then good after `FCC_FAKE_SYMBOL_DELAY_MS` from a goroutine (races `waitGoodSymbol` 6 s pre-check / 2 s post-check; delays ≫ timeouts use the seam in §5) |
| `FCC_FAKE_GEN_SEED` | `1` | Base seed for GIDs/IDs/blob bytes |
| `FCC_FAKE_GEN_MODE` | `stable` (def) · `per-invocation` | Counter++ per invocation ⇒ new generation IDs each compile (real-compiler-like drift) |
| `FCC_FAKE_ISO_DRIFT` | `none` (def) · `pair-unstable` · `name-mismatch` · `interface-changed` · `unknown-field` · `enum-missing` · `conflicts` · `blob-missing` | Applied when producing graph/assembly blobs (intended for context C): respectively — flip a stable-registry ID (sigtype pair ⇒ `fallback-pair-unstable`); rename a custom (≥100000) type ⇒ `…-pair-name-mismatch`; add a FuncCaller/VarDef field ⇒ `…-interface-changed`; emit an unknown field number ⇒ `…-unknown-field`; drop enum from CustomEnumData ⇒ `…-enum-missing`; map same iso ID to two prev IDs ⇒ `…-conflicts`; omit a changed graph's blob ⇒ `…-blob-missing` |
| `FCC_FAKE_MANIFEST_MODE` | `ok` (def) · `missing` · `truncated` · `wrong-types` · `empty` | `wrong-types`: `GraphID2Path` as array, `ScriptDepend` as string, etc. (corruption battery, §4). `empty`: `{}` |
| `FCC_FAKE_STRINGCOLLECTION` | `ok` (def) · `mismatch` · `missing` | ⇒ `fallback-stringcollection` in iso/stub gates |
| `FCC_FAKE_STATE` | abs path | JSON state file `{counter, streamErrorsSeen}`; default `<exeDir>/fakecompiler-state.json` (staged dir is per-scenario, so default is isolated) |
| `FCC_FAKE_LOG` | abs path (JSONL append) | One record per invocation: `{ts, args, cwd, mode, gen, exit}` — the driver's assertion source |

### 2.5 Per-session registration suffix (editor JS behavior)

Ground truth (measured in repo docs): the editor mints the suffix in JS as
`"EDITOR_GEN_RESOURCE_REGISTERATION_ID" + Math.random().toString(36).substr(2,9)`
(`docs/measurements/PHASE1-2-MEASUREMENT.md` §29, editorview/GD chunk). Consequences the fake must reproduce:

- Charset is **[0-9a-z] only** (base-36), length **≤ 9, variable** — `toString(36)` drops trailing zeros, so lengths 1–9 all occur; equal-length cross-session remaps are therefore *usually* available but length-blocked remaps are a real production case, not a corner contrivance.
- The **editor** mints; the **compiler preserves** (it receives the symbol via `-s`, and its rewritten form differs in key/array order — hence `symbolCanonicalHash`). So the fake's default is `preserve`; "minting" happens in the *fixture generator* (simulating the editor, §2.7) and in `spoil-suffix` mode (simulating a new editor session appearing between baseline and serve).
- Driver-level session simulation = three knobs only: (a) fixture symbol suffix (editor session 1), (b) rewrite fixture symbol suffix before run N (editor session 2, same or different length), (c) `FCC_FAKE_SYMBOL_MODE=spoil-suffix` (compiler-side rewrite). No RNG anywhere: suffixes are explicit driver-chosen strings, so equal-length vs length-blocked is chosen deliberately per scenario.

### 2.6 State & invocation log

State file (counter/stream-errors) lives beside the *staged fake exe* by default; driver may override with `FCC_FAKE_STATE` to share/inspect. Log (`FCC_FAKE_LOG`) is append-only JSONL; driver snapshots line count before each wrapper run and asserts on the delta (count + contexts inferred from `cwd`: project dir ⇒ full/delegate, `…/shadow-iso-…` or `…/shadow-stub-…` ⇒ iso/stub). Writes are best-effort (log failure must never fail a compile).

### 2.7 Fixture generation inside the repo (`fixtures/`)

Committed (tiny, hand-readable):
```
fixtures/mini-project/
  fcconfig.json                 (minimal object)
  Assets/Scripts/Components/Client_A.fcg     (graph A, imports B)
  Assets/Scripts/Components/Client_B.fcg     (graph B, imports contract)
  Assets/Scripts/Triggers/Server_C.fcg       (graph C; clone source for add-file scenario)
  Assets/Contracts/Contract_K.fcc            (contract; comment-only vs semantic edit targets)
  Assets/Scenes/Main.scene  Assets/Prefabs/P.prefab  Assets/UI/U.ui   (registrable placeholders)
  Libraries/Test.library        (placeholder bytes; computeKey hashes it)
```
Generated per scenario by `fixtures/gen_fixture.py --target <tmp> --suffix <sfx> [--egen-order editor|compiler]` (new script; reuses no Temp paths):
- copies `mini-project/` to target;
- creates empty `Temp/UGCLanguage/compiled/`;
- writes `Temp/UGCLanguage/editorGen/EditorGenSymbol.json` in **editor order** (good per `symbolBad`: one `EResKey` graph with valued items + `ID = prefix+<sfx>` as the *first textual occurrence* of the prefix — `registrationSuffix` takes the first match) and `EditorGenLib.fcc` placeholder stream.
Driver copies the generated tree per scenario (fresh `t.TempDir`-equivalent under `<work>/`), so scenarios never mutate the committed fixture and parallel runs are safe. `bootstrap_fixture.py` + real compiler remain the opt-in "full" lane (§3) — the fake lane never needs `editorGen-good`.

### 2.8 Sandbox driver design (`wrapper/tests/sandbox_fake.py`, new)

Mirrors `run_sandbox_suite.py` structure (config from env/flags, staging, in-memory backups, verdict table) but: builds wrapper+fake via `go build` into `<work>/stage`, points wrapper at fixture via `cwd`, sets **`FCC_CACHE_DIR=<work>/cache-<scenario>`** (absolute — supported by `run()`; cleaner than the `LOCALAPPDATA` hack the real suite needs), sets `FCC_FAKE_LOG/STATE` per scenario, `FCC_WRAPPER_DEBUG=1`. Default per-run timeout 60 s (fake compiles are ms; stream-retry scenario needs ≥4 s). Assertions per step: exit code, shadow verdict (exact where deterministic — the point of the fake), fake-invocation delta, manifest membership, registration-ID presence/absence in compiled blobs (byte scan), snapshot-dir invariants where relevant.

Scenario table (each row = one gate from §1.5):

| # | Scenario |expect (deterministic)|
|---|---|---|
| F1 | baseline (empty cache) | exit 0; verdict `baseline-stored`; fake delta = 1 full (context B); manifest lists A/B/C |
| F2 | no-change rerun | verdict `HIT`; fake delta = **0**; stdout/stderr byte-equal to F1 captured streams |
| F3 | cross-session same-length suffix (rewrite fixture symbol, len equal) | verdict `HIT` with `regRemapped=true`; blobs contain new ID, zero old-ID hits; editorGen restored from snapshot then remapped |
| F4 | cross-session different-length suffix | no serve; full compile (fake delta ≥1 B); next rerun HITs (new snapshot stored) |
| F5 | comment-only `.fcg` edit | verdict `PASS` (stable seed) or `fallback-*` **only** in drift variants — with `GEN_MODE=stable`+`ISO_DRIFT=none` it must be PASS deterministically; edited graph in manifest |
| F6 | `.fcg` edit + `ISO_DRIFT=pair-unstable` | verdict `fallback-pair-unstable`; output still correct via full compile (manifest contains edit) |
| F7 | `.fcg` edit + `ISO_DRIFT=interface-changed` (semantic stub verdict ⇒ skip full-iso) | verdict `fallback-interface-changed`; fake delta shows stub attempt, no full-iso |
| F8 | touch `.prefab` (append newline) | full compile every time (reg gate); verdict ≠ PASS/HIT; `RegHash` in new meta differs |
| F9 | touch `.ui` content only (same path set, symbol unchanged) | Still HIT/PASS-eligible per reg3 semantics (path-set fingerprint) — pins current semantics |
| F10 | add cloned `.fcg` (B2) | verdict PASS/HIT + clone in `GraphID2Path` (real-suite step 5 parity) |
| F11 | delete a `.fcg` | verdict `fallback-added-deleted` → full compile |
| F12 | contract comment-only edit | PASS-eligible (normalized hash equal) |
| F13 | contract semantic edit (`x=1`→`x=2`) | verdict `fallback-assembly-changed` → full compile |
| F14 | special-mode arg (`-m` appended) | verdict `fallback-special-mode` → full compile via fake (fake accepts `-m`) |
| F15 | syntax error (fake `MODE=syntax-error`) | wrapper exit ≠ 0; **no new snapshot stored** (rerun with mode ok HITs the F1 snapshot) |
| F16 | stream-error×2 then ok | exit 0; fake delta = 3 B-invocations; wrapper stderr contains retry log lines (`FCC_WRAPPER_DEBUG=1`) |
| F17 | symbol `bad-eres` at baseline | exit 0, snapshot stored with `SymbolBad=true` (`full-stored`, `symbolBadAtStore`); fix symbol (same generation) → HIT allowed (`snapSymbolServeOK` integration) |
| F18 | symbol `delayed-good` (300 ms) | pre-compile `waitGoodSymbol` recovers; verdict normal baseline/HIT (no `hit:symbol-bad` reason) |
| F19 | manifest corrupt at baseline (`MANIFEST_MODE=truncated`), mode→ok, rerun | run2: HIT gate `hit:manifest-load` → full compile → run3 HITs clean snapshot |
| F20 | lock contention: run1 with `SLEEP_MS=4000` in background; run2 same cwd/cache immediately | run2 waits (lockMs > 0 in its shadow record… note: records are written by winner/loser paths — assert on fake delta: total B-invocations across both runs == 1, run2 exit 0 with HIT-or-waited verdict); no `lock-timeout-fallback` |
| F21 | delegate-direct battery: args `-ver`, `-h`, unknown flag, positional, missing `-o` value | wrapper exit == fake exit; fake log shows context A; **no cache dir created** |

### 2.9 Implementation order for §2

1. Spike (½ day): add `fakecompiler` with copied `wire.go`/`schemas.go`; verify blob filenames satisfy `findBlobKind` against a hand-built mini manifest (unit-run the wrapper's own `findBlobKind` logic via a tiny Go test in the fake dir), and validate one real-compiler blob listing if a fresh real compile is available (naming parity is *not* required — wrapper-readability is).
2. `fixtures/mini-project/` + `gen_fixture.py`; fake contexts A/B + modes `ok/warn/syntax-error/stream-error/manifest/symbol-preserve/spoil`.
3. `sandbox_fake.py` F1–F5, F8, F10, F15, F21 (the HIT/remap/baseline spine).
4. Context C + drift modes → F6, F7, F11–F14, F17–F20.
5. Retire `stability_check.py`/`remap_test.py` into F-scenarios above (keep files as thin deprecated wrappers printing a pointer, or delete after parity — decision at implementation time); archive `phase12_*.py` under `tests/archive/` with a README note.

---

## 3. One-command verification — `scripts/verify_all.py` v2 (design)

### 3.1 Principles

- **Default lane is offline & deterministic** (no live install, no Temp fixtures, no real compiler). Real-compiler soak/acceptance stay opt-in (`--real-sandbox`), mirroring `asar-patches/acceptance/` being a manual live-install procedure.
- **Fail-fast per step, continue collecting others** (current behavior) — but every step prints duration and writes its tail to a log file; final summary is machine-greppable.
- **Pin logic fixed first:** expected asar SHA is read *dynamically* — from `releases/v<VERSION>.json` take the (single) `app_asar_*` artifact's `sha256` + `file`, and assert `stock.app_asar.sha256` against the `--base` actually used. `build_all.py` must be aligned in the same change (write the key/artifact name it actually builds — currently `final4` vs shipped `final12` lineage) or the manifest must record build args; until then verify uses recorded manifest values only, never hardcoded keys. (Design decision: manifest gains `build: {exclude: [...], base_sha256}` going forward; verify falls back to `exclude=["cache-server-v2"]` for v1.0.15.)
- Durations below: **(M)** = measured on this machine 2026-12-11; **(E)** = estimate/budget to be confirmed on first v2 run (step reports actuals thereafter).

### 3.2 Steps (exact commands, cwd, budget)

| # | Step | Command (cwd) | Budget | Skip flag |
|---|---|---|---|---|
| 0 | Preflight: print `go/node/python --version`; assert `VERSION` file and `releases/v<VER>.json` parse; assert no step writes outside repo except `<work>` | internal | <1 s (E) | — |
| 1 | `gofmt` (expect empty list) | `gofmt -l fccompile-wrapper` (root) | ~0.2 s (E; currently clean) | — |
| 2 | `go vet` | `go vet ./...` (fccompile-wrapper) | 1–3 s (E) | — |
| 3 | `go test` + coverage gate | `go test -count=1 -coverprofile=<work>/cover.out ./...` + `go tool cover -func=` summary line; **fail if total < floor** (floor starts at measured 14.9%, stored in-script as `COVER_FLOOR`, ratcheted up only) | 1.5–2.1 s (M) | — |
| 4 | `validate_specs` | `python asar-patches/tools/validate_specs.py` (asar-patches) | 0.1 s (M, 15 specs OK) | — |
| 5 | `asar tooling unittest` | `python -m unittest discover -s asar-patches/tests -p test_*.py` (root) | 0.33 s (M) | — |
| 6 | `py_compile` all repo scripts/tools/tests | `python -m py_compile scripts/*.py asar-patches/tools/*.py … tests/*.py` | ~0.5 s (E) | — |
| 7 | JS harnesses ×10 | `node asar-patches/tests/harnesses/<f>.js` each; require exit 0 **and** expected `DONE` marker **and** (after hardening) zero `should`-mismatch lines — runner holds an expect-table `{file: [requiredSubstrings, forbiddenSubstrings]}` (e.g. `dcShould0` must not appear with `dc0=1`… concretely: forbid `=false` … see §3.4 note) | ~1.1 s total (M, 88–263 ms each) | `--skip-harnesses` |
| 8 | ASAR rebuild-check vs pinned SHA | resolve stock (assert sha == manifest `stock.app_asar.sha256`, full 64-hex); `python asar-patches/tools/build_asar.py --base <stock> --exclude cache-server-v2 --out <work>/app.verify.asar` (asar-patches); sha256(out) == manifest asar artifact sha | (E) measure first run; budget 120 s — 70 MiB asar, pure-Python repack+extract | `--skip-asar` (existing flag, keep) |
| 9 | `node --check` extracted chunks | walk `<work>/extracted/**/*.js` (build_asar extraction dir), `node --check` each; **fail if 0 files found** | ~0.1 s/file (E) | with `--skip-asar` |
| 10 | COW test | `python asar-patches/tests/gen_cow_test.py` + `node asar-patches/out-spec2/cow-test.mjs` (paths as today) | <2 s (E) | — |
| 11 | Fake-compiler sandbox | build wrapper+fake (`go build -trimpath -ldflags "-X main.wrapperVersion=<VERSION>"`); `python wrapper/tests/sandbox_fake.py --work <work>` (scenarios F1–F21 subset per §2.9 staging) | target <30 s total (E; stream-retry scenario alone ≥4 s by design) | `--skip-sandbox` |
| 12 | (opt-in) Fuzz smoke | `go test -run=NONE -fuzz=Fuzz<each> -fuzztime=20s ./...` per target (§4) | ~20 s×targets (E) | `--fuzz` off by default |
| 13 | (opt-in) Real sandbox | existing `run_sandbox_suite.py` (+ `soak_test.py --cycles N`) against Temp projUi + real exe | minutes (M-typical: suite <10 min, soak <10 min per README-tests) | `--real-sandbox` off by default |

`--fast` = steps 0–7 + 10 (no asar rebuild, no sandbox): target <10 s. Default (no flags) = 0–11 incl. asar: target <3 min on this machine class, dominated by step 8 (measure & record on first run; if >120 s, split `--skip-asar` guidance in output).

### 3.3 Failure reporting format

Per step (stdout, flushed):
```
== go-test-cover == 2.1s
PASS go-test-cover (coverage 14.9% >= floor 14.9%)
== harness_atlas_B == 0.1s
FAIL harness_atlas_B exit=0 marker=HARNESS-B DONE forbidden='dc0=1' log=.test-work/verify/2026-12-11T…/harness_atlas_B.log
  tail: B1 unchanged dc0=1 write0=0 ver=1 | HARNESS-B DONE
```
Final block:
```
SUMMARY 11/12 steps passed in 187.4s
FAIL: asar-rebuild-sha (got … ≠ manifest v1.0.15 app_asar_final12 …)
artifacts: .test-work/verify/<ts>/ (*.log, cover.out, app.verify.asar on mismatch only)
RESULT: FAIL (1)
```
Exit codes: `0` all pass · `1` step failure(s) · `2` preflight (missing tool/pin/stock) · `3` pinned-SHA mismatch (distinct: means tree ≠ release, not a test bug — release-blocking class). `--json <path>` additionally writes `{steps:[{name,status,dur_s,detail}], coverage, sha:{expected,got}, total_s}` for CI. Work dir: repo-local `.test-work/verify/<timestamp>/` (gitignored; never the global Temp fixture paths). Steps never abort the battery except preflight; later steps that depend on a failed step's output (9 after 8) report `SKIP (dependency)` rather than silent pass — replacing today's silent-skip-if-missing.

### 3.4 Harness hardening prerequisite (small, do with step 7)

Runner-side expect-tables (no harness edits needed initially): required = `DONE` marker; forbidden patterns derived from each harness's own printed `should` names is fragile — preferred minimal harness edit: add a tiny `eq(actual, expected, label)` helper that prints `FAIL <label>` and sets `process.exitCode=1` (keeping the print style). Until harnesses are hardened, step 7 passes on marker+exit only and the summary must say so (`harnesses: marker-only (unhardened)`).

---

## 4. Fuzz / property test targets

Go native fuzzing (`testing.F`) + generator-based property tests. Seeds committed under `wrapper/testdata/fuzz/<Target>/`. Default verify lane runs seeds as unit tests (`go test` runs fuzz corpus regression); `--fuzz` (§3 step 12) does timed fuzzing. Each target lists the property that must hold for **all** inputs — a violation is a bug report with a minimized corpus entry.

| # | Target (funcs) | Generator / seeds | Properties (must hold) |
|---|---|---|---|
| Z1 | **Arg parsing** — requires extracting `run()`'s inline parser into `parseWrapperArgs(args) (vals, hasFlags, delegateDirect bool)` (behavior-preserving refactor, precondition for Z1/Z7) | Random arg vectors from alphabet: known value flags, bool flags, `-h/-ver/-agent/-session/-elog`, unknown `-x`, positionals, values that look like flags, empty string | No panic. If `!delegateDirect` ⇒ all of `-i/-o/-e/-s` present non-empty in `vals`. A known flag token is never consumed as another flag's *value* unless it was already recorded present (pins the `-c`-as-value question as an explicit expected-behavior test). Deterministic: same input ⇒ same triple |
| Z2 | **Manifest/symbol JSON parsing** — `loadManifest`, `graphID2Path`, `manifestSD`, `closureBFS`, `symbolBad`, `loadMeta/loadHashes/loadContractNorm` | Mutated real `ScriptManifest.json` excerpt + `EditorGenSymbol.json` excerpt (commit small synthetic samples, not the 700 KB archive files); random JSON-ish bytes; wrong-type sections (`GraphID2Path: [1,2]`, `Scripts: "x"`, numbers-as-GIDs) | No panic ever. `loadManifest` error ⇒ callers' fallback verdicts (assert at Z7 level). `closureBFS` result ⊆ (starts ∪ reachable strings); idempotent under duplicate starts. `symbolBad(goodDoc)==false` for generated good docs (ERes with ≥1 valued item) |
| Z3 | **`normalizeSymbolBytes`** | Random byte strings with planted `EDITOR_GEN_RESOURCE_REGISTERATION_ID` + suffixes over `[A-Za-z0-9_-]` and binary junk | Idempotent: `N(N(x))==N(x)`. Length non-increasing, and `len(out) == len(in) − Σ consumed suffix alnum runs`. **Known-divergence property (expected FAIL today, document-or-fix):** "invariant under changing the suffix within the `registrationSuffix` charset `[A-Za-z0-9_-]`" — `normalizeSymbolBytes` consumes only `[0-9A-Za-z]`, so suffixes containing `_`/`-` (e.g. `abc-9_X`) are only partially normalized (`…ID X` + `-9_X` residue). Real editor suffixes are base36 `[0-9a-z]` so production impact is nil, but the fuzz property will fail — file as a deliberate charset-alignment decision (align consumer to `[A-Za-z0-9_-]`, or pin base36-only in a comment + test). Also: non-UTF8/binary safe (byte-wise) |
| Z4 | **Remap byte replacement** — `remapIDInBytes`, `registrationRemapPair`, `registrationRemapBlocked`, `remapIDInDir` | Random blobs with 0..n planted IDs (adjacent/overlapping-ish placements, IDs at blob start/end), suffix pairs over `[0-9a-z]{1,9}` + `_/-` + unicode | Precondition `len(old)==len(new)>0` (asserted by pair-level property): output length == input length; `count == bytes.Count(in, old)`; output contains no `old` (for non-self-overlapping needles — use it as oracle via `bytes.ReplaceAll`); pair-level: exactly one of {equal, remappable, blocked} holds, and `blocked ⟺ len(old)!=len(new) && old!="" && new!="" && old!=new`. **Negative property to pin:** unequal-length direct `remapIDInBytes` call *would* shift offsets — test asserts callers never do it (pair gate), motivating an optional guard/assert inside `remapIDInBytes` |
| Z5 | **Wire decode robustness** — `parseVarint`, `parseFields`, `decodeMsg`, `unwrapBlob` | Random bytes; truncations of valid encodings at every prefix length; crafted varints (10+ bytes, max uint64), wire types 0–7, length-delimited overruns, packed-field truncations | No panic, no hang (bounded by input size), each fuzz run <1 s. Roundtrip preserved: for generated valid `Msg`s, `decode(encode(m))` deep-equals `m` incl. unknown fields (existing `assertMsgEqual` helper reused as generator oracle) |
| Z6 | **`stripComments` + stubgen scanners** — `stripComments`, `skipStringAt`, `splitParamsTop`, `parenSpan`, `matchBraceAt`, `parseOutParams`, `makeStubGen` | Random mixes of code/comment/string fragments; nested parens/braces; unterminated everything; escaped quotes | No panic. `len(stripComments(x)) == len(x)` (byte-preserving claim — verify against unterminated-block case). Content inside string literals byte-identical after strip. `makeStubGen` output contains no `//` or `/*` outside strings (when input is well-formed graph text) |
| Z7 | **Gate pipeline decisions** — `snapSymbolServeOK` (done), `compilerHashGateOK` (done), `regInputOK`, `registrationRemapPair`, plus (post-extraction) `tryMergeServe` eligibility preamble and `run()` HIT-gate switch | Exhaustive boolean/measuring combos: meta fields ∈ {missing, empty-hash, match, stale} × symbol ∈ {good, bad-eres, missing} × suffix ∈ {equal, equal-len-diff, diff-len, missing} × fingerprint ∈ {equal, differ, empty} × diff-sets ∈ {none, modified .fcg, added .fcg, added .fcc, deleted, contract-comment, contract-semantic} × flags ∈ {none, -m, -k, -beta, -c, -d} | **Monotonicity/conjunction:** serve (HIT or PASS) ⟹ every individual gate true; flipping any single gate false ⟹ no serve (falls through to full). Verdict returned ∈ the `verdict.go` constant set (meta-property: every literal passed to `logShadow` in source is a declared constant — enforce with a source-scanning test). Exhaustive tables are small enough to enumerate fully — prefer enumeration over random fuzz here, fuzz only the *parsers* feeding the gates (Z2/Z3) |
| Z8 | **`computeKey`/`fileHashes` sensitivity** | Temp projects mutated one factor at a time (single `.fcg` byte, `.meta` sidecar, `Libraries/*.library` name/content, `fcconfig.json`, `-bnd` arg, cwd rename) | Key changes iff a hashed factor changes; key stable under map iteration order and file-walk order; `.png/.prefab` edits do **not** change key (they're reg-gate, not key, inputs); unreadable file ⇒ `complete=false` (locked-file simulation may need the §5 seam on Windows) |

Out of scope for fuzzing: JS harness snippets (convert to asserting table tests instead), ASAR tooling (already has a real unittest suite; add property: `build(parse(x))==x` byte-identity for generated fake asars — `test_asar_tooling.py` already covers the core case).

---

## 5. Priorities, required seams, risks

### P0 — before any further wrapper refactor (code-audit §3.1 prerequisite: "no big refactor before P0 green")
1. Fix `verify_all.py` pin (dynamic manifest key, `--base` + stock-SHA assert) and register `build_all.py` key coherence (`final12` lineage) — today the one-command check *crashes*.
2. Wire into `verify_all.py`: `gofmt`, `go test -cover`+floor, `test_asar_tooling.py`, harnesses (marker+exit, then hardened `eq()`), `node --check` by directory walk (fail-if-empty).
3. Fake-compiler contexts A/B + F1–F5/F8/F15/F21 (baseline/HIT/remap/reg-length/prefab/syntax/delegate spine) + `sandbox_fake.py` skeleton in default verify lane.
4. Unit tests for the cheap 0% islands: `loadManifest` corruption battery, `computeKey`/`fileHashes` (Z8), `latestPrevSnapshot`, `pruneOldSnapshots` semantics, `remapIDInDir` tree test, registration pair missing/empty/longer/unicode cases.

### P1 — serve-path confidence
5. Fake context C + drift modes → F6/F7/F11–F14; Go tests for `tryMergeServe` eligibility preamble (extract pure helper, behavior-preserving) and stub semantic classification.
6. Lock contention: F20 + convert `lockWaitTimeout`/`staleLockAge` consts → `var`s (precedent: `lockHeartbeatInterval`) so timeout path is unit-testable in ms; same treatment for hash-retry delays (3×700 ms) if Z8 locked-file test needs it.
7. `symbolBad` race integration: F17/F18/F19 + `waitStableEgen`/`prepRoot`/`cleanRoot` temp-dir unit tests (root `.fcc` restore/remove exactness).
8. Extract `parseWrapperArgs` + delegate-table test (Z1) — pins `-c`/`-elog` semantics before anyone "fixes" them blindly.

### P2 — depth
9. Fuzz targets Z2–Z6 with committed seed corpora; `--fuzz` smoke in verify (20 s/target); coverage floor ratchet (14.9% → target ≥40% after P1, then ≥60% excl. `merge.go` transform internals — set realistic sub-floors per file once `tryMergeServe` lands).
10. Resolve Z3 charset divergence decision (align or pin base36-only) with a regression test either way.
11. Archive `phase12_*.py`; thin-shim or delete `stability_check.py`/`remap_test.py` after F-parity; harness snippet-vs-spec drift check (`find`/`replace` in spec must appear in harness source).
12. Missing-spec harnesses (7 parallel/noise specs) or explicit spec→test mapping table in `asar-patches/tests/README.md` stating which specs are harness-less by design (COW/tier3).

### Risks / open questions for implementation
- **Blob naming parity spike** (§2.9.1): fake naming only needs to satisfy `findBlobKind`, but if the team later wants byte-identical output vs real compiler for a mini fixture, naming/encoding must be re-derived from a fresh real compile (archive `compiled/` dirs retain only `ScriptManifest.json`).
- **Stub-serve determinism (F7):** `tryStubServeAttempt` failure classification depends on `mergeFromIso` verdicts from stub blobs; drift modes must be calibrated against actual verdict strings during implementation (assert verdict, not just fallback).
- **Race detector on Windows** (`go test -race`) needs a C toolchain in some setups — keep opt-in, not default lane.
- **ASAR rebuild duration** is the only unmeasured default-lane step; first v2 run sets the real budget (and may justify caching the stock-SHA verification).
- Extraction seam for `run()` gates (Z7) is the only production-code refactor in this plan; keep it mechanical (move switch/preamble verbatim, tests first).

---

## Appendix — evidence commands (rerun to re-verify claims)

```
cd fccompile-wrapper && go test -cover ./...            # ok 1.5–2.1s, coverage: 14.9%
go tool cover -func=<profile>                            # per-function table in §1.1
rg -n "^func Test" fccompile-wrapper --glob '*_test.go'  # 23 tests / 6 files
for f in asar-patches/tests/harnesses/*.js; node $f      # 10× exit 0, 88–263ms, DONE markers
rg -n "assert" asar-patches/tests/harnesses              # (no matches — print-only)
python asar-patches/tools/validate_specs.py              # OK: 15 spec(s) valid (~0.1s)
python asar-patches/tests/test_asar_tooling.py           # pass (~0.33s), not in verify_all
python -c "import json; m=json.load(open('releases/v1.0.15.json')); print(list(m['artifacts']))"
# -> ['fccompile_wrapper', 'app_asar_final12']  (verify_all.py:28 expects app_asar_final4 → KeyError)
rg -n "craftland-perf|projUi" wrapper/tests    # hardcoded Temp paths in stability/remap/phase12_*
```