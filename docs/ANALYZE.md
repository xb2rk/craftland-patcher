# tools — công cụ phân tích/đo đạc (không thuộc đường cài đặt)

Các công cụ dưới đây đã chuyển sang Go (`crafttool analyze ...`); tài liệu này hướng dẫn cách chạy.

Các lệnh độc lập để đo và đối chiếu hiệu quả của patch, đọc dữ liệu từ FE log và shadow-log của wrapper. Không script nào trong thư mục này được chạy khi cài đặt editor.

| Script                 | Mục đích                                                                                                                                                                        | Cách chạy                                                                                                              |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| analyze parity (Go)    | Đối chiếu quyết định shadow của v2 với verdict của executor v1 theo từng key12, báo cáo mức đồng thuận và các phân kỳ                                                           | go run ./cmd/crafttool analyze parity --since HH:MM:SS                                                                 |
| analyze gif-hud (Go)   | Đếm lỗi tạo CustomUI (HUD) và lượt nạp PVR trong FE log từ một mốc thời gian, kiểm tra file PVR của atlas GIF; exit 0 khi không có lỗi HUD                                      | go run ./cmd/crafttool analyze gif-hud --since HH:MM:SS [--project PVZ hay DigAPet]                                    |
| analyze build-log (Go) | Phân tích thời gian build từ FE log: thời lượng từng lượt spawn fccompile và các đoạn editor xung quanh, kèm đếm các chữ ký warn/error mà patch triệt tiêu để so sánh trước/sau | go run ./cmd/crafttool analyze build-log [logfile ...] (mặc định 3 log mới nhất), thêm --json out.json để xuất máy đọc |

Xem thêm: docs/TESTING.md (bản đồ test toàn repo), [TOOLING-MIGRATION.md](TOOLING-MIGRATION.md) (nhóm script build/install).
