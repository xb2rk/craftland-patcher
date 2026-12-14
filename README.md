# craftland-patcher

Patch nguồn cho Craftland Studio (Free Fire UGC): **fccompile wrapper** (Go) thay thế trực tiếp lời gọi compiler để biên dịch tăng tiến không cần full-compile mỗi lần, kèm **asar patches** (patch-spec JSON) và **asar loader** (module JS ngoài) để tăng tốc Electron shell của editor. Repo này là nguồn canonical duy nhất; bản cài live trên máy được tái tạo từ đây và kiểm chứng bằng SHA-256 trong thư mục releases/.

## Trạng thái

- Phiên bản hiện tại: xem file VERSION và releases/v<VERSION>.json — đó là nguồn sự thật cho hash của từng artifact.
- Nhánh main là đường stable; các nhánh codex/* là release candidate đang thử nghiệm; nhánh refactor-structure là nơi tích hợp đợt dọn dẹp cấu trúc/format/lint/documentation trước khi merge về main.
- v1 đóng băng tại archive/v1-wrapper (tag v1.0.22) — chỉ dùng để rollback/tái tạo binary cũ, không sửa nữa.

## Kiến trúc tổng quan

- **Wrapper** (wrapper/, module fcwrap2): mỗi lần editor spawn compiler, wrapper bám đầu vào rồi qua các cổng HIT → merge-serve theo prev-space (stub-slicing mặc định) → full-compile. Mọi quyết định ghi shadow-log. Parallel iso-compile cho tập graph rời nhau nằm sau env FCC_V2_PARALLEL_ISO (mặc định TẮT, fail-closed về tuần tự). Logic nằm trong internal/wrapper, entrypoint mỏng ở wrapper/main.go, oracle StringCollection ở internal/scunion. Chi tiết: wrapper/README.md, docs/ARCHITECTURE.md.
- **Asar** gồm hai tầng bổ sung nhau:
  - asar-patches/: patch-spec JSON (mỗi thay thế neo chuỗi nguyên văn, builder khẳng định đúng số lần xuất hiện) cho các vụ việc tĩnh (tier-3 atlas, scene COW/gzip, atlas-skip...). Spec bị ADR-004 bác bỏ (cache-server) nằm trong deny-list của builder; nhóm spec trial nằm ở asar-patches/specs/trials/ và không thuộc candidate production.
  - asar-loader/: bootstrap 2 neo (main + renderer) nạp các module JS ngoài từ _patchmods/ (warn-off, compile-dedupe, freeze-guard, read-probe), có kill-switch DISABLE và fail-safe về stock. Thêm module mới = thêm file + một dòng manifest.
- **Fake-compiler** (fake-compiler/): compiler giả lập để test toàn bộ đường đi wrapper không cần editor/compiler thật.

## Cấu trúc repo

| Thư mục             | Nội dung                                                                                                                          |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| cmd/fcwrap + internal/wrapper | Wrapper v2 (Go): entrypoint mỏng ở cmd/fcwrap + internal/wrapper (discover/fingerprint/gates/store/serve/merge/runner/observe) + internal/scunion |
| fake-compiler/      | Compiler giả lập + scenario runner                                                                                                |
| asar-loader/        | Loader bootstrap, modules ngoài (_patchmods), tools build/verify/sync                                                             |
| asar-patches/       | Specs + builder + nghiệm thu cho app.asar                                                                                         |
| tools/              | Báo cáo parity shadow, kiểm chứng GIF/HUD, phân tích thời gian build từ FE log                                                    |
| cmd/crafttool + scripts/ | Cửa ngõ build/verify/install là binary Go `crafttool` (cmd/crafttool); scripts/ chỉ còn Python lab thăm dò (xem scripts/README.md) |
| docs/               | Tài liệu vận hành — mục lục tại docs/README.md                                                                                    |
| releases/           | Manifest từng đợt phát hành (SHA artifact + đường lui)                                                                            |
| archive/v1-wrapper/ | v1 đóng băng tại v1.0.22 (chỉ rollback)                                                                                           |
| fixtures/           | Sinh fixture project test sạch bằng `crafttool fixture` (xem fixtures/README.md)                                                                    |

## Yêu cầu tiên quyết

- Craftland Studio 1.19.4689915 (stock asar SHA-256 d3105967... như trong releases/)
- Go theo wrapper/go.mod
- Python 3.11+
- Node 22+

## Build và kiểm chứng

Các script tự dò Studio qua $CRAFTLAND_STUDIO_DIR (mặc định %LOCALAPPDATA%\Programs\Craftland Studio) và stock asar qua $CRAFTLAND_STOCK_ASAR — không hardcode máy cá nhân.

    go run ./cmd/crafttool verify              # toàn cổng: Go + fake scenarios + loader tests + asar builds
    go run ./cmd/crafttool verify --skip-asar  # không cần stock app.asar
    go run ./cmd/crafttool verify --legacy     # thêm test v1 đóng băng
    go run ./cmd/crafttool build --mode serve  # build wrapper serve + 2 ứng viên asar, ghi releases/<version>.json

Lưu ý: crafttool build mặc định dựng wrapper ở mode shadow. Muốn cài production phải dùng --mode serve (installer chính bên dưới tự làm việc này).

## Cài đặt / rollback (chỉ qua script, dry-run mặc định)

Đường cài chính thức là installer tổng hợp — nó build ở mode serve, đối chiếu hash với manifest đã pin trong releases/, kiểm tra phiên bản Studio, rồi mới publish:

    go run ./cmd/crafttool install          # chỉ build + kiểm tra, không ghi live
    go run ./cmd/crafttool install --execute

Cài từng phần bằng crafttool publish khi cần:

    go run ./cmd/crafttool publish                    # xem kế hoạch (không ghi gì)
    go run ./cmd/crafttool publish --execute          # wrapper + loader pair
    go run ./cmd/crafttool publish --what asar --execute   # chỉ ứng viên specs

Script kiểm tra SHA với manifest trước khi chép, park bản live cũ (fccompile_external_<sha8>.exe / app.asar.pre-<sha8>), và từ chối chạy khi editor/compiler đang mở. Rollback: chép lại bản đã park, hoặc với loader chỉ cần tạo file _patchmods/DISABLE (hoặc xoá thư mục _patchmods) là editor về hành vi stock ngay. Chi tiết cổng live-trial bắt buộc trước khi cài production: docs/V2-LIVE-TRIAL.md.

## Xử lý sự cố thường gặp

- **Báo thiếu app.asar gốc / sai checksum khi build:** khâu dựng chỉ chấp nhận file asar gốc có SHA d3105967... làm nền; app.asar đã vá sẽ bị từ chối. Hãy đặt $CRAFTLAND_STOCK_ASAR trỏ tới file stock gốc (thường là resources/app.asar.stock-d3105967 trong thư mục cài Studio), hoặc khôi phục file đó từ bản cài Studio chưa vá. Lưu ý các file app.asar.pre-<sha8> là bản vá cũ được park lại, không dùng làm nền dựng được.
- **Báo artifact khác manifest khi publish:** hãy build lại bằng build_all.py --mode serve rồi publish lại trong cùng một trạng thái cây nguồn; đừng dùng artifact của lần dựng khác (hash binary thay đổi theo trạng thái git/phiên bản Go).
- **Báo Studio/compiler đang chạy:** đóng editor hoàn toàn (và đợi lượt spawn đang chạy xong) rồi cài lại.
- **Wrapper bị thay lại bằng compiler thật sau khi dùng editor ở phiên khác:** chạy lại publish_live.py --what wrapper --execute (vài giây); các bản đã park nằm cùng thư mục release.
- **Lượt spawn đầu tiên luôn full-compile:** đúng thiết kế — chưa có snapshot thì phải compile thật một lần để lưu baseline. Nếu lần đó compile lỗi (exit khác 0), wrapper không lưu baseline (full-nostore) và lượt sau vẫn full-compile; sửa lỗi project trước thì HIT sẽ tự có ở lượt kế tiếp. Với project chỉ dùng graph, lần đầu cần full compile để lưu snapshot, hai lần sau khi đầu vào giữ nguyên kỳ vọng HIT.

## Khi Studio / compiler có bản mới

Quy trình đầy đủ trong docs/UPDATE-STUDIO.md (asar đổi bản) và docs/UPDATE-COMPILER.md (compiler đổi bản). Tóm tắt: neo lệch thì builder dừng ngay tại replacement lệch — định vị lại neo, giữ nguyên ngữ nghĩa, node --check + harness liên quan; tuyệt đối không áp lại cache-server (ADR-004 đã bác bỏ bằng thực nghiệm).

## Tài liệu

Mục lục duy nhất tại docs/README.md (kiến trúc, feature-map, spec inventory, troubleshooting, playbook cập nhật, ADR và lịch sử nghiên cứu đã đóng băng).

## Đóng góp

Xem CONTRIBUTING.md — quy ước layout, frozen contracts của wrapper, và cổng phát hành.
