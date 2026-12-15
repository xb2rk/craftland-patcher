# Tier-3 EGD diff analysis: Prepare / sidecar .fp.json / skip

Ngày phân tích: 2026-12-11. Phạm vi ghi: file này và `specs/tier3-egd.spec.json`. Không sửa bản cài, project gốc, hay file nguồn nào khác. Đọc project QA chỉ để đối chiếu mtime/nội dung sidecar (read-only).

```text
Stock asar backup : C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-d3105967
  sha256 d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bda3679dc (khớp tiền tố d3105967bad905d2)
Chunk stock (leaf js/common~EGD.b50e4727.js) : offset trong asar 9654853, size 3527942 B, data_base 36848
  trích bằng đúng parser trong build_combined_asar.py (struct <IIII ở đầu file, aligned = ceil(jsonLen/4)*4,
  data_base = 16 + aligned, blob = raw[data_base+offset : +size])
  sha256 = 6209f7533296e3f575b616290200fe0dee05814dc6c9aaae73ac01bbf981fda3, 3527293 ký tự UTF-8
Chunk Tier-3        : _patch-sources\asar-patches\tier3\common~EGD.b50e4727.js
  3530421 B / 3529772 ký tự, sha256 aa83fb20a135a75ca08dc68f05ce88c4357495c836002320fad7abefdd3814a0
Delta               : +2479 byte = +2479 ký tự. Trong đó +2478 nằm ở vùng Fe/Ie (stock ~530878..~585000,
                      sau đó shift hằng định +2478 tới gần cuối file) và +1 ký tự CR ở dòng cuối
                      (stock "}]);\n//# sourceMappingURL=..." -> Tier-3 "}]);\r\n//# ..." trước sourceMappingURL).
```

Phương pháp diff: common-prefix theo ký tự = 530878 (điểm bắt đầu đúng tại `Export(e){` của Ie); sau vùng Fe/Ie, alignment theo shift +2478 khớp liên tục (kiểm tra tại 585000..604000 và các probe mỗi 200000 ký tự tới cuối file, shift đều 2478); token-diff (difflib trên token, vùng stock 528000..605000) cho đúng các hunk liệt kê ở mục 1, ngoài ra không có opcode thay đổi nào khác trong vùng, và đuôi file chỉ khác 1 ký tự CR nói trên. Các offset dưới đây là offset ký tự trong text UTF-8 đã giải mã của từng bản.

## 0. Đặc tả đã chọn: kind=replacements (12 replacements)

File đích `_patch-sources\asar-patches\specs\tier3-egd.spec.json` trước đây chứa một spec `replace_file` (`id: tier3-egd`, 365 B, trỏ blob Tier-3 rời). Bản ghi lần này thay thế nó theo nhiệm vụ hiện tại: `id: atlas-tier3-egd`, `kind: replacements`, 12 cặp `find/replace/count=1` theo đúng quy ước của các spec anh em trong cùng thư mục (cache-server, mesh-parallel, scene-cow-p1, scene-gzip-stash-p2, warn-off).

Lý do chọn `replacements` thay vì `replace_file`:

- Tổng văn bản thay thế nhỏ: tổng `find` 2395 ký tự + tổng `replace` 4874 ký tự = 7269 ký tự, xa dưới ngưỡng 30 KB.
- Mọi `find` đều là neo duy nhất trong EGD stock (kiểm chứng bằng máy: `count == 1` cho cả 12 neo trên stock gốc và tại thời điểm áp tuần tự), neo bám theo tên hàm/đường dẫn literal nên đọc và soát tay được từng hunk.
- Tự kiểm chứng đạt bit-exact: áp 12 replacements vào EGD stock trích từ backup tái tạo đúng Tier-3 blob (3530421 B, sha256 `aa83fb20a135a75ca08dc68f05ce88c4357495c836002320fad7abefdd3814a0`), và đọc lại spec từ đĩa rồi áp lại lần nữa vẫn khớp tuyệt đối. Chi tiết ở mục 8.

`replace_file` chỉ nên quay lại dùng nếu ở lần cập nhật Studio tới, một neo nào đó không còn duy nhất hoặc tổng thay thế vượt ngưỡng (xem checklist mục 7).

## 1. Bản đồ thay đổi theo hàm

Stock offset lấy theo bản stock, Tier-3 offset theo bản Tier-3. Chỉ các hàm/hunk dưới đây thay đổi; mọi thứ còn lại trong chunk (Ee/Se/ve/be writer, `Fe.dogzip`/`dogunzip`, `We` dựng atlas data, `Ye` đọc file sau ghi, `pushPckLet`, `pacPcklet`/`pacItem` và các `pac*`, các pha visit/mergeModel/packScene ở `Fe.Export`) giữ nguyên từng ký tự ngoài các hunk này và đuôi CRLF.

| # | Hàm / vị trí (stock@ -> Tier3@) | Loại thay đổi |
|---|---|---|
| R1 | `Ie.Export` 530878 -> 530884, kèm `Ie.dogzip` 531508 -> 531720 | `Export` thành `async`, gzip song song 4 worker theo chỉ số gốc; `dogzip` sync -> Promise bọc `$.gzip` callback |
| R2 | `Fe.SaveOrDelete` 533901 -> 534162 | Thành `async`; thêm tính fingerprint `_inFp`, cổng skip đọc sidecar, ghi sidecar sau khi ghi file, xoá sidecar ở nhánh rỗng |
| R3 | `Fe.packageAtlas` 548403 -> 549979 (định nghĩa `async` sẵn từ stock) | Thêm `await` trước 3 lời gọi `SaveOrDelete` (Android.pck / Ios.pck / WebGL.pck) |
| R4 | `Fe.Prepare` 577209 -> 578803 | Bỏ 2 dòng xoá `Cache\packages`; chỉ còn xoá `Cache\statics` |
| R5 | `Fe.packPckStrategies` 579018 -> 580526 (đầu hàm) | Thêm `await` trước `packagePckLet` và trước `rewriteServerPackage()` |
| R6 | Cuối `packPckStrategies`, ngay trước `rewriteServerPackage` (Tier3@582026) | Thêm khối sweep dọn thư mục package không còn được tham chiếu trong `Cache\packages`, bọc try/catch |
| R7 | Trong `Fe.rewriteServerPackage` 579614 -> 582026 (`async` sẵn từ stock) | Thêm `await` trước `SaveOrDelete(..., "Server", !0)` |
| R8 | `Fe.saveResoucePackage` 580281 -> 582705 | Thành `async`; thêm `await` trước cả 6 lời gọi `SaveOrDelete` (Server, Client, Android, Ios, WebGL, NotWebGL) |
| R9 | `Fe.packagePckLet` 582561 -> 585027 | Thành `async` |
| R10 | Cuối `Fe.packagePckLet` | Thêm `await` trước `this.saveResoucePackage(s, r)` trong vòng lặp bucket |
| R11 | `Fe.followOldPck` 583159 -> 585631, vòng cuối gọi tại 584744 -> 587222 | Thêm `await` trước `this.saveResoucePackage(e[1], i)` (điểm gọi duy nhất trong hàm này bị đổi) |
| R12 | Cuối file, trước `//# sourceMappingURL=common~EGD.b50e4727.js.map` | `\n` -> `\r\n` (1 ký tự CR), không đổi ngữ nghĩa; bắt buộc giữ để tái tạo đúng hash blob |

### 1.1 Ie.Export + Ie.dogzip (Tier-1, song song hoá gzip)

Stock (`Ie` là object literal `let Ie=new class{...}`):

```js
Export(e){ let t=new be, i=new Ee; i.Write(t); const n=t.Position; let r=0,o=0,s=[];
  for(let c of e.ResourceList){ let e=new Se; e.UUID=c.UUID, e.Path=c.Path, e.Type=c.Type,
    e.UnZipLength=c.Data.length, e.Data=this.dogzip(c.Data),            // $.gzipSync đồng bộ
    e.Flags=e.Data==c.Data?fe.None:fe.Compressed, e.Length=e.Data.length,
    s.push(e), r+=e.NeedSpace, o+=e.Length } ...assembly/struct giữ nguyên... }
dogzip(e){ let t=$.gzipSync(e); return t.length<e.length?t:e }
```

Tier-3:

```js
async Export(e){ let t=new be, i=new Ee; i.Write(t); const n=t.Position; let r=0,o=0,s=[];
  const _l=e.ResourceList, _d=new Array(_l.length); let _nx=0;
  const _w=async()=>{ while(_nx<_l.length){ const _i=_nx++; _d[_i]=await this.dogzip(_l[_i].Data) } };
  await Promise.all([_w(),_w(),_w(),_w()]);
  for(let c=0;c<_l.length;c++){ const src=_l[c]; let e=new Se; e.UUID=src.UUID, e.Path=src.Path,
    e.Type=src.Type, e.UnZipLength=src.Data.length, e.Data=_d[c],
    e.Flags=e.Data==src.Data?fe.None:fe.Compressed, e.Length=e.Data.length,
    s.push(e), r+=e.NeedSpace, o+=e.Length } ...assembly/struct giữ nguyên... }
dogzip(e){ return new Promise((res,rej)=>{ $.gzip(e,(err,t)=>err?rej(err):res(t.length<e.length?t:e)) }) }
```

Bất biến được giữ đúng (đối chiếu atlas-patch.md mục 1.1, 4, 5):

- 4 worker cùng kéo chỉ số từ biến chung `_nx`; mỗi kết quả lưu vào `_d[i]` theo chỉ số gốc, không ghi theo thứ tự hoàn thành. Vòng lắp ráp `Se` thứ hai chạy tuần tự theo đúng thứ tự `ResourceList` đã sort ở `SaveOrDelete`, nên `Position` (phụ thuộc `Length` tích luỹ của các item trước) và toàn bộ layout VFS (Ee header, `ve` IDX header ở vị trí 64, data blob, index, magic cuối SFVE) không đổi.
- `Flags` vẫn suy từ phép so tham chiếu `e.Data == src.Data`: bản `dogzip` async trả lại đúng object Buffer gốc khi gzip không nhỏ hơn (`t.length<e.length?t:e`), nên Compressed/None không đổi.
- `$.gzip` callback dùng options mặc định như `gzipSync` (mức nén mặc định, mtime 0) nên output xác định từng byte như bench trong atlas-patch.md mục 4 đã chứng minh trên bản stock (2340/2340 entry).
- Concurrency cố định 4 (`Promise.all` với 4 lần `_w()`), khớp libuv threadpool mặc định; patch không đặt `UV_THREADPOOL_SIZE` (đặt trong chunk là quá muộn như atlas-patch.md mục 5 đã nêu).
- `Fe.dogzip` (nhánh protobuf cả gói, magic `we` 8 byte) không đổi: vẫn `gzipSync` đồng bộ. Chỉ `Ie.dogzip` (từng item VFS) thành async.

### 1.2 SaveOrDelete (Tier-3): fingerprint, skip, sidecar

Toàn bộ thay đổi nằm trong `Fe.SaveOrDelete(e, t, i=false)`. Thứ tự thực thi chính xác của bản Tier-3:

1. Nếu `t == null` hoặc `t.ResourceList.length === 0`: đi nhánh else (mục 3.4 bên dưới).
2. Nếu `!i` và path đích `e` kết thúc bằng `"Server"`: divert như stock — push toàn bộ items vào `allServerData.ResourceList` rồi return. Bước này chạy trước khi tính fingerprint; các datas Server trung gian không bao giờ thành file tại đây nên cũng không có sidecar cho chúng. Server package thật chỉ được ghi qua `rewriteServerPackage` với `i=true`.
3. `t.ResourceList.sort` theo UUID (`localeCompare`, mutate tại chỗ như stock).
4. Tính `_inFp` (mục 3.1). Mọi lỗi trong khối này bị `catch` nuốt và đặt `_inFp = null`.
5. Cổng skip (mục 3.2): đủ mọi điều kiện thì `return` ngay, không serialize/gzip/ghi file và không ghi lại sidecar.
6. Ghi file (mục 3.3) vào biến `_out`.
7. Ghi sidecar (mục 3.3) nếu `_inFp != null`.

Chuỗi `await` bắt buộc đi kèm (điểm dễ sót nhất theo atlas-patch.md mục 5): `SaveOrDelete` async kéo theo `packageAtlas` await×3 (R3), `saveResoucePackage` async + await×6 (R8), `rewriteServerPackage` await lời gọi nội bộ (R7, hàm này đã `async` từ stock), `packagePckLet` async + await trong vòng bucket (R9/R10), `packPckStrategies` await `packagePckLet` và await `rewriteServerPackage()` (R5), `followOldPck` await `saveResoucePackage` ở vòng cuối (R11). Tất cả đều await tuần tự, không `Promise.all` giữa các file/platform, nên thứ tự push vào `allServerData`, thứ tự `Ye` đọc lại file vừa ghi tại caller, và thứ tự PackageList đều giữ như stock.

### 1.3 Prepare (R4)

Xem mục 4.1.

### 1.4 Sweep (R6)

Xem mục 5.

## 2. Tổng quan một lượt chạy Tier-3

Thứ tự trong một lượt Build giữ nguyên như stock, chỉ thay các điểm ở mục 1: _OnBuild gọi Fe.Prepare (Tier-3: chỉ xoá Cache\statics, giữ Cache\packages) rồi Fe.Export chạy các pha visit, meshCombine, mergeModel, packScene, visit, atlas, strategy, buildPreview. Pha atlas ghi .pck qua SaveOrDelete (có cổng skip + sidecar mới). Pha strategy (packPckStrategies) chạy followOldPck, các packagePckLet, rewriteServerPackage, ghi CSV lịch sử, rồi mới sweep dọn thư mục package mồ côi. Cổng skip .fp.json nằm duy nhất trong SaveOrDelete ở mọi điểm ghi, nên atlas và package dùng chung một cơ chế.

## 3. Hành vi chính xác của sidecar / skip

### 3.1 Cách tính inFp (đầu vào)

Biến `_inFp` khởi tạo `null`, tính trong một `try` duy nhất. Thuật toán đúng như code Tier-3 (SHA1, digest base64):

```js
const _h=y().createHash("SHA1"), _enc=new TextEncoder();
const _lp=(x)=>{ const b=new Uint8Array(4); new DataView(b.buffer).setUint32(0,x>>>0,true); _h.update(b) };
for(const _it of t.ResourceList){
  const _u=_enc.encode(String(_it.UUID??""));  _lp(_u.length), _h.update(_u);
  if("number"==typeof _it.Type) _lp(_it.Type);
  else { const _tb=_enc.encode(String(_it.Type??"")); _lp(_tb.length), _h.update(_tb) }
  _h.update(_enc.encode(String(_it.Path??"")));
  const _d=_it.Data, _db=null==_d?new Uint8Array(0):"string"==typeof _d?_enc.encode(_d):_d;
  _lp(_db.length), _h.update(_db);
}
_inFp=_h.digest("base64");
```

Khác biệt cần biết so với thiết kế đề xuất trong atlas-patch.md mục 6: `Path` được băm thẳng, không có length-prefix (đoạn nối giữa Path của item này và Data length-prefix của item kế tiếp nhờ đó mà ranh giới item vẫn suy được gián tiếp qua độ dài Data, nhưng về nguyên tắc encoding này không khung hoá Path); nhánh `Type` số chỉ ghi thẳng u32 little-endian của giá trị Type (`_lp(_it.Type)`) thay vì một length-prefix kèm nội dung. Đây là thuật toán v1 đã phát hành kèm sidecar trên đĩa của user — khi làm lại ở lần cập nhật tới, giữ nguyên bit-for-bit này, hoặc nếu cố ý sửa thì phải tăng trường `v` (mục 3.2) để sidecar cũ tự động trượt cổng skip thay vì so sánh sai.

Bất kỳ throw nào trong khối (ví dụ `Data` là kiểu mà `createHash.update` không nhận: không phải string/Buffer/TypedArray/DataView/ArrayBuffer) đều rơi vào `catch` đặt `_inFp=null`. Hệ quả của `_inFp=null`: không skip được bao giờ, và không ghi sidecar sau khi ghi file (mục 3.3) — file vẫn được ghi như stock.

### 3.2 Điều kiện skip (đọc sidecar)

Chỉ xét skip khi `_inFp != null`, trong `try/catch` rỗng (mọi lỗi đều thành "không skip" và rơi xuống ghi toàn phần như stock). Skip xảy ra khi TẤT CẢ các điều kiện sau đúng:

1. File đích tồn tại (`Be.ExistsSync(e)`) và sidecar kề tồn tại (`Be.ExistsSync(e+".fp.json")`).
2. Sidecar parse JSON được, `_sj.v === 1`, `_sj.inFp === _inFp` (fingerprint đầu vào hiện tại khớp), `typeof _sj.outSha1 === "string"`, `typeof _sj.outSize === "number"`.
3. File đích hiện tại tự kiểm chứng được: `ReadFileSync(e).length === _sj.outSize`, `StatSync(e).size === _sj.outSize`, và SHA1 base64 của toàn bộ byte file hiện tại bằng `_sj.outSha1`.

Đủ cả 3 lớp (hiện diện -> đầu vào khớp -> đầu ra trên đĩa khớp) thì hàm `return` trần: không serialize, không gzip, không ghi .pck, không ghi lại sidecar (mtime của cả hai file giữ nguyên). Thiếu bất kỳ điều gì — không sidecar, sidecar hỏng JSON, `v` khác 1, `inFp` lệch (asset đổi), `outSize`/`outSha1` lệch (file bị sửa tay, ghi dở, hoặc thuật toán export đổi) — đều đi đường ghi toàn phần ở mục 3.3. Đây là tính fail-safe: sidecar cũ/sai không bao giờ gây skip oan, cùng lắm tốn thêm một lần ghi.

Lưu ý chi phí của đường hit: vẫn phải băm đầu vào (`_inFp`) và đọc+băm toàn bộ file đích hiện tại; đổi lại bỏ được serialize+gzip+ghi. Đây cũng là việc `Ye` ở caller sẽ làm lại sau đó như stock (caller không biết SaveOrDelete vừa skip hay ghi mới).

### 3.3 Ghi file và ghi sidecar (đọc sidecar ở lượt ghi)

Sau khi trượt cổng skip:

```js
const o=n.V.Get(u.B); let _out;
if(o.ProjectInfo.noExportVFS || i){ let i=r.i.UGCResourcePackageData.encode(t).finish(); i=this.dogzip(i), _out=i, Be.WriteFileSync(e,i) }
else _out=await Ie.Export(t), Be.WriteFileSync(e,_out);
if(null!=_inFp) try{ Be.WriteFileSync(e+".fp.json",
  JSON.stringify({v:1, inFp:_inFp, outSha1:y().createHash("SHA1").update(_out).digest("base64"), outSize:_out.length}), "utf8") }catch(_e){}
```

- Sidecar nằm kề ngay file đích với hậu tố `.fp.json` cộng thẳng vào tên đích (không đổi tên/thư mục đích). Cụ thể: package thường là `Cache\packages\<uuid>\<Platform>.fp.json` với Platform thuộc Android/Ios/WebGL/Client/NotWebGL; server package là `Cache\packages\<NamespaceId>.server\Server.fp.json` (đi qua `rewriteServerPackage` với `i=true`, nhánh protobuf); atlas là `Cache\Atlas\<resourceId>\<Android|Ios|WebGL>.pck.fp.json`.
- Áp dụng cho cả hai nhánh ghi (VFS qua `Ie.Export` và protobuf cả gói) — `_out` chụp lại đúng byte đã ghi ở cả hai nhánh (kể cả khi `Fe.dogzip` giữ nguyên raw vì gzip không nhỏ hơn).
- Điều kiện ghi sidecar duy nhất là `_inFp != null` (tính fingerprint thành công). Không phụ thuộc nhánh, không phụ thuộc file đích có tồn tại từ trước hay không, không phụ thuộc kết quả cổng skip. `outSha1`/`outSize` lấy trực tiếp từ `_out` vừa ghi (không đọc lại file), nên sidecar luôn mô tả đúng byte của lượt ghi đó.
- Lỗi ghi sidecar bị nuốt trong `catch` rỗng: file chính vẫn ghi thành công, lần Run sau chỉ mất khả năng skip (gate trượt ở điều kiện 1 hoặc 2) chứ không hỏng export.

### 3.4 Nhánh xoá (ResourceList rỗng/null)

Stock chỉ `Be.DeleteSync(e)`. Tier-3 thêm ngay sau đó `try{ Be.DeleteSync(e+".fp.json") }catch(_e){}`: xoá cả sidecar kề khi package rỗng bị xoá file (ví dụ platform không có datas sau `Me` fan-out). Đây là điểm xoá sidecar chủ động duy nhất trong đường SaveOrDelete; đường ghi của stock (không có Tier-3) không hề đụng tới `.fp.json` nào (xem mục 6).

### 3.5 Điểm không đổi quan trọng

- Gate skip chỉ nằm trong `SaveOrDelete`. Không có skip nào ở `followOldPck`/CSV lịch sử (SHA1 một-platform của `pushPckLet` vẫn nguyên như stock, atlas-patch.md mục 2.2), không có skip ở `packageAtlas` ngoài cổng PVR có từ stock (atlas-patch.md mục 3) — Tier-3 cộng thêm cổng skip .pck đúng tại điểm ghi, cho cả atlas lẫn package bằng cùng một hàm.
- `Ye` không đổi: caller vẫn đọc+băm file sau mỗi `SaveOrDelete` (dù skip hay ghi), dựng FileList/UseVersionMD5 như stock.

## 4. Prepare có xoá Cache\packages khi Tier-3 chạy không? Không.

Stock (`Fe.Prepare`, gọi đầu mỗi Build từ chuỗi Prepare của _OnBuild ở chunk common~E):

```js
let c=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","statics");  d.ik.DeleteDirectory(c);
let u=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","packages"); d.ik.DeleteDirectory(u)
```

Tier-3 xoá đúng hai dòng thứ hai (R4). `Prepare` Tier-3 chỉ còn xoá `Cache\statics` (được giữ nguyên như stock) rồi kết thúc hàm ngay sau đó (mạch nối thẳng vào `pushPckLet`). `Cache\packages` và nội dung trong đó (file platform cũ + sidecar `.fp.json`) được giữ nguyên xuyên qua Prepare để `SaveOrDelete` có thể xét skip.

Hệ quả đi kèm bắt buộc phải có sweep (mục 5): trước Tier-3, Prepare xoá sạch thư mục nên không bao giờ tích luỹ package mồ côi; sau Tier-3, thư mục package của các lượt trước (đặc biệt package let có UUID mới mỗi lượt build, atlas-patch.md mục 2.1) chỉ biến mất nhờ sweep cuối `packPckStrategies`. `Cache\Atlas` không bị Prepare nào đụng tới ở cả stock lẫn Tier-3 (thư mục atlas ổn định theo resourceId) — chi tiết này là một nửa của lời giải mục 6.

## 5. Sweep (R6)

Vị trí: cuối thân hàm `packPckStrategies`, sau khi đã ghi xong hai file CSV lịch sử và gán `this.packageRecords=i`, trước dấu đóng hàm. Toàn bộ khối bọc `try/catch`, lỗi chỉ `console.error("[tier3] sweep Cache/packages failed", _e)` rồi thôi.

Tập thư mục được giữ (`_k`) là hợp của bốn nguồn:

1. `downloadTemplate.PackageList[].PackageUUID` (mọi package vừa được `saveResoucePackage`/`rewriteServerPackage`/atlas register trong lượt này, kể cả external package qua `registerExternalPackage`);
2. `allServerData.UUID` nếu danh sách server có item;
3. `_r.Package` từ records `i` của `packPckStrategies` (mọi record do `followOldPck` và `packagePckLet` đẩy vào, gồm cả record "inherit"/"removed..." ở đường phụ của followOldPck);
4. `resourceContentData.ResourcePackageInfo.RefPackages[].UUID`.

Với mỗi entry con trực tiếp của `Cache\packages` (`ReaddirSync`): nếu tên không thuộc `_k` và entry là thư mục thì `DeleteDirectory` cả thư mục đó (kể cả mọi file platform và sidecar bên trong). File lẻ nằm trực tiếp dưới gốc `Cache\packages` (không có trong mô hình thư mục-con) không bị đụng. Sweep không quét `Cache\Atlas`. Sidecar trong thư mục được giữ không bị sweep đụng.

Điểm cần nhớ khi làm lại: sweep phải ở SAU khi PackageList/RefPackages đã được điền đủ (tức sau `saveResoucePackage` của mọi let + `rewriteServerPackage`) và sau khi records đã chốt — đặt sớm hơn sẽ xoá nhầm package vừa ghi. Nếu `packPckStrategies` throw trước điểm sweep (ví dụ lỗi ở `packagePckLet`), sweep không chạy và thư mục mồ côi chờ lượt thành công kế tiếp.

## 6. Vì sao project QA ngày 2026-12-11 có 12 sidecar ở Cache\Atlas nhưng 0 sidecar ở Cache\packages

Project: `D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa` (chỉ đọc). Toàn bộ cây `D:\Craftland Projects` hiện chỉ có đúng 12 file `.fp.json`, tất cả trong project này, đúng 4 atlas × 3 platform (`Android.pck.fp.json`/`Ios.pck.fp.json`/`WebGL.pck.fp.json`). `Cache\packages` của project có 21 thư mục package, 46 file (Android 12, Ios 12, WebGL 13, Client 7, NotWebGL 1, Server 1) — 0 sidecar.

Bằng chứng mtime (giờ địa phương 2026-12-11):

| Thời điểm | Sự kiện quan sát được |
|---|---|
| 11:01:12–11:01:16 | 12 sidecar atlas được viết (mtime của cả 12 file `.fp.json`) |
| 11:01:18 | `Temp\PackageHistory\FERuntime2026-12-11T040118.119Z.prl.csv` — CSV chỉ được ghi ở gần cuối `packPckStrategies`, tức lượt này đã chạy trọn pha strategy |
| 11:06:14, 11:08:58 | Thêm hai lượt FERuntime nữa (CSV tương ứng) |
| 11:17:37–11:17:41 | Cả 12 file atlas `.pck` bị ghi lại (`merged_image.png`/atlas.json 11:17:37, `.pck` 11:17:37–41) nhưng 12 sidecar vẫn giữ nguyên mtime 11:01 |
| 11:17 (mọi file) | Cả 46 file trong `Cache\packages` có mtime 11:17; thư mục `Cache\packages` 11:17:43; `last_FERuntime.prl.csv` 11:17:43 |

Suy luận:

1. Lượt ~11:01 là lượt Tier-3: chỉ code Tier-3 mới viết `.fp.json`, và CSV 11:01:18 chứng minh pha strategy (nơi `saveResoucePackage` ghi package + sidecar `<Platform>.fp.json` bằng cùng hàm `SaveOrDelete`) đã chạy tới cuối. Theo code, lượt này cũng đã viết sidecar cho các package (không có nhánh nào phân biệt atlas với package ngoài Server-divert và cờ `noExportVFS` — mục 3). Lưu ý trung thực: sidecar package của lượt 11:01 không còn quan sát trực tiếp được hôm nay vì chúng đã bị xoá ở bước 2; kết luận này dựa trên code dùng chung một hàm + CSV hoàn thành, không phải trên vết tích còn sót.
2. Lượt cuối 11:17 là lượt phi-Tier-3 (stock hoặc Tier-1): nó ghi lại cả 12 atlas `.pck` mà không đụng sidecar. Nếu lượt 11:17 là Tier-3 thì hoặc cổng skip trúng (khi đó `.pck` không đổi mtime — trái quan sát, và `merged_image.png` vừa đổi lúc 11:17:37 nên `inFp` atlas chắc chắn lệch), hoặc trượt skip và ghi mới kèm ghi lại sidecar (khi đó mtime sidecar phải thành 11:17 — cũng trái quan sát). Chỉ còn cách giải thích: hàm `SaveOrDelete` của stock/Tier-1 chạy, ghi .pck và không biết gì về `.fp.json`.
3. Ở lượt 11:17 đó, `Prepare` của stock/Tier-1 xoá sạch toàn bộ `Cache\packages` ngay đầu Build — kể cả các sidecar mà lượt Tier-3 11:01 đã viết — rồi ghi lại 46 file package theo kiểu stock (không sidecar). `Cache\Atlas` thì không Prepare nào xoá (mục 4), và đường ghi của stock không xoá `.fp.json` kề bên (chỉ nhánh rỗng của Tier-3 mới xoá sidecar, mục 3.4), nên 12 sidecar atlas của lượt 11:01 sống sót thành mồ côi qua các lượt stock về sau.
4. Nội dung các sidecar mồ côi vẫn đúng một cách tình cờ-an-toàn: mẫu `Android.pck.fp.json` của atlas đầu tiên là `{"v":1,"inFp":"QntbKa7NHN008S45BD2dufxs0p8=","outSha1":"D9/qcBjJy2EZHigKtDKJW3akBpc=","outSize":38643}`, và SHA1 base64 của file `Android.pck` hiện tại (viết lại lúc 11:17:41) đúng bằng `D9/qcBjJy2EZHigKtDKJW3akBpc=` với size 38643 — nhờ gzip xác định từng byte của cả hai bản. Nếu một lượt Tier-3 sau đó chạy lại, cổng skip vẫn tự kiểm chứng `outSha1` trước khi tin, nên không có skip oan; chỉ có rủi ro ghi nhận sai lầm khi đọc mtime nếu không để ý.

Đã loại trừ các giả thuyết khác:

- "Tier-3 Prepare vẫn xoá Cache\packages": sai theo code — Tier-3 chỉ xoá `Cache\statics` (mục 4). Việc xoá quan sát được lúc 11:17 phải đến từ Prepare của bản phi-Tier-3.
- "Sidecar chỉ được viết cho atlas": sai theo code — một hàm `SaveOrDelete` dùng chung, sidecar ghi cho mọi đích không bị Server-divert khi tính được `_inFp` (mục 3.3); tiêu chuẩn nghiệm thu ở atlas-tier3-ACCEPTANCE.md (vòng 1) cũng kỳ vọng sidecar cho cả `Cache\packages. Mẫu 12/0 là artefact của dòng thời gian trộn phiên bản (Tier-3 lúc 11:01, rồi stock/Tier-1 lúc 11:17), không phải hành vi của một lượt Tier-3 đơn lẻ.
- "Sweep xoá sidecar package": sweep chỉ xoá cả thư mục con không thuộc tập giữ, sau khi đã lưu trong cùng lượt (mục 5); nó không xoá lẻ file sidecar trong thư mục được giữ, và không giải thích được việc `.pck` atlas bị ghi lại mà sidecar giữ nguyên mtime.
- `_inFp` null hệ thống cho package: về mặt code, một package mà `Data` có kiểu lạ sẽ ghi file không sidecar (mục 3.1) — đây là hệ quả từng-package có thật trong thiết kế, nhưng không cần đến nó để giải thích mẫu 12/0 (lượt 11:17 phi-Tier-3 đã đủ), và nó không giải thích được mtime sidecar atlas đóng băng ở 11:01. Muốn khẳng định thêm ở lần nghiệm thu tới: chạy một lượt Tier-3 sạch trên bản copy rồi đếm `.fp.json` trong `Cache\packages` ngay sau đó (đúng vòng 1 của acceptance).

Hệ quả vận hành cần ghi nhớ: rollback về asar stock/Tier-1 (đường lui trong atlas-tier3-ACCEPTANCE.md vòng 0) sẽ xoá sạch `Cache\packages` kèm sidecar ở lượt Run đầu tiên — đúng y hệt những gì đã xảy ra lúc 11:17 — nhưng để lại sidecar mồ côi trong `Cache\Atlas`. Khi rollback để đo lại từ đầu, nên chủ động xoá các `*.fp.json` trong `Cache\Atlas` (và `Cache\packages` nếu còn) để tránh nhiễu số liệu; và tuyệt đối không kết luận "Tier-3 không viết sidecar cho packages" từ một cây thư mục đã qua lượt stock.

## 7. Checklist việc phải làm lại khi Studio cập nhật chunk này

1. Định danh lại chunk: tên file mới (hậu tố băm `common~EGD.<hash>.js` gần như chắc chắn đổi), trích leaf từ stock backup mới bằng parser trong `build_combined_asar.py` (cập nhật cả tiền tố sha asar kỳ vọng trong script đó), ghi lại bộ bốn số: stock asar sha, stock chunk sha/size, đường dẫn leaf mới.
2. Diff lại từ đầu, không bê nguyên neo cũ: chạy token-diff trên vùng chứa Ie/Fe, xác nhận inventory hàm (`Ie.Export`/`Ie.dogzip` với import zlib `$`, `Fe.dogzip`+magic, `SaveOrDelete` các nhánh Server/noExportVFS/`i`, `Prepare`, `packageAtlas`+`We`+`Ye`, `packPckStrategies` trình tự followOld->lets->rewrite->CSV->packageRecords, `saveResoucePackage` danh sách platform và thứ tự gọi, `rewriteServerPackage`, `packagePckLet`, vòng cuối `followOldPck`) vẫn còn với cùng ngữ nghĩa; đối chiếu từng hunk R1..R12 có còn áp dụng nguyên văn hay đã bị upstream sửa/chiếm chỗ.
3. Neo phải duy nhất và nhỏ: mỗi `find` kiểm tra `count==1` trên stock mới; giữ tổng `find+replace` dưới 30 KB cho kind=replacements, nếu vượt hoặc neo trùng thì chuyển kind=replace_file với `source` trỏ blob đã vá + sha256 pin + provenance ghi rõ stock/tier sha. Đừng quên hunk đuôi file nếu blob hậu trường lại lệch EOL (R12 chỉ là vệt của trình sửa file phía người vá; khi tự sinh blob bằng script nên chuẩn hoá chủ động và kiểm chứng hash cuối cùng thay vì kèm theo một CR vô nghĩa — nhưng nếu cần bit-exact với blob hiện có thì phải giữ).
4. Bất biến không được phá: sort UUID trước fingerprint/export; `Flags` bằng so tham chiếu (dogzip async phải trả lại chính Buffer gốc khi nén không lợi); lắp ráp VFS theo thứ tự ResourceList gốc; `await` tuần tự tại mọi điểm mà caller đọc lại file ngay sau `SaveOrDelete` (`Ye` trong `saveResoucePackage`/`packageAtlas`/`rewriteServerPackage`) và điểm divert Server (`saveResoucePackage` gọi Server trước tiên); sweep đặt sau cùng sau khi PackageList/RefPackages/records đã chốt (mục 5); `Prepare` không xoá `Cache\packages` nhưng vẫn xoá `Cache\statics` nếu upstream còn dùng thư mục đó.
5. Quyết định thuật toán inFp một lần cho rõ: giữ nguyên encoding v1 (kể cả `Path` không length-prefix, mục 3.1) để tương thích sidecar cũ trên đĩa, hoặc sửa thì tăng `v` lên 2 trong cả đường đọc lẫn ghi; ghi quyết định vào spec/report mới.
6. Kiểm chứng nhiều lớp trước khi phát hành: `node --check` chunk đã vá; spec tự kiểm chứng (áp vào stock mới tái tạo đúng sha blob đích); build_combined_asar.py verify mọi leaf không đụng tới vẫn byte-identical; so sánh byte từng .pck stock vs patched trên cùng project copy (kỳ vọng identical như atlas-patch.md mục 4); chạy trọn các vòng nghiệm thu trong atlas-tier3-ACCEPTANCE.md trên bản COPY (đóng Studio trước khi thay asar, giữ asar stock làm rollback, snapshot mtime bằng list-mtimes.ps1) — gồm vòng 2 changed=0 khi không sửa gì, vòng 3 chỉ package chứa item đổi bị ghi lại, vòng 4 sửa tay 1 byte trong .pck cũ thì lượt sau tự ghi lại đúng file đó.
7. Sau khi thay đổi upstream lớn (đổi tên hàm/biến minify, đổi cấu trúc package, đổi đường dẫn Cache, gộp/tách chunk): coi như thiết kế lại — neo theo tên hàm mang tính may rủi, ít nhất phải có một neo ngữ nghĩa mạnh trong mỗi `find` (literal đường dẫn `"Cache","packages"`, `"Server"`, `.fp.json`, tên method `SaveOrDelete`...) như 12 neo hiện tại, và soát lại toàn bộ caller của các hàm đã đổi async bằng grep trên toàn chunk mới.

## 8. Kiểm chứng đặc tả (tự kiểm chứng đã chạy)

```text
Trích EGD stock từ app.asar.stock-d3105967 bằng parser của build_combined_asar.py:
  leaf js/common~EGD.b50e4727.js offset=9654853 size=3527942 sha256=6209f7533296e3f575b616290200fe0dee05814dc6c9aaae73ac01bbf981fda3
12 replacements R1..R12: mỗi find count==1 trong stock (và tại thời điểm áp tuần tự)
  tổng find=2395 ký tự, tổng replace=4874 ký tự, tổng=7269 (< 30 KB)
Áp đặc tả lên EGD stock -> 3530421 byte, sha256=aa83fb20a135a75ca08dc68f05ce88c4357495c836002320fad7abefdd3814a0
  == tier3/common~EGD.b50e4727.js từng byte (equal=True)
Đọc lại specs/tier3-egd.spec.json từ đĩa rồi áp lại từ đầu: equal=True, sha256 khớp aa83fb20...
```

Báo cáo nền đã dùng: `reports/atlas-patch.md` (đặc tả SaveOrDelete/Ie.Export/Prepare/followOldPck ở stock, benchmark byte-identical, thiết kế tầng 3 ở mục 6) và `reports/atlas-tier3-ACCEPTANCE.md` (các vòng nghiệm thu vòng 0..6 và lưu ý rollback xoá Cache\packages kèm sidecar — lưu ý này chính là chìa khoá của mục 6).
