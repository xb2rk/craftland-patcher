> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Code audit 2026-12-11 - toan bo repo (wrapper Go + builder/spec Python)

Phuong phap: do truc tiep tren repo (so dong/ham, go test -cover, gofmt, py_compile,
thong ke spec/replacement, doi chieu harness). Ket luan theo uu tien P0/P1/P2 kem uoc luong.

## 1. So lieu nen

| Hang muc | So lieu |
|---|---|
| Go tong | ~4.900 dong (main 1113, serve 1413, merge 859, stubgen 731, stubshadow 471, wire 355, schemas 149, config 83, verdict 56) |
| Ham dai nhat | mergeFromIso 710 dong, transformGraph 347, collectPairs 306, makeStubGen 301, run 239, tryMergeServe 218 |
| Test Go | 20 ham test / 6 file; coverage 12.5% statements; merge_test 1 test, serve_test 1, stubgen_test 1 |
| go vet / gofmt | sach |
| Builder Python | build_asar.py 218 dong, validate_specs.py 133 dong; py_compile OK |
| Spec dang dung | 14 spec / 44 replacement (khong tinh cache-server-v2 bi loai tru) |
| Harness JS trong repo | 10 file (startup, cache-diag, atlas M/O/B, dc x2, frame, audio, uptocheck) - tat ca chay dat tu repo |
| TODO/FIXME | 0 |

Diem manh san co: hang so tap trung config.go/verdict.go; builder khang dinh neo dung so lan;
build tai lap byte-for-byte (final12 da doi chieu); kill-switch FCC_STUB_SERVE=0; rollback park san;
shadow-log la bang chung van hanh lien tuc (ms/verdict/reason/remap).

## 2. P0 - An toan truoc khi dung cham hanh vi (uu tien cao nhat, khong doi hanh vi)

1. Mot lenh kiem chung duy nhat: mo rong scripts/verify_all.py de chay go test (-cover),
   validate_specs, rebuild-check doi chieu SHA da ghim, tat ca harness node, node --check moi
   chunk da cham. Hien tai cac buoc roi rac o nhieu tai lieu.
2. Edge-case test cho cac cong (gate) cua wrapper - day la lop baove loi dat nhat:
   - Arg parsing: bang delegate (flag la, thieu gia tri, -agent/-session/-elog, arg tu do).
   - registrationRemapPair: suffix rong/thieu file/symbol hong/unicode; remapIDInBytes da co test.
   - egenFingerprint + symbolBad: JSON hong, thieu Graphs, ID trung, file chi co .meta.
   - regFingerprint: xu ly .meta, file bi xoa/them, doi noi dung cung ten.
   - loadMeta hong (JSON rac) -> khong snapshot; snapshot pruning giu dung 3/project.
   - computeKey: xac dinh (thuc tu arg), keo chua dau phan cach \\0.
   Luu y: lock timeout la hang 240s va hash-retry hardcode Sleep - can seam (bien thay vi hang)
   moi test duoc nhanh; day la refactor nho nhung nen lam cung P0.
3. Harness cho cac spec chua co: mesh-parallel, mesh2collider-parallel, no-throttle, warn-off,
   bus-else-parallel, pvr-parallel, log-noise (predicate HandleLogMsg/flush/userLogWarning).
   scene-cow + gzip da co gen_cow_test.py trong repo - dua vao lenh kiem chung o muc 1.
   tier3-egd (12 replacement, rui ro cao) can it nhat mot harness trich doan + acceptance da co.

## 3. P1 - Refactor wrapper (test-first, giu nguyen hop dong shadow-log)

4. Tach mergeFromIso (710 dong) theo pha: chuan bi (snapshot paths) -> doi chieu (collectPairs)
   -> bien doi (transformGraph) -> sao chep/ket qua. Verdict detail la hop dong bench ngoai
   (verdict.go da canh bao) - chi doi cau truc noi bo, khong doi ten verdict/field.
5. Tach khoi HIT trong run() (239 dong) thanh ham rieng serveHit(...) tra ve (handled, exitCode),
   gom ca remap + ghi shadow. Giu nguyen thu tu cac cong.
6. Bien runStartTime thanh tham so truyen ro rang hoac giu nguyen nhung ghi ro quy uoc
   "chi run() ghi, logShadow doc" kem test. Khong doi hanh vi.
7. Tap trung cac diem ghi shadow-log (hien ~9 cho) ve helper voi verdict hang so - tranh sot truong ms.

## 4. P2 - Cong cu va polish

8. build_asar.py: ghi file tam roi doi ten nguyen tu (atomic), them mode --check-only (kiem neo
   tren stock moi ma khong ghi). validate_specs: tu choi khoa la, bat buoc tile/risk/files.
9. Sandbox scripts trong repo (stability_check.py, remap_test.py) con tro duong dan Temp tuyet
   doi: chuyen sang bien moi truong FCC_SANDBOX_BASE, ghi vao tests README (da ghi chu nhung chua sua code).
10. SPEC-INVENTORY.md hien cat preview 110 ky tu - dung muc dich (full text nam o JSON goc),
    nhung nen them cot "harness nao bao phu" de doi chieu nhanh khi bao tri.

## 5. Khong nen lam

- Khong chuyen builder sang Go: chi chay luc build, khong co loi ich runtime; cong suc tuong duong
  nen de vao test P0.
- Khong refactor lon truoc khi P0 xanh: coverage 12.5% nen moi refactor lon deu chua co luoi do.
- Khong them cache RAM cho file project o bat ky dang nao (ADR-004) - ke ca nhan danh "toi uu them".

## 6. Lo trinh de xuat

1. P0 (1-2 ngay cong): lenh kiem chung mot lenh, seam cho timeout, edge test cho gate, harness cho 7 spec con thieu.
2. P1 (2-4 ngay cong): tach mergeFromIso + serveHit sau khi P0 xanh, go test + sandbox truoc/sau phai trung khop verdict.
3. P2 (nua ngay): atomic write + --check-only + bien moi truong cho sandbox.

Sau moi tang: rebuild-check phai ra dung SHA da ghim (asar) / sandbox verdict khong doi (wrapper),
roi moi duoc thay live theo tung dot nhu quy trinh cu.
