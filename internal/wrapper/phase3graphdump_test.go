package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Phase 3 graph dump (lab, opt-in): print decoded Graph structure.
// Env: FC_PHASE3_GRAPH=<blob path>, FC_PHASE3_CANON=1 also prints canon.
func TestPhase3DumpGraph(t *testing.T) {
	p := os.Getenv("FC_PHASE3_GRAPH")
	if p == "" {
		t.Skip("set FC_PHASE3_GRAPH")
	}
	g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(p)), "Graph")
	if g == nil {
		t.Fatal("decode failed")
	}
	fmt.Println("Graph ID:", compwire.MsgStr(g, compwire.GraphFieldID))
	fmt.Println("Graph Name:", compwire.MsgStr(g, compwire.GraphFieldName))
	if v, ok := compwire.MsgVar(g, 6); ok {
		fmt.Println("Graph declare(field6) =", v)
	}
	fmt.Printf("Unknown fields: %d\n", len(g.U))
	for name, field := range map[string]int{"Variables": compwire.GraphFieldVariables, "Functions": compwire.GraphFieldFunctions, "Rules": compwire.GraphFieldRules} {
		list := compwire.MsgList(g, field)
		fmt.Printf("== %s: %d ==\n", name, len(list))
		for i, m := range list {
			if i >= 3 {
				fmt.Println("  ... (truncated)")
				break
			}
			fmt.Printf(" [%d] %s\n", i, dumpFields(m, 1))
		}
	}
	if os.Getenv("FC_PHASE3_CANON") == "1" {
		dir := filepath.Dir(p)
		maps := generation.BuildGenMaps(dir)
		fmt.Println("== CANON (first 3000 bytes) ==")
		s := merge.CanonGraphStr(generation.ProcessGeneration.Load(), g, maps, generation.PropNameIndex(dir), generation.EventIndexByID(dir))
		if len(s) > 3000 {
			s = s[:3000]
		}
		fmt.Println(s)
	}
	_ = strings.TrimSpace
}

func dumpFields(m *compwire.Msg, depth int) string {
	if m == nil {
		return "<nil>"
	}
	var b strings.Builder
	seen := map[int]bool{}
	for f := 1; f <= 20; f++ {
		vs := m.V[f]
		if len(vs) == 0 {
			continue
		}
		seen[f] = true
		b.WriteString(fmt.Sprintf(" f%d=[", f))
		for i, v := range vs {
			if i > 0 {
				b.WriteString(",")
			}
			switch t := v.(type) {
			case uint64:
				fmt.Fprintf(&b, "%d", t)
			case string:
				fmt.Fprintf(&b, "%q", truncStr(t, 60))
			case []uint64:
				fmt.Fprintf(&b, "%v", t)
			case *compwire.Msg:
				if depth < 3 {
					b.WriteString("{")
					b.WriteString(dumpFields(t, depth+1))
					b.WriteString("}")
				} else {
					b.WriteString("<msg>")
				}
			default:
				fmt.Fprintf(&b, "%T", v)
			}
		}
		b.WriteString("]")
	}
	if len(m.U) > 0 {
		b.WriteString(fmt.Sprintf(" unknown=%d", len(m.U)))
	}
	return b.String()
}

func truncStr(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}
