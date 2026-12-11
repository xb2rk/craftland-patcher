> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# V2 drift audit (2026-12-11) - lech, loi, thieu, can refactor gi

Do truc tiep tren cay hien tai: wrapper (coverage 36.7%, ~6.900 dong nguon chua ke test),
fake-compiler (monolith 1.199 dong), asar-loader (prototype + dedupe da gan DI).
Ket luan theo muc do nghiêm trong; cac muc da duoc ghi nhan trong bao cao tung luong thi dan ve do.

## 1. Drift co chu dich (khac v1 nhung da co quyet dinh + tai lieu)

| # | Diem lech | Vi sao chap nhan duoc | Dieu kien buoc tiep theo |
|---|---|---|---|
| D1 | Fingerprint v2: stable ID-map + ERes skeleton + generation token. V1.0.21: canonical ca symbol kem ID | REA khuyen nghi tach hai phan vi ERes ID la ngau nhien moi lan sinh | Preserved-copy restore chua co -> token lech la chan HIT (nhu canonical) cho PVZ |
| D2 | Shadow mode chi tien doan ho HIT/full; PASS la equiv theo thiet ke | Du doan PASS bat buoc iso compile co tac dung phu | Parity so sanh phai chuan hoa PASS = equiv |
| D3 | Delegate-direct chi ghi log o shadow mode (v1 ghi moi mode) | Skeleton scope | Bo sung khi vao serve mode |
| D4 | V2 recheck symbol sau compile ke ca khi dau vao tot (v1 chi recheck khi bad dau vao) | Chat hon, dung voi tinh huong HUD | Giu nguyen |
| D5 | RegHash khac khong tuong thich nguoc (reg3 stable): snapshot v1/v2 lech nhau mot lan | Hau quả cua D1, tu dong full compile tai lap baseline | Thong bao truoc khi cutover |

## 2. Bug / rui ro con ton tai

- B1 (fake-compiler): blob khong doi duoi drift - chi la han che cua stub (compiler that
  nhung ID vao blob). Cac test bang fake co the danh gia qua muc do kiem chung skeleton-safe.
- B2 (loader): gan ket DI chi moi chung minh bang tinh; capture-chunk timing va
  process.resourcesPath van la spike mo (S1/S2). Chua thu live lan nao.
- B3 (builder v2 heuristic): phat hien trung lap o muc literal, co diem mu nhu da ghi
  (D6 userLogWarning o LP, D9 zipContentData editorview, D4 HandleLogMsg bien the 26194)
  - khong phai chung minh bao phu day du; can disposition thu cong tung muc truoc khi dua vao cong mac dinh.
- B4 (merge port): giu nguyen map-iteration o pha manifest cua v1 (verdict chi tiet khong xac dinh
  ve thu tu) - parity phai so sanh qua canonical, khong so byte tho.
- B5 (cachesever diag spec da loai): lan stat thu hai nem loi bi nuot mat truoc khi ghi log
  - chi anh huong ban chan doan da supersede, chap nhan.

## 3. Thieu (chua lam, co chu dich theo giai doan)

- M-A: Preserved-copy restore luc HIT (phan con thieu lon nhat cua REA guard).
- M-B: Soak parity tren spawn that (can cua so editor cua nguoi dung; dung v1 lam executor
  cho v2 shadow de khong lam cham nguoi dung).
- M-C: Thu live loader + dedupe (can dong editor thay asar ung vien + dong bo _patchmods).
- M-D: Builder v2 chua thay the builder cu trong verify_all (van dung ban cu + doi chieu hash).
- M-E: Fix ban sao dc() o editorview (D1) trong ung vien asar ke tiep (final14).

## 4. Refactor/tach code nen lam (sau parity, khong truoc)

- R1: merge.go 1.492 dong -> tach pre-gates / iso / manifest-rewrite (thiet ke §1.1 da phan).
- R2: stubserve.go 1.205 dong -> tach canon / stage / serve.
- R3: fingerprint.go 532 dong -> tach symbolparts (stable/token) khoi key/egen/reg.
- R4: So hang so con rai rac (nguong on dinh o gates, backoff o runner, sleep o store)
  -> gom ve config.go nhu cac hang da co.
- R5: fake-compiler main.go 1.199 dong -> tach theo mode khi so kich ban lon them (hien chua can).

## 5. Van de ERes khop tuyet doi - giai quyet tot nhat la gi

Vi sao ton tai: ERes/EResKey ID do editor random moi lan sinh (Math.random, khong gian am
de tranh dung ID IntValue cua nguoi dung tu 100000 tro len) - editorGen la ban nhap theo lan
compile, khong phai dinh danh ben vung. Compiler chi doc UIDSeed lam bo dem cho type moi.

Ba lua chon:
1. Canonical kem ID (v1.0.21 dang chay): an toan, PVZ full compile moi lan sua UI. Wrong lem o day la cham.
2. Skeleton bo ID (1.0.17): NHANH NHUNG SAI (HUD hong vi blob va symbol khac the he ID) - da cam.
3. REA guard + preserved-copy restore (v2 muc tieu): fingerprint tach hai phan; khi token lech
   nhung stable+duong dan khop, wrapper khoi phuc ban symbol da luu vao editorGen luc HIT
   nen editor/game nhin thay dung mot the he voi blob. Day la cach duy nhat vua nhanh vua dung
   ve nguyen tac. Dieu kien: chi khoi phuc tu snapshot luu tu lan compile co symbol tot
   (khong phai ban bad nhu 1.0.14 da lam sai), va phai thu live voi HUD truoc khi tin.

Khuyen nghi: giu lua chon 1 o v1 live; lam lua chon 3 trong v2 sau parity, thu live co cong
kiem chung HUD rieng truoc khi cat serve.
