> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# rea-parallel-safety — PVR crunch (JS H0) and fccompile determinism/concurrency

Date: 2026-12-11. Research only; no code or live binaries were modified. This doc
answers two questions that gate parallelization work: (Q1) can PVR texture
crunches for different platforms run concurrently, and (Q2) does the FCG
compiler assign IDs / emit blobs deterministically, and single-threaded?

## TL;DR verdicts

| Question | Verdict |
|---|---|
| Q1 PVR `H0` encoder sharing | **No shared singleton.** No WASM, no canvas, no shared buffer. Each call spawns a fresh `PVRTexToolCLI*.exe` OS process via `child_process.exec`. |
| Q1 concurrent different platforms | **Safe** for distinct destinations (`Android`/`WebGL`/`Ios` subdirs). **Unsafe** for the same destination path concurrently (direct write, no temp file, no lock). Gate per destination, not globally. |
| Q2a NEW type ID determinism | **Deterministic** given identical inputs (same symbol-file seed + same file set/order): `++counter` in ANTLR parse/encounter order only. **No map iteration in the assignment path** (exhaustive scan: counter-touching functions ∩ map-iterating app functions = ∅). One residual, unverified channel: schedule ordering (`_TopologicalSort` ranges maps) could permute *cross-file* allocation order in tie cases. |
| Q2b blobs embed IDs; byte-stability | **Yes, blobs embed numeric IDs, and yes, two compilations of identical inputs can differ byte-wise** — not because IDs move, but because type/graph collections are built by ranging Go maps with no sorting anywhere in app code. Do not gate iso-compile equality on raw blob hashes. |
| Q2c compiler concurrency | **App logic is single-goroutine sequential — confirmed.** Zero app-code callers of `runtime.newproc`; `main.main` is a straight sequential call chain. (Normal Go runtime threads/GC workers exist, as always; that is not app concurrency.) |

Implications in one line: parallel iso-compiles in separate processes and
parallel per-platform PVR crunches are both viable, but (i) PVR needs a
per-destination mutex (readers included), and (ii) compiler output equality
must be checked semantically/canonicalized, never by raw bytes (§4).

## 0. Artifacts and methods

- Q1: stock ASAR `resources/app.asar.stock-d3105967` (69,823,197 bytes; header
  JSON 36,830 bytes at file offset 16; data offset 36,848; 625 files, 210 `.js`,
  **0 `.wasm`**). Parsed in memory; all offsets below are byte offsets inside
  the named JS chunk file.
- Q2: `fccompile_external.real.exe` (11,980,288 bytes, PE x86_64, Go 1.21,
  image base 0x400000). REA `open_binary` succeeded (sha256
  `a5d003dd8319…72816c970`). The first heavy REA call
  (`binary_overview` + `binary_session` in one script) exceeded the 120 s
  client timeout and moved to background (script `cm_264f4cf4b0016Le906t60nKtMP`);
  no result had arrived at write time — this is **pending, not a failure**, and
  the verdicts below do not depend on it. Fallback evidence, collected locally
  and cross-checked against the prior REA/Ghidra audit
  (`docs/audits/regid-permutation.md` §2/§6 — every prior address reproduced
  exactly):
  1. Go pclntab parse (magic `0xFFFFFFF1` at file offset 0x6B2AA0; 24,327
     functions; textStart 0x401000) → name→VA table for all functions.
  2. `.text` E8-rel32 CALL scan (76,056 `0xE8` candidates; direct calls to
     known function starts only). Misses indirect/interface calls — noted
     where relevant.
  3. RIP-relative global-reference scan restricted to true 7-byte
     REX-prefixed instructions (`REX opcode ModRM[mod=00,rm=101] disp32`),
     eliminating sliding-window false positives of a naive scan.
  4. `strings` scans of the PVR tools (Q1) — weak negative evidence only.

## 1. Q1 — the PVR crunch function exported as `H0`

### 1.1 Where it is defined

Webpack module **69053**, defined twice (same 5,488-byte module modulo
renames) and imported by four chunks:

| Chunk | Role |
|---|---|
| `js/editorview.fb057455.js` @3314448 | **defines** 69053: `a.d(t,{H0:()=>U,Lo:()=>D,ot:()=>R,zl:()=>k})`; caller module 20612 binds `E=a(69053)` and calls `(0,E.H0)(...)` @826746 |
| `js/common~GD.78a09702.js` @861753 | **defines** 69053: `n.d(t,{H0:()=>M,Lo:()=>v,ot:()=>R,zl:()=>E})`; caller module 20612 binds `k=n(69053)`, calls `k.H0` @606147 |
| `js/1370.085cbc7b.js` @30308 | imports only: `F=a(69053)`; packaging module calls `F.H0` |
| `js/common~EGD.b50e4727.js` @549755 | imports only: `I=i(69053)` (module 14635); calls `I.H0`. `PVRTexToolCLI` occurs 0 times in EGD/1370, 4 times in each defining chunk |

### 1.2 The definition (editorview copy, verbatim; GD copy identical with renames)

Imports in 69053 (editorview): `s=a(35317)` where module 35317 is
`35317:e=>{"use strict";e.exports=require("child_process")}` — so `s.exec` is
Node `child_process.exec`. Format tables and helpers:

```js
const x={Android:"-flip y -f ETC2_RGBA,UBN -q etcfast",
         Ios:"-flip y -f ASTC_6x6,UBN,sRGB",
         WebGL:"-flip y -f BC3,UBN,sRGB"},
      M={Android:"-flip y -f ETC2_RGB,UBN -q etcfast",
         Ios:"-flip y -f ASTC_6x6,UBN,sRGB -alpha white.png",
         WebGL:"-flip y -f BC1,UBN,sRGB -alpha white.png"};
function L(e,t,a,r){if(a&&(e+=" -m"),!0!==r){let a=r;"number"!=typeof a&&(a=S());
  let i=d()(t);if(i&&i.width&&i.height){let t=(0,C.LV)(i.width),r=(0,C.LV)(i.height);
  t>a&&(t=a),r>a&&(r=a),e+=` -r ${t},${r}`}}return e}
```

H0 itself (`U` in editorview, `M` in GD) and its exec wrapper `B`:

```js
async function U(e,t,a,i,n,o,s){let c=o?M[t]:x[t];if(!c)return;
  const d=!i.toLocaleLowerCase().endsWith(".tga")&&c.includes("ETC2");
  c=L(c,i,n,s);const u=r.V.Get(l.Ol),
  p=u.JoinPath(u.GetPathProvider().GetUtilityPath(),d?"PVRTexToolCLI_etc2.exe":"PVRTexToolCLI.exe"),
  h=u.JoinPath(e,t);l.ik.EnsureDir(h);let g=u.JoinPath(h,a);
  const f=`"${p}" -i "${i}" -o "${g}" ${c}`;let _=await B(f);return _}
function B(e){console.log(e);const t=r.V.Get(l.Ol);
  return new Promise((a=>{(0,s.exec)(e,{cwd:t.GetPathProvider().GetUtilityPath()},
    ((e,t,r)=>{a(e?{stdout:"",stderr:"Error:"+e.message}:{stdout:t,stderr:r})}))}))}
```

### 1.3 Exact call signature and output location

`H0(baseDir, platform, outFileName, inputPath, mipmap, noAlpha, noResize)` → `Promise<{stdout,stderr} | undefined>`:

| Param | Meaning | Stock atlas calls |
|---|---|---|
| `e` baseDir | atlas/cache directory | `Cache/Atlas/<id>` (1370/EGD packaging), atlas dir (editorview/GD GIF) |
| `t` platform | table key: `"Android" \| "WebGL" \| "Ios"` | per iteration |
| `a` outFileName | output file name inside platform dir | `"merged_image.pvr"` at every stock call site |
| `i` inputPath | source image (absolute) | `<e>/merged_image.png` (or extensionless `merged_image`) |
| `n` mipmap | truthy → appends ` -m` (in helper `L`) | `false` |
| `o` noAlpha | truthy → selects no-alpha table `M` (BC1/ETC2_RGB + `-alpha white.png`) | `false` |
| `s` noResize | `true` → helper `L` skips `-r w,h` resize clause entirely | `true` |

- Output written to `JoinPath(JoinPath(e,t),a)` **directly by the external
  tool** (`-o` argument); JS side creates the platform dir (`EnsureDir`)
  before spawning. Unknown platform → returns `undefined` without spawning.
- Return value carries no path; callers ignore it and `ExistsSync` the
  expected output. Exec failures are captured as `{stderr:"Error:"+message}`;
  the promise never rejects.

Stock call sites (all pass `…,false,false,true`):

```js
// 1370 packaging (module 21370 class G) and EGD packageAtlas (module 14635) — sequential awaits:
await p(o,"Android"); await p(o,"WebGL"); await p(o,"Ios");
async function p(e,t){let a="\\"+t+"\\merged_image.pvr";
  (r||(0,N.zZ)(e,a))&&await(0,F.H0)(i,t,"merged_image.pvr",s,!1,!1,!0)}
// editorview M() / GD G() (GIF atlas, module 20612): single WebGL call after ExistsSync check
await(0,E.H0)(e,"WebGL","merged_image.pvr",n,!1,!1,!0)
```

### 1.4 (a) Shared singleton? No.

- **No WASM** (0 `.wasm` files in the ASAR), **no canvas** anywhere in module
  69053. The encoder is an external native binary: `PVRTexToolCLI.exe`
  (5,043,504 B) or `PVRTexToolCLI_etc2.exe` (1,200,864 B) under
  `LocalData/Utilities/`, chosen per call (etc2 variant iff input is not
  `.tga` and the selected format contains `ETC2` — i.e. Android in practice).
  Each call is a new OS process via `child_process.exec`; there is no
  persistent encoder object to corrupt.
- Module-level state in 69053 is minimal and read-mostly: `let T=0` (cached
  `TextureMaxSize`, written synchronously by `S()` — benign under JS
  single-threading), `const w="webgl-noresize"`, the two format-table
  literals `x`/`M` (never mutated), and `F/G/N` header constants used only by
  the sibling function `R` (§1.5). Per-call values (`c,d,p,h,g,f`) are
  invocation-local; interleaving happens only at `await B(f)`.

### 1.5 (b) Temp files / shared buffers — and the corruption boundary

**`H0` uses no temp file and no shared mutable buffer.** It writes the final
destination directly. Contrast its sibling `R` (exported `ot`, the
texture-import path in the same module), which is careful where `H0` is not:

```js
// R (editorview, abridged): unique temp, header prepend, atomic-ish rename, cache stamp
const t=`${m}.tmp-${Date.now()}-${Math.random().toString(16).slice(2)}.pvr`,
      a=`"${e}" -i "${i}" -o "${t}" ${u}`;let r=await B(a);
... V(t,c); let n=p.RenameSync(t,m); ... p.WriteFileSync(b,JSON.stringify(v),"utf8")
```

`R` also prepends a 44-byte header (`V`: magic `[94,23,129,230]`, readable
flag uint32LE at offset 4 — fresh `Uint8Array`s per call) and maintains an
`imageInfo.json` cache keyed by md5/format/version/readable. **`H0` does
none of this**: bare `.pvr`, no header, no cache, no rename, no lock, no
in-flight dedupe map (the `Map P` dedupe in 69053/`Lo` covers only the
WebGL texture-update path `O()`, not `H0`).

Shared resources one `H0` call touches:

1. The destination file `<e>/<t>/<a>` — **written in place**.
2. The process working directory: `exec(...,{cwd:GetUtilityPath()})` — shared
   by all concurrent calls. The no-alpha Ios/WebGL formats reference
   `-alpha white.png`, resolved against this cwd (or the exe dir — same
   folder): `Utilities/white.png` (73 B), a read-only shared input. A
   `strings` scan of both PVR exes found no fixed temp-file name (weak
   evidence the tools create no cwd temp file; their internals were not
   disassembled).
3. The input image — read-only.

Therefore:

- **Different platforms concurrently: safe.** Destinations differ
  (`<e>/Android|WebGL|Ios/merged_image.pvr`), dirs differ, format strings
  are per-call locals, encoders are separate processes (ETC2 vs main exe),
  and the only shared inputs (`white.png`, source png, cwd) are read-only.
  The stock sequential `await Android; await WebGL; await Ios` can be
  parallelized per atlas without cross-platform corruption.
- **Same destination concurrently: unsafe.** Two `PVRTexToolCLI` processes
  writing one `-o` path (truncate/share violations/interleaved content), and
  any reader (e.g. `.pck` packaging) can observe a partial file. Stock
  callers guard with `ExistsSync`/cache checks before calling, but that
  check-then-crunch is TOCTOU-racy if the same atlas build is entered twice;
  the packaging loops are sequential `for…await` in stock, the GIF path has
  a whole-flow dedupe `Map`, the packaging path has none.
- **Verdict: serialize per destination path `JoinPath(e,t,a)`** (crunch vs
  crunch and crunch vs readers of that path), not globally. Or route the
  parallel path through `R`-style unique-temp + rename. A global PVR mutex
  would be correct but leaves the available cross-platform parallelism
  unused for no technical reason.

## 2. Q2 — fccompile_external.real.exe

Prior REA/Ghidra findings (`regid-permutation.md` §2) were re-verified:
`LoadSymbolFile` @0x837460 read-only (UIDSeed→counter), `GenCustomUID`
@0x85CAE0 (`++counter`, inlined into ANTLR `Enter*` callbacks),
`GenPreCompileAssembly` @0x8967A0 has 3 map-range loops over already-numbered
types. All were reproduced exactly by pclntab; below extends them with an
exhaustive call/reference inventory of the `.text` section.

Clean counter-reference scan (true 7-byte RIP-relative instructions only):
45 instructions touching counter global `0xF054C8`, in 12 app functions;
snapshot `0xF054D0` touched only in `LoadSymbolFile` (store @0x83797C) and
`main.GenPreCompileAssembly` (compares @0x896A42, @0x896F20); floor
`0xF054C0` only in `LoadSymbolFile` (@0x837962). The 21 increment sites
(load; `inc`; store — e.g. GenCustomUID @0x85CAE0: `488b05…` / `48ffc0` /
`488905…` @0x85CAEA) live in exactly 11 functions:

| Function | Sites |
|---|---|
| `(*FCBaseCompiler).GenCustomUID` @0x85CAE0 | 1 |
| `(*FCCompiler).GenCustomUID` @0x881B80 | 1 |
| `(*FCPrecompiler).GenCustomUID` @0x890040 | 1 |
| `(*FCCompiler).EnterComponentDecl` @0x864ED4ff | 1 |
| `(*FCCompiler).EnterDefineEnumHeader` | 1 |
| `(*FCCompiler).EnterDefineFuncPointType` @0x862120 | 1 |
| `(*FCCompiler).EnterDefineTuple` | 1 |
| `(*FCCompiler).EnterEventHeaderDecl` | 1 |
| `(*FCCompiler).EnterFieldDecl` | 1 |
| `(*AliasCompilerHelper).GetAlias` @0x819FE0 | 1 |
| `(*AliasCompilerHelper)._MergeAlias` | 10 |
| `GlobalEntityHeaderDeclHeaderDecl` @0x82D823ff | 1 |

(Three receiver copies of `GenCustomUID` each inline the same `++0xF054C8`;
direct E8 calls to any of them: **0** — reached via interface dispatch, so
allocation order remains call order. Seeding: `LoadSymbolFile` stores
UIDSeed→`0xF054C8` @0x83795B, clamps to floor, snapshots→`0xF054D0`.)

### 2.1 Q2a — deterministic NEW IDs; map iteration in the assignment path? No

App functions calling `runtime.mapiterinit`/`mapiternext` (11, exhaustive):

`CompileSchedule._IsCyclic`, `CompileSchedule._TopologicalSort`,
`FCBaseCompiler.BuildIdentifierCache`, `FCBaseCompiler.GetFCCFileAliasByPath`,
`FCBaseCompiler.GetIdentifierFromCache`, `FCCompiler.CheckAPITypeReference`,
`FCCompiler.CheckEventTypeReference`, `FCCompiler.GetFCCFileAliasByPath`,
`FCPrecompiler.GetFCCFileAliasByPath`, `CompileFCGFileInfo2GraphData`,
`main.GenPreCompileAssembly`.

**Intersection with the 11 counter-incrementing functions: empty.** No
function both assigns IDs and ranges a map; ID assignment occurs only in
ANTLR listener callbacks (`Enter*`, invoked synchronously by the parser
walker in encounter order), alias merging, the entity-header decl, and the
`GenCustomUID` wrappers. Given identical inputs (same `-s` symbol file seed,
same file set and discovery order, same parse order), NEW IDs are therefore
identical across runs and across processes.

Residual caveat (unverified, needs one decompile to close):
`CompileSchedule._TopologicalSort` @0x83AC40 — called by `Preprocessing`
(×5), `PreCompiler`, and `Compiler` — itself calls `mapiterinit`×2 /
`fastrand`×1 and **no app function anywhere calls `sort.*`** (direct-call
scan). If cross-file processing order is decided by ranging a map where
topological ties exist, two processes could visit files in different orders
and permute allocations *across files* (within-file parse order is
unaffected). Whether the schedule's initial order comes from the ordered
`PushFile2Schedule` append list (deterministic) with maps used only for
lookup, or from map iteration, could not be settled without decompiling
`_TopologicalSort`; the pending REA analysis (§0) is the place to close it.
Until then, treat cross-file NEW-ID equality as *very likely but not proven*
when multiple files define new types in the same phase.

### 2.2 Q2b — compiled blobs embed IDs and can differ byte-wise

Blob writers (exhaustive direct-call scan; only these app sites write files):

| Writer | Call sites | Content |
|---|---|---|
| `fcg_parser/src.ExportMessage2File` @0x873900 (proto.marshalAppend ×2 @0x873940/0x8739D2 → Stat/Remove/`os.WriteFile` @0x873A4C) | `main.PreCompiler` @0x896480; `main.GenPreCompileAssembly` @0x897718; `main.FCGCompiler` @0x8988B1 | protobuf blobs (incl. precompile assembly `UGCType{ID,Name}` lists filtered by `id >= seedSnapshot`) |
| `main.FCGCompiler` @0x8986C0: `json.MarshalIndent` @0x8989A0 → `os.WriteFile` @0x898A7A | itself | per-graph JSON (`%v/%v.json`) |
| `fcg_parser/src.ExportCodeFile` → `os.WriteFile` | — | codegen output (third app `os.WriteFile` caller; not a compiled blob) |

Byte-difference channels for identical inputs, same IDs:

1. **`GenPreCompileAssembly` @0x8967A0** ranges 3 maps (init/next pairs
   @0x896842/0x896856, @0x897302/0x897311, @0x8974C2/0x8974D1), calling the
   leaf helper `main.compilePreCompileAssemblyTypeID` @0x896700 ×3
   (@0x897900, @0x897DF1, @0x898316; its only call is `morestack` — pure
   computation), growing slices ×20, then exporting once @0x897718. Slice
   order = Go map iteration order (randomized per process); **no `sort.*`
   call exists in any app function**, so nothing re-orders the collection.
   IDs inside entries are stable; entry order is not.
2. **`CompileFCGFileInfo2GraphData`** @0x841660 ranges 2 maps while building
   graph data — same order-nondeterminism in exported slices.
3. Protobuf map-field key ordering inside `marshalAppend` was not verified
   in this pass (old `github.com/golang/protobuf`); even if the encoder
   sorts map keys, channels 1–2 suffice to make blobs differ.
   (`encoding/json` map keys are sorted by the stdlib encoder, so the JSON
   output's nondeterminism is only via slice construction order, channel 2.)

So: **two compilations of identical inputs can differ byte-wise in the
precompile blob and graph outputs, while every embedded numeric ID is the
same** (modulo the §2.1 schedule caveat). Byte-hash equality across runs
must not be used as an iso-compile gate.

### 2.3 Q2c — concurrency inside the compiler: none (app level)

- Direct calls to `runtime.newproc`: 7 total, 6 distinct caller functions,
  **0 in `main.*`/`fcg_parser/*`** (all runtime-internal). `runtime.newproc1`:
  2 callers, 0 app. A `go` statement cannot hide from this scan — it lowers
  to a direct `newproc` call with a funcval argument.
- `main.main` @0x894820 direct callees are a sequential chain
  (`InitCompilerArgs` → `CheckOutputEnv` → `LoadSymbolFile` →
  `Preprocessing` → `PreCompiler`/`Compiler` → `os.Exit`), each once; no
  `newproc`, no `sync.WaitGroup` anywhere in app code (app callers of
  `WaitGroup.Add/Wait/Done`, `Once.Do`, `Mutex.Lock`: **0** each; generic
  `sync` symbols exist only as library/runtime code pulled in by deps).
- Closures: 265 app `.funcN` symbols — 248 are generated ANTLR parser
  listener adapters (`(*FCGParser).<Rule>.func1/func2`); the other 17 are
  logger adapters (`Println.func*`) and compile-event flushers. None is a
  goroutine worker shape, consistent with zero `newproc` callers.

**Confirmed: application logic runs on a single goroutine, sequentially.**
Go runtime machinery (GC workers, sysmon, timers) still uses OS threads —
irrelevant to determinism except for map-iteration randomization (§2.2),
which is a runtime feature, not app parallelism. A REA xref inventory of
`runtime.newproc` callers would corroborate; the pclntab/E8 scan already
enumerates every direct caller, and the only indirect route (interface
`go`-via-funcval) does not exist in Go's compilation model.

## 3. Function/address reference (Q2 additions)

- `main.compilePreCompileAssemblyTypeID` @0x896700 (leaf, 0xA0 bytes)
- `main.PreCompiler` @0x896100 — ExportMessage2File @0x896480 (corrects
  prior doc's attribution of 0x896480 to GenPreCompileAssembly)
- `main.GenPreCompileAssembly` @0x8967A0 — map ranges @0x896842, 0x897302,
  0x8974C2; seed compares @0x896A42/@0x896F20; export @0x897718
- `main.FCGCompiler` @0x8986C0 — export @0x8988B1, MarshalIndent @0x8989A0,
  WriteFile @0x898A7A
- `fcg_parser/src.ExportMessage2File` @0x873900 — WriteFile @0x873A4C
- `fcg_parser/src.(*CompileSchedule)._TopologicalSort` @0x83AC40 (mapiter ×2)
- Allocator sites: counter `0xF054C8`, snapshot `0xF054D0`, floor `0xF054C0`;
  GenCustomUID ×3 @0x85CAE0/0x881B80/0x890040; Enter* sites §2 table

## 4. Implications

**Parallel iso-compile gating**
- Spawn N compiler processes with the *same preserved* `-s` symbol copy and
  separate output directories: ID assignment is safe (deterministic,
  parse-order `++counter`; no shared in-process state to corrupt, no app
  goroutines). Watch two shared-path hazards if outputs ever coincide:
  `ExportMessage2File` does Stat→Remove→WriteFile on its target path, and
  `writeCompileEvent` appends to a date-named shared `.jsonl` — keep
  per-process output/temp roots distinct.
- Do **not** gate on raw blob hash equality: precompile/graph outputs can
  differ in slice order run-to-run (§2.2) with identical IDs. Gate on
  canonicalized content (sort type lists by ID/name before hashing, or
  compare parsed structures), or accept §2.1's residual schedule risk
  explicitly. If a future double-run diff ever shows ID permutation (not
  just reordering), `_TopologicalSort` map iteration is the prime suspect —
  decompile it then.
- Within one process, order-of-processing is fixed by the sequential
  `main` chain; there is no in-repo parallelism to exploit or to fear.

**PVR crunch serialization**
- Parallelize across platforms freely (distinct files/dirs/processes);
  serialize only on identical destination `<e>/<t>/<a>`, including against
  readers that pack the `.pvr` into `.pck`. Stock code's sequential
  Android→WebGL→Ios awaits and ExistsSync pre-checks are conventions, not
  correctness requirements — except the same-path case they happen to mask.
- If a parallel texture path is built, prefer the `R` pattern already in
  module 69053 (unique `.tmp-<Date.now>-<random>.pvr` + rename) over `H0`'s
  direct write; reserve `H0` for the stock sequential atlas packaging calls
  or wrap it with the per-destination lock. Note `H0` output lacks `R`'s
  44-byte header and `imageInfo.json` stamp — do not mix the two writers on
  one destination.

## 5. Limitations

- REA heavy analysis was still in flight at write time (§0); Q2 rests on the
  exhaustive local scan + prior REA doc cross-check, not on fresh
  decompilation. Outstanding decompiles that could refine (not overturn,
  on current evidence): `_TopologicalSort` ordering (§2.1 caveat),
  `GenPreCompileAssembly` loop bodies (which maps, append order), protobuf
  map-key marshaling (§2.2 channel 3).
- E8 scan cannot see indirect/interface calls (no `newproc`-via-interface
  exists in Go, but `GenCustomUID` dispatch is exactly that shape and is
  accounted for via the three receiver copies). Inlined `sync.Mutex`
  fast paths are invisible to the sync-caller scan; they do not affect the
  goroutine conclusion, which rests on `newproc`.
- PVR tool internals (`PVRTexToolCLI*.exe`) were not disassembled; the
  no-shared-temp claim for the tools themselves rests on JS-visible
  arguments plus a strings scan. `white.png` resolution via exec cwd is
  inferred from `B()`'s explicit `cwd` and the file's location in
  `Utilities/`.
- No live editor/compiler/PVR runs were performed (per task constraints);
  Q2b byte-difference is a static consequence of Go map-range semantics,
  not an observed diff. An empirical two-run compile diff would confirm
  channels 1–2 directly and is the cheapest follow-up.

## 6. Amendment (2026-12-11) — REA outcome and _TopologicalSort residual risk

**REA status: resolved as failed (timeout), not pending.** The backgrounded
script (`cm_264f4cf4b0016Le906t60nKtMP`) completed with
`overview_err: provider_timeout` — "Ghidra did not finish importing and
analyzing the target within its configured 330000 ms startup deadline
(REA_GHIDRA_STARTUP_TIMEOUT_MS)". The Ghidra log in that result shows
auto-analysis got through Go RTTI/type mapping (5,353 Go types, 4,518 Go
strings, Go 1.21.13 recognized) but was still incomplete at the deadline; no
OOM was confirmed. The one targeted amendment attempt,
`procedure_pseudo_code` @0x83AC40 (`_TopologicalSort`), returned the identical
`provider_timeout` before any decompilation. Per bounded-effort instructions
no retry was made; the documented remedy, if ever needed, is
`update_analysis_settings` `ghidra.startup_timeout_ms` > 330000 (or the
`REA_GHIDRA_STARTUP_TIMEOUT_MS` env var) plus a longer client deadline.
§0/§5 wording ("still in flight") is superseded by this section; all verdicts
still rest on the pclntab/E8/RIP-relative scan of §2.

**Bounded static check of `_TopologicalSort` @0x83AC40 (size 0x640):**

- Direct callees (exhaustive): `mapaccess1_faststr`×3, `growslice`×3,
  `mapiterinit`×2, `mapiternext`×2, `mapassign_faststr`×2, `fastrand`×1,
  `newobject`×1, `typedslicecopy`×1, `log.Fatalln`×1, GC barriers/morestack.
  **No app callee and no `sort.*` call**; whole-binary direct scan confirms
  zero app functions call `sort.*` anywhere.
- Map-range sites are early and exactly two: init @0x83AD02, init @0x83AD82
  (offsets +0xC2/+0x142 from entry). The remaining body uses keyed map
  access/assign and slice appends — operations that are order-insensitive
  *given* a queue order, but that do not reveal how the queue is seeded.
- `PushFile2Schedule` @0x83A420 (callers: `EnterImportFile`,
  `EnterImportPartFile`, builtin/editorGen preprocessing) calls **no**
  mapiter: `mapassign_faststr`×6 + `growslice`×3 — files are registered in a
  map *and* appended in discovery order, so an insertion-ordered list exists
  upstream. Whether `_TopologicalSort` seeds its queue from that list
  (deterministic) or from one of its two map ranges (per-process random
  among ties) cannot be settled from call graphs alone.
- `_TopologicalSort` callers: `main.Preprocessing`, `main.PreCompiler`,
  `main.Compiler`, `compileEventFileCount`.

**Verdict: residual risk STILL OPEN, narrowed.** No sort/disambiguation
exists in `_TopologicalSort`'s call graph; if either early map range feeds
ready-queue seeding, topo ties (the common case for independent files)
could be ordered differently across processes, permuting cross-file
`GenCustomUID` allocation order — while within-file parse order (§2.1)
stays deterministic. The ranges are at least as plausibly indegree-map
initialization (order-insensitive). Cheapest closure is empirical, not
more static work: run two compiler processes on identical inputs and
compare the *embedded ID assignments* (parsed from outputs, ignoring
collection order per §2.2). Until then, §4 guidance is unchanged — it
already forbids raw-byte gating and treats cross-file ID equality as the
one unproven link. Q1, Q2b, Q2c verdicts unaffected.