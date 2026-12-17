package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Phase 3 vector detail (lab, opt-in): decode nested Vector2/Vector3
// VarValue payloads. Env: FC_PHASE3_COMPILED.
func TestPhase3VectorDetail(t *testing.T) {
	dir := os.Getenv("FC_PHASE3_COMPILED")
	if dir == "" {
		t.Skip("set FC_PHASE3_COMPILED")
	}
	targets := map[string]bool{"_SmoothPos": true, "_FAIL_TEXT_SCALE": true, "_RING_SCALE": true, "_BASE_ICON_SCALE": true}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".fccb" || e.Name() == "ScriptManifest.json" {
			continue
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(dir, e.Name()))), "Graph")
		if g == nil {
			continue
		}
		for _, v := range compwire.MsgList(g, compwire.GraphFieldVariables) {
			name := compwire.MsgStr(v, compwire.VarDefFieldName)
			if !targets[name] {
				continue
			}
			tid, _ := compwire.MsgVar(v, compwire.VarDefFieldTypeID)
			dv := compwire.MsgFirst(v, compwire.VarDefFieldValue)
			fmt.Printf("VAR %s type=%d\n", name, tid)
			dumpMsgDeep(fmt.Sprintf(" dv"), dv, 0)
		}
	}
}

func dumpMsgDeep(prefix string, m *compwire.Msg, depth int) {
	if m == nil || depth > 4 {
		return
	}
	for f := 1; f <= 20; f++ {
		for _, x := range m.V[f] {
			switch t := x.(type) {
			case *compwire.Msg:
				fmt.Printf("%s f%d <msg> fields=%v unknown=%d\n", prefix, f, fieldNums(t), len(t.U))
				dumpMsgDeep(prefix+"  ", t, depth+1)
			case []byte:
				fmt.Printf("%s f%d bytes=%v\n", prefix, f, t)
			default:
				fmt.Printf("%s f%d =%v (%T)\n", prefix, f, x, x)
			}
		}
	}
	for _, u := range m.U {
		fmt.Printf("%s unknown f%d wire=%d var=%d data=%v\n", prefix, u.Num, u.Wire, u.Var, u.Data)
	}
}

func fieldNums(m *compwire.Msg) []int {
	var out []int
	for f := range m.V {
		out = append(out, f)
	}
	return out
}
