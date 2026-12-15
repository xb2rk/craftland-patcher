# craftland-patcher

Patch nguồn cho Craftland Studio (Free Fire UGC): **fccompile wrapper** (Go) thay thế trực tiếp lời gọi compiler để biên dịch tăng tiến không cần full-compile mỗi lần, kèm **asar patches** (patch-spec JSON) và **asar loader** (module JS ngoài) để tăng tốc Electron shell của editor. Repo này là nguồn canonical duy nhất; bản cài live trên máy được tái tạo từ đây và kiểm chứng bằng SHA-256 trong thư mục releases/.

## Trạng thái

- Phiên bản hiện tại: xem file VERSION và releases/v<VERSION>.json — đó là nguồn sự thật cho hash của từng artifact.
- `main` là nhánh Stable. Nhánh `rebuild-go-tooling` dùng một Go module tại gốc repo.
- Nguồn v1 giữ tại git tag `v1.0.22` (đã xoá khỏi HEAD) — chỉ dùng để rollback/tái tạo binary cũ.

## Kiến trúc tổng quan

- **Wrapper** (`cmd/fcwrap` và `internal/wrapper`): mỗi lần editor spawn compiler, wrapper bám đầu vào rồi qua các cổng HIT → merge-serve theo prev-space (stub-slicing mặc định) → full-compile. Mọi quyết định ghi shadow-log. Parallel iso-compile cho tập graph rời nhau nằm sau env FCC_V2_PARALLEL_ISO (mặc định TẮT, fail-closed về tuần tự). Logic nằm trong internal/wrapper, entrypoint mỏng ở cmd/fcwrap/main.go, oracle StringCollection ở internal/scunion. Chi tiết: docs/WRAPPER.md, docs/ARCHITECTURE.md.
- **Asar** gồm hai tầng bổ sung nhau:
  - asar-patches/: patch-spec JSON (mỗi thay thế neo chuỗi nguyên văn, builder khẳng định đúng số lần xuất hiện) cho các vụ việc tĩnh (tier-3 atlas, scene COW/gzip, atlas-skip...). Spec bị ADR-004 bác bỏ (cache-server) nằm trong deny-list của builder; một số spec trong asar-patches/specs/trials/ đã được promotion vào asar-patches/specs/active.json (merge-wait, trial-export, trial-prefab, trial-r16, trial-resource, trial-timing, trial-warm) và thuộc candidate production; các spec trials không có tên trong active.json thì chưa thuộc.
  - asar-loader/: bootstrap 2 neo (main + renderer) nạp các module JS ngoài từ _patchmods/ (warn-off, compile-dedupe, freeze-guard, read-probe), có kill-switch DISABLE và fail-safe về stock. Thêm module mới = thêm file + một dòng manifest.
- **Fake-compiler** (cmd/fakefc/): compiler giả lập để test toàn bộ đường đi wrapper không cần editor/compiler thật.

## Cấu trúc repo

| Thư mục                                                    | Trách nhiệm                                                              |
| ---------------------------------------------------------- | ------------------------------------------------------------------------ |
| `cmd/crafttool`, `internal/cli`                            | Điểm chạy, tham số và điều phối lệnh. Xem `go run ./cmd/crafttool help`. |
| `cmd/fcwrap`, `internal/wrapper`, `internal/scunion`       | Wrapper, cache, incremental compile và hợp nhất StringCollection.        |
| `cmd/fakefc`, `internal/fixture`                           | Compiler giả lập, kịch bản kiểm thử và project mẫu.                      |
| `internal/asar`, `internal/specs`, `internal/loader`       | Đọc, sửa, đóng gói và kiểm tra ASAR bằng Go.                             |
| `internal/release`, `internal/install`, `internal/publish` | Manifest, cài đặt và đồng bộ artifact.                                   |
| `internal/analyze`, `internal/accept`, `internal/audit`    | Phân tích log và kiểm tra package.                                       |
| `asar-loader/`, `asar-patches/`                            | Module JavaScript, snippet, spec JSON, công cụ WASM và test Node.        |
| `lab/`                                                     | Thử nghiệm và đo hiệu năng bằng Python.                                  |
| `docs/`, `releases/`                                       | Tài liệu và manifest phát hành.                                          |

## Yêu cầu tiên quyết

- Craftland Studio 1.19.4689915 (stock asar SHA-256 d3105967... như trong releases/)
- Go theo `go.mod` ở gốc repo
- Python 3.11+ cho lab và unit test trong verify
- Node 22+

## Build và kiểm chứng

Các script tự dò Studio qua $CRAFTLAND_STUDIO_DIR (mặc định %LOCALAPPDATA%\Programs\Craftland Studio) và stock asar qua $CRAFTLAND_STOCK_ASAR — không hardcode máy cá nhân.

    go run ./cmd/crafttool verify              # toàn cổng: Go + fake scenarios + loader tests + asar builds
    go run ./cmd/crafttool verify --skip-asar  # không cần stock app.asar
    go run ./cmd/crafttool build --mode serve  # build wrapper serve + 2 ứng viên asar, ghi releases/<version>.json

Lưu ý: crafttool build mặc định dựng wrapper ở mode shadow. Muốn cài production phải dùng --mode serve (installer chính bên dưới tự làm việc này).

## Output và cấu hình

Chạy `npm ci` để bật kiểm tra kiểu JS. Dùng `go run ./cmd/crafttool build --mode serve --local-manifest` cho bản thử nghiệm. Binary, ASAR, loader và manifest cục bộ nằm trong `out/bin`, `out/asar`, `out/loader`, `out/manifests`. Mỗi lần verify tạo `out/verify/run-*` riêng. Thư mục `releases/` lưu các pin phát hành.

```powershell
go run ./cmd/crafttool clean --dry-run
go run ./cmd/crafttool clean
go run ./cmd/crafttool clean --all --dry-run
go run ./cmd/crafttool config show
```

Chỉ clean khi các tác vụ build và verify đã kết thúc. Mặc định xóa các thư mục verify và staging. Thêm `--all` để dọn cả bốn thư mục artifact ở trên. Không đặt dữ liệu thủ công trong những thư mục này. Cache compile, cấu hình và bản cài Studio nằm ngoài phạm vi clean. Nếu file bị khóa, đóng ứng dụng giữ file và chạy lại. Output cũ trong `asar-patches/out-spec2` không còn tham gia build.

Parallel mặc định tắt. Đọc [kết quả A/B, thứ tự ưu tiên và các cờ CLI](docs/INCREMENTAL-PARALLEL.md).

## Cài đặt / rollback (dry-run mặc định)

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
- **Báo artifact khác manifest khi publish:** hãy build lại bằng `go run ./cmd/crafttool build --mode serve` rồi publish lại trong cùng một trạng thái cây nguồn; đừng dùng artifact của lần dựng khác (hash binary thay đổi theo trạng thái git/phiên bản Go).
- **Báo Studio/compiler đang chạy:** đóng editor hoàn toàn (và đợi lượt spawn đang chạy xong) rồi cài lại.
- **Wrapper bị thay lại bằng compiler thật sau khi dùng editor ở phiên khác:** chạy lại `go run ./cmd/crafttool publish --what wrapper --execute` (vài giây); các bản đã park nằm cùng thư mục release.
- **Lượt spawn đầu tiên luôn full-compile:** đúng thiết kế — chưa có snapshot thì phải compile thật một lần để lưu baseline. Nếu lần đó compile lỗi (exit khác 0), wrapper không lưu baseline (full-nostore) và lượt sau vẫn full-compile; sửa lỗi project trước thì HIT sẽ tự có ở lượt kế tiếp. Với project chỉ dùng graph, lần đầu cần full compile để lưu snapshot, hai lần sau khi đầu vào giữ nguyên kỳ vọng HIT.

## Khi Studio / compiler có bản mới

Quy trình đầy đủ trong docs/UPDATE-STUDIO.md (asar đổi bản) và docs/UPDATE-COMPILER.md (compiler đổi bản). Tóm tắt: neo lệch thì builder dừng ngay tại replacement lệch — định vị lại neo, giữ nguyên ngữ nghĩa, node --check + harness liên quan; tuyệt đối không áp lại cache-server (ADR-004 đã bác bỏ bằng thực nghiệm).

## Tài liệu

Mục lục duy nhất tại docs/README.md (kiến trúc, feature-map, spec inventory, troubleshooting, playbook cập nhật, ADR và lịch sử nghiên cứu đã đóng băng).

## Đóng góp

Xem CONTRIBUTING.md — quy ước layout, frozen contracts của wrapper, và cổng phát hành.
