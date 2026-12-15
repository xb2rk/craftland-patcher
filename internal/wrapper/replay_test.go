package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/merge"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Test-only projection. Keep occurrence counts and ordered packed parameter
// types, which are not part of the production graph string.
type replayIndex struct {
	types         generation.GenMaps
	props, events map[uint64]string
	// dropResNames holds canonical "name:EResKey*" forms the compiler
	// filters out of dependency rows on the served (paired prev)
	// side because their prev IDs fall below that symbol's UIDSeed
	// (emission filter id >= seedSnapshot). The oracle side drops
	// the same names so rows compare dependency semantics, not
	// emission filtering noise.
	dropResNames map[string]bool
}

func (r replayIndex) dropResName(name string) bool {
	return r.dropResNames[name]
}

func replayName(index map[uint64]string, id uint64) string {
	if name := index[id]; name != "" {
		return "name:" + name
	}
	return "#" + strconv.FormatUint(id, 10)
}
func (r replayIndex) graph(g *compwire.Msg) string {
	// Anonymous function return types can be allocated afresh on each
	// full run. Use the complete set of declaring members and call sites
	// only for repeated, otherwise unresolved return IDs.
	anchors := map[uint64][]string{}
	for _, f := range compwire.MsgList(g, compwire.GraphFieldFunctions) {
		if id, ok := compwire.MsgVar(f, compwire.FuncCallerFieldReturnType); ok && int64(id) > 0 && r.types.TypeByID[id] == "" && generation.BuiltinScalarTypeNames[id] == "" {
			anchors[id] = append(anchors[id], compwire.MsgStr(f, compwire.FuncCallerFieldID)+"|"+compwire.MsgStr(f, compwire.FuncCallerFieldName))
		}
	}
	if len(anchors) > 0 {
		generation.ScanGraphIDs(generation.ProcessGeneration.Load(), g, nil, nil, nil, func(f *compwire.Msg) {
			id, _ := compwire.MsgVar(f, compwire.FuncCallerFieldReturnType)
			if _, ok := anchors[id]; ok {
				anchors[id] = append(anchors[id], "use:"+compwire.MsgStr(f, compwire.FuncCallerFieldID)+"|"+compwire.MsgStr(f, compwire.FuncCallerFieldName))
			}
		})
		for id, sites := range anchors {
			if len(sites) > 2 {
				sort.Strings(sites)
				r.types.TypeByID[id] = fmt.Sprintf("local:%q", sites)
				defer delete(r.types.TypeByID, id)
			}
		}
	}
	var lines []string
	for _, field := range []int{compwire.GraphFieldVariables, compwire.GraphFieldFunctions, compwire.GraphFieldRules} {
		for _, node := range compwire.MsgList(g, field) {
			one := &compwire.Msg{V: map[int][]any{field: {node}}}
			var extra strings.Builder
			generation.ScanGraphIDs(generation.ProcessGeneration.Load(), one, nil, nil, nil, func(f *compwire.Msg) {
				fmt.Fprintf(&extra, "%q(", compwire.MsgStr(f, compwire.FuncCallerFieldName))
				for _, id := range compwire.MsgPacked(f, compwire.FuncCallerFieldParamTypes) {
					fmt.Fprintf(&extra, "%q,", replayName(r.types.TypeByID, id))
				}
				extra.WriteByte(')')
			})
			lines = append(lines, fmt.Sprintf("%d %s %s", field, merge.CanonGraphStr(generation.ProcessGeneration.Load(), one, r.types, r.props, r.events), extra.String()))
		}
	}
	sort.Strings(lines)
	return fmt.Sprintf("%q %q %s\n%s", compwire.MsgStr(g, 1), compwire.MsgStr(g, 5), merge.ReprVarLocal(g, 6), strings.Join(lines, "\n"))
}

// Normalize dependency lists only. Keep the owner of each partial property.
func (r replayIndex) manifest(t *testing.T, m map[string]any) map[string]string {
	out := map[string]string{}
	if generation.ManifestSD(m) == nil {
		t.Fatal("missing ScriptDepend")
	}
	resolve := func(raw any, index map[uint64]string, drop func(string) bool) []any {
		if raw == nil {
			return nil
		}
		ids, ok := raw.([]any)
		if !ok {
			t.Fatalf("invalid dependency %T", raw)
		}
		names := make([]any, 0, len(ids))
		for _, v := range ids {
			id, err := strconv.ParseUint(fmt.Sprint(v), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			name := replayName(index, id)
			if drop != nil && drop(name) {
				continue
			}
			names = append(names, name)
		}
		return names
	}
	for gid, raw := range generation.ManifestSD(m) {
		entry, ok := raw.(map[string]any)
		if !ok {
			t.Fatal("invalid script row")
		}
		for k, v := range entry {
			switch k {
			case "ComponentItems", "EnumItems":
				entry[k] = resolve(v, r.types.TypeByID, r.dropResName)
			case "EventItems":
				entry[k] = resolve(v, r.events, nil)
			case "PartialPropItems":
				if v == nil {
					continue
				}
				owners := map[string]any{}
				rows, ok := v.(map[string]any)
				if !ok {
					t.Fatal("invalid partials")
				}
				for owner, list := range rows {
					id, err := strconv.ParseUint(owner, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					name := replayName(r.types.TypeByID, id)
					if _, dup := owners[name]; dup {
						t.Fatal("ambiguous owner", name)
					}
					owners[name] = resolve(list, r.props, nil)
				}
				entry[k] = owners
			}
		}
		out["dep/"+gid] = merge.CanonicalManifestString(entry)
	}
	for k, v := range m {
		if k != "ScriptDepend" {
			out["manifest/"+k] = merge.CanonicalManifestString(v)
		}
	}
	return out
}

func replayRead(t *testing.T, d, editorGen string, dropResNames map[string]bool) map[string]string {
	m, err := generation.LoadManifest(filepath.Join(d, scriptManifestName))
	if err != nil {
		t.Fatal(err)
	}
	idx := replayIndex{types: generation.BuildGenMaps(d), props: generation.PropNameIndex(d), events: generation.EventIndexByID(d)}
	if editorGen != "" {
		// Resource key names resolve both manifest entries and graph
		// type positions (for example GetPrefabKey return types).
		for id, name := range generation.ResourceKeyIDs(editorGen) {
			if declared := idx.types.TypeByID[id]; declared != "" && declared != name {
				t.Fatalf("resource key %s conflicts with type %s at ID %d", name, declared, id)
			}
			idx.types.TypeByID[id] = name
		}
	}
	idx.dropResNames = dropResNames
	out := idx.manifest(t, m)
	graphs := 0
	for gid, rel := range generation.GraphID2Path(m) {
		if !strings.HasSuffix(rel, ".fcg") {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			t.Fatal(gid)
		}
		b, err := os.ReadFile(filepath.Join(d, gid))
		if err != nil {
			t.Fatal(err)
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(b), "Graph")
		if _, ok := out[rel]; ok || g == nil || len(g.V) == 0 || generation.HasUnknownFields(g) {
			t.Fatal("invalid graph", rel)
		}
		out[rel] = idx.graph(g)
		graphs++
	}
	if graphs == 0 {
		t.Fatal("empty")
	}
	t.Log("graphs", graphs, "types", len(idx.types.TypeByID), "props", len(idx.props), "events", len(idx.events))
	return out
}
func replayCompare(t *testing.T, a, b string) {
	replayCompareWithSymbols(t, a, "", b, "")
}

func replayCompareWithSymbols(t *testing.T, a, aSymbol, b, bSymbol string) {
	// Dependency rows are emitted by the compiler filtered to
	// id >= seedSnapshot of the symbol in use. A resource-key enum
	// below the paired (prev) seed is absent from served rows but
	// present in a regenerated-symbol oracle; drop those names on
	// both sides so the comparison checks dependency semantics.
	var dropNames map[string]bool
	if aSymbol != "" {
		seed := uint64(0)
		if idn, err := generation.ReadIdentity(aSymbol); err == nil {
			seed = idn.Seed
		}
		if ctx := generation.ProcessGeneration.Load(); ctx != nil && ctx.Profile.Floor > seed {
			seed = ctx.Profile.Floor
		}
		dropNames = map[string]bool{}
		for id, name := range generation.ResourceKeyIDs(aSymbol) {
			if id < seed {
				dropNames["name:"+name] = true
			}
		}
	}
	x, y := replayRead(t, a, aSymbol, dropNames), replayRead(t, b, bSymbol, dropNames)
	var diff []string
	for k, v := range x {
		if other, ok := y[k]; !ok || v != other {
			diff = append(diff, k)
		}
	}
	for k := range y {
		if _, ok := x[k]; !ok {
			diff = append(diff, k)
		}
	}
	sort.Strings(diff)
	t.Log("mismatched rows", len(diff))
	for _, k := range diff[:min(len(diff), 5)] {
		u, v := x[k], y[k]
		i := 0
		for i < min(len(u), len(v)) && u[i] == v[i] {
			i++
		}
		t.Logf("%s %q vs %q", k, u[max(0, i-20):min(i+50, len(u))], v[max(0, i-20):min(i+50, len(v))])
	}
	if !reflect.DeepEqual(x, y) {
		t.Fail()
	}
}

// Corrupt an actual decoded operand, never a user file. Each mutation
// must independently change the projection before the next one runs.
func replayMutations(t *testing.T, d string) {
	m, err := generation.LoadManifest(filepath.Join(d, scriptManifestName))
	if err != nil {
		t.Fatal(err)
	}
	r := replayIndex{types: generation.BuildGenMaps(d), props: generation.PropNameIndex(d), events: generation.EventIndexByID(d)}
	owners := map[uint64]string{}
	for _, raw := range generation.ManifestSD(m) {
		entry := raw.(map[string]any)
		rows, _ := entry["PartialPropItems"].(map[string]any)
		for owner, rawIDs := range rows {
			for _, rawID := range rawIDs.([]any) {
				id := uint64(rawID.(float64))
				if old := owners[id]; old != "" && old != owner {
					t.Fatal("ambiguous owner", id)
				}
				owners[id] = owner
			}
		}
	}
	seen := map[string]bool{}
	calls := map[string]map[uint64]int{}
	for gid, rel := range generation.GraphID2Path(m) {
		if !strings.HasSuffix(rel, ".fcg") {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			t.Fatal(gid)
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(filepath.Join(d, gid))), "Graph")
		change := func(kind string, node *compwire.Msg, field int, idx map[uint64]string) {
			if seen[kind] || node == nil {
				return
			}
			id, ok := compwire.MsgVar(node, field)
			if !ok || int64(id) <= 0 {
				return
			}
			wrong := id + 1
			if kind == "owner" {
				if idx[id] == "" {
					return
				}
				wrong = id
				for other, name := range idx {
					if name != idx[id] {
						wrong = other
						break
					}
				}
				if wrong == id {
					return
				}
			}
			ref := r.graph(g)
			node.V[field][0] = wrong
			if r.graph(g) == ref {
				t.Fatal("missed", kind, rel)
			}
			node.V[field][0] = id
			seen[kind] = true
		}
		for _, v := range compwire.MsgList(g, compwire.GraphFieldVariables) {
			change("type", v, compwire.VarDefFieldTypeID, nil)
		}
		for _, v := range compwire.MsgList(g, compwire.GraphFieldRules) {
			change("event", v, compwire.RuleFieldEventType, nil)
		}
		generation.ScanGraphIDs(generation.ProcessGeneration.Load(), g, nil, nil, nil, func(f *compwire.Msg) {
			name := compwire.MsgStr(f, compwire.FuncCallerFieldName)
			id, _ := compwire.MsgVar(f, compwire.FuncCallerFieldType)
			if calls[name] == nil {
				calls[name] = map[uint64]int{}
			}
			calls[name][id]++
			change("sigtype", f, compwire.FuncCallerFieldType, nil)
			change("rtype", f, compwire.FuncCallerFieldReturnType, nil)
			if !seen["param"] {
				for _, raw := range f.V[compwire.FuncCallerFieldParamTypes] {
					if ids, ok := raw.([]uint64); ok && len(ids) > 0 {
						ref := r.graph(g)
						ids[0]++
						if r.graph(g) == ref {
							t.Fatal("missed packed type")
						}
						ids[0]--
						seen["param"] = true
						break
					}
				}
			}
			if name == "Invoke GetReplicationData" || name == "Invoke SetReplicationData" {
				args := compwire.MsgList(f, compwire.FuncCallerFieldParams)
				if len(args) > 1 {
					change("prop", args[1], compwire.VarValueFieldInt64Value, nil)
					change("owner", args[1], compwire.VarValueFieldInt64Value, owners)
				}
			}
		})
	}
	for _, name := range []string{"LogInfo", "GetReplicationData", "SetReplicationData", "DispatchEvent", "DispatchEventWithPlatform", "BroadcastCustomEvent", "DispatchEventToEntity"} {
		if ids := calls["Invoke "+name]; len(ids) > 0 {
			t.Log(name, ids)
		}
	}
	t.Log("negative controls", seen, "manifest bindings", len(owners))
	for _, k := range []string{"type", "event", "sigtype", "rtype", "prop", "owner"} {
		if !seen[k] {
			t.Error("missing negative", k)
		}
	}
}

func TestReplayOracle(t *testing.T) {
	r := replayIndex{types: generation.GenMaps{TypeByID: map[uint64]string{}}, props: map[uint64]string{41: "One.Arg0", 42: "Two.Arg0"}, events: map[uint64]string{7: "Spawn", 8: "Stop"}}
	msg := func(v map[int][]any) *compwire.Msg { return &compwire.Msg{V: v} }
	call := func(id uint64) *compwire.Msg {
		return msg(map[int][]any{compwire.FuncCallerFieldName: {"Invoke SetReplicationData"}, compwire.FuncCallerFieldType: {uint64(2000)}, compwire.FuncCallerFieldParams: {msg(nil), msg(map[int][]any{compwire.VarValueFieldInt64Value: {id}})}})
	}
	a, b := call(41), call(42)
	packed := []uint64{3, 5}
	f := msg(map[int][]any{compwire.FuncCallerFieldName: {"Nested"}, compwire.FuncCallerFieldParamTypes: {packed}, compwire.FuncCallerFieldSubCallerData: {a, b}})
	g := msg(map[int][]any{compwire.GraphFieldFunctions: {f}})
	before := r.graph(g)
	packed[0], packed[1] = 5, 3
	if before == r.graph(g) {
		t.Fatal("parameter order lost")
	}
	packed[0], packed[1] = 3, 5
	f.V[compwire.FuncCallerFieldSubCallerData] = []any{b, a}
	if before == r.graph(g) {
		t.Fatal("subcaller order lost")
	}
	f.V[compwire.FuncCallerFieldSubCallerData] = []any{a, b}
	g.V[compwire.GraphFieldFunctions] = []any{f, f}
	if before == r.graph(g) {
		t.Fatal("duplicate lost")
	}
	// A fresh compiler can give an anonymous return a different ID.
	// Only accept a consistent change across generation.Declaration and all uses.
	local := func(decl, use uint64) *compwire.Msg {
		fn := msg(map[int][]any{compwire.FuncCallerFieldName: {"Local"}, compwire.FuncCallerFieldReturnType: {decl}})
		invoke := msg(map[int][]any{compwire.FuncCallerFieldName: {"Call"}, compwire.FuncCallerFieldReturnType: {use}})
		return msg(map[int][]any{compwire.GraphFieldFunctions: {fn}, compwire.GraphFieldRules: {msg(map[int][]any{compwire.RuleFieldCallerData: {invoke}})}})
	}
	ref := r.graph(local(200001, 200001))
	if r.graph(local(200002, 200002)) != ref || r.graph(local(200001, 200002)) == ref {
		t.Fatal("anonymous return identity")
	}
}

func TestReplayEnumAndPartial(t *testing.T) {
	r := replayIndex{types: generation.GenMaps{TypeByID: map[uint64]string{12: "Weather", 21: "One", 22: "Two"}, EnumByTID: map[uint64]generation.EnumInfo{12: {Name: "Weather", Rev: map[uint64]string{1: "Sunny", 2: "Rain"}}}}, props: map[uint64]string{51: "One.Arg0", 52: "Two.Arg0"}}
	val := &compwire.Msg{V: map[int][]any{compwire.VarValueFieldIntValue: {uint64(1)}}}
	variable := &compwire.Msg{V: map[int][]any{compwire.VarDefFieldTypeID: {uint64(12)}, compwire.VarDefFieldName: {"today"}, compwire.VarDefFieldValue: {val}}}
	g := &compwire.Msg{V: map[int][]any{compwire.GraphFieldVariables: {variable}}}
	old := r.graph(g)
	val.V[compwire.VarValueFieldIntValue][0] = uint64(2)
	if r.graph(g) == old {
		t.Fatal("enum change missed")
	}
	manifest := func(owner string, p float64) string {
		entry := map[string]any{"PartialPropItems": map[string]any{owner: []any{p}}}
		return r.manifest(t, map[string]any{"ScriptDepend": map[string]any{"id": entry}})["dep/id"]
	}
	if manifest("21", 51) == manifest("22", 51) || manifest("21", 51) == manifest("21", 52) {
		t.Fatal("partial owner or generation.Declaration lost")
	}
}
