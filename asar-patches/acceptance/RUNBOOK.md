# RUNBOOK — Nghiệm thu từng đợt vá `app.asar` Craftland Studio

Bộ kiểm tra nằm trong thư mục này (`acceptance/`). Mọi output ghi ra chỉ nằm trong
`acceptance/` (snapshot JSON, log output của checker). Hai checker **chỉ đọc**
project và log FE: không sửa project gốc, không đụng bản cài, không tự khởi động editor.

| File | Vai trò |
|---|---|
| `check_packages.py` | Snapshot/compare `Cache\packages` + `Cache\Atlas` (đường dẫn tương đối, size, sha256, mtime) dạng JSON; đếm sidecar `.fp.json` và file thiếu sidecar |
| `check_logs.py` | Đếm các mẫu trong log FE + kiểm tra suffix `EDITOR_GEN_RESOURCE_REGISTERATION_ID` ở 3 nơi trên đĩa |
| `RUNBOOK.md` | File này — quy trình từng đợt |
| `REPORT-FIRST-RUN.md` | Kết quả chạy thử đầu tiên trên trạng thái hiện tại |
| `snapshots/` | JSON snapshot do người chạy tạo (theo đợt nên đặt tên ≤1 lần, tránh ghi đè baseline cũ) |

Tham chiếu gốc: `reports\atlas-tier3-ACCEPTANCE.md` (kịch bản 6 vòng) và
`list-mtimes.ps1` (Temp `craftland-perf\subagents2\atlas-tier3\`) — `check_packages.py`
là bản Python của script đó, giữ nguyên phạm vi và cách đọc `SUMMARY`.

## Bài học sự cố 2026-12-11 — lệch suffix đăng ký resource (đọc trước khi Run)

- Khoá đăng ký là `EDITOR_GEN_RESOURCE_REGISTERATION_ID<suffix>` (đánh vần
  `REGISTERATION` như trong engine). `<suffix>` **đổi theo từng generation**
  export/compile (ví dụ snapshot cũ `e6ghyqsjh` so với generation mới `b9i45r6yk`).
- Sự cố: code đang chạy dùng suffix cũ trong khi export/compile đã dùng suffix mới
  → Unity không tìm thấy script đăng ký → game báo **`no prefab registered` toàn bộ**
  + không có script `EDITOR_GEN_RESOURCE_REGISTERATION_ID`, dù compiler thật chạy bình thường.
- Hệ quả thực hành: **trước mỗi lần Run sau khi cài asar mới (và trước mỗi vòng Run
  lặp lại) phải kiểm tra suffix bằng `check_logs.py --project`**. Chỉ Run khi
  `VERDICT: MATCH` ở cả ba nơi. `MISMATCH`/`INCONCLUSIVE` = không được Run
  (xem mục 3). Không sửa tay suffix trong `EditorGenSymbol.json`,
  blob compiled hay `FEUserLevelData.bytes` để "ép khớp" — phải tái sinh
  compile/export cùng một generation rồi kiểm tra lại.

## 0. Chuẩn bị cho một đợt (batch)

Điều kiện đóng/mở editor:

- **Đóng hoàn toàn Studio** trước khi: backup/thay `app.asar`, backup `Cache`,
  chụp snapshot baseline ổn định. Lý do: editor đang chạy giữ file và có thể
  đang ghi dở `Temp\`/`Cache\`; thay asar khi process đang giữ file là không được.
  Kiểm tra: không còn process `Craftland Studio`.
- Editor **được mở** ở các vòng Run. Cổng suffix (mục 3) chạy khi compile đã xong
  (editor đang mở nhưng không còn biên dịch) hoặc khi editor đã đóng sau một lần
  compile/export hoàn tất (file trên đĩa đóng băng). Nếu `Temp\UGCLanguage\compiled`
  đang trống/đang biên dịch dở, kết quả là `INCONCLUSIVE` — chờ biên dịch xong rồi chạy lại.

Biến môi trường dùng trong các lệnh dưới đây (PowerShell):

```powershell
$Acc        = 'D:\Craftland Projects\_patch-sources\asar-patches\acceptance'
$Project    = 'D:\Craftland Projects\<ProjectCopy>'   # bản copy/sandbox, không dùng project gốc cho lượt Run đầu
$BatchDir   = Join-Path $Acc ('runs\' + (Get-Date -Format 'yyyy-MM-dd') + '-<shortsha-candidate>')
$Candidate  = '<duong-dan-app.asar-ung-vien>'
$Installed  = '<resources>\app.asar'                   # của instance sẽ cài (sandbox)
New-Item -ItemType Directory -Force $BatchDir, (Join-Path $BatchDir 'snapshots') | Out-Null
```

Backup bắt buộc trước khi thay asar:

```powershell
Get-FileHash $Installed,  $Candidate -Algorithm SHA256   # ghi lại cả hai hash vào evidence của đợt
Copy-Item $Installed (Join-Path $BatchDir ('app.asar.stock-' + (Get-FileHash $Installed -Algorithm SHA256).Hash.Substring(0,8)))
Copy-Item (Join-Path $Project 'Cache\packages') (Join-Path $BatchDir 'backup-packages') -Recurse
Copy-Item (Join-Path $Project 'Cache\Atlas')    (Join-Path $BatchDir 'backup-Atlas') -Recurse
```

Lưu ý: lượt Run đầu tiên bằng asar **stock** có thể tự xoá `Cache\packages`
(kể cả sidecar) — backup `Cache` trên đây là điểm lui cho trạng thái cache.
Chỉ chạy các vòng Run đầu trên bản copy/sandbox; project gốc chỉ để snapshot/log đọc.

## 1. Baseline trước khi cài (editor đã đóng)

```powershell
python (Join-Path $Acc 'check_packages.py') --project $Project --snapshot (Join-Path $BatchDir 'snapshots\pre.json')
python (Join-Path $Acc 'check_packages.py') --project $Project --compare  (Join-Path $BatchDir 'snapshots\pre.json')  # tự kiểm chứng: changed=0
python (Join-Path $Acc 'check_logs.py')     --project $Project | Tee-Object (Join-Path $BatchDir 'logs-pre.txt')
```

Ghi nhận: sidecar baseline (project chưa chạy tier3 thường có 0 sidecar — bình thường,
đây là mốc để đối chiếu, chưa phải kết quả pass/fail của candidate).

## 2. Cài asar ứng viên (editor đóng)

1. Đã có backup `app.asar` stock và hash (mục 0).
2. Copy candidate đè lên `$Installed`; chạy `Get-FileHash $Installed` xác nhận
   bằng hash candidate đã ghi.
3. Mở editor trên project copy, **chờ compile/import hoàn tất**, chưa Run game.

## 3. Cổng suffix — bắt buộc trước mỗi lần Run

Chạy sau khi cài asar mới **và trước từng vòng Run** (kể cả vòng không sửa gì):

```powershell
python (Join-Path $Acc 'check_logs.py') --project $Project | Tee-Object (Join-Path $BatchDir 'suffix-gate-<vong>.txt')
Write-Output "exit=$LASTEXITCODE"
```

Tiêu chí qua cổng: `exit=0` và dòng `VERDICT: MATCH` — suffix giống nhau ở cả ba nơi:

1. `Temp\UGCLanguage\editorGen\EditorGenSymbol.json`
2. các blob `Temp\UGCLanguage\compiled\` (< 6 MB) chứa chuỗi marker
3. `Temp\Debug\FEUserLevelData.bytes` (primary): protobuf field 2, gunzip rồi tìm suffix

Các biến thể `Temp\Build|Release|Prebuild\FEUserLevelData.bytes` chỉ là **thông tin**
trong output (`stale-info`): đó là snapshot đóng gói cũ, mang suffix của generation cũ
là bình thường và **không** làm fail cổng. Primary là `Debug` (hoặc file mới nhất nếu
không có `Debug`).

Xử lý khi cổng không qua:

| Kết quả | Việc phải làm |
|---|---|
| `INCONCLUSIVE` (thiếu một nguồn,vd `compiled` trống) | Đang biên dịch dở hoặc chưa compile. Chờ compile xong (hoặc đóng editor sau compile hoàn tất) rồi chạy lại cổng. Chưa Run. |
| `MISMATCH` | Trộn generation: đóng editor → mở lại project copy, để compile/export chạy trọn một generation mới, đóng editor → chạy lại cổng. Vẫn lệch: rollback asar (mục 6), giữ nguyên output cổng để báo cáo. **Không Run, không sửa tay file nào.** |

## 4. Các vòng Run (theo kịch bản atlas-tier3-ACCEPTANCE)

Trước **mỗi** vòng: chạy cổng suffix (mục 3) → Run trong editor → sau Run chạy
`check_logs.py` (đọc mục 5 về cửa sổ log) → chụp/compare snapshot bằng
`check_packages.py`. Exit code của compare: `0` = không có diff, `1` = có diff
(xem `SUMMARY`, đây là tín hiệu nghiệm thu chứ không phải lỗi script), `2` = lỗi dùng/đọc file.

- **Vòng 1 — ghi đủ sidecar.** Mở project copy, Run 1 lần.
  Kỳ vọng: game vào chơi được; snapshot `round1.json` có
  `packages payload without sidecar: 0` và `Atlas .pck without sidecar: 0`
  (mọi payload trong `Cache\packages\<uuid>\<platform>` có kề `.fp.json`;
  mọi `Cache\Atlas\<id>\{Android,Ios,WebGL}.pck` có kề `.pck.fp.json`;
  server package có `Server.fp.json`). Log không có `[tier3] ... failed`.
- **Vòng 2 — Run lại, không sửa gì.** Kỳ vọng: `SUMMARY ... changed=0 added=0 deleted=0`.
- **Vòng 3 — sửa đúng một texture/material.** Kỳ vọng: `CHANGED` chỉ gồm file
  platform của package chứa item đó (+ sidecar tương ứng), cộng file atlas liên
  quan nếu là sprite/atlas; mọi package khác giữ nguyên. Snapshot lại làm baseline vòng 4.
- **Vòng 4 — sửa tay 1 byte trong một `.pck` cũ** (backup file đó ra ngoài project trước).
  Kỳ vọng: compare với baseline vòng 3 cho `CHANGED` đúng file đó (+ sidecar của nó nếu
  được ghi lại) và sha256 của file sau Run **trở lại bằng giá trị baseline** (nội dung tự lành);
  các file còn lại unchanged. **Vòng 5** (Run lại, không sửa) phải trở lại `changed=0`.
- **Vòng 6 (tuỳ chọn) — sweep package lỗi thời.** Gỡ tham chiếu toàn bộ một package
  đã đóng gói ở vòng 1, Run: thư mục `Cache\packages\<uuid-đó>` bị sweep xoá;
  các package còn lại giữ nguyên (`DELETED` chỉ thuộc uuid đó).

## 5. Tiêu chí pass/fail từng checker

### `check_packages.py`

| Mode | PASS | FAIL |
|---|---|---|
| `--snapshot` | `exit=0`, `files > 0`, JSON có `errors: []` (file nào đọc lỗi sẽ nằm trong `errors` và in `WARNING`) | `exit=2`, hoặc `errors` không rỗng mà không giải thích được |
| `--compare` vòng 2/5 | `SUMMARY unchanged=<n> changed=0 added=0 deleted=0`, `exit=0` | Bất kỳ `changed/added/deleted > 0` nào ngoài dự kiến của vòng |
| `--compare` vòng 3 | `CHANGED` ⊆ file của đúng package đã sửa (+ sidecar, + atlas `.pck` liên quan nếu là sprite), `added=0 deleted=0` | `CHANGED` lan sang package khác, hoặc có `ADDED/DELETED` |
| `--compare` vòng 4 | `CHANGED` = đúng file bị flip 1 byte (+ sidecar của nó); sha256 sau Run bằng sha256 baseline vòng 3 | File khác thay đổi, hoặc sha256 không trở lại giá trị baseline |
| Sidecar (mọi vòng sau vòng 1) | `packagesPayloadWithoutSidecar=0`, `atlasPckWithoutSidecar=0` | Còn payload/`.pck` thiếu sidecar kề `.fp.json` |

Phạm vi mặc định của checker (như `list-mtimes.ps1` gốc): `Cache\packages` lấy mọi file;
`Cache\Atlas` chỉ lấy `*.pck` + `*.pck.fp.json` (bỏ qua `atlas.json`, `merged_image.*`…).
Chỉ dùng `--all-atlas-files` khi cần đối chiếu toàn bộ cây Atlas — và phải dùng nhất
quán giữa snapshot và compare của cùng một đợt. Snapshot/compare phải chụp khi editor
đã đóng hoặc đứng yên: chụp giữa lúc editor đang ghi có thể cho diff giả; nếu nghi ngờ,
đóng editor rồi chụp lại.

### `check_logs.py`

Cổng suffix (file trên đĩa — quyết định được Run hay không):

- PASS: `exit=0` + `VERDICT: MATCH`.
- FAIL: `VERDICT: MISMATCH` hoặc `INCONCLUSIVE` (`exit=1`) → xử lý theo mục 3, không Run.

Phần log (theo mẫu literal, phân biệt hoa thường; log mặc định là file mới nhất theo
mtime trong `%APPDATA%\FE\logs`, hoặc `--log <path>` để chỉ định đúng log của phiên):

- **Risk — phải bằng 0 trong cửa sổ của lượt Run:** `Failed to read cache`,
  `no prefab registered`, `Map not initialized`; mọi dòng `[tier3]` không chứa lỗi
  kiểu `failed`/`sweep ... failed` (checker in `RISK FLAGS` và example tương ứng).
  Bất kỳ giá trị nào > 0 trong cửa sổ Run = FAIL của vòng đó (game không vào được /
  mất đăng ký prefab / map chưa khởi tạo).
- **Thông tin, đối chiếu trước/sau theo spec của từng candidate — không tự kết luận
  pass/fail:** `Send UpdateResourceByData`, `load cache`, `GameDataSplitter`,
  `EDITOR_GEN_RESOURCE_REGISTERATION_ID` trong log (thường bằng 0 — việc kiểm tra
  suffix là dựa trên file, không dựa trên log). Ví dụ baseline stock ghi nhận ở
  `REPORT-FIRST-RUN.md`; candidate gộp (combined) kỳ vọng warn `Send UpdateResourceByData`
  giảm về 0 ở vòng 2 theo `reports\COMBINED-REPORT.md` — chỉ áp tiêu chí này khi spec đợt ghi rõ.
- **Cửa sổ log:** file mới nhất có thể là log gộp cả ngày
  (`2026_12_11.log`) chứa nhiều phiên. Số đếm là toàn file; chỉ tính risk trong phần
  timestamp ≥ lúc bắt đầu Run (example line của checker có timestamp để đối chiếu),
  hoặc dùng `--log` trỏ đúng file theo phiên (`..._HH.MM.SS.log`) của lượt Run đó.
  Ghi lại path + size + mtime của log đã dùng vào evidence — kể cả khi `VERDICT: MATCH`.

## 6. Rollback

1. Đóng hoàn toàn editor. Xác nhận không còn process `Craftland Studio`.
2. Copy file backup `app.asar.stock-<shortsha>` (mục 0) đè lên `app.asar` đã cài;
   `Get-FileHash` phải cho lại hash stock đã ghi trước khi cài candidate.
3. Nếu cache đã bị candidate/stock-run viết lại theo hướng không mong muốn:
   phục hồi `Cache\packages` + `Cache\Atlas` từ `backup-packages`/`backup-Atlas` của đợt
   (chỉ khi đang làm trên bản copy). Snapshot baseline `pre.json` giữ nguyên để đối chiếu.
4. Mở lại editor trên project copy, chờ compile trọn một generation, đóng editor,
   chạy cổng suffix (mục 3) — phải `MATCH` trên stock rồi mới Run lại.
5. Giữ nguyên toàn bộ output FAIL (snapshot, `suffix-gate-*.txt`, log path) trong
   `runs\<batch>`; ghi rõ candidate + hash đã rollback vào báo cáo đợt.

## 7. Evidence pack mỗi đợt

Trong `runs\<ngay>-<shortsha>\` giữ tối thiểu:

- hash stock + candidate (`Get-FileHash` output), lệnh đã chạy;
- `logs-pre.txt`, `suffix-gate-<vong>.txt` từng vòng, output log sau mỗi Run;
- `snapshots\pre.json`, `round1.json`, `round3.json`… và output `SUMMARY` từng vòng;
- path/size/mtime của log FE đã dùng cho từng vòng (không cần copy cả file log).

Cập nhật lỗi khi chạy lại checker sau khi đổi máy/Python:

```powershell
python (Join-Path $Acc 'check_packages.py') --project $Project --snapshot (Join-Path $BatchDir 'snapshots\selfcheck.json')
python (Join-Path $Acc 'check_packages.py') --project $Project --compare  (Join-Path $BatchDir 'snapshots\selfcheck.json')
# kỳ vọng: SUMMARY ... changed=0 added=0 deleted=0
```