# Patch sources - Craftland Studio (fccompile wrapper + app.asar patches)

Repo nguồn canonical cho hai artifact đang cài trên máy này. Gốc làm việc lịch sử nằm
trong Temp/opencode/craftland-perf nhưng Temp có thể bị dọn; mọi sửa đổi từ nay làm tại đây.

## Đang cài trên máy (live stack 2026-12-11)

| Artifact | File live | SHA256 | Nguồn tái tạo |
|---|---|---|---|
| fccompile wrapper 1.0.21 | resources/LocalData/Utilities/UGCLanguage/release/fccompile_external.exe | 1dbbb7aa43efe6295eef9f2d3eadd44c1ce5d3eddd6b0d3ba9abb972ab0c5cbab | archive/v1-wrapper/ (go build -X main.wrapperVersion=1.0.8) |
| app.asar final12 | resources/app.asar | da7047006393539fc7036f52d11da18f9308d1de0fc445ec2a5778b0d81522e1 | asar-patches/tools/build_asar.py + specs/*.spec.json (loại cache-server-v2) |
| app.asar stock (backup rollback) | resources/app.asar.stock-d3105967 | d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc | - |
| fccompile_external.real.exe (compiler thật) | release/fccompile_external.real.exe | a5d003dd8319428d4a5c9630689c0b832ac875c9a058c5fa4bb6c8e72816c970 | - |

Parked rollbacks trong thư mục release: fccompile_external_v105.exe, _v106.exe (2a7248b0...),
_v107.exe (2e0ae2d6...). Ứng viên asar lui về: asar-patches/out-spec2/app.final5.asar (6fa49679...),
app.final6.asar (fcecef7f...), app.final11.asar (903b3b44...), app.diag.asar (2ce79210..., chẩn đoán).

Cả hai artifact đều tái tạo byte-for-byte từ repo này (build lại cho cùng SHA256; đã kiểm chứng
ở các đợt phát hành, xem releases/*.json).

## Cấu trúc

- archive/v1-wrapper/: Go module ở gốc thư mục (main/serve/merge/stubgen/stubshadow/wire/
  config/schemas/verdict + unit test). README.md + REFACTOR-NOTES.md trong thư mục.
- asar-patches/specs/: đặc tả patch dạng JSON (mỗi replacement neo chuỗi nguyên văn, builder
  khẳng định đúng số lần xuất hiện). specs/superseded/: đặc tả đã loại (cache-server các đời,
  server-tuning, cache-diagnostic) - giữ làm lịch sử, KHÔNG áp dụng.
- asar-patches/tools/build_asar.py: builder chính thức từ đặc tả. tools/validate_specs.py kiểm tra.
- asar-patches/out-spec2/: ứng viên đã dựng (final3...final12, diag) + extracted/ của lần dựng cuối.
- docs/ARCHITECTURE.md: kiến trúc (luồng compile/đóng gói/các chốt an toàn).
- docs/UPDATE-STUDIO.md: playbook khi app.asar đổi bản (neo lệch, khoanh vùng, nghiệm thu, rollback).
- docs/UPDATE-COMPILER.md: playbook khi compiler thật đổi bản (đo đa thế hệ, schemas, cổng ngữ nghĩa).
- docs/TROUBLESHOOTING.md: xử lý sự cố thường gặp.
- docs/ADDENDUM-2026-12-11.md: tổng kết stack live hiện tại, delta cho spec mới, giới hạn còn lại.
- docs/decisions/ADR-001..005: quyết định kiến trúc gốc (prev-space, stub-serve mặc định,
  registration gate, từ chối cache-server, spec-driven asar patches).
- docs/audits/: ghidra-findings.md, atlas-cache-step1.md.
- docs/measurements/PHASE1-2-MEASUREMENT.md: nhật ký đo lường/tiêm sự cố xuyên suốt (mục 1-40).
- releases/v1.0.0.json ... v1.0.8.json: manifest từng đợt phát hành (SHA artifact + đường lui).
- scripts/build_all.py: build wrapper + asar ứng viên. scripts/verify_all.py: kiểm chứng nhanh.
- archive/legacy-temp: nguồn Temp cũ đã chọn lọc (MANIFEST.md mô tả).

## Rebuild và kiểm chứng

Wrapper (cần Go toolchain):

    cd archive/v1-wrapper
    go vet ./...
    go test ./...
    go build -trimpath -ldflags '-s -w -X main.wrapperVersion=1.0.8' -o fccompile_wrapper.exe .

App.asar (cần Python 3 + Node để kiểm tra cú pháp):

    cd asar-patches
    python tools/validate_specs.py
    python tools/build_asar.py --base <đường dẫn app.asar.stock-*> --exclude cache-server-v2 --out out-spec2/app.finalNN.asar
    node --check out-spec2/extracted/background.js
    node --check "out-spec2/extracted/js/common~EGD.b50e4727.js"
    (kiểm tra thêm các chunk đã chạm khác tùy đợt)

## Cài đặt / rollback (chỉ khi được duyệt riêng từng đợt)

- Wrapper: đóng Studio, park bản cũ thành fccompile_external_vNN.exe trong thư mục release,
  chép bản mới đè fccompile_external.exe. Kiểm tra SHA256 trước/sau.
- App.asar: đóng hẳn Studio, chép ứng viên đè app.asar (stock backup luôn ở app.asar.stock-d3105967
  hoặc theo SHA mới sau update). Rollback: chép lại backup/ứng viên cũ hơn.
- Sau khi cài thử: mở project, Run, đối chiếu log FE (%APPDATA%/FE/logs), shadow-log của wrapper
  (%LOCALAPPDATA%/craftland-fccompile-cache/shadow-log.jsonl) và acceptance trong asar-patches/acceptance.

## Quy trình khi Studio / compiler có bản cập nhật

Chi tiết trong docs/UPDATE-STUDIO.md và docs/UPDATE-COMPILER.md; delta cho các spec mới
(startup-cache, atlas-skip, audio-skip, cache-uptodate-fix) xem docs/ADDENDUM-2026-12-11.md.
Tóm tắt:

1. Backup stock mới (asar + compiler thật), ghi SHA vào releases manifest mới.
2. Wrapper: build lại từ source; nếu protocol/output đổi, cập nhật schemas trong wire.go theo
   phương pháp đo đa thế hệ trong UPDATE-COMPILER.md; chạy go test + sandbox rồi mới cài.
   Cân nhắc xoá cache wrapper cũ để lượt đầu là baseline sạch (cổng egenFingerprint đã chặn phần lớn).
3. App.asar: chạy validate + builder. Neo lệch => builder dừng ngay tại replacement lệch thay vì
   vá sai. Định vị lại vùng code bằng marker đặc trưng, viết lại chuỗi neo giữ nguyên ngữ nghĩa,
   node --check + harness liên quan trước khi đóng gói. TUYỆT ĐỐI không áp lại cache-server
   (ADR-004: đã bị thực nghiệm bác bỏ, sprite hỏng - xem ADDENDUM mục giới hạn).
4. Cài từng đợt sau khi sandbox/harness đạt; tăng VERSION, manifest releases/, CHANGELOG, nhãn git.

## Trạng thái tính năng (2026-12-11)

Đã xong và đang cài (final12 + wrapper 1.0.8):

- Compiler incremental không heuristic ngưỡng: stub-slicing là đường serve chính mặc định;
  cross-session HIT kèm remap suffix đăng ký theo phiên (marker Math.random phía editor JS);
  snapshot pruning giữ 3/project; cổng compiler-hash/egenFingerprint/regInput; shadow-log đủ
  trường ms + remap; thử lại hashing đầu vào khi editor đang ghi file lúc mở (1.0.8).
- App.asar: Tier-3 atlas, scene COW + gzip stash, tắt warn, đọc mesh/Mesh2Collider song song,
  PVR song song, chống throttle, lọc log (MapLoadingProgress/gfile desc = 0), startup-cache
  RAM có validate bằng stat cho file cài đặt qua app://, atlas-skip (bỏ dựng lại PNG/PVR thừa
  ở mọi đường: editorview O, buildAtlasEntity 1370, dc() dùng chung, trích frame GIF),
  audio-skip + sửa tập trung CheckCacheUpToDate (hết import lại audio/frame mỗi lần mở).

Chưa làm / giới hạn còn lại (chi tiết trong ADDENDUM):

- Lọc log "is missing!" theo kênh thật (userLogWarning qua locKey) - hiện vẫn còn ~1,4k dòng/phiên.
- Pha đóng gói JS ("build game...") và nạp scene/game của Unity: chi phí engine, chưa có chốt tối ưu.
- Lợi ích PVR song song chưa có lần đóng gói atlas thật để đo.
- Cache-server RAM/HTTP cho file project: đã loại vĩnh viễn (ADR-004), không thử lại.
