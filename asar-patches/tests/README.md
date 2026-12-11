# Tests / harnesses

Chay: node asar-patches/tests/harnesses/<file>.js (tu repo root). Moi harness tu chua doan code trich tu chunk da va + stub; DONE = dat.

- harness_startup.js: createScheme + startup-cache (strict mode, cache hit/stat-doi/stat-throw).
- harness_cachesever_diag.js: cache-server handler chan doan CACHEDIAG (Range ignored, torn-read ghi nhan).
- harness_atlas_M/O/B.js, harness_dc_guard*.js, harness_frame_guard.js: cac chot skip atlas/frame.
- harness_audio_guard.js: audio-skip fast path (khong goi CheckCacheUpToDate khi cache hop le).
- harness_uptocheck2.js: CheckCacheUpToDate da va (ED).

Sandbox wrapper day du (rebuild fixture projUi theo fixtures/bootstrap_fixture.py roi sua duong dan tuyet doi trong script neu can):

- fccompile-wrapper/tests/stability_check.py: baseline + HIT + PASS tren binary phat hanh.
- fccompile-wrapper/tests/remap_test.py: remap suffix dang ky xuyen tien trinh (A/B/C).

Go unit test: cd fccompile-wrapper && go test ./...
