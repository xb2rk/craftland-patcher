# Kiểm thử tích hợp fccompile wrapper — `run_sandbox_suite.py` & `soak_test.py`

Bộ kiểm thử mới (thay thế vai trò của các script cũ `phase12_*.py` vốn hardcode
đường dẫn Temp và exe mặc định; các script cũ không bị sửa). Cả hai script:

- Không khởi động editor/Godot, không đụng bản cài live.
- Chỉ chạm fixture trong Temp và tự khôi phục mọi file đã chạm (backup nội dung
  + mtime trong bộ nhớ, khôi phục trong `finally` kể cả khi lỗi giữa chừng).
- Đọc cấu hình từ biến môi trường (CLI flag ghi đè biến môi trường).

## Cấu hình

| Biến môi trường | Mặc định | Ý nghĩa |
|---|---|---|
| `FCC_WRAPPER_EXE` | `<repo>/fccompile-wrapper/fccompile_wrapper.exe` (tính từ vị trí script: `tests/` → `fccompile-wrapper/`) | File exe wrapper cần chạy |
| `FCC_FIXTURE_DIR` | `<Temp>/opencode/craftland-perf/wrapper-test/projUi` nếu tồn tại | Thư mục project fixture (sandbox) |
| `FCC_TESTLOCAL` | `<Temp>/fcc-wrapper-tests-<pid>` | Thư mục cache test; được truyền làm `LOCALAPPDATA` cho wrapper (`craftland-fccompile-cache` + `shadow-log.jsonl` nằm trong này) |
| `FCC_REAL_EXE` (tùy chọn) | tìm theo thứ tự: cạnh fixture `../release/fccompile_external.real.exe`, rồi Temp workspace `wrapper-test/release/…` | Real compiler dùng để stage (xem mục dưới) |
| `FCC_EDITORGEN_GOOD` (tùy chọn) | tìm thư mục `editorGen-good` trong Temp workspace | Snapshot editorGen "tốt" để reset trước mỗi lượt chạy |

CLI tương ứng: `--wrapper`, `--fixture`, `--testlocal`, `--real-exe`,
`--editorGen-good`, `--timeout` (giây cho mỗi lượt wrapper, mặc định 900).
`soak_test.py` có thêm `--cycles` (mặc định 20) và `--seed` (mặc định 42).

### Vì sao có khâu "staging" real exe?

`main.go` của wrapper chỉ tìm real compiler **cạnh chính file exe wrapper**
(`fccompile_external.real.exe` hoặc `fccompile.exe` cùng thư mục). Bản
`fccompile_wrapper.exe` trong repo chưa có file kề bên này nên chạy trực tiếp
sẽ thoát mã 3 (`[fcwrap] real compiler missing: …`). Vì vậy, nếu wrapper
không có real exe kề bên, script tự copy wrapper + real exe (tìm qua
`FCC_REAL_EXE`/Temp workspace như trên) kèm các file stream kề real exe
(`.fcc`/`.json` — real compiler nạp `StdLibrary.fcc` từ thư mục chứa exe của
nó) vào `<FCC_TESTLOCAL>/staged-wrapper/` và chạy bản copy đó.
File gốc không bị sửa.
Nếu wrapper đã có real exe kề bên (ví dụ bản trong `wrapper-test/release/`)
thì chạy thẳng, không stage.

### editorGen-good chỉ là dữ liệu thử nghiệm

Thư mục `editorGen-good` dùng để reset `Temp/UGCLanguage/editorGen` của fixture
trước mỗi lượt chạy (đúng cơ chế của các script `phase12_*` cũ: xóa
`compiled/`, copy snapshot editorGen tốt vào, xóa `*.fcc` ở gốc project) chỉ là
**dữ liệu thử nghiệm đi kèm fixture trong Temp** — một bản chụp editorGen đã
sinh thành công để các lượt chạy đứng trên cùng nền. Nó không phải sản phẩm,
không thuộc repo và không có ý nghĩa vận hành thật. Nếu không tìm thấy,
script in cảnh báo và bỏ qua bước reset editorGen (vẫn xóa `compiled/`).

## Cách chạy

Yêu cầu: Windows, `python` có sẵn. Không cần Godot.

```powershell
cd "D:\Craftland Projects\_patch-sources\fccompile-wrapper\tests"

# Sandbox suite (exe trong repo; real exe được tìm/stage tự động)
$env:FCC_WRAPPER_EXE = "D:\Craftland Projects\_patch-sources\fccompile-wrapper\fccompile_wrapper.exe"
python .\run_sandbox_suite.py

# Soak đầy đủ 20 chu kỳ
python .\soak_test.py

# Soak rút gọn để kiểm tra nhanh (3 chu kỳ đầu)
python .\soak_test.py --cycles 3

# Chỉ xem tùy chọn
python .\run_sandbox_suite.py --help
python .\soak_test.py --help
```

Mã thoát: `0` khi mọi bước/chu kỳ đạt kỳ vọng; `1` khi có bước lệch kỳ vọng;
`2` khi lỗi tiền kiểm (preflight: thiếu wrapper/fixture/target…).
Mỗi bước in một dòng bảng `tên | exit | wall | verdict (shadow-log) |
PASS/FAIL | kỳ vọng`, cuối chương trình in tổng kết. Verdict được đọc từ dòng
mới cuối cùng của `<FCC_TESTLOCAL>/craftland-fccompile-cache/shadow-log.jsonl`
`<none>` nghĩa là lượt đó không ghi dòng shadow-log mới nào.

> Lưu ý về verdict `PASS` của bước sửa `.fcg`: merge-serve ghép ID giữa
> snapshot và generation biên dịch cách ly bằng cách so khớp **tên**, mà
> compiler cấp ID theo từng generation nên việc ghép có lúc đạt (`PASS`)
> có lúc lệch (`fallback-pair-name-mismatch`, `fallback-manifest-items-changed`…)
> giữa các lần chạy — quan sát thực tế: cùng kịch bản, một lần PASS sau 3,4s,
> lần khác fallback full-compile sau 38s. Fallback là hành vi an toàn đúng
> thiết kế (kết quả biên dịch vẫn đúng), nên suite khẳng định "exit 0 +
> verdict PASS hoặc `fallback-*` + graph đã sửa có trong manifest" cho các
> bước sửa `.fcg` thường; điều kiện cứng PASS/HIT + có trong manifest vẫn
> giữ nguyên cho bước thêm file mới (bước 5).
>
> Lưu ý verdict: bước "chạm .prefab" thường cho verdict `<none>`. Lý do: cổng
> registration (RegHash thay đổi khi .prefab đổi) chặn cả HIT lẫn merge ngay
> từ đầu nên không có dòng verdict nào được ghi; sau đó wrapper full-compile
> và lưu snapshot với RegHash mới. Script vì vậy xác nhận full-compile bằng:
> exit 0 + verdict không phải PASS/HIT + RegHash trong cache thay đổi.

## Kịch bản của `run_sandbox_suite.py`

Chạy tuần tự trên fixture sandbox (trước mỗi lượt đều reset `compiled/` +
editorGen từ `editorGen-good` nếu có):

| # | Bước | Kỳ vọng |
|---|---|---|
| 1 | `baseline` — chạy trên fixture nguyên trạng | exit 0; verdict `baseline-stored` (cache mới) hoặc `fallback-nochange`/`HIT` (cache dùng lại) |
| 2 | `edit-fcg` — thêm comment vào `Client_ZombieVisual.fcg` | exit 0; verdict `PASS` (merge-serve) là lý tưởng — `fallback-*` an toàn cũng chấp nhận (xem lưu ý về tính không xác định ở trên); file đã sửa phải có trong `compiled/ScriptManifest.json` |
| 3 | `touch-prefab` — thêm một ký tự xuống dòng vào đuôi một file `.prefab` | exit 0; **full compile** (verdict không phải PASS/HIT, RegHash đổi; thường là `<none>`) |
| 4 | `edit-fcg-again` — thêm comment vào `Server_UIChangelog.fcg` | exit 0; như bước 2 (`PASS` lý tưởng, `fallback-*` an toàn chấp nhận, graph trong manifest) |
| 5 | `add-new-fcg` — clone `Server_GardenInteractionTrigger.fcg` thành file mới (đổi tên graph theo tên file) | exit 0; verdict `PASS`/`HIT` **và** file clone có trong `compiled/ScriptManifest.json` (`GraphID2Path`) |
| 6 | `delete-clone` — xóa file clone | exit 0; verdict `fallback-*` (fallback an toàn → full compile) **hoặc** `HIT`: xóa clone đưa cây file về đúng trạng thái bước 4 nên exact-key HIT trong cùng phiên là kết quả an toàn tương đương |
| 7 | `syntax-error` — phá cú pháp trong `Client_ZombieVisual.fcg` (dòng `import` hỏng + câu lệnh rác ngay sau dòng `graph … {`; phá import để cả đường stub lẫn full compile đều phải lỗi) | exit ≠ 0 |
| 8 | `after-syntax-restore` — khôi phục file ở bước 7 rồi chạy lại | exit 0; verdict thuộc tập cho phép, hoặc full compile không ghi shadow-log (`<none>` kèm RegHash thay đổi như bước 3) |

Mọi file fixture bị chạm (`.fcg` đã sửa, `.prefab`, file clone tạo thêm) đều
được backup trước khi chạm và khôi phục nguyên trạng (nội dung + mtime) trong
`finally`, kể cả khi một bước lỗi giữa chừng.

## Kịch bản của `soak_test.py`

`--cycles` chu kỳ (mặc định 20), seed cố định 42 (`--seed`). Mỗi chu kỳ chọn
một thao tác ngẫu nhiên từ thực đơn rồi chạy wrapper (reset editorGen trước
mỗi lượt như sandbox suite):

| Thao tác | Điều kiện | Ghi chú |
|---|---|---|
| `comment` | luôn có | Thêm một dòng comment vào một `.fcg` ngẫu nhiên trong danh sách cố định `Client_ZombieVisual` / `Server_UIChangelog` / `PlantStats` (chỉ tính file tồn tại trong fixture) |
| `prefab` | tối đa 2 lần trong toàn bộ soak | Thêm ký tự xuống dòng vào đuôi một `.prefab` → full compile qua cổng registration |
| `create_clone` | khi chưa có clone | Clone một `.fcg` sẵn có, đổi tên graph |
| `delete_clone` | tối đa 1 lần | Xóa clone → fallback full compile |

Giới hạn full compile: 1 baseline + tối đa 2 prefab + tối đa 1 delete ≤ 4 lần,
nên tổng thời gian kỳ vọng < 10 phút. Mỗi chu kỳ khẳng định exit == 0 và
verdict thuộc `{HIT, PASS, baseline-stored, fallback-*}`; riêng chu kỳ
`prefab` được chấp nhận thêm dạng `<none>` **kèm** RegHash thay đổi (full
compile không ghi shadow-log, xem lưu ý verdict ở trên) — đây là ngoại lệ có
ghi rõ trong đầu ra. Soak dừng ngay ở chu kỳ lỗi đầu tiên (fail-fast), vẫn
khôi phục fixture. Cuối chương trình in phân bố verdict và thời lượng từng
chu kỳ. Dùng `--cycles 3` để chạy thử nhanh vài chu kỳ đầu.

## Tạo fixture sandbox

Fixture được tạo bằng script của repo gốc (đường dẫn tương đối tính từ thư
mục này):

```
..\..\fixtures\bootstrap_fixture.py
```

tức `fccompile-wrapper/tests/` → `<repo>/fixtures/bootstrap_fixture.py`.
Script đó copy `Assets/`, `Libraries/`, `fcconfig.json` từ một project mẫu
vào thư mục đích và tạo cấu trúc rỗng `Temp/UGCLanguage/editorGen/` +
`Temp/UGCLanguage/compiled/`. Mặc định là dry-run (chỉ in kế hoạch); thêm
`--execute` mới ghi thật:

```powershell
# Xem kế hoạch (dry-run)
python ..\..\fixtures\bootstrap_fixture.py --template "<project-mau>" --target "<Temp>\opencode\craftland-perf\wrapper-test\projUi"

# Ghi thật
python ..\..\fixtures\bootstrap_fixture.py --template "<project-mau>" --target "<Temp>\opencode\craftland-perf\wrapper-test\projUi" --execute
```

`bootstrap_fixture.py` tạo `Temp/` rỗng nên chưa có dữ liệu editorGen: nếu
muốn reset editorGen trước mỗi lượt như các script cũ, hãy đặt một thư mục
`editorGen-good` cạnh fixture (hoặc trỏ `FCC_EDITORGEN_GOOD`); thiếu nó script
vẫn chạy được (có cảnh báo) nhưng một số kỳ vọng verdict có thể lệch. Fixture
mặc định của bộ test này là
`<Temp>/opencode/craftland-perf/wrapper-test/projUi` (đặt qua
`FCC_FIXTURE_DIR` nếu muốn dùng fixture khác).