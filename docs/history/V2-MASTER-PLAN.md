> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# V2 Master Plan (2026-12-11) - tong hop tu cac luong nghien cuu song song

Tai lieu nay tong hop tu: docs/audits/v2-wrapper-design.md, docs/audits/v2-asar-loader.md,
docs/audits/compiler-incremental-research.md, docs/audits/v2-test-infra.md,
docs/audits/code-audit-2026-12-11.md, docs/audits/reghash-finer.md,
docs/ADDENDUM-2026-12-11.md va nhat ky do luong muc 1-49. Day la noi duy nhat de dat cau hoi
"he thong van hanh the nao, dang o dau, di tiep the nao, va vi sua lai thi bat dau tu dau".

## 0. Hien trang da kiem chung (live)

- Wrapper 1.0.17 + app.asar final12. Shadow-log: HIT 39 / PASS 4 / baseline 10 /
  full-nostore 10 / gate-blocked tang dan theo chuoi registration / full-stored 1 (mau 70 ban ghi
  luc nghien cuu incremental; sau do them cac dot 1.0.14-1.0.17). Cold chiem 97.8% thoi gian do duoc.
- Da het han cac lop lam thua: compile cold do cache key/registration (remap xuyen phien),
  import lai audio + sinh lai frame GIF + dung lai atlas khong doi (CheckCacheUpToDate + cac chot skip),
  cho cheo project (per-project lock + heartbeat), symbol race sau UI-save (cho on dinh + luu kem co).
- Con cold co chu dich: doi interface/contract, them/xoa file dang ky, chuyen doi thuat toan fingerprint.
- PVZ reggate moi spawn duoi reg3/canonical (1.0.13-1.0.16): editor va compiler cap ID so khac nhau
  cho cung noi dung ngu nghia; 1.0.17 chuyen sang khung suon theo ten - dang cho kiem chung live.

## 1. Mo hinh he thong (tri thuc nen de bao tri khong can LLM spelunk)

### 1a. Vong doi mot lan spawn
Editor (moi cua so) co the spawn nhieu lan cho mot hanh dong cua nguoi dung:
luu file (sinh lai editorGen roi compile), build game (compile + dong goi JS),
start clients (compile lan nua). Cac spawn lien tiep trong cung phien duoc editor
tuan tu hoa; spawn cua hai project chi bi chan boi khoa cache (nay da tach theo project).
Wrapper nhan moi spawn: hash dau vao -> khoa theo project -> danh gia symbol
(cho on dinh neu bad) -> cong HIT -> cong merge (stub-slicing iso compile) -> full compile.
Ket qua luon ghi shadow-log (verdict + ms + lockMs + ly do).

### 1b. Vong doi EditorGenSymbol.json (nguon goc cua moi race)
- Editor sinh .fcc headers + symbol truoc spawn (GenerateEditorLib), compiler co the
  viet lai symbol trong qua trinh compile, editor viet lai sau compile.
- Luc spawn co the gap symbol thieu/dang ghi do (rac UI-save/mo project).
- ID so do editor/compiler cap theo thu tu duyet rieng (map iteration khong xac dinh
  o compiler - da chung minh bang Ghidra o muc compiler); hau to dang ky do editor
  JS mint ngau nhien moi phien (Math.random).
- Ket luan van hanh: moi so sanh symbol phai chuan hoa hau to va bo qua ID so;
  moi danh gia symbol phai cho on dinh truoc; snapshot luu kem co SymbolBad de lan sau dung tiep.

### 1c. Cac lop cache va ranh gioi tin cay
1. Snapshot wrapper (key = cwd + args + libs + fcconfig + hash script): lop tin cay cao nhat,
   duoc cac cong bao ve (compiler hash, egen .fcc, RegHash, contract).
2. Cache editor trong project (Cache/: texture PVR theo hash, audio da chuyen doi, atlas):
   tin cay theo snapshot .info + CheckCacheUpToDate (da co loi tat mtime o 1.0.15+ qua ED).
3. Cache trong tien trinh (startup-cache RAM cho file cai dat batt bien; R map cua GIF importer):
   chi song trong phien, validate bang stat.
4. Khong bao gio cache: file project mutable qua cache-server HTTP/RAM (ADR-004, da bi bac bo).

## 2. Wrapper v2 (viet lai co cau truc, khong port)

Tu docs/audits/v2-wrapper-design.md. Diem cot loi:

- Phan ra theo module: discover / fingerprint / gates / store / serve / runner / observe,
  mapping ham-theo-ham tu code hien tai da liet ke trong tai lieu goc; xoa ham chet
  (regGateOK cu), gop cac diem ghi shadow-log ve mot helper.
- Gate pipeline dang du lieu: thu tu thuc thi ghi ro tung cong (input, dieu kien qua,
  verdict/reason, tac dung phu truoc khi fail) - doi chieu truc tiep bang file:line hien tai.
- Fingerprint tang tien: index ben vung (duong dan -> size+mtime+hash), bam song song;
  rui ro lon nhat la mtime-giu-nguyen-khi-noi-dung-doi (robocopy COPYALL) -> mac dinh tat,
  chi bat sau shadow dai han, co duong lui re la bam-song-song-khong-index.
- Iso compile song song cho tap graph roi nhau: chi tren nen stub-slicing, kiem chung bang
  keo hop canonical theo ten (khong bao gio so byte tho, vi compiler khong xac dinh o muc byte).
- Store v2: blob content-addressed khong trung lap, commit nguyen tu, GC/resolve co nho.
- Shadow parity: v2 quyet dinh song song chi de ghi log doi chieu voi v1 >=100 spawn,
  0 lech khong giai thich duoc moi cat serve. Uoc luong 12-20 ngay cong cho phan bat buoc.

## 3. Asar v2: bootstrap loader

Tu docs/audits/v2-asar-loader.md. Ket luan chinh:

- Rui ro thuc te hien nay khong nam o doan code duoc va ma o cac BAN SAO module an:
  dc() ton tai o GD va editorview voi ten bien khac (ban editorview chua duoc va o dc-guard),
  userLogWarning co ban sao o LP chua va, packageAtlas co hai module phan ky 14635/21370.
  Builder v2 bat buoc phat hien moi ban sao va khai bao xu ly tung ban.
- Loader: mot spec bootstrap toi thieu o mo dau background.js (main) + diem khoi dong
  renderer (editorview/gameview), boc try/catch toan bo -> loi thi chay stock nguyen ban.
  Module ngoai nam trong LocalData/Utilities/_patchmods/, co manifest + cong tat DISABLE.
- Chuyen doi theo strangler: warn-off, log-noise (muc console), startup-cache truoc;
  cache-uptodate-fix + HandleLogMsg tiep theo; giu dang tinh: tier3, scene COW/gzip,
  atlas-skip (exports kin), cac spec song song va no-throttle (khong co hook prototype thay the on dinh).
- Builder v2: phat hien trung lap theo module map, giai quyet chunkId qua ban do a.u
  (chiu duoc doi ten file theo hash), dry-run diff, ghi nguyen tu (tmp + replace sau verify -
  hien tai builder ghi truoc khi verify), danh sach spec dang dung ro rang de khong vo tinh
  kem cache-server-v2 da bi loai vao ban dung mac dinh.

## 4. Co hoi incremental con lai (tu compiler-incremental-research.md)

| Ma | Co hoi | Loi ich uoc tinh | Rui ro |
|---|---|---|---|
| M6 | Bo .meta khoi cache key (meta da bi loai khoi diff merge nhung van bam vao key) | Gan nhu 0, lam ngay o ban ke tiep | Rat thap |
| M1 | Serve khong dua vao symbol cho spawn dau sau UI-save (tach RegHash khoi symbol, kiem chung sau) | ~750s trong mau 70 ban ghi; lap lai moi UI-save | Trung binh (shadow truoc) |
| M2 | Interface mo rong them thanh vien (append) -> PASS thay vi full | ~35s -> 3-7s moi lan them method/event | Trung binh-cao (can REA ID allocation) |
| M3 | Contract scoped theo thanh vien (index tham chieu nguoi dung tu trong snapshot) | Thu hep pham vi full compile khi doi contract cuc bo | Trung binh |
| M4 | Iso compile song song theo phan tach graph roi nhau | PASS nhanh hon 2-4x | Trung binh (can oracle canonical) |

Luu y thoi diem: nhieu phan cua M1 da duoc 1.0.14-1.0.17 xu ly mot cach khac
(luu snapshot kem co + fingerprint khung suon) - khi lam v2 chi con phan thuc su chua co
la song song hoa va mo rong interface.

## 5. Ha tang kiem chung (tu v2-test-infra.md)

- Loi lon nhat hien tai: loi serve 0% coverage, harness JS chi in khong assert,
  sandbox script con tro Temp, verify_all vua duoc sua (da xanh toan bo tu repo).
- Thiet ke: fake compiler dang PE that (vi wrapper chi tim exe anh em) voi ma tran hanh vi
  (stream-error, symbol spoil/tre, manifest hong, drift), fixture mini-project trong repo,
  21 kich ban sandbox xac dinh, 8 muc tieu fuzz/property (gom ca lech charset da biet cua
  normalizeSymbolBytes), cong bao phu toi thieu trong lenh kiem chung mot lan (13 buoc).
- Thu tu: sua khoa calve + day harness vao verify (da xong phan khung), them assert vao harness,
  fake context A/B + HIT/remap/baseline, unit test cho loadManifest/computeKey/prune/remap cay.

## 6. Duong REA hoc tiep (dung cho cau hoi cu the, khong spelunk dai truc)

JS tinh da tra loi hau het phia editor (spawn, sinh symbol, dang ky, import).
Ghidra/REA tren binary compiler con gia tri o dung ba cau hoi:

1. Cap phat ID thanh vien cua compiler co xac dinh theo duong dan (path-addressed) khong?
   (quyet dinh M2 append-interface co an toan khong; bang chung Phase 1: ID nho on dinh 100%,
   3 loai logic do compiler sinh con kho)
2. Dinh dang danh tinh dang ky duoc nhung the nao trong blob da compile?
   (quyet dinh remap-append cho file moi co kha thi khong)
3. Thu tu duyet map o GenPreCompileAssembly anh huong gi den tinh tuong duong cua output?
   (quyet dinh oracle cho iso song song o M4)

Wasm EditorApp 49MB (IL2CPP, symbol da lot) da danh gia la loi suat thap - khong nen dau tu
them vao do cho cac cau hoi tren; cau hoi nao tra loi duoc bang JS tinh/file tren dia thi dung cach do.

## 7. Thu tu thuc hien de xuat

1. Giai doan 0 (1-2 ngay): khoa M6 (.meta-free key) vao ban wrapper ke tiep; them assert vao harness;
   fake compiler context A/B. Khong doi hanh vi live.
2. Giai doan 1 (5-8 ngay): wrapper v2 shadow parity tren nen v1 o cap.
3. Giai doan 2 (4-7 ngay): bootstrap loader + chuyen spec rui ro thap.
4. Giai doan 3 (3-5 ngay + thoi gian parity): cat serve v2, chuyen dan spec con lai,
   giu v1 va cac asar cu park san lam duong lui trong suot qua trinh.

 Moi giai doan qua cong bang so lieu shadow-log truoc/sau (verdict, ms, lockMs),
 khong qua cong bang cam giac. Neu mot giai doan khong dat parity, dung o do va giu v1 live -
 khong co ap luc phai xong v2 bang duoc.
