# CC12 cold · Còn đường tối ưu nào ngoài viết lại frontend/backend?

Ngày 16/12/2026. Bằng chứng: REA/Ghidra trên `fccompile_external.real.exe`
1.13.1 (SHA `a5d003dd…c970`, đã export evidence ra ngoài Git) + số đo
MEASUREMENTS.md trước đó. Mục tiêu: trả lời thẳng câu hỏi "ngoài viết lại
frontend hoặc backend ra còn cách nào tăng tốc cold thật không".

## Cấu trúc một lần cold (REA xác nhận lại)

`main.main` (0x894820, main.go:82) tuần tự gọi:

1. `InitCompilerArgs` → đọc argv/boundary.
2. `LoadSymbolFile` (fcg_parser/src) → nạp EditorGenSymbol, khóa seed/ID.
3. `Preprocessing` (0x8958e0, main.go:212): builtin FCC + EditorGen +
   Assets folder, dựng schedule + topo sort (kèm cache
   `topologicalSortCache`).
4. `PreCompiler` (0x896100, main.go:249): duyệt schedule, gọi
   `PrecompilerLoader` / `CompileFCGFileInfo2GraphData` cho từng file;
   nhánh `-m` xuất metadata + manifest tại đây.
5. `Compiler` (0x898b20, main.go:472) — **chỉ chạy khi cờ metadata tắt**:
   gọi `FCGCompiler` cho từng file + `GenManifestFile`.

Loader của ba pass dùng chung token/tree cache trong process (CC12.1):
parse một lần, nhiều lượt Walk. Không có cờ parallel/incremental nào ở
CLI (CC12.5 đã kiểm -h).

## Đáp án ngắn

**Cold thật không có đường tắt nào ngoài sửa chính compiler bên trong
process** — tức hoặc frontend song song trong cùng binary, hoặc backend
được tách/hợp đồng hoá. Mọi tối ưu phía wrapper (hash, staging, spawn
song song nhiều process, cache HIT) đều không chạm vào thời gian chạy
bên trong EXE cho một lần cold hoàn toàn mới. Cụ thể:

| Khe tối ưu | Có chạm được cold không | Bằng chứng / giới hạn |
| --- | --- | --- |
| Wrapper: tránh spawn trùng, HIT chính xác, incremental | Không giảm cold; giảm số lần cold | Cold theo định nghĩa là chưa có baseline dùng được. Đây là đường đã chốt ở RC4/CC12.8 oracle |
| GOMAXPROCS / GOGC / affinity cho tiến trình con | Không (đã đo: mọi biến thiên đều chậm hơn mặc định trên máy này) | APP-ASAR-REFACTOR-PLAN ghi nhận: mặc định 29.6s vs GOGC=off 58s, GOGC=400 36.4s, GOMAXPROCS=4 38.7s |
| `-m` metadata rồi dùng lại | Không (âm tính) | CC12.5: metadata làm input chỉ ra 125 byte manifest, 0 graph |
| Chia cold thành nhiều EXE rồi ghép | Chưa có generation chung để neo | Mỗi process có registry/counter riêng (CC12.4); cần coordinator sở hữu ID — tức đã là viết lại một phần backend |
| Frontend song song (parser riêng + adapter vào listener) | Có, nếu có hợp đồng AST→context | CC12.5: không có export/flag nhận AST; cần source/API của chủ compiler. Đây chính là "viết lại frontend" |
| Backend riêng/emitter riêng | Có về lý thuyết, rủi ro cao nhất | `FCPrecompiler` ~518 hàm Visit; phải tái tạo semantic engine + ID + envelope. Chưa duyệt |
| Xin source/build profiling từ chủ compiler | Đường duy nhất để tối ưu đúng điểm nóng | MEASUREMENTS: ~65% mẫu IP ở Go runtime, ~28% ở ANTLR, closureWork/mallocgc cao; nhưng không có stack allocation nên chưa quy được byte nào cho pass nào |

## Vậy REA còn giúp gì được cho cold?

- Chứng minh cấu trúc phase như trên (đã xong, evidence local).
- Trích quy tắc schedule/cấp ID chính xác nếu sau này tự viết
  coordinator song song (CC12.4 đã liệt kê các điểm ghi counter).
- **Không** cho được: thời gian từng pass trong một lần chạy thật,
  hit-rate của cache token/tree, phân rã allocation theo pass. Ba thứ
  này cần build có instrumentation của chủ compiler hoặc profiler ngoài
  (giống đợt MSYS gprof ở MEASUREMENTS).

## Kết luận đầu tư

1. Cold: muốn nhanh hơn một cách có kiểm chứng thì phải có source/API +
   profiling build từ chủ compiler (đo pass/allocation trước khi sửa).
   Không có nó, mọi tuyên bố tăng tốc cold đều là suy đoán từ mẫu IP.
2. Không có cold mới (edit thường ngày): đường thắng là CC12.8,
   giờ đã có oracle đối chiếu bằng compiler gốc (coverage đạt,
   CC128.md) — giảm số lần phải cold, không phải làm cold nhanh hơn.
3. Đừng đầu tư vào: env Go tuning, metadata reuse, multi-process ghép
   output khi chưa có coordinator ID.
