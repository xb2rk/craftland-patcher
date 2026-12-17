package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Phase 3 vector default dump (lab, opt-in): print VarValue fields of
// defaults whose TypeID is Vector3(6)/Vector2(159)/Quaternion(151).
// Env: FC_PHASE3_COMPILED.
func TestPhase3VectorDefaults(t *testing.T) {
	dir := os.Getenv("FC_PHASE3_COMPILED")
	if dir == "" {
		t.Skip("set FC_PHASE3_COMPILED")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	shown := 0
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".fccb" || e.Name() == "ScriptManifest.json" {
			continue
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(dir, e.Name()))), "Graph")
		if g == nil {
			continue
		}
		for _, v := range compwire.MsgList(g, compwire.GraphFieldVariables) {
			tid, _ := compwire.MsgVar(v, compwire.VarDefFieldTypeID)
			if tid != 6 && tid != 159 && tid != 151 {
				continue
			}
			dv := compwire.MsgFirst(v, compwire.VarDefFieldValue)
			if dv == nil {
				continue
			}
			fmt.Printf("VAR type=%d name=%q fields:", tid, compwire.MsgStr(v, compwire.VarDefFieldName))
			for f := 1; f <= 20; f++ {
				for _, x := range dv.V[f] {
					fmt.Printf(" f%d=%v", f, x)
				}
			}
			fmt.Println()
			shown++
			if shown >= 8 {
				return
			}
		}
	}
}
