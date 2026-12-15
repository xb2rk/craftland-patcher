# Changelog

## v2.0.12-rc.3 (2026-12-15)

- Đưa bảy patch build vào gói RC. Kiểm tra danh sách tính năng và SHA-256 của ASAR khi verify.
- Hoãn auto compile khi thiếu HUD, kiểm tra signature built-in khi thân graph thay đổi, bỏ qua một số lượt compile cô lập và điều phối full compile giữa project.
- Bổ sung [hướng dẫn đo Alt+Tab và tài nguyên](docs/INCREMENTAL-PARALLEL.md).

## Unreleased (2026-12-14, nhánh refactor-structure)

- Dọn dẹp cấu trúc repo: bỏ track bundle tier3 3,37MB khỏi HEAD, dọn cây xuất ra cục bộ (~1,4GB) ở asar-patches/out-spec2 và asar-loader/out.
- Tái cấu trúc wrapper: logic chuyển vào wrapper/internal/wrapper + internal/scunion, entrypoint mỏng ở wrapper/main.go (ldflags -X main.* giữ nguyên); test đi theo package mới.
- Format/lint toàn dự án: gofmt (Go), prettier + cấu hình riêng (JS/JSON), ruff với tập luật thực dụng E/F/I (Python); harness được thêm header mô tả và đổi tên helper ở phần tự viết (snippet stock giữ nguyên byte).
- Tách 10 spec trial/ui (trial-_, ui-_, merge-wait) sang asar-patches/specs/trials/: không còn vào candidate production cho tới khi qua live-trial.
- Tài liệu: viết lại README gốc theo chuẩn (mô tả, cài đặt một đường chính qua install_stable, troubleshooting stock-asar/hash), thêm README cho tools/scripts/fixtures/archive, bản đồ file wrapper, mục lục REA 14/12 và bổ sung SPEC-INVENTORY cho các spec còn thiếu.

## v2.0.11 (2026-12-14)

- R1.8e–g restore exact full-compile snapshots for graph-only projects.
  Bind compiled files and editorGen to the key, validate numeric replication
  operands, and exclude these snapshots from incremental merges.
- R1.8h emit one store-failed verdict with the underlying error.
- R1.8i cover repeated builds, failed stores, registration changes,
  damaged snapshots and the existing PVZ assembly checks.

## v2.0.10 (2026-12-14)

- Stable R1.8 kiểm tra ID replication và tái sử dụng kết quả theo SHA-256.
- R4 tối ưu export, U1–U4 đo thời gian preview và S1 xác minh metadata sprite.
- Freeze guard đọc trực tiếp Assets, Cache và các thư mục xuất bản để tránh bỏ sót package vừa tạo.
- Cài trên Windows bằng `python -X utf8 scripts/install_stable.py --execute` sau khi đóng Studio.

## v2.0.1 (2026-12-12) — R&D spin-off: REA ID allocation, đo parallel-iso trên project thật, fuzz bắt lỗi tràn số

- REA trên compiler thật (chi tiết `docs/REA-2026-12-12.md`): ID số là counter+seed-map chứ không path-hash; member ID chuỗi là `file:line:col` position-addressed; `_TopologicalSort` gieo hàng đợi theo thứ tự duyệt map (ID của tên mới liên-file có thể hoán vị); map ở `GenPreCompileAssembly` chỉ đổi thứ tự ghi `.fccb`. M2 (append-interface) khả thi có điều kiện — đợt này mới vào ở dạng phân loại quan sát `interfaceAppendOnly`/`interfaceAddedMembers` trong shadow detail (verdict vẫn fallback).
- Đo trên bản sao PVZ: cold-compile ~59s nằm ở preprocessing toàn bộ closure (~0,19s/output), không phải khởi động. Parallel-iso **không bật mặc định**: oracle loại 3/3 lượt trên project thật (logic-type ≥100000 không tên → canonical `#<số>` lệch generation), chậm thêm 47–66% trước khi fallback. Thêm env `FCC_V2_PARALLEL_ISO_DEBUG=1` để dump hai bản canonical khi bị loại.
- Fuzz `FuzzWireRoundTrip` (mới) bắt được panic tràn số trong `parseFields` với input lỗi độ dài khổng lồ — đã sửa điều kiện biên sang unsigned (hành vi với input hợp lệ giữ nguyên; lệch biệt có chủ đích duy nhất so với body v1-verbatim, corpus giữ ở `wrapper/testdata/fuzz/`). Fuzz 30s PASS sau sửa.
- Refactor tiếp: tách `graphpair_transform.go` khỏi `graphpair.go` (728→369 dòng); thêm `canon_test.go` (gồm test ghim hành vi fallback logic-type) — coverage 57,1% → 58,5%.
- Công cụ không cần editor: `scripts/headless_spawn.py` (spawn canonical trên bản sao staging) và `tools/analyze_build_log.py` (phân tích thời gian từ FE log).

## v2.0.0 (2026-12-12) — refactor toàn repo, đã qua live-trial trên editor thật

Live-trial evidence (máy dev, project thật): shadow soak đúng thiết kế (mọi
spawn canonical `baseline-stored`/`hit:no-snapshot-for-key`, hash ấm
113–646ms); loader Trial 2 — warn `Send UpdateResourceByData` 2.200 dòng/đêm
xuống **0** sau khi gộp spec tĩnh warn-off vào ứng viên combined, HUD
`Failed to create CustomUI` = 0, GIF/build bình thường; serve Trial 3 —
`full-nostore (bad-symbol, 62,7s) → baseline-stored (55,2s) → HIT 715ms`
với `regTokenRestored=true` (preserved-copy restore chạy thật). Tag
`v2.0.0` đặt tại commit này; artifact SHA trong `releases/v2.0.0.json`
(wrapper serve `ba631140…`, combined asar `9dbb2171…`, loader-only
`6a00bb76…`).

### Thay đổi so với [Unreleased] ban đầu

- Repo restructure: `wrapper-v2/` → `wrapper/`, `tools-v2/` → `tools/` (git mv, giữ lịch sử); v1 wrapper đóng băng tại `archive/v1-wrapper/` (tag v1.0.22 trên GitHub là điểm khôi phục, không rewrite history).
- Untrack khỏi HEAD: `archive/legacy-temp/` (806 file dump nghiên cứu từ Temp cũ) và `asar-patches/v2/extracted/` (JS stock đã giải nén) — đã có trong lịch sử git tới v1.0.22, thư mục local được gitignore.
- Wrapper v2: thêm test in-process cho các vùng trước đây chỉ phủ qua subprocess (stage parsers, collectPairs/transformGraph, exec runner thật, manifest helpers) — coverage 42,2% → 57,1%; xóa dead alias (EvaluateHitGates/EvaluateGates/DecideHit/parseInvocation); tách `stage.go` → `stage_parse.go` (parser thuần), `paralleliso.go` → `paralleliso_plan.go`; triển khai scoped prune sau store (giữ 3 snapshot/project mới nhất, chỉ dọn stage/old của chính key vừa store). Lock heartbeat đã có từ trước (README cũ ghi sai là chưa port).
- Fake-compiler: tách `main.go` → `main.go`/`symbol.go`/`emit.go`; thêm knob `FAKE_SC_POISON` + scenario thứ 12 (12/12 PASS).
- Asar loader: gộp `verify_candidate.py` + `verify_candidate2.py` thành một verifier tham số hóa; thêm 9 assertion fail-safe (manifest hỏng/thiếu/không có, module thiếu file, stockPackage lệch) — 38/38 PASS; bỏ hardcode đường dẫn máy cũ trong các tool loader (env `CRAFTLAND_STUDIO_DIR`/`CRAFTLAND_STOCK_ASAR`). Candidate loader tái tạo đúng SHA đã ghi `6a00bb76…`.
- Asar builder: promote `build_asar_v2.py` thành `build_asar.py` chính thức sau parity byte-for-byte (SHA `6add9c03…` trên toàn bộ spec set, khớp measurement 63); xóa builder cũ.
- Scripts: viết lại `scripts/build_all.py` (build cả 3 artifact v2 + manifest), `scripts/verify_all.py` (thêm loader tests + candidate verify, `--legacy` cho v1), `scripts/publish_live.py` (sửa stale final3/final4, thêm đường loader + _patchmods sync, dry-run mặc định).
- Docs: mục lục duy nhất tại `docs/README.md`; audits/measurements đóng băng vào `docs/history/`; thêm `CONTRIBUTING.md`, `.editorconfig`, CI workflow.
- VERSION → 2.0.0 (tag đặt sau live-trial — bằng chứng ở đầu mục này; quy trình cổng ở `docs/V2-LIVE-TRIAL.md`).

## v1.0.22 (2026-12-11)

- Bare `-c` is a bool flag in the discover table (optimize compiles no longer silently delegate). Tag `v1.0.22` là điểm đóng băng v1 trên GitHub; artifact: wrapper SHA `1dbbb7aa…` (xem `releases/v1.0.22.json`), app.asar final12 `da704700…`.

## v1.0.21 (2026-12-11)

- RegHash symbol component back to canonical WITH IDs (skeleton hashing was unsafe: PVZ HUD broke on every run served across ERes ID permutations). REA-confirmed: editor rerandomizes ERes IDs per regeneration; compiler never writes the symbol. Any ID churn now forces full compile (correct HUD), identical symbols HIT.
- pvr-parallel spec moved to superseded: parallel per-platform PVR crunch races on the shared encoder and corrupts atlas PVR (GIF atlas white in game). final13 candidate excludes it.

## v1.0.20 (2026-12-11)

- SAFETY REVERT: bad-symbol snapshots are no longer stored or HIT-served. DigAPet/PVZ HUD creation failed on every run served from flagged snapshots (compiled from incomplete editorGen generations); fresh full compiles were clean. Delegate path now shadow-logs verdict delegate-direct with args.
- Note: v2 skeleton in wrapper currently carries the old allowance in gates.go - must align to this semantics before merge-serve port/parity.

## v1.0.19 (2026-12-11)

- waitGoodSymbol exits early when the editorGen signature is stable for >=2s while still bad (semantic bad, not transient): saves burning the full 20s budget on hopeless spawns. egenSignature helper extracted and reused by waitStableEgen.

## v1.0.18 (2026-12-11)

- Entry symbol wait raised 6s -> 20s: editor regenerates editorGen for ~10-20s after UI save; waiting for completion turns the save-triggered spawn into a HIT instead of a full compile.

## v1.0.17 (2026-12-11)

- RegHash symbol component is now a name skeleton (namespace + per-file-space sorted section entries with sorted member names; all numeric/editor IDs and UIDSeed dropped). Editor vs compiler serializations of identical registrations converge; PVZ reggate loop (full compile every spawn) fixed by construction. One transition full compile per project.

## v1.0.16 (2026-12-11)

- RegHash symbol component is now canonical: JSON-parsed, suffix-normalized, arrays sorted by canonical form, marshaled with sorted keys. Editor-format vs compiler-format symbol serializations of identical content now match (PVZ was gate-blocked on every spawn by serializer flip-flop). One transition full compile per project to re-baseline canonical hashes.

## v1.0.15 (2026-12-11)

- Per-project cache locks (locks/<cwd-hash>.lock) replace the single global lock: projects compile in parallel, same project stays serialized. Heartbeat-refreshed locks; orphan reclaim after 60s of no heartbeat (was 10min stale on a global lock - caused a multi-minute apparent hang today).
- Shadow-log gains lockMs (lock wait duration).

## v1.0.14 (2026-12-11)

- Store full-compile snapshots even when symbol is still bad at exit (flagged SymbolBad in meta); next spawn may HIT-serve them same-session when current symbol is good and .fcc generation matches (snapSymbolServeOK). Post-compile wait cut to 2s (editor writes symbol only after our exit, long waits are deadlock-by-blocks).
- TestSnapSymbolServeOK added.

## v1.0.13 (2026-12-11)

- RegHash v3: fingerprint = registrable path set + normalized EditorGenSymbol.json content hash (session suffix normalized out). UI/prefab/scene content edits with unchanged registrations now HIT; added/removed files and symbol changes still full-compile.
- Post-compile symbol wait polls symbolBad for up to 30s (was 15s mtime-stability).

## v1.0.12 (2026-12-11)

- regFingerprint v2: hash registration identity only for .ui/.prefab/.scene/.fab JSON (tags, file refs, types, structural keys); text/layout edits keep fingerprint so HIT/merge survive UI tweaks. Parse failure falls back to full-content hash.
- Post-compile symbol wait raised to 30s polling symbolBad directly.

## v1.0.11 (2026-12-11)

- waitGoodSymbol: poll symbolBad itself (6s at entry, 15s after successful full compile) instead of mtime stability. UI-save spawns now store their snapshot on the first compile; next spawn HITs.
- TestWaitGoodSymbol added.

## v1.0.10 (2026-12-11)

- After a successful full compile, re-evaluate symbolBad (compiler rewrites EditorGenSymbol.json during compile) and store the snapshot when now good. Fixes perpetual cold compile after every UI save on DigAPet (missing-symbol race at spawn).
- Full-path shadow records gain symbolWasBad field.

## v1.0.9 (2026-12-11)

- Fix silent full-compile loop: wait for editorGen stability before symbolBad check (editor rewriting symbol at spawn made every UI-save spawn recompile without storing).
- Shadow-log now records every full-compile outcome (full-stored / full-nostore with reason); TestSymbolBad added.

## v1.0.8 (2026-12-11)

- Wrapper retries input hashing up to 3x700ms when incomplete (editor writing Assets at open made first spawn per session silently full-compile).
- Shadow-log now records lock-timeout-fallback and hash-incomplete verdicts (previously silent paths).

## v1.0.7 (2026-12-11)

- Wrapper shadow-log now records elapsed ms on every record and regRemapped/regRemapFiles on HIT (observability for load-time analysis).
- App.asar final6: missing-script log spam filtered at handleUnityLogs flush and console.userLogWarning layers (on top of final5-fixed).

## v1.0.6 (2026-12-11)

- Registration ID suffix remap (per-session random mint in editor JS): cross-session HIT and merge now serve correctly after editor restart.
- Length-mismatched suffix falls back to full compile (fallback-registration-id-length).

## v1.0.5 (2026-12-11)

- egenFingerprint hashes only .fcc streams (symbol form differs editor- vs compiler-written); suffix gate unchanged.
- Fixes silent full compiles on every editor-regenerated editorGen (gate-blocked records proved the cause).

## v1.0.4 (2026-12-11)

- gate-blocked shadow records explain every silent full compile by reason code.
- waitStableEgen also watches EditorGenSymbol.json stability.

## v1.0.3 (2026-12-11)

- FCC_CACHE_DIR env override for shared/project-local snapshot cache location.
- Cache location/sharing and RE limits documented (measurement section 26).

## v1.0.2 (2026-12-11)

- storeSnapshot retry once on copy failure + store-failed shadow verdict.
- Release scripts renamed final3 -> final4 to match current spec set (same asar hash).

## v1.0.1 (2026-12-11)

- Cross-session HIT: mo lai editor khong sua gi dung snapshot thay vi full compile.
- Snapshot pruning (giu 3 ban/project) + atomic store kem don rac stage/old.
- Bo sung day du doc comment cho code Go/Python cua repo; bench moi truong compiler dang o docs/audits khi hoan tat.

## v1.0.0 (baseline, 2026-12-11)

- fccompile wrapper: incremental compile ngoai compiler (prev-space merge + stub-serve mac dinh),
  wrapperVersion v9.10-reggate luc phat hanh baseline; ban refactor behavior-preserving (25917d62...) la ban dang cai.
- app.asar: ban final3 (baee1c59...) - Tier-3 skip .pck, scene COW/gzip-stash, tat warn, doc mesh song song, cho thong khi minimize.
- Cache-server (RAM/immutable) da bi loai khoi thiet ke qua thuc nghiem khoanh vung (xem docs/measurements muc 19-21).

## v1.0.0 (refactor release, 2026-12-11)

- Wrapper: constants/config/schemas tap trung, compiler-hash gate, snapshot luu nguyen tu hon,
  wrapperVersion bom bang -ldflags -X tu file VERSION; 13 unit test Go.
- Asar: patch-spec JSON + thu vien dung chung + validator + test tren asar gia lap;
  ung vien final3 tai tao tu spec khop SHA BAEE1C59... cua ban dang chay.
- Kiem chung: scripts/verify_all.py ALL PASS; sandbox suite 8/8; soak 20/20 tren binary phat hanh.
- Live: wrapper 553CE3D1... (1.0.0) + app.asar final3 BAEE1C59...; cache-server da bi loai khoi thiet ke qua thuc nghiem.
- Docstring/comment coverage: full for repo-owned Go and Python (audit-verified zero gaps).
