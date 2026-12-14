# archive — các bản đóng băng chỉ dùng để rollback

Thư mục này chứa các cây nguồn đã đóng băng, không còn phát triển:

- v1-wrapper/: wrapper v1 tại tag v1.0.22 — điểm khôi phục/rollback duy nhất của dòng v1. Không sửa chữa hay format lại (làm vậy sẽ lệch với binary đã phát hành); test của nó chỉ chạy qua cờ --legacy của scripts/verify_all.py.
- MANIFEST.md: danh mục nội dung đóng băng.

Lịch sử nghiên cứu cũ (audit, measurement) nằm ở docs/history/, không nằm ở đây.
