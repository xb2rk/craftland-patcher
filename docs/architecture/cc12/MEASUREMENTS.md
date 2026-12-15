# CC12.2–3 · Bằng chứng đo và cách tái lập

Ngày 15/12/2026, Windows x64. Dữ liệu đo độc lập với lượt RC.5 trong Studio. P là PlantsVsZombiesFCC gốc, không dùng ui-sync-qa. D là DigAPet. Tất cả số liệu dưới đây lấy từ tiến trình mới. Không chỉnh source của hai project, không deploy.

## Nhận diện đầu vào

| Mục                        |         P |         D |
| -------------------------- | --------: | --------: |
| FCG                        |       307 |       245 |
| Byte FCG                   | 4.683.899 | 3.575.062 |
| FCC dưới Assets            |         9 |         0 |
| UIDSeed đọc bởi replay     |    100010 |    100329 |
| Graph trong ScriptManifest |       307 |       245 |
| Cạnh PartialPropItems      |        65 |        67 |
| Tham chiếu EventItems      |       388 |       285 |

| Artifact                                        | SHA-256                                                            |
| ----------------------------------------------- | ------------------------------------------------------------------ |
| fccompile_external.real.exe 1.13.1, Go 1.21.13  | `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970` |
| Profile replay                                  | `4984ff33af622f67260cf5c2d0f613d4df93a66e2592c9fb4d117f53308071da` |
| Registry                                        | `a7d8306d182301d555e11a2c23f717d668b6c88f647700ec7c5fcad51e314ffc` |
| P source                                        | `08b68c5928188ca7901e4bba4bb108a0d5d5f7b715e86e46528d2ff9886c9a3b` |
| D source                                        | `73248c826602930e3bc64daddad061a58a9e86406b5bc0e807546dd2a118ae54` |
| P EditorGenSymbol.json                          | `a2d97838179b79b1d19c8e8d9801e7f23fec65fa29c22401b62c1b3599e8d377` |
| D EditorGenSymbol.json                          | `53e4c287301c6e29088b17adc03a74a61471b4e19897bd41f13fd7a6a6b45f98` |
| VS Code extension 1.11.1, dist/server_syntax.js | `637270189c05ed16229b41884440d64d8890917be9d94faf54d224bbeb1579f8` |

Digest source chỉ bao gồm 316 và 245 file ngôn ngữ dưới Assets. Sắp xếp đường dẫn tương đối kiểu Windows theo thứ tự chuỗi JavaScript mặc định. Với mỗi file, đưa đường dẫn UTF-8 đã đổi dấu phân cách thành `/`, một byte NUL và 32 byte SHA-256 của nội dung vào SHA-256 chung. Digest này không bao quát .meta, Libraries hoặc toolchain. Dùng profile, registry và digest EditorGen riêng.

## CC12.2 · Thời gian, GC và scheduler

Sao chép Assets với các đuôi .fcg, .fcc, .fcgt, .meta, giữ đường dẫn, cộng Libraries, Temp/UGCLanguage/editorGen và fcconfig.json. Luôn dùng thư mục đích mới. Gọi EXE thật ngay tại vị trí có thư viện chuẩn, cwd là bản sao. Chỉ đặt `GODEBUG=gctrace=1,schedtrace=1000` trong tiến trình đo. Ghi stdout và stderr riêng. Thay OUT theo từng lượt. Đổi -d thành -c cho lượt kiểm tra collect string.

```text
fccompile_external.real.exe -i Assets -o Temp/UGCLanguage/OUT -e Temp/UGCLanguage/editorGen -s Temp/UGCLanguage/editorGen/EditorGenSymbol.json -g -bnd -----------boundary----------- -d
```

| Lượt theo thứ tự | Wall ms | File |  GC | Cấp phát xấp xỉ MiB | Live cuối MiB | STW ms | Mẫu 1 P hoạt động |
| ---------------- | ------: | ---: | --: | ------------------: | ------------: | -----: | ----------------: |
| Pd1              |   42382 |  317 |  99 |               20578 |           641 |   8,15 |             39/41 |
| Dd1              |   43528 |  246 | 109 |               23612 |           755 |   6,51 |             40/43 |
| Dc1              |   45308 |  247 | 108 |               23721 |           770 |   4,97 |             43/44 |
| Pc2              |   45989 |  318 |  99 |               20674 |           651 |   9,00 |             40/45 |
| Dd2              |   42310 |  246 | 107 |               23220 |           709 |  13,85 |             38/41 |
| Pd2              |   36969 |  317 | 100 |               21003 |           688 |   5,63 |             32/36 |

Cả sáu lượt exit 0. Pc1 bị ngắt do reload, không dùng lại thư mục đó. -c là một phần đường Publish, không kiểm tra đóng gói assets hay game. Thời gian bao gồm khởi chạy và chuyển hướng output. Không có wrapper, HIT, snapshot hay ép affinity. Cache đĩa hệ điều hành không được xóa. Ghidra, verify và parser JS có lúc chạy cùng máy. Không dùng các cặp này để suy tác động causal, p95 hoặc tốc độ tối đa.

Với dòng heap A→B→C, cộng B trừ C của chu kỳ trước, bắt đầu từ 0. MiB bị làm tròn và không thấy phần cấp phát sau GC cuối. Live khác peak RSS. Cộng thành phần clock thứ nhất và thứ ba cho STW. Thành phần giữa có công việc đồng thời, không cộng nó vào pause. Các mẫu scheduler sau mốc 0 đếm GOMAXPROCS trừ idleprocs bằng 1, GOMAXPROCS là 28. Đây là ảnh tức thời, không đo được phần tuần tự chính xác và không cho phép suy tốc độ từ số lõi.

### Mẫu instruction pointer trên EXE gốc

Hai compile -d riêng, không gctrace. Gắn MSYS profiler vào đúng PID con sau khoảng 480 ms, yêu cầu 200 Hz. Chỉ tính histogram EXE, bỏ DLL và thời gian luồng chờ trong ntdll. Đọc header 40 byte của hai file gmon này, mỗi bucket uint16 tương ứng 4 byte mã. Quy về đầu .text tại VA 0x401000, tra khoảng hàm đã nhận diện theo bảng Go và kiểm tra một số địa chỉ bằng Ghidra cùng objdump. Tổng khớp số mẫu profiler báo. Bucket lớn nhất P 143, D 210.

| Mục                                         |     P |     D |
| ------------------------------------------- | ----: | ----: |
| Wall có profiler, ms                        | 33216 | 36685 |
| CPU process, s                              | 65,17 | 76,19 |
| Mẫu IP EXE                                  |  2750 |  3230 |
| runtime.*                                   |  1785 |  2120 |
| ANTLR runtime                               |   774 |   929 |
| fcg_parser/src/parser.*                     |    59 |    60 |
| fcg_parser/src khác và main.*               |    29 |    35 |
| Còn lại                                     |   103 |    86 |
| Trong runtime, scanobject                   |   253 |   346 |
| Trong runtime, mallocgc                     |   250 |   290 |
| Trong runtime, findObject                   |   178 |   237 |
| Trong runtime, greyobject                   |   177 |   225 |
| Trong ANTLR, ParserATNSimulator.closureWork |   124 |   172 |

Năm dòng cuối là tập con. CPU process cộng nhiều luồng. Tỷ trọng runtime xấp xỉ 65% trên cả hai. mallocgc bao gồm đường cấp phát thường. Không thể quy toàn bộ runtime cho GC hay parser. Mẫu IP phẳng không cho stack cha, byte theo hàm, vị trí allocation hoặc thời gian từng phase. Tuy vậy, STW chỉ vài ms và số mẫu trong scanobject, mallocgc, closureWork cao là lý do kiểm tra lượng đối tượng tạm trước khi đổi GC hoặc tăng worker. Chưa đo được profile heap có stack trên binary này. Đề nghị build có instrumentation ở [kế hoạch](PLAN.md).

## CC12.3 · Grammar và decision

Phân tích riêng bằng lexer 9938, parser 2737 và runtime 352 của extension. Mỗi project dùng một process Node, duyệt file .fcg theo thứ tự tên tăng dần. Tạo CharStreams.fromString, lexer, CommonTokenStream và parser riêng cho từng file. Chờ setProfile(true), chạy graphFile, kiểm tra lỗi lexer, parser và EOF. Thu DecisionInfo của simulator. Không khởi động extension, không dùng parser JS để ghi output game.

| Corpus | Token stream size cộng dồn | Lỗi hoặc chưa EOF | Decision có gọi | Tổng chuyển ATN |
| ------ | -------------------------: | ----------------: | --------------: | --------------: |
| P      |                    1099636 |             0/307 |              32 |          138111 |
| D      |                    1044347 |             0/245 |              30 |          164425 |

| Project | Decision và rule |    Gọi |    ATN |    DFA | LL fallback | Ambiguity ghi nhận | Max lookahead |
| ------- | ---------------- | -----: | -----: | -----: | ----------: | -----------------: | ------------: |
| P       | 94 expression    | 178193 |  95626 | 279625 |       19402 |               3592 |           310 |
| D       | 94 expression    | 185781 | 120697 | 300655 |       20576 |               3808 |           193 |
| P       | 112 type_        |  39478 |  17161 |  70172 |        6826 |               1162 |            29 |
| D       | 112 type_        |  34567 |  15544 |  62430 |        5656 |               1332 |            95 |
| P       | 58 statementList |  43925 |   9164 |  43911 |        9150 |               9161 |             1 |
| D       | 58 statementList |  43045 |   7529 |  43030 |        7514 |               7526 |             1 |

ATN và DFA cộng SLL với LL. Max lấy lớn hơn giữa hai mode. Decision 94 chiếm 69,2% và 73,4% số bước ATN. 112 đứng thứ hai. 58 fallback nhiều nhưng lookahead tối đa chỉ một. Thứ tự ưu tiên đo nên là 94, 112, 58. LL fallback của parser hoàn toàn khác fallback full của wrapper.

Các file có tổng bước ATN cao nhất phù hợp làm fixture thử nghiệm. P có BigDecimal (4107), Client_BigDecimal (4027), JsonUtil (2568). D có PetsManager (8558), HudPointShop (7382), HudInventory (4206). Thứ tự file ảnh hưởng DFA dùng chung. Đây chưa phải bảng xếp hạng wall time Go. Không đề xuất sửa FCG của người dùng theo các số này.

Đối chiếu static với Go ANTLR cd8f367ca010 ở các call site StatementList 0x68f2b7, expression 0x6a3911 và 0x6a396c, Type_ 0x6b6c87. Cả bốn gọi AdaptivePredict 0x62ad80. Parser JS có 124 rule. Tên và site tương ứng là cơ sở chọn probe. Chưa chứng minh serialized ATN, precedence, sempred, phục hồi lỗi và diagnostics giống hệt. Các số trên không bao gồm FCC hoặc grammar cho header. Không dùng số lần chuyển ATN như phần trăm CPU của Go.
