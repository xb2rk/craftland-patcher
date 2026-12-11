# Kịch bản nghiệm thu Tầng 3 (skip .pck theo SHA1) — cho lượt chạy editor tiếp theo

Điều kiện tiên quyết:
- Chỉ chạy trên BẢN COPY project trong temp/sandbox (không chạy trên project gốc nếu chưa có backup Cache).
- Đóng hoàn toàn Studio đang mở trước khi thay `app.asar` (không đổi asar khi process đang giữ file). Instance sandbox hiện do người dùng giữ — agent chính phối hợp thời điểm, không tự mở thêm Studio.
- Giữ sẵn `app.asar` Tầng 1 tại `subagents2\asar-patched\app.asar` làm đường lui (rollback = copy đè lại; lượt Run stock đầu tiên sẽ tự xoá `Cache\packages` kể cả sidecar).

## Vòng 0 — cài đặt & baseline
1. Backup `Cache\packages` + `Cache\Atlas` của project copy (tuỳ chọn, để đối chiếu).
2. Thay `resources\app.asar` của instance sandbox bằng `subagents2\atlas-tier3\app.asar` (sha256 `64f3faf149290947e5acdada0e74988b25dd01b24d8a5bee056596885b6556cc`).
3. (Tuỳ chọn) Snapshot trước khi chạy: `.\list-mtimes.ps1 -ProjectPath <COPY> -Mode Snapshot -Out .\pre-tier3.csv` — các file cũ chưa có sidecar là bình thường.

## Vòng 1 — ghi đủ sidecar
Mở project copy, Run 1 lần. Kỳ vọng:
- Mọi file trong `Cache\packages\<uuid>\{Android,Ios,WebGL,Client,NotWebGL,Server}` có file kề `<tên>.fp.json`; `Cache\Atlas\<id>\{Android,Ios,WebGL}.pck` có kề `.pck.fp.json`; server package `<NamespaceId>.server\Server` có `Server.fp.json`.
- Snapshot: `.\list-mtimes.ps1 -ProjectPath <COPY> -Mode Snapshot -Out .\round1.csv`
- Game vào chơi được; log editor không có `[tier3] sweep Cache/packages failed`, không lỗi import `.fp.json`.

## Vòng 2 — không sửa gì -> không đổi .pck nào
Run lại (không sửa asset/scene). `.\list-mtimes.ps1 -ProjectPath <COPY> -Mode Compare -Base .\round1.csv`
Kỳ vọng: `SUMMARY ... changed=0 added=0 deleted=0`. (Thêm ADDED cho phép duy nhất: file mới của pha preview/asset khác ngoài packages/atlas nằm ngoài phạm vi kê của script nên không xuất hiện.)

## Vòng 3 — sửa đúng một texture/material
Sửa một texture (hoặc material) thuộc đúng một package, lưu, Run.
Compare với round1 (hoặc snapshot sau vòng 2): CHANGED chỉ gồm (các) file platform của package chứa item đó (+ sidecar tương ứng), cộng file atlas liên quan nếu là sprite/atlas. Mọi package khác giữ nguyên mtime. Sau đó snapshot lại `round3.csv` làm baseline cho vòng 4.

## Vòng 4 — sửa tay 1 byte trong một .pck cũ -> tự ghi lại đúng file đó
Chọn một file `Cache\packages\<uuid>\<platform>` từ vòng 1/2, flip 1 byte (giữ nguyên sidecar), Run.
Compare với `round3.csv`: CHANGED đúng file đó (+ sidecar của nó nếu idx/hash sidecar được ghi lại do ghi file mới — nội dung file khôi phục deterministic nên outSha1 không đổi, sidecar có thể không đổi mtime). Các file còn lại unchanged. Chạy thêm Vòng 5 (Run lại, không sửa) để khẳng định changed=0 trở lại.

## (Tuỳ chọn) Vòng 6 — sweep package lỗi thời
Gỡ tham chiếu toàn bộ một package đã đóng gói ở vòng 1 (xoá resource khỏi scene), Run: thư mục `Cache\packages\<uuid-đó>` bị sweep xoá; các package còn lại giữ nguyên.

## Lệnh mẫu (PowerShell, từ thư mục này)
> powershell -NoProfile -ExecutionPolicy Bypass -File .\list-mtimes.ps1 -ProjectPath "D:\...\ProjectCopy" -Mode Snapshot -Out .\round1.csv
> powershell -NoProfile -ExecutionPolicy Bypass -File .\list-mtimes.ps1 -ProjectPath "D:\...\ProjectCopy" -Mode Compare -Base .\round1.csv