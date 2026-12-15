# RC.5 • CC11 • CPU và Alt+Tab

Bản ứng viên Windows ngày 15/12/2026. Nền mã 08640c9 cộng các thay đổi CC11. Gói này tách khỏi quá trình chuyển mã sang internal/merge đang chạy đồng thời. Pin gói nằm ở releases/v2.0.12-rc.5.json.

## Lưu ý khi build từ lịch sử Git

Pin RC.5 mô tả ZIP đã deploy. Hai commit 471a03a và 533f02c được đưa vào nhánh trong khi gói đã được tách riêng. Để tái tạo source, xuất cây 08640c9 sang thư mục trống bằng `git archive`, rồi áp đúng diff của commit `feat(cc11): record RC.5 affinity and Studio focus profiling` bằng `git show --binary --format= <commit>` và `git apply` trong bản xuất. Dùng cùng toolchain và stock, chạy `crafttool install` ở chế độ dry-run. Kiểm tra hash wrapper bắt đầu bằng `aad3be43` cùng toàn bộ pin trước khi cài.

Build serve trên nền 533f02c cộng CC11 cho SHA-256 `dc78836e6f4e5c7c36aa76d38aaefb74bc80820098a24b10481b80b4a46a7cd6`. Bản này không khớp pin nên install từ HEAD có thể bị chặn dù verify qua. Giữ cổng kiểm tra. Muốn phát hành cây sau refactor cần replay và manifest phiên bản mới. Không dùng binary này thay thế cho ZIP RC.5.

## CC11.1–3 • CPU

Windows mặc định giữ quyền lập lịch (`system`). Chỉ áp affinity cho tiến trình con full compile qua Capture khi Studio báo editor hoặc preview. Áp ngay sau Start nên một phần khởi động có thể chạy trước khi giới hạn. HIT không tạo compiler. Các đường Direct, merge worker, build, publish và cờ -c giữ nguyên chính sách CPU.

`auto` chọn lớp EfficiencyClass cao nhất trong CPU set được phép khi máy có nhiều lớp và còn ít nhất bốn lõi vật lý ở lớp cao nhất. Đây là ngưỡng bảo thủ cho RC.5. `performance` bỏ điều kiện bốn lõi. Không mã hóa hãng CPU, số luồng hoặc mask của một máy. Nếu topology đồng nhất, nhiều processor group, có CPU set riêng hoặc thiếu dữ liệu thì giữ cách lập lịch hiện tại. Xem affinity, inheritedMask và effectiveMask để xác nhận thực tế. Không suy mức tăng tốc từ mask.

Sau khi cài, có thể đổi chính sách cho lượt chạy kế tiếp bằng một trong các lệnh sau.

```powershell
.\crafttool.exe config show
.\crafttool.exe config set cpu-policy auto
.\crafttool.exe config set cpu-policy performance
.\crafttool.exe config set cpu-policy system
```

`install --cpu-policy auto` chỉ lập kế hoạch khi thiếu --execute. Chính sách tách khỏi workers và parallel. Cấu hình nằm trong %APPDATA%\craftland-patcher\runtime.json.

## CC11.4–5 • Đọc dấu vết

- Chạy `.\crafttool.exe analyze focus --limit 10` hoặc thêm `--dir` trỏ tới thư mục chứa fc-trial-build.jsonl và fc-compiler-perf.jsonl. Giữ file .1 nếu log đã xoay vòng.
- Ghép bằng traceId, lấy sự kiện focus của cùng PID trong khoảng quan sát. Monitor lấy mẫu mỗi giây trong tối đa 180 giây sau lần bắt đầu gần nhất. Nhiều build chồng nhau có thể cùng thấy một lần blur. Đối chiếu concurrentFull và projectWaitMs trong log cache.
- startToSpawnMs bắt đầu trước GenerateEditorLib, bao gồm EditorGen. childExitToWrapperMs tính từ lúc Windows báo compiler thoát đến mốc cuối wrapper. wrapperToRendererMs gồm thời gian tiến trình kết thúc và renderer nhận callback. manifestMs đo tới khi đọc xong manifest. Dấu gạch ngang nghĩa là thiếu mốc. HIT có thể hoàn toàn không có mẫu compiler.
- Khi mất focus, kiểm tra CPU tích lũy, cycles, peakWorkingSet, I/O, systemBusyPct và maxTickGapMs. CPU nhiều luồng có thể lớn hơn thời gian thực. Khoảng trống timer tự nó chưa chứng minh compiler bị dừng. Nếu child đã thoát và callback tới muộn, kiểm tra renderer trước.
- `.\crafttool.exe config set gc-trace true` bật thống kê GC cho compiler con đủ điều kiện. Mặc định tắt. Dùng false để tắt lại. Không ghi đè gctrace có sẵn trong GODEBUG. Số MiB cấp phát là ước lượng. Mẫu CPU mỗi giây dùng thời lượng GetProcessTimes theo tick 100 ns. Dữ liệu chi tiết dừng sau 600 mẫu.
- FCC_FOCUS_TRACE=0 tắt probe focus. FCC_PERF_TRACE=0 tắt thu số liệu Go và GC của patcher, vẫn tôn trọng cấu hình CPU.

## CC11.6–7 • Điều kiện chấp nhận

Replay chạy compiler gốc trên bản sao. So full với full trước khi xét incremental, kiểm tra cả dữ liệu cố ý sai và quan hệ owner. Kiểm tra riêng PlayerTeleport đổi EResKeyPrefab, merge rồi HIT, Inventory và giới hạn graph-only của DigAPet. Oracle chưa thể loại trừ mọi phép hoán vị nhất quán toàn bộ nhóm ID.

Trong smoke test, A1 là preview mới với auto và gc-trace, H1 chạy lại trên cùng cache, R1 là wrapper publish -c, R2 là compiler gốc -c. Chỉ so A1 với H1 và R1 với R2. So sánh manifest sau chuẩn hóa ID và tập lời gọi có xét vai trò trên từng graph. File nhị phân của hai lần compile độc lập có thể khác byte. Không dùng thời gian khi replay chạy đồng thời để tính mức cải thiện.

Harness Node chạy phương thức đã patch với tiến trình giả lập. Trước khi lên Stable cần đo trong Studio thật trên cùng bộ đầu vào với system và auto xen kẽ, đóng các lượt compile khác. Đo riêng giữ focus và Alt+Tab, tối thiểu ba lần mỗi trường hợp. Kiểm tra trực tiếp Publish PVZ gồm material, texture và animation trong game. Gói này chưa được deploy.

### Kết quả trên máy thử

| Project | Cold auto | HIT | Graph | Tham chiếu PartialPropItems | GC | Mẫu CPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| PVZ ui-sync-qa | 49,370 s | 1,386 s | 282 | 61 | 101 | 46 |
| DigAPet | 48,964 s | 1,691 s | 245 | 67 | 110 | 46 |

Cả hai có chuỗi baseline-stored → HIT → release-direct với số lần gọi compiler lần lượt 1, 0, 1. Mask thực tế của máy thử chuyển từ 0xfffffff sang 0xffff. CPU tích lũy tăng đúng chiều. Không thấy dòng gctrace lọt vào log trả về. Cả hai cặp Publish có cùng cảnh báo, cùng EditorGen, không có khác biệt sau chuẩn hóa dependency hoặc tập lời gọi đã kiểm tra. Không có property thiếu owner hay sai owner. PVZ có 7 hàng PartialPropItems khác ID thô khi so hai lần Publish độc lập. Cả hai đầu ra đều qua validator và khớp sau khi phân giải tên cùng owner.

**Giới hạn DigAPet.** TestGenerationValidatorInstalled khi ép chạy riêng trên DigAPet từ chối cả preview, HIT và cả hai đầu ra Publish, kể cả từ compiler gốc. Index sự kiện trong internal/generation/manifest.go đọc assembly .fccb. Project này có 245 graph, không có .fccb. Ví dụ ID 100283 là OnUpdateRanking, 100117 là HudDepth và 100152 là DatabaseType trong EditorGen. Đối chiếu độc lập trên mỗi đầu ra tìm được đầy đủ 285 tham chiếu EventItems (103 ID), 422 ComponentItems (96 ID, bao gồm enum) và 390 EnumItems (85 ID). Hai lời gọi ở ClientVisualManager.fcg dòng 47 và 51 dùng biến eventID nên kiểm tra tĩnh không xác định giá trị khi chơi. Giữ gate graph-only, không bổ sung ngoại lệ trong validator.

**Đóng gói.** crafttool verify trên snapshot riêng trả ALL PASS. Install dry-run dựng lại đúng SHA-256 của wrapper và không ghi Studio. Bản ZIP gồm source build, CLI, wrapper, hai ASAR và runtime theo pin. WASM được sinh ở bước build của install trên máy đích. Không phân phối bản sao project, compiler thật hay log cá nhân trong ZIP.
