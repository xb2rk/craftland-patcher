# ADR-004 — Loại cache-server RAM/immutable khỏi bản vá app.asar

- Trạng thái: Accepted (đã thi hành: bản live final3 `baee1c59...` không có cache-server; các spec cache đã chuyển vào `specs/superseded/`)
- Ngày: 2026-12-11
- Liên quan: [ARCHITECTURE mục 1c/2](../ARCHITECTURE.md), [UPDATE-STUDIO mục 3](../UPDATE-STUDIO.md), [TROUBLESHOOTING mục 2](../TROUBLESHOOTING.md)

## Bối cảnh

Bản gộp ứng viên đầu tiên (`8e1d6f3a...`: cache-server RAM TTL 60s + header immutable/ETag, scene COW/P2, Tier-3, warn-off, mesh-parallel) làm **hỏng sprite/texture** khi mở editor, trong khi stock sạch. Nghi ngờ buộc phải khoanh vùng bằng biến thể thay vì đoán: mỗi lần chỉ đổi một biến, mở lại editor + Run QA sau mỗi lần thay asar.

## Quyết định

**Không dùng bất kỳ dạng RAM cache nào cho cache-server của editor.** Giữ nguyên cơ chế phục vụ gốc của stock. Các spec `cache-server`, `cache-ram`, `cache-headers`, `cache-server-v2` chuyển vào `specs/superseded/` và không đưa lại vào tập build mặc định. Cấu hình live cuối: final3 `baee1c59...` (Tier-3 + scene COW/P2 + warn-off + mesh-parallel + no-throttle) kèm wrapper refactor `25917d62...` (v9.10-reggate); rollback asar là `app.asar.stock-d3105967`.

## Hệ quả

- Mất lợi ích lý thuyết của HTTP/RAM cache ở các lần mở editor tiếp theo (ít dòng `load cache` hơn), đổi lại tính đúng đắn của tài nguyên phục vụ — ưu tiên đúng thứ tự vì lỗi hỏng sprite không có đường lui tự động.
- Bài học phương pháp: file trong `Cache/` bị import/export ghi đè ngay trong lúc đang load; giả định "content-addressed nên immutable" chỉ đúng với file bất biến thật, không đúng với file đang bị viết lại tại chỗ.
- Kể cả validate bằng size+mtime cũng không đủ an toàn (mtime/size trùng lặp khi ghi đè nhanh) — không mở lại cánh cửa "cache có validate" khi chưa có bằng chứng thực nghiệm mới trên base mới.

## Bằng chứng

Ma trận thực nghiệm live (mục 20–21 đo lường; mỗi bản: mở lại editor + Run QA):

| Bản                                            | Sprite                   | Ghi chú                                                |
| ---------------------------------------------- | ------------------------ | ------------------------------------------------------ |
| stock                                          | OK                       | —                                                      |
| Tier-3-only (`64f3faf1...`)                    | OK                       | Sidecar `.fp.json` sinh đúng lúc 11:38 — Tier-3 vô tội |
| combined (`8e1d6f3a...`)                       | HONG                     | Bản gộp đầu tiên                                       |
| no-tier3 (`d494d69b...`)                       | HONG                     | cache+scene+warn+mesh                                  |
| access-only (`5b11d1a5...`)                    | HONG                     | Cache RAM+header                                       |
| headers-only (`3be1c955...`, profile sạch)     | OK                       | Immutable đơn độc sạch khi profile sạch                |
| ram-only TTL (`55d19f1e...`)                   | HONG                     | RAM TTL là thủ phạm                                    |
| final2 cache-v2 stat-validated (`53218ebf...`) | HONG                     | Kể cả stat-validation vẫn hỏng                         |
| final3 không-cache (`baee1c59...`)             | OK (người dùng xác nhận) | Tier3+scene+warn+mesh+no-throttle                      |

Kết luận ghi ở mục 21: mọi dạng RAM cache đều không an toàn trong editor này; file cache bị import/export ghi đè ngay trong lúc load; validate bằng size+mtime vẫn hỏng do trùng lặp khi ghi đè nhanh. Cache-server giữ nguyên cơ chế gốc của stock.
