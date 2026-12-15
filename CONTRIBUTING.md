# Contributing

Repo nguồn canonical cho wrapper + asar patches của Craftland Studio.
Mọi sửa đổi làm tại repo này; bản cài live trên máy chỉ thay đổi qua
`go run ./cmd/crafttool publish` sau khi qua cổng kiểm chứng.

## Tổ chức mã nguồn

Xem [sơ đồ thư mục](README.md#cấu-trúc-repo). Repo dùng một Go module `craftland`.

- Giữ `cmd/crafttool/main.go` làm điểm chạy. Khi thêm lệnh, đăng ký tên, mô tả và hàm xử lý trong `internal/cli/cli.go`. Đặt phần đọc cờ trong file theo nhóm lệnh và logic nghiệp vụ trong package tương ứng ở `internal/`.
- `internal/cli/verify.go` điều phối các bước kiểm tra. Phần ASAR và độ phủ test nằm trong `verify_asar.go` và `verify_coverage.go`.
- Đặt mã chạy trong Studio và test Node cạnh module trong `asar-loader/` hoặc `asar-patches/`. Đặt thử nghiệm Python trong `lab/`.

## Build & kiểm chứng

Các script tự dò thư mục Studio qua `$CRAFTLAND_STUDIO_DIR`
(mặc định `%LOCALAPPDATA%\Programs\Craftland Studio`) và stock asar qua
`$CRAFTLAND_STOCK_ASAR` — không hardcode đường dẫn máy cá nhân.

```powershell
go run ./cmd/crafttool verify            # toàn bộ cổng (cần stock app.asar)
go run ./cmd/crafttool verify --skip-asar  # không cần stock (Go + node tests)
go run ./cmd/crafttool build               # build 3 artifact + releases/<version>.json
```

Từng phần: `go vet ./... && go test ./internal/wrapper`;
`go test ./cmd/fakefc/ -run TestFakeScenarios -v`; `node asar-loader/tools/test_loader_proto.js`.

## Quy ước thay đổi

- **Frozen contracts của wrapper không đổi nếu không qua cổng riêng:**
  verdict strings (`internal/wrapper/verdict.go`), lý do `hit:*`, đầu vào của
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
- Không sửa manifest trong `releases/` bằng tay — chúng do `go run ./cmd/crafttool build --mode serve` sinh.
- Tài liệu: cập nhật README của module + `docs/FEATURE-MAP.md` khi đổi
  hành vi; measurement mới ghi file riêng (mẫu tại `docs/README.md`).

## Phát hành

1. Qua toàn bộ `go run ./cmd/crafttool verify` xanh từ repo sạch.
2. Qua cổng live-trial trong `docs/V2-LIVE-TRIAL.md` (phần này cần editor thật).
3. Tăng `VERSION`, ghi `CHANGELOG.md`, chạy `go run ./cmd/crafttool build --mode serve`, kiểm tra lại
   SHA trong `releases/v<version>.json`, tag `v<version>`, push.
4. Cài live bằng `go run ./cmd/crafttool publish --execute` (dry-run mặc định; luôn park
   bản cũ trước khi chép đè).
