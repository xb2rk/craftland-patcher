package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Phase 3 opcode census (lab, opt-in): scan all compiled graphs and
// list distinct (FuncCaller.Type, Name) pairs with counts.
// Env: FC_PHASE3_COMPILED=<compiled dir>.
func TestPhase3OpcodeCensus(t *testing.T) {
	dir := os.Getenv("FC_PHASE3_COMPILED")
	if dir == "" {
		t.Skip("set FC_PHASE3_COMPILED")
	}
	counts := map[string]int{}
	var walk func(m *compwire.Msg)
	walk = func(m *compwire.Msg) {
		if m == nil {
			return
		}
		if name := compwire.MsgStr(m, compwire.FuncCallerFieldName); name != "" {
			if ty, ok := compwire.MsgVar(m, compwire.FuncCallerFieldType); ok {
				counts[fmt.Sprintf("%d %s", ty, name)]++
			}
		}
		for _, vs := range m.V {
			for _, v := range vs {
				if sub, ok := v.(*compwire.Msg); ok {
					walk(sub)
				}
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".fccb" || e.Name() == "ScriptManifest.json" {
			continue
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(dir, e.Name()))), "Graph")
		walk(g)
	}
	type kv struct {
		k string
		v int
	}
	var rows []kv
	for k, v := range counts {
		rows = append(rows, kv{k, v})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].v > rows[j].v })
	for _, r := range rows {
		fmt.Printf("OP %s x%d\n", r.k, r.v)
	}
	fmt.Printf("distinct opcodes: %d\n", len(rows))
}
