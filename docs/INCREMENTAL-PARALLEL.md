# Kiểm chứng incremental và parallel

## Quy tắc an toàn

Hai lời gọi khác tên ở cùng vị trí tham số không được dùng để ghép ID.
Test Inventory đổi slotIndex thành slotIndex + 1 trên bản sao và so sánh
graph với full compile. Trước khi sửa, một cặp sai khiến cả 18 lời gọi
Invoke Arithmetic nhận ID 95 thay vì 1061 dù kiểm tra replication đạt.

`PartialPropItems` có thể trỏ đến component built-in được mở rộng trong
`EditorGenLib.fcc`. Bảng tên trong assembly không chứa đủ các mục này.
`internal/wrapper/partialprops.go` đọc hai bản EditorGenSymbol đã stage.
Chỉ chấp nhận cùng component, tên trường và ID duy nhất ở hai generation,
khi danh sách property của owner không đổi và không xung đột với bản đồ ID.
Nếu thiếu bằng chứng, wrapper quay về full compile. Không suy diễn theo
tên trường đơn lẻ. Trong PVZ, UIWidgetButton.Arg0 và Collider.Arg0 lần
lượt có owner/ID 41/100006 và 165/100009.

DigAPet chỉ có graph. Snapshot cho phép HIT sau khi xác thực binding số,
registration ID và graph seal. Vẫn cấm merge từ snapshot graph-only.
Giữ nguyên cache key và schema trên đĩa.

## Cấu hình

Mặc định chạy tuần tự. Từ thư mục gốc trên Windows, có thể chạy

```powershell
go run ./cmd/crafttool config show
go run ./cmd/crafttool config set workers 2
go run ./cmd/crafttool config set parallel true
go run ./cmd/crafttool config set parallel false
```

Các lệnh set ghi vào `%APPDATA%/craftland-patcher/runtime.json`. Chỉ wrapper
có hỗ trợ tính năng này mới đọc cấu hình. Xóa file để dùng mặc định binary.
Nếu file hỏng, wrapper dùng tuần tự. Giới hạn 1–4 worker, tối đa bằng số CPU
và số nhóm graph. Một worker tắt chế độ song song.

- `spawn --project <dir> --parallel --workers 2` chỉ áp dụng cho một lần chạy.
  Dùng `--parallel=false` cho lượt đối chứng. Ưu tiên cờ spawn, tiếp đến
  `FCC_V2_PARALLEL_ISO` (1 hoặc 0) và `FCC_V2_PARALLEL_WORKERS`, sau đó
  cấu hình người dùng và cuối cùng mặc định lúc build.
- `build --mode serve --parallel --workers 2` đổi mặc định trong binary và
  dùng manifest local để tránh ghi đè pin của phiên bản phát hành.
- `install --parallel --workers 2` vẫn kiểm tra hash binary bản phát hành.
  Chỉ khi có `--execute` và cài thành công mới ghi cấu hình người dùng.
  Không cài binary benchmark bằng installer đã pin hash khác.

Không nên bật mặc định. Cần ít nhất hai nhóm thay đổi độc lập. Các điều kiện
từ chối, kiểm tra canonical và fallback tuần tự vẫn giữ nguyên.

## Đo trên PVZ ngày 15/12/2026

```powershell
$env:FC_BENCH_PROJECT = $pvz
$env:FC_TEST_COMPILER = Join-Path $env:LOCALAPPDATA 'Programs/Craftland Studio/resources/LocalData/Utilities/UGCLanguage/release/fccompile_external.real.exe'
go test ./internal/wrapper -run '^TestProjectParallelAB$' -count=1 -v
```

Test thêm comment vào Client_PopupService và Server_UIInventory trong bản
sao. Mỗi lượt xuất phát từ cùng một snapshot full compile. Đo thời gian
`tryMergeServe` với thứ tự A B B A A B, không tính lúc tạo snapshot và
kiểm chứng sau merge. Ba mẫu mỗi chế độ trên cùng máy.

| Chế độ           |  Lượt 1 |  Lượt 2 |  Lượt 3 | Trung vị |
| ---------------- | ------: | ------: | ------: | -------: |
| Tuần tự          | 3,010 s | 2,750 s | 3,547 s |  3,010 s |
| 2 worker, 2 nhóm | 7,520 s | 8,999 s | 9,467 s |  8,999 s |

Cả sáu lượt PASS. Manifest và graph khớp sau chuẩn hóa. Kiểm tra replication
không thấy lệch. Byte thô có khác biệt ở trường Variables (field 3) của
Inventory, quan sát thấy thứ tự biến thay đổi cả giữa các lần tuần tự.
Không dùng kết quả này để dự đoán thời gian build tổng, Publish hoặc tốc độ
trên máy khác. Xem thêm [test project thật](TESTING.md).

## RC.2 — PVZ và lệnh validation

Trên PVZ, compiler gốc 1.13.1 có -g tạo 282 graph, 9 assembly và
ScriptManifest.json trong 42,37 s. Lượt không có -g ghi 291 file
trong 39,51 s và không tạo manifest. Ghép output thứ hai với manifest
cũ tái hiện lỗi undefined custom property. Hai lượt riêng chưa đủ để
đo chi phí riêng của -g.

Trong serve mode, fccompile_external.exe tách lệnh chỉ có -i, -agent
và tùy chọn -session sang thư mục tạm rồi dọn khi kết thúc. Release,
-c, -g, -o tường minh và cờ khác giữ nguyên. Với compiler gốc hoặc
lệnh ngoài wrapper, **luôn chỉ định -o riêng** khi kiểm tra code.
Ví dụ PowerShell tại thư mục project với $compiler là đường dẫn compiler:

    $out = Join-Path $env:TEMP ("fc-validation-" + [guid]::NewGuid())
    & $compiler -i Assets -o $out

Phục hồi cả bộ output từ full compile. TestReplicationProofPVZ nhận
FC_TEST_FULL là thư mục sạch và FC_TEST_BAD là bản lỗi cần bị từ chối.

### Đo lại parallel

Cùng bài test hai graph ở trên, ba lượt mỗi chế độ. Trung vị tuần tự
2,418 s, parallel 6,956 s. Lượt parallel trung vị chạy hai nhóm kể cả
staging mất 4,278 s (compiler 0,9 và 3,5 s chạy chồng nhau), index 8 ms,
merge từng nhóm 1374 ms, union 807 ms, so sánh 20 ms, dọn 391 ms.
Chưa đo riêng tác động của CPU, I/O hay từng component.
