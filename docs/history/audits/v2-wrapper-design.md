> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Thiết kế wrapper v2 — phân rã module, gate pipeline dạng dữ liệu, fingerprint index, snapshot store v2, shadow parity

Ngày: 2026-12-11. Phạm vi: **chỉ wrapper Go** (`wrapper/`). Tài liệu này là research + design, không thay đổi code.
Baseline đã kiểm chứng khi viết: HEAD `f4352d8` (release v1.0.16, canonical symbol hashing cho RegHash), working tree sạch.
Lưu ý baseline: brief ban đầu nhắc v1.0.15; trong lúc nghiên cứu, parent session đã commit v1.0.16 (thêm `symbolCanonicalHash`/`canonicalizeValue`, `main.go:304`/`main.go:322`, và đổi dòng symbol trong `regFingerprint`). Mọi số dòng dưới đây là theo HEAD `f4352d8`; nếu HEAD đổi trước khi triển khai, phải re-verify số dòng và — quan trọng hơn — **đóng băng thuật toán RegHash** trước khi bắt đầu shadow parity (xem mục 6), vì RegHash là đầu vào của gate `regInputOK` và được lưu trong `Meta.RegHash`.

## 0. Hiện trạng đã kiểm chứng (evidence)

Đo trực tiếp trên repo lúc viết (không lấy lại số từ audit cũ):

| Hạng mục | Số liệu hiện tại | Evidence |
|---|---|---|
| Tổng Go (không tính test) | main 1295, serve 1413, merge 859, stubgen 731, stubshadow 471, wire 355, schemas 149, config 85, verdict 58 dòng | đếm file |
| Hàm dài nhất | `mergeFromIso` 710 dòng (`serve.go:704`–`serve.go:1413`), `transformGraph` ~348 (`merge.go:491`), `collectPairs` ~307 (`merge.go:139`), `makeStubGen` ~300 (`stubgen.go:431`), `run()` ~273 (`main.go:1020`–`main.go:1292`), `tryMergeServe` ~219 (`serve.go:373`) | audit 2026-12-11 ghi main 1113 dòng/`run` 239 dòng — nay đã tăng do các vá symbol-bad §41–§46 |
| Test coverage | **15.4% statements** (`go test -cover -count=1 ./...`), audit cũ ghi 12.5% | thư mục `wrapper/` |
| `logShadow` call site | 13 chỗ gọi + 1 định nghĩa (`main.go:961`) | grep: `main.go:819,1098,1106,1182,1223,1230,1245,1253,1274,1276,1278,1280,1287` |
| Verdict strings | 44 hằng trong `verdict.go:15`–`verdict.go:58` + 2 họ tiền tố `fallback-manifest-*` / `fallback-transform-*` | `verdict.go:8`–`verdict.go:13` |

Các điểm đau đã xác nhận trong code hiện tại (đây là cơ sở cho các mục 1–5):

1. **`run()` ôm cả 4 việc**: parse args/delegate (`main.go:1035` pattern `valueFlags`, delegate khi `-h/-ver/-agent/-session/-elog`/thiếu giá trị/flag lạ/positional, `main.go:1072`), tính key, HIT serve (toàn bộ khối trong `run`, ghi `HIT` ở `main.go:1182`), merge-eligibility, full-compile + chọn verdict cuối (`main.go:1274`–`main.go:1287`). Audit P1 đã đề xuất tách `serveHit(...)`; chưa làm.
2. **Tính lại fingerprint nhiều lần trong một spawn**: `regInputOK` (tính `regFingerprint`: walk Assets + đọc/canonicalize symbol) được gọi ở HIT gate (`main.go:1134` reason `hit:reggate`), merge gate (`main.go:1207`), và lặp lại trong `tryMergeServe` (`serve.go:396`); `egenFingerprint` tính cho snapshot và hiện tại ở HIT `sameGen`, rồi lại cho prev và hiện tại ở merge gate. Mỗi lần tính đều re-hash toàn bộ `.fcc` của thư mục. Không có lỗi đúng/sai — chỉ lãng phí, và làm gate trace khó đọc.
3. **Bốn lần quét assemblies độc lập cho cùng một generation**: `genMaps` (`merge.go:85`), `propNameIndex` (`serve.go:268`), `propIndexByID` (`serve.go:321`), `eventIndexByID` (`serve.go:347`) — mỗi hàm `ReadDir` + decode mọi `.fccb`. `mergeFromIso` gọi cả bốn cho iso và prev (8 lượt quét) trước khi vào paired walk.
4. **Logic repl-space (field 17) có 3 bản sao**: inline trong `collectPairs` (`merge.go:268`), inline trong `transformGraph` (`merge.go:703`), và hàm riêng `replSpaceOfFunc` (`stubshadow.go:162`). Ba bản hiện giống nhau (prop nếu tên chứa `ReplicationData`, event nếu chứa `DispatchEventToEntity`/`BroadcastCustomEvent`, theo đúng thứ tự đó) — nhưng ngày chúng lệch nhau chính là ngày transform và collectPairs không còn đối xứng.
5. **Hai cách resolve đường dẫn compiler thật**: `run()` tự resolve `exeDir/fccompile_external.real.exe` rồi fallback `fccompile.exe` (đầu `main.go:1020`), trong khi `realExePath()` (`serve.go:18`) làm việc tương tự ở chỗ khác. Hai logic này có thể lệch nhau âm thầm (một chỗ stat primary rồi mới chọn fallback).
6. **Hai implementation staging iso-compile gần như trùng**: staging full-iso nằm trong `tryMergeServe` sau `serve.go:468` (đo `isoSec` ở `serve.go:565`), staging stub nằm trong `stageAndCompileStub` (`stubshadow.go:289`). Phần dùng chung thực sự chỉ là `prepRoot`/`cleanRoot` (`main.go:555`/`main.go:588`).
7. **Hàm chết**: `regGateOK` (`main.go:478`) không có caller nào (grep chỉ thấy định nghĩa) — nó bị thay bởi cặp `regInputOK` + `registrationRemapBlocked` trong `run()`. Tiền tố `fallback-transform-` (`serve.go:478`, `verdict.go:8`) hiện **không có producer**: không verdict hằng nào bắt đầu bằng nó; nhánh semantic-skip vẫn giữ tiền tố này như dự phòng.
8. **`wrapperVersion` mặc định trong source là `"v9.10-reggate"`** (`config.go:85`), giá trị thật (v1.0.16) chỉ đúng khi build bằng `-ldflags -X`. Bất kỳ so sánh shadow nào theo trường `wrapper` phải ý thức điều này.
9. **`pruneOldSnapshots` quét toàn cục và xóa mọi thư mục `.stage`/`.old-*` ở cache root** (`main.go:896` định nghĩa), trong khi từ v1.0.15 lock đã là per-project (khác project chạy song song được). Hệ quả: project A store snapshot có thể xóa thư mục `.stage` đang dở của project B → B rename thất bại → `store-failed` (có retry 500ms ở `main.go:811` nên thường tự lành lần hai). Đây là bug có sẵn cần sửa ở bước store v2 (mục 5), không phải chuyện của mục 1.
10. **Sandbox scripts còn phụ thuộc đường dẫn Temp tuyệt đối**: `phase12_*.py`/`remap_test.py` hardcode `BASE="C:/Users/hoangtuan.ngo_ctv/AppData/Local/Temp/opencode/craftland-perf"` (vd `tests/remap_test.py:4`), `run_sandbox_suite.py:75` suy ra từ `tempfile.gettempdir()`. Audit P2-9 đã ghi nhận; parity test của v2 (mục 4, 6) phải chạy được bằng biến môi trường (đề xuất `FCC_SANDBOX_BASE` như audit đã nêu) thì mới portable.

Hợp đồng bất biến (không mục nào dưới đây được phá vỡ):

- **Verdict strings** trong `verdict.go` và các `gateReasons` dạng `hit:*`/`merge:*` trong `run()` (`main.go:1126`–`main.go:1207`): giữ nguyên từng ký tự, kể cả verdict đôi-record `store-failed` được ghi thêm bên trong `storeSnapshot` (`main.go:819`) *trước* verdict chính của đường đi.
- **Cache key inputs**: `computeKey` (`main.go:207`) gồm cwd, toàn bộ args nối bằng byte `\0`, hash các `Libraries/*.library` đã sort, hash `fcconfig.json`, và các input hash đã sort theo `in:<rel>:<hash>`. Đổi thuật toán này = đổi toàn bộ keyspace = mọi snapshot cũ mất tác dụng (chấp nhận được nếu chủ ý, nhưng không bao giờ đổi âm thầm).
- **Gate semantics và thứ tự**: kể cả những điểm "quirk" — hash tính *trước* khi lấy lock nhưng verdict `hash-incomplete` chỉ xét *sau* lock (`main.go:1098` lock-timeout có ưu tiên hơn `main.go:1106` hash-incomplete); entry symbol-wait 6s nằm sau lock+hash, trước HIT gates (`main.go:1116`); post-compile recheck chỉ 2s (`main.go:1266`, theo §46 measurement — editor ghi symbol *sau* khi compiler thoát nên chờ lâu vô dụng); snapshot bad-symbol vẫn được store và HIT-serve có điều kiện qua `snapSymbolServeOK` (`main.go:494`).
- **ADR-004 (audit §5): không cache RAM nội dung file project.** Mọi "index" ở mục 3 chỉ lưu `(size, mtime, sha256)` trên đĩa — không lưu nội dung, không giữ qua process. Cần ghi rõ trong review ADR nếu ai đó diễn giải rộng hơn.
- **Mọi sai sót đều fallback về full-compile/đường gốc** (nguyên tắc 3 của v2-migration-plan): gate nào không chắc → không serve. Đây là bất biến quan trọng nhất; mọi tối ưu (mục 3, 4) chỉ được phép làm *chậm lại* hoặc *từ chối serve*, không được làm *serve sai*.

## 1. Phân rã module đích

### 1.1 Nguyên tắc cấu trúc

- **Giữ một binary, một `package main`, file-per-module.** Module hiện tại (`go.mod` ở `wrapper/`) là package đơn; tách subpackage `internal/discover`… sẽ bắt buộc export gần như toàn bộ (`Msg`, `GenMaps`, `Meta`, …) và tạo churn import lớn so với giá trị. Thay vào đó: mỗi module đích là một file (hoặc cụm 2 file cùng tiền tố) trong `package main`, giao tiếp qua các struct giá trị trong `main.go` (`Invocation`, `Ctx`, `Decision`). Khi nào binary cần được tái dùng như library thì mới tách subpackage.
- **Ba mặt phân cách duy nhất**: (a) `discover` biến `os.Args`+cwd thành `Invocation` đã validate (hoặc quyết định delegate); (b) `gates` biến `Invocation`+fingerprint+snapshot-metadata thành `Decision` (thuần dữ liệu, không side-effect); (c) `serve`/`runner`/`store` thực thi `Decision`. `run()` đích chỉ còn là orchestration mỏng nối ba mặt này — đây cũng là seam để shadow mode (mục 6) chạy `gates` của v2 mà không thực thi.
- **Xóa global ngầm**: `runStartTime`/`lockWaitMs` (`main.go:955`/`main.go:958`, chỉ `run()` ghi, `logShadow` đọc — audit P1-6) chuyển vào `Ctx{Start time.Time, LockWaitMs int64}` truyền tường minh. Đây là thay đổi nội bộ không đổi record format.
- **Sleep/timeout qua seam**: các hằng chờ hiện hardcode rải rác (`time.Sleep(700ms)` retry hash trong `run()`, backoff `1s/2.5s` trong `fullCompile` `main.go:636`, `500ms` retry trong `storeSnapshot` `main.go:811`, timeout trong `config.go:50`–`config.go:55`). Giá trị mặc định không đổi; đưa vào `Ctx{Now, Sleep}` + trường config của runner để test không phải chờ thật (audit P0-2). Đây là điều kiện tiên quyết để viết edge-test cho gate mà không cần fake-clock hack.
- **`Runner` là interface** (`Compile(args, dir) (exit, stdout, stderr, err)`, tương đương `delegateCapture` `main.go:600`): cho phép fake compiler trong Go test (đúng chiến lược test của v2-migration-plan: exe giả sinh output xác định theo kịch bản), thay vì chỉ test qua sandbox Python+compiler thật.

### 1.2 Bảng mapping: code hiện tại → module đích

| Module đích (file) | Tiếp nhận từ hiện tại | Ghi chú |
|---|---|---|
| `discover.go` | Parse args trong `run()` (`valueFlags` `main.go:1035`, delegate rules, thiếu `-i/-o/-e/-s` → delegate `main.go:1072`); resolve real-exe ở đầu `run()` **và** `realExePath` (`serve.go:18`) — **gộp làm một**; resolve `cacheRoot` (`FCC_CACHE_DIR` → `UserCacheDir/craftland-fccompile-cache` → `.fc-cache`, ngay trước `main.go:1085`) | Output: `Invocation{Args, Vals, HasFlags, Delegate bool, Cwd, InDirs, OutAbs, EgenAbs, RealExe, CacheRoot}`. Delegate là quyết định dữ liệu, không gọi compiler ngay. Test bảng quyết định delegate bằng table-test thuần. |
| `fingerprint.go` | `hashFileHex` (`main.go:39`), `compilerHashOf`+cache in-memory (`main.go:64`), `fileHashes` (`main.go:178`), `computeKey` (`main.go:207`), `egenFingerprint` (`main.go:244`), `registrationSuffix` (`main.go:272`), `symbolCanonicalHash`+`canonicalizeValue` (`main.go:304`/`main.go:322`), `normalizeSymbolBytes` (`main.go:349`), `regFingerprint` (`main.go:373`), `normalizedContractHash(es)` (`main.go:753`/`main.go:764`) | Thêm memo trong-spawn ở `Ctx` (xem 1.3) và index bền vững (mục 3) nằm trong `fpindex.go` cùng module. |
| `gates.go` (+ dữ liệu pipeline ở `gatepipe.go`) | `compilerHashGateOK`/`compilerHashOKForDir` (`main.go:88`/`main.go:95`), `regInputOK` (`main.go:439`), `registrationRemapPair`/`Blocked` (`main.go:419`/`main.go:432`) — phần *quyết định*; `snapSymbolServeOK` (`main.go:494`); `symbolBad` (`main.go:133`), `waitGoodSymbol` (`main.go:506`), `waitStableEgen` (`main.go:520`); `diffHashes` (`main.go:991`); chuỗi kiểm tra tiền tố trong `tryMergeServe` (`serve.go:394`–`serve.go:456`) và các per-space gate trong `mergeFromIso` (`serve.go:792`–`serve.go:865`) tách thành hàm thuần trên `PairSets` | Chi tiết: mục 2. `remapIDInBytes` (`main.go:448`) thuần → `fingerprint.go`; `remapIDInDir` (`main.go:458`) ghi file → `serve.go`. |
| `store.go` | `Meta` (đầu `main.go`), `loadMeta` (`main.go:795`), `loadHashes` (`main.go:980`), `loadContractNorm` (`main.go:784`), `latestPrevSnapshot` (`main.go:931`), `storeSnapshot`/`storeSnapshotOnce` (`main.go:811`/`main.go:823`), `pruneOldSnapshots` (`main.go:896` — sửa theo mục 5), `copyTreeDir` (`main.go:104`), `restoreEgen` (`main.go:658`), `clearCompiledDir` (`main.go:730`), lock: `cacheLock.Release` (`main.go:677`), `lockNameForCwd` (`main.go:683`), `acquireCacheLock` (`main.go:690`) | Lock đặt ở store vì nó bảo vệ store+serve cho cùng project; `lockMs` vẫn ghi vào shadow qua `Ctx`. |
| `serve.go` (đích, sau khi cắt) | Khối HIT trong `run()` (đích nhận `HitPlan`, ghi `HIT` ở `main.go:1182` hiện tại); orchestration stub/iso trong `tryMergeServe` (`serve.go:468`–`serve.go:498` phân loại semantic-skip); serve-copy sau merge (restore egen/remap/copy-out ở `main.go:1220`–`main.go:1245` hiện tại); `tryStubServeAttempt` (`stubshadow.go:417`) và `runStubShadow` (`stubshadow.go:370`) chuyển về đây với tên `serveStubAttempt`/`shadowStubProbe` | `ServeHit(plan) (handled bool, exit int)` đúng đề xuất P1-5 của audit. |
| `mergeiso.go` (mới, từ `mergeFromIso` + phần còn lại của `serve.go`) | `mergeFromIso` (`serve.go:704`) cắt theo pha ở 1.4; `collectGraphSpaceIDs` (`serve.go:592`); manifest helpers `loadManifest`/`manifestSD`/`graphID2Path`/`importedGIDs`/`closureBFS`/`setsEqualAny` (`serve.go:29`–`serve.go:158`); `findBlobKind` (`serve.go:196`); `hasUnknownFields` (`serve.go:231`) | Xem 1.4. |
| `graphpair.go` (đổi tên từ phần chính của `merge.go`) | `msgStr/msgVar/msgList/msgFirst/msgPacked` (`merge.go:23`–`merge.go:84`), `collectPairs` (`merge.go:139`), `normMemberID` (`merge.go:446`), `transformGraph` (`merge.go:491`), `interfaceSetsEqual` (`merge.go:839`), `readFileBytes` (`merge.go:126`) | Logic paired-walk/transform giữ nguyên từng dòng ở bước 1 (mục 7); chỉ đổi chỗ ở và gom `replSpaceOfFunc`. |
| `graphidx.go` (mới) | `genMaps` (`merge.go:85`) + `enumIndexByName` (`serve.go:253`) + `propNameIndex` (`serve.go:268`) + `propIndexByID` (`serve.go:321`) + `eventIndexByID` (`serve.go:347`) | **Gộp 4 lượt quét assemblies thành 1**: `scanAssemblyIndexes(dir) GenIndexes{TypeByID, EnumByTID, PropQualified, PropBare, EventByID}`. Thứ tự ghi đè phải giữ: `os.ReadDir` sort theo tên file, một lần quét duy nhất theo cùng thứ tự đó cho map cuối giống hệt bốn lần quét riêng (kiểm chứng bằng test so output cũ/mới trên fixture). |
| `runner.go` | `delegateCapture` (`main.go:600`), `delegateDirect` (`main.go:619`), `fullCompile` kể cả retry `"new file stream error"` (`main.go:636`), `prepRoot`/`cleanRoot` (`main.go:555`/`main.go:588`), staging iso trong `tryMergeServe` (sau `serve.go:468`, exec đo `isoSec` `serve.go:565`) và staging stub `stageAndCompileStub` (`stubshadow.go:289`) | **Gộp hai staging thành một** `StageIsolated(spec)` với hook biến đổi file (`copyAsIs` cho full-iso; `stubifyUnchangedFCG` cho đường stub). Compiler invocation đi qua interface `Runner` để fake được. |
| `observe.go` | `logf` (`main.go:21`), `logShadow` (`main.go:961`), `round1` (`main.go:1293`), `truncateStr`/`minInt` (từ `serve.go:179`/`serve.go:187`) | Một helper `Obs.Emit(verdict string, fields map[string]any)` thay 13 call site rải rác (audit P1-7); vẫn ghi đúng trường cũ (`ts`, `ms`, `lockMs` khi ≥0, `key` 12 ký tự đầu, `wrapper`). Giữ hành vi đôi-record của `store-failed` (mục 2). |
| `stub.go` | Toàn bộ `stubgen.go` (`stripComments` `stubgen.go:42`, lexing helpers, `scanEnumTypes` `stubgen.go:252`, `safeWitness` `stubgen.go:325`, `makeStubGen` `stubgen.go:431`) + phần canon của `stubshadow.go` (`canonVarValueStr` `stubshadow.go:55`, `canonGraphStr` `stubshadow.go:220`, `resolveTypeID` `stubshadow.go:47`) | `makeStubGen` padding theo dòng gốc là load-bearing (member ID chứa `:line:col`) — không "dọn dẹp" khi chuyển nhà. `replSpaceOfFunc` (`stubshadow.go:162`) dời về `graphpair.go` làm bản duy nhất. |
| `wire.go`, `schemas.go`, `config.go`, `verdict.go` | Giữ nguyên file và nội dung | Phần nhạy cảm nhất với protocol (`Schemas` trong `wire.go`, hằng tên file/env trong `config.go`, verdict trong `verdict.go`). `TestSchemaFieldConstants` (`refactor_test.go:205`) tiếp tục là chốt chặn. Chỉ đổi khi protocol thật đổi. |
| `main.go` (đích) | `main()` + `run()` orchestration mỏng + định nghĩa `Invocation`/`Ctx`/`Decision` | `run()` đích ~40–60 dòng: `discover → fingerprint(+index) → lock → gates.Decide → serve/runner/store thực thi → observe`. Chi tiết 1.5. |

### 1.3. Xóa/gộp cụ thể (không đổi hành vi)

- **Xóa `regGateOK`** (`main.go:478`): hàm chết, không caller. Điều kiện của nó (suffix khớp, hoặc một phía rỗng, cộng `RegHash` khớp) đã được thay bằng cặp `regInputOK`+`remapBlocked` có ngữ nghĩa khác (cho phép cross-session remap) — giữ lại chỉ gây nhầm.
- **Gộp resolve real-exe**: một hàm duy nhất trong `discover.go`, dùng cả cho full-compile lẫn iso/stub compile (hiện iso/stub gọi `realExePath()` còn `run()` tự resolve riêng).
- **Gộp 3 bản repl-space thành 1**: `replSpaceOfFunc` đặt trong `graphpair.go`; `collectPairs` (`merge.go:268`) và `transformGraph` (`merge.go:703`) gọi hàm này thay vì inline `strings.Contains`. Thứ tự kiểm tra prop-trước-event giữ nguyên.
- **Memo trong-spawn cho fingerprint đắt**: `Ctx` giữ cache theo (cwd,egenAbs) cho `regFingerprint` và theo thư mục tuyệt đối cho `egenFingerprint`. Cùng một spawn, cùng cặp đầu vào tính đúng một lần — loại bỏ các lần tính lặp ở điểm đau số 2 (mục 0) mà không đổi kết quả. Memo này chết khi process kết thúc (không vi phạm ADR-004). Lưu ý ranh giới: việc memoize an toàn khi đĩa không đổi giữa các lần gọi *trong khi giữ lock*; trước lock, đĩa có thể đổi (xem revalidation sau lock ở mục 3).
- **Gộp 4 index quét assemblies thành 1** (`graphidx.go`): giảm 8 lượt `ReadDir`+decode xuống 2 lượt (iso+prev) mỗi merge spawn; stub-shadow probe vẫn tự quét stub generation của nó.
- **Một `StageIsolated` thay hai staging**: full-iso và stub-iso khác nhau đúng một điểm — file `.fcg` không đổi trong closure được copy nguyên (full) hay thay bằng stub (stub). Gộp vào một hàm với tham số `transform func(rel string, data []byte) []byte`.

### 1.4. Cắt `mergeFromIso` (710 dòng) theo pha

Giữ nguyên thứ tự kiểm tra và verdict ở từng pha; chỉ tách hàm. Tên pha dưới đây cũng là tên hàm đích trong `mergeiso.go`:

| Pha | Hàm đích | Phần hiện tại | Verdict có thể phát sinh |
|---|---|---|---|
| 0. Chuẩn bị generation | `prepareMerge` | đầu `mergeFromIso` `serve.go:704` đến index: reg-pair, genMaps/prop/event/enum indexes | `fallback-registration-id-length` (`serve.go:708`), `fallback-enum-index` (`serve.go:721`) |
| 1. Thu cặp từ changed | `collectChangedPairs` | vòng lặp modified: blob lookup, `interfaceSetsEqual`, `hasUnknownFields`, `collectPairs`, gộp `globalPairs`/`globalPrevVals` | `fallback-blob-missing` (`serve.go:741`), `fallback-interface-changed` (`serve.go:746`), `fallback-unknown-field` (`serve.go:749`), `fallback-conflicts` (`serve.go:754`, `serve.go:768`) |
| 2. Validate cặp theo space | `validatePairs` | các vòng per-space (`serve.go:792`–`serve.go:865`) | `fallback-pair-unstable`, `fallback-pair-name-mismatch`, `fallback-enum-missing` (`serve.go:842`), `fallback-enum-pair-mismatch` (`serve.go:850`) |
| 3. Dựng flat maps | `buildFlatMaps` | identity-seed + pairs → `flat` (sau validate, trước copy) | — (thuần dựng dữ liệu) |
| 4. Biến đổi changed | `transformChanged` | copy prev làm nền (`fallback-merge-copy` `serve.go:912`), vòng `transformGraph` cho changed | `fallback-unmapped` (`serve.go:922`), `fallback-blob-missing` (`serve.go:926`), `fallback-write-blob` (`serve.go:930`) |
| 5. Biến đổi added + seed | `transformAdded` | vòng added gồm `collectGraphSpaceIDs` (`serve.go:592`), name-seeding, conflict qua `addFlatSeed` | `fallback-blob-missing` (`serve.go:973`), `fallback-unknown-field` (`serve.go:977`), `fallback-conflicts` (`serve.go:1057`), `fallback-unmapped` (`serve.go:1062`), `fallback-write-blob` (`serve.go:1066`) |
| 6. Viết lại manifest | `rewriteManifest` | từ deep-copy `prevManifest` đến marshal/write (`serve.go:1394`/`serve.go:1397`): changed-GID items remap, added entries | toàn bộ họ `fallback-manifest-*` |
| 7. Kết quả | `finishMerge` | `detail["pairs"]`, `componentNameMapped`, `transformed`, reg-remap trên merged dir, return `PASS` (`serve.go:1412`) | — |

Điểm cần giữ khi cắt: closure `fail()` cục bộ trong `mergeFromIso` (xóa `mergedDir` khi lỗi sau khi đã copy nền) phải thành cơ chế cleanup tường minh của orchestration (pha 4 trở đi sở hữu `mergedDir`, lỗi → dọn). Các lỗi ở pha 0–2 xảy ra *trước* khi tạo merged dir nên không có gì để dọn — hành vi này giữ nguyên.

### 1.5. `run()` đích (khung tham chiếu)

```go
func run() int {
    ctx := newCtx()                              // Start, Sleep/Now seams, memo caches
    inv, delegate := discover.Parse(os.Args[1:]) // kể cả resolve RealExe
    if delegate { return runner.Direct(inv) }    // không shadow-record, như hiện tại (main.go:1072)
    fp := fingerprint.Compute(ctx, inv)          // hashes + key + hashMs (mục 3)
    decision := gates.Decide(ctx, inv, fp)       // mục 2: HIT/MERGE/FULL + gate trace, CHƯA side-effect
    // shadow mode (mục 6): chạy gates v2 cạnh decision này và so sánh, rồi THỰC THI decision của v1
    return serve.Execute(ctx, inv, fp, decision) // lock, HIT restore/remap, merge, full, store, observe
}
```

Lưu ý trung thực: tách `Decide` khỏi `Execute` là thay đổi cấu trúc lớn nhất của mục 1 (hiện tại HIT gates và HIT thực thi đan xen trong `run()`, kể cả điểm phá hủy như `restoreEgen` xảy ra giữa chừng — xem cột side-effect ở mục 2). Bước 1 của lộ trình (mục 7) chỉ tách hàm cơ học (giữ nguyên đan xen), bước 2 mới chuyển hẳn sang model `Decide→Execute`. Không gộp hai bước làm một.

## 2. Gate pipeline dạng dữ liệu

### 2.1. Mô hình

Hiện tại có **hai cơ chế quyết định lẫn nhau** trong một spawn:

- **(a) `gateReasons` cộng dồn, không terminal**: các switch `hit:*` (`main.go:1126`–`main.go:1174`) và `merge:*` (`main.go:1197`–`main.go:1207`) trong `run()`. Fail một gate chỉ ghi reason và thử đường tiếp theo (HIT fail → xét MERGE; MERGE-eligibility fail → FULL). Danh sách reasons chỉ được xuất ra khi FULL thành công và verdict chọn là `gate-blocked` (`main.go:1278`, nối bằng dấu `,`).
- **(b) Verdict terminal**: mọi `return ..., verdictFallback*, detail` trong `tryMergeServe`/`mergeFromIso` dừng ngay đường merge và rơi xuống FULL ở `run()` (kèm theo việc ghi shadow với verdict đó, `main.go:1250`).

Thiết kế đích — một **bảng gate có thứ tự**, mỗi mục là dữ liệu + một hàm thuần:

```go
type GateOutcome struct {
    Pass    bool   // true: đi tiếp gate sau
    Reason  string // cơ chế (a): vd "hit:compiler-hash"; rỗng nếu pass
    Verdict string // cơ chế (b): vd "fallback-assembly-changed"; rỗng nếu không terminal
}
type Gate struct {
    Name string             // id ổn định cho trace/shadow-v2, vd "hit.compiler-hash"
    Run  func(*Ctx) GateOutcome
}
var hitGates = []Gate{ /* đúng thứ tự mục 2.2 P-HIT */ }
var mergePreGates = []Gate{ /* đúng thứ tự mục 2.2 P-MERGE-PRE */ }
```

`Decision` thu được gồm: đường đi cuối (`hit` / `merge-pass` / `merge-fallback:<verdict>` / `full`), `gateReasons[]` (đúng chuỗi cũ), `verdict` terminal nếu có, và **gate trace** (danh sách gate đã chạy kèm pass/fail) — trace là phần *thêm mới*, chỉ ghi vào shadow-log-v2 ở shadow mode (mục 6), không ghi vào `shadow-log.jsonl` cũ. Thêm gate mới sau này = chèn một mục vào bảng; không sửa switch lớn.

Hai gate không thuần túy phải được mô hình hóa tường minh thay vì giả vờ thuần:

- **Chờ-đợi (waits)**: entry symbol-wait 6s (`main.go:1116`) và post-compile recheck 2s (`main.go:1266`) là các gate dạng "poll predicate → tiếp tục bất kể kết quả, nhưng kết quả làm đổi nhánh sau". Chúng là mục trong bảng với timeout lấy từ `config.go` qua seam của `Ctx` — vị trí trong thứ tự **không được xê dịch** (xem rủi ro R3 ở mục 7).
- **Iso-compile (runner)**: không phải gate kiểm tra mà là bước sản xuất dữ liệu cho các gate hậu-iso. Trong bảng nó là một "gate" đặc biệt `merge.iso-compile` trả về `IsoResult` (thư mục compiled cách ly, stdout/stderr, `isoSec`, và verdict lỗi `fallback-isolated-failed`/`fallback-iso-manifest-load` khi thất bại). Thứ tự stub-attempt → full-iso giữ nguyên (mục 2.2 P-ISO).

### 2.2. Bảng gate đầy đủ theo đúng thứ tự thực thi hiện tại

Cột "Side-effect trước khi fail" ghi những gì đã xảy ra không thể hoàn tác tại điểm fail — đây là phần dễ vỡ nhất khi chuyển sang model `Decide→Execute` (mục 1.5): ở model đích, toàn bộ side-effect phải dời xuống `Execute` sau khi `Decide` đã chốt, **trừ** các điểm chờ/đọc ở trên (chúng là bản chất của việc đánh giá). Bảng này là checklist để đối chiếu từng điểm trước khi dời.

**P-DELEGATE (discover, không shadow-record)**

| # | Gate | Input | Điều kiện pass | Fail → | Side-effect trước fail |
|---|---|---|---|---|---|
| D0 | real compiler tồn tại | `exeDir/fccompile_external.real.exe`, fallback `fccompile.exe` | stat một trong hai thành công | stderr + exit 3, không shadow | không |
| D1 | args thuộc dạng canonical | `os.Args[1:]`, bảng `valueFlags` (`main.go:1035`) | có đủ `-i/-o/-e/-s` có giá trị; chỉ flag `-d/-g/-k/-m/-beta` đi kèm; không positional | `delegateDirect` (`main.go:1072`): chạy compiler thật trực tiếp, **không ghi shadow-log** | không |

**P0. Trước HIT (trong `run()`, sau khi tính hashes+key)**

| # | Gate | Input | Pass khi | Fail → verdict/reason | Side-effect |
|---|---|---|---|---|---|
| G0 | lock per-project | `cacheRoot/locks/<lockNameForCwd>.lock` (`main.go:683`) | lấy được lock (chờ tối đa 240s, `config.go:50`; stale reclaim sau 60s không heartbeat, `config.go:51`; heartbeat 10s `config.go:83`) | `lock-timeout-fallback` (`main.go:1098`) rồi full-compile không store | đã orphan-reclaim lock cũ nếu stale |
| G1 | hash-complete | kết quả `fileHashes` + retry 3×700ms trong `run()` | `hashesComplete=true` | `hash-incomplete` (`main.go:1106`) rồi full-compile không store | không (hashes chỉ ở RAM). Lưu ý thứ tự bất biến: G0 trước G1 dù hashes tính trước lock |
| G2 | entry symbol-wait | `symbolBad(egenAbs)` (`main.go:133`) | good ngay, hoặc good trong 6s poll (`waitGoodSymbol(egenAbs, 6s)`, `main.go:1116`) | vẫn bad → `bad=true` theo vào các gate sau (không verdict riêng) | chờ thuần; không ghi file |

**P-HIT (điều kiện serve snapshot theo đúng key; fail từng gate → ghi reason, rơi xuống MERGE)**

| # | Gate (reason khi fail) | Input | Pass khi | Fail → | Side-effect trước fail |
|---|---|---|---|---|---|
| H1 | snapshot/meta tồn tại (`hit:no-snapshot-for-key`, `main.go:1126`) | `loadMeta(cacheDir)` (`main.go:795`) | parse được `meta.json` | reason H1 | không |
| H2 | cùng cwd (`hit:cwd`, `main.go:1128`) | `Meta.Cwd` | `== cwd` hiện tại | reason H2 | không |
| H3 | symbol hiện tại tốt (`hit:symbol-bad`, `main.go:1130`) | cờ `bad` sau G2 | `bad=false` | reason H3 | không |
| H4 | compiler-hash (`hit:compiler-hash`, `main.go:1132`) | `compilerHashGateOK(hitMeta, realExe)` (`main.go:88`): hash hiện tại ≠ "" **và** `Meta.CompilerHash` ≠ "" **và** bằng nhau | cả ba đúng (rỗng không bao giờ pass) | reason H4 | không |
| H5 | reggate (`hit:reggate`, `main.go:1134`) | `regInputOK(cacheDir, cwd, egenAbs)` (`main.go:439`) | `Meta.RegHash` ≠ "" và bằng `regFingerprint` hiện tại (v3: path-set đã sort + symbol canonical hash, `main.go:373`) | reason H5 | không |
| H6 | regid-length (`hit:regid-length`, `main.go:1136`) | `registrationRemapBlocked(snapEgen, egenAbs)` (`main.go:432`) | không block: một trong hai ID rỗng, hoặc bằng nhau, hoặc khác nhau cùng độ dài | reason H6 | không |
| H7 | snapshot-bad-symbol allowance (`hit:symbol-bad-snapshot`, `main.go:1148`) | `snapSymbolServeOK(snapBad, hitMeta.SymbolBad, bad, sameGen, doRemap)` (`main.go:494`) | `!snapBad`, hoặc (`metaBad && !curBad && sameGen && !wouldRemap`) | reason H7 | không |
| H8 | egen-fingerprint (`hit:egen-fingerprint`, `main.go:1150`) | `egenFingerprint` (`main.go:244`) của snapEgen vs hiện tại | bằng nhau | reason H8 | không |
| H9 | snapshot manifest load được (`hit:manifest-load`, `main.go:1153`) | `loadManifest(<snap>/compiled/ScriptManifest.json)` | load ok | reason H9 | không |
| H10 | restore egen khi cần remap (`hit:egen-restore`, `main.go:1159`) | `doRemap` từ `registrationRemapPair` (`main.go:419`), `restoreEgen(snapEgen, egenAbs)` (`main.go:658`) | remap được thì restore+remap-ID trong egenAbs thành công | reason H10, rơi xuống MERGE | **phá hủy**: `restoreEgen` xóa toàn bộ `egenAbs` rồi copy đè — kể cả khi các gate sau fail, editorGen đã bị thay bằng bản snapshot (đã remap). Đây là quirk phải giữ hoặc xử lý có chủ ý ở bước 2 |
| H11 | copy compiled ra out (`hit:copy-failed`, `main.go:1168`) | `clearCompiledDir(outAbs)` (`main.go:730`) rồi `copyTreeDir(snapCompiled, outAbs)` (`main.go:104`) | copy ok (kèm remap-ID trong outAbs nếu `doRemap`) | reason H11 | **phá hủy**: outAbs đã bị xóa nội dung bởi `clearCompiledDir` (có guard: chỉ khi basename là `compiled` và có `ScriptManifest.json`) |
| H12 | verify manifest sau copy (`hit:copy-manifest-load`, `main.go:1174`) | `loadManifest(<out>/ScriptManifest.json)` | load ok | reason H12 | outAbs đã chứa bản copy (sai lệch) — FULL phía sau sẽ compile lại đè lên |
| — | **HIT thành công** | stdout/stderr replay từ `stdout.bin`/`stderr.bin` của snapshot | — | verdict `HIT` (`main.go:1182`, kèm `regRemapped`, `regRemapFiles`), return `hitMeta.Exit` | — |

**P-MERGE-eligibility (trong `run()`, fail → ghi reason, rơi xuống FULL)**

| # | Gate (reason) | Input | Pass khi | Evidence |
|---|---|---|---|---|
| M1 | có prev snapshot (`merge:no-prev`) | `latestPrevSnapshot(cacheRoot, cwd, key)` (`main.go:931`) | tồn tại snapshot khác key, cùng cwd, mới nhất theo `Meta.Time` | `main.go:1197` |
| M2 | symbol hiện tại tốt (`merge:symbol-bad-current`) | `bad` sau G2 | `bad=false` | `main.go:1199` |
| M3 | symbol prev tốt (`merge:symbol-bad-prev`) | `symbolBad(prev/editorGen)` | không bad | `main.go:1201` |
| M4 | egen fingerprint khớp (`merge:egen-fingerprint`) | `egenFingerprint(prev/editorGen)` vs hiện tại | prev ≠ "" và bằng hiện tại | `main.go:1205` |
| M5 | reggate (`merge:reggate`) | `regInputOK(prevDir, cwd, egenAbs)` | như H5 | `main.go:1207` |

Lưu ý: `gateReasons` của HIT và MERGE dùng **chung một danh sách** — một spawn có thể tích lũy cả `hit:*` lẫn `merge:*` trước khi FULL ghi `gate-blocked` (`main.go:1278`). Model đích giữ đúng cơ chế này (một `Reasons []string` trong `Decision`).

**P-MERGE-PRE (trong `tryMergeServe`, fail → verdict terminal, detail kèm `changed`/`added`)**

Thứ tự khởi đầu: `diffHashes(hashes, prevHashes)` (`main.go:991`) rồi **loại `.meta`** khỏi cả ba danh sách modified/added/deleted (hàm `keepNonMeta` cục bộ trong `tryMergeServe` `serve.go:373`).

| # | Gate | Pass khi | Fail → verdict | Evidence |
|---|---|---|---|---|
| P1 | compiler không đổi | `compilerHashOKForDir(prevDir, realExe)` | `fallback-compiler-changed` | `serve.go:394` |
| P2 | registration input không đổi | `regInputOK(prevDir, cwd, egenAbs)` | `fallback-registration-changed` | `serve.go:397` |
| P3 | không deleted | `len(deleted)==0` | `fallback-added-deleted` | `serve.go:400` |
| P4 | added chỉ là `.fcg` | mọi added có đuôi `.fcg` | `fallback-added-contract` | `serve.go:404` |
| P5 | có thay đổi thật | `len(modified)+len(added) > 0` | `fallback-nochange` | `serve.go:408` |
| P6 | modified thuộc {.fcg,.fcc,.fcgt} | mọi modified thỏa | `fallback-contract-or-delete` | `serve.go:415` |
| P7 | contract chỉ đổi no-op | với mỗi modified `.fcc`/`.fcgt`: `normalizedContractHash` hiện tại (`main.go:753`) bằng bản đã lưu trong `contracts-normalized.json` (`loadContractNorm` `main.go:784`; thiếu file → map rỗng → mọi contract-modified đều fail tại đây) | `fallback-assembly-changed` (detail thêm `contractFile`) | `serve.go:430` |
| P8 | không special-mode | không có `-m`/`-k`/`-beta`/`-c` trong `hasFlags` | `fallback-special-mode` | `serve.go:436` |
| P9 | prev manifest load được | `loadManifest(prev/compiled/ScriptManifest.json)` | `fallback-manifest-load` | `serve.go:441` |
| P10 | changed thuộc prev manifest | mỗi modified `.fcg` tra được GID qua `path2gid["./"+rel]` (ngoại trừ `.fcc`/`.fcgt` đã qua P7 thì bỏ qua) | `fallback-changed-not-in-prev-manifest` | `serve.go:456` |

Sau P10: seeds = changedGIDs + `importedGIDs` của added (`serve.go:67`, resolve import tương đối theo file nguồn), `closure = closureBFS(prevManifest, seeds)` (`serve.go:131`; tên BFS nhưng cài đặt stack-DFS, chỉ dùng tập kết quả), ghi `detail["closureGraphs"]`.

**P-ISO (sản xuất dữ liệu cách ly; thứ tự stub-trước-full là bất biến)**

| # | Bước | Hành vi hiện tại | Fail → |
|---|---|---|---|
| I1 | Stub attempt (nếu `FCC_STUB_SERVE != "0"`, `stubshadow.go:469`) | `stageAndCompileStub` (`stubshadow.go:289`): changed+added thật, dependency `.fcg` không đổi thay bằng `makeStubGen` (`stubgen.go:431`), contracts/egen/Libraries thật; rồi chạy cùng toàn bộ gate hậu-iso như full (`tryStubServeAttempt` `stubshadow.go:417` → `mergeFromIso`) | xem phân loại I2/I3 |
| I2 | Stub fail nhưng *semantic* → bỏ qua full-iso | `stubAttemptVerdict` thuộc {`fallback-interface-changed`, `fallback-unknown-field`, `fallback-conflicts`, `fallback-pair-unstable`, `fallback-pair-name-mismatch`, `fallback-enum-missing`, `fallback-enum-pair-mismatch`, `fallback-unmapped`, `fallback-assembly-changed`} (`serve.go:475`) **hoặc** có tiền tố `fallback-manifest-`/`fallback-transform-` (`serve.go:478`) | trả thẳng verdict đó, `detail["stubSkipFullIso"]=true` |
| I3 | Stub fail vì thiếu file đã sửa | `stubServeErr` chứa `"does not exist"` hoặc chứa một rel đã modified/added | `fallback-isolated-failed` (`serve.go:498`), đặt `stubSkipFullIso=true` |
| I4 | Full iso-compile | staging (`serve.go:373` phần sau I3): copy closure+added+toàn bộ `.fcc/.fcgt`+Libraries+`fcconfig.json`+egen vào `shadow-iso-<ppid>-<nanos>`, `prepRoot`, chạy compiler với args cố định `-i Assets -o compiled -e Temp/UGCLanguage/editorGen -s … -g -bnd <boundary>` (+`-d` nếu có); **không** qua đường retry của `fullCompile`, là exec trực tiếp | exec lỗi → `fallback-isolated-failed` (`serve.go:570`), detail `isoSec` (`serve.go:565`) + `isoErr` cắt 300 ký tự |
| I5 | (tùy chọn) stub shadow probe | nếu `FCC_STUB_SHADOW=1`: `runStubShadow` (`stubshadow.go:370`, gọi ở `serve.go:573`) so canon stub-vs-full-iso, chỉ ghi detail, không ảnh hưởng serve; có `recover()` chống panic | không bao giờ đổi verdict |
| I6 | iso manifest load được | `loadManifest(iso/compiled/ScriptManifest.json)` | `fallback-iso-manifest-load` (`serve.go:578`) |
| I7 | StringCollection khớp | **chỉ khi prev có file**: iso thiếu hoặc khác byte → fail (prev thiếu file thì gate ngủ — giữ nguyên ngữ nghĩa này) | `fallback-stringcollection` (`serve.go:580`–`serve.go:583`) |

**P-MERGE-POST (`mergeFromIso`, theo đúng thứ tự phát hiện)**

| Pha | Gate | Fail → verdict | Evidence |
|---|---|---|---|
| 0 | regID length khi remap | `fallback-registration-id-length` | `serve.go:708` |
| 0 | enum index không ambiguous (tên enum trùng → index vô dụng) | `fallback-enum-index` | `serve.go:721` |
| 1 | blob iso+prev tồn tại cho từng changed | `fallback-blob-missing` | `serve.go:741` |
| 1 | interface (Variables+Functions theo `normMemberID(id)\|name`, cộng graph ID+Name) không đổi | `fallback-interface-changed` | `serve.go:746`, `interfaceSetsEqual` `merge.go:839` |
| 1 | không unknown-field trong graph iso | `fallback-unknown-field` | `serve.go:749` |
| 1 | `collectPairs` không conflict, và gộp toàn cục không tạo iso→nhiều-prev | `fallback-conflicts` | `serve.go:754`, `serve.go:768`; `collectPairs` `merge.go:139` |
| 2 | sigtype/vartype/defparam: pair phải identity (registry ổn định qua generations — Phase 1 measurement: 100%) | `fallback-pair-unstable` | `serve.go:792` |
| 2 | rtype <100000 (stable registry): phải identity | `fallback-pair-unstable` | `serve.go:802` |
| 2 | rtype ≥100000: tên hai phía phải khớp, hoặc cả hai cùng không resolve được (chấp nhận positional pairing) | `fallback-pair-name-mismatch` | `serve.go:806`, `serve.go:810` |
| 2 | event: cùng quy tắc như rtype với event index | `fallback-pair-unstable` / `fallback-pair-name-mismatch` | `serve.go:822`, `serve.go:826`, `serve.go:830` |
| 2 | enum space: enum tồn tại hai phía | `fallback-enum-missing` | `serve.go:842` |
| 2 | enum space: item name khớp theo rev-map | `fallback-enum-pair-mismatch` | `serve.go:850` |
| 2 | prop: tên qualified `Comp.Prop` khớp hoặc bất đối xứng-resolve thì fail | `fallback-pair-name-mismatch` | `serve.go:861`, `serve.go:865` |
| 4 | copy nền prev→merged | `fallback-merge-copy` | `serve.go:912` |
| 4 | transform changed không unmapped | `fallback-unmapped` | `serve.go:922` |
| 4 | blob prev còn đó khi ghi | `fallback-blob-missing` | `serve.go:926` |
| 4 | ghi blob | `fallback-write-blob` | `serve.go:930` |
| 5 | added: blob/unknown/conflict-seed/unmapped/write | lần lượt 5 verdict trên | `serve.go:973`, `serve.go:977`, `serve.go:1057`, `serve.go:1062`, `serve.go:1066` |
| 6 | deep-copy prev manifest | `fallback-manifest-copy` | `serve.go:1103`, `serve.go:1107` |
| 6 | manifest có ScriptDepend hai phía | `fallback-manifest-shape` | `serve.go:1117` |
| 6 | changed-GID: entry có mặt hai phía | `fallback-manifest-entry-missing` | `serve.go:1211` |
| 6 | changed-GID: `Scripts` set-equal | `fallback-manifest-scripts` | `serve.go:1214` |
| 6 | changed-GID: Component/Enum/Event items remap được và sorted-equal; PartialPropItems khớp keys+sorted props | `fallback-manifest-items-changed` | `serve.go:1219`, `serve.go:1267` |
| 6 | added-GID: blob/entry tồn tại; Scripts tham chiếu hợp lệ (prev, added, hoặc contract GID); field lạ trong entry; shape của từng items field | `fallback-manifest-entry-missing` / `fallback-manifest-scripts` / `fallback-manifest-shape` / `fallback-manifest-items-changed` | `serve.go:1278`–`serve.go:1385` |
| 6 | marshal + write manifest merged | `fallback-manifest-marshal`, `fallback-manifest-write` | `serve.go:1394`, `serve.go:1397` |

Sau pha 6: detail có `pairs` (số cặp theo space), `componentNameMapped`, `transformed`; nếu reg-remap thì remap cả merged dir và ghi `regIDOld/regIDNew/regIDRemappedFiles`; trả `PASS` (`serve.go:1412`).

**P-SERVE-COPY (ở `run()` sau khi merge trả mergedDir)**

| # | Gate | Fail → | Evidence |
|---|---|---|---|
| S1 | restore prev editorGen đè lên hiện tại | verdict trong detail bị **ghi đè** thành `fallback-egen-restore`, xóa mergedDir, `clearCompiledDir(outAbs)`, rơi xuống FULL | `main.go:1220` |
| S2 | copy mergedDir→outAbs | tương tự `fallback-merge-copy-out`, xóa mergedDir, rơi xuống FULL | `main.go:1227` |
| — | thành công: ghi stdout/stderr của iso, remap-ID trong egenAbs theo `regIDOld→regIDNew` từ detail, `storeSnapshot` với `Exit=0` (kết quả store **không được kiểm tra** ở đường này), ghi shadow với verdict merge (`PASS`/stub verdict), return 0 | — | `main.go:1242` |

Điểm quirk cần ghi rõ để sau này không "sửa nhầm": ở S1/S2, verdict gốc của merge bị **ghi đè** trong detail trước khi ghi shadow — shadow record cuối cho spawn đó mang verdict `fallback-egen-restore`/`fallback-merge-copy-out`, không mang `PASS`. Và ở đường merge thành công, `storeSnapshot` thất bại chỉ sinh thêm record `store-failed` (`main.go:819`) chứ không đổi verdict/return.

**P-FULL (luôn là đích đến cuối; verdict chọn theo đúng thứ tự ưu tiên này)**

| # | Bước | Hành vi | Evidence |
|---|---|---|---|
| F1 | fullCompile | `prepRoot` + `delegateCapture`, retry khi output chứa `"new file stream error"` với backoff 1s rồi 2.5s (`main.go:636`), `cleanRoot` | `main.go:636` |
| F2 | post-compile recheck (chỉ khi exit 0 và lúc vào đang bad) | `waitGoodSymbol(egenAbs, 2s)`; vẫn bad → store flagged `SymbolBad` | `main.go:1266` |
| F3 | store khi exit 0 | luôn store (kể cả bad ở thời điểm store, theo §46) | `main.go:1274` vùng |
| F4 | chọn verdict — **thứ tự ưu tiên**: (1) còn bad lúc store → `full-stored` + `symbolBadAtStore=true`; (2) không có prev → `baseline-stored`; (3) `len(gateReasons)>0` → `gate-blocked` + `reasons` nối `,`; (4) còn lại → `full-stored` | | `main.go:1274`–`main.go:1280` |
| F5 | exit ≠ 0 | `full-nostore`, `reason` = `bad-symbol` nếu đang bad ngược lại `exit-code`; không store | `main.go:1287` |

### 2.3. Những điểm thứ tự/nondeterminism phải quyết định tường minh ở v2

1. **Vòng lặp map trong `mergeFromIso` pha 6** duyệt `changedGIDSet` (map) — khi nhiều GID cùng fail với các hạng mục khác nhau (entry-missing vs scripts vs items-changed), verdict được báo cáo phụ thuộc thứ tự duyệt của Go runtime, tức **không xác định ngay cả trong v1**. Tương tự `detail["pairMismatch"]` ở pha 2 và thứ tự `conflicts` từ `pairSubs`/`byID` trong `collectPairs` (`merge.go:139`): verdict theo *nhóm* thì xác định (các pha chạy theo thứ tự code cố định), nhưng chuỗi detail thì không. v2 sẽ **sort các vòng lặp này** (GID, space, member key) để trace xác định — đây là thay đổi hành vi có chủ ý duy nhất ở lớp gate, và shadow parity (mục 6) phải có lớp phân loại "EQUIV" cho các trường hợp multi-failure này thay vì đòi khớp tuyệt đối từng chuỗi detail.
2. **`setsEqualAny` (`serve.go:158`) không phân biệt phần tử trùng** (chỉ so độ dài + membership). Đây là ngữ nghĩa hiện tại — được `REFACTOR-NOTES` ghi nhận — và phải giữ nguyên ở v2 cho đường serve (đổi nó thành multiset-equal là thay đổi verdict có thể quan sát được). Test harness ngoài (mục 4) có thể dùng so sánh chặt hơn cho mục đích kiểm chứng, nhưng đường serve dùng đúng hàm cũ.
3. **`numList` trong pha 6 ép `float64→uint64` bằng truncation** im lặng. Giữ nguyên; chỉ ghi nhận đây là điểm mong manh nếu manifest chứa số lẻ (không xảy ra với output compiler hiện tại).

## 3. Fingerprint index tăng dần (persisted path→hash)

### 3.1. Vấn đề hiện tại

`fileHashes` (`main.go:178`) walk + SHA-256 tuần tự **toàn bộ** input (`.fcg/.fcc/.fcgt` + `.meta` theo `inputHashExts` trong `config.go`) ở mỗi spawn, rồi `computeKey` (`main.go:207`) lại hash thêm `Libraries/*.library` và `fcconfig.json`. Đây là chi phí cố định không phụ thuộc số file đổi: project 280 graphs (Phase 1) có HIT wall ~0.8–2s (§31, §40 measurement), và phần hash + đi thư mục là phần không-thể-nào-nhỏ-hơn trong đó khi không có gì đổi. Cộng thêm các lần tính lặp đã nêu ở mục 0.2 (`egenFingerprint`/`regFingerprint` tính lại nhiều lần/spawn).

### 3.2. Thiết kế

**Định dạng index** — một file JSON per-project trong cache root, cùng quy ước đặt tên với lock (`lockNameForCwd`, `main.go:683`):

```
<cacheRoot>/fpindex/<sha256(cwd)[:16]>.json
{
  "version": 1,
  "cwd": "<cwd tuyệt đối>",
  "entries": {
    "Assets/Foo/Bar.fcg": {"size": 12345, "mtimeNs": 1765…, "sha256": "…"},
    …
  },
  "checksum": "<sha256 của canonical serialization của entries>"
}
```

- Key của entry là đường dẫn tương đối slash như `fileHashes` đang dùng (`filepath.ToSlash(rel)`): `in:<rel>:<hash>` trong `computeKey` không đổi nếu map hash đầu ra giống hệt map hiện tại.
- Index là **thư mục con riêng** `fpindex/`, không phải file trong snapshot — xóa nó bất cứ lúc nào cũng an toàn (chỉ tốn một lần full-hash).
- Ghi index: **tmp + rename nguyên tử** trên cùng volume (`fpindex/<name>.json.tmp-<pid>` → rename), và thời điểm ghi: sau khi lấy được per-project lock (xem 3.4 về race lock). Đọc index: trước lock là được (read-only snapshot của index) — quyết định này liên quan trực tiếp tới race ở 3.4.
- `checksum` bao phủ toàn bộ `entries`; parse lỗi, checksum lệch, `version` lạ, hoặc `cwd` không khớp → **bỏ toàn bộ index, full-hash, ghi lại index mới**. Không bao giờ tin một phần index bị hỏng. Đây là "corruption fallback": chi phí đúng một lần Θ(B) (mục 3.5).

**Thuật toán tính hashes (thay cho `fileHashes` hiện tại)**:

1. Walk thư mục input như hiện tại (`main.go:178`), nhưng chỉ `stat` mỗi file ứng viên (lấy size+mtimeNs) và thu danh sách `[(rel, abs, size, mtimeNs)]`. Không mở file ở bước này.
2. Với mỗi entry: nếu index có entry với `(size, mtimeNs)` khớp **cả hai** → dùng hash đã lưu, không đọc file. Ngược lại → đưa vào hàng đợi băm.
3. Băm các file trong hàng đợi bằng **W worker song song** (đề xuất `W = min(8, NumCPU)`, lý do ở 3.5), mỗi worker hash streaming (`hashFileHex` `main.go:39` giữ nguyên). Kết quả ghi vào map theo `rel`. Bất kỳ lỗi đọc nào `→ complete=false` (đúng ngữ nghĩa hiện tại); file đổi ngay trong lúc đọc (stat lại sau hash cho size/mtime khác) → coi như lỗi đọc: `complete=false` và loại entry khỏi index sẽ ghi.
4. Sau khi hash xong và **đã giữ lock** (3.4): cập nhật entries tương ứng, ghi index nguyên tử.
5. `computeKey` không đổi một ký tự: vẫn sort rels rồi trộn (`main.go:207`). Tính xác định của key không phụ thuộc thứ tự hoàn thành của worker vì map được sort trước khi trộn.

Phạm vi index ở giai đoạn đầu: chỉ các file đầu vào của `fileHashes` (inputHashExts + `.meta` của chúng). `Libraries/*.library`/`fcconfig.json` trong `computeKey` quá ít nên giữ hash trực tiếp như hiện tại. `egenFingerprint` và `regFingerprint` hưởng lợi từ memo trong-spawn (mục 1.3) chứ **không** dùng index bền vững ở giai đoạn đầu — lý do: thư mục editorGen bị editor/compiler ghi liên tục quanh spawn (§41–§46), mtime của chúng nhiễu hơn hẳn source; symbol còn có logic `symbolBad`/`waitGoodSymbol` riêng. Nếu shadow data cho thấy `egenFingerprint`-lặp vẫn đáng kể, mở rộng sau với cùng cơ chế.

`hashMs` (thời gian fingerprint, gồm cả phần index-hit) ghi thêm vào shadow ở shadow mode (mục 6) trước; chỉ thêm trường vào `shadow-log.jsonl` chính sau khi cutover được chấp thuận (thêm trường mới vào record là tương thích ngược với tooling grep hiện tại — migration-plan nguyên tắc 2 cho phép "schema thêm trường, không đổi trường cũ").

### 3.3. Luận chứng đúng đắn (correctness argument) — và giới hạn trung thực của nó

**Khẳng định**: nếu entry index `(size, mtimeNs)` của một file không đổi qua hai lần quan sát, thì hash đã lưu vẫn là hash của nội dung hiện tại.

Lập luận dựa trên ngữ nghĩa mtime của hệ điều hành, không dựa trên bất kỳ tính chất nào của wrapper: trên NTFS (và POSIX nói chung), `mtime` ("last write time") được cập nhật bởi hệ thống file **mỗi khi nội dung file được ghi**. Do đó "size và mtimeNs giữ nguyên" suy ra "không có lần ghi nội dung nào xảy ra trên file đó kể từ lúc hash" — với điều kiện giả định: *không có tác nhân nào ghi nội dung xong lại đặt lại mtime về giá trị cũ*.

Giả định này có tiền lệ trực tiếp trong chính codebase hiện tại: `compilerHashCache` (`main.go:64`) đã tin tưởng y hệt `(size, mtime)` để bỏ qua việc re-hash binary compiler trong suốt vòng đời process — mọi lần spawn v1.0.x hiện nay đều đã sống với mức tin cậy đó ở quy mô trong-process. Index bền vững chỉ mở rộng cửa sổ tin cậy từ "một process" thành "qua các process", đổi lại là rủi ro tích lũy theo thời gian (mục 3.4 và rủi ro R2 ở mục 7). Cần nói thẳng: đây là **cùng một hạng rủi ro với `make` và mọi build system dùng mtime**, không phải độ tin cậy mật mã. Nếu mức rủi ro này không được chấp nhận, phương án thay thế vẫn còn nguyên giá trị: bỏ index bền vững, chỉ giữ **băm song song** (bước 3 ở trên với index rỗng) — vẫn thắng phần lớn chi phí cold-hash mà không cần đặt niềm tin vào mtime qua các phiên.

Các chốt chặn bổ sung trong thiết kế hiện tại:

- **Không tin index qua các phiên nếu không có gì đảm bảo?** — Thiết kế cộng thêm một cơ chế tự kiểm chứng ở shadow phase (mục 6): trong thời gian shadow, v2 tính **cả** hash đường nhanh (index) **lẫn** hash đầy đủ một mẫu (hoặc toàn bộ ở spawn đầu) và so sánh; bất kỳ mismatch nào cũng là bằng chứng phủ định giả định trên môi trường thật và là điều kiện dừng (xem cutover gates).
- **Entry bị xóa/đổi tên**: stat ở bước 1 là nguồn sự thật về *tập* file; entry index thừa (file không còn trong walk) bị loại khỏi index ghi lại. Added/deleted trong diff (`diffHashes` `main.go:991`) vì thế không bị che bởi index.
- **Hai file khác nhau cùng đổi chỗ**: key là rel path tuyệt đối trong project nên hoán đổi tên file chỉ đơn giản là mỗi path có stat riêng — index theo path xử lý đúng.

### 3.4. Các race cần xử lý (đều là race có sẵn trong v1, index làm chúng đo được)

1. **Hash tính trước lock** (v1 hiện nay, `fileHashes` ở đầu `run()` trước `acquireCacheLock` `main.go:690`): editor có thể ghi file trong lúc spawn chờ lock (lock chờ tối đa 240s). Với index, việc xử lý rẻ: **sau khi lấy lock, stat lại toàn bộ danh sách file và chỉ re-hash các file whose `(size,mtimeNs)` đã đổi** so với lúc tính trước-lock. Việc này đóng race bằng một lượt stat Θ(N) (rẻ) thay vì re-hash Θ(B). Đây là cải thiện ngữ nghĩa so với v1, và nó *không đổi verdict* trong mọi trường hợp ngoại trừ trường hợp v1 đang sai âm thầm (serve theo hash tiền-lock cho file đã đổi) — điểm này phải được ghi vào shadow ở shadow mode dưới dạng trường `fpRevalidated` để có bằng chứng nếu nó từng kích hoạt.
2. **Hai spawn cùng project ghi index**: được serialize bởi chính per-project lock (ghi sau lock). Spawn khác project ghi file index khác tên (theo hash cwd) nên không tranh chấp.
3. **Crash giữa chừng khi ghi index**: tmp+rename — file đọc được hoặc là bản cũ nguyên vẹn hoặc bản mới nguyên vẹn, không có trạng thái nửa vời. Tmp sót lại của process chết được dọn theo cùng cơ chế với stage-dir ở store v2 (mục 5.4).

### 3.5. Giới hạn worst-case

Ký hiệu: N = số file ứng viên, B = tổng byte của chúng, C = số file đổi (Bc byte) kể từ lần ghi index gần nhất.

| Trường hợp | v1 hiện tại | v2 có index |
|---|---|---|
| Spawn không đổi gì (HIT điển hình) | Θ(N) walk + Θ(B) hash tuần tự, cộng các lần tính lặp fingerprint (mục 0.2) | Θ(N) stat + Θ(0) hash + Θ(N) đọc index (JSON ~100–150 byte/entry). Đây là thắng lợi chính. |
| Cold (chưa có index / index hỏng / cwd mới) | Θ(B) tuần tự | Θ(B / (W·r)) với W worker, r = throughput hash/file của một luồng; thực tế bị chặn bởi băng thông đọc đĩa. W chọn 8 (không phải NumCPU=28 trên máy này, theo §deep-dive): compiler/editor cũng đang chạy song song, và SHA-256 trên SSD thường bão hòa băng thông vài luồng là đủ. Số đo thật phải lấy bằng `hashMs` ở shadow phase, không suy từ lý thuyết. |
| Editor vừa rewrite hàng loạt lúc open (pattern §40 measurement) | Θ(B) | Bc ≈ B → tương đương cold Θ(B/(W·r)) + một lần ghi index Θ(N). Không tệ hơn v1 ngoài chi phí ghi index (một file JSON vài trăm KB ở quy mô hiện tại) |
| Index hỏng (checksum/parse/version) | — | Bỏ toàn bộ, full-hash Θ(B/(W·r)), ghi lại. Worst-case bị chặn đúng một lần full-hash — không bao giờ tệ hơn v1 quá hằng số ghi-file. |
| Thêm/xóa hàng loạt file | Θ(B) | Θ(N) stat để phát hiện tập file đúng + hash các file added; các entry deleted bị loại khỏi index ghi lại |

Cận dưới không tránh được: vẫn phải stat mọi file mỗi spawn (Θ(N) syscall) vì đó là cách duy nhất biết tập file + phát hiện thay đổi. Với N ở quy mô vài nghìn, đây là mili-giây; nếu sau này N phình lớn thì bước tối ưu tiếp theo là cache thư mục listing — ngoài phạm vi thiết kế này.

**Điều index không làm**: nó không làm giảm thời gian của các lần `egenFingerprint`/`regFingerprint` lặp (đó là việc của memo trong-spawn, mục 1.3) và không chạm vào thời gian compile/iso (đó là mục 4).

## 4. Parallel iso-compile cho các graph-set rời nhau

### 4.1. Câu hỏi đặt ra

Đường merge hiện tại chạy **một** iso-compile cho toàn bộ closure (hoặc một stub-compile trước đó): staging copy toàn bộ closure sources + contracts + egen, một lần chạy compiler, rồi `mergeFromIso` transform. Câu hỏi: có thể cắt changed-set thành các tập *rời nhau*, compile từng tập song song bằng các compiler process riêng, rồi ghép kết quả không?

### 4.2. Tính khả thi: có điều kiện, và điều kiện chặt hơn vẻ ngoài

**Rào cản 1 — compiler đòi toàn bộ import tồn tại.** Measurement §10 đã chứng minh cắt theo chiều sâu thất bại: đưa graph phụ thuộc trực tiếp (9 graphs) vào staging thì compiler báo thiếu file ở tầng 2/3 và abort; compiler resolve import truyền tệp. Hệ quả cho parallel: mỗi shard **không thể** chỉ chứa changed-set của mình, trừ khi các dependency còn lại được stub hóa — tức song song hóa chỉ có ý nghĩa trên nền **stub-slicing đã có** (đường stub: changed thật, mọi dependency `.fcg` không đổi thay bằng stub chữ ký từ `makeStubGen`, `stubgen.go:431`). Đã có sẵn bằng chứng stub-slicing đúng ngữ nghĩa trên ma trận sandbox (§13 measurement: stubCanon=true trên 5 case, stubSec 0.4–2.7s ngay cả ở closure 227, trong khi full-iso ở closure 188 là ~20s).

**Rào cản 2 — tính rời nhau phải là rời nhau trong đồ thị phụ thuộc, không chỉ rời nhau về danh sách file.** Hai changed graphs A, B "rời nhau" một cách dùng được chỉ khi:

- Không có đường phụ thuộc (qua edges `ScriptDepend`, `closureBFS` `serve.go:131`) từ tập này tới tập kia theo **cả hai chiều** trong closure tính từ cả hai seeds; và
- Mỗi tập tự đóng kín: dependency của changed trong tập hoặc nằm trong tập, hoặc là `.fcg` không đổi (được stub hóa), hoặc là contract (`.fcc/.fcgt`, luôn copy thật trong mọi đường iso).

Nếu A import B (cả hai cùng changed), shard của A phải dùng *thân thật mới* của B hoặc *stub của B mới* — cả hai đều khác với đường tuần tự hiện tại (nơi cả A và B cùng thật). Đó là một ngữ nghĩa khác, cần kiểm chứng riêng (mục 4.4), và lợi ích không đáng cái giá này. Thiết kế do đó: **phân hoạch bằng connected components của đồ thị con cảm ứng bởi (changed ∪ closure) với edges hai chiều bị cấm giữa các components** — nói đơn giản: tính components trên đồ thị vô hướng của closure, giữ các component chứa changed, nếu chỉ có một component chứa changed thì không song song gì cả (trường hợp phổ biến nhất khi sửa một file hub). Nhiều components chứa changed chỉ xảy ra khi sửa nhiều file không liên quan cùng lúc (ví dụ save-all nhiều file độc lập) — tần suất thật phải đo từ shadow-log (`changed`/`closureGraphs` đã có trong detail mọi merge spawn).

**Rào cản 3 — mỗi shard là một generation ID riêng.** Đây là điểm sâu nhất. Ghidra findings (§2 trong `docs/audits/ghidra-findings.md`): `GenPreCompileAssembly` chứa 3 vòng `mapiterinit`, `BuildIdentifierCache` 2 vòng, `_TopologicalSort` 2 vòng — thứ tự cấp ID thay đổi theo generation *theo thiết kế*, không env nào cố định được. Phase 1 measurement lượng hóa: registry nhỏ ổn định 100% (VarDef.TypeID, DefParam, Func.Type định nghĩa, ReturnType <100000), nhưng ReturnType custom ≥100000 ổn định 99.69%, `Rule.EventType` chỉ 86.79%, thứ tự Variables chỉ 41.31% qua các generation. Toàn bộ máy móc `collectPairs`/`transformGraph` của wrapper tồn tại chính là để hấp thụ **đúng một** khoảng cách generation (iso → prev).

Với N shard song song, ta có N generation khác nhau. Hệ quả cụ thể:

- **Không thể gộp pairs xuyên shard vào một `globalPairs` dùng chung như hiện tại**: cùng một con số iso-ID trong hai shard có thể là hai type khác nhau. Pairs phải được tính **theo từng shard** (shard-vs-prev), validate theo từng shard, và chỉ sau khi đã map về không gian prev (không gian duy nhất dùng chung) mới được hợp nhất — lúc đó hợp nhất là hợp nhất các *prev-ID*, vốn không xung đột ngữ nghĩa. Các stable-registry spaces (sigtype/vartype/defparam — identity) không bị ảnh hưởng vì pairing của chúng là identity ở mọi generation.
- **Name gates (rtype/event/prop/enum theo tên) vẫn đứng vững** vì chúng là không-phụ-thuộc-generation: tên resolve trong shard của chính nó. Đây là lý do song song hóa *có thể* đúng — toàn bộ cơ chế kiểm chứng của merge vốn đã dựa trên tên cho mọi thứ không ổn định.
- **Manifest là điểm phải viết lại**: `rewriteManifest` hiện tại giả định một iso-manifest duy nhất. Với N shard, mỗi shard có manifest riêng (ScriptDepend chứa ID của generation đó); phần manifest của merged output vẫn là "prev manifest + sửa cho từng changed GID" như hiện tại, nhưng dữ liệu đầu vào của nó là N manifest — remapItems phải chạy theo từng shard với flat-maps của shard đó, rồi mới hợp nhất vào bản copy prev. GID của added graphs: tên file blob là GID và ổn định qua generation (Phase 1: `GraphID2Path` bằng nhau tuyệt đối giữa 3 generation), nên added từ các shard khác nhau không giẫm chân nhau về GID.

**Rào cản 4 — egen và chi phí staging nhân N.** Mỗi shard phải có egen copy riêng (staging dùng `Temp/UGCLanguage/editorGen` cố định trong `isoArgs`, xem `serve.go:373` phần staging): N shard = N lần copy egen (mỗi lần `prepRoot` cũng ghi .fcc ra root của staging). Đây là chi phí IO tuyến tính theo N, bào mòn lợi ích song song ở các closure nhỏ.

**Rào cản 5 — compiler đơn luồng/process là lợi thế thật.** Ghidra (§4) và deep-dive (§3.1) cùng kết luận: phần compile chính là đơn luồng, `GOMAXPROCS` chỉ ảnh hưởng GC workers. Do đó các compiler process song song *thật sự* song song hóa được phần CPU-bound trên máy 28 luồng logic. Đây là điểm duy nhất khiến việc này đáng xét.

**Kết luận khả thi**: song song hóa được, nhưng chỉ trên nền stub-slicing + phân hoạch theo components rời-nhau-thật + pairs tính theo shard. Khối lượng công việc thêm vào chủ yếu nằm ở manifest rewrite (pha 6) và ở việc tách `mergeFromIso` thành các pha nhận `ShardResult` riêng (mục 1.4 đã chuẩn bị sẵn đường này). Lợi ích kỳ vọng bị chặn trên bởi chi phí cố định mỗi shard (khởi động compiler + parse toàn bộ stubs/contracts/egen), tức speedup thực tế xa với tuyến tính theo N.

### 4.3. Khi nào đáng làm (điều kiện bật)

Đề xuất đặt seam từ đầu (interface `IsoSource` trả về một hoặc nhiều `IsoResult`), nhưng **chỉ bật** khi shadow data thỏa cả ba: (1) có spawn với ≥2 changed-components rời nhau đáng kể; (2) `stubSec`/`isoSec` chiếm phần lớn wall của các spawn đó; (3) tổng số changed graphs ≥4 (ít hơn thì chi phí staging nhân lên không đáng). Mặc định tắt bằng env `FCC_PARALLEL_ISO` (mẫu kill-switch của `FCC_STUB_SERVE=0`, `stubshadow.go:469`). Nếu dữ liệu shadow cho thấy (1) hiếm, mục này dừng ở seam + tài liệu, không implement shard compile — đó là kết quả chấp nhận được.

### 4.4. Cách kiểm chứng (manifest equality + canonical equality)

Byte-equality **không** dùng làm oracle: ngay cả hai full-compile tuần tự cùng nguồn cũng khác nhau 68–75% file ở cấp byte do cấp ID theo generation (measurement Phase 1, thí nghiệm Libraries). Oracle đúng là so sánh **đã khử generation**, dùng đúng các công cụ wrapper đã có:

1. **Canonical graph equality**: với mỗi graph đã transform, `canonGraphStr` (`stubshadow.go:220`) resolve mọi ID sang tên theo generation của chính nó (gồm enum/prop/event) — so sánh chuỗi canon của output song song với output tuần tự (cùng một prev snapshot, cùng diff) phải **bằng nhau từng graph**. Đây là oracle mạnh nhất hiện có và đã được dùng cho stub-vs-full (`runStubShadow`, `stubshadow.go:370`).
2. **Manifest equality đã remap**: `GraphID2Path` bằng nhau như map; với mỗi GID, `ScriptDepend` của output song song và tuần tự phải khớp sau khi cả hai được biểu diễn trong **không gian prev** — tức áp đúng kiểm tra mà pha 6 dùng (`setsEqualAny` cho Scripts, sorted-ID equality cho Component/Enum/Event/PartialPropItems). Lưu ý giới hạn đã biết của `setsEqualAny` (không phân biệt trùng lặp, mục 2.3): test harness đối chứng được phép dùng multiset-equality chặt hơn để bắt lệch, nhưng đường serve giữ nguyên hàm cũ.
3. **`StringCollection.json` byte-equal** với prev (đúng gate I7 hiện tại).
4. **Verdict equality**: cùng verdict terminal (hoặc cùng thuộc lớp EQUIV theo định nghĩa ở mục 6.3 cho các multi-failure nondeterministic), cùng `transformed`, tập blob trong merged dir giống nhau theo tên file.
5. **Lặp lại có xen kẽ**: mỗi kịch bản chạy tuần tự/song song xen kẽ 5 lần; mọi oracle trên phải giữ ở **mọi** lần lặp (vì compiler nondeterminism theo generation là ngẫu nhiên, một lần pass tình cờ không có giá trị).

Ma trận kịch bản tối thiểu (sandbox portable, `FCC_SANDBOX_BASE`): (a) sửa 1 file — song song phải từ chối và đi đường tuần tự; (b) sửa 2 file độc lập (hai components) — đường chính; (c) sửa 2 file có quan hệ import — phải từ chối song song; (d) sửa file + thêm file mới độc lập; (e) sửa file hub closure lớn — song song từ chối (một component). Kèm theo: so sánh output của đường song song với **full-compile thật** của cùng trạng thái nguồn ở mức canonical (oracle 1 áp dụng chéo), vì đó mới là đất diễn cuối cùng của mọi đường merge.

## 5. Snapshot store v2 (content-addressed blobs)

### 5.1. Hiện tại và chi phí của nó

Mỗi snapshot là một thư mục `<cacheRoot>/<key>/` chứa cây `compiled/` và `editorGen/` **copy toàn bộ** (`storeSnapshotOnce` `main.go:823`: copy hai cây vào `<key>.stage`, ghi `hashes.json`/`meta.json`/`contracts-normalized.json`/`stdout.bin`/`stderr.bin`, park bản cũ thành `<key>.old-<nanos>`, rename stage vào chỗ, xóa bản cũ, prune). Retry một lần sau 500ms khi lỗi (`storeSnapshot` `main.go:811`, vì AV lock file mới ghi). Prune giữ **3 snapshot mới nhất per project** (`pruneOldSnapshots` `main.go:896`, `i >= 3` thì xóa, trừ thư mục vừa store).

Chi phí cấu trúc: prev-space merge chỉ đổi một ít blob so với snapshot trước, nhưng mỗi snapshot vẫn nhân đôi toàn bộ cây output (280 graphs × 2+ cây × 3 snapshot/project). Disk không phải nút thắt vận hành hôm nay, nhưng nó là phình không có lý do chính đáng và làm mọi thao tác copy (store, HIT copy-out, merge nền) luôn Θ(toàn bộ cây).

### 5.2. Thiết kế

```
<cacheRoot>/
  blobs/<aa>/<sha256>              # nội dung bất biến, đặt tên theo hash (aa = 2 ký tự đầu)
  snapshots/<key>/                 # một bản ghi snapshot (thư mục nhẹ)
    meta.json                      # KHÔNG đổi schema (Meta, main.go đầu file)
    hashes.json                    # KHÔNG đổi
    contracts-normalized.json      # KHÔNG đổi
    stdout.bin / stderr.bin        # KHÔNG đổi
    tree.json                      # MỚI: {"compiled": {"<rel>": "<sha256>"}, "editorGen": {...}}
  locks/…  fpindex/…               # từ v1.0.15 / mục 3
  shadow-log.jsonl                 # KHÔNG đổi
```

Nguyên tắc: **chỉ cách lưu thay đổi, không đổi bất kỳ schema/logic nào ở trên tầng store**. `meta.json`/`hashes.json`/`contracts-normalized.json` giữ nguyên tên và nội dung (chúng là đầu vào của gate `regInputOK`, `loadHashes`, contract gate) — việc này cho phép dual-read (5.5) và rollback an toàn.

- **Blob**: mọi file thuộc `compiled/`/`editorGen/` được lưu một lần theo SHA-256 nội dung. Hai snapshot khác key nhưng cùng nội dung ở một blob (trường hợp áp đảo sau merge: chỉ vài changed blobs khác) dùng chung blob vật lý. Dedup xuyên project cũng tự nhiên mà đúng (nội dung bằng nhau thì dùng chung được, bất kể project).
- **`tree.json`**: ánh xạ rel-path → blob hash cho hai cây. Kèm checksum bao phủ toàn bộ file (như fpindex) để phát hiện hỏng.
- **Materialize**: khi cần cây thật trên đĩa (HIT copy-out, merge nền, restore egen), dựng cây từ blobs bằng **copy** (không hardlink — lý do ở 5.3), đồng thời stream-hash để verify: hash tính trong lúc copy phải bằng tên blob; lệch → coi snapshot hỏng theo quy tắc ở 5.4.

### 5.3. Vì sao copy chứ không hardlink (ở giai đoạn này)

Hardlink sẽ rẻ hơn về IO, nhưng các điểm ghi hiện tại đều **ghi tại chỗ lên file đích**: `transformGraph` kết quả được `os.WriteFile` thẳng (`serve.go:930`/`serve.go:1066`), `remapIDInDir` (`main.go:458`) rewrite từng file chứa registration ID, editor/compiler cũng ghi đè output của chính chúng. Hardlink vào một blob bất biến sẽ làm hỏng blob đó cho mọi snapshot khác dùng chung. Muốn hardlink an toàn phải đổi mọi điểm ghi thành write-temp+rename — một thay đổi lấn sang serve/merge, không thuộc phạm vi bước store. Ghi nhận là tối ưu tương lai có điều kiện, không nằm trong thiết kế này; lợi ích của store v2 giai đoạn đầu là **disk + atomicity**, không hứa hẹn giảm IO của các đường copy hiện có.

### 5.4. Commit nguyên tử và dọn rác

**Commit** (thay thế quy trình stage/park/rename hiện tại ở `main.go:823`, giữ cấu trúc park-old y hệt để không mở cửa sổ trống):

1. Ghi mọi blob mới: copy file nguồn → `blobs/<aa>/<sha256>.tmp-<pid>` (trong lúc copy tính hash; nếu blob đích đã tồn tại thì bỏ qua ghi — dedup), `Sync` + rename vào tên hash. Blob là bất biến nên ghi trùng/đua nhau giữa các project là vô hại (rename cùng đích cùng nội dung).
2. Dựng `snapshots/<key>.stage-<pid>-<nanos>/` (tên stage **duy nhất theo process** — sửa điểm yếu của hậu tố `.stage` cố định hiện tại, đồng thời là gốc của bug prune toàn cục, mục 0.9): ghi bốn file metadata cũ + `tree.json`; `Sync` thư mục.
3. Park+swap đúng như hiện tại: snapshot cũ (nếu có) → `.old-<nanos>`, stage → `<key>`, xóa bản cũ; lỗi giữa chừng → rename bản cũ trở lại.
4. Retry một lần sau 500ms cho toàn bộ commit khi lỗi (giữ cơ chế hiện tại `main.go:811` — mục đích của nó là AV lock tạm thời trên Windows, vẫn đúng với blob ghi mới).

Cửa sổ crash: trước bước 3, snapshot cũ nguyên vẹn (stage/blob thừa là rác dọn sau); sau bước 3, snapshot mới nguyên vẹn. Không có trạng thái "không có snapshot cho key đang có".

**Prune/GC**:

- **Giới hạn snapshot giữ nguyên ngữ nghĩa**: newest 3 per cwd tính theo `Meta.Time` (như `main.go:896`), cộng thêm ràng buộc mới: snapshot là ứng viên `latestPrevSnapshot` (`main.go:931`) luôn nằm trong newest-3 (nó là snapshot mới nhất khác key hiện tại) nên không cần pin riêng — giữ nguyên và ghi rõ để không ai "tối ưu" thành newest-2.
- **Sweep chỉ trong phạm vi của mình**: chỉ xóa stage/old thuộc **chính key/cwd đang store** hoặc có tuổi > `staleLockAge`-tương-đương cho store (đề xuất: stage/old không thuộc key hiện tại chỉ bị xóa khi mtime > 1 giờ). Đây là fix trực tiếp cho bug mục 0.9.
- **GC blobs**: tập blob sống = hợp của mọi `tree.json` thuộc snapshot còn được giữ (mọi project). Blob không thuộc tập sống **và** có mtime cũ hơn ngưỡng ân hạn (đề xuất 1 giờ) mới bị xóa — ân hạn này bảo vệ các blob vừa ghi bởi một store đang dở của project khác (đã ghi blob xong nhưng chưa commit snapshot ở bước 3): chúng có mtime rất mới nên GC không đụng vào. Đồng hồ để GC chạy: ngay sau mỗi commit thành công của chính process đó (không cần daemon/process nền nào).
- **Chặn disk**: blobs ≤ hợp của các cây thuộc snapshot còn giữ + rác tối đa 1 giờ tuổi. Đây là chặn trên đủ tốt mà không cần quota phức tạp.

**Phát hiện hỏng**: `tree.json` parse lỗi/checksum lệch → snapshot coi như không tồn tại (ở HIT: rơi đúng nhánh `hit:no-snapshot-for-key`-equivalent trong model mới — nhưng giữ **nguyên chuỗi reason cũ** khi xuất ra `gate-blocked` để không đổi hợp đồng; xem caveat dưới). Blob thiếu/hash lệch khi materialize → cùng cách xử lý: snapshot hỏng được đối xử như không serve được, **không** sinh verdict mới. Lý do tự ràng buộc: mọi verdict string mới đều là thay đổi hợp đồng shadow-log; nếu sau này muốn quan sát riêng, thêm trường detail (tương thích ngược) chứ không thêm verdict.

### 5.5. Di trú từ layout v1

- **Dual-read một đợt release**: `loadMeta`/`loadHashes` không đổi; khi cần cây, store kiểm tra: thư mục snapshot có `tree.json` → đường v2; có cây `compiled/` thật → đường v1 (đọc như hôm nay). Snapshot v1 già đi tự nhiên theo prune 3-per-project.
- **Ghi luôn v2** từ bản build đầu tiên có store v2. Không viết converter hàng loạt (không cần thiết: snapshot mất đi chỉ tốn một full-compile re-baseline cho key đó, đúng pattern chuyển đổi reg2/reg3 đã quen thuộc, §44–§45 measurement).
- **Rollback xuống binary v1**: binary cũ không đọc được snapshot v2 → với key chỉ có bản v2, v1 full-compile và store lại theo layout của nó. Chi phí rollback = một full-compile mỗi key/project. Chấp nhận được và giống mọi rollback trước đây (park binary cũ, §31/§40 measurement); ghi rõ chi phí này trong kế hoạch rollback ở mục 7 thay vì giả vờ rollback là miễn phí.

## 6. Shadow parity mode

### 6.1. Mục tiêu và nguyên tắc

Chạy **quyết định của v2 chỉ-đọc** song song với đường serve thật của v1, ghi kết quả so sánh vào một log riêng, để cutover (mục 7 bước 7) dựa trên bằng chứng chứ không dựa trên cảm giác. Nguyên tắc kế thừa từ thực hành hiện có của repo: cơ chế shadow của stub (`FCC_STUB_SHADOW=1`, `runStubShadow` `stubshadow.go:370`) đã chứng minh mẫu đúng — bọc `recover()`, không bao giờ ảnh hưởng output được serve, không cập nhật stats. Shadow v2 áp đúng mẫu đó ở quy mô toàn quyết định.

Bật bằng `FCC_WRAPPER_V2=shadow`. Khi biến này vắng mặt/`0`: binary hành xử hệt v1 (v2 code nằm trong binary nhưng không chạy) — đây là trạng thái mặc định cho tới bước cutover.

### 6.2. Decision-only nghĩa là gì ở từng tầng

Một spawn có ba tầng quyết định, chi phí shadow tăng dần:

| Tầng | v2 tính những gì | Không làm gì | Bắt được lớp lỗi |
|---|---|---|---|
| **A (mọi spawn)** | discover + fingerprint (gồm cả đường index khi đã bật nó, mục 3) + toàn bộ gates tiền-iso ở mục 2 (P0, P-HIT điều kiện, P-MERGE-eligibility, P-MERGE-PRE tới lúc tính closure) | không copy-out, không restore egen, không staging, không compile, không store | sai lệch fingerprint/key, sai thứ tự gate, sai điều kiện eligibility — lớp lỗi rẻ nhất và nguy hiểm nhất |
| **B (mẫu chọn lọc)** | thêm: cả tầng iso-policy (stub trước, phân loại semantic-skip I2/I3) và, khi v1 đi merge, chạy collect/validate/transform **trong RAM** trên staging sạch của riêng shadow, so canonical output với mergedDir của v1 | không dùng staging của v1, không ghi đè bất cứ thứ gì v1 serve; staging shadow bị xóa ngay sau khi so | sai lệch ở paired-walk/transform/manifest trên dữ liệu thật |

Mặc định chỉ bật **A**; **B bật theo mẫu**: mọi spawn mà v1 verdict ∈ {`PASS`} (đường merge thành công — lúc đó canonical so sánh có ý nghĩa trực tiếp nhất) cộng một tỷ lệ mẫu nhỏ các spawn merge-fallback. Lý do mẫu cho B: chạy full iso lần hai cho mọi merge spawn là nhân đôi chi phí đường đắt nhất; ngân sách overhead đặt mục tiêu <10% median spawn time ở A, và B được đo riêng bằng `isoSec` của chính nó. Cả hai tầng đều nằm trong `recover()` — panic ở v2 ghi một record lỗi vào log v2 và v1 serve bình thường (đúng mẫu `runStubShadow`).

Điểm nối kỹ thuật: model `Decide→Execute` (mục 1.5, bước 2 của lộ trình) là điều kiện để có shadow mà không nhân đôi logic. Trước bước 2, shadow Tier A chỉ chạy được tới các gate đã tách hàm thuần; vì thế thứ tự các bước ở mục 7 đặt shadow ngay sau khi gate pipeline thành dữ liệu.

### 6.3. Ghi và phân loại lệch

- Log riêng `<cacheRoot>/shadow-log-v2.jsonl`, mỗi record một spawn:
  `{"ts","key12","wrapperV2","v1Verdict","v2Verdict","v1Exit","v2Exit","tier","match":"exact|equiv|mismatch","firstDiffGate","v1Reasons","v2Reasons","v2Ms"}`.
  `shadow-log.jsonl` chính **không đổi một byte** ở chế độ shadow.
- Exit code là một phần của so sánh (HIT trả `hitMeta.Exit`, các đường khác trả 0 hoặc exit compiler thật — xem mục 2).
- **Ba lớp kết quả**:
  - `exact`: verdict + exit giống hệt.
  - `equiv`: verdict khác nhưng cả hai đều là fallback của merge cho cùng một spawn, và gate-trace của hai bên cùng chứa ít nhất một gate fail thuộc *cùng một pha* (định nghĩa theo nhóm ở bảng mục 2.2). Lớp này tồn tại vì v1 tự nó không xác định ở các multi-failure (mục 2.3.1): khi nhiều gate cùng fail, "verdict nào được báo cáo" ở v1 phụ thuộc thứ tự duyệt map của Go runtime. v2 sort các vòng lặp đó nên sẽ "lệch" một cách có hệ thống ở đúng các ca này. `equiv` được đếm riêng, báo cáo riêng, và **không** được tính vào thỏa mãn cutover nếu tỷ lệ của nó không giảm/giữ thấp ổn định (ngưỡng cụ thể ở 6.4) — nó là nơi trú ẩn hợp lệ cho nondeterminism đã biết, không phải thùng rác cho bug mới.
  - `mismatch`: còn lại. Mỗi mismatch phải được giải thích bằng tay trước khi bộ đếm cutover chạy lại (6.4).
- `store-failed` đôi-record (mục 2, P-SERVE-COPY) nằm ngoài so sánh này: shadow so "quyết định", không so số lượng record mà v1 ghi thêm bên trong store.

### 6.4. Tiêu chí cutover (đặt cứng, không thương lượng lúc chạy nước rút)

Chuyển `FCC_WRAPPER_V2=serve` chỉ khi **tất cả** thỏa:

1. **≥100 spawn liên tiếp** ở chế độ shadow với **0 `mismatch` không giải thích được**; bất kỳ mismatch nào chưa giải thích thì bộ đếm về 0. (Số 100 kế thừa từ v2-migration-plan giai đoạn 1.)
2. Trong 100 spawn đó có tối thiểu: **10 HIT**, **10 spawn tới được tầng iso** (tức qua hết P-MERGE-PRE), **5 `PASS` đã so ở Tier B**, thuộc **≥2 project khác nhau**, và **≥1 lần khởi động lại editor** (để đường cross-session remap H10 được tập thật).
3. Tỷ lệ `equiv` ≤ 2% và không có cụm `equiv` tập trung ở một pha/gate duy nhất mà chưa có lời giải thích viết thành văn bản.
4. Overhead đo được của Tier A ở median < 5% `ms` của spawn v1 (đọc từ `hashMs`/`v2Ms`); Tier B nằm trong ngân sách đã đặt ở 6.2.
5. Nếu index bền vững (mục 3) đang ở chế độ bật: thêm điều kiện **0 mismatch hash-fast-vs-hash-đầy-đủ** trong các lần tự-kiểm chứng mẫu của shadow (6.2 tầng A chạy cả hai đường băm trên mẫu) — riêng lẻ, không gộp vào bộ đếm 100.

Bật serve = đổi env thành `FCC_WRAPPER_V2=serve`: v2 `Decision` là quyết định được thực thi, v1 pipeline vẫn nằm trong binary như đường fallback một chạm env (xem rollback bước 7, mục 7). Tắt hẳn = bỏ biến → hành xử v1.

## 7. Các bước di trú theo thứ tự, kèm rollback và ước lượng

Nguyên tắc chung (kế thừa v2-migration-plan): strangler-fig, mỗi bước có cổng qua + rollback riêng, không big-bang. Mọi bước thỏa mãn trước khi qua cổng: `scripts/verify_all.py` xanh (`go vet`, `go test -cover`, validate specs, rebuild asar đối chiếu SHA ghim, harness node — script đã có ở `scripts/verify_all.py`) cộng với sandbox suite của wrapper cho các bước đụng hành vi. Ước lượng là ngày công một người (+LLM hỗ trợ), **chưa tính thời gian chờ tích lũy spawn thật** cho các cổng shadow.

| Bước | Việc | Cổng qua (exit gate) | Rollback | Ước lượng |
|---|---|---|---|---|
| **0. Đóng băng baseline + lưới an toàn** | Chốt HEAD làm baseline (đóng băng RegHash — mọi thay đổi thuật toán RegHash sau điểm này đi qua quy trình chuyển đổi riêng như reg2→reg3); mở rộng `verify_all.py` để chạy cả Go test có `-cover`; viết edge-test cho các gate theo audit P0-2 (args/delegate table, `registrationRemapPair` biên, `symbolBad` JSON hỏng, `loadMeta` hỏng, `computeKey` tính xác định, `snapSymbolServeOK` bảng quyết định — vài test đã có như `TestSnapSymbolServeOK`/`TestWaitGoodSymbol` trong `main_test.go`); đưa timeout/sleep vào seam của `Ctx` (giá trị không đổi); chuyển sandbox scripts khỏi Temp tuyệt đối sang `FCC_SANDBOX_BASE` (audit P2-9) | `verify_all` xanh từ repo sạch; coverage gate không giảm; sandbox suite chạy được trên máy không có fixture Temp cũ | Không có gì để rollback (chỉ thêm test/seam) | 1–2 ngày |
| **1. Tách module cơ học** | Phân rã theo bảng 1.2: `serveHit` từ `run()`, cắt `mergeFromIso` theo 8 pha (1.4), gộp resolve real-exe, gộp 3 bản repl-space, gộp 4 index quét thành 1, gộp 2 staging thành `StageIsolated`, tập trung `logShadow` về `Obs.Emit`; **không đổi thứ tự gate, không đổi bất kỳ chuỗi verdict/reason nào** | `go test` + sandbox verdict-for-verdict giống baseline trên ma trận cũ; `go vet`/`gofmt` sạch | Revert dải commit của bước (thuần di chuyển code, không dữ liệu nào bị chạm) | 2–4 ngày (khớp ước lượng P1 của audit) |
| **2. Gate pipeline dạng dữ liệu + `Decide→Execute`** | Chuyển các switch ở `run()` và chuỗi kiểm tra của `tryMergeServe`/`mergeFromIso` thành bảng theo mục 2, có `Decision` + gate trace (chưa ghi trace vào log chính); sort các vòng lặp map đã nêu ở 2.3.1; `run()` thành orchestration mỏng (1.5). Đây là bước duy nhất cố ý đổi hành vi ở một điểm hẹp (multi-failure detail nondeterministic → xác định) | Edge-test cho từng gate trong bảng 2.2 chạy xanh bằng fake snapshot/compiler (không cần compiler thật); sandbox verdict không đổi ngoài lớp `equiv` đã biết | Revert về code bước 1 (vẫn là v1 về mặt hành vi); park exe từng đợt như thói quen hiện tại | 2–3 ngày |
| **3. Shadow parity harness** | Thêm `FCC_WRAPPER_V2=shadow`: Tier A mọi spawn, Tier B theo mẫu (6.2); ghi `shadow-log-v2.jsonl`; viết script tổng hợp báo cáo exact/equiv/mismatch + kiểm tra bộ đếm cutover (6.4) | Chạy thật ≥1 ngày sử dụng editor thường; báo cáo đọc được và phân loại được mọi mismatch phát sinh trong ngày đầu | Bỏ biến env — v2 không chạy, không dữ liệu nào bị chạm ở v1 | 2–3 ngày (không gồm thời gian tích lũy spawn) |
| **4. Fingerprint index + băm song song** | Implement mục 3 sau cờ `FCC_FP_INDEX` (mặc định tắt): index bền vững tmp+rename, băm W worker, revalidation sau lock (3.4.1), `hashMs` vào log v2; ở shadow mode chạy tự-kiểm chứng fast-vs-full theo 6.4.5 | 0 mismatch hash trong ≥100 spawn tự-kiểm chứng; `hashMs` median giảm đo được so với `ms` cũ trên HIT-spawn không đổi; sandbox xanh | Tắt cờ (index thành file mồ côi vô hại, xóa tay khi cần); băm song song giữ lại được cả khi tắt index (chỉ cần chạy với index rỗng) | 2–3 ngày |
| **5. Snapshot store v2** | Implement mục 5 sau cờ `FCC_STORE_V2`: blobs + `tree.json`, commit theo trình tự 5.4, GC+sweep đúng phạm vi, dual-read layout v1; **sửa bug prune toàn cục (mục 0.9) trong bước này** | Test roundtrip store→load→materialize trên fixture (kể cả crash-safety giả lập bằng cách giết process ở giữa commit trong test); snapshot v1 cũ vẫn đọc được; disk dùng giảm đo được trên cache thật sao chép ở sandbox | Tắt cờ → ghi layout v1 như cũ. Lưu ý bất đối xứng đã nêu ở 5.5: snapshot đã ghi theo v2 khi rollback xuống v1 sẽ mất tác dụng (mỗi key tốn một full-compile re-baseline) — chấp nhận, ghi vào release note của bước | 3–5 ngày |
| **6. Parallel iso (tùy chọn, sau khi có dữ liệu)** | Chỉ làm nếu cổng dữ liệu ở 4.3 thỏa: implement shard compile trên nền stub + components (4.2), `mergeFromIso` nhận nhiều `IsoResult`, kiểm chứng theo bộ oracle ở 4.4 trên sandbox trước khi live thử sau cờ `FCC_PARALLEL_ISO` | Toàn bộ oracle 4.4 xanh trên ma trận kịch bản (kể cả lặp 5× xen kẽ); sandbox verdict không đổi trên các case từ chối song song | Mặc định tắt; tắt cờ là đủ. Lỗi ở shard-compile phải rơi về đường tuần tự, không rơi thẳng xuống FULL (để không tệ hơn hiện tại) | 3–5 ngày — **có thể hoãn/cắt** nếu dữ liệu shadow cho thấy tần suất multi-component quá thấp |
| **7. Cutover serve sang v2** | Khi tiêu chí 6.4 thỏa hết: `FCC_WRAPPER_V2=serve` làm mặc định trong bản phát hành (đặt qua build/env của môi trường cài đặt); vẫn giữ kill-switch về đường v1 trong binary tối thiểu một đợt phát hành; soak quan sát `shadow-log.jsonl` (verdict/task như cũ) + `shadow-log-v2.jsonl` tiếp tục ghi ở chế độ so-sánh-ngược nếu muốn | ≥1 tuần live không `mismatch` mới và không regression nào trong các verdict quen thuộc (đặc biệt: không sống lại pattern silent full-compile-loop của §41–§46 measurement) | Đặt lại env về `shadow`/bỏ biến → v1 serve ngay lập tức không cần đổi binary; nếu phải xuống hẳn binary cũ: park exe v1 như các đợt trước, chấp nhận chi phí re-baseline ở 5.5 | 1–2 ngày công + ≥1 tuần calendar soak |

Tổng ước lượng phần bắt buộc (bước 0–5, 7): **12–20 ngày công**, cộng thời gian calendar tích lũy spawn cho bước 3 và soak ở bước 7. Bước 6 là tùy chọn có cổng dữ liệu riêng. Con số này lớn hơn ước lượng "Giai đoạn 1: 5–8 ngày" của v2-migration-plan vì kế hoạch này cộng thêm store v2, fingerprint index, và chi phí duy trì đường v1 song song trong suốt quá trình (strangler) thay vì viết lại và thay thế.

### 7.1. Ba rủi ro lớn nhất

1. **Rủi ro từ tính không xác định của compiler thật (lớn nhất, bao trùm mục 4 và 6).** Trình cấp ID của compiler thay đổi theo generation theo thiết kế (Ghidra findings: các vòng `mapiterinit` trong `GenPreCompileAssembly`/`BuildIdentifierCache`; Phase 1 measurement: `Rule.EventType` chỉ 86.79% ổn định qua generation, ReturnType custom 99.69%). Hệ quả thực tế: (a) byte/manifest thô không thể làm oracle kiểm chứng — mọi so sánh phải qua lớp canonical-theo-tên; (b) chính v1 đã không xác định ở việc *báo cáo verdict nào* khi nhiều gate cùng fail (vòng lặp map pha 6); (c) bất kỳ thay đổi nào ở tầng transform/parallel-iso đều có thể "đúng trên dữ liệu đã thấy, sai trên generation kế tiếp" mà không lộ ra trong một lần test. Giảm thiểu: oracle canonical (4.4), lớp `equiv` có kỷ luật (6.3), sort vòng lặp (2.3.1), và bắt buộc kiểm chứng lặp nhiều lần xen kẽ cho mọi thay đổi tầng này. Không có cách loại bỏ hẳn — chỉ quản lý được.
2. **Rủi ro niềm tin vào mtime của fingerprint index (mục 3).** Nếu có tác nhân nào ghi nội dung mà giữ nguyên size + mtimeNs (restore từ backup kiểu robocopy `/COPYALL`, hay một writer tương lai của editor đặt lại timestamp), index trả hash cũ → `computeKey` va vào snapshot cũ → **serve sai âm thầm** — đúng lớp lỗi tai hại nhất (đã có tiền lệ về mức độ hậu quả: sự cố prefab do registration sai, §19 measurement). Luận chứng ở 3.3 chỉ đứng trên ngữ nghĩa mtime mặc định của HĐH, không phải bảo chứng. Giảm thiểu: mặc định tắt, chỉ bật sau tự-kiểm chứng shadow dài hạn (6.4.5), revalidation sau lock (3.4.1), và đường lui rẻ (tắt cờ = về full-hash). Nếu tổ chức không chấp nhận mức rủi ro này, phương án băm-song-song-không-index vẫn giữ phần lớn lợi ích (3.3) — đây là quyết định cần chốt tường minh ở cổng bước 4, không trôi qua âm thầm.
3. **Rủi ro họ race quanh `EditorGenSymbol.json` (lớn nhất về lịch sử sự cố).** Bốn trong các measurement §40–§46 đều là các vòng lặp full-compile âm thầm do thời điểm ghi/xóa symbol của editor quanh spawn; mỗi lần vá (`waitGoodSymbol` 6s lúc vào, recheck 2s lúc ra, store flagged `SymbolBad`, `snapSymbolServeOK`) đều là một điểm neo vào nhịp editor mà code hiện tại không tài liệu hóa thành hợp đồng. Bất kỳ xê dịch thứ tự nào trong wireframe mới — hash sau lock thay vì trước, symbol-check trước entry-wait, rút ngắn recheck — đều có thể lặng lẽ làm sống lại các vòng lặp đó, và triệu chứng bên ngoài chỉ là "compile chậm lại" chứ không phải lỗi. Giảm thiểu: bảng gate ở mục 2 ghi rõ vị trí các điểm chờ và cột side-effect để đối chiếu; cổng cutover bắt buộc có ít nhất một episode UI-save thật (6.4.2); soi riêng ba verdict `full-nostore`/`hash-incomplete`/`lock-timeout-fallback` trong soak ở bước 7 như canary.

Các rủi ro phụ đã ghi trong thân tài liệu: bug prune toàn cục (mục 0.9, sửa ở bước 5), fixture sandbox trong Temp (mục 0.10, sửa ở bước 0), `wrapperVersion` mặc định cũ (mục 0.8), `setsEqualAny` mù phần tử trùng (2.3.2), và thực tế coverage 15.4% khiến bước 0 là điều kiện tiên quyết chứ không phải phần trang trí.

### 7.2. Điều không nằm trong thiết kế này

- Thay đổi asar/builder (đã có lộ trình riêng trong v2-migration-plan; design doc này chỉ suy ra các nguyên tắc chung: fail-safe về đường gốc, strangler, cổng parity).
- Tối ưu sâu hơn vào compiler thật — deep-dive và Ghidra đều kết luận không có đòn bẩy song song/cache nào bên trong binary compiler; wrapper vẫn là tầng tối ưu đúng.
- Bất kỳ thay đổi nào lên `Schemas`/`wire.go` — chúng chỉ đổi khi protocol của compiler thật đổi, và khi đó là một dự án riêng có test schema riêng.

---

*Evidence chính đã dùng để viết tài liệu này: `wrapper/{main,serve,merge,stubgen,stubshadow,wire,config,verdict,schemas}.go` tại HEAD `f4352d8`; `docs/audits/code-audit-2026-12-11.md`; `docs/audits/v2-migration-plan-2026-12-11.md`; `docs/audits/ghidra-findings.md`; `docs/audits/compiler-deep-dive.md`; `docs/measurements/PHASE1-2-MEASUREMENT.md` mục 1–13 (đo lường compiler/closure/stub) và 29–47 (các thay đổi wrapper v1.0.6→v1.0.15).*