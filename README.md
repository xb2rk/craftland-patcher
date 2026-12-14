# craftland-patcher

## RC v2.0.12-rc.1 · nhánh codex/rc-2.0.12

Đóng Studio, dùng cùng phiên bản và công cụ như Stable bên dưới.

```powershell
git fetch origin --tags
git switch --detach v2.0.12-rc.1
python -X utf8 scripts/install_stable.py --execute
```

Installer lấy phiên bản theo VERSION. Để đo GameView, đặt
`$env:FCC_GAME_PROFILE="1"` rồi mở Studio từ cùng cửa sổ PowerShell.
Xem [U11](docs/U11-RUNTIME.md) để tạo bản sao PVZ thử nghiệm.
Khoảng chờ giữa các bảng chỉ áp dụng khi tạo bản sao có --board-gap-ms.

## Stable v2.0.11 · Windows · Craftland Studio 1.19.4689915

Đóng Studio, dùng Python 3.11+, Node 22+ và Go theo `wrapper/go.mod`.
Chạy từ thư mục repo trên nhánh main.

```powershell
git pull --ff-only origin main
python -X utf8 scripts/install_stable.py --execute
```

Bỏ `--execute` để chỉ build và kiểm tra. Installer dùng wrapper serve, ASAR kết hợp
và các module trong `_patchmods`. U4 dùng bản sao WASM riêng để đo UI khi có
đúng bản EditorApp. Không chép cache PVZ từ máy khác.
Nếu thiếu ASAR gốc, trỏ `CRAFTLAND_STOCK_ASAR` đến file stock có SHA-256
trong `releases/v2.0.11.json`. Máy cần có `fccompile_external.exe` đúng layout.

Với DigAPet chỉ dùng graph, lần đầu cần full compile để lưu snapshot.
Hai lần build tiếp theo khi đầu vào giữ nguyên kỳ vọng `HIT`. Đổi script
sẽ full compile nếu chưa có snapshot khớp. Xem chi tiết ở
[ghi chú R1.8e–i](docs/REA-2026-12-14-graph-only.md).
Không đổi tên `fccompile.exe` để thay thế. Xem thêm [quy trình khôi phục](#cài-đặt--rollback-chỉ-qua-script-dry-run-mặc-định).

Patch nguồn cho Craftland Studio: **fccompile wrapper** (Go — thay vị trí gọi
compiler để biên dịch tăng tiến không cần full-compile mỗi lần) và **asar
patches** (vá hiệu năng cho Electron shell của editor). Repo này là nguồn
canonical duy nhất; bản cài live trên máy được tái tạo từ đây và kiểm chứng
bằng SHA-256 trong `releases/`.

> **Trạng thái:** v2 là đường chính (`wrapper/`, `asar-loader/`, builder asar
> đời mới). v1 đóng băng tại `archive/v1-wrapper/` ở tag
> [`v1.0.22`](https://github.com/xb2rk/craftland-patcher/releases/tag/v1.0.22)
> trên GitHub — điểm khôi phục/rollback, không sửa nữa. Tag `v2.0.0` chỉ đặt
> sau khi qua cổng live-trial trong `docs/V2-LIVE-TRIAL.md`.

## Kiến trúc tóm tắt

- **Wrapper** (`wrapper/`, module `fcwrap2`): mỗi lần editor spawn compiler,
  wrapper băm đầu vào → qua các cổng HIT → merge-serve theo prev-space
  (stub-slicing mặc định) → full-compile. Mọi quyết định ghi shadow-log.
  Parallel iso-compile cho tập graph rời nhau nằm sau env `FCC_V2_PARALLEL_ISO`
  (mặc định TẮT, fail-closed về tuần tự). Chi tiết: `wrapper/README.md`,
  `docs/ARCHITECTURE.md`.
- **Asar**: hai tầng bổ sung nhau —
  - `asar-patches/`: patch-spec JSON (mỗi thay thế neo chuỗi nguyên văn,
    builder khẳng định đúng số lần xuất hiện) cho các vá tĩnh
    (tier-3 atlas, scene COW/gzip, atlas-skip…). Spec bị ADR-004 bác bỏ
    (cache-server) nằm trong deny-list của builder.
  - `asar-loader/`: bootstrap 2 neo (main + renderer) nạp các module JS
    ngoài từ `_patchmods/` (`warn-off`, `compile-dedupe`), có kill-switch
    `DISABLE` và fail-safe về stock. Module mới = thêm file + một dòng manifest.
- **Fake-compiler** (`fake-compiler/`): compiler giả lập để test toàn bộ
  đường đi wrapper không cần editor/compiler thật.

## Cấu trúc repo

| Thư mục | Nội dung |
|---|---|
| `wrapper/` | Wrapper v2 (Go): discover/fingerprint/gates/store/serve/merge/runner/observe |
| `fake-compiler/` | Compiler giả lập + scenario runner (12 kịch bản) |
| `asar-loader/` | Loader bootstrap, modules ngoài, tools build/verify/sync |
| `asar-patches/` | Specs + builder + nghiệm thu cho app.asar |
| `tools/` | Báo cáo parity shadow, kiểm chứng GIF/HUD, phân tích thời gian build từ FE log (`analyze_build_log.py`) |
| `scripts/` | `build_all.py` · `verify_all.py` · `publish_live.py` · `headless_spawn.py` (spawn compiler không cần editor) |
| `docs/` | Tài liệu vận hành — mục lục tại [`docs/README.md`](docs/README.md) |
| `releases/` | Manifest từng đợt phát hành (SHA artifact + đường lui) |
| `archive/v1-wrapper/` | v1 đóng băng tại `v1.0.22` (chỉ rollback) |
| `fixtures/` | Bootstrap fixture cho project test |

## Build & kiểm chứng

Cần Go (phiên bản trong `wrapper/go.mod`), Python 3, Node. Các script tự dò
Studio qua `$CRAFTLAND_STUDIO_DIR` (mặc định `%LOCALAPPDATA%\Programs\Craftland
Studio`) và stock asar qua `$CRAFTLAND_STOCK_ASAR` — không hardcode máy cá nhân.

```powershell
python scripts/verify_all.py              # toàn cổng: Go + fake scenarios + loader tests + asar builds
python scripts/verify_all.py --skip-asar  # không cần stock app.asar
python scripts/verify_all.py --legacy     # thêm test v1 đóng băng
python scripts/build_all.py               # build wrapper + 2 ứng viên asar, ghi releases/<version>.json
```

Từng phần: `cd wrapper; go vet ./...; go test ./...` ·
`python fake-compiler/run_scenarios.py` ·
`node asar-loader/tools/test_loader_proto.js`.

## Cài đặt / rollback (chỉ qua script, dry-run mặc định)

```powershell
python scripts/publish_live.py              # xem kế hoạch (không ghi gì)
python scripts/publish_live.py --execute    # cài wrapper + loader pair
python scripts/publish_live.py --what asar --execute   # chỉ ứng viên specs
```

Script kiểm tra SHA với manifest trước khi chép, park bản live cũ
(`fccompile_external_<sha8>.exe` / `app.asar.pre-<sha8>`), và từ chối chạy
khi editor/compiler đang mở. Rollback: chép lại bản đã park, hoặc với loader
chỉ cần tạo file `_patchmods/DISABLE` (hoặc xóa thư mục `_patchmods`) là
editor về hành vi stock ngay. Chi tiết cổng live-trial bắt buộc trước khi
cài production: `docs/V2-LIVE-TRIAL.md`.

## Khi Studio / compiler có bản mới

Quy trình đầy đủ trong `docs/UPDATE-STUDIO.md` (asar đổi bản) và
`docs/UPDATE-COMPILER.md` (compiler đổi bản). Tóm tắt: neo lệch thì builder
dừng ngay tại replacement lệch — định vị lại neo, giữ nguyên ngữ nghĩa,
`node --check` + harness liên quan; tuyệt đối không áp lại cache-server
(ADR-004 đã bác bỏ bằng thực nghiệm).

## Đóng góp

Xem [`CONTRIBUTING.md`](CONTRIBUTING.md) — quy ước layout, frozen contracts
của wrapper, và cổng phát hành.
