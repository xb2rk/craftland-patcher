# Audit ranh giới và cấu trúc codebase — 2026-12-15

Phạm vi: toàn bộ repo `craftland-patcher` (Go code + dữ liệu spec/loader
đi kèm). Phương pháp: đếm thực tế bằng script trên cây làm việc tại
commit `a277c42` trở đi, đọc đồ thị import, và rà helper trùng lặp bằng
tên hàm. Không sửa code trong đợt audit này.

## Trả lời ngắn

1. **Test live ngay bây giờ** trước mọi refactor tiếp theo: bản hiện tại
   đã qua corpus compiler thật và `crafttool verify`, nhưng độ ổn định
   và tốc độ "cảm nhận" chỉ Studio thật mới trả lời được. Checklist ở
   mục 6.
2. **Refactor/restructure chạy sau cổng live đó**, theo thứ tự rủi ro
   tăng dần ở mục 5 (R1 helper trùng → R2 seam wire → R3 generation →
   R4 merge engine). Không refactor song song với đợt soak để bằng
   chứng không nhiễu.

## 1. Bản đồ hiện trạng

Tổng: 120 file code nghiệp vụ (27.095 LOC), 105 file test (14.808 LOC,
35% tổng). Không có TODO/FIXME nào trong `internal/` + `cmd/`.

| Package | File | LOC | Test file/LOC | Ghi chú |
|---|---|---|---|---|
| `internal/wrapper` | 62 | 13.234 | 64 / 10.309 | 49% toàn bộ code; xem F1 |
| `internal/cli` | 19 | 2.654 | 7 / 409 | Điều phối lệnh; import 14 package |
| `internal/specs` | 6 | 2.080 | 8 / 811 | API exported lớn nhất (55) nhưng cohesive |
| `internal/loader` | 5 | 1.341 | 4 / 411 | Bootstrap + verify candidate |
| `cmd/fakefc` | 4 | 1.329 | 2 / 865 | Fake compiler cho test |
| `internal/accept` | 3 | 1.196 | 2 / 223 | Phân tích log/package sau chạy thật |
| `internal/analyze` | 3 | 896 | 1 / 118 | Báo cáo parity/build-log |
| `internal/asar` | 1 | 548 | 2 / 251 | Codec app.asar (đã đóng băng tốt) |
| `internal/gen` | 3 | 493 | 3 / 202 | Parser declaration dùng chung |
| `internal/compwire` | 1 | 370 | **0 / 0** | Xem F4 |
| `internal/store` | 1 | 298 | 1 / 81 | Archive seam (đã tách ở đợt trước) |
| 11 package lá một file | 1 mỗi | 29–417 mỗi | có test riêng | Xem F2 |

Đồ thị phụ thuộc nội bộ (rút gọn): `cli` đứng trên cùng, import gần như
mọi package nghiệp vụ; `loader` phụ thuộc `asar` + `specs`; `specs` chỉ
phụ thuộc `asar`; `wrapper` chỉ phụ thuộc các lá đã tách (`compwire`,
`gen`, `runtimecfg`, `scunion`, `store`) — hướng phụ thuộc sạch, không
vòng, không package nghiệp vụ nào import `wrapper` ngoại trừ `fcwrap`.
Điểm nghẽn không nằm ở chiều phụ thuộc mà ở **khối lượng** trong hai
package `wrapper` và `cli`.

## 2. Phát hiện chính

### F1 — `internal/wrapper` là monolith 62 file (~49% LOC)

Toàn bộ file nghiệp vụ của wrapper dùng chung một package nên mọi hàm
nội bộ đều nhìn thấy nhau; ranh giới thật nằm trong tên file chứ không
trong compiler. Các cụm tự nhiên (đo theo tên + kích thước):

| Cụm | File chính | LOC xấp xỉ |
|---|---|---|
| Entry/serve/stage | `entry.go`, `stage.go`, `stage_parse.go`, `serve.go`, `stubserve.go`, `runner.go`, `gates.go`, `gate_*.go`, `lock.go`, `adaptive.go`, `retry.go`, `observe.go`, `planner.go` | ~3.400 |
| Merge engine | `mergeiso*.go` (8 file), `paralleliso*.go` (4), `graphpair*.go` (3), `remap_plan.go`, `refindex.go`, `graphonly.go`, `merge.go`, `merge_publish.go` | ~3.600 |
| Canon/transform | `canon.go`, `graphpair_transform.go` (nằm trong cụm trên về mặt file) | ~800 |
| Generation/registry | `generation.go`, `generation_validate.go`, `registry.go`, `builtin_types.go` (generated), `builtin_calls.go`, `fingerprint*.go`, `fpindex.go`, `symbolparts.go`, `genmaps.go`, `partialprops.go` | ~2.800 |
| Manifest | `manifestphase.go`, `manifest.go`, `partialprops.go` | ~980 |
| Wire/schema | `schemas.go`, `wire.go`, `msgaccess.go`, `graphwalk.go` | ~380 |
| Snapshot/store shim | `store.go`, `compact.go` (đã là shim sang `internal/store`) | ~420 |
| Discovery/config | `discover.go`, `config.go`, `profile_*.go`, `verdict.go`, `coordination.go` | ~700 |

Hệ quả thực tế: khó biết seam nào đóng băng, khó review một cụm mà
không đọc cả package, và các đợt refactor vừa qua (threading context,
walker unification) phải đi xuyên 62 file. Mặt tích cực: exported
surface chỉ 24 symbol, và đo thô zero-reference cho thấy **không có
hàm chết** trong wrapper — vấn đề là tổ chức, không phải rác.

### F2 — Phân mảnh ở tầng lá, helper nhỏ trùng lặp khắp nơi

11 package chỉ có đúng 1 file (`pathutil` 29 LOC/1 exported là cực
đoạn), trong khi các helper vi mô bị chép lại nhiều nơi:

- `writeBytes` ở 6 package; `writeFile` ở 3; `fileExists` ở 4.
- `copyPreserve` ở fixture/publish/spawn; `shaHex` ở install/ops/publish.
- `firstLine`, `sortedKeys`, `pyRepr`/`pyReprList` lặp ở cli/ops/audit/specs/analyze.

`internal/pathutil` hiện tại quá nhỏ so với vai trò đáng lẽ có: nó nên
là nhà của các helper filesystem/hash/text dùng chung thay vì mỗi
package tự nuôi một bản.

### F3 — Seam wire chưa đóng hẳn: codec và hằng số nằm hai nhà

- `internal/compwire` giữ `Schemas` + Msg codec, nhưng các hằng số
  field (`schemas.go` trong wrapper, gắn kèm ghi chú "byte-identical
  to v1") vẫn ở wrapper; hai phía phải đổi cùng nhau khi compiler đổi
  số field, và chỉ `TestReplayCompilerSchema` giữ chúng khớp nhau.
- `readVarint`/`appendVarint` được cài lại trong `accept`/`audit`
  thay vì dùng compwire.
- `skipStringAt` tồn tại cả trong `internal/gen` lẫn `wrapper`:
  migration sang parser dùng chung ở đợt trước để lại một bản sao
  chưa dọn.

### F4 — `internal/compwire` không có test riêng

Package chứa bảng giao thức nhạy cảm nhất repo (370 LOC) có 0 file
test; độ phủ hoàn toàn gián tiếp qua wrapper tests. Nên có codec
round-trip + schema-shape test trực tiếp trước khi coi seam này đóng
băng.

### F5 — `internal/cli` ôm cả build orchestration lẫn verification

`cli` import 14 package nội bộ; `build.go` chứa đồng thời staging,
candidate build nội bộ và các cổng aux, trong khi `verify_asar.go`
tự lặp logic staging cho bản trial. Đây là tầng điều phối nên ôm
nhiều phụ thuộc là tự nhiên, nhưng hai bản staging song song là điểm
trùng lặp thật. Tỉ lệ test LOC thấp nhất repo (409/2.654) — bù lại
bằng `crafttool verify` toàn tuyến, song đường production này vẫn
đáng giá một test khung trực tiếp hơn cho `stageCombinedSpecs`.

### F6 — Bề mặt legacy/generated cần mốc dọn rõ ràng

- `builtin_types.go` là file generated (có header + lệnh regen) nằm
  trong package — chấp nhận được, nhưng cần giữ kỷ luật không sửa tay.
- `schemas.go` khóa chặt với "v1" ngoài repo (ghi chú trong file);
  khi v1 ngừng tồn tại, ghi chú và cách tổ chức constants cần được
  viết lại quanh compwire.
- Đường legacy snapshot (thư mục full-key trước compact, Meta v3)
  vẫn được đọc để tương thích ngược; đã có Meta v4 cho paired merge.
  Cần một mốc xóa cụ thể sau khi soak live xác nhận không còn snapshot
  cũ nào được phục vụ, thay vì giữ vô thời hạn.

### F7 — Điểm lành mạnh (giữ nguyên)

- 0 TODO/FIXME; 0 hàm zero-reference trong wrapper (đo thô toàn repo).
- Thứ bậc phụ thuộc sạch: các lá đã tách (`store`, `compwire`, `gen`,
  `specs`→`asar`) được wrapper/cli dùng đúng một chiều.
- Test LOC chiếm 35% tổng LOC; corpus compiler thật bao phủ các đường
  nóng (serve/merge/HIT, paired bind, walker, G4).
- `internal/accept`/`analyze` tách khỏi đường nóng — đúng biên.

## 3. Ranh giới dữ liệu (nửa còn lại của hệ thống)

Go packages chỉ là một nửa: `asar-patches/specs` (+ `trials/`,
`superseded/`), `asar-loader` (snippets/modules/tools), `releases/`
(pins), và harness JS trong `asar-patches/tests/harnesses`. Các ranh
giới này hiện lành mạnh (spec có active selection + deny-list + aux
files; loader có manifest/DISABLE/sync). Điểm cần lưu ý khi
restructure: mọi thay đổi tên/địa chỉ spec phải qua resolver
`chunk:`/`name:` và staging, không hardcode tên file băm ở tầng Go
mới — quy tắc này đã được các cổng B1/B7/strict-dupes bảo vệ.

## 4. Đề xuất restructure (strangler, cổng kiểm chứng từng bước)

Nguyên tắc: mỗi bước chỉ di chuyển/đóng seam, không đổi hành vi; cổng
bắt buộc sau mỗi bước là `go test ./internal/wrapper/` (và package
liên quan) + corpus PVZ/DigAPet khi chạm đường nóng + `crafttool
verify` trước khi commit bước đóng.

| Bước | Nội dung | Rủi ro | Cổng |
|---|---|---|---|
| R1 | Gom helper vi mô về `pathutil` (ghi/đọc file, tồn tại, SHA, cắt dòng đầu, sắp khóa); varint dùng chung từ `compwire` cho accept/audit; xoá `skipStringAt` bản trùng trong wrapper | Thấp | Unit các package liên quan + verify |
| R2 | Đóng seam wire: chuyển hằng số field + msg accessors về `compwire` (hoặc generated cùng chỗ với `Schemas`), thêm test codec trực tiếp cho compwire, dọn "v1" khỏi ghi chú `schemas.go` | Trung bình | `TestReplayCompilerSchema` + corpus |
| R3 | Tách cụm generation (`generation*`, `registry`, `fingerprint*`, `genmaps`, `partialprops`, `builtin_*`) thành `internal/generation` — seam đã được chứng minh bằng đợt threading `generationContext` tường minh | Trung bình | Wrapper suite + corpus PVZ |
| R4 | Tách merge engine (`mergeiso*`, `paralleliso*`, `graphpair*`, `remap_plan`, `refindex`, `canon` đi cùng transform) thành `internal/merge` — khối lớn nhất, làm cuối | Cao | Corpus PVZ + DigAPet + verify |
| R5 | Sau soak live ổn định: chốt mốc xoá đường đọc legacy (snapshot full-key, Meta v3 merge đã bị loại từ v4) khi không còn snapshot cũ trong cache thật | Thấp (sau soak) | Log live + suite |

Kết quả kỳ vọng: wrapper core còn lại đúng phần entry/serve/stage +
discovery/config (~3.5k LOC) — phần thực sự là "ứng dụng" thay vì thư
viện; tổng số file package giảm nhờ gom lá vi mô vào `pathutil` mở
rộng thay vì thêm package mới. Không đề xuất: gộp ba `cmd/` entrypoint,
tách `specs` (đã cohesive), động vào các seam đã đóng băng (`store`,
`gen`, phần `compwire` đã chạy ổn) ngoài việc bổ sung test.

## 5. Thứ tự thực thi so với các cổng live

1. **Bạn test live bản hiện tại** (mục 6) — chốt ổn định/tốc độ/faithful
   của paired model + planner + R1 anchors.
2. R1 + R2 (rủi ro thấp/trung bình) — chạy ngay sau cổng live.
3. R3/R4 chỉ khi soak live xanh; mỗi bước một commit riêng kèm corpus.
4. R5 gắn với mốc xoá legacy theo dữ liệu live thực tế.

## 6. Checklist test live cho người dùng

Chuẩn bị: cài bản mới nhất (`crafttool build --mode serve` đã chạy sẵn
ở đợt R1 anchors; binary ở `out/bin/fccompile_wrapper.exe`), chạy
`go run ./cmd/crafttool install --execute` (hoặc đường publish quen
thuộc), mở Craftland Studio với project PVZ.

Quan sát và ghi lại:

1. Compile lần 1 trong PVZ (kỳ vọng: snapshot merge v3 cũ bị loại →
   một lượt full compile tạo baseline v4; các lượt sau đi merge/HIT).
2. Sửa một file `.fcg` nhỏ rồi compile lại. Mở
   `%LOCALAPPDATA%\Craftland Studio\..\craftland-fccompile-cache\shadow-v2.jsonl`
   (đường dẫn cache thực tế trên máy) và tìm dòng mới nhất: có
   `plannerRoute`/`plannerReason`/`plannerLate` hay không, verdict là
   gì, `serveMs`/`hashMs` bao nhiêu — so với các dòng cũ trước đợt này
   để thấy tốc độ (đặc biệt lượt HIT không spawn compiler).
3. Ba cửa sổ editor/gameview/index: log FE có dòng `[patchmod] ... ready`
   cho renderer; riêng gameview không còn warn
   `Send UpdateResourceByData to Unity`. Kill-switch: tạo file
   `LocalData\Utilities\_patchmods\DISABLE` → khởi động lại Studio →
   hành vi stock + đúng một dòng log stock-behavior; xoá file để bật lại.
4. Chạy game một lượt (Run) để xác nhận gameplay không đổi (đây là
   cổng smoke thủ công, không có test tự động thay được).
5. Gửi lại các dòng log shadow-v2 mới + đoạn log FE có `[patchmod]`
   để đối chiếu với dự đoán planner (mô phỏng đã khớp 6/6 lượt;
   live là bằng chứng thật đầu tiên).

Sau khi có dữ liệu này, roadmap R1→R5 ở mục 4 bắt đầu.