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
