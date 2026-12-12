# Glossary — thuật ngữ Craftland Studio / wrapper

Thuật ngữ dùng trong repo này và trong log của editor. Mục nào là
suy ra từ log (proxy) thay vì chuỗi UI thật đều ghi rõ.

## Build & editor

- **Spawn**: một lần editor gọi `fccompile_external.exe` (đang là wrapper
  serve của ta) để biên dịch project.
- **Cold compile**: spawn phải biên dịch toàn bộ (không snapshot/HIT/merge).
- **editorGen**: thư mục `Temp/UGCLanguage/editorGen` do editor sinh;
  chứa `EditorGenLib.fcc` + `EditorGenSymbol.json` — đầu vào định danh
  (registration ID, symbol) cho compiler.
- **Registration ID** (`EDITOR_GEN_RESOURCE_REGISTERATION_ID…`): định danh
  của graph đăng ký tài nguyên người dùng; phải giữ nguyên qua các lần
  serve nếu không HUD/resource sẽ mất liên kết.
- **FE log**: log của frontend editor (`%APPDATA%/FE/logs/*.log`, kênh
  `editorview`). Các chuỗi UI "build game" / "start clients" /
  "Debug data saved" **không** xuất hiện trong file log.
- **RuntimeDataUrl** (proxy): dòng log đánh dấu mốc editor bắt đầu nạp
  runtime — dùng làm mốc "start clients" khi phân tích thời gian.
- **`/packages/` load**: lần load `/packages/…` đầu tiên sau Runtime —
  mốc phụ để chia đoạn nạp client.

## Warning & lỗi thường gặp

- **Preview-state warning**: `Warning: The content of the preview state
  is not stable: …` in ra stdout của compiler khi dùng các API trạng
  thái xem trước (vd DrivingStatus). Vô hại với output cuối nhưng
  từng gây spam ~2.200 dòng/đêm trước khi warn-off patchmod chặn.
- **`Send UpdateResourceByData`**: cảnh báo phía Unity/engine mà patch
  warn-off đã tắt ở tầng loader.
- **`updateCommandTrackers`**: lỗi nhiễu có từ trước bản v2 (thấy cả
  trong log tháng 11) — không phải do patcher.

## Wrapper serve (v2)

- **HIT**: fingerprint nguồn không đổi so với snapshot đã lưu → phục vụ
  ngay output đã biên dịch, không gọi compiler (~0,8s trong editor).
- **Merge-serve**: chỉ biên dịch lại các graph đã sửa trong bản staging
  riêng (isolated compile), rồi remap ID từ generation của bản staging
  về generation của snapshot (prev space) bằng paired-walk
  (`collectPairs`/`transformGraph`). Graph không sửa giữ nguyên byte.
- **Stub iso**: bản staging tối giản cho merge (chỉ subset graph + hợp
  đồng) thay vì full project.
- **Parallel-iso**: chia tập graph đã sửa (độc lập theo ScriptDepend)
  thành các shard, compile song song mỗi shard một tiến trình riêng
  (`FCC_V2_PARALLEL_ISO=1`, mặc định OFF). Oracle so khớp bằng canonical
  form đã dịch qua pair-map, không bao giờ so byte thô.
- **Canonical form / oracle**: dạng chuẩn hoá của graph (ID đã resolve
  theo tên, dòng đã sort) dùng để so khớp giữa các generation có
  allocation ID khác nhau. Type không có tên render dạng `#<số>`.
- **Logic-type**: type ID số ≥100000 không có tên trong TypeMap (type do
  compiler tự sinh cho logic nội bộ); số của nó trôi theo từng
  generation — nguyên nhân gốc khiến so khớp thô luôn sai.
- **Verdict**: kết quả một spawn ghi vào shadow log — `PASS` (merge
  thành công), `HIT`, `baseline-stored` (cold xong và đã lưu snapshot),
  `gate-blocked` (gate chặn → full compile), `fallback-*` (từng cổng
  merge/parallel không đạt, kèm lý do: `canon-mismatch`,
  `pair-unstable`, `unknown-field`, …).
- **Shadow log**: `shadow-v2.jsonl` trong cache dir của wrapper — mỗi
  spawn một record gồm `hashMs`/`gateMs`/`serveMs`, gates và verdict.
- **M2 (append-interface)**: đường phục vụ chưa triển khai cho ca thêm
  member vào graph cũ — thiết kế ở `docs/M2-DESIGN.md`.

## Giao thức biên dịch

- **`.fccb`**: blob đã biên dịch của một graph/assembly (protobuf lồng
  trong envelope base64-token đặt tên file). Layout thấy ở
  `docs/SCHEMA-REFERENCE.md`.
- **Seed snapshot / seed-stable**: ID đã có trong snapshot đầu vào được
  compiler giữ nguyên; ID mới append theo bộ đếm/mức seed.
  `GenPreCompileAssembly` chỉ lặp map để *lọc và sắp xếp*, không cấp ID.
- **Pair space**: không gian ID riêng theo ngữ cảnh (sigtype, rtype,
  vartype, defparam, prop, event, enum:…) — cùng một con số ở các space
  khác nhau là các định danh khác nhau.
