# Tài liệu — mục lục duy nhất

Bắt đầu tại đây. Mọi tài liệu khác đều được trỏ từ trang này; tài liệu lịch sử
đóng băng nằm ở [`history/`](history/) và không còn được cập nhật.

[Kế hoạch refactor toàn repo](architecture/CODEBASE-REFACTOR-PLAN.md) ghi ranh giới package, danh sách file và gate của bốn đợt.

## Hiện hành (đọc để bảo trì / vận hành)

| Tài liệu                                                                         | Nội dung                                                                                                        |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| [INCREMENTAL-PARALLEL.md](INCREMENTAL-PARALLEL.md)                               | PropID, cờ parallel và benchmark PVZ                                                                            |
| [TOOLING-MIGRATION.md](TOOLING-MIGRATION.md)                                     | Đối chiếu script Python cũ với lệnh Go                                                                          |
| [ANALYZE.md](ANALYZE.md)                                                         | Phân tích log bằng crafttool                                                                                    |
| [ARCHITECTURE.md](ARCHITECTURE.md)                                               | Kiến trúc hệ thống: luồng compile HIT/MERGE/FULL, đóng gói, các chốt an toàn                                    |
| [architecture/APP-ASAR-REFACTOR-PLAN.md](architecture/APP-ASAR-REFACTOR-PLAN.md) | Ke hoach refactor app.asar theo dot P0-P7 sau REA audit (active-set, loader, chunk-id, fingerprint)             |
| [FEATURE-MAP.md](FEATURE-MAP.md)                                                 | Mỗi tính năng/patch: vì sao tồn tại → ở đâu trong code → test nào bảo vệ                                        |
| [GLOSSARY.md](GLOSSARY.md)                                                       | Thuật ngữ Craftland Studio / wrapper dùng chung trong docs và code                                              |
| [SPEC-INVENTORY.md](SPEC-INVENTORY.md)                                           | Kiểm kê toàn bộ asar patch-spec: trạng thái từng spec                                                           |
| [SCHEMA-REFERENCE.md](SCHEMA-REFERENCE.md)                                       | Bảng schema wire sinh tự động từ `Schemas` (đừng sửa tay; tái sinh bằng `crafttool gen schema-doc`)             |
| [TROUBLESHOOTING.md](TROUBLESHOOTING.md)                                         | Xử lý sự cố thường gặp                                                                                          |
| [UPDATE-STUDIO.md](UPDATE-STUDIO.md)                                             | Playbook khi `app.asar` đổi bản (neo lệch, nghiệm thu, rollback)                                                |
| [UPDATE-COMPILER.md](UPDATE-COMPILER.md)                                         | Playbook khi compiler thật đổi bản (schema, cổng ngữ nghĩa)                                                     |
| [V2-LIVE-TRIAL.md](V2-LIVE-TRIAL.md)                                             | Cổng live-trial bắt buộc trước khi tag `v2.0.0` (parity soak + loader trial)                                    |
| [REA-2026-12-12.md](REA-2026-12-12.md)                                           | Kết quả REA compiler (ID allocation, hệ quả cho M2) + phân tích thời gian build từ FE log                       |
| [REA-2026-12-14-R1-R2.md](REA-2026-12-14-R1-R2.md)                               | REA vòng R1/R2 (phân bổ ID, import) và hệ quả cho append-interface                                              |
| [REA-2026-12-14-R16-U4.md](REA-2026-12-14-R16-U4.md)                             | REA R16 + U4: hoãn auto-compile HUD và bộ đếm thời gian LoadUI                                                  |
| [REA-2026-12-14-R4-resources.md](REA-2026-12-14-R4-resources.md)                 | REA R4: đo duyệt prefab/resource và các điểm nghẽn                                                              |
| [REA-2026-12-14-R4-warm.md](REA-2026-12-14-R4-warm.md)                           | REA R4 warm: đo merge/fuse traversal và kiểm chứng cache collider/PVR                                           |
| [REA-2026-12-14-merge-ui-preview.md](REA-2026-12-14-merge-ui-preview.md)         | MergeModel wait và UI preview yield: phân tích độ trễ merge/preview                                             |
| [REA-2026-12-14-prefab-remap.md](REA-2026-12-14-prefab-remap.md)                 | Prefab remap/bounding: phân tích giới hạn request song song                                                     |
| [REA-2026-12-14-trial-export.md](REA-2026-12-14-trial-export.md)                 | Trace trigger compile tự động và giới hạn tiến trình resource                                                   |
| [REA-2026-12-14-graph-only.md](REA-2026-12-14-graph-only.md)                     | Snapshot full chỉ theo từng graph (v2.0.11) và kỳ vọng HIT khi đầu vào giữ nguyên                               |
| [REA-2026-12-14-R17-replication.md](REA-2026-12-14-R17-replication.md)           | R1.7 replication integrity và Project refresh                                                                   |
| [REA-2026-12-14-R19-U5.md](REA-2026-12-14-R19-U5.md)                             | R1.9 và trial U5 (2026-12-14)                                                                                   |
| [REA-2026-12-14-S1-R18.md](REA-2026-12-14-S1-R18.md)                             | S1 và trial R1.8                                                                                                |
| [REA-2026-12-14-j7-ui.md](REA-2026-12-14-j7-ui.md)                               | U7.1–U7.3: cách đo lần mở đầu trên UI-sync (J7)                                                                 |
| [REA-2026-12-14-release-runtime.md](REA-2026-12-14-release-runtime.md)           | Stable v2.0.11 → 2.0.12-trial.1 (release runtime)                                                               |
| [TESTING.md](TESTING.md)                                                         | Bản đồ kiểm thử toàn repo, cách chạy không cần editor, quy ước định dạng code                                   |
| [M2-DESIGN.md](M2-DESIGN.md)                                                     | Thiết kế append-interface serving (M2)                                                                          |
| [RESEARCH-FULL-INCREMENTAL.md](RESEARCH-FULL-INCREMENTAL.md)                     | Nghiên cứu full incremental serving (delete / rename / refactor)                                                |
| [RUNBOOK-BUILD-MEASUREMENT.md](RUNBOOK-BUILD-MEASUREMENT.md)                     | Runbook đo thời gian build (một trang)                                                                          |
| [U11-RUNTIME.md](U11-RUNTIME.md)                                                 | U11 (v2.0.12-trial.3): runtime UI bursts và profiler của trial                                                  |
| [decisions/](decisions/)                                                         | ADR-001…005: prev-space, stub-serve mặc định, registration gate, từ chối cache-server, spec-driven asar patches |

## Theo module

| Module                            | Tài liệu                                                                                                           |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `cmd/fcwrap` + `internal/wrapper` | [`WRAPPER.md`](WRAPPER.md) — kiến trúc, frozen contracts, env vars, hướng dẫn mở rộng, parity procedure            |
| `cmd/fakefc/`                     | [`../cmd/fakefc/main.go`](../cmd/fakefc/main.go) — hợp đồng CLI/output của compiler giả                            |
| `asar-loader/`                    | [`../asar-loader/README.md`](../asar-loader/README.md) — bootstrap loader, hợp đồng module ngoài, cách thêm module |
| `asar-patches/`                   | [`../asar-patches/README.md`](../asar-patches/README.md) — định dạng spec, builder, nghiệm thu                     |
| Nguồn v1 (tag `v1.0.22`)          | Đã xoá khỏi HEAD; xem lại/tái tạo binary cũ từ git tag `v1.0.22`                                                   |

## Lịch sử (đóng băng tại thời điểm ghi, trong `history/`)

Các audit, bản thiết kế v2 và nhật ký đo lường Pha 1–2 (mục 1–68) nằm ở
[`history/audits/`](history/audits/) và [`history/measurements/`](history/measurements/),
kèm `V2-MASTER-PLAN.md`, `RESTRUCTURE-PLAN.md`, `ADDENDUM-2026-12-11.md`.
Đường dẫn trong các tài liệu này có thể đã cũ (layout trước refactor);
khi một khẳng định cũ còn giá trị, nó đã được chép vào tài liệu hiện hành ở trên.

## Quy ước ghi tài liệu mới

- Measurement mới: một file riêng theo mẫu _mục tiêu / cách đo / kết quả / quyết định_, đặt cạnh các measurement hiện hành hoặc trong mục tương ứng của module — không nối dài file nhật ký cũ.
- Quyết định kiến trúc mới: thêm ADR vào `decisions/` (đánh số tiếp theo), không sửa ADR cũ.
- Mỗi module giữ README riêng trong thư mục của nó; không đặt tài liệu vận hành chỉ có trong README module mà không trỏ từ trang này.
