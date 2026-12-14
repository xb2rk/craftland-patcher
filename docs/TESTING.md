# Kiểm thử & chất lượng code — bản đồ và cách chạy

Một lệnh duy nhất bao phủ mọi thứ không cần stock app.asar:

```powershell
go run ./cmd/crafttool verify --skip-asar
go run ./cmd/crafttool verify            # thêm các bước cần stock (asar build/verify, harness)
go run ./cmd/crafttool verify --legacy   # thêm test v1 đóng băng
```

## Bản đồ test theo tầng

| Tầng                         | Lệnh / file                                                                         | Phủ cái gì                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ---------------------------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Wrapper unit (in-process)    | `go test ./internal/wrapper/` (từ gốc repo)                                                         | discover args; fingerprint + fpindex (hit/miss/corrupt); gates thứ tự + lý do; regtoken restore; lock timeout/stale/heartbeat; store round-trip + scoped prune; serve HIT + remap; wire round-trip + **fuzz seeds** (`FuzzWireRoundTrip`); canon cross-generation (kể cả ghim hành vi logic-type không tên); stage parsers thuần; graphpair collect/transform; exec runner thật qua helper-process; manifest helpers; shadow/serve tích hợp |
| Wrapper staging (subprocess) | Các `*_staging_test.go` trong `internal/wrapper/`                                            | Chạy **binary wrapper thật** cạnh fake-compiler: baseline-store → no-change HIT → logic-edit PASS → interface-edit fallback; parallel-iso (chỉ với fake — xem lưu ý dưới); restore drift ID với 0 invocation compiler ở lượt HIT                                                                                                                                                                                                            |
| Fake-compiler scenarios      | `go test ./cmd/fakefc/ -run TestFakeScenarios -v`                                             | 12 kịch bản độc lập với wrapper: plain/twice-identical, suffix, stream-error, missing-symbol, fail/preview/symbol modes, delegate, slow, ID drift (2 seed + fresh), `sc_poison` (sentinel StringCollection)                                                                                                                                                                                                                                 |
| Asar specs                   | `go run ./cmd/crafttool asar validate` + build trong verify                  | Mọi spec JSON hợp lệ; builder khẳng định anchor đúng số lần; rebuild so SHA với manifest (drift chỉ thông tin)                                                                                                                                                                                                                                                                                                                              |
| Asar JS harnesses            | `asar-patches/tests/harnesses/*.js` + COW test                                      | Hành vi các spec đã vá chạy trong Node (atlas guards, startup-cache, audio gate…)                                                                                                                                                                                                                                                                                                                                                           |
| Loader (node)                | `asar-loader/tools/test_loader_proto.js` (40 ca) + `test_compile_dedupe.js` (S1–S9) | Snippet bootstrap, DISABLE, cách ly module ném lỗi, fail-safe manifest hỏng/thiếu, stockPackage ghi-nhận-không-cổng, warn-off (kể cả dạng `"WARNING:"` của FE), dedupe coalesce/memo/regen                                                                                                                                                                                                                                                  |
| Loader candidate             | `go run ./cmd/crafttool loader verify` (trong verify khi không --skip-asar)        | Leaf-diff đúng 2 leaf, snippet nguyên văn, anchor-only proof, markers module-ngoài vắng mặt, `node --check` từ candidate                                                                                                                                                                                                                                                                                                                    |
| Python format                | `ruff format --check .` (bước trong verify_all; thiếu ruff thì SKIP)                | Toàn bộ Python trừ `archive/` theo `pyproject.toml`                                                                                                                                                                                                                                                                                                                                                                                         |

**Lưu ý coverage:** `go test -cover` chỉ đo in-process. Các đường subprocess
(merge-serve qua staging, parallel shards, restore) báo 0% in-process dù
đã được phủ bằng hành vi — đọc coverage theo tầng (thuần ≥90%, gates/store/lock
≥85% là mục tiêu), đừng đọc một con số tổng.

**Lưu ý fake-compiler:** fake là bản sao độc lập có chủ đích (kể cả wire
codec). Từ 2026-12-12 fake tạo được unnamed logic-type ≥100000 với
allocation lệch theo từng invocation (`FAKE_LOGIC_TYPES`) và xáo thứ tự
VarDef (`FAKE_SHUFFLE`) — staging parallel-iso chạy với cả hai bật, và
oracle đã được sửa bằng pair-map canon (đỏ `fallback-pair-unstable` →
xanh) + A/B PASS trên bản sao PVZ thật (parallelIso, 3 shards, wall
23,7s). Cổng quyết định vẫn là A/B trên bản sao project thật trước khi
bật mặc định.

## Không cần editor: đo/A-B bằng headless

```powershell
# Một spawn canonical trên bản sao staging (không đụng project thật/live):
go run ./cmd/crafttool spawn --project <project-dir> --mode serve
go run ./cmd/crafttool spawn --project <project-dir> --mode serve --parallel --reuse-stage

# Phân tích thời gian từ FE log có sẵn:
go run ./cmd/crafttool analyze build-log
```

Lần đầu headless (chưa có editorGen ổn định) có thể tốn thêm ~20s
entry symbol-wait — đó là artifact của việc không có editor, không phải
chi phí thật khi chạy trong editor.

## Định dạng code

- **Go:** `gofmt`. Trên Windows, `gofmt -l` báo giả toàn bộ cây vì CRLF
  của working tree — kiểm tra thật phải chuẩn hoá line-ending trước
  (đưa nội dung đã bỏ `\r` qua `gofmt -d` bằng stdin), hoặc chạy trong
  môi trường LF. Tại thời điểm viết tài liệu này: 0 file lệch định dạng thật.
- **Python:** `ruff format` (cấu hình ở `pyproject.toml`, bỏ qua `archive/`).
  Chạy `ruff format scripts tools asar-loader asar-patches fake-compiler fixtures`
  để áp dụng; cổng kiểm tra nằm trong `verify_all.py`.
- **JS (loader):** không có prettier trong repo — giữ style 2-space hiện
  có theo `.editorconfig`; module mới phải đọc được như code đã có, không
  minify, mỗi file một trách nhiệm + header mô tả hợp đồng.
- **FC (`.fcg/.fcc` trong project host):** formatter thuộc fc-format
  (repo/project ngoài `craftland-patcher`); xem `docs/LINTING.md` ở đó
  và registry luật `registry/lint-rules.json` dùng chung với project-check.

## Format & lint (2026-12-14)

Chuẩn chung toàn repo (trừ archive/ đóng băng):

- Go: gofmt -w wrapper fake-compiler (chạy trong từng thư mục module).
- JS/JSON: npx prettier --write theo .prettierrc.json ở gốc (snippet stock trong harness được giữ nguyên nội dung, chỉ format phần logic tự viết).
- Python: python -m ruff format <paths> và python -m ruff check <paths> với tập luật E/F/I trong pyproject.toml.
- Spec JSON luôn phải qua: go run ./cmd/crafttool asar validate (kể cả --specs-dir cho specs/trials khi sửa nhóm trial).
- Cổng tổng: go run ./cmd/crafttool verify (xem mục Build & kiểm chứng trong README gốc).
