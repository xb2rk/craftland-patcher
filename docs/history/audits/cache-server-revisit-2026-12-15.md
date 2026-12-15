# Cache-server revisit - ho so debug de mo lai sau refactor (2026-12-15)

Trang thai: DEFERRED. ADR-004 van con hieu luc (cam RAM cache cho cache-server). Tai lieu nay khong mo lai quyet dinh; no ghi lai day du boi canh de sau khi refactor plan P0-P7 xong (xem docs/architecture/APP-ASAR-REFACTOR-PLAN.md muc P8) con nguoi/agent sau quay lai dieu tra co che hong assets bang thuc nghiem sach hon, thay vi doan.

Nguon chiu trach nhiem cu: docs/decisions/ADR-004-reject-cache-server.md (quyet dinh + ma tran), docs/history/measurements/PHASE1-2-MEASUREMENT.md muc 20-21 (khoanh vung), muc 32-33 (diagnostic cycle), docs/history/audits/atlas-cache-step1.md (co che gia thuyet Step 1), docs/UPDATE-STUDIO.md muc 3, asar-patches/specs/superseded/cache-*.spec.json, asar-patches/specs/cache-server-v2.spec.json (o goc, deny-listed), harness asar-patches/tests/harnesses/harness_cachesever_diag.js.

## 1. Cau hoi con mo

Cache-server RAM/HTTP lam hong sprite/texture khi mo editor (stock sach). Ma tran muc 20-21 da loai Tier-3 va khoanh duoc nhom cache la thu pham, nhung chua chung minh co che per-variant: variant nao hong vi RAM TTL, variant nao vi Chromium HTTP disk cache, variant nao vi torn read khi file dang bi ghi de. Cac thi nghiem cu dung chung mot Chromium profile qua cac lan swap ASAR va dung truoc khi atlas-skip fix loi rebuild-every-open (muc 34-39), nen profile ban va vong lap ghi de la confounder lon.

## 2. Handler goc trong stock (da doc truc tiep 2026-12-15)

Vi tri: background.js, class Xr (manager $r.cs CacheServerMap theo project path, GetOrCreateServer), handler bat dau khoang ky tu 2429138 (stock d3105967):

- Mot HTTP server rieng cho tung project (cacheServerMap theo duong dan project), URL qua ipc.app.getCacheServerUrl / ProjectInfo.cachePort.
- Routing: mac dinh root la <Project>/Cache; prefix /ld/, /cache/, /temp/ map ve project root. URL duoc decodeURIComponent, ha xuong lower-case de so sanh prefix.
- Moi request: provider ReadFile doc toan bo file (fs.promises.readFile, khong cache o provider), tra 200 full-body kem Content-Type theo duoi va Content-Length = Buffer.byteLength(ket qua doc). Khong ETag, khong Range xu ly, khong Cache-Control, khong conditional GET o phia server.
- Loi doc tra 404 kem chuoi 'read file failed'. Server loi EADDRINUSE se close+listen lai sau timeout.

Diem can nhac: URL la ten logic co dinh (vi du Cache/Atlas/<id>/merged_image.png, <Platform>/merged_image.pvr, cac .pck) va bi packageAtlas ghi de cung duong dan khi repack. Chi mot lop du lieu co ten theo hash noi dung: cac texture PVR dang Cache/<hash>/webgl-noresize/*.pvr (724 request luc mo project trong diag session muc 33).

## 3. Cac bien the da thu va loi tim thay khi doc lai code

| Bien the | File | Co che | Loi tim thay khi doc lai (2026-12-15) |
|---|---|---|---|
| cache-server (v1 gop) | superseded/cache-server.spec.json | RAM TTL 60s key theo duong dan + header immutable 1 nam | Loi exclusion cua RAM khong co /atlas/ (chi immutable loai /atlas/): file atlas mutable nhat lai duoc cache RAM. Hong dung muc tieu nghi van chinh. |
| cache-ram (ram-only) | superseded/cache-ram.spec.json | RAM TTL 60s, chi exclude /ld/ /cache/ /temp/ /packages/ | Van cache /atlas/. TTL 60s du dai de nhiem ca mot phien mo editor. |
| cache-headers (headers-only) | superseded/cache-headers.spec.json | Chi them Cache-Control immutable + ETag, khong RAM | BUG THAT: ETag la chuoi hang '+e.length+' (literal trong single-quote), khong phai do dai file. Moi phan thi nghiem ETag cua v1 la vo nghia; immutable van co tac dung that. |
| cache-server-v2 (stat-validated) | specs/cache-server-v2.spec.json (deny-listed o goc) | Key = path+size+mtimeMs, khong TTL, ETag = size-mtimeMs, tra 304 khi If-None-Match khop | Khong co exclusion nao (ca /temp/ /packages/ deu cache), khong TTL: rewrite giu nguyen size+mtime la stale vinh vien trong phien. Stat lay truoc ReadFile nen ton tai cua so torn-read giua stat va read. |
| server-tuning | superseded/server-tuning.spec.json | keepAliveTimeout/headersTimeout | Khong nam trong ma tran hong; khong co bang chung lien quan. De ngoai pham vi revisit tru khi co ly do moi. |
| cache-diagnostic | superseded/cache-diagnostic.spec.json | Chi log [CACHEDIAG], khong doi ngu nghia phuc vu | Da chay live mot lan (muc 33): khong thay torn read khi khong co edit cycle; xem muc 5. |

Luu y key cua v1 la duong dan day du c (path vat ly sau routing), khong phai URL tho - hai URL khac nhau cung tro ve mot file thi dung chung entry, dieu nay dung y dinh nhung lam thay doi hanh vi neu routing doi prefix.

## 4. Gia thuyet co che (xep hang theo muc do khop bang chung cu)

### H1 - RAM cache phuc vu anh atlas cu trong khi atlas.json moi da load (khop nhat voi trieu chung 'meo/lech', khong phai trang)

packageAtlas ghi de merged_image.png/PVR cung URL khi repack; cache theo URL/path van giu bytes cu hon TTL. JS load rects moi tu atlas.json tren dia, Unity lay mau tren pixel cu -> sprite bi lech/crop/meo. Du doan kiem chung: bypass /atlas/ khoi RAM thi variant RAM het hong du cac duong khac van cache. Falsifier: bypass atlas ma van hong cung kieu.

### H2 - Chromium HTTP disk cache nhiem boi immutable (giai thich headers-only sach tren profile sach)

immutable + max-age 1 nam khien Chromium giu entry theo URL qua cac lan mo lai editor va ca qua cac lan swap ASAR thi nghiem. headers-only chi sach khi profile sach la dau hieu dien hinh cua nhiem disk cache tu bien the truoc. Du doan: moi variant dung Chromium profile rieng (user-data-dir moi) thi headers co the sach hon hien ra; dung lai profile cu se tai hien hong ngay ca tren stock neu entry cu con hieu luc (can co phuong an xoa HTTP cache de kiem chung).

### H3 - Torn/partial read trong luc ghi de, bi RAM pin lai bytes hong

Import/export ghi de file ngay trong luc load (bai hoc ADR-004). ReadFile bat giua luc file dang bi truncate/ghi co the tra bytes thieu; stock se doc lai o request sau va tu khoi phuc, con RAM cache se pin bytes hong trong TTL. v2 stat truoc read khong chong duoc race nay (stat hop le, read bat giua ghi). Du doan: diag ghi served-hash khac disk-hash tai thoi diem phuc vu chi xuat hien trong chu ky co edit (sua sprite -> repack -> reload), khong xuat hien o vong chay khong sua nhu lan diag muc 33.

### H4 - v2 key va cham khi rewrite giu nguyen size+mtime

Mot sua sprite giu nguyen kich thuoc atlas (vd sua noi dung mot o) co the tao file cung size va mtime rat gan/trung o do phan giai he thong, key khong doi -> stale vinh vien (v2 khong TTL). Du doan: sua sprite cung size la truong hop tai hien on dinh nhat cho v2; doi size thi het hong.

### H5 - Tuong tac voi scene COW/gzip hoac Tier-3 (uu tien thap)

Ma tran muc 21 da loai: access-only (RAM+header) hong khi dung mot minh, ram-only hong khi dung mot minh, Tier-3-only sach. Tuong tac la ca du phong, chi mo lai neu H1-H4 deu bi falsify.

## 5. Bang chung da co (khong lap lai)

- Ma tran variant muc 20-21: stock OK; Tier3-only OK; combined HONG; no-tier3 HONG; access-only HONG; headers-only (profile sach) OK; ram-only TTL HONG; v2 stat-validated HONG; final3 khong-cache OK.
- Diag live muc 33 (chi o ban khong-cache final6): 1 atlas PVR luc mo + 4 WebGL.pck luc Run, stat truoc=sau, khong Range/conditional, khong torn read; nhung atlas active van bi viet lai luc mo va luc Run du khong sua gi (loi da duoc fix sau do boi atlas-skip o muc 34-39). Moi truong diag khi do khac hien tai: lop ghi de lien tuc da bi atlas-skip chan phan lon.
- Step 1 (atlas-cache-step1.md): URL khong content-addressed; glue Emscripten dung XHR dong bo co Range cho package files (chap nhan 200-299/304); Unity khong co ETag/If-None-Match rieng - hanh vi conditional do Chromium quyet dinh.
- Harness co san: harness_cachesever_diag.js 265 dong (diag line, Range bi bo qua, torn-read s1!=s2, stat-throw van 200, non-atlas khong log).

## 6. Giao thuc mo lai (chi chay sau khi P0-P7 cua refactor plan xong)

Tien dieu kien bat buoc:
- [ ] ADR-004 van hieu luc cho den khi co ADR moi thay the (quy uoc repo: ADR moi, khong sua ADR cu). Moi spec cache trong specs/superseded/ va cache-server-v2 o goc van bi deny-list; chi build bien the thi nghiem sandbox voi --allow-rejected co ghi nhan, khong bao gio len production.
- [ ] Chi dung ban sao project (co marker do-not-publish nhu cac probe UI), khong Publish tu ban sao, khong thi nghiem tren project chinh.
- [ ] Moi variant dung Chromium profile rieng sach (user-data-dir moi hoac xoa HTTP cache co ghi nhan) - day la dieu kien de loai H2 nhu confounder.

Trinh tu:
1. **Instrument truoc, cache sau.** Mo rong cache-diagnostic thanh diag2: log moi request (url, stat truoc, hash mau bytes phuc vu, stat sau, request headers range/if-none-match), gan co mismatch khi hash phuc vu khac hash file tren dia tai thoi diem serve. Chay chu ky: mo scene -> sua sprite (doi noi dung, giu nguyen size o mot vong; doi size o vong khac) -> repack -> reload scene, lap 3 lan, tren ban khong-cache de do torn-read nen (H3) mot minh.
2. **Ma tran sach:** stock / RAM-kem-bypass-atlas / RAM-TTL-ngan 2s / stat-truoc+sau gate (chi cache khi stat khong doi qua read, sai thi doc lai) / headers dung ETag theo content-hash. Moi o: profile sach rieng, cung mot chu ky edit nhu buoc 1.
3. **Metric chap nhan:** served-hash mismatch = 0 trong ca 3 vong; FE log 'Failed to read cache' = 0; FORGE/registration suffix MATCH; sprite QA bang mat + dem rect lech. Hon loi bang 'nhin co ve binh thuong' mot phien khong du.
4. Neu mot bien the dat: viet ADR moi de xuat thay ADR-004 kem bang chung buoc 1-3, danh gia lai rui ro. Neu tat ca deu hong hoac mismatch > 0: dong ho so nay bang ket luan co che, ADR-004 giu nguyen.

Candidate thiet ke an toan neu mo lai thanh cong (chi de tham chieu, khong duoc suy dien truoc bang chung): chi cache duong co ten theo hash noi dung (Cache/<hash>/...), bypass het vung mutable (atlas/, packages/, temp/, ld/); hoac generation-stamped key tang tai thoi diem packageAtlas hoan tat repack; hoac stat-before+after equality gate kem retry doc.

## 7. Loi khong lap lai

- Khong thi nghiem nhieu bien cung luc tren cung profile (bai hoc muc 20-21).
- Khong tin ETag v1: no la chuoi hang, bat ky ket luan nao dua tren no deu phai lam lai.
- Khong ket luan 'stat-validated da an toan' chi tu code: v2 da hong trong thuc nghiem du co stat; can mismatch metric o buoc 1.
- Khong dung lai spec superseded nguyen ban lam production du neu co ve chay duoc mot lan.
