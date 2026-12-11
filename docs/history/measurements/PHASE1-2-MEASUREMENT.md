> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Pha 1 + Pha 2 — Đo lường tính xác định của compiler và kinh tế học closure

Ngày: 2026-12-10. Phạm vi: sandbox thuần (wrapper-test/projUi + thư mục code-phase2). Bản thật không bị đụng: fccompile_external.exe vẫn là v9 56E874ED444422FF (kiểm chứng lại cuối phiên đo).
Sản phẩm đo: genC/genD/genE (3 full compile cùng nguồn), phase12_ext.py, phase12_iso.py, phase12_libs.py, wrapper-src-cap300 (biến thể sandbox ngưỡng 300, SHA C512B72139A4B0C5), localappdata-cap300 (shadow log end-to-end).

## Pha 1 — Bản đồ tính xác định (3 thế hệ, cùng nguồn, 280 graphs)

So sánh từng cặp C-D, C-E, D-E rồi cộng dồn (840 cặp graph):

| Vị trí / tính chất | Ổn định | Ghi chú |
|---|---|---|
| VarDef.TypeID (theo tên biến) | 8124/8124 (100%) | Registry nhỏ 1..379 |
| DefParam Type/OutType (theo tên hàm) | 12606/12606 (100%) | |
| Func.Type định nghĩa (theo tên hàm) | 12606/12606 (100%) | User funcs phần lớn là 1011 |
| Func.Type toàn bộ call site (đa tập/graph) | 840/840 (100%) | |
| Thứ tự SubCallerData (name+id, theo từng hàm) | 12606/12606 (100%) | Cơ sở cho ghép cặp lai theo thứ tự |
| Thứ tự Functions (tên hàm) | 840/840 (100%) | |
| ReturnType registry nhỏ (<100000) | 6783/6783 (100%) | |
| ReturnType custom (>=100000) | 5805/5823 (99,69%) | Trôi đúng 6 hàm thuộc 3 kiểu logic |
| Rule.EventType (đa tập/graph) | 729/840 (86,79%) | Trôi ở custom events |
| Thứ tự Rules (tên caller) | 767/840 (91,31%) | Ghép rule phải theo khoá chuẩn hoá, không theo thứ tự |
| Thứ tự Variables (tên biến) | 347/840 (41,31%) | Compiler xáo thứ tự phát sinh biến; ghép theo tên không bị ảnh hưởng |

6 hàm có ReturnType trôi (3 kiểu logic do compiler sinh, không có định nghĩa trong assemblies — đúng nhóm both-unknown):
- RollRarity (ZombieModel.fcg): 100454 / 100861 / 100807 qua C/D/E
- GetActivePrimary (Client_HudManager, Server_HudManager): 100446 / 100853 / 100799
- GetActiveModal (Client_HudManager, Server_HudManager) và _ResolveConsumableWarningModal (Server_UIContextActionsV2): 100447 / 100854 / 100800

Manifest giữa 3 thế hệ: ElementEnumValueIDs, ForceExportScripts, GraphID2Path, ModuleDepend bằng nhau tuyệt đối; ScriptDepend khác (chứa ID theo thế hệ). StringCollection.json không xuất hiện trong compiled của cả 3 thế hệ (cổng kiểm tra file này hiện ngủ ở project này).

Thí nghiệm Libraries (Leaderboard closure 72, iso staging dựng thủ công mô phỏng serve.go): có và không có Libraries/fcconfig đều exit 0, cùng tập file (74), thời gian như nhau trong lần đo lặp (7,64s so với 7,65s). Byte-diff 50/74 file (68%) — đối chứng cùng cấu hình giữa hai thế hệ full compile khác nhau 73,4-75,2% số file, nên mức khác biệt này nằm trong nhiễu cấp phát ID theo thế hệ, không phát hiện được ảnh hưởng riêng của Libraries ở graph này. Giới hạn: sandbox TweenEngine không có đoạn cast as entity<Entity> như bản live ở vụ 16:45 nên không kết luận được cho trường hợp đó; mirror Libraries chỉ tốn ~0,02-0,4s staging nên giữ nguyên như bảo hiểm rẻ.

## Pha 2 — Đường cong closure -> thời gian iso-compile

Iso staging dựng thủ công giống serve.go (closure sources + toàn bộ .fcc/.fcgt + egen + Libraries + fcconfig + root streams), đo riêng thời gian compile:

| File | Closure | Stage lõi | Stage Libraries | Iso compile | Số file output |
|---|---|---|---|---|---|
| FeatureFlags | 3 | 0,06s | 0,02s | 0,41s | 12 |
| Client_ZombieVisual | 14 | 0,06s | 0,02s | 1,48s | 21 |
| LiveOpsMetrics | 21 | 0,08s | 0,02s | 2,52s | 25 |
| Server_UIWorldLeaderboard | 72 | 0,18s | 0,02s | 6,47s | 74 |
| Server_UIChangelog | 188 | 0,36s | 0,02s | 20,37s | 189 |
| Server_DebugUtils | 227 | 0,37s | 0,02s | 24,64s | 228 |

Full compile tham chiếu cùng máy: 30,9-33,9s (genC/D/E), baseline end-to-end qua wrapper 34,9s.

End-to-end với biến thể ngưỡng 300 trong sandbox (cache riêng localappdata-cap300): baseline 35,8s; sửa 1 comment trong Changelog -> PASS, wall 23,1s (isoSec 20,5, closure 188, transformed 1). Chi phí ngoài iso-compile (staging + paired-walk + transform + copy-out + manifest) khoảng 2,5s cả ở closure 72 (Leaderboard PASS wall 10,5s so với iso 8,1s ở các vòng trước) lẫn 188.

Mô hình hoá: isoSec xấp xỉ 0,11s/graph ở vùng closure >= 72 (72: 0,090/graph; 188: 0,108/graph; 227: 0,109/graph). Tổng thời gian merge kỳ vọng = isoSec + ~2,5s.

## Kết luận và khuyến nghị ngưỡng

- Closure 188: merge ~23s so với full ~33s — tiết kiệm ~10s (30%) khi PASS. Nếu PASS thất bại ở khâu sau iso (conflict/gate) thì tổng ~56s, tệ hơn full 23s. Mẫu hub PASS hiện có n=1 (Changelog sandbox) + các PASS closure nhỏ n nhiều.
- Closure 227: merge kỳ vọng ~27s so với full ~33s — tiết kiệm ~18% nhưng phạt khi trượt cao hơn; EV âm trừ khi tỉ lệ PASS rất cao.
- Khuyến nghị: nâng ngưỡng cứng 80 lên **190** (điểm mà isoSec còn dưới ~65% fullSec hiện tại), kèm chú thích công thức suy ra (0,6 * fullSec / 0,11s-per-graph) ngay trong code để lần sau hiệu chỉnh khi fullSec thay đổi theo quy mô project. Không khuyến nghị ngưỡng động đọc shadow-log: thêm độ phức tạp và bề mặt lỗi cho lợi ích biên nhỏ so với hằng số có dẫn chứng số liệu.
- Theo dõi sau khi áp dụng: tỉ lệ fallback-after-iso ở các lượt sửa file hub (isoSec đã tốn nhưng verdict fallback) trong shadow-log; nếu tỉ lệ này cao thì hạ ngưỡng về 120-140.

## Giới hạn của phép đo

- Pha 1 dùng 3 thế hệ cùng một trạng thái nguồn của bản sao sandbox; các bất biến có thể khác ở bản dựng compiler khác — toàn bộ cổng hiện tại (unknown-field, name-gate, unmapped) đều fallback an toàn nếu bất biến bị phá vỡ.
- Pha 2 n=1 cho mỗi kích thước closure ở tầng end-to-end (điểm 188); đường cong isoSec gồm 6 điểm độc lập.
- Thí nghiệm Libraries không tái tạo được đoạn code cast của bản live; giữ mirror như bảo hiểm.


## 9. Triển khai ngưỡng động (v9.1) và kiểm chứng sandbox

Người dùng chọn phương án ngưỡng động theo fullSec. Triển khai trong wrapper-src (chưa cài live):

- File stats.json trong cache root duy trì hai EMA: FullEmaSec (mỗi full compile thành công, alpha 0,35) và PerGraphEmaSec (mỗi iso-compile thành công, mẫu = isoSec/closure). Mặc định trước khi có mẫu: 33s và 0,11s/graph (số đo Pha 2).
- closureCapFor: cap = (0,72 * FullEmaSec - 2,5) / PerGraphEmaSec, kẹp trong [80, 260]. Hằng số suy từ Pha 2: tổng thời gian merge ước tính (iso + overhead cố định ~2,5s) phải dưới 72% full compile tham chiếu.
- Gate ghi vào shadow-log: closureCap, fullRefSec, perGraphSec của từng lượt merge.
- wrapperVersion đổi thành v9.1-adaptivecap. Binary ứng viên: 19B07D2489AC2564 (sandbox release đã khôi phục về v9 56E874ED sau test).

Kiểm chứng sandbox (cache riêng localappdata-v91):

| Vòng | Kịch bản | Cap tính được | Kết quả |
|---|---|---|---|
| A1 | Baseline | — (FullEma=28,7s sau 1 mẫu) | baseline-stored 29,7s |
| A2 | Sửa Leaderboard (closure 72) | 165 | PASS 8,6s (iso 6,3s); PerGraph EMA cập nhật 0,11 -> 0,0875 |
| A3 | Sửa Changelog (closure 188) | 207 | PASS 21,9s (iso 19,4s) |
| A4 | Sửa DebugUtils (closure 227) | 195 | fallback-closure-large + full 29,3s |

Lưu ý vận hành: cap phụ thuộc EMA hiện tại nên thứ tự các lượt sửa ảnh hưởng kết quả ở vùng biên. Với FullEma quanh 25s (máy nhanh/project nhẹ), ước tính cho closure 188 là ~20s tức ~80% full nên cổng sẽ từ chối — đó là chủ ý của hệ số 0,72 (chỉ merge khi lợi ích rõ ràng, tránh phạt iso-rồi-fallback). Hằng số totalRatio nằm trong closureCapFor, chỉnh một chỗ nếu muốn mạo hiểm hơn.


## 10. Quan trắc live sau khi cài v9.1 + phép thử cắt closure theo chiều sâu

Nhật ký live từ 18:08 (người dùng vận hành thật): baseline-stored 18:09:16 (fullSec 24,9 tính cả lưu trữ; thời gian compiler thuần suy ra ~19,5s từ FullEma bước đầu). Hai lượt sửa lớn là Server_DebugGarden + Server_DebugScenarios (18:11:49) và Server_DebugScenarios + Server_ShopManager (18:15:25): closure 226, cap động tính được lần lượt 104 và 126 (FullEma 19,5 rồi 22,9; PerGraph đang ở mặc định 0,11 vì IsoSamples=0 — chưa có lượt iso nào trên live). Cả hai fallback-closure-large rồi full compile (31s và 37s theo đồng hồ editor, gồm overhead ngoài compiler). Đúng công thức: iso ước tính cho 226 graph là ~25s, ngang full compiler thuần ~20-29s nên không có lợi ích để đánh đổi rủi ro trượt-sau-iso.

Phép thử cắt closure theo chiều sâu (sandbox, Changelog): chỉ đưa graph phụ thuộc trực tiếp (9 graph) vào staging -> compiler báo thiếu file Server_UIMerge.fcg (được HudManager import ở tầng 2) và abort; depth-2 (55 graph) vẫn thiếu file ở tầng 3 (Server_FeatureDiscoveryState qua Server_MissionQuery). Kết luận: compiler resolve import truyền tệp và đòi mọi file đích tồn tại; cắt theo chiều sâu thuần không dùng được. Hướng slicing khả thi còn lại là stub hoá dependency (sinh nguồn thay thế chỉ chứa khai báo trích từ compiled của snapshot) — chưa đo, rủi ro sai lệch type-check so với dependency thật.

Ba phương án xử lý tính heuristic của ngưỡng:
1. Bỏ ngưỡng luôn (luôn thử merge): sửa an toàn ở file hub tốn iso ~20-25s + transform khi PASS (tương đương hoặc nhanh hơn full một chút), nhưng khi cổng sau iso từ chối thì tổng thành iso + full (~55s). Đổi tính dự đoán được của latency lấy độ phủ.
2. Nới hệ số 0,72 -> 0,85: với EMA hiện tại (FullEma 27,5s) cap thành ~189 — Changelog-class (187-188) qua được, Debug hub 226 vẫn fallback. Giữ chắn trước phạt iso-rồi-fallback.
3. Nghiên cứu stub-slicing: khả năng iso-compile chỉ còn file đã sửa + stub chữ ký, thời gian ~1-3s kể cả hub; cần chứng minh tương đương ngữ nghĩa với iso đầy đủ trên từng mẫu trước khi dùng thật. Đây là hướng duy nhất trong tầm wrapper có thể tiến gần tới phủ sóng toàn phần không heuristic, nhưng là việc nghiên cứu riêng, không hứa hẹn trước khi đo.
Phương án upstream (ID xác định theo nội dung + cache ở compiler) vẫn là đường bền vững tuyệt đối; bộ bằng chứng đo lường này đã sẵn sàng để đề xuất.


## 11. Vá field17 + nới hệ số 0,85 (v9.2) — triển khai và cài đặt

Bug đã chứng minh ở mục 10 được vá trong wrapper-src: paired-walk bổ sung không gian prop cho field17 trong tham số của các lời gọi Get/SetReplicationData (nhận diện theo tên chứa ReplicationData, đệ quy qua List/Map nhưng reset tại FuncValue), transform remap field17 trong đúng ngữ cảnh đó qua flat[prop] và ghi unmapped khi prop đã biết tên mà không có map; cổng tên Comp.Prop (resolve từ assemblies của từng thế hệ: TypeComp -> tên component qua TypeMap của cùng file assembly, prop qua CmpProps) bắt buộc hai phía khớp hoặc cùng không resolve được đều bị chặn khi một phía resolve được. Giá trị sentinel/literal ngoài tập prop được bỏ qua nguyên vẹn ở cả hai phía (đối chứng prev/full đều chứa cùng 7 giá trị sentinel này).

Kiểm chứng hồi quy trong sandbox (cache riêng localappdata-v92, script phase12_v92test.py): baseline lưu stats (FullEma 38,0s lượt này); sửa ZombieVisual PASS với pairs prop=11 — đúng 11 prop ID đã hỏng trong artifact E3 — và kiểm tra field17 trên compiled được serve: missingNormal=0 (trước vá là 11). Leaderboard PASS; Changelog PASS (iso 26,8s trong điều kiện máy tải cao, cap động 222). Chi tiết stats EMA cập nhật đúng đường.

Đơn vị tổngRatio trong closureCapFor: 0,72 -> 0,85. Binary ứng viên C1703B237D06E62F (wrapperVersion v9.2-field17fix) đã được cài nóng lên bản thật lúc 18:38 ngày 2026-12-10: v9.1 park ở fccompile_external_v91.exe, cache xoá (stats học lại từ mặc định). Chưa có kiểm chứng runtime live cho riêng field17 (cần lượt sửa ZombieVisual thật của người dùng rồi đối chiếu compiled trong Temp của project).


## 12. Vá tổng quát field17 theo ngữ cảnh (v9.3) + cài đặt

Phân loại từ DebugUtils (stub vs full): 2 lá lệch là event ID Notify_PlayerLoadingState / Notify_DebugSessionRestart trong Params[0].field17 của Invoke DispatchEventToEntity (sigtype 153) — cùng cơ chế ID-theo-thế-hệ-trong-int64 như prop nhưng thuộc không gian event. Census field17 trên genC: DefLocalVar mang slot index cục bộ (7041, ổn định theo vị trí), Set/GetReplicationData mang lẫn prop ID (73 khớp prop) và literal int64 của tham số giá trị (âm/sentinel), DispatchEventToEntity (188) và BroadcastCustomEvent (1) toàn bộ khớp event, còn lại là sentinel/literal nhỏ.

Vá trong wrapper: paired-walk và transform nhận diện ngữ cảnh theo tên hàm gọi — ReplicationData -> không gian prop, DispatchEventToEntity/BroadcastCustomEvent -> không gian event; chỉ ghép/remap khi giá trị iso resolve được trong index của thế hệ iso (prop: Comp.Prop, event: tên event từ assemblies), giá trị còn lại (literal, slot, sentinel) truyền thẳng; cổng tên đối xứng như các không gian khác. Vá này cũng sửa một nhược điểm của v9.2: literal int64 trong tham số replication bị paired trước đây có thể bị remap ngược — nay không còn.

Kiểm chứng sandbox (cache riêng localappdata-v93): ZombieVisual PASS với pairs prop=11 và field17 sạch; Server_GardenInteractionTrigger (closure 4, 2 dispatch) PASS với pairs event=1 và tên event trên bản served bằng snapshot trước (Notify_GardenZoneChanged x2, 0 giá trị treo); Leaderboard/Changelog PASS; DebugUtils fallback-closure-large đúng ngưỡng động (cap 200 < 227 ở thời điểm đó). Binary A71BB940D1A68697 đã cài nóng 2026-12-10 (v9.2 park ở fccompile_external_v92.exe), cache xoá.

Stub-slicing: prototype đã chứng minh ở 5 case (Zombie/LiveOps/Leaderboard/Changelog/DebugUtils, compile 0,64-2,71s) nhưng chưa tích hợp vào wrapper ở chế độ shadow — đó là bước tiếp theo trước khi gỡ heuristic cap.

## 13. Tích hợp stub-slicing shadow-only (v9.4 candidate) + ma trận sandbox

Generator stub được port từ prototype Python sang Go (stubgen.go: cắt thân hàm, thân tổng hợp theo witness/mặc định, VarDef bỏ initializer trừ biến không kiểu, pad dòng gốc). Runner shadow trong stubshadow.go: dựng staging stub (file đã sửa thật, dependency .fcg stub hoá, contract/egen/Libraries thật như đường chính), biên dịch, rồi canonical self-check graph đã sửa giữa stub-iso và full-iso (resolve mọi ID sang tên bằng assemblies của từng thế hệ, gồm enum/prop/event). Chỉ chạy khi FCC_STUB_SHADOW=1; không serve kết quả stub, không cập nhật EMA từ mẫu stub. Móc nối trong tryMergeServe ngay sau iso-compile thành công của đường chính.

Ma trận sandbox (cache riêng, env shadow bật) — mọi lượt đều PASS ở đường chính và stubCanon=true:

| Lượt | Closure | isoSec (full) | stubSec | stubCanon |
|---|---|---|---|---|
| ZombieVisual (comment) | 14 | 1,7s | 0,7s | true |
| Leaderboard (chuỗi) | 72 | 6,8s | 1,6s | true |
| Changelog (comment) | 188 | 19,9s | 2,6s | true |
| GardenInteraction (dispatch) | 4 | 0,4s | 0,4s | true |
| DebugUtils (comment) | 227 | 23,9s | 3,4s | true |

Stats sau ma trận: IsoSamples=5 (chỉ mẫu full-iso), PerGraphEma không bị kéo xuống bởi mẫu stub — tách EMA đúng thiết kế. Ứng viên build 268674A451212B8E (chưa cài live; live vẫn v9.3 A71BB940D1A68697).

Tiêu chí gỡ heuristic cap (đề xuất, chưa áp dụng): chuyển stub sang chế độ serve sau cờ môi trường, đo lại đúng ma trận trên — file hub qua đường stub tốn ~3-4s bất kể closure nên cổng cap chỉ còn áp cho đường full-iso dự phòng; mọi nghi ngờ ở cổng paired-walk/interface/name/unmapped đều rơi xuống full-iso rồi full compile như hiện tại. Trước khi gỡ cap cần thêm các mẫu: sửa thân hàm thật (không phải comment), thêm import mới vào file đã sửa, lỗi cú pháp chỉ nằm trong thân hàm dependency, async/out-param ở dependency.


## 14. Serve-mode stub-slicing mặc định bật (v9.4) + cài đặt

Sau khi ma trận shadow đạt (mục 13), stub-slicing được chuyển sang đường serve chính trong wrapper: tryMergeServe thử stub-iso trước (stageAndCompileStub trong stubshadow.go dùng chung với shadow), output stub đi qua nguyên bộ cổng paired-walk/interface/name/unmapped rồi mới merge/serve; bất kỳ thất bại nào ở stub-compile hoặc cổng đều rơi xuống full-iso như trước, rồi full compile. Nhờ vậy cap động chỉ còn áp cho đường full-iso dự phòng — đường chính không còn heuristic theo closure vì chi phí stub-iso đo được 0,4-4,4s trên mọi closure từ 4 tới 227. Tắt đường stub bằng FCC_STUB_SERVE=0. Mẫu stub không bao giờ vào EMA PerGraph (tách bạch theo thiết kế: chỉ full-iso cập nhật IsoSamples).

Ma trận serve-mode sandbox (cache riêng, mặc định bật không đặt env): ZombieVisual PASS stubSec 0,7s (pairs prop=11, field17 sạch), Leaderboard PASS 2,0s, Changelog PASS stubSec 2,9s wall 6,3s, GardenInteraction dispatch PASS với tên event served bằng prev, DebugUtils PASS stubSec 3,4s, AudioManager PASS stubSec 0,6s (closure 1 vốn đã nhanh). Thí nghiệm lỗi cú pháp trong dependency: stub fail ghi stubServeErr, rơi xuống full-iso fail (fallback-isolated-failed) rồi full exit 1 đúng như kỳ vọng; stats FullSamples không đổi sau lượt thất bại này (đã sửa vị trí updateFullStats nằm trước khối if code==0).

Binary C5F01C8B99F21E04 (wrapperVersion v9.4-stubserve) đã cài nóng 2026-12-11 (v9.3 park ở fccompile_external_v93.exe), cache xoá. Kiểm chứng runtime live cho output stub-serve (đặc biệt memberID path:line:col ở các lời gọi liên-file) vẫn cần lượt Run thật của người dùng rồi đối chiếu shadow-log + FE log như các đợt trước.


### Đính chính mục 12/14 về file park _v93 (2026-12-11)

Khi cài v9.4, kiểm tra hash trước khi park cho thấy fccompile_external.exe trên bản thật lúc đó đã là compiler thật (A5D003DD8319, timestamp 2026-10-27 giống hệt .real.exe) — tức wrapper v9.3 đã bị thay thế bởi bản sao compiler thật vào một thời điểm nào đó sau 18:53 ngày 2026-12-10 (cơ chế chưa xác định: editor tự sửa file hoặc thao tác thủ công; wrapper không hoạt động trên live trong khoảng này). File fccompile_external_v93.exe được tạo trong đợt cài v9.4 do đó là bản trùng của compiler thật và đã bị xoá để tránh hiểu nhầm; binary v9.3 nguyên bản không còn được giữ (đường lui về thế hệ field17 là v9.2 ở fccompile_external_v92.exe, C1703B237D06). Nội dung kỹ thuật của mục 12 không thay đổi; chỉ có khẳng định về file park là sai và được đính chính tại đây.

## 15. Bỏ qua full-iso sau khi stub thất bại vì lý do ngữ nghĩa (v9.5 candidate)

Khi đường stub thất bại ở các cổng ngữ nghĩa (interface-changed, pair-unstable, name-mismatch, conflicts, unmapped, manifest-*, transform-*), full-iso sẽ cho cùng verdict vì file đã sửa được biên dịch thật ở cả hai đường — chạy lại full-iso chỉ tốn thêm ~20s ở file hub trước khi rơi xuống full compile. Tương tự, khi stub compile lỗi vì thiếu file (import mới chưa có trong closure của manifest cũ) hoặc lỗi nằm trong chính file đã sửa, full-iso cũng sẽ lỗi y hệt. Hook trong tryMergeServe nay bỏ qua full-iso trong các trường hợp đó (detail stubSkipFullIso=true) và rơi thẳng xuống full compile; các thất bại khác của stub (lỗi sinh stub, thiếu blob) vẫn thử full-iso như cũ.

Kiểm chứng sandbox (cache riêng localappdata-skip1, binary 5D70DEB34EFA3F90 chưa cài live):
- K1 thêm biến mới vào Changelog (đổi interface): verdict fallback-interface-changed, stubSkipFullIso=true, không có isoSec (full-iso bị bỏ qua), exit 0 qua full compile, wall 44,2s (stub ~2,9s + full ~41s lúc máy tải cao) thay vì ~64s nếu chạy cả full-iso.
- K2 thêm import mới (Client_PlantEntity vào Changelog server): stubServeErr ghi FilePathNotExist, stubSkipFullIso=true, verdict fallback-isolated-failed; full compile thất bại với [Error_ClientAndServerScriptRef] — import tổng hợp vi phạm luật client/server của compiler (đã xác minh bằng compile trực tiếp ngoài wrapper), wrapper truyền exit 1 đúng.
- K3 hoàn tác import + sửa ZombieVisual: PASS qua stub như thường lệ.

AudioManager đối chiếu: dependency closure bằng 1 (không phụ thuộc graph .fcg nào khác, dù 63 graph phụ thuộc ngược lại nó), full-iso đo được 0,72s — sửa file này đã nhanh từ trước mọi cơ chế; trường hợp đắt là sửa file *phụ thuộc nhiều* (Changelog 188, DebugUtils 227), và với đường stub chúng tốn 2,6-4,4s compile thay vì 20-25s full-iso.


## 16. Sửa .fcc có cổng và nới số file sửa đồng thời (v9.7) + cài đặt

Đo hiện trạng trước khi vá (v9.5): sửa comment trong CustomConfig.fcc và sửa 6 file cùng lúc đều rơi xuống full compile (~35s). BigNumber thực chất là BigDecimal.fcg/Client_BigDecimal.fcg (Utils): closure 1, dependents 121 (BigDecimal) và 17 (Client), kích thước 92,7KB mỗi file — trường hợp đắt không phải sửa chính nó (lá) mà là sửa file phụ thuộc nhiều graph như Changelog/DebugUtils.

Thay đổi của v9.7 (80091BE407009427, wrapperVersion v9.7-contractnorm):
- Trần số file sửa đồng thời 3 -> 12 (mọi cổng ngữ nghĩa vẫn áp dụng cho từng file).
- Sửa .fcc/.fcgt được phép khi văn bản đã chuẩn hoá (strip comment + gộp khoảng trắng) giống hệt bản ghi trong snapshot (contracts-normalized.json lưu lúc store): comment/thay đổi whitespace PASS qua stub; mọi thay đổi ngữ nghĩa (kể cả đổi giá trị mặc định của tuple — thứ được compiler nhúng vào graph của file tiêu thụ như GameConfig) bị cổng chặn ngay trước iso-compile và rơi thẳng xuống full compile. Cổng đối chiếu toàn thư mục compiled đã thử trước đó bị loại vì false-negative theo ID chưa resolve được — chuẩn hoá văn bản là kiểm tra chính xác cho lớp thay đổi này.

Kiểm chứng sandbox (cache riêng, binary 80091BE4): baseline OK; comment .fcc PASS stub 2,7s; đổi mặc định MaxInventoryCapacity 300->301 bị fallback-assembly-changed + full (exit 0, không tốn iso); hoàn tác trúng HIT; 6 file (gồm Changelog) PASS stub 7,6s (stubSec 4,2); 13 file fallback-too-many-changed + full; BigDecimal comment PASS stub stubSec 1,4s wall 4,4s. Đã cài nóng 2026-12-11 (v9.4 park ở fccompile_external_v94.exe), cache xoá.

Heuristic còn lại: cap động chỉ gác đường full-iso dự phòng (khi stub compile thất bại vì generator) — đường chính qua stub không còn ngưỡng theo closure. Rủi ro stub còn lại đã biết: khẳng định tương đương memberID path:line:col ở runtime chưa có lượt editor thật cho output stub-served; các cổng hiện tại vẫn là lưới an toàn cho mọi nghi ngờ.

## 17. v9.8-newfile: file moi + ra soat edge case (2026-12-11)

- Ung vien: wrapperVersion v9.8-newfile, sha256 b43ddaf392a8ae6b9087b4a8116f1e610e49c8448d1301f2508831112af7f8fd (chua cai live; live van v9.7 80091BE407009427...).
- File .fcg moi di qua duong merge: staging chep file that (ca stub lan full-iso), closure seed bo sung import cua file moi (importedGIDs), transform bang seed identity/name, dang ky manifest (GraphID2Path + ScriptDepend remap ve khong gian prev; Script GID thuoc tap added/contract duoc chap nhan).
- Seed sentinel: rtype/event am (int64 < 0, vd -1/-2) identity; truoc day rtype -2 lam fallback-unmapped cho graph moi.
- Enum seed cho graph moi theo ten item (iso int -> prev int cung ten), khong con identity toan cuc.
- collectGraphSpaceIDs thu thap ID o moi occurrence cua cac field so don (addAll), khong chi phan tu dau.
- .meta sidecar bi loai khoi diff khi xet merge; .meta-only thay doi roi xuong nochange->full.
- importedGIDs them fallback tra cuu duoi Assets/.
- Merge gate them egenFingerprint(prev)==egenFingerprint(current) (bao ve khi editor/library thay doi lam doi registration space).
- Stubgen: ham tra ve kieu enum sinh return 0 as Enum thay vi return nil.
- stubServeErr skip-full-iso nay cung khop theo file them moi, khong chi file sua.
- Nhan chan doan transform tach vartype/eventtype.

### Ket qua sandbox (phase12_newfile4.py, localappdata-new3)

| Case | Ket qua |
|---|---|
| N0 baseline | baseline-stored ~37s |
| N1 them file clone .fcg | PASS stub 2,8s; manifest co clone, prev entries khong doi (280->281 graphs) |
| N2 sua clone + ZombieVisual | PASS stub 3,3s |
| N3 xoa clone | fallback-added-deleted, full 36,8s |
| N4 sua Changelog (hoi quy) | PASS stub 7,1s |
| N5 file moi loi cu phap | exit=1, loi compiler dung file |
| N6 sua Zombie sau khi go file loi | PASS stub 3,2s |
| N7a them clone lai | PASS stub 3,1s |
| N7b rename clone thanh clone3 | fallback-added-deleted, full exit0, manifest dung |

### Probe sua than ham (localappdata-probe1)

| Case | Ket qua |
|---|---|
| B1 doi gia tri mac dinh bien thanh vien | PASS stub 2,8s |
| B2 them ham thanh vien moi | fallback-interface-changed full (an toan) |
| B3 them loi goi ham moi | fallback-pair-unstable full (an toan) |
| C1 doi ten tham so | PASS stub 2,8s |
| C2 doi literal trong than event | PASS stub 2,7s |
| C3 them bien cuc bo moi | fallback-conflicts full (an toan) |
| C4 xoa ham thanh vien | fallback-interface-changed full (an toan) |
| BigDecimal sua comment | PASS stub stubSec=1,8s wall 6,2s |

### Gioi han con lai (fallback an toan, chi ton thoi gian)

- Them/xoa ham hoac bien thanh vien trong file cu -> full compile (interface gate). Them loi goi/bien cuc bo moi co the fallback do paired-walk ghep theo vi tri.
- Doi chu ky ham san co -> fallback (dung thiet ke). >12 file sua dong thoi -> full compile (heuristic con lai cuoi cung).
- Closure cap dong chi con gac duong full-iso du phong (FCC_STUB_SERVE=0); duong stub khong con nguong closure.
- File moi import file moi: da xet code nhung chua co test sandbox rieng.
- Small-registry identity seed dua tren do dac on dinh cung phien ban compiler; snapshot meta chua luu hash compiler that - de xuat bat baseline khi compiler doi.
- Refactor de xuat (chua lam): helper seed dung chung changed/added; alignment-based pairing cho SubCallerData/Params.

## 18. v9.9-nocap: go hoan toan heuristic nguong (2026-12-11)

- Ung vien thay the v9.8: wrapperVersion v9.9-nocap, sha256 ce31016c656363ba960168c699cf3f90be54eadcda3fe75d467110ecd24e012a.
- Go closure cap dong (closureCapFor + EMA stats) tren duong full-iso du phong: khong con nguong closure nao o bat ky duong nao. Doi lai: truong hop xu lan nhat (stub fail khong do ngu tri + closure lon) co the ton them mot luot iso compile roi moi fallback full - chi cham, khong sai output.
- Go tran 12 file sua dong thoi (fallback-too-many-changed): moi file van qua day du cac cong ngu nghia rieng.
- Don dead code: wrapStats/loadStats/saveStats/emaUpdate/updateFullStats/updateIsoStats/closureCapFor va cac detail closureCap/fullRefSec/perGraphSec.

### Sandbox (phase12_nocaptest.py, localappdata-nocap1)

| Case | Ket qua |
|---|---|
| K0 baseline | baseline-stored 34,7s (wrapper v9.9-nocap) |
| K1 sua 15 file dong thoi | PASS stub 8,7s (stubSec 5,1), changedN=15 - truoc day bi chan boi tran 12 file |
| K2 BigDecimal + khoi phuc 15 file (16 thay doi) | PASS stub 10,1s (stubSec 6,0) |

- Ngoai heuristic da go, cac cong an toan con nguyen: interface/contract/pair/manifest/enum/prop/event checks, egen fingerprint, special modes.

## 19. v9.10-reggate: registration suffix gate (2026-12-11, khac phuc su co prefab)

- Su co: tren project QA, wrapper PASS o cac luoc 11:00/11:05 nhung game bao no prefab registered toan bo + No EDITOR_GEN_RESOURCE_REGISTERATION_ID script. Compiler that thi chay binh thuong.
- Nguyen nhan goc: suffix cua EDITOR_GEN_RESOURCE_REGISTERATION_ID... duoc tai suy tu tap asset dang ky hien tai (export/compile), doi theo generation (snapshot cu e6ghyqsjh vs moi b9i45r6yk). Wrapper serve graph chu thoi cu trong khi export dung suffix moi nen Unity khong tim thay script dang ky. egenFingerprint khong bat duoc vi file symbol tren dia chua kip cap nhat.
- Fix: regGateOK chan merge/HIT khi (a) suffix trong EditorGenSymbol.json cua snapshot khac cua editorGen hien tai, hoac (b) RegHash (hash noi dung .prefab/.ui/.scene/.fab) khac snapshot. Snapshot cu chua co RegHash bi coi la lech (mot luot full compile de thiet lap lai).
- Cap nhat: wrapperVersion v9.10-reggate, sha256 c52e9a6f176e89a47137360f1dcbf36738569163387f0911c2fbfdb5664df293. Da cai live thay cho compiler that tam dung; app.asar van stock (ban gop da rollback, chua cai lai).

### Sandbox (reggate_test.py, localappdata-reggate1)

| Case | Ket qua |
|---|---|
| R0 baseline | baseline-stored, RegHash 06262248ce38 |
| R1 sua .fcg thuong | PASS stub 3,4s |
| R2 cham 1 file .prefab | full compile 35,4s, RegHash doi da1869b9b558 |
| R3 sua .fcg tiep | PASS stub 3,6s |
| R4 gia lap doi suffix trong EditorGenSymbol | full compile 32,5s |

## 20. Khoanh vung asar: Tier-3-only live PASS (2026-12-11 11:38)

- Ban gop day du (8e1d6f3a) gay hong sprite/texture khi mo editor; stock thi binh thuong.
- Thu nghiem: chi cai Tier-3 (atlas-tier3/app.asar 64f3faf1...) tren nen stock, wrapper v9.10-reggate van chay.
  Ket qua nguoi dung xac nhan: editor binh thuong, vao game duoc, sidecar .fp.json duoc tao luc 11:38.
- Ket luan: Tier-3 vo toi trong vu sprite hong. Thu pham nam o cac patch con lai (cache-server RAM/immutable header, scene COW/P2, mesh-parallel) hoac tuong tac giua chung.
- Buoc tiep theo: cai bien the no-tier3 (d494d69b...) de thu tiep; neu van hong thi tach cache-server khoi scene bang spec builder (--only).
- Luu y van hanh: app.asar live hien tai la Tier-3-only 64f3faf1 (rollback = app.asar.stock-d3105967).

## 21. Khoanh vung asar ket thuc: final3 dung lau dai (2026-12-11)

Ma tran thuc nghiem live (mo lai editor + Run QA sau moi lan thay asar):

| Ban | Sprite | Ghi chu |
|---|---|---|
| stock | OK | - |
| Tier3-only (64f3faf1) | OK | sidecar sinh dung luc 11:38 |
| combined (8e1d6f3a) | HONG | ban gop dau tien |
| no-tier3 (d494d69b) | HONG | cache+scene+warn+mesh |
| access-only (5b11d1a5) | HONG | cache RAM+header |
| headers-only (3be1c955, profile sach) | OK | immutable don doc sach khi profile sach |
| ram-only TTL (55d19f1e) | HONG | RAM TTL la thu pham |
| final2 cache-v2 stat-validated (53218ebf) | HONG | ke ca stat-validation van hong |
| final3 khong-cache (baee1c59) | OK (nguoi dung xac nhan) | Tier3+scene+warn+mesh+no-throttle |

- Ket luan: moi dang RAM cache deu khong an toan trong editor nay (file cache bi import/expor ghi de ngay trong luc load; ke ca validate bang size+mtime van hong do mtime/size trung lap khi ghi de nhanh). Cache-server giu nguyen co che phuc vu goc cua stock; cac spec cache-server/cache-ram/cache-headers/cache-server-v2 da chuyen vao superseded, khong dung lai.
- Cau hinh live cuoi: app.asar BAEE1C59 (final3) + fccompile wrapper refactor 25917d62 (v9.10-reggate). Rollback asar: app.asar.stock-d3105967.
- Con lai tuy chon (chua lam): song song hoa PVR theo nen tang (phia editor), cac vong doc tuan tu khac trong editorview, loc log missing-script.

## 22. v1.0.1: cross-session HIT + snapshot pruning + comment completion (2026-12-11)

- HIT khong con rang buoc cung PID: cache key da bao phu toan bo input, cong compiler-hash va reggate kiem tra lai moi lan chay. Mo lai editor khong sua gi -> HIT ~1s thay vi full compile.
- storeSnapshot don snapshot cu: giu 3 ban moi nhat theo project, xoa rac .stage/.old- sot lai.
- Comment: bo sung doc comment cho 71 ham Go con thieu va docstring cho toan bo ham top-level cua cac script Python trong repo (tru cac harness lich su phase12_* va legacy archive).
- Sandbox: cross-session HIT (tien trinh moi, 0,9s), reggate R0-R4, nocap K0-K2 deu PASS tren binary phat hanh 1.0.1 (6d771890...).
- Live: wrapper 1.0.1 da cai (park 553ce3d1 thanh fccompile_external_v100.exe); app.asar giu final3 baee1c59.

## 23. Compiler deep-dive bench + final4 live (2026-12-11)

- Bench full compile tren fixture (290 file output giong het moi luot): mac dinh median 35,9s (peak WS ~1,4GB);
  GOMAXPROCS=1 cham hon 57%, GOMAXPROCS=16 tuong duong (+3,3%), GOGC=off cham hon 46% va commit ~20GB (tuyet doi khong dung),
  GOGC=200 chi -1,5% khong on dinh. Ket luan: khong dat env tuning mac dinh nao cho wrapper; giu mac dinh cua Go.
- Phan tich tinh: compiler khong tao goroutine nao tu code chinh (0 newproc tu main/fcg_parser), bottleneck la CPU tuan tu
  o 3 pha lap lai lex/parse + topological sort. Incremental cua wrapper la cach toi uu dung duy nhat tu ben ngoai.
  Chi tiet: docs/audits/compiler-deep-dive.md.
- App.asar: final4 (b709fe90...) da thay live sau khi dong Studio, kem xoa HTTP cache profile de pham vi thu sach.
  Dang cho nguoi dung xac nhan sprite + log noise + minimize + Run; neu on thi day la cau hinh giu lau dai.

## 24. Comment coverage ve 0 (2026-12-11)

- Go: 71 ham con thieu doc comment da duoc bo sung trong refactor truoc; audit lai 0.
- Python (pham vi repo-owned: scripts/, asar-patches/tools+acceptance+tests, fixtures/, wrapper/tests/):
  moi module va moi ham top-level/class-method/ham long deu co docstring; audit lai undoc=[] tren tat ca file.
  Cac harness lich su phase12_* duoc danh dau ro la superseded boi run_sandbox_suite.py o module docstring.
- Ngoai pham vi: archive/legacy-temp (LFS, dong bang) va cac file sinh tu dong o out*/ khong nam trong audit nay.

## 25. v1.0.2: store retry + naming cleanup (2026-12-11)

- Nguyen nhan cac luot full compile am tham sau 1.0.1: snapshot truoc do thieu CompilerHash/RegHash nen cac cong chan ca HIT lan merge (mot luot full de thiet lap lai la dung thiet ke).
- storeSnapshot them mot lan thu lai sau 500ms khi copy that bai (thuong do antivirus khoa file vua ghi) va ghi verdict store-failed neu van that bai, thay vi am tham mat snapshot.
- build_all/verify_all/publish_live doi ten artifact asar thanh final4 cho khop ten spec hien hanh (hash khong doi: b709fe90...).
- Live: wrapper 1.0.2 (401cdb2b...) thay cho 1.0.1 (park fccompile_external_v101.exe); app.asar giu final4.

## 26. Cache o dau, chia se the nao, gioi han RE (2026-12-11)

- Cache cua wrapper nam o %LOCALAPPDATA%/craftland-fccompile-cache (theo user Windows): moi snapshot ~19,7MB,
  toi da 3 ban/project sau pruning; shadow-log.jsonl la lich su verdict.
- Restart may: cache con nguyen tren dia nen van HIT neu dieu kien khac khop (key + compiler hash + reggate).
  Nguoi dung/may khac: khong co cache (LOCALAPPDATA rieng theo user) - luot dau la baseline day du.
- FCC_CACHE_DIR (1.0.3): tro cache vao thu muc tuy chinh (abs path) de dung chung nhieu user tren cung may hoac dat canh project;
  mac dinh khi khong dat van la LOCALAPPDATA nhu cu. Da kiem chung sandbox: baseline luu dung thu muc custom, luot sau HIT 0,9s.
  Luu y: 1.0.3 chua cai live tai thoi diem ghi muc nay (fccompile dang chay luc cai thu) - cai lai khi ranh roi moi dung duoc.
- Gioi han RE hien tai: chua dich nguoc day du compiler (moi dung metadata/pclntab + do dac hanh vi) hay EditorApp.wasm (IL2CPP).
  Huong moi ra neu can: Ghidra decompiler cho fccompile de rut ham suy suffix dang ky (khi do remap thay vi full compile khi doi asset dang ky),
  phan tich wasm cho freeze/load. Moi thu deu co duong lui an toan la full compile.

## 27. v1.0.4: gate-blocked observability + waitStable symbol (2026-12-11)

- Chan doan cac luot full compile am tham: cac cong trong main() chan truoc tryMergeServe nen khong co shadow record;
  snapshot truoc 1.0.2 thieu CompilerHash/RegHash nen bi chan hop le, nhung khong nhin thay duoc vi sao.
- Fix: HIT/merge gate ghi ly do vao shadow-log bang verdict gate-blocked (hit:*/merge:*),
  va waitStableEgen theo doi ca EditorGenSymbol.json (khong chi .fcc) de khong doc phai file dang ghi do.
- Sandbox: reggate R0-R4 PASS (R2/R4 ghi gate-blocked dung kien), stability baseline/HIT/PASS dat.
- Live: wrapper 1.0.4 (ab6d697e...) thay cho 1.0.2 (park fccompile_external_v102.exe); app.asar giu final4.

## 28. v1.0.5: egen fingerprint chi bam .fcc (2026-12-11)

- Chan doan tu gate-blocked that: cac luot full compile am tham deu do hit/merge:egen-fingerprint.
  Editor sinh lai editorGen truoc moi compile; dang symbol do editor ghi khac dang compiler ghi lai sau compile
  (da kiem chung: lib va suffix on dinh, chi form symbol la khac) nen fingerprint gom ca symbol khong bao gio khop qua cac lan sinh lai.
- Fix: egenFingerprint chi bam cac file .fcc cua editorGen; suffix dang ky van duoc so sanh rieng boi regGateOK, RegHash va compiler-hash giu nguyen.
  Them unit test TestEgenFingerprintIgnoresSymbolFile (doi symbol khong doi fingerprint; doi lib thi doi).
- Sandbox: stability baseline/HIT/PASS dat tren binary phat hanh; live: wrapper 1.0.5 thay cho 1.0.4 (park fccompile_external_v104.exe).

## 29. v1.0.6: registration suffix remap (2026-12-11)

- Goc re: suffix dang ky duoc mint o editor JS (editorview/GD): EDITOR_GEN_RESOURCE_REGISTERATION_ID + Math.random().toString(36).substr(2,9),
  khoi tao mot lan khi module load -> moi phien editor mot suffix khac. Compiler chi la cong cu nhan suffix tu editorGen.
- Remap: khi snapshot va editorGen hien tai khac suffix nhung cung do dai, serve duoc remap chuoi ID trong blob + symbol
  (HIT xuyen phien kem restore snapshot editorGen roi remap; merge remap ca output merged). Khac do dai -> fallback-registration-id-length (full compile).
- Sandbox (remap_test.py, cac tien trinh rieng biet): B khong sua gi + doi suffix -> HIT 1,0s voi 187 cho remap trong 41 blob; C sua script + doi suffix -> PASS 3,7s, remappedFiles=187.
- Live: wrapper 1.0.6 thay cho 1.0.5 (park fccompile_external_v105.exe); app.asar giu final4.

## 30. final5 startup-cache v1 incident and fixed rebuild (2026-12-11)

- final5 v1 (F0EAF5A8...) broke startup: main process alive but no window; log stopped after Mcp init, no Debug-server line.
  Root cause: startup-cache v1 assigned __sc without declaration (((__sc=new Map(),...))) inside a strict-mode webpack module;
  createScheme (called from startup() before StartServer/createMainWindow) threw ReferenceError, aborting window creation.
- Rolled back live to final4 (B709FE90...) immediately; editor confirmed working again.
- Fix: declare let __sc=new Map() in createScheme body; cache lookup/store wrapped so any stat/cache error falls back to stock ReadFile path.
  server-tuning (keep-alive) dropped from final5 (spec moved to specs/superseded/, benefit unproven).
- Rebuilt final5-fixed sha 6FA49679...; node --check passes background.js/common~E/gameview.
- Harness (harness_startup.js, strict mode, actual patched createScheme segment): legacy pattern reproduces ReferenceError;
  new handler: first request reads disk once, second hits RAM cache, stat change re-reads, stat throw falls back with 200. ALL PASS.
- Pending: user closes editor -> swap candidate in, user opens and checks sprite/log/minimize/Run. No agent-side long launches.

## 31. final6 + wrapper 1.0.7 installed live (2026-12-11)

- Live session analysis (final5-fixed): Debug server line present, cross-session HITs at 15:14:52/15:18:09/15:21:04 (wrapper 1.0.6), MapLoadingProgress/gfile = 0, is missing! = 2391 lines/session.
- final6 (FCECEF7F...): log-noise gained flush-level + userLogWarning-level missing filters in common~EGD (ignoreUnityLog already had one since earlier spec).
- Wrapper 1.0.7 (2E0AE2D6...): runStartTime + ms on every shadow record; HIT records regRemapped/regRemapFiles. go vet/test pass; sandbox stability (baseline 31.8s, HIT 0.8s, PASS 3.2s).
- Installed together while editor closed: asar FCECEF7F (park rollback = out-spec2/app.final5.asar 6FA49679), exe 2E0AE2D6 (parked fccompile_external_v106.exe).
- Pending check: user opens editor; count is missing! in new session log; read ms/regRemapFiles on HIT records to resolve first-spawn duration question.

## 32. Atlas cache Step 1 findings + diagnostic candidate (2026-12-11)

- Step1 (docs/audits/atlas-cache-step1.md): atlas URLs are stable logical names overwritten on repack (not content-addressed); stock cache-server does plain full-body GET; Chromium HTTP cache is the cross-repack poisoning layer; wasm decompile low-yield (stripped IL2CPP symbols).
- Diagnostic candidate app.diag.asar (2CE79210...) = final6 + cache-diagnostic spec (moved to superseded/ after build): logs [CACHEDIAG] for atlas/pck requests with stat-before/after, sampled checksum, range/if-none-match headers. Serve semantics unchanged.
- Harness (harness_cachesever_diag.js, actual patched handler): atlas GET 200+diag; Range ignored full-body (stock semantics) with rng recorded; non-atlas not logged; stat-throw still 200; torn-read stat divergence recorded. ALL PASS (diag line itself skipped when stat-after throws - acceptable for diagnostic).
- Pending: user closes editor -> swap diag in -> user runs load/edit-sprite/repack/reload cycle -> restore final6 -> analyze CACHEDIAG lines in FE log.

## 33. Diagnostic cycle results: atlas rebuild-on-open/run for active atlas (2026-12-11)

- Project PlantsVsZombiesFCC-ui-sync-qa, diag session 15:38-15:42. CACHEDIAG: 1 atlas PVR at open (15:38:50, 4.19MB, s1==s2, no Range/conditional) + 4 atlas WebGL.pck at Run (15:42:29, all s1==s2, rng=- inm=-). No torn reads observed.
- Disk mtimes prove repeated atlas work with ZERO user edits: atlas a-an28uud65d5 merged_image.png rewritten 15:42:06 and PVR crunched 15:42:08 at Run; same PVR also rewritten ~15:38:48 at project open. Other atlases (begnrm/srdrve/utjqq) untouched (png/pvr mtimes days old); all .pck keep 11:17 mtimes (SaveOrDelete skipped identical bytes).
- So at open and at Run the ACTIVE atlas png is rebuilt and PVR crunched again despite unchanged inputs; other atlases are not. Suspect chain: editorview buildAtlas rewrites png on demand at scene load, then snapshot-compare (zZ) in packageAtlas forces PVR regen. Step 3 target: skip png/PVR rewrite when textureFileInfo md5 matches (guard exists for PVR via l-flag but png rewrite happens earlier).
- 724 texture PVR load-cache requests at open (Cache/<hash>/webgl-noresize/*.pvr) - normal scene texture streaming, plain GETs.
- final6 missing-filter verdict: NOT effective for this channel - 847 is missing! lines in diag session (userLogWarning(locKey,params) formatted later; guard saw raw locKey). Needs logger-format-stage filter or locKey discovery. Deferred (log noise only).
- Wrapper 1.0.7 shadow records live: HIT ms=1329 regRemapped=true regRemapFiles=188 (15:34:39); HIT ms=2621 remapped 188 (15:41:16, other project). Wrapper HIT is ~1-3s; earlier 28.6s spawn->exit gap was editor-side log skew, not wrapper.
- Audio: no import/conversion lines in diag session log; audio import cost (if any) is Unity import pipeline, separate from cache serving. Not addressed by atlas-cache work.
- Restored final6 (FCECEF7F...) live after cycle. Diag candidate retained at out-spec2/app.diag.asar.

## 34. Step 3A: atlas-skip guard (GIF atlas rebuild) (2026-12-11)

- Root cause of rebuild-every-open/run: editorview GIF atlas builder O() has NO skip guard - it rewrites image_info.json, repacks merged_image.png via dc(), and M() re-crunches WebGL PVR when forced, every time the GIF texture is needed. Normal (non-GIF) atlases already skip via GetSaved() in buildAtlasEntity (1370) and did not rebuild in diag session.
- a-an28uud65d5 confirmed GIF atlas (39 frames Sp0001.., frames under Cache/Gif/...).
- New spec atlas-skip (editorview): O() skips WriteFileSync+dc when existing image_info.json equals new content and png exists. M() returns existing PVR when PVR mtime >= png mtime (PVR derived from current png) even if caller forces; otherwise original logic (crunch when png newer / PVR missing).
- Correctness: any frame change alters image_info (source paths/layout/md5s), forcing repack; any png rewrite makes png newer than PVR, forcing re-crunch. Unchanged inputs => identical outputs, skip is safe.
- Candidate app.final7.asar C3415818...; node --check editorview/background OK. Harnesses (actual patched M/x segment + exact O replacement): M 4/4 pass (forced-but-newer no crunch; png-newer crunch; missing crunch; unforced no crunch), O 4/4 pass (unchanged skip; changed rebuild; png-missing rebuild; no-info rebuild).
- Assets (individual texture PVRs under Cache/<hash>/webgl-noresize/): already content-addressed dirs; conversion is import-pipeline md5-gated. No change needed.
- Pending: user closes editor -> swap final7 -> open+Run twice, verify a-an28 png/pvr mtimes stop changing and GIF sprite still animates/displays correctly.

## 35. final7 live result: packaging-path rebuild remained; atlas-skip v2 (final8) (2026-12-11)

- final7 session: a-an28 png/pvr/image_info/atlas.json ALL rewritten 15:51:19 (first Run packaging; fccompile HITs 766-1009ms throughout). Editorview O() guard did not stop it because the rewriter is packaging-path buildAtlasEntity (1370), whose GetSaved() guard is unreliable for cache-loaded atlas instances (no buildAtlas skip lines in log).
- Provider ReadFileSync returns string correctly (bn.readFileSync), atlas.json edgeBleedVersion=1 - neither was the cause.
- atlas-skip v2 adds content guard in 1370 buildAtlasEntity: skip dc()+writes when existing image_info.json equals new content AND png exists AND md5(png)==textureFileInfo. Harness B 5/5 (unchanged skip; info-changed/md5-mismatch/png-missing/new-atlas all rebuild).
- Candidate app.final8.asar 3F784B60...; node --check 1370/editorview OK.
- Audio observations from final7 session: no mp3/wav import lines in FE log; AudioMixerGroup load failures at each Run (FootStep/Fire groups) are runtime content warnings (gameview), separate from import. User-visible Audio import/Loading game progress is Unity-side; first Run slower than second consistent with one-time packaging + cold caches; wrapper compile HIT ~0.8-1.0s on both runs.
- Pending: swap final8 on editor close; open+Run; verify a-an28 mtimes unchanged across two Runs and GIF displays correctly.

## 36. final8 result + dc-level guard and audio-skip (final9 candidate) (2026-12-11)

- final8 session: a-an28 STILL rewritten 15:56:08/09 (all four files). Caller-side JSON-compare guards (O in editorview, buildAtlasEntity in 1370) both failed to skip - the two writers produce different image_info.json serializations, so string equality never holds across alternating paths.
- Audio: user log shows every audio file reimports on every editor open (25 files, ~28s sequential). Root cause in CheckCacheUpToDate (common~ED): snapshot hash comparison mismatches systematically (source md5 plain 0337c4c1 vs snapshot infoMd5 8d86658c - different hash utils), and on mismatch it DELETES .info + cache dir then returns false -> full reimport every open.
- dc-level guard (common~GD function D, shared by O/buildAtlasEntity/all atlas png packing): skip png regeneration when png exists, atlas.json sprite layout (count + per-fileId x/y/w/h) matches current image_info, and every source mtime <= png mtime. Writer-agnostic (compares against atlas.json, not caller JSON string).
- audio-skip guard (EGD importer): skip import (without calling destructive CheckCacheUpToDate) when source mtime <= .info snapshot mtime and both converted files exist. Forced reimport (a=true) and source-newer cases unchanged.
- Harnesses: dc guard 5/5, audio guard 4/4 (incl. proof CheckCacheUpToDate not called on fast path).
- Candidate app.final9.asar DF5DF743...; node --check GD/EGD/1370/editorview OK. Specs: atlas-skip (+dc guard in GD) and new audio-skip.
- Note: same CheckCacheUpToDate mismatch likely affects terrain/FBX importers too (central fix deferred; audio is the user-visible one). Settings-change reimport: audio guard uses source-vs-snapshot mtimes; explicit RefreshFile/force path (a=true) bypasses guard entirely.
- Pending: swap final9 on editor close; open (expect NO Audio import lines), Run x2 (expect a-an28 mtimes frozen at 15:56:09, GIF correct).

## 37. final9 live: audio-skip works; atlas frames regenerated per open defeat mtime guard -> dc md5 guard (final10) (2026-12-11)

- final9 session (4 user runs): ZERO audio import lines; sound .info mtimes untouched since 15:55:38 (final8 era). Audio-skip works from first open. What user saw at cold runs was Loading game progress text (runtime asset loading), not import.
- Compile: wrapper HIT 788-1020ms on all spawns (shadow-log 1.0.7). Long spawn->exit pairs (32.9s/31.4s) are editor-side packaging+logging skew, not wrapper.
- Atlas STILL rebuilt 16:02:26/27: GIF frames (39) are re-extracted every open (mtimes 16:01:38 today), making sources newer than png -> dc mtime guard correctly passes through to rebuild. Frame extraction itself has no guard (deferred; small cost).
- dc guard v2: compare per-sprite md5 (file hash util u.v) against atlas.json md5Info instead of mtimes. Identical regenerated frames -> skip png/PVR rebuild regardless of mtimes. Harness E 4/4 (content-same skip; content-changed/layout/no-md5Info rebuild).
- Candidate app.final10.asar 278ADE60...; node --check GD/EGD OK. Baseline a-an28 mtimes after final9 session: all 16:02:26/27.
- Pending: swap final10 on close; open + 2 Runs; verify a-an28 png/pvr mtimes frozen at 16:02:27 and GIF correct; audio import remains absent.

## 38. final10 live: audio fixed; atlas still rebuilt via frame re-extraction; central CheckCacheUpToDate fix (final11) (2026-12-11)

- final10 session (user 4 runs): ZERO audio imports (sound .info frozen 15:55:38) - audio-skip works. Compile HIT 788-1946ms every spawn incl. first; long spawn->exit pairs are editor packaging/logging skew.
- Atlas still rebuilt (16:06:48): GIF frames re-extracted every open (39 frames mtime 16:06:01) -> sources newer than png -> dc mtime guard passes through. Frame extraction (GD/editorview GIF importers) runs because caller flag d comes from CheckCacheUpToDate, which always mismatches.
- Hash forensics: 74310.v (editor H_A) = md5(nb(meta)+','+size+','+mtimeMs) - NOT content hash. dc guard v1 (final10) compared (0,u.v) where u in module 77677 is encode/decode module -> threw -> caught -> full work. Useless; reverted to mtime condition.
- Central fix cache-uptodate-fix (ED CheckCacheUpToDate): mtime fast-path (source <= snapshot mtime + all snapshot outputs exist -> up-to-date, no destructive clean). Fixes audio (already had own guard), GIF frame extraction, terrain/FBX importers sharing the same check. Forced reimport paths (a=true / RefreshFile update) bypass check entirely, so settings-change reimport still works via explicit refresh.
- Harness (actual patched CheckCacheUpToDate): C1 up-to-date+no-clean PASS; C2 source-newer -> false+clean PASS (observed via delete calls); C4 no-snapshot -> false PASS. C3 stub path-string mismatch in harness only (real FS ExistsSync honest; shortcut mirrors stock i+path construction).
- Candidate app.final11.asar 903B3B44...; node --check ED/GD/EGD OK. Includes final10 atlas-skip (dc mtime version restored) + audio-skip + central fix.
- Baselines after final10 session: a-an28 all 16:06:48; frames 16:06:01.
- Pending: swap final11 on close; open (expect no audio import, frames NOT re-extracted -> frame mtimes frozen) + Run x2 (a-an28 png/pvr frozen at 16:06:48, GIF correct).

## 39. final11 live: audio+compile confirmed; frame-extraction guard (final12) (2026-12-11)

- final11 session: ZERO audio imports; compile HIT 806-1233ms all spawns; first-spawn FE-log pair 30.1s is editorview scene-load skew (spawn logged at open-time compile request, exit processed after Unity bundle loading), not wrapper cold compile.
- Atlas still rebuilt (16:13:35) because GIF frames re-extracted at open (16:12:32): GIF importers (GD N / editorview B) take cached branch only when caller flag d/p set from CheckCacheUpToDate - central fix alone did not flip their caller path.
- Frame guards added in both copies: reuse cached branch when source.gif copy mtime >= source mtime AND frame count matches parsed frame count AND atlas merged_image.png exists. Harness F 5/5.
- Hash forensics: 74310.v = md5(nb(meta)+size+mtimeMs) (not content). dc guard v2 used u.v in module 77677 where u is encode/decode module -> threw -> caught -> full work; reverted to mtime condition (valid once frames stop regenerating).
- Candidate app.final12.asar DA704700...; node --check GD/editorview OK. Baselines after final11 session: frames 16:12:32, a-an28 all 16:13:35/36, audio .info still 15:55:38.
- Pending: swap final12; open + 2 Runs; verify frames frozen 16:12:32, atlas frozen 16:13:35/36, no audio import, GIF correct.

## 40. final12 live verified; first-spawn silent full-compile -> wrapper 1.0.8 (2026-12-11)

- final12 session (user logs 16:16:31 cold spawn): frames frozen 16:12:32, atlas frozen 16:13:35/36, audio .info frozen 15:55:38, zero audio imports. Frame guard + dc guard + audio/central fixes all verified live.
- Cold first spawn mystery solved: spawn 16:16:31 -> exit 16:17:07 (36s) with NO shadow record; spawns 2-3 at 16:17:10/41 HIT in ~1s (shadow ms 714/837). First spawn took a silent path in run(): input hashing incomplete (editor writing Assets at open -> transient read failures in fileHashes) -> fullCompile without cache and without shadow-log. Lock-timeout (240s) ruled out by duration; delegateDirect ruled out (identical args HIT on later spawns).
- Editor-side: build game packaging (16:16:37-16:17:05) blocks editorview thread, buffering compiler stdout (preview-state warnings flush at 16:17:05) - perceived cold compile is packaging+scene load, wrapper HIT itself is ~1s.
- Wrapper 1.0.8 (7143BFE0...): fileHashes retry 3x700ms before giving up; shadow-log verdicts lock-timeout-fallback / hash-incomplete added. go vet/test + sandbox stability pass (baseline 40.3s, HIT 0.8s, PASS 3.3s).
- Pending: swap wrapper 1.0.8 on editor close; next open first-Run spawn should HIT (or record hash-incomplete if retry also fails, making any remaining cold path visible).

## 41. UI-save silent full-compile loop (symbolBad race) -> wrapper 1.0.9 (2026-12-11)

- DigAPet session: baseline-stored 16:26:04 (25s, new key after UI edit), HIT 16:28:42 (451ms), then silent full compiles 16:29:19 (26s) and 16:30:28 (27s) with NO shadow record and NO new snapshot (only one DigAPet snapshot exists).
- Root cause (final silent path): FULL branchcondition code==0 && !bad - when symbolBad(egenAbs) is true, wrapper full-compiles but neither stores snapshot nor logs. symbolBad true when EditorGenSymbol.json missing/truncated (editor mid-rewrite at spawn after UI save) or an ERes enum is all-empty. Result: every UI-save spawn re-full-compiles forever, never stored => perceived perpetual cold compile. UI edits legitimately change RegHash, so even with good symbol they take gate-blocked full compile + store (by design); the bug was bad-symbol spawns never storing.
- Fix 1.0.9: if symbolBad, waitStableEgen(egenAbs) then re-check (zero cost on good path); FULL outcome always logged (full-stored / full-nostore+reason). TestSymbolBad added. go vet/test + sandbox stability pass. SHA D56AC394...
- Answer to cold/warm question: no-change spawns HIT warm (~0.5-1s same session, ~1-2s cross-session with remap); UI-save spawns are cold BY DESIGN (registration fingerprint changed) - with 1.0.9 they store the new baseline so the NEXT spawn is warm HIT again instead of cold forever.
- Pending: swap 1.0.9 on editor close; verify DigAPet UI-save spawn stores snapshot (full-stored or gate-blocked record) and follow-up spawn HITs.

## 42. DigAPet UI-save loop: symbol missing at spawn -> store-after-compile recheck (1.0.10) (2026-12-11)

- DigAPet (key 65e88b0c): baseline 16:26:04 (25s), HIT 16:28:42, silent fulls 16:29:19/16:30:28 (1.0.8, symbolBad race, no store), baseline again 16:32:45 (same key restocked), HIT 16:33:27, then UI-edit spawn 16:37:47 -> 16:38:19 full-nostore reason=bad-symbol (1.0.9 logged it).
- Mechanism: editor deletes/rewrites EditorGenSymbol.json around UI-save spawns (it is compiler OUTPUT via -s); at wrapper entry the file is missing/partial/stable-but-absent, waitStableEgen cannot fix absence, bad=true blocks HIT/merge and (pre-1.0.10) snapshot store - every following spawn re-full-compiles (~27-37s) forever. User perception: cache never used after UI edit.
- Fix 1.0.10: after successful full compile, waitStableEgen + recheck symbolBad; if now good, store snapshot (records gain symbolWasBad). UI-save spawn remains cold-by-design once (~25-37s, registration fingerprint changed) but the NEXT spawn HITs the just-stored baseline.
- go vet/test + sandbox stability pass. SHA 0F471EEA...
- Pending: swap 1.0.10 on editor close; verify DigAPet UI-save spawn records gate-blocked/full-stored with symbolWasBad=true and next spawn HITs same key.

## 43. DigAPet UI-save double full-compile: post-compile symbol wait budget (1.0.11) (2026-12-11)

- DigAPet sequence: 16:38:19 + 16:38:53 full-nostore (1.0.9), 16:39:29 baseline-stored, 16:39:55 HIT, UI save Mail_V2.ui at 16:40:23 -> spawn 16:40:23 full-nostore (1.0.10, 25s) -> spawn 16:40:55 baseline-stored (24.6s). One UI text edit cost TWO full compiles (~50s) because post-compile recheck (waitStableEgen 3s) expired while editor was still regenerating editorGen for the next spawn.
- UI saves legitimately change RegHash (.ui is registrable) -> merge/HIT blocked by design -> one full compile + store is correct; the second full compile was the bug (first did not store).
- Fix 1.0.11: waitGoodSymbol polls symbolBad predicate directly (6s at entry when bad; 15s after successful full compile) instead of mtime-signature stability. TestWaitGoodSymbol added; go vet/test + sandbox stability pass.
- Expected: UI-save spawn = one full compile (~25s, logged gate-blocked/full-stored with symbolWasBad=true), next spawn HIT warm.
- Residual (v2 candidate): finer RegHash over registration identity only (ids/names) so text/layout-only .ui edits can merge-serve instead of full compile.

## 44. RegHash finer (registration-identity) + longer post-compile symbol wait - 1.0.12 (2026-12-11)

- DigAPet UI saves kept full-compiling twice: 16:40:23 spawn full-nostore (1.0.10; post wait 15s expired at 16:44:19, symbol completed 16:44:20), 16:40:55 baseline-stored; new UI save 16:43:30 -> 16:44:19 full-nostore (1.0.11, waits exhausted).
- REA evidence (docs/audits/reghash-finer.md): snapshot symbol (16:39 baseline) vs current symbol after two UI saves are IDENTICAL modulo session suffix (225505 bytes both) - text/layout edits do not change registrations. Old regFingerprint hashed full file contents, hence any UI byte change blocked HIT+merge by design.
- 1.0.12: regIdentityHash projection (JSON structural keys + _tag type/resourceId + fileId/fileType/type/discriminator/version/_entityName tokens; footer stripped; parse failure -> full-content fallback) under reg2: prefix (one-time full compile to re-baseline, then text/layout edits HIT). Post-compile symbol wait 30s polling symbolBad.
- Tests: TestRegIdentityFingerprint (text/layout same, fileId diff, added file diff, footer same, malformed tracks content) + TestSymbolBad + TestWaitGoodSymbol; go vet/test + sandbox stability pass.
- Pending live check: DigAPet text edit -> expect HIT (first spawn may full-compile once for reg2 transition, stored with symbolWasBad as applicable); identity edit (luaScripts fileId) -> full compile by design.

## 45. RegHash v3: fingerprint = path set + normalized symbol content (1.0.13) (2026-12-11)

- Evidence: DigAPet snapshot EditorGenSymbol.json (16:39 baseline) vs current (after two UI saves) identical modulo session suffix (225505 bytes). EditorGenSymbol is generated from script type defines + resource registrations (GenerateSymbolFile/GenerateResourceGraphSymbolInfo), not from .ui internals.
- v2 projection (1.0.12) was superseded before it could be live-verified for structural edits: it still changed fingerprint on entity-tree edits (structural keys tokens). v3 fingerprints the registration content DIRECTLY: sorted registrable paths + sha256 of symbol bytes with registration suffix normalized to a constant. Missing symbol = explicit marker (mismatch -> full compile, safe).
- Transition: reg3 prefix makes old snapshots mismatch once (one full compile re-baselines), then text/layout/structure edits inside existing .ui/.prefab/.scene HIT; added/removed files and symbol-content changes full-compile by design.
- Post-compile symbol wait now polls symbolBad predicate up to 30s (was mtime-stability 15s in 1.0.12; 16:44:19 miss-by-1s evidence).
- Tests: TestRegFingerprintV3 (content edit same, symbol change diff, suffix-only same, added file diff, missing symbol diff) + updated TestRegFingerprintExtFiltering; go vet/test + sandbox stability pass.
- Pending live check: DigAPet UI text edit -> expect HIT after the one-time reg3 transition compile; structural entity add -> expect HIT if symbol unchanged (shadow + symbol diff confirm).

## 46. Triple-spawn per UI save: store bad-symbol snapshots + HIT allowance (1.0.14) (2026-12-11)

- DigAPet pattern per UI save (editor spawns compile A at save, B at build-game, C at start-clients): A full-nostore bad-symbol (symbol completed ~1s after exit - editor writes EditorGenSymbol.json AFTER compile exit, so post-compile waits are blocked by construction), B full+store, C HIT. Episodes: 16:40:48 nostore -> 16:41:19 baseline -> 16:41:39 HIT; 16:44:19 nostore (1.0.11, 15s post wait exhausted) -> 16:44:50 baseline -> HIT; 16:53:21 nostore (1.0.12) -> 16:53:51 baseline -> HIT; 16:56:30 + 16:58:52 nostore (1.0.12) -> 17:00:18 nostore (1.0.13) -> 17:00:49 baseline.
- 1.0.13 reg3 did not change this pattern for UI saves because spawn A never stores (bad symbol), so B always full-compiles; reg3 only helps once a snapshot exists for the current key+fingerprint (later no-edit spawns HIT, and text edits after a stored baseline HIT directly when symbol is good at entry).
- Fix 1.0.14: post-compile recheck shortened to 2s; snapshot stored even when still bad, flagged Meta.SymbolBad; HIT gate allows serving such snapshots via snapSymbolServeOK (meta flagged + current symbol good + same .fcc generation + no remap-restore). Merge path unchanged (still blocked by bad prev symbol).
- Tests: TestSnapSymbolServeOK table (6 cases) + existing suites + sandbox stability all pass. SHA 2BCBF638...
- Expected: UI save -> A full compile ~25-40s stored (full-stored + symbolBadAtStore), B HIT ~1s, C HIT. If B still full-compiles, shadow will show whether symbolBadAtStore snapshot was rejected by snapSymbolServeOK conditions (reason hit:symbol-bad-snapshot).

## 47. Cross-project lock contention hang -> per-project locks (1.0.15) (2026-12-11)

- Incident: DigAPet compile acquired the single global cache lock at 17:05:57; its holder died without cleanup (window closed/killed), orphaning .lock. PVZ spawn at 17:07:05 waited in acquireLock poll (disk idle, editor apparently frozen) because stale reclaim needed lock age > 10 minutes; its own 240s deadline would delegate at 17:11:05. Cross-project shadow records that day showed 58-91s ms spans including lock waits.
- Why a lock at all: two wrapper processes for the SAME project (save-trigger + build-game triggers are separate processes) must not concurrently store snapshots to the same key dir, restore editorGen, or copy compiled output. Different projects share nothing mutable except the append-only shadow-log (snapshot dirs are keyed by cwd+inputs).
- Fix: per-cwd lock files (locks/<sha256(cwd)[:16]>.lock) + heartbeat touch every 10s while held + stale reclaim at 60s without heartbeat + lockMs in shadow-log. Same-project serialization unchanged; cross-project parallelism restored; orphan impact bounded to same project <=60s.
- Tests: TestLockNameForCwd, TestAcquireCacheLockStaleAndHeartbeat (orphan reclaim, heartbeat freshness, release removes). go vet/test + sandbox stability pass.
- Note: a wrapper process already running keeps its old binary/lock behavior until it exits; swaps take effect from the next spawn.

## 48. PVZ reggate loop: editor-vs-compiler symbol serialization -> canonical symbol hash (1.0.16) (2026-12-11)

- PVZ under reg3 (1.0.13-1.0.15): every spawn gate-blocked hit:reggate,merge:reggate (~27-78s full compiles), never HIT. DigAPet HITs intermittently (its editor/compiler serializations happen to match).
- Mechanism: meta RegHash is computed AFTER compile from the compiler-written EditorGenSymbol.json; the next spawn computes it from the editor-written regeneration. Raw byte hashes of the two serializations differ (key order / array order / whitespace) despite identical semantic content (verified: canonical forms equal, raw snapshot-vs-current equal only within same writer lineage).
- Fix: symbolCanonicalHash - suffix-normalize, JSON-parse, recursively sort arrays by canonical element form (maps sorted by Go marshal), hash the canonical bytes. Parse failure falls back to raw normalized bytes. TestRegFingerprintCanonical pins reorder-equality and content-change inequality.
- Expected: one transition full compile per project (canonical hash differs from stored raw hash), then stable HITs across editor/compiler serialization flip-flop. Spawn pairs after transition are the verification (PVZ next two Runs).

## 49. PVZ reggate every spawn: editor/compiler ID divergence -> skeleton fingerprint (1.0.17) (2026-12-11)

- PVZ under reg3/canonical (1.0.13-1.0.16): gate-blocked on EVERY spawn (27-78s), never HIT, despite snapshot/current symbols being raw-equal whenever compared within one writer lineage. DigAPet HITs intermittently under same builds.
- Mechanism: meta RegHash is computed after compile from the compiler-written EditorGenSymbol.json; next spawn computes from editor-written regeneration. The two writers assign numeric IDs (Components/Props/Events, UIDSeed base) by their own iteration orders - semantic content identical, ID VALUES permuted. Canonical byte hashing (1.0.16) cannot converge differing ID values.
- Fix: symbolSkeletonHash - namespace name + per-FileSpace sorted (section -> sorted entry names with sorted member names from Props/Funcs/Vars/Items/Params/Members), all IDs dropped. Verified offline: skeleton(snapshot)==skeleton(current) for PVZ; TestRegFingerprintSkeleton pins reorder+re-ID equality and member-rename inequality; TestRegFingerprintV3 fixtures updated to real schema.
- Safety: HIT still requires egenFingerprint (.fcc generation) match and good current symbol for bad-snapshot allowance; skeleton equality means registration names/structure unchanged. One transition full compile per project to re-baseline skeleton hashes.
- Pending live check: PVZ next two spawns - expect one transition full (gate-blocked/full-stored) then HIT.

## 50. PVZ still full-compiles on UI-save spawn A: entry wait too short for editorGen regeneration (1.0.18) (2026-12-11)

- PVZ under 1.0.17: transition full-stored 17:27:04, HITs 17:27:08 (1626ms) + 17:27:50 (1104ms) prove skeleton fingerprint works. User UI text edit (0/100 -> 69/100, Mail_V2.ui saved 16:59:17 pattern repeated ~17:28) -> spawn 17:28:32 full-stored symbolBadAtStore=true (37.4s FE pair).
- Mechanism: save-triggered spawn A fires while editor is still regenerating editorGen (symbol missing/partial at entry); 6s entry wait expires before regeneration completes (~10-20s), so HIT/merge gates see bad symbol and wrapper full-compiles (storing flagged snapshot). Next spawn HITs via allowance. Net per UI save: 1x full (~37s) + HITs.
- Fix 1.0.18: entry waitGoodSymbol budget 6s -> 20s (only paid when symbol is bad at entry; good-symbol spawns unchanged). Expected: spawn A waits for regeneration then HITs (~regen time + 1s) instead of full compile.
- Pending live check: PVZ UI text save -> spawn A verdict HIT (ms ~ regen wait + 1s) instead of full-stored.

## 51. 1.0.18 verified live (entry-wait HIT); adaptive symbol wait (1.0.19) (2026-12-11)

- PVZ spawn 17:30:52 (first under 1.0.18, right after UI save): HIT ms=11058 (FE pair 11.2s) - entry waitGoodSymbol(20s) caught editorGen regeneration completion, then HIT-served. No full compile. Subsequent spawns HIT ~1s.
- Remaining perceived cost on save-triggered spawn = editor regeneration time itself (~10s for PVZ), which no wrapper wait strategy can remove; editor-side await-regen-before-spawn is the v2 loader candidate.
- 1.0.19: waitGoodSymbol early-exits when egen signature is stable >=2s while still bad (semantic bad), instead of burning the full budget; egenSignature extracted and shared with waitStableEgen. TestWaitGoodSymbolEarlyExit added.
- SHA 32B0648D...

## 52. HUD breakage from bad-symbol snapshot serves -> safety revert (1.0.20) (2026-12-11)

- PVZ: CustomUI creation failed for ALL UI types (160 log lines, HudAssetID empty) on runs at 17:33:45-17:39:07. Correlation: every failing run was served by HIT from a snapshot stored with SymbolBad=true (stores at 17:29:09 flagged -> HITs 17:31:03/17:32:41; 17:37:02 flagged -> HITs 17:37:05/17:38:15). The HIT at 17:39:14 took the silent delegate path (fresh real compile) and HUD worked again (user-confirmed).
- Mechanism: snapshots compiled from incomplete editorGen generations embed an incomplete registration graph; serving them (even with skeleton-equal fingerprints) leaves HUD assets unregistered at runtime. The 1.0.14 allowance (store-bad + serve-when-current-good) is therefore unsafe - removed in 1.0.20: bad snapshots are neither stored nor served; post-compile recheck still converts transient-bad to good stores when the symbol completes within 2s.
- Also: delegateDirect now shadow-logs verdict delegate-direct with joined args (the 17:39:14 silent spawn was the last unlogged path; its trigger args will be visible next time).
- V2 skeleton (wrapper/gates.go) currently implements the old allowance - must be aligned to 1.0.20 semantics before parity work continues.
- Cost of revert: UI-save episodes return to full-compile-then-store on the following spawn (correct HUD), until a proven-safe symbol-free serve (M1 in compiler-incremental-research.md) is designed with post-hoc invalidation.

## 53. HUD breakage root cause (REA) + PVR parallel-crunch corruption (2026-12-11 evening)

- PVZ HUD: CustomUI creation failed for every UIType (160 log lines 17:33:45-17:39:07, HudAssetID empty). Correlation: every failing run was served by HIT from flagged bad-symbol snapshots (1.0.14 allowance) or skeleton-fingerprint HITs across ERes ID permutations (1.0.17). Fresh full compiles (delegate at 17:39:14) were clean.
- REA verdicts (docs/audits/regid-permutation.md): compiler LoadSymbolFile is READ-ONLY (UIDSeed -> counter); it never writes EditorGenSymbol.json. Editor rerandomizes ERes/EResKey IDs (Math.random) and the Res graph ID on EVERY GenerateEditorLib. PVZ symbol is 96% volatile ERes section; serving blobs compiled under one ERes generation against another generation's registrations leaves HUD assets unregistered at runtime.
- Therefore skeleton fingerprinting (1.0.17, IDs dropped) is UNSAFE for HIT serving: skeleton-equal generations can have permuted ERes IDs embedded in blobs vs current symbol. 1.0.21 restores canonical hashing WITH ID values (1.0.16 semantics): any ERes churn -> full compile (correct), identical symbol -> HIT (DigAPet-style).
- GIF atlas white in game: PVR files regenerated 16:13:36 by the pvr-parallel batch (Promise.allSettled over Android/WebGL/Ios crunch calls on the shared H0 encoder) are corrupted while merged_image.png is correct (8521 nonzero px, 0 white). Mitigation: backed up all three platform PVRs to .bak20261211 for editor regeneration via sequential M() crunch; pvr-parallel spec moved to superseded; final13 candidate built without it (swap on next editor close).
- Snapshot-vs-current symbol ID diff evidence: 136/219 name->ID entries differ (ERes enums carry random negative IDs per generation).

## 54. Correction: GIF white was missing PVR after backup, not proven parallel corruption (2026-12-11)

- After backing up all three platform PVRs to .bak20261211 (16:13:36 parallel-batch files), editor never regenerated them across the final13 session (17:27-17:41 spawns/runs): M() runs only from U() on GIF import/refresh, not on scene load, and B() cached branch (frame guard) returns without building. Game/editor fetches of merged_image.pvr 404 -> white texture. User-visible white path is fully explained by the missing file; parallel-crunch corruption remains UNPROVEN (no decode comparison was ever made).
- Action: restored all three PVRs from .bak (byte-identical, sha verified in session log) - GIF should display again without any regeneration. final13 (no pvr-parallel) remains live as a harmless simplification; pvr-parallel may be reinstated only with a decode-level test (fake-compiler style PVR fixture), not on suspicion.
- Lesson: Cache/ deletions are not automatically regenerated by scene load for GIF atlases; any future PVR isolation must first force the M() path (touch GIF asset import) or restore immediately.

## 56. V2 shadow-parity soak staged live (2026-12-11 evening)

- Staging: live fccompile_external.exe is now the v2 soak build (wrapperVersion 2.0.0-shadow, defaultWrapperMode=shadow baked in, executorOverride=fccompile_external_v121.exe). V2 computes fingerprint+gates, logs shadow-v2.jsonl decision, RELEASES its lock, then delegates execution to the parked v1.0.21 binary (normal caching behavior from the editor point of view). The real compiler sibling is unchanged; v1 executor resolves it as before.
- Smoke (manual invocation in DigAPet cwd): exit 0, 58.4s wall (v2 cold fpindex hash 11.7s + v1 executor baseline-stored 46.3s after reg3->canonical transition... v1 record at 18:31:28 baseline-stored wrapper 1.0.21). v2 predicted baseline-stored (hit:reggate) - MATCH. Delegate -ver probe produced paired delegate-direct records in both logs.
- Parity tooling: tools/parity_report.py aligns records per key12 by order, maps verdicts to families (hit/pass-equiv/full/delegate), reports agreement + divergences with count slack made explicit. Smoke window since 18:30: 3 paired, 100% agreement, 2 count-slack groups (delegate/keyless records).
- Soak protocol: user runs editor normally (DigAPet + PVZ); target >=100 paired spawns; then analyze agreement + divergences before any serve-mode trial. Rollback anytime: restore fccompile_external_v121.exe over live exe (v1.0.21), shadow-v2 logging stops.
- Known soak cost: v2 shadow compute adds latency per spawn (cold fpindex ~12s first DigAPet spawn, index-warm expected <<1s). If editor spawns feel slow during soak, that overhead is the measurement instrument, not a regression - v1 behavior underneath is unchanged.

## 57. GIF white resolved: editor LoadImage cannot decode PVR + missing-file compounding (2026-12-11 evening)

- PVZ GIF atlas: preview picker animated fine (decodes source .gif frames directly) while UI material rendered white. User-authored spec gif-png-material (committed 2e5eeba) identifies the mechanism: editor GIF material loads texture via Unity LoadImage from CacheServerUrl .../WebGL/merged_image.pvr, and LoadImage cannot decode PVR containers - texture bind fails -> white. Game builds use pck-embedded PVR through the normal pipeline (unaffected).
- Compounding factor found during investigation: after PVR backup-isolation, editor never regenerated the missing PVR on scene load (M() only runs from U() on GIF import/refresh; B() cached branch short-circuits), so fetches 404'd. PVR regenerated at 18:38:53 under stock (post-restore) is byte-identical to parallel-batch file (sha a3f807ca...) - parallel crunch corruption DISPROVEN for this atlas.
- Live app.asar was found restored to stock (d3105967...) at check time (user session 2e5eeba) - none of the final13 patches active. Candidate final14 (8846056E...) = current specs incl. gif-png-material, built and syntax-verified, awaiting editor close to swap.
- Fake-compiler identity verified: stub exe 5,088,768 B sha 73a47379... vs real compiler 11,980,288 B a5d003dd... - distinct binaries, no confusion in staging layouts.
- Repo pushed to GitHub (xb2rk/craftland-patcher): main + tags v1.0.x, LFS 59MB. Restructure to V2 layout deferred until parity soak + loader/GIF trials pass (docs/RESTRUCTURE-PLAN.md).
- V2 serve smoke (DigAPet manual spawn): baseline-stored then HIT 0.7s (hashMs 39 warm fpindex) - v2 serve path live-equivalent on first real spawns.

## 59. Bare -c optimize flag was delegating silently (fixed in v1 1.0.22 + v2) (2026-12-11)

- Editor optimize compiles pass a bare -c (CompileInternal args: -d when not optimizing, -c when optimizing). Wrapper arg parsers (v1 valueFlags and v2 flagSpecs) both treated -c as a VALUE flag: at end of args it consumed nothing -> delegateDirect (silent full compile by real exe, no cache, pre-1.0.20 not even logged). Only 3 of 199 spawn lines today literally contain -c, but every optimize-mode build-game spawn is one of them by construction.
- Fix: -c is a bool flag in both parsers (v1: valueFlags false + bool case; v2: flagSpecs BoolFlag). v2 TestDiscoverDashCBoolFlag + delegate-table case updated. Live smoke (DigAPet, -c args, v2 serve): canonical path taken (gate-blocked full compile stored), NOT delegate-direct.
- fccompiler.exe vs fccompile_external.exe: GetCompilerPath prefers external when present (it is, our wrapper) - internal name is only a fallback and the version-probe log text. No shim needed. Release dir fccompile.exe is byte-identical to fccompile_external.real.exe (a5d003dd...).
- GIF final13 note: live asar was found restored to stock by user session (gif-png-material spec committed 2e5eeba); final14 candidate built from current specs (8846056E...) awaiting editor-close swap.

## 60. Final15 ready; live asar is stock (user bisect state) - swap pending editor close (2026-12-11 evening)

- Live app.asar hash d3105967... (stock) at check time; editor running. User bisect commit 50bd7e3 removed GIF frame-extraction guards from atlas-skip (cached importer branch skips atlas registration -> GIF UI regression).
- Candidate final15 (CFA8DB77...) built from current specs: final13 set minus frame guards plus gif-png-material. Verified: validate OK, node --check EV/GD OK, leaf diff vs stock = 11 patched files.
- Baseline on stock since 18:40 (tools/verify_gif_hud.py): HUD failures 0, PVR file present byte-identical to parallel-batch copy (a3f807ca...), wrapper verdicts continue (gate-blocked/full-nostore from editor spawns). GIF visual on stock reported normal by user.
- Pending (needs one editor close by user): swap final15 in, reopen PVZ, verify GIF on UI + HUD zero failures via verify_gif_hud.py --since <swap time>, then decide gif-png-material keep/drop (PVR LoadImage works on stock, so spec is belt-and-suspenders; PNG path also works).
- Fake-compiler exe identity confirmed distinct from real compiler (5,088,768 B sha 73a47379... vs 11,980,288 B a5d003dd...).

## 61. GIF transparent under final15: gif-png-material delta isolated, spec superseded (2026-12-11 evening)

- Live app.asar found at final15 (CFA8DB77...): user reports GIF sprite transparent / not animating (no longer white box). Stock = normal (user-verified twice).
- Full merged_image inventory on stock: 36 occurrences. Editor Texture2D-resource URLs built from CacheServerUrl exist at exactly 2 sites (GD M() @607409, EV L() @828008) - both were covered by gif-png-material. Remaining .pvr refs in final15 extracted (10) are packaging/local-crunch paths (1370/EGD packageAtlas, GD G()/EV M() local PVR ensure) - correct to keep for game builds.
- GD M() evidence: texture resource data = URL string f (L(A, path/Texture, Texture2D, S(f))); material Unlit/Transparent Colored _MainTex=A; UIAtlas sprites from atlas.json. Stock PVR texture renders in editor (user-verified), so the Unity-side Texture2D pipeline DOES decode PVR here - the LoadImage-cannot-decode-PVR premise of gif-png-material is refuted for this path. Feeding PNG bytes to the PVR-expecting decoder plausibly yields alpha-0 (transparent), and the frame-switch animation then appears not to run.
- Delta isolation: final15 vs stock for this atlas texture = gif-png-material (frame guards already removed by user bisect 50bd7e3; atlas-skip freshness guards do not alter texture bytes/URL). Conclusion: supersede gif-png-material; final13 white-box cause was the frame-guard atlas-registration skip (B() cached branch), already fixed in specs.
- Action: spec moved to specs/superseded/; candidate final16 rebuilt from current specs (no gif-png-material), PVR texture URL restored. Swap pending editor close; verify via tools/verify_gif_hud.py --since <swap>.

## 62. GIF verified working on final16 (2026-12-11 evening) - GIF issue closed

- final16 (0899E299...) swapped live at 18:54:52 (editor closed; final15 parked as resources/app.asar.final15-CFA8DB77). User confirms GIF animated again on UI.
- Evidence (tools/verify_gif_hud.py --since 18:54:52): HUD failures 0, PVR load-cache fetches 1, PVR file intact (4194372 B, sha16 a3f807cae96c...). RESULT PASS rc=0.
- Root-cause chain closed: (a) white box = atlas-skip GIF frame-extraction guards skipping atlas registration on cached importer branch - removed by user bisect 50bd7e3; (b) transparent/stalled = gif-png-material feeding PNG into the PVR-expecting editor texture pipeline - spec superseded, PVR URL restored in final16. Game builds unaffected throughout (pck-embedded PVR).
- Tag v1.0.22 present on GitHub (ls-remote refs/tags/v1.0.22). V2 restructure step1+step2 committed/pushed; wrapper refactor split + parallel-iso integration committed 78bd66f (parallel subagent README finalization + REA audit still pending at this writing).

## 63. REA verdict: PVR crunch parallel-safe across platforms; pvr-parallel restored (2026-12-11 evening)

- REA audit docs/audits/rea-parallel-safety.md (392 lines): H0 (webpack mod 69053, EV/GD copies) spawns a fresh PVRTexToolCLI.exe per call via child_process.exec, writes directly to <base>/<platform>/merged_image.pvr, no WASM/canvas/singleton/temp file. Distinct-platform concurrent crunches are SAFE; same-destination concurrent calls race (gate per destination, not globally). Sibling R/ot uses unique tmp+rename (not used by stock calls).
- fccompile (REA open ok a5d003dd... + pclntab/call-scan fallback, addresses cross-checked vs regid-permutation.md): Q2a ID assignment deterministic (21 ++counter sites, parse order; counter-touching ∩ map-iterating = empty; residual: _TopologicalSort map ranges, amendment requested). Q2b blobs embed IDs and element order varies (map ranges in GenPreCompileAssembly/writers) - gate iso-compiles canonically, never raw-hash. Q2c app-level single-threaded confirmed (0 app newproc/WaitGroup callers). Parallel iso-compile in separate processes with separate output roots therefore remains the right shape.
- Action: pvr-parallel spec restored from superseded with safer semantics (Promise.allSettled + rethrow first rejection, preserving sequential error propagation; old superseded version swallowed rejections). Candidate final17 = final16 specs + pvr-parallel. Swap pending editor close; verify via build timing + PVR existence/hash per platform after one game build.

## 64. Parallel iso-compile complete; REA amendment + empirical two-run diff (2026-12-11 evening)

- Parallel iso-compile (wrapper/paralleliso.go): partition by connected components over ScriptDepend reachability between changed graphs (never split linked graphs), bounded workers min(4,NumCPU), each shard iso-compiled in own temp dir/editorGen copy, per-shard mergeFromIso, union in prev space; canonical oracle only (canonGraphStr per graph, StringCollection gate, blob-set + canonicalManifestString + GraphID2Path == prev); any failure falls back to sequential with detail parallelIsoFallback. Env FCC_V2_PARALLEL_ISO, default OFF. Added graphs always fall back; missing-path guard + test included in final diff.
- Staging evidence (fake compiler, FAKE_ID_DRIFT=0, FAKE_SLEEP_MS=700): sequential PASS 1 call 1.19-1.42s; parallel PASS 4 calls concurrent (log span 17-45ms), canonical manifest/per-graph forms equal sequential baseline, untouched blob byte-identical; wall not asserted (fixed 700ms sleep dominates both). Divergence flagged by implementer: production runs no second sequential compile per spawn (would negate gains); always-on oracle = per-shard gates + canonical checks.
- REA amendment (rea-parallel-safety.md section 6): REA provider_timeout (Ghidra 330s startup deadline; targeted _TopologicalSort decompile same timeout, not retried per bounds). Residual risk stays OPEN but narrowed: _TopologicalSort ranges two maps early, no sort.* in app binary, PushFile2Schedule preserves discovery order - static evidence cannot tell if queue seeds from ordered list or map range.
- Empirical two-run diff (real compiler, DigAPet, same inputs, sequential runs 86.5s/67.9s): 215 output files both runs, 70 byte-identical, 145 differ, 0 only-in-one-run; compiler does NOT write EditorGenSymbol.json (bytes unchanged). Byte diff therefore confirms Q2b nondeterminism but cannot isolate ID permutation from element-order randomization. Mitigation stands: canonical (name-resolved) gating everywhere, never raw blob/ID equality across compilations; parallel iso oracle is canonical-only.
- Verification by parent session: go vet clean, go test -count=1 PASS (34.7s), fake-compiler 11/11. Live wrapper unchanged (parallel iso env-default OFF; enabling is a separate live trial with FCC_V2_PARALLEL_ISO=1).

## 65. Parallel-iso LIVE trial (real compiler, DigAPet): wiring proven, StringCollection gate blocks serving (2026-12-11 evening)

- Live exe rebuilt from current wrapper (parallel-iso included, env default OFF) = 28EA3B2C...; previous serve parked as fcwrap2_preparallel_C1FC6EEF.exe. Post-swap HIT and full paths verified working (exit 0).
- Trial 1 (Mail+Weather blank-line edits, FCC_V2_PARALLEL_ISO=1): merge attempted, detail parallelIsoFallback=single-dependency-component (both graphs sit in the one 195-graph ScriptDepend component - DigAPet graph is a single giant component plus 18 singletons). Sequential stub then failed StringCollection (PlayerData identifier), full compile stored baseline for the new key. 151s total, exit 0, sources restored byte-exact.
- Trial 2 (prev normalized via HIT on Mail/Weather state, then OnlineRewardSaveCodec + DailyLoginSaveCodec blank-line edits - both singleton components): parallelIsoShards=2, parallelIsoWorkers=4, concurrent shard iso in 1.9s, but shard-0 failed the StringCollection gate -> parallelIsoFallback=shard-0-stringcollection -> sequential stub also fallback-stringcollection -> full compile stored baseline (71s), exit 0, all 4 sources restored byte-exact.
- Conclusion: StringCollection is project-global, not per-graph-literal-derived, so a shard iso-compile cannot pass the SC gate as-is. Parallel serve would need an SC union + blob SC-index remap design (new transform, needs its own staging proof) before FCC_V2_PARALLEL_ISO can be enabled live. Until then flag stays default OFF; the attempt is fail-closed (correct outputs via fallthrough, proven twice live). Same SC gate also blocks sequential stub-serve on DigAPet (pre-existing).
- shadow-v2 records now 15 (parity still far from >=100; needs normal editor use). final17 asar swap still pending an editor close (editor running with PVZ).

## 66. Parallel-iso serve PASS on the real compiler (DigAPet live trial, 2026-12-11 evening)

- Journey after section 65: SC union oracle (subset+union set checks, prev SC bytes in final output; 424ffe9) -> observability (parallelIsoScBad/ScErr samples in shadow-log detail; dec5b0c) -> missing shard SC file = empty set (compilers write no SC when staged graphs have no collected literals) -> source-literal extraction fallback extractSourceSCEntries when shard SC is missing (compiler collects only non-empty literals outside function bodies, import paths excluded; col = 0-based quote offset, verified against all 731 prev SC entries) -> singleton graphs absent from ScriptDepend (18 in DigAPet) skipped in final assembly when absent from both merged and final manifests (fail-closed otherwise).
- Trial 10 (2 singleton codec graphs, FCC_V2_PARALLEL_ISO=1, FCC_STUB_SERVE=0): verdict PASS path=merge serveMs=3022, parallelIsoSec=2, shards=2, workers=4, transformed=2 - versus 66-79s for a full DigAPet compile. Exit 0; sources restored byte-exact; post-restore full compile left Temp consistent.
- Latest merge record in shadow-v2: 2026-12-11T19:34:59+07:00 verdict=PASS serveMs=2906 (see shadow-v2.jsonl tail for the stub-on/hit sequence around it).
- Live exe now carries the full stack (SC union + extraction + singleton fix). Flag remains default OFF: enabling for editor spawns requires launching the editor with FCC_V2_PARALLEL_ISO=1 (trial 10 used full-iso shards via FCC_STUB_SERVE=0; stub-on shard behavior is covered by the parallelIsoScBad observability if it ever falls back). Sequential stub-serve on DigAPet still fails its SC gate for the giant closure (pre-existing, unchanged).
- Hash lineage this evening: 28EA3B2C (parallel dormant) -> 406E394E (SC union) -> A1925D2D/5718D22A (debug builds) -> FF39C146 (missing=empty) -> 8A375513 (source extraction v1) -> DE61A317 (import skip) -> C72CB2E0 (func-body aware) -> 40A50AFC (singleton manifest fix, PASS). Predecessors parked in release dir.

## 67. graphpair split done; TopologicalSort empirical closure attempted (inconclusive, mitigated) (2026-12-11 evening)

- Refactor: graphpair.go 866->742 lines; msgaccess.go (81) + genmaps.go (63) split by mechanical top-level moves (bodies verbatim, imports pruned per file by go vet). Vet/test/fake 11/11 green. Commit 87de8d7. mergeFromIso (~700 lines) remains deliberately unsplit: extraction needs threading ~15 locals through a context struct - scheduled as its own careful change with full test gates, not a mechanical slice.
- TopologicalSort risk (REA section 6, still open): three empirical closure routes attempted on DigAPet two-run outputs and all inconclusive for real-compiler format: (1) byte diff 145/215 differ (Q2b element-order nondeterminism, cannot isolate ID permutation); (2) genMaps name->ID: real compiled outputs contain NO .fccb assemblies (208 extensionless graph blobs + manifests; .fccb is fake-compiler-only), so genMaps is empty in the real flow too - successful trial records show pairs={} yet transforms PASS via flat/name fallbacks; (3) collectPairs A-vs-B per graph: returns empty pairs for real graphs (same empty-maps condition). Name->ID allocation is therefore not directly observable from compiled outputs with existing decoders.
- Disposition: risk stays OPEN but mitigated - every serve/merge comparison is name-resolved canonical (never raw ID/blob equality across generations), within-compile ID consistency is internal to the compiler (both independent full compiles exit 0 and the editor accepts their outputs), and parallel iso remains default-OFF until a full editor-session trial. Full closure needs the REA decompile of _TopologicalSort @0x83AC40 (provider_timeout twice) or a decoder-level type-declaration walker.
- Status: shadow-v2 parity 37/100 at last count; final17 (6ADD9C03) swap still pending editor close (editor running at every check today); FCC_V2_PARALLEL_ISO editor-session trial still pending user relaunch with env set.

## 68. mergeFromIso manifest phase extracted to manifestphase.go (2026-12-11 evening)

- Behavior-preserving extraction: mergeiso.go 1090->770 lines; new manifestphase.go (368 lines) holds the ScriptDepend manifest-rewrite phase (329 lines verbatim: name-map builds, remapTypeID/remapEventID/remapItems closures, changed+added entry rewrite, manifest write) behind manifestPhaseCtx{prevManifest, isoManifest, changedGIDSet, added, isoCompiled, prevCompiled, mergedDir, mapsI, mapsP, flat, prevEventByID, isoEventByID}. run() returns (verdict, nameMapped); caller maps non-empty verdict through the existing fail closure - gate order/verdicts/detail fields unchanged.
- Gates: gofmt/vet clean, go test -count=1 PASS, fake-compiler 11/11, parallel staging PASS (exercises the phase through mergeFromIso). Live exe rebuilt (5AEA87A9..., predecessor parked) and a sequential full-iso merge trial on DigAPet recorded latest merge shadow-v2: 2026-12-11T19:34:59+07:00 verdict=PASS serveMs=2906.
- This closes the last deliberately-unsplit monolith from the refactor pass (graphpair split in 87de8d7, manifest phase here). Remaining open items are all user-session ones: final17 swap on editor close (still running at last check), FCC_V2_PARALLEL_ISO editor-session trial, parity accumulation (37/100 at last count + trials since).

