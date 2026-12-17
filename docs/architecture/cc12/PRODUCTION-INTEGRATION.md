# Tích hợp compiler Phase 3.10 vào đường build chính

[Bàn giao OB56, trạng thái cài thử và kế hoạch atlas/compiler](OB56-HANDOFF.md)

## Phạm vi

Phase 3.10 đã có frontend, binder, typed IR, allocator và emitter kiểm
được với stock 1.14.0 trên PVZFCC và DigAPet. ASAR điều phối EditorGen,
resource, atlas và scene. Wrapper đang chứa cả điều phối build lẫn phần
suy binding từ output của compiler stock. Khi frontend mới trở thành một
backend được hỗ trợ, đường Preview của nó cần giao bằng chứng generation
trực tiếp cho wrapper.

Publish tiếp tục dùng compiler stock và staging của Studio. Chỉ mở
đường Publish cho backend khác bằng một thay đổi riêng sau khi kiểm package
runtime, gồm material, texture, animation, scene và prefab.

## Luồng và các hợp đồng

```mermaid
flowchart LR
    ST["Studio adapter"] --> EG["EditorGen"]
    EG --> IN["PreparedInputs"]
    IN --> CO["Build coordinator"]
    CO --> SC["Stock backend"]
    CO --> FC["Phase 3.10 backend"]
    FC --> IR["BoundProgram + ID allocation"]
    IR --> OB["VerifiedBundle"]
    SC --> OB
    OB --> CA["Preview cache / staging"]
    CA --> RT["Resource, atlas, scene"]
    ST --> PU["Publish"]
    PU --> SC
```

**PreparedInputs** cố định danh sách và byte source, toàn bộ EditorGen, ABI
profile, symbol registry, phiên bản backend và flags ảnh hưởng đến output.
Coordinator tạo identity một lần từ đầu vào đã chụp. Backend và bộ kiểm
đọc cùng generation. Wrapper dùng đường dẫn và timestamp để điều phối,
còn việc quyết định HIT dựa trên identity đã xác thực.

**BoundProgram** mang typed IR, symbol chủ, loại ID và dependency đã resolve.
Allocator cấp ID theo thứ tự xác định từ các khai báo. Emitter xuất cả
bundle lẫn bảng binding có kiểu từ cùng dữ liệu. Adapter đọc ABI descriptor
đã pin theo phiên bản compiler. Hành vi của API, event, enum và resource
key được biểu diễn trong registry.

**VerifiedBundle** ghép output, manifest, binding, identity đầu vào, hash
toàn bộ archive và phiên bản validator. Publish output qua staging
nguyên tử. Archive chỉ được phục hồi khi nó thuộc đúng generation và đủ
bằng chứng kiểm tra. Các phép remap legacy của compiler stock cần metadata
riêng. Bundle từ typed IR chỉ dùng phép transform có hợp đồng và test.

## Thứ tự triển khai sau merge

| Đợt | Thay đổi | Gate nghiệm thu |
| --- | --- | --- |
| 0. Đo và giữ baseline | Đo cold thật với cùng snapshot EditorGen và source. Ghi riêng parser 1/2/4 workers, binder/IR, allocate, probe, encode, kiểm bundle và install. Đo riêng cache key, archive read/extract và validate. Giữ benchmark lần đầu và các lần lặp tách bạch. | Cùng toolchain và cùng input. Report wall median/p95, CPU/alloc, file count/byte I/O và route. Replay cả source gốc, code edit lẫn EditorGen edit. |
| 1. Tối ưu compiler | Dùng profile để ưu tiên bottleneck. Tái sử dụng AST theo hash từng file nếu được, còn binder dùng dependency IR để invalidation. Parser có thể chạy song song thêm khi chưa bão hòa. Bind, cấp ID và emit ra cùng thứ tự xác định giữa các worker. | PVZFCC/DigAPet canonical và owner/PropID pass ở cold, HIT, edit và đổi thứ tự worker. Thêm fixture đổi overload, event, enum, partial property và EResKeyPrefab. |
| 2. Hoàn thiện đường warm | Dùng graph decode chung cho các bước kiểm event/signature/property. Tách I/O archive khỏi bước validate để đo khuếch đại read/write. Đánh giá đọc và kiểm từ cùng snapshot bất biến hoặc từ proof có version. Giữ production revalidate cho tới khi thử tamper, stale proof, cross-generation và interruption đều pass. | Output HIT khớp byte của emitter. Source, EditorGen, compiler hoặc options đổi phải MISS. Corrupt archive và stale proof chạy lại emitter trong Preview. StringCollection lấy từ Studio ở thời điểm install. Publish gọi stock một lần. |
| 3. Di chuyển ranh giới | Chuyển frontend, binder/IR, allocator và emitter từ lab vào `internal/compiler`. Đưa hợp đồng input/ABI vào generation và wire schema. Đưa contract staging, transaction và cache policy vào coordinator. Giữ adapter Studio và executable wrapper mỏng. | Di chuyển theo từng nhóm file, chạy replay trước và sau mỗi nhóm. Check legacy và Phase 3.10 cùng qua gate stock Publish, actual ASAR và synthetic verify. |
| 4. Chuyển quyền sở hữu | Phase 3.10 đưa typed binding/proof thẳng cho coordinator. Dùng adapter riêng cho stock legacy cần suy ra binding. Hợp nhất artifact manifest, ASAR và runtime pin với phiên bản sidecar, smoke cài đặt và rollback theo cặp. Bỏ helper legacy chỉ sau khi corpus và telemetry xác nhận caller đã chuyển. | Profile compiler mới hoặc ABI chưa biết phải có verdict rõ. Preview-only báo lỗi có lý do. Đường native hiện hành vẫn chạy qua wrapper. Kiểm package Publish cục bộ và gameplay trên cả hai project trước khi phát hành. |

Tách `internal/compiler` theo trách nhiệm có caller thật. Parser và IR phục
vụ frontend. Emitter đọc IR và ABI. Coordinator chịu trách nhiệm cache,
policy và staging. Wrapper nhận invocation, chuyển route và ghi telemetry.
Manifest phát hành tiếp tục pin cả ASAR, runtime modules, executable và
native compiler dự kiến. Các ranh giới này mở rộng kế hoạch hiện có.
[Kế hoạch refactor codebase](../CODEBASE-REFACTOR-PLAN.md)

## Bằng chứng cho bước tối ưu đầu tiên

Đo bốn lần trên mỗi corpus tạm với archive đã xác thực. Trước thay đổi,
median kiểm bundle là 1.219 ms trên PVZFCC và 1.234 ms trên DigAPet.
Xác minh và bung archive lần lượt mất 583 ms và 455 ms. Hai lần hash
source cộng lại khoảng 123 ms và 99 ms. Phần thời gian này không gồm
EditorGen của Studio hay render tiến độ.

Bước đầu trong workspace dùng một graph đã giải mã cho cả validator
event, signature và property. Cùng bộ kiểm chạy lại cho median kiểm
bundle khoảng 850 ms và 495 ms. Hai nhóm mẫu có tải máy khác nhau, vì vậy
đây là số của riêng span validator. Cần đo Run Game lặp lại ở một phiên
Studio với bản tích hợp tương ứng để kết luận về tổng thời gian HIT.

## Giới hạn tương thích

Mục tiêu là bỏ suy đoán trên đường Phase 3.10 đối với dialect và profile
đã kiểm. Ví dụ, thay việc tìm tên API trong blob bằng loại operand và
owner đã khai báo trong ABI và typed binding. Với bản Studio đổi ABI,
tiếp nhận descriptor, BuiltinSymbol và bộ thư viện đã pin, rồi chạy cùng
corpus trước khi bật transform. Tương thích với compiler đóng chưa biết
cần một contract mới hoặc native passthrough theo mode. Tỷ lệ pass trên
hai corpus hiện tại chỉ xác nhận đúng phạm vi đã replay.
