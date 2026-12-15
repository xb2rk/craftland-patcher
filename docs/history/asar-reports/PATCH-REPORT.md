# Patch cache-server/resource-push (sandbox, 2026-12-11)

## Phạm vi

- Nền: app.asar stock đang cài (sha256 d3105967bad905d2..., mtime 2026-10-23 - chưa từng bị vá trên live).
- Đầu ra sandbox: subagents2/scene-atlas-patch/app.asar (sha256 5b11d1a5..., +1261 byte so với stock).
- Repacker: kiểu atlas-tier3/repack_asar.py, tự kiểm chứng bản dựng-unchanged khớp stock byte-for-byte (đệm header bằng 0x00 như stock).
- Kiểm chứng: parse lại đủ 625 leaves khớp; node --check đạt cho cả 4 file đã vá (Node v26.12.1).

## Nội dung vá

1. background.js - CacheServer (main process):
   - RAM cache theo đường dẫn tuyệt đối, TTL 60s, trần 4096 entry (clear khi quá), chỉ áp dụng cho file được phục vụ từ Cache/.
   - Header Cache-Control immutable (max-age 1 năm) + ETag theo độ dài cho cùng nhóm Cache/.
   - Loại trừ khỏi cả hai cơ chế: /ld/, /cache/, /temp/, /packages/ (ghi đè tại chỗ mỗi Run) và loại trừ /atlas/ khỏi immutable (giữ TTL RAM trong phiên).
   - Lý do an toàn: thư mục Cache/<hash> là content-addressed; file thay đổi nội dung sẽ đổi đường dẫn.
2. js/common~E.09b29c2c.js + js/gameview.ca581945.js: bỏ console.warn per-resource trong Message("UpdateResourceByData").
   Log phiên 2026-12-11 ghi 2188 dòng warn này.
3. js/6907.2ccb9400.js (BUSPreview loadData): đọc song song các file mesh (.~@FFFUB/.~@FFSKIN) bằng Promise.all thay vì await tuần tự trong vòng lặp.
   Thứ tự push vào projectLoads thành thứ tự hoàn thành - vô hại vì tiêu thụ theo uuid khi unload.

## Các vá cũ - đánh giá lại

- atlas Tier-1 (subagents2/asar-patched/app.asar, b4b6015d...): song song hoá gzip trong Ie.Export (chunk common~EGD).
  Bench standalone: gzip 165MB payload từ ~1,4-1,9s xuống ~0,5-0,7s, output byte-identical. Đụng đúng pha Run/package.
- atlas Tier-3 (subagents2/atlas-tier3/app.asar, 64f3faf1...): skip ghi lại .pck khi fingerprint sidecar khớp, kèm sweep package lỗi thời.
  Đây mới là đòn lớn cho Run (mỗi Run stock đều xoá Cache/packages rồi gzip+ghi lại toàn bộ). Chưa từng nghiệm thu live; kịch bản ở atlas-tier3/ACCEPTANCE.md.
- scene-patch (subagents2/scene-patch/): thiết kế COW thay cloneDeep 23,6MB trong Dt.split + gzip một lần dùng chung write/upload.
  Mới dừng ở patch-sim trên payload thật (cloneDeep 199ms vs COW 2,8ms cô lập), chưa áp vào chunk, chưa có asar.
- Cả ba đều không đụng pha mở editor lạnh (1.691 lượt load cache + 2.049 lượt đẩy resource trong log hôm nay) - phần đó do patch đợt này phụ trách.
- Live app.asar vẫn stock nguyên bản: chưa patch nào từng lên bản thật.

## Còn lại / hướng tiếp theo

- Gộp một ứng viên duy nhất: stock + Tier-3 (EGD) + patch đợt này (background/common~E/gameview/6907) + áp scene COW vào common~E (vùng Dt.split, không chồng vùng Message warn).
- Atlas: đổi tên/di chuyển sprite = đổi đầu vào atlas = pack lại 2048 + mã hoá PVR 3 nền tảng. Mã hoá PVR song song theo nền tảng là việc phía editor (image_merge/PVRTexToolCLI), chưa có cách ngoài an toàn.
- Lọc log missing-script (1350 dòng/phiên từ Unity) tại tầng relay của renderer - lợi ích IO nhỏ, làm kèm đợt gộp nếu tiện tay.
- Các vòng await tuần tự khác trong editorview/common~GD (đọc mesh/anim) - cần trích từng vòng và đo trước khi vá hàng loạt.

## Quy trình thử live (khi được duyệt riêng)

1. Đóng hẳn Studio. Backup app.asar gốc thành app.asar.stock-d3105967.
2. Thay bằng ứng viên, mở editor, so log: số dòng load cache (kỳ vọng giảm mạnh ở lần mở thứ hai nhờ HTTP cache),
   thời gian từ launch tới MapLoadingProgress đầu tiên, và độ dài các khoảng trống thời gian lớn.
3. Rollback: copy lại file backup.
