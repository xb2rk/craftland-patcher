# ADR-002 — Stub-serve mặc định bật, bỏ heuristic ngưỡng closure

- Trạng thái: Accepted (đã cài live qua v9.9-nocap / v9.10-reggate)
- Ngày: 2026-12-11
- Liên quan: [ARCHITECTURE mục 3d–3e](../ARCHITECTURE.md), [fccompile-wrapper/README.md](../../fccompile-wrapper/README.md)

## Bối cảnh

Đường merge đầu tiên iso-compile **toàn bộ closure** của file đã sửa. Đường cong closure → thời gian iso (Pha 2) cho thấy chi phí ~0,11s/graph ở vùng lớn: sửa file hub (closure 188–227) tốn 20–25s iso-compile, ngang full compile (~31–34s), và nếu cổng sau iso từ chối thì tổng thành iso + full (~56s) — tệ hơn không merge. Các ngưỡng cứng/động theo closure đều là heuristic có vùng biên khó dự đoán.

Cắt closure theo chiều sâu bị chứng minh không dùng được (depth-1 thiếu file tầng 2, depth-2 thiếu file tầng 3 — compiler resolve import truyền tệp và đòi mọi file đích tồn tại, mục 10 đo lường). Hướng còn lại là **stub hoá dependency**: chỉ biên dịch file đã sửa thật cùng các stub chữ ký của dependency.

## Quyết định

1. Sinh stub của dependency bằng cách cắt thân hàm, giữ signature, pad dòng trắng để member giữ đúng số dòng gốc (`stubgen.go`/`makeStubGen`; `normMemberID` bỏ `:line:col` khi so khớp).
2. Output stub đi qua **nguyên bộ cổng ngữ nghĩa** của đường chính (paired-walk theo không gian ID, interface, manifest…) rồi mới merge/serve; mọi nghi ngờ đều rơi xuống full-iso dự phòng, rồi full compile.
3. Stub-serve **mặc định bật** từ v9.4; tắt bằng `FCC_STUB_SERVE=0`. Mẫu stub không bao giờ nạp vào thống kê iso của đường full.
4. Khi stub thất bại vì lý do ngữ nghĩa (interface-changed, pair-unstable, name-mismatch, conflicts, unmapped, manifest-*, transform-*) hoặc lỗi nằm trong chính file đã sửa/thiếu file do import mới, **bỏ qua full-iso** và rơi thẳng xuống full compile (v9.5) — vì file đã sửa được biên dịch thật ở cả hai đường nên full-iso cho cùng verdict.
5. Gỡ hoàn toàn heuristic ngưỡng: closure cap động và trần số file sửa đồng thời bị xoá ở v9.9-nocap. Trường hợp xấu nhất còn lại (stub fail không do ngữ nghĩa + closure lớn) chỉ tốn thêm một lượt iso-compile.

## Hệ quả

- Độ phủ merge không còn phụ thuộc closure; latency sửa file hub qua đường stub đo được 2,6–4,4s compile (thay vì 20–25s iso đầy đủ).
- Rủi ro stub còn lại đã biết và được ghi rõ trong đo lường: tương đương memberID `path:line:col` ở runtime chưa có lượt editor thật cho output stub-served (mục 14/16); các cổng hiện tại là lưới an toàn cho mọi nghi ngờ.
- Probe shadow (`FCC_STUB_SHADOW=1`) giữ lại làm công cụ đối chứng offline: tự kiểm tra canonical stub-iso vs full-iso, không serve kết quả stub.

## Bằng chứng

- Ma trận shadow (mục 13): 5 lượt đều PASS đường chính và `stubCanon=true` — ZombieVisual closure 14 (iso 1,7s / stub 0,7s), Leaderboard 72 (6,8s / 1,6s), Changelog 188 (19,9s / 2,6s), GardenInteraction 4 (0,4s / 0,4s), DebugUtils 227 (23,9s / 3,4s).
- Ma trận serve-mode (mục 14): Changelog PASS stubSec 2,9s wall 6,3s; DebugUtils PASS stubSec 3,4s; lỗi cú pháp trong dependency → stub fail → full-iso fail → full exit 1 đúng kỳ vọng, stats không bị nhiễm mẫu thất bại.
- Bỏ qua full-iso (mục 15, case K1): thêm biến mới vào Changelog → `fallback-interface-changed`, `stubSkipFullIso=true`, không có isoSec, wall 44,2s thay vì ~64s nếu chạy cả full-iso.
- Gỡ ngưỡng (mục 18): sửa 15 file đồng thời PASS stub 8,7s (`changedN=15`, trước đây bị trần 12 chặn); 16 thay đổi PASS stub 10,1s.
- Probe sửa thân hàm (mục 17): đổi giá trị mặc định/đổi tên tham số/đổi literal PASS qua stub; thêm/xoá hàm thành viên, thêm lời gọi/biến cục bộ mới → fallback an toàn xuống full compile.