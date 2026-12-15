# asar — vá app.asar của Craftland Studio theo patch-spec

> Cập nhật: builder chính thức là `crafttool asar build` — từ đợt refactor v2, file này chính là builder đời mới (phát hiện bản sao trùng lặp theo ngữ nghĩa, ghi nguyên tử qua tmp+replace, chặn spec bị loại theo ADR-004) sau khi parity byte-for-byte với builder cũ được chứng minh (cùng SHA trên toàn bộ spec set, xem CHANGELOG mục 2.0.0). `build_asar_v2.py` đã bị xóa khỏi HEAD (bản cũ tại git tag `v1.0.22`); đừng tạo lại hai builder song song. Stack live hiện tại xem ../README.md và ../docs/history/ADDENDUM-2026-12-11.md.

Thư mục này chứa **toolchain vá theo spec** cho `app.asar` của editor (Electron shell), gồm các spec JSON trong `specs/`, builder trong `crafttool asar build`, bộ nghiệm thu chỉ-đọc trong `../docs/acceptance/` và toàn bộ báo cáo thực nghiệm trong `../docs/history/asar-reports/`. Mô tả kiến trúc tổng thể xem [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md); quy trình port khi Studio đổi bản xem [docs/UPDATE-STUDIO.md](../docs/UPDATE-STUDIO.md); quyết định loại cache-server xem [ADR-004](../docs/decisions/ADR-004-reject-cache-server.md) và quyết định chuyển sang spec xem [ADR-005](../docs/decisions/ADR-005-spec-driven-asar-patches.md).

## Định dạng spec

Mỗi file `specs/<id>.spec.json` chỉ có 4 khoá top-level:

```json
{
  "id": "...",
  "title": "...",
  "risk": "low|medium|high",
  "files": [
    { "path": "js/...js", "replacements": [{ "find": "...", "replace": "...", "count": 1 }] },
    {
      "path": "js/...js",
      "replace_file": { "source": "tier3/...js", "sha256": "<sha256 lowercase>" }
    }
  ]
}
```

- `id`: duy nhất, kebab-case. `risk`: `low` = log/no-op; `medium` = đổi async/cache/hành vi request; `high` = đổi dữ liệu (COW, gzip, thay cả blob).
- `replacements`: `find` là chuỗi con nguyên văn trong file stock, phải xuất hiện đúng `count` lần (mặc định 1); `replace` hợp lệ tại đúng vị trí đó. Thứ tự áp dụng là thứ tự tên file — nếu patch mới chồng lấp `find` của patch cũ trên cùng một file, đặt tên file để thứ tự đúng và viết `find` theo text **sau** patch trước. Builder áp dụng **cumulative** (spec sau thấy text đã vá của spec trước).
- `replace_file`: thay nguyên file từ nguồn tương đối theo repo, đối chiếu sha256 pin — lệch là dừng. Ghim sha256 bằng hash thật:

```powershell
(Get-FileHash -Algorithm SHA256 tier3\common~EGD.b50e4727.js).Hash.ToLower()
```

Hai assert phụ của builder cũ không có trong format spec (đã thay bằng cơ chế trong spec): assert marker `.fp.json` của tier3 → thay bằng sha256 pin của `replace_file`; assert anchor `GetPackageInfo()` đứng trước P2b → thay bằng `count == 1`. Khi port sang bản Studio mới phải tự kiểm tra lại hai điểm này nếu còn liên quan.

Specs hiện hành (tập mặc định của builder):

| id                    | risk   | File trong asar                                                                                                     | Loại         |
| --------------------- | ------ | ------------------------------------------------------------------------------------------------------------------- | ------------ |
| `warn-off`            | low    | `js/common~E.09b29c2c.js`, `js/gameview.ca581945.js` — bỏ `console.warn("Send UpdateResourceByData...")` → `void 0` | text         |
| `mesh-parallel`       | medium | `js/6907.2ccb9400.js` — `loadData` đọc mesh bằng `Promise.all`                                                      | text         |
| `scene-cow-p1`        | high   | `js/common~E.09b29c2c.js` — `Dt.split` copy-on-write (`__gd`/`__chunkArr`)                                          | text         |
| `scene-gzip-stash-p2` | high   | P2a `js/common~E.09b29c2c.js` (`e._gzPrebuild=g`) + P2b `js/common~.2f85043b.js` (dùng lại gzip đã stash)           | text         |
| `tier3-egd`           | high   | `js/common~EGD.b50e4727.js` ← `tier3/common~EGD.b50e4727.js`                                                        | replace_file |
| `no-throttle`         | low    | `background.js` — `a.contextIsolation=!1;` → thêm `a.backgroundThrottling=!1;`                                      | text         |

Specs đã **loại khỏi thiết kế**, nằm trong `specs/superseded/` và không được đưa lại vào tập build mặc định: `cache-server` (RAM cache TTL 60s + header), `cache-ram`, `cache-headers`, `cache-server-v2` (stat-validated) — xem [ADR-004](../docs/decisions/ADR-004-reject-cache-server.md). Ngoài ra còn `cache-server-v2.spec.json` ở thư mục `specs/` gốc trong thời gian chuyển đổi; trước khi build bản ứng viên phải xác nhận tập spec đang áp không chứa biến thể cache nào (ma trận mục 21 đo lường là bằng chứng loại trừ).

Builder cũ `build_combined_asar.py` chỉ còn giá trị lịch sử đối chiếu hash byte-for-byte (nguồn v1 tại `asar-patches/archive/legacy-builders/build_combined_asar.py` ở git tag `v1.0.22`, không còn trong HEAD), không phải toolchain chính để mở rộng tiếp.

## Build biến thể (--exclude / --only)

```powershell
# Chạy từ gốc repo

# Liệt kê spec
go run ./cmd/crafttool asar list

# Build đủ spec (base mặc định: resources\app.asar.stock-d3105967, không có thì resources\app.asar)
go run ./cmd/crafttool asar build --out asar\out-spec\app.combined.asar

# Biến thể loại trừ một spec (lặp lại được)
go run ./cmd/crafttool asar build --exclude tier3-egd --out asar\out-spec\app.no-tier3.asar

# Chỉ một spec (bisect khi một patch lỗi)
go run ./cmd/crafttool asar build --only mesh-parallel --out asar\out-spec\app.only-mesh.asar

# Base tường minh (khi port sang stock mới) + extracted-dir riêng cho từng biến thể
go run ./cmd/crafttool asar build --base "C:\...\resources\app.asar.stock-<newprefix>" `
  --out asar\out-spec\app.combined.asar --extracted-dir asar\out-spec\extracted
```

Tuỳ chọn: `--specs-dir <dir>`, `--no-extract`. Mặc định `--out out/asar/app.spec.asar`, file đã vá trích ra `<thư mục của out>/extracted/`.

Đảm bảo của builder:

1. Self-test: repack không patch phải bằng đúng stock byte-for-byte (đệm header `0x00`) — sai thì dừng, **không tắt self-test để ép build**.
2. Mọi neo `find` xuất hiện đúng `count` lần; `replace_file` đối chiếu sha256 pin — lệch là dừng, báo `[spec-id] path: expected ..., got ...`.
3. Integrity SHA256 (block 4 MiB) chỉ ghi cho leaf bị thay thế; offset/size/header JSON giữ định dạng cũ (`separators=(",", ":")`, `ensure_ascii=False`).
4. Sau khi ghi, parse lại output đối chiếu từng leaf với blob gốc/blob đã vá: 0 mismatch mới báo `PATCH BUILD OK`.
5. Thư mục extracted do tool quản lý, bị xoá sạch trước khi trích; tool từ chối các đích nguy hiểm (repo root, chứa chính file out). Đừng trỏ `--extracted-dir` vào thư mục nguồn.

Builder **không** tự cài vào bản cài thật và **không** khởi động editor. Đầu ra trong `asar/out-spec/` là artifact tái tạo được — nguồn sự thật là `specs/` + builder Go (`crafttool asar build`).

Thêm patch mới: tạo `specs/<id>.spec.json`, lấy `find` từ file stock đã trích (không phỏng đoán), build thử `--only <id>` trước rồi build đủ, chạy `node --check` cho mọi file đã trích, ghi hash mới vào báo cáo/commit. Quy trình đầy đủ tại [../docs/history/asar-reports/spec-builder.md](../docs/history/asar-reports/spec-builder.md) mục 3.

## Kiểm tra sau build

```powershell
go run ./cmd/crafttool asar list
go run ./cmd/crafttool asar build --only <id> --out asar\out-spec\app.only-<id>.asar
go run ./cmd/crafttool asar build --out asar\out-spec\app.combined.asar
Get-FileHash -Algorithm SHA256 asar\out-spec\app.combined.asar
Get-ChildItem -Recurse asar\out-spec\extracted -Filter *.js | ForEach-Object { node --check $_.FullName; if ($LASTEXITCODE -eq 0) { "OK $($_.FullName)" } }
```

Khi động tới scene COW: chạy thêm bộ kiểm chứng tương đương COW — `go run ./cmd/crafttool accept cow-test` trích nguyên văn `St`/`Mt`/`At`/`Dt.split` từ chunk đã vá (`--chunk` mặc định `out/asar/extracted/js/common~E.09b29c2c.js`) và kiểm chứng 5 case biên (ghi `out/asar/cow-test.mjs`, chạy bằng `node out\asar\cow-test.mjs`).

## Port khi neo lệch

Tóm tắt từ [../docs/history/asar-reports/spec-builder.md](../docs/history/asar-reports/spec-builder.md) mục 4 và [docs/UPDATE-STUDIO.md](../docs/UPDATE-STUDIO.md):

1. Backup stock mới thành `resources\\app.asar.stock-<sha16>`, tính hash, chạy từng spec `--base <stock mới> --only <id>` để khoanh vùng.
2. `path not in stock asar` → chunk đổi tên có hash mới: cập nhật `path` sau khi xác định chunk tương ứng **bằng nội dung**.
3. `expected 1, got 0` → minifier đổi biến/phrasing: trích file stock mới, tìm đoạn tương đương theo ngữ nghĩa bằng marker đặc trưng (như `[GameDataSplitter]`, `load cache`, `Send UpdateResourceByData`), viết lại cả `find`/`replace` theo tên biến mới, giữ nguyên logic và tên biến tự đặt.
4. `expected 1, got >1` → mở rộng `find` thêm ngữ cảnh hai phía.
5. Self-test `unchanged == stock` thất bại → dừng ngay (layout cũ vỡ), không tắt self-test.

Đối chiếu hash đã chứng minh trên stock `d3105967...`: bản mới `out-spec/app.combined.asar` `8E1D6F3A...` và bản no-tier3 `D494D69B...` **khớp đúng** builder cũ; verify 625 leaves, 0 mismatch; `node --check` OK cả 6 file bản đủ và 5 file bản no-tier3 (bảng đầy đủ tại [../docs/history/asar-reports/spec-builder.md](../docs/history/asar-reports/spec-builder.md) mục 5).

## Quy trình khoanh vùng bằng biến thể

Khi một bản đủ làm hỏng editor/game, **không kết luận từ một lần cài gộp**. Lặp đúng mẫu đã dùng ở vụ sprite hỏng (đo lường mục 20–21, xem [ADR-004](../docs/decisions/ADR-004-reject-cache-server.md)): stock → từng nhóm bằng `--only`/`--exclude` → bản đủ; mỗi lần đổi một biến, mở lại editor + Run QA trên bản copy; chỉ khi một spec đơn độc tái hiện lỗi mới buộc tội spec đó; mọi spec đơn độc sạch mà bản đủ hỏng thì nghi tương tác và tiếp tục tách đôi tập patch.

Nghiệm thu runtime sau khi build xong (cổng suffix trước mỗi Run, các vòng Run với sidecar/snapshot) nằm ở [../docs/acceptance/RUNBOOK.md](../docs/acceptance/RUNBOOK.md) — builder xanh không thay thế được nghiệm thu đó.

## Con trỏ tài liệu

- [../docs/acceptance/RUNBOOK.md](../docs/acceptance/RUNBOOK.md) — nghiệm thu từng đợt: điều kiện đóng/mở editor, backup, cổng suffix ba nơi, 6 vòng Run, tiêu chí pass/fail của hai checker, rollback, evidence pack.
- `crafttool accept logs` — cổng suffix trên đĩa + đếm mẫu log FE.
- `crafttool accept packages` — snapshot/compare `Cache/packages` + `Cache/Atlas`, đếm sidecar `.fp.json`.
- [../docs/history/asar-reports/spec-builder.md](../docs/history/asar-reports/spec-builder.md) — đặc tả toolchain spec, cách thêm patch, bảng đối chiếu hash.
- [../docs/history/asar-reports/COMBINED-REPORT.md](../docs/history/asar-reports/COMBINED-REPORT.md) — ứng viên gộp đầu (`8e1d6f3a...`), 6 file thay đổi, lỗi biến cục bộ `i` bị bắt nhờ kiểm chứng.
- [../docs/history/asar-reports/PATCH-REPORT.md](../docs/history/asar-reports/PATCH-REPORT.md) — đợt vá cache-server/resource-push đầu (nay thuộc diện đã loại qua ADR-004).
- [../docs/history/asar-reports/SCENE-ATLAS-SCOUT.md](../docs/history/asar-reports/SCENE-ATLAS-SCOUT.md) — trinh sát pha scene/atlas, nền của COW và Tier-3.
- [../docs/history/asar-reports/scene-patch.md](../docs/history/asar-reports/scene-patch.md) — thiết kế COW thay cloneDeep trong `Dt.split` + gzip stash.
- [../docs/history/asar-reports/atlas-patch.md](../docs/history/asar-reports/atlas-patch.md) — phân tích để vá lại Tier-1/Tier-3 trên chunk mới khi nâng cấp.
- [../docs/history/asar-reports/atlas-tier3-ACCEPTANCE.md](../docs/history/asar-reports/atlas-tier3-ACCEPTANCE.md) — kịch bản nghiệm thu Tier-3 sáu vòng.
- [../docs/history/asar-reports/tier3-diff-analysis.md](../docs/history/asar-reports/tier3-diff-analysis.md) — diff từng điểm vá Tier-3 trên chunk EGD.
- `tier3-tools/repack_asar.py` + `tier3-tools/verify_asar.py` (công cụ gốc của đợt Tier-3 tại git tag `v1.0.22`, không còn trong HEAD; đường dẫn Temp bên trong chỉ còn giá trị lịch sử) — xem lại từ tag khi cần mẫu kỹ thuật đóng gói cũ.

## Trial specs (specs/trials/ — một phần đã vào production qua active.json)

Nhóm spec thí nghiệm (trial-_, ui-_, merge-wait, zz-_) nằm trong thư mục con specs/trials/. Tập production do `specs/active.json` quyết định: các spec `merge-wait`, `trial-export`, `trial-prefab`, `trial-r16`, `trial-resource`, `trial-timing`, `trial-warm` hiện thuộc candidate production dù file còn nằm ở trials/; các spec trials không có tên trong active.json thì chưa thuộc production. Các spec chưa được promotion là patch đo đạc/thử nghiệm hiệu năng (profile counters, giới hạn song song, nhường nhịp UI...) chưa qua cổng live-trial để vào production.

Lưu ý chuỗi phụ thuộc: một số spec trial neo vào marker do spec trial trước đó tạo ra (ví dụ ui-tab-profile neo vào __fcWarm của trial-warm, ui-yield neo vào __fcUITrace của ui-tab-profile). Khi dựng biến thể trial, hãy áp dụng theo đúng thứ tự tên file và kiểm tra neo bằng builder (lệch neo sẽ dừng ngay). Muốn một spec trial vào production, thêm id của nó vào specs/active.json, cập nhật SPEC-INVENTORY và qua cổng live-trial như các spec khác.
