> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# v2 asar loader — duplication inventory + bootstrap loader design

- Date: 2026-12-11. Scope: research + design only. No live `app.asar`, no spec, and no candidate build was modified.
- Stock base: `resources/app.asar.stock-d3105967`, size 69,823,197 bytes, SHA256 `d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc`, 625 leaves, 55 window JS leaves (excl. `node_modules`), Studio `1.19.4689915` (`package.json` in asar).
- Method: parsed stock with existing `asar-patches/tools/lib/asar_io.py:parse_asar/extract_blobs`; counted every spec `find` in every JS leaf; searched semantic markers (function names, literal strings, module ids) across all 55 window chunks; extracted the module id containing each hit (last `\d+:(args)=>{` header before the hit — heuristic, verified against export maps `dc:()=>X`). Module-id attributions below were cross-checked with the export map inside each module header.
- Companion docs: `docs/audits/v2-migration-plan-2026-12-11.md` (sketch this doc details), `docs/decisions/ADR-004-reject-cache-server.md`, `docs/audits/code-audit-2026-12-11.md:15`.

## 0. Correction to the premise (read first)

The brief says "14 active specs (47 replacements)". On disk there are **15** spec files in `asar-patches/specs/*.json` totalling **47 replacements**, and `tools/build_asar.py --list` (which globs `specs/*.json`) includes all 15. The intended active set is **14 specs / 44 replacements**, excluding `cache-server-v2` (3 replacements):

- `docs/audits/code-audit-2026-12-11.md:15`: "14 spec / 44 replacement (khong tinh cache-server-v2 bi loai tru)".
- `docs/ADDENDUM-2026-12-11.md:12`: final12 = all listed specs "tru cache-server-v2".
- ADR-004: `cache-server-v2` was moved to `specs/superseded/` on paper and rejected (even the stat-validated v2 broke sprites live: final2 `53218ebf...` = HONG). The file was never actually moved — it still sits in `specs/` root.

Consequence: **a default builder run today does not reproduce final12; it silently adds the ADR-rejected cache-server-v2.** This is risk #1 (§7) and builder-v2 item B5 (§6) fixes it with an active-set manifest + deny-list. All counts below use: 15 files / 47 replacements on disk, 14 / 44 intended-active.

## 1. Inventory: spec → chunks → replacements

Distinct touched chunks: 11 (`background.js`, `js/6907.2ccb9400.js`, `js/1370.085cbc7b.js`, `js/common~.2f85043b.js`, `js/common~E.09b29c2c.js`, `js/common~ED.64350366.js`, `js/common~EGD.b50e4727.js`, `js/common~GD.78a09702.js`, `js/common~LGP.9039be6a.js`, `js/editorview.fb057455.js`, `js/gameview.ca581945.js`).

| spec id | risk | repl | chunks (replacements per chunk) |
|---|---|---|---|
| atlas-skip | medium | 6 | editorview×3, 1370×1, common~GD×2 |
| audio-skip | medium | 1 | common~EGD×1 |
| bus-else-parallel | low | 1 | 6907×1 |
| cache-server-v2 | medium | 3 | background×3 — **REJECTED (ADR-004), must leave active set** |
| cache-uptodate-fix | medium | 1 | common~ED×1 |
| log-noise | low | 9 | common~E×2, gameview×2, common~ED×1, common~LGP×1, common~EGD×3 |
| mesh-parallel | medium | 1 | 6907×1 |
| mesh2collider-parallel | low | 3 | common~EGD×1, common~GD×1, editorview×1 |
| no-throttle | low | 1 | background×1 |
| pvr-parallel | low | 2 | common~EGD×1, 1370×1 |
| scene-cow-p1 | high | 1 | common~E×1 |
| scene-gzip-stash-p2 | high | 2 | common~E×1, common~×1 |
| startup-cache | medium | 2 | background×2 |
| atlas-tier3-egd | high | 12 | common~EGD×12 |
| warn-off | low | 2 | common~E×1, gameview×1 |

All 47 `find` strings occur in stock exactly `count` times in their target chunk (verified). Exact-string duplicates in *other* chunks exist only for log-noise E↔gameview (2 pairs) and warn-off E↔gameview (1 pair) — and both copies are patched. **Exact-string uniqueness is therefore true but misleading**: the real duplication is semantic (same source module, renamed locals), which §2 documents.

Overlap pressure: `common~EGD` is touched by 5 specs (18 replacements: audio-skip 1 + log-noise 3 + mesh2collider 1 + pvr-parallel 1 + tier3 12); `background.js` by 3 specs (6); `common~E` by 4 specs (5). Builder applies specs cumulatively in filename order (`load_specs` sorts the glob), so a later spec's `find` must match post-patch text if regions overlap — today regions are disjoint, but nothing enforces that.

## 2. Duplication findings (the `dc()` lesson, generalized)

### 2.0 Why duplicates exist (mechanism)

1. **Same webpack module id in multiple chunks.** Webpack runtime chunk processing does `for(i in s) a.m[i]=s[i]` (`a.m` = module factory registry) and caches executed modules in `a.c`. A later chunk push overwrites the *factory* for a module id, but an already-required module stays cached. Which copy executes depends on load order + first-require timing in each window.
2. **Per-window chunk sets differ** (`editorview.html` / `gameview.html` / `index.html` / `debugView.html` script lists). E.g. editorview window loads `common~EGD, common~ED, common~EGP, common~E, common~LE, … + editorview` — **not** `common~GD`. gameview loads `common~GD, common~LGP, common~EGD…` — **not** `common~E/common~ED`. index (launcher) loads `common~LP, common~LGP…` — neither E nor EGD. So one source module legitimately ships as: a `common~X` copy (some windows) and an embedded copy inside the entry chunk (editorview/gameview), with different local variable mangling.
3. **Async chunks** `1370`, `6907`, `2650 (common~)`, `1393`… are loaded on demand via `a.e()/a.l()` using the runtime chunk map `a.u=e=>"js/"+({2650:"common~",4311:"common~GD",…}[e]||e)+"."+{1370:"085cbc7b",4311:"78a09702",…}[e]+".js"` (editorview runtime). Their modules register only when the flow first needs them — after all static patches that assumed "the EGD copy is the copy" may already be dead.
4. **Export getters are sealed.** Webpack `a.d=(e,t)=>{for(var r in t)…Object.defineProperty(e,r,{enumerable:!0,get:t[r]})}` — no `configurable:true`, so harmony exports cannot be redefined later (assignment throws in strict mode). This kills the naive loader idea "wrap `exports.dc`"; §5 accounts for it.

### 2.1 `dc` / image-merge — module 77677 (atlas-skip) — PARTIAL MISS

Function `async function D/C(e,t=!0)` (local name differs per chunk), export `dc:()=>D` in GD `@888910` (module 77677), `dc:()=>C` in editorview `@3502342` (module 77677 — same id, embedded copy). Body marker `image merge: invalid canvas size ${o}x${u}` (GD) vs `${o}x${d}` (editorview) — the atlas-skip GD definition guard anchor uses the GD variant and therefore **cannot match the editorview definition**.

Callsites of module 77677:
- GD `(0,d.dc)(m,f.gap>=2)` @605475 — covered transitively by the GD definition guard. ✓
- editorview `(0,p.dc)(m,_.gap>=2)` @826074 — covered by the patched editorview callsite. ✓
- `common~E` module 2581 `(0,c.dc)(s,e.gap>=2)` @9685 (`c=n(77677)`; module re-exports `d:()=>c.dc`) — **not patched**; this copy has its own md5 guard (`buildAtlas skip for "+e.resourceId`) but then calls `dc` unconditionally. In the editorview window this path resolves to the **unguarded editorview 77677 definition**. ✗ (perf-only: redundant repack, never wrong output)
- 1370 module 21370 `x=a(77677)`, `(0,M.d)(s,e.gap>=2)` @31102 — covered by the 1370 callsite guard. ✓ (`M.d` is the same 77677 export under the 1370 chunk's alias.)
- ED also has a `dc:()=>k` (module 44975, a class `k extends …`) — unrelated function, false positive for name-only searches.

Verdict: definition-level guard exists in 1 of 2 definition copies; callsite guards in 2 of 4 callsites; E-mod2581 path in editorview window is the hole. Builder v2 must force an explicit disposition for the editorview 77677 definition (patch variant `${o}x${d}` or accepted-miss with reason).

### 2.2 GIF frame extraction — module 20612 (atlas-skip #2/#5) — OK, model case

Same module id 20612 embedded in GD (@608852, `I=P.map((e=>"number"===typeof e.delay?…))`) and editorview (@829451, `S=A.map(…)`). Both patched; windows are disjoint so both patches are required and present. `"Cache","Gif"` occurs only in these two copies. This is the pattern §6 automates.

### 2.3 Mesh2Collider loops (mesh2collider-parallel) — OK; two negatives

- Module 24010 (same id) in GD @623851 and editorview @885675 — both patched. ✓
- EGD module 47938 separate loop (`for(let t of e)if(t.endsWith(".~@FFFUB")…)` @2199181) — patched. ✓
- Negatives checked: 1370 `~@FFMC` hits (mod 21370) are `loadPacItem` path construction, not conversion loops. ED and index module 15128 `".~@FFFUB"` is a CacheServerUrl path fallback (`OrgExtName||".~@FFFUB"`), not a loop. No missed conversion copy. ✓

### 2.4 `HandleLogMsg` (log-noise) — OK for the bridge class; different class in editorview

- Module 93161 (bridge/Unity class, exported `sy:()=>x` in E / `sy:()=>v` in gameview) — identical body `HandleLogMsg(e){switch(e.logType){case 0:console.userLog…` in `common~E` @807353 and `gameview` @122081. Both patched. ✓ Editorview window loads `common~E`, so the patched copy is active there.
- Editorview's own scene-viewer class (module 26194) has a *different* `HandleLogMsg` @2017091: `HandleLogMsg(e){4==e.logType&&Df.A.show({type:"error",content:(0,J.$t)(e.locKey),duration:2e3})}` — logType-4 toast only. Not patched. Semantics differ (the missing-script filter targets `locKey` via `console.userLog*` in 93161); whether logType-4 toasts ever carry missing-script noise is a live-check item (§7), severity low.

### 2.5 `MapLoadingProgress` warn (log-noise) — OK, no hidden copies

Statement copies only in E @809058 and gameview @123786 (both module 93161, both patched). GD/LP/editorview hits are the protobuf codec `U2V_MapLoadingProgress` (decode/encode), and editorview's own MapLoading handler @1019014 calls `OnProgress` with no `console.warn`. No miss. ✓

### 2.6 `console.userLogWarning=` assignment (log-noise) — MISSED COPY (LP)

Identical assignment in EGD @2549843 (patched) and `common~LP` @593617 (**not patched**). LP loads only in index/launcher window, so the "is missing!" suppression never applies there. Low impact (launcher rarely emits resource warnings) but it is exactly the `dc()` pattern: same code, second chunk, silent partial coverage.

### 2.7 `CheckCacheUpToDate` (cache-uptodate-fix, audio-skip) — sole definition, redundant caller patch

Real definition: ED module 57706 @920777 `CheckCacheUpToDate(e,t,a){const r=this.GetFullPath(e),i=this.projectFolder+"Cache\\"+t.fileId,o=i+".info";…}` (class exported `J:()=>Ce`). `t.__infoMd5=s;try{let e=!0;` (the spec anchor, 27 chars — shortest in the set) occurs once, inside this definition. ✓
ED module 42506 is a delegating facade (`return this.project.CheckCacheUpToDate(e,t,a)`), not a copy. EGD callers: module 47938 (terrain), module 52924 (`D(e,t,i,n,r,o)` assetbundle), module 66600 (audio, exported `fG:()=>E`). audio-skip patches the 66600 caller; cache-uptodate-fix patches the sole definition. If the ED mtime fast-path is correct, audio-skip is redundant belt-and-braces (both in final12 today). Keep both until parity-proven, then drop audio-skip (§5).

### 2.8 Packaging class (atlas-tier3-egd, pvr-parallel, atlas-skip v2) — TWO divergent modules; tier3 covers one

- EGD module 14635: `SaveOrDelete(e,t,i=!1){…if(!i&&e.endsWith("Server"))return void this.allServerData…}` @533901; `async packageAtlas(e)` @548403; `saveResoucePackage(e,t){` @580281; `packagePckLet(e,{cfg:t,pcks:i},n,r){` @582561; `async packPckStrategies(e,t){` @579018.
- 1370 module 21370 (async BUS chunk, class exported `BatchUploadStoreExt:()=>jt`): `SaveOrDelete(e,t){…}` @40185 — **different signature** (no `i` param, no Server-push branch); `async packageAtlas(e){` @29029; `saveResoucePackage` calls @38296ff; `async packagePckLet(e,{cfg:t,pcks:a},i,r){` @37408 (already async here); `async packPckStrategies` @31263 (already awaits `packagePckLet`).
- tier3's 12 replacements target only 14635. Its `find`s literally do not match 21370 (e.g. `SaveOrDelete(e,t,i=!1){if(null!=t&&…` count in 1370 = 0). So async Export/SaveOrDelete, `.fp.json` sidecar skip, Prepare-keeps-packages, and the sweep apply **only when the 14635 flow runs** (editor/game/debug windows); the 1370 BUS/batchupload flow keeps stock synchronous semantics. pvr-parallel, by contrast, correctly patches both `packageAtlas` copies (`await f(a,"Android"),await f(a,"WebGL"),await f(a,"Ios");` EGD @548811 and `await p(o,"Android"),…` 1370 @29356). ✓/✗ split.
- `buildAtlasEntity` string: only 1370 (def @30368 + caller in `buildAtlas` @28969). The E module-2581 and editorview-chunk buildAtlas-like functions are separate copies (§2.1).

### 2.9 `zipContentData` / scene-gzip-stash-p2 — three classes, one patched flow

Definitions/calls: E module 47906 (def-family, 3 calls; patched call @328554 `this.zipContentData(g);let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);`); `common~` module 94428 (call @204583, def @204848 — P2b reuse patched here); editorview module 26194 (2 calls @2109307/@2109770 for RuntimeData/ClientRuntimeData, def @2111440 — **not patched**). The editorview flow re-gzips stock-style; the stash/reuse pair only connects E→common~. Perf-only miss in editorview runtime-data path, correctness unaffected. `Dt.split` (`class Dt{static split(e){`) is sole-global in E. ✓ (scene-cow anchor itself is single-copy.)

### 2.10 `handleUnityLogs` (log-noise) — sole definition; name-collision trap

Real def: EGD module 31083 @952793 `handleUnityLogs(e=!1){…}` with siblings `ignoreUnityLog/printUnityLog/delayHandleUnityLogs/maybeCallstack` in the same module. log-noise patches inside it (`!!e.includes("Filename: currently not available on il2cpp Line")` @… count 1; `e?console.error("Unity stderr: "+i):console.log("Unity stdout: "+i)` count 2; both EGD-only). All other `handleUnity*` hits in GD/editorview are `handleUnityDrop/handleUnityContextmenu` — different functions; a naive signature search over-reports duplication here. ✓ sole copy.

### 2.11 `Invalid gfile desc` (log-noise) — OK

ED (`console.warn("Invalid gfile desc from "+this.fileType),o=u.q`) and LGP (`…,r=m.q`) — divergent tails, both patched, sole copies. ✓

### 2.12 6907 BUS slave (mesh-parallel, bus-else-parallel) — sole copy

`BUSPreviewModule_Slave` and module 66907 exist only in `js/6907.2ccb9400.js` (3,345 bytes, async chunk). The many `loadData` hits in `common~LE` (123) are protobuf codec methods, unrelated. ✓

### 2.13 Summary of actual misses / accepted divergences

| # | Function | Copies | Patched | Miss |
|---|---|---|---|---|
| D1 | dc 77677 def | GD, editorview | GD only | editorview def + E-2581 callsite path (perf) |
| D6 | userLogWarning assign | EGD, LP | EGD only | LP/index window (low) |
| D8 | packaging 14635 vs 21370 | both modules | 14635 (tier3); both (pvr) | 1370 BUS flow keeps stock tier3 semantics (by divergence, undeclared) |
| D9 | zipContentData | E-47906, ~-94428, editorview-26194 | E + ~ | editorview runtime-data flow re-gzips (perf) |
| D4 | HandleLogMsg | 93161×2, 26194-editorview | 93161×2 | 26194 different body — declare n/a or live-check |

Everything else is either sole-copy or correctly multi-patched (20612, 24010+47938, 93161, MapLoadingProgress, CheckCache, Invalid-gfile, 6907, handleUnityLogs, Dt.split).

## 3. Loader v2 — goals and non-goals

Goals: (G1) reduce fragile anchors from 47 to 2–4 bootstrap anchors; failure of a bootstrap anchor ⇒ stock editor runs (build-time fail or runtime no-op), never a half-patched editor. (G2) move behavior code to plain readable JS in repo, unit-testable with `node --check`/node tests. (G3) make duplication impossible to miss: console-level patches cover all copies at once; module-level patches are enumerated by the builder (§6).
Non-goals: replacing tier3/scene COW semantics from outside (§5 keeps them static); patching every window (capture/debug/urlview entries are out of v2.0 scope — no current spec behavior depends on them except debugView loading GD/EGD/ED stock); hiding from updates — if Studio renumbers modules, loader modules feature-detect and no-op.

## 4. Bootstrap loader design

### 4.1 External module directory

Repo source of truth (new, not in asar): `asar-patches/loader-modules/` → synced by builder/install step to:

```
<process.resourcesPath>/LocalData/Utilities/_patchmods/
  manifest.json        {"version":1,"stockPackage":"1.19.4689915","modules":[{"id":"console-filters","file":"modules/console-filters.js","contexts":["renderer"]}, …]}
  modules/*.js         plain CommonJS: module.exports = function(api){…}
  DISABLE              optional empty file = kill switch (loader no-ops)
  logs/patchmod-main.log   (main process only, best-effort)
```

`LocalData` is the stock extra-data root (`GetLocalDataDirName(){return"LocalData"}` background @2195877; `GetExtraDataRoot()` = `__dirname` up to `app.asar` + `LocalData/`; on disk `resources/LocalData/{EditorApp,GameApp,Package,ProjectTemplate,StreamingAssets,Utilities}` — `Utilities/` exists). Resolution ladder (main): `process.resourcesPath+"/LocalData/Utilities/_patchmods"`, fallback `__dirname`-substring derivation (same trick as stock `GetExtraDataRoot`). Renderer ladder: `process.resourcesPath` (Electron exposes it in nodeIntegration renderers — spike S1 §7 must verify non-empty here), fallback `ipcRenderer.invoke("ipc.app.getPath","exe")` → sibling `resources/LocalData/…` (stock main already handles `ipc.app.getPath`). If resolution fails: loader logs once and no-ops (stock behavior).

Sync step: builder `--sync-modules` (or a tiny `tools/sync_patchmods.py`) copies `loader-modules/` → LocalData dir with hash verification. Updating Studio may wipe/replace install `LocalData` contents — re-run sync after every Studio update; loader absence is safe by design.

### 4.2 Main process (background.js) — anchor M1 (+ optional M2)

Injection at file head (before the webpack IIFE; license comment stays first):

- Anchor (count=1 in background.js, 0 in all other window JS): `(()=>{var __webpack_modules__={199:(e,t,n)=>{`
- Replacement: `<loader-main-snippet>;(()=>{var __webpack_modules__={199:(e,t,n)=>{` (loader is a self-contained IIFE string, ~1–2 KB, terminated with `;`).

`loader-main-snippet` duties (all inside `try/catch`, any failure ⇒ identity behavior):
1. Idempotency: `if(globalThis.__patchLoaderMainV2) return;` set marker + registry `new Set()`.
2. Resolve modules dir (§4.1 ladder); if `DISABLE` exists or dir/manifest missing/unparseable ⇒ no-op (still defines identity `wrapProtocol` passthrough, see M2).
3. Load manifest; for each `contexts` includes `"main"`: `try{ const fn=require(file); fn(api); }catch(e){ log once }` — one bad module never blocks others or startup. Modules load **synchronously during snippet execution**, i.e. at main-process start, strictly before `startup()` → `createScheme("app",…)` (background @3214138 `this.createScheme("app",$().join(process.resourcesPath,…))`). This ordering is what makes M2 registration safe.
4. `api` surface: `{ctx:"main", fs:require("fs"), path:require("path"), electron:require("electron"), resourcesPath, localDataDir, modulesDir, log(id,msg), has(id), mark(id), onProtocolWrap(fn)}`. `onProtocolWrap` appends to an internal list; `wrapProtocol(handler)` composes them (first registered = outermost) or returns `handler` unchanged if list empty/loader disabled.

Optional anchor M2 (only needed if/when startup-cache converts, §5) — wrap the stock `app://` handler in place, 2 replacements, both count=1 in background.js:
- open: `createScheme(e,t=__dirname){d.protocol.handle(e,(async n=>{` → `createScheme(e,t=__dirname){d.protocol.handle(e,(globalThis.__patchLoaderMainV2?.wrapProtocol||(h=>h))((async n=>{`
- close: `u}})}))}initModule(){` (@ end of handler `new Response(Buffer.from(l),{status:200,headers:{"Content-Type":u}})}))}`) → `u}})})))}initModule(){` (one extra `)` closes `wrapProtocol(`).
If M1 failed to install (modules dir absent), `wrapProtocol` is still defined as identity by the snippet's early-exit path — so M2 alone degrades to stock handler. If M2's close anchor breaks on update, the whole loader spec fails at build time ⇒ stock asar ships. Safe both ways.

Fallback anchor if module id `199` renumbers: `d.app.whenReady().then((()=>{` (count=1, @3365683). Degraded semantics: loader installs after `startup()` may already have registered `app://` ⇒ `protocol.handle` second registration would throw — modules must therefore feature-detect (if `app://` already handled, `onProtocolWrap` registrations are dropped with a log line). Documented degraded mode, never a crash.

### 4.3 Renderer (editorview entry) — anchor R1 (+ capture chunk)

Injection at entry file head, per entry (editorview primary; gameview/index same snippet, own anchors):

- editorview anchor (count=1 in file, unique globally): `(()=>{var e={106:(e,t,a)=>{`
- gameview anchor: `(()=>{var e={363:(e,t,i)=>{` · index anchor: `(()=>{var e={196:(e,t,a)=>{`
- Replacement: `<loader-renderer-snippet>;(()=>{var e={…original…`

`loader-renderer-snippet` duties:
1. Idempotency marker/registry on `globalThis` (survives the duplicate `<script>` re-loads present in the html files — commons are listed twice (defer + body-end); entries load once).
2. **Seed a capture chunk** before the entry runtime executes:
   `(globalThis.webpackChunkFE=globalThis.webpackChunkFE||[]).push([[987654],{},function(a){globalThis.__patchWR=a;}]);`
   Why this works (evidence §2.0): defer-loaded common chunks execute first and queue via plain `Array.push`; the entry file executes last, its runtime runs `r.forEach(t…)` processing the queue, and chunk processing calls the optional runtime callback `l(a)` with the entry's `__webpack_require__` (`if(l)var d=l(a)`). Our seeded chunk is last in queue ⇒ commons registered, callback runs **before** the entry module executes (`a.O(…,(()=>a(a.s=21096)))` at tail). `__patchWR` then offers `wr(id)` (require by module id), `wr.m` (factory registry), `wr.c` (cache).
3. Resolve modules dir (§4.1 ladder; renderer has full Node: stock proves it — webpack externals `79896:e=>{e.exports=require("fs")}`, `84157:e=>{e.exports=require("electron")}` in editorview; `OpenWindow` sets `a.nodeIntegration=!0,a.sandbox=!1,a.contextIsolation=!1` background @2180332). Read manifest synchronously (small; startup-blocking budget: treat >200 ms as failure ⇒ no-op); load `contexts:["renderer"]` modules inside the capture callback (i.e. synchronously during chunk processing, before app code runs) — console wrappers must be installed at this point to catch early logs.
4. `api` surface: `{ctx:"renderer", globalThis, fs, path, ipcRenderer, wr (may be undefined), requireModule(id), log(id,msg), has(id), mark(id), origConsole:{warn,log,error}}`. Modules must feature-detect `wr` and specific exports before patching prototypes.

Tail alternative (documented, not chosen as primary): append before `//# sourceMappingURL=editorview.fb057455.js.map` (count=1) and push the capture chunk through the already-bound `webpackChunkFE.push` — callback fires synchronously during push but **after** entry execution. Prototype patches still work (lookup is at call time), factory wraps do not. Head R1 is strictly more capable; keep tail only as fallback if the head anchor renumbers but the tail comment survives.

Async-chunk caveat: factories for 1370/6907/2650 register later via `a.e()`. A module needing `wr(21370)` must poll `wr.m[21370]` (loader helper `api.whenModule(id,fn)` with timeout) and accept the race: if the module was already required+cached before the poll wrapped it, factory-wrapping is a no-op — declare per-module disposition (§6). V2.0 renderer modules (console-level) need no polling.

### 4.4 Loader module contract (both contexts)

```js
// modules/console-filters.js  (example, renderer)
module.exports = function(api){
  if (api.has("console-filters")) return;      // idempotent
  if (api.ctx !== "renderer") return;          // context guard
  api.mark("console-filters");
  const {warn, log, error} = api.origConsole;
  const dropWarn = (a)=> typeof a[0]==="string" && (a[0].startsWith("Debug: MapLoadingProgress") || a[0].startsWith("Send UpdateResourceByData to Unity") || a[0].startsWith("Invalid gfile desc from "));
  console.warn = function(...a){ if(dropWarn(a)) return; return warn.apply(this,a); };
  console.log  = function(...a){ if(typeof a[0]==="string" && a[0].startsWith("Unity stdout: ") && a[0].includes("is missing!")) return; return log.apply(this,a); };
  console.error= function(...a){ if(typeof a[0]==="string" && a[0].startsWith("Unity stderr: ") && a[0].includes("is missing!")) return; return error.apply(this,a); };
};
```
Rules: (R-a) every module body wrapped by loader in try/catch; module failure logs `[patchmod] <id> failed: …` once and leaves other modules + stock untouched. (R-b) modules never throw out of `mark()` ordering — mark only after successful install, so a failed module may retry on next window. (R-c) own log lines use prefix `[patchmod]` and bypass filters (filters check stock prefixes only). (R-d) no module may register a second `protocol.handle` for an already-handled scheme. (R-e) compat guard: module checks `api.stockPackage` from manifest (main reads asar `package.json` version; renderer receives majority: main cannot pass per-window, so manifest carries expected version and modules compare with `api.stockPackage` when present, else proceed feature-detected).

### 4.5 Order/idempotency requirements (normative)

1. Main: M1 snippet runs before any webpack module; module loads synchronous; protocol wrappers registered synchronously ⇒ effective at `createScheme` time. Async module load is forbidden for protocol wrappers (identity fallback applies).
2. Renderer: capture callback runs after common-chunk registration, before entry execution; console wrappers installed synchronously inside it. No `setTimeout` deferral for v2.0 modules.
3. Re-injection (window reload, duplicate script tags, entry re-execution): globalThis registry makes second load a no-op; `console.*` wrappers check a `__patchmodWrapped` brand to avoid double-wrap stacking.
4. Async chunk modules: poll-with-timeout; timeout ⇒ log + no-op (stock).

## 5. Spec-by-spec mapping to loader or static

| spec | disposition | reason (evidence) |
|---|---|---|
| warn-off | **Loader** `console-filters` (renderer) | Stock call is `console.warn("Send UpdateResourceByData to Unity",…)` in mod-93161 copies (E+gameview). One global `console.warn` prefix filter covers both copies and any future copy/window (incl. LP/index where stock may warn later). |
| log-noise | **Split** | Loader: MapLoadingProgress warn (console.warn prefix); Unity stdout/stderr "is missing!" (console.log/error line filter — caveat below); `console.userLogWarning` filter via `Object.defineProperty(console,"userLogWarning",{set})` setter-intercept (both EGD and LP assign it later; wrapper installed in setter survives overwrite) — this also fixes D6 (LP miss) for free. Static stays (phase 2 decision): `HandleLogMsg` mod-93161 class filter can become a prototype wrap (`wr(93161).sy.prototype.HandleLogMsg`, class *is* exported) after spike S3; `Invalid gfile desc` warns are mid-expression (`console.warn(…),o=u.q`) — convertible as warn-prefix drop (return value unused) but equally fine static; convert with the rest of log-noise. Batch caveat: `handleUnityLogs` joins lines before `console.log("Unity stdout: "+i)`; a console-level filter drops a whole batch containing one bad line vs stock-static per-line logic in mod 31083. If parity checks (§8 gate) show over-dropping, keep the two EGD handleUnityLogs replacements static and loader-filter only warn/userLogWarning. |
| cache-uptodate-fix | **Loader candidate (phase 2)**; static until then | Sole def ED mod 57706, class exported `J:()=>Ce` ⇒ `wr(57706).J.prototype.CheckCacheUpToDate` wrappable in editorview/debug windows (ED loads there; gameview has no ED — calls come from EGD modules which delegate via `u.CheckCacheUpToDate` to the ED class instance, so one prototype wrap covers terrain/assetbundle/audio callers). Wrapper reimplements mtime fast-path with plain `fs` (args `e,t`; needs `this.projectFolder`/`GetFullPath` — available on `this`). Eliminates the set's shortest/most fragile anchor (27 chars). Spike S3 verifies reachability. |
| audio-skip | **Delete after above parity** | Caller-side duplicate of cache-uptodate-fix (§2.7). Removing reduces EGD churn. Until ED wrap proven live, keep static (harmless). |
| startup-cache | **Loader (main protocol wrapper)** | Logic is plain Node fs/path + Response handling; M2 anchor pair wraps stock handler; external module implements stat-keyed cache (size+mtimeMs key, install-files scope only — preserve stock scope: cache only when resolved under `__dirname` install root, never `LocalData` project cache files; ADR-004 lesson). Must `clone()` Responses before caching (body single-consumption). Parity gate: `load cache` log counts + cold/warm open timings. Static pair remains the rollback until gate passes. |
| cache-server-v2 | **Delete / deny-list. Never loader-convert.** | ADR-004 rejected (sprite breakage, incl. stat-validated v2). Move file to `specs/superseded/`, builder deny-list (§6 B5). Loader must not reintroduce a RAM cache for the project CacheServer (`this.cacheServer=i` background @2427114) — that server serves mutable project files. |
| no-throttle | **Stay static** (1 replacement) | External alternative (`app.on("browser-window-created")` + `webContents.setBackgroundThrottling(false)`) uses an API whose presence in this Electron build is unverified (spike S4); the static anchor `a.contextIsolation=!1;` (count=1, in `OpenWindow` @2180332, alongside `nodeIntegration=!0`) is sole-copy and stable. Revisit only if S4 proves the API. |
| atlas-skip | **Stay static (all 6)** | `dc` is a module-local function; exports sealed by `a.d` (no `configurable`) — proven §2.0.4, so exports-wrapping is impossible. Factory-wrapping via `wr.m[77677]` substitution is theoretically possible (capture runs before first require) but strictly more fragile than the definition guard, and the editorview-definition anchor divergence (GD `${o}x${u}` vs editorview `${o}x${d}`) is a one-line follow-up static variant. GIF guards need module locals (`g/h/A` FS + `CurrentProjectFolder`) — internal functions, not exported methods. Builder (§6) must disposition the editorview 77677 def (D1). |
| mesh-parallel, bus-else-parallel | **Stay static** | Sole copy in tiny 6907 chunk; functions are class-internal (`P.loadData` locals `a/s/p`); external reimplementation would replicate the Unity `Message("UpdateResourceByData",…)` protocol — high regression risk, near-zero anchor benefit. |
| mesh2collider-parallel | **Stay static ×3** | Three internal loops (24010×2 + 47938); bounded-4 worker logic embedded with locals (tool path vars, `x/J/Y` runners). Loader would need factory-wrap + reimplementation. Builder verifies all three copies present (already true). |
| pvr-parallel | **Stay static ×2** | One-line `Promise.allSettled` in both packaging copies (14635 + 21370) — already the model multi-copy patch. |
| scene-cow-p1, scene-gzip-stash-p2 | **Stay static** (per brief + evidence) | COW rewrites `Dt.split` object-identity semantics using module-local helpers (`St/Mt/At`, `q.A` clone) — external replica must be byte-semantic-identical or scene save corrupts silently; class not proven prototype-reachable. Gzip stash couples E-mod47906 call → `e._gzPrebuild` field → common~-mod94428 save flow; a prototype wrap of `zipContentData` alone cannot produce the P2b reuse (different class/flow). Cross-chunk field contract is exactly what static pairs express best. |
| atlas-tier3-egd | **Stay static (12)** | It async-ifies `SaveOrDelete/Export/packagePckLet/…` *and all their callers* (`await` propagation #2/#4/#6/#7/#9/#10). An external async prototype wrap leaves stock callers fire-and-forget ⇒ races with packaging reads. 1370-mod21370 divergence (D8) is declared accepted-miss for tier3; porting a tier3-subset to 21370 is a separate product decision (BUS flow speed), not a loader task. |

Net anchor reduction if phases complete: background M1 (+M2 pair) + renderer R1 per entry (editorview/gameview/index) replace warn-off (2), log-noise console-level (6 of 9), startup-cache (2) immediately; cache-uptodate-fix (1) and HandleLogMsg (2) after spikes. Everything else stays static by deliberate decision, with builder duplicate enforcement (§6) as the safety net.

## 6. Builder v2 additions (`tools/build_asar.py` evolve, format-compatible)

Current builder facts to build on: `load_specs` globs `specs/*.json` sorted; cumulative application; self-test `unchanged == stock`; verify-after-write by reparse (`build_asar` then `out_path.write_bytes(out)` **before** verification — a failed verify leaves a corrupt candidate at the target path today).

- **B1 Duplicate-copy detection (core).** New pre-build pass over *all* window JS leaves (55): (a) tolerant webpack module-map extraction per chunk — find `\d+:(args)=>{` headers, brace-match spans with a string/comment/template-aware scanner; if a span fails to balance, pass aborts with "manual disposition required" (fail-safe, never silently passes). (b) Signature registry (seeded from §2, stored in `tools/lib/signatures.json`): entries `{id, moduleIds:[77677], markers:["image merge: invalid canvas size","image_info.json"], specs:["atlas-skip"]}` covering at least: 77677 dc, 20612 GIF, 24010+47938 FFMC loops, 93161 HandleLogMsg-switch, 26194 editorview HandleLogMsg variant (`4==e.logType&&`), 57706 `CheckCacheUpToDate(e,t,a){const`, 14635/21370 `SaveOrDelete(`+`packageAtlas`, 47906/94428/26194 `zipContentData(e){`, 66907 `BUSPreviewModule_Slave`, 31083 `handleUnityLogs(e=!1){`, 15128 `OrgExtName||".~@FFFUB"` (negative control). (c) For each signature × chunk × module-span hit, require a disposition in the spec: `patched` (a replacement `find` occurs inside that span), `accepted-miss` (with `reason`), or `loader` (covered by a named loader module id). Missing disposition ⇒ build fails listing chunk+module+offset. Same-module-id-in-two-chunks and same-marker-different-module-id both fail without disposition — D1/D6/D8 would have been caught.
- **B2 Chunk resolution by id, not hash filename.** Spec `path` may be `{"chunkId":4311}` or `{"chunkName":"common~GD"}` (legacy filename paths still accepted). Builder extracts the runtime map `a.u=e=>"js/"+({2650:"common~",4311:"common~GD",…}[e]||e)+"."+{1370:"085cbc7b",4311:"78a09702",…}[e]+".js"` from any entry leaf (regex over the two object literals) and the push id `push([[4311],{` per chunk; resolves id→leaf unambiguously or fails. Hash renames on Studio update then require zero spec edits.
- **B3 Dry-run diff.** `--dry-run`: apply in memory, print per-spec/per-file unified diffs (context ±120 chars around each replacement, before/after lengths), per-`find` counts in target *and* other chunks (the D-audit table), signature/disposition report (B1), and output SHA256 preview. Writes nothing (assert out path untouched). Exit non-zero on any B1/B5 failure.
- **B4 Atomic output.** Build to `<out>.tmp-<pid>` in the same directory, run existing reparse-verify against the temp file, `fsync`, then `os.replace()` over the target. Same for extracted dir (build sibling temp, swap-rename; keep the existing unsafe-`--extracted-dir` refusal). A failed verify now leaves the previous good candidate intact — fixing today's write-before-verify window.
- **B5 Active-set manifest + deny-list.** `specs/active.json`: ordered list of the 14 intended ids. Builder default = manifest list (unknown ids in manifest ⇒ fail); any `specs/*.json` not in manifest prints `INACTIVE` in `--list` and is refused unless `--allow-inactive <id>` is passed explicitly. Hard deny-list (`cache-server-v2`, `cache-server`, `cache-ram`, `cache-headers`, `cache-diagnostic`, `server-tuning`) requires `--allow-rejected` *in addition*. Also move `cache-server-v2.spec.json` to `specs/superseded/` to match ADR-004 text. This closes risk #1 permanently.
- **B6 Syntax gate.** After patching, run `node --check` on each patched leaf (node already required by acceptance flow) inside the builder (`--no-syntax-check` to skip); failure ⇒ build fails before atomic rename.
- **B7 Anchor lint.** Warn (dry-run: fail) when `find` length < 40 chars or when `find` also matches in another chunk without a B1 disposition (e.g. today's 27-char `t.__infoMd5=s;try{let e=!0;` and 22-char `a.contextIsolation=!1;` get flagged with a "broaden context" hint — broadening is done by the spec author on stock text, builder only reports).

Spec format extension (back-compatible): optional per-spec `"signatures":[{"id":"dc-77677","disposition":"patched"}]` and optional `"loader":{"module":"console-filters","context":"renderer"}` replacing `files` for converted specs; `validate_specs.py` extended accordingly (unknown keys rejected only in strict mode).

## 7. Risks & open spikes

Spikes (verify before the phase that needs them; each is a small live/stock experiment, none done here):
- **S1** Renderer `process.resourcesPath` non-empty under `nodeIntegration` windows (all three entries). Fallback ladder §4.1 if empty.
- **S2** Capture-chunk timing: seeded chunk callback fires before entry module execution and `wr(77677)`/`wr(93161)` succeed in editorview+gameview (uses stock-only asar trial + console probe; no behavior change).
- **S3** Prototype reachability: `wr(93161).sy.prototype.HandleLogMsg`, `wr(57706).J.prototype.CheckCacheUpToDate` — wrap with pass-through logging, confirm caller flows (bridge logs, audio/terrain reimport) hit wrappers.
- **S4** `webContents.setBackgroundThrottling(false)` exists/effective in this Electron build (only if revisiting no-throttle).
- **S5** Editorview mod-26194 `HandleLogMsg` logType-4 toasts: do missing-script logs ever surface there? (live log sample)

Top risks:
1. **Active-set leak (present today):** default build includes ADR-rejected `cache-server-v2` ⇒ sprite-breaking candidate (§0). Mitigated by B5 before any loader work ships.
2. **Silent partial coverage** (D1/D6/D8 pattern): semantic duplicates with renamed locals evade exact-`find` checks. Mitigated by B1 dispositions; loader console-level patches remove the class entirely for log/warn behaviors.
3. **Loader anchor renumbering** (module ids 199/106/363/196 change): build fails safe (stock ships) or runtime no-op; per-entry fallback anchors documented. Acceptable residual: on Studio update, human re-derives 2–4 anchors instead of 47.
4. **External dir lifecycle:** Studio update may clean `LocalData`; AV/scanner may quarantine loose `.js` in install dir; another local process/user could tamper (same-user trust boundary — loader runs code in Studio processes, so treat `_patchmods` write access as code-exec equivalent; document, don't sync from untrusted sources). Mitigation: sync step re-copies + hashes after updates; loader absence = stock.
5. **Protocol wrapper double-registration / Response reuse bugs** in converted startup-cache: M2 identity fallback + clone discipline + parity gate (§8). Never register a second handler for `app`.
6. **Batch-filter semantics** for Unity logs at console level (§5 log-noise caveat): parity gate compares dropped-line counts; fallback is keeping mod-31083 replacements static.
7. **Async-chunk race** for any future factory/prototype patch on 1370/6907/2650 modules: poll+timeout, declare accepted-miss if cache wins the race. V2.0 modules avoid this surface entirely.

## 8. Migration sequence (strangler; each phase gated, rollback = previous asar)

- **P0 (builder hygiene, no behavior change vs final12):** B5 active manifest + move `cache-server-v2` to superseded; B4 atomic output; B3 dry-run. Gate: `--dry-run` reproduces final12 replacement set and hash; default `--list` shows 14 active.
- **P1 (loader skeleton):** bootstrap spec only (M1 + R1×3 entries), empty manifest (modules dir present but no modules) → parity = stock. Gate: editor/game/index windows open clean, `[patchmod] ready` log lines, DISABLE-file test. Rollback: drop bootstrap spec.
- **P2 (console-filters):** loader module for warn-off + log-noise console-level items (§5); remove corresponding static replacements (`warn-off` spec deleted; `log-noise` keeps only HandleLogMsg pair until S3). Gate: FE log samples match final12 counts (MapLoadingProgress warns 0, Send-Update warns 0, "is missing!" absent in editor+gameview+index), sprite/Run QA per acceptance RUNBOOK.
- **P3 (startup-cache via M2 protocol wrapper):** parity on app:// cache behavior (log `load cache` vs hit markers, cold/warm timings, no sprite regression — this is the ADR-004 tripwire: scope strictly install files). Gate + rollback to static pair.
- **P4 (prototype spikes S2/S3):** convert HandleLogMsg (93161) and CheckCacheUpToDate (57706) if reachable; delete audio-skip after ED parity. Gate: audio reimport = 0 per open (existing measurement), missing-script toasts absent.
- **P5 (builder B1/B2/B6/B7 enforcement on):** signatures/dispositions required for remaining static specs (atlas-skip editorview-def disposition D1 decided explicitly here); chunkId resolution adopted spec-by-spec. Gate: dry-run audit table §2 reproduced from builder alone.

## Appendix A. Per-`find` stock counts (condensed)

All 47 replacements: `stock_target == expected` (1, except log-noise EGD `Unity stderr` pair = 2). Cross-chunk exact matches: `console.warn("Debug: MapLoadingProgress "+…)` E×1+gameview×1; `HandleLogMsg(e){switch…` E×1+gameview×1; `console.warn("Send UpdateResourceByData to Unity",…)` E×1+gameview×1. Every other `find` is globally unique in stock — which is precisely why §2's semantic (renamed-locals) duplication, not exact duplicates, is the risk surface.

## Appendix B. Bootstrap anchor catalog (verified counts in stock d3105967)

| id | anchor string | where | count |
|---|---|---|---|
| M1 | `(()=>{var __webpack_modules__={199:(e,t,n)=>{` | background.js head | 1 (0 elsewhere in window JS) |
| M2-open | `createScheme(e,t=__dirname){d.protocol.handle(e,(async n=>{` | background.js @3214477 | 1 |
| M2-close | `u}})}))}initModule(){` | background.js (handler tail `new Response(Buffer.from(l),{status:200,headers:{"Content-Type":u}})}))}`) | 1 |
| M-fallback | `d.app.whenReady().then((()=>{` | background.js @3365683 | 1 |
| R1-editor | `(()=>{var e={106:(e,t,a)=>{` | editorview head | 1 |
| R1-game | `(()=>{var e={363:(e,t,i)=>{` | gameview head | 1 |
| R1-index | `(()=>{var e={196:(e,t,a)=>{` | index head | 1 |
| R-tail-editor | `//# sourceMappingURL=editorview.fb057455.js.map` | editorview tail | 1 |
| capture | `(globalThis.webpackChunkFE=globalThis.webpackChunkFE\|\|[]).push([[987654],{},function(a){globalThis.__patchWR=a;}])` | injected by R1 snippet (not a stock string; stock mechanism `global["webpackChunkFE"]` count=1 per chunk file) | n/a |

Chunk-map extraction for B2: editorview runtime `.u=e=>"js/"+({2650:"common~",4311:"common~GD",7374:"vendors~",9022:"vendors~D"}[e]||e)+"."+{228:"1be5dd7f",1370:"085cbc7b",1393:"94758662",2644:"42380e89",2650:"2f85043b",2802:"0520fb1d",4311:"78a09702",5949:"ee985326",6289:"edddf121",6553:"995525d7",6907:"2ccb9400",7370:"3ba488c5",7374:"84559f48",9022:"cad010c5"}[e]+".js"` (same map embedded in gameview/index runtimes).