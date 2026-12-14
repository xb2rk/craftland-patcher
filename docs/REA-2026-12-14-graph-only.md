# R1.8e–i · DigAPet và PVZ · 14/12/2026

## Dữ liệu kiểm tra

- DigAPet local có 245 graph và không có assembly. Hai lần full compile
  cùng key ff4e67df1948 đều có store-failed. Bản máy khác dùng key
  326fc0037a67 cũng có cùng triệu chứng. Output mới của máy kia không còn.
- Mẫu cũ 9c445b485039 trong ZIP chứa 253 graph. Thư mục đã giải nén thiếu
  DatabasePersistenceUtil.fcg nên kiểm tra đã từ chối mẫu thiếu này.
- PlayerHintHandler.fcg có PartialPropItems 100100 → [100001].
  Graph lưu operand dạng số. propNameIndex và genMaps lấy tên từ
  assembly .fccb nên không có tên để tra đối với DigAPet.
- Snapshot PVZ ea2421775f3c có 9 assembly. Giữ nguyên kiểm tra owner,
  property, graph và đối chiếu operand theo tên khi merge.

## Cơ chế

Chỉ cho phép snapshot graph-only từ full compile thành công, đầu vào có
.fcg và không có .fcc, output không có .fccb. Duyệt GraphID2Path và
kiểm tra các operand replication tùy chỉnh thuộc PartialPropItems của
đúng graph. Một graph chỉ gọi property tích hợp có thể thiếu ScriptDepend
riêng. Trường hợp đó tập ID tùy chỉnh được phép là rỗng.

GraphSeal dùng SHA-256 trên cache key, đường dẫn và nội dung hai cây
compiled và editorGen. Kiểm tra trước khi restore. Khi đổi registration
ID, kiểm tra manifest không đổi, byte graph chỉ thay đổi theo phép đổi ID
đã định, đồng thời so thứ tự và giá trị operand replication.
Không dùng graph-only làm nguồn merge. Full compiler là nguồn chuẩn
cho quan hệ tên và ID khi thiếu assembly. Không thể chứng minh quan hệ
đó chỉ từ danh sách số trong manifest.

## Tái kiểm tra

Trong wrapper chạy `go test ./...`. Đặt FC_GRAPH_ROOT trỏ tới thư mục
chứa compiled và editorGen của DigAPet rồi chạy
`go test -run TestGraphOnlySnapshot -v -count=1`. Đặt FC_TEST_FULL trỏ tới
compiled của PVZ rồi chạy `go test -run TestReplicationProofPVZ -v -count=1`.
Mọi thay đổi giả lập chỉ diễn ra trên bản sao tạm.

Sau cài đặt kiểm tra shadow-v2.jsonl trong %LOCALAPPDATA%/craftland-fccompile-cache.
DigAPet chưa có snapshot cần một full compile, sau đó hai lần build không
đổi đầu vào phải HIT. Đổi nội dung script cần full compile nếu chưa có
snapshot đúng key. Kiểm tra thêm sau khi mở lại Studio và theo dõi lỗi
UGCAPIGetReplicationData trong game của cả hai project.
