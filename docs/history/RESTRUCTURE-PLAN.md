> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Restructure plan (sau khi V2 dat chuan) - 2026-12-11

Muc tieu: sau khi parity soak + live trial loader dat, dong bang V1 lam tag
cuoi (v1.0.21 + final13), dua V2 len mac dinh va tai cau truc repo mot lan.

## Dieu kien truoc khi tai cau truc

1. Soak parity: >=100 spawn doi chieu v2-serve vs v1 (shadow-v2 + shadow-log
   cung mot thoi diem), khong co lech verdict chua giai thich duoc.
2. Live trial loader + dedupe dat (GIF/HUD on, spawn giam dung ky vong).
3. Mot vong PVZ + DigAPet sach (HUD khong loi, GIF hien thi dung).

## Layout dich (de xuat)

    / (nhanh main sau tai cau truc)
      wrapper/            <- wrapper (Go module fcwrap2, binary mac dinh)
      fake-compiler/      <- fake-compiler
      asar-loader/        <- asar-loader (bootstrap + modules + sync tools)
      asar-patches/       <- giu nguyen (specs/tools/out-spec2) trong giai doan dau
      docs/ scripts/ releases/ fixtures/
      archive/
        v1-wrapper/       <- fccompile-wrapper dong bang tai tag v1.0.21
        v1-asar-specs/    <- ban sao specs thoi v1 (truoc loader) de doi chieu
      README.md           <- viet lai theo layout moi

## Thu tu thuc hien (chi khi cac dieu kien tren dat)

1. Dong bang: tag v1.0.21 giu nguyen (da co tren GitHub); them tag
   v2.0.0 dang ky v2 tai diem dat chuan (binary + asar ung vien tuong ung).
2. Di chuyen thu muc bang git mv (giu lich su): wrapper -> wrapper/,
   fake-compiler -> fake-compiler/, asar-loader -> asar-loader/,
   fccompile-wrapper -> archive/v1-wrapper/. (step2 DONE 2026-12-11: fccompile-wrapper moved to archive/v1-wrapper; build/publish/verify scripts repointed)
3. Cap nhat duong dan trong scripts/(verify_all, build_all), docs
   (FEATURE-MAP, ADDENDUM, playbooks) va README goc theo layout moi;
   chinh lai cac duong dan tuyet doi con sot trong script sandbox.
4. Kiem chung lai tu repo sach: verify_all xanh, rebuild asar khop SHA,
   go test ca hai module, smoke spawn v2 serve.
5. Push len GitHub, xac nhan nhanh main la layout moi; giu nhanh/nhan cu
   lam duong lui (khong xoa tag v1.*).

## Khong lam

- Khong xoa lich su git, khong viet lai tag v1 da phat hanh.
- Khong tron layout moi vao giua chung parity soak dang chay.
