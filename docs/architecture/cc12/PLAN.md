# CC12.6 · Hợp đồng tương thích, xử lý và kế hoạch

Đọc [kết quả REA](README.md) và [bảng đo](MEASUREMENTS.md) trước khi chọn phương án. Mục tiêu là giảm thời gian từ lúc Run tới lúc dùng được kết quả, giữ đúng ID và Publish. Đo cold thật, sửa code, HIT và khởi tạo assets thành bốn nhóm độc lập. Chỉ nhóm đầu đánh giá khả năng tăng tốc compiler từ số 0.

## 1. Kết quả kiểm tra đã chạy

Trên nhánh rebuild-go-tooling, nền 533f02c với thay đổi CC11 đã ghi trong 7eedebe. Dùng TestReplayCorpus của wrapper, lọc full-full và negative. Test cấp project vẫn store rồi thử serve HIT. Các lượt chạy trong thư mục tạm. Không lấy cache Studio làm output.

| Input                            | Full–full              | Lỗi cố ý            | Store → HIT                       | Phán quyết                             |
| -------------------------------- | ---------------------- | ------------------- | --------------------------------- | -------------------------------------- |
| P, EditorGen đang có khi chép    | 307 graph, 0 hàng lệch | Phát hiện cả 6 nhóm | Bị chặn, hit:symbol-bad-snapshot  | Lượt test tổng FAIL, giữ làm ca âm     |
| P, EditorGen đầy đủ cùng project | 307 graph, 0 hàng lệch | Phát hiện cả 6 nhóm | PASS, 632 input, key 63f80fa22cf0 | Chấp nhận cho baseline Preview         |
| D, EditorGen khi chép            | 245 graph, 0 hàng lệch | Phát hiện cả 6 nhóm | PASS, 523 input, key 31f30b12c8e3 | Chấp nhận HIT, giữ giới hạn graph-only |

Sáu nhóm là event, owner, prop, rtype, sigtype và type. Log negative control có 17 manifest binding trên P và 27 trên D. Đây là bằng chứng oracle phát hiện ca được tiêm, không phải chứng minh mọi ID trong mọi lần chạy đều đúng. P có 101 type, 14 prop, 131 event theo bộ đọc assembly của replay. D không có .fccb nên bộ đọc này báo 0. D vẫn có 67 tham chiếu PartialPropItems và 285 EventItems trong manifest. Cần chỉ mục EditorGen để kiểm tra D độc lập với assembly. Không bỏ qua ràng buộc vì các bảng rỗng.

Hai lần -d của cùng project, chỉ 78/307 graph P và 71/245 graph D trùng byte theo filename. Số này thuộc benchmark riêng và không nói graph nào sai. Hai full tươi của replay so theo canonical đều khớp. Khi restore chính snapshot đó, yêu cầu hash byte và generation khớp, trừ đúng phần rebind được cho phép. Không nhầm hai tiêu chí này.

### Ca EResUI của PVZFCC

EditorGenSymbol.json lấy sau phiên test Studio có 46 item EResUI với toàn bộ Value trống. Hash bắt đầu a2d97838. Theo [gate_symbol.go](../../../internal/wrapper/gate_symbol.go), một nhóm ERes có item mà tất cả Value trống đã đủ khiến symbol bị đánh dấu bad. snapSymbolServeOK chặn snapshot đó. Compile thành công vẫn có thể không đủ điều kiện phục hồi. Chưa biết Studio đã tạo trạng thái này ở bước nào. Không quy lỗi cho Publish chỉ vì thứ tự thời gian.

Đối chứng bằng thư mục editorGen đầy đủ từ snapshot ec9415c20944 của chính PlantsVsZombiesFCC. Hash symbol `ac3a59855223ce991e99d14db5443dd03fc10eca581d723749e32352533dfdf1`. Harness kiểm tra cùng UIDSeed, cùng symbol core và symbol tốt, rồi thay trên bản sao trước khi compile lại. Không sửa Value riêng lẻ, không đổi project gốc, không cho phép dùng snapshot xấu. Kết quả lượt hai không xóa kết quả âm của lượt đầu.

**Xử lý tiếp theo** — Ghi digest, số nhóm rỗng và trạng thái hoàn thành tại kết thúc EditorGen, ngay trước spawn, sau compile và ngay trước snapshot. Tách theo preview, editor, publish và traceId. Không ghi giá trị tài nguyên vào log. Nếu digest chưa ổn định, sử dụng cơ chế chờ có giới hạn của wrapper. Nếu hết hạn thì chuyển compiler gốc và không phát hành snapshot để HIT. Không tự lấy EditorGen cũ đè lên một project có thể đã đổi assets. Kiểm thử race, file JSON dở, seed khác, core khác, project khác và cả trường hợp chỉ một phần item trống.

### Tái lập

Trong PowerShell tại root đã checkout, đặt FC_TEST_COMPILER trỏ EXE gốc đã kiểm SHA, FC_TEST_PROJECT và FC_GRAPH_PROJECT trỏ hai bản sao có Assets, Libraries và Temp/UGCLanguage. Không trỏ wrapper vào chính nó. Ghi digest trước khi chạy. Không đặt FC_TEST_PVZ_EDITORGEN ở lượt đầu. Lượt đối chứng mới đặt biến này tới thư mục editorGen đã được xác minh cùng P, không trỏ file JSON.

```powershell
go test ./internal/wrapper -run '^TestReplayCorpus$/(pvz|dig)/(full-full|negative)$' -count=1 -timeout 20m -v
go test ./internal/wrapper -run '^TestReplayCorpus$/pvz/(full-full|negative)$' -count=1 -timeout 20m -v
```

Kiểm tra dòng RUN và không có SKIP. Khi dự kiến ca âm, kiểm tra đúng lý do chặn. Một FAIL không liên quan không được tính là pass. Lượt này chưa chạy các case merge Inventory, PlayerTeleport, teleport-symbol-regen hay comment trên fixture mới. Không suy kết quả incremental từ full–full.

## 2. Hai hợp đồng cần chốt trước prototype

### Hợp đồng A · Đầu vào và kết quả frontend

| Thành phần      | Bất biến                                                                                                                                          |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| Danh tính       | Digest EXE, thư viện đi kèm và thứ tự, symbol mirror, schema, grammar, runtime parser, cờ, mode, project và version adapter                       |
| Source          | Byte gốc, encoding/BOM, newline, đường dẫn tương đối có quy tắc case, loại file, entry rule, module, import và thứ tự khám phá                    |
| Token           | Kind, channel, index, span byte và ký tự, dòng/cột, hidden trivia, EOF và token tổng hợp khi recovery                                             |
| Cây và callback | Rule, alternative, precedence, thứ tự node con, terminal, error node, Enter/Exit, association tới token và diagnostics                            |
| Quyền sở hữu    | Mỗi worker sở hữu lexer, parser, diagnostics và bộ nhớ theo file. Chỉ chia sẻ bảng thực sự bất biến. Không dùng chung con trỏ Go qua biên process |
| Hủy và lỗi      | Hủy toàn generation khi inputs thay đổi. Ghi nhận lỗi theo thứ tự có thể tái lập, không phát hành kết quả một phần                                |

Hợp đồng này là thiết kế thử nghiệm. Backend thật đang cần context Go. Khi chưa có adapter được hỗ trợ, dừng tại báo cáo khác biệt. Không in lại source rồi tính đó là tiết kiệm parse.

### Hợp đồng B · Generation và sản phẩm backend

Gắn cùng generation ID cho seed thô và hiệu lực, profile, registry, mapping symbol, manifest, graph, assembly, string table, EditorGen, diagnostics, danh sách tài nguyên và hash của từng output. Nếu là incremental phải có parent và danh sách thay đổi. Coordinator sở hữu sổ cấp ID và thứ tự áp dụng kết quả. Worker hoàn thành sớm không được quyết định thứ tự cấp số.

| Space                  | Cách kiểm chứng                                                                                                                                     |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Component và prop      | So owner đầy đủ, tên, type, layout, partial, đồ thị truy cập, literal Get/SetReplicationData và ScriptDepend                                        |
| Event                  | Declaration, signature, owner, dispatch API theo role trong registry, EventItems. Giữ operand động dạng biểu thức                                   |
| Type, enum, resource   | Alias, overload, generic, kiểu trả về, thứ tự và giá trị enum, liên kết giữa resource key và EditorGen. ComponentItems có thể mang enum             |
| sigtype, rtype, caller | Builtin theo registry đúng profile. Symbol cục bộ theo context đã phân giải. Không dựa vào ngưỡng ID hoặc tên Arg0                                  |
| Graph và package       | GraphID2Path, manifest, dependency, payload, version envelope, string collection và đường dẫn file. Kiểm tra asset tham chiếu cuối cùng khi Publish |

So identity theo tên và owner giữa hai generation khi được phép. Kiểm tra giá trị số ở nơi consumer ngoài compiler đã cố định ID. Bổ sung oracle độc lập dựa vào declaration nguồn, EditorGen và runtime đọc/ghi property. Nếu hai bảng cùng bị hoán vị nhất quán, canonical tự tham chiếu có thể không phát hiện. Unknown field, ID chưa phân giải, sai profile, thiếu graph hay lỗi decode đều chặn promotion.

## 3. Phương án theo quyền truy cập

| Phương án                                         | Lợi ích có thể kiểm chứng                                              | Chi phí và rủi ro                                                                               | Quyết định                                     |
| ------------------------------------------------- | ---------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- | ---------------------------------------------- |
| EXE nguyên bản, planner semantic bên ngoài        | Giảm số lần full sau edit, phát hiện nguyên nhân trước stub            | Vừa. Phân loại sai có thể bỏ sót consumer                                                       | Thử trong shadow, không kỳ vọng giảm cold thật |
| Source chính thức hoặc API nhận context           | Đo và tối ưu đúng prediction, allocation, parse song song, giữ backend | Vừa đến cao, phụ thuộc chủ compiler                                                             | Ưu tiên cho cold nếu mở được giao diện         |
| Parser riêng không có adapter                     | Lint, dependency, diagnostics, chọn fixture                            | Vừa. Một parser thứ hai dễ lệch grammar                                                         | Prototype nhỏ, giới hạn thời gian              |
| Compiler tương thích trọn bộ                      | Kiểm soát mọi phase và format                                          | Rất cao. Phải duy trì semantic engine, ID, emitter, diagnostics và compatibility theo phiên bản | Chưa duyệt production                          |
| Chia cold thành nhiều EXE rồi ghép                | Có thể chạy nhiều CPU                                                  | Mỗi process có registry, counter và output riêng. Chưa có generation để neo                     | Chưa triển khai                                |
| Hook vào địa chỉ hàm hoặc truyền Go heap từ ngoài | Không có ABI bền vững đã xác minh                                      | Rất cao, phụ thuộc runtime và layout private                                                    | Loại khỏi thiết kế                             |

Đề nghị chủ compiler cung cấp grammar và base classes theo build, mã listener hoặc API theo version, quy tắc schedule và cấp ID, descriptor và format envelope, build có CPU/alloc profile và quyền phân phối. Nếu chỉ nhận được grammar, vẫn thiếu cầu nối backend. Nếu không có source hoặc adapter, không tự động chuyển sang viết lại hoàn chỉnh.

## 4. Kế hoạch sau nghiên cứu

Các mốc sau **chưa triển khai**. Ước lượng theo ngày công một kỹ sư để quyết định giới hạn thử nghiệm, không phải lịch cam kết. Không có dự toán viết lại toàn bộ khi chưa kiểm được semantic coverage.

| Mốc                        | Việc làm và đầu ra                                                                                                                            | Điều kiện qua và điều kiện dừng                                                                            |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| R1.13, 2–4 ngày            | Ghi loại delta, dependency thực, interface digest, nguyên nhân merge thất bại, thời gian thử và chi phí full. Chạy planner mới chỉ để dự đoán | Không dùng thất bại interface để chặn body-only không liên quan. Đo số lần full tránh được, không nới gate |
| CC12.7, 3–5 ngày           | Parser đối chứng cho token, span, predicate và cây, thử một worker trước, sau đó 2/4/8. Nếu có source, đo Go theo từng pass trước thay đổi    | Đối chiếu toàn bộ fixture hợp lệ và lỗi. Dừng tích hợp cold nếu không có consumer hỗ trợ                   |
| CC12.8, 4–7 ngày           | Index declaration và dependency cấp member. Tách thay đổi thân hàm, constant, signature, alias, event, partial, import, resource              | Mọi consumer thay đổi theo oracle đều thuộc tập invalidate. Chưa rõ thì mở rộng hoặc full                  |
| CC12.9, 5–10 ngày khảo sát | Khi đủ interface, trace lịch cấp ID trên fixture nhỏ và thử một nhánh emitter biệt lập                                                        | Không chạy emitter với dữ liệu thật nếu thiếu mapping, owner hoặc version. Không đổi đường Publish         |
| CC12.10, 3–5 ngày ban đầu  | Shadow song song về logic, chạy tuần tự khi benchmark. So output, latency, peak RSS, lỗi, mismatch và crash recovery                          | Không ghi live/cache chính. Bất kỳ sai lệch chưa giải thích nào đều bác bỏ việc dùng kết quả               |

**R1.13 cụ thể.** Ở preview P, đổi Server_PlayerTeleport.fcg tạo closure 122 graph. Một lượt thử 14 graph rồi dừng vì thêm một member. Hai lượt sau bị adaptive-medium. Lịch sử medium ghi 2 thất bại trên 2 lần thử, chặn 600 giây. Tách khả năng hợp lệ của thay đổi khỏi dự toán chi phí. Dùng loại delta, dạng interface, số consumer thật, tỷ lệ lỗi theo lý do, tuổi mẫu và profile. Không định nghĩa chính sách riêng cho tên file. Chọn thử khi chi phí kỳ vọng gồm phân tích, stub, kiểm chứng và xác suất phải full thấp hơn chi phí full. Dữ liệu ít cần probe có giới hạn. Append-only vẫn cần chứng minh không đổi overload, thứ tự ID, binding và consumer trước khi cho merge.

**F4 và B4.** Ghi caller và traceId cho lượt editor -c sau Publish, không bỏ qua vì chỉ thấy lặp argv. Đo cold asset riêng với visit, mesh, atlas và I/O. Không gộp giảm thời gian resourceExport vào thành tích compiler.

## 5. Gate nghiệm thu

1. **Đúng input.** Khóa hash từng snapshot, source, metadata, toolchain, mode và thứ tự. Kiểm tra thiếu file, đường dẫn Unicode, case, BOM, CRLF, import trùng và cycle. Bao gồm P có FCC, D graph-only và fixture dùng builtin hoặc kiểu mới.
2. **Đúng frontend.** FCG, FCC, header, nested generic, precedence, expression sâu, alias, semicolon, overload, type inference, token ẩn, lỗi cú pháp và recovery. Chạy thứ tự xuôi, đảo và ngẫu nhiên có seed. So token, callback, diagnostics và kết quả resolve.
3. **Đúng ID.** Chạy full–full, exact HIT, edit/invalidate, revert, rename, đổi member, thêm/xóa prop, thay owner, enum, event, resource và token. Chạy Inventory, PlayerTeleport với EResKeyPrefab đổi, regenerate EditorGen, merge rồi HIT. DigAPet giữ graph-only đến khi có oracle phù hợp. Tiêm lỗi cả hoán vị nhóm nhất quán, thiếu package, sửa field có cùng wire type, đổi registry và seed.
4. **Hiệu năng.** Mỗi project và mode chạy ít nhất 10 cặp xen kẽ baseline/candidate, ghi từng mẫu, median, p95 và khoảng dao động. Chỉ kết luận p95 khi có thêm mẫu xác nhận. Cố định power mode, phiên bản, input, OS cache regime, vị trí lưu và tải nền. Tách profiler on/off, system/auto, foreground/Alt+Tab. Đo wall, CPU, peak RSS, I/O, heap, STW, số worker, số lần compiler thực và chi phí fallback. Không chạy Ghidra/verify bên cạnh lúc chấm điểm.
5. **Ngưỡng đề xuất.** Chỉ tiếp tục nhánh cold nếu giảm ít nhất 20% median end-to-end ở cả hai project, không tăng p95 hay peak RSS quá 10%, không có mismatch. Đây là quyết định đầu tư đề xuất. Mốc 8–15 giây chưa có bằng chứng. Ví dụ từ 40 xuống 15 giây đòi hỏi loại được ít nhất 62,5% wall ngay cả khi phần tối ưu nhanh vô hạn. Nếu phần đó chỉ nhanh gấp bốn, cần chạm hơn 83% wall ban đầu. Mẫu IP không đủ để khẳng định tỷ lệ này.
6. **Publish.** Dùng compiler chính thức, bỏ qua mọi adapter thử nghiệm. So với lần stock cùng input. Kiểm tra -c, chuỗi, manifest, package, SHA/size, resource reachability, texture, material, skeleton, animation và prefab. Mở game thật kiểm tra sàn, shop, seed và cây chuyển động, ghi lại scene, UI, replication, event và lỗi. Kiểm tra asset thêm/xóa, không hardcode số package vào gate.
7. **Rollback.** Tách thư mục output và cache theo profile/candidate. Không promotion khi chưa qua hết gate. Test hủy, crash, mất quyền ghi, compiler đổi version, đụng lock. Khi tắt thử nghiệm quay lại compiler gốc và snapshot đã kiểm chứng. Không gọi lại full sau khi đã ghi nửa output live.

Chỉ chốt bản phát hành sau khi có báo cáo hai corpus, kiểm tra publish thực, pin đúng source được build và rollback đã thử. Không có đề xuất thay binary Studio trong đợt tài liệu này.

## 6. Tái lập wrapper RC.5 đã phát hành

Đã kiểm tra thực tế [hướng dẫn RC.5](../../acceptance/RC5-CC11.md). Xuất 08640c9 bằng git archive, áp riêng diff 7eedebe rồi build serve với cùng cờ của crafttool cho SHA-256 `aad3be43573902b7e30b1a5cb9ba56d13027f1c99e7ff73fd897901ea9d03f2d`. Kết quả trùng pin bản đã cài. Cây 533f02c cộng cùng diff có thêm thay đổi merge và store, hash bắt đầu dc78836e. Không dùng install từ HEAD để tái tạo bản cũ. Lượt này chỉ đối chiếu wrapper, không cài lại Studio.
