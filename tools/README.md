# tools — công cụ phân tích/đo đạc (không thuộc đường cài đặt)

Các script độc lập để đo và đối chiếu hiệu quả của patch, đọc dữ liệu từ FE log và shadow-log của wrapper. Không script nào trong thư mục này được chạy khi cài đặt editor.

| Script               | Mục đích                                                                                                                                                                        | Cách chạy                                                                                                       |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| parity_report.py     | Đối chiếu quyết định shadow của v2 với verdict của executor v1 theo từng key12, báo cáo mức đồng thuận và các phân kỳ                                                           | python tools/parity_report.py --since HH:MM:SS                                                                  |
| verify_gif_hud.py    | Đếm lỗi tạo CustomUI (HUD) và lượt nạp PVR trong FE log từ một mốc thời gian, kiểm tra file PVR của atlas GIF; exit 0 khi không có lỗi HUD                                      | python tools/verify_gif_hud.py --since HH:MM:SS [--project PVZ hay DigAPet]                                     |
| analyze_build_log.py | Phân tích thời gian build từ FE log: thời lượng từng lượt spawn fccompile và các đoạn editor xung quanh, kèm đếm các chữ ký warn/error mà patch triệt tiêu để so sánh trước/sau | python tools/analyze_build_log.py [logfile ...] (mặc định 3 log mới nhất), thêm --json out.json để xuất máy đọc |

Xem thêm: docs/TESTING.md (bản đồ test toàn repo), scripts/README.md (nhóm script build/install).
