> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Audit đường load editor/run — scene + sprites/atlas (Craftland Studio)

- **Ngày audit:** 2026-12-11 (theo log phiên thật)
- **Phạm vi:** chỉ báo cáo này. Không sửa spec/code/bản cài, không dựng asar ứng viên, không khởi động editor.
- **Nguồn sự thật (stock):** `C:\Users\hoangtuan.ngo_ctv\AppData\Local\Programs\Craftland Studio\resources\app.asar.stock-d3105967` — 69.823.197 byte, SHA256 `D3105967BAD905D2FB13E011C9073F9057CA81146B5BA2B8F60A56BDAF3639DC` (khớp sha `d3105967...` đã cho).
- **Parser asar tái sử dụng:** đọc `D:\Craftland Projects\_patch-sources\asar-patches\tools\lib\asar_io.py`; trích xuất chỉ-đọc bằng đúng thuật toán đã chứng minh trong đó (header pickle `<IIII` tại offset 12, `data_base = 16 + align4(headerLen)`, walk leaves theo `files`). Toàn bộ 625 leaves, 210 file `.js` (đã gồm `background.js`, loại `node_modules/` khi quét chunk ứng dụng; riêng chuỗi `image_merge` cũng quét cả `node_modules/`).
- **Log:** `%APPDATA%\FE\logs\2026_12_11.log` (`C:\Users\hoangtuan.ngo_ctv\AppData\Roaming\FE\logs\2026_12_11.log`, 662.491 byte, sửa cuối 13:21:48 hôm nay theo metadata hệ thống; nội dung tới 13:23:26). Chỉ đọc.
- **Spec hiện hành đã đọc để đối chiếu:** `mesh-parallel.spec.json`, `no-throttle.spec.json`, `scene-cow-p1.spec.json`, `scene-gzip-stash-p2.spec.json`, `tier3-egd.spec.json` (id `atlas-tier3-egd`), `warn-off.spec.json`, và `cache-server-v2.spec.json` (nằm trong thư mục specs nhưng **không** nằm trong danh sách live đã cho — báo cáo này phân biệt rõ khi nói handler cache). Các neo đề xuất ở Mục 3 đều đếm trên **stock** và đã kiểm tra không giao với chuỗi `find` của các spec live (xem Mục 3.0).

## Tóm tắt kết luận

| # | Điểm nghẽn / phát hiện | Bằng chứng chính | Đề xuất |
|---|---|---|---|
| 1 | Log-noise từ 3 nguồn JS/Unity chiếm ~86% dòng log hôm nay nhưng không nằm trên đường găng lớn nhất | 5.609/6.534 dòng timestamped (85,8%): `Invalid gfile desc` 3.435, missing-script 1.449, `MapLoadingProgress` 725 | Vá lọc tại nguồn C1+C2+C3 (Mục 3), rủi ro thấp, đo được ngay bằng đếm dòng log |
| 2 | Atlas: PVR 3 nền tảng chạy tuần tự `await f(Android),await f(WebGL),await f(Ios)` | EGD `packageAtlas` + bản sao 1370; hôm nay **0** lần chạy (`PVRTexToolCLI` 0 dòng) | B1+B2: `Promise.allSettled` 3 nền tảng (đã validate cú pháp) |
| 3 | `Mesh2ColliderMesh.exe` chạy tuần tự từng submesh trong 3 vòng lặp | EGD `U()`, GD loop trong `K()`, editorview loop tương ứng; wrapper `exec` bất đồng bộ, đích khác nhau | B3+B4+B5: worker-pool giới hạn 4 |
| 4 | `image_merge.exe` **không được JS gọi ở bất cứ đâu** (0 chuỗi trong mọi chunk, kể cả `node_modules/`) dù file tồn tại trên đĩa; merge ảnh là JS thuần đồng bộ (pngjs) | Mục 1.b | **Không** vá bằng `Promise.all` — CPU đồng bộ một luồng; cần worker/native nếu muốn xử lý sâu |
| 5 | Vòng FBX `Q()/z()` trộn `switch` (mesh/anim/json) có `return null` sớm + push có thứ tự | Trích đoạn Mục 1.a | **Không đủ an toàn** cho patch neo đơn giản — không đề xuất |
| 6 | 6907 (BUS preview slave): vòng trong đã vá live (`mesh-parallel`); vòng ngoài theo entry vẫn tuần tự | File đầy đủ ở Mục 1.a; hôm nay 0 dòng `BUSPreview` | A1 (bounded 4 vòng ngoài) + A2 (2 read Material/PVR song song, giữ thứ tự gửi) — ưu tiên thấp vì không xuất hiện trong log hôm nay |
| 7 | Thời gian lớn nhất còn lại **không** thuộc JS scene/atlas: hai khoảng lặng khởi tạo Unity/gameview (6,4–9,9s + 7,0–8,2s mỗi run) và fccompile autosave 24–39s mỗi ~10 phút (ngoài đường run) | Mục 2 | Ngoài tầm patch neo JS trong phạm vi này; cần marker đo WrapSpan của `Export()` nếu muốn quy kết tiếp |

---

## 1. Bằng chứng trong chunk JS của stock

### 1.a Vòng lặp đọc file tuần tự bằng `await` quanh `ReadFile` + `Message("UpdateResourceByData")`

**Cách quét:** regex `await[^;\n]{0,80}ReadFile\(` trên các chunk đích + quét `for...of` có `await` trong cửa sổ 900 ký tự. Kết quả đếm `await ... ReadFile(`: `editorview` 4, `common~GD` 3, `common~E` 3, `common~EGD` 0, `common~ED` 0, `common~` 0, `6907` 3, `1370` 0, `gameview` 0, `index` 0.

#### A. Mẫu đã vá ở `js/6907.2ccb9400.js` (stock, toàn bộ file 3.345 byte — trích các đoạn liên quan)

Vòng trong (đã được spec live `mesh-parallel` chuyển thành `Promise.all` không giới hạn):

```js
async loadData(e,t,a,s,o,i){const n=a.JoinPath(e,t),r=a.JoinPath(n,"Common",t),c=a.ReaddirSync(r);if(c){for(let d of c)if(d.endsWith(".~@FFFUB")||d.endsWith(".~@FFSKIN")){const e=`${t}-${d}`;let o={uuid:e,name:d,type:p.R.Mesh,data:"bytes"};const n=await a.ReadFile(a.JoinPath(r,d));s.Message("UpdateResourceByData",[JSON.stringify(o),n]),i.push(o)}}else{{
```

Nhánh `else` (khi thư mục `Common` không có) — hai lần `await ReadFile` độc lập nối tiếp (đề xuất A2):

```js
const e=await a.ReadFile(a.JoinPath(n,"Material",t));if(e){let a={uuid:t,name:t,type:p.R.Material,data:"bytes"};s.Message("UpdateResourceByData",[JSON.stringify(a),e]),i.push(a)}}{const e=await a.ReadFile(a.JoinPath(n,"WebGL",t+".pvr"));if(e){let a={uuid:o+"."+t,name:t,type:p.R.Texture2D,data:"bytes"};s.Message("UpdateResourceByData",[JSON.stringify(a),e]),i.push(a)}}}}
```

Vòng ngoài trong `loadProject` — vẫn tuần tự từng entry của `Cache/` (đề xuất A1). Lưu ý `await(0,n.z7)(0)` là delay 0 để nhường vòng lặp:

```js
if(await o.promise(),u.f1.BUS_PREVIEW=!0,c)for(let e of c){const r=e;"packages"!=r&&(await this.loadData(i,r,s,o,t,a),await(0,n.z7)(0))}await(0,n.z7)(100)
```

Định nghĩa `ReadFile` phía dưới (bản trong `common~EGD` idx 3123878, cùng mẫu ở `background.js` idx 2195985) cho thấy đây là đọc file bất đồng bộ của Node, không phải IPC tuần tự — tiền đề để song song hoá có giới hạn là an toàn về bản chất thao tác:

```js
async ReadFile(e,t){return r.existsSync(e)?r.promises.readFile(e,t):null}
```

`Message` phía gửi có tính đồng bộ tại thời điểm gọi (đoạn trong `common~E`: nếu chuỗi dài thì `sendLargeMsg` cắt lát rồi `SendMessage` trong vòng `while` đồng bộ; trích ở Mục 1.c), nên các `Promise` đọc song song chỉ đổi **thứ tự hoàn thành**, không tạo race ghi file. Mảng đích `projectLoads[e]` được `push` theo uuid — `UnloadProject` duyệt mảng và gửi lại từng phần tử theo uuid, thứ tự không phải bất biến ngữ nghĩa. Rủi ro chính của A1 là số đọc đồng thời (mở nhiều fd + nhiều `Message` lớn liên tiếp cho Unity) — vì vậy Mục 3 đề xuất bounded 4 thay vì `Promise.all` trần, và giữ `await(0,n.z7)(0)` trong từng task.

#### B. Hai `await ReadFile` còn lại trong vòng FBX `Q()` (GD) / `z()` (editorview) — **không đề xuất song song hoá bằng neo**

Vòng này nằm trong `async function Q(e,t,n,r)` của `js/common~GD.78a09702.js` idx 619352 (bản sao gần như nguyên văn trong `editorview` idx ~881300, hàm `z`). Thân vòng là một `switch` theo đuôi file; hai nhánh có `await`:

```js
case".Anim":try{const r=await i.ReadFile(n),a=i.StatSync(n);if(r.length<6)return null;...
case".json":try{const e=await i.ReadFile(n,"utf8"),t=JSON.parse(e);...
```

(Trích đầy đủ 300 ký tự quanh hai điểm: GD idx 620984 `await i.ReadFile(n)` với nhánh `.Anim` + `l.Anims.push(...)` sau decode; GD idx 621423 `await i.ReadFile(n,"utf8")` với `t.ImportSucceeded?l.ManifestJSON=t:...`.)

Vì sao **không đủ an toàn** cho một patch `Promise.all` kiểu neo:

1. `if(r.length<6)return null` nằm trong nhánh `.Anim` — thoát **toàn bộ** `Q()` giữa vòng (bỏ manifest). Song song hoá buộc phải mô phỏng lại ngữ nghĩa "dừng ở phần tử đầu tiên theo thứ tự thư mục vi phạm điều kiện" bằng cách gom kết quả có chỉ mục rồi lắp lại — không còn là thay thế cục bộ.
2. Các nhánh cùng `push` vào `l.Meshes` / `l.BoneInfos` / `l.Anims` và gán `l.ManifestJSON`; thứ tự của ba mảng này là đầu ra của hàm (trả `r.manifest=l`). Đổi thứ tự hoàn thành là đổi hành vi quan sát được.
3. Nhánh `.sk` là đồng bộ hoàn toàn (`ReadFileSync` + decode + push ngay trong vòng) xen kẽ các nhánh bất đồng bộ — tách vòng thành task song song phải giữ đúng điểm chèn tương đối này.

Kết luận: cần refactor có kiểm thử riêng (thu thập kết quả theo index + tái lắp theo thứ tự `ReaddirSync` + tái tạo early-return), **không** nằm trong một spec neo. Import FBX cũng là thao tác một lần theo tài sản (có log `FBX update start` qua `AddLog` UI) và hôm nay 0 lần chạy (Mục 2) nên không có bằng chứng chi phí đo được.

Các điểm `await ReadFile` **không** nằm trong vòng lặp file (đã kiểm tra ngữ cảnh, loại trừ): editorview idx 889592 / GD idx 627768 (đọc một file mesh rồi `ParseBytesToMesh`, có `if(o.length<6)return null` tại chỗ — đơn lẻ); editorview idx 1960286 (đọc một file package người dùng chọn bằng dialog, nối tiếp `loadAsync` — phụ thuộc dữ liệu); `common~E` idx 218104 (đọc `description.ecad` một lần); `common~E` idx 333271 trong `Lt()` là phụ thuộc tuần tự thật — exe ghi file rồi mới đọc:

```js
async function Lt(e){const t=o.V.Get(v.Ol),n=t.JoinPath(t.GetPathProvider().GetUtilityPath(),"UGCVersionAdapter.exe"),i=e+"_updated";return await Rt(`"${n}" -i "${e}" -o "${i}"`),await t.ReadFile(i)}
```

`common~E` idx 218624 nằm trong vòng poll `while(d){... s=await c.ReadFile(...description.ecad...)}` chờ file xuất hiện — song song hoá vô nghĩa (đây là chờ điều kiện, không phải gom công việc độc lập).

#### C. Các vòng "đọc/đẩy resource" tương tự nhưng không dùng `await ReadFile` trực tiếp — đã kiểm tra, kết luận từng điểm

1. **LOD tạm thời (GD idx 630516 / editorview idx 892340):** `for(let i of n){...o.Message("UpdateResourceByData",JSON.stringify(i))}` — nhưng `data` chỉ là URL cache-server `(0,C.S)(t)`, không đọc file, không `await` trong thân vòng (`await` nằm ở `RequestBuildMeshPa...` sau vòng). Không có gì để song song hoá.
2. **EGD `U()` — Mesh2Collider cho terrain/simple mesh (idx 2198935):** vòng chỉ chạy exe, không `push`, không early-return → **đề xuất B3**. Trích đoạn (300 ký tự đầu của vòng):

```js
for(let t of e)if(t.endsWith(".~@FFFUB")||t.endsWith(".~@FFSKIN")){let e=t.replace(".~@FFFUB",".~@FFMC");e=e.replace(".~@FFSKIN",".~@FFMC");const i=`"${n}" "${r}\\${t}" "${r}\\${e}" `;let o=await x(i);o.stderr&&console.error("[ExportMeshCollider]:"+o.stderr),o.stdout&&console.log("[ExportMeshCollider]:"+o.stdout)}
```

Wrapper `x` (idx 2198494): `function x(e){return console.log(e),new Promise((t=>{(0,v.exec)(e,((e,i,n)=>{t({stdout:i,stderr:n})}))}))}` — `exec` bất đồng bộ, promise không bao giờ reject. Mỗi phần tử có cặp nguồn/đích khác nhau (đổi đuôi `.~@FFFUB/.~@FFSKIN` → `.~@FFMC`).

3. **GD `K()` / editorview vòng Mesh2Collider thứ hai (GD idx 623742 / editorview idx 885566):** thân vòng là `switch` nhưng chỉ có nhánh FFFUB/FFSKIN chạy exe rồi `break`, không push, không early-return:

```js
let t=o.ReaddirSync(g);for(let n of t){const t=L().extname(n);switch(t){case".~@FFFUB":case".~@FFSKIN":let t=n.replace(".~@FFFUB",".~@FFMC");t=t.replace(".~@FFSKIN",".~@FFMC");const r=`"${e}" "${g}\\${n}" "${g}\\${t}" `;let a=await J(r);console.log(a.stderr),console.log(a.stdout);break;default:break}}
```

→ **đề xuất B4 (GD) và B5 (editorview)** với cùng mẫu bounded-4 (lọc theo đuôi trước, giữ nguyên lệnh exe/log).

4. **`common~ED` loadLibrary (idx 889144):** `for(let i of p)s.has(i)||await this.loadLibrary(i);this.refreshResPackages();` — tuần tự hoá có chủ đích trước `refreshResPackages()`/`SortAll()`; đây là đăng ký thư viện (trạng thái dùng chung), không phải đọc file độc lập. Không đề xuất.
5. **`1370` pacItem (idx 28043):** `for(let c of i.fileMap.values()){...let e=await this.pacPcklet(t,c);this.pushPckLet("Auto",t,e)}e(n/o),await(0,s.z7)(0)` — cùng mẫu export dùng chung collector + callback tiến độ; hôm nay không có dòng `Package ` nào (Mục 2) nên không có chi phí đo được. Không đề xuất trong đợt này.

Nhận xét chung cho Mục 1.a: **ngoài 6907, không còn vòng lặp nào khớp đúng mẫu `await ReadFile` + `Message("UpdateResourceByData")` trong các chunk đích.** Các cơ hội còn lại là vòng chạy-exe (B3–B5) và nhánh else/vòng ngoài của 6907 (A1/A2).

### 1.b Cách editor gọi `image_merge.exe` / `PVRTexToolCLI`

#### `image_merge.exe`: 0 lần xuất hiện trong mọi JS của stock — merge ảnh là JS thuần

- Đếm chuỗi `image_merge`, `ImageMerge`, `imageMerge`, `mergeTex` trên toàn bộ `.js` (gồm cả `node_modules/`): **0**. Chuỗi `merged_image` xuất hiện nhiều (tên file đầu ra), nhưng không có tên exe.
- File **tồn tại trên đĩa** (kiểm kê chỉ-đọc): `...\resources\LocalData\Utilities\image_merge.exe` cùng thư mục với `PVRTexToolCLI.exe`, `PVRTexToolCLI_etc2.exe`, `Mesh2ColliderMesh.exe`, `ImportFBX.exe`, `GenNavMesh.exe`. Đường dẫn tiện ích suy ra từ `GetUtilityPath(){return this.GetExtraDataRoot()+"Utilities/"}` (`background.js` idx 2199821 và bản sao trong `common~EGD` idx 3058337), khớp tiền tố `...\resources\LocalData\Utilities\` thấy trong log fccompile.
- Việc merge thật sự hiện nay là hàm JS (module xuất `dc:()=>D` — header GD idx 895563 trở về trước: `.d(t,{Ay:()=>y,GW:()=>m,MZ:()=>h,dc:()=>D})`). Trích đoạn 300 ký tự quanh vòng đọc ảnh (GD idx 895722):

```js
const d=[];for(const s of i.imageInfos||[]){const e=n.ReadFileSync(s.path);if(!e||"string"===typeof e){console.warn("image merge: cannot read source image: "+s.path);continue}const t=b(e,(s.path||"").toLowerCase());if(!t)continue;let r=t.data;t.width===s.width&&t.height===s.height||(r=C(t,s.width,s.height)),P(p,s.x,s.y,s.width,s.height,r),d.push({x:s.x,y:s.y,width:s.width,height:s.height})}t&&g(p,d);
```

Toàn thân `D()` còn gồm: `ReadFileSync(image_info.json)`, tạo canvas `new c.O({width:o,height:u})`, giải mã từng sprite bằng `c.O.sync.read(e)` (pngjs đồng bộ — xem hàm `b()` idx 894807 `const n=c.O.sync.read(e);return{width:n.width,...}`), resize song tuyến tính `C()` theo từng pixel, blit `P()`, ghi đè biên `g(p,d)` khi `gap>=2`, cuối cùng `n.WriteFileSync(A,c.O.sync.write(p))`. Mọi bước đều **đồng bộ trên luồng chính** — `Promise.all` không tạo song song thật. Các đầu gọi: GD `await(0,d.dc)(m,f.gap>=2)` (GIF atlas), `common~E` `await(0,c.dc)(s,e.gap>=2)` trong `buildAtlas`, editorview bản sao `await C(t,n.gap>=2)`. Đầu đọc có đường dự phòng tên không đuôi mở rộng: `const C=p.JoinPath(m,"merged_image"),P=p.JoinPath(m,"merged_image.png"),D=p.ExistsSync(P)?P:C` (GD idx 605514) — dấu vết của định dạng cũ (khả năng exe cũ tạo file không đuôi), nhưng JS hiện tại không spawn exe nào cho merge.

**Kết luận 1.b (merge):** không có đường gọi `image_merge.exe` từ JS để mà "đồng bộ hoá/tuần tự hoá". Nếu atlas rebuild là nút cổ thực đo được thì hướng xử lý là worker/native — ngoài tầm một patch neo, và báo cáo này **không** đề xuất neo cho `D()`.

#### `PVRTexToolCLI(.exe/_etc2.exe)`: hai điểm gọi, cả hai qua `exec` bất đồng bộ, tuần tự nằm ở chuỗi `await` của caller

Chuỗi `PVRTexToolCLI` chỉ có trong `common~GD` (4 lần = 2 điểm gọi × 2 biến thể tên trong một biểu thức tam nguyên) và bản sao trong `editorview` (4 lần). `common~EGD`, `common~E`, `1370`, `gameview` có 0 lần — chúng gọi qua hàm xuất `H0` của module texture.

Đường dẫn exe (GD idx 865743, nhánh cache của hàm `R`):

```js
const e=d.JoinPath(d.GetPathProvider().GetUtilityPath(),P?"PVRTexToolCLI_etc2.exe":"PVRTexToolCLI.exe"),t=`${m}.tmp-${Date.now()}-${Math.random().toString(16).slice(2)}.pvr`,n=`"${e}" -i "${a}" -o "${t}" ${p}`;let r=await N(n);
```

trong đó `P` đúng khi định dạng chứa `ETC2` và ảnh không phải `.tga`; đầu ra tạm có hậu tố ngẫu nhiên nên hai lần gọi cùng đích vẫn không giẫm file tạm (nhưng bước rename cuối + `imageInfo.json` vẫn là ghi dùng chung theo cặp file+định dạng — xem cảnh báo R ở Mục 3.3). Wrapper chạy lệnh (GD idx 866822 trở đi):

```js
function N(e){console.log(e);const t=r.V.Get(l.Ol);return new Promise((n=>{(0,s.exec)(e,{cwd:t.GetPathProvider().GetUtilityPath()},((e,t,r)=>{n(e?{stdout:"",stderr:"Error:"+e.message}:{stdout:t,stderr:r})}))}))}
```

Tức là `child_process.exec` (chuỗi lệnh shell, `cwd` = thư mục Utilities), promise **không reject** — lỗi nằm trong `{stdout,stderr}`. Không có `spawnSync`/`execSync` nào cho PVR/FBX/audio trong các chunk này (các `execSync` trong `common~EGD` là dò mô hình máy bằng `wmic`/`sysctl`).

Định dạng theo nền tảng (GD idx 866822, module xuất `H0:()=>M, ot:()=>R, zl:()=>E`):

```js
const U={Android:"-flip y -f ETC2_RGBA,UBN -q etcfast",Ios:"-flip y -f ASTC_6x6,UBN,sRGB",WebGL:"-flip y -f BC3,UBN,sRGB"},G={Android:"-flip y -f ETC2_RGB,UBN -q etcfast",Ios:"-flip y -f ASTC_6x6,UBN,sRGB -alpha white.png",WebGL:"-flip y -f BC1,UBN,sRGB -alpha white.png"};
```

Hai mẫu sử dụng trái ngược nhau:

- `R()` (**có cache**) — dùng cho texture đơn lẻ ở đường import: kiểm tra `imageInfo.json` (md5 + format + version + readable) trước khi chạy exe; trúng cache thì `return!0` không chạy gì. Caller `E()` (GD idx 862585) chỉ gọi `R(A,"WebGL",...)` — đường import chỉ sinh WebGL/PVR. `R` còn được dedupe theo fileId ở lớp trên (`const T=new Map` + hàm `v()` trong cùng module) nên **không đề xuất đụng vào `R`**.
- `M()`/`U()` xuất `H0` (**không cache nội tại**): `const y=`"${d}" -i "${a}" -o "${A}" ${c}`;let f=await N(y);return f` với `EnsureDir` riêng theo thư mục nền tảng. Cache nằm ở caller: EGD `f()` kiểm tra cờ bẩn `l` hoặc `(0,v.zZ)(e,i)` (tồn tại/đủ mới) trước khi gọi `H0`; GD/Editor `G()/M()` kiểm tra `ExistsSync(WebGL/merged_image.pvr)`.

Chuỗi tuần tự theo nền tảng (điểm đề xuất B1/B2) — EGD `packageAtlas` idx 548397:

```js
let a=(0,v.BC)(o),l=!1;(e.textureFileInfo!=(0,S.v)(s)||(0,v.zZ)(a,"\\merged_image.png"))&&(l=!0),await f(a,"Android"),await f(a,"WebGL"),await f(a,"Ios");let c=We(e,o);this.SaveOrDelete(i.JoinPath(o,"Android.pck"),c.Android),this.SaveOrDelete(i.JoinPath(o,"Ios.pck"),c.IOS),this.SaveOrDelete(i.JoinPath(o,"WebGL.pck"),c.WebGL)
```

với helper ngay sau đó: `async function f(e,t){let i="\\"+t+"\\merged_image.pvr";(l||(0,v.zZ)(e,i))&&await(0,I.H0)(o,t,"merged_image.pvr",s,!1,!1,!0)}`. Bản sao ở `1370` idx 29023 giống hệt cấu trúc với helper `p`: `await p(o,"Android"),await p(o,"WebGL"),await p(o,"Ios");`, rồi `SaveOrDelete` ba nền tảng. `SaveOrDelete` stock là đồng bộ (spec live `atlas-tier3-egd` biến nó thành async nhưng vẫn `await` tuần tự ba nền tảng — giữ vậy là hợp lý vì gzip đã song song 4 worker bên trong `Ie.Export`).

Ngoài ra còn hai vòng lặp atlas tuần tự **không** đề xuất đợt này: EGD `buildAtlas()` — `for(let n of t){await this.packageAtlas(n);for(let e of n.spriteInfos){...addCustomResourcePreview...}}` (idx 546704; `packageAtlas` cùng đẩy vào `downloadTemplate.PackageList`/`ResourcePackageInfo.RefPackages` — dùng chung trạng thái) và `common~E` `BuildAtlases(){for(let e of this.m_usingAtlas)await this.buildAtlas(e)}` (idx 8505; thân là merge đồng bộ ở trên — song song hoá không được lợi CPU). `1370.buildAtlas` còn có callback tiến độ `a(s/t)` giả định tiến độ đơn điệu tuần tự.

### 1.c Nơi log Unity được relay về FE log — bốn kênh, khả năng lọc ở tầng JS

**(i) Unity stdout/stderr qua `Module.print/printErr` (EGD, một định nghĩa duy nhất).** `createUnity` đăng ký:

```js
const e=e=>{this.ignoreUnityLog(e)||this.printUnityLog(e)},i=(e,...t)=>{if(this.ignoreUnityLog(e))return;const i="Unity stderr: ";this.isErrorLog(e)?console.error(i+e,t):console.log(i+e,t)},n={printErr:i,print:e,quit:()=>{}}
```

rồi `UnityLoader.instantiate("unity",this.src,{...,Module:n})` — và shim UnityLoader trong EGD (idx 970440) gộp `r.Module` vào config trước khi gọi `createUnityInstance(s,a,...)` toàn cục. Bộ lọc sẵn có:

```js
ignoreUnityLog(e){return"string"!=typeof e||(e&&(e=e.trim()),!e||!!e.includes("Filename: currently not available on il2cpp Line"))}
```

`printUnityLog` gom tới 30 dòng rồi `handleUnityLogs` in kèm tiền tố `"Unity stdout: "` / `"Unity stderr: "`. **Hôm nay đếm được 0 dòng có hai tiền tố này** — kênh này không đóng góp dòng nào vào log hôm nay, nên mở rộng `ignoreUnityLog` (đề xuất C4) tự nó **không** giải thích được các dòng missing-script đang thấy.

**(ii) Log có cấu trúc U2V `LogMsg` → `HandleLogMsg` → `console.userLogWarning`.** Trong `common~E` (idx 807175; bản sao y hệt trong `gameview` idx 121903):

```js
window.OnU2VMessage=(e,t)=>{if(e==h.H.EU2VMessageType.UnityLoaded)this.setReady();else if(e==h.H.EU2VMessageType.LogMsg){let e=h.H.U2V_LogMsg.decode(t);this.HandleLogMsg(e)}...
HandleLogMsg(e){switch(e.logType){case 0:console.userLog(e.locKey,e.locParams);break;case 1:console.userLogWarning(e.locKey,e.locParams);break;case 2:console.userLogError(e.locKey,e.locParams);break;default:break}}
```

`console.userLogWarning` được định nghĩa trong EGD (idx 2549851; bản sao `common~LP`): `console.userLogWarning=function(){t.enquePending([...arguments],i,"warn",u.FY.WARNING,!0),t.triggerPendingLog()}` — tức mức `warn` + đưa vào hàng chờ log-panel của FE. Các dòng missing-script hôm nay có dạng `[warn] (editorview) The referenced script ... is missing!` — **không tiền tố** `Unity stdout/stderr:`, đúng dạng của kênh này. Chuỗi `referenced script` xuất hiện **0 lần** trong mọi JS (Unity sinh chuỗi ở phía native rồi gửi như `locKey`). Đây là suy luận loại trừ có căn cứ (đã loại kênh i bằng đếm tiền tố = 0; shim luôn gắn `Module` nên không có đường print mặc định không tiền tố từ JS), nhưng chưa phải bằng chứng runtime trực tiếp — cách kiểm chứng ghi ở đề xuất C2.

**(iii) `MapLoadingProgress` qua callback FELib trong `SetUnityInstance` (`common~E`, bản sao `gameview`).** Trước khi warn, callback đã phát sự kiện cho UI:

```js
if(this.onU2VMessage.Fire(e,t),e==h.H.EU2VMessageType.MapLoading){let e=h.H.U2V_MapLoadingProgress.decode(t);console.warn("Debug: MapLoadingProgress "+e.progress+" "+e.name)}
```

Editorview có listener riêng chuyển thành tiến độ UI: `"Entities"==e.name?pi.B.OnProgress("Scene",pi.U.SCENE_ENTITIES_LOAD,e.progress):...UNITY_MAP_LOAD...` (editorview idx 1019014). Xoá `console.warn` (C1) không đụng đường tiến độ UI vì `Fire` chạy trước.

**(iv) `console.warn` thuần của JS — `Invalid gfile desc from ...`.** Trong constructor GFile của `common~ED` (idx 1052724):

```js
let o=_.A.GetDesc(this.fileType);o||(console.warn("Invalid gfile desc from "+this.fileType),o=u.q),this.desc=o
```

và bản sao trong `common~LGP` (idx 21187, `r=m.q`). Phân bổ theo cửa sổ cũng khớp danh sách script của HTML: `debugView.html` nạp `common~ED` (không nạp LGP) — hôm nay cả 3.435 dòng đều mang nhãn `(debugView)`; `gameview.html` nạp `common~LGP` (không nạp ED) — đường dự phòng cho cửa sổ game. Đây là warn tại điểm tạo đối tượng: mỗi gfile thuộc loại chưa đăng ký `desc` trong bundle đó phát một dòng kèm chi phí enqueue log-panel tương ứng.

**(v) Điểm cuối (sink) — không đề xuất lọc tại đây.** `background.js` cấu hình electron-log ghi file `FE/logs/<yyyy_M_D>.log` (`transports.file.resolvePath`, idx 2413752) và override `console.*` của **tiến trình main** (`class Er` idx 2414127: `console[t]=(...n)=>{this.Report(t,n),e.apply(console,n)}`). Lọc ở sink sẽ ảnh hưởng mọi cửa sổ và vẫn tốn chi phí tạo/enqueue ở renderer; lọc tại nguồn (ii)/(iii)/(iv) cắt cả hai chi phí. `preload.js` (250 byte) chỉ chuyển `window.postMessage` qua IPC, không liên quan log.

---

## 2. Đối chiếu log hôm nay (`2026_12_11.log`)

**Phương pháp:** parse regex `^\[ts\] [level] (window) msg` theo từng dòng vật lý. Tổng 8.289 dòng vật lý → 6.534 dòng timestamped (238 dòng nối tiếp đa dòng không timestamp + còn lại dòng trống). Đếm theo cửa sổ: `debugView` 3.447, `editorview` 1.173, `main process` 788 (gồm heartbeat `[DebugServerManager] Port file timestamp renewed` mỗi 60s), `gameview_9` 591, `gameview_7` 524, `gameview_5` 11. Theo mức: `warn` 5.706/6.534 (87,3%), `info` 825, `error` 3.

### Đếm theo loại

| Loại dòng | Tổng | Phân bổ / cấu trúc burst |
|---|---|---|
| `Invalid gfile desc from ...` | 3.435 | Đúng 1.145/burst × 3 burst, đều ở `(debugView)`: 12:23:21.298–12:23:24.654 (3,356s), 12:24:35.782–12:24:38.508 (2,726s), 12:41:49.013–12:41:52.496 (3,483s). Theo loại: `anim` 1.548, `fScenePrefab` 1.113, `fitem` 771 (+3 dòng hậu tố khác) |
| `The referenced script ... is missing!` | 1.449 | `(editorview)` 411, `(gameview_7)` 502, `(gameview_9)` 536 |
| `Debug: MapLoadingProgress ...` | 725 | Chỉ `(editorview)`: burst 1 = 350 dòng trong 1,205s (12:24:25.425–12:24:26.630), burst 2 = 375 dòng trong 1,511s (12:41:34.827–12:41:36.338). Trong đó tên `Entities` 697, còn lại 28 dòng tiến độ `0`/`1` không tên |
| `load cache <url>` (main process) | 455 | Run A: 27 dòng 12:24:39.997–12:24:42.950 + 3 dòng 12:24:48.703–48.949. Run B: 27 dòng 12:41:54.416–12:41:56.997 + 3 dòng 12:42:02.942–03.189 + **395 dòng 12:42:20.013–12:42:48.696 (28,683s)** hầu hết là từng texture `.pvr` riêng lẻ (`webgl-noresize`) kết thúc bằng `/Atlas/.../WebGL/merged_image.pvr` |
| `fccompile_external.exe` (`$ ...` → `exited with code 0`) | 8 lượt | Nhanh khi mở/run: 0,867s (12:24:23.621→24.488), 0,729s (12:41:33.178→33.907). Chậm tại mốc :48 mỗi ~10 phút: 24,472s (12:31:48), 28,464s (12:41:48), 29,264s (12:51:48), 39,314s (13:01:48), 36,622s (13:11:48), 35,848s (13:21:48) — tổng 195,6s |
| `Send UpdateResourceByData`, `PVRTexToolCLI`, `Package `, `Mesh2ColliderMesh`, `ImportFBX`, `Texture import`, `FBX update`, `BUSPreview`, `Unity stdout:`, `Unity stderr:` | **0 mỗi loại** | — |

Handler đứng sau `load cache` là cache-server HTTP trong `background.js` (idx 2429327): `console.log(`load cache ${e.url} `);try{...i.ReadFile(c).then(...)` — mỗi request Unity là một lần đọc file bất đồng bộ, server không tuần tự hoá (đây là bản stock; spec `cache-server-v2` nằm trong thư mục specs nhưng không có trong danh sách live đã cho).

### Mốc pha theo hai lượt run

**Run A (12:24:23–12:24:49):** fccompile mở editor 12:24:23.621→24.488 (0,867s) → `exportEntityBasic fallback` 12:24:25.181 (+0,593s) → MapLoading burst ở trên → **khoảng lặng 6,386s** tới `init udp socket` 12:24:33.016 / `RuntimeDataUrl: http://localhost:57313/Temp/Debug/FEUserLevelData.bytes` 12:24:33.019 → main nạp chunk cho cửa sổ game (`load .../js/debugView.bbdf9eb0.js` 12:24:34.242, `app://./js/common~EGP...` 12:24:35.189) → burst `Invalid gfile desc` 12:24:35.782–38.508 → lần `load cache` đầu tiên (`/Temp/Debug/FEUserLevelData.bytes`) 12:24:39.997 (**6,978s** sau RuntimeDataUrl) → 27 lượt fetch tới 12:24:42.950 → `gameview_7` kết thúc 12:24:49.179.

**Run B (12:41:33–12:42:48):** cùng cấu trúc: fccompile 0,729s → exportEntityBasic 12:41:34.568 → MapLoading 375 dòng/1,511s → **khoảng lặng 9,879s** tới RuntimeDataUrl 12:41:46.221 → burst Invalid 12:41:49.013–52.496 → first `load cache` 12:41:54.416 (**8,195s** sau RuntimeDataUrl) → 27 fetch tới 12:41:56.997 → `gameview_9` tới 12:42:17.719 (ngắt kết nối) — song song có lượt fccompile autosave 12:41:48.442→12:42:16.906 (28,464s) nhưng các dòng gameview vẫn chảy liên tục trong lúc đó → sau ngắt kết nối vẫn còn burst 395 fetch texture kéo tới 12:42:48.696.

Giữa hai run (12:24:49→12:41:33) editorview không có dòng nào ngoài heartbeat main và lượt fccompile 12:31:48 — tức editor vẫn mở, không có export/run nào khác được ghi nhận. Khoảng lặng 55,76s ở đầu file (12:23:27.861 ngắt kết nối gameview_5 → 12:24:23.621 fccompile đầu) là thời gian người dùng thao tác mở editor, không tính là thời gian load.

### Khoảng nào còn lớn nhất (sau mọi vá hiện hành)

1. **Hai khoảng lặng không marker — lớn nhất trên đường run.** (a) MapLoading cuối → RuntimeDataUrl: 6,386s (A) / 9,879s (B). (b) RuntimeDataUrl → fetch `FEUserLevelData.bytes` đầu tiên: 6,978s (A) / 8,195s (B). Bên trong các khoảng này log chỉ có vài dòng nạp chunk của cửa sổ game; phần export `FEUserLevelData` (các bước `WrapSpan` như `mergeGamedata`/`finalizeLocData` trong `common~E`) và khởi tạo Unity không phát `console.*` nên **không quy kết thêm được từ file log này**. Đây là phần việc của luồng export + khởi tạo cửa sổ Unity, không phải các vòng lặp JS ở Mục 1.
2. **fccompile autosave tại mốc :48 — đơn mục lớn nhất trong log, nhưng ngoài đường run.** 24,5–39,3s/lượt × 6 lượt. Lượt mở/run dùng đường nhanh 0,7–0,9s. Lượt autosave không chặn run (run B chạy xuyên qua một lượt 28,464s mà dòng gameview vẫn liên tục) — chi phí CPU nền, không phải thời gian chờ của người dùng trong hai run này.
3. **Burst fetch texture riêng lẻ ở run B (395 lượt / 28,683s, ~14 lượt/s).** Nằm sau khi `gameview_9` đã ngắt kết nối và sau `fccompile exited` (12:42:16.906); `editorview` không phát dòng nào sau 12:42:17.147 nên **chủ sở hữu burst không xác định được từ log này** (chỉ nhãn `(main process)` của cache-server). Run A không có burst tương ứng (chỉ 30 fetch) — khác biệt hành vi giữa hai run chưa giải thích được trong phạm vi log. Tốc độ ~14/s gợi ý tuần tự hoá nằm phía client Unity đang tải từng asset, không phải phía cache-server đọc file.
4. **Burst log (nhỏ về wall-clock, lớn về dung lượng):** Invalid 2,7–3,5s/burst, MapLoading 1,2–1,5s/burst — nhưng cộng dồn 5.609 dòng. Đây là phần **đo được và lọc được ở tầng JS** (Mục 3, C1–C3) dù tiết kiệm tuyệt đối chỉ ở mức giây.
5. **Không có bằng chứng atlas/PVR nằm trên đường găng hôm nay:** `PVRTexToolCLI` 0, `Package ` 0 — hôm nay mọi PVR/atlas đều trúng cache (`load cache .../WebGL.pck` và `/Atlas/.../merged_image.pvr` là lượt đọc lại từ cache). Các đề xuất B1–B5 vì thế là giảm thời gian cho các lần **hỏng cache / export thật**, không đo được lợi ích từ log hôm nay.
6. Bằng chứng hiệu lực `warn-off`: `Send UpdateResourceByData` = **0 dòng** (trước vá, mỗi lần đẩy resource có một `console.warn`). Không có baseline cùng ngày trước vá nên không lượng hoá được thời gian đã tiết kiệm từ log này.

---

## 3. Đề xuất patch-spec

### 3.0 Quy ước áp dụng và kiểm chứng neo

- Mọi `find` dưới đây đếm trên **stock**: mỗi neo xuất hiện **đúng 1 lần trong file đích của nó** (đã đếm bằng script trích xuất; với các cặp file trùng mã như `common~E`/`gameview` thì đếm riêng theo từng file, đúng ngữ nghĩa `count` của `apply_text_replacements`).
- Đã kiểm tra bằng mắt toàn bộ sáu spec live (+`cache-server-v2`): không spec nào chứa chuỗi `find` nào dưới đây; các vùng neo không giao nhau nên thứ tự áp dụng tương đối với spec live không quan trọng, **ngoại trừ** lưu ý A1/A2 nên áp sau `mesh-parallel` khi dựng bản tích luỹ để vòng trong đã ở dạng `Promise.all`.
- Mỗi đề xuất đã được áp thử **riêng lẻ** lên text stock của chunk đích trong thư mục tạm ngoài repo rồi kiểm tra cú pháp bằng `node --check`: tất cả **OK** (bản B3 đầu tiên thiếu một dấu `)` đóng `console.log` và đã được sửa trước khi chốt — dạng chốt ở dưới đây là bản đã qua kiểm tra). Thư mục tạm đã xoá sau kiểm tra; không tạo ứng viên asar.
- Khi chép vào file spec JSON, nhớ escape JSON tiêu chuẩn: chuỗi chứa `\\` trong text chunk (ví dụ `` `${r}\\${t}` ``) phải viết thành `\\\\` trong JSON.
- Đề xuất gom nhóm: **G1 log-noise** = C1+C2+C3(+C4 tuỳ chọn), **G2 PVR nền tảng** = B1+B2, **G3 Mesh2Collider** = B3+B4+B5, **G4 6907** = A1+A2. Mỗi nhóm áp độc lập được.

### 3.1 G1 — lọc log tại nguồn (đo được ngay trên log)

**C1 — bỏ `console.warn` MapLoadingProgress** (`common~E` + `gameview`, mẫu giống `warn-off` hiện hành):

```json
{"path":"js/common~E.09b29c2c.js","find":"console.warn(\"Debug: MapLoadingProgress \"+e.progress+\" \"+e.name)","replace":"void 0","count":1}
{"path":"js/gameview.ca581945.js","find":"console.warn(\"Debug: MapLoadingProgress \"+e.progress+\" \"+e.name)","replace":"void 0","count":1}
```

Rủi ro: thấp. Mất dòng debug tiến độ trong FE log; thanh tiến độ UI không ảnh hưởng (`Fire` chạy trước warn). Kiểm chứng: chạy editor, đếm `MapLoadingProgress` trong log mới = 0, thanh load scene vẫn chạy.

**C2 — lọc missing-script tại `HandleLogMsg`** (`common~E` + `gameview`, chuỗi `find` giống hệt ở cả hai file):

```json
{"find":"HandleLogMsg(e){switch(e.logType){case 0:console.userLog(e.locKey,e.locParams);break;case 1:console.userLogWarning(e.locKey,e.locParams);break;case 2:console.userLogError(e.locKey,e.locParams);break;default:break}}",
 "replace":"HandleLogMsg(e){if(e.locKey&&\"string\"==typeof e.locKey&&e.locKey.includes(\"is missing!\"))return;switch(e.logType){case 0:console.userLog(e.locKey,e.locParams);break;case 1:console.userLogWarning(e.locKey,e.locParams);break;case 2:console.userLogError(e.locKey,e.locParams);break;default:break}}","count":1}
```

Rủi ro: trung bình-thấp về kỹ thuật, nhưng mất chẩn đoán — các Behaviour hỏng tham chiếu sẽ không còn dấu trong log lẫn log-panel (vì lọc trước `userLogWarning`/`enquePending`). Chỉ khớp chuỗi `"is missing!"` nên các `locKey` dạng khoá định danh (`FE_...`) không bị đụng. Nếu muốn giữ tính quan sát, biến thể "chỉ log N dòng đầu mỗi phiên" cần thêm trạng thái đếm — ngoài một neo đơn giản, không đề xuất ở đây. Kiểm chứng hai lớp: (1) đếm dòng `is missing!` trong log mới = 0 xác nhận đúng kênh (ii); (2) nếu vẫn còn >0 thì kênh thực tế là `print` mặc định và phải xử lý bằng C4 — đây cũng là thí nghiệm phân định kênh còn thiếu.

**C3 — bỏ `console.warn` Invalid gfile desc** (`common~ED` cho debugView/editorview; `common~LGP` cho gameview):

```json
{"path":"js/common~ED.64350366.js","find":"console.warn(\"Invalid gfile desc from \"+this.fileType),o=u.q","replace":"o=u.q","count":1}
{"path":"js/common~LGP.9039be6a.js","find":"console.warn(\"Invalid gfile desc from \"+this.fileType),r=m.q","replace":"r=m.q","count":1}
```

Rủi ro: thấp-trung bình. Fallback `desc` mặc định giữ nguyên; mất cảnh báo khi một loại gfile chưa đăng ký desc (hôm nay là `anim`/`fScenePrefab`/`fitem` ở cửa sổ debugView — nhiều khả năng bundle của cửa sổ đó không đăng ký các desc này, không phải dữ liệu hỏng từng file). Kiểm chứng: burst 1.145 dòng biến mất, project vẫn mở/đăng ký loại hình bình thường.

**C4 (tuỳ chọn, đi kèm C2) — mở rộng `ignoreUnityLog`** (`common~EGD`, kt 952190):

```json
{"find":"!!e.includes(\"Filename: currently not available on il2cpp Line\")","replace":"(!!e.includes(\"Filename: currently not available on il2cpp Line\")||!!e.includes(\"is missing!\"))","count":1}
```

Rủi ro: thấp. Nhưng theo phân tích kênh ở Mục 1.c, C4 một mình nhiều khả năng **không** làm giảm dòng missing hôm nay (kênh i cho 0 dòng) — chỉ nên áp cùng C2 như lưới an toàn cho các cửa sổ/host khác, và dùng kết quả đếm log để phân định kênh như ghi ở C2.

### 3.2 G2 — PVR ba nền tảng song song trong `packageAtlas`

**B1** (`common~EGD`, trong `packageAtlas` idx 548397): 

```json
{"find":"await f(a,\"Android\"),await f(a,\"WebGL\"),await f(a,\"Ios\");","replace":"await Promise.allSettled([f(a,\"Android\"),f(a,\"WebGL\"),f(a,\"Ios\")]);","count":1}
```

**B2** (`js/1370`, trong `packageAtlas` idx 29023; chunk này không có trong danh sách `<script>` đầu trang của editorview/gameview/debugView/index/capture — được nạp lười theo đường publish/export khác):

```json
{"find":"await p(o,\"Android\"),await p(o,\"WebGL\"),await p(o,\"Ios\");","replace":"await Promise.allSettled([p(o,\"Android\"),p(o,\"WebGL\"),p(o,\"Ios\")]);","count":1}
```

Vì sao an toàn: ba lần gọi ghi vào ba thư mục nền tảng khác nhau (`Cache/Atlas/<id>/<Platform>/merged_image.pvr`), helper chỉ đọc cờ bẩn/`zZ` dùng chung dạng chỉ-đọc và gọi `H0` (wrapper `exec` không reject). Dùng `allSettled` thay vì `all` để giữ bất biến "cả ba kết thúc mới tới `We(e,o)` đọc file" ngay cả khi một nhánh ném lỗi đồng bộ (`EnsureDir`): các nhánh còn lại vẫn chạy xong thay vì bị bỏ rơi giữa chừng. Số tiến trình đồng thời bị khoá cứng ở 3. Không đụng chuỗi `SaveOrDelete` kề sau (thuộc `atlas-tier3-egd`) nên hai spec áp độc lập. Giới hạn: helper `p` của 1370 không trích được định nghĩa trong phạm vi này — tính đối xứng với `f` ở EGD suy từ điểm gọi; cần kiểm chứng bằng một lần export thật qua đường 1370 trước khi coi là đã phủ.

Kiểm chứng: làm hỏng một atlas (đụng một sprite để cờ bẩn bật), export, xác nhận cả ba file `merged_image.pvr` được cập nhật và thời gian pha PVR giảm so với chạy tuần tự; log mới sẽ có 3 dòng lệnh `PVRTexToolCLI...` (wrapper `console.log` lệnh) thay vì luân phiên từng nền tảng.

### 3.3 G3 — Mesh2Collider bounded-4

**B3** (`common~EGD`, hàm `U` idx 2198935). `find` (lưu ý `\\` là hai ký tự backslash trong text chunk):

```json
{"find":"for(let t of e)if(t.endsWith(\".~@FFFUB\")||t.endsWith(\".~@FFSKIN\")){let e=t.replace(\".~@FFFUB\",\".~@FFMC\");e=e.replace(\".~@FFSKIN\",\".~@FFMC\");const i=`\"${n}\" \"${r}\\\\${t}\" \"${r}\\\\${e}\" `;let o=await x(i);o.stderr&&console.error(\"[ExportMeshCollider]:\"+o.stderr),o.stdout&&console.log(\"[ExportMeshCollider]:\"+o.stdout)}",
 "replace":"{const _f=e.filter((t=>t.endsWith(\".~@FFFUB\")||t.endsWith(\".~@FFSKIN\")));let _nx=0;await Promise.all([0,1,2,3].map(async()=>{while(_nx<_f.length){const t=_f[_nx++];let e=t.replace(\".~@FFFUB\",\".~@FFMC\");e=e.replace(\".~@FFSKIN\",\".~@FFMC\");const i=`\"${n}\" \"${r}\\\\${t}\" \"${r}\\\\${e}\" `;let o=await x(i);o.stderr&&console.error(\"[ExportMeshCollider]:"+o.stderr),o.stdout&&console.log(\"[ExportMeshCollider]:\"+o.stdout)}}))}","count":1}
```

**B4** (`common~GD`, vòng trong `K()` idx 623742):

```json
{"find":"for(let n of t){const t=L().extname(n);switch(t){case\".~@FFFUB\":case\".~@FFSKIN\":let t=n.replace(\".~@FFFUB\",\".~@FFMC\");t=t.replace(\".~@FFSKIN\",\".~@FFMC\");const r=`\"${e}\" \"${g}\\\\${n}\" \"${g}\\\\${t}\" `;let a=await J(r);console.log(a.stderr),console.log(a.stdout);break;default:break}}",
 "replace":"{const _f=t.filter((n=>{const x=L().extname(n);return\".~@FFFUB\"===x||\".~@FFSKIN\"===x}));let _nx=0;await Promise.all([0,1,2,3].map(async()=>{while(_nx<_f.length){const n=_f[_nx++];let t=n.replace(\".~@FFFUB\",\".~@FFMC\");t=t.replace(\".~@FFSKIN\",\".~@FFMC\");const r=`\"${e}\" \"${g}\\\\${n}\" \"${g}\\\\${t}\" `;let a=await J(r);console.log(a.stderr),console.log(a.stdout)}}))}","count":1}
```

**B5** (`editorview`, vòng tương ứng idx 885566 — cùng cấu trúc, khác tên biến `b/Y/i`):

```json
{"find":"for(let a of t){const t=L().extname(a);switch(t){case\".~@FFFUB\":case\".~@FFSKIN\":let t=a.replace(\".~@FFFUB\",\".~@FFMC\");t=t.replace(\".~@FFSKIN\",\".~@FFMC\");const r=`\"${e}\" \"${b}\\\\${a}\" \"${b}\\\\${t}\" `;let i=await Y(r);console.log(i.stderr),console.log(i.stdout);break;default:break}}",
 "replace":"{const _f=t.filter((a=>{const x=L().extname(a);return\".~@FFFUB\"===x||\".~@FFSKIN\"===x}));let _nx=0;await Promise.all([0,1,2,3].map(async()=>{while(_nx<_f.length){const a=_f[_nx++];let t=a.replace(\".~@FFFUB\",\".~@FFMC\");t=t.replace(\".~@FFSKIN\",\".~@FFMC\");const r=`\"${e}\" \"${b}\\\\${a}\" \"${b}\\\\${t}\" `;let i=await Y(r);console.log(i.stderr),console.log(i.stdout)}}))}","count":1}
```

An toàn: các vòng này không `push` trạng thái dùng chung, không early-return; mỗi phần tử một cặp nguồn/đích khác nhau; wrapper không reject nên `Promise.all` an toàn (không cần `allSettled`). Thứ tự cặp log stderr/stdout theo file sẽ xen kẽ — chỉ ảnh hưởng thẩm mỹ log. B4/B5 phải áp cả hai bản sao (GD và editorview là hai bundle riêng; cửa sổ nào nạp bundle nào thì bản đó có hiệu lực). Kiểm chứng: import/export một FBX nhiều submesh, đối chiếu đủ file `.~@FFMC` được sinh và không có `[ExportMeshCollider]` error mới.

### 3.4 G4 — 6907 vòng ngoài + nhánh else (ưu tiên thấp: đường BUS preview không chạy hôm nay)

**A1** vòng ngoài theo entry cache (bounded 4, giữ delay 0):

```json
{"find":"for(let e of c){const r=e;\"packages\"!=r&&(await this.loadData(i,r,s,o,t,a),await(0,n.z7)(0))}",
 "replace":"{const _es=c.filter((e=>e!=\"packages\"));let _nx=0;await Promise.all([0,1,2,3].map(async()=>{while(_nx<_es.length){const _e=_es[_nx++];await this.loadData(i,_e,s,o,t,a),await(0,n.z7)(0)}}))}","count":1}
```

**A2** nhánh else: đọc cả hai file trước rồi gửi theo đúng thứ tự cũ (Material trước, PVR sau):

```json
{"find":"else{{const e=await a.ReadFile(a.JoinPath(n,\"Material\",t));if(e){let a={uuid:t,name:t,type:p.R.Material,data:\"bytes\"};s.Message(\"UpdateResourceByData\",[JSON.stringify(a),e]),i.push(a)}}{const e=await a.ReadFile(a.JoinPath(n,\"WebGL\",t+\".pvr\"));if(e){let a={uuid:o+\".\"+t,name:t,type:p.R.Texture2D,data:\"bytes\"};s.Message(\"UpdateResourceByData\",[JSON.stringify(a),e]),i.push(a)}}}",
 "replace":"else{{const[_m,_p]=await Promise.all([a.ReadFile(a.JoinPath(n,\"Material\",t)),a.ReadFile(a.JoinPath(n,\"WebGL\",t+\".pvr\"))]);if(_m){let a={uuid:t,name:t,type:p.R.Material,data:\"bytes\"};s.Message(\"UpdateResourceByData\",[JSON.stringify(a),_m]),i.push(a)}if(_p){let a={uuid:o+\".\"+t,name:t,type:p.R.Texture2D,data:\"bytes\"};s.Message(\"UpdateResourceByData\",[JSON.stringify(a),_p]),i.push(a)}}}","count":1}
```

Rủi ro: trung bình. Tương tác với `mesh-parallel` live (vòng trong đã là `Promise.all` không giới hạn theo file trong một entry): tổng số đọc đồng thời có thể phình theo tích (4 entry × số mesh). `Message` gửi đồng bộ khi tới lượt nên không hỏng dữ liệu, nhưng burst gửi lớn cho Unity có thể gây khựng — nếu áp A1, cân nhắc đồng thời giới hạn lại vòng trong khi dựng bản tích luỹ (ngoài phạm vi neo ở đây). Kiểm chứng bắt buộc: mở Batch Upload Store preview một project có nhiều entry cache, xác nhận mesh/material/texture hiển thị đủ và `UnloadProject` chạy sạch; không có BUS trong log hôm nay nên không được coi là đã kiểm chứng runtime.

### 3.5 Không đề xuất (không đủ an toàn / không có lợi) — tổng kết

| Điểm | Lý do không vá bằng neo |
|---|---|
| Vòng FBX `Q()/z()` (GD/editorview) | Early-return `return null` trong nhánh `.Anim`, push có thứ tự vào 3 mảng manifest, nhánh `.sk` đồng bộ xen kẽ (chi tiết Mục 1.a-B) |
| Vòng atlas `buildAtlas()/BuildAtlases()` (EGD/common~E/1370) | Đẩy vào state dùng chung (`downloadTemplate`, tiến độ callback), merge đồng bộ không lợi khi song song hoá JS, nhân số tiến trình PVR không giới hạn nếu cộng với B1 |
| Hàm merge `D()/dc` | CPU đồng bộ một luồng (`O.sync.read/write`, `ReadFileSync`, resize từng pixel) — `Promise.all` không tạo song song thật |
| Hàm texture `R()` | Đã có cache `imageInfo.json` + dedupe theo fileId ở lớp trên; song song hoá caller sẽ race ở rename cuối + ghi `imageInfo.json` cùng file |
| Các bước `Export()` WrapSpan (`visit→meshCombine→mergeModel→packScene→visit→atlas...`, EGD idx 535720) | Phụ thuộc dữ liệu thật giữa các bước (thu thập resource trước mới đóng gói được) |
| Lọc log tại sink electron-log (`background.js`) | Ảnh hưởng mọi cửa sổ, không cắt chi phí enqueue ở renderer; lọc tại nguồn (C1–C3)strictly tốt hơn |
| `ED.loadLibrary`, `1370.pacItem` | Thứ tự đăng ký/collector + tiến độ; hôm nay không có chi phí đo được |

---

## Phụ lục: phương pháp và giới hạn

- Toàn bộ trích đoạn trong báo cáo này được trích nguyên văn từ stock (offset ký tự đã ghi kèm tại các điểm chính); số đếm chuỗi là đếm theo từng file trên text đã giải mã UTF-8 của leaf tương ứng.
- Phân tích log chỉ dựa trên `2026_12_11.log`: không có marker cho các bước `WrapSpan` của `Export()`, `packageAtlas`, hay thời lượng PVR/atlas (các đường này hôm nay không chạy hoặc không phát `console.*`), nên mọi kết luận về chi phí của chúng là **không quan sát được hôm nay** chứ không phải bằng không.
- Chủ sở hữu burst fetch 395 lượt ở run B không xác định được chỉ từ log (cache-server mang nhãn `(main process)`).
- Kênh missing-script (Mục 1.c-ii) là suy luận loại trừ mạnh nhưng chưa có bằng chứng runtime; đề xuất C2 kèm bước kiểm chứng phân định kênh (đếm lại sau khi áp).
- Các neo đề xuất mới được kiểm chứng: đếm trên stock = 1/file đích và `node --check` OK khi áp riêng lẻ. **Không** kiểm chứng runtime (không khởi động editor theo yêu cầu), không dựng asar ứng viên.