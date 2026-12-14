# Stable v2.0.11 → 2.0.12-trial.1

Nhánh codex/release-guard-runtime dựa trên 4363fe8, lấy lại phần R1.9 và U5
từ bd03f44. Không dùng installer Stable trên nhánh này.

## RG1–RG3

Đối chiếu bundle 1.19.4689915 cho thấy BuildWithDialog dùng type build,
Publish dùng release. Cả hai có thể dùng buildConfig release. Export truyền
cờ tối ưu f && !skipoptimize nên riêng -c không phân loại đủ. Nhánh mới
truyền FCC_BUILD_KIND theo từng spawn qua Export → Compile → CompileInternal
→ CallCompiler. Không chỉnh process.env toàn cục. ExportPackage đi đường build.

- Publish, Build, -c và loại không nhận diện gọi trực tiếp compiler gốc.
  Bỏ qua compile-dedupe, không tra hoặc ghi snapshot, không chạy stub.
- Wrapper đóng dấu trial không có marker sẽ delegate trực tiếp.
- Editor và FERuntime preview dùng thư mục trial-rg dưới cache hiện tại.
  Cold đầu tiên là dự kiến. Không đổi logic asset, atlas hay scene của Stable.
- Shadow-v2 có buildKind và compilerCalls. Số đếm dựa trên tiến trình khởi
  chạy trong một wrapper. Những lời gọi delegate nằm ngoài đường canonical
  có thể không có bản ghi.

## RG4–RG6

Chạy tại repo với đường dẫn project tương ứng sau khi Build/Publish tạo output.

```powershell
python scripts/audit_release.py $project --baseline $previousReleaseCsv
python scripts/audit_release.py $project --zip $matchingPackageZip
```

Script chỉ đọc. Không tự dừng upload. Đối chiếu CSV, hai envelope protobuf,
gzip, tham chiếu package, SHA1 và kích thước theo manifest ZIP. So sánh UUID
với baseline để phát hiện tài nguyên bị loại, kể cả khi xóa có chủ ý.
Không suy ra từng binding material trong game từ việc package tồn tại.
Mẫu PVZ last_release ngày 14/12 có 18 package, 328 texture, 134 material,
25 controller và 168 event clip. So với CSV 09:55:37 UTC không mất cặp
type/UUID. ZIP Prebuild ngày 11/12 chỉ kiểm tra độc lập 78 file.
Không dùng ZIP đó để chứng nhận Release ngày 14/12.

## R1.9 và R1.10

Giữ kiểm tra ID của Stable. Khi số graph phụ thuộc từ 128 và stub lệch
StringCollection, bỏ lượt isolated kế tiếp. Giới hạn retry isolated 5 s
khi bật stub. Bộ chọn ghi chi phí theo project, ba nhóm kích thước closure
và có/không thêm graph. Sau ít nhất hai mẫu, nếu đều thất bại hoặc chi phí
merge trung bình có trọng số cộng chi phí fallback ước lượng vượt full,
ưu tiên full trong 10 phút. Chỉ chọn bỏ qua thử nghiệm. Không nới validator.
FCC_ADAPTIVE=0 tắt phần học lịch sử. Thử lại chỉnh sửa logic, literal,
declaration và kiểm tra compilerCalls trước khi kết luận mức cải thiện.

## U5–U7 và khảo sát P2

GameApp.wasm 6a479eef… có 21 điểm đo. Bảng symbol có
UGCUserAPI_UGCAPICreateCustomHudClient/V2 51204/51205,
UGCHudPrefabMgr_CreateCustomHudWithLogicEntityData 51043,
CreateCustomHudWithLogicEntityDataByAssetID 51115, tạo widget 51072,
BindWidget 94967/95498 và UIPanel_FillAllDrawCalls 284940.
Các điểm đo có thể lồng nhau. Không cộng thời gian inclusive.
GameView đo tác vụ phía client. Không suy ra chi phí CPU server từ các chỉ số này.

Build bằng node asar-patches/tools/profile_game_wasm.js và
node asar-patches/tools/profile_editor_wasm.js. Trial output riêng trong
asar-patches/out-spec2 gồm app.rg-u7.asar, fccompile_external.rg.exe,
EditorApp.fc-u5.wasm và GameApp.fc-u7.wasm. Khi triển khai thử phải đồng bộ
cả module compile-dedupe. Chỉ dùng sidecar kề WASM gốc theo đúng hash.
GameView mặc định dùng WASM gốc. FCC_GAME_PROFILE=1 bật ghi mẫu 180 giây
từ khởi tạo vào %TEMP%/fc-game-ui.jsonl. Dữ liệu gồm frame gap, số lần gọi
và ms theo nhóm. Profiler có overhead, cần chạy đối chứng khi tắt.

```powershell
python scripts/report_game_ui.py --assets "$project/Assets" --limit 40
python scripts/report_game_ui.py --log "$env:TEMP/fc-game-ui.jsonl"
```

PlantDetailUI 141 node, LevelModal 14. InventoryUI 93 node. Chưa thay đổi
source gameplay, preload hoặc pool khi chưa có mẫu runtime. DigAPet vẫn
exact-only. Hai mẫu khác phiên bản đồng nhất trên 31 đường dẫn chung có
PartialPropItems ở cả hai, chưa chứng minh mapping khi compile một phần.

## Trước khi phát hành

Kiểm tra preview cold/warm và chỉnh code trên hai project. Thử Build
và Publish có/không skipoptimize, xác nhận release-direct và một lần gọi.
So sánh Release với bản chuẩn cùng source, mở game xem texture, animation
và lỗi PropID. Tách lần mở đầu, mở lại và chuyển tab khi đo HUD.
Không có lượt chạy thử trực tiếp trong Studio ở bước phát triển này.
