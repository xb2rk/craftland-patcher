# fccompile wrapper — REFACTOR-NOTES

Refactor giữ nguyên hành vi (behavior-preserving) trên source Go của
`fccompile_external` wrapper. Đợt này **không** cài lên live, **không**
ghi đè bản canonical `src/fccompile_wrapper.exe`, **không** đổi
`wrapperVersion` (vẫn `v9.10-reggate`), không đổi env vars,
file layout snapshot hay bất kỳ chuỗi verdict nào trong shadow-log.

- Canonical (không đụng): `src/fccompile_wrapper.exe`
  SHA256 `c52e9a6f176e89a47137360f1dcbf36738569163387f0911c2fbfdb5664df293`
  (trước và sau refactor giống hệt — đã kiểm chứng bằng `Get-FileHash`).
- Bản build lại của đợt refactor: `src/fccompile_wrapper.refactored.exe`
  SHA256 `25917d6293c8ea1b3d0d69dc38f5ce2e98c1c0a5e67e1922788eb07f4011845c`
  Build bằng: `go build -trimpath -ldflags '-s -w' -o fccompile_wrapper.refactored.exe .`
  File này **chưa** được cài đi đâu cả.

## 1. Cấu trúc sau refactor

Module `fcwrap` (package main, go 1.27.5), thư mục `src/`:

| File | Vai trò |
|---|---|
| `main.go` | Entry `run()`: parse args của compiler, delegate khi không đủ `-i/-o/-e/-s`, cache key/hash đầu vào, khoá `.lock`, điều phối HIT → MERGE-SERVE → FULL, store/load snapshot, các chốt nguyên thuỷ: `symbolBad`, `registrationSuffix`/`regFingerprint`/`regGateOK` (registration gate), `normalizedContractHash(es)` (contract gate), `prepRoot` (đặt `.fcc` root trước khi delegate). |
| `serve.go` | `tryMergeServe` (điều kiện đủ để merge: diff hash, xoá/chuyển đổi .fcc/.fcgt, contract gate, special-mode flags, tính closure, thử stub-serve rồi mới isolated-compile), `mergeFromIso` (các pair gate theo space, áp transform, remap ScriptManifest), index theo tên (`enumIndexByName`, `propNameIndex`, `propIndexByID`, `eventIndexByID`), `closureBFS`, `importedGIDs`, `findBlobKind`. |
| `merge.go` | `GenMaps` theo generation, paired walk `collectPairs` (gồm cặp hoá field-17 prop/event), `normMemberID` (bỏ `:line:col`), `transformGraph` (áp map iso→prev theo từng position space), `interfaceSetsEqual`. |
| `stubgen.go` | `stripComments` (bảo toàn newline + string literal) và `makeStubGen`: sinh bản stub chỉ giữ signature, pad dòng trắng để member giữ đúng số dòng gốc (member ID chứa path:line:col). |
| `stubshadow.go` | Chuẩn hoá graph thành chuỗi để so sánh (`canonGraphStr`…), `stageAndCompileStub`, probe shadow `runStubShadow`, đường stub-serve chính `tryStubServeAttempt`, `stubServeEnabled`. |
| `wire.go` | Lớp protobuf wire tự viết (parse/encode varint, length-delimited, fixed), bảng `Schemas`, `decodeMsg`/`encodeMsg`, `unwrapBlob`/`wrapBlob` (field 2 ContentData). |
| `verdict.go` (mới) | Hằng cho mọi chuỗi verdict ghi vào shadow-log (`HIT`, `PASS`, `baseline-stored`, các `fallback-*`). Giá trị giữ nguyên từng ký tự — đây là contract ngoài với log. Hai prefix-check `fallback-manifest-` / `fallback-transform-` cố ý giữ dạng literal. |
| `*_test.go` (mới) | Unit test cho các hàm thuần (xem mục 2). |
| `patches-archive-v2-v54/` | Thư mục lưu trữ patch Python cũ, không thuộc build Go (giữ nguyên, không đụng). |

Luồng `run()` (đã có comment trong code, tóm lại):

1. **HIT**: snapshot đúng cache key, cùng editor session (cùng `ParentPID`),
   cùng cwd, editorGen hiện tại không `symbolBad`, qua registration gate,
   fingerprint editorGen khớp, manifest load được → copy snapshot ra, replay
   stdout/stderr đã lưu, ghi verdict `HIT`.
2. **MERGE-SERVE**: snapshot gần nhất của cùng project, editorGen hai phía đều tốt
   và khớp fingerprint, qua registration gate → `tryMergeServe`; thành công thì
   restore editorGen của snapshot đè lên bản mới sinh, copy merged output ra,
   lưu snapshot mới.
3. **FULL** (và fallback của mọi thất bại ở trên): delegate compiler thật
   (có retry cho lỗi "new file stream error"), lưu snapshot nếu exit 0 và
   editorGen không bad.

**Hợp đồng ngoài không đổi** (đừng đổi khi sửa tiếp):

- Env: `FCC_WRAPPER_DEBUG` (logf), `FCC_STUB_SERVE=0` (tắt stub-serve),
  `FCC_STUB_SHADOW=1` (bật probe shadow sau isolated compile).
- Cache root: `%LocalAppData%\craftland-fccompile-cache` (qua
  `os.UserCacheDir`), fallback `<exeDir>/.fc-cache`. Trong mỗi thư mục
  theo-key: `compiled/`, `editorGen/`, `stdout.bin`, `stderr.bin`,
  `hashes.json`, `meta.json` (gồm `RegHash`), `contracts-normalized.json`;
  staging qua `<key>.stage` rồi rename; khoá `.lock`; log `shadow-log.jsonl`.
- Compiler thật được tìm cạnh wrapper: `fccompile_external.real.exe`,
  fallback `fccompile.exe`; thiếu cả hai → exit 3.

## 2. Cách chạy test / build lại

Trong `fccompile-wrapper/src` (Windows, pwsh, Go 1.27.5 trong PATH):

```pwsh
gofmt -l .
go vet ./...
go test ./...            # hoặc: go test -v ./...   /   go test -run TestNormMemberID -v .
go build -trimpath -ldflags '-s -w' -o fccompile_wrapper.refactored.exe .
```

Lưu ý: build ra `*.refactored.exe` khi refactor/chưa được duyệt cài.
Chỉ khi được yêu cầu cài live mới build/ghi đè `fccompile_wrapper.exe` canonical
và copy sang thư mục đích (đợt này không làm).

Test hiện có (đều là test hàm thuần, không cần compiler/editor thật):

| File | Test | Phủ cái gì |
|---|---|---|
| `merge_test.go` | `TestNormMemberID` | Bỏ `:line:col`; không bỏ khi thiếu/sai một nửa; path Windows (`C:/…`); chỉ bỏ đúng cặp cuối. |
| `main_test.go` | `TestDiffHashes` | modified/added/deleted + thứ tự sort + rỗng. |
| `main_test.go` | `TestRegistrationSuffix` | Fixture JSON: suffix bắt đầu bằng `_`/đứt giữa chừng ở `.`, không có prefix, thiếu file, "first occurrence wins". |
| `main_test.go` | `TestRegFingerprintExtFiltering` | Temp dir: đổi `.png`/`.txt`/`.mp3`/`.fcg` không đổi fingerprint; đổi `.prefab` hoặc thêm `.PREFAB` (chữ hoa) thì đổi. |
| `main_test.go` | `TestNormalizedContractHashStable` | Đổi comment/whitespace thì hash không đổi; đổi nội dung thì đổi; thiếu file → `""`. |
| `serve_test.go` | `TestClosureBFS` | Manifest map mẫu: cycle, đỉnh lạ làm lá, phần tử Scripts không-phải-string bị bỏ, manifest rỗng/nil. |
| `stubgen_test.go` | `TestStripComments` | Line/block comment; giữ nguyên số newline; giữ `//` và `/* */` trong string literal kể cả sau escape-quote; comment dở dang tới EOF. |
| `wire_test.go` | `TestWireRoundtrip`, `TestWireEmptyMsg` | Tự dựng Msg nhỏ (Graph→Rule→FuncCaller→VarValue, gồm KVar/KStr/KPacked/KFixed/KOpaque + 1 unknown field): encode→decode so cấu trúc đệ quy, re-encode byte-identical, wrap/unwrap blob. |

Kết quả khi viết notes này (2026-12-11): `gofmt -l .` sạch,
`go vet ./...` pass, `go test ./...` pass toàn bộ.

## 3. Refactor này đã đổi gì (chỉ những điểm an toàn)

- **Gom hằng verdict** vào `verdict.go` và thay các literal rải rác trong
  `main.go`/`serve.go` bằng hằng (kể cả trong switch ở `tryMergeServe`).
  Giá trị chuỗi không đổi một ký tự nào; đã grep xác nhận ngoài `verdict.go`
  chỉ còn đúng 2 literal prefix `fallback-manifest-`/`fallback-transform-`.
- **Thêm doc comment** cho các chốt ngữ nghĩa còn thiếu: `symbolBad`,
  `normalizedContractHash` (contract gate), `run` (tổng quan 3 tầng),
  `closureBFS`, `enumIndexByName`, `transformGraph` (field-17 remap),
  bảng `Schemas` (wire.go). Sửa chỗ comment đặt sai chỗ: khối comment của
  `propIndexByID`/`propNameIndex` trong `serve.go` bị chồng lên nhau —
  đã tách đúng hàm.
- **Xoá dead code đã chứng minh** (grep toàn bộ src trước khi xoá):
  - `serve.go` `enumIndexByName`: biến `prev` + `_ = prev` vô nghĩa
    (đã đổi thành `_, exists`).
  - `main.go` `run`: `prevMeta` không bao giờ được đọc
    (đã đổi thành `_` trong phép gán).
  - Với **hàm**: grep mọi định nghĩa `func` đều còn caller trong src, nên đợt này
    không xoá hàm nào.
- Không đổi logic, không đổi tên/file layout/env, không đổi `wrapperVersion`.

## 4. Điểm giòn — cần rà lại mỗi lần compiler đổi protocol

Xếp theo mức độ có thể vỡ âm thầm:

1. **`wire.go` — bảng `Schemas`**: field number/kind/sub-message của
   Graph/Rule/VarDef/FuncCaller/VarValue/Assembly/… là bản soi của protobuf thật.
   Compiler đổi số field hoặc đổi kind (packed ↔ lặp, varint ↔ fixed…) thì
   decode/encode, paired walk, field-17 remap, `hasUnknownFields` đều đi theo
   layout sai — tệ nhất là sai mà không fallback. Field lạ được giữ trong
   `Msg.U` và bị `hasUnknownFields` chặn ở merge path.
2. **Số field cứng rải trong merge.go/serve.go/stubshadow.go**: VarValue field 5
   (IntValue), 14 (MapValue), 17 (Int64Value dùng lại làm ID); FuncCaller field
   3/7/8/9; các offset trong `collectGraphSpaceIDs`/`transformGraph`.
   Đổi protocol phải sửa đồng bộ với `Schemas`.
3. **Field-17 remap theo tên hàm**: space "prop"/"event" được chọn bằng
   `strings.Contains` trên `ReplicationData` /
   `DispatchEventToEntity` / `BroadcastCustomEvent` (lặp ở 3 chỗ:
   `collectPairs`, `transformGraph`, `replSpaceOfFunc`). Compiler/library đổi
   tên API này thì remap tắt lặng lẽ → dựa vào `unmapped` để fallback.
4. **Member ID dạng `path:name:line:col`** (`normMemberID`) và việc
   `makeStubGen` pad dòng trắng giữ đúng line từng member. Đổi định dạng ID
   (thêm segment, bỏ col…) là vỡ khớp member giữa hai generation.
5. **Registration gate**: chuỗi `EDITOR_GEN_RESOURCE_REGISTERATION_ID`
   (đúng chính tả "REGISTERATION" trong file thật) được tìm bằng
   `strings.Index` lần đầu tiên trong `EditorGenSymbol.json`, suffix lấy theo
   tập ký tự `[A-Za-z0-9_-]`. Đổi tên key/định dạng JSON là gate mất tín hiệu.
   `symbolBad` cũng dựa heuristic `ERes*` có Items rỗng hết.
   `egenFingerprint` chỉ tính `.fcc` + `editorGensymbol.json` (so tên
   không phân biệt hoa thường).
6. **Giả định "stable registry"**: cặp iso→prev của sigtype/vartype/defparam
   và các ID return/event < 100000 phải là identity; ID tự đặt ≥ 100000 được
   phép trôi nhưng phải khớp **tên** đã resolve. Đổi ngưỡng này ở compiler là
   phải rà lại `mergeFromIso`.
7. **Tên phải duy nhất trong một generation**: type/enum/event/prop name trùng
   → các index theo tên báo ambiguous/fallback. Tên mới trùng tên cũ khác ID
   là điểm cần đặc biệt chú ý.
8. **`ScriptManifest.json`**: remap chỉ biết các field `Scripts`,
   `ComponentItems`, `EnumItems`, `EventItems`, `PartialPropItems`;
   field mới xuất hiện → `fallback-manifest-shape`. `StringCollection.json`
   bị so sánh byte-equal giữa snapshot và bản iso.
9. **Tên file blob đã mã hoá**: `findBlobKind` giải base64 phần đuôi tên file
   (có tiền tố không phải base64) và neo vào component `./`. Đổi cách đặt tên
   blob là mất blob.
10. **Cache key thà thiếu còn hơn thừa**: `computeKey` chỉ gồm cwd, toàn bộ args,
    hash `Libraries/*.library`, `fcconfig.json` và hash đầu vào `.fcg/.fcc/.fcgt`
    (+ `.meta`) nằm dưới các thư mục `-i`. Đầu vào compiler nào không nằm trong
    danh sách này thì HIT/MERGE dựa hoàn toàn vào các gate còn lại (egen
    fingerprint, registration gate, manifest…).
11. **Contract gate** (`normalizedContractHash`): strip comment rồi gộp
    whitespace bằng `strings.Fields`. `stripComments` chỉ nhận diện string
    ngoặc kép `""` kèm escape — giả định mã nguồn không có char literal/raw string.

## 5. Nghi ngờ bug đã ghi nhận — đợt refactor này KHÔNG sửa (đã chủ ý giữ hành vi)

1. `setsEqualAny` (serve.go) **không phân biệt phần tử trùng lặp**: độ dài bằng
   nhau + mọi phần tử của vế sau đều thuộc tập của vế trước là đủ pass.
   Ví dụ trước `[A,B]`, sau `[A,A]` vẫn pass. Hàm này đang dùng để so
   `Scripts` trong manifest (`mergeFromIso`). Manifest thật gần như không có
   phần tử trùng, nhưng về nguyên lý là false-positive. Sửa sẽ đổi verdict từ
   PASS sang fallback → cố ý không sửa trong đợt behavior-preserving này.
2. `valueFlags` trong `run()` có mục chết: `-elog: false` (lookup false =
   không có) và `-agent`/`-session` không bao giờ tới được vì vòng lặp đã chặn
   delegate-direct trước khi tra bảng. Xoá được nhưng nằm ở arg parser nhạy
   cảm nên chỉ ghi nhận.
3. `regGateOK`: nếu **cả hai** suffix đều `""` (thiếu file/prefix) thì gate
   suffix coi như đạt và chỉ còn dựa vào `RegHash`. Snapshot cũ chưa có
   `RegHash` thì luôn rớt gate (chủ ý — một lần full compile sẽ dựng lại).
4. `closureBFS` thực chất là DFS bằng stack (đã ghi comment). Kết quả là tập
   hợp nên đúng, nhưng tên gây hiểu nhầm.
5. `key[:12]` trong `run()` giả định key dài ≥ 12. Hiện luôn đúng vì
   `computeKey` trả hex SHA-256 (64 ký tự); nếu đổi `computeKey` thì phải rà chỗ này.
6. `storeSnapshot` xoá `cacheDir` cũ rồi mới rename thư mục `.stage` vào —
   có cửa sổ crash giữa hai thao tác mà snapshot biến mất. Đang được `.lock`
   bảo vệ khỏi race giữa các process, nhưng không atomic.
7. Vòng seed cho graph mới trong `mergeFromIso` có điều kiện
   `int64(id) < 0` trên `uint64` — chỉ đúng nghĩa với các ID mang dấu đã
   tràn (sentinel dạng int64 âm). Hành vi hiện tại được giữ nguyên; khi đọc code
   đoạn này dễ hiểu nhầm là dead condition.
8. `propIndexByID` và `propNameIndex` quét thư mục compiled trùng lặp
   (chỉ là tốn hiệu năng, không phải bug).
9. `normalizedContractHash` gộp whitespace **kể cả bên trong string literal**
   (vì dùng `strings.Fields` sau strip comment): đổi khoảng trắng trong chuỗi
   của contract có thể bị coi là no-op. Contract thật ít khi gặp trường hợp này, nhưng cần biết.

## 6. Kiểm chứng của đợt refactor

- `go build -trimpath -ldflags '-s -w'` thành công (exit 0), ra
  `fccompile_wrapper.refactored.exe` với SHA256 ở đầu notes; file này không được
  cài lên live và `fccompile_wrapper.exe` canonical giữ nguyên hash như trước.
- `gofmt -l .`: sạch. `go vet ./...`: pass. `go test ./...`: pass
  (kể cả TestWireRoundtrip, TestStripComments, TestNormMemberID, … như mục 2).
- Editor không được chạy trong đợt này; việc kiểm chứng end-to-end với compiler
  thật thuộc về bước cài thử riêng.

## 7. Đợt refactor chuyên sâu (config / schemas / compiler gate / atomic store)

Đợt này vẫn không cài lên live, không đổi env var/file layout snapshot
và không đổi bất kỳ verdict string nào đã tồn tại. Hai thay đổi hành vi
an toàn được chủ đích áp dụng: compiler-hash gate (mục 7.3) làm snapshot
cũ tự rơi về full compile khi compiler đổi, và storeSnapshot đổi sang
mẫu rename-restore (mục 7.4), xử lý ghi nhận cũ ở mục 5.6.

### 7.1 config.go

Thêm config.go gom các hằng biên vào một nơi; code cũ trong
main.go/serve.go/stubshadow.go dùng lại các hằng này (giá trị
chuỗi/giờ giữ nguyên từng ký tự):

- Env: envWrapperDebug (FCC_WRAPPER_DEBUG), envStubServe
  (FCC_STUB_SERVE), envStubShadow (FCC_STUB_SHADOW).
- Tên file snapshot/layout: scriptManifestName, editorGenSymbolName,
  snapshotHashesName, snapshotMetaName, contractsNormalizedName,
  snapshotStdoutName, snapshotStderrName, lockFileName (.lock),
  fcConfigName, shadowLogName, stringCollectionName; thư mục
  assetsDirName, librariesDirName, compiledDirName,
  editorGenDirName, hậu tố extFCCB, snapshotStageSuffix,
  snapshotOldPrefix; compiler thật realExePrimaryName /
  realExeFallbackName; cache cacheFallbackDirName / cacheDirName.
- Timeout: lockWaitTimeout (240s), staleLockAge (10 phút),
  lockPollInterval (250ms), waitStableEgenTimeout (3s) /
  waitStableEgenPoll (250ms).
- defaultBoundary, registrationIDPrefix
  (EDITOR_GEN_RESOURCE_REGISTERATION_ID, giữ nguyên chính tả của
  compiler), regFingerprintExts (.prefab/.ui/.scene/.fab) và
  inputHashExts (.fcg/.fcc/.fcgt cho fileHashes).
- wrapperVersion chuyển từ const sang var wrapperVersion =
  "v9.10-reggate" trong config.go (giá trị mặc định không đổi) để
  build bằng -ldflags -X main.wrapperVersion=<ver> được; đã kiểm
  chứng build thử với -X main.wrapperVersion=9.9.9-xtest (exit 0,
  file thử đã xoá sau khi kiểm).

### 7.2 schemas.go

Thêm schemas.go với hằng thứ tự field cho đủ 17 message trong bảng
Schemas (Graph, Rule, VarDef, FuncCaller, FuncDefParam, VarValue,
MapValue, Assembly, TypeTree, UgcType, TypeProp, TypeComp, EnumType,
EnumItem, CustomEvent, CustomAPI, CustomParam). Bảng Schemas trong
wire.go giữ nguyên không đổi một số nào.

Đã thay literal số field trần bằng hằng ở những chỗ đọc được rõ ràng
trong merge.go (genMaps, collectPairs gồm walkVV/walkFunc/
pairField17IDs, transformGraph gồm trVV/trFunc/graph switch và
các so sánh fn2), serve.go (index builders propNameIndex/
propIndexByID/eventIndexByID, collectGraphSpaceIDs) và
stubshadow.go (canonVarValueStr switch, canonFuncStr,
canonGraphStr, replSpaceOfFunc).

Literal số field còn sót — cố ý giữ nguyên, kèm lý do:

- merge.go byID(dec, field) (nội bộ msgStr(e, 1), msgStr(e, 2))
  và interfaceSetsEqual's setOf(m, f) (msgStr(e, 1), msgStr(e, 2)):
  phần tử có thể là VarDef hoặc FuncCaller — cả hai đều có
  1=ID, 2=Name trong Schemas, nhưng không có một hằng duy nhất mang
  cả hai nghĩa để thay tại chỗ generic này. Call site truyền field đã
  dùng hằng (graphFieldVariables/graphFieldFunctions).
- Thân các hàm generic nhận field làm tham số (định nghĩa
  msgStr/msgVar/msgList/msgFirst/msgPacked dùng m.V[f], serve.go
  addAll dùng m.V[field], stubshadow.go reprVarLocal(m, f) và
  vòng lặp v.V[num], merge.go transform dùng out.V[num]/
  ns.V[fn2]/mv.V[fld]): đây là biến lặp/tham số, không phải literal
  lựa chọn field; các phép so sánh với chúng ở nơi type cụ thể đã dùng
  hằng.
- wire.go: số wire type (0/1/2/5), dịch bit, và field 2 của blob
  envelope (unwrapBlob/wrapBlob, ContentData) — nằm ngoài danh sách
  17 message và ngoài phạm vi thay thế; bảng Schemas không đổi.
- Các số không phải field giữ nguyên: ngưỡng 100000, độ dài truncate
  300/200, padding base64 4, mode 0/1 của remapItems, backoff
  trong fullCompile, hậu tố .fcc/.fcgt/.library/.meta ở các check
  rải rác (chỉ fileHashes/regFingerprint được gom vào map trong
  config.go), tiền tố đường dẫn Temp/UGCLanguage trong isoArgs
  (phần editorGen/EditorGenSymbol.json đã dùng hằng), và các map
  field số trần trong wire_test.go (fixture kiểm tra trực tiếp lớp
  wire). Thứ tự field khai báo 5-trước-4 của CustomEvent trong bảng
  Schemas cũng giữ nguyên.

### 7.3 Compiler-hash gate

- Meta thêm field CompilerHash string (snapshot cũ thiếu field này
  đọc ra chuỗi rỗng).
- compilerHashOf(path) (main.go): SHA-256 của file, cache trong
  biến package compilerHashCache theo path và được invalidate khi
  size/mtime đổi. Không đọc được file trả chuỗi rỗng.
- Tại hai điểm gọi storeSnapshot trong run() (nhánh MERGE-SERVE
  thành công và nhánh FULL), Meta.CompilerHash được set bằng
  compilerHashOf(realExe). Ngoài ra storeSnapshot tự điền
  compilerHashOf(realExePath()) khi field còn rỗng (không ghi đè
  giá trị đã set rõ ràng ở call site).
- Cổng HIT trong run() chỉ đạt khi compilerHashGateOK(meta, realExe):
  hash hiện tại khác rỗng, meta.CompilerHash khác rỗng và bằng nhau
  (rỗng = không khớp). Đầu tryMergeServe, ngay cạnh regGateOK, thêm
  compilerHashOKForDir(prevDir, realExePath()); lệch thì trả verdict
  mới verdictFallbackCompilerChanged = "fallback-compiler-changed"
  (thêm vào verdict.go, không verdict cũ nào bị đổi). Hệ quả:
  snapshot lập trước đợt này, hoặc lập bởi compiler đã cập nhật, đều
  tự rơi về full compile và được store lại với hash mới một lần.

### 7.4 storeSnapshot nguyên tử hơn

Thay mẫu xoá-thẳng (RemoveAll(cacheDir) rồi rename .stage vào)
bằng lưới an toàn: nếu cacheDir tồn tại thì rename sang
cacheDir.old-<unixnano>; rename stage vào cacheDir; thành công thì
xoá thư mục .old-*; rename stage thất bại thì rename .old-* trở
lại cacheDir rồi mới dọn stage và trả false. Các biên cũ giữ
nguyên: chưa có cacheDir thì không tạo .old-*, stage build lỗi
(!ok) vẫn dọn stage và không đụng snapshot cũ trước khi tới đoạn
rename. Phần cửa sổ còn lại (ghi nhận ở đây, không che giấu): crash
cứng đúng giữa hai rename vẫn để lại cacheDir trống tên với bản cũ
nằm ở .old-<ts>, và chưa có bước quét dọn/đón .old-* mồ côi khi
khởi động — lần storeSnapshot sau chỉ dọn đúng thư mục .old-* do
chính lần đó tạo.

### 7.5 Test mới và kiểm chứng đợt này

Test mới trong refactor_test.go (toàn bộ test cũ vẫn PASS):

- TestCompilerHashOf: file tạm, hash đúng SHA-256 tự tính, đọc lại
  từ cache, ghi đè khác size thì hash mới, file thiếu/path rỗng trả rỗng.
- TestCompilerHashGate: meta thiếu CompilerHash không qua gate kể cả
  khi compiler tồn tại; khớp thì qua; lệch/garbage/thiếu compiler đều
  rớt; dạng thư mục compilerHashOKForDir (không meta / meta cũ / meta
  khớp / meta lệch); hằng verdict fallback-compiler-changed.
- TestStoreSnapshotRoundtrip: thư mục tạm, store rồi đọc lại
  meta/compiled/stdout/stderr/hashes/contracts; store lần hai ghi đè
  vẫn nguyên vẹn, cập nhật blob mới, không còn thư mục .old-/.stage sót.
- TestSchemaFieldConstants: mỗi hằng trong schemas.go có mặt trong
  Schemas tương ứng và Name khớp bảng (đủ 17 message).

Kết quả (2026-12-11, thư mục module root đã flatten, không còn src/):
gofmt -l . sạch, go vet ./... pass, go test ./... pass toàn bộ.
Build bằng go build -trimpath -ldflags '-s -w' -o fccompile_wrapper.exe .
thành công, SHA256 bbcdd9a8bddb977eb72b8e9c7738c5ec40016be4324aff7ec1f338ea113ff20d.
file exe trong thư mục này chưa được cài lên live.
