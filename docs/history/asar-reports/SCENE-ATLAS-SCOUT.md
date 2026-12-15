# Scout Scene + Assets/Atlas (2026-12-11)

Phạm vi: hai project thật PlantsVsZombiesFCC + PlantsVsZombiesFCC-ui-sync-qa (D:\Craftland Projects),
Craftland Studio (Electron + Unity WASM EditorApp), log FE hôm nay (%APPDATA%\FE\logs\2026_12_11.log).

## Kiến trúc liên quan

- Editor = Electron shell (app.asar, main process có cache-server) + Unity WebGL EditorApp.wasm (46,8MB).
- Main process chạy một Node HTTP server (port động, vd 57313) phục vụ file trong Cache/Temp của project:
  mỗi request đọc toàn bộ file từ đĩa rồi ghi Buffer, không có Cache-Control/ETag (background.js).
- Renderer đẩy resource sang Unity bằng SendMessage; payload chuỗi >1MB bị cắt lát đồng bộ 1MB/lát (sendLargeMsg).
  Mỗi lần gửi đều console.warn một dòng (nguyên nhân flood log). Một số vòng đọc file là await tuần tự trong for (js/6907 loadData).
- Atlas do Utilities\image_merge.exe đóng gói + PVRTexToolCLI.exe mã hóa PVR. Mỗi atlas: merged_image.png 2048x2048 + PVR/Pck cho Android/iOS/WebGL dưới Cache/Atlas/a-*/.
- Scene: Assets/Scene/MainScene.scene là JSON pretty-print 2,8MB (82.508 dòng), 813 entity, 950 tham chiếu file ngoài, cuối file có comment tag phiên bản FE.

## Định lượng từ log phiên 2026-12-11 (bắt đầu 10:41:52)

- load cache (main process phục vụ file Cache): 1691 request.
- Send UpdateResourceByData to Unity: 2188 lần, phần lớn là texture/material/audio đính kèm URL localhost theo từng cache-dir (dir a6hksz... 254 lần, zc1o... 134 lần - các gói lớn bị tách nhỏ nhiều file).
- Missing-script warnings: 1350 dòng (prefab avatar built-in của GameApp thiếu script COW.* trong EditorApp) - tốn IO ghi log mỗi lần mở editor, không phụ thuộc project.
- MapLoadingProgress: 1107 dòng. Khoảng trống lớn lúc Run: 10:46:07 MapLoadingProgress -> 28,9s im lặng -> tiếp tục đẩy resource -> 10:46:59 load Atlas/*.pck; tổng pha map-load khoảng ~50s (cộng dồn các lần push).
- fccompile trong phiên: 4 lần (wrapper v9.9 đã chạy thật; không thuộc phạm vi scout này).

## Quy mô dữ liệu

- Assets (project chính): 4309 file, 125,6MB; trong đó .meta 2306 file, .fbx 216 (39,1MB), .fab 2 (30,5MB, gồm stdlibrary.fab 26,8MB), .png 717 (18,1MB), .prefab 333, .scene 1.
- Cache (project chính): 9891 file, 407MB; .pvr 2139 file / 233MB. QA: 341MB.
- Temp (project chính): 411MB / 16174 file, gồm Profiler 186MB, PackageHistory 82MB, report_decoded.json 23,6MB, .fcsymbolcache.json 12,8MB, cùng nhiều thư mục probe cũ của user.
- Atlas main: 7 tập / 103,8MB; QA: 4 tập / 56MB. Đầu vào mỗi tập 13-159 sprite (tổng ~8MB). Tập a-3xa8 (23/11) có 5 đường dẫn sprite đã mất - là thế hệ icon cũ (effect_*) đã bị thay bởi a-7efm (08/12, icon_*_up); không tìm thấy tham chiếu tới id này trong Assets dạng text (.ui/.prefab/.scene/.json/.meta/.fcg/.mat) nhưng cơ chế tham chiếu atlas dùng fileId nên chưa kết luận tuyệt đối.
- Cache orphan theo đầu .info gốc: 0/209 (mọi cache entry gốc còn tồn tại) - dọn cache diện rộng không đáng làm.

## Đề xuất tối ưu (xếp theo ROI / rủi ro)

1. Antivirus exclusion cho D:\Craftland Projects + thư mục cài Studio (cần quyền admin, người dùng duyệt).
   Lý do: hàng nghìn file nhỏ được mở lặp lại bởi cache-server + Unity fetch + compiler; quét real-time là chi phí ẩn lớn nhất có thể loại bỏ từ ngoài editor. Đo A/B bằng cách mở editor lạnh trước/sau.
2. Cách ly atlas cũ a-3xa8 + dọn Temp rác (Profiler/PackageHistory/các report probe) - di chuyển vào thư mục quarantine thay vì xoá thẳng, khôi phục được.
   Kỳ vọng: giảm diện tích quét/đọc thừa; rủi ro thấp vì editor tái sinh cache khi cần (chậm một lần đầu nếu nhầm).
3. Vá app.asar trong sandbox trước khi cài: (a) thêm Cache-Control immutable + ETag cho cache-server để WASM tái sử dụng file đã nạp; (b) tắt/bớt console.warn Send UpdateResourceByData; (c) song song hoá các vòng await đọc file tuần tự (có giới hạn đồng thời).
   Đây là điểm nghẽn kiến trúc thật (2188 lượt đẩy + 1691 lượt đọc file nhỏ). Cần nghiệm thu bằng editor bản sao + so sánh log trước/sau; chỉ cài live sau duyệt riêng.
4. Không đáng làm: minify MainScene.scene (parse JSON 2,8MB không phải nút cổ chai), dọn .meta (đặc thù editor), sửa warning missing-script (thuộc GameApp built-in, ngoài project).

## Giới hạn của đợt scout

- Không khởi động thêm instance editor (phiên đang chạy của user) nên chưa có số đo A/B lạnh; các con số thời gian suy từ timestamp log một phiên có xen hành động user/MCP.
- Chưa bóc toàn bộ vòng gửi trong renderer (mới mẫu loadData ở js/6907) - trước khi vá cần trích đúng các vòng lặp trong editorview.fb057455.js / common~GD.
