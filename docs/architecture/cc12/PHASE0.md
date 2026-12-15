# CC12 Phase 0–2 · REA đối chiếu Go↔JS, oracle parser thật, spike ANTLR

Ngày 16/12/2026. Đầu vào đã kiểm SHA: `fccompile_external.real.exe` 1.13.1
`a5d003dd…c970`, VS Code extension `craftlandstudio.ffugclanguage-1.11.1`
`dist/server_syntax.js` `63727018…9f8` (trùng MEASUREMENTS.md). REA mở PE
bằng Ghidra (tăng `ghidra.startup_timeout_ms` lên 900000 trong phiên rồi
khôi phục 330000, đã đóng binary). Evidence bundle local ngoài Git:
`%TEMP%/opencode/cc12-antlr-spike/evidence-bundle.json` (32 records).
Địa chỉ VA chỉ đúng cho SHA trên.

## Phase 0 · Go binary và JS parser là cùng một grammar?

| Câu hỏi | Go binary (REA) | JS bundle | Kết luận |
| --- | --- | --- | --- |
| Decision numbers | `expression` gọi AdaptivePredict với `0x57` (87), `0x5d` (93), `0x5e` (94); `Type_` `0x70` (112); `StatementList` `0x3a` (58), `0x3b` (59) | MEASUREMENTS: expression 94, type_ 112, statementList 58 | **Trùng tuyệt đối** — thứ tự quyết định ATN giống nhau |
| Sempred dispatch | `(*FCGParser).Sempred` 0x6be5e0 gọi `AliasStmt_Sempred` 0x6be800, `StatementList_Sempred` 0x6be960, `Expression_Sempred` 0x6bea20, `Eos_Sempred` 0x6bef00 (fcg_parser.go:24421/24456/24472/24485/24531) | `sempred` switch ruleIndex {13 aliasStmt, 68 statementList, 90 expression, 123 eos}, cùng 4 hàm `_sempred` | **Trùng cấu trúc** |
| `precpred` semantics | `(*BaseParser).Precpred` 0x629e20: `stack.top <= p` | runtime: `p >= stack.peek()` | Tương đương |
| Expression precedence constants | Inlined bounds theo predIndex: 3,4→<9; 5→<8; 6→<7; 7→<6; 8→<5; 9→<4; 10→<3; 11→<2; 12→<17; 13→<14; 14→<12; default→<10 | `expression_sempred`: pred3..14 → precpred {9,8,7,6,5,4,3,2,1,16,13,11}, default true | **Khớp về thứ tự** (binary ops 9→1, rồi nhóm cao 16/13/11). Alignment predIndex↔hằng số lệch một-không ở vài case đuôi và nhãn case 3/4 bị Ghidra gộp — **chưa kết luận lệch grammar**; cần đối chiếu hành vi qua compiled output ở phase sau |
| AliasStmt | bounds `<4`, `<3` | pred0 precpred(3), pred1 precpred(2) | Khớp nếu đọc `precpred(p) ≡ top < p+1` |
| StatementList/Eos predicate | Gọi `FCGParserBase.closingBracket` | `statementList_sempred` pred2 / `eos_sempred` pred15 → `closingBracket()`: LA(1) ∈ {R_CURLY, R_PAREN} (code tay trong base class) | Trùng; khôi phục sang Go dễ |
| ATN identity | `NewFCGParser` 0x657d00 (sync.Once → `fcgparserParserInit` 0x657940 → `ATNDeserializer.Deserialize`); lexer 0x6576c0/0x657220 | `FCGParser._serializedATN` 10898 chars sha256(utf16le) `754141e6…`; lexer 13163 chars `23e09df9…` (trong `lab/cc12-oracle/golden/atn.json`) | **Chưa chứng minh trùng byte** — cần trích chuỗi ATN trong .rodata sau sync.Once; decision numbers trùng là bằng chứng cấu trúc mạnh |

Hàm chính đã xác định: `expression` 0x6a2e40 (wrapper `Expression` 0x6a2e00),
`Type_` 0x6b6b20, `StatementList` 0x68f080, `aliasStmt` 0x663fa0,
`Eos` 0x6be0a0, `SourceFile` 0x658640, `GraphFile` 0x67c900.
JS bundle module ids: parser 2737, lexer 9938 (header: generated from
`grammars/FCGLexer.g4` by ANTLR 4.9.0-SNAPSHOT), runtime 352. Token map
129 token (1..129 liền mạch) trích từ statics + vocabulary của JS:
`lab/cc12-oracle/spike/token-map.json`.

## Phase 1 · Oracle ANTLR thật (`lab/cc12-oracle/oracle-dump.js`)

Bundle entry chỉ khởi động LSP và export rỗng; loader vá entry point
**trong bộ nhớ** (bản copy ở `%TEMP%`) để export modules 2737/9938/352,
file extension trên đĩa không đổi. Chạy trên corpus thật: 4 file
(Client_PopupService, Server_PlantEntity, BigDecimal, JsonUtil) đều
0 lỗi, tới EOF. Golden gồm token stream (type/symbolic name/text/channel/
span/line/col), cây đầy đủ, diagnostics. Hai golden nhỏ commit trong
`lab/cc12-oracle/golden/`; BigDecimal/JsonUtil tái tạo bằng lệnh trong
README của spike (file lớn, không commit).

## Phase 2 · Spike khôi phục grammar (`lab/cc12-oracle/spike/`)

Khôi phục `.g4` cho fragment `expression` từ generated JS + Phase 0:

- Thứ tự precedence (từ precpred JS): `as`(16) > call(13) > member/index/generic(11)
  > `* / %`(9) > `+ -`(8) > shift(7, qua `expressionBitShiftOp`) > `&`(6) > `^`(5)
  > `|`(4) > compare(3) > `&&`(2) > `||`(1).
- Cấu trúc vendor đáng chú ý: `primaryExpr := operand`; `qualifiedIdent :=
  general_identifier_token` với set {IDENTIFIER, LIST, MAP, COLOR, ENTITY,
  TYPE, ELEMENT, FROM}; `index` là rule riêng (`'[' expression ']'`);
  dấu `-` của số nguyên thuộc rule `integer` trong `basicLit`, không phải unary.
- Lexer spike giữ đúng numbering 1..129; pattern cho họ số/chuỗi là xấp xỉ
  (đã ghi trong gen-grammar.js), whitespace/newline chưa mô hình hoá
  WS_NLSEMI/COMMENT_NLSEMI/EOS như vendor.

Generate Go parser bằng ANTLR 4.9.3 thật (java), runtime Go 4.9.3 vendored
(BSD, `third_party/antlr` + LICENSE). Driver so shape operator đã chuẩn hoá
với oracle JS trên **80 expression thật trích từ BigDecimal**:

```text
TOTAL 80 pass=80 parseErr=0 shapeMismatch=0
```

Kết luận spike: **phương pháp khôi phục .g4 từ generated JS khả thi** —
precedence/sempred/cấu trúc primary khôi phục từ JS tái tạo đúng hành vi
gom nhóm operator của parser thật trên corpus mẫu. Đây là bằng chứng cho
đường B (regen Go parser), không phải bằng chứng cho toàn bộ 124 rule.

## Residual và việc tiếp theo cho full regen

1. Khôi phục nốt các rule còn lại (script hoá extraction từ JS methods là
   phần lớn việc; `type_`/`statementList` hiện là stub trong spike).
2. Lexer modes/newline: EOS, WS_NLSEMI, COMMENT_NLSEMI và lexer actions
   của vendor chưa được mô hình hoá — ảnh hưởng statement termination.
3. Error recovery: golden hiện chỉ có ca hợp lệ; cần fixtures lỗi để so
   diagnostics/cây recovery.
4. Chênh lệch hằng số predIndex đuôi (as/call/index/unary) giữa Go binary
   và JS: đối chiếu hành vi bằng compiled output trên fixture nhạy cảm
   precedence trước khi tin một trong hai.
5. ATN byte identity Go↔JS nếu cần mức chứng minh cao hơn decision numbers.
6. Mỗi version vendor mới: chạy lại extraction + golden compare; profile
   lạ khóa passthrough như RC4 (oracle JS chỉ ở dev/test, không vào runtime).
