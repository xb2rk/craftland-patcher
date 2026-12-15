# Playbook: khi app.asar (Craftland Studio) đổi bản

Áp dụng khi `app.asar` của bản cài Studio có bản mới: hash stock đổi, chunk đổi tên, minifier đổi biến/phrasing. Nguyên tắc: builder **dừng ngay tại neo lệch** thay vì vá sai, và mọi kết luận nguyên nhân chỉ được rút ra sau khi khoanh vùng bằng biến thể — không suy đoán từ một lần cài gộp. Nguồn quy trình: [README gốc mục quy trình cập nhật](../README.md), [spec-builder mục 4](../asar-patches/reports/spec-builder.md) và ma trận khoanh vùng mục 20–21 của [đo lường](measurements/PHASE1-2-MEASUREMENT.md).

## Bước 0 — Mốc stock mới và điều kiện đóng/mở editor

1. Đóng hoàn toàn Studio trước khi backup/thay `app.asar` và trước khi chụp snapshot baseline (editor đang chạy giữ file và có thể đang ghi dở `Temp\\`/`Cache\\`; thay asar khi process đang giữ file là không được). Kiểm tra không còn process `Craftland Studio` — quy trình chi tiết tại [acceptance/RUNBOOK.md mục 0](acceptance/RUNBOOK.md).
2. Sao lưu stock mới cạnh bản cài thành `resources\\app.asar.stock-<16 ký tự đầu sha256 mới>`, ví dụ mốc hiện tại `app.asar.stock-d3105967` (`d3105967bad905d2...`, 69.823.197 byte):

```powershell
(Get-FileHash -Algorithm SHA256 "C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-<newprefix>").Hash
```

Đổi tiền tố kỳ vọng trong builder nếu cần (mặc định builder tìm `app.asar.stock-d3105967`, không có thì dùng `resources\\app.asar` đang cài).

## Bước 1 — Chạy builder theo spec để khoanh vùng neo lệch

Toolchain chính thức là [specs/](../asar-patches/specs/) + [crafttool asar build](../crafttool asar build) (định dạng spec và các đảm bảo của builder xem [asar-patches/README.md](../asar-patches/README.md)); builder cũ `build_combined_asar.py` giữ lại làm tham chiếu đối chiếu hash. Chạy từng spec độc lập trên base mới trước, để biết neo nào lệch:

```powershell
cd "D:\Craftland Projects\_patch-sources\asar-patches"
python tools\build_asar.py --list
python tools\build_asar.py --base "<resources>\app.asar.stock-<newprefix>" --only <id> --out out-spec\app.only-<id>.asar
```

Các lỗi neo thường gặp và cách xử lý (spec-builder mục 4):

| Lỗi builder báo                         | Nguyên nhân thường gặp                                      | Xử lý                                                                                                                                                                                                                                                                                                                     |
| --------------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `path not in stock asar`                | Chunk được đổi tên có hash mới (vd `common~E.<newhash>.js`) | Cập nhật `path` trong spec sau khi xác định chunk tương ứng **bằng nội dung**, không chỉ theo tên                                                                                                                                                                                                                         |
| `expected 1 occurrence(s), got 0`       | Minifier đổi biến/phrasing                                  | Trích file stock mới, tìm đoạn tương đương theo ngữ nghĩa rồi viết lại cả `find` lẫn `replace` theo tên biến mới, giữ nguyên logic và giữ tên biến tự đặt (`__cc`, `__gd`, `__chunkArr`, `_gzPrebuild`) để khỏi dựng tên mới. Với `scene-gzip-stash-p2` kiểm tra thêm tay rằng `GetPackageInfo()` vẫn đứng trước điểm P2b |
| `expected 1, got >1`                    | Neo chưa đủ đặc trưng                                       | Mở rộng `find` thêm ngữ cảnh hai phía                                                                                                                                                                                                                                                                                     |
| Self-test `unchanged == stock` thất bại | Giả định layout cũ vỡ (leaf không liên tục/unpacked)        | Dừng ngay, **không được tắt self-test để ép build**                                                                                                                                                                                                                                                                       |

### Định vị lại vùng code khi neo lệch

README gốc (mục quy trình cập nhật, bước 3) chỉ đường: trích lại vùng code tương ứng bằng **marker đặc trưng** — các chuỗi đã chứng minh hữu ích gồm `[GameDataSplitter]`, `load cache`, `Send UpdateResourceByData` — rồi viết lại chuỗi thay thế giữ nguyên ngữ nghĩa. `find` phải là chuỗi con nguyên văn trong file stock mới (lấy từ file stock đã trích, không phỏng đoán theo trí nhớ), đủ ngữ cảnh để xuất hiện đúng 1 lần, và `replace` phải hợp lệ tại đúng vị trí đó (statement vs expression). Patch thay cả file (`replace_file`, điển hình là Tier-3 trên chunk `common~EGD`) thì phải vá lại Tier-1/Tier-3 trên chunk mới theo [atlas-patch.md](../asar-patches/reports/atlas-patch.md) và [atlas-tier3-ACCEPTANCE.md](../asar-patches/reports/atlas-tier3-ACCEPTANCE.md) — đây là phần tốn công nhất khi nâng cấp lớn.

### Cập nhật 2026-12-15 — đường dẫn spec nay resolve theo chunk identity

Từ các commit 6e90a4f/f56c596, `path` trong spec dùng dạng `chunk:<id>` (resolve từ webpack runtime map đọc trong chính stock, xung đột map là lỗi build) hoặc `name:<entry>` cho các entry chunk (editorview/gameview/index), thay vì tên file chứa hash. Hệ quả cho ngày cập nhật: đổi hash tên chunk một mình không còn làm vỡ spec nào; test `TestBuildCandidateRenamedChunkHashes` là diễn tập cho trường hợp này. Neo vẫn phải đúng occurrence trong chunk đã resolve, và các cổng B1/B7 (signatures dispositions, anchor lint) cùng strict-dupes trong production build sẽ chỉ đúng module/anchor lệch. Bản tĩnh của `startup-cache`, `cache-uptodate-fix`, `audio-skip` đã chuyển sang loader patchmod (xem APP-ASAR-REFACTOR-PLAN ASAR-P3/P4); khi neo trong các module đó lệch, sửa trong `asar-loader/modules/` và đối chiếu `signatures.json` thay vì sửa chuỗi trong chunk.

## Bước 2 — Kiểm tra tĩnh trước đóng gói

Thứ tự các lớp kiểm tra (mỗi lớp xanh mới đi tiếp):

1. **Build đủ + từng biến thể**: `--only <id>` từng spec trên base mới, rồi build đủ `--out out-spec\\app.combined.asar`. Builder tự kiểm chứng repack-unchanged khớp stock byte-for-byte (đệm header `0x00`) và parse lại output (đợt 2026-12-11: 625 leaves, 0 mismatch). Hash của bản Studio mới sẽ khác mọi hash cũ — đó là bình thường, không phải lệch patch.
2. **`node --check` mọi file JS đã trích** (cả 6 file của bản đủ và 5 file của biến thể no-tier3 đợt trước đều qua với Node v26.12.1):

```powershell
Get-ChildItem -Recurse out-spec\extracted -Filter *.js | ForEach-Object { node --check $_.FullName; if ($LASTEXITCODE -eq 0) { "OK $($_.FullName)" } }
```

3. **COW test** khi động tới scene (`scene-cow-p1`): trích nguyên văn `St`/`Mt`/`At`/`Dt.split` từ chunk đã vá và kiểm chứng tương đương stock trên 5 case biên (mixed/noGraphData/noRemovals/noChunksNoLogic/allRemoved — `clientEqual=true` cả 5). Script hiện tại `asar-patches/tests/gen_cow_test.py` đọc `out/extracted/js/common~E.09b29c2c.js` do builder cũ sinh và ghi `out/cow-test.mjs`, chạy bằng `node out\\cow-test.mjs`. Cần lưu ý script này gắn với đầu ra của builder cũ; khi chỉ dùng `crafttool asar build` (trích ra `out-spec/extracted/`) phải đối chiếu lại đường đọc của script trước khi tin kết quả.
4. **Đối chiếu hash** với builder cũ khi đã port builder cũ sang cùng base mới (hoặc ghi hash kỳ vọng mới vào [spec-builder mục 5](../asar-patches/reports/spec-builder.md)). Hai assert phụ của builder cũ không có trong format spec — assert marker `.fp.json` của tier3 (thay bằng sha256 pin của `replace_file`) và assert anchor `GetPackageInfo()` đứng trước P2b (thay bằng `count == 1`) — khi port phải tự kiểm tra lại hai điểm này nếu còn liên quan.

Sha256 pin trong `replace_file` lấy bằng hash thật, tuyệt đối không chép tay hay bịa:

```powershell
(Get-FileHash -Algorithm SHA256 tier3\common~EGD.b50e4727.js).Hash.ToLower()
```

## Bước 3 — Khoanh vùng bằng biến thể trước khi kết luận nguyên nhân

Đây là quy trình đã dùng để kết luận vụ sprite hỏng (đo lường mục 20–21). Mỗi lần chỉ đổi **một biến**, mở lại editor và Run QA trên bản copy sau mỗi lần thay asar, rồi mới kết luận:

| Bản thử                                        | Sprite                   | Ghi chú (ma trận mục 21)                                       |
| ---------------------------------------------- | ------------------------ | -------------------------------------------------------------- |
| stock                                          | OK                       | —                                                              |
| Tier3-only (`64f3faf1...`)                     | OK                       | Sidecar `.fp.json` sinh đúng lúc 11:38                         |
| combined (`8e1d6f3a...`)                       | HONG                     | Bản gộp đầu tiên (cache-server + scene + Tier-3 + warn + mesh) |
| no-tier3 (`d494d69b...`)                       | HONG                     | cache+scene+warn+mesh — loại Tier-3 khỏi diện nghi ngờ         |
| access-only (`5b11d1a5...`)                    | HONG                     | Chỉ cache RAM+header                                           |
| headers-only (`3be1c955...`, profile sạch)     | OK                       | Immutable đơn độc sạch khi profile sạch                        |
| ram-only TTL (`55d19f1e...`)                   | HONG                     | RAM TTL là thủ phạm                                            |
| final2 cache-v2 stat-validated (`53218ebf...`) | HONG                     | Kể cả stat-validation vẫn hỏng                                 |
| final3 không-cache (`baee1c59...`)             | OK (người dùng xác nhận) | Tier3+scene+warn+mesh+no-throttle                              |

Kết luận rút ra (xem [ADR-004](decisions/ADR-004-reject-cache-server.md)): mọi dạng RAM cache đều không an toàn trong editor này (file cache bị import/export ghi đè ngay trong lúc load; kể cả validate bằng size+mtime vẫn hỏng do mtime/size trùng lặp khi ghi đè nhanh). Với bản Studio mới, lặp lại đúng ma trận thu gọn này: stock → từng spec bằng `--only`/`--exclude` → bản đủ, và chỉ khi một spec đơn độc tái hiện lỗi mới buộc tội spec đó; nếu mọi spec đơn độc đều sạch mà bản đủ hỏng thì nghi ngờ **tương tác** giữa các patch, tiếp tục tách đôi tập patch.

Lưu ý vận hành rút từ đợt đó: các spec cache (`cache-server`, `cache-ram`, `cache-headers`, `cache-server-v2`) đã chuyển vào `specs/superseded/` và **không dùng lại** — khi build biến thể trên base mới không được vô tình đưa chúng trở lại tập spec mặc định.

## Bước 4 — Nghiệm thu runtime và cổng suffix

Build xanh không đồng nghĩa nghiệm thu xong. Sau khi cài ứng viên lên bản copy/sandbox (đóng editor, backup, chép đè, xác nhận hash — [RUNBOOK mục 0–2](acceptance/RUNBOOK.md)):

1. Chờ compile/import hoàn tất, chưa Run game.
2. Chạy cổng suffix bằng `check_logs.py --project` — chỉ Run khi `VERDICT: MATCH` ở cả ba nơi (editorGen, blob compiled, `FEUserLevelData.bytes` primary ở `Temp\\Debug`). `MISMATCH` là trộn generation: đóng/mở lại project copy để compile/export chạy trên một generation mới rồi kiểm tra lại; vẫn lệch thì rollback. `INCONCLUSIVE` nghĩa là đang biên dịch dở hoặc chưa compile — chờ xong rồi chạy lại. **Không sửa tay suffix trong `EditorGenSymbol.json`, blob compiled hay `FEUserLevelData.bytes` để "ép khớp".**
3. Các vòng Run theo [RUNBOOK mục 4–5](acceptance/RUNBOOK.md) (ghi sidecar, Run lại không sửa kỳ vọng `changed=0`, sửa texture, flip 1 byte…) với `check_packages.py` snapshot/compare và đếm risk flags trong log FE.

## Bước 5 — Rollback

1. Đóng hoàn toàn editor; xác nhận không còn process `Craftland Studio`.
2. Chép file backup `app.asar.stock-<shortsha>` (của đợt đó) đè lên `app.asar` đã cài; `Get-FileHash` phải cho lại hash stock đã ghi trước khi cài ứng viên.
3. Nếu cache đã bị ghi lại theo hướng không mong muốn: phục hồi `Cache\\packages` + `Cache\\Atlas` từ `backup-packages`/`backup-Atlas` của đợt (chỉ khi làm trên bản copy); giữ nguyên snapshot baseline để đối chiếu.
4. Mở lại editor trên project copy, chờ compile trên một generation, đóng editor, chạy cổng suffix — phải `MATCH` trên stock rồi mới Run lại (RUNBOOK mục 6).

Mốc rollback hiện tại cho máy này: `app.asar.stock-d3105967` (`d3105967bad9...`); bản live cuối là final3 `baee1c59...`. Khi port sang stock mới phải thiết lập mốc backup mới tương ứng và ghi hash vào evidence pack của đợt (RUNBOOK mục 7), không dùng lẫn mốc cũ–mới.

## Addendum 2026-12-11 (spec moi sau final4)

Stack live hien tai la final12 + wrapper 1.0.8. Cac spec moi can luu y khi neo lech: startup-cache (createScheme), atlas-skip (editorview O/B, GD N + dc(), 1370 buildAtlasEntity), audio-skip (EGD audio importer), cache-uptodate-fix (ED CheckCacheUpToDate). Delta chi tiet, inventory spec, harness va gioi han con lai xem docs/history/ADDENDUM-2026-12-11.md muc 2 va muc 4. Nguyen tac: neo lech thi dung lai dinh vi bang marker dac trung, khong doan mo; moi chot skip phai giu dieu kien dung nhu ADDENDUM neu.

## Addendum 2026-12-13 (builtin type table)

Sau moi lan Studio cap nhat: chay `go run ./cmd/crafttool gen builtin-types`
de tai sinh `wrapper/internal/wrapper/builtin_types.go` tu `BuiltinSymbol.json` cua ban
cai moi (editor va extension chinh thuc dung chung mot file). Kiem tra
`--check` phai xanh truoc khi build wrapper; bang nay la nguon ten type
tich hop cho phan loai retype (xem docs/RESEARCH-FULL-INCREMENTAL.md).
