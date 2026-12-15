# asar/runtime — bootstrap loader cho app.asar (đường chính của asar v2)

## Tổng quan nhanh (2026-12-14)

- Đây là: bootstrap loader chèn vào app.asar (2 neo: main + renderer). Nó nạp các module JS ngoài từ LocalData/Utilities/_patchmods/ tại thời điểm chạy, nên sửa hành vi loader không cần dựng lại asar — chỉ cần đồng bộ lại _patchmods.
- Cách cài: chạy từ gốc repo: go run ./cmd/crafttool build --mode serve (build cả ứng viên loader) rồi go run ./cmd/crafttool publish --execute (cài asar tổ hợp + đồng bộ _patchmods), hoặc dùng go run ./cmd/crafttool install --execute cho đường chuẩn.
- Tắt khẩn cấp: tạo file _patchmods/DISABLE trong thư mục cài Studio (LocalData/Utilities/_patchmods/DISABLE) — editor về hành vi stock ngay, không cần dựng lại asar.
- Phần còn lại của tài liệu này là thiết kế/hợp đồng chi tiết và lịch sử prototype; đọc tiếp từ mục 1 (Layout).

- Status: **production candidate, gated by live trial**. Loader này là đường
  asar chính của v2 (`go run ./cmd/crafttool build` dựng ứng viên loader,
  `go run ./cmd/crafttool publish --what loader|all` cài đặt). Ứng viên
  `out/app.loader-dedupe.asar` (SHA `95a4d5ec…` hiện tại, tái tạo byte-for-byte từ
  stock bằng `crafttool loader build`) là asar chỉ chứa 2 bootstrap
  snippet; `compile-dedupe` và `warn-off` là module ngoài trong
  `_patchmods/`. Chỉ cài lên live sau khi qua cổng live-trial trong
  `docs/V2-LIVE-TRIAL.md` (Trial 2: dedupe giảm spawn thật, GIF/HUD sạch,
  test `DISABLE` + rollback). Fallback mọi lúc: spec asar
  (`asar/specs/`) hoặc tắt loader bằng file `_patchmods/DISABLE`.
- Thêm module mới = thêm file trong `modules/` (CommonJS
  `module.exports = function(api)`) + một dòng trong `manifest.json` +
  test trong `../tests/loader/` — không sửa snippet, không sửa spec.
- Design source: `docs/history/audits/v2-asar-loader.md` (bootstrap anchors M1/R1,
  module contract, spec-by-spec disposition, spikes S1-S5).
- Stock base: `resources/app.asar.stock-d3105967`, 69,823,197 bytes,
  SHA256 `d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc`,
  625 leaves, 55 window JS leaves, Studio `package.json` version `1.19.4689915`
  (re-read from the stock asar during this prototype; matches the manifest).

## 1. Layout

```
asar/runtime/
  manifest.json                  deployed-layout manifest (source of truth, section 2.1)
  modules/warn-off.js            migrated warn-off module (renderer, external plain JS)
  modules/compile-dedupe.js      compile coalesce/memoize module (renderer, external; docs/history/audits/dedupe-binding-spike.md)
  modules/freeze-guard.js        existsSync negative-cache module (renderer, external; throttles editor filesystem polling)
  snippets/main-loader.js        M1 snippet source (readable; spec is generated from it)
  snippets/renderer-loader.js    R1 snippet source (readable; spec is generated from it)
  types/electron.d.ts            ambient host-API declarations for tsc --checkJs
  ../specs/loader.spec.json         loader spec (generated; same JSON format as ../specs/*.spec.json)
  gen-spec (Go)           crafttool loader gen-spec: snippets/*.js + anchors -> ../specs/loader.spec.json
  crafttool loader anchors        counts every loader find in CURRENT stock (target + global)
  crafttool loader build    adapted builder; writes out/app.loader-dedupe.asar
  crafttool loader verify      unified candidate verifier (leaf diff + snippets verbatim + DISABLE/manifest strings + external-only markers + anchor-only proof + node --check)
  ../tests/loader/test_loader_proto.js     behavioral tests (warn-off, both snippets, DISABLE, isolation, fail-safe: corrupt/missing manifest, missing module, stockPackage recorded-not-gated)
  ../tests/loader/test_compile_dedupe.js   compile-dedupe harness (S1-S9: coalesce/memo/regen/failure/DI binding/null sentinel)
  ../tests/loader/test_freeze_guard.js     freeze-guard harness (S0-S7: install, polling collapse, TTL expiry, passthrough rules, idempotence, ctx guard)
  crafttool loader sync        sync manifest+modules to a _patchmods dest (dry-run default, --dest required, --apply to write, SHA256-verify)
  out/app.loader-proto.asar      CANDIDATE (loader spec only; warn-off stays external)
  out/app.loader-dedupe.asar     CANDIDATE2 (loader spec only; dedupe+warn-off external; byte-identical to proto)
  out/extracted/                 patched leaves from the proto builder run (2 files)
  out/extracted-candidate2/      patched leaves from the candidate2 builder run (2 files)
  out/_verify_chunks/            patched leaves extracted from the proto candidate by its verifier
  out/_verify_chunks/ patched leaves extracted from candidate2 by verify_candidate.py
  out/verify-report.json         machine-readable proto verification report
  out/verify-report.json machine-readable candidate2 verification report
  staging/_patchmods/            synced test copy (sync_patchmods.py --dest staging/_patchmods --apply)
```

## 2. Loader contract

### 2.1 External modules directory (deployed layout)

The asar candidate contains ONLY the two bootstrap snippets. Behavior modules
live outside the asar, synced to:

```
<process.resourcesPath>/LocalData/Utilities/_patchmods/
  manifest.json        {"version":1,"stockPackage":"1.19.4689915",
                        "modules":[{"id":"warn-off","file":"modules/warn-off.js","contexts":["renderer"]},
                                   {"id":"compile-dedupe","file":"modules/compile-dedupe.js","contexts":["renderer"]}]}
  modules/warn-off.js  plain CommonJS: module.exports = function (api) { ... }
  modules/compile-dedupe.js      plain CommonJS, same shape (renderer)
  DISABLE              optional empty file = kill switch (both snippets check it)
```

This repo directory mirrors that layout (`manifest.json` + `modules/warn-off.js`

- `modules/compile-dedupe.js`). Manifest `version` stays 1: neither snippet
  reads it (snippets read only `stockPackage` and `modules[].{file,contexts}`;
  `loaderVersion: 1` is a separate hardcoded snippet field). The sync step now
  exists as `crafttool loader sync` (section 8.2): `--dest` is required,
  dry-run by default, `--apply` to write, SHA256-verifies every copied file,
  refuses a destination inside the live Studio install unless `--allow-live`
  is given, and never deletes files in the destination. Only the staging
  test copy (`staging/_patchmods/`) was synced by this prototype; no
  install-dir sync was performed (prototype-only scope). Loader absence
  (dir/manifest missing) is safe by design: the editor runs stock. A Studio
  update may wipe LocalData; re-sync afterwards (with the live gate above).

Resolution ladder (synchronous; first existing `manifest.json` wins):

1. `globalThis.__patchmodsDir` if set (prototype/unit-test override only; it is
   a code-execution-equivalent knob, see risk R6).
2. `process.resourcesPath + "/LocalData/Utilities/_patchmods"`.
3. `__dirname` up to the `app.asar` substring + `LocalData/Utilities/_patchmods`
   (the stock `GetExtraDataRoot` trick).
   `DISABLE` check: after a directory resolves, if `<dir>/DISABLE` exists the
   snippet logs once and no-ops (stock behavior), in both contexts. An async
   `ipcRenderer.invoke` fallback is intentionally NOT used in the renderer:
   modules must install synchronously before the entry module executes.

### 2.2 Bootstrap anchors in this prototype spec (4 replacements)

| id       | leaf (stock path)           | find (count in stock)                                                          | replacement                            |
| -------- | --------------------------- | ------------------------------------------------------------------------------ | -------------------------------------- |
| M1       | `background.js` (main)      | `(()=>{var __webpack_modules__={199:(e,t,n)=>{` — target 1, global window-JS 1 | main snippet + `;` + original find     |
| R1       | `js/editorview.fb057455.js` | `(()=>{var e={106:(e,t,a)=>{` - target 1, global window-JS 1                   | renderer snippet + `;` + original find |
| R1-game  | `js/gameview.ca581945.js`   | `(()=>{var e={363:(e,t,i)=>{` - target 1, global window-JS 1                   | renderer snippet + `;` + original find |
| R1-index | `js/index.6f5d739f.js`      | `(()=>{var e={196:(e,t,a)=>{` - target 1, global window-JS 1                   | renderer snippet + `;` + original find |

Counts verified by `crafttool loader anchors` against the current stock asar
(exit 0; section 4). Spec `risk` is `medium`: the anchors/build/runtime are
fail-safe by construction, but the snippet executes on every editor start.

Renderer mechanism (R1): the snippet only seeds a capture chunk,
`(globalThis.webpackChunkFE=...||[]).push([[987654],{},function(a){globalThis.__patchWR=a;}])`.
Common chunks (defer scripts) have already queued their modules; when the
entry runtime processes the queue it invokes the capture callback with the
entry `__webpack_require__`, and the snippet synchronously loads `renderer`
modules inside that callback — after common registration, before the entry
module executes. That ordering is what lets console wrappers catch early logs.
Main mechanism (M1): the snippet runs at `background.js` head, before any
webpack module and therefore before `startup()`/`createScheme`; `main` modules
load synchronously there. The optional M2 protocol-wrap anchor pair is NOT in
this prototype spec (see checklist); `api.wrapProtocol` already exists as an
identity function so a future M2 degrades to stock when the loader is absent.

Async-chunk caveat: factories for async chunks (1370/6907/2650) register late
via `a.e()`. `api.whenModule(id, fn, timeoutMs)` polls `wr.m[id]` (50 ms,
default 5000 ms timeout -> log + no-op). If a module was already required and
cached before polling wrapped anything, prototype/factory patching is a no-op
for that instance — declare the disposition per module. V2.0 modules
(console-level) need no polling.

### 2.3 Module API

Module shape: `module.exports = function (api) { ... }`, loaded with Node
`require(<modulesDir>/<file>)`, synchronously, inside loader try/catch.

Main `api` (`ctx:"main"`): `loaderVersion`, `stockPackage` (from manifest),
`manifest`, `resourcesPath`, `localDataDir`, `modulesDir`, `fs`, `path`,
`electron` (may be null), `log(id,msg)`, `has(id)`, `mark(id)`,
`onProtocolWrap(fn)` (register a protocol handler wrapper),
`wrapProtocol(handler)` (compose wrappers, first registered = outermost;
identity when no wrappers, disabled, or the loader failed early — modules
must never register a second `protocol.handle` for an already-handled scheme).

Renderer `api` (`ctx:"renderer"`): `loaderVersion`, `stockPackage`,
`manifest`, `globalThis`, `wr` (entry `__webpack_require__`, may be undefined
until the capture callback runs), `fs`, `path`, `ipcRenderer` (may be null),
`resourcesPath`, `localDataDir`, `modulesDir`, `origConsole` (snapshot of
`console.warn/log/error` taken at snippet head, before any module wraps),
`log(id,msg)`, `has(id)`, `mark(id)`, `requireModule(id)` (throws if `wr` is
unavailable — call inside try/catch or feature-detect first),
`whenModule(id,fn,timeoutMs)` (above).

### 2.4 Rules (normative for module authors)

- R-a Isolation: every module invocation is wrapped by the loader in
  try/catch. A throwing module logs `[patchmod] <ctx>: module <id> failed: ...`
  once, does not block later modules or startup, and leaves stock untouched.
  Modules should still feature-detect (`typeof`, exports present, `wr.m`)
  before patching; never assume a webpack module id/export survived an update.
- R-b Marking/idempotency: the loader auto-marks a module id ONLY on normal
  return (and rolls a premature `api.mark()` back on throw), so a failed
  module stays retryable on the next window/process; module code may also
  call `api.mark(id)` as its last step after a successful install.
  `api.has(id)` is the guard. Snippets themselves are guarded by
  `globalThis.__patchLoaderMainV2` / `__patchLoaderRendererV2` (second
  execution is a no-op, including the seeded capture chunk).
- R-c Console wrappers must brand themselves (e.g.
  `fn.__patchmodWarnOff = true`, keep `fn.__patchmodOrig`) and check the brand
  before wrapping, so re-install never stacks wrappers. Own log lines use the
  `[patchmod]` prefix and must bypass stock-prefix filters.
- R-d Context guard: check `api.ctx` first and return silently on mismatch
  (`warn-off` does this). The manifest `contexts` list is the primary filter;
  the in-module guard is defense in depth.
- R-e Compatibility: compare `api.stockPackage` with the manifest expectation
  when present; when null, proceed feature-detected. Shipping a module for a
  new Studio version means updating the manifest + re-running anchor checks,
  not editing the asar by hand.
- R-f Synchronous install only (v2.0): no timers/deferred installs for
  console/protocol behavior; late async work must be explicitly racy-aware
  (see `whenModule` caveat). Functionally, installation must be complete (or
  skipped) before the snippet returns/callback returns.

### 2.5 warn-off migration (the one migrated module in this prototype)

Old static spec (`asar/specs/warn-off.spec.json`, unchanged): in the
`common~E` and `gameview` copies of module 93161, replace
`console.warn("Send UpdateResourceByData to Unity", e.name, e.uuid, e.type, e.data?.substring(0,64))`
with `void 0` (2 leaves, count 1 each; the identical find occurs in exactly
those 2 leaves in stock — re-verified by `verify_anchors.py` INFO catalog).

New external module (`modules/warn-off.js`): installs one renderer-global
`console.warn` wrapper that drops a call iff `args[0] === "Send UpdateResourceByData to Unity"`
(exact match, no prefix over-drop) and passes everything else (including the
return value) to the original warn. Differences vs the static patch, stated
honestly: (1) callsite arguments are still evaluated (pure property access +
substring; no side effects in the stock call) — the static patch removed the
evaluation entirely; (2) if stock or another module later reassigns
`console.warn` wholesale, the filter is lost (the static patch could not be
lost that way); (3) coverage is every copy/window WHERE THE LOADER RUNS —
this prototype installs R1 only in editorview, whose window loads `common~E`,
so the E copy is covered there; the `gameview` copy is NOT covered by this
prototype candidate (blocker B1, section 7). One global filter removes the
whole duplicate-copy class for warn-off once R1-game/index are added.

### 2.6 compile-dedupe migration (external module, candidate2)

`modules/compile-dedupe.js` (renderer) coalesces concurrent identical
editor `CallCompiler` calls, awaits an in-flight `GenerateEditorLib`
before spawning, and memoizes the last successful call per input key
(editorGen `.fcc`/`editorGenSymbol.json` size+mtime key). Binding per
`docs/history/audits/dedupe-binding-spike.md`: module 26194 exports nothing, so the
primary path resolves the DI singleton (`requireModule(32492).V`,
token `requireModule(95228).j_`, subscribed via `OnRegistered` if not
yet registered) and patches `Object.getPrototypeOf(instance)`
(class AV's prototype); the old exports scan survives only as a
fallback. Stock success resolves `null` (`Ha.rW`), failures resolve
`Error` objects, so `null` counts as success unless
`options.successValues` pins exact values. Fail-safe: no host / no key
/ any error -> original behavior. The module is NOT in the asar:
candidate2 is loader-spec-only, and `crafttool loader verify`
scans every candidate leaf for `__patchmodDedupe`/`compile-dedupe`
markers (absent). Harness: `node ../tests/loader/test_compile_dedupe.js` (S1-S9).

## 3. Builder (adapted copy, original untouched)

`crafttool loader build` uses the proven repack logic in `internal/asar` (ported from
`asar-patches/tools/lib/asar_io.py`): <IIII
header pickle, 0x00 padding, SHA256 integrity only for replaced leaves,
exact-count enforcement, unchanged-repack==stock self-test. Deviations from
`crafttool asar build`: applies ONLY `loader.spec.json` (so the
ADR-rejected cache-server-v2 cannot leak in); writes a temp file in `out/`,
reparse-verifies it, then `os.replace`s (the original writes before
verifying); refuses any `--out` inside the live install dir or outside this
prototype root. Spec generation is separate (`crafttool loader gen-spec` reads
the readable snippet sources) so the injected code stays reviewable JS.

## 4. Reproduce + verification evidence (this prototype run)

```
# (from the repo root; the node --check / loader-test lines below use
# asar/runtime/- and asar/tests/loader/-prefixed paths)
go run ./cmd/crafttool loader gen-spec
go run ./cmd/crafttool loader anchors
go run ./cmd/crafttool loader build
go run ./cmd/crafttool loader verify
node --check asar/runtime/snippets/main-loader.js && node --check asar/runtime/snippets/renderer-loader.js && node --check asar/runtime/modules/warn-off.js && node --check asar/runtime/modules/compile-dedupe.js
node asar/tests/loader/test_loader_proto.js
node asar/tests/loader/test_compile_dedupe.js
go run ./cmd/crafttool loader build --out out/app.loader-dedupe.asar --extracted-dir out/extracted-candidate2
go run ./cmd/crafttool loader verify
go run ./cmd/crafttool loader sync --dest asar/runtime/staging/_patchmods
go run ./cmd/crafttool loader sync --dest asar/runtime/staging/_patchmods --apply
```

Results with the current stock (`d3105967...`):

- Anchors: M1 target 1 / global 1 (only `background.js`); R1 target 1 /
  global 1 (only `js/editorview.fb057455.js`). INFO catalog (unused anchors,
  all count 1 unless noted): M2-open and M2-close and M-fallback in
  `background.js`; R1-game in `js/gameview.ca581945.js`; R1-index in `js/index.6f5d739f.js`
  (actual stock leaf name); editorview tail sourceMappingURL in editorview;
  original warn-off find = 2 (common~E x1 + gameview x1).
- Build: unchanged repack == stock (byte-for-byte, True). Patched
  `background.js` 3,536,009 -> 3,539,367 chars; `js/editorview.fb057455.js`
  4,022,263 -> 4,027,219 chars. Candidate `out/app.loader-proto.asar`:
  69,831,923 bytes (delta +8,726 = +3,358/+4,956 leaf bytes + header
  integrity growth), SHA256
  `6a00bb76ffccff21efca26a8db22b122cfadc0c6ec56de2f6b05eccde062c354` (số liệu đợt prototype gốc, trước khi snippet được prettier-format lại và gắn JSDoc; candidate hiện hành xem mục Status ở đầu tài liệu).
- Leaf diff (independent verifier): exactly 2 differing leaves of 625 —
  `background.js` 3,966,707 -> 3,970,065 bytes and
  `js/editorview.fb057455.js` 4,037,094 -> 4,042,050 bytes; re-applying the
  spec replacements to the STOCK leaves reproduces the candidate leaves
  exactly (anchor-only diff proof). Full record: `out/verify-report.json`.
- `node --check`: both patched chunks extracted FROM THE CANDIDATE pass
  (exit 0); snippet sources, `modules/warn-off.js` and the test file also pass.
- Behavioral tests: 29/29 pass (`node ../tests/loader/test_loader_proto.js`) — warn-off
  drop/pass-through/exactness/brand idempotency + ctx guard; renderer capture
  ordering (console untouched before the simulated entry-runtime callback,
  wrapped after), DISABLE kill switch, snippet re-eval idempotency; main
  identity `wrapProtocol` with the real renderer-only manifest, throwing-module
  isolation (failed id unmarked/retryable, later module still runs), wrap
  composition order (first registered outermost), main DISABLE.
  Fixture note: `test_loader_proto.js` `copyRealPatchmods` still copies only
  `warn-off.js` into its temp fixtures, so with the 2-module real manifest
  the renderer fixture logs one `compile-dedupe` load failure (file absent
  there) and continues by loader isolation; 29/29 still pass. The deployed
  staging copy (below) contains both module files.
- Compile-dedupe harness: 12/12 checks pass (`node ../tests/loader/test_compile_dedupe.js`,
  S1-S9 incl. DI pre-registered / DI deferred-via-OnRegistered / null-sentinel
  memoization; `HARNESS-DEDUPE DONE`).
- Candidate2: `out/app.loader-dedupe.asar`, 69,831,923 bytes, SHA256
  `6a00bb76ffccff21efca26a8db22b122cfadc0c6ec56de2f6b05eccde062c354`
  (byte-identical to `out/app.loader-proto.asar`: same stock + same loader
  spec; dedupe is external, not baked in). `crafttool loader verify`:
  11/11 checks pass - candidate2 `!=` stock; leaf diff exactly
  `background.js` + `js/editorview.fb057455.js`; both snippets verbatim in
  their leaves; DISABLE/manifest strings in both leaves; dedupe/warn-off
  markers absent from all 625 leaves; anchor-only re-apply proof;
  `node --check` exit 0 on both chunks extracted from candidate2
  (`out/_verify_chunks/`). Full record: `out/verify-report.json`.
  The builder already supported `--out` (default proto path unchanged;
  `--extracted-dir out/extracted-candidate2` keeps proto `out/extracted/`
  intact), so no builder edit was needed.
- Sync (staging only): `sync_patchmods.py --dest staging/_patchmods` dry-run
  wrote nothing; `--apply` copied 3 files and SHA256-verified each
  (`manifest.json` `2434ae23...`, `modules/compile-dedupe.js` `617f85d3...`,
  `modules/warn-off.js` `96ea2afe...` prefixes; full hashes printed by the
  tool). No `--dest` exits 2; a live-install `--dest` without `--allow-live`
  is refused (exit 2, nothing written, verified for the live LocalData path);
  unknown destination files (`DISABLE`, `NOTES.txt`, `modules/probe.js` in a
  preservation test) were preserved untouched, then removed by hand to
  leave a clean staging mirror.

What this does NOT prove: actual behavior inside the real Studio process
(no live launch was performed — prototype-only scope). See spikes S1/S2.

## 5. Migration checklist per remaining spec

Dispositions follow the design doc section 5. "Remaining" = every current
`asar/specs/*.spec.json` except warn-off (migrated above, modulo B1).
Counts are replacements in the current spec files.

| spec (repl)                               | disposition in v2                                                                                                                                                                                                                                                                                                                                                                            | next step / gate                                                                                                                                                                                                                                                                                     |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| warn-off (2)                              | DONE in proto as external `warn-off` (renderer)                                                                                                                                                                                                                                                                                                                                              | Add R1-game (+R1-index) anchors, rebuild, re-verify; parity = 0 `Send UpdateResourceByData` warns in editor+gameview logs. Static spec stays in place until then (rollback).                                                                                                                         |
| log-noise (9)                             | SPLIT: console-level items -> loader module (e.g. `console-filters`): MapLoadingProgress warn prefix, Invalid-gfile warns, Unity stdout/stderr `is missing!` line filter, `console.userLogWarning` via setter-intercept (also fixes the LP/index miss D6 for free). `HandleLogMsg` pair (E+gameview) stays static until spike S3, then prototype-wrap `wr(93161).sy.prototype.HandleLogMsg`. | Watch the batch caveat: a console-level Unity filter drops a whole batched log call containing one bad line, vs stock-static per-line logic in module 31083. If parity counts show over-dropping, keep the two EGD `handleUnityLogs` replacements static and loader-filter only warn/userLogWarning. |
| startup-cache (2)                         | LOADER (main): implement as M2 `wrapProtocol` module (anchors counted 1/1 in INFO catalog but NOT yet in the spec). Strictly install-files scope only, `clone()` Responses before caching (ADR-004 lesson).                                                                                                                                                                                  | Add M2 open/close replacements to the loader spec (identity fallback already shipped in the M1 snippet), module + parity gate (cache log counts, cold/warm timings, no sprite regression). Static pair remains rollback until the gate passes.                                                       |
| cache-uptodate-fix (1)                    | LOADER candidate, phase 2 (after S3): wrap the sole ED definition `wr(57706).J.prototype.CheckCacheUpToDate` with a plain-fs mtime fast-path; removes the fragile 27-char anchor. Static until S3 proves reachability.                                                                                                                                                                       | Spike S3, then parity (audio/terrain reimport counts).                                                                                                                                                                                                                                               |
| audio-skip (1)                            | DELETE after cache-uptodate-fix parity (caller-side duplicate of the ED definition fix).                                                                                                                                                                                                                                                                                                     | Keep static meanwhile (harmless belt-and-braces).                                                                                                                                                                                                                                                    |
| cache-server-v2 (3)                       | DELETE / DENY-LIST. Never loader-convert (ADR-004 rejected, sprite breakage).                                                                                                                                                                                                                                                                                                                | Builder hygiene (active-set manifest, move to `specs/superseded/`) is P0 in the design doc and is a prerequisite for any production build; this prototype avoids the leak by applying only the loader spec.                                                                                          |
| no-throttle (1)                           | STAY STATIC (sole-copy anchor, stable). External `setBackgroundThrottling` alternative only if spike S4 proves the API in this Electron build.                                                                                                                                                                                                                                               | None for v2.0.                                                                                                                                                                                                                                                                                       |
| atlas-skip (6)                            | STAY STATIC. Exports are sealed (`a.d` getters not configurable), so wrapping `dc` exports is impossible; the editorview 77677 definition (D1, `${o}x${d}` variant) needs an explicit disposition: patch it or declare accepted-miss with reason.                                                                                                                                            | Builder duplicate-detection (design B1) must force that disposition; do not half-convert via factory-wrap.                                                                                                                                                                                           |
| mesh-parallel (1), bus-else-parallel (1)  | STAY STATIC (sole copy in the tiny 6907 chunk; class-internal protocol reimplementation risk >> anchor benefit).                                                                                                                                                                                                                                                                             | None.                                                                                                                                                                                                                                                                                                |
| mesh2collider-parallel (3)                | STAY STATIC x3 (24010 in two chunks + 47938; builder verifies all copies present).                                                                                                                                                                                                                                                                                                           | None.                                                                                                                                                                                                                                                                                                |
| pvr-parallel (2)                          | STAY STATIC x2 (already the model multi-copy patch: EGD 14635 + 1370 21370).                                                                                                                                                                                                                                                                                                                 | None.                                                                                                                                                                                                                                                                                                |
| scene-cow-p1 (1), scene-gzip-stash-p2 (2) | STAY STATIC (module-local identity/field contracts; external replica risks silent scene corruption).                                                                                                                                                                                                                                                                                         | None.                                                                                                                                                                                                                                                                                                |
| atlas-tier3-egd (12)                      | STAY STATIC (async-ifies callees AND all callers; an external async wrap leaves stock callers fire-and-forget). The 1370/21370 divergence (D8) stays a declared accepted-miss unless a separate BUS-flow product decision ports a subset.                                                                                                                                                    | None for the loader.                                                                                                                                                                                                                                                                                 |

Net effect when phases complete (design doc): 47 static replacements shrink
to bootstrap anchors (M1 + M2 pair + R1 per entry) plus the deliberate
static survivors above, each with an explicit duplicate disposition.

## 6. Risks and open spikes — findings from this prototype

Spikes (design doc section 7). Status here is honest scope: no live Studio
launch was performed, so live-only spikes remain OPEN; the prototype proves
the offline halves.

- S1 Renderer `process.resourcesPath` non-empty (editor/game/index):
  OPEN (live). Offline: the renderer snippet implements the synchronous
  ladder resourcesPath -> __dirname-app.asar fallback (+ test override) and
  no-ops with one log line if resolution fails, so an empty resourcesPath
  degrades to stock, never a crash. Live probe needed: log
  `api.resourcesPath`/`api.modulesDir` in a stock-only trial.
- S2 Capture-chunk timing + `wr(id)` reachability in real editorview/gameview:
  OPEN (live). Offline: 29-test harness simulates the webpack queue contract
  (callback fires before the simulated entry executes; `__patchWR` published;
  modules load synchronously inside it) and `node --check` passes on the real
  patched entry chunk. Real queue order/idempotency under the actual runtime
  (duplicate script tags, chunk 987654 collision check against `wr.m`) still
  needs a stock-only live probe with a pass-through logging module.
- S3 Prototype reachability (`wr(93161).sy.prototype.HandleLogMsg`,
  `wr(57706).J.prototype.CheckCacheUpToDate`): NOT ATTEMPTED (phase 2).
  `api.requireModule`/`whenModule` are implemented for it; no prototype wrap
  is shipped in this prototype.
- S4 `webContents.setBackgroundThrottling(false)`: NOT ATTEMPTED (no-throttle
  stays static). M2-open/M2-close anchors counted 1/1 for the unrelated
  startup-cache conversion path.
- S5 Editorview module 26194 `HandleLogMsg` (logType-4 toasts): NOT SAMPLED
  (needs live log capture). Unchanged from the design doc; severity low.

Risks carried into any live trial:

- R1 Active-set leak (pre-existing, design risk #1): a default legacy builder
  run today silently includes ADR-rejected cache-server-v2. This prototype
  cannot leak it (loader spec only), but production P0 (active-set manifest +
  deny-list) must land before any combined build.
- R2 Silent partial coverage: semantic duplicates with renamed locals evade
  exact-find checks (D1/D6/D8 in the design doc). Console-level loader
  modules remove the class for log/warn behaviors; remaining static specs
  need builder duplicate detection with explicit dispositions.
- R3 Anchor renumbering on Studio update (`199`/`106` module ids):
  build fails (count != 1) or the snippet no-ops — stock ships either way.
  Fallback anchors counted in this run: M-fallback (`d.app.whenReady()...`,
  degraded protocol semantics), R-tail-editor, R1-game, R1-index — all 1.
- R4 External-dir lifecycle: Studio updates may clean `LocalData`; AV may
  quarantine loose JS in the install dir. Absence = stock; re-sync + hash
  check after every update.
- R5 Protocol-wrapper bugs (future M2/startup-cache): double registration or
  Response reuse can break `app://` serving. Identity fallback + clone
  discipline + parity gate required; never a second handler for `app`.
- R6 Trust boundary: anyone who can write `_patchmods` (or set
  `globalThis.__patchmodsDir` before the snippet runs) gets code execution in
  Studio processes. Same-user boundary; sync only from this repo, hash-verify,
  and consider removing/ignoring the override in a production snippet.
- R7 Candidate-without-sync is not silent: with no `_patchmods` deployed, M1
  logs one `[patchmod] main: no _patchmods manifest found` line and R1 logs
  the renderer equivalent in editorview. Parity gates must expect exactly
  those lines (and no other behavior change). Also note the 200 ms budget in
  the renderer snippet covers manifest read/parse only, not module loads.

## 7. Blockers and recommended next steps (in order)

- B1 (parity blocker for warn-off): DONE in spec - R1-game and R1-index
  anchors added to `crafttool loader gen-spec` DefaultAnchors (each counted
  1 in stock, globally unique; `crafttool loader anchors` green) and the
  spec regenerated. Remaining gate is live: warn-off parity in gameview
  still needs a Studio log sample (0 `Send UpdateResourceByData` warns)
  before the static warn-off spec can be retired - it stays in the
  combined candidate meanwhile (also still required for FE-file lines).
- B2 (live spikes S1/S2 before any live trial): stock-only probe build
  (candidate + synced pass-through logging module, in a throwaway install
  copy) logging resourcesPath/modulesDir, capture timing vs entry execution,
  and `wr(93161)`/`wr(57706)` reachability. DISABLE-file and missing-dir
  cases must show pure stock behavior + one log line each.
- B3 (production sync tooling): DONE for the sync step itself -
  `crafttool loader sync` (section 8.2; staging-tested, live sync still
  gated by `--allow-live` + `--apply` + a parent-session decision).
  Remaining here: the P0 builder hygiene (active-set manifest +
  cache-server-v2 deny-list/move, atomic output, dry-run) from the design
  doc section 6/8 - prerequisite for shipping any combined
  loader+static candidate (candidate2 avoids the leak by applying only
  the loader spec).
- B4 (conversions, gated per phase): log-noise console-level module (with
  the batch-caveat parity check), startup-cache via M2, then S3-gated
  HandleLogMsg/CheckCacheUpToDate prototype wraps and audio-skip deletion.
  Everything else in section 5 stays static by deliberate decision.

## 8. Candidate2: loader-only asar + external compile-dedupe (build / sync / trial / rollback)

Candidate2 (`out/app.loader-dedupe.asar`) is stock + loader spec only
(M1 `background.js` + R1 `js/editorview.fb057455.js`). `compile-dedupe`
and `warn-off` are NOT in the asar; they deploy as external
`_patchmods` modules (section 2.6). Because the loader spec and stock
are unchanged from the proto, candidate2 is byte-identical to
`out/app.loader-proto.asar` (giá trị lịch sử đợt prototype: SHA256
`6a00bb76ffccff21efca26a8db22b122cfadc0c6ec56de2f6b05eccde062c354`,
69,831,923 bytes; candidate hiện hành khác do snippet đã được reformat + gắn JSDoc — xem Status ở đầu tài liệu). The builder needed no edit: it already accepted
`--out` (default `out/app.loader-proto.asar` unchanged).

### 8.1 Build + offline verification

```powershell
# (from the repo root)
go run ./cmd/crafttool loader build --out out/loader/app.loader-dedupe.asar --extracted-dir out/loader/extracted-candidate2
go run ./cmd/crafttool loader verify
go run ./cmd/crafttool loader anchors
node --check asar/runtime/snippets/main-loader.js
node --check asar/runtime/snippets/renderer-loader.js
node --check asar/runtime/modules/warn-off.js
node --check asar/runtime/modules/compile-dedupe.js
node asar/tests/loader/test_loader_proto.js
node asar/tests/loader/test_compile_dedupe.js
```

Expected: build prints candidate SHA256 above and `PATCH BUILD OK`;
`crafttool loader verify` prints 11/11 PASS (candidate `!=` stock, leaf
diff exactly the 2 leaves, both snippets verbatim, DISABLE/manifest
strings present, dedupe/warn-off markers absent from all 625 leaves,
anchor-only proof, `node --check` exit 0 on both chunks extracted
from candidate2); anchors OK; loader tests 29/29; dedupe harness
`HARNESS-DEDUPE DONE`.

### 8.2 Sync _patchmods (staging test, then any destination)

```powershell
# (from the repo root)
go run ./cmd/crafttool loader sync --dest asar/runtime/staging/_patchmods
go run ./cmd/crafttool loader sync --dest asar/runtime/staging/_patchmods --apply
go run ./cmd/crafttool loader sync --dest asar/runtime/staging/_patchmods
```

Semantics (see the tool docstring): `--dest` is required (no `--dest`
exits 2 with usage); without `--apply` it is a dry-run plan only and
writes nothing (not even the directory); with `--apply` it copies
`manifest.json` + `modules/*.js` and SHA256-verifies every copied
file against the source. A destination inside the live Studio install
(`$CRAFTLAND_STUDIO_DIR` hoặc `%LOCALAPPDATA%\Programs\Craftland Studio`)
is refused unless `--allow-live` is given (and `--allow-live` alone
still writes nothing without `--apply`). The script never deletes
anything: unknown destination files (including a `DISABLE` kill
switch or a hand-added probe module) are listed as preserved.
The third command above is the idempotence re-check: all files
`UNCHANGED`, hashes matching `staging/_patchmods/`.

### 8.3 Throwaway live trial (spike doc section 8 checklist)

Preconditions: section 8.1 green; a THROWAWAY copy of the Studio
install outside the live install prefix (never swap the live
`app.asar` in place at this stage). Record the stock hash before any
swap (stock `resources/app.asar.stock-d3105967`, SHA256
`d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc`).

```powershell
# $THROW = your throwaway install copy root (outside the live prefix)
$THROW = "$env:TEMP\throwaway-studio"
Get-FileHash "$THROW\resources\app.asar" -Algorithm SHA256   # stock baseline, record it
Copy-Item "out\app.loader-dedupe.asar" "$THROW\resources\app.asar" -Force
go run ./cmd/crafttool loader sync --dest "$THROW\resources\LocalData\Utilities\_patchmods" --apply
```

No `--allow-live` is needed for a throwaway outside the live prefix.
Deploying to the REAL live install is a separate parent-session
decision: back up the live `app.asar` (and its hash) first, then add
`--allow-live` to the sync command; do not do this from this
prototype step alone.

Optional probe first (spike section 8 step 3): add a temporary
pass-through probe module logging `!!wr.m[32492]`, `!!wr.m[95228]`,
`!!wr.m[71727]`, `!!wr.m[26194]` at capture and `V.Get(token)`
before/after 26194 execution, launch once, then remove the probe
file by hand (sync preserves unknown `modules/*.js`; it will not
remove it for you) before the functional trial.

Functional pass criteria (spike section 8 step 4):

- Console shows `[patchmod] compile-dedupe: installed via=di-instance hostModule=26194`
  during startup, before the first compile. `via=exports-scan` or no
  line = binding failure: stop, do not proceed.
- One UI save + Run produces **1** `fccompile` spawn where stock
  produced A+B+C (record the stock baseline first, same project, with
  `DISABLE` present; see 8.4).
- Second identical save+Run with unchanged editorGen: no new spawn
  (memo hit). After a regen-changing edit: exactly one more spawn.
- Failed compile (nonzero exit / spawn failure) is not memoized: the
  next Run retries the spawn.
- No new console errors vs the stock baseline; old A-spawn symbol
  errors absent.

Kill-switch check (spike section 8 step 5): create `DISABLE` in the
throwaway `_patchmods` dir, relaunch: no install line, stock spawn
count returns, editor normal. Remove `DISABLE` afterwards.

### 8.4 Rollback

Soft rollback (keep candidate2 asar, disable all external modules):

```powershell
New-Item -ItemType File "$THROW\resources\LocalData\Utilities\_patchmods\DISABLE" -Force
# relaunch throwaway editor: expect stock behavior + one DISABLE log line per context
Remove-Item "$THROW\resources\LocalData\Utilities\_patchmods\DISABLE" -Force   # only to re-enable
```

Full rollback (restore stock, remove the external modules):

```powershell
Copy-Item "<stock app.asar backup, sha256 d3105967...>" "$THROW\resources\app.asar" -Force
Remove-Item -Recurse -Force "$THROW\resources\LocalData\Utilities\_patchmods"
Get-FileHash "$THROW\resources\app.asar" -Algorithm SHA256   # must be d3105967bad905d2...
```

Notes: `sync_patchmods.py` itself never deletes `_patchmods`; the
`Remove-Item` above is a deliberate manual operator step, on the
throwaway copy only. If a parent session ever approved a real live
install, rollback is the same two actions against the live paths
(restore the backed-up live stock `app.asar`, remove
`<live>\resources\LocalData\Utilities\_patchmods`), then hash-verify
and a stock sanity launch. Only after all 8.3 criteria pass in the
throwaway copy may that separate live decision be considered.

### 8.5 Remaining live-trial unknowns

- S1/S2 (README section 6): renderer `process.resourcesPath` in the
  real editor process; capture-chunk ordering vs the entry runtime
  under the real chunk queue (duplicate classic body scripts vs
  deferred head scripts; possible chunk-id 987654 collision).
- Spike section 7 items 1-8: `OnRegistered.Listen` live semantics;
  side effects of executing 32492/95228/71727 early; whether a first
  `Compile` can fire before the `OnRegistered` handler;
  `editorGenPath` populated (and mtimes changing) before the compiles
  being deduped; live success/failure result shapes; any compile
  caller bypassing the AV instance; module/token id stability across
  Studio updates (all ids here are for stock `d3105967...` /
  Studio 1.19.4689915).
- Coverage gaps unchanged from the proto: R1 exists only for
  editorview (B1: warn-off's gameview copy uncovered; compile-dedupe's
  host lives in editorview, so editorview R1 is the relevant window
  for it). Candidate-without-sync is not silent (R7): expect exactly
  the two `no _patchmods manifest found` log lines.
