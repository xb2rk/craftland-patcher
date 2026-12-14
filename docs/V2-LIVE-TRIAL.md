# V2 live trial checklist (soak parity + loader/dedupe)

> **Cổng chặn tag `v2.0.0`:** refactor v2 ở repo đã xong và `verify_all.py`
> xanh toàn bộ từ repo sạch; nhưng tag/phát hành production chỉ đặt sau khi
> cả 3 trial dưới đây đạt trên editor thật. Đây là phần việc cần người dùng
> (đóng/mở editor, dùng editor bình thường để soak) — agent không tự thay
> được. Trial 2 dùng artifact hiện tại: `asar-loader/out/app.loader-dedupe.asar`
> (SHA `6a00bb76…`, rebuild bằng `go run ./cmd/crafttool build`) cài bằng
> `go run ./cmd/crafttool publish --what loader --execute`.

Loaded with: wrapper soak binary live since 2026-12-11 evening (v2 shadow ->
v1.0.21 executor), asar final13 live, PVRs restored byte-identical
(sequential regen == parallel batch, sha a3f807ca... - parallel crunch
proven innocent for this atlas; spec stays removed as cheap insurance).

## Trial 1 - shadow parity soak (no editor changes by user)

Just use the editor normally (DigAPet + PVZ, including UI saves and Runs).
Every spawn now dual-logs: decision in shadow-v2.jsonl, execution in
shadow-log.jsonl (written by the v1 executor). Target: >=100 paired spawns.

When done, analysis (agent runs):
  go run ./cmd/crafttool analyze parity --since <soak-start HH:MM:SS>
Pass criteria: agreement >=98% of non-equiv pairs; every divergence
explained by a documented class (PASS equiv, delegate, hash-incomplete
retry differences, fpindex cold-warm differences). Any unexplained
divergence class blocks cutover.

Rollback anytime: restore fccompile_external_v121.exe over live
fccompile_external.exe (wrapper swap needs no editor close; retry loop
in hatch scripts already handles in-flight spawns).

## Trial 2 - loader + dedupe live trial (needs one editor close/open cycle)

Prerequisites ready in repo: candidate asar-loader/out/app.loader-dedupe.asar
(sha 6a00bb76...), _patchmods staging copy verified by sync tool.

Steps (agent executes, user just closes/opens editor when told):
1. Editor fully closed. Backup live app.asar hash; swap candidate2 in.
2. Sync modules: go run ./cmd/crafttool loader sync --dest <Studio>/resources/LocalData/Utilities/_patchmods --allow-live --apply
3. Reopen editor. Probe (from FE log + shadow logs):
   - loader log lines present, modules loaded (warn-off + compile-dedupe), no [patchmod] failures.
   - Save a UI text edit: expect ONE fccompile spawn total for save+Run
     sequence baseline comparison (stock = 3 spawns A/B/C; dedupe target:
     B and C coalesced/memoized when inputs unchanged by regen).
   - Wait: dedupe key uses editorGen signature; regen changes mtimes ->
     key changes -> spawn proceeds (correct passthrough). Memo hits
     expected on back-to-back Run presses without edits.
   - GIF atlas displays; HUD creation has zero "Failed to create CustomUI"
     lines in the trial runs; no new console errors attributable to loader.
4. DISABLE test: create _patchmods/DISABLE, reopen editor, confirm stock
   behavior (loader logs disabled, spawns back to baseline counts), remove DISABLE.
5. Rollback: restore previous app.asar (final13 file in out-spec2), delete
   _patchmods dir, reopen, confirm stock behavior.

Pass criteria: dedupe demonstrably reduces spawns on repeat Run without
edits; zero HUD/GIF regressions; DISABLE + full rollback both verified.
Only then does dedupe graduate from prototype to a spec candidate.

## Trial 3 - preserved-copy restore (only if Trial 2 passes and v2 serve is proposed)

Requires v2 serve binary swap (wrapper swap, no editor close needed for the
binary itself). PVZ UI-save episode must show: full-stored (flagged) ->
next spawn HIT with regTokenRestored=true in shadow-v2 AND HUD working in
the following game run. Any HUD failure = restore path rejected, stay on
canonical-with-IDs semantics.
