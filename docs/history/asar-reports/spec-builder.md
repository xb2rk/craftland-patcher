# Spec builder cho app.asar — toolchain vá theo patch-spec

Repo: `D:\Craftland Projects\_patch-sources\asar-patches\`
Builder mới: `tools/build_asar.py` · Specs: `specs/*.spec.json` · Output nghiệm thu: `out-spec/`
Builder cũ `build_combined_asar.py` / `build_no_tier3.py` giữ nguyên, không sửa.

## 1. Specs hiện có

Format mỗi file (chỉ 4 khóa top-level):

```json
{"id": "...", "title": "...", "risk": "low|medium|high",
 "files": [
   {"path": "js/...js",
    "replacements": [{"find": "...", "replace": "...", "count": 1}]},
   {"path": "js/...js",
    "replace_file": {"source": "tier3/...js", "sha256": "<sha256 lowercase>"}}
 ]}
```

| id | risk | file trong asar | loại |
|---|---|---|---|
| `cache-server` | medium | `background.js` (3 replacements: `__cc` RAM cache TTL 60s, loại `/ld/ /cache/ /temp/ /packages/` khỏi RAM, header immutable trừ thêm `/atlas/`) | text |
| `warn-off` | low | `js/common~E.09b29c2c.js`, `js/gameview.ca581945.js` — bỏ `console.warn("Send UpdateResourceByData...")` → `void 0` | text |
| `mesh-parallel` | medium | `js/6907.2ccb9400.js` — `loadData` đọc mesh bằng `Promise.all` | text |
| `scene-cow-p1` | high | `js/common~E.09b29c2c.js` — `Dt.split` copy-on-write (`__gd`/`__chunkArr`) | text |
| `scene-gzip-stash-p2` | high | P2a `js/common~E.09b29c2c.js` (`e._gzPrebuild=g`) + P2b `js/common~.2f85043b.js` (dùng lại gzip đã stash) | text |
| `tier3-egd` | high | `js/common~EGD.b50e4727.js` ← `tier3/common~EGD.b50e4727.js` | replace_file |

`find`/`replace` của 5 patch text được lấy chính xác từ các hằng trong `build_combined_asar.py` hiện tại (sinh bằng cách eval AST các hằng đó, không chép tay). `js/common~E.09b29c2c.js` bị 3 spec chạm vào (`warn-off`, `scene-cow-p1`, `scene-gzip-stash-p2`): builder áp dụng **cumulative** — spec sau thấy text đã vá của spec trước.

Hai assert phụ của builder cũ không có trong format spec nên không được mang sang: assert marker `.fp.json` của tier3 (thay bằng sha256 pin của `replace_file`) và assert anchor `GetPackageInfo()` đứng trước P2b (thay bằng `count == 1`). Khi port sang bản Studio mới cần tự kiểm tra lại hai điểm này nếu còn liên quan (xem mục 4).

## 2. Cách build

```powershell
cd "D:\Craftland Projects\_patch-sources\asar-patches"

# Liệt kê spec
python tools\build_asar.py --list

# Build đủ spec (base mặc định: resources\app.asar.stock-d3105967, không có thì resources\app.asar)
python tools\build_asar.py --out out-spec\app.combined.asar

# Biến thể loại trừ một spec (lặp lại được)
python tools\build_asar.py --exclude tier3-egd --out out-spec\app.no-tier3.asar

# Chỉ một spec (bisect khi một patch lỗi)
python tools\build_asar.py --only mesh-parallel --out out-spec\app.only-mesh.asar

# Base tường minh (khi port sang stock mới) + extracted-dir riêng cho từng biến thể
python tools\build_asar.py --base "C:\...\resources\app.asar.stock-<newprefix>" `
  --out out-spec\app.combined.asar --extracted-dir out-spec\extracted
```

Tùy chọn: `--specs-dir <dir>`, `--no-extract`. Mặc định `--out out-spec\app.spec.asar`, file đã vá trích ra `<thư mục của out>/extracted/`.

Bảo đảm của builder (kế thừa nguyên logic repack đã chứng minh của builder cũ):

1. Self-test: repack không patch phải bằng đúng stock byte-for-byte (đệm header `0x00`), sai thì dừng.
2. Mọi neo `find` phải xuất hiện đúng `count` lần (mặc định 1); lệch là dừng, báo `[spec-id] path: expected ..., got ...`.
3. `replace_file`: đọc nguồn tương đối theo repo, đối chiếu sha256 pin — lệch là dừng.
4. Integrity SHA256 (block 4 MiB) chỉ ghi cho leaf bị thay thế; offset/size/head­er JSON giữ nguyên định dạng cũ (`separators=(",", ":")`, `ensure_ascii=False`).
5. Sau khi ghi, parse lại output và đối chiếu từng leaf với blob gốc/blob đã vá: 0 mismatch mới báo `PATCH BUILD OK`.
6. Thư mục extracted là thư mục do tool quản lý: bị xóa sạch trước khi trích (chống file sót của biến thể trước). Tool từ chối các đích nguy hiểm (repo root, chứa chính file out). Đừng trỏ `--extracted-dir` vào thư mục nguồn.

Builder không tự cài vào bản cài thật và không khởi động editor.

## 3. Cách thêm một patch mới

1. Tạo `specs/<id>.spec.json` với `id` duy nhất (kebab-case). `risk`: `low` = log/no-op; `medium` = đổi async/cache/hành vi request; `high` = đổi dữ liệu (COW, gzip, thay cả blob). Thứ tự áp dụng là thứ tự tên file — nếu patch mới chồng lấp `find` của patch cũ trên cùng một file, đặt tên file để thứ tự đúng và viết `find` theo text **sau** patch trước.
2. `find` phải là chuỗi con nguyên văn trong file stock (lấy từ file stock đã trích, không phỏng đoán theo trí nhớ), đủ ngữ cảnh để xuất hiện đúng 1 lần. `replace` phải hợp lệ tại đúng vị trí đó (statement vs expression). Patch thay cả file thì dùng `replace_file` + sha256 pin.
3. Ghim sha256 bằng hash thật, tuyệt đối không bịa:

   ```powershell
   (Get-FileHash -Algorithm SHA256 tier3\common~EGD.b50e4727.js).Hash.ToLower()
   ```

4. Kiểm tra theo từng lớp:

   ```powershell
   python tools\build_asar.py --list
   python tools\build_asar.py --only <id> --out out-spec\app.only-<id>.asar   # neo có khớp không
   python tools\build_asar.py --out out-spec\app.combined.asar               # build đủ
   Get-FileHash -Algorithm SHA256 out-spec\app.combined.asar
   Get-ChildItem -Recurse out-spec\extracted -Filter *.js | ForEach-Object { node --check $_.FullName; if ($LASTEXITCODE -eq 0) { "OK $($_.FullName)" } }
   ```

   Ghi hash mới vào báo cáo này/commit message. Output trong `out-spec/` là artifact tái tạo được, không phải nguồn sự thật — nguồn là `specs/` + `tools/`.

## 4. Port sang bản Studio mới khi neo lệch

1. Sao lưu stock mới cạnh bản cài, ví dụ `resources\app.asar.stock-<16 ký tự đầu sha256 mới>`, và tính hash:

   ```powershell
   (Get-FileHash -Algorithm SHA256 "C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-<newprefix>").Hash
   ```

2. Chạy từng spec để khoanh vùng: `--base <stock mới> --only <id>`. Lỗi thường gặp:
   - `path not in stock asar`: chunk được đổi tên có hash mới (vd `common~E.<newhash>.js`). Cập nhật `path` trong spec sau khi xác định chunk tương ứng bằng nội dung, không chỉ theo tên.
   - `expected 1 occurrence(s), got 0`: minifier đổi biến/phrasing. Trích file stock mới, tìm đoạn tương đương theo ngữ nghĩa rồi viết lại cả `find` lẫn `replace` theo tên biến mới, giữ nguyên logic và giữ tên biến tự đặt (`__cc`, `__gd`, `__chunkArr`, `_gzPrebuild`) để khỏi đụng tên mới. Với `scene-gzip-stash-p2` kiểm tra thêm tay rằng `GetPackageInfo()` vẫn đứng trước điểm P2b.
   - `expected 1, got >1`: neo chưa đủ đặc thù — mở rộng `find` thêm ngữ cảnh hai phía.
   - Self-test `unchanged == stock` thất bại: giả định layout cũ vỡ (leaf không liên tục/unpacked). Dừng ngay, không được tắt self-test để ép build.
3. Sau khi neo khớp: build đủ + từng biến thể `--exclude`, `node --check` mọi file đã trích, đối chiếu hash với builder cũ (nếu đã port builder cũ sang cùng base mới) hoặc ghi hash kỳ vọng mới vào mục 5. Hash của bản Studio mới sẽ khác mọi hash ở mục 5 — đó là bình thường, không phải lệch patch.
4. Nghiệm thu runtime (mở Studio với bản vá, test tính năng liên quan, đặc biệt scene P1/P2) là bước riêng, nằm ngoài builder này.

## 5. Đối chiếu hash (nghiệm thu 2026-12-11, stock `d3105967...`)

| file | SHA256 | dung lượng | đối chiếu |
|---|---|---|---|
| stock `app.asar.stock-d3105967` | `D3105967BAD905D2FB13E011C9073F9057CA81146B5BA2B8F60A56BDAF3639DC` | 69823197 | — |
| cũ `out/app.combined.asar` | `8E1D6F3A285429EFDAF121E8E54EC3F57B5F59E65AEE496FFF3931118D5B6BC9` | 69828099 | gốc |
| mới `out-spec/app.combined.asar` | `8E1D6F3A285429EFDAF121E8E54EC3F57B5F59E65AEE496FFF3931118D5B6BC9` | 69828099 | **khớp đúng** |
| cũ `out/app.no-tier3.asar` | `D494D69B654BBA22D9E4B3F08DB6A436F45C9C4399560CD975DDD065D7E0E41D` | 69825416 | gốc |
| mới `out-spec/app.no-tier3.asar` (`--exclude tier3-egd`) | `D494D69B654BBA22D9E4B3F08DB6A436F45C9C4399560CD975DDD065D7E0E41D` | 69825416 | **khớp đúng** |
| nguồn `tier3/common~EGD.b50e4727.js` | `AA83FB20A135A75CA08DC68F05CE88C4357495C836002320FAD7ABEFDD3814A0` | 3530421 | đã ghim vào `specs/tier3-egd.spec.json` |

Lưu ý: sha trong đề bài cho tier3 (`aa83fb20a135a75c9b8ca91f...`) là placeholder sai ở các ký tự sau tiền tố — chỉ dùng `AA83FB20A135A75CA08DC68F...` lấy bằng `Get-FileHash` như trên.

Kiểm tra phụ đã chạy:

- Self-test cả hai build: `unchanged repack == stock: True`.
- Verify sau build: 625 leaves, 0 mismatches.
- `node --check` (node v26.12.1): OK cho cả 6 file đã vá (`out-spec/extracted/`) và cả 5 file của biến thể no-tier3 (`out-spec/extracted-no-tier3/`).
- File trích của tool mới và bản cũ trong `out/extracted/` bằng nhau sau khi chuẩn hoá CRLF (bản cũ ghi bằng `write_text` nên Windows dịch `\n` thành `\r\n`; file của tool mới ghi bytes nguyên văn như trong asar). Hash asar là thước đối chiếu; khác biệt extracted dạng text này không ảnh hưởng output.

## 6. Thư viện dùng chung, validate specs, test và hash out-spec2/ (chuẩn hoá toolchain)

### 6.1 Thư viện dùng chung tools/lib/asar_io.py

Logic repack đã chứng minh trước đây nằm trong tools/build_asar.py nay được tách thành thư viện dùng chung; build_asar.py chỉ còn giữ nạp/chọn spec, áp patch và trích file. CLI cũ giữ nguyên hoàn toàn (--base --out --exclude --only --specs-dir --extracted-dir --no-extract --list) cùng nguyên văn các thông báo đầu ra cũ.

API chính (đúng chữ ký đã chốt):

- parse_asar(data) -> (header, leaves): giải pickle 16 byte + header JSON; leaves là dict path -> leaf node theo thứ tự header. Ném ValueError khi header hỏng hoặc layout leaf không liên tục (kể cả leaf unpacked không có offset/size — hành vi cũ).
- build_asar(header, order, blobs, replacements) -> bytes: order là thứ tự layout theo offset stock (danh sách path, hoặc cặp (path, node)), blobs là bytes stock theo path, replacements là bytes đã vá theo path. Chỉ leaf bị thay mới được ghi integrity; header gốc không bị mutate. Đệm header 0x00 tới bội số 4, pickle <IIII (4, 8+aligned, aligned+4, len), JSON separators=(",", ":"), ensure_ascii=False — y hệt builder cũ.
- integrity(data) -> dict: {"algorithm": "SHA256", "hash": ..., "blockSize": 4194304, "blocks": [...]} (file rỗng → blocks là hash của chuỗi rỗng).
- Helper phụ: data_base(data), leaf_order(leaves), extract_blobs(data, leaves), apply_text_replacements(data, replacements) (mỗi find phải xuất hiện đúng count lần, mặc định 1; find rỗng bị từ chối — thông điệp lỗi giữ nguyên dạng cũ, builder thêm tiền tố [spec-id] path:), verify_unchanged(data, ...) (self-test repack không patch == stock byte-for-byte).

Builder vẫn tự kiểm chứng như trước khi ghi file: repack unchanged phải bằng stock byte-for-byte, và sau build parse lại output đối chiếu từng leaf (0 mismatch mới báo PATCH BUILD OK).

Bằng chứng tương đương byte-for-byte sau refactor: cả ba cấu hình ở mục 6.4 cho hash y hệt trước refactor (đã chạy bằng builder nguyên bản ngay trước khi tách thư viện để lấy baseline).

### 6.2 Kiểm tra spec: tools/validate_specs.py

```powershell
cd "D:\Craftland Projects\_patch-sources\asar-patches"
python tools\validate_specs.py                  # mặc định specs/
python tools\validate_specs.py --specs-dir DIR  # thư mục spec khác
```

Chỉ kiểm tra spec đang hoạt động (*.json ngay trong thư mục, không đệ quy nên specs/superseded/ bị loại). Mỗi spec phải có đủ id/title/risk/files; id duy nhất toàn thư mục; mỗi file entry có path và đúng một trong replacements/replace_file; mỗi replacement có find không rỗng, replace dạng chuỗi và count >= 1; không trùng find trong cùng một file của một spec (chung find ở hai file khác nhau — như warn-off — vẫn hợp lệ). Thoát 0 khi hợp lệ, 1 kèm danh sách ERROR: ... khi có lỗi. Nên chạy trước khi build để bắt lỗi spec rẻ hơn là chờ neo lệch lúc vá.

### 6.3 Test tự động

```powershell
cd "D:\Craftland Projects\_patch-sources\asar-patches"
$env:PYTHONDONTWRITEBYTECODE = "1"   # tuỳ chọn: khỏi sinh __pycache__
python tests\test_asar_tooling.py -v
# hoặc: python -m unittest discover -s tests -p "test_*.py" -v
```

tests/test_asar_tooling.py (unittest, chỉ thư viện chuẩn) tự dựng một asar giả lập vài KB trong bộ nhớ (header JSON + 3 file, dựng tay không qua thư viện) rồi kiểm chứng: build unchanged byte-identical; áp replacement đúng neo; neo lệch count (và find rỗng) bị từ chối; integrity SHA256 chỉ được ghi cho file bị thay thế (đúng cả blocks); spec có id trùng bị validate_specs bắt lỗi (kể cả qua CLI, exit 1); cùng các ca validate phụ (find rỗng/trùng, count = 0, thiếu title, find giống nhau ở hai file khác nhau vẫn hợp lệ). Kết quả tại thời điểm chuẩn hoá: 11 test pass.

tests/gen_cow_test.py (script sinh test COW cho Dt.split, không phải unittest) đã sửa đường dẫn: đọc out-spec2/extracted/js/common~E.09b29c2c.js (thư mục extracted của bản final3) thay cho out/ cũ, và ghi out-spec2/cow-test.mjs:

```powershell
python tests\gen_cow_test.py
node out-spec2\cow-test.mjs   # kỳ vọng: COW TEST PASS (5 case)
```

### 6.4 Hash out-spec2/ và một lệch số đã truy nguyên

Stock mẫu: resources\app.asar.stock-d3105967 = D3105967...3639DC (69.823.197 byte).

| file | cách build | SHA256 | dung lượng | đối chiếu |
|---|---|---|---|---|
| out-spec2/app.final3.asar | đủ spec trừ cache-server-v2 | BAEE1C599BE652CA1B20D7D57874CE37B5AC65DADB61F7B90FA59753F9A84095 | 69.827.542 | khớp đúng yêu cầu (a) |
| out-spec2/app.no-tier3-current.asar | (a) + --exclude atlas-tier3-egd trên spec hiện tại | B5C4D08A8CEAEBE8C2C5C0B9CEA6D8DE8E0310657D812B7F8626FA7D5642476E | 69.824.859 | xem lưu ý dưới |
| out-spec2/app.no-tier3.asar | bộ spec cũ ở out-spec2/probe-oldset-specs/ (xem dưới) | D494D69B654BBA22D9E4B3F08DB6A436F45C9C4399560CD975DDD065D7E0E41D | 69.825.416 | khớp đúng hash no-tier3 cũ ở mục 5 |

Lưu ý bắt buộc về yêu cầu (b): lệnh literal "(a) thêm --exclude atlas-tier3-egd" trên bộ spec đang hoạt động hiện tại cho ra B5C4D08A..., không phải D494D69B.... Đã truy nguyên bằng số liệu: D494D69B... (dung lượng 69.825.416 khớp mục 5) là hash của bộ spec cũ gồm cache-server v1 (specs/superseded/cache-server.spec.json, TTL 60s + immutable) + mesh-parallel + scene-cow-p1 + scene-gzip-stash-p2 + warn-off, tức không có cache-server-v2 lẫn no-throttle. Bộ spec hiện tại đã thay v1 bằng v2 (stat-validated + ETag/304) và thêm no-throttle, nên không cấu hình --exclude nào trên spec hiện tại tái tạo được background.js của v1 — kể cả biến thể gồm v2 (--exclude atlas-tier3-egd đơn thuần) cho hash thứ ba D75E4FD0.... Vì vậy out-spec2/app.no-tier3.asar được dựng lại từ bản sao bộ spec cũ lưu tại out-spec2/probe-oldset-specs/ (bản sao nguyên văn, không sửa find/replace nào) để giữ đúng artifact no-tier3 lịch sử:

```powershell
python tools\build_asar.py --specs-dir out-spec2\probe-oldset-specs `
  --out out-spec2\app.no-tier3.asar --extracted-dir out-spec2\extracted-no-tier3
```

Cả hai biến thể current (final3, no-tier3-current) và biến thể cũ đều tự kiểm chứng unchanged == stock và 0 mismatch sau build. node --check out-spec2\extracted\background.js (bản final3) đạt exit 0.