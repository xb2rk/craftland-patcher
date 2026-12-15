# compile-dedupe binding spike — how to reach the compile host class

Status: STATIC ONLY. No live editor launch, no asar swap, no install-dir
writes. Evidence parsed directly from the stock asar header/leaves.
Offsets below are character offsets in the decoded leaf text of the named
stock chunk (ASCII regions; treat as approximate byte offsets elsewhere).

- Stock: `resources/app.asar.stock-d3105967`, 69,823,197 bytes,
  SHA256 `d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc`
  (matches `asar-loader/README.md`).
- Scope honored: edits only under `asar-loader/`
  (`modules/compile-dedupe.js`, `tools/test_compile_dedupe.js`, this file).
  `manifest.json` at repo root of this dir still lists only `warn-off`;
  the live-trial deployed manifest must add `compile-dedupe` (step 2).

## TL;DR decision

**Module 26194 exports nothing. The committed exports-scan prototype can
never find the host class in this stock.** The host instance is reachable
only via the DI container: `requireModule(32492).V.Get(requireModule(95228).j_)`.

Implemented binding (preference order):

1. **DI instance (primary).** Resolve container `32492.V` and token
   `95228.j_` (fallback token source `71727.f("reserved.mod.ugclanguage")`),
   take `Get(token)` if already registered, else subscribe to
   `container.OnRegistered` and patch when registration fires. Patch
   target: `Object.getPrototypeOf(instance)` (= class `AV.prototype`
   inside 26194). Requiring the two small modules early is safe: their
   factories are singletons cached in `wr.c`, so 26194 later reuses the
   exact same container/token objects.
2. **DI polling** (`Get(token)` polled / `whenModule(32492)` then poll):
   equivalent fallback, strictly worse race semantics than the event;
   not implemented as a separate path (see section 4.3).
3. **Exports scan of 26194 (retained fallback only).** Statically dead in
   this stock (`{}`), and requiring 26194 at capture time would execute
   the entry module early, out of order. Kept for harness back-compat and
   hypothetical future stock shapes; guarded by a `wr.m` presence check.
4. **Helper-property reachability** (`ugcLanguageModule` fields on AV's
   helpers, component getters, ScriptFacade): all downstream of the AV
   instance or of DI itself. No `projectModule.ugcLanguageModule`
   property exists. Not a bootstrap path.

Secondary fix folded in (same evidence): stock success sentinel
`Ha.rW === null` (module 89822), failures are `Error` objects, so
`isSuccessResult` now counts `null` as success unless
`options.successValues` pins exact values. The old
`res !== undefined && res !== null` default could never memoize a real
successful compile.

## 1. What module 26194 is, and what it exports: nothing

26194 is defined **only** in `js/editorview.fb057455.js` (1 hit for
`26194:` across all 55 window JS leaves), at char 898,491; the next module
`26322` starts at 2,602,124, so the factory spans 1,703,633 chars. Its
head is the editor root Vue view render function, not the host class:

```
26194:(e,t,a)=>{"use strict";var r=a(62893),i=a(64765),n=function(){var e=this,t=e._self._c;...return t("div",{directives:[{name:"keyEvent"...}],[t("TopBar",...),t("div",{staticClass:"box"},[t("EditorContainer",...)...
```

Export definitions inside the whole 26194 segment (898,491..2,602,124):
`a.d(t,` occurrences = **0**, `a.r(t)` occurrences = **0**. The segment
tail ends with top-level bootstrap side effects and no exports assignment
(next module header follows immediately):

```
...SC.GI["sendPublishFail"]=mz,...;a(85352);r.Ay.component("svg-icon",_z.A),r.Ay.prototype.$ShowConfirmAndCancelMessageBox=...,Object.keys(fF).forEach(...directive...),...;const Cz=new fz;Cz.RegisterExtensionInstaller("BUS",a.e(2644).then(a.bind(a,42644))),Cz.Initialize(hF)}
```

Webpack require creates `exports:{}` before calling the factory
(`var n=t[r]={id:r,loaded:!1,exports:{}};return e[r].call(...)`, entry
runtime tail). Since 26194 never defines properties on `t`,
`requireModule(26194)` returns `{}` in real stock. The old
`findHostClass(requireModule(26194))` therefore returns `null` always:
the prototype was a silent no-op in the real editor (and, worse,
`requireModule(26194)` at capture time executes the entry module early —
see section 5).

26194 is also the entry module: the runtime tail defers
`(()=>a(a.s=26194))` (after an `a.s=21096` Sentry-release setter in
`vendors~EGD`).

## 2. The host class AV (inside 26194, not exported)

`class AV extends Ue.$` at editorview char 2,167,719 (`Ue` is module
71727's `$` base). Constructor (excerpt):

```
constructor(e){super(),this.projectModule=e,this.symbolSetting=null,...this.editorGenPath="",...this.editorLibGenerator=new HN(e,this),this.resourceRegisterationHelper=new yk.N8(e,this),this.fcLogicHelper=new WN(this),this.codeEditorHelper=new eV(this)}
```

Relevant methods (all in 26194; `CallCompiler` has exactly 4 hits in all
window JS, all in editorview, all inside this class):

```
async Compile(e=!1,t=!0){if(this.isCompiling)return Ha.o6;...a=await this.CompileInternal(e)...}
async CompileInternal(e=!1){...this.compileHelper.Clear();try{await this.GenerateEditorLib()}catch(_){...}...g=await this.CallCompiler(n,p,h,this.compiledOutputPath,this.LogComplierVersion.bind(this));if(g===Ha.rW){await this.compileHelper.HandleAfterCompileSuccess(),...}return g}
async CallCompiler(...e){const t=f.V.Get(R_.$u),a=t.StartTransaction("callCompiler");return await t.WrapSpan(a,"compile",(()=>this._CallCompilerInternal(...e)))}
async _CallCompilerInternal(e,t,a,r,i){...try{o=(0,oG.spawn)(e,t,a)}catch(l){return console.error(l),Promise.resolve(Ha.zj)}...o.on("exit",(...=>{...0===t?(await this.RefreshManifest(r),e(Ha.rW)):e(new Ha.eo(...))}))}
async GenerateEditorLib(){const e=f.V.Get(V.B),t=f.V.Get(ni.Ol),a=this.editorLibGenerator.GenerateHeaderFile(),r=t.JoinPath(this.editorGenPath,co.jG.EditorGenLibName);...try{return await Promise.all(i),Ha.rW}catch(s){throw s}}
```

`Ha` is module 89822 (`Ha=a(89822)` inside 26194): `rW:()=>o` with
`const o=null` (the `ERR_OK` sentinel), `zj:()=>q` with
`q=new i("ERR_FCCCOMPLIER_INIT_FAILED")`, `eo:()=>n`, where
`class i extends Error` and `class n extends Error`. I.e. **success
resolves `null`; every failure path resolves an `Error` instance** (or
throws, for GenerateEditorLib).

`new AV(` occurs exactly once in the 26194 segment (the registration in
section 3). One instance exists; patching its prototype covers all calls.

## 3. DI registration chain (the real binding path)

Bindings inside 26194: `f=a(32492)` (char 902,234) is the DI container
module; `co=a(95228)` (char 1,059,058) carries the token. Registration,
inside `class fz` (char 2,592,215) `async Init(e){...}` in 26194:

```
let I=new wF(d);I.Init();let k=(0,nF.Y)(),P=k["project-url"];P&&I.PresetProjectPath(P),f.V.Register(V.B,I),...let N=new AV(I);N.Init(),f.V.Register(co.j_,N);let U=new Xb.j;f.V.Register(Xb.a,U),...
```

`I` (`new wF(d)`, token `V.B` from module 78142) is the project module
passed as AV's constructor argument. AV's own `Init()` only registers
listeners (excerpt: `this.CollectDisposalObject(this.projectModule.OnEvtProjectLoaded.Listen((async()=>{...await this.Compile(!1,!0)}))),this.CollectDisposalObject(this.projectModule.OnEvtProjectBeforeSave.Listen((e=>{e!==rF.w.programic&&this.Compile(!1,!0)})))`).

`fz` extends module 7365's `m` (chunk `common~EGD`), whose
`Initialize(e){let t=this._Initialized=this.Init(e);return t.then(...)}`
calls `Init` synchronously. Between the start of `fz.Init` (2,592,270)
and the AV registration (2,594,014) there are **zero `await`**
occurrences, so the instance is constructed and registered
synchronously during 26194 execution, at its tail
(`Cz.Initialize(hF)` — section 1 tail excerpt).

Container, module 32492 (only in `js/common~EGD.b50e4727.js`, char
997,609 in that leaf):

```
32492:(e,t,i)=>{"use strict";i.d(t,{V:()=>o});var n=i(26322),r=i(88797);const o=new class extends n.IH{constructor(){super(...arguments),this._Mods=new Map,this.onRegistered=new r.Q}get OnRegistered(){return this.onRegistered.Listener}Register(e,t){this._Mods.has(e)||(this._Mods.set(e,t),this.onRegistered.Fire(e))}Get(e){return this._Mods.get(e)}...}}
```

Note `Register` is a no-op (no overwrite, no Fire) if the token is
already present, and `OnRegistered` is a module-88797 `Q` event:
`Listen(fn)` handlers receive `Fire(token)`'s argument
(`Fire(...e){return this._fire(null,...e)}`, handler called as
`r(...t)`), returning a disposable. Subscribing at capture time and
checking `Get(token)` first (same synchronous turn — no registration
can interleave between the two) is race-free.

Token, module 95228 (only in editorview entry file, char 3,809,069):

```
95228:(e,t,a)=>{"use strict";a.d(t,{CI:()=>c,CW:()=>p,P2:()=>u,i3:()=>d,jG:()=>h,j_:()=>n,tb:()=>l});var r=a(82224),i=a(71727);const n=(0,i.f)("reserved.mod.ugclanguage"),...
```

Token factory, module 71727 (only in `common~EGD`, char 3,013,566):

```
71727:(e,t,i)=>{"use strict";i.d(t,{$:()=>s,f:()=>o});var n=i(26322);let r=new Map;function o(e){if(r.has(e))return r.get(e);const t=function(){};return t.toString=()=>e,r.set(e,t),t}class s extends n.IH{}}
```

The token is a per-string singleton function **within one execution of
the 71727 factory** (`toString()` yields the name). Webpack caches
module factories (`wr.c`), so whichever chunk copy wins the merge, one
execution serves the whole window — cross-chunk proof: in
`js/common~E.09b29c2c.js` (char 215,594)
`const n=o.V.Get(E.j_),i=n.ResourceRegisterationHelper...await n.GenerateEditorLib()` reaches the same AV instance using that chunk's own
local aliases for 32492/95228. Consequence for the loader: requiring
32492/95228/71727 before 26194 executes caches the very same container
and token objects that 26194's `f.V` / `co.j_` then resolve to.

`projectModule.ugcLanguageModule` does not exist: `projectModule.ugcLanguageModule`
has **0 hits** in all 55 window JS leaves. The actual shapes are
constructor-injected fields on AV's helpers, e.g. inside 26194:

```
class HN{constructor(e,t){this.projectModule=e,this.ugcLanguageModule=t,...}   // new HN(e,this) in AV ctor
class WN{constructor(e){this.ugcLanguageModule=e}...}                          // new WN(this)
class $N{constructor(e){this.ugcLanguageModule=e}...}                          // helper base
get ugcLanguageModule(){return f.V.Get(co.j_)}                                 // editorview chars 1,059,092 / 1,511,900 (components)
```

and the `common~EGD` ScriptFacade `constructor(e,t,i){this.ugcLanguageModule=e,...}`
where `e` itself is `V.Get(...j_)`. Every road back to the instance
goes through DI or through the instance's own fields — no independent
bootstrap handle.

## 4. Timing at capture-callback moment

### 4.1 Script / chunk order (editorview.html)

Deferred head scripts, in order (editorview last):

```
vendors~EGD, vendors~ED, vendors~LE, vendors~EP, common~EGD, common~ED, common~EGP, common~E, common~EGC, common~LE, common~EG, common~EP, common~EC, 4717, editorview.fb057455.js
```

Body-end classic duplicates also exist (vendors~ED/EP/LE/EGD,
common~ED/EP/EG/LE/EC/EGP/EGD/EGC/E). Exact duplicate-push interleaving
(classic during parsing vs defer after parsing) is a live-trial unknown
(section 7); it does not affect the merge conclusion below because all
pushes precede editorview's deferred execution.

Module locations among editor-loaded chunks (verified per leaf):

| module             | defining leaf (editor window) | role                                        |
| ------------------ | ----------------------------- | ------------------------------------------- |
| 26194              | editorview entry only         | entry module, host class AV                 |
| 26322              | editorview entry only         | disposable base `IH` (DI container base)    |
| 95228              | editorview entry only         | token `j_`                                  |
| 32492              | common~EGD only               | DI container `V`                            |
| 71727              | common~EGD only               | token factory `f`, base `$`                 |
| 78142, 88797, 7365 | common~EGD only               | project token `B`, event `Q`, `fz` base `m` |

Deps of the small modules are likewise present: 32492 needs 26322
(entry) + 88797 (EGD); 95228 needs 82224 (EGD) + 71727 (EGD); 71727
needs 26322; 26322 needs 17840 + 74230 (both EGD).

### 4.2 Entry runtime processing (editorview tail)

```
t={};function a(r){var i=t[r];if(void 0!==i)return i.exports;var n=t[r]={id:r,loaded:!1,exports:{}};return e[r].call(n.exports,n,n.exports,a),n.loaded=!0,n.exports}a.m=e,a.c=t,...
a.O(void 0,[7274,4241,1951,4693,9750,8349,9298,6867,7929,7851,8934,6969,9922,4717],(()=>a(a.s=21096)));var r=a.O(void 0,[same],(()=>a(a.s=26194)));r=a.O(r)
var t=(t,r)=>{var i,n,[o,s,l]=r,c=0;if(o.some((t=>0!==e[t]))){for(i in s)a.o(s,i)&&(a.m[i]=s[i]);if(l)var d=l(a)}for(t&&t(r);c<o.length;c++)n=o[c],a.o(e,n)&&e[n]&&e[n][0](),e[n]=0;return a.O(d)},r=global["webpackChunkFE"]=...;r.forEach(t.bind(null,0)),r.push=t.bind(null,r.push.bind(r))
```

Sequence: (1) entry modules object `e` (incl. 26194, 95228) becomes
`a.m`; (2) `r.forEach` processes queued chunks in push order — merging
each chunk's modules into `a.m` and invoking its callback `l(a)` if
any; (3) only after the loop do the deferred entries run:
`a(21096)` then `a(26194)`, then `a.O(r)` flushes. The renderer loader
seeds capture chunk 987654 at the editorview file head, so its callback
runs **during step 2**, after every earlier-pushed common chunk has
been merged and after `a.m=e`, but **before any entry module executes**.

### 4.3 State at capture time, per module

| question                                  | 26194                                                                                              | 32492 / 71727                                  | 95228                |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------- | ---------------------------------------------- | -------------------- |
| factory in `wr.m`                         | yes (entry object)                                                                                 | yes (common~EGD merged)                        | yes (entry object)   |
| executed / cached                         | no                                                                                                 | no (unless a common chunk already required it) | no                   |
| `requireModule(id)` succeeds mechanically | yes, but **executes the entry module early**, during chunk merging, before 21096, and returns `{}` | yes, tiny factory                              | yes, tiny factory    |
| useful for host binding                   | no (empty exports)                                                                                 | yes: container singleton                       | yes: token singleton |

Two loader-contract consequences:

- `requireModule(26194)` at loader time "succeeds" but is the wrong
  tool: premature entry execution (26194's tail registers Vue
  components/directives, constructs `Cz`, registers all DI modules,
  fires `hF` initialization) inside the chunk-merge loop, skipping the
  21096-before-26194 ordering, for an empty exports object.
  `whenModule(26194)` polls `wr.m[26194]`, which is already present at
  capture, so it fires immediately with the same early execution. Do
  not use either as the primary path. (README section 2.2's caveat
  applies in reverse here: the factory is registered but not yet
  executed, which is exactly why early require is an execution-order
  change, not a reachability fix.)
- Requiring a module whose factory is **absent** from `wr.m` poisons
  the cache: `a(r)` creates `t[r]={exports:{}}` before `e[r].call`
  throws, so later requires return the empty exports even after the
  factory merges. The updated module therefore checks `wr.m[id]`
  presence before requiring (harness stubs without `wr` fall through to
  plain `requireModule`), and uses `whenModule(32492)` only when the DI
  factory is genuinely pending — never `whenModule(26194)` before DI.

And the instance itself: at capture time `V.Get(co.j_)` is `undefined`
(AV is constructed inside 26194, step 3). Binding must be deferred to
`OnRegistered` (fires synchronously inside `Register` during 26194
execution, same turn as `Cz.Initialize(hF)`, before any
project-loaded/save event can invoke `Compile`) or, equivalently, to
polling. The implemented module does event-first with an immediate
`Get` check (covers a hypothetical already-registered case); there is
no window between the check and the subscription in one synchronous
turn.

## 5. Implemented change (`modules/compile-dedupe.js`)

- `tryDI()`: `safeRequire(32492).V` + token from `safeRequire(95228).j_`
  (fallback `safeRequire(71727).f("reserved.mod.ugclanguage")`, which
  returns the identical cached token function). `Get(token)` ->
  `installFromInstance` patches `Object.getPrototypeOf(instance)`;
  otherwise arms `OnRegistered.Listen(...)` (token equality, then
  `String()` fallback) and returns "armed" so no fallback executes
  26194 early. Module ids/name overridable via manifest `options`
  (`diModuleId`, `tokenModuleId`, `tokenFactoryModuleId`, `tokenName`).
- If `wr.m` exists and the DI factory is not merged yet, schedules
  `whenModule(32492)` -> `tryDI()` -> exports `whenModule` fallback,
  instead of requiring 26194 immediately.
- Exports scan (`findHostClass` over `26194` exports) retained as the
  last fallback, exactly as before, for harness/other stock shapes.
- `isSuccessResult`: `null` (stock `Ha.rW`) now counts as success;
  `Error` instances never do; `options.successValues` (array) still
  pins exact matching when provided.
- Wrap logic itself (await in-flight `GenerateEditorLib`, coalesce
  same-key concurrent `CallCompiler`, memoize last success per key,
  brand `__patchmodDedupe`) is unchanged, factored into
  `installOnProto(proto, via)` used by both paths. Log line now reports
  `via=di-instance|exports-scan`.

`tools/test_compile_dedupe.js` extended (existing S1-S6 untouched):
S7 DI pre-registered instance with `26194` exports `{}`; S8 DI
registration after module load (capture-time shape) — asserts no patch
before `Register`, patch via `OnRegistered`, then coalescing; S9
null-returning host memoizes (stock sentinel shape).

## 6. Harness results

```
node --check modules\compile-dedupe.js && node --check tools\test_compile_dedupe.js   # exit 0
node tools\test_compile_dedupe.js
S1 coalesce calls=1=true
S2 memo calls=1=true
S3 changed calls=2=true
S4 not-spawned-yet=true
S4 spawned-after-regen calls=1=true
S5 failure-retries calls=2=true
S6 single-wrap calls=1=true
S7 DI-pre-registered calls=1=true
S8 DI-not-yet-registered no-patch=true
S8 DI-registered-via-OnRegistered patch=true
S8 DI-deferred calls=1=true
S9 null-success memo calls=1=true
HARNESS-DEDUPE DONE        (exit 0)
node tools\test_loader_proto.js   # regression: ALL 29 TESTS PASS
```

## 7. Remaining unknowns (provable only in the running editor)

1. Queue order with duplicate classic body scripts vs deferred head
   scripts, and whether chunk 987654's callback indeed runs after
   common~EGD merge in the live runtime (static argument says yes:
   every push precedes editorview's deferred execution; capture is
   pushed at editorview head). Probe: log `!!wr.m[32492]`,
   `!!wr.m[95228]`, `!!wr.m[71727]`, `!!wr.m[26194]` at capture.
2. `OnRegistered.Listen` live semantics match the static read
   (handler receives the token argument; subscription survives until
   26194 executes in the same synchronous editorview turn).
3. Early execution of 32492/95228/71727 factories has no harmful
   top-level side effect (static read: singleton construction,
   disposable-base tracker config read via module 17840, regexps,
   Map). Live check: editor boots, Vue mounts, no new console errors
   vs stock baseline.
4. Whether the first `Compile` can ever fire before our
   `OnRegistered` handler runs. Static: AV.Init only registers
   `OnEvtProjectLoaded`/`OnEvtProjectBeforeSave` listeners; project
   load is external/async after startup. Live check: install log line
   timestamp precedes the first `callCompiler` transaction log.
5. `editorGenPath` is populated (via AV `InitPath` on project load)
   before the compiles to be deduped, and `.fcc`/`editorGenSymbol.json`
   mtimes change on regen (key validity); until then `defaultKey`
   returns `null` and the wrapper still awaits in-flight regen but
   does not memoize/coalesce.
6. Live success/failure shapes match static: exit 0 -> resolve `null`;
   spawn failure -> `Ha.zj` Error; nonzero exit -> `Ha.eo` Error.
7. Whether any compile caller bypasses the AV instance (statically
   only one `new AV(`; `CallCompiler` exists only in editorview). Live
   check: spawn counts (step 4 below).
8. Chunk-id/module-id stability: all ids above are for stock
   `d3105967…` / Studio 1.19.4689915. Any Studio update requires
   re-running this spike (ids, token name, `a.d` counts) before reuse.

## 8. Live-trial steps (exact, future)

Preconditions: throwaway copy of the Studio install (never swap the
live `app.asar` in place); stock candidate `out/app.loader-proto.asar`
(loader snippets only) built and anchor-verified by the existing tools;
`node tools/test_compile_dedupe.js` green.

1. Install candidate asar in the throwaway copy only. Back up the
   stock `app.asar` hash (`d3105967…`) before any swap.
2. Deploy `_patchmods` to
   `<resourcesPath>/LocalData/Utilities/_patchmods/`:
   `manifest.json` (version 1, `stockPackage` "1.19.4689915") with both
   `warn-off` and:
   `{"id":"compile-dedupe","file":"modules/compile-dedupe.js","contexts":["renderer"]}`
   plus `modules/warn-off.js` and `modules/compile-dedupe.js` copied
   from this repo (hash-verify). No `DISABLE` file.
3. Optional probe launch first: add a temporary pass-through probe
   module logging at capture: `wr.m` presence for 32492/95228/71727/
   26194; `V.Get(token)` before and after 26194 execution. Expected:
   all present at capture; `Get` undefined at capture, instance after.
   Remove probe before functional trial.
4. Functional trial: launch editor against a project containing
   UGCLanguage/FCG files. Pass criteria:
   - Console shows `[patchmod] compile-dedupe: installed via=di-instance hostModule=26194`
     during startup, before first compile. (`via=exports-scan` or no
     line = binding failure: stop, do not proceed.)
   - One UI save + Run produces **1** `fccompile` spawn (log lines
     `$ <path> ...fccompile...` / `fccompile exited with code 0`)
     where stock produced A+B+C (record stock baseline count first,
     same project, `DISABLE` present).
   - A second identical save+Run with unchanged editorGen generates
     no new spawn (memo hit); after a regen-changing edit (label/
     symbol change), the next Run spawns exactly once more.
   - A failed compile (nonzero exit / spawn failure) is not memoized:
     the next Run retries the spawn.
   - No new console errors vs baseline; editorGen symbol errors from
     the old A-spawn race are absent.
5. Kill-switch trial: create `DISABLE`, relaunch: no install line,
   stock spawn count returns, editor normal. Remove `DISABLE`.
6. Rollback: remove the `compile-dedupe` entry (or whole `_patchmods`
   dir) and restore stock `app.asar` in the throwaway copy; verify
   hash. Only after all criteria pass in the throwaway copy may a
   separate, parent-session live decision consider the real install.
