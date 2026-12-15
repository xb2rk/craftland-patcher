# Pha Sprites/Assets/Atlas: song song hoá gzip từng item trong .pck + kiểm chứng skip theo lịch sử

Ngày: 2026-12-10. Phạm vi: read-only trên bản cài `Craftland Studio\resources\app.asar` (chunk `js/common~EGD.b50e4727.js`, offset ký tự trong text UTF-8 đã giải mã) và project `D:\Craftland Projects\PlantsVsZombiesFCC` (chỉ đọc `Cache\packages`, `Cache\Atlas`, `Temp\PackageHistory`). Sandbox ghi: `subagents2\atlas-patch\` + báo cáo này. Không đụng Studio đang mở, không sửa bản cài/project gốc. Script trích xuất nền: `extract.py`..`extract5.py` (đọc asar in-memory như `asar_grep.py` mẫu), `inspect_project.py`; bench Node: `bench.mjs`, kết quả `results.json` (pool mặc định) và `results_uv8.json`.

## TL;DR

1. **`SaveOrDelete` không có skip nào theo hash/size/mtime/exists.** Nó chỉ rẽ 3 nhánh: rỗng/null thì `DeleteSync`; path kết thúc `Server` (và không phải server-package ép buộc) thì gom vào `allServerData` để ghi sau; còn lại **luôn** serialize + `WriteFileSync` (VFS qua `Ie.Export`, hoặc protobuf cả gói khi `noExportVFS`/server). Mọi `.pck` được gzip lại từ đầu mỗi lần Run.
2. **`followOldPck` chỉ tái sử dụng *cách gom package + UUID package cũ* từ CSV lịch sử, không tái sử dụng byte/file nào.** Gzip và ghi file vẫn chạy toàn bộ. Bằng chứng mạnh hơn: `Fe.Prepare()` (gọi đầu mỗi `_OnBuild`) **xoá sạch `Cache\packages` và `Cache\statics`** trước khi export, nên file cũ không còn để mà reuse. SHA1 trong CSV chỉ được so ở một nhánh phụ rất hẹp (item không nằm trong `m_pckDict` của lượt này), và SHA1 đó theo code chỉ băm Data của platform đầu tiên (lỗi nhỏ ở `pushPckLet`, xem mục 3).
3. **`packageAtlas` chỉ skip được khâu chuyển đổi PVR** (khi checksum thư mục khớp), còn đóng gói `.pck` thì **không bao giờ skip**: đọc lại 3 file PVR, `SaveOrDelete` x3, mỗi file gzip lại 3 item (material/UIAtlas dùng chung Buffer bị gzip 3 lần).
4. **Benchmark trên payload thật** (parse VFS từ 77 file trên đĩa: 2.340 entry, 165,4 MB chưa nén tính cả trùng lặp theo platform như stock vẫn gzip lặp): gzipSync tuần tự `ALL` ≈ 1,42–1,97 s; async concurrency 4 ≈ 0,53–0,73 s (nhanh ~2,6–3,4×); concurrency 8 với threadpool mặc định 4 không thêm lợi ích, với `UV_THREADPOOL_SIZE=8` xuống 0,37–0,39 s. **Kiểm chứng đạt tuyệt đối: 2.340/2.340 entry của bản song song giải nén giống hệt từng byte với bản tuần tự (và với payload gốc); byte đã nén cũng giống hệt 2.340/2.340** (Node zlib gzip xác định, mtime=0).
5. Patch tối thiểu an toàn: (tầng 1) `Ie.Export` async + gzip song song concurrency 4 *bên trong một lần Export*, lắp ráp index/Position giữ nguyên tuần tự theo đúng thứ tự ResourceList đã sort; truyền `await` qua `SaveOrDelete → saveResoucePackage/packagePckLet/packageAtlas/rewriteServerPackage`. (tầng 2, nhỏ) memo theo Buffer identity cho các Buffer dùng chung (atlas). (tầng 3, tách riêng, rủi ro cao hơn) skip ghi `.pck` cross-run bằng sidecar tự kiểm chứng — bắt buộc kèm thay đổi `Prepare` (bỏ xoá thư mục) + sweep dọn package cũ, và **không** được dựa vào SHA1 của CSV lịch sử.

## 1. SaveOrDelete: điều kiện rẽ nhánh chính xác (không có skip)

Định nghĩa tại `@533901`, chunk `common~EGD.b50e4727.js` (đối chiếu trích xuất thô trong `01_export_class.txt`, `saveOrDelete_ctx0_533901.txt`):

```js
SaveOrDelete(e, t, i = false) {
  if (null != t && t.ResourceList.length > 0) {
    if (!i && e.endsWith("Server"))
      return void this.allServerData.ResourceList.push(...t.ResourceList);
    t.ResourceList.sort((e, t) => e.UUID.localeCompare(t.UUID));
    const o = n.V.Get(u.B); // project service
    if (o.ProjectInfo.noExportVFS || i) {
      let i = UGCResourcePackageData.encode(t).finish();
      i = this.dogzip(i);            // Fe.dogzip: gzipSync, tiền tố magic 8 byte nếu nhỏ hơn
      Be.WriteFileSync(e, i);
    } else Be.WriteFileSync(e, Ie.Export(t));   // VFS: gzipSync từng item
  } else Be.DeleteSync(e);
}
```

Hệ quả đọc theo nhánh:

- **Không hề có** kiểm tra file đích tồn tại, size, mtime, hay SHA1 với file cũ trước khi serialize/gzip/ghi. Chuỗi `if` duy nhất đầu vào là `t != null && ResourceList.length > 0`; ngược lại là `DeleteSync(path)` (xoá file đích nếu có).
- Nhánh `"Server"`: kiểm tra trên **chuỗi path** (`e.endsWith("Server")`), chỉ khi `i=false`. Các file `Cache\packages\<uuid>\Server` vì vậy không bao giờ được ghi tại chỗ ở đây; item được dồn sang `allServerData.ResourceList` (thứ tự push = thứ tự gọi). Sau đó `rewriteServerPackage()` (`@579873` ngữ cảnh) gọi lại `SaveOrDelete(..., t, true)` vào `Cache\packages\<serverUuid>\Server` → đi nhánh protobuf-cả-gói (`Fe.dogzip`), không phải VFS.
- Nhánh protobuf-cả-gói (`noExportVFS || i`): `UGCResourcePackageData.encode(t).finish()` rồi `Fe.dogzip` (`@533673`): `gzipSync`, nếu `gz.length + 8 < raw.length` thì trả `concat(we_magic8, gz)` với `we = [134,251,67,189,0,0,0,0]`; ngược lại giữ nguyên raw. (Bản `dogunzip` đối tác ở ngay sau.)
- Nhánh mặc định (đường nóng của pha này): `Ie.Export(t)` VFS.
- `ResourceList.sort` theo UUID (`localeCompare`) **mutate tại chỗ** và diễn ra trước serialize ở cả hai nhánh ghi. Đây là thứ tự chuẩn mà mọi cơ chế song song/skip phải giữ.

Các caller (đủ 11 vị trí `SaveOrDelete` trong chunk): atlas x3 (`@548887/548944/548993`), `rewriteServerPackage` x1 (`@579873`), `saveResoucePackage` x6 cho Server/Client/Android/Ios/WebGL/NotWebGL (`@580407`…`@580691`). Không có caller nào truyền cờ "skip".

Sau mỗi `SaveOrDelete`, caller gọi `Ye()` (`@589311`) để dựng `FileList`: `Ye` đọc lại **toàn bộ file vừa ghi** (`ReadFileSync`), `StatSync` lấy size, SHA1 base64 của nội dung file làm `SHA1`, trả `{SubFileID, URL, PlatformRequireMask, FileSize, SHA1}` (null nếu file không tồn tại/không phải file). `UseVersionMD5` của package = SHA1 nối các `SHA1` chuỗi của từng file platform. Tức là SHA1 của file đích **có sẵn sau khi đã tốn gzip + ghi + đọc lại** — tiền đề tốt cho tầng-3 skip (mục 7) nhưng hiện không ai dùng để so trước.

### 1.1 Ie.Export và layout VFS (điều phải giữ nguyên khi song song)

`Ie` là object literal tại `@531081` (Export) / `@531508` (dogzip):

```js
Export(e) {
  let t = new be, i = new Ee; i.Write(t); const n = t.Position;
  let r = 0, o = 0, s = [];
  for (let c of e.ResourceList) {
    let e = new Se;
    e.UUID = c.UUID, e.Path = c.Path, e.Type = c.Type,
    e.UnZipLength = c.Data.length,
    e.Data = this.dogzip(c.Data),                       // $.gzipSync đồng bộ
    e.Flags = e.Data == c.Data ? fe.None : fe.Compressed, // so tham chiếu!
    e.Length = e.Data.length, s.push(e), r += e.NeedSpace, o += e.Length;
  }
  const a = n + ve.HeaderSize + o;
  let l = new ve; l.DataChunkSize = o; l.IndexChunkPosition = a; l.IndexChunkSize = r + 4; l.Serialize(t);
  for (let c of s) c.Position = t.Position, t.WriteBytesNoLengthHead(c.Data);
  t.WriteInt32(s.length);
  for (let c of s) c.Serialize(t);
  return t.WriteBytesNoLengthHead(Ee.VFS_MAGIC_END), t.GetUint8Array();
}
dogzip(e) { let t = $.gzipSync(e); return t.length < e.length ? t : e; }
```

Layout (đối chiếu `04_se_ve_header.txt`, `10_be_writer.txt`):

- `Ee.Write`: magic `VFS\0`, `u16 Version=1`, `u16 MiscInfo=0`, `i64 FirstIndexChunkPosition=64`, `i64 EmptySpacePosition=0`, pad 0 đến đủ `HeaderSize=64` byte. `n = t.Position = 64`.
- Mỗi item: entry `Se` giữ thứ tự ResourceList; `dogzip` trả **chính Buffer gốc** nếu gzip không nhỏ hơn → `Flags` được suy từ phép so tham chiếu `e.Data == c.Data` (None=0 nếu giữ nguyên, Compressed=1 nếu thay bằng bản gzip). `r += NeedSpace`, `o += Length`.
- `ve.Serialize` (IDX chunk header, 28 byte: `IDX\0` + u32 DataChunkSize + i64 IndexChunkPosition + u32 IndexChunkSize + i64 NextChunkPosition=0) ghi **tại vị trí 64** (ngay sau header Ee, trước data): `DataChunkSize=o`, `IndexChunkPosition = 64 + 28 + o`, `IndexChunkSize = r + 4`.
- Data blob ghi tuần tự theo `s`: `Position` của từng entry = vị trí tuyệt đối khi ghi (blob đầu tiên ở 92). Sau data: `i32 count`, từng `Se.Serialize` (u32 độ dài + UUID bytes qua `WriteBytes`, u32 Type, u32 Flags, i64 Position, u32 Length, i32 UnZipLength, u32 SpaceLength, i32 độ dài path + trường cố định 128 byte qua `WriteStringFixedLength`), cuối file magic `SFVE`.
- `NeedSpace = 4 + len(uuidBytes) + 4 + 4 + 8 + 4 + 4 + 4 + 4 + 128`.

Điểm bất biến cho patch: **`Position` chỉ phụ thuộc tổng `Length` tích luỹ của các item đứng trước theo đúng thứ tự ResourceList**. Song song hoá gzip vì vậy không được ghi blob theo thứ tự hoàn thành; phải (a) tính xong mọi `Length` theo chỉ số gốc, rồi (b) lắp ráp tuần tự y hệt vòng stock. `Flags` phải giữ đúng phép so tham chiếu (async dogzip phải trả lại đúng object Buffer gốc khi không nén được).

## 2. followOldPck tái sử dụng đến mức nào

Chuỗi gọi: `_OnBuild` (common~E `@317804`) dựng `Q = Temp\PackageHistory\last_<U>.prl.csv` (`U` = `build` cho PGCInternal/prebuild, ngược lại là buildSource như `FERuntime`/`release`/`ItemPackage`), `ee = e.historyPackage || Q` (sentinel `LastBuild` → `Q`), rồi `ue.Export(ee, U, ...)` → `Fe.Export(e,t,...)` (`@534321`) chạy các pha `visit → meshCombine → mergeModel → packScene → visit → atlas → strategy` (`await _("strategy", () => this.packPckStrategies(e, t))` tại `@536074`), trong đó `packPckStrategies` (`@579018`) mở đầu bằng `await this.followOldPck(e, i, n)`, rồi `packagePckLet` cho từng let còn lại, `rewriteServerPackage()`, và ghi CSV mới: `Temp\PackageHistory\<t><timestampISO>.prl.csv` **và** `last_<t>.prl.csv` (cột `Package,UUID,Type,SHA1,Size,Dynamic,Reason`). Project mẫu hiện có 439 file / 82,4 MB trong `Temp\PackageHistory` — bản timestamp không bao giờ được dọn; `last_FERuntime.prl.csv` có 1.676 dòng item.

### 2.1 followOldPck (định nghĩa `@583159`; thân đầy đủ trong `03_saveResouce_followOld.pretty.txt`)

```js
async followOldPck(e, t, i) {          // e=path CSV cũ, t=records[], i=downloads[]
  if (Be.ExistsSync(e)) {
    r = CsvToJson(ReadFileSync(e, "utf8"), { hasDescription: false });
    o = new Map(); s = new Set(); a = new Set();
    for (row of r) {
      if (a.has(row.UUID)) continue; a.add(row.UUID);          // UUID trùng: dòng đầu thắng
      o.has(row.Package) || o.set(row.Package, { uuid: row.Package, cfg: $e,
        datas: { Client: Ge(...), Server: Ge(...), Android: ..., IOS: ..., WebGL: ..., NotWebGL: ... },
        dynamic: true });
      pkg = o.get(row.Package); n = this.m_pckDict.get(row.UUID);
      if (null == n) { g = Ve.FindGFile(row.UUID); g && (n = this.m_pckDict.get(g.nsResourceId)); }
      if (n) { /* ĐƯỜNG CHÍNH */ ... }
      else   { /* ĐƯỜNG PHỤ */ ... }
    }
    for ([key, pkg] of o) { /* có item đường-chính? */ t2 && this.saveResoucePackage(pkg, i); }
  }
}
```

- `$e` (`@589871` vùng định nghĩa cfg): `{ name: "Recorded", platforms: ["Client","Server","Android","IOS","WebGL","NotWebGL"] }`. `Ge(name,uuid)` (`@587394`): `UGCResourcePackageData` rỗng mới (Name=UUID=Package cũ, Platform=Any, Version 1.0.0).
- **Đường chính** (`n` tìm thấy trong `m_pckDict` — tức resource đã được pac trong pha visit của lượt *này*): đẩy các platform item hiện tại `n[p]` vào `pkg.datas[p]` cho mọi platform trong `$e.platforms`; `updatePckLetInfo`; `m_pckDict.delete(n.uuid)` để `packagePckLet` không gom lại lần nữa; push record `{Package: pkg.uuid, UUID, Type: n.restype, Size: n.size, Dynamic: n.dynamic, SHA1: n.sha1}`. **SHA1/Size của dòng CSV không bị so ở đường này** — item đổi nội dung vẫn vào package cũ (đúng mục đích: chỉ giữ cách gom + UUID package ổn định).
- **Đường phụ** (`n == null` sau cả tra trực tiếp lẫn qua `FindGFile(UUID).nsResourceId`): thêm `UUID` vào tập `s`; `FindGFile(UUID)`, thất bại thì thử `FindGFile(Ue(UUID))` (bỏ tiền tố tới dấu `.` đầu tiên) và chỉ chấp nhận nếu `nsResourceId == UUID` gốc. Tìm thấy gfile + có `gfileTypeToPckMap` → `o = pushPckLet("skip", cfg, await pacPcklet(cfg, gfile))` (pac mới toàn bộ platform), rồi **`o.sha1 != row.SHA1` → `Reason="removed no refer"`, push nguyên dòng cũ vào records, vứt bỏ item**; khớp → đẩy vào package cũ, record `Reason="inherit"`. Không tìm thấy gfile → `Reason="removed no resource"`. Gfile có nhưng type không có trong map → im lặng, không record, item biến mất.
- **Cuối vòng**: package cũ chỉ được `saveResoucePackage` khi tồn tại ít nhất một item **đường-chính** (`!s.has(item.UUID)`) trong bất kỳ platform list nào. Package toàn item đường-phụ (kể cả "inherit") thì **không được lưu** — item đã pac lại cũng bị bỏ theo. (Lỗ hổng âm thầm nên ghi nhận; có thể là chủ ý vì đường phụ chỉ là lưới an toàn, nhưng record vẫn ghi "inherit".)
- Nếu file CSV không tồn tại: toàn bộ hàm no-op, mọi item đi đường let mới. Không có try/catch quanh `CsvToJson` — CSV hỏng/truncated sẽ throw thẳng lên `packPckStrategies`/Export.

`saveResoucePackage(pkg, downloads)` (`@580281`): `Me(pkg)` trước (`@586562`: fan-out Client → Android/IOS/WebGL và NotWebGL → Android/IOS khi các platform đích trống, xoá `Client` sau fan-out, v.v.), `EnsureDir Cache\packages\<uuid>`, `SaveOrDelete` x6, rồi `Ye` từng platform để dựng `FileList` (`Android/Ios/WebGL/NotWebGL/Client` vào `s` kèm `PlatformRequireMask`, `Server` vào `downloads`), `UseVersionMD5 = SHA1(concat các SHA1-file)`, package item (client) `DownloadPriority = dynamic ? 1 : 0`; nếu dynamic còn đẩy bản đã strip `Data=undefined` vào `BuildinPackages`. Lưu ý `Ye` đọc file **sau** khi đã ghi xong ở cùng hàm.

`packagePckLet` (phần còn lại, `@582986` vùng): sort item theo `size` giảm dần (`size` = trung bình độ dài Data qua các platform có item, do `qe()` tính trong `pushPckLet`); chia bucket `ze = 5_000_000` byte; hai lượt dynamic-trước/static-sau; package mới `He(name, cfg)` có `uuid = name + "_" + GenerateID()` — **UUID mới mỗi lượt build** (chỉ package theo lịch sử mới có UUID ổn định); record được push cho từng item trước khi gom platform.

### 2.2 pushPckLet và ý nghĩa thật của SHA1

`pushPckLet(name, cfg, item)` (`@578760` vùng, `06_pushPckLet.pretty.txt`): tạo `s = SHA1`, duyệt `cfg.platforms`:

```js
o.uuid ? (o.uuid != i.UUID && console.error(...)) : (o.uuid = i.UUID, s.update(i.Data), o.restype ||= ...)
```

Vì `o.uuid` được set ở platform đầu tiên không-null, biểu thức `s.update(i.Data)` **chỉ chạy cho platform đầu tiên đó**; các platform sau (uuid đã khớp) không được băm. Hệ quả: `o.sha1` (base64) = SHA1(Data của platform đầu tiên của item) — với Platformed là Android PVR, với Common là Client. Nó **không** phải fingerprint toàn item: thay đổi chỉ ở IOS/WebGL Data mà Android giữ nguyên sẽ cho SHA1 cũ. `size` (`qe`) thì là trung bình qua các platform — cũng không phải tổng. Đây là lý do không thể dùng cột SHA1 của CSV làm khoá skip cho cả package (mục 7), và là một lỗi tiềm ẩn độc lập ở đường phụ của `followOldPck` (so SHA1 một-platform với CSV cũng một-platform nên tự nhất quán, nhưng logic "inherit" mù với thay đổi platform sau).

`pacPcklet(cfg, gfile)` (`@542324`): `for platform of cfg.platforms: i[platform] = await pacItem(gfile, platform)` — pac lại từ đầu mỗi lần được gọi (đường phụ gọi lại `pacItem` cho từng platform dù item có thể đã từng được pac? Không: đường phụ chỉ tới khi không có trong `m_pckDict`).

### 2.3 Prepare xoá thư mục: reuse file là không thể trong thiết kế hiện tại

Ngay trước `pushPckLet` là `Prepare(e,t,i,o)` (`@577xxx`, `08_before_pushPckLet_delete.txt`): dựng `allServerData`, rồi

```js
d.ik.DeleteDirectory(JoinPath(CurrentProjectFolder, "Cache", "statics"));
d.ik.DeleteDirectory(JoinPath(CurrentProjectFolder, "Cache", "packages"));
```

`_OnBuild` gọi `ue.Prepare(ce, le, de, Ce)` trong chuỗi Prepare của mọi exporter đầu mỗi lần Build. Vậy tại thời điểm `saveResoucePackage` chạy, `Cache\packages` là thư mục trống mới tạo — `Ye` sau ghi luôn thấy file vừa ghi, và bất kỳ ý tưởng "skip nếu file cũ khớp" nào cũng vô nghĩa nếu không sửa `Prepare` trước. `Cache\Atlas` thì **không** bị xoá (atlas dir ổn định theo resourceId) — skip cho atlas không vướng điểm này.

Kết luận mục này: followOldPck tiết kiệm được việc *gán lại package mới* (ổn định UUID cho các package cũ, hữu ích cho download identity/cache phía client), nhưng **không tiết kiệm** gzip, serialize, ghi file, hay đọc lại file của `Ye`. Phần tốn đã đo ở B-export (dogzip ~9,6% thời gian bận, gồm followOldPck→saveResoucePackage 208 mẫu writeSync) vẫn trả đủ mỗi warm Run.

## 3. packageAtlas: khi nào bỏ qua, khi nào đóng gói lại toàn bộ

`buildAtlas()` (`@546584`): `await BuildAtlases()`, lấy `GetUsingAtlas()`, rồi `for (n of t) { await this.packageAtlas(n); ...preview... }` — **tuần tự từng atlas**.

`packageAtlas(e)` (`@548403`, `02_buildAtlas_packageAtlas.pretty.txt`):

- `o = Cache\Atlas\<resourceId>`, `s = merged_image.png`. Thiếu `s` → log error + return (đây là đường bỏ qua duy nhất, và là lỗi chứ không phải skip).
- `a = BC(o)` (snapshot checksum thư mục, helper nhập từ module khác — implementation không nằm trong chunk này), `l=false`; `l = true` khi `e.textureFileInfo != S.v(s)` (file-info của texture khác giá trị hiện tại của `merged_image.png`) **hoặc** `zZ(a, "\merged_image.png")` (checksum đã lưu lệch với file hiện tại).
- `await f(a, "Android"); await f(a, "WebGL"); await f(a, "Ios")` trong đó `f` chỉ gọi chuyển đổi PVR `H0(o, platform, "merged_image.pvr", s, ...)` khi `l || zZ(a, "\<platform>\merged_image.pvr")`. Tức **PVR được tái chuyển đổi toàn bộ 3 platform khi `l=true`, hoặc từng platform lệch checksum; nếu cả 4 kiểm tra đều khớp thì không chuyển đổi gì** — đây là skip thật sự duy nhất của pha atlas, nằm ở tầng chuyển đổi dưới `.pck`.
- Sau đó **vô điều kiện**: `c = We(e, o)` (`@587823`): mỗi platform `p()` đọc `Be.ReadFileSync(JoinPath(o, plat, "merged_image.pvr"))`, dựng `UGCResourcePackageData` 3 item `[Material(Data=a), UIAtlas(Data=c), Texture2D(Data=pvr)]` với `a`/`c` là **cùng một Buffer object** dùng cho cả 3 platform; rồi `SaveOrDelete(Android.pck)`, `SaveOrDelete(Ios.pck)`, `SaveOrDelete(WebGL.pck)`; `Ye` x3; `UseVersionMD5` như packages; cuối hàm `(0,v.Cd)(o, s)` persist checksum (vô điều kiện khi tới được đây).

Vậy atlas không đổi (warm Run) vẫn trả: đọc 3 PVR (~4,2 MB Android/WebGL, ~1,9 MB IOS ở project mẫu), gzip 9 item (texture PVR gần như không nén được nhưng gzipSync vẫn thử toàn bộ), ghi 3 file pck, đọc lại 3 file để băm. Project mẫu: 7 atlas × 3 file × 3 item = 63 item atlas, 68,6 MB chưa nén trong tổng bench.

## 4. Benchmark Node (sandbox)

File: `bench.mjs` (chạy lại: `node bench.mjs`; biến thể threadpool: `$env:UV_THREADPOOL_SIZE='8'; node bench.mjs`). Node v26.12.1 trên máy này (28 logical cores). Writer/Header/Se/ve/dogzip trong bench chép đúng semantics mục 1.1 (LE, `WriteBytes` có u32-length, `WriteStringFixedLength` 128, Flags bằng so tham chiếu, `dogzip` trả Buffer gốc khi gzip không nhỏ hơn). Bản async dùng `zlib.gzip` callback (promisify) + giới hạn concurrency theo chỉ số, `datas[i]` lưu theo đúng vị trí gốc, lắp ráp dùng chung một hàm `assemble()` với bản tuần tự.

**Payload thật:** parse VFS bằng parser độc lập (`parseVFS` trong bench) trên các file đã có trong `Cache\packages\*` + `Cache\Atlas\*\*.pck` của PlantsVsZombiesFCC, giải nén các entry Compressed để lấy `Data` gốc từng item. Parser tự kiểm chứng trên cả 77 file: magic cuối `SFVE` và `consumedEnd == fileLen` đều đúng 77/77, `UnZipLength` khớp sau gunzip — chứng tỏ hiểu layout là chính xác. Server protobuf file (không phải VFS) bị loại khỏi tập payload, đúng với phạm vi `Ie.Export`. Tập `ALL` = mọi entry của mọi file VFS (2.340 entry, 165,4 MB chưa nén) — đây chính là tổng công việc dogzip mà stock phải làm trong một lần export của project này, vì cùng một item xuất hiện ở nhiều platform file là các lần `Ie.Export` riêng biệt trong stock. Ngoài ra đo riêng file đơn lớn nhất (`AutoPlatformed_HPmLVogD\WebGL`: 10 item, 5,48 MB) và đoạn dogzip-thuần (không kể assembly/copy của Writer) để tách bạch.

Kết quả (full Export trên `ALL`, xuất 38,28 MB; hai lượt chạy mặc định + một lượt `UV_THREADPOOL_SIZE=8`, ghi trong `results.json`/`results_uv8.json`):

| Chế độ | Full Export ALL (ms) | Dogzip-only ALL (ms) | File đơn lớn nhất (ms) |
|---|---|---|---|
| Tuần tự `gzipSync` (stock) | 1.420–1.974 | 1.631–1.720 | 12–24 |
| Async concurrency 4 | 531–726 | 477–555 | 4–8 |
| Async concurrency 8 (pool mặc định 4) | 556–655 | 515–568 | 4–7 |
| Async concurrency 8 (`UV_THREADPOOL_SIZE=8`) | 372–387 | 352 | 5–7 |

Đọc kết quả:

- Concurrency 4 (pool mặc định) nhanh hơn tuần tự ~2,6–3,4 lần trên dogzip-only, ~2,2–3,2 lần trên full Export (assembly copy là phần tuần tự còn lại). Tiết kiệm tuyệt đối ~**1,0–1,2 s** cho cỡ project này, cộng thêm renderer không còn bị block bởi gzipSync (main thread rảnh cho progress/UI trong lúc chờ pool).
- Concurrency 8 **không** hơn 4 khi threadpool mặc định 4 (vẫn bị libuv queue chặn ở 4 worker) — đặt limit 8 một mình trong chunk không có tác dụng nếu không nâng pool ở tầng khởi động process. Với pool 8 thì par8 nhanh hơn par4 ~1,5 lần nữa.
- Đa số các file `.pck` lẻ rất nhỏ (nhiều file 1–10 item, vài trăm KB đến vài MB): song song *trong một file* cho lợi ích nhỏ ở các file 1–3 item (atlas có đúng 3 item/file, item texture chi phối thời gian). Lợi ích lớn đến từ việc mọi lần Export đều thoát khỏi block main-thread và tổng thời gian của pha strategy giảm như số `ALL` cho thấy, vì các Export vẫn nối tiếp nhau nhưng mỗi Export nhanh hơn.

**Kiểm chứng đúng đắn (đạt tuyệt đối, không phải tương đối):**

- Mọi output (seq, par4, par8, cả hai lượt chạy) parse sạch: count/magic cuối/consumed-end khớp, meta (UUID/Path/Type/Flags/UnZipLength) từng entry khớp ResourceList gốc theo chỉ số.
- SHA256 của bytes giải nén từng entry: bản song song **giống hệt bản tuần tự ở 2.340/2.340 entry** và giống hệt payload gốc trích từ đĩa (0 problem).
- Mạnh hơn yêu cầu: **byte đã nén cũng giống hệt 2.340/2.340** giữa seq/par4/par8 (và giữa hai lần seq liên tiếp) — Node zlib `gzipSync`/`gzip` dùng mtime mặc định 0 và cùng mức nén, nên đầu ra xác định bit-for-bit. Với hot-patch thì đây là tiêu chuẩn nghiệm thu khả thi: sau vá, mọi `.pck` phải byte-identical với stock trên cùng trạng thái project copy (ngoại trừ khác biệt thứ tự GraphData ở tầng khác, không liên quan các file này).

Giới hạn: bench là Node độc lập, không phải Electron renderer đang mở Studio; số ms tuyệt đối mang tính chỉ dẫn, tỷ lệ và tính xác định là kết quả vững. `ALL` gộp mọi file thành một lần Export là phép đo *tổng công việc* — công bằng vì stock cũng tuần tự qua từng file, nhưng latency từng file nhỏ được trình bày riêng ở trên.

## 5. Đề xuất patch tối thiểu cho chunk (tầng 1: song song trong Ie.Export)

Nguyên tắc: chỉ đổi `Ie.dogzip` thành async + thêm giới hạn đồng thời, giữ nguyên mọi thứ còn lại (sort ở SaveOrDelete, Se/ve/Ee, assembly, Ye). Điểm chạm và chuỗi `await` bắt buộc:

1. `@531508` — thay thân `dogzip` bằng bản callback (không cần thêm import, `$` đã là zlib):
   `dogzip(e){ return new Promise((res,rej)=>{ $.gzip(e,(err,t)=> err?rej(err):res(t.length<e.length?t:e)); }); }`
   `zlib.gzip` callback mặc định dùng cùng options với `gzipSync` (mức nén mặc định, mtime 0) nên byte-identical như bench đã chứng minh.
2. `@531081` — `Export(e)` thành `async Export(e)`: pha 1 tính `datas[]` bằng pool tại chỗ giới hạn 4 theo chỉ số (`out[i] = await dogzip(list[i].Data)`, không ghi theo thứ tự hoàn thành); pha 2 giữ nguyên từng dòng stock nhưng dùng `datas[i]` thay cho `this.dogzip(c.Data)`. `Flags` tiếp tục suy từ `datas[i] === c.Data`. Không đổi `r/o/Position` — chúng tính từ `datas` theo thứ tự gốc.
3. `@533901` — `SaveOrDelete` thành `async`: nhánh VFS `Be.WriteFileSync(e, await Ie.Export(t))`; nhánh protobuf giữ `this.dogzip` đồng bộ của Fe (một lần gzip cả gói, không song song được — async hoá tuỳ chọn, xem ghi chú dưới) hoặc đổi sang bản callback tương ứng nếu muốn nhất quán.
4. Truyền await qua mọi caller: `packageAtlas` (`await` 3 lời gọi), `saveResoucePackage` → `async`, mỗi `SaveOrDelete` một `await` **tuần tự** (giữ thứ tự push vào `allServerData` và thứ tự Ye đọc file như stock), `packagePckLet` → `async` + `await this.saveResoucePackage(s, r)` trong vòng bucket, `packPckStrategies` → `await this.packagePckLet(...)` và **đổi `this.rewriteServerPackage();` thành `await this.rewriteServerPackage();`** (điểm dễ sót nhất: hiện tại an toàn vì thân hàm đồng bộ; khi SaveOrDelete async mà không await thì các bước sau có thể đọc file chưa ghi xong), `followOldPck` vòng cuối → `await this.saveResoucePackage(...)` (hàm đã async). `rewriteServerPackage` tự nó đã async: chỉ cần await ở lời gọi và bên trong nó `await this.SaveOrDelete(..., true)`.
5. Concurrency cố định **4** (khớp threadpool mặc định của Electron/libuv; 8 chỉ có ích nếu launcher đặt `UV_THREADPOOL_SIZE>=8` trước khi process khởi động — đặt `process.env` trong chunk gần như chắc chắn quá muộn vì pool khởi tạo ở job async đầu tiên của renderer). Không dùng worker_threads ở tầng này (độ phức tạp/phần mềm đóng gói không xứng).

Tầng 2 (rẻ, làm kèm nếu muốn): memo theo identity ở tầng Fe — `WeakMap<Buffer, Promise<Buffer>>` set đồng bộ trước khi await, clear ở đầu `Fe.Export`. Ăn được các Buffer dùng chung vật lý: material/UIAtlas của atlas (3 platform dùng chung 2 Buffer — nhưng đây là item nhỏ so với texture 4 MB, lợi ích thời gian ít), và các item Server/Client dùng chung object (đã tránh gzip ở nhánh Server divert, chỉ còn confidence). Rủi ro mutate: Data bị thay sau khi memo (đường dynamic strip `e.Data = void 0` trong `saveResoucePackage` diễn ra sau khi ghi của chính package đó; các package khác không dùng chung item nhờ `m_pckDict` dedupe) — vẫn nên clear memo sau pha strategy để đóng kín rủi ro.

Tuỳ chọn song song *giữa các file* (ngoài tầng 1): `packageAtlas` chỉ có 3 file độc lập không chia sẻ mutation nào (Ye đọc sau khi cả 3 xong) nên `await Promise.all` 3 lời gọi là an toàn và giúp atlas (3 item/file, texture chi phối) — nên làm. `saveResoucePackage` 6 platform thì **không** nên Promise.all mù: nhánh Server push vào `allServerData` theo thứ tự gọi, và `UseVersionMD5`/thứ tự PackageList sẽ xáo trộn theo thứ tự hoàn thành; muốn song song phải giữ Server xử lý tuần tự trước và gom kết quả theo thứ tự cố định — để sau, khi đã có số đo tầng 1 trong Studio thật.

## 6. Điều kiện skip .pck theo SHA1 an toàn (tầng 3 — tách đợt, không gộp với tầng 1)

Skip cross-run cho `.pck` **không thể** dựa vào CSV lịch sử, vì: (a) `Prepare` xoá `Cache\packages` mỗi Build; (b) SHA1 trong CSV chỉ băm một platform; (c) CSV là đầu ra của lượt trước, không tự kiểm chứng được file trên đĩa hôm nay. Thiết kế an toàn tối thiểu:

- **Bỏ xoá thư mục ở `Prepare`** cho `Cache\packages` (giữ nguyên xoá `Cache\statics` nếu còn dùng), và thêm **sweep cuối `packPckStrategies`**: tập UUID package được tham chiếu trong lượt này (từ `downloadTemplate.PackageList` + server package) — xoá mọi thư mục con còn lại dưới `Cache\packages`. Thư mục trùng không được sweep sẽ tích luỹ (package let mới có UUID ngẫu nhiên mỗi lượt), nên sweep là phần bắt buộc, không phải tuỳ chọn. Atlas dir có UUID ổn định theo resourceId nên không cần sweep tương ứng (hoặc sweep theo `usingAtlas`).
- **Sidecar tự kiểm chứng** cạnh mỗi file đích (`<file>.fp.json`, ghi sau khi ghi file thành công): `{ v: 1, inFp, outSha1, outSize }` với `inFp = SHA1(base64)` trên danh sách item **đã sort theo UUID** ở SaveOrDelete: nối theo từng item `lenPrefix(UUID) + UUID + Type + Path + lenPrefix(Data) + Data`. `outSha1/outSize` lấy từ `Ye` ngay sau ghi (đã có sẵn trong caller).
- **Cổng skip** (trong `SaveOrDelete`, trước serialize): tính `inFp` nếu file đích tồn tại; đọc sidecar; chỉ skip khi đủ cả: sidecar parse được và `v` khớp phiên bản thuật toán hiện hành, `inFp` khớp, và **`Ye`-hash của file hiện có** (đọc + SHA1 file đích, chính là việc `Ye` đã làm sau ghi ở stock) bằng `outSha1` và size bằng `outSize`. Thiếu bất kỳ điều gì → đi đường stock toàn phần (fail-safe). Nếu Export/serialize/gzip-level thay đổi làm output khác, `outSha1` lệch → tự động ghi lại; tăng `v` khi đổi thuật toán `inFp`.
- Chi phí khi hit: đọc+băm file đích (~43 MB tổng outputs ở project mẫu, việc mà stock cũng trả ở `Ye` sau ghi) + băm inputs một lần (~165 MB SHA1, nhanh hơn gzip nhiều lần). Chi phí khi miss: thêm `inFp` rồi vẫn ghi như stock. Lợi ích kỳ vọng khi không đổi asset: bỏ gần hết gzip+ghi của pha này; với project mẫu cỡ ~0,5 s (sau tầng 1) nữa — lợi ích tăng tuyến tính theo MB của project, nên đáng làm ở project lớn hơn, nhưng **rủi ro thay đổi hành vi thư mục của `Prepare`/sweep là lý do tách thành đợt riêng có nghiệm thu riêng**.

Rủi ro nếu lịch sử CSV cũ/hỏng (áp dụng cho cả thiết kế hiện tại lẫn tầng 3):

- CSV mất: `followOldPck` no-op an toàn (toàn bộ vào let mới). CSV hỏng cú pháp: `CsvToJson` throw → cả Export chết (không có try/catch) — vá rẻ nên kèm theo: bao toàn thân `followOldPck` bằng try/catch, lỗi thì log + return (rơi về đường let mới). Đây là thay đổi độc lập, rủi ro thấp, nên đi cùng tầng 1.
- CSV cũ với SHA1 sai ở đường phụ → item bị vứt âm thầm ("removed no refer") — lỗi sẵn có của stock, không phải do patch; tầng 3 không đọc CSV nên không khuếch đại lỗi này. Sửa gốc (băm đủ platform trong `pushPckLet`) sẽ làm mọi SHA1 CSV từ lượt trước mismatch ở lượt đầu sau vá — chỉ ảnh hưởng đường phụ hẹp, item đường-chính không bị ảnh hưởng; vẫn nên quýnh giá trước khi bật vì có một lượt Run mà các item đường-phụ có thể bị loại.
- Sidecar cũ từ thuật toán khác: bị chặn bởi trường `v`. File đích bị sửa tay/kill giữa chừng: bị chặn bởi `outSha1`. Package bị bỏ khỏi lượt này: bị sweep dọn. Hai lượt Export chạy song song (không phải mô hình của Studio) nằm ngoài phạm vi.

## 7. Nghiệm thu khuyến nghị cho mỗi tầng (trên bản copy project trong temp)

1. `node --check` chunk đã vá; chạy đúng phiên bản chunk/hậu tố băm kỳ vọng, dừng nếu Studio đang chạy (như cảnh báo chung trong export-loading-design).
2. Tầng 1: export stock vs patched trên cùng trạng thái copy — **byte-compare từng file** trong `Cache\packages` + `Cache\Atlas\*\*.pck` (kỳ vọng identical như bench), đối chiếu thêm bằng parser VFS độc lập (entry meta + SHA256 giải nén). Chạy 3 vòng warm Run: đo thời gian `resourceExport` và kiểm tra log không có lỗi đọc file/mất resource mới.
3. Tầng 2: giữ nguyên nghiệm thu tầng 1 (memo không được đổi một byte nào).
4. Tầng 3: vòng 1 ghi đủ sidecar; vòng 2 không sửa gì → xác nhận không file `.pck` nào đổi mtime và sidecar khớp, game vào chơi được; sửa đúng một texture/material → chỉ package chứa nó (và file atlas liên quan nếu là sprite) bị ghi lại, các file khác giữ nguyên mtime; cắt điện giả lập bằng cách sửa tay một byte trong một `.pck` cũ → vòng sau tự ghi lại đúng file đó.

## 8. Ước lượng lợi ích (project PlantsVsZombiesFCC, warm Run không sửa asset)

- Stock: dogzip đồng bộ của resourceExport ≈ 1,4–1,7 s chặn renderer (khớp với B-export: dogzip inclusive ~335 mẫu ≈ 9,6% bận trong cửa sổ profile).
- Tầng 1 (par4): xuống ~0,5 s, tiết kiệm ~**1,0–1,2 s** tường và renderer không treo trong lúc gzip. Đây là phần lớn lợi ích đo được của toàn pha này; phần còn lại của export (cloneDeep, encode, FEUserLevelData gzip ở `zipContentData`, PVR chuyển đổi khi đổi asset) nằm ngoài phạm vi báo cáo này.
- Tầng 3 (skip): thêm ~0,3–0,5 s ở cỡ project này (từ chối gzip phần còn lại, đổi lấy băm kiểm chứng), lớn dần theo MB — cân nhắc sau khi tầng 1 đã có số đo trong Studio thật.

## 9. File trong sandbox

- `extract.py` … `extract5.py` + các bản dump `01_*.txt` … `10_*.txt` (raw + `.pretty.txt`): trích xuất read-only từ app.asar tại các offset đã dẫn.
- `inspect_project.py`: thống kê `Cache\packages` / `Cache\Atlas` / `Temp\PackageHistory` của project mẫu.
- `bench.mjs`: parser VFS + Export tái hiện trung thực + benchmark seq/par4/par8 + kiểm chứng từng entry. Chạy: `node bench.mjs` (mặc định), `$env:UV_THREADPOOL_SIZE='8'; node bench.mjs` (pool 8).
- `results.json`, `results_uv8.json`: manifest 77 file VFS + timings + kết quả kiểm chứng.

Không có thay đổi nào được áp lên bản cài hay project gốc; toàn bộ patch ở trên là đề xuất, chưa áp dụng.