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

// Phase 3 declare census (lab, opt-in): list (declare value, graph name)
// for all compiled graphs. Env: FC_PHASE3_COMPILED.
func TestPhase3DeclareCensus(t *testing.T) {
	dir := os.Getenv("FC_PHASE3_COMPILED")
	if dir == "" {
		t.Skip("set FC_PHASE3_COMPILED")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		decl uint64
		name string
	}
	var rows []row
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".fccb" || e.Name() == "ScriptManifest.json" {
			continue
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(dir, e.Name()))), "Graph")
		if g == nil {
			continue
		}
		d, _ := compwire.MsgVar(g, 6)
		rows = append(rows, row{d, compwire.MsgStr(g, compwire.GraphFieldName)})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].decl != rows[j].decl {
			return rows[i].decl < rows[j].decl
		}
		return rows[i].name < rows[j].name
	})
	for _, r := range rows {
		fmt.Printf("DECLARE %d %s\n", r.decl, r.name)
	}
	fmt.Printf("total %d\n", len(rows))
}
