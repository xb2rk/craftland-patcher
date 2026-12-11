# ADR-003 — Registration gate chặn HIT/MERGE khi lệch generation đăng ký

- Trạng thái: Accepted (đã cài live, wrapper v9.10-reggate `25917d62...`)
- Ngày: 2026-12-11
- Liên quan: [ARCHITECTURE mục 3a](../ARCHITECTURE.md), [TROUBLESHOOTING mục 1](../TROUBLESHOOTING.md), [acceptance/RUNBOOK.md](../../asar-patches/acceptance/RUNBOOK.md)

## Bối cảnh

Trên project QA, wrapper PASS ở các lượt 11:00/11:05 nhưng game báo **không có prefab nào được đăng ký** và thiếu script đăng ký; compiler thật chạy một mình thì bình thường. Nguyên nhân gốc (mục 19 đo lường): hậu tố của `EDITOR_GEN_RESOURCE_REGISTERATION_ID...` được tái suy từ tập asset đăng ký hiện tại và **đổi theo generation** (snapshot cũ `e6ghyqsjh` vs mới `b9i45r6yk`). Wrapper serve cho Unity graph cũ trong khi export/compile đã dùng suffix mới nên Unity không tìm thấy script đăng ký. Cổng sẵn có `egenFingerprint` không bắt được vì file symbol trên đĩa chưa kịp cập nhật.

## Quyết định

Thêm chốt `regGateOK` chặn **cả HIT lẫn MERGE-SERVE** khi một trong hai điều kiện sau đúng:

1. Hậu tố của `EDITOR_GEN_RESOURCE_REGISTERATION_ID...` trong `EditorGenSymbol.json` của snapshot khác của editorGen hiện tại.
2. `RegHash` — hash nội dung các file `.prefab`/`.ui`/`.scene`/`.fab` — khác giá trị ghi trong `meta.json` của snapshot.

Snapshot cũ chưa có `RegHash` bị coi là lệch (chủ ý): bắt buộc một lượt full compile để thiết lập lại trường này.

Ở phía vận hành asar, cổng suffix của acceptance chạy trước mỗi lần Run bằng `check_logs.py --project`, đối chiếu suffix ở ba nơi trên đĩa (editorGen, blob compiled, `FEUserLevelData.bytes` primary). Chỉ `VERDICT: MATCH` mới được Run; không sửa tay suffix trong bất kỳ file nào để "ép khớp".

## Hệ quả

- Chạm vào bất kỳ file prefab/UI/scene nào cũng buộc full compile — chậm hơn có chủ ý, đổi lại không bao giờ trộn generation đăng ký.
- Mọi lượt đầu sau khi nâng wrapper đều trả giá một lần full compile cho snapshot cũ thiếu `RegHash`.
- Gate dựa trên hai tín hiệu độc lập (suffix trong JSON + hash nội dung asset) nên một tín hiệu trễ cập nhật không còn lọt lưới như vụ việc 11:00/11:05.

## Bằng chứng

- Thực nghiệm sandbox (mục 19, `reggate_test.py`, cache riêng `localappdata-reggate1`): R0 baseline lưu `RegHash 06262248ce38`; R1 sửa `.fcg` thường → PASS stub 3,4s; R2 chạm 1 file `.prefab` → full compile 35,4s và `RegHash` đổi thành `da1869b9b558`; R3 sửa `.fcg` tiếp → PASS stub 3,6s; R4 giả lập đổi suffix trong `EditorGenSymbol.json` → full compile 32,5s.
- Bài học vận hành: cổng suffix ba nơi trong [RUNBOOK mục 3](../../asar-patches/acceptance/RUNBOOK.md), gồm cả việc coi các biến thể `Temp\\Build|Release|Prebuild\\FEUserLevelData.bytes` là `stale-info` (snapshot đóng gói cũ, không làm fail cổng) và primary là `Temp\\Debug\\FEUserLevelData.bytes`.