# CC12 Phase 2 · ID allocator — cổng byte-exact bị chặn bởi nondeterminism gốc

Ngày 16/12/2026, branch `phase1/resolver`. Ground truth trích bằng
`BuildGenMaps`/`PropNameIndex`/`EventIndexByID` (internal/generation)
từ compiled output của EXE gốc; test đo hai lượt compile liên tiếp
trên cùng project, cùng seed mirror (`TestPhase2IDDeterminism`,
opt-in `FC_TEST_COMPILER`/`FC_TEST_PROJECT`).

## Kết quả đo (PVZ, seed 100010, floor 100000)

| Space | Số lượng | Trùng ID số giữa 2 lượt | Thứ tự theo tên | Dải ID |
| --- | --- | --- | --- | --- |
| types | 89 | 0/89 | trùng phần lớn đầu dãy, chèn/xen từ file khác | lượt A 100327–100941, lượt B 100335–100978 (tập khác nhau) |
| props | 14 | 0/14 | **giống hệt, 0 inversions** | A 100501–100514, B 100407–100420 (dịch ~94) |
| events | 118 | 0/118 | **giống hệt, 0 inversions** | A 100789–100907, B 100828–100946 (dịch ~39) |

## Diễn giải

- Props/events được cấp theo một counter dùng chung toàn cục: thứ tự
  cấp theo tên xác định, nhưng offset đầu dãy lệch nhau giữa hai lượt
  vì số ID đã cấp cho các không gian khác trước đó khác nhau.
- Types chịu ảnh hưởng cả của thứ tự topo đồng hạng (duyệt map trong
  Go runtime là random), nên ngay cả thứ tự cũng không cố định.
- **Kết luận:** không tồn tại hàm thuần (seed, source) → ID số của
  stock. Tự viết allocator xác định sẽ cho ID nhất quán nội bộ và
  khớp canonical theo tên+owner, nhưng **không bao giờ khớp số với
  stock từng lượt**.

## Hệ quả cho kế hoạch tự viết compiler

- Mục tiêu “thay thế stock byte-exact” (kể cả Publish dùng output tự
  sinh): **không khả thi** trên nền allocator này, bất kể frontend/
  semantic tốt tới đâu. Mọi consumer ngoài process đã ghim ID số
  (symbol mirror, snapshot cũ) đều không tương thích.
- Mục tiêu còn lại khả thi: compiler tự viết với allocator xác định
  riêng, đối chiếu ở mức canonical (tên+owner) như replay harness
  hiện tại — tức ngang mức CC12.8 oracle đã chứng minh. Giá trị của
  nó là kiểm soát được các phase để tối ưu cold, không phải thay
  thế từng byte.
- Phase 3 (emitter shadow) vì vậy **không được khởi động** như một
  bước tiến tới thay thế stock; chỉ có ý nghĩa nếu mục tiêu đổi
  thành “cold nhanh hơn có kiểm soát, output canonical-equivalent,
  Publish vẫn qua stock”.

## Quyết định

Dừng goal tự-viết-backend dạng thay thế tại đây với bằng chứng trên.
Phần đã xây vẫn dùng được nguyên vẹn: parser khôi phục (291/291
equivalence), resolver 93% (PHASE1.md), CC12.8 index/delta/invalidate
với oracle coverage (CC128.md). Đường cold còn mở duy nhất là xin
source/build profiling từ chủ compiler (COLD.md).
