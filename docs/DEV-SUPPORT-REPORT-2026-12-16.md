# Báo cáo thay đổi và đề xuất tối ưu — wrapper / app.asar / WASM profile

**Ngày:** 2026-12-16 · **Phiên bản stack:** 2.0.12-rc.5
**Phạm vi:** lớp tối ưu nằm ngoài (repo `craftland-patcher`), không sửa source
Studio. Ba lớp can thiệp: (1) wrapper Go đứng trước compiler thật,
(2) patch-spec cho `app.asar` + runtime loader `_patchmods`, (3) bản sao
WASM profile để đo chi phí hàm bên trong module WASM của Studio.
**Nền đo:** Studio 1.19.4689915; compiler `fccompile_external` 1.13.1
(SHA-256 `a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970`);
các số liệu ở mục 3 ghi rõ điều kiện đo.

---

## 1. Tóm tắt điều hành

Compiler hiện tại không có chế độ incremental, không có song song hoá ở mức
ứng dụng, và cấp ID không xác định giữa các lần chạy (mục 4). Hệ quả: mỗi
lần bấm Run đều là một lần full-compile 25–40 giây kể cả khi chỉ sửa một
điều kiện logic nhỏ. Lớp tối ưu này bọc các thiếu hụt đó bằng ba lớp:

| Lớp | Vai trò | Hiệu quả chính đo được |
| --- | --- | --- |
| Wrapper (`fccompile_wrapper`) | Chặn cuộc gọi compiler của editor, phục vụ lại từ snapshot hoặc chỉ compile phần đổi | Lần lặp: ~30 giây → ~0,5–1,3 giây; sửa nhỏ: ~3 giây |
| Patch-spec `app.asar` (25 spec active) | Song song hoá tài nguyên, bỏ đóng gói lại khi không đổi, ổn định cửa sổ/log | Bỏ các bước load/encode lặp lại; hết spam log loại cay nhất |
| Runtime loader `_patchmods` + WASM profile | Gộp spawn thừa, cache đọc file cài đặt, đo chi phí hàm trong WASM | Spawn/save+Run: 3 → 1; có số liệu hàm nóng trong WASM |

## 2. Changelog theo mảng

### 2.1 Wrapper compiler (Go, đứng trước `fccompile_external.exe`)

- **Ba đường phục vụ qua một writer đã kiểm chứng:** HIT (phục vụ nguyên bản
  từ snapshot, đúng từng byte, không spawn compiler), merge-serve (incremental:
  chỉ compile lại graph đổi cùng closure phụ thuộc, đối chiếu tuần tự với full),
  full-compile (delegate thẳng). Mọi đường đi qua `publishVerifiedPair`:
  restore cặp compiled-tree + EditorGen đã pair → chép/unpack → kiểm manifest
  → kiểm replication. Sai một khâu là fail-closed về đường tiếp theo.
- **Snapshot cache content-addressed dạng compact** (`graphs.zip`, Meta v4
  mang cặp output/symbol đã pair); mỗi snapshot đều có chứng cứ
  `replication proof` (graph bytes + manifest dependencies) trước khi được
  dùng làm baseline/HIT.
- **Paired generation:** output compiler và EditorGen luôn đi kèm nhau thành
  một cặp bất biến; snapshot merge <= v3 bị loại khỏi HIT/baseline; enum
  resource-key (EResKey*) resolve theo tên qua bảng khoá của symbol đã pair
  (sửa cả lỗi latent: `EResKeySprite=26484` nằm dưới floor 100000 từng bị
  từ chối oan).
- **Planner route:** dự đoán sớm merge/full từ hash đầu vào; khi đủ bằng
  chứng chắc chắn thì bỏ qua isolated spawn thừa. Audit long-tail cho thấy
  dự đoán khớp quan sát live (fallback đúng lý do).
- **Gates chống race của editor:** chờ symbol ổn định + kiểm lại sau compile
  (editor ghi `EditorGenSymbol.json` ngay quanh thời điểm spawn), hash-retry
  khi editor đang ghi file, compiler-hash gate (chặn snapshot của phiên bản
  compiler khác), registration gate kèm remap hậu tố đăng ký (editor mint
  hậu tố ngẫu nhiên mỗi phiên).
- **Shadow-log v2:** mọi quyết định đều ghi verdict + thời lượng (ms) +
  lý do, để truy nguyên nhân chậm/full-compile deterministic từ log.
- **Song song iso-compile:** merge đường dài được chia shard compile song
  song có giới hạn worker; output đối chiếu với tuần tự trước khi dùng.
- **Cấu trúc nội bộ hiện tại:** `internal/wrapper` (orchestration/serve/store
  policy) + `internal/generation` (định danh thế hệ: registry, validation,
  fingerprint, symbol split, manifest) + `internal/merge` (engine merge) +
  `internal/store` (compact archive) + `internal/compwire` (wire schema).
  Đây là refactor nội bộ để bảo trì, không làm thay đổi hành vi.

### 2.2 Patch-spec cho `app.asar` (25 spec đang active trong `active.json`)

Cơ chế: mỗi spec khai báo `find/count` chính xác trên file stock; build
kiểm anchor (lint độ dài), signature disposition (mọi hit đều có quyết định
chấp nhận/loại có lý do) và dupscan trước khi ghi ASAR nguyên tử; sai một
anchor là dừng, không ghi nửa vời.

- **Song song hoá tài nguyên khi load scene:** `mesh-parallel`,
  `mesh2collider-parallel`, `bus-else-parallel`, `atlas-parallel`,
  `pvr-parallel` (PVRTexToolCLI spawn riêng trên thư mục riêng đã được
  chứng minh an toàn bằng phân tích binary).
- **Bỏ đóng gói lại khi không đổi:** `atlas-skip`, `atlas-tier3-egd`,
  `scene-cow-p1` + `scene-gzip-stash-p2` (load scene copy-on-write,
  cắt thời gian giải nén lặp).
- **Ổn định cửa sổ và log:** `no-throttle` (Chromium throttle renderer khi
  cửa sổ không active gây đứng hình), `log-noise` + `warn-off` (lọc log
  nội bộ; một lỗi spam cay nhất được chặn đúng tại điểm nghẽn quan sát ở
  mục 4.5).
- **Trace và route:** `editorgen-trace`, `zz-release-route`,
  `project-create-refresh`, `merge-wait`, `sprite-import` và nhóm trial
  đang active (`trial-export/prefab/r16/resource/timing/warm`).

### 2.3 Runtime loader (`_patchmods`, bootstrap 1–2 neo trong app.asar)

- Bootstrap chèn vào head của main-process renderer/editorview/gameview/index;
  module ngoài nằm trong `_patchmods` nên sửa hành vi không cần build lại
  ASAR. Có kill-switch `_patchmods/DISABLE`.
- `compile-dedupe`: editor spawn compiler 3 lần cho mỗi save+Run → gộp
  thành 1 lần, đợi cho EditorGen sinh xong rồi mới spawn.
- `cache-uptodate`: fast-path theo mtime thay cho việc chốt hash theo
  size+mtime rồi xoá cache làm import lại mỗi lần mở.
- `startup-cache`: cache RAM (stat-validated) cho file cài đặt đọc qua
  `app://` mỗi request.
- `freeze-guard`, `read-probe`, `log-method-filters`, `warn-off`
  (+ helper `_proto-scan`): guard cho các đường log/read nội bộ, lọc theo
  method/level để log không spam ở tầng transport.

### 2.4 WASM profile copies (đo chi phí hàm trong WASM của Studio)

- `asar/tools/profile_editor_wasm.js` / `profile_game_wasm.js` dựng một bản
  sao timing-only của module đã ghim theo SHA-256 của source: các hàm mục
  tiêu (transform accessors, entity init, load...) được thay bằng thân đo
  nằm ở cuối bảng hàm, **giữ nguyên public index và signature** nên các
  direct call và table entry sẵn có không cần sửa.
- Bản cài đặt: `EditorApp.fc-u5.wasm` / `GameApp.fc-u11.wasm` trong
  `LocalData/EditorApp|GameApp/Build`, cài bởi hook `profile` của lệnh
  `crafttool install` (chạy bằng node, kiểm source hash trước khi dựng).
- `inspect_hud_wasm.js`: phân giải direct-call trong GameApp.wasm dựa trên
  symbol, từ chối các instruction lạ thay vì quét byte thô — dùng để vẽ
  call-graph tới các hàm nóng.
- Mục đích: khi không có source của Studio, vẫn đo được thời gian từng hàm
  trong WASM thật để chọn điểm tối ưu có bằng chứng.

## 3. Số liệu đo được

| Hạng mục | Số liệu | Điều kiện đo |
| --- | --- | --- |
| Full compile (baseline) | 25–40 giây (PVZ ~30 giây) | PVZ 282 graph / DigAPet 245 graph, compiler thật, máy dev |
| HIT (không đổi gì) | ~0,5–1,3 giây (quan sát live 451ms–2,6s tuỳ project/remap) | Snapshot đã có, không spawn compiler, output đúng từng byte |
| Merge sửa nhỏ | ~3,2 giây (sandbox), đối chiếu đúng full trên toàn bộ graph | 8–21 graph đổi + closure |
| Spawn compiler/save+Run | 3 → 1 | Sau khi bật `compile-dedupe` |
| Log spam "is missing!" | 7.429 dòng/ngày → 0 sau fix | FE log ngày 2026-12-15; fix đúng tại điểm nghẽn `console.warn` |
| Atlas/audio import lại | 0 lần trong các phiên đo cuối | Khi nội dung không đổi (measurement final9–final12) |

Ghi chú: các khoảng spawn→exit dài trong FE log ở một số phiên là do
editor-side (scene-load/packaging), không phải thời gian wrapper — shadow-log
có ms riêng để phân biệt.

## 4. Finding về compiler/Studio (có bằng chứng)

4.1. **Cấp ID không xác định giữa các lần chạy.** Phân tích binary
(`_TopologicalSort`, CompileSchedule.go:88): hàng đợi Kahn zero-indegree
được seed bằng cách range map `fccLibDAG` (có `runtime_fastrand` làm ngẫu
nhiên thứ tự iteration) và không bao giờ sort. Thứ tự xử lý file thay đổi
giữa các lần chạy có tie, kéo theo thứ tự cấp ID mới (type/event/prop) thay
đổi theo. Đối chiếu thực nghiệm trên PVZ (hai lần full-compile giống hệt):
ID type khác nhau ở 101/101 tên, event 131/131, prop 14/14; chỉ sigtype
builtin là giống hệt 307/307 graph.

4.2. **Không có incremental mode, không có song song hoá ở mức ứng dụng.**
Quét string/procedure của binary: 0 kết quả cho `incremental`/`up-to-date`;
chuỗi pha tuần tự (Preprocessing → PreCompiler → Compiler), mỗi pha parse
và sort lại. Toàn bộ incremental/parallel hiện tại nằm ở wrapper ngoài.

4.3. **Editor ghi lại `EditorGenSymbol.json` quanh thời điểm spawn.**
File có lúc thiếu/đang dở/rỗng bất thường lúc wrapper nhận lệnh (spawn sau
UI-save): cổng runtime phải chờ ổn định rồi kiểm lại sau compile, nếu không
mỗi lần spawn đều full-compile mà không lưu thêm được snapshot (vòng lặp
lạnh vĩnh viễn đã được đo và sửa ở tầng wrapper).

4.4. **ID phân hệ volatile của editor.** Hậu tố đăng ký (ERes/EResKey/Res)
do editor mint ngẫu nhiên mỗi phiên; nội dung giống hệt nhưng ID khác,
nên mọi cache theo byte thuần đều vỡ sau mỗi lần editor regenerate symbol.

4.5. **Log spam đi đường ngắn mạch.** Framework Unity dispatch log type-2
bằng `console.warn(str)` trực tiếp, bỏ qua mọi lớp lọc ở các tầng trên
(`userLogWarning`, handler). Một lớp loại ở cấp độ máy chủ (is logged) vẫn
spam hàng nghìn dòng/ngày và không lọc được từ JS ở tầng trên.

4.6. **Một số đường lặp lại không cần thiết phía editor:** check cache theo
size+mtime làm import lại mỗi lần mở; gọi compiler 3 lần/save+Run; atlas
dựng lại PNG/PVR dù không đổi (guard `GetSaved()` không đáng tin với
instance load từ cache); đọc mesh/collider/bus tuần tự khi load scene.

## 5. Đề xuất tối ưu cho dev support

> Thứ tự ưu tiên theo lợi ích / chi phí. "Workaround hiện tại" chỉ mục phần
> lớp ngoài đang bọc, để thấy phần nào có thể gỡ bỏ khi compiler làm chính.

### P0

**P0-1. Làm ID xác định (sửa một hàm).**
- Hiện trạng: finding 4.1.
- Đề xuất: sort tên node trước khi seed hàng đợi Kahn trong
  `_TopologicalSort` (hoặc thứ tự tie-break xác định tương đương).
- Lợi ích: hai lần full-compile giống hệt cho output giống hệt; mọi lớp
  cache/remap theo tên mà wrapper phải làm sẽ không còn cần thiết.
- Workaround hiện tại: wrapper resolve danh tính theo tên/shape và remap
  hai chiều; chi phí duy trì cao, dễ vỡ khi schema đổi.

**P0-2. Chế độ incremental chính thức trong compiler.**
- Hiện trạng: finding 4.2 — mỗi sửa nhỏ đều full-compile.
- Đề xuất: flag kiểu `--incremental <prev-output>`: chỉ compile graph đổi
  + closure phụ thuộc, ghi output tương đương byte với full từ cùng source.
- Lợi ích: ~30 giây → vài giây cho mọi user mặc định, không cần wrapper
  đứng trước; cũng là nền để editor tự cache.
- Workaround hiện tại: merge-serve của wrapper (đã đối chiếu đúng full trên
  PVZ/DigAPet), nhưng là lớp ngoài và phải tự âm version output.

**P0-3. Ổn định việc ghi EditorGenSymbol.**
- Hiện trạng: finding 4.3 và 4.4.
- Đề xuất: ghi nguyên tử (tmp+rename) để người đọc không bao giờ gặp file
  thiếu/dở dang; giữ ID ERes* ổn định khi tập đăng ký không đổi (chỉ mint
  ID mới cho mục thực sự thêm mới).
- Lợi ích: HIT/merge qua được cả spawn sau UI-save; bỏ race wait/recheck
  phải làm ở wrapper.
- Workaround hiện tại: wait-stable + recheck sau compile + remap hậu tố.

### P1

**P1-4. Cache import theo nội dung thay cho size+mtime.**
- Hiện trạng: finding 4.6 — asset không đổi vẫn import lại mỗi lần mở.
- Đề xuất: lưu content-hash trong `.meta` (hoặc chỉ so sánh hash khi mtime
  đổi), fast-path khi không đổi.
- Workaround hiện tại: module `cache-uptodate` bọc prototype ở tầng loader.

**P1-5. Gộp spawn: một lần compile cho mỗi save+Run.**
- Đề xuất: editor dedupe theo content-hash của lệnh gọi + chờ EditorGen
  ổn định rồi mới spawn (thay vì ba lần spawn song song liên tiếp).
- Workaround hiện tại: module `compile-dedupe` (3 → 1 lần spawn đã đo).

**P1-6. Song song hoá có kiểm soát trong compiler.**
- Bằng chứng sẵn có: các công cụ tách ngoài (PVRTexToolCLI) đã được dùng
  song song an toàn theo thư mục riêng; các graph độc lập có thể parse/
  compile song song rồi merge output theo thứ tự xác định (kết hợp P0-1).
- Lợi ích: full-compile nhiều nhân; giảm phần lớn thời gian baseline thay
  vì chỉ tối ưu đường lặp lại.
- Workaround hiện tại: wrapper chia shard iso-compile ở tầng ngoài.

**P1-7. Quyết định "atlas có đổi không" theo nội dung.**
- Hiện trạng: finding 4.6 — `GetSaved()` không đáng tin với instance load
  từ cache nên atlas dựng lại PNG/PVR dù không đổi.
- Đề xuất: hash nội dung atlas làm khoá quyết định đóng gói lại.
- Workaround hiện tại: cặp spec `atlas-skip`/`atlas-tier3-egd` chặn tại
  điểm gọi.

### P2

**P2-8. Chuẩn hoá đường log (level/category + gộp nhóm lặp).**
- Hiện trạng: finding 4.5 — một kênh log đi thẳng `console.warn`, không
  qua bộ lọc; "is missing!" lặp hàng nghìn dòng/ngày.
- Đề xuất: đưa mọi dispatch qua logger có level/category; gộp nhóm thiếu
  tài nguyên theo khoá ổn định (rate-limit), để FE log đọc được.
- Workaround hiện tại: chặn tại điểm nghẽn `console.warn` ở FE logger.

**P2-9. Version hoá schema ScriptManifest.json.**
- Đề xuất: khai báo version + chính sách unknown-field trong manifest;
  tooling bên ngoài fail-closed có căn cứ phiên bản thay vì đoán schema.
- Workaround hiện tại: wrapper tự chối unknown-field (an toàn nhưng chặn
  cả trường hợp vô hại khi compiler thêm field mới).

**P2-10. WASM: công khai độ cai thiện quan sát.**
- Hiện trạng: mục 2.4 — chỉ đo được hàm nóng bằng bản sao timing tự dựng
  theo hash pin của từng bản Studio.
- Đề xuất: xuất symbol/perf-counter chính thức cho EditorApp/GameApp WASM
  (hoặc cung cấp bản profile sẵn theo mỗi release), công khai top hàm nóng
  kèm mỗi bản.
- Lợi ích: công cụ đo bên ngoài hết vỡ mỗi lần Studio update; dev thấy
  ngay điểm nóng ở các bản.

**P2-11. Log thiếu tài nguyên kèm khoá ổn định.**
- Đề xuất: dòng "is missing!" kèm ID/tên tài nguyên ổn định (thay vì câu
  không khoá), để gộp nhóm và truy vết được trong log dài.

## 6. Giới hạn và rủi ro của lớp hiện tại

- Patch app.asar neo theo chuỗi trong code minified: Studio đổi bản là
  anchor lint/dupscan báo đỏ và build dừng (fail-closed) — an toàn nhưng
  cần re-pin sau mỗi bản Studio.
- Số liệu mục 3 đo trên hai project cụ thể (PVZ 282 graph, DigAPet 245
  graph) và một máy dev; project rất lớn có thể khác tỷ lệ.
- Wrapper là một tiến trình đứng trước compiler: thêm một điểm cần vận
  hành (dù đã có rollback parity và park/backup khi cài đặt); nếu wrapper
  không khoẻ mạnh, mọi đường đều có đường lùi về full-compile đúng compiler
  thật.
- Một số spec vẫn đang ở trạng thái trial (mục 2.2) — nên được đánh giá
  lên chính/thức hoá hoặc retire theo từng spec khi dev support xác nhận
  hướng chính thức (P0/P1).

## 7. Vận hành, rollback và tài liệu kèm theo

- Build: `go run ./cmd/crafttool build --mode serve`
- Cài: `go run ./cmd/crafttool install` (mặc định chỉ build+kiem tra),
  `--execute` để cài thật (tự động park exe cũ + backup app.asar cũ).
- Tắt nhanh toàn bộ lớp runtime: tạo file `_patchmods/DISABLE` trong thư
  mục cài Studio — editor về hành vi stock ngay, không cần build lại ASAR.
- Quay lui wrapper/ASAR: khôi phục `fccompile_external_<hash-cũ>.exe` đã
  park và `app.asar.pre-<hash-cũ>` trong thư mục cài.
- Kiểm chứng tự động: `go run ./cmd/crafttool verify` (ALL PASS trên
  cây hiện tại tại thời điểm viết báo cáo); corpus PVZ/DigAPet bằng
  compiler thật trong `internal/wrapper` (TestReplayCorpus).
- Tài liệu chi tiết trong repo: `docs/FEATURE-MAP.md` (nơi suy vết từng
  tính năng), `docs/ARCHITECTURE.md`, các audit REA trong
  `docs/history/audits/` (định danh ID, coupling, parallel-safety),
  `docs/acceptance/RC4-G3-G4.md` (nghiệm thu paired generation).
