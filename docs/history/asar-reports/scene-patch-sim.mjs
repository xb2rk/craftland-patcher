// patch-sim.mjs — verify EXACT proposed Dt.split replacement + gzip-stash patch semantics on synthetic cases.
// Stock functions ported from common~E (St/Mt/At/Dt.split); patched split copied from the proposed asar replacement
// (EntityDataChunk.decode/encode stubbed by deep-copy / identity, since synthetic Data is decoded-form).
import {gzipSync, gunzipSync} from 'node:zlib';
import {writeFileSync} from 'node:fs';
function cloneDeepLike(v){ if(v===null||typeof v!=='object') return v; if(Buffer.isBuffer(v)) return Buffer.from(v); if(v instanceof Uint8Array) return new Uint8Array(v); if(Array.isArray(v)) return v.map(cloneDeepLike); const o={}; for(const k of Object.keys(v)) o[k]=cloneDeepLike(v[k]); return o; }
const BT=4,WT=8,XT=16;
const St=(e=0)=>{ if(0===e) return true; const t=0!==(e&BT),n=0!==(e&WT),i=0!==(e&XT); return t&&i&&!n; };
function Mt(e,t){ if(!e||0===t.size) return 0; let n=0; for(const i of e){ const e=i?.GraphIDs; if(e&&0!==e.length) for(let i=e.length-1;i>=0;i--) t.has(e[i])&&(e.splice(i,1),n++); } return n; }
const decodeChunk = d => cloneDeepLike(d);           // stub: fresh decoded object (like protobuf decode)
const encodeChunk = o => o;                          // stub: decoded-form kept (protobuf encode in real code)
// STOCK At + split (exact port, decode stubbed)
function AtStock(chunks, removed){ if(chunks&&removed.size!==0) for(const s of chunks){ const e=s?.Data; if(!e||0===e.length) continue; let o; try{ o=decodeChunk(e); }catch(n){ continue; } const r=Mt(o.LogicEntityDatas,removed); if(r>0) s.Data=encodeChunk(o); } }
function splitStock(e){ const t=cloneDeepLike(e),n=new Set,i=t.GraphData??[]; for(let s=i.length-1;s>=0;s--){ const e=i[s]; if(e&&St(e.declare??0)){ if(e.ID) n.add(e.ID); i.splice(s,1); } } return t.GraphData=i, 0===n.size||(Mt(t.LogicEntityDatas,n), t.ChunkData&&(AtStock(t.ChunkData.SceneChunks,n),AtStock(t.ChunkData.PrefabChunks,n))), {client:t}; }
// PROPOSED pinned replacement (verbatim logic from report patch P1)
function splitPatched(e){
  const t={...e},n=new Set,i=(t.GraphData=(e.GraphData??[]).slice());
  for(let s=i.length-1;s>=0;s--){ const e=i[s]; if(e&&St(e.declare??0)){ if(e.ID) n.add(e.ID); i.splice(s,1); } }
  if(0!==n.size){
    if(e.LogicEntityDatas){ const s=e.LogicEntityDatas.slice();
      for(let i2=0;i2<s.length;i2++){ const e2=s[i2],r=e2?.GraphIDs; if(r&&r.some(x=>n.has(x))) s[i2]={...e2,GraphIDs:r.filter(x=>!n.has(x))}; }
      t.LogicEntityDatas=s; }
    const s=e.ChunkData;
    if(s){ const o={...s};
      for(const a of ["SceneChunks","PrefabChunks"]){ const e2=s[a]; if(!e2) continue; const i2=e2.slice();
        for(let r=0;r<i2.length;r++){ const e3=i2[r],a2=e3?.Data; if(!a2||0===a2.length) continue; let o2;
          try{ o2=decodeChunk(a2); }catch(err){ continue; }
          if(Mt(o2.LogicEntityDatas,n)>0) i2[r]={...e3,Data:encodeChunk(o2)}; }
        o[a]=i2; }
      t.ChunkData=o; }
  }
  return {client:t};
}
const G=id=>({ID:id,declare:0}), cases = [];
function mkCase(name, se){ cases.push([name,se]); }
mkCase('mixed declares + logic + chunks', {
  GraphData:[{ID:'g20',declare:20,Rules:[{x:1}]},{ID:'g12',declare:12,Rules:[]},{ID:'g16',declare:16},{ID:'g0',declare:0},{ID:'g8',declare:8},{ID:null,declare:20},null,{ID:'gno',}],
  LogicEntityDatas:[{ID:'l1',GraphIDs:['g20','g12']},{ID:'l2',GraphIDs:['g0']},{ID:'l3',GraphIDs:[]},null,{ID:'l5'}],
  ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g20','g8']},{GraphIDs:['g12']}]}},{Data:null},{Data:{LogicEntityDatas:[]}}], PrefabChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g0','g0']}]}}]},
  Other:{nested:[1,2,3]}});
mkCase('no GraphData', {LogicEntityDatas:[{GraphIDs:['x']}], ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['x']}]}}]}});
mkCase('no removals (all kept)', {GraphData:[{ID:'a',declare:12},{ID:'b',declare:16}], LogicEntityDatas:[{GraphIDs:['a']}], ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['a']}]}}]}});
mkCase('no ChunkData / no LogicEntityDatas', {GraphData:[{ID:'g0',declare:0},{ID:'g12',declare:12}]});
mkCase('all removed', {GraphData:[{ID:'g0',declare:0}], LogicEntityDatas:[{GraphIDs:['g0']}], ChunkData:{PrefabChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g0']}]}}]}});
const out={splitCases:[], gzipStash:null};
for(const [name,se0] of cases){
  const seStock=cloneDeepLike(se0), sePatched=cloneDeepLike(se0);
  const stockJson=JSON.stringify(splitStock(seStock).client);
  const stockFullAfter=JSON.stringify(seStock);
  const patchedJson=JSON.stringify(splitPatched(sePatched).client);
  const patchedFullAfter=JSON.stringify(sePatched);
  const origJson=JSON.stringify(se0);
  out.splitCases.push({name, clientEqual: stockJson===patchedJson, patchedFullUnchanged: patchedFullAfter===origJson, stockFullUnchanged: stockFullAfter===origJson});
}
// ---- gzip stash patch simulation (P2): packageFE zips full -> stash wrapper; upload reuses ContentData+IsGzip, skips zip ----
function zipContentDataStock(e){ const t=gzipSync(e.ContentData); if(t&&t.length<e.ContentData.length){ e.ContentData=t; e.IsGzip=true; } else e.IsGzip=false; }
{
  const raw=Buffer.from(JSON.stringify({big:'x'.repeat(200000), n:[1,2,3]}));
  // stock: packageFE zip + upload zip (2x)
  let a={ContentData:raw}; zipContentDataStock(a); const fileBytes=a.ContentData; const g=a;
  let h=a; // (prebuildData still raw in stash design; here a is wrapper)
  const P={ContentData:raw}; zipContentDataStock(P);
  // patched: stash g on PackageInfo; upload builds P from stash, skips zip when stash present
  const pkg={_gzPrebuild:g}; const stash=pkg._gzPrebuild;
  const P2 = stash ? {ContentData:stash.ContentData, IsGzip:stash.IsGzip} : {ContentData:raw};
  if(!stash) zipContentDataStock(P2);
  out.gzipStash={ rawLen:raw.length, gzLen:fileBytes.length,
    stockUploadGunzipEqualsRaw: gunzipSync(P.ContentData).equals(raw),
    patchedUploadGunzipEqualsRaw: gunzipSync(P2.ContentData).equals(raw),
    patchedUploadEqualsFileContent: Buffer.from(P2.ContentData).equals(Buffer.from(fileBytes)),
    patchedIsGzip: P2.IsGzip===true };
}
writeFileSync(new URL('./patch-sim-results.json', import.meta.url), JSON.stringify(out,null,2));
console.log(JSON.stringify(out,null,2));
