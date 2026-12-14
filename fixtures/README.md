# fixtures — sinh project test sạch từ template

Thư mục này chứa script sinh fixture project tối thiểu để test wrapper/loader không cần giữ cả một bản sao project nặng hàng trăm MB trong repo.

| File                 | Mục đích                                                                                                                                                                                                                                                                                                              |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| bootstrap_fixture.py | Sao chép chỉ Assets/, Libraries/ và fcconfig.json từ một template project (--template) sang --target, bỏ qua Cache/, Temp/, .git/, graphify-out/, tools/ và .codex/ ở mọi cấp, rồi tạo cấu trúc runtime trống Temp/UGCLanguage/{editorGen,compiled}. Mặc định chỉ in kế hoạch (dry-run); thêm --execute để chép thật. |

Cách dùng điển hình: tạo fixture mới từ project mẫu sạch của bạn trước mỗi đợt đo A/B, rồi trỏ các cổng headless (scripts/headless_spawn.py) vào fixture đó thay vì project đang mở trong editor.
