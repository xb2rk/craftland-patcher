
import os, sys, pathlib, struct, json, hashlib, copy
sys.stdout.reconfigure(encoding="utf-8", errors="replace")
SB = pathlib.Path(r"C:\Users\hoangtuan.ngo_ctv\AppData\Local\Temp\opencode\craftland-perf\subagents2")
HERE = pathlib.Path(__file__).resolve().parent
OUTDIR = HERE/"out"
OUTDIR.mkdir(parents=True, exist_ok=True)
EXTRACT = OUTDIR/"extracted"
EXTRACT.mkdir(parents=True, exist_ok=True)
RES_CANDIDATES = [pathlib.Path("C:/Users/hoangtuan.ngo_ctv/AppData/Local/Programs/Craftland Studio/resources/app.asar.stock-d3105967"), pathlib.Path("C:/Users/hoangtuan.ngo_ctv/AppData/Local/Programs/Craftland Studio/resources/app.asar")]
BASE = None
for _cand_asar in RES_CANDIDATES:
    if _cand_asar.exists() and hashlib.sha256(_cand_asar.read_bytes()).hexdigest().startswith("d3105967bad905d2"):
        BASE = _cand_asar
        break
assert BASE is not None, "stock app.asar (sha d3105967...) not found - after a Studio update, point this at the new stock backup and update the expected prefix"
print("base asar:", BASE)
OUT = OUTDIR/"app.no-tier3.asar"
BLOCK = 4194304
BT = chr(96); DL = chr(36)
raw = BASE.read_bytes()
fa, fb, fc, flen = struct.unpack_from("<IIII", raw, 0)
aligned0 = ((flen + 3) // 4) * 4
base0 = 16 + aligned0
hdr = json.loads(raw[16:16+flen].decode("utf-8"))
leaves = []
def walk(node, prefix):
    for k, v in node.get("files", {}).items():
        p = f"{prefix}/{k}" if prefix else k
        if "files" in v: walk(v, p)
        else: leaves.append((p, v))
walk(hdr, "")
assert all("offset" in v and "size" in v for _, v in leaves), "unexpected leaf w/o offset/size"
order = sorted(leaves, key=lambda pv: int(pv[1]["offset"]))
for i in range(len(order)-1):
    assert int(order[i][1]["offset"]) + int(order[i][1]["size"]) == int(order[i+1][1]["offset"]), "non-contiguous layout at " + order[i][0]
blobs = {}
for p, v in order:
    s = base0 + int(v["offset"])
    blobs[p] = raw[s:s+int(v["size"])]
print("stock leaves:", len(leaves), "data_base:", base0)

def integrity(data):
    return {"algorithm": "SHA256", "hash": hashlib.sha256(data).hexdigest(), "blockSize": BLOCK,
            "blocks": [hashlib.sha256(data[i:i+BLOCK]).hexdigest() for i in range(0, len(data), BLOCK)] or [hashlib.sha256(b"").hexdigest()]}

def build(replacements):
    h = copy.deepcopy(hdr)
    nodes = {}
    def w2(node, prefix):
        for k, v in node.get("files", {}).items():
            p = f"{prefix}/{k}" if prefix else k
            if "files" in v: w2(v, p)
            else: nodes[p] = v
    w2(h, "")
    off = 0; parts = []
    for p, _v in order:
        data = replacements.get(p, blobs[p])
        nd = nodes[p]
        nd["size"] = len(data); nd["offset"] = str(off)
        if p in replacements:
            nd["integrity"] = integrity(data)
        parts.append(data); off += len(data)
    js = json.dumps(h, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    aligned = ((len(js) + 3) // 4) * 4
    pickle = struct.pack("<IIII", 4, 8 + aligned, aligned + 4, len(js))
    return pickle + js + bytes([0]) * (aligned - len(js)) + b"".join(parts)

unchanged = build({})
print("unchanged repack == stock:", unchanged == raw, len(unchanged), "vs", len(raw))
assert unchanged == raw, "repacker does not reproduce stock byte-for-byte; aborting"

def patch_text(path, pairs):
    txt = blobs[path].decode("utf-8")
    orig = txt
    for old, new in pairs:
        c = txt.count(old)
        assert c == 1, f"{path}: expected 1 occurrence, got {c} for: {old[:90]}"
        txt = txt.replace(old, new)
    print(f"patched {path}: {len(orig)} -> {len(txt)} chars")
    outp = EXTRACT/path
    outp.parent.mkdir(parents=True, exist_ok=True)
    outp.write_text(txt, encoding="utf-8")
    return txt.encode("utf-8")

repls = {}
# background.js: RAM cache + immutable headers for Cache-served files
r1_old = 'this.cacheServer=i,i.on("error"'
r1_new = 'this.cacheServer=i,i.__cc=new Map(),i.on("error"'
r2_old = 'i.ReadFile(c).then((e=>{let n="application/octet-stream"'
r2_new = '((()=>{const __h=s.startsWith("/ld/")||s.startsWith("/cache/")||s.startsWith("/temp/")||s.startsWith("/packages/");if(__h)return i.ReadFile(c);const __m=r.cacheServer.__cc,__v=__m&&__m.get(c);if(__v&&Date.now()-__v.t<6e4)return Promise.resolve(__v.b);return i.ReadFile(c).then(__b=>{null!=__b&&__m&&(__m.size>4096&&__m.clear(),__m.set(c,{b:__b,t:Date.now()})),__b})})()).then((e=>{let n="application/octet-stream"'
r3_old = 't.writeHead(200,{"Content-Type":n,"Content-Length":Buffer.byteLength(e)})'
r3_new = 't.writeHead(200,{"Content-Type":n,"Content-Length":Buffer.byteLength(e),...((s.startsWith("/ld/")||s.startsWith("/cache/")||s.startsWith("/temp/")||s.startsWith("/packages/")||s.startsWith("/atlas/"))?{}:{"Cache-Control":"public, max-age=31536000, immutable","ETag":'"'+e.length+'"'})})'
repls["background.js"] = patch_text("background.js", [(r1_old, r1_new), (r2_old, r2_new), (r3_old, r3_new)])
# warn removal in both Message implementations
warn_old = 'console.warn("Send UpdateResourceByData to Unity",e.name,e.uuid,e.type,e.data?.substring(0,64))'
for pth in ("js/common~E.09b29c2c.js", "js/gameview.ca581945.js"):
    repls[pth] = patch_text(pth, [(warn_old, "void 0")])
# 6907: parallel mesh file reads in loadData
tpl = BT + DL + "{t}-" + DL + "{d}" + BT
o6907 = 'for(let d of c)if(d.endsWith(".~@FFFUB")||d.endsWith(".~@FFSKIN")){const e=' + tpl + ';let o={uuid:e,name:d,type:p.R.Mesh,data:"bytes"};const n=await a.ReadFile(a.JoinPath(r,d));s.Message("UpdateResourceByData",[JSON.stringify(o),n]),i.push(o)}'
n6907 = 'await Promise.all(c.filter(d=>d.endsWith(".~@FFFUB")||d.endsWith(".~@FFSKIN")).map(async d=>{const e=' + tpl + ';let o={uuid:e,name:d,type:p.R.Mesh,data:"bytes"};const n=await a.ReadFile(a.JoinPath(r,d));s.Message("UpdateResourceByData",[JSON.stringify(o),n]),i.push(o)}))'
repls["js/6907.2ccb9400.js"] = patch_text("js/6907.2ccb9400.js", [(o6907, n6907)])


# --- combined additions: Tier3 EGD blob + scene P1 (COW) + P2a/P2b (gzip stash) ---
egd3 = (HERE/"tier3"/"common~EGD.b50e4727.js").read_bytes()
assert b".fp.json" in egd3, "tier3 EGD marker .fp.json not found"
assert b".fp.json" not in blobs["js/common~EGD.b50e4727.js"], "stock EGD unexpectedly contains tier3 marker"
# BISECT VARIANT: Tier3 EGD excluded
# repls["js/common~EGD.b50e4727.js"] = egd3
print("tier3 EGD blob attached:", len(egd3), hashlib.sha256(egd3).hexdigest()[:16])
_tE = repls["js/common~E.09b29c2c.js"].decode("utf-8")
_p1_old = r'''class Dt{static split(e){const t=(0,q.A)(e),n=new Set,i=t.GraphData??[];for(let s=i.length-1;s>=0;s--){const e=i[s];e&&(St(e.declare??0)&&(e.ID&&n.add(e.ID),i.splice(s,1)))}return t.GraphData=i,0===n.size||(Mt(t.LogicEntityDatas,n),t.ChunkData&&(At(t.ChunkData.SceneChunks,n),At(t.ChunkData.PrefabChunks,n))),{client:t}}}'''
_p1_new = r'''class Dt{static split(e){const t={...e},n=new Set,__gd=(t.GraphData=(e.GraphData??[]).slice());for(let s=__gd.length-1;s>=0;s--){const e=__gd[s];e&&(St(e.declare??0)&&(e.ID&&n.add(e.ID),__gd.splice(s,1)))}if(0!==n.size){if(e.LogicEntityDatas){const s=e.LogicEntityDatas.slice();for(let i=0;i<s.length;i++){const e=s[i],r=e?.GraphIDs;r&&r.some((e=>n.has(e)))&&(s[i]={...e,GraphIDs:r.filter((e=>!n.has(e)))})}t.LogicEntityDatas=s}const s=e.ChunkData;if(s){const o={...s};for(const a of["SceneChunks","PrefabChunks"]){const e=s[a];if(!e)continue;const __chunkArr=e.slice();for(let r=0;r<__chunkArr.length;r++){const e=__chunkArr[r],d=e?.Data;if(!d||0===d.length)continue;let o2;try{o2=i.i.EntityDataChunk.decode(d)}catch(n){console.warn("[GameDataSplitter] failed to decode EntityDataChunk, skip stripping refs for this chunk:",n);continue}Mt(o2.LogicEntityDatas,n)>0&&(__chunkArr[r]={...e,Data:i.i.EntityDataChunk.encode(o2).finish()})}o[a]=__chunkArr}t.ChunkData=o}}return{client:t}}}'''
assert _tE.count(_p1_old) == 1, "P1 old count=" + str(_tE.count(_p1_old))
_tE = _tE.replace(_p1_old, _p1_new)
_p2a_old = 'this.zipContentData(g);let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);'
_p2a_new = 'this.zipContentData(g);e._gzPrebuild=g;let f=R.ju.encode(g).finish();u.WriteFileSync(t,f);'
assert _tE.count(_p2a_old) == 1, "P2a old count=" + str(_tE.count(_p2a_old))
_tE = _tE.replace(_p2a_old, _p2a_new)
repls["js/common~E.09b29c2c.js"] = _tE.encode("utf-8")
(EXTRACT/"js").mkdir(parents=True, exist_ok=True)
(EXTRACT/"js"/"common~E.09b29c2c.js").write_text(_tE, encoding="utf-8")
print("common~E combined patched (warn+P1+P2a)")
_upath = "js/common~.2f85043b.js"
_utxt_stock = blobs[_upath].decode("utf-8")
_gp = _utxt_stock.find("GetPackageInfo()")
_p2b_old = 'let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,ContentData:h.ContentData,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(u).finish()});this.zipContentData(P);'
assert 0 <= _gp < _utxt_stock.find(_p2b_old), "GetPackageInfo anchor missing before P2b"
_p2b_new = 'let _z=a._gzPrebuild;let P=new i.i.UGCVersionControlData({PublicVersion:h.PublicVersion,CompatibleVersion:h.CompatibleVersion,ContentData:_z?_z.ContentData:h.ContentData,IsGzip:_z?_z.IsGzip:h.IsGzip,DownloadDesc:i.i.UGCGameDataDownloadDesc.encode(u).finish()});_z||this.zipContentData(P);'
repls[_upath] = patch_text(_upath, [(_p2b_old, _p2b_new)])
print("combined additions done")

out = build(repls)
OUT.write_bytes(out)
print("wrote", OUT, "size", len(out), "delta", len(out)-len(raw))
print("out sha256:", hashlib.sha256(out).hexdigest())
print("stock sha256:", hashlib.sha256(raw).hexdigest())
# verify: reparse out, compare untouched leaves identical, patched leaves match repls
fa2, fb2, fc2, flen2 = struct.unpack_from("<IIII", out, 0)
al2 = ((flen2 + 3) // 4) * 4
h2 = json.loads(out[16:16+flen2].decode("utf-8"))
b2 = 16 + al2
lv2 = {}
def w3(node, prefix):
    for k, v in node.get("files", {}).items():
        p = f"{prefix}/{k}" if prefix else k
        if "files" in v: w3(v, p)
        else: lv2[p] = v
w3(h2, "")
bad = 0
for p, v in lv2.items():
    s = b2 + int(v["offset"]); got = out[s:s+int(v["size"])]
    want = repls[p] if p in repls else blobs[p]
    if got != want:
        bad += 1
        print("MISMATCH leaf:", p)
print("verify leaves:", len(lv2), "mismatches:", bad)
assert bad == 0
print("PATCH BUILD OK")
