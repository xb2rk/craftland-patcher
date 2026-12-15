# RC.4 · G3 và G4

## Đối chiếu G0, G5, G1 và G2

- G0 kiểm chứng đúng 17 message và 88 field trên Go descriptor nén của compiler 1.13.1. Kiểm thử schema phát hiện cả đổi tên field khi wire type giữ nguyên. Profile ghim digest executable, thư viện bên cạnh executable và mirror từ editor.
- G5 so full với full và incremental với full đối chứng trên PVZ. DigAPet kiểm tra full với full, gate graph-only và restore. Negative control đổi PropID sang một ID khác có sẵn trong dữ liệu. Canonical oracle vẫn có giới hạn với hoán vị nhất quán toàn bộ một lớp ID vô danh.
- G1 ghim context trước worker, tách token volatile khỏi cache key và từ chối reuse snapshot thiếu generation record. Unknown toolchain đi thẳng compiler gốc, không cập nhật cache.
- G2 thu hoạch tên và ID từ mirror BuiltinSymbol.json, ghép với khai báo của 47 file .fcc và kiểm chứng operand role bằng probe. Compiler dùng .fcc. 787/900 mục API có khai báo đối chiếu được. 418 là số type ID có mặt, trong đó chỉ 250 có thể chọn một tên duy nhất. 113 API còn lại giữ metadata đã biết và không suy ra chữ ký. Vai trò operand là dữ liệu đã xác minh trong profile, một API mới chưa được tự cấp quyền transform chỉ dựa vào tên.

## Bằng chứng từ compiler

REA xác nhận bản cài trùng SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`. Evidence `ev_4268a6d94f82fe372bafd2c5b10f333aec0e367afcc7606a69256467cf086104`. Audit cùng SHA truy ra thứ tự duyệt map trong `_TopologicalSort` và bộ đếm trong `GenCustomUID`. Thứ tự cấp ID giữa hai process có thể đổi dù source giữ nguyên. [Audit ID và lịch compile](../history/audits/rea-compiler-id-determinism-2026-12-15.md)

Probe với output PVZ có sẵn cho thấy builtin event có thể có nhiều tên hợp lệ cùng một ID. `OnHitByBullet` và `OnHitted` đều được mirror khai báo với ID 3044. Validator kiểm tra membership, không tự chọn một tên từ alias. Một số ID trong ComponentItems là resource key được khai báo trong EditorGen và có thể vắng mặt trong assembly, phù hợp với mô hình mà đường merge manifest đã dùng.

## G3 · Lập kế hoạch remap

- Thu lại cả identity và non-identity từ paired walk kèm graph, field và namespace. Loại suy luận identity chỉ vì một số xuất hiện phía đích.
- Khi có tên từ index declaration, hai phía phải khớp tên. Giữ evidence của remap theo domain gồm type, signature, return, parameter, event, property và enum. Prop có tên đầy đủ theo owner; manifest dùng cùng khóa này khi tra prop.
- Kiểm tra hai chiều trong từng domain. Hai đích cho cùng một nguồn hoặc hai nguồn cho cùng một đích làm plan thất bại. Số giống nhau giữa các domain được xử lý độc lập. Retype được xét đúng member và field khai báo, kể cả ordinal của parameter và out parameter.
- Bằng chứng append, graph thêm mới và builtin witness đi qua cùng cơ chế kiểm tra xung đột. Graph biến đổi, cập nhật caller và manifest được lập trước khi tạo thư mục output staging.

## G4 · Kiểm chứng generation

- Đọc lại candidate staging. Kiểm tra inventory và so byte của từng file với plan hoặc snapshot đích, gồm cả graph giữ lại, assembly và resource tables. Đường contract reuse và đường union shard đều đi qua kiểm tra staging.
- Đối chiếu manifest tới graph source path, graph file và dependency. Kiểm tra binding type, event, enum và resource key trong dependency, cộng với owner của partial property từ assembly hoặc EditorGen/builtin registry. Kiểm tra event refs trong graph và giữ cổng replication đã có cho mọi graph.
- Candidate có file thiếu, binding sai hoặc khác plan bị hủy trước khi trả về entry. Các cổng hiện hành giữ quyền quyết định đường fallback. Replay dùng full đối chứng trong test, không thêm full đối chứng vào mỗi lần merge.
- Kiểm chứng online dựa trên provenance và các role đã được profile nhận diện. Các type hoặc signature vô danh vẫn phụ thuộc vào bằng chứng pairing đã hỗ trợ. Chưa có solver tổng quát cho mọi overload hoặc mọi thay đổi giao thức. Đường biến đổi resource khi registration token đổi vẫn dùng adapter hiện hành. Publish và đường graph-only vẫn dùng các gate riêng.

## Tái chạy

Chạy `crafttool verify` cho toàn repo và dùng lệnh tại [G1 và G2](RC4-G1-G2.md) cho corpus compiler thật. Nếu bản PVZ hiện tại có `EResUI` rỗng, có thể trỏ `FC_TEST_PVZ_EDITORGEN` tới bản EditorGen đầy đủ của cùng PVZ. Harness kiểm tra UIDSeed, cấu trúc symbol và tính đầy đủ của resource trước khi áp dụng vào bản sao tạm. Ghi lại việc dùng snapshot để người chạy có thể tái hiện cùng input.

## Kết quả ngày 15/12/2026

| Kiểm tra | Kết quả |
| --- | --- |
| PVZ full và full | 282 graph, 0 sai khác |
| PVZ Inventory | Incremental stage 21 graph, khớp full trên toàn bộ 282 graph, HIT đúng từng byte |
| PVZ PlayerTeleport | Incremental stage 8 graph, khớp full trên toàn bộ 282 graph, HIT đúng từng byte |
| DigAPet | 245 graph, full và full khớp. Edit comment giữ đường graph-only và HIT đúng từng byte |
| Negative controls | Cả hai phát hiện sai PropID, owner, EventID, TypeID, return type và signature type. 17 binding manifest PVZ và 27 binding DigAPet |
| Validator candidate | Bắt graph giữ lại bị sửa hoặc thiếu và PropID có thật nhưng đặt vào owner khác |
| Tích hợp compiler thật | PASS event role probe, validator trên PVZ, snapshot có PropID sai và graph-only DigAPet |
| Toàn repo | crafttool verify ALL PASS. Ba lượt đối chiếu đều 625 mục, 0 mismatch. Typecheck, format:check và git diff --check pass |

PVZ replay dùng bản EditorGen có đầy đủ 42 binding EResUI từ cache của cùng project. EditorGen hiện tại có 42 giá trị rỗng và bị cổng an toàn từ chối khi kiểm tra HIT. Hai bản có cùng UIDSeed và cấu trúc symbol. Harness chỉ áp dụng bản đầy đủ vào thư mục test tạm. Kết quả xác nhận hành vi compiler và wrapper trong replay. Build RC.4 đã đóng gói từ lượt G1 và G2 vẫn thuộc lượt đó.
