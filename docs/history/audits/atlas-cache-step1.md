> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Atlas/asset cache — Step 1 findings (2026-12-11)

Question: why did RAM/HTTP caching of project assets distort sprites, and what is safe to cache?

## Naming scheme (JS + disk evidence)
- Atlases live at `Cache/Atlas/<resourceId>/` (resourceId like `a-qqhrklkjf1f-muoyzck1-aoqpwwrpa6`, stable id per atlas).
- Inside: fixed logical filenames — `merged_image.png`, `<Platform>/merged_image.pvr`, `atlas.json` (sprite rects), `image_info.json`, `Android.pck`/`Ios.pck`/`WebGL.pck`.
- `packageAtlas` (EGD/1370) repacks when the png md5 (`textureFileInfo`) changes and **overwrites the same paths**. URLs are therefore NOT content-addressed: same URL, different bytes after every repack.

## Stock serving (cache-server in background.js)
- Plain GET -> provider `ReadFile` (fs.promises.readFile) -> `200` full body. No ETag, no Range, no Cache-Control, no conditional handling.
- Roots: default `<Project>/Cache`; `/ld/`, `/cache/`, `/temp/` prefixes map to project root.
- Provider `StatSync`/`ReadFile` are plain node fs wrappers (no internal caching) — verified in background.js module `bn`.

## Requesters
- Emscripten preload glue (EditorApp.framework.js): chunked **synchronous XHR with `Range: bytes=a-b`** for package files; accepts 200..299 or 304.
- Unity 2D/bundles (EditorApp.wasm): `UnityWebRequest`/`AssetBundle` strings present; **no ETag/If-None-Match strings** in wasm; `bytes=` hit was a GC false positive. Conditional/range behavior for asset loads is governed by Chromium's HTTP stack + stock full-body responses.
- JS passes the cache-server port to Unity via `ProjectInfo.cachePort` (`ipc.app.cacheServerUrl`).
- Chromium HTTP cache sits between XHR and the server: `immutable` headers (headers experiment) poison atlas URLs across repacks/restarts until profile cache is cleared — matches observed clean-profile behavior.

## Corruption mechanism (consistent with distorted/wrong sprites)
- Any URL/path-keyed cache (RAM TTL 60s v1 — `/atlas/` was NOT bypassed; Chromium immutable) serves the OLD atlas image while JS loads the NEW `atlas.json` rects from disk. Unity samples new rects on old pixels -> shifted/cropped/distorted sprites, not blank textures.
- v2 (stat-validated) failure remains explainable by torn reads (stat-before-read race during PVR overwrite) and/or leftover immutable entries in the shared Chromium profile used across experiments; provider stats themselves are not cached.

## REA/Ghidra feasibility on EditorApp.wasm
- 49MB IL2CPP wasm; `EditorApp.symbols.json` has 116k index->name entries but names are generic IL2CPP runtime names (144 http-related). Decompiling the UnityWebRequest/AssetBundle path in Ghidra wasm is disproportionate/low-yield versus observing actual requests.
- Higher-yield static targets already extracted: cache-server handler, provider fs wrappers, packageAtlas md5 guard, cachePort hand-off. Remaining unknowns are runtime (headers actually sent by Chromium/Unity, timing vs repack) — answered by Step 2 instrumentation, not decompilation.

## Step 2 design (diagnostic build, sandbox first)
- Wrap cache-server handler: log per request — url, request headers (range/if-none-match), fs.statSync before AND after read, bytes served + length, short hash.
- Cycle: load scene -> edit sprite -> repack atlas -> reload scene; flag any response whose served hash != disk hash at serve time.
- Fix candidates after evidence: stat-before+after equality gate (torn-read proof), generation-stamped keys bumped at repack completion, or bypass mutable atlas paths entirely while caching only immutable dep bundles.
