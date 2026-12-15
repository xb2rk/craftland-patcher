# fixtures — sinh project test sạch từ template

Thư mục này chứa cơ chế sinh fixture project tối thiểu để test wrapper/loader không cần giữ cả một bản sao project nặng hàng trăm MB trong repo. Việc sinh fixture nay nằm trong Go (`internal/fixture`, lệnh `crafttool fixture`); thư mục này chỉ giữ tài liệu đi kèm.

| Lệnh                | Mục đích                                                                                                                                                                                                                                                                                                              |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `crafttool fixture` | Sao chép chỉ Assets/, Libraries/ và fcconfig.json từ một template project (--template) sang --target, bỏ qua Cache/, Temp/, .git/, graphify-out/, tools/ và .codex/ ở mọi cấp, rồi tạo cấu trúc runtime trống Temp/UGCLanguage/{editorGen,compiled}. Mặc định chỉ in kế hoạch (dry-run); thêm --execute để chép thật. |

Cách dùng điển hình: tạo fixture mới từ project mẫu sạch của bạn trước mỗi đợt đo A/B, rồi trỏ các cổng headless (`crafttool spawn`) vào fixture đó thay vì project đang mở trong editor.
