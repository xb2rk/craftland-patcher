# Patch sources - Craftland Studio (fccompile wrapper + app.asar patches)

Repo nguồn bền vững cho hai artifact đang cài trên máy này. Bản gốc làm việc nằm trong
Temp/opencode/craftland-perf nhưng Temp có thể bị dọn; repo này là bản canonical để mở rộng sau này.

## Đang cài trên máy (điểm bắt đầu)

| Artifact | File live | SHA256 | Nguồn tái tạo |
|---|---|---|---|
| fccompile wrapper v9.10-reggate | Craftland Studio/resources/LocalData/Utilities/UGCLanguage/release/fccompile_external.exe | 25917d6293c8ea1b3d0d69dc38f5ce2e98c1c0a5e67e1922788eb07f4011845c | fccompile-wrapper/src (go build) |
| app.asar gộp (cache-server + scene COW/P2 + atlas Tier-3) | Craftland Studio/resources/app.asar | baee1c599be652ca1b20d7d57874ce37b5ac65dadb61f7b90fa59753f9a84095 | asar-patches/build_combined_asar.py |
| app.asar stock (backup rollback) | resources/app.asar.stock-d3105967 | d3105967bad905d2fb13e011c9073f9057ca81146b5ba2b8f60a56bdaf3639dc | - |
| fccompile_external v9.7 (park) | release/fccompile_external_v97.exe | 80091be40700942701f6dc025d1a9cd0817f2f1472c2aad7fe69b63341625a6a | lịch sử trong measurement/ |

Cả hai artifact đã được chứng minh tái tạo byte-for-byte từ repo này (build lại cho cùng SHA256).

## Cấu trúc

- fccompile-wrapper/src: toàn bộ Go source của wrapper (main/serve/merge/stubgen/stubshadow/wire + go.mod) và thư mục patches-archive-v2-v54 (các script vá lịch sử v2-v5.4).
- fccompile-wrapper/tests: bộ test sandbox cuối (nocap nhiều-file, newfile, bodyprobe, bigprobe). Các script này trỏ tới fixture sandbox trong Temp (wrapper-test/projUi) - cần dựng lại fixture đó nếu muốn chạy lại; xem measurement/PHASE1-2-MEASUREMENT.md.
- asar-patches/build_combined_asar.py: builder ứng viên gộp. Tự tìm app.asar stock theo SHA đầu d3105967 (ưu tiên bản backup .stock-d3105967), áp các thay thế theo neo chuỗi (mỗi neo khẳng định xuất hiện đúng 1 lần), đóng gói lại kèm integrity, tự kiểm chứng bản dựng-unchanged khớp byte với stock.
- asar-patches/tier3/common~EGD.b50e4727.js: chunk EGD đã vá Tier-1+Tier-3 (đi kèm theo dạng file nguyên vẹn; xem lưu ý cập nhật bên dưới).
- asar-patches/gen_cow_test.py + out/cow-test.mjs: trích St/Mt/At/Dt.split từ chunk đã vá và kiểm chứng COW tương đương stock trên 5 case biên.
- asar-patches/reports: PATCH-REPORT.md, COMBINED-REPORT.md, SCENE-ATLAS-SCOUT.md, atlas-patch.md, scene-patch.md, atlas-tier3-ACCEPTANCE.md, scene-patch-sim.mjs.
- asar-patches/tier3-tools: repack_asar.py + verify_asar.py gốc của đợt Tier-3 (tham chiếu đường dẫn Temp, dùng như mẫu kỹ thuật đóng gói).
- asar-patches/out: đầu ra tái tạo (app.combined.asar 66MB + extracted/) - xoá được, chạy lại builder là có.
- measurement/PHASE1-2-MEASUREMENT.md: toàn bộ lịch sử đo lường và quyết định của pha compiler.

## Rebuild và kiểm chứng

Wrapper (cần Go toolchain):
~~~
cd fccompile-wrapper/src
go vet ./...
go build -trimpath -ldflags '-s -w' -o fccompile_wrapper.exe .
~~~
App.asar gộp (cần Python 3 + Node để kiểm tra cú pháp):
~~~
cd asar-patches
python build_combined_asar.py
python gen_cow_test.py
node out/cow-test.mjs
node --check out/extracted/background.js
node --check "out/extracted/js/common~E.09b29c2c.js"
~~~

## Cài đặt / rollback (chỉ khi được duyệt riêng từng đợt)

- Wrapper: đóng Studio nếu cần, park bản cũ thành fccompile_external_vNN.exe trong thư mục release, chép bản mới đè fccompile_external.exe. Kiểm tra SHA256 trước/sau.
- App.asar: đóng hẳn Studio, backup bản gốc thành app.asar.stock-<sha16>, chép ứng viên đè app.asar. Rollback: chép lại file backup.
- Sau khi cài thử: mở project, Run, đối chiếu log FE (%APPDATA%/FE/logs) theo COMBINED-REPORT.md.

## Quy trình khi Studio / compiler có bản cập nhật

1. Lấy hash của app.asar và fccompile_external.real.exe mới; backup chúng làm mốc stock mới (đổi tiền tố kỳ vọng trong builder nếu cần).
2. Wrapper: build lại từ source. Nếu compiler đổi định dạng output (proto mới), cập nhật Schemas trong wire.go theo phương pháp đo ở measurement/ (đa thế hệ + đối chứng), chạy lại bộ test sandbox rồi mới cài.
3. App.asar: chạy builder. Mọi thay thế neo theo chuỗi nguyên văn và khẳng định đúng 1 lần xuất hiện - nếu Studio đổi code, builder dừng ngay tại neo lệch thay vì vá sai. Khi đó trích lại vùng code tương ứng bằng marker đặc trưng (như [GameDataSplitter], load cache, Send UpdateResourceByData), viết lại chuỗi thay thế giữ nguyên ngữ nghĩa, rồi node --check + COW test trước khi đóng gói.
4. Lưu ý riêng Tier-3: chunk common~EGD trong repo được đóng gói theo bản stock hiện tại. Sau cập nhật lớn, phải vá lại Tier-1/Tier-3 trên chunk mới theo asar-patches/reports/atlas-patch.md và atlas-tier3-ACCEPTANCE.md (đây là phần tốn công nhất khi nâng cấp).
5. Sau cập nhật lớn, cân nhắc xoá cache wrapper (%LOCALAPPDATA%/craftland-fccompile-cache) để lượt đầu là baseline sạch thay vì merge từ snapshot thời compiler cũ; cổng egenFingerprint trong wrapper đã chặn phần lớn trường hợp này.

## Trạng thái tính năng (để mở rộng tiếp)

- Đã xong và đang cài: compiler incremental không heuristic ngưỡng (stub-serve mặc định), file mới qua merge, cache-server RAM+immutable, tắt warn, đọc mesh song song, scene COW + gzip stash, atlas Tier-3 skip .pck.
- Chưa làm: lọc log missing-script phía Unity, song song hoá các vòng đọc tuần tự còn lại trong editorview, song song mã hoá PVR theo nền tảng (phía image_merge), cách ly atlas cũ a-3xa8 trong Cache.
--

## Trang thai tich hop 2026-12-11 (sau dot refactor 5 luong)

- Wrapper: ban da refactor (verdict constants + unit test) da pass regression sandbox (nocap + reggate) va la ban dang cai live (25917d62...); ban c52e9a6f... park tai release/fccompile_external_v910a.exe.
- App.asar: live van STOCK (d3105967...). Ung vien spec-built tai asar-patches/out-spec2/: ban day du 8e1d6f3a... (kem Tier-3) va ban no-tier3 d494d69b...; viec cai thu no-tier3 de khoanh vung loi sprite dang cho dong Studio.
- asar-patches/specs + tools/build_asar.py la toolchain chinh thuc; build_combined_asar.py giu lai lam tham chieu doi chieu hash.
- asar-patches/acceptance: checker packages/log + RUNBOOK ngiem thu.
- migration/: nguon Temp da chon loc (63,6MB) + MANIFEST + bootstrap_fixture.py; repo nay la canonical, Temp chi con gia tri lich su.

App.asar live hien tai la ban final3 (baee1c59...): Tier-3 + scene COW/P2 + warn-off + mesh-parallel + no-throttle, khong co cache-server (da bi loai qua thuc nghiem khoanh vung, xem measurement muc 21).
