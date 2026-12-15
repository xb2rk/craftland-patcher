# CC12.1–6 · Có nên viết lại compiler FCG?

**Quyết định ngày 15/12/2026** — Đầu tư thử nghiệm frontend đọc và phân loại thay đổi ngoại tuyến. Tiếp tục gọi compiler gốc từ source cho full compile và Publish. Chưa duyệt thay backend hoặc dùng compiler tự viết để phát hành. Không có đường nạp AST/IR đã được kiểm chứng trên EXE 1.13.1. Nên hỏi chủ compiler về source, API và build có profiling trước khi đầu tư vào emitter riêng.

**Bằng chứng mạnh nhất** — Cả hai project trả exit 0 khi dùng output metadata làm input. Mỗi lần chỉ có manifest 125 byte và 0 graph. Chỉ kiểm tra exit code sẽ chấp nhận nhầm cả hai.

| Phần                                                       | Câu hỏi                          | Kết quả                                                                                                                             |
| ---------------------------------------------------------- | -------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| CC12.1                                                     | Có parse lại toàn bộ ở mỗi pass? | Ba loader đi qua cache token và tree theo đường dẫn. Có nhiều lần duyệt tree. Chưa đo tỷ lệ hit trong Go.                           |
| [CC12.2](MEASUREMENTS.md#cc122--thời-gian-gc-và-scheduler) | CPU ở đâu?                       | Gần 65% mẫu EXE thuộc Go runtime, khoảng 28–29% ở thư viện ANTLR. Chưa có stack allocation.                                         |
| [CC12.3](MEASUREMENTS.md#cc123--grammar-và-decision)       | Grammar nào cần đo trước?        | 552 FCG qua parser VS Code. Ưu tiên expression, type_, statementList.                                                               |
| CC12.4                                                     | Có thể cấp ID song song?         | Nhiều đường ghi chung counter. Phải bảo toàn thứ tự và quan hệ owner.                                                               |
| CC12.5                                                     | Có thể tái dùng backend?         | Dùng nguyên compiler như tiến trình được. Giao diện truyền tree từ ngoài chưa được tìm thấy.                                        |
| [CC12.6](PLAN.md)                                          | Làm sao chứng minh đúng?         | Đối chiếu full–full, mutation, HIT, kiểm tra riêng graph-only và EditorGen thiếu. Còn điều kiện nghiệm thu trước khi viết compiler. |

Bản đọc nhanh gồm trang này, [số đo và cách tái lập](MEASUREMENTS.md), [replay và kế hoạch triển khai](PLAN.md). Xem thêm [kiến trúc generation](../RC4-GENERIC-COMPILER-DESIGN.md) và [kế hoạch refactor](../CODEBASE-REFACTOR-PLAN.md). Đây là nghiên cứu trên binary nhà cung cấp và mã wrapper có sẵn. Chưa có compiler mới, patch binary, thay đổi cache hoặc cài đặt Studio trong CC12.

## CC12.1 · Đường đi của một full compile

REA MCP đã mở được PE amd64 qua Ghidra 12.2 sau khi reload. Chỉ tăng timeout khởi động trong phiên, sau đó đóng target và khôi phục mặc định. Đối chiếu pseudocode với call trực tiếp từ objdump, bảng địa chỉ Go và kết quả chạy. VA trong trang này chỉ áp dụng cho SHA ở [bảng đầu vào](MEASUREMENTS.md#nhận-diện-đầu-vào).

```mermaid
flowchart TD
  CLI["main.main · argv, output, symbol"] --> PP["Preprocessing"]
  PP --> LIB["Builtin FCC, EditorGen, Assets"]
  LIB --> S["CompileSchedule và topo sort"]
  S --> FCC["FCCCompiler và precompile assembly khi có FCC"]
  S --> PRE["PreCompiler cho graph"]
  FCC --> PRE
  PRE --> M{"-m?"}
  M -->|Có| META["Metadata và manifest"]
  M -->|Không| GEN["Compiler rồi FCGCompiler"]
  GEN --> OUT["Graph protobuf, manifest, string nếu bật"]
  LIB -.-> L["Loader theo pass"]
  PRE -.-> L
  GEN -.-> L
  FCC -.-> L
  L --> T["GetTokenStream"]
  T --> TREE["ParseStartCtxByFilePath"]
  TREE --> WALK["ParseTreeWalker.Walk với listener của pass"]
```

Đây là quan hệ công việc giản lược. Từng loại file đi qua nhánh riêng. Không suy mỗi node đều chạy một lần cho mỗi file.

| VA                           | Quan sát có thể kiểm tra lại                                                                                                                                                          | Hệ quả                                                                                 |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| 0x894820                     | main gọi InitCompilerArgs tại 0x8948c0, CheckOutputEnv, LoadSymbolFile tại 0x894b60, Preprocessing tại 0x894c2e, PreCompiler tại 0x894c33, có điều kiện mới gọi Compiler tại 0x894c42 | Đo riêng init và precompile trước khi quy toàn bộ thời gian cho codegen                |
| 0x8958e0                     | Preprocessing gọi PreprocessingBuiltinLib, PreprocessingEditorGenFCC, PreprocessingSingleAssetsFolder và _TopologicalSort, có đường gọi FCCCompiler                                   | Danh sách source dự án không đủ để tái tạo môi trường                                  |
| 0x838100, 0x894dc0, 0x895340 | Builtin FCC được đưa vào schedule. EditorGen và Assets có filepath.Walk và các loader tiền xử lý                                                                                      | Đường dẫn, import, thứ tự và thư viện chuẩn là một phần của fixture                    |
| 0x83a420, 0x83ac40           | PushFile2Schedule ghi map, _TopologicalSort được gọi từ nhiều phase                                                                                                                   | Không coi topo order bất kỳ là tương đương khi ID được cấp theo lần duyệt              |
| 0x8984a0, 0x8967a0           | FCCCompiler qua CompilerLoaderAdvance và CheckFCCTypeReference rồi có đường tạo UGCPreCompileAssembly                                                                                 | Phải test assembly, type table và graph cùng generation                                |
| 0x896100                     | PreCompiler duyệt schedule, gọi PrecompilerLoader. Nhánh metadata có CompileFCGFileInfo2GraphData, ExportMessage2File và manifest                                                     | -m vẫn trả chi phí đọc source và xây dựng khai báo                                     |
| 0x898b20, 0x8986c0           | Compiler gọi FCGCompiler, GenManifestFile và có nhánh StringCollector.Export. FCGCompiler qua loader rồi chuyển graph và xuất file                                                    | -c là collect string theo help, không đồng nghĩa với mọi thao tác Publish trong Studio |
| 0x841660, 0x873900, 0x875a20 | Graph conversion ghi EventType. ExportMessage2File có hai đường gọi marshalAppend liên quan payload và UGCVersionControlData, sau đó WriteFile. Manifest dùng JSON MarshalIndent      | Đọc đúng lớp bọc, không so graph dưới dạng chuỗi                                       |

### Tree được dùng lại ở đâu?

| Loader                     | Địa chỉ  | Call tới Walk |
| -------------------------- | -------- | ------------- |
| PreprocessingLoaderAdvance | 0x838540 | 0x838734      |
| PrecompilerLoader          | 0x838ba0 | 0x838d6a      |
| CompilerLoaderAdvance      | 0x838780 | 0x838b40      |

Cả ba có call tới GetTokenStream, NewFCGParser và ParseStartCtxByFilePath. GetTokenStream (0x838260) tra map chuỗi → CommonTokenStream ở 0xf2db20, lookup 0x838299 và insert 0x8384e0. ParseStartCtxByFilePath (0x838da0) tra map chuỗi → antlr.Tree ở 0xf2db28, lookup 0x838dd8 và insert 0x838ef0. Trên đường miss có SourceFile, GraphFile hoặc HeaderFile. Phải phân biệt tạo parser instance, chạy prediction và duyệt lại tree qua listener.

Không thấy cơ chế giữ hai map này qua lần thoát process trong các đường đã đọc. Chưa biết hiệu quả với alias đường dẫn, file lỗi, thứ tự callback hay thay đổi nội dung ở cùng đường dẫn. Không đưa object tree Go vào cache wrapper chỉ dựa vào filename. Nếu có source, đếm token hit/miss, tree hit/miss, số Walk, callback và byte theo từng pass, từng loại file.

### Từ prediction tới allocation

NewFCGParser 0x657d00 có sync.Once. AdaptivePredict 0x62ad80 có nhánh khởi tạo DFA, khóa và execATN. Sempred 0x6be5e0 điều phối AliasStmt, StatementList, Expression và Eos. Giữ nguyên precedence, predicate và quy tắc kết thúc câu lệnh khi thiết kế thử nghiệm.

Một đường có thể cấp phát là closureWork 0x631780 → getEpsilonTarget 0x6325c0 → NewBaseATNConfig4 0x610780 → NewBaseATNConfig 0x610a80 → runtime.newobject. Ghidra lô B lần lượt thấy các lời gọi ở dòng 104, 52 hoặc 141, 30 và 60 của từng hàm. Cả closureWork và mallocgc đều có mẫu IP trên hai project. Chưa có stack động chứng minh bao nhiêu byte cấp phát đi đúng đường này. Không bỏ LL fallback hoặc thay predicate chỉ vì decision có nhiều bước.

## CC12.4 · Cấp ID và state dùng chung

LoadSymbolFile 0x837460 đọc UIDSeed, chuyển thành số rồi so với giá trị tối thiểu tại 0xf054c0. Nó ghi counter ở 0xf054c8 và sao sang 0xf054d0. Phân biệt seed thô, seed hiệu lực và counter đã tăng. Replay đọc seed 100010 trên P và 100329 trên D. Không áp một mốc 100000 cố định cho toàn bộ không gian ID.

| Điểm cấp phát                                                           | Dấu hiệu                                                                                |
| ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| FCBaseCompiler.GenCustomUID 0x85cae0                                    | Tăng rồi trả counter                                                                    |
| FCCompiler.GenCustomUID 0x881b80 và FCPrecompiler.GenCustomUID 0x890040 | Cùng địa chỉ counter                                                                    |
| EnterDefineEnumHeader 0x862ac0, EnterComponentDecl 0x864ca0             | Có nhánh tăng trực tiếp, store ở 0x862f82 và 0x864ee7                                   |
| EnterFieldDecl 0x865980, EnterEventHeaderDecl 0x866ea0                  | Store ở 0x8666e8 và 0x8670a8. EnterFieldDecl còn thao tác ComponentPartialPropertiesMap |
| AliasCompilerHelper.GetAlias và _MergeAlias                             | Có ghi tới cùng địa chỉ, ví dụ 0x81a079 và 0x81a2fc                                     |

Quét các dòng disassembly tham chiếu trực tiếp 0xf054c8 thấy 45 dòng, trong đó 23 lệnh mov ghi QWORD theo mẫu đã lọc. Không biến số store thành số ID sinh ra. Một lần compile có thể thực thi một site nhiều lần hoặc bỏ qua. Phép quét chưa bao quát con trỏ gián tiếp.

**Ranh giới an toàn đề xuất.** Worker chỉ tạo dữ liệu parse thuộc riêng file. Coordinator sở hữu schedule, import resolution, alias, declaration, layout và nhật ký cấp ID. Mỗi sự kiện ghi pass, thứ tự callback, tên đầy đủ, không gian, owner, overload, vị trí gốc, ID số, trạng thái trước/sau và tham chiếu. Giữ thứ tự quan sát của compiler gốc đến khi chứng minh quy tắc tương đương. Atomic increment chỉ giải quyết tranh chấp ghi, không đảm bảo cùng symbol nhận cùng số. Không sao chép offset vào logic production.

Phải đối chiếu đồng thời graph, assembly, ScriptManifest, EditorGen và registry. Kiểm tra ID nội bộ theo tên đầy đủ và owner, ID giao tiếp bên ngoài theo cả giá trị số và bên tiêu thụ. Giữ nguyên giá trị động không phân giải được. Không suy literal dựa vào độ lớn hoặc tên API. Nếu mất chứng cứ, từ chối kết quả thử.

## CC12.5 · Có thể gọi backend gốc riêng không?

1. PE không có export directory, import tĩnh thấy kernel32.dll. CLI -h có -i, -e, -s, -o, -g, -d, -c, -m và các cờ phụ. Không thấy cờ nhận token, tree, AST hoặc IR. Không kết luận mọi giao diện riêng tư đều không tồn tại.
2. main.init.0 đăng ký địa chỉ 0xf82bce tại 0x894082, tên một byte m ở 0xa6e1a0, mô tả 19 byte tại 0x9e0e8e, gọi FlagSet.Var ở 0x8940a2. main.PreCompiler kiểm tra byte này. main.main chỉ gọi main.Compiler khi nó bằng 0. Vì vậy metadata là một lối ra sớm.
3. Thử riêng với -m -g -elog, đầu vào như [benchmark](MEASUREMENTS.md), bỏ -d. Sau đó chạy lại -g -d, đổi duy nhất nguồn -i sang thư mục metadata, output khác trống. Vẫn giữ thư viện và EditorGen. Đếm graph từ GraphID2Path để phát hiện thành công giả.

| Project và mode      | Wall ms | File | Byte output | Graph | Cạnh prop | EventItems |
| -------------------- | ------: | ---: | ----------: | ----: | --------: | ---------: |
| P debug 1            |   42382 |  317 |    22261898 |   307 |        65 |        388 |
| P metadata           |   34681 |  317 |     1871609 |   307 |         0 |          0 |
| P metadata làm input |     412 |    1 |         125 |     0 |         0 |          0 |
| D debug 1            |   43528 |  246 |    20875425 |   245 |        67 |        285 |
| D metadata           |   40284 |  246 |     1412636 |   245 |         0 |          0 |
| D metadata làm input |     429 |    1 |         125 |     0 |         0 |          0 |

Tất cả exit 0. Hai output metadata có đủ số graph nhưng thiếu cạnh cần thiết trong manifest. Hai phép đưa lại vào -i chỉ tạo ScriptManifest.json. Đây là kết quả âm với giao diện đã thử, không chứng minh graph không có dữ liệu nào. Các lượt khác tải máy, cờ và profiler nên không trừ wall để suy thời gian backend. Log -elog có thời lượng tổng, flags, file count và lỗi, chưa cho phân rã theo pass.

**Kết luận khả thi.** Có thể dùng EXE gốc làm oracle hoặc biên dịch nguyên source cho wrapper. Frontend độc lập có ích cho chẩn đoán, lập kế hoạch và chọn tập thay đổi. Truyền AST từ ngoài vào listener Go đòi hỏi một hợp đồng mới về kiểu context, token channel/index, span, error recovery, callback, bộ nhớ, phiên bản và vòng đời. Nếu phải in AST trở lại FCG thì compiler vẫn parse. Không coi gọi trực tiếp VA hay nạp object Go từ process khác là phương án bảo trì.

## Hồ sơ bằng chứng

Ba lô REA batch_decompile dùng provider Ghidra 12.2. 43 kết quả thành công, 42 địa chỉ riêng vì 0x838100 được đọc hai lần. Một số hàm có cảnh báo loại basic block và chữ ký Go phục hồi chưa đầy đủ. Tên biến tổng hợp và địa chỉ chỉ là bằng chứng cho đúng binary. Không đưa pseudocode, binary, API key, dữ liệu dự án hoặc log định danh vào Git.

| Lô  | Số hàm | Evidence ID                                                           |
| --- | -----: | --------------------------------------------------------------------- |
| A   |     19 | `ev_0aff3323cf3d02af9dfa646357e3ec1da815b7478656fa5dc33bf4fdc466ff18` |
| B   |     14 | `ev_feb140640a810b21d90bcf69a362098e9d1acf52f56e4ba0fd2242d6d97302c5` |
| C   |     10 | `ev_34de7bac1ebfe056a6115f69d44285088af8ee6085e7c396a7876bfd3d3417bf` |

Bundle riêng trên máy phân tích, SHA-256 `805e76b111d3cb3801c7c1f534d914ffc895b02a83a7f7d43f7c3a42bcee576e`. Tái lập bằng cách mở PE có hash trùng, decompile các VA trong bảng, đối chiếu register và lời gọi trực tiếp với objdump. Không lấy offset làm API cho phiên bản tương lai.
