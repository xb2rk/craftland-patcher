# rea-app-asar - REA on stock app.asar: module graph, patch surface, update survival (2026-12-15)

## TL;DR verdicts

1. The patch surface is small but the pinning mechanism is fragile. Stock vs RC.3 candidate diff is exactly 12 leaves of 625 (+35,092 bytes, no leaf added/removed). Fragility is in how patches are pinned: 166 replacements across 36 specs, 38 anchors shorter than 40 chars, several specs chained on markers invented by earlier specs (__fcTrialTime, __fcWarm, __fcUITrace, __fcU4). A Studio update that only re-minifies (renames locals, rehashes chunk filenames) breaks anchors without changing behavior.
2. REA recovers the stable layer under minification. Structure-only analysis of stock app.asar (SHA-256 d3105967...) yields 9,387 graph nodes; webpack modules keep a structural fingerprint (babel-ast-v3) and a byte source-range per module (common~EGD alone: 1,070 modules). Module identity by AST fingerprint survives renames/rehashes - the durable anchor the spec format lacks today (specs pin chunk filename with content hash plus exact string).
3. Exported method names are the loader stable binding; numeric module/export ids are not. Verified exports: packaging module 14635 exports minified keys _s/o, 57706 exports J, 93161 exports sy..., while 21370 exports the readable BatchUploadStoreExt. Method names on prototypes (SaveOrDelete, CheckCacheUpToDate, HandleLogMsg, CallCompiler) and DI tokens (reserved.mod.ugclanguage) survive minification; a loader module that scans candidates by method name (findHostClass pattern in compile-dedupe) does not care which numeric id/export key a rebuild assigns.
4. Semantic REA traces on whole chunks are budget-bound, not absent. Complete semantic analysis of the 5 hot chunks (and EGD alone at raised precision) retains static/module facts but drops the semantic graph over the parent result budget (default 32 KiB delivery; rerun at 10 MiB pending). All string-seed traces return no-match with partial coverage - treat as unknown, never absence. Module-sliced inputs (one webpack module per file via REA source ranges) are the practical workaround.
5. REA cannot inspect the WASM builds here (WABT not configured in REA launch env, REA_WABT_BIN_DIRECTORY). EditorApp.wasm/GameApp.wasm method identity is still available via symbols.json (index to IL2CPP name): RequestMergeModel, CombineMeshes, BindWidget family confirmed.

## Artifacts and methods

- Targets: stock app.asar SHA-256 d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc (69,823,197 bytes, 625 leaves, Studio package 1.19.4689915); RC.3 candidate out/asar/app.candidate.asar SHA-256 c8591454... (69,858,289 bytes). Stock copied to a .asar-named temp file because REA rejects the extension-less backup name.
- REA budgets raised this session: javascript.analysis_timeout_ms=1,800,000 (30 min/source; Ghidra startup was already 1,800,000 from an earlier session - the old 330 s timeouts were the Ghidra startup budget, a different control), javascript.max_heap_mb=4096, javascript.member_mutation_alias_states=4,194,304, delivery.agent_result_budget_bytes=10,485,760 for the final rerun.
- Runs: (a) structure-only whole-archive - complete, 9,387 examined, parent ev_94145329...; 2,520 semantic-graph unknowns, 7 application-graph unknowns remain. Sources background.js/editorview/vendors~EGD/vendors~LUP hit the member-mutation cap; their Electron boundary facts are partial. (b) semantic complete, 5 hot chunks - semantic graphs dropped per file by result budget (parent ev_8907a3a0...). (c) semantic complete, EGD alone, raised precision - same budget drop (parent ev_6e10c8a3...).
- Local corroboration: ASAR leaf diff (own parser), asar build --dry-run dupscan, spec metrics, %TEMP% profile logs (fc-trial-build, fc-compiler-perf, fc-game-ui, fc-trial-ui), symbols.json lookups.

## 1. Module graph facts (REA, exact)

| Module | Chunk | Exports | Byte range | Role |
|---|---|---|---|---|
| 14635 | common~EGD | _s, o | 523859-590152 | Packaging: SaveOrDelete, packageAtlas, Ie.Export (dogzip) - tier3-egd + pvr-parallel |
| 21370 | 1370 | BatchUploadStoreExt | 3608-81773 | Second packaging copy - tier3 accepted-miss (D8), pvr-parallel patched |
| 31083 | common~EGD | A | 884531-970569 | handleUnityLogs - log-noise |
| 93161 | common~E | oU,se,sy,tl,vX | 805152-814207 | Bridge HandleLogMsg class (sy) - log-noise/warn-off |
| 47906 | common~E | Cm,IE,V9 | 272242-333544 | zipContentData - scene-gzip-stash P2a |
| 57706 | common~ED | J | 876774-925441 | CheckCacheUpToDate sole definition - cache-uptodate-fix/audio-skip |

REA identity per module: webpackChunkFE:module:<id> plus structural_fingerprint_sha256 (babel-ast-v3) plus byte range. Fingerprint+range is a content anchor: rename/rehash keeps it; logic change breaks it - exactly the porter signal needed.

## 2. Patch surface stock to RC.3 candidate (measured)

12 leaves changed, +35,092 bytes, 625 leaves before and after: editorview 4037094->4051171 (+14077); common~EGD 3527942->3536433 (+8491); background.js 3966707->3971332 (+4625); common~ED 1274515->1277191 (+2676); common~GD 1168006->1169257 (+1251); common~E 849571->850374 (+803); 1393 130209->130553 (+344); 1370 90787->91024 (+237); common~ 216302->216374 (+72); gameview 135191->135242 (+51); 6907 3345->3381 (+36); common~LGP 32814->32759 (-55).

RC.3 manifest features lists 10 ids, but the candidate is built from all root specs except cache-server-v2 plus 7 promoted trials plus loader spec. Manifest under-reports the selected set (hash pin still catches drift). Fix: manifest records full selected list; verify asserts selected == expected (design B5 in v2-asar-loader.md, still unimplemented).

## 3. Fragility metrics of the current spec system

- 36 specs / 166 replacements. Production touches editorview from 14 specs, common~EGD from 11, background.js from 8 - cumulative application in filename order is part of the contract.
- 38 anchors < 40 chars; shortest: this.pacItem(t,n) (17), (()=>ye.Export(e)) (18), a.contextIsolation=!1; (22). These rely solely on count == 1 today.
- 5 cross-spec marker chains: trial-resource/trial-warm consume __fcTrialTime; ui-tab-profile consumes __fcWarm; ui-yield consumes __fcUITrace; zz-runtime-hud consumes __fcU4.
- Dupscan (literal-based) flags duplicate-found-unpatched candidates needing dispositions: atlas-skip image_info.json/merged_image.pvr in 1370/E/GD; GD image-merge string also in editorview (second dc copy, D1); tier3 Android.pck/WebGL.pck and NotWebGL in 1370 (D8); sprite-import importSource in editorview. Literal scan cannot prove same logic - REA fingerprints can (fingerprint-equal modules in different chunks are semantic duplicates even with renamed locals).

## 4. Spec disposition for a Studio update

Design reference: docs/history/audits/v2-asar-loader.md sections 5-8 (B1-B7 builder additions, P0-P5 migration). Status at RC.3: B3 dry-run, B4 atomic write, B6 syntax gate, literal-level B1 dupscan exist in the Go builder; B2 chunkId resolution and B5 active-set manifest do not (specs still pin hash filenames; production selection is glob-minus-one-exclude).

- Loader-convertible (wrap prototype/console by method name): warn-off, log-noise console-level items, startup-cache (main protocol wrapper), cache-uptodate-fix (then delete audio-skip after parity), HandleLogMsg pair. Scan exports for prototype owning the named method; DI-token path for compile host already proves the pattern. Numeric ids become hints, not requirements.
- Must stay static (module-internal functions, sealed exports, cross-chunk field contracts, async-ifying callers): atlas-skip, mesh-parallel, bus-else-parallel, mesh2collider-parallel, pvr-parallel, scene-cow-p1, scene-gzip-stash-p2, atlas-tier3-egd, no-throttle. Harden anchors: resolve chunk by webpack chunk id (B2), verify anchor inside expected REA module range/fingerprint, prefer stable literals + method names, require B1 disposition for every fingerprint-duplicate.
- Delete/deny (decided): cache-server family, gif-png-material (ADR-004 deny-list in builder - keep); audio-skip after cache-uptodate-fix loader parity.

Update-day workflow: new stock -> loader anchors + fingerprint dupscan reports which modules changed fingerprint -> only changed modules need anchor re-derivation; loader modules need at most a rescan (method-name binding); 2 bootstrap anchors are the only static edits in the loader-only candidate. Today the same event presents as 166 string anchors failing one by one with no module-level triage.

## 5. Optimization opportunities in app.asar (profiles + REA targets)

Static REA does not observe execution; ranking from on-machine profile logs, REA identifies owning modules.

1. MergeModel reloads in resourceExport: merge.detail 377 loads over 5 distinct prefabs, 29.3 s total; one 194 KB prefab loaded 266 times (21.0 s), ~90% of loadMs is Unity-side load. Path: visitResources -> startMergeModel (EGD) -> MergeModel (editorview) -> Unity RequestMergeModel (symbols.json). Candidate: cache/reuse Unity-loaded prefab template per (prefab hash, dependency set) within a build; measure with existing merge.detail counters.
2. Atlas tail: median 181 ms, p90 4.9 s, max 24.7 s; atlas is one coarse phase in trial-timing - add sub-phases (crunch per platform, dogzip, packaging) before optimizing. tier3-egd (14635) and pvr-parallel already cover skip/parallel in that copy; 21370 remains accepted-miss.
3. Renderer long tasks: focus gaps >1 s in 11/360 samples (max 9.6 s) occur while focused and outside builds - synchronous renderer-main-thread JS, not Electron throttling (no-throttle already in). ui-yield (trial) covers preview dispatch only; visit/atlas loops need chunking with message-ordering care. freeze-guard loader module already covers the measured existsSync polling component.
4. UI bind cost is WASM-side: fc-game-ui bindWidget 6,922 calls / 2,913 ms inclusive (self 1,059 ms). app.asar can only yield/chunk sends. Keep ui-zz-wasm/zz-runtime-hud trial-only; never promote profiler routing to production (release audit deny-lists markers).
5. Logging overhead in production candidate: trial-timing/focus probing ships in RC.3 production specs and writes per-phase JSONL to %TEMP% (including real fileIds). Measure on/off (FCC_FOCUS_TRACE/FCC_PERF_TRACE); consider trial-only logging in production.

## 6. Limitations and unknowns

- REA semantic traces on whole chunks: no-match = budget artifact (unknown, not absence). Module-sliced semantic inputs WERE run (see section 7): discovery finds exact named function nodes in all 5 targets; backward call-flow through this./member calls remains ambiguous/dynamic - caller resolution is a runtime fact.
- editorview/background.js exceeded member-mutation alias budgets in structure analysis; Electron boundary facts (windows/preloads/IPC pairing) partial. IPC pairing claims from REA alone would be unsound here.
- WASM inspection unavailable (no WABT in REA launch env). WASM statements rely on symbols.json + existing profile tools.
- Dupscan dispositions are literal-level; fingerprint-level confirmation designed (B1) not yet implemented in builder.
- Profile logs mostly predate RC.3 promotion (trial ASAR live). RC.3-only attribution needs A/B protocol in docs/INCREMENTAL-PARALLEL.md with editor+preview compiler-perf samples (currently 4 preview rows, 0 editor).

## Addendum - final whole-chunk semantic rerun (max delivery budget)

Rerun at delivery.agent_result_budget_bytes=10,485,760 with raised semantic precision (alias_selections=8192, primitive_bytes=16 MiB) made things worse, not better: the owned JS worker exhausted its 4,096 MiB heap during static analysis of each whole chunk (EGD parent ev_62c2f024..., editorview parent ev_653fcc66...; statistics: 0 parsed, 1 skipped, all semantic families partial with 0 retained relations). Raising precision on a 3.5-4 MB minified chunk trades the result-budget drop for heap exhaustion. Whole-chunk semantic REA is therefore not a viable route on this machine; module-sliced inputs (see below) are.

Retention exhaustion (session hygiene): after the repeated whole-chunk runs the investigation retained representation reached 845,294,124 of 1,064,437,592 bytes and the module-slice analysis was rejected with resource_constraint (record_evidence capacity) before starting. Remediation used: reset_investigation with save_path checkpoint (143,278,559-byte bundle, 118 records) to a temp file, then a fresh investigation for the slice analysis. Future REA sessions on this archive should export+reset between large analyses instead of accumulating them in one investigation, and should prefer module slices over whole chunks from the start.

Module slices were then cut from stock leaves using the REA char-column source ranges (14635, 21370, 31083, 93161, 47906, 57706; 9-86 KB each, heads verified as webpack factory starts) into a temp directory for semantic analysis at default precision.
## 7. Module-slice semantic results (fresh investigation ev_e46b97cc...)

Slices cut by REA char-column ranges from stock leaves (14635: 66293 chars; 21370: 78165; 31083: 86038; 93161: 9055; 47906: 61302; 57706: 48667), analyzed as a directory at default precision in a fresh investigation after checkpointing the exhausted one (143 MB bundle, 118 records).

- Discovery (semantic_discovery): SaveOrDelete total 21 (2 function + 19 expression), CheckCacheUpToDate total 1 (function), HandleLogMsg total 2 (function + expression), zipContentData total 9 (2 function + 7 expression), handleUnityLogs total 6 (function + call-site + expressions). Application-graph matching still 0 (slices are plain files, no webpack graph) - semantic discovery is the usable layer here.
- Backward provenance: SaveOrDelete definitions traverse 14 nodes/15 relations (14635) and 7/8 (21370), status ambiguous, 17/11 relevant unknowns - all call-flow unknowns are Unsupported MemberExpression call target (this.SaveOrDelete(...)). zipContentData (47906, cols 57242-57495) traverses only defines/captures (3 nodes), callers unknown dynamic. handleUnityLogs (31083, cols 68262-68803) traverses 1 node / 0 relations, 12 unknowns. CheckCacheUpToDate and HandleLogMsg seeds likewise ambiguous/partial.
- Interpretation: REA proves named method definitions and intra-module call sites; it cannot resolve callers through this/DI member dispatch. That gap is what a runtime loader module fills (wrap prototype/DI instance by method-name scan), and why in-body optimizations (tier3 async-ification, COW, atlas-skip guards on module-locals) must remain static patches - with anchors hardened to module-range + fingerprint verification (B1/B2), not whole-chunk count==1.
- Whole-chunk semantic REA is closed as a route: at max delivery budget + raised precision the worker exhausts 4 GiB heap during static analysis (0 parsed). Do not retry whole-chunk semantic on this archive; slice by module first.

## Evidence index

- Structure-only whole-archive parent: ev_94145329ec35f50aae71fac3607b56639c7e21c002ffd89a773dff90cef28e27
- Semantic 5-source parent: ev_8907a3a0b572223b0f14f2a90e8cfdfb1a9a7e6406adc8839dfed84c14c13f3d (partial)
- Semantic EGD-only parent: ev_6e10c8a33c03c90806a7ab695b7a0d69341921d7a00a146200979a2e2d96a12f (partial, over budget)
- Local: leaf-diff recomputed from both ASAR files; dupscan via go run ./cmd/crafttool asar build --dry-run --exclude cache-server-v2
