> **Historical snapshot** — tài liệu tại thời điểm ghi, không còn được cập nhật. Đường dẫn trong nội dung có thể đã cũ; xem docs/README.md để tới tài liệu hiện hành.

# RegHash min (registration-identity fingerprint) - phan tich 2026-12-11

## Van de

Sua UI chi doi text/vi tri cung bat wrapper full compile (~25-40s) vi
regFingerprint cu bam TOAN BO noi dung file .ui/.prefab/.scene/.fab:
doi mot ky tu text la doi fingerprint -> cong regInput chan ca HIT lan merge.

## Bang chung (REA tinh + doi chieu snapshot)

1. Dinh dang .ui: cay thuc the JSON (_tag{type,resourceId}, _entityId,
   luaScripts[{fileId,filePath,fileType}], ecaProps, componentList,
   _entityName...) kem dong cuoi //"{FE:{...}}". Mot ky tu text/layout
   nam o gia tri (pos[], labelText...) khong phai o danh tinh.
2. EditorGenSymbol.json (dau ra dang ky) sinh tu GenSymbol{Components,
   Events, Graphs, Enums} trong EditorGenSymbolSetting.asset
   (common~E) + editorLibGenerator.GenerateSymbolFile() o editorview.
   Noi dung dang ky den tu component/event/resource registration,
   khong den tu layout/text cua UI.
3. Doi chieu tu snapshot wrapper (DigAPet): symbol tu baseline 16:39:29
   va symbol hien tai sau hai lan sua UI (16:40:23, 16:43:30) GIONG HET
   sau khi chuan hoa hau to phien (registration suffix). Dai 225505 bytes ca hai.
   => sua text/layout khong doi dang ky. Day la bang chung thuc nghiem
   truc tiep cho tinh an toan cua viec loai bo gia tri layout/text khoi fingerprint.

## Thiet ke regIdentityHash (wrapper 1.0.12)

- Chung: moi file dang ky duoc parse JSON (cat dong cuoi // neu co);
  thu thap token danh tinh: keys cua moi map (the loai cau truc),
  _tag.type, _tag.resourceId, cac truong fileId/fileType/type/
  discriminator/version/_entityName dang chuoi; sap xep token roi bam.
- Ngoai le an toan: parse that bai -> quay ve bam toan noi dung (hanh vi cu);
  them truong moi bat ky noi nao cung doi token keys: -> tu full compile.
- Chuyen tiep: tien to "reg2:" lam snapshot cu lech mot lan (full compile
  luu baseline moi), sau do text/layout edit giu nguyen fingerprint.

## Rui ro con lai (chap nhan co chu dich)

- Thuoc tinh so dang enum (ecaProps dang so) bi loai khoi projection:
  doi gia tri enum khong doi dang ky (member identity nam o contract .fcc,
  da duoc cac cong contract cua merge canh) - chap nhan chu dich.
- .fab/.scene chua khao sat dinh dang: JSON parse duoc thi dung projection,
  khong thi fallback noi dung goc. An toan nhung chua toi uu.
- Thu tu con trong cay doi khong lam doi fingerprint (token da sap xep):
  dung y dinh - thu tu khong phai danh tinh dang ky; output chua dung
  .ui (Unity nap .ui truc tiep tu dia luc chay).

## Kiem chung

- Unit TestRegIdentityFingerprint: text/layout doi -> giu nguyen; fileId doi ->
  doi; them file -> doi; footer -> khong doi; hong JSON -> theo noi dung.
- Live can doi chieu: sua text UI -> ky vong HIT (key khong doi vi .ui khong
  nam trong input hash cua compiler); doi luaScripts fileId -> full compile luu baseline.

## V3 (1.0.13) - fingerprint truc tiep tren noi dung dang ky

Thay the projection tu suy doan bang do truc tiep: RegHash = tap duong dan dang ky +
sha256 cua EditorGenSymbol.json sau khi chuan hoa hau to phien thanh hang so.
Day la dinh nghia chinh xac nhat cua 'dang ky co doi hay khong': symbol doi = dang ky doi.
Sua text/layout/cau truc ben trong file khong doi symbol (da chung minh bang doi chieu snapshot)
nen giu nguyen fingerprint -> HIT. Them/go file dang ky hoac symbol doi -> full compile.
Symbol thieu/khong doc duoc danh dau rieng (symbol:missing) -> khong khop snapshot -> full compile an toan.
Chuyen tiep tu reg2 chi ton mot lan full compile de luu baseline reg3.

