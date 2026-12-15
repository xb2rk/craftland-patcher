# ADR-005 — Vá app.asar theo patch-spec thay vì builder nguyên khối

- Trạng thái: Accepted (toolchain chính thức: `asar-patches/specs/` + `asar-patches/tools/build_asar.py`; builder cũ giữ làm tham chiếu)
- Ngày: 2026-12-11
- Liên quan: [asar-patches/README.md](../../asar-patches/README.md), [UPDATE-STUDIO](../UPDATE-STUDIO.md), [spec-builder.md](../../asar-patches/reports/spec-builder.md)

## Bối cảnh

Builder gốc (`build_combined_asar.py`) đóng gói toàn bộ các patch trong một script nguyên khối: muốn cài thử một biến thể (bỏ Tier-3, chỉ một patch) phải viết builder riêng, và muốn buộc tội một patch phải dựng lại cả chuỗi build. Vụ sprite hỏng buộc phải khoanh vùng trên 9 biến thể asar — nhu cầu đó đòi hỏi patch tách thành từng đơn vị độc lập, bật/tắt được theo danh sách.

## Quyết định

1. Mỗi patch là một file spec JSON riêng trong `asar-patches/specs/` (`id`, `title`, `risk`, `files[]` gồm `replacements` theo neo chuỗi hoặc `replace_file` kèm sha256 pin).
2. Một builder duy nhất (`tools/build_asar.py`) áp dụng các spec theo thứ tự tên file, **cumulative** trên cùng một file (ví dụ `common~E` bị warn-off, scene-cow-p1, scene-gzip-stash-p2 cùng chạm).
3. Biến thể bằng cờ: `--exclude <id>` (lặp lại được) để bỏ một spec, `--only <id>` để chỉ áp một spec — phục vụ khoanh vùng bằng biến thể như ở ADR-004.
4. Mọi neo `find` phải xuất hiện đúng `count` lần (mặc định 1); lệch là dừng, báo `[spec-id] path: expected ..., got ...`. `replace_file` đối chiếu sha256 pin — lệch là dừng.
5. Giữ nguyên các đảm bảo của builder cũ: self-test repack-unchanged phải khớp stock byte-for-byte, integrity SHA256 block 4 MiB chỉ ghi cho leaf bị thay thế, parse lại output đối chiếu từng leaf (0 mismatch mới báo `PATCH BUILD OK`).
6. Builder cũ giữ nguyên, không sửa, làm mốc đối chiếu hash byte-for-byte.

## Hệ quả

- Khoanh vùng sự cố asar thành bài tập bảng-cờ thay vì bài tập viết-lại-builder; ma trận 9 biến thể của ADR-004 thực hiện được bằng `--only`/`--exclude`.
- Khi Studio đổi bản, lỗi neo được khoanh đúng spec cần port (`--only` từng spec trên base mới); spec không liên quan không bị chặn theo.
- Đánh đổi: hai assert phụ của builder cũ (marker `.fp.json` của tier3, anchor `GetPackageInfo()` đứng trước P2b) không có trong format spec — được thay bằng sha256 pin và `count == 1`, nhưng khi port sang base mới phải tự kiểm tra lại hai điểm này (ghi rõ ở [UPDATE-STUDIO mục 2](../UPDATE-STUDIO.md)).
- Nguồn sự thật là `specs/` + `tools/`; thư mục đầu ra (`out-spec/`) là artifact tái tạo được, không phải nguồn.

## Bằng chứng

Đối chiếu hash trên stock `d3105967...` (spec-builder mục 5, nghiệm thu 2026-12-11):

| File                                                     | SHA256                                                             | Đối chiếu     |
| -------------------------------------------------------- | ------------------------------------------------------------------ | ------------- |
| cũ `out/app.combined.asar`                               | `8E1D6F3A285429EFDAF121E8E54EC3F57B5F59E65AEE496FFF3931118D5B6BC9` | Gốc           |
| mới `out-spec/app.combined.asar`                         | `8E1D6F3A285429EFDAF121E8E54EC3F57B5F59E65AEE496FFF3931118D5B6BC9` | **Khớp đúng** |
| cũ `out/app.no-tier3.asar`                               | `D494D69B654BBA22D9E4B3F08DB6A436F45C9C4399560CD975DDD065D7E0E41D` | Gốc           |
| mới `out-spec/app.no-tier3.asar` (`--exclude tier3-egd`) | `D494D69B654BBA22D9E4B3F08DB6A436F45C9C4399560CD975DDD065D7E0E41D` | **Khớp đúng** |

Kiểm tra phụ đã chạy: self-test cả hai build `unchanged repack == stock: True`; verify sau build 625 leaves, 0 mismatches; `node --check` (Node v26.12.1) OK cho cả 6 file của bản đủ và cả 5 file của biến thể no-tier3. Nguồn `tier3/common~EGD.b50e4727.js` đã ghim sha256 `AA83FB20A135A75CA08DC68F...` trong `specs/tier3-egd.spec.json` (lưu ý ở mục 5: dãy trong đặc tả cũ là placeholder sai ở các ký tự sau tiền tố — chỉ dùng hash lấy bằng `Get-FileHash`).
