# CC12 Phase 1 · Resolver spike — cổng sống còn cho tự viết backend

Ngày 16/12/2026, branch `phase1/resolver` trên `trial/cc12-antlr`.
Code: `lab/cc12-oracle/full/resolve.go` (lệnh `resolve`), test trong
`resolve_test.go`. **Kết luận cổng: ĐẠT để đi tiếp Phase 2**, với các
giới hạn ghi rõ bên dưới. Đây là name-resolution theo ngữ cảnh cú
pháp, chưa phải semantic resolve đầy đủ của vendor.

## Phương pháp

- Universe: toàn bộ `.fcg/.fcc/.fcgt` trong PVZ Assets (291 file) +
  builtin `.fcc` trong thư mục release của Studio (47 file).
- Parse bằng parser khôi phục. Mỗi `general_identifier_token` là một
  occurrence, kèm vị trí token và ngữ cảnh: `type` (trong
  domainType/type_), `decorator` (bỏ qua — là chuỗi, không phải tham
  chiếu), còn lại là `value`.
- Thứ tự resolve: local/parameter của hàm bao quanh → import alias
  head → file của chính nó → file được import → builtin theo tên →
  project theo tên → member bare-name toàn cục.
- Locals thu từ parameter/localVar/for/range trong từng
  funcDecl/eventDecl, theo khoảng vị trí token.

## Kết quả đo trên PVZ Assets (142.651 occurrences)

| Chỉ số | Giá trị |
| --- | --- |
| Resolved | 132.738 (93,05%) |
| Unresolved | 9.913 (6,95%), 1.838 tên phân biệt |
| Universe | 2.359 tên decl, 338 file, 0 parse-error files |
| Theo nguồn lớn nhất | local 57.354, builtin func 4.966+, project enum/graph/tuple/event, member bare-name |

Ba sửa chữa được phát hiện nhờ spike này (đều là lỗi của bản khôi
phục/indexer, không phải ngữ nghĩa vendor giấu):

1. `aliasStmt` trong .g4 viết dạng prefix `AND aliasStmt | OR aliasStmt`
   khiến ANTLR không nhận left-recursion → alias union bị cắt, kéo theo
   parse error trong `Hud.fcc`/`StdLibrary.fcc` và mất toàn bộ decls
   phía sau. Đã sửa thành dạng infix chuẩn; equivalence corpus vẫn
   291/291 và hai builtin file lớn parse sạch.
2. Indexer `defineType` sót dạng `define UUID : object` (không có
   `type_` node). Đã sửa fallback lấy identifier sau `define`.
3. Import alias head (`List.New`, `StdLibrary.X`) và generic builtin
   (`List<…>`, `Map<…>`, `entity<…>`) chưa được tính là resolved.

Nhóm unresolved còn lại (sau 3 sửa trên) toàn là các lớp giải thích
được: enum member dùng tên trần từ cả builtin/project (`SUCCESS`…),
hằng `ERes*` sinh từ EditorGen symbol mirror, locals trong anon-func
chưa được scope thu, và tên địa phương chưa khai báo tường minh.

## Giới hạn (quan trọng — chưa được coi là semantic resolve)

- Khớp tên, không proof overload: hai hàm cùng tên khác chữ ký sẽ
  không phân biệt được.
- `entity<T>` generic được tính resolved ở mức tên `T` theo import/
  project, nhưng quan hệ “đích đến của cast/call qua entity” chưa
  được mô hình hoá.
- Member bare-name toàn cục có thể khớp nhầm owner khác nhau.
- Chưa xử lý partial component merge xuyên file, alias chain nhiều
  bước, và hằng số ERes* (cần đọc EditorGenSymbol mirror).

## Quyết định

Đi tiếp **Phase 2: mô phỏng ID allocator** và so với symbol thật từ
một lượt stock compile. Nếu allocator khớp theo tên+owner trên ít
nhất 2 seed khác nhau thì semantic+ID đủ nền để xét emitter shadow
(Phase 3). Nếu không khớp có hệ thống → dừng goal, báo cáo này là
sản phẩm cuối của nhánh tự viết backend.
