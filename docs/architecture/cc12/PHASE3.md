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
