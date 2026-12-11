> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# Ke hoach v2 / migration (2026-12-11) - viet lai sach, khong port

Muc tieu: thay doi cach lam de ve sau khong can LLM moi lan Studio update.
Code hien tai dung duoc nhung mang lich su va chong cheo (mergeFromIso 710 dong,
anchor chuoi minified, module nhan ban nhieu chunk, hash theo size+mtime).
V2 giu nguyen NGU NGHIA (verdict strings, cache key inputs, dieu kien cac cong)
nhung viet lai cau truc de doc, test va va duoc bang ky thuat thong thuong.

## Nguyen tac

1. Khong big-bang: strangler fig. Moi giai doan co tieu chi qua cong va rollback riet.
2. Hop dong khong doi: ten verdict shadow-log, truong ms/reason/remap, nguong cong
   (contract/egen/reg/compiler-hash), kill-switch FCC_STUB_SERVE=0. Tooling hien co
   (grep shadow-log, measurement) van chay.
3. Moi loi huong ve cham chu khong sai: khong chac thi full compile / duong goc.
4. Khong port tung dong: viet lai tu dac ta hanh vi (measurement + ADDENDUM + tests).

## Wrapper v2 (Go, viet lai)

Kien truc module de xuat:

- discover: phan tich args/cwd, delegate rules dat thanh bang du lieu co test rieng.
  Cho editorGen on dinh (waitStable) la buoc dau tien truoc moi danh gia symbol.
- fingerprint: index luu tru ben vung theo duong dan (size+mtime+hash), hash song song
  nhieu worker cho lan dau; lan sau chi hash file thay doi. Ghi nhan hashMs vao shadow.
- gates: pipeline cac kiem tra doc lap tra ve (ten cong, pass/reason) theo thu tu co dinh;
  tong hop reason vao shadow-log. Them gate moi = them mot muc trong bang, khong sua switch lon.
- store: snapshot commit nguyen tu (thu muc tam + rename), blob content-addressed de
  khong trung lap noi dung giua cac snapshot, tu kiem tra manifest khi load.
- serve: HIT restore+remap (remap la ham thuan co property test), merge qua workspace tam
  dung chung cho moi duong (stub/full), copy-out co xac nhan hash truoc khi thay compiled/.
- runner: delegate/full compile co retry khi "new file stream error" (giu hanh vi hien tai),
  tach rieng de test bang fake compiler.
- observe: moi verdict kem phan ra thoi gian theo pha (hashMs, lockMs, gateMs, restoreMs,
  compileMs) - schema them truong, khong doi truong cu. Them verdict moi chi qua bang hang so.

Test strategy v2 (diem loai tru lon nhat cua ban hien tai):

- Fake compiler: mot exe gia lap (Go/Python) sinh output xac dinh theo kich ban:
  compiled + editorGen (co ca mint suffix dang ky giong editor JS) + stdout co canh bao.
  Cho phep test toan bo HIT/PASS/fallback bang cach doi kich ban, khong can compiler that.
- Fuzz: arg parsing, manifest JSON, symbol JSON (go fuzz kem seed).
- Property: remapIDInBytes moi chuoi bat ky; computeKey bat bien voi thu tu thu muc;
  fingerprint on dinh khi chi doi mtime (khong dung: doi mtime ma noi dung doi van phai bat duoc bang hash).
- Sandbox fixture sinh trong repo (khong phu thuoc Temp): lenh duy nhat chay full ma tran.

Lo trinh: dung v2 o che do shadow truoc (FCC_WRAPPER_V2=shadow): quyet dinh cua v2 chi ghi
shadow-log v2 canh cac quyet dinh v1, khong serve. Dat parity >= 100 spawn lien tiep moi
chuyen serve that. Rollback = tat co shadow, v1 van nguyen.

## Asar v2: bootstrap loader thay vi va minified tung cho

Thay doi lon nhat: thay vi va tung doan code minified bang cac spec chuoi, v2 co MOT spec
bootstrap toi thieu va on dinh (neo vao diem khoi dong rat it doi: createScheme o
background.js va hook khoi dong cua editorview), luc runtime no nap cac module JS ben ngoai
dat trong thu muc do repo quan ly (vd resources/LocalData/Utilities/_patchmods/).

- Loader boc toan bo try/catch: loi bat ky -> hanh vi goc cua Studio, khong treo khoi dong.
- Moi lua chon hanh vi (log-noise, warn-off, atlas-skip, audio-skip...) la file JS thuong
  trong repo, co test node thong thuong, sua doc duoc khong can RE anchor.
- Strangler theo thu tu rui ro thap -> cao: warn-off, log-noise, no-throttle, bus-else truoc;
  startup-cache va cac chot skip sau (can dung context main/renderer dung process);
  tier3/scene-cow de lai dang spec tinh neu hook runtime khong thay the duoc tu co hoc.
- Builder v2: tu phat hien MOI ban sao cua ham/modulen dich tren moi chunk (bai hoc dc()),
  bat buoc khai bao xu ly tung ban sao; che do dry-run in diff tung replacement;
  ghi file tam roi doi ten nguyen tu; sinh khung harness tu spec.

Rui ro chinh va giam thieu:

- Neo bootstrap gay khi update: dung >= 2 neo du phong + fail-safe (khong thay duoc thi
  chay stock nguyen ban). Day van la neo chuoi nhung chi 1-2 cho thay vi hang chuc cho.
- File ngoai bi AV/quyen: dat trong cay thu muc Studio da ghi duoc (LocalData), loader
  doc bang cung provider ma handler app:// dang dung; khong dung ghi vao app.asar.
- Thu tu/thoi diem nap module: loader chay som nhat co the trong moi process, moi module
  phai idempotent va tu goi chan neu khoi tao tre (moi chot skip deu co dieu kien rieng).

## Lo trinh 4 giai doan (moi giai doan co cong qua co dinh)

- Giai doan 0 - Dong bang v1: giu nguyen final12 + wrapper 1.0.9 dang chay; P0 cua
  code-audit (lenh kiem chung mot lan, edge test cong, harness cho spec thieu).
  Qua cong: verify_all mot lenh xanh tu repo sach.
- Giai doan 1 - Wrapper v2 shadow: parity verdict voi v1 tren >= 100 spawn that.
  Qua cong: 0 lech verdict khong giai thich duoc trong shadow doi chieu.
- Giai doan 2 - Bootstrap loader + chuyen spec rui ro thap: parity log/mtime nhu hien tai
  (audio import = 0, atlas khong dung lai, missing! giam). Qua cong: sandbox + live thu 1 dot.
- Giai doan 3 - Cat serve sang v2 (wrapper truoc, asar tung spec), giu v1 park de rollback.
  Qua cong: moi spec chuyen xong deu co harness dat trong repo.

Uoc luong (ngay cong, mot nguoi + LLM ho tro): G0 1-2, G1 5-8, G2 4-7, G3 3-5.
Rui ro lon nhat khong nam o code ma o su khac biet am tham cua compiler thật sau update -
vi vay cac cong parity o Giai doan 1 la bat buoc, khong duoc bo qua de day nhanh.

## Ket luan thu thuc

Code minified cua Studio gan nhu khong the bao tri bang tay neu khong co LLM ho tro -
dieu do dung. V2 khong loai bo kho khan do ma giam be mat tiep xuc: tu hang chuc neo
chuoi mong manh xuong con 1-2 neo bootstrap + cac module JS thuong doc duoc, test duoc.
Wrapper v2 viet lai theo dac ta hanh vi da co bang chung (measurement 1-41) nen khong
can mo lai tu zero, chi can dung khung test de khoa hanh vi truoc khi viet lai.
