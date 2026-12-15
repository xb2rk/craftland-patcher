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

## Bổ sung cùng ngày — volatile remap, sigtype identity, planner quan sát

Phát hiện từ log Studio thật (PVZ ui-sync-qa, 2026-12-15): lượt sửa
`Server_PlayerTeleport.fcg` qua thân graph nhưng fallback
`fallback-manifest-items-changed`. Đối chiếu hai snapshot cho thấy editor
đã regenerate symbol giữa baseline và lượt sửa: `EResKeyPrefab`
369742 → 694094 (cùng UIDSeed), và 218/292 entry manifest đổi binding số.

- Manifest remap nay khớp resource-key theo **tên enum duy nhất**
  (`remapResourceKeyID`) thay vì cùng số ID; kèm unit test bốn trường hợp.
- Candidate merge nay remap toàn bộ ID volatile EResKey theo tên trong
  mọi blob giữ nguyên + manifest (`volatile.go`), neo theo generation
  symbol sống như Res ID đã làm; validator chấp nhận đúng tập ID mới
  đó (`volatileNew`). Ca corpus `teleport-symbol-regen` (đổi 69 ID
  volatile giữa baseline và edit, compile lại bằng compiler thật) PASS
  với 0 dòng lệch canonical trên 282 graph.
- REA chốt cơ chế sigtype: `FuncCaller.Type` ở lời gọi không bao giờ là
  ID cấp phát theo generation (builtin = API ID theo tên từ
  BuiltinSymbol.json; project = hằng số caller-kind 55/56/1012–1015),
  còn func-point type khai báo được định danh bằng tên `define`.
  Remap plan cấm pair non-identity ở ngữ cảnh lời gọi và đối chiếu tên
  func-point ở ngữ cảnh khai báo; validator resolve signature space
  theo đúng các rule này (kể cả enum alias và type vô danh vùng custom).
- `pairSubs` và rule fallback ghép theo canonical subtree trước (khi có
  cả hai index); strict mode báo `subcaller canonical mismatch` để kích
  hoạt evidence re-walk, evidence mode mới ghép phần dư theo thứ tự.
- G6 planner ra mắt ở chế độ quan sát: `classifyPreflight` dự đoán
  route (exact-hit/rebind-hit/merge/full) và các late-failure thuộc nhóm
  CERTAIN (registration-length, enum index phía prev, thiếu blob phía
  prev), ghi `plannerRoute/plannerReason/plannerLate` lên shadow-v2.
  Hành vi serve không đổi; việc dùng dự đoán để bỏ qua spawn chỉ được
  tính sau một đợt soak đối chiếu dự đoán/thực tế trên log thật.
- Dọn dẹp: trích `internal/compwire` dùng chung cho wrapper và fakefc
  (bỏ bản sao tay của Schemas), xoá các helper chỉ còn test dùng và 28
  hằng số field không còn ai dùng; benchmark store kết luận giữ
  compact-zip làm backend chính (CAS dedup chỉ 10,4% trên cặp
  full→full đo được, hardlink chỉ đáng giá kèm directory/CAS).

Kiểm chứng đợt này: unit suite wrapper PASS; corpus PVZ đủ ba ca merge
(inventory, teleport, teleport-symbol-regen) PASS với compiler thật;
`crafttool verify` ALL PASS. Smoke Studio gameplay và kiểm tra package
Publish vẫn chưa thực hiện trong đợt này.

## Bổ sung — gỡ legacy no-generation fallback và planner suppression

- Khi chưa pin generation context, `scalarNames/currentRoles` trả bản đồ
  rỗng, `reserved/stableOperand` trả false, `protectedID` trả true:
  caller chưa pin không còn nhận được bằng chứng danh tính từ bảng
  baked-in của profile cũ. Production luôn pin qua `runProfiled` (hoặc
  passthrough) nên hành vi thực tế không đổi; các test từng dựa vào
  fallback nay pin context tường minh (`pinLegacyProfile` trong
  staging_test.go, kèm TypeAliases như harvest thật).
- Planner (G6) nay có thể bỏ qua isolated spawn khi env
  `FCC_PLANNER_SUPPRESS=1` và dự đoán thuộc nhóm CERTAIN
  (registration-length, enum index phía prev, thiếu blob phía prev),
  với detail changed/added giống hệt đường merge-failure thật. Mặc định
  tắt: binary đã cài trước planner chưa phát sinh dòng `plannerLate`
  nào trong log thật, nên việc bật mặc định chờ dữ liệu soak từ bản mới.
- Store: benchmark trên hai snapshot thật (292 blob, ~20MB) cho thấy
  compact-zip thắng về verify (sha toàn file ~25ms) và ngang bằng về
  dung lượng; CAS dedup chỉ 10,4% giữa hai full snapshot và 0% trong một
  snapshot nên không đầu tư CAS ở RC4. Hardlink materialize nhanh gấp
  ~5 lần nhưng chỉ đi kèm directory/CAS cùng volume và kỷ luật
  break-before-write — tiếp tục mặc định copy an toàn.

## Sửa sau review c484c35

- Manifest merge tra EResKey theo tên duy nhất và giữ ID của snapshot đích.
  Bỏ lượt đổi ID số lần thứ hai sang generation mới của editor. Đường serve
  và store dùng cùng bản EditorGen dựng trong staging. Nếu đổi registration
  suffix, kiểm lại candidate với symbol sau khi đổi trước khi serve.
- Snapshot merge từ schema metadata v3 trở xuống bị loại khỏi HIT và lookup
  baseline. Snapshot full có đủ chứng cứ từ v3 tiếp tục dùng được. Bản mới
  ghi metadata v4. G4 resolve EventItems qua event declarations và registry,
  tách khỏi namespace enum/resource.
- Ca PlayerTeleport đổi symbol đi qua runCanonical, kiểm tra output serve,
  snapshot, rebind HIT và parity full compile từ cùng source. Oracle resolve
  resource key trong manifest từ đúng symbol của mỗi output.
- ASAR dry-run mặc định dùng staging production gồm loader và các trial đã
  promote. Custom specs directory giữ đường chọn spec riêng.

### Cơ chế chốt của đợt sửa

- **Bất biến pair output/symbol.** Merge output giữ nguyên namespace ID
  của snapshot gốc. `stageMergeSymbol` sao chép EditorGen của snapshot
  cũ, chỉ rebind hậu tố đăng ký, validate toàn bộ binding của candidate
  theo đúng symbol đã pair, rồi dùng cùng một thư mục staging đó cho cả
  restore lên Studio, `RegHash`/`GenerationToken` và store snapshot.
  Không đường nào đọc editorGen sống sau bước staging, nên không thể
  sinh cặp lệch generation với checksum nội bộ vẫn hợp lệ.
- **Loại snapshot merge cũ bằng Meta v4.** Snapshot merge ghi trước khi
  có pairing có thể lưu output theo ID cũ cạnh symbol của generation
  mới. `staleMergeBinding` (Meta < v4 và có `Generation.Parent`) loại
  các snapshot này khỏi lookup baseline lẫn HIT; chi phí là một lần full
  compile để tạo baseline mới cho mỗi project bị ảnh hưởng. Snapshot
  full từ v3 trở xuống không đổi vì output/symbol vốn được ghi cùng lúc.
- **G4 theo namespace riêng từng vai trò.** Manifest dependency được
  resolve nghiêm ngặt trong namespace của vai trò: EventItems chỉ qua
  event declarations/registry, enum resource (EResKey*) chỉ qua enum
  hoặc resource-key tables của symbol. Đối khớp khai báo ở các space
  vartype/rtype/defparam dùng thêm bảng khóa resource từ symbol
  (`resourceTypes`) khi TypeMap không có ID. Không còn đường chấp nhận
  ID theo tập volatile suy từ phép đổi số, cũng không còn lượt đổi ID
  prev→live lần thứ hai.

Các commit trước đợt sửa đã tách codec wire, parser declaration và lưu trữ
ZIP sang package riêng, truyền context rõ hơn và nhận sibling compiler có
SHA trong tên. Phạm vi đợt này giữ nguyên backend ZIP và cấu trúc wrapper.
Các mục còn chờ bằng chứng gồm invalidation fingerprint khi giữ size và mtime,
soak thực tế của planner, verify toàn tuyến trên stock đổi hash chunk và kiểm
tra package Publish cùng gameplay trên Studio.

| Mục đối chiếu | Kết quả của đợt sửa |
| --- | --- |
| Serve và HIT | E2E đổi EResKeyPrefab từ 369742 sang 815838 rồi chạy merge, lưu snapshot và rebind HIT. Output 282 graph khớp full compile. Bản HIT chỉ thay hậu tố đăng ký của phiên. |
| G4 | Kiểm thử âm từ chối enum resource trong EventItems và vẫn chấp nhận nó ở ComponentItems hoặc EnumItems. |
| DigAPet | Full/full và edit comment khớp trên 245 graph, vẫn đi graph-only và phục hồi đúng byte. Hai test graph-only riêng đã pin compiler thật. |
| Replication PVZ | Full mới kiểm chứng 170 graph và từ chối mẫu PropID sai. Khi đọc output Studio có sẵn, validator cũng đã từ chối một custom property không có binding. |
| ASAR | Dry-run mặc định gom specs production và không ghi output. B1/B7 đã xuất hiện trong builder ở commit 0e92ad2. ASAR release giữ nguyên SHA. |

## Đợt 2 — hợp đồng VerifiedPair và ranh giới store/wire

Nguồn hợp đồng: mục 1.2 và mục 4 của [kế hoạch refactor codebase](../architecture/CODEBASE-REFACTOR-PLAN.md). Đợt này giữ nguyên thuật toán merge/remap; chỉ siết đường dữ liệu đi vào publish và ranh giới package. Bước 1, 4 và 5 dưới đây đã vào code (commit `5c6d4c9`, `180d8bd`, `0aab99f`); bước 2 (VerifiedPair) đã có `verifiedPair`/`publishVerifiedPair` trong working tree tại thời điểm ghi mục này — xem mục VerifiedPair bên dưới để biết phạm vi đã nối và phần còn thuộc caller.

- **Bước 1 — `regRemapIDs` có kiểu.** Cặp registration-suffix remap nay đi bằng `regRemapIDs{Old, New}` ([merge_publish.go](../../internal/wrapper/merge_publish.go)) thay vì đọc lại từ map `detail` ghi log. `stageMergeSymbol(cacheRoot, previous, compiled, ids regRemapIDs)` chỉ tạo bản sao có remap khi cả hai ID khác rỗng và khác nhau, rồi validate binding của candidate theo symbol đã pair. Cặp được tính ở merge engine (`mergeFromIso` trong [mergeiso.go](../../internal/wrapper/mergeiso.go); các shard đối chiếu nhau qua `regRemapAgreement` trong [paralleliso_merge.go](../../internal/wrapper/paralleliso_merge.go)) và luồng qua `tryMergeServeTyped` ([mergeiso_compile.go](../../internal/wrapper/mergeiso_compile.go), [stubserve.go](../../internal/wrapper/stubserve.go), [paralleliso.go](../../internal/wrapper/paralleliso.go)) tới `servePhase` trong [entry.go](../../internal/wrapper/entry.go). Map `detail` vẫn là kênh quan sát/log, không còn là kênh quyết định remap.
- **Bước 4 — ranh giới wire.** Không còn `schemas.go` trong wrapper: hằng số field đã gộp vào [message.go](../../internal/wrapper/message.go), suy từ bảng `Schemas` mà `Schemas` ở [internal/compwire/wire.go](../../internal/compwire/wire.go) vẫn là nguồn sự thật cho codec; đổi số field phải sửa cả hai chỗ, và `TestReplayCompilerSchema` đối chiếu bảng này với descriptor nhúng trong compiler đã ghim. `Msg`/`FSpec`/các hằng `K*` trong `message.go` là alias sang `compwire` để call site cũ giữ nguyên. `compwire` có codec test trực tiếp ([wire_test.go](../../internal/compwire/wire_test.go)): round-trip lồng/packed, giữ field lạ, thứ tự raw field, blob envelope và malformed input không panic.
- **Bước 5 — ranh giới snapshot.** Cơ chế stage/park/rename/rollback nằm ở [internal/store/snapshot.go](../../internal/store/snapshot.go) (`StageSnapshot`/`WriteStageFiles`/`PublishStage`, test tại [snapshot_test.go](../../internal/store/snapshot_test.go)): stage dir duy nhất cạnh đích để rename cùng volume, park bản cũ dưới `.old-<UnixNano>`, rename lỗi thì trả bản cũ lại và xoá stage. [store.go](../../internal/wrapper/store.go) giữ policy: sealing/phiên bản Meta, điều kiện đủ để lưu, một lần retry, từ chối thay snapshot compact của key khác và prune theo phạm vi project. Layout snapshot và backend compact không đổi.

### Hợp đồng VerifiedPair (đích của bước 2)

Kế hoạch đặt tên dữ liệu truyền trong tiến trình này là `VerifiedCompileResult`; trong code nó là `verifiedPair` ([verified.go](../../internal/wrapper/verified.go)) — compiled tree + EditorGen đã pair, đã qua các kiểm của caller theo route. Đây không phải định dạng file mới. Cần phân biệt staging chưa xác thực, cặp đã xác thực và trạng thái sau khi ghi; một kết quả có thể phục vụ invocation hiện tại nhưng không đủ điều kiện lưu snapshot. Bảng dưới đây đối chiếu trường tối thiểu của kế hoạch (mục 1.2) với tên trường trong code đã kiểm chứng:

| Thành phần (kế hoạch 1.2) | Hợp đồng đích | `verifiedPair` trong code |
| --- | --- | --- |
| Danh tính đầu vào | Project, mode, input key dùng cho lookup, toolchain/profile digest và identity của symbol đã ghim; generation ID chứng minh provenance | Không nằm trong struct: caller giữ key/Meta/context đã ghim và quyết định trước khi cấp cặp |
| Cặp dữ liệu | Compiled tree, manifest/dependency và đúng EditorGen của tree đó, qua staging kiểm soát hoặc snapshot đã xác minh | `compiledDir` + `symbolDir`; rỗng = vị trí live (full compile, giải qua `compiledOr`/`symbolOr`); snapshot compact cũ dùng `archiveDir`/`archiveMeta` để unpack thay vì chép tree |
| Provenance và remap | Generation kết quả/cha, registry digest, UIDSeed, registration trước/sau khi rebind, bằng chứng remap theo namespace và owner | `regRemap` (`*copyRemap`, writer biến đổi tại chỗ như chuỗi inline cũ) và `prior` (replication proof); verdict provenance vẫn của caller |
| Bằng chứng và lifecycle | Kiểm schema/binding/integrity theo route, stdout/stderr, exit code, nơi dọn staging; map log không tham gia quyết định ghi | Cờ `restoreSymbol`/`checkManifest`/`checkReplication`/`graphOnly` (+`graphOnlyBase`) chọn kiểm nào chạy; writer dừng ở lỗi đầu và trả `pairStage` kèm proof/stats tới điểm đó, caller dịch sang verdict |

**Bên tạo, kiểm và ghi.** HIT/rebind dựng cặp từ snapshot trong `serve.go` (compiled/symbol của snapshot, biến thể archive compact cũ qua `archiveDir`, biến thể graph-only đã seal) sau khi các gate của route đạt; merge dựng cặp trong `servePhase` (`entry.go`) từ thư mục staging và `symbolDir` do `stageMergeSymbol` trả về, nên bất biến pair output/symbol của đợt sửa trước giữ nguyên. `publishVerifiedPair` chạy đúng thứ tự cơ học cũ: restore EditorGen đã pair (khi `restoreSymbol`), xoá đích và chép/unpack compiled, kiểm manifest load, rồi kiểm replication — dừng ở stage lỗi đầu tiên và trả `pairStage` để caller dịch sang verdict/reason của route (serve giữ nguyên các reason cũ; merge ánh xạ sang các `fallback-*`). Full vào contract dưới dạng cặp live rỗng (`verifiedPair{}`, `compiledOr`/`symbolOr` phân giải sang vị trí live) vì output vừa biên dịch tại chỗ, không có staged tree để chép/restore. Các quyết định provenance, Meta, quyền lưu snapshot và drift vẫn thuộc caller như comment của `verified.go` ghi rõ; trạng thái đã serve và đã lưu snapshot tiếp tục phân biệt được. Release và profile passthrough tiếp tục bypass luồng này.

**Hiện trạng tại thời điểm ghi:** `verified.go` cùng các chỗ nối trong `entry.go`/`serve.go` đang ở working tree, chưa commit, và chưa có file test riêng tham chiếu trực tiếp `publishVerifiedPair` (đã tìm trong `internal/wrapper/*_test.go` khi viết mục này). Phần của mục 1.2 chưa nằm trong struct (danh tính đầu vào, quyết định quyền lưu) vẫn do caller nắm — đừng đọc bảng trên như thể mọi trường kế hoạch đã thành field.

**Cố ý không đổi:** định dạng Meta v4 và legacy reader (xem mục về Meta v4 ở trên), chuỗi verdict và hai prefix literal `fallback-manifest-`/`fallback-transform-`, thứ tự lock, layout thư mục snapshot, compact slots, checksum và seal cặp output. Đối chiếu full độc lập với code biến đổi graph được giữ nguyên.

**Bằng chứng của đợt.** Chuẩn nghiệm thu là wrapper suite, corpus PVZ/DigAPet bằng compiler thật và `crafttool verify` toàn repo (lệnh tại mục 4 của [kế hoạch refactor](../architecture/CODEBASE-REFACTOR-PLAN.md) và mục Tái chạy ở trên). Tại thời điểm ghi mục này, làn đơn vị của các package đã tách đã chạy xanh khi kiểm chứng tài liệu (`go test ./internal/store ./internal/compwire ./internal/scunion ./cmd/fakefc -count=1`); wrapper suite đầy đủ, corpus và `crafttool verify` của đợt 2 chưa được xác nhận trên working tree hiện tại — chạy ở cổng tích hợp trước khi ghi PASS cho đợt.
