# ⛔ ARCHIVED — v1 đóng băng, KHÔNG sửa/phát triển thêm

> Thư mục này là wrapper v1 tại tag **`v1.0.22`** (đã có trên GitHub). Chỉ dùng cho rollback và tái tạo binary cũ (`scripts/verify_all.py --legacy`); mọi phát triển nằm ở [`../../wrapper/`](../../wrapper/README.md). Đừng sửa code ở đây — sửa sẽ làm lệch SHA tái tạo so với manifest `releases/v1.0.22.json`.

# fccompile-wrapper — wrapper biên dịch incremental cho Craftland Studio

Wrapper Go (module `fcwrap`, package main) đứng tại vị trí `fccompile_external.exe` của editor: chặn cuộc gọi biên dịch, trả lời bằng snapshot/merge khi đủ điều kiện an toàn, còn lại delegate compiler thật (`fccompile_external.real.exe`, fallback `fccompile.exe`; thiếu cả hai → exit 3). Kiến trúc và các chốt an toàn xem [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md); điểm giòn khi compiler đổi protocol và các nghi ngờ bug đã ghi nhận xem [REFACTOR-NOTES.md](REFACTOR-NOTES.md).

> Lưu ý đường dẫn: source Go nằm **trực tiếp** trong thư mục này (`fccompile-wrapper/main.go`, `serve.go`, `merge.go`, `stubgen.go`, `stubshadow.go`, `wire.go`, `verdict.go` + các `*_test.go`, `go.mod`). [README gốc](../README.md) còn ghi `fccompile-wrapper/src` là mô tả của giai đoạn trước khi phẳng hoá thư mục — khi làm theo tài liệu này, dùng đường dẫn thực tế trên còn hiệu lực.

## Build

Cần Go toolchain (đợt refactor dùng Go 1.27.5, `go.mod` khai `go 1.27.5`) trên Windows:

```powershell
cd "D:\Craftland Projects\_patch-sources\fccompile-wrapper"
gofmt -l .
go vet ./...
go build -trimpath -ldflags '-s -w' -o fccompile_wrapper.exe .
```

Build kèm tem phiên bản qua `-X`:

```powershell
go build -trimpath -ldflags '-s -w -X main.wrapperVersion=v9.10-reggate' -o fccompile_wrapper.exe .
```

⚠️ **Điểm cần xác minh trước khi dùng `-X`**: trong `main.go`, `wrapperVersion` hiện được khai là `const` (`const wrapperVersion = "v9.10-reggate"`), mà `-ldflags -X` chỉ ghi lên **biến string**, không ghi lên const. Với khai báo const như hiện tại, cờ `-X main.wrapperVersion=...` không có tác dụng đổi chuỗi được ghi vào shadow-log. Muốn tem phiên bản bằng `-X` phải đổi khai báo thành `var` trước (đây là thay đổi source, ngoài phạm vi đợt tài liệu này) — hoặc sửa trực tiếp giá trị literal của const rồi build lại.

Quy ước đặt tên đầu ra theo đợt refactor: build thử/chưa được duyệt cài đặt ra `*.refactored.exe` (ví dụ `fccompile_wrapper.refactored.exe`, SHA256 `25917d62...` là bản refactor behavior-preserving hiện đang cài live tại thời điểm viết). Chỉ khi được yêu cầu cài live mới build/ghi đè `fccompile_wrapper.exe` canonical và chép sang thư mục đích.

Mã nguồn canonical trước refactor (`c52e9a6f176e89a47137360f1dcbf36738569163387f0911c2fbfdb5664df293`) được giữ nguyên hash làm mốc đối chiếu; `wrapperVersion` hiện tại vẫn là `v9.10-reggate` ở cả hai bản (refactor không đổi phiên bản, env var, layout snapshot hay bất kỳ chuỗi verdict nào).

## Test

Unit test hàm thuần — không cần compiler thật hay editor:

```powershell
cd "D:\Craftland Projects\_patch-sources\fccompile-wrapper"
go test ./...            # hoặc: go test -v ./...  /  go test -run TestNormMemberID -v .
```

| File | Test | Phủ |
|---|---|---|
| `merge_test.go` | `TestNormMemberID` | Bỏ `:line:col`; không bỏ khi thiếu/sai một nửa; path Windows `C:/…`; chỉ bỏ đúng cặp cuối |
| `main_test.go` | `TestDiffHashes` | modified/added/deleted + thứ tự sort + rỗng |
| `main_test.go` | `TestRegistrationSuffix` | Fixture JSON: suffix bắt đầu bằng `_`/đứt giữa ở `.`, không có prefix, thiếu file, "first occurrence wins" |
| `main_test.go` | `TestRegFingerprintExtFiltering` | Temp dir: đổi `.png`/`.txt`/`.mp3`/`.fcg` không đổi fingerprint; đổi `.prefab` hoặc thêm `.PREFAB` thì đổi |
| `main_test.go` | `TestNormalizedContractHashStable` | Đổi comment/whitespace không đổi hash; đổi nội dung thì đổi; thiếu file → `""` |
| `serve_test.go` | `TestClosureBFS` | Manifest mẫu: cycle, đỉnh lạ làm lá, phần tử Scripts không-phải-string bị bỏ, manifest rỗng/nil |
| `stubgen_test.go` | `TestStripComments` | Line/block comment; giữ số newline; giữ `//` và `/* */` trong string literal kể cả sau escape-quote; comment dở tới EOF |
| `wire_test.go` | `TestWireRoundtrip`, `TestWireEmptyMsg` | Tự dựng Msg (Graph→Rule→FuncCaller→VarValue gồm KVar/KStr/KPacked/KFixed/KOpaque + 1 unknown field): encode→decode cấu trúc đệ quy, re-encode byte-identical, wrap/unwrap blob |

Kết quả tại thời điểm refactor (2026-12-11): `gofmt -l .` sạch, `go vet ./...` pass, `go test ./...` pass toàn bộ. Lưu ý editor không được chạy trong các đợt kiểm chứng này; kiểm chứng end-to-end với compiler thật thuộc bước cài thử riêng.

## Sandbox suite — chạy kiểm chứng hành vi với compiler thật

Bộ script Python trong `tests/` (`phase12_nocaptest.py`, `phase12_newfile4.py`, `phase12_bodyprobe2.py`, `phase12_bigprobe.py`) là các bộ kiểm chứng sandbox cuối (nocap nhiều-file, newfile, bodyprobe, bigprobe). Cách chạy:

```powershell
cd "D:\Craftland Projects\_patch-sources"
python fixtures\bootstrap_fixture.py          # lần đầu trên máy sạch: xem --help trước
python fccompile-wrapper\tests\phase12_nocaptest.py
python fccompile-wrapper\tests\phase12_newfile4.py
```

Các điểm phải biết trước khi chạy:

- Script **trỏ cứng** tới fixture sandbox trong Temp (`wrapper-test/projUi` và thư mục `release` cạnh nó, cache riêng theo từng đợt dưới `%LOCALAPPDATA%`-tương-đương của sandbox) — cần dựng lại fixture đó nếu Temp đã bị dọn. `fixtures/bootstrap_fixture.py` tạo fixture tối thiểu từ một template project (chỉ chép `Assets/`, `Libraries/`, `fcconfig.json`, tạo rỗng `Temp/UGCLanguage/editorGen` + `compiled`); mặc định dry-run, `--execute` mới chép thật.
- Script tự chép binary ứng viên vào `release/fccompile_external.exe` của sandbox và in SHA256 lên đầu log — kiểm tra dòng `sandbox wrapper sha:` để chắc chắn đang chạy đúng binary vừa build.
- Mỗi script chạy một ma trận kịch bản (baseline → sửa comment → sửa thân hàm → thêm file mới…) và chấm verdict trong `shadow-log.jsonl` của sandbox. Tiêu chí PASS cụ thể lấy từ các bảng sandbox mục 16–19 của [đo lường](../docs/measurements/PHASE1-2-MEASUREMENT.md) (ví dụ nocap: sửa 15 file đồng thời PASS stub wall ~8,7s).

Sandbox suite là điều kiện bắt buộc trước khi cài live (xem [UPDATE-COMPILER bước 5](../docs/UPDATE-COMPILER.md)); unit test ở mục trên không thay thế được nó.

## Cài live / rollback

Repo **không có script cài đặt riêng** cho wrapper (thư mục `scripts/` ở gốc repo đang rỗng tại thời điểm viết tài liệu này). Quy trình cài/rollback là thủ công theo [README gốc mục Cài đặt/rollback](../README.md), tóm tắt đúng nguyên văn để tránh lạc đường dẫn:

1. Đóng Studio. Tính hash bản đang cài và bản ứng viên, ghi lại cả hai.
2. **Park** bản cũ: đổi tên `fccompile_external.exe` thành `fccompile_external_vNN.exe` trong thư mục `release` (ví dụ các mốc đã park: `fccompile_external_v97.exe` `80091be4...`, `fccompile_external_v910a.exe`, `fccompile_external_v94.exe`, ...). Không xoá bản park — nó là đường lui.
3. Chép binary mới đè lên `fccompile_external.exe` trong cùng thư mục `release`, cạnh `fccompile_external.real.exe` (wrapper tìm compiler thật cạnh chính nó).
4. `Get-FileHash` lại file vừa cài — phải bằng hash ứng viên đã ghi ở bước 1.
5. Mở project, Run, đối chiếu log FE (`%APPDATA%/FE/logs`) và shadow-log theo [TROUBLESHOOTING](../docs/TROUBLESHOOTING.md). Trước lần Run đầu sau khi cài asar mới cũng phải qua cổng suffix trong [acceptance/RUNBOOK.md](../asar-patches/acceptance/RUNBOOK.md).

**Rollback**: đóng Studio, chép lại file park `fccompile_external_vNN.exe` đè lên `fccompile_external.exe`, xác nhận hash bằng giá trị đã ghi lúc park. Nếu muốn về trạng thái compiler-thật-tạm-dừng (như đợt trước v9.10-reggate), park wrapper và chép `fccompile_external.real.exe` thành `fccompile_external.exe`.

Cài/rollback chỉ thực hiện khi được duyệt riêng từng đợt — build thử không đồng nghĩa được cài.

Sau cập nhật lớn (đặc biệt khi compiler thật đổi bản), cân nhắc xoá cache wrapper `%LOCALAPPDATA%\craftland-fccompile-cache` để lượt đầu là baseline sạch (cổng `egenFingerprint` đã chặn phần lớn trường hợp merge xuyên generation, xem [UPDATE-COMPILER bước 4](../docs/UPDATE-COMPILER.md)).

## Biến môi trường (FCC_*)

Đọc trực tiếp từ source (`os.Getenv` trong `main.go`/`serve.go`/`stubshadow.go`):

| Env var | Giá trị | Ý nghĩa |
|---|---|---|
| `FCC_WRAPPER_DEBUG` | bất kỳ giá trị khác rỗng | Bật `logf` (log chẩn đoán của wrapper ra stderr của chính wrapper, gồm cả dòng retry `stream error (attempt N failed); waiting, re-preparing, retrying`). Mặc định tắt |
| `FCC_STUB_SERVE` | `0` để **tắt**; mọi giá trị khác (kể cả không đặt) | Đường stub-serve chính. Mặc định bật ([ADR-002](../docs/decisions/ADR-002-stub-serve-default.md)); đặt `0` để đường merge chỉ dùng full-iso dự phòng — hữu ích khi khoanh vùng nghi ngờ chất lượng stub |
| `FCC_STUB_SHADOW` | `1` để bật | Probe shadow sau isolated-compile thành công: chạy thêm một lượt biên dịch stub và tự kiểm tra canonical stub-iso vs full-iso (không serve kết quả stub, không cập nhật thống kê từ mẫu stub). Mặc định tắt |

Hợp đồng ngoài không đổi của wrapper (đừng đổi khi sửa tiếp):

- Cache root: `%LocalAppData%\craftland-fccompile-cache` (qua `os.UserCacheDir`), fallback `<exeDir>/.fc-cache`. Layout mỗi thư mục theo-key: `compiled/`, `editorGen/`, `stdout.bin`, `stderr.bin`, `hashes.json`, `meta.json` (gồm `RegHash`), `contracts-normalized.json`; staging `<key>.stage` → rename; khoá `.lock`; log `shadow-log.jsonl`.
- Compiler thật tìm cạnh wrapper: `fccompile_external.real.exe`, fallback `fccompile.exe`; thiếu cả hai → exit 3.
- Chuỗi verdict trong `verdict.go` là hợp đồng ngoài với log (xem mục 3c của [ARCHITECTURE](../docs/ARCHITECTURE.md)).

## Cấu trúc source

| File | Vai trò |
|---|---|
| `main.go` | Entry `run()`: parse args, delegate khi thiếu `-i/-o/-e/-s`, cache key/hash đầu vào, khoá `.lock`, điều phối HIT → MERGE-SERVE → FULL, store/load snapshot, các chốt nguyên thuỷ (`symbolBad`, registration gate, contract hash), `prepRoot` |
| `serve.go` | `tryMergeServe` (điều kiện đủ để merge, tính closure, thử stub-serve rồi isolated-compile), `mergeFromIso`, các index theo tên (enum/prop/event), `closureBFS`, `importedGIDs`, `findBlobKind` |
| `merge.go` | `GenMaps` theo generation, paired walk `collectPairs` (gồm field-17 prop/event), `normMemberID`, `transformGraph`, `interfaceSetsEqual` |
| `stubgen.go` | `stripComments` (bảo toàn newline + string literal), `makeStubGen` (sinh stub giữ signature, pad dòng cho member) |
| `stubshadow.go` | Chuẩn hoá graph để so sánh (`canonGraphStr`…), `stageAndCompileStub`, probe shadow `runStubShadow`, đường stub-serve chính `tryStubServeAttempt`/`stubServeEnabled` |
| `wire.go` | Lớp protobuf wire tự viết, bảng `Schemas`, `decodeMsg`/`encodeMsg`, `unwrapBlob`/`wrapBlob` (field 2 ContentData) |
| `verdict.go` | Hằng cho mọi chuỗi verdict ghi vào shadow-log (giá trị giữ nguyên từng ký tự) |
| `patches-archive-v2-v54/` (ghi trong REFACTOR-NOTES là thư mục lưu trữ) | Các script vá Python lịch sử v2–v5.4, không thuộc build Go |

Chi tiết luồng `run()` ba tầng, điểm giòn và các nghi ngờ bug đã ghi nhận (không sửa trong đợt refactor behavior-preserving): [REFACTOR-NOTES.md](REFACTOR-NOTES.md).