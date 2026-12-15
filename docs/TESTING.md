# Kiểm thử & chất lượng code — bản đồ và cách chạy

Một lệnh duy nhất bao phủ mọi thứ không cần stock app.asar:

```powershell
go run ./cmd/crafttool verify --skip-asar
go run ./cmd/crafttool verify            # thêm các bước cần stock (asar build/verify, harness)
```

## Kiểm tra wrapper với project thật

Chạy `npm ci` để bật bước kiểm tra kiểu JavaScript trong `verify`. Các test Go
dùng compiler giả dựng binary trong thư mục tạm riêng. Với compiler thật,
chạy thêm các test sau trong một cửa sổ PowerShell riêng. Đặt `$pvz` và
`$dig` là đường dẫn gốc của mỗi project. Đợi Studio build xong để snapshot
PVZ không thay đổi trong lúc đọc.

```powershell
$env:FC_TEST_COMPILER = Join-Path $env:LOCALAPPDATA 'Programs/Craftland Studio/resources/LocalData/Utilities/UGCLanguage/release/fccompile_external.real.exe'
$env:FC_TEST_PROJECT = $pvz
$env:FC_TEST_FULL = Join-Path $pvz 'Temp/UGCLanguage/compiled'
$env:FC_GRAPH_PROJECT = $dig
$env:FC_GRAPH_ROOT = Join-Path $dig 'Temp/UGCLanguage'
go test ./internal/wrapper -count=1 -v -run '^Test(PVZCleanReplication|ReplicationProofPVZ|GraphOnlySnapshot|CleanGraphOnlySnapshot)$'
```

TestPVZCleanReplication dùng full compile riêng cho cả baseline và proof.
TestReplicationProofPVZ kiểm tra độc lập thư mục FC_TEST_FULL. Nếu Studio
đang ghi hoặc kết quả cũ thiếu property, bước này có thể thất bại dù bản
sao sạch đạt. Giữ lại lỗi để điều tra và tránh dùng snapshot đó làm cache.

- PVZ dùng bảng tên từ assembly. So sánh tham chiếu thuộc tính sau thay đổi
  chỉ thêm comment vào `CustomConfig.fcc` với full compile. Inventory có cả lượt thêm comment và lượt sửa logic chỉ số slot trên bản sao. Lượt sửa logic được đối chiếu với một full compile riêng sau khi sửa. Test proof kiểm tra
  dùng lại kết quả xác thực từng graph khi dữ liệu không đổi.
- DigAPet chỉ có graph. Dùng `FC_GRAPH_ROOT` để kiểm tra snapshot hiện có và
  `FC_GRAPH_PROJECT` để compile sạch trong thư mục tạm. Không gán snapshot này
  cho `FC_TEST_FULL` vì thiếu bảng tên. Test kiểm tra binding số, khôi phục
  cache, đổi registration ID và từ chối snapshot hỏng.

## Bản đồ test theo tầng

| Tầng                         | Lệnh / file                                                                                           | Phủ cái gì                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ---------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Wrapper unit (in-process)    | `go test ./internal/wrapper/` (từ gốc repo)                                                           | discover args; fingerprint + fpindex (hit/miss/corrupt); gates thứ tự + lý do; regtoken restore; lock timeout/stale/heartbeat; store round-trip + scoped prune; serve HIT + remap; wire round-trip + **fuzz seeds** (`FuzzWireRoundTrip`); canon cross-generation (kể cả ghim hành vi logic-type không tên); stage parsers thuần; graphpair collect/transform; exec runner thật qua helper-process; manifest helpers; shadow/serve tích hợp |
| Wrapper staging (subprocess) | Các `*_staging_test.go` trong `internal/wrapper/`                                                     | Chạy **binary wrapper thật** cạnh fake-compiler: baseline-store → no-change HIT → logic-edit PASS → interface-edit fallback; parallel-iso (chỉ với fake — xem lưu ý dưới); restore drift ID với 0 invocation compiler ở lượt HIT                                                                                                                                                                                                            |
| Fake-compiler scenarios      | `go test ./cmd/fakefc/ -run TestFakeScenarios -v`                                                     | 12 kịch bản độc lập với wrapper: plain/twice-identical, suffix, stream-error, missing-symbol, fail/preview/symbol modes, delegate, slow, ID drift (2 seed + fresh), `sc_poison` (sentinel StringCollection)                                                                                                                                                                                                                                 |
| Asar specs                   | `go run ./cmd/crafttool asar validate` + build trong verify                                           | Mọi spec JSON hợp lệ; builder khẳng định anchor đúng số lần; rebuild so SHA với manifest (drift chỉ thông tin)                                                                                                                                                                                                                                                                                                                              |
| Asar JS harnesses            | `asar/tests/harnesses/*.js` + COW test                                                                | Hành vi các spec đã vá chạy trong Node (atlas guards, startup-cache, audio gate…)                                                                                                                                                                                                                                                                                                                                                           |
| Loader (node)                | `asar/tests/loader/test_loader_proto.js` (40 ca) + `asar/tests/loader/test_compile_dedupe.js` (S1–S9) | Snippet bootstrap, DISABLE, cách ly module ném lỗi, fail-safe manifest hỏng/thiếu, stockPackage ghi-nhận-không-cổng, warn-off (kể cả dạng `"WARNING:"` của FE), dedupe coalesce/memo/regen                                                                                                                                                                                                                                                  |
| Loader candidate             | `go run ./cmd/crafttool loader verify` (trong verify khi không --skip-asar)                           | Leaf-diff đúng 2 leaf, snippet nguyên văn, anchor-only proof, markers module-ngoài vắng mặt, `node --check` từ candidate                                                                                                                                                                                                                                                                                                                    |
| Python format/lint           | `ruff format --check .` + `ruff check .` (bước trong `crafttool verify`; thiếu ruff thì SKIP)         | Toàn bộ Python còn lại (`lab/`) theo `pyproject.toml`                                                                                                                                                                                                                                                                                                                                                                                       |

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

## Sinh fixture project sạch (không giữ bản sao project nặng trong repo)

Cơ chế sinh fixture nằm trong Go (`internal/fixture`, lệnh `crafttool fixture`);
repo không giữ một bản sao project nặng hàng trăm MB chỉ để test wrapper/loader.

`crafttool fixture` chỉ sao chép `Assets/`, `Libraries/` và `fcconfig.json` từ
một template project (`--template`) sang `--target`, bỏ qua `Cache/`, `Temp/`,
`.git/`, `graphify-out/`, `tools/` và `.codex/` ở mọi cấp, rồi tạo cấu trúc
runtime trống `Temp/UGCLanguage/{editorGen,compiled}`. Mặc định chỉ in kế
hoạch (dry-run); thêm `--execute` mới chép thật:

```powershell
go run ./cmd/crafttool fixture --template <clean-template> --target <fixture-dir>
go run ./cmd/crafttool fixture --template <clean-template> --target <fixture-dir> --execute
```

Cách dùng điển hình: tạo fixture mới từ project mẫu sạch của bạn trước mỗi đợt
đo A/B, rồi trỏ các cổng headless (`crafttool spawn`) vào fixture đó thay vì
project đang mở trong editor. Spawn dựng bản sao staging riêng từ project được
trỏ tới, không đụng project thật/live (xem mục dưới).

Phân biệt fixture với replay corpus/project thật: fixture là bản sao sạch sinh
mới từ template, sinh lại được trước mỗi đợt đo và không phải dữ liệu đối
chứng. Các corpus PVZ/DigAPet ở mục «Kiểm tra wrapper với project thật» phía
trên là snapshot/output compiler thật dùng làm mốc đối chiếu — fixture không
thay thế các snapshot đó, và snapshot graph-only thiếu bảng tên không được gán
cho `FC_TEST_FULL` hay dùng làm cache.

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

- **Go:** `gofmt -w cmd internal` ở gốc repo (một module duy nhất). Cổng
  `crafttool verify` có bước `gofmt -l cmd internal`: checkout tuân thủ
  `.gitattributes` (`*.go text eol=lf`) nên danh sách rỗng là chuẩn; nếu
  một file local bị CRLF hoá bởi editor ngoài, `gofmt -l` có thể báo giả —
  chạy `gofmt -w` lại file đó thay vì tắt cổng.
- **Python (chỉ còn `lab/`):** `ruff format` + `ruff check` (cấu hình ở
  `pyproject.toml`, tập luật E/F/I) trên `lab/`; cổng nằm trong
  `crafttool verify` (bỏ qua khi máy không cài ruff).
- **JS/JSON:** `npx prettier --write` theo `.prettierrc.json` ở gốc
  (snippet stock trong harness được giữ nguyên nội dung, chỉ format phần
  logic tự viết); style 2-space theo `.editorconfig`, không minify, mỗi
  file một trách nhiệm + header mô tả hợp đồng.
- **Spec JSON** luôn phải qua `go run ./cmd/crafttool asar validate`
  (kể cả `--specs-dir` cho specs/trials khi sửa nhóm trial).
- **FC (`.fcg/.fcc` trong project host):** formatter thuộc fc-format
  (repo/project ngoài `craftland-patcher`); xem `docs/LINTING.md` ở đó
  và registry luật `registry/lint-rules.json` dùng chung với project-check.
- **Cổng tổng:** `go run ./cmd/crafttool verify` (xem mục Build & kiểm chứng trong README gốc).
