# MANIFEST — Di chuyển nguồn lâu dài từ Temp sang _patch-sources/migration

- Ngày thực hiện: 2026-12-11
- Nguồn (chỉ đọc, không sửa/xoá): `C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf`
- Đích (chỉ ghi trong thư mục này): `D:\Craftland Projects\_patch-sources\migration`
- Phạm vi: chỉ workspace `craftland-perf` trong Temp; không đụng thư mục Temp hệ thống ngoài workspace, không chạy editor, không sửa bản cài hay project gốc.

## 1. Tổng quan

| Hạng mục | Dung lượng (bytes) | Dung lượng (MiB) | Số file |
|---|---:|---:|---:|
| Temp gốc (craftland-perf) | 5,998,594,646 | 5,720.71 | 63,335 |
| Đã di chuyển vào legacy-temp/ | 66,726,098 | 63.63 | 821 |
| Đã loại trừ (mục 4) | 5,931,868,548 | 5,657.08 | 62,514 |
| Kiểm tra: loại trừ + đã chuyển | 5,998,594,646 | 5,720.71 | 63,335 — KHỚP tổng gốc |

Tỉ lệ đã di chuyển: 1.11% dung lượng gốc. Ngưỡng mục tiêu <150MB: **đạt** (63.63 MiB < 150 MiB). Đơn vị: MiB = 1024×1024 bytes; số bytes ghi kèm để đối chiếu tuyệt đối.

## 2. Quy tắc chép chọn lọc

Chỉ chép file thoả đồng thời:

- Phần mở rộng thuộc danh sách cho phép: `.go .py .md .txt .json .mjs .js .mod`
- Dung lượng **< 2 MiB** mỗi file (file ≥2 MiB bị loại kể cả khi ≤10 MiB).
- Không thuộc các đường dẫn/thư mục loại trừ ở mục 4.

Cấu trúc tương đối so với nguồn được giữ nguyên dưới `legacy-temp/`. Các hạng mục loại trừ phân loại theo thứ tự ưu tiên giảm dần (mỗi file chỉ tính vào đúng một hạng mục, tránh cộng trùng):

1. `editor-sandbox` → 2. `wrapper-test/projUi` → 3. `__pycache__`/`node_modules` → 4. thư mục tự sinh `gen*`/`localappdata-*`/`shadow-*`/`iso-*` (chỉ xét **tên thư mục**, không xét tên file — do đó `shadow_wrapper.py`, `geneditorlib.py` vẫn được giữ) → 5. `*.asar`/`*.exe` → 6. phần mở rộng không cho phép → 7. >10 MiB → 8. 2–10 MiB.

## 3. Kiểm kê dung lượng Temp gốc (theo thư mục con chính)

| Thư mục/file ở nguồn | MiB | Bytes | Số file |
|---|---:|---:|---:|
| `subagents2/` | 4,671.67 | 4,898,599,278 | 38,843 |
| `wrapper-test/` | 650.21 | 681,796,794 | 18,437 |
| `fc-exp/` | 213.71 | 224,087,247 | 5,910 |
| `profiles/` | 8.80 | 9,230,886 | 10 |
| `subagents/` | 4.21 | 4,412,802 | 47 |
| `wrapper-src/` | 3.58 | 3,753,106 | 16 |
| `wrapper-src-v8fresh-bak/` | 3.38 | 3,546,430 | 15 |
| `fcprobe/` | 0.00 | 922 | 2 |
| *(file ở root: 55 file — lớn nhất: rea-asar-evidence.json 161.72 MiB, fccompile_wrapper.exe 3.29 MiB, cpu-sample.csv 0.03 MiB)* | 165.15 | 173,167,181 | 55 |
| **Tổng** | **5,720.71** | **5,998,594,646** | **63,335** |

Chi tiết `subagents2/` (MiB / số file): `editor-sandbox` 3,350.04/20,566; `code-phase2/` 685.71/10,629; `code-inc/` 188.35/4,686; `scene-atlas-patch/` 138.13/10; `asar-patched/` 133.27/626; `atlas-tier3/` 73.49/12; `stub-research/` 42.64/1,380; `incremental-code/` 38.46/591; `code-phase1/` 6.65/222; `incremental/` 3.89/2; `fccompile-rea/` 3.59/23; `backup-20261210-130538/` và `backup-20261210-124100/` 2.56/2 mỗi thư mục; `scene-inc/` 1.78/26; `atlas-patch/` 0.14/37; `scene-patch/` 0.13/16; `dropcap-research/` 0.03/1; `stub-review/` 0.06/1; các file `*.md`/`*.ps1` trực tiếp còn lại <0.1 MiB.

Chi tiết `wrapper-test/`: `projFull/` 387.31 MiB/12,992 file; `projUi/` 181.31 MiB/4,627 file; `projT/` 64.92 MiB/639 file; `release/` 16.34 MiB/51 file; cộng ~128 file log `*.stdout.txt`/`*.stderr.txt` nằm trực tiếp trong `wrapper-test/`.

## 4. Danh sách loại trừ kèm dung lượng và lý do

| Hạng mục loại trừ | MiB | Bytes | Số file | Lý do |
|---|---:|---:|---:|---|
| `excl_editor_sandbox_dir` | 3,350.04 | 3,512,768,911 | 20,566 | Thư mục `editor-sandbox` (subagents2/editor-sandbox) — bản copy của Studio/editor; tái tạo được từ bản cài gốc, không lưu trữ. |
| `excl_extension_not_allowed` | 1,012.68 | 1,061,875,281 | 27,254 | Phần mở rộng không thuộc danh sách cho phép (.go/.py/.md/.txt/.json/.mjs/.js/.mod): binary/data/output dự án và cả .ps1/.csv/.log nhỏ. |
| `excl_autogen_dir_gen_localappdata_shadow_iso` | 619.04 | 649,110,426 | 9,767 | Thư mục sinh tự động tiền tố gen*/localappdata-*/shadow-*/iso-* — output chạy thử, cache, bản mã hoá tạm. |
| `excl_asar_exe_ext` | 304.53 | 319,326,923 | 13 | File *.asar / *.exe — binary đóng gói. |
| `excl_wrapper_test_projUi_fixture` | 181.31 | 190,119,244 | 4,627 | wrapper-test/projUi — copy toàn bộ project fixture; thay bằng bootstrap_fixture.py, không chép toàn bộ. |
| `excl_size_gt10MB_allowed_ext` | 161.72 | 169,573,139 | 1 | File >10 MiB dù đúng phần mở rộng cho phép. |
| `excl_size_2MB_to_10MB_allowed_ext` | 25.92 | 27,182,039 | 8 | File ≥2 MiB (ngưỡng chấp nhận là <2 MiB) dù ≤10 MiB. |
| `excl_pycache_node_modules` | 1.82 | 1,912,585 | 278 | __pycache__ (0.23 MiB/7 file) và node_modules (1.60 MiB/271 file) — sinh tự động, tái tạo được. |

### File >10 MiB (đúng phần mở rộng cho phép, ngoài các thư mục đã loại trừ)

- `rea-asar-evidence.json` — 161.72 MiB (169,573,139 bytes) — bằng chứng REA thô từ asar, không giữ trong lần di chuyển này.

### File 2–10 MiB bị loại bởi ngưỡng <2 MiB (đầy đủ 8 file)

- `subagents2/asar-patched/extracted/js/editorview.fb057455.js` — 3.85 MiB (4,037,094 bytes)
- `subagents2/scene-atlas-patch/extracted/background.js` — 3.78 MiB (3,967,309 bytes)
- `subagents2/asar-patched/extracted/background.js` — 3.78 MiB (3,966,707 bytes)
- `subagents2/atlas-tier3/extracted/js/common~EGD.b50e4727.js` — 3.37 MiB (3,530,421 bytes)
- `subagents2/atlas-tier3/verify-extract/js/common~EGD.b50e4727.js` — 3.37 MiB (3,530,421 bytes)
- `subagents2/asar-patched/extracted/js/common~EGD.b50e4727.js` — 3.36 MiB (3,528,305 bytes)
- `subagents2/code-inc/all_strings.txt` — 2.31 MiB (2,426,489 bytes)
- `profiles/B-export.json` — 2.09 MiB (2,195,293 bytes)

### File *.asar / *.exe bị loại (đầy đủ 13 file, ngoài các thư mục đã loại trừ)

- `subagents2/atlas-tier3/app.asar` — 66.71 MiB (69,955,745 bytes)
- `subagents2/asar-patched/app.asar` — 66.71 MiB (69,953,629 bytes)
- `subagents2/scene-atlas-patch/app.combined.asar` — 66.59 MiB (69,828,099 bytes)
- `subagents2/scene-atlas-patch/app.asar` — 66.59 MiB (69,824,458 bytes)
- `wrapper-test/release/fccompile_external.real.exe` — 11.43 MiB (11,980,288 bytes)
- `wrapper-src/fccompile_wrapper.exe` — 3.45 MiB (3,619,328 bytes)
- `wrapper-src-v8fresh-bak/fccompile_wrapper.exe` — 3.30 MiB (3,459,072 bytes)
- `subagents2/code-phase2/fccompile_v9_backup.exe` — 3.29 MiB (3,451,904 bytes)
- `subagents2/code-phase2/fccompile_v9_backup2.exe` — 3.29 MiB (3,451,904 bytes)
- `subagents2/code-phase2/fccompile_v9_backup3.exe` — 3.29 MiB (3,451,904 bytes)
- `subagents2/code-phase2/wrapper-src-cap300/fccompile_wrapper.exe` — 3.29 MiB (3,451,904 bytes)
- `wrapper-test/release/fccompile_external.exe` — 3.29 MiB (3,451,904 bytes)
- `fccompile_wrapper.exe` (root) — 3.29 MiB (3,446,784 bytes)

### Thư mục tự sinh bị loại trừ (top theo dung lượng)

| Thư mục | MiB | Bytes | Số file |
|---|---:|---:|---:|
| `subagents2/code-phase2/localappdata-probe1/` | 174.88 | 183,379,082 | 2,702 |
| `subagents2/code-phase2/localappdata-new3/` | 155.34 | 162,886,837 | 2,406 |
| `subagents2/code-phase2/localappdata-new1/` | 97.19 | 101,912,868 | 1,504 |
| `subagents2/code-phase2/localappdata-reggate1/` | 58.43 | 61,263,940 | 901 |
| `subagents2/code-phase2/localappdata-nocap1/` | 58.23 | 61,060,822 | 901 |
| `subagents2/code-phase2/localappdata-new2/` | 38.95 | 40,846,641 | 603 |
| `subagents2/code-phase2/genC/` | 19.22 | 20,152,979 | 290 |
| `subagents2/code-phase1/iso-proj/` | 5.63 | 5,908,035 | 156 |
| `subagents2/code-phase2/cache/shadow-iso-1796885810/` | 5.58 | 5,849,612 | 152 |
| `subagents2/code-phase2/cache/shadow-iso-1796885858/` | 5.58 | 5,849,610 | 152 |

### Phần mở rộng bị loại trừ (top theo dung lượng)

| Phần mở rộng | MiB | Bytes | Số file |
|---|---:|---:|---:|
| (không phần mở rộng) | 309.01 | 324,019,424 | 12,890 |
| .pack | 160.55 | 168,346,440 | 8 |
| .library | 120.24 | 126,084,600 | 12 |
| .fbx | 117.36 | 123,061,576 | 647 |
| .fab | 91.48 | 95,927,121 | 6 |
| .png | 68.40 | 71,721,706 | 2,199 |
| .prefab | 27.87 | 29,218,824 | 999 |
| .ui | 24.83 | 26,038,759 | 136 |
| .fcg | 21.57 | 22,613,793 | 1,501 |
| .ogg | 16.53 | 17,328,654 | 15 |
| .csv | 9.13 | 9,569,932 | 216 |
| .wav | 8.66 | 9,075,990 | 66 |
| .scene | 8.06 | 8,450,145 | 3 |
| .bytes | 7.88 | 8,260,380 | 5 |
| .ac | 4.41 | 4,621,183 | 268 |

Lưu ý minh bạch: các script .ps1/.csv nhỏ ở root nguồn không được di chuyển vì phần mở rộng không thuộc danh sách cho phép của nhiệm vụ — cpu_sampler.ps1 (1,555 bytes), cpu-sample.csv (36,362 bytes), install-fcwrap.ps1 (1,378 bytes), launch-studio-cdp.ps1 (1,111 bytes), launch-studio-heaptest.ps1 (853 bytes), uninstall-fcwrap.ps1 (935 bytes). Nếu cần giữ lâu dài, bổ sung .ps1 (và cân nhắc .csv/.log) vào danh sách cho phép ở lần di chuyển tiếp theo.

## 5. Cây thư mục đã chép (legacy-temp/) kèm dung lượng

- `legacy-temp/` — **63.63 MiB** (66,726,098 bytes), **821 file**
  - `subagents2/` — 47.41 MiB (49,707,805 bytes), 517 file
    - `subagents2/asar-patched` — 29.20 MiB, 155 file (bản JS/JSON đã giải nén từ asar đã vá; chính file .asar bị loại)
    - `subagents2/fccompile-rea` — 3.59 MiB, 23 file
    - `subagents2/code-inc` — 3.08 MiB, 63 file
    - `subagents2/code-phase2` — 2.94 MiB, 118 file (gồm 95 file .py và PHASE1-2-MEASUREMENT.md, V9-AUDIT-REFACTOR-REPORT.md, SCENE-ATLAS-SCOUT.md)
    - `subagents2/stub-research` — 2.34 MiB, 33 file
    - `subagents2/scene-inc` — 1.75 MiB, 25 file
    - `subagents2/incremental-code` — 1.25 MiB, 13 file
    - `subagents2/scene-atlas-patch` — 1.16 MiB, 7 file
    - `subagents2/backup-20261210-130538` — 0.61 MiB, 1 file; `backup-20261210-124100` — 0.61 MiB, 1 file
    - `subagents2/code-phase1` — 0.25 MiB, 9 file
    - `subagents2/atlas-patch` — 0.14 MiB, 37 file
    - `subagents2/scene-patch` — 0.13 MiB, 16 file
    - `subagents2/atlas-tier3` — 0.03 MiB, 7 file
    - `subagents2/dropcap-research` — 0.03 MiB, 1 file; `stub-review` — 0.06 MiB, 1 file; các file `*.md` lẻ (atlas-patch.md, atlas-tier3.md, scene-patch.md, scene-incr...) — còn lại
  - `profiles/` — 6.71 MiB (7,034,088 bytes), 5 file .json dưới 2 MiB (B-export.json bị loại theo ngưỡng 2 MiB)
  - `subagents/` — 3.68 MiB (3,855,577 bytes), 42 file (gồm sandbox-diff/)
  - `fc-exp/` — 3.36 MiB (3,527,976 bytes), 24 file
  - `wrapper-test/` — 2.17 MiB (2,273,530 bytes), 155 file
    - `wrapper-test/projFull` — 1.01 MiB, 25 file text lẻ
    - `wrapper-test/release` — 0.71 MiB, 1 file text (các .exe trong release bị loại)
    - `wrapper-test/projT` — 0.13 MiB, 1 file text
    - còn lại 128 file log `*.stdout.txt`/`*.stderr.txt` ở wrapper-test/
    - `wrapper-test/projUi` — **0 file (không chép toàn bộ, xem mục 7)**
  - `wrapper-src/` — 0.13 MiB (133,778 bytes), 15 file (bản v9.9 — xem mục 6)
  - *(file ở root)* — 0.10 MiB (105,064 bytes), 47 file (.py/.mjs/.md/.txt/.json nhỏ ở root nguồn)
  - `wrapper-src-v8fresh-bak/` — 0.08 MiB (87,358 bytes), 14 file (bản sao lưu cũ)
  - `fcprobe/` — 0.00 MiB (922 bytes), 2 file
  - `subagents2/editor-sandbox/` — **0 file (loại trừ toàn bộ)**

Theo phần mở rộng đã chép: `.json` 37.47 MiB/184 file; `.js` 18.60 MiB/58; `.txt` 5.82 MiB/275; `.py` 0.76 MiB/221; `.md` 0.66 MiB/54; `.go` 0.24 MiB/15; `.mjs` 0.08 MiB/11; `.mod` 0.00 MiB/3.

File then chốt đã xác minh có mặt: `wrapper-src/main.go`, `wrapper-src/go.mod`, `wrapper-src/patches-archive-v2-v54/patch_v2.py`, `subagents2/code-phase2/PHASE1-2-MEASUREMENT.md`, `subagents2/code-phase2/V9-AUDIT-REFACTOR-REPORT.md`, `subagents2/stub-research/REPORT.md`.

## 6. Ghi chú bản trùng / đã cũ (canonical)

- **wrapper-src trong Temp là bản cũ v9.9**: hằng số `wrapperVersion = "v9.9-nocap"` trong `wrapper-src/main.go:311` của nguồn.
- **Canonical hiện tại là repo fccompile-wrapper/src v9.10**: hằng số `wrapperVersion = "v9.10-reggate"` trong `D:\Craftland Projects\_patch-sources\fccompile-wrapper\src\main.go:387`. **Không build/phát hành từ bản Temp `legacy-temp/wrapper-src/`** — bản này chỉ giữ để tra cứu lịch sử.
- So sánh từng file text (.go/.mod/.py) Temp wrapper-src vs repo fccompile-wrapper/src bằng SHA-256: giống hệt 11 file (`go.mod`, `stubgen.go`, `stubshadow.go` và 8 file `patches-archive-v2-v54/patch_v*.py`); khác nhau 4 file (`main.go` 19,630 vs 22,310 bytes; `serve.go` 39,476 vs 39,582 bytes; `merge.go` và `wire.go` cùng dung lượng nhưng khác hash); chỉ có ở Temp: 0 file; chỉ có ở repo: 6 file text (`main_test.go`, `merge_test.go`, `serve_test.go`, `stubgen_test.go`, `wire_test.go`, `verdict.go`).
- `patches-archive-v2-v54/*.py` có mặt trong cả hai bản (Temp lẫn repo canonical) và thuộc nhóm giống hệt — giữ thêm trong legacy-temp/ là dư thừa nhưng vô hại; nguồn canonical để sửa là repo.
- `wrapper-src-v8fresh-bak/` trong Temp là bản sao lưu cũ hơn nữa (v8fresh, có thêm merge2.go); text của nó cũng được chép vào `legacy-temp/wrapper-src-v8fresh-bak/` chỉ để tra cứu.
- `wrapper-test/projUi` (190,119,244 bytes) là bản copy toàn bộ một project để test; không lưu nguyên xi nữa — tái tạo bằng bootstrap_fixture.py (mục 7). Các file text lẻ của `wrapper-test/projFull`, `projT`, `release` và log `*.stdout.txt`/`*.stderr.txt` vẫn được giữ theo quy tắc lọc.
- `subagents2/editor-sandbox` (3,512,768,911 bytes) là bản copy của Studio — loại trừ toàn bộ, không phải nguồn patch.
- Exe/asar ở root và thư mục con (vd fccompile_wrapper.exe, fccompile_v9_backup*.exe trong code-phase2, app.asar các bản) bị loại theo *.exe/*.asar; exe canonical nằm trong repo (fccompile-wrapper/src/*.exe), không nằm trong legacy-temp/.

## 7. bootstrap_fixture.py — thay thế cho việc chép toàn bộ wrapper-test/projUi

File: `D:\Craftland Projects\_patch-sources\migration\bootstrap_fixture.py`

Cách dùng (PowerShell):

    python "D:\Craftland Projects\_patch-sources\migration\bootstrap_fixture.py" --template "<project dir>" --target "<dir>"            # mặc định: dry-run
    python "D:\Craftland Projects\_patch-sources\migration\bootstrap_fixture.py" --template "<project dir>" --target "<dir>" --dry-run     # chỉ in kế hoạch
    python "D:\Craftland Projects\_patch-sources\migration\bootstrap_fixture.py" --template "<project dir>" --target "<dir>" --execute     # chép thật

Hành vi:

- Sao chép `Assets/` + `Libraries/` + `fcconfig.json` từ --template sang --target; loại bỏ (prune) mọi thư mục tên `Cache`, `Temp`, `.git`, `graphify-out`, `tools`, `.codex` ở bất kỳ độ sâu nào.
- Tạo sẵn cấu trúc rỗng `Temp/UGCLanguage/editorGen/` và `Temp/UGCLanguage/compiled/` trong target (đúng cấu trúc sibling ở projUi gốc: Temp/UGCLanguage/{editorGen,compiled}).
- **Mặc định là dry-run**: không có --execute thì chỉ in kế hoạch và không ghi gì (--dry-run tường minh cũng tương đương; --dry-run và --execute xung đột lẫn nhau). Chặn target nằm trong template hoặc bao quanh template. Ép stdout/stderr sang UTF-8 để không crash trên console cp1252 với tên file không-ASCII.

Kết quả test dry-run với template `D:\Craftland Projects\PlantsVsZombiesFCC-ui-sync-qa` (2026-12-11, chỉ dry-run — không chép thật 161.22 MiB):

- Assets: 4,226 files, 127,026,312 bytes (121.14 MiB)
- Libraries: 8 files, 42,028,400 bytes (40.08 MiB)
- fcconfig.json: 1 file, 398 bytes (0.00 MiB)
- TOTAL: 4,235 files, 169,055,110 bytes (161.22 MiB), 301 directories to create
- Đã xác minh sau dry-run (cả khi ghi rõ --dry-run lẫn mặc định không cờ): thư mục target không được tạo, exit code 0.
- Đã test thêm đường --execute trên một template giả lập nhỏ tạo trong chính thư mục migration/ (Assets/Sub, Libraries, fcconfig.json kèm Cache/Temp/tools rác): chép đúng 4 file, prune đúng Assets/Cache, Temp/tools/.codex bị bỏ qua, tạo Temp/UGCLanguage/editorGen + compiled rỗng — mọi assertion đạt. Thư mục test giả lập đã được xoá sau kiểm chứng (chỉ xoá trong migration/, không đụng nguồn).

## 8. Kiểm chứng sau chép (verification)

- Đã mở đọc toàn bộ 821 file trong legacy-temp/ (đọc hết nội dung từng file): thành công 821, không đọc được 0.
- File >10 MiB lọt lưới: **0** (ngưỡng 10 MiB = 10,485,760 bytes). File lớn nhất trong đích: `profiles/heap-export-1.json` — 2,030,567 bytes (1.94 MiB) < 2 MiB.
- Vi phạm theo từng tiêu chí (tổng 0): *.asar/*.exe: 0; phần mở rộng ngoài danh sách: 0; ≥2 MiB: 0; chứa editor-sandbox: 0; chứa wrapper-test/projUi: 0; __pycache__/node_modules: 0; thư mục tự sinh gen*/localappdata-*/shadow-*/iso-*: 0.
- Đối chiếu SHA-256 từng file đích với file nguồn tương ứng: 821 file khớp, lệch hash 0, lệch dung lượng 0, thiếu file nguồn 0.
- Tổng đích đo trực tiếp lúc kiểm chứng: 66,726,098 bytes (63.63 MiB), 821 file — khớp báo cáo chép.

## 9. Đối chiếu nhiệm vụ

- [x] Kiểm kê dung lượng theo thư mục con chính (mục 3).
- [x] Chép chọn lọc sang legacy-temp/ đúng cấu trúc tương đối, chỉ file text <2 MiB thuộc danh sách cho phép, tổng <150MB (mục 2, 5).
- [x] Loại trừ và liệt kê kèm dung lượng + lý do: >10MB, *.asar, *.exe, editor-sandbox, gen*/localappdata-*/shadow-*/iso-*, __pycache__, node_modules (mục 4).
- [x] wrapper-test/projUi không chép toàn bộ; thay bằng bootstrap_fixture.py (mặc định dry-run, --execute mới chép thật, tạo sẵn Temp/UGCLanguage/editorGen + compiled rỗng) và đã test dry-run với template PlantsVsZombiesFCC-ui-sync-qa (mục 7).
- [x] MANIFEST này: cây thư mục đã chép kèm dung lượng, danh sách loại trừ kèm dung lượng + lý do, tổng Temp gốc vs phần đã di chuyển, ghi chú trùng/cũ (mục 1, 4, 5, 6).
- [x] Kiểm chứng: mọi file đích mở đọc được, không file nào >10MB lọt lưới — tự kiểm tra bằng script và ghi kết quả (mục 8).
- [x] Chỉ ghi trong _patch-sources\migration\; không xoá/sửa gì trong Temp hay project gốc, không chạy editor, không sửa bản cài.
