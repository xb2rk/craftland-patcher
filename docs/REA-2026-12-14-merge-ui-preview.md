# Merge timing and UI tab preview trial

Studio stock d3105967. Baseline 3f5ab67b. Combined trial 404e5934.
R1.5 and Unity installation files are unchanged.

## R4.1d

Editorview module 73061 implements YZ("wait"). It returns the result of
the operation and holds a separate promise for another 500 ms. Six
observed gaps between seven Garden requests were 500–503 ms in build 3.
The merge-wait spec sets timeout to zero only for yG.prototype.MergeModel.
The promise that serializes actual work is retained. Other users of the
decorator keep their configured delays.

harness_ui_yield.js runs the extracted decorator with seven simulated
operations. In the integrated run, unmodified scheduling took 3169.2 ms
and changed scheduling took 87.5 ms. Peak concurrency was one in both
cases. This isolated measurement excludes Unity loading and merge output.

## U1 findings

The REA WASM provider had no configured WABT. Local static inspection used
the WebAssembly import count, code section and shipped symbol index. Direct
calls were decoded without running the Unity app. Indirect calls and
timings within Unity remain unknown.

- EditorApp.wasm SHA-256 998fd2adcef5d173b35b16b38680bfb27b9ae9263ad43f6c101e56008eef8197
- EditorApp.symbols.json SHA-256 f956cdd4145315fb091e0e70cd19c3e77177db1d04fb3affeea3e25c8ae24c73

57091 V2U_MsgController_LoadUI calls JsonMapper_ToObject and 24774
EditorUIScene_LoadUI. The latter calls 27208 UGCUITools_InitUI and registers
a promise callback. InitUI calls 27209 InitHudWidget and Promise_WaitAll.
The LoadUI callback 24811 has direct calls to 24783 UnloadUI, GameObject
creation, GGCEntity_Init, RefreshDepth and selector setup. UnloadUI clears
entities and destroys objects. Function 24793 ShowUI controls camera and
game object activation. No verified selector for a previously destroyed
tab preview was found. Cross-tab reuse via ShowUI is unsafe.

## U2 and U3 scope

The trial skips superseded preview tasks before sync and checks version
and root identity again before dispatch. No cross-tab Unity object cache
is retained. Valid file switches continue to export the entire payload.

The existing UIUnityMsgOrder promise chain (module 41697) retains its slot
while the selected .ui waits for a render opportunity. A timer posted by
requestAnimationFrame allows a paint before the synchronous SendMessage.
A 64 ms fallback timer handles missing frames. Timers may run late on a
busy thread. Hidden documents bypass the wait. Direct property, selection,
parent, visibility, lock and other matching UI messages flush a pending
dispatch before editing. Set FCC_UI_YIELD=0 before launch to compare
immediate dispatch. The yield can add latency to full preview readiness
and cannot interrupt a native call already running.

## Live validation

Compare merge.detail against prefab.stats.mergeMs on three PVZ builds.
Verify seven responses, transforms, materials and colliders for all seven
unlock nodes. Inspect fc-trial-ui.jsonl by id and timestamp, as async file
writes can complete out of order. Compare open.firstFrameMs, preview.ms,
preview.nativeMs, steps.yield and dispatch. Native time covers only the
synchronous gameInstance.SendMessage call. A first frame callback does
not prove the Unity preview is ready. Check quick tab switches, closing
while pending, selection, property edits and Undo/Redo before adoption.
