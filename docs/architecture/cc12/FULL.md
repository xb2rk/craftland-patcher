# CC12 full · Khôi phục toàn bộ grammar FCG (lexer + parser) sang Go ANTLR

Ngày 16/12/2026, branch `trial/cc12-antlr`. Sản phẩm ở
`lab/cc12-oracle/full/` (chi tiết regen trong README của thư mục đó).
Nguồn sự thật: generated JS `FCGParser`/`FCGLexer` trong extension
1.11.1 + lexer ATN của chính bundle đó + đối chiếu REA ở PHASE0.md.
fc-format v5 của cộng đồng chỉ dùng làm đối chiếu phụ cho pattern số
(lexer của họ là lexer tay riêng, không có mode EOS của vendor).

## Kết quả kiểm chứng (corpus PVZ, 291 file .fcg/.fcc/.fcgt)

| Hạng mục | Kết quả |
| --- | --- |
| Lexer token stream vs oracle JS | **291/291 file giống tuyệt đối** (type/text/channel/line/start), 1.044.834 token |
| Parser canonical tree vs oracle JS | **291/291 file giống tuyệt đối**, 0 parse error |
| Error fixtures (xoá ngoặc, token rác, cắt file) | 3/3 khớp số lỗi và cây recovery |

DigAPet (245 file) không có trên máy này — equivalence ở corpus đó
chưa kiểm chứng được, ghi là residual.

## Cách lexer hoạt động (khôi phục từ ATN)

Hai mode. Token có thể kết thúc câu lệnh (identifier, literal,
`)`, `}`, keyword như `return`…) kết thúc bằng action chuyển sang
MODE1. Trong MODE1: `WS_NLSEMI`/`COMMENT_NLSEMI`/`LINE_COMMENT_NLSEMI`
ẩn (channel 1), `EOS` khớp newline/semicolon và quay về DEFAULT_MODE
(channel 0), `OTHER` là token rỗng ẩn quay về DEFAULT_MODE. Đây là cơ
chế ASI (automatic semicolon insertion) của vendor, nằm trong ATN
chứ không phải code tay — converter `atn2lexer.js` trích pattern,
mode và action trực tiếp từ ATN.

## Cách parser được khôi phục

Transpiler `js2g4.js` dịch từng method của generated JS về `.g4`:
adaptivePredict switch → alternatives; do-while/for/pre-test loops →
`*`; sync-guard `if (LA===TOK) match TOK` trong switch case → token
bắt buộc (phân biệt với optional thật qua vị trí trong case body);
token-set match qua `recoverInline`/`consume`; predicate guard →
`{p.closingBracket()}?` (với file tay `gen/closingbracket.go` mô
phỏng `FCGParserBase` của vendor). Hai rule left-recursive:
`expression` dùng fragment đã kiểm chứng ở spike (thứ tự alternative
khôi phục đúng numbering precedence 16..1 của vendor, gồm unary=10),
`aliasStmt` transpiled riêng. `statementList` có một override đã ghi
chú trong extractor (dạng non-nullable để prediction của `codeBlock`
khớp vendor).

## Residual

1. DigAPet equivalence (chưa có corpus trên máy này).
2. Chênh lệch hằng số predIndex đuôi ở Go binary (Phase 0) chưa đối
   chiếu hành vi bằng compiled output — parser này theo oracle JS.
3. ATN byte identity Go↔JS chưa chứng minh (decision numbers đã khớp).
4. Pattern cho các họ literal hiếm (byte/rune/imaginary) là khôi phục
   xấp xỉ từ GoLexer heritage + fc-format; corpus hiện tại không chứa
   các token này nên equivalence chưa phủ tới.
5. Đây mới là frontend (lexer+parser). Index ngữ nghĩa cấp member
   (CC12.8 thật) và mọi đường backend/Publish vẫn giữ nguyên như cũ.
