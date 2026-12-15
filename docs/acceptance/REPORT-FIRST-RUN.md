# REPORT-FIRST-RUN — Chạy thử bộ kiểm tra nghiệm thu (chỉ đọc)

Thời điểm chạy: 2026-12-11 11:28:26 +07:00 (giờ máy), Python 3.13.0, pwsh 7.6.4.
Output thô của từng lệnh nằm trong `first-run/`; snapshot JSON nằm trong `snapshots/`.
Báo cáo này chỉ đọc trạng thái hiện tại: không cài asar, không khởi động editor,
không sửa hai project.

## Ngữ cảnh lúc chạy

- Editor **đang chạy** trong lúc đo (8 process `Craftland Studio`, khởi động
  11:14:56–11:15:15 — xem `first-run/environment.txt`). Checker chỉ đọc nên vẫn chạy
  được, nhưng `Temp\` là vùng dễ biến động: trong lúc phát triển checker đã bắt gặp
  `Temp\UGCLanguage\compiled` của QA trống tạm thời khi đang biên dịch lại
  (khoảng 11:25), rồi có lại đầy đủ khi chạy đợt chính thức (11:28).
  Kết luận suffix dưới đây là tại thời điểm đo; khi nghiệm thu theo đợt phải
  đảm bảo compile đã hoàn tất (xem `RUNBOOK.md` mục 3).
- Log FE mặc định là mới nhất theo mtime: `%APPDATA%\FE\logs\2026_12_11.log`
  (size 1.100.138, mtime 2026-12-11T11:27:57+07:00 tại cả hai lượt chạy — là log
  gộp trong ngày, **dùng chung cho cả hai project**, không phải log riêng theo project).
- Hai project đo:
  `D:\Craftland Projects\PlantsVsZombiesFCC` ("main") và
  `D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa` ("qa").

## 1. `check_packages.py` — snapshot + self-verify

Phạm vi mặc định theo script gốc `list-mtimes.ps1`: `Cache\packages` lấy mọi file;
`Cache\Atlas` chỉ lấy `*.pck` + `*.pck.fp.json`.

| Project | Files (packages / Atlas) | Tổng bytes trong snapshot | Sidecar `.fp.json` | Payload thiếu sidecar | `.pck` thiếu sidecar |
|---|---|---|---|---|---|
| main | 78 (57 / 21) | 40.951.668 | 0 (packages 0, Atlas 0) | 57/57 | 21/21 |
| qa | 70 (46 / 24) | 29.733.831 | 12 (packages 0, Atlas 12) | 46/46 | 0/12 |

Snapshot đã lưu:

- `snapshots\first-run-2026-12-11-PlantsVsZombiesFCC.json`
- `snapshots\first-run-2026-12-11-PlantsVsZombiesFCC-ui-sync-qa.json`

Tự kiểm chứng (snapshot xong compare ngay, không qua Run):

- QA: `SUMMARY unchanged=70 changed=0 added=0 deleted=0 totalNow=70`, exit 0
  (`first-run\packages-qa-compare-immediate.txt`) — **đạt yêu cầu changed=0**.
- Main (chạy thêm cùng cách): `SUMMARY unchanged=78 changed=0 added=0 deleted=0 totalNow=78`, exit 0.

Quan sát trạng thái hiện tại (đây là tính chất của project tại thời điểm đo,
**không** phải pass/fail của checker):

- Main chưa có sidecar `.fp.json` nào trong phạm vi snapshot.
- QA: toàn bộ 12 file Atlas `.pck` đều có sidecar kề, nhưng 46/46 payload trong
  `Cache\packages` chưa có sidecar. Theo kỳ vọng Vòng 1 của kịch bản tier3
  (mọi payload + mọi `.pck` có sidecar sau Run), trạng thái QA hiện tại chưa
  thỏa coverage cho phía packages — cần chạy các vòng trong `RUNBOOK.md`
  trên bản copy sau khi cài candidate để kết luận về candidate.
- Snapshot JSON của cả hai đều có `errors: []`, `missing_scopes: []`.

Kiểm tra phụ lúc phát triển checker (trên bản sao snapshot trong `acceptance/`, đã xoá sau test):
baseline bị sửa sẽ bị bắt thành `CHANGED`/`ADDED` với exit 1; sai `--project`/`--log`
cho exit 2 kèm thông báo lỗi.

## 2. `check_logs.py` — log FE mới nhất

| Mẫu (literal) | Số đếm trong `2026_12_11.log` |
|---|---|
| `Send UpdateResourceByData` | 2188 |
| `load cache` | 1091 |
| `[tier3]` | 0 |
| `GameDataSplitter` | 0 |
| `Failed to read cache` | 0 |
| `no prefab registered` | 0 |
| `EDITOR_GEN_RESOURCE_REGISTERATION_ID` | 0 |
| `Map not initialized` | 0 |

`RISK FLAGS: none` — không có dấu hiệu mất đăng ký prefab trong log mới nhất tại thời điểm đo.
Hai mẫu thể tích (`Send UpdateResourceByData`, `load cache`) chỉ là số để đối chiếu
trước/sau theo spec từng candidate (xem `RUNBOOK.md` mục 5). Output đầy đủ:
`first-run\logs-main.txt`, `first-run\logs-qa.txt` (phần log giống nhau vì dùng chung log toàn cục).

## 3. `check_logs.py --project` — suffix đăng ký ở ba nơi

Khoá là `EDITOR_GEN_RESOURCE_REGISTERATION_ID<suffix>`; cả hai project đều
**khớp cả ba nguồn** tại thời điểm đo:

| Nguồn | main (`PlantsVsZombiesFCC`) | qa (`PlantsVsZombiesFCC-ui-sync-qa`) |
|---|---|---|
| `Temp\UGCLanguage\editorGen\EditorGenSymbol.json` | `7zvv92mp7` (mtime 2026-12-10T11:24:07+07:00) | `y5xw20h1n` (mtime 2026-12-11T11:25:56+07:00) |
| Blob `Temp\UGCLanguage\compiled\` (< 6 MB) | `7zvv92mp7` ×193 lần trong 43 file (315 file đã quét) | `y5xw20h1n` ×187 lần trong 41 file (292 file đã quét) |
| `Temp\Debug\FEUserLevelData.bytes` field 2 (gzip) | `7zvv92mp7` ×194 (size 2.189.238; gunzip 23.562.163 bytes) | `y5xw20h1n` ×188 (size 2.066.532; gunzip 22.098.719 bytes) |
| **VERDICT** | **MATCH**, exit 0 | **MATCH**, exit 0 |

Biến thể FE cũ hơn chỉ là thông tin (`stale-info`), không làm fail cổng suffix —
đó là snapshot đóng gói của generation cũ:

- main: `Build = nt6tla6c7`, `Release = n7mdi91lp` (khác `Debug = 7zvv92mp7`).
- qa: `Build = ko7a641es`, `Release = ko7a641es`, `Prebuild = e6ghyqsjh`
  (khác `Debug = y5xw20h1n`; lưu ý `e6ghyqsjh` chính là suffix generation cũ
  được nhắc trong bài học sự cố 2026-12-11).

## 4. Kiểm tra bổ sung: log sự cố cùng ngày

Chạy checker trên log phiên cũ `2026_12_11_11.9.7.log` (không truyền `--project`):

- `no prefab registered = 428`, `Send UpdateResourceByData = 2188`, `load cache = 2776`,
  các mẫu risk còn lại bằng 0.
- Example ghi rõ: `'Client_EntityPrewarm: no prefab registered for key Plant_00_Carrot_VFX_002'`.
- `RISK FLAGS present: no prefab registered=428`.

Kết quả này xác nhận checker bắt đúng triệu chứng của sự cố lệch suffix.
File log này là log FE toàn cục theo phiên editor, checker không khẳng định
nó thuộc project nào (output: `first-run\logs-incident-2026_12_11_11.9.7.txt`).

## 5. Kết luận đợt chạy đầu

- **Bộ checker hoạt động đúng**: snapshot/compare tự kiểm chứng `changed=0` trên cả
  hai project; đếm mẫu log đúng trên log mới nhất và trên log sự cố cũ; trích được
  suffix ở cả ba nguồn (kể cả parse protobuf field 2 + gunzip của
  `FEUserLevelData.bytes`) và phân biệt đúng primary `Debug` với các biến thể cũ.
- **Trạng thái hai project tại thời điểm đo**: suffix `MATCH` ở cả main và qa,
  log mới nhất không có risk flag — không thấy dấu hiệu lệch suffix đang diễn ra.
- **Chưa kết luận được về candidate asar nào**: đợt này chỉ đọc trạng thái hiện tại
  (không cài asar, không Run theo vòng). Coverage sidecar hiện tại (main: 0 sidecar;
  qa: packages 46/46 thiếu sidecar) là baseline để đối chiếu — việc đạt kỳ vọng
  Vòng 1–4 phải thực hiện theo `RUNBOOK.md` trên bản copy, với cổng suffix trước mỗi lần Run.

## 6. Lệnh tái lập

```powershell
$Acc = 'D:\Craftland Projects\_patch-sources\asar-patches\acceptance'
python (Join-Path $Acc 'check_packages.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa' --snapshot (Join-Path $Acc 'snapshots\first-run-2026-12-11-PlantsVsZombiesFCC-ui-sync-qa.json')
python (Join-Path $Acc 'check_packages.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa' --compare  (Join-Path $Acc 'snapshots\first-run-2026-12-11-PlantsVsZombiesFCC-ui-sync-qa.json')
python (Join-Path $Acc 'check_packages.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC' --snapshot (Join-Path $Acc 'snapshots\first-run-2026-12-11-PlantsVsZombiesFCC.json')
python (Join-Path $Acc 'check_packages.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC' --compare  (Join-Path $Acc 'snapshots\first-run-2026-12-11-PlantsVsZombiesFCC.json')
python (Join-Path $Acc 'check_logs.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC'
python (Join-Path $Acc 'check_logs.py') --project 'D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa'
python (Join-Path $Acc 'check_logs.py') --log "$env:APPDATA\FE\logs\2026_12_11_11.9.7.log"   # log sự cố cùng ngày (tuỳ chọn)
```

## 7. Giới hạn đã biết

- Đếm mẫu trong log là toàn file được chọn; log mặc định có thể là log gộp cả ngày
  nên khi nghiệm thu một lượt Run cần đối chiếu timestamp của example ≥ lúc bắt đầu
  Run, hoặc dùng `--log` trỏ đúng log theo phiên (chi tiết trong `RUNBOOK.md` mục 5).
- Snapshot Atlas mặc định chỉ gồm `*.pck`/`*.pck.fp.json`; dùng
  `--all-atlas-files` (nhất quán giữa snapshot và compare) nếu cần toàn bộ cây Atlas.
- `VERDICT` INCONCLUSIVE khi một nguồn suffix chưa có (vd đang biên dịch) —
  đây là trạng thái "chưa kết luận được", không phải bằng chứng lệch suffix.