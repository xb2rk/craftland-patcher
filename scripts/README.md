# scripts — cửa ngõ build/verify/install (chạy từ thư mục gốc repo)

Mọi lệnh dưới đây chạy từ thư mục gốc của repo bằng python3. Các script tự dò thư mục Studio qua CRAFTLAND_STUDIO_DIR và stock asar qua CRAFTLAND_STOCK_ASAR; xem README gốc, mục Xử lý sự cố khi build báo thiếu/sai stock asar.

| Script                | Mục đích                                                                                                                   |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| audit (crafttool)     | (Đã chuyển sang Go) `go run ./cmd/crafttool audit <project>` — kiểm tra read-only một bản phát hành, không sửa/upload gì.        |
| build_all.py          | Dựng wrapper + các ứng viên asar và ghi releases/<version>.json. Mặc định mode shadow; cài production dùng --mode serve.   |
| gen builtin-types     | (Đã chuyển sang Go) `go run ./cmd/crafttool gen builtin-types` — sinh bảng builtin types cho wrapper; đừng sửa tay file sinh ra. |
| gen schema-doc        | (Đã chuyển sang Go) `go run ./cmd/crafttool gen schema-doc` — sinh docs/SCHEMA-REFERENCE.md từ định nghĩa wire.                     |
| headless_spawn.py     | Spawn compiler qua wrapper trên bản sao staging, không cần mở editor (đo A/B headless).                                    |
| install_stable.py     | Cửa ngõ cài đặt chính: build serve, đối chiếu pin hash với releases/, kiểm tra phiên bản Studio, publish kèm profile WASM. |
| j7_frames.py          | Read Android SurfaceFlinger presentation times. No root, no device writes.                                                 |
| publish_live.py       | Publish artifact đã build vào bản cài live (dry-run mặc định; --execute mới ghi, có park bản cũ và kiểm tra SHA).          |
| report_game_ui.py     | Summarize GameView HUD samples and inspect static UI hierarchy counts.                                                     |
| report_u11.py         | Compare Studio bind bursts with PVZ assets. Times inside a call can overlap.                                               |
| stage_ui_probe.py     | Generate a separate diagnostic copy for PVZ UI-sync. Never edit the source project.                                        |
| test_audit_release.py | Xem docstring đầu file.                                                                                                    |
| test_ui_probe.py      | Xem docstring đầu file.                                                                                                    |
| verify_all.py         | Toàn cổng kiểm chứng: Go vet/test, fake scenarios, loader tests, validate specs, dựng asar và đối chiếu manifest.          |

Đường đi chuẩn: verify_all (kiểm chứng) -> build_all --mode serve (dựng artifact) -> publish_live --execute hoặc install_stable.py --execute (cài live).
