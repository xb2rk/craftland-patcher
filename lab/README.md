# lab — script thăm dò theo campaign (ngoài đường cài đặt/gate)

Thư mục này chứa các script Python đo đạc/thăm dò gắn với từng đợt thí nghiệm UI/hiệu năng cụ thể. Chúng **không** thuộc đường build/verify/install production (đã chuyển sang Go trong `crafttool`), và không được tham chiếu từ bất kỳ cổng phát hành nào ngoại trừ unit test của chính chúng (`test_ui_probe.py`, chạy trong `crafttool verify`).

## Quy tắc lab (mô hình lai, master plan mục 3.3)

- Mỗi script ghi rõ campaign của mình (đợt đo nào, ngày nào) trong docstring đầu file.
- Khi một script được dùng ổn định như một workflow lặp lại, nó **tốt nghiệp**: port sang `crafttool analyze` (hoặc subcommand Go tương ứng) với cửa sổ parity hai bản tối đa một nhịp phát hành, rồi xoá bản Python.
- Hết campaign thì xoá script. Mỗi nhịp phát hành rà soát lab một lần và ghi kết quả vào CHANGELOG.
- Không duy trì hai implementation song song lâu dài cho cùng một công cụ.

## Script hiện tại (Nhóm B — campaign)

| Script               | Campaign / mục đích                                                                 |
| -------------------- | ----------------------------------------------------------------------------------- |
| `stage_ui_probe.py`  | Sinh bản sao chẩn đoán PVZ UI-sync (không bao giờ sửa project gốc).                 |
| `report_game_ui.py`  | Tổng hợp mẫu GameView HUD + đếm hierarchy UI tĩnh (U7.3/U11 probes).               |
| `report_u11.py`      | So sánh đợt bind của Studio với assets PVZ trong các đợt đo U11.                   |
| `j7_frames.py`       | Đọc thời gian trình bày SurfaceFlinger trên Android (J7), không root/ghi thiết bị. |
| `test_ui_probe.py`   | Unit test cho các script lab trên (chạy trong `crafttool verify`).                 |

Các công cụ đo đạc đã ổn định và được tài liệu hoá thành workflow (`parity_report`, `analyze_build_log`, `verify_gif_hud`) đã chuyển sang `crafttool analyze` và không còn ở đây.
