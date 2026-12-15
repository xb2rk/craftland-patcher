# Ung vien gop app.asar (sandbox, 2026-12-11)

- File: subagents2/scene-atlas-patch/app.combined.asar
- SHA256: 8e1d6f3a285429efdaf121e8e54ec3f57b5f59e65aee496fff3931118d5b6bc9
- Nen: app.asar stock dang cai (d3105967bad905d2...), dung lượng +4902 byte.
- Repacker kem self-test: ban dung-unchanged khop stock byte-for-byte (header đệm 0x00).

## Thanh phan (6 file thay doi tren nen stock)

1. background.js (patch hom nay): RAM cache TTL 60s + header immutable/ETag cho Cache-server;
   loai tru /ld/, /cache/, /temp/, /packages/ khoi ca hai co che, /atlas/ khoi immutable.
2. js/common~E.09b29c2c.js: tat warn per-resource (patch hom nay) + P1 Dt.split COW (scene) + P2a stash _gzPrebuild (scene).
3. js/common~.2f85043b.js: P2b uploadGSResource dung lai buffer da gzip tu stash, bo zip lan hai.
4. js/gameview.ca581945.js: tat warn per-resource.
5. js/6907.2ccb9400.js: doc mesh song song trong loadData (patch hom nay).
6. js/common~EGD.b50e4727.js: blob Tier-3 nguyen ban tu atlas-tier3/app.asar (da kiem chung bang .fp.json marker, khop file extracted).

## Loi bat duoc nho kiem chung (patch-sim cu khong bat duoc)

- P1 nguyen ban dung bien cuc bo i cho mang chunk trong khi can module i cho i.i.EntityDataChunk.decode;
  va bien cuc bo i cua GraphData trong Dt.split cung che module i. Ca hai deu lam decode nem loi va bo qua strip chunk.
- Ban gop da sua: bien GraphData doi ten __gd, mang chunk doi ten __chunkArr. Module i do do hien dung tot.
- Kiem chung: trich nguyen van St/Mt/At/Dt.split tu chunk da va, chay 5 case bien (mixed/noGraphData/noRemovals/noChunksNoLogic/allRemoved):
  clientEqual=true ca 5, full khong doi ca 5. File test: cow-test.mjs cung thu muc.
- node --check dat cho ca 6 chunk da va (Node v26.12.1). Parse lai asar: 625 leaves, 0 mismatch so voi nguon.

## Quy trinh thu live (chi khi duoc duyet rieng, editor dang dong)

1. Backup app.asar goc thanh app.asar.stock-d3105967 trong resources.
2. Thay bang app.combined.asar, mo project ban copy truoc neu co the.
3. Vong 1: mo editor + Run 1 lan - game vao duoc, khong loi import .fp.json, khong loi tier3/scene.
4. Vong 2: dong/mo lai editor - dem dong log cache trong FE logs (ky vong giam manh nho HTTP cache),
   dong warn Send UpdateResourceByData phai = 0 (missing-script cua Unity van con).
5. Vong 3 (Tier3): Run lai khong sua gi - mtime Cache/packages khong doi (script list-mtimes cua atlas-tier3).
6. Rollback: copy file backup de lai app.asar.

## Chua lam (ngoai pham vi ung vien nay)

- Loc log missing-script cua Unity tai tang relay (IO nho).
- Song song hoa cac vong await tuan tu khac trong editorview/common~GD (can trich tung vong + do rieng).
- Song song hoa ma hoa PVR theo nen tang (nam o image_merge/PVRTexToolCLI phia editor).
- Cach ly atlas cu a-3xa8 (hang muc B da duoc duyet mot phan o luot truoc nhung chua thuc thi).
