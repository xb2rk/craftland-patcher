# CC12 Phase 3 (đường a) · Compiler tự viết ở mức canonical-equivalent

Ngày 16/12/2026, branch `phase3/emit` trên `phase1/resolver`.
Code: `lab/cc12-oracle/full/alloc.go` (lệnh `alloc`), test
`alloc_test.go`. **Phạm vi đợt này: deterministic allocator** — lát
cắt đầu tiên của đường (a) đã chốt: compiler tự viết với ID nhất
quán nội bộ, đối chiếu canonical, khôngbyte-exact với stock là có
chủ đích (xem PHASE2.md).

## Allocator đã làm

- Thứ tự cấp: import-topo (deps trước), tie-break theo slash path,
  trong file theo thứ tự khai báo. Counter bắt đầu ở effective seed
  `max(seed, 100000)`, pre-increment như stock.
- Không gian nào được cấp được học từ ground truth chứ không đoán:
  - types: `type|enum|alias|funcpoint|component` — **không** gồm
    graph names (registration string space) và **không** gồm tuple
    names (structural).
  - props: chỉ fields của component, khóa dạng `Owner.Member` —
    graph fields là locals, không phải props.
  - events: chỉ top-level header events — event listeners trong
    graph không được cấp event ID.

## Kết quả đo trên PVZ Assets (so với ground truth của stock compile)

| Space | Stock | Allocator | Missing/Extra | Thứ tự |
| --- | --- | --- | --- | --- |
| types | 89 | 89 | 0 / 0 | — |
| props | 14 | 14 | 0 / 0 | 13/13 cặp kề |
| events | 118 | 118 | 0 / 0 | 61/117 cặp kề |

Allocator xác định hoàn toàn: hai lần chạy cho cùng một trace
(unit test). Events thứ tự chưa khớp stock ở mức cặp kề — không
ảnh hưởng canonical (tên+owner là khóa đối chiếu), nhưng ghi nhận
để emitter dùng đúng khóa tên khi so khớp.

### Slice 3: emitter graph (.fcg) — CHƯA XONG, báo cáo trung thực

Code: `emitgraph.go`. Đã khớp được ở mức cấu trúc: Variables (đúng
tên/type/default cho các scalar thường gặp), Functions/Rules với
params list luôn ghi kể cả rỗng, DefParamInfos, declare bitfield
(12/13/20/21 = base/static/server), cột vị trí 0-based của ANTLR.

Chưa khớp — các nhóm lệch còn lại, theo thứ tự xuất hiện trong diff
đầu của corpus:

1. **ReturnType field 9**: chỉ một số caller mang nó (Compare có r=2,
   đa số subcaller không có). Ta đang ghi thừa ở GetSelfGraphProperty
   và thiếu ở chỗ khác.
2. **Operand literal**: stock để raw VarValue trong slot toán hạng;
   bản nháp bọc thành FuncValue(Literal) — cần literal-aware lowering
   ở mọi vị trí operand, không chỉ gán field.
3. **Vị trí CodeBlock**: của câu lệnh điều khiển bao ngoài (`if`
   token), không phải của `{`.
4. **Vector defaults**: field 8/11 opaque lồng nhau (đã dump mẫu,
   chưa decode cấu trúc con).
5. **Opcode table theo API**: callTypeOf cho builtin API cần bảng
   ID từ BuiltinSymbol APIs (hiện fallback 1012 + unresolved). Đây
   là phần lớn của 18.569 unresolved ban đầu; phần còn lại là
   shape khác nhau của từng opcode (Connect/Arithmetic operand
   codes, List/Map ops, entity cast `ui<T>.M()`, `player<Hud>.M()`).

Kết luận slice 3: graph emitter là một dự án RE riêng, ước lượng
theo hàng chục chi tiết đóng gói độc lập trên 282 graph. Không nên
coi là “gần xong”. Phần allocator + assembly (slice 1–2) vẫn khớp
hoàn toàn và là nền dùng được cho CC12.8/planner.

## Lát cắt tiếp theo (chưa làm trong đợt này)

1. **Manifest**: ScriptManifest gồm GraphID2Path + ScriptDepend
   (đã có bộ đọc trong `generation`).
2. Mỗi lát cắt phải qua corpus canonical compare trước khi sang lát
   tiếp; Publish giữ stock cho tới khi có runtime test mở game thật.

### Slice 2 đã xong: emitter assembly (.fccb)

Code: `emit.go` + bản vendored của codec ở `wire/` (bản sao tối
thiểu của `internal/compwire`, có ghi chú đồng bộ ở đầu file).
Schema được xác minh bằng dump .fccb thật (test opt-in
`TestPhase3DumpAssembly` trong package wrapper): enum ghi
`declare:1, base:[itemType]`, component ghi `declare:2, base:[164]`
cùng CmpProps/TypeComp, entity<T> resolve tới ID của T.

Kết quả trên corpus PVZ (`TestEmitCorpusCanonical`):
**9/9 file assembly khớp canonical tuyệt đối với stock, 0 unresolved**
(Enums với cả int/string itemType và giá trị tự tăng, component
ZombieStateComp đầy đủ props/default, 118 events theo tên, các file
tuple-only assembly rỗng đúng như stock). Lỗi tìm được trên đường đi:
aliasStmt prefix làm mất một nửa builtin decls (đã sửa ở Phase 1),
enumBlock nằm trong header node, và comparator phải bỏ ID số khỏi
dạng canonical (props/events) vì số khác stock là chủ đích của
allocator xác định.

## Giới hạn đã biết

- ID số của allocator tự viết sẽ khác stock từng lượt (nondeterminism
  của stock, PHASE2.md) — mọi consumer ghim số phải đi kèm cả bộ
  generation do allocator này sinh, không trộn với snapshot stock.
- Chưa cấp ID cho function locals/params, unnamed logic types và
  các không gian khác ngoài types/props/events.
- Thiếu resolve proof cho overload/owner (PHASE1.md giới hạn) — khi
  emitter cần ID của một lời gọi, sai owner sẽ sinh sai ID. Đây là
  cổng tiếp theo phải vượt trước khi emitter có ý nghĩa.

## Phase 3.1–3.4

### Cổng đối chiếu

`TestEmitGraphCorpus` đọc graph theo `GraphID2Path` và đối chiếu assembly theo `OriginalScriptPath`. Chạy mặc định với ba biến bên dưới để lấy verdict. Thiếu graph, dư graph, payload khác, parse lỗi, operand thiếu bằng chứng hoặc binder còn diagnostic đều làm test fail. Chỉ đặt `FC_PHASE3_REPORT_ONLY=1` khi cần thu thập kết quả nghiên cứu.

```powershell
$env:FC_TEST_INDEX_ROOT = Join-Path $project 'Assets'
$env:FC_PHASE3_STOCK_DIR = Join-Path $project 'Temp/UGCLanguage/compiled'
$env:FC_TEST_BUILTIN_SYMBOL = Join-Path $reviewedLibrary 'BuiltinSymbol.json'
go test -count=1 -v -run '^TestEmitGraphCorpus$' .
```

Chạy trong `lab/cc12-oracle/full`. Dùng mirror đi kèm 47 thư viện đã review. Canonicalizer lấy vai trò operand từ profile của wrapper, lấy tên thuộc tính qua cạnh `TypeComp.Props → TypeProp.ID`, rồi giữ kiểu, giá trị default, thứ tự các operand, payload nested và field lạ. Graph registration được ghép qua manifest của stock và đường dẫn nguồn của candidate. Candidate vẫn chưa phát sinh manifest riêng. ID chưa có binding giữ nguyên số để xem diff và chặn verdict khi xuất hiện trong operand nhạy với generation. Bảng partial properties và builtin owner ngoài assembly candidate vẫn là phần thiếu của lab. Replay wrapper tiếp tục kiểm những trường hợp này bằng generation validator gốc.

### Binder và IR

`binding.go` giữ scope cho local và tham số, chọn field cùng graph, kiểm alias import rồi đối chiếu arity và kiểu exact. Chữ ký builtin lấy từ header `.fcc`, API ID lấy từ mirror cùng thư viện. AST lời gọi đi qua binder thành IR gồm target, kiểu và toán hạng đã resolve. Wire lowering dùng target đó trực tiếp. Lời gọi mơ hồ, out argument, instance dispatch, overload cần conversion hoặc kiểu chưa suy ra đều tạo diagnostic. Lớp IR mới bao phủ đọc biến và lời gọi với toán hạng đơn. Statement, control flow và các biểu thức phức tạp vẫn đi qua emitter thử nghiệm cũ. CLI `emit-graph` trả mã lỗi trước khi ghi file nếu biết có output thiếu hoặc không hợp lệ.

### Bằng chứng

- REA đọc `dist/server_syntax.js` và `dist/server_semantic.js` của extension 1.11.1. Báo cáo cấu trúc `ev_a3c5ad8a2489d704b50df7eaeb9e42349e897542d33a87582b08998e429459bf`. Chạy riêng module parser 2737, lexer 9938 và runtime 352 trong bản sao đã bỏ bootstrap LSP. Go trùng tree hash trên 316/316 file PVZFCC và 245/245 file DigAPet, không có lỗi parse. Phép so này kiểm parser, còn parity binding và codegen dựa vào output EXE.
- Ghidra 12.2 giải mã trực tiếp năm hàm trên EXE cùng SHA, evidence `ev_93be3028428c53364ed5ac80627bd1b3b869d08d06b1cc70439aaf385c7dc525`. Getter và setter đều đóng gói property ID `int64` ở slot 1, với tổng hai và bốn đối số. Getter còn giữ kiểu trả về động. Event header tăng UID dùng chung rồi ghi bảng tên event. Variable modification kiểm tra kiểu `PropertyDefinition` và file sở hữu trước khi tạo caller.
- `EnterFuncCallStatement → PushCmdFuncCall → ParseFuncCallExpr2CmdCaller` tách phân giải lời gọi khỏi bước `CheckFuncCallIsAsync`. Evidence `ev_55f4f84f84c63009913d5ac9752f7000d1b6f6ca5585d4d34805eb86cc3518ae` và `ev_e14666f013a0ccb418a9d4ace27e39218c120cd7f560cffd95e3616b6ed833f1`. Binder hiện chưa có contract đầy đủ cho async và return type động.
- Lượt replay trực tiếp với thư mục Studio bị gate profile từ chối. Digest thư viện Studio bắt đầu `6daf714c…`, extension có digest đã review `ea041205…` với cùng mirror. Chỉ `StdLibrary.fcc` khác do mất newline cuối file. Replay lại dùng EXE SHA `a5d003dd…` và thư viện extension trong thư mục tạm.

| Gate lab | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph canonical khớp | 1/307 | 1/245 |
| Graph đã encode nhưng lệch payload | 286 | 215 |
| Graph bị loại vì output không hợp lệ | 20 | 29 |
| Assembly khớp canonical | 8/9 | 0 assembly |
| Tên owner.property trong assembly | 14/14 | 0 property khai báo trong assembly |
| ID nhạy với generation của stock thiếu binding trong graph đã so | 81 | 195 |

Assembly lệch là `CustomEvent.fcc`. Kết quả 9/9 trước đây chỉ kiểm projection hẹp. Số 14/14 kiểm declaration và owner, chưa chứng minh đường tham chiếu từ graph tới mọi property. Strict gate trả exit 1 ở cả hai project với output stock đã lưu. CLI smoke fixture có lời gọi không bind được trả exit 1 và tạo 0 file. Fixture return đơn phát sinh graph.

Replay wrapper với full build mới trên bản sao cả hai project qua sáu phép so canonical, đều 0 hàng lệch. PVZFCC qua Inventory, PlayerTeleport và đổi EResKeyPrefab rồi HIT với manifest đúng generation. DigAPet qua full/full, gate graph-only và HIT sau chỉnh comment. Sáu negative control event, owner, prop, rtype, sigtype và type đều bị bắt ở cả hai project. Unit test và Go vet của lab qua.

Emitter chưa được nối vào wrapper hay Publish.

## Phase 3.5–3.7 · Control flow, async và binding

Go lab giữ biểu thức và giá trị đã bind trong IR trước khi hạ wire. Điều kiện, toán tử và argument đi qua cùng binder. Vòng lặp dùng scope cho biến chỉ số, key và value. Slot được trả lại khi ra khỏi scope. `start` và `wait` tham chiếu đúng khai báo local cùng chữ ký. Binder chặn các kiểu lời gọi async chưa có đủ bằng chứng.

Property IR chứa component, member, kiểu, receiver và ID do allocator của chính candidate cấp. Getter và setter cùng dùng binding đó. Dispatch kiểm chữ ký của event và từng phần tử trong payload dạng list, kể cả khi API nhận `List<object>`. Enum lấy từ khai báo trong project hoặc thư viện. Scope import được kiểm trước khi chọn declaration.

### Bằng chứng từ compiler gốc

- Ghidra 12.2 giải mã tám hàm trên cùng SHA compiler `a5d003dd8319…`. Evidence `ev_dc062afc44a59cdec7e36b927f7e7ad8271abffc526a066d0dcbbadfd919cf56`. `EnterForStmt` tách counted/range, `ExitForStmt` gắn code block làm body rồi push command, `EnterWhileStmt` tạo control caller riêng. Đường parse lời gọi kiểm chế độ async trước khi chấp nhận caller.
- Stock probe xác nhận `while` 1007, counted 1002, range 1020 cho cả List và Map. Nhánh else-if nằm cùng cấp. Local start 1015 và await 1014 mang đúng vị trí khai báo và list đối số. Builtin wait và local wait có quy ước vị trí riêng. Stock dùng ID collection đã rút về `List<object>` hoặc `Map<object, object>` cho ABI tham số hàm, trong khi binder vẫn giữ kiểu phần tử cụ thể.
- Ma trận stock xác nhận bảng selector cho so sánh, boolean, số học và bitwise. Bitwise đặt selector sau cả hai toán hạng. Setter replication dùng cùng selector số học cho `+=`, `-=`, `*=`, `/=` và `%=`, giữ PropID ở slot 1. Hai component cùng tên field trong fixture vẫn có hai binding khác nhau.

### Kiểm chứng

`TestStockControlReplication` compile mới fixture trong `testdata/control` nếu đã thiết lập `FC_TEST_COMPILER`, `FC_TEST_BUILTIN_SYMBOL` và `FC_TEST_PVZ_EDITORGEN`. Có thể đặt `FC_PHASE3_PROBE_DIR` để đối chiếu output stock đã lưu. Toàn bộ graph và assembly của fixture khớp canonical. Test âm từ chối payload sai kiểu hoặc thiếu bằng chứng và phát hiện PropID trỏ sang owner khác. Unit test và vet đều qua.

| Cổng emitter | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph khớp toàn bộ | 1/307 | 1/245 |
| Graph encode được nhưng khác stock | 297 | 220 |
| Graph bị loại do output không hợp lệ | 9 | 24 |
| Assembly khớp | 8/9 | 0 assembly |
| Declaration owner.property khớp | 14/14 | 0 property khai báo |
| Operand stock còn thiếu binding trong graph đã so | 94 | 201 |

Gate corpus vẫn trả exit 1. So với Phase 3.4, số graph bị loại giảm từ 20 xuống 9 trên PVZFCC và từ 29 xuống 24 trên DigAPet. `CustomEvent.fcc` có đủ 131 event và tên tham số, với 30 event còn khác type ID. Probe riêng cho event có List và Map xác nhận stock cấp type ID theo generation ở vị trí này, còn các tuple như `ItemInstance` và `TowerResult` thiếu binding trong allocator hiện tại. Binding cho partial property từ EditorGen, các type ẩn, dispatch theo receiver, out-args và coroutine phức tạp còn thiếu.

Replay wrapper độc lập dùng compiler gốc và bộ thư viện đã duyệt trên hai bản sao. Sáu phép so canonical đều có 0 hàng lệch. PVZFCC qua Inventory, PlayerTeleport và ca đổi EResKeyPrefab rồi HIT. DigAPet qua graph-only và HIT sau chỉnh comment. Negative control owner, prop, event, type, rtype và sigtype đều bị bắt. Emitter vẫn nằm trong lab.

## Phase 3.8–3.9 · Bundle theo generation và đối chiếu hai corpus

### Hợp đồng đầu ra

Lệnh `emit-bundle` của lab ghim compiler profile, namespace, UIDSeed, `EditorGenSymbol.json` và các FCC do EditorGen cung cấp. GraphID và tên blob lấy từ namespace đã ghim cùng đường dẫn nguồn. Manifest chứa inventory graph, cạnh import, các tham chiếu component, property, enum và event. Cặp static graph có listener tạo self export theo quy tắc quan sát được trên cả hai corpus. Resource enum element chỉ ghi giá trị có bằng chứng.

Candidate tìm partial property bằng owner và tên field, đối chiếu ID trong symbol với khai báo trong `EditorGenLib.fcc` rồi dùng bảng alias của profile. Allocator không cấp đè ID EditorGen. Mọi property row kiểm lại quan hệ owner → PropID. `ComponentItems` dùng ngưỡng của profile, còn property trên component builtin vẫn có thể xuất hiện trong `PartialPropItems`. Test âm đổi hai field `Arg0` giữa Collider và UIWidgetButton, giữ nguyên các ID hợp lệ trong cùng generation, và oracle bắt sai owner.

Type collection và tuple được cấp ID riêng theo chữ ký đã biết. Bảng `LabGeneration.json` mang type witness, profile và hash của các input. Với assembly stock, oracle chỉ dùng positional witness từ tên event, tên từng tham số và chữ ký khai báo. Witness không phải bằng chứng về mọi alias hoặc type ẩn trong thân graph. Phần còn thiếu sẽ làm gate thất bại khi output khác hoặc chưa đủ bằng chứng.

Lệnh kiểm tra binding bằng validator của wrapper trên thư mục staging, kiểm lại hash nguồn và EditorGen rồi mới công bố thư mục output mới. Lab chưa tham gia đường Build hay Publish.

### Bằng chứng gốc

- Ghidra 12.2 trên cùng SHA `a5d003dd8319…`, evidence `ev_43985872d50505ddf3ebc65930c1d7b4e6c42c388fb2e206186656a633dc8cf0`. `AddPartialPropRef` gom theo component và ID property. `AddScriptRef` có thể giữ cạnh lặp do các pass. So dependency theo tập cạnh chứ không buộc trùng số lần lặp. GraphID dùng namespace cộng phần Base64 của đường dẫn. Enum ID âm được giữ nguyên biểu diễn protobuf.
- Evidence `ev_c570077f0b17dd01761afc57d4217726d742cf1021084114d68d7818b8b68637` chỉ ra điều kiện ghi component ref và element enum. Probe nhỏ với compiler đã review đọc giá trị thực và type lưu trữ của builtin element enum. Ví dụ `ItemIDType.DefaultFist` cho giá trị 1, không trùng với thứ tự khai báo bắt đầu từ 0. Probe chỉ ghi các literal cần biết trong project tạm. Cơ chế này còn gọi EXE gốc và chưa phải backend độc lập.
- Fixture `testdata/generation` khớp graph và assembly canonical với một full compile tươi. Inventory, dependency row, partial-property row, module, resource và force-export của fixture đều khớp. Thư mục bundle qua validator generation. Unit test và Go vet của lab qua.

### Kết quả hai project

| Cổng differential | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Property đọc từ EditorGen | 3 | 94 |
| Type dẫn xuất trong candidate | 197 | 186 |
| Assembly khớp canonical | 9/9 | 0 assembly |
| Graph khớp canonical | 1/307 | 1/245 |
| Dependency row khớp | 53/286 | 50/224 |
| Property row khớp | 12/31 | 10/31 |
| Module parity | Đạt | Đạt |
| Force-export parity | Đạt | Chưa đạt |
| Resource parity | Chưa đạt | Chưa đạt |

Gate toàn corpus vẫn trả exit 1. PVZFCC đã khớp `CustomEvent.fcc` sau khi tạo type witness cho collection và tuple. Candidate không còn operand property/event vô chủ trong graph đã so. Tuy nhiên còn 91 operand stock chưa có binding trong tập graph PVZFCC được đối chiếu và 178 trong DigAPet. Đường tham chiếu, phần graph chưa sinh được và resource chưa khớp vẫn ngăn promotion.

Replay wrapper dùng cùng EXE gốc với bộ FCC đã review, chạy full compile mới trên bản sao. Sáu phép so canonical kết thúc với 0 hàng lệch. PVZFCC qua Inventory, PlayerTeleport và đổi EResKeyPrefab rồi HIT. DigAPet qua graph-only và HIT sau chỉnh comment. Negative control owner, prop, event, type, rtype và sigtype đều bị bắt.

Chạy fixture từ `lab/cc12-oracle/full`. Đặt `FC_TEST_COMPILER` và `FC_TEST_PVZ_EDITORGEN` trỏ tới compiler cùng EditorGen fixture. Với corpus, đặt thêm `FC_TEST_INDEX_ROOT`, `FC_PHASE3_STOCK_DIR` và `FC_PHASE3_EDITORGEN` cùng generation.

```powershell
go test -count=1 -v -run '^TestStockGenerationBundle$' .
go test -count=1 -v -run '^TestGenerationCorpus$' .
go run . emit-bundle "$assets" "$stockCompiler" "$editorGen" "$newOutputDir"
```

## Xử lý các sai khác trước Phase 3.10

### Thay đổi đã chứng minh

- Lời gọi và truy cập field đi qua binding của graph được import. Graph tĩnh dùng receiver toàn cục. Graph gắn trên entity dùng receiver từ biểu thức nguồn. Candidate kiểm độc lập rằng GraphID, cạnh manifest và vị trí khai báo trỏ về cùng một graph. Fixture cố ý thay bằng GraphID hợp lệ của một graph khác để kiểm gate này.
- Kiểu trả về của `GetGlobalEntity` và `ThisEntity` dùng ID theo generation. Oracle chỉ ghép ID khi toàn bộ witness stock của từng intrinsic có cùng kiểu. Nó từ chối xung đột với type khác. Không bỏ qua ID động khi so graph.
- Giá trị `EResPrefab` lấy từ symbol EditorGen đã ghim. Với resource key dương như `EResKeyPrefab`, các giá trị chuỗi đến từ khai báo FCC đã ghim và được ghi vào hai nhóm tham chiếu mà stock sử dụng. Bảng resource còn thiếu giá trị khi biểu thức của graph chưa bind được.
- Getter List/Map, các setter local và graph, phép gán kép, `++` và `--` có fixture đối chiếu wire với stock. Listener builtin dùng khai báo FCC và ID từ mirror. `out var` trong lời gọi statement đồng bộ được bind theo chữ ký và đưa vào scope sau khi lời gọi đã hạ thành công. `out var` trong biểu thức, chữ ký generic chưa resolve và một số dạng chuyển kiểu vẫn nằm ngoài phần được chứng minh.
- Manifest giữ các import của assembly. Các cạnh do resource key và component view tạo được thu từ binding đã hạ. Diagnostic report thống kê nhóm chưa hỗ trợ, caller còn thiếu và cặp owner.property còn thiếu trên graph so được.

### Bằng chứng và kết quả

Ghidra 12.2 trên EXE SHA `a5d003dd8319428d4…`, evidence `ev_e38b08369c9e309144001d4dc7ad264bf2e1357f9ffe1c29e66f4697b72a8014`. Đường domain call và instance call cùng sinh `GlobalFuncCaller` sau khi phân giải đích. `ParseCmpTypeMemberExpr` ghi tham chiếu component và partial property, còn `ParseEnumTypeMemberExpr` ghi tham chiếu enum và element khi đủ điều kiện. Evidence `ev_dc3495fc0f7b88bfa53cf476dc0d8e33fc9b1868b2e958d01c7241a7dbfdc396` xác nhận compiler thêm local của out argument qua call stack.

Fixture stock đối chiếu graph của lời gọi static/instance, resource key, gán field, List/Map, listener builtin và out var. Unit test và Go vet của lab qua. Scope của fixture bao gồm phép đổi GraphID có chủ đích và các test âm PropID/owner đã có.

| Cổng kiểm tra | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph encode được | 298 → 307/307 | 221 → 245/245 |
| Graph khớp toàn bộ với stock | 1/307 | 2/245 |
| Assembly khớp canonical | 9/9 | 0 assembly |
| Cạnh property có trong candidate | 30 → 62/65 | 27 → 50/67 |
| Hàng dependency khớp | 53 → 59/286 | 50 → 53/224 |
| Force-export parity | Đạt | Đạt |
| Resource parity | Chưa đạt | Chưa đạt |

Hai gate vẫn trả exit 1. Các lần đọc và gán chưa bind, lời gọi chưa resolve và graph chưa tương đương vẫn làm thiếu dependency và resource. Việc tăng số graph encode được không thay thế phép đối chiếu payload. Chưa chạy Phase 3.10.

Replay wrapper dùng full compile mới của cả hai project trên bản sao. Sáu phép so canonical có 0 hàng lệch. PVZFCC qua Inventory, PlayerTeleport và đổi EResKeyPrefab rồi HIT. DigAPet qua graph-only và HIT sau chỉnh comment. Negative control event, owner, prop, rtype, sigtype và type đều bị bắt. Kết quả này đo wrapper với compiler stock.

Có thể bật `FC_PHASE3_GAP_REPORT=1` khi chạy `TestGenerationCorpus`. Chỉ benchmark end-to-end khi hai gate differential qua. Chưa deploy.

## Phân nhóm sai khác và đối chiếu lại Phase 3.10

REA decompile bằng Ghidra 12.2 trên compiler SHA `a5d003dd8319…`. Evidence `ev_9bacebd624775aef8604df7ab541c270242c0ba01080b276d877fb311e56236b` xác nhận `ParseCmpTypeMemberExpr` ghi cặp owner/partial property khi đã phân giải field và `ParseEnumTypeMemberExpr` ghi element enum sau khi đọc giá trị của member. `HandleImportFileToManifest` ghi cạnh import trực tiếp. Probe ba graph xác nhận A import B, B import C thì hàng của A chỉ có B. Phép so theo tập cạnh bỏ qua các lần ghi lặp cùng một import.

Evidence `ev_1996aebcd8ed876a41c7b7b5e8447858aad243c0022fbc9d1c2ea65bb11c3a35` bao phủ đường bind giá trị Map, biến local và domain call. `EnterVarModify` lấy expected type từ vế trái trước khi bind vế phải, rồi áp kiểm tra kiểu cho toán tử gán. Probe chạy các setter List/Map, gán số học, bitwise và `++`/`--`. Các setter vào phần tử đều ghi ba operand collection, key và value. Probe riêng xác nhận kiểu storage của List/Map trong graph, khai báo local, chữ ký hàm và kết quả builtin call. Các phép `as` được hỗ trợ có fixture giữ nguyên operand khi stock chỉ thay kiểu tĩnh. Chuyển kiểu literal khác họ cần bằng chứng riêng.

- Binder dùng chung kiểu kỳ vọng trong initializer và phép gán. IR giữ kiểu phần tử để kiểm tra key/value. Emitter lấy ID thao tác từ đúng thư viện của toolchain đã ghim và dùng kiểu storage ở các vị trí wire đã được probe.
- Giá trị enum, gồm trường hợp truy cập qua bí danh thư viện, lấy từ khai báo ghép với mirror hoặc probe stock. Bộ ghi dependency lấy enum và partial property khi binder phân giải được danh tính. Manifest kiểm lại mỗi cặp owner/PropID độc lập trước khi chấp nhận. Graph oracle vẫn so operand wire và fixture âm đổi sang PropID hợp lệ của owner khác.
- Manifest giữ hàng chỉ có `PartialPropItems`. Một property EditorGen trên component ID cố định có thể hợp lệ dù `ComponentItems` trống. Lượt native trên PVZFCC xác nhận dạng này ở `Server_UIUtil.fcg`, còn fixture dùng `Collider.Arg0` để kiểm tra quy tắc chung.
- Event do EditorGen sinh được ghép chữ ký trong `EditorGenLib.fcc` với ID trong symbol của cùng generation, sau đó dùng chung cho listener, dispatch, canonicalizer và `EventItems`. Binder vẫn kiểm kiểu, số lượng payload và phạm vi import.
- DigAPet có enum dương `MutationEnum` với ID trong symbol và các giá trị trong `EditorGenLib.fcc`. Họ enum dương này dùng đường bind chung khi mirror rỗng và khai báo có giá trị hợp lệ. Probe stock xác nhận phép so sánh enum với kiểu số tương ứng vẫn đưa ID enum vào `EnumItems`, đồng thời thu các VFX trong nhánh. Resource key vẫn có thêm cạnh component theo hợp đồng stock đã kiểm trước đó.
- Báo cáo đếm field canonical đầu tiên lệch trên mỗi graph, từng nhóm dependency theo graph, và giá trị thiếu hoặc thừa theo enum ID. Caller deficit chỉ là số node còn thiếu so với stock. Một block chưa được sinh có thể đóng góp nhiều caller deficit.

PVZFCC và DigAPet được biên dịch stock mới từ bản sao nguồn `.fcg`/`.fcc` và EditorGen đã ghim. Các phép so dùng output của lượt đó. Replay wrapper riêng chạy merge/HIT và các phép thử âm trên bản sao dự án. Gate của emitter vẫn yêu cầu parity graph, assembly, dependency, resource và identity cùng lúc.

| Cổng kiểm tra | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph khớp toàn bộ canonical | 6/307 | 3/245 |
| Assembly khớp canonical | 9/9 | 0 assembly |
| Cạnh owner/PropID có trong manifest | 65/65 | 57/67 |
| Hàng partial property khớp | 31/31 | 22/31 |
| Hàng dependency khớp | 63/286 | 75/224 |
| Module, force-export, resource | Đạt cả ba | Đạt cả ba |
| ID operand stock chưa phân giải được | 93 | 153 |
| ID operand candidate chưa phân giải được | 0 | 0 |

Sai khác đầu tiên thường nằm ở số lệnh trong thân hàm, initializer của field hoặc rule và thông tin caller. Component là nhóm dependency còn lệch ở nhiều graph nhất. DigAPet còn 10 cạnh owner.property thiếu trong các graph so được, tập trung vào `Ownership.player` và các field config khác. Các gate vẫn báo lỗi, vì vậy Phase 3.10 chưa chạy benchmark.

Replay wrapper hoàn thành sáu phép so với compiler gốc và có 0 hàng lệch. PVZFCC qua merge Inventory, PlayerTeleport và lượt EditorGen đổi `EResKeyPrefab` rồi rebind/HIT. DigAPet qua compile graph-only và HIT sau chỉnh comment. Các test âm owner, prop, event, type, return type và sigtype đều bị phát hiện. Fixture, `go vet` và resolver corpus của lab đều qua. `crafttool verify` với cấu hình mặc định trả `ALL PASS`, gồm ASAR và harness. Prototype vẫn nằm trong lab và chưa deploy.

Khi bật thêm corpus thật trong `crafttool verify`, timeout 10 phút tính chung cho package `internal/wrapper` dừng lượt chạy ở ca DigAPet chỉnh comment. Chạy riêng `TestReplayCorpus` trên hai project hoàn thành và qua cả ca này.

## Truy vết cạnh PropID và phân loại dependency theo đường bind

Lượt đầu tái hiện đúng 10 cạnh thiếu ở DigAPet và lấy vị trí từng operand từ graph stock. Các nhóm nguyên nhân đi qua cùng binder:

- `Ownership.player` phụ thuộc vào kiểu receiver trả từ `GetParent`, hoặc slot out của `CreateFromPrefab`. Chữ ký prefab dùng kiểu cơ sở khai báo trong enum EditorGen. Tham số native nhận entity gốc có thể nhận các entity đã bind component.
- Hai vòng duyệt widget cần kiểu phần tử của `GetChildren`. Các nhánh khác dùng field graph suy kiểu từ initializer, điều kiện `typeof`, hoặc property của component builtin trong biểu thức bao quanh. Các trường hợp này giữ kiểu nguồn đến lúc chọn lời gọi và hạ IR.
- Property builtin lấy tên owner, ID âm và field từ mirror đã ghim, rồi lấy kiểu và quyền đọc/ghi từ đúng declaration `.fcc`. Compiler dùng cùng opcode replication cho property builtin và partial. Chỉ property động hợp lệ mới vào `PartialPropItems`. Cổng so wire vẫn đối chiếu operand của cả hai họ.
- Trong PVZFCC, `ZombieStateComp.MaxHP` đã có cạnh manifest, nhưng hai setter của `Server_ZombieEntity.fcg` dùng RHS là field tuple và bị bỏ khỏi graph trước đây. Fixture stock xác nhận field tuple là slot theo thứ tự khai báo, dùng ABI List để đọc và ghi. Graph field khởi tạo `nil` được stock biểu diễn bằng cách bỏ field giá trị.

Ghidra 12.2 trên EXE `a5d003dd8319…` đối chiếu bốn đường parse property, instance call, index và identifier trong evidence `ev_21c96cfcbf302a047dd29987d62437f0fd12e0060a386165cf69521b5b8d65e4`. Evidence `ev_bdc80b6736d6caebe2ccbaeccaf7ab5d1ff2681b24a29388f89158c6528790e9` bao phủ `typeof`, đường trả kiểu của API caller và vòng lặp. Probe riêng xác nhận kiểu entity trong slot và tham số lấy ID component, còn các kiểu trả về `entity<T>` đã kiểm dùng ID entity của generation. Oracle ghép chúng qua declaration hoặc chữ ký builtin đã pin và báo lỗi nếu witness xung đột.

Callers của `AddComponentRef` trong `ev_d205fca3206ccaafe7bdc6dea4f60c7241faf76aed118c4a39bf89b62c1e679f` tách ba đường identifier, member của component và kiểu entity. Evidence `ev_cf7edf58f9435001f63464734f37a10f051cd29479bc1b3ddbea5ab63d2e4cd9` cho thấy lookup tên trần ghi type ID dương, còn lookup qua module có điều kiện subclass component. Probe dùng cùng một enum EditorGen trong các graph riêng. Giá trị gọi bằng tên trần ghi cả `ComponentItems` lẫn `EnumItems`. Qua bí danh module chỉ ghi `EnumItems`. Tham số hoặc field chỉ khai báo kiểu enum không tự sinh cạnh dùng giá trị. Fixture kiểm tra cả ba trường hợp và test âm payload event.

Probe bổ sung khóa ABI của nối chuỗi `Connect`, literal vector, giá trị mặc định của local, cách dành slot khi declaration xuất hiện, và cờ platform server mặc định. Báo cáo corpus tách cạnh owner/property trong manifest khỏi cạnh có operand thật trong wire. Gate canonical toàn graph giữ nguyên.

### Kết quả sau khi biên dịch stock lại

| Cổng kiểm tra | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph khớp canonical toàn bộ | 6 → 33/307 | 3 → 28/245 |
| Hàng dependency khớp | 63 → 226/286 | 75 → 184/224 |
| Hàng partial property khớp | 31/31 | 31/31 |
| Cạnh owner/PropID trong manifest | 65/65 | 67/67 |
| Cạnh stock có operand tương ứng trong wire | 65/65 | 67/67 |
| Operand property/event chưa phân giải trong phép so | 0 | 0 |
| Module, force-export, resource | Đạt cả ba | Đạt cả ba |

Cả 10 cạnh DigAPet thiếu trước đây đã có operand trên wire. Cạnh MaxHP của PVZFCC cũng đã được hạ trên wire. Sai khác lớn nhất còn lại là số lệnh trong thân hàm và metadata listener; dependency còn khác thường rơi vào event, enum và các tham chiếu `EResKey`. Gate emitter của cả hai project vẫn báo lỗi, vì vậy chưa chạy benchmark Phase 3.10.

Fixture stock, `go vet` và resolver của cả hai corpus đều qua. Replay wrapper trên hai bản sao qua sáu phép so với 0 hàng lệch, gồm PlayerTeleport đổi `EResKeyPrefab` và các test âm owner, PropID, event, type, return type và sigtype. `crafttool verify` qua các bước đã chạy. Bước dựng ASAR được bỏ qua vì thư mục Studio chỉ còn ASAR đã patch và thiếu bản stock đúng SHA. Chưa deploy.

## Listener, event relay và graph resource do EditorGen khai báo

Hai lần chạy stock với cùng source và EditorGen ghi các rule của những event khác nhau theo thứ tự khác ở 45 graph PVZFCC và 45 graph DigAPet. Trong các graph có nhiều listener, mỗi event ID xuất hiện một lần. Oracle chỉ chuẩn hóa thứ tự khi mọi rule có ID hợp lệ và khác nhau. Nó vẫn so ID, tên, chữ ký và payload wire của từng rule. Test âm xác nhận đổi thân rule hoặc đảo hai rule trùng event ID vẫn bị phát hiện.

Graph ngoại sinh như `Res` được phân giải qua import chọn lọc. Binder ghép graph tĩnh và kiểu field trong FCC với registration ID và field ID từ cấu trúc symbol của cùng EditorGen. Probe so `Res.Prefab`, bí danh import và truy cập Map bằng enum hoặc scalar đã cast. Validator kiểm graph ngoại sinh riêng với inventory của project, xác thực field và global receiver, và từ chối field ID không có trong declaration đã ghép. Không sinh cạnh `Scripts` giả cho graph resource.

Event ID được ghi nhận khi giá trị event đã bind với declaration, kể cả khi được truyền qua một helper script. Probe stock ghi `EventItems` cho cả việc lấy ID và chuyển event vào helper. Một dispatch dùng event hoặc list runtime giữ operand dưới dạng giá trị runtime. Payload literal có chữ ký đã biết vẫn được kiểm tra. Binder dùng kiểu tham số từ callable để bind initializer collection khi cú pháp không tự mang kiểu. EResKey dưới ngưỡng generation vẫn có giá trị hợp lệ. Quy tắc ghi `EnumItems` lấy ngưỡng từ profile, đúng với đường gọi `AddEnumRef` của compiler.

Fixture stock bổ sung hỗn hợp số `int`/`float` và chữ ký `Number`, literal âm, RGBA signed, `LocString` có tham chiếu runtime, và tuple initializer theo thứ tự declaration. Tuple điền phần bỏ trống từ default của declaration khi default có kiểu đã được binder chứng minh. Các khác biệt về thân hàm vẫn phải qua phép so wire đầy đủ.

DigAPet dùng bản chụp mới. PVZFCC dùng bản chụp nguồn và EditorGen đã ghim trong lượt trước, rồi biên dịch stock lại. Compiler gốc với PVZFCC đang sửa báo lỗi symbol, gồm các ID bảng xếp hạng và `GetCustomUIWidget`, nên lượt đó không làm oracle. Các thao tác chạy trên bản sao tạm.

REA dùng Ghidra 12.2 trên bản sao EXE có SHA `a5d003dd8319…`. Evidence `ev_5a55c3c166698dcf58fe7d85cf071a6dac129398962f9da0f2682ae4d3e10271` xác định ba caller của `AddEventRef`, gồm đường listener và hai đường tra identifier. Evidence `ev_af9ac6e6fa75a8b124c00cd84ebede0beb198fa1123f45d91ffef461de61ec3b` kiểm tra các nhánh event, getter graph, local slot và field tuple. Điều kiện ghi enum kiểm lại từ `ParseEnumTypeMemberExpr` trong evidence `ev_9bacebd624775aef8604df7ab541c270242c0ba01080b276d877fb311e56236b` của cùng SHA. Các probe stock xác nhận biểu diễn wire trên các điểm sử dụng.

| So với compiler gốc | PVZFCC đã ghim | DigAPet mới |
| --- | ---: | ---: |
| Graph khớp canonical toàn bộ | 33 → 55/307 | 28 → 36/245 |
| Hàng dependency khớp | 226 → 279/286 | 184 → 219/224 |
| Cạnh owner/PropID trong manifest và trên wire | 65/65 | 67/67 |
| Module, force-export, resource | Đạt cả ba | Đạt cả ba |
| Operand property/event chưa phân giải trong phép so | 0 | 0 |

Hai gate emitter còn đỏ, chủ yếu lệch số lệnh hoặc kiểu trả về của caller. PVZFCC còn 7 hàng dependency khác, gồm bốn hàng dư type ref và ba hàng thiếu event. DigAPet còn 5 hàng, gồm ba hàng thiếu type/enum ref và hai hàng thiếu event. Chưa chạy benchmark Phase 3.10.

Fixture stock, `go vet` và resolver của cả hai corpus đều qua. Replay wrapper chạy riêng trên hai bản chụp có 0 hàng lệch trong sáu phép so và bắt được các test âm PropID, owner, event, type, return type và sigtype. Ca PlayerTeleport đổi `EResKeyPrefab` rồi rebind/HIT vẫn qua. Chưa deploy.

## Hợp đồng caller, phạm vi biến và dependency

REA dùng Ghidra 12.2 trên compiler gốc SHA `a5d003dd8319…`. Evidence `ev_90375ee856a53ec1c25778ec9c00978b9f0ba4918af2ec7b7ed6ec2c1f1a4b24` phân biệt local/graph call và API call, đường lấy kiểu của API caller, và lookup enum từ biểu thức. Evidence `ev_37f5ce95db43ca320019a64d41018ca0a7171e136758e428f46c95e60522db8c` xác nhận đường `PushOutVarsFromFuncCall` và đường riêng cho identifier trong initializer. Fixture chạy với compiler stock xác nhận giá trị wire ở từng ngữ cảnh.

- Caller local và cross-graph mang kiểu trả về của chữ ký dù statement bỏ kết quả. Builtin ở vị trí statement dùng marker riêng. Kiểu trả về tham chiếu tuple ở phạm vi module của hàm được gọi. Slot enum dùng carrier scalar đã kiểm bằng fixture, còn kiểu trả về của enum giữ ID khai báo. Các quy tắc dựa trên loại declaration và vị trí sử dụng.
- `out var` lấy kiểu từ tham số của callable đã bind. Trong biểu thức, vế đánh giá sau nhìn thấy biến được khai báo từ vế trước. Hai vế bind qua scope tạm và lời gọi hợp lệ mới ghi slot khi hạ IR. Các nhánh duyệt điều kiện và thân theo thứ tự nguồn, với scope con cho từng thân.
- Identifier trần của enum trong biểu thức sinh tham chiếu kiểu và enum. Giá trị enum trong initializer scalar đi qua lookup trực tiếp và chỉ thêm enum ref. Initializer collection vẫn đi theo quy tắc của từng biểu thức con.
- Dependency được thu từ declaration đã bind trong từng scope. Một điều kiện thiếu hỗ trợ vẫn cho phép kiểm các declaration độc lập trong thân của nó. Toàn bộ caller vẫn báo lỗi và gate graph vẫn loại candidate. Cặp owner/PropID tiếp tục được kiểm cả từ manifest lẫn operand wire.

### Áp dụng cho project khác

Đơn vị triển khai phù hợp là một quy tắc ngữ nghĩa của ngôn ngữ hoặc ABI. Mỗi quy tắc cần fixture nhỏ biên dịch được với compiler gốc để khóa ba đầu ra gồm kiểu đã resolve, caller/dependency trên wire và diagnostic khi thiếu bằng chứng. Nên sinh tổ hợp từ grammar và chữ ký FCC để kiểm thêm alias, overload, scope lồng, giá trị được dùng hoặc bỏ qua, và thứ tự cấp slot. Hai corpus lớn kiểm độ kết hợp giữa các quy tắc. Fixture nhỏ tái hiện nguyên nhân chung mà không phụ thuộc vào file hoặc tên trong hai corpus.

Binder cần truyền danh tính declaration kèm module và thế hệ đến IR. Emitter và bộ dựng dependency cùng đọc phần đã bind. Mỗi profile compiler giữ quy ước storage, result, debug metadata và dependency riêng. Khi profile hoặc một dạng cú pháp chưa có bằng chứng, phiên bản dùng trong Studio cần yêu cầu compiler gốc xử lý trọn generation. Publish dùng output của một generation hoàn chỉnh để giữ nhất quán ID giữa graph, component, prefab và asset.

### Kết quả trên hai bản chụp đã ghép EditorGen

| Kiểm tra | PVZFCC | DigAPet |
| --- | ---: | ---: |
| Graph khớp canonical | 55 → 77/307 | 36 → 41/245 |
| Hàng dependency khớp | 279 → 286/286 | 219 → 224/224 |
| Cặp owner/PropID có trong manifest và wire | 65/65 | 67/67 |
| Hàng partial property khớp | 31/31 | 31/31 |
| Module, force-export, resource | Đạt | Đạt |

Compiler gốc chạy lại trên các bản sao tạm đã ghép với EditorGen. So sánh đã hết lệch kiểu trả về ở các caller ghép được theo vị trí, tên và opcode. Các caller mất khỏi thân hàm vẫn được tính riêng. Sai khác đầu tiên thường là số subcaller trong thân hàm. Cả hai gate generation vẫn báo lỗi. Fixture stock, Go vet và resolver của hai corpus đều qua.

Replay wrapper qua sáu phép so với 0 hàng lệch, gồm ca đổi `EResKeyPrefab` ở PlayerTeleport và các test âm thay owner, PropID, event, type, return type và sigtype. Phase 3.10 chưa chạy. Chưa deploy.

## Biểu thức, alias và corpus Bee-Swarm

- Frontend bind biểu thức vector theo kiểu receiver và hình dạng của toán tử. Tạo `Vector2`/`Vector3` từ biểu thức, đọc trục và phép cộng, trừ, nhân scalar dùng đúng lời gọi nội tại. Tên được kiểm bằng fixture, còn ID lấy từ mirror của profile đã ghép. Quaternion hằng giữ nguyên wire literal. Unary trừ trên một giá trị số dùng phép nhân với `-1` như stock.
- Binder đọc các nhánh của alias hợp kiểu từ khai báo FCC. Lời gọi có thể nhận giá trị thuộc một nhánh đã biết. Alias giao kiểu và chữ ký chưa chứng minh vẫn đi qua gate như trước. Phép gán thường vào biến hoặc property kiểu `string` giữ biểu diễn wire của RHS, theo fixture với số, entity, LocString và nil. Một phép khẳng định kiểu entity trên giá trị runtime giữ operand gốc, còn kiểu tĩnh phải được phân giải. Phép gán `int` vào `float` hoặc `int64` được xác nhận bằng cùng một fixture. Owner, PropID và quyền ghi vẫn qua kiểm tra riêng.
- Trên filesystem không phân biệt hoa thường, compiler gốc có thể tạo một graph theo tên file và graph thứ hai theo đường dẫn import. Fixture `Peer.fcg`/ `PEER.fcg` so graph, dependency và ca đổi GraphID hợp lệ sang sai đích. Index chỉ thêm danh tính logic khi hệ thống file xác nhận cả hai đường dẫn trỏ cùng file.
- `TestGenerationProjectCorpus` nhận đường dẫn project, chép script và EditorGen vào thư mục tạm rồi dùng chính snapshot đó cho cả compiler gốc và frontend. Bee-Swarm chạy bằng một snapshot có EditorGen ghép được. Lượt với EditorGen live mới hơn báo stock thiếu symbol bảng xếp hạng trước khi đến gate frontend.

REA dùng Ghidra 12.2 trên EXE stock SHA `a5d003dd8319…`. Evidence `ev_0a4d4e87b26c05bf54a4116ab272228ceded819f83d0b9ce7530914fb6932e3a` bao phủ vector, lookup sau dấu chấm và unary. Evidence `ev_f9fb18c250ce54aaab77b9671359f6815f56472a337e5e23382f43d7fd7023f8` bao phủ phép gán và ghi import. `AssignmentCheck` trong `ev_d47af11230b06365fcd90c46561767e43eec8f22fbf6d7fd3fb1c273fd509245` xác nhận đích type ID 5 nhận giá trị đã resolve, và đích float/int64 nhận int. `IsAliasMatch` trong `ev_08121c2573a835725b3e5a63ab9a542bfa9bba1984c2d66893124cad019d0fb8` phân biệt alias với kiểu trực tiếp. Probe stock khóa operand, kiểu trả về và vị trí debug của các dạng được hỗ trợ.

| Kiểm tra | PVZFCC | DigAPet | Bee-Swarm |
| --- | ---: | ---: | ---: |
| Graph khớp canonical | 77 → 91/307 | 41 → 48/245 | 32 → 44/147 |
| Graph sinh được | 307/307 | 245/245 | 135 → 147/147 |
| Hàng dependency khớp | 286/286 | 224/224 | 97 → 126/126 |
| Cặp owner/PropID trong manifest | 65/65 | 67/67 | 77/77 |
| Cặp owner/PropID có operand trên wire | 65/65 | 67/67 | 63 → 77/77 |

Fixture stock, bộ test lab và `go vet` qua. Resolver corpus của PVZFCC và DigAPet qua. Graph vẫn sai khác nhiều nhất ở số subcaller trong thân hàm. DigAPet và Bee-Swarm cũng còn nhóm sai khác initializer của field. Các gate generation giữ điều kiện canonical đầy đủ và đều báo lỗi. Chưa chạy Phase 3.10 và chưa deploy.

## Mặc định theo kiểu và các lệnh bị rơi từ gốc

Báo cáo corpus ghép caller theo vị trí, opcode và tên trong từng body. Khi một lệnh cha vắng mặt, báo cáo ghi nhận một gốc bị thiếu. Các lệnh con vẫn bị gate canonical đầy đủ phát hiện. Báo cáo initializer nhóm sai khác theo kiểu wire và hình dạng payload, nhờ đó một quy tắc mặc định bị thiếu không cần được điều tra lại ở mỗi graph.

- Mặc định scalar và vector dùng chung cách encode ở field và local. Field tham chiếu có thể vắng giá trị, còn local có biểu diễn nil riêng. Initializer tường minh giữ carrier của biểu thức. Ví dụ `float = 1` ghi operand int, còn mặc định của field float ghi operand float. Probe bao gồm cả LocString, quaternion và escape của string.
- Luồng gọi dùng declaration của callee và ngữ cảnh async của body. Trong event hoặc hàm async, gọi ngầm và `wait` giữ opcode gọi đồng bộ trên wire. `start` vẫn dùng opcode bắt đầu script riêng. Tham số bị bỏ được điền từ literal mặc định của chữ ký. Probe âm xác nhận hàm thường gọi một tác vụ chờ bị compiler gốc từ chối.
- `typeof` đọc ID từ kiểu đã ghép với compiler và EditorGen. So sánh bằng hoặc khác với nil giữ hai operand gốc. Giá trị `Property` dùng declaration đã ghép để lấy owner và ID. Fixture đối chiếu cả property builtin âm và property EditorGen dương, cùng kiểu int64 ở slot và kiểu Property ở kết quả hàm. Phép mở rộng int sang float/int64 dùng chung cho tham số, initializer và phép gán.

REA dùng Ghidra 12.2 trên EXE stock SHA `a5d003dd8319…`. Evidence `ev_7bf10e2ee5a67fd759151867547ca5596ac3858f8a38335eca607c9050a39eb1` bao phủ `CreateDefaultValueData`, `EnterFieldDecl` và điều kiện phải ghi bước cho vòng lặp có cận động. Evidence `ev_73caeee150e826f0b610e833cef425aa65f2e5077e71f48dba3701c6a7b3d720` bao phủ `ParseOperand2ValueData`, `ParseDefaultParamValue` và chuyển chế độ gọi. Evidence `ev_374f90ad8df750764117111700d70b5fb91e1ccd015eea60811867fc1ee178ee` xác nhận `ParseCmpTypeMemberExpr` ghi cặp owner/partial property và dùng `AssignmentCheck` cho quy tắc kiểu. Fixture stock kiểm biểu diễn wire của từng nhóm.

### Điều kiện để hoàn tất thay thế compiler

Một graph chỉ khớp khi toàn bộ initializer, chữ ký, rule và thân hàm khớp. Một biểu thức chưa bind có thể làm rơi cả nhánh. Vì vậy tỷ lệ graph khớp là phép kiểm đầu ra, còn đơn vị triển khai là quy tắc ngữ nghĩa được kiểm bằng fixture độc lập. Bộ đếm gốc thiếu giúp chọn quy tắc ảnh hưởng nhiều graph nhất.

Muốn bao phủ đầy đủ ngay cho project hợp lệ, có thể dùng compiler gốc cho toàn bộ generation. Đường tối ưu cold có cùng độ bao phủ cần source hoặc API có version để chạy lại semantic pass và backend gốc. Mục CC12 đã kiểm ranh giới hiện có và chưa xác nhận được API nhận AST riêng. Nếu tiếp tục với emitter độc lập, cần hoàn tất ma trận quy tắc và các kiểm tra giao thoa của chúng trước khi chứng minh tương đương và đo Phase 3.10. Publish và thử nghiệm runtime thuộc generation hoàn chỉnh của compiler gốc trong thời gian này.

### Kết quả trên các bản chụp đã ghép EditorGen

| Kiểm tra | PVZFCC | DigAPet | Bee-Swarm |
| --- | ---: | ---: | ---: |
| Graph khớp canonical | 91 → 107/307 | 48 → 85/245 | 44 → 69/147 |
| Initializer lệch giữa các field đã ghép | 16 → 7 | 392 → 0 | 90 → 0 |
| Gốc `ProcessCtlIf` bị thiếu trong các body đã ghép | 319 → 114 | 705 → 469 | 152 → 107 |
| Hàng dependency khớp | 286/286 | 224/224 | 126/126 |
| Cặp owner/PropID xác nhận trong manifest và wire | 65/65 | 67/67 | 77/77 |

`List` và `Map` dùng chung quy tắc gán alias hợp kiểu với tham số. Fixture xác nhận cùng một map có thể chứa giá trị `string` và `LocString` theo chữ ký `StringOrLocString`. Các initializer PVZFCC còn lệch gồm sáu tuple có field mặc định dạng collection trong `GameConfig.fcg` và map chứa tham chiếu hàm của `Server_ProgressionAccess.fcg`. Hai đường này cần giữ scope của khai báo gốc và danh tính của callable khi hạ operand.

Toàn bộ fixture stock và `go vet` của lab qua. Gate generation của ba project vẫn báo sai khác về thân hàm và chữ ký. Không đủ điều kiện benchmark Phase 3.10. Chưa deploy.

## Đợt 1 · Binder kiểu của initializer

`fc-format` trong PVZFCC đã có `readType` và `readParameters` trong `src/syntax/types.mjs`, cùng bộ trích declaration và chữ ký trong `src/symbols`. Lab áp dụng cùng nguyên tắc giữ cây kiểu và chữ ký theo cấu trúc. `BuiltinSymbol.json` cung cấp ID builtin đã ghép theo profile. Khai báo FCC, source project và EditorGen cung cấp chữ ký, scope và kiểu của thành phần generic.

- Binder giữ node kiểu kèm module khai báo, truyền kiểu kỳ vọng vào key, value và phần tử lồng nhau. Initializer của graph, local và đối số bind theo ngữ cảnh dùng chung đường này. Quy tắc tương thích kiểu nằm trong `source_types.go`. Đường còn truyền kiểu bằng chuỗi vẫn đi qua adapter hiện tại.
- Tuple bind biểu thức ghi đè ở scope chỗ dùng. Giá trị mặc định được bind từ AST của field ở module khai báo, trong scope riêng và có kiểm phát hiện vòng lặp. Cả scalar, list và map đi qua cùng binder.
- Giá trị hàm tĩnh cục bộ được đối chiếu kiểu trả về, kiểu tham số, chế độ async và `out`. Stock probe xác nhận wire dùng receiver trống, GraphID, ordinal trong bảng hàm, cùng cờ funcpoint. Fixture `tuplefields` đối chiếu map chứa hàm và tuple có mặc định collection. Việc thực thi function pointer và closure vẫn thuộc đợt thân hàm.

REA mở đúng compiler SHA `a5d003dd8319…`; lượt phân tích toàn binary của Ghidra hết thời gian khởi tạo. Ghidra 12.2 headless giải mã đích danh đường tuple ở `0x8474e0` và hai điểm funcpoint ở `0x822de0` và `0x83cc40`. Fixture stock và đối chiếu payload PVZFCC là bằng chứng cho định dạng wire.

| Corpus đã ghép EditorGen | Initializer lệch | Graph khớp hoàn toàn | Hàng dependency khớp | Owner/PropID trên manifest và wire |
| --- | ---: | ---: | ---: | ---: |
| PVZFCC | 7 → 0 | 107 → 111/307 | 286/286 | 65/65 |
| DigAPet | 0 | 85/245 | 224/224 | 67/67 |
| Bee-Swarm | 0 | 69/147 | 126/126 | 77/77 |

Bộ test lab và `go vet` qua. Các gate toàn graph vẫn báo sai khác ngoài initializer. Chưa benchmark và chưa deploy.

## Đợt 2 · IR của thân hàm

- Thân hàm dùng `statementIR` cho khai báo local, phép gán đã phân giải đích, return, gọi hàm, control và jump. Binder và bước hạ wire xử lý theo thứ tự câu lệnh. Scope con và thứ tự cấp slot được giữ ở block, guard và loop. Các dạng biểu thức cũ còn đi qua adapter trong `bodyValue`.
- Slot giữ node kiểu và module khai báo khi biết. Callee và receiver được xét trước tham số. Đối số `out var` chỉ khai báo slot sau khi đã chọn đúng chữ ký và hạ đối số thành công. Các candidate chưa chọn không đăng ký slot vào scope xung quanh. Compiler gốc chấp nhận `out var` khi gọi trực tiếp, `wait` và `start`. Fixture kiểm cả vị trí tên biến và số slot mà lệnh tiếp theo đọc.
- Binder chọn package trước khi so đối số. Probe stock xác nhận `Length` mơ hồ khi cùng import `List.fcc` và `Map.fcc`, dù kiểu tham số phân biệt được. Probe cũng xác nhận compiler từ chối hai declaration cùng tên trong một graph. Fixture chạy `List.Length` và `Map.Length` với hai carrier khác nhau.
- Indirect call dùng cùng `callIR` với các kiểu gọi khác. Kiểu hàm được truyền qua local, collection read và đối số. Stock dùng opcode 55 để gọi hoặc chờ function pointer và 56 để start, với hai operand gồm giá trị hàm và list đối số. Fixture kiểm function pointer lưu trong local, lấy từ map, kết quả, `out var` và async. Name và debug position được đối chiếu trên wire.
- Local trong static graph có thể khởi tạo bằng hàm ẩn danh. Compiler gốc thêm hàm ẩn danh vào cuối bảng, sau các hàm có tên. Thân hàm có scope riêng với slot đầu tiên lấy từ vị trí khai báo. Fixture kiểm ordinal, thứ tự slot và lời gọi. Probe truy cập local của hàm ngoài bị compiler gốc từ chối. Phép gán lại bằng literal hàm và ID kiểu cho callee trả về function pointer vẫn cần đối chiếu riêng.

REA mở compiler stock SHA `a5d003dd8319…`. Ghidra 12.2 headless giải mã đích danh `ParseExpr2FuncPointCaller` ở `0x85ad60`, `ParseFuncCallExpr2FuncCaller` ở `0x849740`, `PushOutVarsFromFuncCall` ở `0x849f40` và `(*FuncPointCaller).GetType` ở `0x8230a0`. Fixture chạy compiler stock xác nhận opcode, operand và debug position.

| Corpus đã ghép EditorGen | Graph khớp hoàn toàn | Hàng dependency khớp | Cặp owner/PropID có trên manifest và wire |
| --- | ---: | ---: | ---: |
| PVZFCC | 111 → 114/307 | 286/286 | 65/65 |
| DigAPet | 85 → 88/245 | 224/224 | 67/67 |
| Bee-Swarm | 69 → 76/147 | 126/126 | 77/77 |

`go test -count=1 ./...` và `go vet ./...` của lab qua. Cả ba lượt `TestGenerationCorpus` dùng output stock ghép với EditorGen của cùng bản chụp. Không có initializer lệch, hàng property manifest khác hoặc operand ID thiếu chứng cứ. Gate graph đầy đủ còn lỗi chủ yếu ở số lệnh con trong thân hàm. Bee-Swarm còn sai kiểu trả về khi dùng hàm trả về function pointer. Chưa benchmark Phase 3.10 và chưa deploy.

## Typed IR cho toàn bộ thân hàm

Bộ bind dựng `functionIR` với `blockIR` đã phân giải, gồm các nhánh, vòng lặp và hàm ẩn danh. Phân giải tên, giữ kiểu nguồn và ghi nhận hiệu ứng cấp slot nằm ở bước bind. Emitter hạ block từ những operand đã bind và dùng chung cơ chế cấp ID theo generation. Đường đọc lại AST để emit expression đã được bỏ. Các chẩn đoán vẫn chặn xuất bundle thử nghiệm. Công cụ corpus giữ những graph chưa hoàn chỉnh trong bộ nhớ để tìm nguyên nhân đầu tiên, đồng thời giữ nguyên gate canonical.

`fc-format/src/syntax/types.mjs` dùng cùng cách phân tích kiểu lồng nhau cho declaration và chữ ký. Linter và symbol index của formatter kiểm cú pháp, scope và chữ ký ở mức source. Lab có thêm hợp đồng wire cho các carrier slot, caller, graph reference và resource. Vì vậy cây parser đúng là đầu vào của binder. Parity wire vẫn cần đối chiếu compiler.

- Kiểu nguồn đi cùng giá trị local, member, collection, cast và callable. Quy tắc dùng chung đọc FCC, BuiltinSymbol, EditorGen và declaration project. Các tên enum builtin có cùng ID đã ghép được xem là cùng danh tính. `[combine]` chi phối tương thích entity và `[accept]` chi phối giá trị đưa vào enum tài nguyên.
- ID trả về function point có hai trường hợp được kiểm bằng stock. Chữ ký inline bỏ tên tham số và dấu `out` khỏi khóa cấp ID, giữ kiểu generic lồng nhau và cờ async. Kiểu hàm khai báo bằng tên có danh tính riêng. Slot chứa inline function point dùng carrier `FuncPoint`. Manifest và oracle vẫn kiểm graph ID cùng owner/PropID theo profile ghép.
- Gọi qua hàm lưu trong biến, method reference và hàm ẩn danh dùng cùng sơ đồ operand. Compiler gốc giữ receiver đã bind, GraphID và ordinal trong hàm giá trị. Đường gán literal hàm đã kiểm đăng ký thân hàm trong bảng anonymous, với wire stock không có lệnh gán riêng tại site đó.
- Binder dispatch phân giải EventID cùng kiểu của đối số API. Stock giữ nguyên danh sách payload, kể cả payload rỗng hoặc khác kiểu hay số tham số của listener. Fixture kiểm nội dung wire của cả event project và EditorGen và giữ ca từ chối tên event thiếu khai báo. Chữ ký listener vẫn được ghép theo declaration.
- Định vị member của graph đi qua cùng resolver cho property, lời gọi và function pointer. Receiver `globalEntity` có thể chọn graph instance hoặc static theo declaration đích. Với phép ghi field khai báo trong graph hiện tại, stock dùng khóa field cục bộ kể cả khi source ghi qualifier và receiver tường minh. Đọc cùng field qua receiver vẫn dùng graph reference.
- REA mở EXE SHA `a5d003dd8319…`. Ghidra 12.2 kiểm `EnterLocalVarDecl` ở `0x869660`, `EnterVarModify` ở `0x869d00`, `EnterDefineFuncPointType` ở `0x862120`, `GetIFuncCallerFuncTypeID` ở `0x83fce0` và `CallStack.Filter` ở `0x8354a0`. Probe stock có và thiếu `-d` xác nhận chính xác nhóm debug caller được giữ ở mode debug. Lab replay dùng profile release giống stock corpus.

| Corpus | Graph canonical trước → sau | Assembly khớp | Dependency khớp | Owner/PropID trên manifest và wire |
| --- | ---: | ---: | ---: | ---: |
| PVZFCC | 114 → 307/307 | 9/9 | 286/286 | 65/65 |
| DigAPet | 88 → 245/245 | 0/0 | 224/224 | 67/67 |
| Bee-Swarm | 76 → 147/147 | 0/0 | 126/126 | 77/77 |

Mỗi replay dùng bản chụp source, EditorGen và output stock đã ghép. Cả ba graph gate không còn sai khác, diagnostic hay operand ID thiếu chứng cứ. `TestResolveCorpusGate` qua trên cả ba corpus. Bộ test và `go vet` của lab qua. Kết quả parity áp dụng cho ba corpus này với profile release đã kiểm. Chưa benchmark Phase 3.10 và chưa deploy.

## Phase 3.10 · Cold compile end-to-end

Đo từ lúc chạy tiến trình compiler tới khi tiến trình thoát và bundle đã ghi xong. Mỗi lần dùng process và thư mục output mới. Stock chạy compiler release trực tiếp với `-g`. Candidate chạy binary lab đã build sẵn qua `emit-bundle`, gồm cả probe literal enum bằng compiler gốc, validate và ghi bundle. Hai đường dùng cùng bản sao source, EditorGen và bộ thư viện khớp profile. Thời gian chuẩn bị đầu vào, build binary Go và replay được đặt ngoài phép đo.

Lượt ghi thử DigAPet phát hiện validator cần nhận các declaration đã ghép từ EditorGen. Stock ghi `HudDepth` ID `100117` trong cả `ComponentItems` và `EnumItems`, cùng các custom event ngoài assembly. Field `Ownership.player` có owner `100100` và PropID `100001` cũng chỉ có trong snapshot EditorGen. Lab đưa các danh tính đã ghép vào chỉ mục validator, giữ kiểm tra trùng declaration và đối chiếu đầy đủ owner/PropID. Đường validate mặc định của wrapper dùng cùng đầu vào như trước.

Để đối chiếu bundle đã ghi, chạy `TestGenerationCorpus` với `FC_TEST_INDEX_ROOT`, `FC_PHASE3_EDITORGEN`, `FC_PHASE3_STOCK_DIR` và `FC_PHASE3_CANDIDATE_DIR`. Gate đọc graph, assembly và manifest từ hai thư mục output, xác nhận profile và hash source của candidate, rồi so canonical, dependency và owner/PropID trên wire.

### Kết quả cold compile ngày 17/12/2026

Đo trên Intel Core i7-14700, 28 luồng logic, Windows Balanced, Go 1.27.5 và cache hệ thống tệp ở trạng thái bình thường. Stock có SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`. Candidate build từ working tree `phase3/emit` tại HEAD `e73d76703d68` cùng code typed IR và validator của đợt này, có SHA-256 `b74436807659439e38c1bd3d3e24f4172bb73f43a941073bcf013a3cfb7d44ba`.

Mỗi project chạy ba lượt mỗi compiler, tuần tự và đảo thứ tự chạy. Cả 18 lần trả mã 0. Inventory hash xác nhận source và EditorGen của từng bản sao giữ nguyên trong lúc đo. Giá trị từng lượt và trung vị tính bằng giây.

| Corpus | Stock từng lượt | Emitter từng lượt | Trung vị stock | Trung vị emitter | Tỷ lệ emitter/stock |
| --- | --- | --- | ---: | ---: | ---: |
| PVZFCC | 23,87 · 26,31 · 26,23 | 48,19 · 48,82 · 48,34 | 26,23 | 48,34 | 1,84× |
| DigAPet | 28,59 · 28,26 · 28,79 | 47,33 · 51,76 · 50,27 | 28,59 | 50,27 | 1,76× |
| Bee-Swarm | 7,34 · 7,78 · 7,29 | 15,65 · 16,71 · 15,79 | 7,34 | 15,79 | 2,15× |

Emitter mất thêm 8,44–22,11 giây theo trung vị. Đây là phép đo cold compile từ source và dữ liệu EditorGen đã có đến bundle trên đĩa. Phép đo chưa tách chi phí parser, binder, probe enum và ghi bundle, cũng chưa đo thời gian EditorGen, tải asset, scene hay Publish.

### Gate trên bundle đã đo

Chạy lại oracle trên từng cặp output thực tế. Cả chín cặp đều qua. Số lượng dưới đây tính theo từng corpus và giữ nguyên qua cả ba lần chạy.

| Corpus | Graph canonical | Assembly canonical | Hàng dependency | Cặp owner/PropID trên manifest và wire |
| --- | ---: | ---: | ---: | ---: |
| PVZFCC | 307/307 | 9/9 | 286/286 | 65/65 |
| DigAPet | 245/245 | 0/0 | 224/224 | 67/67 |
| Bee-Swarm | 147/147 | 0/0 | 126/126 | 77/77 |
| Tổng | 699/699 | 9/9 | 636/636 | 209/209 |

Không có toán hạng ID thiếu chứng cứ trong graph. Module, force-export và resource trong manifest đều khớp. Ca kiểm âm thay PropID `100001` bằng `100003` của owner `100002` dưới owner `100100` trên bản sao DigAPet. Validator từ chối cặp sai owner.

`go test -count=1 ./...` và `go vet ./...` trong lab qua với fixture stock. Test và vet của `internal/generation` và `internal/merge` cũng qua. Chưa deploy.

### Profile và tối ưu cold compile

`FC_PHASE3_PROFILE=1` ghi một dòng JSON ra stderr khi chạy `emit-bundle`. `parseIndex` và `parseGraph` đo lexer, ANTLR và chuyển parse tree sang cây nguồn. `bindLower` đo bind thân hàm, dựng IR và hạ graph sang wire. `probeEnum` gồm chuẩn bị witness, tiến trình stock và đọc kết quả. `writeValidate` gồm encode, ghi staged bundle, validate lại trên đĩa, xác nhận hash đầu vào và publish sang đường dẫn được chỉ định. Các chi phí index, cấp ID, dependency và encode kiểm tra trước khi ghi được báo riêng. Đặt thêm `FC_PHASE3_CPU_PROFILE` thành đường dẫn file mới để thu CPU sample của tiến trình lab.

REA nhận đúng PE SHA `a5d003dd8319…`. Batch Ghidra qua REA hết thời gian chờ ở bước phân tích toàn binary, lưu evidence `ev_50d6450f4efd1c8ca01be174df64cee107138563f062c0e8085a18c067881564`. Ghidra 12.2 headless giải mã trực tiếp `GetTokenStream` ở `0x838260` và thấy truy cập cache trước khi dựng `NewFileStream` và lexer. Cả `CompilerLoaderAdvance` (`0x838780`) và `PrecompilerLoader` (`0x838ba0`) gọi đường này, rồi dựng parser và gọi `ParseTreeWalker.Walk`. `ParseEnumTypeMemberExpr` (`0x84d920`) lấy giá trị thực từ `EnumItem.GetValue`, ghi tham chiếu enum và có nhánh ghi element ID vào manifest. Các quan sát tĩnh xác nhận đường xử lý. Thời gian theo pha lấy từ profile chạy thật.

Emitter trước tối ưu tạo lexer/parser và phân tích source hai lần, ở index và lúc emit graph. Emitter mới reset input trên một cặp lexer/parser theo từng project, giữ lại bảng prediction trong tiến trình, và dùng cây nguồn đã index để bind graph. Mỗi alias chính tả đường dẫn đã chứng minh cùng file dùng cùng cây nguồn, đồng thời giữ logical path riêng khi cấp ID và sinh debug position. Kiểm tra source hash, toolchain, EditorGen và owner/PropID vẫn chạy trước khi publish bundle.

Profile chẩn đoán trước tối ưu gồm một lượt mỗi corpus với CPU sampling. REA/Ghidra hoạt động đồng thời trong các lượt chẩn đoán, nên dùng tỷ trọng trong tiến trình và CPU stack để định vị, dùng benchmark tuần tự riêng để so thời gian end-to-end.

| Corpus | Parser index + graph | Tỷ trọng parse | Bind/IR + lower | Probe enum | Ghi + validate |
| --- | ---: | ---: | ---: | ---: | ---: |
| PVZFCC | 62,96 s | 85,2% | 5,60 s | 0,44 s | 2,65 s |
| DigAPet | 69,67 s | 87,7% | 4,96 s | 0,41 s | 2,32 s |
| Bee-Swarm | 21,91 s | 87,0% | 0,73 s | 0,35 s | 0,85 s |

`AdaptivePredict` xuất hiện trên 22,9–28,4% CPU sample tích lũy và `closureWork` trên 26,7–29,1%. Các tỷ lệ stack tích lũy có thể chồng nhau. CPU sample của DigAPet cũng cho thấy `gcDrain` chiếm 46,6% tích lũy. Probe enum và bước ghi bundle nhỏ hơn đủ để giữ nguyên đường xác minh và ưu tiên parse.

#### Benchmark sau tối ưu ngày 17/12/2026

Đo lại tuần tự với cấu hình và inventory hash của cùng ba bản chụp. Mỗi compiler chạy ba lần trên mỗi project với tiến trình và output mới. Bật stage timer của emitter và tắt CPU sampling trong phép đo. Emitter tối ưu có SHA-256 `73885bdde5843edb32b5a7a6f73c7eb13c613dfa381861c2c14335f62c848bae`. Cả 18 lần thoát mã 0. Giá trị trong bảng tính bằng giây.

| Corpus | Stock từng lượt | Emitter từng lượt | Trung vị stock cùng đợt | Trung vị emitter cũ | Trung vị emitter mới |
| --- | --- | --- | ---: | ---: | ---: |
| PVZFCC | 37,09 · 31,10 · 33,77 | 17,72 · 15,88 · 16,71 | 33,77 | 48,34 | 16,71 |
| DigAPet | 39,90 · 39,80 · 40,75 | 21,90 · 19,81 · 15,89 | 39,90 | 50,27 | 19,81 |
| Bee-Swarm | 10,53 · 9,42 · 12,25 | 5,35 · 5,07 · 7,02 | 10,53 | 15,79 | 5,35 |

So với stock trong cùng đợt, emitter mới giảm 49–51% thời gian trung vị. So với benchmark emitter trước, giảm 61–66%. Stock dao động giữa hai đợt, nên mốc so stock chính là các cặp mới đo. Phạm vi đo là cold compile và ghi bundle từ EditorGen đã có.

| Corpus | Số lượt parse cũ → mới | Parser | Bind/IR + lower | Probe enum | Ghi + validate |
| --- | ---: | ---: | ---: | ---: | ---: |
| PVZFCC | 623 → 316 | 8,35 s | 4,44 s | 0,38 s | 2,05 s |
| DigAPet | 490 → 245 | 11,76 s | 3,77 s | 0,40 s | 2,06 s |
| Bee-Swarm | 282 → 135 | 2,57 s | 0,58 s | 0,37 s | 0,74 s |

Mỗi cột là trung vị riêng qua ba lượt. Số lần parse tính theo source vật lý. Các alias đường dẫn ở Bee-Swarm còn 147 graph đầu ra từ 135 source đã parse.

Cả chín cặp bundle đã đo qua lại gate trên đĩa. PVZFCC khớp 307 graph, 9 assembly và 65 cặp owner/PropID. DigAPet khớp 245 graph và 67 cặp owner/PropID. Bee-Swarm khớp 147 graph và 77 cặp owner/PropID. Tổng 636 hàng dependency khớp và không có operand ID thiếu chứng cứ. Ca kiểm âm DigAPet vẫn từ chối PropID `100003` của owner `100002` khi bị gán dưới owner `100100`. Test reset parser giữa source lỗi và source hợp lệ, toàn bộ test lab với fixture stock và `go vet` đều qua. Chưa deploy.

### Preflight triển khai trên Studio 1.20

Studio đang cài là `1.20.4813431.336`, package ASAR `1.20.4813431` có SHA-256 `50f8678cf434c15d1019f937fc6942a03c2003a5b391c04149ab4a672b157c03`. Studio chọn `fccompile_external.exe` trước `fccompile.exe`. Hai file có cùng SHA-256 `3349e38d80fb38ed15418eaa0f4301e2ccd7f912197b767beca06762e1d1108c`, tự báo version 1.14.0. Toolchain này có 48 FCC, khác profile 1.13.1 dùng cho benchmark. Bản EXE OB55 để cạnh vẫn có SHA của 1.13.1, với thư viện và mirror hiện tại thuộc Studio 1.20.

Descriptor native 1.14.0 có thêm `VarValue.18 BigFloatValue`, kiểu message `UGCBigFloatValue`. `TestReplayCompilerSchema` báo đúng số, tên và kiểu field chưa duyệt. Một profile thử chỉ tồn tại trong Go overlay ngoài repo để chạy so sánh. Profile được embed trong bản lab đã đóng gói tiếp tục yêu cầu đúng 1.13.1.

`Hud.fcc` 1.14.0 bổ sung `[platform_client]` vào `VerticalScrollAmount` và `CreatedEntity`. Trên các bản chụp benchmark, stock trả 1 với một lỗi platform của PVZFCC và bảy lỗi của DigAPet. Stock Bee-Swarm trả 0 và qua gate với 147 graph, 126 hàng dependency và 77 cặp owner/PropID. Stock có thể ghi artifact dù cuối lượt trả 1. Chỉ output từ stock trả 0 đủ điều kiện làm oracle. Trên các artifact của hai lượt lỗi, pipeline dò khác biệt của lab vẫn thấy sai graph hoặc assembly dù các cặp owner/PropID đã kiểm đều khớp. Emitter probe trả 0 trên các input mà stock mới từ chối.

Lượt riêng dùng source hiện tại cho kết quả sau. Cờ `-c` ở đây chỉ kiểm compiler trên bản sao, trước đóng gói hoặc tải lên của Studio.

| Corpus hiện tại | Stock 1.14.0 | Đối chiếu emitter |
| --- | --- | --- |
| PVZFCC | Trả 0 với `-g -d`, `-g -c` và `-g` | Với `-g`, khớp 307/308 graph, 3/9 assembly, 287/287 hàng dependency và 71/71 cặp owner/PropID |
| DigAPet | Trả 1 với `-g -d`. Bảy lỗi gọi API hoặc property client-only từ server | Gate cần compiler stock chấp nhận đầu vào trước |
| Bee-Swarm | Trả 0 với `-g -d` | Gate `-g` của bản chụp benchmark đã qua trên cả canonical và PropID |

Đối chiếu wire trên PVZFCC hiện tại cho thấy `CustomConfig.fcc` của stock chứa 22 type và 123 property, còn `CustomTuple.fcc` chứa 39 type và 247 property. Hai assembly tương ứng của emitter chưa ghi các declaration này. Oracle cũng thấy ID của `TowerResult` có cả dấu vết tên ở assembly và khóa tuple cấu trúc. Profile mới cần hợp nhất hai dấu vết này qua danh tính khai báo, đồng thời hạ type/field theo ABI mới.

ASAR mới gọi `CompileForBuild(e,t)` từ export, dùng `-d` khi tắt optimize, dùng `-c` khi cần compile release, và đợi process thoát trước khi đọc manifest trên đĩa. Đường thử nghiệm cần giữ hợp đồng debug và đường chạy Publish của ASAR này. Không sử dụng bộ patch ASAR đang ghim cho Studio 1.19 trên bản 1.20.

Ranh giới tích hợp đề xuất là một yêu cầu compile chứa profile đã ghép, chế độ debug/release, các source root, EditorGen và output stage. Binder phân giải danh tính API, event và property cùng miền thực thi từ declaration FCC và graph trước khi hạ IR. Codec bám descriptor đã đối chiếu theo compiler digest và từ chối emission khi gặp carrier chưa có contract. Gate so exit/diagnostics trước rồi mới so bundle, canonical và owner/PropID. Đường Preview chỉ được dùng artifact emitter sau khi cả hai dạng invocation đã triển khai vượt gate. Publish dùng compiler stock theo đúng lời gọi Studio. Sau khi tương thích, có thể A/B parse song song theo file với mỗi worker sở hữu lexer/parser riêng và giữ thứ tự cấp ID ở coordinator.

Gói lab 1.13.1 chứa binary SHA đúng với benchmark Phase 3.10. Ca gọi binary đóng gói với stock 1.14.0 trả `unreviewed_toolchain` trước khi ghi output. Chưa deploy vào Studio 1.20.

### Port emitter sang compiler 1.14.0

Bản `fccompile_external.exe` trong thư mục Studio là 1.14.0. Bản `fccompile_external_OB55.exe` khớp SHA của 1.13.1. REA mở đúng PE 1.14.0 SHA `3349e38d80fb…`. Ghidra 12.2 giải mã đích danh `EnterDefineTuple` (`0x874300`), `ExitDefineTuple` (`0x8746e0`), `TupleTypeTreeNode.Create` (`0x827f40`), `ParseTupleFieldRef2ValueData` (`0x853000`), `CheckPlatformDecorator` (`0x84e7a0`), `ParseCmpTypeMemberExpr` (`0x85a900`) và `GenPreCompileAssembly` (`0x8aa820`). Các fixture stock ghép EditorGen xác nhận hình dạng byte và thứ tự slot.

- Profile thử của lab ghép EXE, thư viện, BuiltinSymbol và digest của descriptor, giữ riêng ba đặc tính ABI đã kiểm gồm assembly tuple, miền thực thi và indexed update. Registry của wrapper đang cài chỉ tiếp tục chọn profile production đã duyệt.
- Assembly dùng danh tính tuple khai báo và lưu danh sách field theo thứ tự. Graph đọc/ghi field tuple qua slot List. Generic lồng nhau dùng chung danh tính trên assembly và event. Fixture xác nhận `List<object>`/ `Map<object,object>` giữ ID carrier đã cấp sẵn, cùng quy tắc bỏ field protobuf khi type mặc định bằng 0. Tuple field được đối chiếu trong assembly và loại khỏi chỉ mục replication của component.
- Binder đọc decorator platform từ FCC, kiểm API, listener và property theo miền graph. Trên bản sao DigAPet hiện tại, stock và emitter từ chối cùng bảy lỗi `Error_CallNonServerMetaWithServer`, khớp theo tên property, file, dòng và cột. Emitter dừng trước khi ghi bundle. Do input hiện tại bị stock từ chối, DigAPet chưa có output hợp lệ để so graph và PropID trên 1.14.0.
- Indexed compound update giữ base và key động trong các slot tạm theo scope, đọc giá trị hiện có, tính toán rồi ghi một lần. Fixture stock kiểm List/Map, phép tăng giảm, toán tử số học và bitwise, key literal và slot của biến khai báo sau update. Cơ chế tái sử dụng lexer/parser cũng được dùng khi nạp declaration builtin.
- `emit-bundle ... --debug` giữ nhóm call mà native `-d` giữ và ghi debug mode vào metadata. Publish vẫn dùng stock `-c`. Probe compile Publish PVZFCC trả 0 và `TestWrittenStockGenerationBindings` qua trên bundle ghi ra đĩa.

| Corpus hiện tại | Optimized | Debug | Owner/PropID |
| --- | --- | --- | --- |
| PVZFCC | 308/308 graph, 9/9 assembly | 308/308 graph, 9/9 assembly | 71/71 ở cả hai mode |
| Bee-Swarm | 147/147 graph | 147/147 graph | 77/77 ở cả hai mode |
| DigAPet | Stock và emitter cùng từ chối 7 vị trí trên source hiện tại | Stock và emitter cùng từ chối 7 vị trí trên source hiện tại | Chưa có bundle hợp lệ trên 1.14.0 |

PVZFCC khớp 287/287 hàng dependency, Bee-Swarm khớp 126/126 hàng ở cả hai mode. Fixture stock tuple và indexed update của 1.14.0, bộ test lab với stock 1.13.1 và test/vet của các package wire, generation, merge và wrapper đều qua. Lượt `-c` chỉ xác minh bước compiler và binding của bundle trên bản sao. Chưa chạy quy trình đóng gói Publish trong Studio. Chưa deploy vì gate build DigAPet trên compiler 1.14.0 còn bị chặn bởi chính sách client/server.

### DigAPet và bản thử Run Game trên Studio 1.20

`Hud.fcc` của OB56 xác định vị trí cuộn và `CreatedEntity` là dữ liệu phía client. Trong HUD do server tạo, thao tác ghi vị trí cuộn không có hiệu lực và `CreatedEntity` trả giá trị mặc định. DigAPet bỏ sáu lần ghi cuộn và đoạn gọi `Play` qua `CreatedEntity` ở Evolution Chest. Tạo HUD, prefab, tween và logic nhận thưởng tiếp tục ở luồng hiện tại. Cần quan sát vị trí cuộn và hiệu ứng rương trong game để xác nhận hành vi runtime.

Oracle trên bản DigAPet đã compile cho thấy một sai khác trong `PointShopOrderProbe`: tên biến tạm của biểu thức indexed update được đánh số từ sau hai biến iterator. Stock tính từ đầu frame của thân vòng lặp. Binder truyền mốc của frame vào bước hạ thân hàm, vòng lặp range và vòng lặp index. Phạm vi tra cứu biến và thứ tự slot vẫn theo scope đã bind. Fixture `modern_assembly` kiểm hai dạng vòng lặp với compiler thật.

Trial `asar/phase310-studio120/` chỉ gắn cờ tại Run Game của Studio 1.20.4813431. `fcphase310-preview.exe` kiểm digest của OB56 và bộ nguồn đã qua replay, dùng EditorGen của lượt đang chạy và kiểm generation trước khi đưa bundle vào staging. Khi đầu vào đổi hoặc phép kiểm thất bại, sidecar gọi compiler mặc định của Studio. Build Release, Publish và lượt compile thông thường tiếp tục theo đường có sẵn. Trial giữ `fccompile_external.exe` để tương thích với wrapper người dùng đã cài.

Replay trên stock 1.14.0 và emitter dùng cùng bản chụp source/EditorGen cho mỗi project. Kết quả dưới đây giống nhau ở chế độ debug và tối ưu.

| Corpus | Graph canonical | Assembly | Dependency | Owner/PropID |
|---|---:|---:|---:|---:|
| PVZFCC | 308/308 | 9/9 | 287/287 | 71/71 |
| DigAPet | 245/245 | 0/0 | 224/224 | 67/67 |
| Bee-Swarm | 147/147 | 0/0 | 126/126 | 77/77 |

PVZFCC qua stock `-c` và `TestWrittenStockGenerationBindings` trên bản sao. `route.test.cjs` kiểm riêng điều kiện định tuyến tại ASAR. Kiểm thử này bao phủ compiler và bundle binding của Publish. Đóng gói asset và tải gói lên Craftland thuộc lượt Publish trực tiếp trong Studio.

Lượt Run Game PVZFCC ngày 17/12 lúc 15:26 cho thấy Studio chép lại `StringCollection.json` vào `compiled` trước khi spawn compiler. Guard yêu cầu thư mục rỗng làm trial gọi stock. Bundle stock của chính lượt này khớp oracle 308 graph, 9 assembly, 287 hàng dependency và 71 cạnh owner/PropID. Stock 1.14.0 giữ nguyên dữ liệu và thời điểm ghi của `StringCollection.json` trong lượt replay. Sidecar chấp nhận file thường theo tên trong hợp đồng generation, giữ nguyên nó khi đưa bundle vào vị trí và trả lại thư mục staging ban đầu nếu không thể hoàn tất. Entry khác trong `compiled` vẫn khiến trial quay về stock.

Mô phỏng lại với `StringCollection.json` từ lượt trên ghi route `phase310`, giữ nguyên SHA của file này và khớp byte cho 318 artifact với bundle mục tiêu đã qua oracle. Sidecar đã kiểm được cài riêng lúc 15:35 ngày 17/12, SHA-256 bắt đầu `3f35ff693945`. SHA của ASAR, cấu hình và compiler đã cài khớp trước và sau khi thay sidecar.

### Trace sau compile và thử nghiệm parser song song

Đối chiếu log FE với thời điểm ghi lịch sử package và runtime bundle ở hai lượt Phase 3.10 đã chạy. Các khoảng dưới đây hiển thị thời gian giữa hai mốc, chưa tách được thời gian riêng của scene, atlas hay tác vụ asset chạy đồng thời.

| Run Game | Compiler thoát → lịch sử package | Lịch sử package → client bundle | Client bundle → `RuntimeDataUrl` |
|---|---:|---:|---:|
| PVZFCC 15:37 | 27,48 s | 5,82 s | 3,60 s |
| DigAPet 15:44 | 56,24 s | 5,37 s | 3,74 s |

Trong cửa sổ DigAPet, còn thấy 60 file được ghi dưới `Cache/Atlas` ở giây 43,99–51,99 sau compile và 52 file dưới `Cache/packages` ở giây 52,58–56,22. Đây là dấu thời gian ghi file còn trên đĩa. Cửa sổ này chưa cho biết phần việc trong 44 giây trước lần ghi atlas đầu tiên, và không đo thời gian xử lý trên CPU hay số lần cache HIT.

Gói profiler thử ở `asar/phase310-profile/` bổ sung dòng `Phase310Post` có run ID và thời gian vào log FE khi Run Game. Các span phủ export FCG, scene, UI, resource, atlas, mesh/model, đóng gói, ghi runtime và khởi động server/client. `resource.*` nằm trong `resourceExport`. Cộng cả span cha và con sẽ đếm trùng. Studio đang cài chưa chạy các span mới. Bộ test kiểm việc giữ giá trị trả về và exception, cùng điều kiện loại Publish, release và prebuild.

`emit-bundle` chấp nhận `--parse-workers=N`. Mỗi worker tái sử dụng lexer, parser và cache prediction riêng trên các file được giao. Index hợp nhất theo thứ tự đường dẫn trước khi cấp ID hoặc bind liên file. Sidecar đọc `ParseWorkers` từ manifest và dùng một worker nếu manifest cũ thiếu trường này. Trial 4 worker yêu cầu cả tên project và digest source khớp bảng `Projects`. `indexWall` là thời gian thực của pha index. `parseIndex`, `sourceRead` và `index` là tổng thời gian theo worker, có thể chồng lấp.

Benchmark debug dùng compiler stock 1.14.0 và source/EditorGen ghép trong snapshot tại thời điểm đo. PVZFCC có 317 source, DigAPet có 245. Mỗi cấu hình chạy tiến trình mới với output riêng. Hai vòng dùng thứ tự `1 → 2 → 4` và `4 → 2 → 1` tuần tự. Hệ điều hành tiếp tục quản lý cache đĩa. Giá trị trong bảng là trung bình hai vòng.

| Corpus | 1 worker | 2 worker | 4 worker | Index wall 1 → 4 |
|---|---:|---:|---:|---:|
| PVZFCC | 15,48 s | 12,10 s | 11,37 s | 8,25 → 3,94 s |
| DigAPet | 15,16 s | 11,70 s | 10,20 s | 9,59 → 4,73 s |

Bundle debug của mọi lượt khớp từng byte với bundle một worker tương ứng. Ở optimized, 4 worker khớp từng byte với 1 worker. Oracle so stock khớp 308 graph và 9 assembly của PVZFCC, 245 graph của DigAPet và 67/67 cạnh owner/PropID ở mỗi corpus. Stock `-c` của cả hai qua kiểm binding cục bộ. Các phép đo và kiểm Publish này dùng snapshot, không chạy upload hay thay Studio đang cài.

PVZFCC có sửa source thêm trong lúc benchmark. Lượt kiểm bổ sung trên snapshot lúc 16:07:44 dùng 4 worker, qua stock và khớp 308 graph, 9 assembly, 287 hàng dependency và 67/67 cạnh owner/PropID. Lượt này kiểm tính đúng đắn, không đưa vào bảng timing. Kiểm fixture parser qua race detector.

### Nối cache wrapper sau khi chốt emitter

Tích hợp emitter vào đường `preview` của wrapper như một backend sinh bundle. Wrapper giữ fingerprint, khóa, kiểm generation và ghi snapshot theo transaction. Khóa cache cần mang producer và digest phiên bản emitter cùng compiler profile, thư viện, tham số compile, source và EditorGen đã ghép. Snapshot từ native và emitter có thể lưu riêng. Đường exact HIT chỉ phục hồi nguyên bộ output của generation đã xác minh. Nhánh merge sau chỉnh source cần gate riêng cho hai producer trước khi dùng chung snapshot hoặc map ID.

Có thể cache song song cây nguồn trước binder theo digest source và phiên bản grammar/parser. AST tái sử dụng vẫn đi qua bước cấp ID với EditorGen hiện tại. Hợp đồng này tránh tái sử dụng PropID và TypeID thuộc generation cũ chỉ vì một file trùng hash. `StringCollection.json` theo vòng đời đang được Studio giữ và phải đi qua cùng quy tắc bảo toàn ở hit/miss.

Publish tiếp tục dùng đường stock trực tiếp. Cache compile giúp Run Game không đổi source và có thể giảm recompile sau chỉnh sửa nếu gate qua. Các bước scene, atlas, resource và khởi động game vẫn cần profile cùng hợp đồng cache riêng dựa trên tham chiếu asset và cấu hình build.

Đầu nhánh `rebuild-go-tooling` tại `2a8cef6` đã là ancestor của `phase3/emit`. Refactor `internal/isocompile`, `internal/generation`, cache và các thay đổi JS của rebuild đã có trong lịch sử nhánh. Bước tích hợp còn lại là nối backend Phase 3.10 với đường preview của wrapper và chạy lại gate. Bảng production của wrapper hiện ghim compiler 1.13.1, trong khi profile đã kiểm cho trial Phase 3.10 là 1.14.0. Trước khi đọc hoặc ghi snapshot của emitter, wrapper cần nhận diện profile 1.14.0 và xác minh hợp đồng generation tương ứng. Gộp hai đường nên bắt đầu từ exact HIT có namespace producer riêng, rồi chạy replay kiểm miss, thay source và Publish trước khi bật merge liên generation.

### Trial 4 worker đã cài ngày 17/12

Studio 1.20.4813431 cài ASAR `0b695b2a7c13…`, sidecar `cfe57fef049e…` và manifest giới hạn cho PVZFCC/DigAPet lúc 16:16. Mô phỏng argv thật trên hai snapshot ghi `Route=phase310`, `ParseWorkers=4` và khớp cả 318/246 artifact với bundle đã qua replay. PVZFCC ở source lúc 16:07 cũng qua kiểm binding stock `-c` trước khi cài. Log sau compile mang marker `Phase310Post`. ASAR, manifest và sidecar trước trial đã lưu bên cạnh file đang cài để phục hồi. Hai executable compiler stock giữ nguyên SHA.

## Phase 3.10-only with the OB56 wrapper

Use the combined OB56 ASAR candidate and its matching runtime modules. Build
the experimental sidecar from this checkout with the following command, run
from the repository root in PowerShell.

~~~powershell
$sidecar = Join-Path (Get-Location) "out/bin/fcphase310-preview.exe"
Push-Location lab/cc12-oracle/full
go build -buildvcs=false -trimpath -o $sidecar .
Pop-Location
Get-FileHash -Algorithm SHA256 $sidecar
~~~

The opt-in trial places the sidecar beside the wrapper and its genuine
compiler sibling. Launch Studio with FCC_PHASE310_ONLY=1 in its environment.
The OB56 EditorGen hook passes it to the compiler with FCC_BUILD_KIND=preview.
Only directories named PlantsVsZombiesFCC and DigAPet opt in. The loader
starts the wrapper for each such Run Game request. The sidecar uses four
parsing workers on a miss and can restore a previous emitter bundle on an
exact match. The cache keeps one archive under Temp/UGCLanguage in each
project. It binds the source bytes and paths, complete raw EditorGen tree,
toolchain, emitter binary and debug flag. The sidecar verifies the archive
and revalidates generation bindings before installing a hit. Studio's live
StringCollection is carried separately. Source or generation changes force
a fresh emitter run. FCC_PHASE310_CACHE=0 forces emission on every request.
Failures surface as a compile error and
phase310-only-error in phase310-preview.jsonl. Publish and release flags
continue to invoke the genuine compiler.

OB56 Run Game reads each verified PVR asynchronously after the existing
conversion step. It keeps the same package bytes, platform order and PVR
invalidation. Resource traversal yields to the renderer between batches.
The profiler reports visit.yields and texture.stats.asyncReads. Publish
keeps the existing resource-read and progress path.

Normal wrapper preview can reuse a stock-built graph-only snapshot when
EResUI is the only empty resource group. It requires the post-EditorGen
ready flag and exact matches for sources, the raw EditorGen tree and the
StringCollection input. The stored compiled bundle is sealed and verified
before serving. The exact route performs no registration remap or EditorGen
restore. Changes to these inputs take the normal compiler path.
