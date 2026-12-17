# OB56 · Bàn giao Phase 3.10, cache stock và kế hoạch atlas

Cập nhật 17/12/2026. Đây là gói thử trên Studio 1.20.4813431, compiler stock
1.14.0 và toolchain OB56 đã ghim. Gói đã được cài cục bộ lúc 19:19:35
UTC+07. Chờ số đo Run Game sau lần cài này trước khi chốt hiệu năng live.

## Bản đang chạy

| Đường build | Producer | Cache | Phạm vi |
| --- | --- | --- | --- |
| Run Game PVZFCC và DigAPet | Phase 3.10-only, 4 parser worker | Snapshot riêng của emitter, exact HIT | Phiên Studio khởi chạy với `FCC_PHASE310_ONLY=1` và `FCC_PHASE310_CACHE=1` |
| Run Game Fish-it | Stock 1.14.0 qua wrapper serve | Snapshot stock, xác minh assembly và EditorGen cùng generation | Dùng đường stock chung, không bật emitter cho Fish-it |
| Publish | Stock 1.14.0 | `release-direct` | Đường staging và đóng gói của Studio |

ASAR `dc18f313b9e6…`, wrapper `f1d5c0384b08…`, sidecar
`e633bb9409e8…`, stock `3349e38d80fb…`. Manifest RC.5 ghim ASAR,
wrapper và 9 runtime module. Biên nhận cài thử ghim thêm sidecar, stock
và backup trước khi thay file. Rollback khôi phục cả bộ đã sao lưu từ
thư mục `resources/_rollback-fish-cache-*` khi Studio đã đóng.

## Các thay đổi đã hoàn tất

1. Preview báo đầy đủ diagnostics theo từng mục, ưu tiên lỗi parse/import/type,
   giữ đường dẫn và vị trí nguồn cho thao tác mở từ Studio. Native stock truyền
   nguyên stdio. Harness kiểm cả delimiter bị chia giữa hai chunk.
2. Run Game cho renderer một cơ hội vẽ hộp tiến độ trước khi lưu debug config
   và vào Build. Trace tách cú bấm, cửa sổ tiến độ, save project, EditorGen,
   compiler exit/ready, resource, atlas và scene. Timer renderer đo khoảng
   gián đoạn cập nhật theo mẫu, nên không suy ra thời gian hiển thị đúng 0%.
3. Export texture dùng chung chế độ Preview với compiler. Đọc PVR bất đồng
   bộ và dùng byte view để giảm copy khi chuẩn bị package item. A/B trên 288
   file PVR mỗi project cho payload giống nhau. Phần đóng payload giảm từ
   10,03 xuống 0,55 ms ở PVZFCC và từ 6,50 xuống 0,58 ms ở DigAPet trong
   microbenchmark. Phép đo này không bao gồm PVR conversion và atlas export.
4. Studio sinh hai nhóm enum resource có ID ngẫu nhiên, static/resource ở
   miền âm và resource key ở miền dương. Preview thu dấu vết từ từng producer
   rồi cấp ID tất định trong từng miền, tránh các ID đã có trong cùng symbol.
   Resource đổi nội dung, symbol khác hoặc toolchain đổi vẫn tạo key khác.
   Registration ID có vòng đời riêng theo phiên editor. Lượt đầu sau đổi gói
   hoặc phiên vẫn có thể MISS.
5. Cache stock kiểm declaration từ assembly và EditorGen được chụp cùng
   generation, theo cặp owner/PropID. Proof ghim bytes của EditorGen, profile,
   registry, assemblies, graph và dependency. Wrapper chụp hash symbol sau
   khi native compiler hoàn tất và đối chiếu bản staging trước khi lưu.
   Đường này dùng chung cho stock store, restore/HIT và merge validation.
   Proof cũ phải được kiểm lại, còn output đã được stock compile vẫn được
   trả cho Studio khi chỉ bước lưu snapshot bị từ chối.

## Dữ liệu đã đo

Số đo bên dưới tính bằng giây, Atlas nằm trong Assets. Các phiên không có
cùng trạng thái cache tài nguyên, vì vậy bảng mô tả từng lượt quan sát.

| Project và phiên | Kết quả compile | Compile | Assets | Riêng Atlas | Tổng Build |
| --- | --- | ---: | ---: | ---: | ---: |
| PVZFCC 19:01 | MISS đầu phiên | 19,98 | 21,57 | 4,72 | 47,30 |
| PVZFCC 19:03 | 2 exact HIT | 1,48–1,52 | 1,97–2,07 | 0,15–0,16 | 5,08–5,34 |
| DigAPet 19:05 | MISS đầu phiên | 13,45 | 25,84 | 5,41 | 44,51 |
| DigAPet 19:06 | exact HIT | 2,15 | 2,91 | 0,25 | 7,29 |
| Fish-it 18:53, trước sửa wrapper | stock, snapshot bị chặn | 44,20 | 164,08 | 19,12 | 214,73 |
| Fish-it 18:57, trước sửa wrapper | stock, snapshot bị chặn | 53,16 | 49,20 | 1,95 | 106,43 |
| Fish-it 18:59, trước sửa wrapper | stock, snapshot bị chặn | 45,20 | 3,83 | 0,14 | 53,60 |

Ở Fish-it, `RodWidget.RodId`, `ItemBackpackComponent.EquipIconItem`
và `FishTankWidget.InventoryOrder` có cặp owner/ID trong EditorGen và manifest.
Assembly index cũ không có các khai báo này. Stock trả exit 0, nhưng
validator của wrapper chặn lưu. Replay của wrapper mới lưu được baseline,
exact HIT mất 0,74 s và khôi phục đúng 526 file. Đối chiếu 502 graph và
23 assembly với bundle stock đã lưu không có khác biệt, còn lần chạy stock
độc lập khớp 5.168 hàng property/toán hạng replication sau chuẩn hóa.
Ca đổi owner của PropID 100103 bị từ chối, kể cả khi cung cấp proof cũ.

Replay binary cuối cho PVZFCC HIT 1,37 s, canonical 313 graph và 65 cạnh
owner/PropID. DigAPet HIT 1,24 s, canonical 245 graph và 67 cạnh owner/PropID.
Ba lượt kiểm route Publish đều gọi stock một lần và exit 0. Đây là kiểm
compiler và route cục bộ, chưa thay cho lượt Publish runtime với package
material, texture, animation và scene. `crafttool verify`, test lab và
`git diff --check` đều qua.

## Runbook kiểm phiên vừa cài

- Với mỗi project, Run Game ít nhất hai lượt liền nhau cùng source trong
  một phiên. Thu thêm một lượt chỉnh đúng một file và một lượt sửa atlas.
  Chụp tình trạng cache tài nguyên trước khi so hiệu năng.
- Dùng baseline trong `live-trial-session.json`. Đọc `phase310-preview.jsonl`
  cho PVZFCC/DigAPet, `shadow-v2.jsonl` cho Fish-it và Publish,
  `fc-trial-build.jsonl` cho các span. Đối chiếu exit, build mode, compiler
  calls, renderer và log FE theo timestamp.
- Exact HIT phải không spawn stock trên đường Fish-it và giữ cùng
  graph/assembly/manifest. Nếu MISS, giữ lý do cụ thể và so từng file
  EditorGen. Kiểm thêm PropID trong FE và binding từ compiled bundle.
- Báo riêng `compiler.exit → compiler.ready`, `compiler.exit → Build end`,
  thời gian Build đến cửa sổ game và khoảng renderer không cập nhật.
  Không cộng Atlas lần thứ hai vào tổng Assets.
- Trước khi đổi ASAR/sidecar hoặc bật thêm route, chụp gói Publish cục bộ
  và kiểm material, texture, animation, prefab và scene. Lưu kết quả tổng hợp,
  giữ raw log và bản chụp project ngoài Git.

## Kế hoạch atlas và đoạn chờ sau compile

Atlas cao chủ yếu ở lượt repack, trong khi lượt lặp cùng nội dung về
0,14–0,25 s trên các mẫu trên. Fish-it cold còn có hơn 140 s ở
`visitResources`, vì vậy giảm Atlas 19,12 s không giải quyết phần lớn
ca chờ đó. Mẫu cũ có instrument ghi Atlas 8,94 s, trong đó PVR 7,69 s.
Đó là bằng chứng để ưu tiên đo PVR trên OB56, còn nguyên nhân cụ thể
của lượt Fish-it 19,12 s chưa được đo tách pha. Pool Atlas và parallel
theo platform đã tồn tại. Tăng cả hai cùng lúc dễ làm các tiến trình
PVR tranh CPU, RAM và đĩa với Studio.

| Đợt | Việc làm | Gate |
| --- | --- | --- |
| A0 · Đo | Bật `trial-atlas-sub` trên gói đo, ghi hash/PVR/pack/save, queue wait, kích thước pixel, số sprite và số child PVR đồng thời. Đo `visit.types`, I/O, tài nguyên đang cold và độ trễ renderer. | Một cặp cold/warm và một sửa sprite thật trên mỗi project. Đảo thứ tự A/B trên cùng trạng thái cache và so median/p95. |
| A1 · Giảm repack | Cache kết quả theo atlas layout, trang, platform, bytes nguồn, settings import/mipmap/alpha/format và phiên bản packer/PVR. Giữ parity UV, placement, generated sprite map và danh sách package. Chỉ reuse một trang nếu contract layout đủ để chứng minh trang độc lập. | Một sprite sửa chỉ làm invalidation phần phụ thuộc. Test rename, delete, đổi kích thước, đổi platform và hỏng cache. Bundle và render đúng trong Run Game và Publish stock. |
| A2 · Điều phối PVR | Thử một giới hạn PVR dùng chung cho các queue atlas/texture nếu A0 cho thấy oversubscription. Đo 1/2/3/4 job, wall time và renderer. Chỉ chuyển pack/compression sang worker nếu span chứng minh có CPU nặng ở JS. | Không đổi byte hoặc canonical package theo platform. Cải thiện cả wall và khoảng renderer đứng trên cold. |
| A3 · Visit | Đi theo loại resource chiếm tail. Đo ready/PVR/read/pack và prefab/Unity riêng, tái dùng artifact content-addressed khi có chứng cứ. | So cache rỗng, lần lặp và một asset đổi. Giữ ID instance khi xử lý prefab, không dùng lại kết quả MergeModel gắn với instance khác. |

Tham khảo [profile ASAR và thử nghiệm atlas](../APP-ASAR-REFACTOR-PLAN.md)
và [spec đo sub-phase](../../../asar/specs/trials/trial-atlas-sub.spec.json).

[Handoff đợt đo A/B và thứ tự merge/refactor tiếp theo](OB56-NEXT.md)

## Kế hoạch compiler và tích hợp codebase

| Đợt | Hướng | Gate |
| --- | --- | --- |
| C0 · Baseline | Đo wrapper, native và sidecar tách riêng. Phân biệt true cold, exact HIT, edit warm, đổi EditorGen, fallback và thời gian copy/validate. Dùng cùng snapshot, CLI, đĩa và điều kiện focus. | Ghi số lần spawn, CPU/GC, wall median/p95, canonical và ID graph. |
| C1 · Exact HIT | Dùng chung generation identity và một lần decode graph. Đo hash source, archive verify/extract, binding validate và giao output. Chỉ thay revalidation bằng proof nếu archive, compiler, symbol và phiên bản validator đều được chứng minh. | Test archive hỏng, proof cũ, symbol sai owner, đổi profile, interruption. Bundle HIT khớp byte và Publish stock direct. |
| C2 · Warm edit | Cache AST theo digest byte nguồn và phiên bản parser. Xây dependency closure từ import/type/API/event/resource trước khi thử reuse typed IR. Bind và cấp ID lại theo generation hiện tại. Stock incremental dùng oracle và cost gate. | Replay chỉnh body/type/API, event, partial owner và EResKeyPrefab; so full build mới, kiểm âm đổi PropID và thay UID seed. |
| C3 · Cold | Với Phase 3.10, profile parser, binder, enum probe và emit. Tối ưu allocation/prediction trước khi tăng worker. Với stock, thu CPU/ETW trên đúng binary 1.14.0; CLI đã kiểm không có cờ nhận AST hoặc bật frontend parallel. Nếu có source/API của vendor, parse song song trong một process với thứ tự bind/cấp ID tất định. | Cùng snapshot và cùng profile. So 1/2/4 worker, canonical/PropID trên các corpus và kiểm Publish stock. |
| C4 · Hợp nhất | Chuyển typed frontend từ lab vào package compiler sau khi ổn định hợp đồng `PreparedInputs` và `VerifiedBundle`. Coordinator sở hữu staging, cache và snapshot. Adapter ASAR và wrapper chỉ điều phối. Persist digest producer để tránh serve chéo backend hoặc phiên bản. | Migrate theo lát mỏng. Giữ replay trước/sau mỗi đợt, ASAR synthetic/actual, stock Publish và rollback theo cả bộ. |

Benchmark Phase 3.10 trước đây với cùng snapshot đã đo 1 → 4 worker từ
15,48 xuống 11,37 s ở PVZFCC và từ 15,16 xuống 10,20 s ở DigAPet.
Đây là số của frontend thử nghiệm. Stock thật vẫn có đường tối ưu ở
tần suất chạy, bước wrapper quanh compiler, và các điểm nóng nội bộ nếu
có quyền chỉnh compiler. Chia stock thành nhiều process rồi ghép output
cần một cơ chế cấp ID chung và oracle riêng trước khi xem như phương án.

Tham khảo [kiến trúc tích hợp](PRODUCTION-INTEGRATION.md),
[nghiên cứu cold stock](COLD.md), [benchmark Phase 3.10](PHASE3.md)
và [kế hoạch refactor tổng thể](../CODEBASE-REFACTOR-PLAN.md).
