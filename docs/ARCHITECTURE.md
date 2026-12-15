# Kiến trúc hệ thống vá Craftland Studio

Tài liệu này mô tả cách hai artifact đang cài phối hợp với nhau: **fccompile wrapper** (Go, thay vị trí gọi compiler) và **app.asar đã vá** (Electron shell của editor). Mọi khẳng định kỹ thuật trong tài liệu này truy được về [README gốc](../README.md), [đo lường Pha 1–2](history/measurements/PHASE1-2-MEASUREMENT.md) hoặc REFACTOR-NOTES của v1 (tại git tag `v1.0.22`).

> Trạng thái repo hiện tại: **v2 là đường chính** (`cmd/fcwrap` + `internal/wrapper`, module `craftland`; asar gồm loader candidate + spec patches). Nguồn wrapper v1 giữ tại git tag `v1.0.22` trên GitHub (không còn trong HEAD). Tài liệu này mô tả hành vi hệ thống chung của cả hai thế hệ; khi dẫn chứng theo file thì đó là file v2 trừ khi ghi rõ v1. Mục lục tài liệu: [docs/README.md](README.md).

## 1. Sơ đồ luồng

### 1a. Biên dịch: editor spawn → wrapper → compiler thật

```text
Craftland Studio (editor)
  │  spawn fccompile_external.exe  (file này thực chất là wrapper Go)
  │  với các tham số của compiler: -i/-o/-e/-s/-g/-bnd/-d ...
  ▼
fccompile wrapper  (cmd/fcwrap + internal/wrapper, module craftland)
  │  Thiếu đủ tham số -i/-o/-e/-s → delegate thẳng compiler thật, không cache.
  │  Tính cache key từ: cwd + toàn bộ args + hash Libraries/*.library
  │  + fcconfig.json + hash đầu vào .fcg/.fcc/.fcgt (+ .meta) dưới -i.
  │
  ├─ HIT ─────────────── snapshot khớp key + cùng ParentPID/cwd/session,
  │                      editorGen không bad, qua registration gate,
  │                      fingerprint khớp, manifest load được
  │                      → chép compiled/ + editorGen/ của snapshot ra,
  │                        replay stdout/stderr đã lưu. Verdict: HIT.
  │
  ├─ MERGE-SERVE ─────── snapshot gần nhất cùng project, hai phía editorGen
  │                      tốt + khớp fingerprint + qua registration gate
  │                      → tryMergeServe (mục 2) → thành công thì chép merged
  │                        output ra, restore editorGen của snapshot đè lên
  │                        bản editorGen mới sinh, lưu snapshot mới. Verdict: PASS.
  │
  └─ FULL ────────────── mọi trường hợp còn lại (kể cả mọi fallback ở trên)
                         → delegateCapture compiler thật
                           (fccompile_external.real.exe cạnh wrapper,
                            fallback fccompile.exe; thiếu cả hai → exit 3),
                           có retry khi output chứa "new file stream error"
                           (backoff 1s rồi 2,5s, re-prepRoot giữa các lần)
                         → exit 0 và editorGen không bad thì lưu snapshot.
                           Verdict: baseline-stored (lần đầu) hoặc fallback-*.
```

Trước mỗi lần delegate, `prepRoot` đặt các file `.fcc` ở root của project (xem `Run()`/`runCanonical` trong `internal/wrapper/entry.go`; lịch sử v1 tại REFACTOR-NOTES của tag `v1.0.22`).

### 1b. Đóng gói và chạy game: export → packages → game

```text
Editor export (trong asar: chunk common~EGD, luồng Ie.Export)
  │  Ghi Cache/packages/<uuid>/<platform> và Cache/Atlas/<id>/*.pck
  │  (stock ghi lại toàn bộ mỗi Run; Tier-3 bỏ qua khi fingerprint khớp)
  ▼
Cache/packages + Cache/Atlas trên đĩa  (+ sidecar .fp.json khi có Tier-3)
  │  Editor phục vụ tài nguyên cho game/Unity qua cơ chế gốc của stock;
  │  renderer nhận UpdateResourceByData (warn per-resource đã tắt ở bản vá).
  ▼
Game load được tài nguyên sau khi cổng suffix ở
acceptance/RUNBOOK.md cho MATCH (xem mục 3a).
```

Stock mỗi lần Run đều xoá `Cache/packages` rồi gzip + ghi lại toàn bộ; Tier-3 (`tier3-egd`) skip bước ghi lại khi sidecar khớp (chi tiết tại [atlas-tier3-ACCEPTANCE](history/asar-reports/atlas-tier3-ACCEPTANCE.md), nghiệm thu bằng `crafttool accept packages` — snapshot/compare chỉ đọc, không sửa project).

### 1c. Luồng đọc tài nguyên ở editor (phần app.asar phụ trách)

- Main process (`background.js`) của stock có sẵn một cache-server phục vụ file từ `Cache/` cho renderer.
- Bản vá **không** thay cơ chế phục vụ gốc này nữa: mọi biến thể RAM cache / header immutable đều đã bị loại qua thực nghiệm khoanh vùng (mục 21 của [đo lường](history/measurements/PHASE1-2-MEASUREMENT.md), xem [ADR-004](decisions/ADR-004-reject-cache-server.md)).
- Các vá asar còn sống trên bản cài cuối (final3 `baee1c59...`): Tier-3 skip `.pck`, scene COW + gzip stash, tắt warn, đọc mesh song song, `backgroundThrottling=!1` (cho thông khi minimize).

## 2. Ranh giới từng thành phần

| Thành phần             | Nằm ở đâu trong repo                                                                                                                                                                                                                                                                                                 | Trách nhiệm                                                                                                                                                                                                                                                                                                                                                    | Không làm gì                                                          |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| Wrapper biên dịch (Go) | `cmd/fcwrap` (main) + `internal/wrapper/` (`entry.go`, `serve.go`, `merge.go`, `message.go`, `verified.go`, `verdict.go`); cơ chế stage/park/publish snapshot ở `internal/store/snapshot.go`; định danh generation (fp-index, symbol split, gen-maps) ở leaf `internal/generation/` (shim alias tạm ở `genalias.go`) | Chặn cuộc gọi compiler của editor; HIT/MERGE/FULL; replay stdout/stderr; lưu snapshot trong cache root; policy Meta/eligibility/retry/prune nằm ở wrapper (`store.go`), `internal/store` chỉ lo đường dẫn/byte/rename. publish snapshot dùng một writer chung `publishVerifiedPair` (`verified.go`) cho HIT/rebind/merge; full vào contract bằng cặp live rỗng | Không sửa nguồn `.fcg`; không khởi động editor; không đụng `app.asar` |
| Compiler thật          | `fccompile_external.real.exe` cạnh wrapper trên máy cài (ngoài repo)                                                                                                                                                                                                                                                 | Biên dịch dứt điểm khi FULL; là nguồn của mọi output "đúng generation"                                                                                                                                                                                                                                                                                         | Không nằm trong repo; repo chỉ chứa wrapper bọc quanh nó              |
| Cache-server stock     | Bên trong `app.asar` gốc của Studio (main process)                                                                                                                                                                                                                                                                   | Phục vụ file `Cache/` cho renderer theo cơ chế gốc                                                                                                                                                                                                                                                                                                             | Repo **không** vá nó nữa (ADR-004)                                    |
| Patch-spec asar        | `asar/specs/*.spec.json` + `crafttool asar build`                                                                                                                                                                                                                                                                    | Áp các thay thế theo neo chuỗi lên stock, đóng gói lại kèm integrity, tự kiểm chứng unchanged == stock                                                                                                                                                                                                                                                         | Builder không tự cài lên bản thật, không khởi động editor             |
| Acceptance checkers    | `crafttool accept logs`, `crafttool accept packages`                                                                                                                                                                                                                                                                 | Chỉ đọc: đếm marker trong log FE (`%APPDATA%/FE/logs`), snapshot/compare `Cache/packages` + `Cache/Atlas`, kiểm tra suffix đăng ký ở 3 nơi trên đĩa                                                                                                                                                                                                            | Không sửa project gốc, không sửa bản cài                              |

Cache của wrapper nằm tại `%LocalAppData%\\craftland-fccompile-cache` (qua `os.UserCacheDir`), fallback `<exeDir>/.fc-cache`. Mỗi thư mục theo-key chứa `compiled/`, `editorGen/`, `stdout.bin`, `stderr.bin`, `hashes.json`, `meta.json` (gồm `RegHash`), `contracts-normalized.json`; staging qua thư mục stage duy nhất cạnh đích (`StageSnapshot` trong `internal/store/snapshot.go`, cùng volume) rồi park/rename (`PublishStage`, trả bản cũ lại khi rename lỗi); khoá `.lock`; log `shadow-log.jsonl` (chi tiết lịch sử tại `fccompile-wrapper/REFACTOR-NOTES.md` mục 1, nguồn v1 tại git tag `v1.0.22`, không còn trong HEAD).

## 3. Các chốt an toàn theo lớp

Nguyên tắc xuyên suốt: **nghi ngờ thì full compile**. Mọi chốt bên dưới trượt đều rơi xuống FULL (delegate compiler thật) — output chậm hơn nhưng đúng, không bao giờ serve một kết quả đáng ngờ. Chuỗi verdict ghi vào `shadow-log.jsonl` là hợp đồng ngoài (định nghĩa một chỗ trong `verdict.go`, đừng đổi tên chuỗi).

### 3a. Lớp định danh generation — fingerprint và registration gate

- **egenFingerprint**: băm các file `.fcc` + `editorGensymbol.json` trong editorGen (so tên không phân biệt hoa thường). HIT/MERGE chỉ được xét khi fingerprint hai phía khớp; snapshot mang editorGen cũ bị chặn khi editor/library thay đổi làm đổi registration space (giới thiệu ở bản v9.8-newfile, mục 17 đo lường).
- **Registration gate** (`regGateOK`, [ADR-003](decisions/ADR-003-registration-gate.md)): chặn HIT/MERGE khi (a) hậu tố của `EDITOR_GEN_RESOURCE_REGISTERATION_ID...` trong `EditorGenSymbol.json` của snapshot khác của editorGen hiện tại, hoặc (b) `RegHash` — hash nội dung các file `.prefab`/`.ui`/`.scene`/`.fab` — khác snapshot. Snapshot cũ chưa có `RegHash` bị coi là lệch (một lượt full compile để thiết lập lại). Đây là chốt vá trực tiếp sự cố "mất đăng ký prefab" (mục 19 đo lường).

### 3a-bis. Lớp hợp đồng — contract gate

- `normalizedContractHash` (trong `main.go`): strip comment rồi gộp khoảng trắng bằng `strings.Fields`, băm văn bản đã chuẩn hoá của từng `.fcc`/`.fcgt`.
- Sửa `.fcc`/`.fcgt` được phép qua đường merge **chỉ khi** văn bản chuẩn hoá giống hệt bản ghi trong snapshot (`contracts-normalized.json` lưu lúc store): đổi comment/whitespace PASS; mọi thay đổi ngữ nghĩa (kể cả đổi giá trị mặc định của tuple — thứ được compiler nhúng vào graph của file tiêu thụ) bị chặn ngay trước iso-compile và rơi thẳng xuống full compile (mục 16 đo lường). Giới hạn đã biết: chuẩn hoá gộp whitespace kể cả bên trong string literal, và `stripComments` chỉ nhận diện string ngoặc kép kèm escape — giả định mã nguồn không có char literal/raw string (REFACTOR-NOTES v1 tại git tag `v1.0.22`, mục 4–5).

### 3b. Lớp ngữ nghĩa của merge — các cổng trong tryMergeServe/mergeFromIso

Thử lần lượt: **stub-iso trước** (đường chính, xem mục 3d), thất bại vì lý do không thuộc ngữ nghĩa mới thử **full-iso** dự phòng, cuối cùng FULL. Các cổng, theo thứ tự xuất hiện trong các verdict `fallback-*`:

1. Diff hash đầu vào (added/deleted/contract-or-delete, `fallback-added-deleted`, `fallback-contract-or-delete`); file đã sửa phải có trong manifest của snapshot (`fallback-changed-not-in-prev-manifest`).
2. Assembly/contract thay đổi (`.fcc`/`.fcgt` đổi ngữ nghĩa) → `fallback-assembly-changed`.
3. Special-mode flags của compiler → `fallback-special-mode`.
4. Closure: tính tập graph phụ thuộc bằng BFS trên `ScriptDepend` của manifest (`closureBFS` trong `serve.go` — thực chất là DFS bằng stack, kết quả là tập hợp nên đúng).
5. Interface: tập chữ ký hàm/biến thành viên trước–sau phải bằng nhau (`interfaceSetsEqual`), đổi chữ ký → `fallback-interface-changed`.
6. Paired-walk: ghép cặp mọi call site / tham số / giá trị giữa iso và prev-active theo thứ tự + tên đã resolve (registry nhỏ < 100000 phải là identity; ID tự đặt ≥ 100000 được phép trôi nhưng phải khớp **tên**); không khớp → `fallback-pair-unstable` / `fallback-pair-name-mismatch`; còn giá trị không map được → `fallback-unmapped`.
7. Field lạ trong protobuf (`Msg.U` không rỗng) → `fallback-unknown-field` (xem điểm giòn `Schemas` tại [UPDATE-COMPILER](UPDATE-COMPILER.md)).
8. Manifest: remap `ScriptManifest.json` — chỉ biết các trường `Scripts`, `ComponentItems`, `EnumItems`, `EventItems`, `PartialPropItems`; trường mới xuất hiện → `fallback-manifest-shape`; `StringCollection.json` bị so sánh byte-equal giữa snapshot và bản iso (`fallback-stringcollection`).
9. Sao chép kết quả ra thư mục đích (`-o`) và restore editorGen phải thành công, nếu không → `fallback-egen-restore` / `fallback-merge-copy-out`.

Ngoài ra còn lớp phủ công khai của test sandbox: mọi verdict `fallback-*` đều kết thúc bằng full compile exit 0 — **fallback an toàn chỉ tốn thời gian** (mục 17 đo lường).

### 3c. Lớp tiền tố chuỗi verdict

Hai kiểm tra prefix `fallback-manifest-` / `fallback-transform-` trong `tryMergeServe` cố ý giữ dạng literal (không hằng ở `verdict.go`) vì chúng khớp cả họ verdict của tương lai. Đây là hợp đồng ngoài với mọi script đọc `shadow-log.jsonl` — đổi cách đặt tên verdict phải sửa cả hai chỗ này.

### 3d. Đường stub-serve (đường chính của merge)

- `makeStubGen` (`stage.go`) sinh bản stub của từng dependency: cắt thân hàm, giữ signature, pad dòng trắng để member giữ đúng số dòng gốc (member ID chứa `path:line:col`, `normMemberID` bỏ phần `:line:col` khi so khớp).
- `stageAndCompileStub` (`stage.go`) dựng staging stub (file đã sửa thật, dependency `.fcg` stub hoá, contract/egen/Libraries thật như đường chính), biên dịch bằng compiler thật, rồi toàn bộ output đi qua nguyên bộ cổng mục 3b trước khi merge/serve. Thất bại ở stub-compile hoặc cổng ngữ nghĩa → rơi xuống full-iso (trừ các trường hợp bỏ qua full-iso vì lý do ngữ nghĩa, mục 15 đo lường) rồi FULL.
- Stub-serve **mặc định bật** ([ADR-002](decisions/ADR-002-stub-serve-default.md)); tắt bằng `FCC_STUB_SERVE=0`. Mẫu stub không bao giờ vào EMA PerGraph (tách bạch theo thiết kế ở các bản còn EMA; từ v9.9-nocap không còn heuristic ngưỡng nào, xem mục 3e).
- Probe shadow `runStubShadow` (`stubserve.go`) chỉ chạy khi `FCC_STUB_SHADOW=1`: biên dịch bản stub sau iso-compile của đường chính và tự kiểm chứng canonical giữa stub-iso và full-iso, không serve kết quả stub.

Ma trận bằng chứng: mục 13–14 đo lường (stubSec 0,4–4,4s trên mọi closure 4…227, so với full-iso 20–25s ở file hub), và các ma trận hồi quy mục 16–18.

### 3e. Những gì **đã bị gỡ bỏ** (không còn là chốt)

- Closure cap động theo EMA (`closureCapFor`, `stats.json`): gỡ ở v9.9-nocap (mục 18 đo lường) — không còn ngưỡng closure nào ở bất kỳ đường nào; đổi lại, trường hợp xấu nhất (stub fail không do ngữ nghĩa + closure lớn) tốn thêm một lượt iso-compile rồi mới fallback full — **chậm, không sai output**.
- Trần 12 file sửa đồng thời (`fallback-too-many-changed`): gỡ cùng đợt; mỗi file vẫn qua toàn bộ cổng ngữ nghĩa riêng.
- Heuristic còn lại duy nhất: không có ở đường chính — cap động cũ chỉ còn ý nghĩa lịch sử trong giai đoạn full-iso dự phòng trước nocap.

### 3f. Chốt sắp thêm nhưng **chưa cài**: compiler-hash gate

Tại thời điểm viết tài liệu này, snapshot meta **chưa lưu hash của compiler thật**; đo lường mục 17 ghi nhận đây là giới hạn còn lại và đề xuất "bất baseline khi compiler đổi" — tức khi `fccompile_external.real.exe` đổi bản thì xoá cache để lượt đầu là baseline sạch, thay vì merge từ snapshot thời compiler cũ. `egenFingerprint` + registration gate đã chặn phần lớn trường hợp này, nhưng hash compiler chưa phải một chốt cứng trong code. Xem quy trình vận hành tại [UPDATE-COMPILER](UPDATE-COMPILER.md).

## 4. Nguyên tắc "nghi ngờ thì full compile"

Ba tầng HIT → MERGE-SERVE → FULL được thiết kế sao cho mọi nghi ngờ đều đi xuống, không đi lên:

- Tên không resolve được đều bị chặn khi một phía resolve được (cổng tên đối xứng), nhưng **cùng không** resolve được hai phía cũng bị chặn — chỉ các giá trị sentinel/literal ngoài tập ID đã biết mới được truyền thẳng nguyên vẹn (đối chứng bằng census trên genC, mục 12 đo lường).
- Mọi đường tắt đều có lối lui nhiều tầng: stub-serve → full-iso → full compile; HIT trượt fingerprint/registration → MERGE; MERGE trượt bất kỳ cổng nào → FULL.
- FULL không phải lỗi: nó là trạng thái an toàn mặc định, và là cách duy nhất thiết lập lại snapshot (kể cả `RegHash` cho snapshot cũ chưa có trường này).

Hệ quả thực tế: khi điều tra sự cố, `fallback-*` trong shadow-log **không** đồng nghĩa "hỏng" — nó nghĩa là "đã chọn đường an toàn". Chỉ khi game/editor báo lỗi thật (mục [TROUBLESHOOTING](TROUBLESHOOTING.md)) mới cần truy nguyên nhân.

## 5. Tài liệu liên quan

- [README gốc](../README.md) — trạng thái artifact đang cài, cấu trúc repo, quy trình cài/rollback tổng quan.
- [Đo lường Pha 1–2](history/measurements/PHASE1-2-MEASUREMENT.md) — toàn bộ lịch sử đo lường và quyết định của pha compiler (mục 1–21).
- `fccompile-wrapper/REFACTOR-NOTES.md` (nguồn v1 tại git tag `v1.0.22`, không còn trong HEAD) — cấu trúc source Go sau refactor, điểm giòn khi compiler đổi protocol, các nghi ngờ bug đã ghi nhận.
- [docs/WRAPPER.md](WRAPPER.md) — build/test/chạy sandbox của wrapper.
- [asar/README.md](../asar/README.md) — định dạng spec và quy trình build biến thể asar.
- [docs/acceptance/RUNBOOK.md](acceptance/RUNBOOK.md) — nghiệm thu từng đợt vá app.asar (cổng suffix trước mỗi lần Run).
- Các quyết định: [ADR-001](decisions/ADR-001-prev-space.md) · [ADR-002](decisions/ADR-002-stub-serve-default.md) · [ADR-003](decisions/ADR-003-registration-gate.md) · [ADR-004](decisions/ADR-004-reject-cache-server.md) · [ADR-005](decisions/ADR-005-spec-driven-asar-patches.md).

## Addendum 2026-12-11

Stack live final12: them startup-cache (app:// install files), atlas-skip/audio-skip/cache-uptodate-fix (bo lam lai thua o import/dung atlas), wrapper 1.0.7 shadow ms+remap va 1.0.8 hash-retry luc mo editor. Chi tiet: docs/history/ADDENDUM-2026-12-11.md. Cache-server cho file project da bi loai vinh vien (ADR-004) - khong phai mot lop co the bat lai.
