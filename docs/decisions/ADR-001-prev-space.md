# ADR-001 — Merge theo không gian ID của snapshot (prev-space)

- Trạng thái: Accepted (đã cài live, wrapper v9.10-reggate)
- Ngày: 2026-12-11
- Liên quan: [ARCHITECTURE mục 3b](../ARCHITECTURE.md), [UPDATE-COMPILER mục 1](../UPDATE-COMPILER.md)

## Bối cảnh

Compiler cấp phát ID **theo generation**, không theo nội dung: hai lượt full compile cùng một nguồn cho ra các ID custom khác nhau. Muốn sửa một file rồi chỉ biên dịch lại phần đã đổi (iso-compile) mà vẫn cho editor chạy được, wrapper phải dịch toàn bộ ID của bản iso về đúng **không gian ID của snapshot trước đó** (prev-space) rồi mới chép ra thư mục đích — vì mọi thứ ngoài graph đã sửa (editorGen, các graph không đổi) vẫn đang sống trong không gian cũ.

## Quyết định

- Paired-walk ghép cặp iso ↔ prev theo **thứ tự + tên đã resolve**, không tin ID thô của iso.
- Registry nhỏ (< 100000: sigtype/vartype/defparam, TypeID, ReturnType nhỏ) được coi là **identity** giữa hai thế hệ.
- ID tự đặt ≥ 100000 (ReturnType custom, event custom) được phép trôi nhưng phải khớp **tên** đã resolve (qua assemblies của từng thế hệ); không resolve được hoặc resolve lệch tên → cổng `unmapped`/name-mismatch chặn và rơi xuống full compile.
- Sau merge thành công, restore editorGen **của snapshot** đè lên bản editorGen mới sinh — vì registered script và mọi tham chiếu ngoài graph đã sửa thuộc không gian prev.

## Hệ quả

- Mọi verdict `fallback-*` đều kết thúc bằng full compile đúng generation: sai lệch chỉ tốn thời gian, không tạo output trộn không gian.
- Giả định "stable registry" trở thành điểm giòn có tên: nếu compiler đổi ngưỡng 100000 hoặc làm trôi registry nhỏ, phải đo lại đa thế hệ và rà `mergeFromIso` (xem [UPDATE-COMPILER](../UPDATE-COMPILER.md)).
- Thứ tự `Variables`/`Rules` không ổn định buộc pairing theo tên/khoá chuẩn hoá cho các không gian đó — không được đổi sang pairing theo vị trí thuần.

## Bằng chứng

Đo lường Pha 1, 3 full compile cùng nguồn (genC/genD/genE), 280 graphs, 840 cặp graph (mục 1 của [PHASE1-2-MEASUREMENT](../measurements/PHASE1-2-MEASUREMENT.md)):

| Tính chất                                      | Kết quả                                                |
| ---------------------------------------------- | ------------------------------------------------------ |
| `VarDef.TypeID` theo tên biến                  | 8124/8124 (100%)                                       |
| `DefParam` Type/OutType theo tên hàm           | 12606/12606 (100%)                                     |
| `Func.Type` định nghĩa theo tên hàm            | 12606/12606 (100%)                                     |
| Thứ tự `SubCallerData` (name+id) theo từng hàm | 12606/12606 (100%)                                     |
| `ReturnType` registry nhỏ (< 100000)           | 6783/6783 (100%)                                       |
| `ReturnType` custom (≥ 100000)                 | 5805/5823 (99,69%), trôi đúng 6 hàm thuộc 3 kiểu logic |
| `Rule.EventType` đa tập/graph                  | 729/840 (86,79%), trôi ở custom events                 |
| Thứ tự `Variables` (tên biến)                  | 347/840 (41,31%)                                       |

Manifest giữa 3 thế hệ: `ElementEnumValueIDs`, `ForceExportScripts`, `GraphID2Path`, `ModuleDepend` bằng nhau tuyệt đối; `ScriptDepend` chứa ID theo thế hệ nên khác. Giới hạn ghi rõ ở mục 4 đo lường: các bất biến này có thể khác ở bản dựng compiler khác, và mọi cổng hiện tại đều fallback an toàn nếu bất biến bị phá vỡ.
