# Tests / harnesses

Chạy: node asar-patches/tests/harnesses/<file>.js (từ repo root). DONE = đạt.
Cổng đầy đủ: `go run ./cmd/crafttool verify` (build candidate + chạy toàn bộ harness; xem docs/TESTING.md).

## Hai nhóm harness

- **Đọc extracted** (`_lib.js`): cắt hàm thật từ chunk đã vá trong
  `asar-patches/out-spec2/extracted` bằng `readExtracted`/`cut` dùng chung
  (`harness_project_refresh`, `harness_publish_visibility`,
  `harness_sprite_import`, và các harness trial `harness_trial_*`,
  `harness_r16_u4`, `harness_rg_runtime`, `harness_ui_*`). Nhóm trial cần
  candidate trial-extended (production + trials) — `crafttool verify`
  build candidate đó trước khi chạy nhóm này.
- **Embedded guards**: nhúng bản sao logic đã vá + stub host và chạy trực
  tiếp (`harness_startup`, `harness_cachesever_diag`,
  `harness_atlas_*`, `harness_dc_guard*`, `harness_frame_guard`,
  `harness_audio_guard`, `harness_uptocheck2`, `harness_editorgen_trace`,
  `harness_u5_burst`, `harness_u73_nested`). Chúng không đọc extracted;
  nếu spec patch thay đổi, bản sao nhúng phải được làm tươi bằng tay
  (rủi ro drift đã biết — xem ghi chú đầu `_lib.js`).

Danh sách cũ tham chiếu:
- harness_startup.js: createScheme + startup-cache (strict mode, cache hit/stat-doi/stat-throw).
- harness_cachesever_diag.js: cache-server handler chan doan CACHEDIAG (Range ignored, torn-read ghi nhan).
- harness_atlas_M/O/B.js, harness_dc_guard*.js, harness_frame_guard.js: cac chot skip atlas/frame.
- harness_audio_guard.js: audio-skip fast path (khong goi CheckCacheUpToDate khi cache hop le).
- harness_uptocheck2.js: CheckCacheUpToDate da va (ED).

Sandbox wrapper đầy đủ: các staging test Go trong `internal/wrapper/*_staging_test.go`
chạy binary wrapper thật cạnh fake-compiler (thay thế các script sandbox Python cũ).
Go unit test: `go test ./...` từ gốc repo.
