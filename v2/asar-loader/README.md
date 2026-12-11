# v2 asar-loader — prototype (loader bootstrap + warn-off migration)

- Status: PROTOTYPE ONLY, contained in `v2/asar-loader/`. Nothing here was
  installed into the live Craftland Studio (`app.asar` untouched), nothing was
  built into `asar-patches/out-spec2`, no existing spec was modified, and
  nothing was committed. The candidate asar (`out/app.loader-proto.asar`)
  must never be copied over the live `app.asar` without the separate live-trial
  gates in section 7.
- Design source: `docs/audits/v2-asar-loader.md` (bootstrap anchors M1/R1,
  module contract, spec-by-spec disposition, spikes S1-S5).
- Stock base: `resources/app.asar.stock-d3105967`, 69,823,197 bytes,
  SHA256 `d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc`,
  625 leaves, 55 window JS leaves, Studio `package.json` version `1.19.4689915`
  (re-read from the stock asar during this prototype; matches the manifest).

## 1. Layout

```
v2/asar-loader/
  manifest.json                  deployed-layout manifest (source of truth, section 2.1)
  modules/warn-off.js            migrated warn-off module (renderer, external plain JS)
  snippets/main-loader.js        M1 snippet source (readable; spec is generated from it)
  snippets/renderer-loader.js    R1 snippet source (readable; spec is generated from it)
  specs/loader.spec.json         loader spec (same JSON format as asar-patches/specs/*.spec.json)
  tools/generate_loader_spec.py  snippets/*.js + anchors -> specs/loader.spec.json
  tools/verify_anchors.py        counts every loader find in CURRENT stock (target + global)
  tools/build_loader_proto.py    adapted builder; writes out/app.loader-proto.asar
  tools/verify_candidate.py      leaf diff + anchor-only proof + node --check from candidate
  tools/test_loader_proto.js     behavioral tests (warn-off, both snippets, DISABLE, isolation)
  out/app.loader-proto.asar      CANDIDATE (loader spec only; warn-off stays external)
  out/extracted/                 patched leaves from the builder run (2 files)
  out/_verify_chunks/            patched leaves extracted from the candidate by the verifier
  out/verify-report.json         machine-readable verification report
```

## 2. Loader contract

### 2.1 External modules directory (deployed layout)

The asar candidate contains ONLY the two bootstrap snippets. Behavior modules
live outside the asar, synced to:

```
<process.resourcesPath>/LocalData/Utilities/_patchmods/
  manifest.json        {"version":1,"stockPackage":"1.19.4689915",
                        "modules":[{"id":"warn-off","file":"modules/warn-off.js","contexts":["renderer"]}]}
  modules/warn-off.js  plain CommonJS: module.exports = function (api) { ... }
  DISABLE              optional empty file = kill switch (both snippets check it)
```

This repo directory mirrors that layout (`manifest.json` + `modules/warn-off.js`).
The sync/copy step to the install LocalData dir was NOT performed by this
prototype (prototype-only scope). Future sync must copy both files and
hash-verify them. Loader absence (dir/manifest missing) is safe by design:
the editor runs stock. A Studio update may wipe LocalData; re-sync afterwards.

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

### 2.2 Bootstrap anchors in this prototype spec (2 replacements)

| id | leaf (stock path) | find (count in stock) | replacement |
|---|---|---|---|
| M1 | `background.js` (main) | `(()=>{var __webpack_modules__={199:(e,t,n)=>{` — target 1, global window-JS 1 | main snippet + `;` + original find |
| R1 | `js/editorview.fb057455.js` | `(()=>{var e={106:(e,t,a)=>{` — target 1, global window-JS 1 | renderer snippet + `;` + original find |

Counts verified by `tools/verify_anchors.py` against the current stock asar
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

Old static spec (`asar-patches/specs/warn-off.spec.json`, unchanged): in the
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

## 3. Builder (adapted copy, original untouched)

`tools/build_loader_proto.py` imports the proven repack logic READ-ONLY from
`asar-patches/tools/lib/asar_io.py` (attribution in its docstring): <IIII
header pickle, 0x00 padding, SHA256 integrity only for replaced leaves,
exact-count enforcement, unchanged-repack==stock self-test. Deviations from
`asar-patches/tools/build_asar.py`: applies ONLY `loader.spec.json` (so the
ADR-rejected cache-server-v2 cannot leak in); writes a temp file in `out/`,
reparse-verifies it, then `os.replace`s (the original writes before
verifying); refuses any `--out` inside the live install dir or outside this
prototype root. Spec generation is separate (`generate_loader_spec.py` reads
the readable snippet sources) so the injected code stays reviewable JS.

## 4. Reproduce + verification evidence (this prototype run)

```
cd D:\Craftland Projects\_patch-sources\v2\asar-loader
python tools/generate_loader_spec.py
python tools/verify_anchors.py
python tools/build_loader_proto.py
python tools/verify_candidate.py
node --check snippets/main-loader.js && node --check snippets/renderer-loader.js && node --check modules/warn-off.js
node tools/test_loader_proto.js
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
  `6a00bb76ffccff21efca26a8db22b122cfadc0c6ec56de2f6b05eccde062c354`.
- Leaf diff (independent verifier): exactly 2 differing leaves of 625 —
  `background.js` 3,966,707 -> 3,970,065 bytes and
  `js/editorview.fb057455.js` 4,037,094 -> 4,042,050 bytes; re-applying the
  spec replacements to the STOCK leaves reproduces the candidate leaves
  exactly (anchor-only diff proof). Full record: `out/verify-report.json`.
- `node --check`: both patched chunks extracted FROM THE CANDIDATE pass
  (exit 0); snippet sources, `modules/warn-off.js` and the test file also pass.
- Behavioral tests: 29/29 pass (`node tools/test_loader_proto.js`) — warn-off
  drop/pass-through/exactness/brand idempotency + ctx guard; renderer capture
  ordering (console untouched before the simulated entry-runtime callback,
  wrapped after), DISABLE kill switch, snippet re-eval idempotency; main
  identity `wrapProtocol` with the real renderer-only manifest, throwing-module
  isolation (failed id unmarked/retryable, later module still runs), wrap
  composition order (first registered outermost), main DISABLE.

What this does NOT prove: actual behavior inside the real Studio process
(no live launch was performed — prototype-only scope). See spikes S1/S2.

## 5. Migration checklist per remaining spec

Dispositions follow the design doc section 5. "Remaining" = every current
`asar-patches/specs/*.spec.json` except warn-off (migrated above, modulo B1).
Counts are replacements in the current spec files.

| spec (repl) | disposition in v2 | next step / gate |
|---|---|---|
| warn-off (2) | DONE in proto as external `warn-off` (renderer) | Add R1-game (+R1-index) anchors, rebuild, re-verify; parity = 0 `Send UpdateResourceByData` warns in editor+gameview logs. Static spec stays in place until then (rollback). |
| log-noise (9) | SPLIT: console-level items -> loader module (e.g. `console-filters`): MapLoadingProgress warn prefix, Invalid-gfile warns, Unity stdout/stderr `is missing!` line filter, `console.userLogWarning` via setter-intercept (also fixes the LP/index miss D6 for free). `HandleLogMsg` pair (E+gameview) stays static until spike S3, then prototype-wrap `wr(93161).sy.prototype.HandleLogMsg`. | Watch the batch caveat: a console-level Unity filter drops a whole batched log call containing one bad line, vs stock-static per-line logic in module 31083. If parity counts show over-dropping, keep the two EGD `handleUnityLogs` replacements static and loader-filter only warn/userLogWarning. |
| startup-cache (2) | LOADER (main): implement as M2 `wrapProtocol` module (anchors counted 1/1 in INFO catalog but NOT yet in the spec). Strictly install-files scope only, `clone()` Responses before caching (ADR-004 lesson). | Add M2 open/close replacements to the loader spec (identity fallback already shipped in the M1 snippet), module + parity gate (cache log counts, cold/warm timings, no sprite regression). Static pair remains rollback until the gate passes. |
| cache-uptodate-fix (1) | LOADER candidate, phase 2 (after S3): wrap the sole ED definition `wr(57706).J.prototype.CheckCacheUpToDate` with a plain-fs mtime fast-path; removes the fragile 27-char anchor. Static until S3 proves reachability. | Spike S3, then parity (audio/terrain reimport counts). |
| audio-skip (1) | DELETE after cache-uptodate-fix parity (caller-side duplicate of the ED definition fix). | Keep static meanwhile (harmless belt-and-braces). |
| cache-server-v2 (3) | DELETE / DENY-LIST. Never loader-convert (ADR-004 rejected, sprite breakage). | Builder hygiene (active-set manifest, move to `specs/superseded/`) is P0 in the design doc and is a prerequisite for any production build; this prototype avoids the leak by applying only the loader spec. |
| no-throttle (1) | STAY STATIC (sole-copy anchor, stable). External `setBackgroundThrottling` alternative only if spike S4 proves the API in this Electron build. | None for v2.0. |
| atlas-skip (6) | STAY STATIC. Exports are sealed (`a.d` getters not configurable), so wrapping `dc` exports is impossible; the editorview 77677 definition (D1, `${o}x${d}` variant) needs an explicit disposition: patch it or declare accepted-miss with reason. | Builder duplicate-detection (design B1) must force that disposition; do not half-convert via factory-wrap. |
| mesh-parallel (1), bus-else-parallel (1) | STAY STATIC (sole copy in the tiny 6907 chunk; class-internal protocol reimplementation risk >> anchor benefit). | None. |
| mesh2collider-parallel (3) | STAY STATIC x3 (24010 in two chunks + 47938; builder verifies all copies present). | None. |
| pvr-parallel (2) | STAY STATIC x2 (already the model multi-copy patch: EGD 14635 + 1370 21370). | None. |
| scene-cow-p1 (1), scene-gzip-stash-p2 (2) | STAY STATIC (module-local identity/field contracts; external replica risks silent scene corruption). | None. |
| atlas-tier3-egd (12) | STAY STATIC (async-ifies callees AND all callers; an external async wrap leaves stock callers fire-and-forget). The 1370/21370 divergence (D8) stays a declared accepted-miss unless a separate BUS-flow product decision ports a subset. | None for the loader. |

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

- B1 (parity blocker for warn-off): prototype R1 exists only for editorview.
  Add R1-game (`js/gameview.ca581945.js`, anchor counted 1) — and R1-index
  (`js/index.6f5d739f.js`, counted 1) if index coverage is wanted — to
  `generate_loader_spec.py` ANCHORS, regenerate, re-run all section 4 checks.
  Until then, do not claim warn-off parity in gameview.
- B2 (live spikes S1/S2 before any live trial): stock-only probe build
  (candidate + synced pass-through logging module, in a throwaway install
  copy) logging resourcesPath/modulesDir, capture timing vs entry execution,
  and `wr(93161)`/`wr(57706)` reachability. DISABLE-file and missing-dir
  cases must show pure stock behavior + one log line each.
- B3 (production sync tooling): a small sync step (copy manifest+modules to
  `LocalData/Utilities/_patchmods` with hash verification) and the P0 builder
  hygiene (active-set manifest + cache-server-v2 deny-list/move, atomic
  output, dry-run) from the design doc section 6/8 — prerequisites for
  shipping any combined loader+static candidate.
- B4 (conversions, gated per phase): log-noise console-level module (with
  the batch-caveat parity check), startup-cache via M2, then S3-gated
  HandleLogMsg/CheckCacheUpToDate prototype wraps and audio-skip deletion.
  Everything else in section 5 stays static by deliberate decision.
