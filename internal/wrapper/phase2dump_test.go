package wrapper

import (
	"craftland/internal/generation"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Phase 2 ground-truth dump (lab, opt-in): read a stock compiled dir
// and write name->ID maps for type/prop/event spaces. Env:
// FC_PHASE2_COMPILED=<compiled dir>, FC_PHASE2_OUT=<json path>.
func TestPhase2DumpGroundTruth(t *testing.T) {
	dir := os.Getenv("FC_PHASE2_COMPILED")
	out := os.Getenv("FC_PHASE2_OUT")
	if dir == "" || out == "" {
		t.Skip("set FC_PHASE2_COMPILED and FC_PHASE2_OUT")
	}
	gm := generation.BuildGenMaps(dir)
	props := generation.PropNameIndex(dir)
	events := generation.EventIndexByID(dir)
	invert := func(m map[uint64]string) map[string]uint64 {
		o := map[string]uint64{}
		for id, name := range m {
			o[name] = id
		}
		return o
	}
	enums := map[string]map[string]uint64{}
	for tid, ei := range gm.EnumByTID {
		enums[ei.Name] = map[string]uint64{"_tid": tid}
		for v, name := range ei.Rev {
			enums[ei.Name][name] = v
		}
	}
	_ = sort.StringSlice{}
	doc := map[string]any{
		"types":  invert(gm.TypeByID),
		"props":  invert(props),
		"events": invert(events),
		"enums":  enums,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, b, 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("types=%d props=%d events=%d enums=%d -> %s", len(gm.TypeByID), len(props), len(events), len(enums), out)
	// also emit id ranges
	ranges := func(m map[uint64]string) (uint64, uint64) {
		var lo, hi uint64
		first := true
		for id := range m {
			if first || id < lo {
				lo = id
			}
			if first || id > hi {
				hi = id
			}
			first = false
		}
		return lo, hi
	}
	tl, th := ranges(gm.TypeByID)
	pl, ph := ranges(props)
	el, eh := ranges(events)
	t.Logf("type range %d..%d prop range %d..%d event range %d..%d", tl, th, pl, ph, el, eh)
	_ = filepath.Separator
}
