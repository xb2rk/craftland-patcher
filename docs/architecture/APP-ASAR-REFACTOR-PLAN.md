# APP-ASAR-REFACTOR-PLAN v2 - ke hoach refactor app.asar sau REA audit (2026-12-15, re-baseline theo HEAD e67df24)

Trang thai: living plan. Ban nay thay ban draft cung ngay (viet truoc cac commit 14:09-15:47); khi co commit moi cham vao boi canh nay, cap nhat muc Trang thai truoc khi dung plan de lam viec.

Tai lieu goc:

- Bang chung REA + so lieu do: [rea-app-asar audit](../history/audits/rea-app-asar-2026-12-15.md)
- Thiet ke loader goc: [v2-asar-loader](../history/audits/v2-asar-loader.md) muc 2, 5-8 (D1/D8, B1-B7, P0-P5 ban dau)
- Ho so cache-server de mo lai sau: [cache-server-revisit](../history/audits/cache-server-revisit-2026-12-15.md)
- Playbook cap nhat Studio (se cap nhat o ASAR-P7): [UPDATE-STUDIO.md](../UPDATE-STUDIO.md)
- Roadmap R1-R5 cua codebase-audit la track wrapper, khong phai track nay: [codebase-audit](../history/audits/codebase-audit-2026-12-15.md) muc 4-6. De tranh trung ten, cac dot duoi day dung tien to ASAR-Pn.

## 1. Trang thai tai HEAD e67df24 (da doi chieu code + commit)

Snapshot: live app.asar va out/asar/app.candidate.asar cung hash 5f760935... (rc.4 pin), build 15:47 ngay 2026-12-15. Working tree chi con thay doi format o specs/active.json va harness _lib.js (khong doi ngu nghia).

| Dot                                  | Trang thai              | Bang chung                                                                                                                                                                                                                                      |
| ------------------------------------ | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ASAR-P0 active-set + manifest day du | DONE                    | 91fbdfc tao specs/active.json (26 id gom loader); cache-server-v2 chuyen vao superseded/ (728f01f); releases/v2.0.12-rc.4.json features liet ke day du tap da chon                                                                              |
| ASAR-P5/B2 chunk-addressed paths     | DONE                    | 6e90a4f: spec path dang chunk:<id> (resolve tu webpack runtime map trong stock blobs, xung dot map la loi) hoac name:<prefix> cho entry chunks; literal path van duoc chap nhan                                                                 |
| ASAR-P5/B1 fingerprint dispositions  | CO-BAN DONE             | 0e92ad2: signatures.go tach module span bang brace-matching da mask literal; signatures.json co 11 signatures, 25 dispositions (patched/accepted-miss co ly do); strict-dupes bat trong production o bc5386c kem dupscan-allowlist (27 entries) |
| ASAR-P5/B7 anchor lint               | DONE (co allowlist)     | anchorlint.go fail khi find <40 runes khong co allowlist; anchor-allowlist.json hien co 37 entries grandfathered co ly do kem sha256 cua find                                                                                                   |
| ASAR-P7/B2 drill doi ten hash        | DONE mot phan           | TestBuildCandidateRenamedChunkHashes doi ten 5 leaves + chuoi hash runtime roi build lai thanh cong                                                                                                                                             |
| Loader anchors mo rong               | DONE (code)             | 2e2a467: R1 co o ca editorview, gameview, index (name:) + background.js; cac anchor short deu co allowlist B7                                                                                                                                   |
| ASAR-P1 live gate                    | CHUA DONG               | Checklist test live o codebase-audit muc 6 (3 cua so patchmod ready, DISABLE, Compile PVZ + shadow log, Run smoke) van la viec nguoi dung tren editor that; day la cong chan cho P2-P4                                                          |
| ASAR-P2/P3/P4 loader hoa             | CODE DONE, LIVE PENDING | startup-cache/cache-uptodate-fix/audio-skip da sang loader (P3/P4, commit working tree chua publish); warn-off + log-noise console parts GIU static co bang chung FE Report (P2 revised, xem muc P2); HandleLogMsg sang log-method-filters      |
| ASAR-P6 toi uu                       | CHUA LAM                | MergeModel cache, atlas sub-phase, ui-yield, logging overhead: chua co thuc thi moi                                                                                                                                                             |
| ASAR-P8 cache-server                 | DEFERRED                | ADR-004 van hieu luc; ho so revisit da viet, chi mo sau P1-P7                                                                                                                                                                                   |

So do nen giu lam baseline so sanh: active selected = 26 ids; signatures = 11; dispositions = 25 (11 accepted-miss); dupscan allowlist = 27 entries; anchor allowlist = 37 entries (day la con so phai giam dan khi P2-P4 xong, khong duoc tang); candidate leaves doi = 12/625 o ban RC.3 (can do lai o candidate hien tai khi bat dau dot tiep theo).

## 2. Nguyen tac (giu nguyen tu ban draft, da duoc dung mot phan trong cac commit tren)

1. Moi dot giu nguyen hanh vi production tru khi gate ghi ro su thay doi. Rollback la candidate/hash truoc dot do.
2. Nghi ngo thi stock: loader loi thi no-op, builder lo neo thi dung ngay.
3. Neo theo noi dung (chunk-id, module fingerprint/range, ten method, DI token dang chuoi), so module/export chi la hint de quet candidate.
4. Spec static chi o lai khi ham la noi bo module, export sealed, can async-hoa ca chuoi caller, hoac la hop dong field lien chunk - moi accepted-miss phai co ly do trong signatures.json/dupscan-allowlist, khong im lang.
5. Khong dua profiler/WASM routing vao production; khong dua cache-server tro lai khi chua co ADR thay ADR-004 (xem P8).
6. Track refactor (P1-P5, P7) va track toi uu (P6) tach rieng: P6 khong duoc lam van gate cua P1-P4.

## 3. Dot tiep theo (con lai)

### ASAR-P1 - Dong goi live cho loader anchors moi (chan cho P2-P4)

Nguon gate: codebase-audit muc 6. Viec can lam tren editor that voi ban rc.4 hien tai:

- [ ] Compile PVZ lan 1 + sua .fcg nho: ghi shadow-v2 (plannerRoute/plannerReason/serveMs) va FE log.
- [ ] Ca 3 cua so editor/gameview/index deu co dong '[patchmod] ... ready'; gameview khong con warn Send UpdateResourceByData.
- [ ] DISABLE test: tao _patchmods/DISABLE, khoi dong lai -> hanh vi stock; xoa file -> patchmod tro lai.
- [ ] Run game mot luot: gameplay/GIF/HUD khong doi.
      Gate: ca 4 muc tren co bang chung log. Rollback: DISABLE hoac tra ASAR stock d3105967. Neu rot: dung o day, khong bat dau P2-P4.

### ASAR-P2 - Chuyen console-level sang loader, xoa static trung lap (REVISED khi thuc thi)

Ket qua thuc thi 2026-12-15: phan warn-off va console.warn cua log-noise KHONG chuyen duoc sang loader. Bang chung: FE log Init bat console.* sau khi loader cai, capture wrapper lam passthrough va ghi file log bang electronLogModule.Report doc lap voi console output (module warn-off header, verified live 2026-12-12). Loc o tang console chi tat duoc ban sao DevTools, khong tat duoc dong trong FE log file - giam sat bang dem dong FE vo nghia neu bo static. Quyet dinh: giu nguyen static warn-off + log-noise console parts (gia tri cua chung la suppress tai call site truoc ca hai kenh). Patchmod warn-off van o lai nhu lop chan ban sao console, khong con la duong thay the. Phan HandleLogMsg chuyen o ASAR-P4 vi wrap method co tac dung dung tang voi ban va (chan truoc khi goi userLog*).

- [ ] warn-off: patchmod warn-off da ton tai va duoc publish sync. Sau parity (dem 'Send UpdateResourceByData' = 0 o ca editorview lan gameview trong FE log), bo warn-off khoi active.json (giam 2 replacement + xoa allowlist lien quan neu co).
- [ ] log-noise phan console: MapLoadingProgress (console.warn prefix), dong Unity stdout/stderr chua 'is missing!', console.userLogWarning qua setter-intercept (co the bat ca o chunk chua co static hien tai).
- [ ] Giu static: hai replacement HandleLogMsg (93161) cho toi P4; signature handlelogmsg-editor-26194 dang accepted-miss (spike S5 chua ket luan). Canh bao batch: loc o tang console co the lam rot ca batch chua mot dong xau - neu parity dem dong cho thay over-drop, chi loc warn/userLogWarning o loader va giu hai replacement EGD static.
      Gate: so dem log FE sau P2 khop baseline truoc P2 o ca 3 cua so; sprite/Run QA sach. Rollback: them lai spec static vao active.json.

### ASAR-P3 - startup-cache qua main protocol wrapper (CODE DONE, cho ASAR-P1 live parity)

Thuc thi 2026-12-15: patchmod main startup-cache (wrapProtocol, stat-keyed Response cache chi cho app:// install files, clone truoc khi cache, chi 200 va <8 MiB) + spec static loader-protocol-hook chi lam nhiem vu route dang ky handler qua wrapProtocol (identity khi loader vang/DISABLE). Spec startup-cache cu da chuyen vao superseded/. Test: asar-loader/tools/test_startup_cache.js. Con thieu: live parity (log load cache, sprite QA) o ASAR-P1.

- [ ] Viet patchmod main-context moi dung api.onProtocolWrap/wrapProtocol (snippet main da ho tro, identity fallback khi khong co loader): cache stat-keyed size+mtimeMs CHI cho file duoi install root (__dirname), khong bao gio cho LocalData project cache; clone Response truoc khi cache.
- [ ] Parity: log 'load cache' vs hit markers khop mau; cold/warm open timing; sprite QA (tripwire ADR-004: hong = dung ngay).
- [ ] Sau gate: bo 2 replacement startup-cache khoi active.json, cap nhat signatures.json neu co disposition startup-cache.
      Gate: parity + sprite sach. Rollback: static pair (khong dang ky protocol.handle lan hai cho scheme app).

### ASAR-P4 - Prototype wraps S3 (CheckCacheUpToDate, HandleLogMsg) va xoa audio-skip (CODE DONE, cho ASAR-P1 live proof)

Thuc thi 2026-12-15: patchmod cache-uptodate (quet prototype theo ten CheckCacheUpToDate, fast-path mtime giong heth static, fail-through khi thieu __infoMd5 de giu side-effect) va log-method-filters (wrap HandleLogMsg dung predicate cua static). cache-uptodate-fix + audio-skip da chuyen vao superseded/, signatures disposition da doi sang loader, anchor allowlist cua cache-uptodate-fix da go. Test: test_cache_uptodate.js, test_log_method_filters.js. Con thieu: runtime proof tren editor that (S2/S3) o ASAR-P1 - neu DI instance khong cham toi duoc, loader se no-op ve stock (reimport cham nhung dung), khi do can mo lai bang accepted-miss.

Bat dau bang probe pass-through co ghi log de chung minh caller cham toi method, truoc khi doi hanh vi:

- [ ] CheckCacheUpToDate (signature checkcache-57706, dang patched static): wrap prototype bang cach quet export co method nay (REA slice: 1 function node; export J la minified nen quet theo ten method), cai mtime fast-path bang fs thuan. Anchor allowlist cua spec nay da ghi ro 'until the P4 loader conversion' - khi xong thi xoa entry.
- [ ] HandleLogMsg (93161 switch + 26194 editor variant): wrap tuong tu; S5 can tra loi missing-script toasts o editorview co lo ra khong.
- [ ] Neu parity dat (audio/terrain khong reimport moi lan mo; toast missing vang): bo cache-uptodate-fix khoi active.json va xoa han audio-skip (caller-side duplicate da biet). Neu DI instance khong cham toi duoc bang prototype wrap: ghi accepted-miss kem bang chung log, giu static - khong ep bang factory-wrap.
      Gate: dem log reimport/toast truoc-sau. Rollback: static nhu cu. Luu y async-chunk: dung whenModule poll+timeout, neu instance da require truoc khi wrap thi khai bao no-op theo module.

### ASAR-P6 - Toi uu hieu nang (track rieng, do truoc/sau tung muc)

- [ ] MergeModel cache: so lieu da co (377 lan load/5 prefab, 29.3 s o merge.detail). Buoc thiet ke truoc: xac dinh entity-context nao khac nhau giua cac lan load cung prefab (neu chi khac transform goc thi template tai dung duoc; neu khac ca noi dung Unity thi cache o tang phien dich JS->Unity request). Thuc thi bang loader wrap theo ten method hoac spec thu nghiem, do lai bang merge.detail. Khong lam truoc khi co thiet ke nay.
- [ ] Atlas sub-phase: tach phase con (crunch tung platform, dogzip, package) trong trial-timing truoc khi toi uu duoi p90.
- [ ] ui-yield: chi promote sau live-trial kem ui-tab-profile; giu nguyen trial-only cho ui-zz-wasm/zz-runtime-hud.
- [ ] Logging overhead: do on/off (FCC_FOCUS_TRACE, FCC_PERF_TRACE) tren cung mot thay doi; neu dang ke thi tach timing/focus khoi production candidate.

### ASAR-P7 con lai - Dien tap logic-change va tai lieu

- [ ] Drill logic-change: sua mot literal trong mot module tren ban copy stock -> build phai fail dung o signature/disposition cua module do, khong lan sang spec khac (rename drill hien tai chi chung minh doi ten hash).
- [ ] Sinh lai SPEC-INVENTORY tu spec/active.json (hien van con dong 'pvr-parallel moved ... Removed from active builds' o muc superseded du muc rieng ben duoi da dung) va sua FEATURE-MAP (con ghi pvr-parallel DA LOAI + duong dan superseded khong ton tai).
- [ ] Don phan con sot: rename drill test van truyen exclude cache-server-v2 bang tay cho buildCandidateInternal - sau active.json thi viec nay nen thanh khong can thiet, kiem tra va don neu dung.
- [ ] Cap nhat docs/UPDATE-STUDIO.md buoc 1-2 theo co che chunk-addressed + fingerprint dispositions (thay quy trinh neo chuoi thu cong hang muc).

### ASAR-P8 - Cache-server revisit (DEFERRED sau P1-P7)

Xem ho so day du: [cache-server-revisit](../history/audits/cache-server-revisit-2026-12-15.md) (gia thuyet H1-H5, loi ETag chuoi hang o v1, giao thuc diag+ma tran sach, tieu chi viet ADR moi thay ADR-004). Khong lam truoc khi P1-P4 va P7 xong.

## 4. Thu tu va quan he voi cac track khac

- ASAR-P1 (live gate) chan ASAR-P2/P3/P4. ASAR-P7 (tai lieu + logic drill) lam duoc ngay sau P1, khong phu thuoc P2-P4.
- ASAR-P6 doc lap ve ky thuat nhung phai do lai tren candidate sau P2-P4 (baseline log thay doi khi warn/log-noise chuyen loader).
- Track R1-R5 cua codebase-audit (wrapper restructure) chay song song duoc vi khac be mat (Go wrapper vs ASAR/loader), nhung ca hai deu doi cong live o muc 6 cua codebase-audit - khong doi ca hai cung mot luc tren may live.
- Thu tu uu tien neu chi chon mot viec: ASAR-P1 (mo khoa moi thu) > ASAR-P2 (xoa trung lap lon nhat, it rui ro nhat) > ASAR-P4 (xoa duoc audio-skip + anchor ngan nhat) > ASAR-P3 (rui ro tripwire cao hon) > ASAR-P7 tai lieu > ASAR-P6 toi uu.

## 5. Giao thuc REA tai dung (rut gon tu audit muc Addendum + muc 7)

1. Budget: javascript.analysis_timeout_ms=1800000 (Ghidra startup cung 1800000 neu mo native). Nut that la heap worker va dung luong retained (~1.06 GB/phien), khong phai timeout.
2. Structure-only whole-archive truoc de lay module inventory/fingerprint/range. Khong bao gio semantic whole-chunk (het heap 4 GiB o ca precision thap lan cao).
3. Semantic chi tren lat module cat theo char-column range (cat theo byte lech vi UTF-8), precision mac dinh, discovery bang string seed roi trace_javascript_semantics bang semantic-node. Caller qua this./DI la ambiguous - ghi unknown, dung runtime probe de chung minh.
4. Sau moi nhom phan tich lon: export/reset_investigation kem save_path checkpoint roi moi lam tiep trong phien moi.
5. WASM cua REA can WABT trong REA_WABT_BIN_DIRECTORY (may hien chua co) - khi chua co dung symbols.json + profile tools noi bo.

## 6. Bang cong viec con lai

| Dot         | Viec chinh                                                               | Gate                                                             | Rollback                   |
| ----------- | ------------------------------------------------------------------------ | ---------------------------------------------------------------- | -------------------------- |
| ASAR-P1     | Live test 3 cua so + DISABLE + PVZ compile/Run                           | Log FE/shadow dat ca 4 muc                                       | DISABLE / stock ASAR       |
| ASAR-P2     | warn-off + log-noise console sang loader, xoa static                     | Dem log FE khop baseline                                         | Them lai spec static       |
| ASAR-P3     | startup-cache qua wrapProtocol                                           | Parity log + sprite sach                                         | Static pair                |
| ASAR-P4     | Wrap CheckCacheUpToDate/HandleLogMsg, xoa audio-skip neu parity          | Reimport/toast dem truoc-sau                                     | Giu static                 |
| ASAR-P6     | MergeModel cache (co thiet ke truoc), atlas sub-phase, ui-yield, logging | A/B trung vi + merge.detail/atlas so lieu                        | Tat tung muc bang env/spec |
| ASAR-P7 con | Logic-change drill, regen SPEC-INVENTORY/FEATURE-MAP, UPDATE-STUDIO      | Build fail dung module; tai lieu khop active.json                | Khong ap dung len live     |
| ASAR-P8     | Cache-server revisit theo ho so rieng                                    | Served-hash mismatch = 0 qua 3 vong edit-repack-reload + ADR moi | ADR-004 giu nguyen         |

## Thuc thi 2026-12-15 (verify + publish)

- Code: patchmod cache-uptodate + log-method-filters + startup-cache (+ _proto-scan helper), spec loader-protocol-hook; bo startup-cache/cache-uptodate-fix/audio-skip khoi active.json (files da chuyen vao specs/superseded/); log-noise bo 2 replacement HandleLogMsg, giu nguyen warn-off va cac replacement con lai theo quyet dinh REVISED muc ASAR-P2.
- Test: 3 harness loader moi xanh (test_cache_uptodate, test_log_method_filters, test_startup_cache), test_loader_proto 40/40, tsc typecheck xanh, go test specs/loader/cli xanh.
- Build: candidate app_asar_candidate sha256 ec33f4b2fc33b1be4f31f94afbf45521f5cd4418daf47db2902ada9c0ddeb0f3 (24 selected ids), loader candidate ed900427..., wrapper giu nguyen e68f09d7...; crafttool verify: RESULT ALL PASS.
- Publish (Studio da dong): live app.asar hash ec33f4b2... (backup app.asar.pre-5f760935), wrapper live e68f09d7..., _patchmods sync 9 files hash-verified (them _proto-scan/cache-uptodate/log-method-filters/startup-cache).
- Con thieu duy nhat la ASAR-P1 live gate tren editor that: mo Studio, kiem tra dong [patchmod] ready o ca 3 cua so, test DISABLE, compile PVZ + Run; neu prototype wrap khong cham toi duoc instance that, loader tu roi ve stock va must ghi accepted-miss tuong ung trong signatures.json.

## Sua loi audio vong lap __infoMd5 (2026-12-15, sau live lan dau)

Trieu chung: mo lai Studio lan 2 van import audio (27 .info viet lai luc 16:11-16:12 o PlantsVsZombiesFCC-ui-sync-qa, AudioMixerGroup Load Failed). Nguyen nhan da chung minh tren file that: .meta audio chi co {fileId, properties, version} - khong co __infoMd5; trong module ED 57706, __infoMd5 chi duoc gan ben trong CheckCacheUpToDate. Wrapper ban dau doi hoi __infoMd5 co san nen khong bao gio hit fast-path cho duong audio/terrain qua ED, roi xuong ham goc -> lech hash -> clean -> reimport vong lap. Ban tinh cu khong co rao nay (gan truoc khi fast-path) va audio-skip cu bo qua ham hoan toan.

Sua trong cache-uptodate.js: bo dieu kien __infoMd5 co san; khi fast-path hit va truong con thieu thi dien bang infoMd5 tu snapshot (gia tri importer da dat truoc dat duoc giu nguyen); them dlog tuy chon (opts.dlog=true trong manifest) ghi miss reason vao %TEMP%/fc-cache-uptodate.jsonl. Test C4/C5 da cap nhat theo ngu nghia moi. Da sync len _patchmods live (chi file module thay doi, ASAR khong doi). Can dong/mo lai Studio de nap module moi; kiem chung: fc-cache-uptodate.jsonl co installed:true, khong co miss moi cho cac fileId audio, va mtime cac .info khong doi o lan mo tiep theo.

## Quyet dinh bo sung 2026-12-15 (wmic, formatter, gop patcher+loader, profile moi)

### wmic: KHONG sua (de nguyen nhu stock)

Lenh wmic logicaldisk xuat phat tu Sentry SDK trong vendors~EGD (module 70122 Constants.WINDOWS_COMMAND, module 84763 Windows.run dung execSync roi parse key=value). Windows 11 moi da go bo wmic nen execSync nem loi mot lan luc khoi dong, Sentry bat va ghi log, editor chay binh thuong; mat duy nhat la disk context trong crash report cua Garena. Sua bang PowerShell tuc thi se cham hon (spawn powershell dong bo o renderer luc startup de lay telemetry) va parser cua Sentry doi format wmic dac thu (tach theo \r\r\n va dau =) nen ban PowerShell phai gia lap dung dinh dang do - cong lon, loi nhieu, gia tri cho nguoi dung o day bang khong. Bien the cosmetic re nhat (doi lenh thanh lenh exit 0 de tat log) cung khong dang vi phai giu mot neo tren bundle cua vendor mai sau. Khi nao Garena cap nhat Sentry SDK thi loi nay tu het.

### Formatter: khong bao gio format ca ASAR

Bundle stock la code may sinh ra dang minified mot dong; format/noi dep no se pha vo moi anchor cua specs, tang kich thuoc va thoi gian parse luc khoi dong, khong mang lai gia tri nao. Pham vi formatter dung la code do repo so huu: Go (gofmt), JS/JSON cua repo (prettier qua npm run format, da ignore out/, releases/, history/ trong .prettierignore), loader modules duoc typecheck bang tsc --checkJs. Extracted leaves trong out/ la san pham sinh ra, khong dua vao.

### Gop patcher + loader thanh mot: da mot pipeline, khong the mot co che

Build hien tai da la mot pipeline: crafttool build dung staging chung (loader spec + active specs) ra mot candidate combined de publish. Chuyen het sang loader-only la khong the vi cac patch chua nam o method duoc export deu nam trong than ham noi bo module (tier3 async-hoa ca chuoi caller, scene COW/gzip dung bien va field noi bo, atlas-skip dung local cua module, cac vong mesh noi bo) - REA slice da xac minh cac ham nay chi thay duoc dinh nghia va call-site noi bo, caller qua this/DI la dong. Phan con trung lap co chu dich: warn-off ton tai o ca hai tang (static suppress tai call site de FE log file cung sach; patchmod chi chan ban sao console) va loader-only candidate duoc giu lam baseline bisect/rollback. Vi vay huong dung la mot pipeline build + hai lop co che, khong phai mot co che duy nhat.

### Profile moi nhat (fc-trial-build toi 16:18, gom cac phien sau publish)

- compile/exportFCG van la phan lon cua build lon (trung vi build gan day ~42 s khi phan lon la full compile trong cac phien test) - day la thoi gian compiler that + wrapper, khong phai ASAR JS; cach giam la tang HIT/merge ben wrapper, khong phai toi uu them o ASAR.
- resourceExport trung vi ~5.4 s, ben trong la visit duyet prefab: cac tong gan day sceneMs ~21.3 s, rootMs ~19.5 s, mergeMs ~17.9 s tren 24 luot visit co merge; requests/waitMs bang 0 cho thay batching cua trial-prefab khong co viec trong duong nay, cac luot MergeModel van tuan tu qua Unity nhu cu. Day la ung vien P6 lon nhat con lai (can thiet ke cache template theo prefab nhu da ghi o ASAR-P6, chua lam).
- Scene thuan túy khong phai diem nghen: scene.tree trung vi 42 ms (p90 ~0.7 s), exportMainScene trung vi ~0.5 s; COW/gzip stash da xu ly phan clone/giai nen lap.
- Atlas: trung vi ~0.2 s nhung duoi p90 ~4.7 s va max ~24.7 s khi phai rebuild that; can tach sub-phase truoc khi toi uu tiep.
- Dung hinh renderer: focus gap >2 s co 61 mau, lon nhat 18.8 s trong toan bo log - cac vong dong bo trong visit/atlas/resourceExport chan main thread. ui-yield hien tai (trial, chua promote) chi nhung truoc Unity preview; mo rong chunking/yield cho cac vong nay la huong P6 dang gia nhat cho trai nghiem mo project/build.

## Phan tich Atlas/Prefab/Scene tu profile (2026-12-15, fc-trial-build 8508 dong)

Cau truc mot build lon (moi build deu tuan tu, khong overlap): exportMainScene (scene.tree ~42 ms trung vi, max 1.8 s) -> resourceExport (visit -> meshCombine ~43 ms -> mergeModel ~34 ms -> atlas -> strategy). Scene thuan tuy khong phai diem nghen.

- Prefab/visit: visit.types cho tong theo loai tai nguyen trong tung visit. Hai visit lon nhat bi chi pham boi MOT loai tai nguyen khac nhau: texture 47.7 s/719 cai o build 131 s, sound 30.0 s/38 cai o build 32 s (va 27.8 s o build khac). Day la cong import/convert lan dau theo tung loai (cache lanh theo loai), khong phai rò ri nguyen nhan co dinh. Prefab.stats (24 visit gan day co merge): sceneMs 21.3 s, rootMs 19.5 s, mergeMs 17.9 s; requests/waitMs bang 0 nen trial-prefab batching khong co viec trong duong nay - MergeModel van load tuan tu vao Unity (merge.detail: loadMs phan lon la unityLoadMs).
- Atlas: trung vi 203 ms, nhung cac build co repack that thi 4.4-24.7 s, nam ngay sau visit va truoc strategy, tuan tu hoa toan bo. packageAtlas gom 4 buoc: so hash snapshot (BC/zZ), crunch PVR 3 nen tang (da song song bang pvr-parallel o ca hai ban copy), dong goi dogzip (We/ve), ghi .pck (SaveOrDelete, tier3 chi o ban EGD). Chua co so lieu tach buoc -> da them trial spec trial-atlas-sub (chi o specs/trials, khong vao production) do 4 sub-phase atlas.hash/pvr/pack/save cho ca EGD 14635 lan 1370 21370 vao cung mot fc-trial-build.jsonl qua __fcTrialTime.
- Cach dung trial-atlas-sub de so time: build trial candidate bang crafttool verify (candidate nam o out/verify/run-_/app.verify-trial.asar), doi vao app.asar khi Studio dong, mo project QA, lam mot thay doi texture that de ep repack atlas, dong Studio, roi mang fc-trial-build.jsonl (cac dong atlas._ gan nhat) ve de so voi tong atlas cu. Neu pvr hoac pack chiem lon thi toi uu nam o do (song song hoa theo atlas thay vi theo platform, hoac thu nho dogzip); neu save chiem lon thi xem lai tier3 fingerprint o ban 1370.
- Dung hinh renderer: focus gap >2 s co 61 mau, lon nhat 18.8 s. Cac vong dong bo o visit/atlas la nguyen nhan truc tiep; ui-yield (trial) chi nhung truoc Unity preview chua du. Mo rong chunking cho visit/atlas la huong P6 dang lam truoc cach toi uu vi pham.

## Ket qua do atlas sub-phase (cold run 2026-12-15 tren candidate trial e0c8d88b...)

Mot build lanh 49.5 s: compile 35.6 s (compiler that), resourceExport 11.3 s, trong do atlas 8.94 s. Tach 4 atlas repack: atlas.hash ~1 ms/atlas, atlas.pvr tong 7.69 s (trung vi 3.46 s/atlas, chiem 86% thoi gian atlas), atlas.pack (dogzip We) ~5 ms/atlas, atlas.save tong 0.36 s. Phan con lai ~0.87 s la overhead ngoai 4 buoc (dang ky PackageList, SHA1, ghi snapshot Cd). Ban 1370 (atlas2.*) khong duoc dung trong build nay. Ket luan: toi uu atlas tiep theo neu lam se nam o PVR crunch (song song hoa theo atlas thay vi theo platform, co gioi han tong so tien trinh PVRTexTool song song) voi tran loi ich ~5 s tren build mau nay (~10%), khong nam o dogzip hay ghi file. Scene/resourceExport ngoai atlas chi ~2.3 s o build nay.

Sau khi do: da khoi phuc app.asar production ec33f4b2... tu backup app.asar.pre-atlas-trial-ec33f4b2; trial candidate chi dung de do, spec trial-atlas-sub van o specs/trials (khong vao production).

## Ket qua do trial P6 vong 1 (2026-12-15)

- Atlas song song theo atlas (trial-atlas-parallel, pool 3): DA CHAY. Bang chung overlap thoi gian that trong log: o build cold trial, atlas span 6.41 s trong khi tong atlas.pvr 10.82 s (hai luot crunch 5.5 s va 5.2 s chay dong thoi); build tiep theo atlas span 5.0 s. So voi thuong tuan tu truoc do (atlas 8.9 s, pvr tong 7.7 s) thi wall-clock giam du tong cong viec PVR co lon hon. Warm build khong repack thi atlas ~0.1 s nhu cu. Du dieu kien promote sau khi merge-cache ro rang o vong do sau.
- Merge cache vong 1 (wrap MergeModel tren instance): THAT BAI co ghi nhan - MergeModel la read-only property (decorator dinh nghia), viec gan de len instance nem loi 'Cannot assign to read only property' va wrapper chet truoc khi hoat dong (fc-merge-cache.jsonl: wrapped roi install-threw). Vong 2 (wrap tren instance qua __fcMergeCall o call-site startMergeModel, spec doi ten trial-zmerge-cache de dung sau trial-resource trong thu tu ap dung): wrapper cai duoc (wrapped) nhung moi luot deu miss voi 'keyfail:e.startsWith is not a function' - GetFullPath nhan object entity thay vi chuoi duong dan. Da sua cach dung duong dan (CurrentProjectFolder + __gfile.path) va dang cho build trial tiep theo de do lai; nhan dang loi boi dlog la dung co che, khong phai doan mo.
- Production da khoi phuc nguyen trang sau moi vong do (93e3300b...); cac trial spec chi nam o specs/trials cho den khi promote.

## Ket luan P6 vong 1 (2026-12-15)

- Atlas song song theo atlas: PROMOTED. Spec atlas-parallel (pool 3, ca hai ban EGD 14635 va 1370 21370) da vao specs/goc + active.json; candidate production moi b3e56307... da publish khi Studio dong. Bang chung do: atlas span 8.94 s -> 6.41 s o build mau du tong cong viec PVR lon hon (10.82 s cong viec, cac sub-phase atlas.pvr chong thoi gian that).
- MergeModel cache: REJECTED (khong promote). Vong 1 chet vi MergeModel la read-only property tren prototype. Vong 2 (cache o call-site startMergeModel, key theo sha256 file prefab, TTL 120 s, chi khi blacks rong) chay duoc co che (store 1, hit 13 trong phien do) nhung gay 24 loi 'export MergeModel failed?' (12/build, truoc do la 0): entityId trong ket qua merge gan voi instance Unity cua lan goi dau, tai su dung cho instance khac khien pacMergedModel khong tim thay entity de export. Cache theo template nhu vay la sai ngu nghia; chi con huong an toan la toi uu o tang loadScene ben trong MergeModel (tranh switch scene lap lai) - can REA/runtime proof them ve Unity phia truoc khi lam, khong lam tiep trong dot nay. Spec trial-zmerge-cache da xoa khoi cay, bai hoc nay nam o day va trong audit.
- Ghi chu verify: go test ./internal/loader dang FAIL o TestGenerateSyntheticStockBuilds do synthetic.go cua luong viec song song chua xong (khong lien quan thay doi nay); cac goi lien quan (specs, cli, loader node harnesses, build strict gates) deu xanh va candidate da duoc build qua chinh cac gate do truoc khi publish.

## Ket luan MergeModel vong cuoi (2026-12-15)

- Cache ket qua MergeModel theo hash prefab (trial-zmerge-cache call-site): co hit that (store 1, hit 13 o phien do) nhung gay 24 loi 'export MergeModel failed?' vi entityId trong ket qua gan voi instance Unity cua lan goi dau; pacMergedModel khong tim thay entity tren cac instance dung lai cache. REJECTED, spec da xoa.
- Bo qua loadScene khi cung fileId (trial-zmerge-loadskip): co tac dung dung nhu co che (cac luot lap sau load ~0-1 ms thay vi hang tram ms, switched giam tu 7 xuong 1) nhung cung gay 24 loi 'export MergeModel failed?' (cluster 17:xx) vi Unity scene da load mang entity cua instance truoc, payload cua instance moi khong khop. REJECTED, spec da xoa.
- Ket luan chung: chi phi load+merge per-instance cua MergeModel la chi phi dung nghia ( Unity can scene cua chinh instance do), khong cache/tai su dung o tang JS duoc ma khong doi hop dong voi Unity. Huong con lai neu co: batching/grouping tu phia Unity (RequestMergeModel nhieu root trong mot lan load) - viec cua engine, ngoai pham vi patcher. REA slice cua module 26194 (exports rong, MergeModel/loadScene cung module entry) khop voi ket luan nay: moi can thiep deu phai o call-site trong bundle va deu phai chung minh khong pha identity cua instance - hai thi nghiem tren deu rot o bai kiem chung do.
- Atlas song song theo atlas giu nguyen da promote (production b3e56307...); trial-atlas-sub giu lai o specs/trials lam cong cu do cho cac vong sau.

## Ket luan dao sau MergeModel va PVR (2026-12-15, REA + doc code + 3 vong live)

MergeModel (module entry 26194, REA xac nhan exports rong + range 898498-1455072):

- Chuoi thuc thi moi instance: loadScene (UnLoadScene -> LoadGFile(template, force) -> RegisterLoadedEntities -> OpenSceneFromSceneLikeData: serialize toan bo children ra JSON roi RequestLoadScene cho Unity dung lai scene) -> printWarningECA(instance) -> RequestMergeModel(payload theo id cua instance) -> parse objects/blacks (blacks anh xa qua map instance). unityLoadMs chiem ~90% loadMs; requestMs nho.
- REA semantic tren cac lat module deu dung o dynamic this.* dispatch (call-flow unknown) va phia Unity la wasm (V2U_MsgController_RequestMergeModel) - REA khong co WABT tren may nay nen khong dich duoc phia Unity; nhung hai thi nghiem live da chot van de identity: (1) cache ket qua theo hash prefab -> 24 loi export MergeModel failed vi entityId gan instance dau; (2) tai su dung scene da load (bo qua loadScene khi cung fileId) -> them 24 loi vi Unity scene chua entity cua instance truoc. Ket luan: khong co cach cache/tai su dung an toan o tang JS; chi phi per-instance la chi phi dung nghia cua kien truc hien tai. Huong con lai nam o Unity (batch nhieu root trong mot lan load, hoac giu template scene sach sau merge) - ngoai pham vi patcher.

PVR/atlas:

- Tran loi ich hien tai: cong viec PVR cua mot atlas la 3 tien trinh crunch song song theo platform; pool 3 atlas cho phep 9 tien trinh cung luc. O build mau (4 atlas, 2 crunch lon ~5.5 s va 5.2 s) thoi gian atlas duoc quyet dinh boi mot crunch lon nhat, khong phai pool size - tang pool len 4 chi loi them khi co nhieu atlas that su phai crunch (first import), va tang rui ro over-subscription tren may it nhan. Giu pool 3 nhu da promote.
- Chong atlas len visit (bat dau PVR som trong luc visit dang chay) co tran loi ich bang dung chieu dai visit (~2 s o build mau) nhung doi hoi tai cau truc luong resourceExport - khong dang de lam tiep neu khong co profile nhieu-atlas nao cho thay khac.
- Giam cong viec crunch bang cach ha chat luong encoder la quyet dinh san pham (chat luong hinh anh/kich thuoc), khong phai viec cua patcher.

## Thi nghiem env compiler headless (2026-12-15, cold run)

Do truc tiep fccompile_external.real.exe tren ban copy cua PlantsVsZombiesFCC-ui-sync-qa (161 MB, 4247 file, lenh -i Assets -o out): mac dinh 29.6 s; GOGC=off 58.0 s; GOGC=400 36.4 s; GOMAXPROCS=4 38.7 s (moi bien the deu cham hon mac dinh du da duoc loi page cache am tu cac lan truoc). Ket luan: khong chinh env Go cho tien trinh compiler con; GC mac dinh dang lam tot cong viec du peak working set ~1.5 GB.

Shadow log hom nay (194 spawns): HIT 108, full 69 (serveMs trung vi 38.5 s), merge PASS chi 8. Ly do full chu yeu la no-snapshot-for-key (key doi theo edit - HIT khong the ap dung theo dinh nghia) va cac cong merge symbol-bad-current/reggate/graph-only. ServeMs cua full gan bang thoi gian compiler thuan (perf log 27-30 s + cho doi/store 1-3 s) nen overhead cua wrapper khong phai muc tieu dang ke; don bay lon nhat cho cold run la ty le merge/HIT thanh cong (track planner rc4 cua luong song song), khong phai toc do compiler.

## Dao sau cold compile bang REA (2026-12-15)

> **Đính chính theo [CC12](cc12/README.md).** Ba nhận xét ban đầu dưới đây được giữ để đối chiếu lịch sử, không dùng làm tiêu chí thiết kế. Đã xác nhận cache token và tree cùng nhiều lượt Walk. Chưa có bằng chứng mỗi pass parse lại hoặc 30 giây là giới hạn vật lý. Tổng thời gian GC có phần chạy đồng thời, không được đọc thành STW nếu cộng cả ba thành phần clock. [Bảng đo mới](cc12/MEASUREMENTS.md) dùng PVZFCC gốc thay cho bộ ui-sync-qa ở đây. Tăng HIT giúp giảm tần suất full, chưa chứng minh tăng tốc cold thật.

- REA/Ghidra tren fccompile_external.real.exe (sha a5d003dd...) xac nhan lai cau truc da biet tu audit determinism: main chay tuan tu Preprocessing -> PreCompiler -> Compiler, moi pha parse lai tu dich (ANTLR4 Go runtime; FCPrecompiler co 518 ham Visit*), _TopologicalSort @0x83ac40, GenCustomUID o ca ba lop. String literals trich bang inspect_go_binary khong co flag an nao ve song song/cache/incremental (chi co GOMAXPROCS cua runtime); audit truoc da quet exhaustive khong thay app goi runtime.newproc - compiler thuc chat tuan tu, song song chi co o GC/runtime va do wrapper tao ra.
- Do thuc te bang GODEBUG=gctrace tren bench copy PlantsVsZombiesFCC-ui-sync-qa: wall 35.8 s (lan nay kem trace overhead), GC 99 chu ky, tong pause 1.83 s (~5%), pause lon nhat 77 ms. GC khong phai nut that - dieu nay cung khop voi viec GOGC=off cham gap doi (ap luc bo nho). Phan con lai la CPU parse/codegen that cua ANTLR + cac pha tuan tu.
- Ket luan: san cold compile ~30 s cho project co nay la san cua kien truc compiler hien tai (parse nhieu lan + tuan tu). Wrapper khong co don bay nao toc do compiler that ngoai viec tranh phai goi no (HIT/merge) - do la ly do cac don bay co cau truoc day deu tap trung o ty le tranh full compile. Muon nhanh hon nua phai sua o engine: parse mot lan dung chung, song song hoa parse theo file, hoac cache ket qua parse theo hash file - ngoai pham vi patcher.
