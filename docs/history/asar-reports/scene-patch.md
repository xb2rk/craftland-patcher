# Vá tối thiểu pha Scene (export): bỏ cloneDeep trong Dt.split + gzip một lần dùng chung cho write/upload

Ngày: 2026-12-10. Sandbox: `craftland-perf\subagents2\scene-patch\` (Node v26.12.1, `node --expose-gc`).
Ràng buộc đã tuân thủ: chỉ đọc `app.asar` trong bộ nhớ bằng Python (kiểu `asar_grep.py`), chỉ đọc hai payload
`D:\Craftland Projects\PlantsVsZombiesFCC\Temp\Debug\FEUserLevelData.bytes` và bản `PlantsVsZombiesFCC-ui-sync-qa` cùng đường dẫn.
Không khởi động/không đụng Studio đang mở, không compile lên project thật, không sửa bản cài hay project ở `D:\Craftland Projects\*`.
Mọi file ghi nằm trong `subagents2\scene-patch\` và báo cáo này.

## 0. Kết luận ngắn

1. `Dt.split` cloneDeep toàn bộ UGCGameData (`se`, ContentData thô tương đương **23,56 MB** trên payload thật) chỉ để
   (a) bỏ khỏi `GraphData` các graph thoả `St(declare)`, (b) xoá các GraphID đó khỏi `LogicEntityDatas` và khỏi
   `LogicEntityDatas` trong từng `EntityDataChunk.Data` của `ChunkData`. Mọi mutation trong split đều là
   splice/assign tại đúng ba nơi đó — thay bằng copy-on-write (COW) cho đúng ba nơi là an toàn, bản full `se`
   không bị chạm (kiểm chứng bằng patch-sim trên 5 case biên, mục 2.3). Đo cô lập trên object tổng hợp:
   cloneDeep-like **199 ms** vs COW split **2,8 ms**; heap giữ lại sau clone ~**85,6 MB** vs COW ~**0,7 MB** (chỉ thị, mục 2.2).
2. Payload full bị gzip **hai lần trên cùng một ContentData**: lần 1 trong `packageFERuntimeGameData` (ghi file),
   lần 2 trong `uploadGSResource` khi remote debug. Lần gzip thứ hai tính lại đúng buffer đã có. Gzip một lần và
   dùng chung cho cả write lẫn upload tiết kiệm đúng một `gzipSync(23,56 MB)` ≈ **123 ms** median trên máy này
   (payload thật, mục 2.1/2.4) — và quan trọng hơn cho GC: bỏ một allocation buffer ~2,2 MB + một lần churn của zlib đồng bộ.
3. Số đo sandbox là cận dưới standalone (Node thuần, máy trống), không suy diễn thành "tiết kiệm 1–2 s" trong Studio.
   Profile B-export cho thấy GC ~38% thời gian bận trong cửa sổ export; hai điểm trên cùng loại bỏ đúng nguồn
   allocation lớn (clone cả cây UGCGameData + gzip lặp), nên lợi ích trong renderer chịu áp lực GC có thể lớn hơn
   số ms thô ở đây — nhưng cần đo lại bằng chính B-export loop sau khi vá trên bản copy để khẳng định.

## 1. Code thật đã trích (common~E / common~.)

### 1.1 Dt.split, St/vt/Et, Mt, At — nguyên văn (đã rút khoảng trắng hiển thị, giữ nguyên logic)

Hằng số keyword (editorview, định nghĩa `EUGCGraphKeyword`):

```
GraphKeyword_Unknown=0, GraphKeyword_Static=1, GraphKeyword_Partial=2,
GraphKeyword_PlatformRestriction=4, GraphKeyword_Client=8, GraphKeyword_Server=16
```

```js
const bt=i.i.EUGCGraphKeyword.GraphKeyword_PlatformRestriction,   // 4
      wt=i.i.EUGCGraphKeyword.GraphKeyword_Client,                // 8
      xt=i.i.EUGCGraphKeyword.GraphKeyword_Server;                // 16
function vt(e=0){return 0!==(e&wt)}          // có cờ Client?
function Et(e=0){return 0!==(e&xt)}          // có cờ Server?
function St(e=0){                              // "graph thuộc loại bị loại khỏi client"
  if(0===e) return !0;                        // declare=0 (Unknown) -> LOẠI
  const t=0!==(e&bt), n=vt(e), i=Et(e);
  return t&&i&&!n;                            // PlatformRestriction && Server && !Client -> LOẠI
}
function Mt(e,t){                              // xoá referenced GraphID khỏi một mảng LogicEntityDatas (mutation tại chỗ)
  if(!e||0===t.size) return 0; let n=0;
  for(const i of e){ const e=i?.GraphIDs;
    if(e&&0!==e.length) for(let i=e.length-1;i>=0;i--) t.has(e[i])&&(e.splice(i,1),n++); }
  return n;
}
function At(e,t){                              // duyệt chunks: decode Data -> Mt -> encode lại nếu có xoá
  if(e&&0!==t.size) for(const s of e){ const e=s?.Data; if(!e||0===e.length) continue; let o;
    try{ o=i.i.EntityDataChunk.decode(e) }
    catch(n){ console.warn("[GameDataSplitter] failed to decode EntityDataChunk, skip stripping refs for this chunk:",n); continue }
    const r=Mt(o.LogicEntityDatas,t); r>0&&(s.Data=i.i.EntityDataChunk.encode(o).finish()) } }
class Dt{static split(e){const t=(0,q.A)(e),n=new Set,i=t.GraphData??[];
  for(let s=i.length-1;s>=0;s--){const e=i[s];e&&(St(e.declare??0)&&(e.ID&&n.add(e.ID),i.splice(s,1)))}
  return t.GraphData=i,0===n.size||(Mt(t.LogicEntityDatas,n),t.ChunkData&&(At(t.ChunkData.SceneChunks,n),At(t.ChunkData.PrefabChunks,n))),{client:t}}}
```

Trong đó `(0,q.A)` với `q=n(20903)` (cùng module 20903 với `B=n(20903)` ở common~. — wrapper cloneDeep của lodash
theo bối cảnh đã biết; cả chunk chứa 20 lần xuất hiện chữ `cloneDeep`). `Dt.split` được gọi đúng **1 lần** trong
common~E tại vị trí gọi 322999 (trong finalExport @322701 theo thiết kế trước):

```js
const o=Dt.split(se), a=o.client;
A ? (e=R.Em.encode({GraphData:se.GraphData,LogicEntityDatas:se.LogicEntityDatas}).finish(),
     t=R.Em.encode({GraphData:a.GraphData,LogicEntityDatas:a.LogicEntityDatas}).finish())
  : (e=R.An.encode(se).finish(), t=R.An.encode(a).finish());
```

**Bảng chân trị St (graph bị loại khỏi bản client):**

| declare | Giá trị | St | Số phận trong client |
|---|---|---|---|
| Unknown | 0 | true (đường tắt đầu hàm) | **loại** |
| PlatformRestriction\|Server (4\|16), không Client | 20 | true | **loại** |
| PlatformRestriction\|Client | 12 | false | giữ |
| Server thuần (không PR) | 16 | false | giữ |
| Client thuần / PR thuần / Static / Partial | 8 / 4 / 1 / 2 | false | giữ |

Đây là điểm cần đọc đúng code thay vì suy diễn tên gọi: `St` không phải "server-only thì loại" theo nghĩa trực giác —
nó loại (i) mọi graph `declare=0` và (ii) graph vừa PR vừa Server mà không có Client. Bằng chứng phụ trợ từ editorview:
HUD exporter đặt `declare = PR|Client` cho graph client; compiler đặt các tổ hợp bit còn lại. Báo cáo này không suy luận
thêm về ý định nghiệp vụ — bản vá giữ nguyên `St` từng bit.

### 1.2 Bản client khác bản server ở đâu (và chỉ ở đó)

Trên bản clone `t`, split chỉ chạm đúng bốn vị trí:

1. `t.GraphData`: splice bỏ các phần tử (graph) thoả St; ID của chúng vào tập `n` (chỉ khi `e.ID` truthy).
2. `t.LogicEntityDatas`: `Mt` splice trong `GraphIDs` từng phần tử bất kỳ ID nào thuộc `n`.
3. `t.ChunkData.SceneChunks[].Data` và `PrefabChunks[].Data`: `At` decode từng chunk có Data không rỗng,
   `Mt` trên `LogicEntityDatas` đã decode, encode lại và gán `s.Data` **chỉ khi có xoá** (r>0); decode lỗi thì warn + giữ nguyên chunk.
4. `t.GraphData=i` gán lại (kể cả khi `GraphData` gốc undefined -> clone nhận `[]`).

Không có lọc theo platform nào khác: `AllSceneData`, `PrefabData`, `CustomEventData`, `ModeSetting`, `ResourceData`…
của client giống hệt server (trong stock chúng identical-by-clone; trong bản vá COW chúng identical-by-reference,
điều này vô hại vì sau split không ai mutate chúng — xem 1.4). Nếu tập `n` rỗng thì Mt/At bị short-circuit hoàn toàn
(`0===n.size||(...)`), client = clone nguyên vẹn của full.

Lưu ý payload PlantsVsZombiesFCC thật: sau gunzip, ChunkData không xuất hiện như một field lớn trong UGCGameData
(các field đếm được ở mục 2.1 — field lớn là GraphData field 1: 564 phần tử / 21,26 MB; LogicEntityDatas field 3:
3348 / 1,95 MB). Nghĩa là chi phí `At` (decode mọi chunk có Data) cho **project này** gần như bằng không;
chi phí split nằm ở cloneDeep cả cây và Mt trên 3348 LogicEntityDatas. (ChunkData vẫn phải xử lý đúng vì project khác có thể có chunk.)

### 1.3 Chuỗi gzip — dữ liệu bị gzip ở đâu, mấy lần

`finalExport` encode ra hai buffer thô: `e=R.An.encode(se)` (full) và `t=R.An.encode(a)` (client), bọc vào
`l=new R.ju({ContentData:e})` / `c=new R.ju({ContentData:t})`, lưu `m_PackageInfo.buildData={prebuildData:l,clientPrebuildData:c,...}`
rồi gọi `packageFERuntimeGameData(m_PackageInfo, Temp/Debug/FEUserLevelData.bytes, g, true)` khi U=FERuntime.

`packageFERuntimeGameData` (định nghĩa @328069, common~E) — nguyên văn phần liên quan:

```js
let p=(0,q.A)(c.downloadDesc);                       // clone downloadDesc
if(s)for(let i of p.PackageList)for(let e of i.FileList)e.URL.includes("://")||(e.URL=r+e.URL);  // s=true (FERuntime): gắn CacheServerUrl
let g=new R.ju({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,
                ContentData:h.ContentData,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(p).finish()});
this.zipContentData(g);                              // gzip #1: full
let f=R.ju.encode(g).finish(); u.WriteFileSync(t,f);
let m=new R.ju({PublicVersion:d.PublicVersion,CompatibleVersion:d.CompatibleVersion,
                ContentData:d.ContentData,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(p).finish()});  // encode(p) lần 2 (trùng lặp nhỏ)
this.zipContentData(m);                              // gzip #2: client (nội dung khác, không trùng với #1)
let y=Nt(t), C=R.ju.encode(m).finish(); u.WriteFileSync(y,C);
```

`zipContentData` (định nghĩa @329466, common~E; bản song sinh ở common~. @204848):

```js
zipContentData(e){ try{ let t=Se.gzipSync(e.ContentData);
  t&&t.length<e.ContentData.length ? (e.ContentData=t, e.IsGzip=!0, console.log("using zip: "+e.IsGzip))
                                   : (e.IsGzip=!1, console.log("not using zip: "+e.IsGzip)); }
  catch(t){ console.error("failed to zip: "+t) } }
```

(`Se` ở E và `y` ở C đều là wrapper zlib đồng bộ; `zipContentData` mutate **wrapper ju cục bộ** `g`/`m`,
**không** mutate `h=prebuildData` gốc — đây là gốc rễ của việc gzip trùng.)

`uploadGSResource` (common~.2f85043b.js, định nghĩa @203369; chỉ chạy khi UsingRemoteDebugService/remote debug):

```js
let a=s.GetPackageInfo(), h=(0,N.A)(a.buildData.prebuildData), u=(0,B.A)(a.buildData.downloadDesc), ...;
// ... rewrite URL file server trong u thành object_name để upload, file khác gắn CacheServerUrl ...
let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,
                                     ContentData:h.ContentData,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(u).finish()});
this.zipContentData(P);                              // gzip #3: lại full, trên đúng ContentData của #1
let G=i.i.UGCVersionControlData.encode(P).finish();  // ... return G để gửi server
```

(`B=n(20903)` — cùng module cloneDeep với `q` ở E; `N=n(50053)` là wrapper khác của module upload, báo cáo này
không khẳng định danh tính của `N.A` vì `h` chỉ được đọc chứ không bị mutate trong hàm — xem bước vá P2.)

Một điểm gzip trùng thứ tư cùng payload full mà khảo sát này phát hiện thêm: đường Release trong editorview
(@1403845) dựng `r=new ju({ContentData:(clone prebuildData).ContentData,...})` rồi `buildModule.ZipContentData(r)`
(`ZipContentData(e){e&&this.zipContentData(e)}` ở E @329440). Bản vá P2 dưới đây không đụng đường này;
nó là ứng viên mở rộng tùy chọn (mục 3.3).

### 1.4 Việc bỏ cloneDeep có vi phạm mutation nào không — audit từng điểm chạm

Stock an toàn nhờ cloneDeep thực hiện trước mọi mutation. Vì full `se` được encode **sau** split
(`e=R.An.encode(se)`) và còn được giữ trong `debugInfo.ugcLevelData`, bất kỳ rò rỉ mutation nào từ client sang
`se` đều làm hỏng file full. Audit toàn bộ thân split + Mt + At cho thấy mutations chỉ có:

| # | Điểm mutate trong stock | Đối tượng bị chạm | Bản COW cần copy trước khi chạm |
|---|---|---|---|
| 1 | `i.splice(s,1)` (GraphData) + `t.GraphData=i` | mảng `GraphData` | root nông `{...e}` + `.slice()` mảng GraphData (phần tử graph không đổi, chỉ bị bỏ khỏi mảng mới) |
| 2 | `Mt(t.LogicEntityDatas,n)`: `e.splice` trong `GraphIDs` của từng phần tử | mảng LogicEntityDatas **và** `GraphIDs` lồng trong từng phần tử | slice mảng + chỉ copy phần tử `{...entry, GraphIDs: entry.GraphIDs.filter(...)}` khi phần tử thật sự chứa ID bị loại |
| 3 | `At`: `s.Data=encode(o).finish()` | chính chunk `s` trong `SceneChunks/PrefabChunks` | copy `ChunkData` `{...cd}`, slice mảng chunks, chỉ copy chunk `{...chunk, Data:...}` khi Mt trên bản decode cho r>0. Bản decode `o` là object mới từ `EntityDataChunk.decode` nên `Mt(o...)` mutate trực tiếp trên `o` vẫn an toàn — giữ nguyên cách dùng Mt của stock cho `o` |
| 4 | `t.GraphData=i` khi gốc undefined | root | `(e.GraphData??[]).slice()` gán vào root nông — cùng hành vi stock (`[]`) |

Ngoài bốn điểm này split không hề gán/splice gì khác (đọc lại toàn bộ thân Dt.split/Mt/At ở 1.1).
Các field còn lại của client (AllSceneData, PrefabData…) được dùng chung tham chiếu với `se` trong bản COW,
thay vì deep-clone độc lập như stock. Điều kiện an toàn đi kèm: **không có code hậu-split nào mutate các object
dùng chung đó qua client**. Bằng chứng trong phạm vi đã grep: `clientData` xuất hiện đúng **1 lần** trong cả ba chunk
(E/C/editorview) — tại điểm gán `debugInfo={ugcLevelData:se, clientData:a,...}` ở @324641, sau khi cả hai bản đã encode xong;
`Dt.split` cũng chỉ có 1 call site. Hàm dump debug `Ft` (@333096) là stub rỗng `function Ft(e,t,n,i){o.V.Get(v.Ol)}`.
encode của protobuf (kiểu `UGCVersionControlData.encode` đã trích: kiểm `null!=e.Field && hasOwnProperty`) chỉ đọc
own-property, nên việc mất prototype khi spread root/phần tử không ảnh hưởng đầu ra — và stock cloneDeep cũng chỉ
sao chép dữ liệu own, không phải hành vi class.

Kết luận mục 1: bỏ cloneDeep **không vi phạm mutation nào** nếu thực hiện COW đúng 3 điểm copy trên và giữ nguyên
đường ngắn mạch `n.size===0`, giữ nguyên `Mt` cho bản decode, giữ nguyên warn-khi-decode-lỗi. patch-sim (mục 2.3)
đã kiểm chứng tương đương trên 5 case gồm cả GraphData undefined, LogicEntityDatas undefined, chunk Data null,
phần tử null, tất cả bị loại, không có gì bị loại.

## 2. Benchmark sandbox (Node thuần, dữ liệu thật)

Scripts: `bench.mjs` (a/b/c), `patch-sim.mjs` (kiểm chứng logic vá), `probe*.py` (trích code + cấu trúc payload).
Kết quả máy: `bench-results.json`, `patch-sim-results.json`. Chạy lại: `node --expose-gc bench.mjs` trong thư mục scene-patch.

### 2.1 (a) gzipSync payload thật — gzipSync sau khi gunzip trước, 5 lần

Payload ngoài là `UGCVersionControlData`: field 2 = ContentData đã gzip (field 5 IsGzip=1). Gunzip field 2 ra
ContentData thô (chính là `R.An.encode(se)`), rồi `gzipSync` lại 5 lần:

| Payload | File ngoài | ContentData gzip trong file | ContentData thô (gunzip) | gzipSync median (ms) [min..max] | gzip ra |
|---|---|---|---|---|---|
| PlantsVsZombiesFCC | 2.189.238 B | 2.173.829 B | 23.562.163 B | **123,0** [120,8..131,5] | 2.173.829 B (tỉ số thô/gzip 10,84×) |
| PlantsVsZombiesFCC-ui-sync-qa | 2.037.842 B | 2.025.051 B | 21.846.809 B | **107,2** [102,4..116,3] | 2.025.051 B |

Kiểm chứng kèm: cả 5 lần gzipSync cho output **byte-identical** với nhau và với đúng số byte ContentData gzip đang nằm
trong file thật (2.173.829). Thử cách nhau 1,1 s trên buffer 64 KB: vẫn byte-identical, header mtime = [0,0,0,0]
(Node zlib mặc định mtime=0) — tức gzipSync là thuần hàm trên nội dung tại đây, dùng chung buffer cho write+upload
cho đầu ra tương đương byte — không chỉ tương đương-sau-gunzip.

Cấu trúc ContentData thô (đếm bằng generic protobuf parse, PlantsVsZombiesFCC): field 1 — GraphData ×564 (21.264.979 B),
field 3 — LogicEntityDatas ×3348 (1.954.407 B), field 11 — PrefabData ×246, field 12 — ×131, ChunkData không có phần tử lớn.
Đây là cơ sở kích thước cho synthetic ở (b).

### 2.2 (b) Mô phỏng cloneDeep+split+2×(encode+gzip) vs không-clone trên object tổng hợp tương đương

Synthetic dựng theo đúng số đếm trên: 564 graph (mỗi graph 70 Rules × 8 params lồng nhau + 10 Variables,
declare quay vòng [20,16,12,0,20,8,4,1] — tỉ lệ bị loại 3/8, đây là **giả định** vì không đọc được declare thật từ
payload đã encode trong sandbox này), 3348 LogicEntityDatas (GraphIDs gồm id đã/loại + chưa loại),
246 PrefabData, 131 CustomEventData, ChunkData {SceneChunks×60, PrefabChunks×20} mỗi chunk 40 LogicEntityDatas
đã-decode-form (xem giới hạn dưới). "Encode" mô phỏng bằng `JSON.stringify` (sandbox Node thuần không có protobufjs
của Studio), `cloneDeep` mô phỏng bằng đệ quy clone plain-object/array/Buffer tương đương ngữ nghĩa lodash trên
hình dạng dữ liệu này. Mỗi biến thể 5 lần object tươi, median.

| Biến thể | Tổng split+2×stringify+2×gzipSync median | Chi tiết |
|---|---|---|
| Stock (cloneDeep+split) | **2.123 ms** [2.013..2.234] | full JSON 79.470.190 B, client JSON 50.168.658 B; gzip ra 9.181.670 / 5.855.754 B |
| COW (không clone) | **1.902,5 ms** [1.729..2.114] | bằng chứng đúng bằng stock cho client (mục 2.3) |
| Chênh | **−220 ms (−10,4%)**, nhiễu cao vì gzip chiếm phần lớn tổng |  |

Đo cô lập (sạch hơn, không lẫn gzip): cloneDeep-like median **199,1 ms** [185,8..265] vs COW split **2,8 ms** [2,4..3,3]
— chênh ~196 ms, tỉ số ~70×. Heap giữ lại (gc ép, indicative): clone giữ thêm **~85,6 MB**; client COW giữ thêm ngoài
clone **~0,7 MB**. Đây là nguồn allocation mà profile B-export nhìn thấy dưới dạng GC.

Giới hạn phải nói thẳng: JSON của synthetic phình 79,5 MB so với 23,56 MB protobuf thô thật (overhead JSON + số node
đối tượng do lớp Rules lồng sinh ra) — ms tuyệt đối của (b) lớn hơn mức kỳ vọng trên cây thật; tỉ số clone/COW và
chiều hướng là đáng tin, còn ms trên cây thật cần đo shadow trên bản copy (mục 4). `At` decode/encode protobuf từng
chunk bị trừ khỏi cả hai biến thể như nhau (trong synthetic chunk Data đã ở dạng đã decode; trên PlantsVsZombiesFCC
ChunkData rỗng nên không mất mát thực tế cho project này).

### 2.3 Kiểm chứng logic vá (patch-sim)

`patch-sim.mjs` chạy đúng thân hàm COW sẽ vá (Mt giữ nguyên cho bản decode, decode/encode chunk stub bằng
deep-copy/identity) so với port stock trên 5 case: mixed-declares (gồm GraphData phần tử null, graph ID null,
declare thiếu), không có GraphData, không loại gì, không ChunkData/LogicEntityDatas, loại tất cả.
Kết quả cả 5: `clientEqual=true` (JSON của client hai bản bằng nhau từng byte), `patchedFullUnchanged=true`
(full `se` sau COW không đổi), `stockFullUnchanged=true` (đối chứng). Case gzip-stash: upload dùng buffer stash
gunzip ra đúng raw, bằng đúng ContentData của lần ghi file, IsGzip=true — pass.

### 2.4 (c) Gzip một lần dùng chung buffer cho write+upload

| Chuỗi | Median | Ghi chú |
|---|---|---|
| Synthetic stock 3× gzip (full JSON 79 MB + client + full lại) | 2.526 ms | nhiễu cao (2.291..2.897) |
| Synthetic patched 2× gzip (full + client, upload dùng lại buffer full) | 1.333 ms | upload gunzip == full ✓, byte-equal với stock ✓ |
| **Payload thật: stock 2× gzipSync(23,56 MB)** (packageFE + upload) | **297,8 ms** [277,3..385,6] (3 lần) | |
| **Payload thật: patched 1× gzipSync** | **192,1 ms** [147,7..196] | tiết kiệm median **≈106 ms** ≈ đúng một lần gzipSync theo (a) 123 ms (sai số nhiễu máy) |

Kết luận (c): phương án dùng chung buffer đúng cơ chế, tiết kiệm đo được trên payload thật ~0,11 s mỗi lần Run
remote-debug trên máy này; giá trị lớn hơn nằm ở việc bỏ một vòng churn buffer 23,56 MB -> 2,17 MB dưới áp lực GC
của renderer (không đo được bằng micro-benchmark trống — cần B-export loop sau vá).

## 3. Bản vá asar tối thiểu đề xuất

Quy ước: vị trí = file + offset xấp xỉ trong text đã giải mã; neo thay thế = chuỗi nguyên văn (đã kiểm chứng
xuất hiện **đúng 1 lần** trong chunk chứa nó). Chỉ đọc app.asar bằng Python như các `*.py` mẫu; việc áp vá vào
asar thật nằm ngoài phạm vi sandbox này.

### 3.1 P1 — Dt.split hết cloneDeep (common~E.09b29c2c.js, class Dt quanh @315.9k)

Thay toàn bộ class sau (old, count=1):

```js
class Dt{static split(e){const t=(0,q.A)(e),n=new Set,i=t.GraphData??[];for(let s=i.length-1;s>=0;s--){const e=i[s];e&&(St(e.declare??0)&&(e.ID&&n.add(e.ID),i.splice(s,1)))}return t.GraphData=i,0===n.size||(Mt(t.LogicEntityDatas,n),t.ChunkData&&(At(t.ChunkData.SceneChunks,n),At(t.ChunkData.PrefabChunks,n))),{client:t}}}
```

bằng (new — giữ nguyên St/Mt/At, giữ đường ngắn mạch n.size===0, giữ warn của At):

```js
class Dt{static split(e){const t={...e},n=new Set,i=(t.GraphData=(e.GraphData??[]).slice());for(let s=i.length-1;s>=0;s--){const e=i[s];e&&(St(e.declare??0)&&(e.ID&&n.add(e.ID),i.splice(s,1)))}if(0!==n.size){if(e.LogicEntityDatas){const s=e.LogicEntityDatas.slice();for(let i=0;i<s.length;i++){const e=s[i],r=e?.GraphIDs;r&&r.some((e=>n.has(e)))&&(s[i]={...e,GraphIDs:r.filter((e=>!n.has(e)))})}t.LogicEntityDatas=s}const s=e.ChunkData;if(s){const o={...s};for(const a of["SceneChunks","PrefabChunks"]){const e=s[a];if(!e)continue;const i=e.slice();for(let r=0;r<i.length;r++){const e=i[r],d=e?.Data;if(!d||0===d.length)continue;let o2;try{o2=i.i.EntityDataChunk.decode(d)}catch(n){console.warn("[GameDataSplitter] failed to decode EntityDataChunk, skip stripping refs for this chunk:",n);continue}Mt(o2.LogicEntityDatas,n)>0&&(i[r]={...e,Data:i.i.EntityDataChunk.encode(o2).finish()})}o[a]=i}t.ChunkData=o}}return{client:t}}}
```

Điều kiện an toàn riêng của P1: (i) không còn code hậu-split mutate các object dùng chung qua client
(đã grep `clientData`/`Dt.split` mỗi nơi 1 lần trong E/C/editorview — nhưng bước kiểm chứng mục 4 vẫn bắt buộc
chạy trên bản copy vì grep tĩnh không phủ được truy cập động theo tên khác); (ii) `EntityDataChunk.decode` trả
object mới mỗi lần (đúng ngữ nghĩa protobuf decode — bằng chứng: At stock decode rồi sửa trực tiếp `o` trước khi
encode lại, tức stock cũng dựa vào tính tươi này); (iii) giữ nguyên hành vi `GraphData` undefined -> `[]` trên client.

### 3.2 P2 — Gzip một lần: stash buffer đã gzip từ packageFE sang uploadGSResource

Ý tưởng: `packageFERuntimeGameData` đã gzip full ContentData vào wrapper `g` cục bộ rồi bỏ đi. Vá lưu `g` lên
PackageInfo (đối tượng `e` của hàm, vốn là `this.m_PackageInfo`); `uploadGSResource` lấy lại ContentData+IsGzip
đã tính, chỉ đổi DownloadDesc (phần phải đổi vì URL file-server đi upload), và bỏ qua zipContentData khi có stash.
**Không** mutate `prebuildData.ContentData` gốc (lý do ở 3.3).

Common~E @328554 (trong packageFERuntimeGameData) — old (count=1):

```js
this.zipContentData(g);let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);
```

new:

```js
this.zipContentData(g);e._gzPrebuild=g;let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);
```

Common~.2f85043b.js @204583 (trong uploadGSResource) — old (count=1):

```js
let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,ContentData:h.ContentData,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(u).finish()});this.zipContentData(P);
```

new:

```js
let _z=a._gzPrebuild;let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,ContentData:_z?_z.ContentData:h.ContentData,IsGzip:_z?_z.IsGzip:h.IsGzip,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(u).finish()});_z||this.zipContentData(P);
```

Hành vi từng nhánh: có stash + đã gzip (IsGzip=true) -> P mang đúng buffer của lần ghi file, bỏ zip lần 2 ✓.
Có stash nhưng zip thất bại/không nhỏ hơn (IsGzip=false, ContentData vẫn là raw) -> dùng raw + bỏ zip: output
encode giống hệt stock (field IsGzip=false own-property ở cả hai đường) ✓. Không có stash (upload chạy không qua
FERuntime package, hoặc build type khác) -> fallback `h.ContentData` + zip như stock ✓.
Lưu ý DownloadDesc của `g` không dùng lại (URL đã gắn CacheServerUrl khi s=true) — upload tự encode từ `u`
đã rewrite sang object_name, đúng stock.

### 3.3 Phương án bị bác (ghi lại để khỏi thử lại)

Gán ngược `h.ContentData=g.ContentData; h.IsGzip=g.IsGzip` lên prebuildData gốc trông ngắn hơn, nhưng bị bác vì
các consumer khác dựng wrapper mới từ `h.ContentData` **mà không kèm IsGzip**: `packagePrebuild` (E @326499) và
đường Release editorview (@1403845, qua `ZipContentData`). Nếu ContentData đã là gzip mà IsGzip không theo
wrapper, consumer gunzip-một-lần sẽ nhận stream gzip-lồng-gzip (hoặc zipContentData có guard IsGzip trên wrapper
mới vẫn false nên gzip chồng). Stash tách bạch tránh đúng rủi ro này, giá phải sửa hai chunk thay vì một —
đáng giá.

Tùy chọn mở rộng sau (chưa đề xuất áp cùng đợt): đường Release editorview @1403845 gzip lại full lần nữa —
có thể reuse cùng `_gzPrebuild` nhưng `r.ContentData` ở đó là buffer đã clone qua `(0,x_.A)` nên phải patch
tại điểm dựng `r` (kèm IsGzip) chứ không dựa identity. Ngoài ra `packageFERuntimeGameData` encode downloadDesc
hai lần từ cùng `p` không đổi — gom thành một buffer là tối ưu nhỏ độc lập, không thuộc hai điểm của nhiệm vụ này.

## 4. Giao thức kiểm chứng tương đương bắt buộc trước khi áp thật

Chạy trên **bản copy** của một project (vd PlantsVsZombiesFCC) và bản copy app.asar đã vá, không chạy lên bản cài gốc:

1. Chụp stock trước: Run (và Run remote-debug) bằng bản chưa vá trên bản copy project; lưu
   `Temp/Debug/FEUserLevelData.bytes`, `FEUserLevelData_Client.bytes`, và payload G mà uploadGSResource gửi server
   (bắt tại điểm `return G` hoặc log độ dài/MD5 của G).
2. Áp P1+P2, Run lại cùng trạng thái project (không sửa scene/code ở giữa). So sánh:
   - Mở cả hai file: bộ giải bao ngoài `UGCVersionControlData` (PublicVersion/CompatibleVersion/DownloadDesc phải bằng nhau;
     field 5 IsGzip phải bằng nhau), gunzip ContentData hai bản và **so byte từng byte** — phải trùng khớp tuyệt đối
     (zlib xác định, mục 2.1). Đây là phép kiểm mạnh nhất cho P2 và cho phần encode của P1.
   - Decode sâu `UGCGameData` của cả bốn file (full/client × stock/patched) và so từng field:
     GraphData (tập ID + declare + Rules từng graph), LogicEntityDatas (từng GraphIDs), ChunkData từng chunk Data
     (decode EntityDataChunk rồi so) — phải bằng nhau. Riêng thứ tự GraphData: exporter hiện đã vô định thứ tự
     (CollectGraphData dùng Promise.all) nên so theo ID; nếu thứ tự khác mà tập nội dung bằng nhau thì vẫn đạt,
     nhưng phải ghi nhận.
   - Payload upload G: gunzip ContentData của G (patched) phải bằng byte ContentData thô của file full (patched),
     và bằng gunzip của G stock; DownloadDesc của G phải encode từ đúng `u` đã rewrite (so sau decode field DownloadDesc).
3. Kiểm chứng bất biến full: decode file full patched phải không thiếu graph ID nào so với stock (test rò rỉ mutation
   của P1) — phép ở bước 2 đã bao phủ, nhưng nêu riêng thành tiêu chí dừng: sai một ID thì không áp.
4. Case biên bắt buộc có trong project test: graph declare=0, graph PR|Server, graph PR|Client,
   LogicEntityDatas tham chiếu graph đã loại ở cả top-level và trong chunk, chunk decode lỗi (Data hỏng) phải warn
   và giữ nguyên như stock. Project không có chunk như PlantsVsZombiesFCC thì dùng thêm một project có chunk
   mới tuyên bố đạt cho đường At.
5. Đo lại bằng vòng lặp B-export có sẵn (cdp-export-loop) trên bản copy đã vá: median thời gian pha export và
   tỉ lệ GC trước/sau — số đo sandbox này chỉ là cận dưới standalone, không thay bước này.
6. Chỉ khi 2–5 đạt mới áp lên app.asar thật (và giữ nguyên hai neo chuỗi ở mục 3 để gỡ vá ngược từng điểm độc lập).

## Phụ lục — file trong sandbox

- `extract.py` / `extract2.py` / `probe*.py`: đọc asar trong bộ nhớ, trích Dt.split/St/Mt/At/packageFERuntimeGameData/
  uploadGSResource + đếm neo vá; outputs `extracted.json`, `extract2.txt`, `probe*.txt`.
- `bench.mjs` + `bench-results.json`: đo (a) gzipSync payload thật ×5 hai project, (b) synthetic stock-vs-COW,
  (c) gzip-once synthetic + thật. Cách chạy: `node --expose-gc bench.mjs`.
- `patch-sim.mjs` + `patch-sim-results.json`: kiểm chứng 5 case biên cho logic P1 và case stash cho P2.