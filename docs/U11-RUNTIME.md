# U11 · v2.0.12-trial.3

## Dữ liệu nền

PVZ UI-sync, Studio, schema 73. PID 55284 frame 95 có khoảng cách giữa hai callback 687,4 ms, bindWidget self 364,74 ms. PID 9536 frame 85 tương ứng 831,7 và 378,63 ms. Mỗi frame có 197 bind, 39 empty, 53 image, 69 label, 3 layout. Ba LeaderboardIngameUI và một HintDirection khớp toàn bộ số này. 33 profile suy từ asset, cần kiểm chứng bằng profileBind. Đây là giả thuyết cho lúc khởi tạo, chưa giải thích mọi lần mở Inventory hoặc Shop.

## REA trên GameApp.wasm

Dùng inspect_hud_wasm.js với bản gốc có SHA256 trong profile_game_wasm.js. Chỉ dùng cạnh gọi trực tiếp để chọn điểm đo. Đường gọi gián tiếp chưa có định danh instance.

- U11.1 đo resume, call, native, delay, awake và instantiate của script.
- U11.2 theo dõi OnSyncData 147223, postAdd 201018, entityCreated 201020 và propertyChanged 201021. dynamicWidget 94980 gọi CreateHudWidget 226708. OnSpriteNameChanged 96548 gọi AsyncSetSprite 123712, có đường trì hoãn 123705 và callback 123703. Số callback không xác định số gói tin.
- U11.3 đo GC, mở rộng bộ nhớ, layout và canvas. heapBytes là dung lượng khi có HEAPU8. Không suy ra byte cấp phát, thời gian GPU hoặc số lần tải texture từ chỉ số này.
- U11.4 ProfileInfoController_BindWidget 95591 gọi BindWidget 94967. Profile refresh 95576 và thay head ID 95347 có thể phát sinh việc riêng. So sánh peak và thời gian inclusive, tránh cộng lặp hàm lồng nhau. Self chỉ trừ hàm con đã gắn bộ đo và sẽ thay đổi khi tăng độ phủ.

## Thử nghiệm

Studio cần ASAR cùng GameApp.fc-u11.wasm đã kiểm hash và FCC_GAME_PROFILE=1. Giữ WASM gốc. Schema 111 trong %TEMP%/fc-game-ui.jsonl ghi số lần, tổng ms, self ms, peak ms, lần vào đầu và thoát cuối theo đồng hồ WASM. Báo cáo chuẩn hóa hai mốc theo lần vào sớm nhất trong mẫu. Cửa sổ chọn lọc 3 frame trước và 4 sau sự kiện UI, kèm frame chậm. Có chi phí khi bật đo.

```powershell
python scripts/stage_ui_probe.py $project "$env:TEMP/u11-control" --board-gap-ms 0
python scripts/stage_ui_probe.py $project "$env:TEMP/u11-spread" --board-gap-ms 250
python scripts/report_u11.py "$env:TEMP/fc-game-ui.jsonl" "$project/Assets"
```

Chỉ dùng bản sao cho test nội bộ. Cùng danh tính project gốc, tuyệt đối không Publish. Mốc [U11] là giờ server quanh CreateCustomUI. So sánh cùng điều kiện join, không bật WarmHeavyUIs. Chờ sau bảng mới tạo thành công khi còn slot, thêm tối đa hai lượt chờ 250 ms theo lịch. Nếu client join muộn vẫn có thể nhận cả ba cùng lúc. Kiểm tra đủ ba bảng, giá trị, avatar, thời điểm hiển thị và trường hợp join muộn.

Trên J7 dùng scripts/j7_frames.py với layer thực tế qua ADB. So sánh ít nhất ba lần khởi động mỗi cấu hình, khoảng khựng lớn nhất, số khoảng trên 50/100 ms, thời gian đủ ba bảng và lần mở đầu/mở lại từng UI. SurfaceFlinger chỉ phản ánh nhịp trình bày. Không đồng nhất timestamp thiết bị với Studio. Nếu số bind giảm theo đợt nhưng frame vẫn dài, đối chiếu sync, spriteCallback, VM, layout và GC trước khi thay đổi tiếp.
