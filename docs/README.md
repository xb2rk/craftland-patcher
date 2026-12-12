# Tài liệu — mục lục duy nhất

Bắt đầu tại đây. Mọi tài liệu khác đều được trỏ từ trang này; tài liệu lịch sử
đóng băng nằm ở [`history/`](history/) và không còn được cập nhật.

## Hiện hành (đọc để bảo trì / vận hành)

| Tài liệu | Nội dung |
|---|---|
| [ARCHITECTURE.md](ARCHITECTURE.md) | Kiến trúc hệ thống: luồng compile HIT/MERGE/FULL, đóng gói, các chốt an toàn |
| [FEATURE-MAP.md](FEATURE-MAP.md) | Mỗi tính năng/patch: vì sao tồn tại → ở đâu trong code → test nào bảo vệ |
| [SPEC-INVENTORY.md](SPEC-INVENTORY.md) | Kiểm kê toàn bộ asar patch-spec: trạng thái từng spec |
| [TROUBLESHOOTING.md](TROUBLESHOOTING.md) | Xử lý sự cố thường gặp |
| [UPDATE-STUDIO.md](UPDATE-STUDIO.md) | Playbook khi `app.asar` đổi bản (neo lệch, nghiệm thu, rollback) |
| [UPDATE-COMPILER.md](UPDATE-COMPILER.md) | Playbook khi compiler thật đổi bản (schema, cổng ngữ nghĩa) |
| [V2-LIVE-TRIAL.md](V2-LIVE-TRIAL.md) | Cổng live-trial bắt buộc trước khi tag `v2.0.0` (parity soak + loader trial) |
| [REA-2026-12-12.md](REA-2026-12-12.md) | Kết quả REA compiler (ID allocation, hệ quả cho M2) + phân tích thời gian build từ FE log |
| [TESTING.md](TESTING.md) | Bản đồ kiểm thử toàn repo, cách chạy không cần editor, quy ước định dạng code |
| [decisions/](decisions/) | ADR-001…005: prev-space, stub-serve mặc định, registration gate, từ chối cache-server, spec-driven asar patches |

## Theo module

| Module | Tài liệu |
|---|---|
| `wrapper/` (fccompile wrapper v2) | [`../wrapper/README.md`](../wrapper/README.md) — kiến trúc, frozen contracts, env vars, hướng dẫn mở rộng, parity procedure |
| `fake-compiler/` | [`../fake-compiler/README.md`](../fake-compiler/README.md) — hợp đồng CLI/output của compiler giả |
| `asar-loader/` | [`../asar-loader/README.md`](../asar-loader/README.md) — bootstrap loader, hợp đồng module ngoài, cách thêm module |
| `asar-patches/` | [`../asar-patches/README.md`](../asar-patches/README.md) — định dạng spec, builder, nghiệm thu |
| `archive/v1-wrapper/` | Đóng băng tại tag `v1.0.22` — chỉ dùng để rollback/tái tạo binary cũ. Test của nó chạy sau cờ `--legacy` |

## Lịch sử (đóng băng tại thời điểm ghi, trong `history/`)

Các audit, bản thiết kế v2 và nhật ký đo lường Pha 1–2 (mục 1–68) nằm ở
[`history/audits/`](history/audits/) và [`history/measurements/`](history/measurements/),
kèm `V2-MASTER-PLAN.md`, `RESTRUCTURE-PLAN.md`, `ADDENDUM-2026-12-11.md`.
Đường dẫn trong các tài liệu này có thể đã cũ (layout trước refactor);
khi một khẳng định cũ còn giá trị, nó đã được chép vào tài liệu hiện hành ở trên.

## Quy ước ghi tài liệu mới

- Measurement mới: một file riêng theo mẫu *mục tiêu / cách đo / kết quả / quyết định*, đặt cạnh các measurement hiện hành hoặc trong mục tương ứng của module — không nối dài file nhật ký cũ.
- Quyết định kiến trúc mới: thêm ADR vào `decisions/` (đánh số tiếp theo), không sửa ADR cũ.
- Mỗi module giữ README riêng trong thư mục của nó; không đặt tài liệu vận hành chỉ có trong README module mà không trỏ từ trang này.
