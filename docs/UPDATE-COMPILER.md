# Playbook: khi fccompile_external.real.exe đổi bản

Áp dụng khi compiler thật (`fccompile_external.real.exe` nằm cạnh wrapper trên máy cài) có phiên bản mới: đổi hash, đổi định dạng output (proto mới), hoặc đổi bất biến nào trong các bất biến đo ở Pha 1. Mục tiêu: chứng minh lại tính xác định theo từng không gian ID trước khi bật lại merge, thay vì tin giả định cũ.

Nguồn phương pháp: [đo lường Pha 1–2 mục 1, 4, 12, 17–19](measurements/PHASE1-2-MEASUREMENT.md) và [REFACTOR-NOTES mục 4](../wrapper/REFACTOR-NOTES.md) (các điểm giòn xếp theo mức độ có thể vỡ âm thầm).

## Bước 0 — Lấy hash và đóng băng hiện trạng

1. Đóng Studio. Tính hash compiler thật mới và cũ:

```powershell
Get-FileHash -Algorithm SHA256 "<resources>\LocalData\Utilities\UGCLanguage\release\fccompile_external.real.exe"
Get-FileHash -Algorithm SHA256 "<resources>\LocalData\Utilities\UGCLanguage\release\fccompile_external.exe"
```

Lưu ý hash của wrapper đang cài và mốc lịch sử trong [README gốc](../README.md) (park `fccompile_external_v97.exe` = `80091be4...`). Nếu hash compiler thật đổi khác mốc đã biết (đợt đính chính mục 14 đo lường ghi nhận tiền tố `A5D003DD8319` cho bản thật tại thời điểm đó), phải đi hết các bước dưới trước khi cho wrapper merge lại.

2. **Không** cài wrapper mới đè lên bản đang chạy cho tới khi sandbox xanh (mục 5). Bản park hiện tại là đường lui.

## Bước 1 — Đo đa thế hệ trên nguồn không đổi

Phương pháp đã dùng (mục 1 đo lường): lấy **cùng một trạng thái nguồn** của bản sao sandbox (280 graphs), chạy full compile bằng compiler mới **ba lần liên tiếp** (genC/genD/genE), rồi so sánh từng cặp C–D, C–E, D–E cho từng graph (840 cặp graph) theo từng vị trí/tính chất:

| Vị trí cần đo lại                                      | Cách đo                                                                                                                                      | Mốc đợt trước (compiler cũ)                                                                                    |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `VarDef.TypeID` theo tên biến                          | So theo tên biến giữa các thế hệ                                                                                                             | 8124/8124 (100%), registry nhỏ 1..379                                                                          |
| `Func.Type` định nghĩa theo tên hàm; call site toàn bộ | Đa tập/graph                                                                                                                                 | 12606/12606 và 840/840 (100%); user funcs phần lớn là 1011                                                     |
| Thứ tự `SubCallerData` (name+id) theo từng hàm         | Ghép cặp lai theo thứ tự                                                                                                                     | 12606/12606 (100%) — cơ sở cho paired-walk theo thứ tự                                                         |
| Thứ tự `Functions` (tên hàm)                           | Theo tên hàm                                                                                                                                 | 840/840 (100%)                                                                                                 |
| `ReturnType` registry nhỏ (< 100000)                   | Theo tên hàm                                                                                                                                 | 6783/6783 (100%)                                                                                               |
| `ReturnType` custom (≥ 100000)                         | Theo tên hàm                                                                                                                                 | 5805/5823 (99,69%) — trôi đúng 6 hàm thuộc 3 kiểu logic do compiler sinh                                       |
| `Rule.EventType` đa tập/graph                          | Theo caller                                                                                                                                  | 729/840 (86,79%) — trôi ở custom events; ghép rule theo khoá chuẩn hoá, không theo thứ tự                      |
| Thứ tự `Variables`                                     | Theo tên biến                                                                                                                                | 347/840 (41,31%) — compiler xáo thứ tự phát sinh biến; ghép theo tên không bị ảnh hưởng                        |
| Manifest giữa các thế hệ                               | `ElementEnumValueIDs`, `ForceExportScripts`, `GraphID2Path`, `ModuleDepend` bằng nhau tuyệt đối; `ScriptDepend` chứa ID theo thế hệ nên khác | `StringCollection.json` không xuất hiện trong compiled cả 3 thế hệ (cổng kiểm tra file này "ngủ" ở project đó) |

**Cách đọc kết quả (đối chiếu độ ổn định theo không gian ID):**

- Các không gian registry nhỏ (< 100000: TypeID, DefParam Type/OutType, ReturnType nhỏ) phải là **identity** giữa các thế hệ. Nếu một không gian này bắt đầu trôi, giả định "stable registry" trong `mergeFromIso` vỡ — phải rà lại pairing/seed cho không gian đó trước.
- Các ID tự đặt ≥ 100000 (ReturnType custom, event custom) được phép trôi **theo generation**, nhưng bắt buộc khớp tên đã resolve. Nếu tên cũng không còn resolve ổn định (hoặc tên trùng nhau trong một generation), các index theo tên sẽ báo ambiguous/fallback — khi đó merge tự rơi xuống full compile (an toàn) nhưng hiệu quả merge mất; cần xử lý ở bước 2–3 trước khi kết luận "chạy được".
- Thứ tự `Variables` và thứ tự `Rules` vốn không ổn định ngay ở compiler cũ: paired-walk ghép theo **tên/khoá chuẩn hoá**, không theo thứ tự phát sinh — giữ nguyên nguyên tắc này khi rà lại.

Sản phẩm đo mẫu để đối chiếu phương pháp: `phase12_ext.py`, `phase12_iso.py`, `phase12_libs.py` (lưu ở Temp trong đợt đo) và toàn bộ bảng mục 1 đo lường.

## Bước 2 — Cập nhật Schemas trong compwire (nếu protocol đổi)

`internal/compwire/wire.go` chứa bảng `Schemas` (hằng số field ở `internal/wrapper/schemas.go`, accessor Msg ở `internal/wrapper/message.go`) tự viết theo protobuf thật (Graph/Rule/VarDef/FuncCaller/VarValue/Assembly…): số field, kind (packed ↔ lặp, varint ↔ fixed…), sub-message. Đây là điểm giòn số 1 của REFACTOR-NOTES: compiler đổi số field/kind thì decode/encode, paired walk, field-17 remap, `hasUnknownFields` đều đi theo layout sai — tệ nhất là **sai mà không fallback**.

Khi protocol đổi, phải sửa đồng bộ một lượt cả ba chỗ:

1. Bảng `Schemas` trong `internal/compwire/wire.go` (+ hằng số field trong `internal/wrapper/schemas.go`) (field number/kind/sub-message từng message).
2. Các số field cứng rải trong `merge.go`/`serve.go`/`stubshadow.go` — tại thời điểm viết: VarValue field 5 (IntValue), 14 (MapValue), 17 (Int64Value dùng lại làm ID); FuncCaller field 3/7/8/9; các offset trong `collectGraphSpaceIDs`/`transformGraph`.
3. `unwrapBlob`/`wrapBlob` (field 2 ContentData) và cách đặt tên blob (`findBlobKind` giải base64 phần đuôi tên file, neo vào component `./`) nếu compiler đổi cách đóng gói.

Field lạ được giữ trong `Msg.U` và bị `hasUnknownFields` chặn ở merge path — sau khi cập nhật Schemas, kiểm tra `Msg.U` của output compiler mới trên docs mẫu phải rỗng trước khi cho merge chạy.

Kiểm chứng tối thiểu sau khi sửa `Schemas`: `go test ./...` xanh, đặc biệt `TestWireRoundtrip`/`TestWireEmptyMsg` trong `wire_test.go` (tự dựng Msg nhỏ gồm Graph→Rule→FuncCaller→VarValue + 1 unknown field, re-encode byte-identical). Xem [docs/WRAPPER.md mục Test](WRAPPER.md).

## Bước 3 — Kiểm tra lại các điểm ngữ cảnh cụ thể

### 3a. Field 17 theo ngữ cảnh (prop vs event)

Field 17 của VarValue (`Int64Value`) được tái dùng làm ID theo ngữ cảnh hàm gọi — nhận diện bằng `strings.Contains` trên tên hàm, lặp ở ba chỗ (`collectPairs`, `transformGraph`, `replSpaceOfFunc`):

- `ReplicationData` → không gian **prop**: đệ quy qua List/Map nhưng reset tại FuncValue; chỉ remap khi giá trị iso resolve được trong index của thế hệ iso (tên `Comp.Prop` từ assemblies của thế hệ đó); sentinel/literal ngoài tập prop truyền thẳng nguyên vẹn.
- `DispatchEventToEntity` / `BroadcastCustomEvent` → không gian **event**: census genC ghi DispatchEventToEntity (188 giá trị) và BroadcastCustomEvent (1) toàn bộ khớp event; event ID là ID-theo-thế-hệ-trong-int64.
- Còn lại là DefLocalVar mang slot index cục bộ (7041 giá trị, ổn định theo vị trí), literal int64 của tham số giá trị (âm/sentinel), các sentinel nhỏ — **truyền thẳng, không remap**.

Việc phải kiểm tra lại: compiler/library đổi tên API (`ReplicationData`, `DispatchEventToEntity`, `BroadcastCustomEvent`) thì remap tắt lặng lẽ và chỉ còn `unmapped` để fallback (REFACTOR-NOTES mục 4.3). Census lại field 17 trên output compiler mới theo phương pháp mục 12 đo lường (đếm khớp prop/event/slot/literal) trước khi tin rằng remap còn đúng ngữ cảnh.

### 3b. Manifest ScriptManifest.json

Remap chỉ biết các trường `Scripts`, `ComponentItems`, `EnumItems`, `EventItems`, `PartialPropItems` (REFACTOR-NOTES mục 4.8). Trường mới xuất hiện → `fallback-manifest-shape` (an toàn, nhưng là tín hiệu compiler đã thêm trường ID mới cần bổ sung vào remap). `StringCollection.json` bị so sánh byte-equal giữa snapshot và bản iso.

Kiểm tra lại: diff tập khoá của manifest mới so với manifest compiler cũ; mỗi trường chứa ID theo-thế-hệ phải được remap theo tên hoặc seed identity như các không gian khác, không được chép nguyên ID của iso.

### 3c. editorGen / registration

- Chuỗi khoá đúng chính tả trong file thật: `EDITOR_GEN_RESOURCE_REGISTERATION_ID` (đánh vần "REGISTERATION"). Registration gate tìm bằng `strings.Index` lần đầu tiên trong `EditorGenSymbol.json`, suffix lấy theo tập ký tự `[A-Za-z0-9_-]` (REFACTOR-NOTES mục 4.5). Đổi tên khoá/định dạng JSON là gate mất tín hiệu.
- `symbolBad` dựa heuristic `ERes*` có Items rỗng hết; `egenFingerprint` chỉ tính `.fcc` + `editorGensymbol.json` (so tên không phân biệt hoa thường).
- `RegHash` trong `meta.json` của snapshot là hash nội dung `.prefab`/`.ui`/`.scene`/`.fab`: snapshot cũ chưa có trường này bị registration gate coi là lệch (chủ ý — một lượt full compile sẽ dựng lại). Xem thêm [ADR-003](decisions/ADR-003-registration-gate.md) và bài học lệch suffix tại [acceptance/RUNBOOK.md](acceptance/RUNBOOK.md).

### 3d. Member ID và stub generation (nếu chạm đường stub)

`normMemberID` bỏ phần `:line:col` khỏi member ID dạng `path:name:line:col`; `makeStubGen` pad dòng trắng để giữ đúng số dòng gốc từng member. Compiler đổi định dạng ID (thêm segment, bỏ col…) là vỡ khớp member giữa hai generation. Kiểm tra lại bằng ma trận stub ở mục 5 (đặc biệt khẳng định tương đương memberID path:line:col ở runtime chưa có lượt editor thật cho output stub-served — mục 14/16 đo lường).

### 3e. Giả định ngưỡng registry

Cặp iso→prev của sigtype/vartype/defparam và các ID return/event < 100000 phải là identity (mục 4.6 REFACTOR-NOTES). Nếu compiler đổi ngưỡng này, rà lại `mergeFromIso` và các seed sentinel (rtype/event âm identity, enum seed theo tên item) ghi ở mục 17 đo lường.

## Bước 4 — Xoá cache và dựng baseline sạch

Theo [README gốc mục quy trình cập nhật](../README.md) (bước 5): sau cập nhật lớn, xoá cache wrapper `%LOCALAPPDATA%\\craftland-fccompile-cache` để lượt đầu là baseline sạch thay vì merge từ snapshot thời compiler cũ. Cổng `egenFingerprint` đã chặn phần lớn trường hợp này; việc xoá cache vẫn là bước vận hành rẻ và dứt khoát khi compiler đổi bản. Snapshot meta hiện chưa lưu hash compiler thật (chốt compiler-hash chưa cài, xem [ARCHITECTURE mục 3f](ARCHITECTURE.md)).

## Bước 5 — Tiêu chí được bật lại merge

Chỉ bật lại merge (cài wrapper trên live) khi đủ cả năm điều kiện sau; thiếu một điều kiện thì giữ FULL (delegate compiler thật) cho tới khi bổ sung được:

1. **Bảng ổn định đa thế hệ đã đo lại** (bước 1): các không gian registry nhỏ identity 100%; mọi không gian trôi đã có đường remap theo tên và cổng `unmapped` bắt được trường hợp không resolve. Ghi bảng mới cạnh bảng mục 1 đo lường để đối chiếu.
2. **Schemas đồng bộ + test xanh**: bảng `Schemas`, số field cứng ở `merge.go`/`serve.go`/`stubshadow.go`, blob unwrap/wrap đã sửa đồng bộ nếu protocol đổi; `gofmt -l .` sạch, `go vet ./...` pass, `go test ./...` pass (đặc biệt wire roundtrip) — xem [docs/WRAPPER.md](WRAPPER.md).
3. **Census field 17 theo ngữ cảnh khớp lại** (bước 3a): prop/event/slot/literal phân loại được trên output mới; không còn giá trị treo sau remap (mẫu kiểm chứng mục 12: `missingNormal=0`).
4. **Sandbox suite xanh trên fixture dựng lại**: các script `phase12_newfile4.py` (thêm/xoá/đổi tên file, sửa thân hàm), `phase12_nocaptest.py` (sửa nhiều file đồng thời), `phase12_bodyprobe2.py`, `phase12_bigprobe.py` trong `wrapper/tests/` — fixture sandbox (`wrapper-test/projUi`) nằm ở Temp, dựng lại theo [crafttool fixture](TESTING.md) (mặc định dry-run, `--execute` mới chép thật). Tiêu chí PASS cụ thể lấy từ các bảng sandbox mục 17–19 đo lường (baseline-stored, PASS qua stub, full exit 1 đúng khi file mới lỗi cú pháp, `RegHash` đổi khi chạm `.prefab` → full compile).
5. **Registration gate về MATCH end-to-end**: sau lượt full compile đầu trên live với compiler mới, chạy cổng suffix của [acceptance/RUNBOOK.md mục 3](acceptance/RUNBOOK.md) bằng `check_logs.py --project` — chỉ Run tiếp khi `VERDICT: MATCH` ở cả ba nơi. `MISMATCH`/`INCONCLUSIVE` = không được Run, không sửa tay suffix.

Sau khi bật lại, theo dõi `shadow-log.jsonl` trong cache root: tỉ lệ `fallback-*` bất thường (đặc biệt `fallback-unknown-field`, `fallback-manifest-shape`, `fallback-unmapped` tăng vọt so với trước) là tín hiệu quay lại bước 1–3, không phải tín hiệu tắt hẳn merge — vì mọi fallback đều kết thúc bằng full compile đúng generation.
