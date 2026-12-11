> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Audit chuyên sâu compiler Craftland Studio — cơ hội tối ưu tốc độ full compile

Ngày đo: 2026-12-11 · Binary: `resources/LocalData/Utilities/UGCLanguage/release/fccompile_external.real.exe`
SHA-256 `A5D003DD8319428D4A5C9630689C0B832AC875C9A058C5FA4BB6C8E72816C970`, 11.980.288 byte, `go1.21.13` (xác nhận bằng `go version -m`: module `fcg_parser (devel)`, antlr4 `v0.0.0-20220826213629-cd8f367ca010`, protobuf v1.26.0/v1.5.2, CGO_ENABLED=1, windows/amd64).
Máy đo: Intel Core i7-14700 (20 core / 28 logical), RAM 34.031.251.456 byte (~31,7 GiB).

> Trạng thái: HOÀN TẤT — đủ 10/10 lượt bench (5 cấu hình × 2 lượt, tất cả exit 0), số thô từng lượt ở §2.

## 1. Phương pháp đo (phần chạy)

- Fixture: `.../craftland-perf/wrapper-test/projUi` — Assets 4.220 file (280 `.fcg`, 9 `.fcc`, 126.824.890 byte), Libraries 8 file (gồm `sQGQ0ldo.library` 42.013.582 byte), `fcconfig.json` (CorePath trỏ bản cài thật).
- Mỗi lượt: copy mới `Assets + Libraries + fcconfig.json` sang thư mục scratch mới trong Temp, đặt `editorGen-good` (4 `.fcc` + `EditorGenSymbol.json`) vào `Temp/UGCLanguage/editorGen`, và — bắt buộc theo cơ chế `prepRoot` của wrapper — chép mọi `.fcc` trong editorGen ra thư mục gốc của project copy (4 file: `BA9iBjOL.fcc`, `EditorGenLib.fcc`, `sQGQ0ldo.fcc`, `wehss29x.fcc`). Thiếu bước này compiler lỗi thiếu file (đã biết từ các đợt test trước).
- Lệnh chạy nguyên văn (cwd = project copy), binary thật (không qua wrapper):
  `fccompile_external.real.exe -i Assets -o Temp/UGCLanguage/compiled -e Temp/UGCLanguage/editorGen -s Temp/UGCLanguage/editorGen/EditorGenSymbol.json -g -bnd -----------boundary----------- -d`
- Biến môi trường: mặc định / `GOMAXPROCS=1` / `GOMAXPROCS=16` / `GOGC=off` / `GOGC=200`; mỗi cấu hình 2 lượt. Lượt 1 chạy theo thứ tự trên, lượt 2 chạy ngược thứ tự để giảm bias drift/nhiệt. Môi trường cha không đặt sẵn GOMAXPROCS/GOGC/GOMEMLIMIT.
- Đo wall-time của tiến trình con compiler (perf_counter bao quanh Popen→wait), exit code, số file/byte trong `Temp/UGCLanguage/compiled`, stdout/stderr byte; peak working-set lấy mẫu mỗi 50 ms qua `GetProcessMemoryInfo` (PeakWorkingSetSize). Thời gian copy fixture (stage) đo riêng, không tính vào wall compile. Xoá scratch sau mỗi lượt.
- Median của 2 lượt = trung bình cộng 2 lượt (ghi cả hai giá trị thô để đối chiếu).

## 2. Số đo thô

Đã chạy đủ **10/10 lượt** (mỗi cấu hình 2 lượt; lượt 2 theo thứ tự ngược). Mọi lượt exit 0, output giống hệt nhau về kích thước: 290 file, 20.153.165 byte trong `Temp/UGCLanguage/compiled`, stdout 7.320 byte, stderr 0 byte — các cấu hình env không làm đổi kết quả biên dịch.

| Thứ tự chạy | Cấu hình | Rep | Wall (s) | Exit | Peak working-set (MB) | Peak commit/pagefile (MB) | Stage copy (s, không tính vào wall) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | mặc định | 1 | 40,768 | 0 | 1.405,0 | 1.414,4 | 9,99 |
| 2 | GOMAXPROCS=1 | 1 | 61,470 | 0 | 1.886,9 | 1.893,8 | 10,06 |
| 3 | GOMAXPROCS=16 | 1 | 37,459 | 0 | 1.418,6 | 1.424,3 | 10,37 |
| 4 | GOGC=off | 1 | 53,368 | 0 | 11.612,5 | 20.103,1 | 9,11 |
| 5 | GOGC=200 | 1 | 35,833 | 0 | 1.689,8 | 1.698,0 | 9,04 |
| 6 | GOGC=200 | 2 | 34,943 | 0 | 1.728,0 | 1.736,8 | 8,52 |
| 7 | GOGC=off | 2 | 51,486 | 0 | 12.346,5 | 20.104,1 | 8,16 |
| 8 | GOMAXPROCS=16 | 2 | 36,706 | 0 | 1.369,6 | 1.375,1 | 10,42 |
| 9 | GOMAXPROCS=1 | 2 | 51,485 | 0 | 1.929,8 | 1.938,2 | 8,00 |
| 10 | mặc định | 2 | 31,054 | 0 | 1.390,0 | 1.398,1 | 7,17 |

Lượt pilot kiểm chứng cách chạy (default, không tính vào giao thức 2 lượt) cho 39,299 s, peak WS 1.366,3 MB, output cùng kích cỡ — nằm trong khoảng dao động của default.

Median (với n=2, median = trung bình 2 lượt) và chênh lệch so với mặc định:

| Cấu hình | Wall 2 lượt (s) | Median (s) | Spread 2 lượt | Δ median so với mặc định | Peak WS median (MB) | Peak commit median (MB) |
|---|---:|---:|---:|---:|---:|---:|
| mặc định | 40,768 / 31,054 | 35,911 | 27,1% | — | 1.397,5 | 1.406,2 |
| GOMAXPROCS=1 | 61,470 / 51,485 | 56,478 | 17,7% | **+57,3% (chậm hơn)** | 1.908,3 | 1.916,0 |
| GOMAXPROCS=16 | 37,459 / 36,706 | 37,083 | 2,0% | +3,3% | 1.394,1 | 1.399,7 |
| GOGC=off | 53,368 / 51,486 | 52,427 | 3,6% | **+46,0% (chậm hơn)** | 11.979,5 | 20.103,6 |
| GOGC=200 | 35,833 / 34,943 | 35,388 | 2,5% | −1,5% | 1.708,9 | 1.717,4 |

Đọc theo cặp từng rep (tránh bị median che): `GOMAXPROCS=16` nhanh hơn mặc định 8% ở rep 1 nhưng chậm hơn 18% ở rep 2; `GOGC=200` nhanh hơn 12% ở rep 1 nhưng chậm hơn 13% ở rep 2 — **dấu hiệu không nhất quán**. Ngược lại `GOMAXPROCS=1` và `GOGC=off` chậm hơn mặc định ở cả hai rep và là hai cấu hình chậm nhất trong mọi lượt. Mặc định tự dao động mạnh (31,1–40,8 s, spread 27% — rep 1 chạy đầu chuỗi khi máy còn lạnh/cache, rep 2 chạy cuối) nên mọi chênh lệch dưới ~10% đều không phân định được trên mẫu này.

## 3. Phân tích tĩnh (pclntab)

Nguồn: `D:\Craftland Projects\_patch-sources\archive\legacy-temp\subagents2\fccompile-rea\functions.txt` (24.327 hàm), đối chiếu xref E8-call trong `.text` của chính binary và các file asm đã trích trước (`asm_*.txt`). Hàm thuộc compiler tự viết: package `main` (23 hàm) + `fcg_parser/src` (2.834 hàm top-level, 10.639 `parser`, 2.943 `message`).

### 3.1 Song song hoá: KHÔNG có goroutine do compiler tự tạo

- Tìm tên hàm chứa `Parallel|Worker|Goroutine|WaitGroup` trên toàn bộ pclntab: 24 kết quả, toàn bộ là `runtime.*` (GC worker/goroutine profile) và chính `sync.WaitGroup` — không một hàm nào thuộc `main`/`fcg_parser`.
- Quét xref call trực tiếp tới `runtime.newproc` (cả hai entry ở 0x445ca0 và stub 0x46d220) và `runtime.newproc1`: tổng 9 call-site, caller duy nhất là nội bộ runtime (`rt0_go` khởi tạo goroutine main, `gcenable`, `gcBgMarkStartWorkers`, `createfing`, `runtime.init.6`, `debugCallWrap`). **Zero call từ `main.*`, `fcg_parser/*`, ANTLR hay protobuf.** => mã compiler không hề `go ...` một goroutine nào; phần song song duy nhất là GC background workers của Go runtime.
- `sync.WaitGroup.Add/Wait`: chỉ caller là `encoding/json.typeEncoder` (+ closure của nó) — cơ chế cache encoder của stdlib, không liên quan compile song song.
- `runtime.makechan/chanrecv/chansend`: chỉ `runtime.gcenable`, `runtime.main`, `context.init`, `reflect.*`. Không channel nào trong mã compiler.
- Hệ quả trực tiếp: `GOMAXPROCS` chỉ ảnh hưởng số GC worker song song (mark/sweep), không tăng tốc phần compile chính; `GOMAXPROCS=1` về lý thuyết có thể làm GC chậm hơn nhưng giảm tranh chấp CPU — dấu hiệu phải phân định bằng số đo (§2).

### 3.2 Mutex / bottleneck

- Không call-site trực tiếp nào của `sync.Mutex.Lock` từ mã compiler; `sync.Mutex.Unlock` chỉ xuất hiện trong defer-closure của stdlib. `sync.RWMutex.Lock` chỉ có ở ANTLR `ParserATNSimulator`/`LexerATNSimulator` (cache DFA) và protobuf registry — chạy đơn luồng nên không tranh chấp. Kết luận: không có bottleneck khoá; nút thắt là CPU tuần tự thuần + cấp phát/GC.
- Dấu hiệu cấp phát nặng: `runtime.growslice` có 993 call-site thuộc mã compiler, riêng `main.GenPreCompileAssembly` 20 call-site / 37 gcWriteBarrier2 — lại là hàm dùng `mapiterinit/mapiternext` 3 lần (phù hợp phát hiện trước đây: cấp ID toàn cục bằng cách lặp map nên ID đổi mỗi generation). Đây là ứng viên chính giải thích vì sao `GOGC` có thể ảnh hưởng thời gian (nhiều rác ngắn hạn) — và vì sao `GOGC=off` nguy hiểm về bộ nhớ trên project lớn.
- `os.WriteFile` trong mã compiler gom ở 3 call-site trung tâm (`ExportMessage2File`, `ExportCodeFile`, `main.FCGCompiler`) nhưng được gọi theo vòng lặp từng file; không có disk cache theo file (đã biết trước) nên mỗi full compile ghi lại toàn bộ 290 artifact (~20 MB ở fixture này).

### 3.3 Các pha chính (theo call sequence trong asm)

```
main.main
 ├─ InitCompilerArgs      (flag.Parse; strings.genSplit tách ';' cho -i; os.Chdir)
 ├─ CheckOutputEnv        (os.Stat / MkdirAll thư mục output)
 ├─ LoadSymbolFile        (đọc EditorGenSymbol.json qua -s)
 ├─ Preprocessing
 │    ├─ PreprocessingBuiltinLib      (builtin .fcc)
 │    ├─ PreprocessingEditorGenFCC    (filepath.Walk editorGen; PushFile2Schedule; PreprocessingLoaderAdvance)
 │    ├─ PreprocessingSingleAssetsFolder (filepath.Walk từng Assets; PreprocessingLoaderAdvance)
 │    └─ _TopologicalSort → FCCCompiler từng .fcc (CompilerLoaderAdvance; CheckFCCTypeReference; GenPreCompileAssembly)
 ├─ PreCompiler           (_TopologicalSort; PrecompilerLoader; CompileFCGFileInfo2GraphData; ExportMessage2File; GenManifestFile)
 └─ Compiler              (_TopologicalSort; FCGCompiler từng .fcg; GenManifestFile; StringCollector.Export)
       FCGCompiler: CompilerLoaderAdvance → CompileFCGFileInfo2GraphData → ExportMessage2File (proto.marshalAppend + os.WriteFile) [+ json.MarshalIndent + os.WriteFile]
       CompilerLoaderAdvance: GetTokenStream → parser.NewFCGParser → ParseStartCtxByFilePath → antlr.ParseTreeWalker.Walk
```

- **Ba vòng parse lặp lại**: mỗi file `.fcg` được lex/parse qua ANTLR tối thiểu ở pha Preprocessing (`PreprocessingLoaderAdvance`), PreCompiler (`PrecompilerLoader`) và Compiler (`CompilerLoaderAdvance`) — và `_TopologicalSort` cũng chạy 3 lần (mỗi pha một lần). Đây là chi phí CPU tuần tự lớn nhất và không thể giảm bằng env; chỉ sửa được bằng cache/kiến trúc (ngoài phạm vi binary đóng gói này).
- Walk thư mục (`filepath.Walk` trong `PreprocessingSingleAssetsFolder.func1` và `PreprocessingEditorGenFCC.func1`) chạy tuần tự, callback đồng bộ.
- Hàm lớn nhất phía compiler (theo kích thước máy): `main.GenPreCompileAssembly` 7.424 byte, `fcg_parser/src.(*AssemblyData).LoadFCCSymbol` 9.984 byte, các `Parse*`/`Compile*2*` trong `fcg_parser/src` (top-level 2.834 hàm, phần lớn là visitor `Enter*/Exit*` của ANTLR listener `FCCompiler`/`FCPreprocessing`).

### 3.4 Flag ẩn đăng ký trong main.init

Chạy thử `-h` trên binary thật (exit 1, in usage rồi báo `The input path cannot be empty.`); `-ver` in `1.13.1`, exit 0. Các flag studio đang dùng: `-i -o -e -s -g -bnd -d`. Flag ẩn không được studio truyền:

| Flag | Ý nghĩa (usage) | Ghi chú |
|---|---|---|
| `-ver` | show version code | in `1.13.1` |
| `-agent string` | caller marker `<agent>[_<model>]`, implies `-elog` | `CompileEventInit` gọi `SanitizeAgentMarker` + `os.Getenv` |
| `-elog` | record compile events to a local jsonl file | `CompileEventInit/Flush`, `writeCompileEvent` |
| `-session string` | caller session id (aggregation key) | đi kèm `-elog` |
| `-c` | collect string | bật `StringCollector.Export` |
| `-k` | set bytes name same with fcg file | đổi tên artifact `.bytes` |
| `-m` | compile to metadata | chế độ metadata |
| `-beta` | compile in beta mode | — |

Không có flag ẩn nào liên quan tới song song hoá/cache/GC. (Go runtime vẫn tôn trọng env `GOMAXPROCS`/`GOGC`/`GOMEMLIMIT`/`GODEBUG` như mọi chương trình Go 1.21.)

## 4. Kết luận & đề xuất cho wrapper

**Định lượng: không có cấu hình môi trường nào cho lợi ích wall-time >10% nhất quán.** Hai ứng viên "nhanh" đều nằm trong nhiễu:

- `GOGC=200`: median −1,5% so với mặc định, đổi dấu giữa hai rep (−12% rồi +13%), peak working-set cao hơn ~22% (1.708,9 vs 1.397,5 MB). Không có lợi ích thực chứng nào; chỉ là đánh đổi bộ nhớ lấy nhiễu đo.
- `GOMAXPROCS=16`: median +3,3% (chậm hơn không ý nghĩa), peak bộ nhớ tương đương mặc định. Trên máy này mặc định đã là 28 logical processor; cố định 16 không mở thêm lợi ích nào vì phần song song duy nhất là GC workers (xem §3.1).

Ngược lại, hai cấu hình gây hại **rõ ràng và nhất quán cả 2 lượt**:

- `GOMAXPROCS=1`: **+57,3%** thời gian, peak WS +37% so với mặc định. Khớp phân tích tĩnh: compile đơn goroutine nên giảm P chỉ làm mất song song GC, buộc mutator tự gánh GC assist.
- `GOGC=off`: **+46,0%** thời gian dù tắt GC; peak working-set ~12,0 GB (×8,6) và peak commit/pagefile ~20,1 GB (×14,3) ở cả hai lượt (20.103,1 và 20.104,1 MB — gần như trùng nhau vì tổng dung lượng cấp phát của một lượt biên dịch là xác định).

Về bộ nhớ khi `GOGC=off`: heap không bao giờ thu hồi nên nó phình theo **tổng allocation của cả lượt compile (~20 GB commit trên fixture 280 `.fcg` này)**, không theo heap sống (~1,4 GB). Hệ quả đã đo: không nhanh hơn mà chậm đi vì heap mở rộng liên tục + áp lực working-set/pagefile. Trên máy 32 GB vẫn chịu được, nhưng trên máy yếu hơn hoặc project lớn hơn (allocation tỉ lệ với số file) đây là đường tới swap/OOM — với **zero** lợi ích tốc độ để đánh đổi.

**Khuyến nghị cụ thể cho wrapper:**

1. **Không đặt env mặc định nào cho tiến trình con.** Giữ `GOMAXPROCS`/`GOGC` mặc định của Go runtime (NumCPU / 100) và chỉ truyền thừa nếu người dùng đã đặt trong môi trường cha. Đây là cấu hình nhanh nhất đã đo trong giới hạn phân định được của mẫu.
2. **Tuyệt đối không dùng `GOGC=off`** — kể cả ở chế độ tuỳ chọn phải gắn cảnh báo bộ nhớ. Số đo: chậm +46%, commit đỉnh ~20 GB trên fixture vừa. Không có kịch bản nào mà nó thắng.
3. **Không đặt `GOMAXPROCS=1`** (chậm +57%) và không cố định `GOMAXPROCS=16` (không lợi ích; còn hại trên máy có ít core hơn nếu wrapper chạy song song tiến trình khác).
4. `GOGC=200` chỉ nên tồn tại như **thí nghiệm opt-in**, không phải mặc định: −1,5% median nằm trong nhiễu (spread mặc định 27%), đánh đổi peak WS +22%. Muốn khẳng định lợi ích phải đo thêm ≥3 rep xen kẽ (ABAB) trên cấu hình máy đích.
5. Đòn bẩy tốc độ thật không nằm ở env: (a) phía wrapper — cache đầu ra/hit khi input không đổi để tránh full compile; (b) phía upstream nếu có thể — hợp nhất 3 pha parse (Preprocessing/PreCompiler/Compiler hiện lex/parse lại toàn bộ file bằng ANTLR và topological-sort 3 lần) và song song hoá theo graph. Env chỉ chỉnh được GC, mà GC không phải nút cổ chai chính của compiler đơn luồng này ở mức 1,4 GB heap sống.

## 5. Giới hạn

- Chỉ 2 lượt/cấu hình trên 1 fixture (280 `.fcg`), 1 máy; median = trung bình 2 giá trị nên nhạy với nhiễu (Defender quét file mới, page cache, clock, hiệu ứng máy lạnh ở lượt đầu chuỗi). Mặc định dao động 31,1–40,8 s (spread 27%) nên mọi chênh lệch <~10% đều không kết luận được; riêng hai cấu hình `GOMAXPROCS=1` (+57%) và `GOGC=off` (+46%) vượt xa nhiễu này ở cả hai rep.
- Peak working-set lấy mẫu 50 ms có thể sót đỉnh ngắn hạn; con số mang tính tương đối giữa các cấu hình.
- Thời gian stage (copy fixture) không tính vào wall compile; trong sử dụng thật chi phí này tương đương bước editor chuẩn bị project.

## Phụ lục: công cụ & file

- `functions.txt` + `strings_all.txt` + `asm_*.txt` tại `D:\Craftland Projects\_patch-sources\archive\legacy-temp\subagents2\fccompile-rea\`; xref tự quét trên `.text` (VA 0x401000, raw 0x600) của binary khớp SHA ở đầu báo cáo.
- Script bench/xref đặt trong Temp (`craftland-perf/compiler-deep-dive`) và tự xoá sau khi chốt số; fixture gốc `projUi` không bị chạm (chỉ đọc).
