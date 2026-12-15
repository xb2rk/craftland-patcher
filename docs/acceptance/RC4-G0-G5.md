# RC.4 · G0 và G5 trên PVZ và DigAPet

Ngày kiểm tra 15/12/2026 · Nhánh rebuild-go-tooling · [Thiết kế đã chốt](../architecture/RC4-GENERIC-COMPILER-DESIGN.md)

## G0 — Kiểm tra compiler và giao thức

REA inspect_go_binary xác nhận PE x86-64, SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`. Evidence `ev_4268a6d94f82fe372bafd2c5b10f333aec0e367afcc7606a69256467cf086104`. Cùng binary với [audit allocator](../history/audits/rea-compiler-id-determinism-2026-12-15.md) và [audit coupling](../history/audits/rea-compiler-coupling-2026-12-15.md).

TestReplayToolchain ghi digest danh sách đường dẫn tương đối kèm hash nội dung của 47 file .fcc là `6daf714ca9a9eb829550e645f57c04103309d81a49543b396e8ed630bcad7781`. Hash của BuiltinSymbol.json là `142394332799b9277b770c22bdd787c1340672a19fb35ede7daf1c059c39c419`. Đây là dấu vết để tái hiện, chưa thay cơ chế chọn registry trong production.

Công cụ REA recover_protobuf_descriptors chuyên cho managed assembly. Với PE Go, [probe đọc tĩnh](../../internal/wrapper/replay_schema_test.go) tìm gzip, giới hạn dữ liệu giải nén, đọc FileDescriptorProto và lần theo field tham chiếu từ UGCGraphDataV2 và UGCPreCompileAssembly. Không cần nạp DLL, chỉnh compiler hay sử dụng offset cố định.

| File descriptor | Offset file ở bản đo | Byte sau giải nén |
|---|---:|---:|
| ProtoBuffCommon.proto | 0xb073a0 | 303 |
| ProtoBuffUGCResource.proto | 0xb10ee0 | 18.935 |
| ugccommon.proto | 0xb188a0 | 68.762 |

17 message, 88 field trong Schemas khớp số, tên và kiểu wire tương thích. Digest của phép chiếu gồm tên field, loại protobuf, label và ref là `ffd4403990204662c4682a7d27657abd5f4c032a12071c1967ae7f0a4283f2c4`. Đây là fixture test để báo thay đổi kể cả khi wire type giữ nguyên. Không dùng digest này làm điều kiện phục vụ cache trong production. Không tự thay digest khi probe đỏ. Cần phân tích thay đổi trước.

| Trường | Kết quả descriptor |
|---|---|
| UGCFuncCallerDataV2.Type | 3, int32 |
| UGCFuncCallerDataV2.ParamTypes | 7, repeated int64 |
| UGCFuncCallerDataV2.ReturnType | 9, int64 |
| UGCVarValueDataV2.Int64Value | 17, int64 |
| UGCRuleDataV2.EventType | 1, int64 |
| UGCVarDefineDataV2.TypeID | 3, int64 |

Descriptor không định nghĩa field 17 là PropID. Ngữ nghĩa phụ thuộc API và vị trí tham số. Probe chưa xác minh tùy chọn protobuf ngoài bốn thuộc tính trên hoặc semantics của API chưa xuất hiện.

## G5 — Đối chứng

[Harness](../../internal/wrapper/replay_corpus_test.go) chỉ sửa bản sao tạm. [Corpus JSON](../../internal/wrapper/testdata/replay.json) xác định project, file, chuỗi trước/sau, các thay đổi bổ sung và route bắt buộc. Anchor thiếu hoặc không duy nhất sẽ làm test thất bại. Input project do người chạy cung cấp, không lưu source game vào repo.

1. Dùng compiler thật tạo baseline và full thứ hai. Kiểm tra hash source và EditorGenSymbol khi chạy lại trên bản sao.
2. [Oracle](../../internal/wrapper/replay_test.go) so sánh tập đường dẫn, từng graph theo declaration, các danh sách dependency, partial owner và các section manifest. Tận dụng decoder và canonical hiện có, bổ sung số lần xuất hiện declaration và trật tự packed parameter. Giữ nguyên thứ tự lệnh con. Chỉ so sánh bytes giữa snapshot và bản phục hồi của chính nó.
3. Thay từng operand trên graph đã decode trong bộ nhớ. Mỗi thay đổi phải làm khác projection. Mẫu sai owner lấy ID thuộc owner khác có thật trong PartialPropItems. Ca tổng hợp kiểm tra đảo tham số, đảo subcaller, mất bản sao và return ID lệch riêng một call.
4. PVZ phải thực sự qua tryMergeServe và transform đúng một graph cho mỗi edit, rồi so với full mới trên source sau sửa. DigAPet không có bảng assembly nên yêu cầu gate merge:graph-only và kiểm tra phục hồi từ full.
5. Mỗi snapshot được kiểm tra sau restore bằng graphSeal trên compiled và editorGen. Đây là kiểm tra bộ lưu/khôi phục trực tiếp. Test đầy đủ đường điều phối giả lập nằm ở TestGraphOnlyCanonical và TestCompactLazyMigration.

### Phát hiện mới

Trong lần đối chiếu ban đầu, 281/282 graph PVZ khớp ngay. Server_EnvironmentManager.fcg chứa _RetargetSkyboxTween trả về entity<Tween>. ID 100734 và 100848 ở hai generation đều xuất hiện một lần tại declaration và bốn lần tại call, không có tên trong TypeByID. Oracle test dùng tập vị trí và tên của declaration cùng các nơi sử dụng cho return ID lặp chưa resolve. Không hardcode tên hàm hoặc ID này. Ca âm buộc một use bị tách khỏi declaration phải bị phát hiện.

Giới hạn của đối chiếu cấu trúc là trường hợp toàn bộ nhóm đổi nhất quán nhưng vẫn mang ngữ nghĩa khác. Không đưa quy tắc này vào production remapper. Cần registry kiểu và probe ở G1–G4. Không suy rộng kết quả từ 282 graph hiện tại sang 307 graph ở revision cũ.

| Quan sát trên một full | PVZ | DigAPet |
|---|---:|---:|
| Graph | 282 | 245 |
| Type / property / event có tên từ assembly | 89 / 14 / 118 | 0 / 0 / 0 |
| Property binding theo manifest | 17 | 27 |
| GetReplicationData, ID 2001 | 998 | 1.442 |
| SetReplicationData, ID 2000 | 1.933 | 2.520 |
| DispatchEventToEntity, ID 153 | 192 | 218 |
| BroadcastCustomEvent, ID 152 | 1 | 0 |

Số lượng là số occurrence trong graph, không phải số lần gọi lúc chạy. Chưa có witness cho 1019, 1024, 1043 trong mẫu này. Ca tổng hợp kiểm tra cả thay đổi enum và hai partial cùng tên khác owner. Chưa xác nhận enum và resource binding độc lập bằng negative control trên game thật.

## Biên bản kiểm tra

| Test | Quan sát |
|---|---|
| PVZ full A → full B | 582 input, 282 graph, không còn chênh lệch ở projection graph và manifest |
| Inventory | Thay slotIndex bằng slotIndex + 1. Merge thật, 21 graph được stage, một graph transform. Khớp full mới, restore đúng byte |
| PlayerTeleport | Thêm LogInfo và thay cooldown 3000 → 5000. Merge thật, 8 graph được stage, một graph transform. Khớp full mới, restore đúng byte |
| DigAPet | 523 input. Hai full cùng input và ca thêm comment ở GlobalConfig đều cho 245 graph khớp. Cache HIT theo seal. Gate chặn merge như thiết kế |
| Negative control | Cả hai bộ graph đã bắt thay đổi type, rule event, signature, return, PropID và PropID hợp lệ thuộc owner khác. Bộ kiểm tra cũ cũng loại snapshot PVZ có custom property không khai báo và graph-only có property 100001 không có binding |
| C4 | TestCompactCollision, TestCompactRoundTrip, TestCompactLazyMigration và suite staging compiler giả lập đạt |
| Verify | crafttool verify báo ALL PASS, ba lượt so sánh 625 file đều 0 mismatch. TypeScript và Prettier đạt, build và installer dry-run thành công |

Trong lần đầu, test âm PVZ không tìm được cặp owner khác nhau khi chỉ lấy các property trong assembly. Chuyển nguồn chọn cặp sang PartialPropItems của manifest giúp tạo được mẫu sai thật trên cả hai project. Giữ điều kiện thất bại nếu không tạo được mẫu. Đây là thay đổi ở fixture, không nới điều kiện remap.

Kết quả trên xác nhận các ca đã đo. Đây chưa phải phép chứng minh mọi chỉnh sửa, mọi compiler hay project graph-only đều merge được. Báo cáo không dựa vào các snapshot lịch sử để chứng minh parity của PlayerTeleport.

## Chạy lại

Từ thư mục repo trong PowerShell, trỏ tới binary thật và hai project đã được Studio tạo editorGen.

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'Programs/Craftland Studio/resources/LocalData/Utilities/UGCLanguage/release'
$env:FC_TEST_COMPILER = Join-Path $dir 'fccompile_external.real.exe'
$env:FC_TEST_PROJECT = 'D:/Craftland Projects/PlantsVsZombiesFCC-ui-sync-qa'
$env:FC_GRAPH_PROJECT = 'D:/Craftland Projects/DigAPet'
go test ./internal/wrapper -count=1 -timeout 25m -v -run '^Test(Replay(Corpus|CompilerSchema|Oracle|Toolchain|EnumAndPartial)|Compact.*)$'
```

Kiểm tra log có hai project, đúng số case và không có SKIP. Thiếu biến môi trường sẽ bỏ qua integration tương ứng trong lần chạy Go thông thường. Khi cần chạy riêng một case, thêm bộ lọc subtest, ví dụ `-run '^TestReplayCorpus$/^pvz$/^teleport$'`. Lần chạy riêng không thay thế full/full gate.

## C4 và giới hạn release

Tên snapshot mới dạng s- cộng 24 hex. Lookup kiểm tra full key trong meta, duyệt các slot đã tồn tại trước khi chọn slot trống. Fallback layout dài khi hết slot. Staging dùng .s- ngẫu nhiên. Iso, stub, merge và contract reuse dùng .i-, .b-, .m- và .c- với MkdirTemp để cấp tên an toàn khi có nhiều worker. Archive không nén trong thử nghiệm giữ nguyên tên GID khi materialize. Migration chỉ thử sau HIT hợp lệ, giữ cache cũ để rollback theo chính sách prune. Test riêng bao gồm collision khi slot đầu biến mất, sai key, archive lỗi, tên dài và đọc cache cũ qua hai HIT.

C4 không bảo đảm mọi đường dẫn ở project đích đều ngắn. Chưa chọn CAS hoặc hardlink. Không dùng thời gian chạy suite làm benchmark, vì các lượt kiểm tra dùng chung CPU và disk. Chưa có kết quả thực tế về Alt+Tab, runtime gameplay hoặc Publish từ đợt kiểm tra này.
