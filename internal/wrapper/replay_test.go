package wrapper

import (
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
	types         GenMaps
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
func (r replayIndex) graph(g *Msg) string {
	// Anonymous function return types can be allocated afresh on each
	// full run. Use the complete set of declaring members and call sites
	// only for repeated, otherwise unresolved return IDs.
	anchors := map[uint64][]string{}
	for _, f := range msgList(g, graphFieldFunctions) {
		if id, ok := msgVar(f, funcCallerFieldReturnType); ok && int64(id) > 0 && r.types.TypeByID[id] == "" && builtinScalarTypeNames[id] == "" {
			anchors[id] = append(anchors[id], msgStr(f, funcCallerFieldID)+"|"+msgStr(f, funcCallerFieldName))
		}
	}
	if len(anchors) > 0 {
		scanGraphIDs(processGeneration.Load(), g, nil, nil, nil, func(f *Msg) {
			id, _ := msgVar(f, funcCallerFieldReturnType)
			if _, ok := anchors[id]; ok {
				anchors[id] = append(anchors[id], "use:"+msgStr(f, funcCallerFieldID)+"|"+msgStr(f, funcCallerFieldName))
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
	for _, field := range []int{graphFieldVariables, graphFieldFunctions, graphFieldRules} {
		for _, node := range msgList(g, field) {
			one := &Msg{V: map[int][]any{field: {node}}}
			var extra strings.Builder
			scanGraphIDs(processGeneration.Load(), one, nil, nil, nil, func(f *Msg) {
				fmt.Fprintf(&extra, "%q(", msgStr(f, funcCallerFieldName))
				for _, id := range msgPacked(f, funcCallerFieldParamTypes) {
					fmt.Fprintf(&extra, "%q,", replayName(r.types.TypeByID, id))
				}
				extra.WriteByte(')')
			})
			lines = append(lines, fmt.Sprintf("%d %s %s", field, canonGraphStr(processGeneration.Load(), one, r.types, r.props, r.events), extra.String()))
		}
	}
	sort.Strings(lines)
	return fmt.Sprintf("%q %q %s\n%s", msgStr(g, 1), msgStr(g, 5), reprVarLocal(g, 6), strings.Join(lines, "\n"))
}

// Normalize dependency lists only. Keep the owner of each partial property.
func (r replayIndex) manifest(t *testing.T, m map[string]any) map[string]string {
	out := map[string]string{}
	if manifestSD(m) == nil {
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
	for gid, raw := range manifestSD(m) {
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
		out["dep/"+gid] = canonicalManifestString(entry)
	}
	for k, v := range m {
		if k != "ScriptDepend" {
			out["manifest/"+k] = canonicalManifestString(v)
		}
	}
	return out
}

func replayRead(t *testing.T, d, editorGen string, dropResNames map[string]bool) map[string]string {
	m, err := loadManifest(filepath.Join(d, scriptManifestName))
	if err != nil {
		t.Fatal(err)
	}
	idx := replayIndex{types: genMaps(d), props: propNameIndex(d), events: eventIndexByID(d)}
	if editorGen != "" {
		// Resource key names resolve both manifest entries and graph
		// type positions (for example GetPrefabKey return types).
		for id, name := range resourceKeyIDs(editorGen) {
			if declared := idx.types.TypeByID[id]; declared != "" && declared != name {
				t.Fatalf("resource key %s conflicts with type %s at ID %d", name, declared, id)
			}
			idx.types.TypeByID[id] = name
		}
	}
	idx.dropResNames = dropResNames
	out := idx.manifest(t, m)
	graphs := 0
	for gid, rel := range graphID2Path(m) {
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
		g := decodeMsg(unwrapBlob(b), "Graph")
		if _, ok := out[rel]; ok || g == nil || len(g.V) == 0 || hasUnknownFields(g) {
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
		if idn, err := readIdentity(aSymbol); err == nil {
			seed = idn.Seed
		}
		if ctx := processGeneration.Load(); ctx != nil && ctx.profile.Floor > seed {
			seed = ctx.profile.Floor
		}
		dropNames = map[string]bool{}
		for id, name := range resourceKeyIDs(aSymbol) {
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
	m, err := loadManifest(filepath.Join(d, scriptManifestName))
	if err != nil {
		t.Fatal(err)
	}
	r := replayIndex{types: genMaps(d), props: propNameIndex(d), events: eventIndexByID(d)}
	owners := map[uint64]string{}
	for _, raw := range manifestSD(m) {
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
	for gid, rel := range graphID2Path(m) {
		if !strings.HasSuffix(rel, ".fcg") {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			t.Fatal(gid)
		}
		g := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(d, gid))), "Graph")
		change := func(kind string, node *Msg, field int, idx map[uint64]string) {
			if seen[kind] || node == nil {
				return
			}
			id, ok := msgVar(node, field)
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
		for _, v := range msgList(g, graphFieldVariables) {
			change("type", v, varDefFieldTypeID, nil)
		}
		for _, v := range msgList(g, graphFieldRules) {
			change("event", v, ruleFieldEventType, nil)
		}
		scanGraphIDs(processGeneration.Load(), g, nil, nil, nil, func(f *Msg) {
			name := msgStr(f, funcCallerFieldName)
			id, _ := msgVar(f, funcCallerFieldType)
			if calls[name] == nil {
				calls[name] = map[uint64]int{}
			}
			calls[name][id]++
			change("sigtype", f, funcCallerFieldType, nil)
			change("rtype", f, funcCallerFieldReturnType, nil)
			if !seen["param"] {
				for _, raw := range f.V[funcCallerFieldParamTypes] {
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
				args := msgList(f, funcCallerFieldParams)
				if len(args) > 1 {
					change("prop", args[1], varValueFieldInt64Value, nil)
					change("owner", args[1], varValueFieldInt64Value, owners)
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
	r := replayIndex{types: GenMaps{TypeByID: map[uint64]string{}}, props: map[uint64]string{41: "One.Arg0", 42: "Two.Arg0"}, events: map[uint64]string{7: "Spawn", 8: "Stop"}}
	msg := func(v map[int][]any) *Msg { return &Msg{V: v} }
	call := func(id uint64) *Msg {
		return msg(map[int][]any{funcCallerFieldName: {"Invoke SetReplicationData"}, funcCallerFieldType: {uint64(2000)}, funcCallerFieldParams: {msg(nil), msg(map[int][]any{varValueFieldInt64Value: {id}})}})
	}
	a, b := call(41), call(42)
	packed := []uint64{3, 5}
	f := msg(map[int][]any{funcCallerFieldName: {"Nested"}, funcCallerFieldParamTypes: {packed}, funcCallerFieldSubCallerData: {a, b}})
	g := msg(map[int][]any{graphFieldFunctions: {f}})
	before := r.graph(g)
	packed[0], packed[1] = 5, 3
	if before == r.graph(g) {
		t.Fatal("parameter order lost")
	}
	packed[0], packed[1] = 3, 5
	f.V[funcCallerFieldSubCallerData] = []any{b, a}
	if before == r.graph(g) {
		t.Fatal("subcaller order lost")
	}
	f.V[funcCallerFieldSubCallerData] = []any{a, b}
	g.V[graphFieldFunctions] = []any{f, f}
	if before == r.graph(g) {
		t.Fatal("duplicate lost")
	}
	// A fresh compiler can give an anonymous return a different ID.
	// Only accept a consistent change across declaration and all uses.
	local := func(decl, use uint64) *Msg {
		fn := msg(map[int][]any{funcCallerFieldName: {"Local"}, funcCallerFieldReturnType: {decl}})
		invoke := msg(map[int][]any{funcCallerFieldName: {"Call"}, funcCallerFieldReturnType: {use}})
		return msg(map[int][]any{graphFieldFunctions: {fn}, graphFieldRules: {msg(map[int][]any{ruleFieldCallerData: {invoke}})}})
	}
	ref := r.graph(local(200001, 200001))
	if r.graph(local(200002, 200002)) != ref || r.graph(local(200001, 200002)) == ref {
		t.Fatal("anonymous return identity")
	}
}

func TestReplayEnumAndPartial(t *testing.T) {
	r := replayIndex{types: GenMaps{TypeByID: map[uint64]string{12: "Weather", 21: "One", 22: "Two"}, EnumByTID: map[uint64]EnumInfo{12: {Name: "Weather", Rev: map[uint64]string{1: "Sunny", 2: "Rain"}}}}, props: map[uint64]string{51: "One.Arg0", 52: "Two.Arg0"}}
	val := &Msg{V: map[int][]any{varValueFieldIntValue: {uint64(1)}}}
	variable := &Msg{V: map[int][]any{varDefFieldTypeID: {uint64(12)}, varDefFieldName: {"today"}, varDefFieldValue: {val}}}
	g := &Msg{V: map[int][]any{graphFieldVariables: {variable}}}
	old := r.graph(g)
	val.V[varValueFieldIntValue][0] = uint64(2)
	if r.graph(g) == old {
		t.Fatal("enum change missed")
	}
	manifest := func(owner string, p float64) string {
		entry := map[string]any{"PartialPropItems": map[string]any{owner: []any{p}}}
		return r.manifest(t, map[string]any{"ScriptDepend": map[string]any{"id": entry}})["dep/id"]
	}
	if manifest("21", 51) == manifest("22", 51) || manifest("21", 51) == manifest("21", 52) {
		t.Fatal("partial owner or declaration lost")
	}
}
