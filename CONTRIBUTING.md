# Contributing

Repo nguồn canonical cho wrapper + asar patches của Craftland Studio.
Mọi sửa đổi làm tại repo này; bản cài live trên máy chỉ thay đổi qua
`go run ./cmd/crafttool publish` sau khi qua cổng kiểm chứng.

## Layout

- `wrapper/` — fccompile wrapper v2 (Go, module `fcwrap2`). Đường chính.
- `fake-compiler/` — compiler giả lập để test không cần editor/compiler thật.
- `asar-loader/` — bootstrap loader của asar v2 + các module ngoài (`_patchmods`).
- `asar-patches/` — patch-spec JSON + builder cho `app.asar` (đường specs).
- `tools/` — báo cáo parity, kiểm chứng GIF/HUD.
- `scripts/` — `build_all.py`, `verify_all.py`, `publish_live.py`.
- Nguồn v1 giữ tại git tag `v1.0.22` (không còn trong HEAD); chỉ dùng khi rollback.
- `docs/` — mục lục tại `docs/README.md`; lịch sử đóng băng ở `docs/history/`.

## Build & kiểm chứng

Các script tự dò thư mục Studio qua `$CRAFTLAND_STUDIO_DIR`
(mặc định `%LOCALAPPDATA%\Programs\Craftland Studio`) và stock asar qua
`$CRAFTLAND_STOCK_ASAR` — không hardcode đường dẫn máy cá nhân.

```powershell
go run ./cmd/crafttool verify            # toàn bộ cổng (cần stock app.asar)
go run ./cmd/crafttool verify --skip-asar  # không cần stock (Go + node tests)
go run ./cmd/crafttool verify --legacy     # thêm test v1 đóng băng
go run ./cmd/crafttool build               # build 3 artifact + releases/<version>.json
```

Từng phần: `cd wrapper && go vet ./... && go test ./...`;
`go test ./cmd/fakefc/ -run TestFakeScenarios -v`; `node asar-loader/tools/test_loader_proto.js`.

## Quy ước thay đổi

- **Frozen contracts của wrapper không đổi nếu không qua cổng riêng:**
  verdict strings (`wrapper/verdict.go`), lý do `hit:*`, đầu vào của
  `computeKey`, layout snapshot trên đĩa, tên trường `shadow-log.jsonl`.
  Đổi chúng là đổi keyspace/hợp đồng log — phải có đo lường shadow trước/sau
  (xem `wrapper/README.md` mục Parity).
- **Refactor behavior-preserving** tách riêng commit với thay đổi hành vi;
  mỗi commit refactor phải giữ test xanh (Go + fake scenarios + node tests).
- **Gate/func mới bắt buộc kèm test**: thêm gate = thêm dòng trong bảng
  `hitGateDefs` + test row; thêm loader module = test trong
  `asar-loader/tools/`; thêm scenario fake-compiler = một hàm `scen_*` + đăng ký.
- Không commit binary (`.exe`/`.asar`), output dựng sẵn, hay dữ liệu trích
  từ stock (đều đã gitignore, tái tạo được bằng builder).
- Không sửa manifest trong `releases/` bằng tay — chúng do `build_all.py` sinh.
- Tài liệu: cập nhật README của module + `docs/FEATURE-MAP.md` khi đổi
  hành vi; measurement mới ghi file riêng (mẫu tại `docs/README.md`).

## Phát hành

1. Qua toàn bộ `verify_all.py` xanh từ repo sạch.
2. Qua cổng live-trial trong `docs/V2-LIVE-TRIAL.md` (phần này cần editor thật).
3. Tăng `VERSION`, ghi `CHANGELOG.md`, chạy `build_all.py`, kiểm tra lại
   SHA trong `releases/v<version>.json`, tag `v<version>`, push.
4. Cài live bằng `publish_live.py --execute` (dry-run mặc định; luôn park
   bản cũ trước khi chép đè).
