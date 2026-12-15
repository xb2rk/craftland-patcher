# Spec inventory - diem va tung spec (sinh mot phan tu specs/*.json)

Tai lieu nay doi chieu 1-1 voi cac file specs/*.json trong repo: moi replacement deu co neo (find) va ban thay the (replace) nguyen van. Builder khang dinh find xuat hien dung so lan ghi trong spec (thuong la 1); lech neo => builder dung ngay, khong ap dung mot phan. Chi tiet ly do tung dot nam o docs/history/measurements/PHASE1-2-MEASUREMENT.md (muc tuong ung) va docs/history/ADDENDUM-2026-12-11.md.

> Cập nhật 2026-12-15: startup-cache, cache-uptodate-fix và audio-skip đã chuyển sang loader patchmod (xem APP-ASAR-REFACTOR-PLAN ASAR-P3/P4) và chuyển vào specs/superseded/; các mục chi tiết bên dưới cho ba spec này nay là lịch sử, bản đang chạy là module tương ứng trong asar-loader/modules/.

## Spec da loai (specs/superseded/)

- cache-diagnostic.spec.json: DIAGNOSTIC ONLY: log [CACHEDIAG] lines for atlas/pck cache-server requests (stat before/after, sampled checksum, range/if-none-match headers). Serve semantics unchanged.
- cache-headers.spec.json: Cache-server immutable headers + ETag for Cache-served files
- cache-ram.spec.json: Cache-server RAM cache (TTL 60s, Cache-only)
- cache-server.spec.json: background.js: RAM cache __cc TTL 60s + immutable header; exclude /ld/ /cache/ /temp/ /packages/ from RAM, /atlas/ from immutable
- server-tuning.spec.json: Cache-server keep-alive timeouts (avoid connection churn between bursts)
- pvr-parallel.spec.json: khôi phục 2026-12-11 tối (REA parallel-safety Q1 + mục 54/63): mỗi nền tảng spawn tiến trình crunch riêng, không tranh encoder dùng chung; spec đang active ở specs/ gốc.
- gif-png-material.spec.json (added 2026-12-11 evening): editor GIF material loads PNG instead of PVR (LoadImage cannot decode PVR; UI-apply rendered white). See measurement section 54.

## atlas-skip

- Tieu de: Skip redundant GIF atlas rebuild: do not repack merged_image.png when image_info.json unchanged; do not re-crunch WebGL PVR when PVR is at least as new as the png (editorview O/M). v2: same content guard in buildAtlasEntity (1370 packaging path, GetSaved unreliable for cache-loaded instances). v3: G...
- Rui ro: medium | File: atlas-skip.spec.json
- Chunk: js/editorview.fb057455.js (3 replacement)
  - Neo x1: [const y=u.JoinPath(m,"image_info.json");u.WriteFileSync(y,JSON.stringify(b),"utf8"),await(0,p.dc)(m,_.gap>=2);]
    Thay bang: [const y=u.JoinPath(m,"image_info.json");const __jb=JSON.stringify(b);let __old=null;try{__old=u.ReadFileSync(y...]
  - Neo x1: [async function M(e,t=!1){const a=r.V.Get(s.Ol),i=a.JoinPath(e,"WebGL","merged_image.pvr");if(!t&&a.ExistsSync(...]
    Thay bang: [async function M(e,t=!1){const a=r.V.Get(s.Ol),i=a.JoinPath(e,"WebGL","merged_image.pvr");try{const __sp=a.Exi...]
  - Neo x1: [S=A.map((e=>"number"===typeof e.delay?e.delay:100));if(p){]
    Thay bang: [S=A.map((e=>"number"===typeof e.delay?e.delay:100));let __fh=false;try{const __ss=g.StatSync(f),__sc=g.StatSyn...]
- Chunk: js/1370.085cbc7b.js (1 replacement)
  - Neo x1: [let l=JSON.stringify(r);t.WriteFileSync(o,l),await(0,M.d)(s,e.gap>=2),e.edgeBleedVersion=x.MZ,e.textureFileInf...]
    Thay bang: [let l=JSON.stringify(r);let __old=null;try{__old=t.ReadFileSync(o,"utf8")}catch(_){}if(__old===l&&t.ExistsSync...]
- Chunk: js/common~GD.78a09702.js (2 replacement)
  - Neo x1: [if(o<=0//u<=0)return console.error(`image merge: invalid canvas size ${o}x${u}: `+r),!1;const p=new c.O({width...]
    Thay bang: [if(o<=0//u<=0)return console.error(`image merge: invalid canvas size ${o}x${u}: `+r),!1;try{const __png=n.Join...]
  - Neo x1: [I=P.map((e=>"number"===typeof e.delay?e.delay:100));if(d){]
    Thay bang: [I=P.map((e=>"number"===typeof e.delay?e.delay:100));let __fh=false;try{const __ss=A.StatSync(y),__sc=A.StatSyn...]
- Tong replacement: 6

## atlas-tier3-egd

- Tieu de: Tier1+Tier3 EGD (js/common~EGD.b50e4727.js): async parallel Ie.Export/dogzip (4 workers); async SaveOrDelete with v1 .fp.json sidecar skip/write; Prepare keeps Cache/packages (deletes only Cache/statics); await propagation (packageAtlas/saveResoucePackage/packagePckLet/packPckStrategies/rewriteServe...
- Rui ro: high | File: tier3-egd.spec.json
- Chunk: js/common~EGD.b50e4727.js (12 replacement)
  - Neo x1: [let Ie=new class{Export(e){let t=new be,i=new Ee;i.Write(t);const n=t.Position;let r=0,o=0,s=[];for(let c of e...]
    Thay bang: [let Ie=new class{async Export(e){let t=new be,i=new Ee;i.Write(t);const n=t.Position;let r=0,o=0,s=[];const _l...]
  - Neo x1: [SaveOrDelete(e,t,i=!1){if(null!=t&&t.ResourceList.length>0){if(!i&&e.endsWith("Server"))return void this.allSe...]
    Thay bang: [async SaveOrDelete(e,t,i=!1){if(null!=t&&t.ResourceList.length>0){if(!i&&e.endsWith("Server"))return void this...]
  - Neo x1: [let c=We(e,o);this.SaveOrDelete(i.JoinPath(o,"Android.pck"),c.Android),this.SaveOrDelete(i.JoinPath(o,"Ios.pck...]
    Thay bang: [let c=We(e,o);await this.SaveOrDelete(i.JoinPath(o,"Android.pck"),c.Android),await this.SaveOrDelete(i.JoinPat...]
  - Neo x1: [let c=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","statics");d.ik.DeleteDirectory(c);let u=Be.JoinPath(Ve.Curr...]
    Thay bang: [let c=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","statics");d.ik.DeleteDirectory(c)]
  - Neo x1: [for(let a in this.m_pckLets)console.log("Package "+a),this.packagePckLet(a,this.m_pckLets[a],i,n);this.rewrite...]
    Thay bang: [for(let a in this.m_pckLets)console.log("Package "+a),await this.packagePckLet(a,this.m_pckLets[a],i,n);await ...]
  - Neo x1: [Be.WriteFileSync(s,r),this.packageRecords=i}]
    Thay bang: [Be.WriteFileSync(s,r),this.packageRecords=i;try{const _k=new Set;for(const _p of this.downloadTemplate&&this.d...]
  - Neo x1: [d.ik.EnsureDir(n),this.SaveOrDelete(e.JoinPath(n,"Server"),t,!0)]
    Thay bang: [d.ik.EnsureDir(n),await this.SaveOrDelete(e.JoinPath(n,"Server"),t,!0)]
  - Neo x1: [saveResoucePackage(e,t){let i=e.uuid,o=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","packages",i);d.ik.EnsureDi...]
    Thay bang: [async saveResoucePackage(e,t){let i=e.uuid,o=Be.JoinPath(Ve.CurrentProjectFolder,"Cache","packages",i);d.ik.En...]
  - Neo x1: [packagePckLet(e,{cfg:t,pcks:i},n,r){]
    Thay bang: [async packagePckLet(e,{cfg:t,pcks:i},n,r){]
  - Neo x1: [for(let s of o)this.saveResoucePackage(s,r)}async followOldPck]
    Thay bang: [for(let s of o)await this.saveResoucePackage(s,r)}async followOldPck]
  - Neo x1: [t&&this.saveResoucePackage(e[1],i)}}}addCustomRsource]
    Thay bang: [t&&await this.saveResoucePackage(e[1],i)}}}addCustomRsource]
  - Neo x1: [}]); //# sourceMappingURL=common~EGD.b50e4727.js.map]
    Thay bang: [}]);
    //# sourceMappingURL=common~EGD.b50e4727.js.map]
- Tong replacement: 12

## audio-skip

- Tieu de: Skip audio reimport when source is older than cache snapshot and converted files exist (stock CheckCacheUpToDate hash mismatch otherwise deletes cache and reimports every open). Forced reimport path (a=true) unchanged.
- Rui ro: medium | File: audio-skip.spec.json
- Chunk: js/common~EGD.b50e4727.js (1 replacement)
  - Neo x1: [let n=null==t.properties//t.version!=b//!_.ExistsSync(v)//!_.ExistsSync(I);if(n//!u.CheckCacheUpToDate(e,t)){]
    Thay bang: [let n=null==t.properties//t.version!=b//!_.ExistsSync(v)//!_.ExistsSync(I);let __au=false;try{const __si=_.Sta...]
- Tong replacement: 1

## bus-else-parallel

- Tieu de: 6907 loadData else-branch: read Material+PVR concurrently, send in original order
- Rui ro: low | File: bus-else-parallel.spec.json
- Chunk: js/6907.2ccb9400.js (1 replacement)
  - Neo x1: [else{{const e=await a.ReadFile(a.JoinPath(n,"Material",t));if(e){let a={uuid:t,name:t,type:p.R.Material,data:"...]
    Thay bang: [else{{const[_m,_p]=await Promise.all([a.ReadFile(a.JoinPath(n,"Material",t)),a.ReadFile(a.JoinPath(n,"WebGL",t...]
- Tong replacement: 1

## cache-server-v2

- Tieu de: Cache-server v2: stat-validated RAM cache + conditional GET (ETag/304, no immutable)
- Rui ro: medium | File: cache-server-v2.spec.json
- Chunk: background.js (3 replacement)
  - Neo x1: [this.cacheServer=i,i.on("error"]
    Thay bang: [this.cacheServer=i,i.__cc=new Map(),i.on("error"]
  - Neo x1: [const a=z.extname(o).toLowerCase(),c=z.join(n,o);i.ReadFile(c).then((e=>{let n="application/octet-stream"]
    Thay bang: [const a=z.extname(o).toLowerCase(),c=z.join(n,o),__reqH=e.headers;let __etag=null;((()=>{let __st=null;try{__s...]
  - Neo x1: [else t.writeHead(200,{"Content-Type":n,"Content-Length":Buffer.byteLength(e)}),t.write(e);t.end()]
    Thay bang: [else if(__etag&&__reqH&&__reqH["if-none-match"]===__etag)t.writeHead(304,{"ETag":__etag,"Cache-Control":"priva...]
- Tong replacement: 3

## cache-uptodate-fix

- Tieu de: CheckCacheUpToDate: mtime fast-path - if source is no newer than snapshot and all snapshot outputs exist, report up-to-date instead of hash-mismatch delete+reimport on every open (fixes audio/GIF/terrain/FBX reimport loops).
- Rui ro: medium | File: cache-uptodate-fix.spec.json
- Chunk: js/common~ED.64350366.js (1 replacement)
  - Neo x1: [t.__infoMd5=s;try{let e=!0;]
    Thay bang: [t.__infoMd5=s;try{const __si=ve.StatSync(r),__so=ve.StatSync(o);if(__si&&__so&&__si.mtimeMs<=__so.mtimeMs){con...]
- Tong replacement: 1

## ## editorgen-trace

- Tiêu đề: Mark completed EditorGen writes for wrapper and trace HUD on request
- Rủi ro: medium | File: editorgen-trace.spec.json
- Chunk: js/1393.94758662.js (1 replacement)
  - Neo x1: [let e=(0,gi.oB)();if(!e){const t=a.V.Get(h.B);e=new dt.i(t)}return e.GenerateSymbolTableResourceEnumInfo()]
    Thay bằng: [let e=(0,gi.oB)();const fcFresh=!e;if(!e){const t=a.V.Get(h.B);e=new dt.i(t)}const fcResult=e.GenerateSymbolTa]
- Chunk: js/editorview.fb057455.js (1 replacement)
  - Neo x1: [h={cwd:this.projectModule.CurrentProjectFolder},g=await this.CallCompiler(n,p,h,this.compiledOutputPath]
    Thay bằng: [h={cwd:this.projectModule.CurrentProjectFolder,...(typeof process!=='undefined'&&process.env?{env:{...process.]
- Tổng replacement: 2

## log-noise

- Tieu de: Filter log noise at source (MapLoadingProgress, missing-script, Invalid gfile desc, Unity print)
- Rui ro: low | File: log-noise.spec.json
- Chunk: js/common~E.09b29c2c.js (2 replacement)
  - Neo x1: [console.warn("Debug: MapLoadingProgress "+e.progress+" "+e.name)]
    Thay bang: [void 0]
  - Neo x1: [HandleLogMsg(e){switch(e.logType){case 0:console.userLog(e.locKey,e.locParams);break;case 1:console.userLogWar...]
    Thay bang: [HandleLogMsg(e){if(e.locKey&&"string"==typeof e.locKey&&(e.locKey.toLowerCase().includes("missing")//e.locKey....]
- Chunk: js/gameview.ca581945.js (2 replacement)
  - Neo x1: [console.warn("Debug: MapLoadingProgress "+e.progress+" "+e.name)]
    Thay bang: [void 0]
  - Neo x1: [HandleLogMsg(e){switch(e.logType){case 0:console.userLog(e.locKey,e.locParams);break;case 1:console.userLogWar...]
    Thay bang: [HandleLogMsg(e){if(e.locKey&&"string"==typeof e.locKey&&(e.locKey.toLowerCase().includes("missing")//e.locKey....]
- Chunk: js/common~ED.64350366.js (1 replacement)
  - Neo x1: [console.warn("Invalid gfile desc from "+this.fileType),o=u.q]
    Thay bang: [o=u.q]
- Chunk: js/common~LGP.9039be6a.js (1 replacement)
  - Neo x1: [console.warn("Invalid gfile desc from "+this.fileType),r=m.q]
    Thay bang: [r=m.q]
- Chunk: js/common~EGD.b50e4727.js (3 replacement)
  - Neo x1: [!!e.includes("Filename: currently not available on il2cpp Line")]
    Thay bang: [(!!e.includes("Filename: currently not available on il2cpp Line")//!!e.includes("is missing!"))]
  - Neo x2: [e?console.error("Unity stderr: "+i):console.log("Unity stdout: "+i)]
    Thay bang: [i.includes("is missing!")?null:e?console.error("Unity stderr: "+i):console.log("Unity stdout: "+i)]
  - Neo x1: [console.userLogWarning=function(){t.enquePending([...arguments],i,"warn",u.FY.WARNING,!0),t.triggerPendingLog(...]
    Thay bang: [console.userLogWarning=function(){const __a=arguments[0];if("string"==typeof __a&&__a.includes("is missing!"))...]
- Tong replacement: 9

## mesh-parallel

- Tieu de: 6907 loadData: Promise.all parallel mesh file reads
- Rui ro: medium | File: mesh-parallel.spec.json
- Chunk: js/6907.2ccb9400.js (1 replacement)
  - Neo x1: [for(let d of c)if(d.endsWith(".~@FFFUB")//d.endsWith(".~@FFSKIN")){const e=`${t}-${d}`;let o={uuid:e,name:d,ty...]
    Thay bang: [await Promise.all(c.filter(d=>d.endsWith(".~@FFFUB")//d.endsWith(".~@FFSKIN")).map(async d=>{const e=`${t}-${d...]
- Tong replacement: 1

## mesh2collider-parallel

- Tieu de: Bounded-4 parallel Mesh2ColliderMesh submesh processing (EGD/GD/editorview)
- Rui ro: low | File: mesh2collider-parallel.spec.json
- Chunk: js/common~EGD.b50e4727.js (1 replacement)
  - Neo x1: [for(let t of e)if(t.endsWith(".~@FFFUB")//t.endsWith(".~@FFSKIN")){let e=t.replace(".~@FFFUB",".~@FFMC");e=e.r...]
    Thay bang: [{const _f=e.filter((t=>t.endsWith(".~@FFFUB")//t.endsWith(".~@FFSKIN")));let _nx=0;await Promise.all([0,1,2,3]...]
- Chunk: js/common~GD.78a09702.js (1 replacement)
  - Neo x1: [for(let n of t){const t=L().extname(n);switch(t){case".~@FFFUB":case".~@FFSKIN":let t=n.replace(".~@FFFUB",".~...]
    Thay bang: [{const _f=t.filter((n=>{const x=L().extname(n);return".~@FFFUB"===x//".~@FFSKIN"===x}));let _nx=0;await Promis...]
- Chunk: js/editorview.fb057455.js (1 replacement)
  - Neo x1: [for(let a of t){const t=L().extname(a);switch(t){case".~@FFFUB":case".~@FFSKIN":let t=a.replace(".~@FFFUB",".~...]
    Thay bang: [{const _f=t.filter((a=>{const x=L().extname(a);return".~@FFFUB"===x//".~@FFSKIN"===x}));let _nx=0;await Promis...]
- Tong replacement: 3

## no-throttle

- Tieu de: Disable Electron background throttling for editor windows (minimize freeze)
- Rui ro: low | File: no-throttle.spec.json
- Chunk: background.js (1 replacement)
  - Neo x1: [a.contextIsolation=!1;]
    Thay bang: [a.contextIsolation=!1,a.backgroundThrottling=!1;]
- Tong replacement: 1

## ## project-create-refresh

- Tiêu đề: Refresh Project file list on CREATE after ImportSourceFile attaches children
- Rủi ro: low | File: project-create-refresh.spec.json
- Chunk: js/editorview.fb057455.js (1 replacement)
  - Neo x1: [t==_i.Dq.CREATE?e.fileType&&(0,cu.er)(e.fileType):t==_i.Dq.REIMPORT?this.setSelectedNodes([e.treeViewData])]
    Thay bằng: [t==_i.Dq.CREATE?(()=>{
    if(!this.__fcFileRefresh){
    this.__fcFileRefresh=true;
    this.$nextTick(()=>{
    this]
- Tổng replacement: 1

## pvr-parallel

- Tieu de: Run PVR encodes for Android/WebGL/Ios concurrently (allSettled) in packageAtlas
- Rui ro: low | File: pvr-parallel.spec.json
- Chunk: js/common~EGD.b50e4727.js (1 replacement)
  - Neo x1: [await f(a,"Android"),await f(a,"WebGL"),await f(a,"Ios");]
    Thay bang: [await Promise.allSettled([f(a,"Android"),f(a,"WebGL"),f(a,"Ios")]);]
- Chunk: js/1370.085cbc7b.js (1 replacement)
  - Neo x1: [await p(o,"Android"),await p(o,"WebGL"),await p(o,"Ios");]
    Thay bang: [await Promise.allSettled([p(o,"Android"),p(o,"WebGL"),p(o,"Ios")]);]
- Tong replacement: 2

## scene-cow-p1

- Tieu de: Scene P1: Dt.split copy-on-write (__gd/__chunkArr) in common~E
- Rui ro: high | File: scene-cow-p1.spec.json
- Chunk: js/common~E.09b29c2c.js (1 replacement)
  - Neo x1: [class Dt{static split(e){const t=(0,q.A)(e),n=new Set,i=t.GraphData??[];for(let s=i.length-1;s>=0;s--){const e...]
    Thay bang: [class Dt{static split(e){const t={...e},n=new Set,__gd=(t.GraphData=(e.GraphData??[]).slice());for(let s=__gd....]
- Tong replacement: 1

## scene-gzip-stash-p2

- Tieu de: Scene P2: gzip stash P2a in common~E + reuse stashed gzip P2b in common~
- Rui ro: high | File: scene-gzip-stash-p2.spec.json
- Chunk: js/common~E.09b29c2c.js (1 replacement)
  - Neo x1: [this.zipContentData(g);let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);]
    Thay bang: [this.zipContentData(g);e._gzPrebuild=g;let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);]
- Chunk: js/common~.2f85043b.js (1 replacement)
  - Neo x1: [let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,Conte...]
    Thay bang: [let _z=a._gzPrebuild;let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.Co...]
- Tong replacement: 2

## ## sprite-import

- Tiêu đề: Verify sprite metadata and registration before Project CREATE
- Rủi ro: medium | File: sprite-import.spec.json
- Chunk: js/common~ED.64350366.js (9 replacement)
  - Neo x1: [async ImportSourceFile(e,t,a){this.assertProjectOpened();]
    Thay bằng: [async __fcImportSprite(path,opts,log){
    const fs=i.V.Get(o.Ol),rel=this.ConverToAssetPath(path);
    const note=(]
  - Neo x1: [while(r.ExistsSync(g))f++,g=c+s().sep+n+" ("+f+")"+l;]
    Thay bằng: [const __sprite=/^\.(png|jpe?g|webp|tga|bmp)$/i.test(l)&&!this.readOnly&&r.StatSync(e)?.isFile()===true;
    while(]
  - Neo x1: [await r.CopyFileAsync(e,g);const t=r.StatSync(e+".meta");]
    Thay bằng: [__trace("copy.begin");const __result=await r.CopyFileAsync(e,g);
    if(__sprite){
    const stat=r.StatSync(g);
    if(]
  - Neo x1: [let v=await this.import(g,a);return v&&(t.AddChild(v),this.onEvtProjectGFileChanged.Fire(v,A.Dq.CREATE,"import]
    Thay bằng: [let v=__sprite&&b?.isFile()?await this.__fcImportSprite(g,a,__trace):await this.import(g,a);
    return v&&((!__sp]
  - Neo x1: [async importSingle(e,t){let a=await this._importSingleMutex.acquire();try{return await this._importSingle(e,t)]
    Thay bằng: [async importSingle(e,t){t?.__fcSpriteTrace?.("wait");let a=await this._importSingleMutex.acquire();try{t?.__fc]
  - Neo x1: [let t,i,s=u.X.Create(e);if(s.fileId){let t=this.FindGFile(s.fileId);if(t){let t=n?.fileId??(0,_.g)();]
    Thay bằng: [let t,i,s=u.X.Create(e);__note?.("meta.read",{id:s.fileId});if(s.fileId){let t=this.FindGFile(s.fileId);if(t){]
  - Neo x1: [async _importSingle(e,t){const a=i.V.Get(o.Ol);]
    Thay bằng: [async _importSingle(e,t){const __note=t?.__fcSpriteTrace;const a=i.V.Get(o.Ol);]
  - Neo x1: [s.fileId=t,s.Save(e)}}else{if(this.readOnly)return null;s.fileId=n?.fileId??(0,_.g)(),s.Save(e)}if(n&&n.fileId]
    Thay bằng: [s.fileId=t,s.Save(e),__note?.("meta.save",{id:s.fileId})}}else{if(this.readOnly)return null;s.fileId=n?.fileId]
  - Neo x1: [m&&t&&t.isFile()&&(await r.CopyFileAsync(e+".meta",g+".meta"),r.ChmodSync(g+".meta",511))]
    Thay bằng: [if(m&&t&&t.isFile()){
    const __copyMeta=await r.CopyFileAsync(e+".meta",g+".meta");
    if(__sprite&&(__copyMeta ]
- Tổng replacement: 9

## startup-cache

- Tieu de: Stat-validated RAM cache for app:// install files only (background.js protocol handler). Fixed v2: declare __sc in createScheme body (v1 assigned undeclared var and broke startup).
- Rui ro: medium | File: startup-cache.spec.json
- Chunk: background.js (2 replacement)
  - Neo x1: [createScheme(e,t=__dirname){d.protocol.handle(e,(async n=>{]
    Thay bang: [createScheme(e,t=__dirname){let __sc=new Map();d.protocol.handle(e,(async n=>{]
  - Neo x1: [const l=await c.ReadFile($().join(a,i)).catch((t=>{t&&console.error(`Failed to read ${i} on ${e} protocol`,t)}...]
    Thay bang: [const __p=$().join(a,i);let __hit=null,__key="";try{const __st=c.StatSync?c.StatSync(__p):null;if(__st){__key=...]
- Tong replacement: 2

## warn-off

- Tieu de: Remove console.warn Send UpdateResourceByData in common~E and gameview
- Rui ro: low | File: warn-off.spec.json
- Chunk: js/common~E.09b29c2c.js (1 replacement)
  - Neo x1: [console.warn("Send UpdateResourceByData to Unity",e.name,e.uuid,e.type,e.data?.substring(0,64))]
    Thay bang: [void 0]
- Chunk: js/gameview.ca581945.js (1 replacement)
  - Neo x1: [console.warn("Send UpdateResourceByData to Unity",e.name,e.uuid,e.type,e.data?.substring(0,64))]
    Thay bang: [void 0]
- Tong replacement: 2

## ## zz-release-route

- Tiêu đề: zz-release-route
- Rủi ro: medium | File: zz-release-route.spec.json
- Chunk: js/common~E.09b29c2c.js (3 replacement)
  - Neo x1: [(()=>ye.Export(e))]
    Thay bằng: [(()=>ye.Export(e,O?"publish":f||!P?"build":"preview"))]
  - Neo x1: [async Export(e){const t=s.V.Get(o.j_),n=await t.Compile(e);]
    Thay bằng: [async Export(e,fcMode="build"){const t=s.V.Get(o.j_),n=await t.Compile(e,!0,fcMode);]
  - Neo x1: [try{await n.Compile()}catch(s){}c.B.OnProgress(t,"ExportPackage"]
    Thay bằng: [try{await n.Compile(!1,!0,"build")}catch(s){}c.B.OnProgress(t,"ExportPackage"]
- Chunk: js/editorview.fb057455.js (2 replacement)
  - Neo x1: [a=await this.CompileInternal(e)]
    Thay bằng: [a=await this.CompileInternal(e,arguments[2])]
  - Neo x1: [async CompileInternal(e=!1){this.refreshFcProjFile()]
    Thay bằng: [async CompileInternal(e=!1,fcMode='editor'){this.refreshFcProjFile()]
- Tổng replacement: 5

## ## zz-runtime-hud

- Tiêu đề: zz-runtime-hud
- Rủi ro: medium | File: zz-runtime-hud.spec.json
- Chunk: js/common~EGD.b50e4727.js (3 replacement)
  - Neo x1: [window.UnityLoader={instantiate:(i,n,r)=>{]
    Thay bằng: [globalThis.__fcGameProfile=(()=>{
    const originalHash='6a479eef77eed5207aceb42c02a3d3bbe25c5ed74b746fea3f7089e]
  - Neo x1: [a.codeUrl=globalThis.__fcU4.url(e+".wasm")]
    Thay bằng: [a.codeUrl=globalThis.__fcGameProfile.url(globalThis.__fcU4.url(e+".wasm"))]
  - Neo x1: [createUnityInstance(s,a,r?.onProgress)]
    Thay bằng: [globalThis.__fcGameProfile.attach(createUnityInstance(s,a,r?.onProgress),a.codeUrl)]
- Tổng replacement: 3

## Trial specs (specs/trials/ — một phần thuộc candidate production qua active.json)

Các spec dưới đây nằm trong specs/trials/. Theo specs/active.json, merge-wait, trial-export, trial-prefab, trial-r16, trial-resource, trial-timing và trial-warm thuộc candidate production; ui-tab-profile, ui-yield, ui-zz-wasm, zz-runtime-hud và các spec trials không có tên trong active.json thì chưa thuộc (xem mục Trial specs trong asar-patches/README.md).

### merge-wait

- Tiêu đề: Keep MergeModel serialized without a post-call cooldown
- Rủi ro: medium | File: trials/merge-wait.spec.json | Tổng replacement: 1

### trial-export

- Tiêu đề: Trace automatic compile triggers, limit resource progress and skip empty scene work
- Rủi ro: medium | File: trials/trial-export.spec.json | Tổng replacement: 10

### trial-prefab

- Tiêu đề: Bound concurrent prefab bounding requests within each resource visit
- Rủi ro: medium | File: trials/trial-prefab.spec.json | Tổng replacement: 11

### trial-r16

- Tiêu đề: Defer contextless automatic HUD compiles before clearing editor output and serialize Build behind automatic work
- Rủi ro: medium | File: trials/trial-r16.spec.json | Tổng replacement: 2

### trial-resource

- Tiêu đề: Profile prefab traversal, batch independent texture platforms and static collider conversion
- Rủi ro: medium | File: trials/trial-resource.spec.json | Tổng replacement: 28

### trial-timing

- Tiêu đề: Trial build phase durations in temp directory, no asset names
- Rủi ro: low | File: trials/trial-timing.spec.json | Tổng replacement: 3

### trial-warm

- Tiêu đề: Profile Unity merge and fuse model list traversal, validate session collider and PVR metadata caches
- Rủi ro: medium | File: trials/trial-warm.spec.json | Tổng replacement: 17

### ui-tab-profile

- Tiêu đề: Studio UI tab timings and renderer frame delays
- Rủi ro: low | File: trials/ui-tab-profile.spec.json | Tổng replacement: 10

### ui-yield

- Tiêu đề: Yield for tab paint before current Unity preview, preserve message ordering and trace SendMessage
- Rủi ro: medium | File: trials/ui-yield.spec.json | Tổng replacement: 6

### ui-zz-wasm

- Tiêu đề: Optional hash-pinned EditorApp timing counters for LoadUI
- Rủi ro: medium | File: trials/ui-zz-wasm.spec.json | Tổng replacement: 3

### zz-runtime-hud

- Tiêu đề: U11 GameView runtime profiler: đổi GameApp.wasm sang bản profile .fc-u11.wasm khi FCC_GAME_PROFILE=1, thu fc_n_* counters ghi fc-game-ui.jsonl
- Rủi ro: medium | File: trials/zz-runtime-hud.spec.json | Tổng replacement: 3
- Phụ thuộc: replacement 2 neo vào globalThis.__fcU4.url do spec trials/ui-zz-wasm tạo — phải áp ui-zz-wasm trước trong biến thể trial (thứ tự tên file zz-* cuối cùng là chủ đích).
