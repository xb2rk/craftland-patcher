package wrapper

import (
	"craftland/internal/generation"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Phase 2 determinism probe (lab, opt-in): compile the same project
// twice with the genuine compiler and compare name->ID maps between
// the two generations. Env: FC_TEST_COMPILER, FC_TEST_PROJECT.
func TestPhase2IDDeterminism(t *testing.T) {
	compiler := os.Getenv("FC_TEST_COMPILER")
	project := os.Getenv("FC_TEST_PROJECT")
	if compiler == "" || project == "" {
		t.Skip("set FC_TEST_COMPILER and FC_TEST_PROJECT")
	}
	a := compileProjectCopy(t, project)
	b := compileProjectCopy(t, project)
	// NOTE: compileProjectCopy seeds from each copy's own editorGen
	// mirror (copied from the source project), so both generations
	// share the same UIDSeed.
	grab := func(dir string) (map[string]uint64, map[string]uint64, map[string]uint64) {
		cd := filepath.Join(dir, compiledDirName)
		gm := generation.BuildGenMaps(cd)
		inv := func(m map[uint64]string) map[string]uint64 {
			o := map[string]uint64{}
			for id, name := range m {
				o[name] = id
			}
			return o
		}
		return inv(gm.TypeByID), inv(generation.PropNameIndex(cd)), inv(generation.EventIndexByID(cd))
	}
	at, ap, ae := grab(a)
	bt, bp, be := grab(b)
	report := func(label string, x, y map[string]uint64) (int, int) {
		same, diff := 0, 0
		for k, v := range x {
			if y[k] == v {
				same++
			} else {
				diff++
			}
		}
		t.Logf("%s: same=%d diff=%d (of %d)", label, same, diff, len(x))
		return same, diff
	}
	report("types", at, bt)
	report("props", ap, bp)
	report("events", ae, be)
	if out := os.Getenv("FC_PHASE2_DET_OUT"); out != "" {
		doc := map[string]any{
			"a": map[string]any{"types": at, "props": ap, "events": ae},
			"b": map[string]any{"types": bt, "props": bp, "events": be},
		}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	_ = filepath.Separator
}
