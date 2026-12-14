# scripts — Python còn lại: lab thăm dò + chuyển tiếp

Đường build/verify/install production đã chuyển sang Go (`go run ./cmd/crafttool ...`, xem README gốc). Thư mục này chỉ còn các script Python thăm dò (lab) chưa port hoặc đang trong cửa sổ chuyển đổi: chúng tự dò Studio qua CRAFTLAND_STUDIO_DIR / stock qua CRAFTLAND_STOCK_ASAR như trước; xem README gốc, mục Xử lý sự cố khi build báo thiếu/sai stock asar.

| Script                | Mục đích                                                                                                                   |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| audit (crafttool)     | (Đã chuyển sang Go) `go run ./cmd/crafttool audit <project>` — kiểm tra read-only một bản phát hành, không sửa/upload gì.        |
| build (crafttool)     | (Đã chuyển sang Go) `go run ./cmd/crafttool build` — dựng wrapper + các ứng viên asar và ghi releases/<version>.json. Mặc định mode shadow; cài production dùng --mode serve. |
| gen builtin-types     | (Đã chuyển sang Go) `go run ./cmd/crafttool gen builtin-types` — sinh bảng builtin types cho wrapper; đừng sửa tay file sinh ra. |
| gen schema-doc        | (Đã chuyển sang Go) `go run ./cmd/crafttool gen schema-doc` — sinh docs/SCHEMA-REFERENCE.md từ định nghĩa wire.                     |
| spawn (crafttool)     | (Đã chuyển sang Go) `go run ./cmd/crafttool spawn --project <dir>` — spawn compiler qua wrapper trên bản sao staging, không cần mở editor (đo A/B headless). |
| install (crafttool)   | (Đã chuyển sang Go) `go run ./cmd/crafttool install` — cửa ngõ cài đặt chính: build serve, đối chiếu pin hash với releases/, publish kèm profile WASM. |
| j7_frames.py          | Lab: đọc Android SurfaceFlinger presentation times. No root, no device writes.                                                 |
| publish (crafttool)   | (Đã chuyển sang Go) `go run ./cmd/crafttool publish` — publish artifact đã build vào bản cài live (dry-run mặc định; --execute mới ghi, có park bản cũ và kiểm tra SHA). |
| report_game_ui.py     | Lab: summarize GameView HUD samples and inspect static UI hierarchy counts.                                                     |
| report_u11.py         | Lab: compare Studio bind bursts with PVZ assets. Times inside a call can overlap.                                               |
| stage_ui_probe.py     | Lab: generate a separate diagnostic copy for PVZ UI-sync. Never edit the source project.                                        |
| test_ui_probe.py      | Unit test cho các script lab ở trên (chạy trong `crafttool verify`).                                                                 |
| verify (crafttool)    | (Đã chuyển sang Go) `go run ./cmd/crafttool verify` — toàn cổng kiểm chứng: Go vet/test, fake scenarios, loader tests, validate specs, dựng asar và đối chiếu manifest. |

Đường đi chuẩn: `crafttool verify` (kiểm chứng) -> `crafttool build --mode serve` (dựng artifact) -> `crafttool publish --execute` hoặc `crafttool install --execute` (cài live).
