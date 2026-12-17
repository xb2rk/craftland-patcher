# CC12 trial · Delta classifier + parallel lex probe (shadow)

Trạng thái ngày 16/12/2026, branch `trial/cc12-delta-lex` trên `5d90e6c`.
Đây là **thử nghiệm shadow**, không phải triển khai CC12.7/CC12.8 đầy đủ:
không có grammar thật, không có index declaration cấp member, không có
adapter backend. Mục tiêu duy nhất là kiểm chứng hai câu hỏi rẻ nhất
trước khi đầu tư tiếp — (1) tín hiệu delta bằng đuôi file có khớp route
executor đã đi không, (2) worker theo file có cho kết quả token/span
giống hệt sequential không.

## Đã làm

| Thành phần | File | Việc |
| --- | --- | --- |
| Lexer tối thiểu | `internal/wrapper/cc12lex.go` | Token kind/text/span byte/line/cột cho ident, number, string/char, comment, symbol, EOF. Dừng ở lỗi từ đầu tiên (unterminated string/comment, utf8 hỏng) và trả token đã thu + lỗi. Không grammar, không predicate, không recovery. |
| Probe song song | `cc12lex.go: lexProbeFiles` | Mỗi worker sở hữu 1 file/lúc, ghi slot riêng; coordinator fold digest theo thứ tự đầu vào nên kết quả không phụ thuộc thứ tự hoàn thành. |
| Delta classifier (R1.13-lite) | `internal/wrapper/cc12trial.go: classifyCC12Delta` | Từ hash diff có sẵn: `none`, `meta-only`, `body-candidate` (chỉ `.fcg` sửa), `graph-add` (thêm `.fcg`), `interface-risk` (xoá file bất kỳ hoặc `.fcc/.fcgt` đổi), `other-risk` (đuôi lạ). Đây là heuristic đuôi file, **không phải** so sánh interface ngữ nghĩa — source của generation trước không được lưu nên chưa làm được hơn. |
| Gắn shadow log | `planner.go`, `observe.go`, `entry.go` | Khi `FCC_CC12_TRIAL=1` và có snapshot trước, `classifyPreflight` gắn thêm kết quả trial vào prediction **sau khi route đã chốt**; 4 điểm ghi shadow-v2 stamp các trường `plannerDelta*`/`plannerLex*` (omitempty). Tắt env thì không chạy gì thêm và log y như cũ. |

Số worker: `FCC_CC12_WORKERS` (mặc định 4, kẹp 1–16). Probe chỉ lex
tối đa 64 file `.fcg` thay đổi đầu tiên (`plannerLexTrunc`), thiếu file
tính là lex error chứ không làm hỏng spawn.

## Kết quả đo được từ test (không phải benchmark)

- `TestLexProbeWorkerInvariant` (-race và thường): 24 file hợp lệ + 1 file
  lỗi từ, digest của 1/2/4/8 worker giống hệt nhau kể cả phần lỗi.
- Smoke timing trong cùng test lệch thứ tự đo: sequential luôn chạy trước
  (~35–49ms, dính warm-up/cache) nên parallel trông nhanh hơn giả tạo
  (1–7ms). **Không kết luận speedup từ số này** — đúng điều kiện cấm của
  gate hiệu năng CC12.6 (PLAN §5.5: cặp xen kẽ baseline/candidate, ≥10 lần).
- Classifier: 11 ca bảng (none/meta/body/graph-add/interface-risk các nhánh
  thắng-thua khi xung đột) pass; `TestCC12TrialAttachShadowOnly` chốt rằng
  route/reason không đổi khi bật trial và fields chỉ xuất hiện khi bật.

## Cách dùng thử trên máy thật

Đặt `FCC_CC12_TRIAL=1` (và tùy chọn `FCC_CC12_WORKERS=8`) trong môi trường
Studio rồi Run như thường: đường chạy không đổi, chỉ thêm trường vào
`shadow-v2.jsonl`. Sau đợt soak, đối chiếu `plannerDeltaKind` với
`plannerRoute`/verdict thật:

- `body-candidate` mà luôn rơi về full vì lý do không liên quan delta →
  tín hiệu đủ rẻ để giữ cho planner sau này.
- `body-candidate` mà route là merge nhưng merge fail vì interface →
  heuristic đuôi file **bị bác bỏ** ở dạng này; phải lên CC12.8 (index
  declaration cấp member), không nới heuristic.
- `plannerLexMatch=MISMATCH` bất kỳ lần nào → dừng nhánh song song, điều
  tra race/ordering trước mọi kết luận khác.

## Chưa chứng minh / điều kiện dừng

- Tương đương với lexer ANTLR của EXE gốc (token kind, hidden channel,
  precedence, sempred, recovery): **chưa thử**, cần oracle từ extension
  VS Code hoặc source chủ compiler theo CC12.7 gốc.
- Mọi consumer của một thay đổi interface đã nằm trong tập invalidate:
  chưa có index, nên trial này không được dùng để ra quyết định HIT/merge.
- Lợi ích cold: bằng 0 theo thiết kế (vẫn gọi EXE gốc). Chỉ đo được ở
  nhánh có source/API (PLAN §3).
