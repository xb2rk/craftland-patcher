# RC.4 · G1 Generation Context và G2 Semantic Identity Registry

Ngày 15/12/2026 · [Kiến trúc](../architecture/RC4-GENERIC-COMPILER-DESIGN.md) · [Baseline và oracle G0/G5](RC4-G0-G5.md)

## Những thay đổi trên đường Preview

1. Entry point của wrapper đối chiếu SHA-256 của exe thực thi thật bên cạnh wrapper, digest danh sách đường dẫn tương đối và nội dung toàn bộ .fcc thuộc toolchain, cùng SHA-256 của BuiltinSymbol.json với [profiles.json](../../internal/wrapper/profiles.json). Version là dữ liệu từ lần probe, không spawn thêm compiler để hỏi -ver trên mỗi lần Run. Adapter và digest schema thuộc profile. Chỉ dùng bản JSON đi cùng thư mục compiler.
2. Khi tổ hợp chưa được review, thiếu thư viện hoặc không đọc được symbol, wrapper đi thẳng compiler và ghi profile-passthrough. Luồng này không phục vụ hay ghi baseline. Route Release và lệnh delegate giữ đường cũ.
3. [Generation context](../../internal/wrapper/generation.go) được gắn một lần trong tiến trình wrapper bằng compare-and-swap trước các worker. Shard chỉ đọc context. Không thay registry của invocation đang chạy. Test tạo context riêng và gỡ sau mỗi lượt.
4. Input key bao gồm key gốc của project/argv/source, digest profile, digest registry, UIDSeed và skeleton ổn định. Token volatile không tham gia key để cho phép cơ chế phục hồi binding đã xác thực. UIDSeed và skeleton khác không được chia sẻ baseline. Mức sàn allocator đến từ profile. Khoảng từ sàn tới seed có thể chứa property editor cấp, không được mặc định là builtin.
5. Snapshot metadata v3 chứa ID generation ngẫu nhiên độc lập input key, parent khi merge, seed thô và hiệu lực, skeleton, token, hash manifest và hash registry. `registry.json` bên trong snapshot giữ profile và dữ liệu extract. HIT và tìm baseline kiểm tra metadata, digest file và bản symbol được bảo toàn. Khi lưu, đọc lại toolchain để phát hiện thay đổi trong lúc compile. G1 từ chối dùng trực tiếp generation cũ thiếu chứng cứ, kể cả layout C4 đọc được. Lần preview đầu sau nâng cấp có thể full một lần cho mỗi project.

## Bằng chứng và quyết định G2

- REA inspect_go_binary xác nhận SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`, evidence `ev_4268a6d94f82fe372bafd2c5b10f333aec0e367afcc7606a69256467cf086104`. Compiler trả về phiên bản 1.13.1. G0 kiểm tra trực tiếp descriptor gzip, 17 message và 88 field. Xem [cơ chế cấp ID](../history/audits/rea-compiler-id-determinism-2026-12-15.md) và [audit coupling](../history/audits/rea-compiler-coupling-2026-12-15.md).
- 47 file .fcc của compiler và 900 entry API. Chỉ có 712 ID và 881 tên API riêng biệt. JSON không đủ để suy ra chữ ký. [Registry](../../internal/wrapper/registry.go) ghép theo file khai báo, ID và tên. Parser đọc khai báo func dạng một dòng, tách parameter có generic lồng nhau. Giữ các ứng viên overload, không cấp ID theo thứ tự quét.
- 787/900 entry có ít nhất một khai báo đọc được. Không suy diễn 113 entry còn lại. [Builtin witness](../../internal/wrapper/builtin_calls.go) chỉ thêm bằng chứng cho call mới khi khớp một declaration theo arity/return và có cùng hình dạng wire đã resolve trong graph cũ. Nhiều ứng viên không phân biệt được thì không seed bằng nhánh này. Không coi object trong chữ ký và string ở biểu thức là cùng một khái niệm.
- 418 ID type, 250 ID có một tên rõ ràng. Giữ các alias riêng. Trong lần chạy đầu, bỏ tên trùng đã khiến Inventory fallback ở PartialPropItems. Editor dùng UIWidgetButton cho owner 41 vốn có cả alias HudButtonWidget. Quy tắc mới yêu cầu owner có tên thuộc tập alias và hai symbol cung cấp cùng bộ owner ID, tên component, property ID và tên property. Không dành nhánh riêng cho 41 hoặc Arg0.
- Dùng chung vai trò và chỉ số tham số cho scan, pair, transform, canonical và replication. Tránh nhầm số trong payload với ID. Chỉ mở role được xác nhận trong profile. Tên chứa substring tương tự không đủ bằng chứng.

### Probe trực tiếp trên bản sao PVZ

[TestEventRoleProbe](../../internal/wrapper/role_probe_test.go) thêm các call cùng dùng Notify_PlayerDataReady trong bản sao tạm và đối chiếu graph với bảng event của chính generation đó. Field 17 ở tham số 0 của cả năm call cùng trỏ tới event này, số 100480 chỉ là giá trị ở lần đo đầu.

| API | FuncCaller.Type | Số tham số | Operand |
|---|---:|---:|---|
| DispatchEventToEntity | 153 | 4 | event[0] |
| DispatchEvent | 1019 | 3 | event[0] |
| DispatchEventWithPlatform | 1043 | 4 | event[0] |
| DispatchCustomEvent | 1043 | 4 | event[0] |
| DispatchEventWithPlatform_Deprecated | 1024 | 4 | event[0] |

BroadcastCustomEvent có witness trong PVZ, GetReplicationData và SetReplicationData có witness ở hai project. Replication codegen chuyên biệt dùng property[1]. Không tự gắn role cho API mới chỉ vì tên hoặc ID.

## Khi Studio cập nhật

Mở PowerShell ở root repo. Chọn đường dẫn compiler thật theo installation. Không đặt FC_TEST_COMPILER trỏ lại wrapper.

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'Programs/Craftland Studio/resources/LocalData/Utilities/UGCLanguage/release'
$env:FC_TEST_COMPILER = Join-Path $dir 'fccompile_external.real.exe'
$env:FC_TEST_PROJECT = 'D:/Craftland Projects/PlantsVsZombiesFCC-ui-sync-qa'
$env:FC_GRAPH_PROJECT = 'D:/Craftland Projects/DigAPet'
go test ./internal/wrapper -count=1 -v -run '^Test(ProfileCandidates|ReplayToolchain|ReplayCompilerSchema)$'
```

TestProfileCandidates chỉ đọc dữ liệu và báo candidate. Schema chưa xác nhận phải làm TestReplayCompilerSchema báo lỗi. So với descriptor và các khai báo trước, chạy -ver trên bản tin cậy, rà floor và những API đổi vai trò. Chỉ thêm profile thử trong nhánh kiểm tra sau khi xem diff. Nếu field đổi nghĩa thì cần cập nhật adapter và fixture. Khi chỉ đổi dữ liệu và ABI tương thích, cập nhật profile JSON và rebuild wrapper. Không thêm nhánh theo project.

```powershell
go test ./internal/wrapper -count=1 -timeout 25m -v -run '^Test(Generation.*|InstalledGeneration|EventRoleProbe|Replay.*|ProfileCandidates)$'
```

Kiểm tra log không skip các ca yêu cầu. Khi chạy verify repo thông thường, để trống các biến FC_TEST_* và FC_GRAPH_PROJECT cho suite unit. Chạy bộ compiler thật riêng. Test staging tạo profile gắn đúng hash fakefc bằng go build -overlay trong thư mục tạm. Bản phát hành không có cờ bypass profile.

## Phạm vi bảo đảm

Các ca synthetic gồm thay nội dung giữ nguyên size và mtime, thay seed, đổi vị trí role, registry hỏng, toolchain bị sửa giữa compile, generic lồng nhau và hai API cùng ID. Không thể từ một số probe suy ra mọi giao thức tương lai đều tương thích. Chưa thay thuật toán pairing tổng thể G3 hoặc validator G4. DigAPet graph-only vẫn chỉ restore từ full và không được merge. Không coi thời gian chạy đồng thời các suite là benchmark. Chưa deploy, đo gameplay hoặc kiểm tra Publish thực tế trong đợt này.

## Kết quả 15/12/2026

- PVZ có 282 graph. Hai lượt full khớp nhau. Inventory stage 21 graph, PlayerTeleport stage 8 graph. Cả hai lượt merge khớp full mới theo oracle và phục hồi cache chính xác.
- DigAPet có 245 graph. Hai lượt full khớp nhau. Khi thêm comment, gate chặn merge graph-only, full mới khớp về ngữ nghĩa và HIT khôi phục đúng từng byte.
- Cả hai project phát hiện đủ sáu loại sai lệch được cài vào mẫu thử gồm prop, owner, event, type, rtype và sigtype. Replay kiểm tra 17 binding manifest trên PVZ và 27 trên DigAPet.
- Replay và probe compiler thật pass. crafttool verify pass ba lượt, mỗi lượt 625 mục và 0 mismatch. Typecheck và format:check pass.
