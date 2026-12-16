package accept

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// cowHead and cowTail are the fixed harness scaffolding around the
// functions extracted from the patched chunk (verbatim from
// gen_cow_test.py).
const cowHead = `const n = { i: { EntityDataChunk: { decode: d => structuredClone(d), encode: o => ({ finish: () => o }) } } };
const q = { A: v => structuredClone(v) };
const Et=4,Dt=8,St=16;function bt(e=0){return 0!==(e&Dt)}function Pt(e=0){return 0!==(e&St)}`

const cowTail = `function AtStock(chunks, removed){ if(chunks&&removed.size!==0) for(const s of chunks){ const e=s?.Data; if(!e||0===e.length) continue; let o; try{ o=structuredClone(e); }catch(n){ continue; } const r=Gt(o.LogicEntityDatas,removed); if(r>0) s.Data=o; } }
function splitStock(e){ const t=structuredClone(e),n=new Set,i=t.GraphData??[]; for(let s=i.length-1;s>=0;s--){ const e=i[s]; if(e&&Tt(e.declare??0)){ if(e.ID) n.add(e.ID); i.splice(s,1); } } return t.GraphData=i, 0===n.size||(Gt(t.LogicEntityDatas,n), t.ChunkData&&(AtStock(t.ChunkData.SceneChunks,n),AtStock(t.ChunkData.PrefabChunks,n))), {client:t}; }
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
  const cP = JSON.stringify(vt.split(seP).client);
  const eq = cS === cP, unP = JSON.stringify(seP) === orig, unS = JSON.stringify(seS) === orig;
  console.log(name, 'clientEqual=' + eq, 'patchedFullUnchanged=' + unP, 'stockFullUnchanged=' + unS);
  if (!eq || !unP) fail++;
}
console.log(fail === 0 ? 'COW TEST PASS' : 'COW TEST FAIL x' + fail);
process.exit(fail === 0 ? 0 : 1);`

// extractCowFn extracts a braced block starting at a marker with
// string-aware brace matching, mirroring gen_cow_test.extract_fn.
func extractCowFn(text, marker string) (string, error) {
	s := strings.Index(text, marker)
	if s < 0 {
		return "", fmt.Errorf("marker not found: %s", marker)
	}
	i := strings.Index(text[s:], "{")
	if i < 0 {
		return "", fmt.Errorf("no opening brace for %s", marker)
	}
	i += s
	runes := []rune(text)
	// Work in rune space: markers are ASCII so rune offsets align.
	start := len([]rune(text[:s]))
	open := len([]rune(text[:i]))
	depth := 0
	var instr rune
	j := open
	for j < len(runes) {
		ch := runes[j]
		if instr != 0 {
			if ch == '\\' {
				j += 2
				continue
			}
			if ch == instr {
				instr = 0
			}
			j++
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			instr = ch
			j++
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return string(runes[start : j+1]), nil
			}
		}
		j++
	}
	return "", fmt.Errorf("no end for %s", marker)
}

func runePrefix(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// GenerateCowTest builds the COW equivalence test (.mjs) from the
// patched common~ chunk at extractedChunkPath and writes it to outPath.
// OB56 helper names in the GameDataSplitter span: declare predicate Tt,
// LogicEntityDatas stripper Gt, chunk stripper Rt, splitter class vt
// (OB55: St/Mt/At/Dt in common~E).
func GenerateCowTest(extractedChunkPath, outPath string, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	data, err := os.ReadFile(extractedChunkPath)
	if err != nil {
		return err
	}
	chunk := string(data)
	st, err := extractCowFn(chunk, "function Tt(")
	if err != nil {
		return err
	}
	mt, err := extractCowFn(chunk, "function Gt(")
	if err != nil {
		return err
	}
	at, err := extractCowFn(chunk, "function Rt(")
	if err != nil {
		return err
	}
	dt, err := extractCowFn(chunk, "class vt{")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Tt len %d\n%s\n", len([]rune(st)), runePrefix(st, 300))
	fmt.Fprintf(out, "Gt len %d\n%s\n", len([]rune(mt)), runePrefix(mt, 300))
	fmt.Fprintf(out, "Rt len %d\n%s\n", len([]rune(at)), runePrefix(at, 400))
	fmt.Fprintf(out, "vt len %d\n%s\n", len([]rune(dt)), runePrefix(dt, 500))
	if !strings.Contains(dt, "__chunkArr") {
		return fmt.Errorf("assertion failed: __chunkArr not in vt")
	}
	if !strings.Contains(dt, "n.i.EntityDataChunk.decode") {
		return fmt.Errorf("assertion failed: EntityDataChunk.decode not in vt")
	}
	test := strings.Join([]string{cowHead, st, mt, at, dt, cowTail}, "\n") + "\n"
	if err := os.WriteFile(outPath, []byte(test), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s\n", outPath)
	return nil
}
