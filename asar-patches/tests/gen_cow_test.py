"""Generate the COW equivalence test from the patched common~E chunk."""

import pathlib
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")
HERE = pathlib.Path(__file__).resolve().parent
NL = chr(10)
chunk = (
    HERE.parent / "out-spec2" / "extracted" / "js" / "common~E.09b29c2c.js"
).read_text(encoding="utf-8")


def extract_fn(text, start_marker):
    """Extract a braced block starting at a marker (string-aware brace matching)."""
    s = text.find(start_marker)
    assert s >= 0, start_marker
    i = text.find("{", s)
    depth = 0
    instr = None
    j = i
    while j < len(text):
        ch = text[j]
        if instr:
            if ch == chr(92):
                j += 2
                continue
            if ch == instr:
                instr = None
            j += 1
            continue
        if ch in ("'", chr(34), chr(96)):
            instr = ch
            j += 1
            continue
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return text[s : j + 1]
        j += 1
    raise Exception("no end for " + start_marker)


st = extract_fn(chunk, "function St(")
mt = extract_fn(chunk, "function Mt(")
at = extract_fn(chunk, "function At(")
dt = extract_fn(chunk, "class Dt{")
print("St len", len(st))
print(st[:300])
print("Mt len", len(mt))
print(mt[:300])
print("At len", len(at))
print(at[:400])
print("Dt len", len(dt))
print(dt[:500])
assert "__chunkArr" in dt
assert "i.i.EntityDataChunk.decode" in dt
head = """const i = { i: { EntityDataChunk: { decode: d => structuredClone(d), encode: o => ({ finish: () => o }) } } };
const q = { A: v => structuredClone(v) };
const bt=4;function vt(e=0){return 0!==(e&8)}function Et(e=0){return 0!==(e&16)}"""
tail = """function AtStock(chunks, removed){ if(chunks&&removed.size!==0) for(const s of chunks){ const e=s?.Data; if(!e||0===e.length) continue; let o; try{ o=structuredClone(e); }catch(n){ continue; } const r=Mt(o.LogicEntityDatas,removed); if(r>0) s.Data=o; } }
function splitStock(e){ const t=structuredClone(e),n=new Set,i=t.GraphData??[]; for(let s=i.length-1;s>=0;s--){ const e=i[s]; if(e&&St(e.declare??0)){ if(e.ID) n.add(e.ID); i.splice(s,1); } } return t.GraphData=i, 0===n.size||(Mt(t.LogicEntityDatas,n), t.ChunkData&&(AtStock(t.ChunkData.SceneChunks,n),AtStock(t.ChunkData.PrefabChunks,n))), {client:t}; }
const cases = [];
cases.push(['mixed', { GraphData:[{ID:'g20',declare:20,Rules:[{x:1}]},{ID:'g12',declare:12,Rules:[]},{ID:'g16',declare:16},{ID:'g0',declare:0},{ID:'g8',declare:8},{ID:null,declare:20},null,{ID:'gno'}], LogicEntityDatas:[{ID:'l1',GraphIDs:['g20','g12']},{ID:'l2',GraphIDs:['g0']},{ID:'l3',GraphIDs:[]},null,{ID:'l5'}], ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g20','g8']},{GraphIDs:['g12']}]}},{Data:null},{Data:{LogicEntityDatas:[]}}], PrefabChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g0','g0']}]}}]}, Other:{nested:[1,2,3]} }]);
cases.push(['noGraphData', {LogicEntityDatas:[{GraphIDs:['x']}], ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['x']}]}}]}}]);
cases.push(['noRemovals', {GraphData:[{ID:'a',declare:12},{ID:'b',declare:16}], LogicEntityDatas:[{GraphIDs:['a']}], ChunkData:{SceneChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['a']}]}}]}}]);
cases.push(['noChunksNoLogic', {GraphData:[{ID:'g0',declare:0},{ID:'g12',declare:12}]}]);
cases.push(['allRemoved', {GraphData:[{ID:'g0',declare:0}], LogicEntityDatas:[{GraphIDs:['g0']}], ChunkData:{PrefabChunks:[{Data:{LogicEntityDatas:[{GraphIDs:['g0']}]}}]}}]);
let fail = 0;
for (const [name, se0] of cases) {
  const seS = structuredClone(se0), seP = structuredClone(se0);
  const orig = JSON.stringify(se0);
  const cS = JSON.stringify(splitStock(seS).client);
  const cP = JSON.stringify(Dt.split(seP).client);
  const eq = cS === cP, unP = JSON.stringify(seP) === orig, unS = JSON.stringify(seS) === orig;
  console.log(name, 'clientEqual=' + eq, 'patchedFullUnchanged=' + unP, 'stockFullUnchanged=' + unS);
  if (!eq || !unP) fail++;
}
console.log(fail === 0 ? 'COW TEST PASS' : 'COW TEST FAIL x' + fail);
process.exit(fail === 0 ? 0 : 1);"""
test = NL.join([head, st, mt, at, dt, tail]) + NL
outp = HERE.parent / "out-spec2" / "cow-test.mjs"
outp.write_text(test, encoding="utf-8")
print("wrote", outp)
