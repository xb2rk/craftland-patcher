# Runbook: đo thời gian build (một trang)

Mục đích: trả lời "build chậm ở đâu" bằng số đo, không đoán. Ba công cụ,
đều chạy không cần editor trừ mục (3).

## 1. Cold-compile & HIT headless (không cần editor)

```powershell
# Cold (full compile trên bản sao staging, compiler thật):
go run ./cmd/crafttool spawn --project <project-dir> --mode serve

# HIT leg (dùng lại stage vừa cold):
go run ./cmd/crafttool spawn --project <project-dir> --mode serve --reuse-stage

# A/B parallel-iso (sau khi có baseline):
go run ./cmd/crafttool spawn --project <project-dir> --mode serve --parallel --reuse-stage
```

Đọc kết quả ở **shadow-v2 record** cuối output (`hashMs` / `gateMs` /
`serveMs` + `verdict`):

- `serveMs` ≈ thời gian trong compiler thật — phần còn lại gần như không đáng kể.
- `verdict`: `baseline-stored` (cold lần đầu), `HIT` (không đổi gì), `PASS`
  (merge/parallel-iso thành công), `gate-blocked`/`fallback-*` (rơi về full compile).
- HEADLESS HIT thường chậm hơn editor HIT (gồm ghi restore xuống đĩa stage +
  Defender quét file mới) — đừng so trực tiếp hai môi trường.
- Staging copy chỉ chứa `Assets` + `Libraries` + editorGen + fcconfig; các
  `.fcc` core được stage từ `CorePath` cạnh exe (compiler phân giải theo
  thư mục exe).

## 2. Phân tích FE log (editor thật, không cần đo lại)

```powershell
go run ./cmd/crafttool analyze build-log                       # 3 log mới nhất
go run ./cmd/crafttool analyze build-log C:\path\to\2026_12_12.log
```

Cho theo từng spawn: thời lượng fccompile, khoảng exit→RuntimeDataUrl
(≈ bấm Play + editor xử lý output), RuntimeDataUrl→`/packages/` đầu tiên,
và đếm các signature cảnh báo mà patch v2 đã tắt. Lưu ý: khoảng
exit→Runtime chứa cả thời gian người dùng đứng chờ bấm Play — chỉ lấy
**sàn** (min) của nhiều lần chạy mới suy ra phần editor thật.

## 3. Đoạn lặng trong editor (cần thao tác tay)

Khoảng lặng trước `FEUserLevelData.bytes` nằm trong tiến trình editor —
headless không đo được. Cách đo: DevTools → Performance → **Record** →
chuyển sang editor bấm **Build/Play một lần** → chờ game hiện hình →
**Stop** → Save trace (`.json.gz`). Đừng bấm Reload trong lúc ghi (sẽ ghi
lại lần reload editorview thay vì build); đừng ghi dài hàng chục phút.
Lần bấm Record tự tốn ~1–2s (`CpuProfiler::StartProfiling`) — artifact,
bỏ qua khi đọc.

## Số nền tham chiếu (máy dev Ryzen 7 8745H, 2026-12-12)

| Đo                            | Giá trị                                                      |
| ----------------------------- | ------------------------------------------------------------ |
| Cold headless (PVZ)           | wall 71,1s — hash 0,18s, gate 0,02s, compiler 70,3s          |
| HIT trong editor (FE log)     | 0,8–1,0s                                                     |
| Full spawn trong editor       | 55–86s (lần đầu sau idle cao nhất)                           |
| exit→Runtime (sàn)            | ~16,6s                                                       |
| Runtime→`/packages/`          | ~20–25s nhất quán                                            |
| Freeze UI trong build (trace) | 2 đợt đồng bộ: existsSync/polling 5,3s + writeSync/read 3,9s |

## Nếu cold biến thiên lớn giữa các máy

Đo `hashMs/gateMs/serveMs` trên từng máy bằng mục (1): nếu `serveMs`
chiếm gần hết thì nguyên nhân nằm ở compiler/môi trường quanh nó
(Defender realtime quét `Temp/compiled`, nhiệt độ, ổ đĩa), không phải
wrapper. Trên máy quản lý không tắt/exclude được Defender thì tối ưu
phía mình là **giảm số lần spawn compiler thật** (HIT, merge-serve,
parallel-iso), không phải giảm chi phí mỗi lần quét.
