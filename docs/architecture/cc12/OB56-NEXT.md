# OB56 · Handoff A/B atlas và tích hợp compiler vào wrapper

## Trạng thái nhánh

`rebuild-go-tooling` tại `2a8cef6` và `feat/ob56` tại `bc23d83`
đều là ancestor của `phase3/emit`. Các nhánh tracking đã được đối chiếu
cùng công cụ với nhánh local. Tiếp tục từ `phase3/emit`. Trước mỗi đợt
tích hợp, cập nhật refs và kiểm merge-base để phát hiện các commit mới
ở nhánh nguồn. Đưa từng thay đổi mới qua gate tương ứng.

Gói đo giữ các route hiện có. PVZFCC/DigAPet dùng Phase 3.10-only với
4 parser worker khi phiên Studio bật thử. Fish-it dùng stock qua wrapper
serve. Publish dùng stock direct. Gói đo chưa cài vào Studio.
Candidate chỉ thêm atlas profiler nằm ở `out/atlas-profiler/app.atlas-profiler.asar`,
SHA-256 `feaef7209ff262c5c09dbb8df49038d40996b5d3097f2f543851f11e0659555c`.
Full verify và harness chạy trên chính candidate đo đều qua.

## Profiler và cách đọc

- `FCC_ATLAS_PROFILE=1` trong candidate trial bật
  `atlas.hash/pvr/pack/save` và các mốc tương ứng `atlas2.*`. Hash là
  giai đoạn kiểm đầu vào và freshness. PVR ghi số platform thực sự cần
  convert. Pack đo dựng package item. Save ghi đúng cửa sổ ba lời gọi
  `SaveOrDelete`, gồm encode/ghi của chính helper.
- `FCC_TEXTURE_READ_PROFILE=1` tách thời gian await của open/read/close
  trên đường texture async Preview. Ghi byte, lỗi, max và histogram
  với các biên 1, 4, 16, 64, 250 ms. Thời gian ghi nhận ở JS gồm cả
  chờ libuv và callback được chạy lại. Số cộng giữa platform có thể
  chồng nhau. Dùng wall theo nhóm khi báo thời gian thực.
- Benchmark headless chạy hàm texture trích từ ASAR trên file PVR thật.
  Đối chứng RAM dùng cùng các điểm yield, cùng byte payload. Cặp atlas
  dùng PNG từ cache thật và hai converter stock, với cờ platform đọc từ
  bản OB56. Hash/gzip/save trong benchmark atlas là phép mô phỏng cục bộ.
  Mốc từ profiler trong Studio mới đo được phần dựng package, encode,
  ghi và tương tác Unity của exporter thật.
- Chạy riêng từng project rồi chạy chồng trong hai tiến trình độc lập.
  Đảo thứ tự A/B giữa các vòng. So byte đầu ra trong mỗi project.
  Bộ đếm disk/CPU cấp máy dùng để đối chiếu khung giờ. Bằng chứng
  quy được đến tiến trình cần trace File I/O, Disk I/O và CPU scheduling
  cùng timestamp của phiên Studio.

Chạy `node asar/tools/benchmark_asset_io.cjs <config.json>` trên máy
Windows đã có cache hai project. JSON cấu hình có `projects` ánh xạ
tên sang thư mục project, `extracted` là cây ASAR đã extract, `pvr`
là thư mục có hai converter stock và `scratch` là thư mục tạm ngắn
dành riêng cho kết quả. Có thể chọn `type` là `texture` hoặc `atlas`,
và chỉnh `textureGroups`, `textureRounds`, `atlasPages`, `atlasRounds`.
Lưu JSONL ngoài Git.

## Kết quả A/B headless ngày 17/12/2026

Texture dùng 160 nhóm, 480 file mỗi project, với bốn mẫu mỗi ô.
File được làm ấm trước khi lấy mẫu. Bảng ghi median wall, đơn vị ms.

| Project | Từ RAM, riêng | Từ RAM, chồng | Đọc file, riêng | Đọc file, chồng |
| --- | ---: | ---: | ---: | ---: |
| PVZFCC | 7,23 | 6,55 | 46,48 | 52,99 |
| DigAPet | 6,43 | 7,23 | 49,67 | 53,62 |

Byte payload khớp ở cả hai chế độ. Các lượt đọc file báo tổng 536 MiB
logic. Bộ đếm đọc vật lý toàn máy chỉ khoảng 4,6 MiB trên chín mẫu
1 giây trong cửa sổ đo, đủ để thấy phần lớn dữ liệu đến từ cache hệ
điều hành trong phép thử này. Tổng await open + close lớn hơn read ở
cả hai project. Chồng hai lượt đọc file làm wall tăng khoảng 4–7 ms.
Độ phân giải bộ đếm và phép đo headless chưa đủ để quy lần chờ tại
file I/O cho OS scheduler, libuv queue hay metadata lookup, và không
tái hiện mức chậm nhiều giây từng thấy trong Studio.

Atlas dùng hai trang PNG lớn nhất của mỗi project, sáu conversion
mỗi lượt, hai mẫu mỗi ô. Bảng ghi median wall riêng **PVR** thực,
đơn vị giây. Payload PVR khớp hash giữa các cấu hình.

| Project | 1 job, riêng | 3 job, riêng | 1 job, chồng | 3 job, chồng |
| --- | ---: | ---: | ---: | ---: |
| PVZFCC | 10,75 | 6,33 | 12,11 | 8,22 |
| DigAPet | 8,44 | 4,51 | 9,44 | 7,50 |

Pool 3 rút ngắn wall khi mỗi project chạy riêng. Hai pool chồng nhau
làm PVR tăng khoảng 30% ở PVZFCC và 66% ở DigAPet so với pool chạy riêng.
Trong cửa sổ pool 3 chồng, median đọc đĩa vật lý làm tròn về 0 MiB/s,
CPU toàn máy khoảng 41% và queue CPU median 1. Mẫu này phù hợp với
tranh tài nguyên tính toán ở đường PVR. Bộ đếm toàn máy không xác định
được luồng nào bị deschedule hoặc có tranh cache/băng thông bộ nhớ.
Gzip/read proxy chỉ khoảng 0,15–0,21 s mỗi lượt và save proxy 7–10 ms.

Khi đo lại trong Studio, dùng candidate chỉ thêm `trial-atlas-sub`
vào bộ spec đang dùng và bật hai biến profiler. Đo theo cặp một editor,
rồi hai editor chạy cùng workload. Nếu PVR chồng vẫn kéo dài với
physical disk thấp, thử giới hạn PVR dùng chung trước khi tăng worker.
Nếu texture warm thật tái hiện tail nhiều giây, thu File I/O, Disk I/O
và CPU scheduling theo PID renderer để truy nguyên trước khi đổi API.

## Refactor và merge theo từng bước

| Bước | Ranh giới và việc làm | Gate trước khi merge |
| --- | --- | --- |
| M0 | Giữ baseline OB56 và ba corpus. Gom kết quả A/B với phiên bản toolchain, hash đầu vào và ký hiệu route. Đóng gói bản đo riêng với ASAR, runtime, sidecar và stock pin. | Replay Fish-it/PVZFCC/DigAPet, wrong-owner control, ASAR synthetic và hash của gói. |
| M1 | Đưa `PreparedInputs` về generation/coordinator. Dựng một snapshot bất biến từ nguồn, EditorGen, profile, ABI, registry và flags. ASAR gửi invocation và nhận tiến độ, wrapper nhận digest đã chụp. | Thay file giữa build, đổi EditorGen, đổi compiler, chạy hai build chồng lượt. Snapshot không được lẫn generation. |
| M2 | Đưa engine parse/bind/IR/allocate/emit từ lab vào package compiler qua từng lát. Backend sở hữu typed declarations và bảng owner/PropID. Cùng một nguồn sinh graph, manifest và bằng chứng. | Cùng corpus qua canonical và PropID với từng số worker. Ca đổi owner/event/resource/UID seed phải fail hoặc rebuild đúng. |
| M3 | Đưa cả stock và Phase 3.10 về `VerifiedBundle`. Adapter stock lấy typed evidence từ assembly + EditorGen đã ghép, adapter Phase 3.10 xuất evidence trực tiếp từ binder. Cache coordinator ghim producer/version, khóa, ghi stage, archive và khôi phục nguyên tử. | Exact HIT thật, archive/proof hỏng, cancellation, fallback và đổi backend. Fish-it giữ stock. Publish đi thẳng stock và kiểm package độc lập. |
| M4 | Sau khi dùng chung cache coordinator, đo SHA, archive unpack, decode, binding và copy trước khi giảm chi phí. Tái sử dụng AST theo file và grammar version, rồi tiến tới typed IR với invalidation qua cạnh dependency. | PVZFCC và DigAPet edit body/API/event/resource, Fish-it stock replay, mọi gate canonical/PropID và runtime smoke. |
| M5 | Gộp phần điều phối của ASAR/loader và giảm duplicate wrapper khi hai adapter ổn định. Tách asset exporter khỏi compiler cache. Đưa cài đặt A/B và rollback vào cùng pipeline pin phát hành. | Kiểm material/texture/animation/prefab/scene ở Publish stock, validate hiệu năng và log rollback trước khi promote. |

Wrapper hiện đã có đường proof từ assembly + EditorGen cho stock.
Khi compiler mới xuất được evidence có kiểu, coordinator có thể dùng
trực tiếp thay vì dựng lại quan hệ từ wire. Các gate kiểm bytes,
generation và owner vẫn đặt ở chỗ công bố bundle. Kho dữ liệu có thể
dùng chung cơ chế lưu và khóa trong khi mỗi producer giữ namespace
cache riêng. Migrate đúng thứ tự để debug được lỗi phát sinh ở từng
đợt và giữ phép so stock.

Chi tiết dữ liệu và trạng thái trước đợt đo tại
[bàn giao OB56](OB56-HANDOFF.md) và [hợp đồng tích hợp](PRODUCTION-INTEGRATION.md).
