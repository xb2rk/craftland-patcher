# Feature map - vi sao ton tai, va o dau, test nao bao ve

Bang nay la diem truy vet duy nhat cho moi tinh nang/patch: ly do ton tai (su co hoac so lieu) ->
noi thuc hien cu the -> bai kiem chung bao ve no -> tai lieu chi tiet. Khi bao tri, bat dau tu dong
tuong ung o day roi moi mo cac tai lieu con lai.

> **Lưu ý thế hệ:** các hàng v1 (wrapper cũ) trỏ tới code/test của bản đóng băng
> tại git tag `v1.0.22` (tên file giữ nguyên như trong bảng; nguồn v1 không còn trong HEAD). Hàng bắt đầu
> bằng `V2:` là đường chính hiện tại — code trong `wrapper/`, `asar-loader/`,
> test trong `wrapper/*_test.go` và `verify_all.py`. Khi một hàng v1 đã có hàng
> V2 tương ứng, hàng V2 là nơi bảo trì; hàng v1 chỉ để đối chiếu lịch sử.

| Tinh nang | Vi sao (bang chung) | Thuc hien o | Kiem chung | Tai lieu |
|---|---|---|---|---|
| Preset-space merge (prev-space) | Bien dich tang tien khong heuristic: chi compile lai graph doi + phu thuoc. Khong hoa hop cong nghiep nghia khac la full. | wrapper/merge.go, serve.go | sandbox stability + remap_test | measurement muc 1-18, ADR-001/002 |
| Stub-slicing serve mac dinh | Sua logic nho PASS trong vai giay thay vi full 25-40s. | stubshadow.go, stubgen.go | sandbox stability (PASS case) | muc 13-14, ADR-002 |
| Bo nguong closure dong/cung | Heuristic nguong gay ket qua khong on dinh theo do lon thay doi. | serve.go (da xoa khoi duong chinh) | nocap sandbox (K0-K2) | muc 18 |
| Cross-session HIT + pruning snapshot | Mo lai editor khong phai full compile; cache khong phinh to vo han. | main.go HIT path, storeSnapshot | stability_check S1 | muc 22 |
| Registration gate + remap suffix | Suffix dang ky do editor mint ngau nhien moi phien (Math.random); khong remap thi mat dang ky prefab/UI. | main.go registrationRemapPair, remapIDInDir | remap_test A/B/C, TestRegistrationRemapPair | muc 19, 29; audits/regid-permutation.md |
| Egen fingerprint chi .fcc | Symbol do editor ghi khac dang compiler ghi nen fingerprint cu khong bao gio khop. | main.go egenFingerprint | sandbox stability | muc 28 |
| Compiler-hash gate | Chan snapshot tao boi compiler khac phien ban sau update. | main.go compilerHashGateOK | TestCompilerHashGate | ARCHITECTURE 3f |
| Shadow-log observability (ms/reason/remap/lockMs) | Moi verdict deu co bang chung so lieu de truy nguyen nhan cham/full. | main.go logShadow, verdict.go | doc qua cac muc do luong | muc 27, 31, 40 |
| Hash retry luc mo editor | Editor dang ghi file luc spawn dau nen hashing hut -> full compile im lang. | main.go run() retry loop | shadow verdict hash-incomplete (khi that bai han) | muc 40 |
| Symbol wait + recheck sau compile | Editor ghi EditorGenSymbol.json quanh thoi diem spawn (race UI-save). | main.go waitGoodSymbol, symbolBad | TestSymbolBad, TestWaitGoodSymbol | muc 41-42, 50-51 |
| RegHash v3: path set + symbol chuan hoa | Registration chi doi khi tap file dang ky hoac noi dung symbol doi; text/layout giu nguyen. | main.go regFingerprint, normalizeSymbolBytes | TestRegFingerprintV3 | muc 44-45, history/audits/reghash-finer.md |
| Canonical co ID (1.0.21) | Editor va compiler cap ID so khac nhau cho cung noi dung; skeleton bo ID lam HUD hong. | main.go symbolCanonicalHash | TestRegFingerprintCanonical | muc 48-49, history/audits/regid-permutation.md |
| Per-project lock + heartbeat | Global lock bi orphan lam treo project khac hang phut; cung project van can tuan tu hoa. | main.go acquireCacheLock | TestAcquireCacheLockStaleAndHeartbeat (v2), live incident | muc 47 |
| Delegate-direct logging | Nhat im lang con sot cuoi cung khi gap tham so la. | main.go delegate check | shadow delegate-direct (live) | muc 52 |
| Spec: tier3-egd | Atlas khong doi thi khong dong goi lai .pck (luu cong PVR/PNG). | specs/tier3-egd.spec.json (12 repl, EGD) | acceptance + live logs | measurement muc 20-23 |
| Spec: scene-cow + gzip-stash | Load scene tu ban copy-on-write/gzip cat thoi gian giai nen lap. | specs/scene-cow-p1, scene-gzip-stash-p2 | gen_cow_test (5 case) | muc 21-23 |
| Spec: mesh/mesh2collider/bus song song | Doc mesh/collider/bus tuan tu la nut that load scene. | specs mesh-parallel, mesh2collider-parallel, bus-else-parallel | live khoanh vung muc 21 | muc 20-23 |
| Spec: no-throttle | Chromium throttle renderer khi cua so khong active gay dung hinh. | specs/no-throttle.spec.json | live thu tay | muc 23 |
| Spec: warn-off + log-noise | Log spam (MapLoadingProgress, gfile, SendUpdate) lam cham va ro log; missing! chua triet de o kenh locKey. | specs/warn-off, log-noise | dem dong log truoc/sau | muc 23, 30-33 |
| Spec: startup-cache | Handler app:// doc file cai dat tu dia moi request, khong cache; chi file batt bien cua Studio nen an toan. | specs/startup-cache.spec.json | harness_startup.js | muc 30 (su co v1), history/audits/atlas-cache-step1.md |
| Spec: atlas-skip (O/B/1370/dc/frame) | Atlas/GIF bi dung lai PNG/PVR/frame du khong doi gi. | specs/atlas-skip.spec.json | harness_atlas_*, dc_guard, frame_guard | muc 34-39 |
| Spec: audio-skip + cache-uptodate-fix | CheckCacheUpToDate lech hash theo size+mtime va xoa cache -> import lai moi lan mo. | specs/audio-skip, cache-uptodate-fix | harness_audio_guard, harness_uptocheck2 | muc 36-39 |
| Spec: cache-server (DA LOAI) | RAM/HTTP cache cho file project lam sprite hong (atlas cu theo URL). ADR-004 cam thu lai. | specs/superseded/cache-*.spec.json | thuc nghiem live bac bo | muc 20-21, ADR-004 |
| Spec: pvr-parallel (DA LOAI) | Crunch song song tranh encoder dung chung lam hong PVR (GIF trang). | specs/superseded/pvr-parallel.spec.json | bang chung file PVR hong + PNG dung | muc 53 |
| V2: fake-compiler | Test khong can compiler that/Temp fixture; co drift ID de kiem chung fingerprint. | fake-compiler/ | TestFakeScenarios (cmd/fakefc/scenarios_test.go) 12/12 (them sc_poison) | history/audits/v2-test-infra.md |
| V2: wrapper + merge port | Kien truc moi de bao tri: gate pipeline du lieu, fingerprint index, store nguyen tu, shadow parity. | wrapper/ | go test (coverage in-process 57% sau dot bo sung test P0; staging test phu subprocess) | history/audits/v2-wrapper-design.md |
| V2: asar loader prototype | Thu hep be mat tiep xuc minified xuong 1-2 neo bootstrap; module JS thuong de sua/test. | asar-loader/ | test_loader_proto 38/38 (them ca fail-safe) + verify_all | history/audits/v2-asar-loader.md |
| V2: compile-dedupe module | Editor spawn 3 lan moi save+Run; gop trung lap + cho sinh editorGen xong truoc khi spawn. | asar-loader/modules/compile-dedupe.js | test_compile_dedupe.js (S1-S9) | docs/dedupe-binding-spike.md |

Ghi chu trung thuc ve do phu: cac dong 'live thu tay' la kiem chung thu cong tren editor that
(khong co harness tu dong) - rui ro troi khi Studio update; uu tien tu dong hoa theo thu tu
o docs/history/audits/v2-test-infra.md (P0/P1).
