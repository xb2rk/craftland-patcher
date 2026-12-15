# RC.4 — Thiết kế wrapper tương thích nhiều phiên bản compiler

**Trạng thái** · Đã chốt kiến trúc ngày 15/12/2026. Thực hiện G0, G5 và kiểm tra C4. Xem [báo cáo kiểm chứng](../acceptance/RC4-G0-G5.md).
**Mốc đối chiếu** · `rebuild-go-tooling` tại `76bd268` và thay đổi RC.4 chưa commit.
**Phạm vi** · Wrapper Go, compiler thật, EditorGen, kho snapshot và đường Preview/Publish liên quan. Tài liệu này không thay đổi runtime hay cấu hình Studio.

## 1. Quyết định đề xuất

Chỉ cho phép tái sử dụng output khi xác định được **compiler đã tạo nó, ý nghĩa của từng tham chiếu và generation đích**. Khi thiếu bằng chứng, thu hẹp quyền tối ưu tới đúng phần đã kiểm chứng. Khi chưa biết giao thức, chạy compiler gốc với argv, cwd, môi trường, luồng xuất và exit code gốc. Không đọc cache để serve, không transform và không ghi baseline trong chế độ này.

Ưu tiên đầu tiên là một bộ replay độc lập có thể phát hiện sai owner dù ID vẫn hợp lệ. Sau đó tách các quy ước compiler/editor ra khỏi thuật toán ghép graph. C4 có thể tiến hành độc lập. Chọn backend cache và thay scheduler sau khi đo. Không thêm điều kiện production theo tên project, graph, API riêng của ca lỗi hay số ID quan sát được.

**Luồng đọc** · §2 bằng chứng, §3 điểm phụ thuộc, §4–6 kiến trúc và xử lý cập nhật, §7 kiểm thử, §8–9 hiệu năng, §10–11 lộ trình và quyết định cần review.

## 2. Bằng chứng và giới hạn

### 2.1. Nguồn đối chiếu

| Nguồn                                                                                                                                           | Dùng để kết luận                                             | Giới hạn                                                                                   |
| ----------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| [A — REA determinism](../history/audits/rea-compiler-id-determinism-2026-12-15.md), §§1–6                                                       | Schedule, allocator, hai full compile PVZ, giới hạn parallel | Một binary Go 1.21.13, một máy. Probe tạm đã gỡ. Không suy rộng tần suất sang project khác |
| [B — REA coupling](../history/audits/rea-compiler-coupling-2026-12-15.md), §§1–8                                                                | Preprocessing builtin, bảng API, bảy nhóm phụ thuộc          | Ghidra 12.2 và đối chiếu bảng. Tên API chưa chứng minh đường wire                          |
| [C — Nghiên cứu incremental](../history/audits/compiler-incremental-research.md) và [thiết kế parallel](../INCREMENTAL-PARALLEL.md)             | Nhiều spawn, symbol chưa sẵn sàng, chi phí closure           | Log lịch sử phải đo lại trên cùng revision                                                 |
| [D — Replication](../REA-2026-12-14-R17-replication.md), [graph-only](../REA-2026-12-14-graph-only.md)                                          | Sai PropID và các giới hạn theo dạng output                  | Cần test runtime ngoài so sánh file                                                        |
| [E — Resource Export](../REA-2026-12-14-R4-resources.md), [warm](../REA-2026-12-14-R4-warm.md), [release](../REA-2026-12-14-release-runtime.md) | Texture, PVR, profiler, ranh giới Publish                    | Thời gian converter riêng lẻ không phải wall time build                                    |

Lần tổng hợp này kiểm tra lại source và file cài trên máy. Địa chỉ và mã evidence REA bên dưới dẫn về hai audit A/B. Không chạy lại Ghidra, hai full compile, Studio hay Publish trong đợt viết tài liệu. Hai audit hiện ở working tree, cần đưa cùng tài liệu vào phiên bản gửi review để các liên kết tồn tại ở máy khác.

### 2.2. Những gì đã xác nhận

- **File cài hiện tại** trong `resources/LocalData/Utilities/UGCLanguage/release`. SHA-256 của `fccompile_external.real.exe` là `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`. SHA-256 của `BuiltinSymbol.json` là `142394332799b9277b770c22bdd787c1340672a19fb35ede7daf1c059c39c419`. Đếm đệ quy được 47 file .fcc và 900 entry API trong FileSpaces. Các số này là mốc đo, không đóng vào code. Bản chỉ có fccompile cần nhận diện binary riêng.
- **Builtin** · B ghi nhận PreprocessingBuiltinLib tại 0x837CC0 và callback 0x837F20 đi từ thư mục exe, lọc đuôi .fcc, ưu tiên StdLibrary.fcc rồi duyệt phần còn lại theo thứ tự walk. Đây là cơ sở để tái dựng thứ tự thư viện. Không tìm thấy chuỗi BuiltinSymbol trong 30.572 defined strings. Kết luận thực dụng là lấy tập .fcc làm đầu vào tương thích và coi JSON là bảng đối chiếu. Kết quả âm về chuỗi không loại trừ mọi cách đọc file gián tiếp.
- **Project** · A §1 ghi nhận các đỉnh đồng hạng trong _TopologicalSort được đưa vào hàng đợi bằng duyệt map. GenCustomUID tại 0x85CAE0 tăng counter. EnterDefineFuncPointType tại 0x862120 cũng dùng counter. Thứ tự trong một file có dấu hiệu ổn định, chưa đủ làm hợp đồng định danh.
- **Editor** · A §2 ghi nhận LoadSymbolFile tại 0x837460 áp dụng mức sàn cho UIDSeed trước khi chụp counter. LoadFCCSymbol tại 0x823E00 nạp ID đã có. GenPreCompileAssembly tại 0x8967A0 dùng biên của counter đã chụp. Cần phân biệt seed thô, seed hiệu lực và ID thật trong symbol. Partial property do editor quản lý có thể mang số lớn.
- **Đo PVZ** · Hai full compile cùng input cho 101/101 type, 131/131 event và 14/14 qualified prop đổi ID. Builtin sigtype khớp ở 307/307 graph, 232/307 graph khác bytes. Không dùng raw ID hoặc hash binary để kết luận hai compilation tương đương. SHA-256 vẫn phù hợp kiểm tra nguyên vẹn một artifact cụ thể.
- **Hiệu năng** · A §4 ghi nhận ba phase có parse lại và chưa tìm thấy chế độ incremental hay song song cấp ứng dụng trong phạm vi kiểm tra. Điều đó không loại trừ concurrency của Go runtime. Không suy ra CPU hoặc disk là nguyên nhân Alt+Tab từ số phase.

### 2.3. Bảng API dùng để thiết kế probe

ID dưới đây được đọc lại từ JSON. Chữ ký event và LogInfo được kiểm tra trong .fcc. B đối chiếu FuncCaller.Type với API ID trên bản này. Mỗi phiên bản cần probe độc lập với từng dạng call.

| API                                         |     ID mẫu | Điều cần kiểm tra trong output compiler thật                                                                                                          |
| ------------------------------------------- | ---------: | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| LogInfo                                     |         12 | Khai báo nhận content kiểu **object**. Phân biệt kiểu khai báo với kiểu string của biểu thức truyền vào. Không suy ra rtype của chính LogInfo từ số 5 |
| BroadcastCustomEvent, DispatchEventToEntity |   152, 153 | Tham số đầu có kiểu EventID. Xác định đường dẫn wire và vị trí ID                                                                                     |
| DispatchEvent, DispatchEventWithPlatform    | 1019, 1043 | Có trong bảng, thiếu trong nhánh substring hiện tại. Kiểm tra có phát sinh field 17 và namespace nào                                                  |
| DispatchEventWithPlatform_Deprecated        |       1024 | Phát hiện thêm khi rà bản cài. Thử khả năng compile, ghi unsupported nếu compiler từ chối                                                             |
| SetReplicationData, GetReplicationData      | 2000, 2001 | B phát hiện GenGet/SetReplicationDataCaller riêng. Probe owner, property, vị trí tham chiếu và các biến thể nested                                    |

**Giới hạn quan trọng** · Tên chứa DispatchEvent hay ReplicationData chỉ giúp chọn ca kiểm tra. Chưa có bằng chứng rằng cả ba API dispatch bổ sung đều ghi field 17 theo cùng cách hoặc đã gây lỗi runtime. Một tham số EventID cũng có thể được truyền qua biến. Phải phân biệt literal số thông thường với tham chiếu ID thật.

## 3. Audit source và ranh giới thay đổi

| Phụ thuộc hiện tại                                                                                                                                                                                                                                                            | Rủi ro                                                                | Cách xử lý và phép thử bắt buộc                                                                                           |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| [builtin_calls.go](../../internal/wrapper/builtin_calls.go) bản dở ghim SHA JSON, [builtin_types.go](../../internal/wrapper/builtin_types.go) có bảng 418 scalar theo audit B                                                                                                 | Tắt registry hoặc giải sai khi ID tái sử dụng                         | Registry bất biến theo toolchain. Thử đổi một .fcc trong khi exe và JSON giữ nguyên, rồi đổi JSON riêng                   |
| [graphpair.go](../../internal/wrapper/graphpair.go), [graphpair_transform.go](../../internal/wrapper/graphpair_transform.go), [replication.go](../../internal/wrapper/replication.go), [graphonly.go](../../internal/wrapper/graphonly.go) dùng substring hoặc bytes.Contains | Các đường scan, transform và validate có thể hiểu cùng call khác nhau | Dùng chung mô tả vai trò operand. Không bỏ qua validation chỉ vì thiếu chuỗi. Thử API trùng tên và số thường trùng PropID |
| Ngưỡng 100000 ở nhiều vai trò trong [mergeiso_scan.go](../../internal/wrapper/mergeiso_scan.go), [mergeiso_seed.go](../../internal/wrapper/mergeiso_seed.go), [partialprops.go](../../internal/wrapper/partialprops.go) và gen                                                | Nhầm builtin, editor, custom hoặc sentinel                            | Kiểm kê từng mục đích trước khi thay. Thử seed dưới sàn, bằng biên, trên biên, ID âm, partial trên component builtin      |
| [compwire/wire.go](../../internal/compwire/wire.go), [message.go](../../internal/wrapper/message.go), [schemas.go](../../internal/wrapper/schemas.go)                                                                                                                                                                                    | Field đổi nghĩa vẫn có thể decode thành công                          | Phiên bản schema và kiểm tra ngữ nghĩa bằng probe phân biệt field cùng wire type. Giữ gate unknown-field                  |
| [graphpair_interface.go](../../internal/wrapper/graphpair_interface.go) dùng normMemberID, pairSubs ghép nhóm cùng tên theo index                                                                                                                                             | Dịch dòng, reorder hoặc overload sinh ghép sai                        | Ưu tiên declaration và ngữ cảnh đã resolve. Tọa độ chỉ phục vụ chẩn đoán. Ca lặp không phân biệt được phải từ chối        |
| [symbolparts.go](../../internal/wrapper/symbolparts.go), token đăng ký, Res, ERes*, EResUI                                                                                                                                                                                    | Token cũ hoặc bỏ sót thay đổi skeleton                                | Adapter editor parse symbol theo schema. Fixture đổi token, đổi skeleton và thêm section chưa biết                        |
| [fakefc](../../cmd/fakefc/emit.go) tự cấp logic ID                                                                                                                                                                                                                            | Test xanh khi compiler thật đã đổi                                    | Chia sẻ định nghĩa schema cho fixture, giữ fixture sai có chủ ý và oracle độc lập từ compiler thật                        |

Giữ discover theo argv thật, kiểm tra compiler hash, các gate từ chối dữ liệu lạ, canonical theo tên và kiểm tra replication. Tách trách nhiệm theo dependency trước khi đổi thư mục. Không cần viết lại wrapper hoặc tạo package riêng cho từng quy tắc.

**Khoảng trống trong đề xuất harvest** · [internal/gen/builtin.go](../../internal/gen/builtin.go) hiện tìm và đọc BuiltinSymbol.json, có MaxBuiltinID riêng. Không thể giả định công cụ này đã parse được 47 .fcc hay mô phỏng allocator. Phải thiết kế bước đọc declaration hoặc lấy dữ liệu từ output probe. Không tự cấp số theo thứ tự đọc nếu chưa chứng minh tương đương.

## 4. Hợp đồng dữ liệu và tương thích

### 4.1. Bốn định danh tách biệt

| Định danh             | Thành phần tối thiểu                                                                                                                          | Khi thay đổi                                          |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| Toolchain             | Hash exe thực thi, version nếu đọc được, danh sách đường dẫn tương đối .fcc theo thứ tự nạp và hash nội dung từng file, phiên bản quy tắc nạp | Vô hiệu quyền transform cũ, kiểm tra profile mới      |
| Compatibility profile | Toolchain, hash JSON hoặc trạng thái thiếu, schema wire, adapter symbol/editor, phiên bản extractor, probe suite và kết quả theo capability   | Chỉ bật tính năng đã qua kiểm tra đúng tổ hợp         |
| Input key             | Project root khi ảnh hưởng kết quả, argv có nghĩa, mode, dependency, source, settings, symbol thực dùng và profile                            | Phân loại HIT chính xác, ứng viên rebind hoặc compile |
| Generation            | ID riêng của lần tạo output, parent nếu merge, profile, seed thô và hiệu lực, skeleton name→ID, volatile binding, manifest, indexes, seal     | Không trộn ID từ hai lần chạy dù input key giống nhau |

Fingerprint cần serialization có phân ranh giới, thứ tự xác định và version. Không sắp xếp lại argv hoặc danh sách mà thứ tự có nghĩa. So đầu vào trước và sau khi build. Nếu symbol hoặc thư viện bị thay giữa chừng thì bỏ candidate. Không dùng JSON của VS Code thay cho Studio chỉ vì đường dẫn có sẵn.

Snapshot tham chiếu bản registry bất biến bằng digest, kèm bản extract hoặc blob tự đủ để đọc lại. Kiểm tra digest khi mở. Registry lịch sử chỉ giải mã generation lịch sử. Registry hiện tại xác định khả năng tạo output mới. Thiếu nguồn, thiếu registry hoặc không chứng minh được tương thích thì không tự phục hồi bằng số ID cũ.

### 4.2. Quy trình khi Studio cập nhật

1. Nhận diện đúng exe đằng sau wrapper và thư viện đi kèm. Ghi khác biệt exe, .fcc, JSON và editor riêng. Không suy diễn hai biến thể compiler giống nhau từ tên.
2. Nếu profile chưa được xác nhận, chuyển ngay sang passthrough. Không chạy probe nhiều lần trong đường Run của người dùng. Dùng tooling kiểm tra riêng trong workspace tạm, không ghi project hay cache thật.
3. Thu thập declaration gồm owner, overload, kiểu tham số có thứ tự, generic, kiểu trả về và sentinel đã định nghĩa. Đối chiếu JSON nếu có. Phân loại mục thiếu, trùng, đổi tên, đổi số và xung đột.
4. Compile các fixture có giá trị phân biệt. Thay đúng một operand mỗi lần, đối chiếu manifest, graph, owner và field path. Thử variable, literal, nested call và số nguyên trùng ID. Với API không gọi được, ghi rõ chưa hỗ trợ.
5. Kiểm tra schema bằng invariants ngữ nghĩa và negative tests. Decode rồi encode lại đúng bytes chưa chứng minh field có đúng nghĩa. G0 đã trích được descriptor từ gzip trong binary Go hiện tại. Vẫn cần kiểm tra ngữ nghĩa khi compiler đổi. Không coi đây là điều kiện triển khai.
6. Ghi profile và báo cáo khả năng hỗ trợ theo từng đường chạy. Muốn tái dùng schema giữa hai SHA phải có kết quả probe tương ứng. Giao thức mới hoặc không rõ nghĩa cần review adapter trước khi mở transform.
7. Chạy replay thật, Studio smoke và Publish guard trước khi phát hành. Có thể thu hồi profile lỗi độc lập, vô hiệu snapshot phụ thuộc và trở lại passthrough. Không sửa registry cũ tại chỗ.

| Trạng thái                                                           | Hành vi tối đa được phép                                                                                       |
| -------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| Compiler/schema chưa biết hoặc probe lõi thất bại                    | Passthrough hoàn toàn                                                                                          |
| Schema hiểu được, đã kiểm chứng exact restore, chưa chứng minh remap | Chỉ HIT cùng input và binding đã kiểm tra. Thay đổi đi full                                                    |
| Graph-only đã chứng minh seal và restore                             | Cho phép đường restore đó. Không kế thừa quyền merge từ project có assembly                                    |
| Merge đã xác nhận cho tập role cụ thể                                | Chỉ transform khi toàn bộ tham chiếu liên quan nằm trong tập đã hỗ trợ                                         |
| Publish                                                              | Giữ route release đã kiểm chứng, tách cache và quyền khỏi Preview. Không áp dụng thử nghiệm khi chưa có parity |

Không có probe hữu hạn nào đảm bảo phát hiện mọi thay đổi ngữ nghĩa. Runtime vẫn phải phát hiện tham chiếu chưa biết, từ chối candidate và ghi lý do.

## 5. Remap theo bằng chứng

### 5.1. Identity và role

Mỗi tham chiếu được đọc trong ngữ cảnh **generation + namespace + đường dẫn field + owner**. Numeric ID được tra trong ngữ cảnh đó. Không dùng một map số chung cho mọi loại.

| Loại              | Khóa ngữ nghĩa                                                                                            |
| ----------------- | --------------------------------------------------------------------------------------------------------- |
| Type, enum        | Namespace, declaration đầy đủ, generic arguments, member nếu có                                           |
| Property, partial | Owner component, declaration, tên và kiểu đã resolve. Phân biệt owner khai báo với entity đang tham chiếu |
| Event, function   | Owner, tên, loại call, chữ ký có thứ tự, return và overload                                               |
| Builtin           | Declaration đã xác minh, call shape và vai trò từng operand                                               |
| Parameter         | Declaration cha, vai trò, ordinal theo hợp đồng chữ ký và kiểu. Arg0 là dữ liệu mẫu                       |
| Resource          | Danh tính asset và binding của symbol đích được lưu riêng                                                 |

Registry mô tả từng role bằng API đã resolve, vị trí operand, đường dẫn wire, namespace đích, cách xác định owner, điều kiện áp dụng và nguồn bằng chứng. Scan, remap và validate dùng chung mô tả. Oracle test có fixture kỳ vọng độc lập để bắt lỗi chung của registry.

**Quy tắc seed** · Tra membership theo đúng namespace trong builtin registry và symbol đã stage. Kiểm tra declaration project, sentinel theo field và biên seed hiệu lực từ profile. ID dưới seed là manh mối nguồn cấp, chưa chứng minh hai generation cùng ý nghĩa. Không thay toàn bộ 100000 bằng một phép so sánh UIDSeed. Mâu thuẫn, thiếu seed cần thiết hoặc ID ngoài domain dẫn tới từ chối remap.

### 5.2. Thuật toán

1. Đóng băng input, lập index declaration cho baseline và output cô lập. Xác định generation đích. Với merge, graph giữ lại phải tiếp tục trỏ đến binding hợp lệ.
2. Gieo mapping từ declaration có nguồn độc lập. Resolve type rồi signature. Không cho một cặp tự làm bằng chứng cho chính nó.
3. Chỉ ghép subtree có caller, owner, role và cấu trúc canonical tương thích đã chứng minh. Lấy phần con không đổi làm bằng chứng khi thân hàm đã sửa. Call mới cần registry hoặc declaration riêng. Không ép toàn bộ graph mới giống graph cũ.
4. Duyệt đến khi không thêm được bằng chứng. Lưu cả cặp identity và non-identity cùng vị trí nguồn. Trong cùng namespace và phạm vi, x→x cộng x→y là conflict. Hai nguồn khác nhau về một đích cũng cần bằng chứng alias từ schema. Không chọn cặp đầu hoặc cuối.
5. Ghép nhóm trùng tên theo ngữ cảnh duy nhất. Index giữ ý nghĩa của tham số và thứ tự thực thi, không chứng minh hai node ở cùng vị trí là cùng declaration. Không dùng sort làm mất thứ tự lệnh.
6. Lập kế hoạch bất biến trước khi ghi. Nếu thiếu mapping bắt buộc, không sửa một phần graph. Mở rộng closure nếu đã chứng minh đủ và có lợi, nếu không đi full một lần.
7. Transform vào staging, đọc lại output và kiểm tra toàn bộ candidate gồm cả graph tái sử dụng. Công bố manifest và output nhất quán sau khi các gate đạt. Nếu thất bại, không serve baseline cũ cho source mới.

### 5.3. Global validator

- Kiểm tra mọi tham chiếu type, enum, event, signature, parameter, return, component, property và resource đã resolve đúng role. Phân biệt void, absent field và sentinel.
- Với replication, phải khớp owner, declaration và kiểu. Ca ZombieStateComp._Owner phải thất bại nếu ID tồn tại nhưng thuộc component khác.
- Kiểm tra manifest ↔ graph, symbol ↔ resource, editorGen ↔ compiled và dependency giữ lại. Không để graph cũ trỏ sang declaration đã bị xóa hoặc đổi kiểu.
- Phân biệt kiểm tra online với oracle offline. Online kiểm tra invariant và tính bảo toàn của transform trên output cô lập. Full compile đối chứng nằm trong replay, không chạy thêm full sau mỗi lần Run.
- Nếu lỗi input hoặc compiler thật báo lỗi source, trả đúng lỗi cho Studio. Không chạy lại vô hạn. Không ghi snapshot từ output thiếu, lỗi hoặc chưa xác thực.

## 6. Planner và quan sát vận hành

Quyết định theo thứ tự sau trước khi spawn compiler cô lập.

| Điều kiện                                                      | Quyết định                                                                              |
| -------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| Toolchain không xác nhận hoặc mode bị loại                     | Passthrough                                                                             |
| Input, binding, profile và seal khớp                           | Exact HIT                                                                               |
| Chỉ binding volatile đổi và adapter chứng minh rebind đầy đủ   | Rebind vào staging rồi validate                                                         |
| Chỉnh body, interface ổn định, baseline hợp lệ, closure hỗ trợ | Incremental                                                                             |
| Thay interface, rename, retype                                 | Tính reverse dependency closure. Chỉ incremental nếu bao phủ mọi consumer và mapping đủ |
| Symbol đang ghi, thiếu baseline hoặc không đủ bằng chứng       | Full theo route hợp lệ. Không lưu baseline nếu symbol không đáng tin                    |
| Validation sau transform thất bại                              | Hủy staging, ghi late fallback, chỉ full một lần nếu cần                                |

Phân biệt **cold thật**, **full do planner**, **full không lưu**, **late fallback**, **HIT**, **rebind** và **merge thành công**. Log đề xuất gồm build/session ID, spawn role, profile digest, generation nguồn/đích, số graph đổi và closure, reason code, field path khi conflict, thời gian từng phase và số lần gọi compiler thật. Không ghi nội dung source vào log mặc định.

Ví dụ reason code đề xuất gồm unknown_profile, schema_mismatch, symbol_incomplete, ambiguous_identity, owner_mismatch, cache_integrity và input_changed_during_build. Mỗi lý do phải kiểm tra được bằng fixture. Phân biệt hai spawn từ editor với một spawn thực hiện iso rồi fallback.

## 7. Replay corpus và điều kiện phát hành

### 7.1. Một harness dùng chung

Mỗi case mô tả fixture hoặc revision, digest input trước và sau, edit-script, mode, profile, route kỳ vọng, lỗi kỳ vọng nếu có và invariant cần kiểm tra. Không phụ thuộc cache cá nhân hoặc đường dẫn máy người viết. Dùng bản sao project tạm, cùng flags và cùng symbol khi so sánh. Lưu seed, log route, manifest diff và bản giải nghĩa mismatch để tái hiện.

1. Full A và Full B từ cùng input ở hai process độc lập. Nếu canonical khác nhau, dừng kết luận parity và điều tra comparator.
2. Chỉnh bản sao bằng edit-script. Xác nhận fingerprint giống nhau cho nhánh incremental và full đối chứng. Chạy incremental từ A và full C sạch trên input mới.
3. So toàn bộ graph và manifest theo tên đã resolve. Chỉ chuẩn hóa trường đã chứng minh vô thứ tự hoặc không ảnh hưởng ngữ nghĩa. Giữ thứ tự lệnh, tham số, giá trị, multiplicity và owner. Không loại bỏ unknown field để làm đẹp diff.
4. Kiểm tra global validator, chạy lại HIT, rồi chuỗi nhiều edit liên tiếp và revert để phát hiện drift tích lũy. Khi có thể, thử baseline B để lộ phụ thuộc numeric ID.
5. Làm sai từng trường có chủ ý và buộc oracle báo lỗi. Đường yêu cầu merge mà rơi về full phải tính là trượt mục tiêu incremental dù output đúng.

| Nhóm                 | Ca bắt buộc                                                                                                              | Kết quả cần chứng minh                                                                                      |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| PVZ                  | Comment, slotIndex+1, PlayerTeleport thêm LogInfo, đổi cooldown 3000→5000 riêng và kết hợp, duplicate block, Connect     | Ca đã khai báo hỗ trợ phải thật sự merge và khớp full                                                       |
| DigAPet              | Không có .fcc project, graph-only, save → build → start, symbol chưa hoàn chỉnh, sửa rồi hoàn tác                        | Đo cold lặp, seal, restore, không trộn ID. Nếu merge chưa hỗ trợ phải báo rõ full, không tính là pass merge |
| Fixture declaration  | Partial Collider.Arg0, Arg1, tên tùy ý, overload, rename, retype, owner trùng tên, đổi dependency xuyên file             | Resolve được hoặc từ chối đúng lý do trước khi serve                                                        |
| Fixture cấu trúc     | Chèn, đảo hai subcaller cùng tên, list/map đổi vị trí, conflict identity, số nguyên trùng ID                             | Không ghép nhầm, không remap literal                                                                        |
| Toolchain            | Đổi .fcc, thiếu JSON, JSON lệch, đổi seed, API mới, field mới, tráo field cùng wire type, đổi member format              | Phát hiện profile stale và giới hạn capability                                                              |
| Negative             | PropID tồn tại sai owner, event sai, đảo tham số, bỏ graph, token cũ, digest hỏng                                        | Validator và comparator phát hiện đúng lỗi, baseline còn nguyên                                             |
| Cache và concurrency | Collision prefix, path dài, migration gián đoạn, hai writer, reader trong khi prune, crash trước commit                  | Không serve nhầm, không xóa generation đang dùng                                                            |
| Studio và Publish    | PVZ chạy gameplay có zombie, DigAPet mở project và Run, package Release có texture, material, animation, prefab và scene | Không spam replication, kiểm tra nội dung package và hình ảnh runtime                                       |
| Stress               | Project tổng hợp 100–500+ graph với closure nhỏ và lớn                                                                   | Đo thời gian, bộ nhớ, IO và mức fallback theo kích thước                                                    |

**Mốc thử nghiệm trước thiết kế** · Replay PlayerTeleport dựng lại từng cho graph canonical khớp bản full lưu trước đó, 8 graph và khoảng 0,6 giây compiler time. Hash source sau sửa chưa trùng bản lịch sử. Phải chạy full mới trên chính source tái dựng. Không lấy kết quả đó làm pass parity. Lượt test wrapper trước khi dừng ghi nhận TestRunServeMergeEligibilityBadPrev tìm contracts-normalized.json theo layout hash dài. Cần xác nhận sidecar thực sự tồn tại qua lookup mới trước khi thay assertion. Chưa có kết quả verify RC.4 hoàn chỉnh.

### 7.2. Gate phát hành

- Không có mismatch ngữ nghĩa chưa giải thích, không candidate sai được serve, tất cả negative case bị chặn. Báo số case pass, fail, skip và route thực tế theo project, profile và mode.
- Test compiler thật là bắt buộc cho compatibility. fakefc phục vụ fault injection, lỗi IO, timeout và concurrency. Không lấy cùng một bảng làm cả dữ liệu đầu vào lẫn oracle duy nhất.
- Chạy test Go, harness ASAR liên quan, build và verify release, dry-run installer, migration và rollback. Sau đó mới tới Studio smoke và Publish thủ công trên bản được phép deploy. Phân biệt kiểm tra offline với máy client thật.
- Chỉ tuyên bố hỗ trợ incremental trên cả hai project khi cả hai có ca merge thật đối chiếu full. Nếu DigAPet chỉ đạt restore, giới hạn tuyên bố ở restore.

## 8. C4–C7 và chi phí compile

### C4 · Đường dẫn ngắn

Giữ full digest trong meta. Prefix 20 hex là đề xuất, bản thử hiện tại dùng 24. Lookup phải tìm đúng full key trong mọi slot trước khi cấp slot trống, kể cả khi slot đầu đã bị prune. Tách input key và generation ID để nhiều generation cùng input không ghi đè nhau. Staging dùng tên ngắn ngẫu nhiên trên volume đích. Giữ nguyên tên GID stock khi materialize. Đo cả đường dẫn dài nhất của staging và output. Rút ngắn store không giải quyết được mọi đường dẫn đích của editor.

### C5–C6 · Chọn backend bằng số đo

So sánh directory hiện tại, [archive thử nghiệm](../../internal/wrapper/compact.go) không nén và CAS. Cùng hợp đồng lookup, materialize, verify, commit, prune. Với CAS, manifest lưu GID → digest và bản symbol đúng generation. Dữ liệu bất biến, kiểm digest, từ chối traversal, trùng tên và sai binding.

Trong phép đo A, 75/307 graph cùng GID giữ nguyên bytes giữa hai full. Đây là số graph có thể tái dùng trực tiếp theo cùng GID ở mẫu đó, **không phải** tỷ lệ tiết kiệm dung lượng, giới hạn dedup toàn store hay dự báo cho incremental. Đo full→full, full→merge, merge→merge, HIT→materialize theo số byte, số file, CPU, thời gian, peak disk và độ dài path.

Mặc định copy an toàn. Chỉ thử hardlink nếu cùng volume và đã chứng minh mọi consumer không ghi in-place vào blob. Migration lazy đọc layout cũ qua adapter, xác thực đầy đủ, ghi staging, mở lại so seal và chỉ sau đó công bố. Nếu thiếu bằng chứng về profile lịch sử thì rebuild. Không gắn profile hiện tại cho snapshot cũ theo phỏng đoán. Giữ đường rollback tới khi hết thời hạn lưu. Ưu tiên thử mark-and-sweep từ manifest sống với khóa hoặc lease bảo vệ reader, writer và staging. Chưa chọn persistent refcount.

### C7, M1, M2 · Giảm công việc lặp

- Fingerprint index chỉ bỏ hash lại nếu có bằng chứng invalidation đáng tin. Size + mtime không đủ. Thử sửa cùng size, giữ mtime, rename, delete, mất sự kiện watcher và restart. Khi không chắc, đọc lại nội dung.
- Ghép spawn đang chạy chỉ khi input, mode, output, symbol và hợp đồng side effect tương thích. Đo riêng save, build-game và start-clients. Với symbol chưa sẵn sàng, chỉ thử M1 symbol-free trong sandbox sau khi chứng minh consumer không cần binding bị thiếu.
- Dự báo chi phí từ closure, số lần parse trùng, startup, IO, merge và validation. Mốc PVZ khoảng 9 giây với hai worker so với khoảng 3 giây tuần tự trong trao đổi trước cần tái đo. Giữ tuần tự làm đối chứng. Không tăng worker mặc định.
- Cold thật cần tách thời gian compiler gốc khỏi scan, hash, staging và store. CAS không loại bỏ ba phase của compiler.

## 9. F3–F4, R4.4–R4.5 và Publish

Đo cả **EditorGen → Compile → Assets/Atlas → Scene** theo cùng build ID. Ghi Resource Export như span con đúng vị trí trace. Không cộng hai span chồng nhau. Theo E, merge/combine nằm trong rootMs, mesh wait nằm trong packMs và thời gian các platform texture có thể trùng nhau.

| Hạng mục           | Cách kiểm chứng                                                                                                                                          | Chỉ tối ưu khi                                                                                                                                  |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| F3 Resource Export | Trace collection, traversal, prefab, texture, atlas, serialization, IPC, long task và thời gian chờ IO                                                   | Biết đoạn đồng bộ nào chặn renderer. Thử batching hoặc nhường luồng theo ngân sách ở Preview, giữ thứ tự lắp ráp. Không delay cố định từng leaf |
| F4 Alt+Tab         | So foreground, mất focus, minimized và bị che. Ghi compiler start/exit, CPU process, disk, event-loop lag, timer drift, IPC và thời điểm UI nhận kết quả | Phân biệt compiler còn chạy, renderer chưa nhận kết quả hoặc phase kế tiếp đang chờ. Không kết luận do disk khi chưa đo                         |
| R4.4 texture       | Key theo hash nội dung, import settings, platform, encoder và version. Test giữ mtime khi đổi bytes                                                      | Phân biệt chi phí hash với chi phí encode tránh được                                                                                            |
| R4.5 binding       | Tách artifact texture khỏi resource identity, token và generation. Đổi ERes riêng rồi đổi asset thật                                                     | Rebind đầy đủ và package giữ nguyên tham chiếu. Đánh giá PVR theo destination và file tạm dùng chung trước khi mở concurrency                   |

**Giao thức benchmark đề xuất** · Cố định máy, revision, scene, flags, version và workload nền. So RC.3 với từng thay đổi cô lập, đảo thứ tự hai bản. Tách cold sạch, warm không sửa, sửa body, đổi interface và thay sprite. Ghi ít nhất ba lượt smoke mỗi ca. Muốn báo p95 cần mẫu lớn hơn, đề xuất từ 30 lượt mỗi nhóm và công bố số mẫu, median, p95, min/max, route, CPU và IO. Chốt ngưỡng hồi quy trước khi chạy. Không đánh đồng renderer mượt hơn với build nhanh hơn.

**Publish** · Cách ly namespace cache và quyền route. So package stock với candidate từ cùng source và target, kiểm dependency đóng, material/texture trên sàn, seed, shop, animation prefab cây và scene trong game. Không bật lại WarmHeavyUIs. Stutter tạo UI trên J7 là workload runtime riêng, không suy từ trace renderer.

## 10. Lộ trình triển khai sau review

| Thứ tự                                 | Phạm vi                                                                           | Phụ thuộc                 | Effort / rủi ro | Điều kiện ra khỏi bước                                                                  |
| -------------------------------------- | --------------------------------------------------------------------------------- | ------------------------- | --------------- | --------------------------------------------------------------------------------------- |
| 1 · G0 + G5                            | Đóng băng bằng chứng, harness full/full, negative tests, baseline RC.3            | A–E                       | Lớn / cao       | Oracle bắt lỗi cố ý và giải thích nondeterminism                                        |
| 2 · G1 + G2                            | Profile, reader .fcc, đối chiếu JSON, schema probe, role registry, adapter editor | 1                         | Lớn / cao       | Compiler lạ passthrough, registry sai bị phát hiện                                      |
| 3 · G3 + G4                            | Evidence, remap plan, validator toàn generation                                   | 1–2                       | Lớn / cao       | Chạy shadow trong fixture, không publish candidate, so full rồi mới bật từng capability |
| 4 · G6                                 | Planner, telemetry, lý do fallback                                                | 2–3                       | Vừa / vừa       | Phân biệt đúng cold, lặp spawn và late fallback                                         |
| Song song độc lập · C4, F3             | Short path và đo renderer                                                         | Baseline bước 1           | Vừa / vừa       | Pass collision, path, migration và có trace phase                                       |
| Sau RC.4 · C5–C7, M1–M2, F4, R4.4–R4.5 | Storage, fingerprint, dedupe và editor                                            | Số đo và gate correctness | Lớn / cao       | Lợi ích đo được, không mất parity hoặc Publish                                          |
| Ổn định                                | Rollback, stress, benchmark worker, phát hành                                     | Tất cả gate liên quan     | Vừa / cao       | Báo cáo theo project, mode và profile                                                   |

**Đối chiếu roadmap cũ** · R1.12a → G1/G2. R1.12b → G2/G3/G4. R1.12c → G5. C4 tách riêng khỏi lựa chọn CAS. C5/C6 giữ mục tiêu lưu trữ và migration. F3 ưu tiên đo trước can thiệp. R5 tiếp tục kiểm tra emission order ở CompileFCGFileInfo2GraphData, GenManifestFile và hành vi temp-file của PVRTexToolCLI.

## 11. Quyết định cần review và bàn giao

| Chủ đề                | Đề xuất                                                                                          | Lý do                                                                            |
| --------------------- | ------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------- |
| Giữ phần RC.4 đang dở | Giữ mẫu PlayerTeleport, thử nghiệm archive và guard hash làm đối chứng                           | Chưa đủ bằng chứng để xem đây là implementation đích                             |
| Cập nhật compiler     | Profile theo dữ liệu, schema adapter có version, probe tách khỏi Run                             | Có thể cập nhật bảng khi giao thức không đổi. Đổi nghĩa thật vẫn cần sửa adapter |
| Độ bao phủ API        | Tự thu thập declaration, chỉ mở role đã xác nhận                                                 | Không suy diễn semantics từ 900 tên API                                          |
| Tách package          | Giữ wrapper điều phối, tách reader/profile, resolver, validator và store theo dependency đã test | Tránh đổi layout hàng loạt trong cùng thay đổi semantics                         |
| Cache và scheduler    | Chưa chọn CAS, hardlink, worker hay thời lượng yield mặc định                                    | Cần số đo trên workload thật                                                     |
| Bản phát hành         | RC.4 ưu tiên tính đúng, C4 và trace F3. Các mốc sau là dự kiến                                   | Dễ bisect lỗi, thu hồi từng capability và giữ Publish độc lập                    |

**Điều kiện bắt đầu triển khai** · Ghi lại baseline không chỉnh sửa, xây corpus ở bước 1, xác minh các role dispatch còn thiếu và thử sai owner có chủ ý. Chưa thay production trước khi oracle phân biệt được bản đúng với bản sai.
