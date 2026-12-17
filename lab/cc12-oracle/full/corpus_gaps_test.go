package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"craftland/internal/generation"
	"craftland/lab/cc12-oracle/full/wire"
)

type tallyEntry struct {
	name  string
	count int
}

func mostFrequent(counts map[string]int, limit int) []tallyEntry {
	var rows []tallyEntry
	for name, n := range counts {
		if n > 0 {
			rows = append(rows, tallyEntry{name, n})
		}
	}
	slices.SortFunc(rows, func(a, b tallyEntry) int {
		if n := cmp.Compare(b.count, a.count); n != 0 {
			return n
		}
		return strings.Compare(a.name, b.name)
	})
	return rows[:min(len(rows), limit)]
}

func reportCorpusGaps(t *testing.T, b *labBundle, stock, got map[string]*wire.Msg, stockManifest scriptManifest, before, after dependencyIndex, stockIDs bindings, roles map[uint64]operandRole) {
	t.Helper()
	diagnostics := map[string]int{}
	samples := map[string][]string{}
	for _, raw := range slices.Sorted(maps.Keys(b.diagnostics)) {
		_, reason, ok := strings.Cut(raw, ":")
		if !ok {
			reason = raw
		}
		// Keep source text and argument values out of the summary.
		kind, _, _ := strings.Cut(reason, ":")
		if strings.ContainsAny(kind, "(){}<>=.,") || len(kind) > 50 {
			kind = "unresolved syntax or type"
		}
		diagnostics[kind]++
		if len(samples[kind]) < 5 {
			samples[kind] = append(samples[kind], raw)
		}
	}
	missingCalls := map[string]int{}
	missingBodyRoots := map[string]int{}
	initializerGaps := map[string]int{}
	var initializerSites []string
	callerReturns := map[string]int{}
	callerFields := map[string]int{}
	callerFieldSites := map[string]string{}
	detailSites := os.Getenv("FC_PHASE3_GAP_SITES") == "1"
	beforeKeys := canonicalizer{ids: stockIDs, roles: roles}
	afterKeys := canonicalizer{ids: b.bindings, roles: roles}
	listeners := map[string]int{}
	for _, path := range slices.Sorted(maps.Keys(stock)) {
		g := stock[path]
		if got[path] == nil {
			continue
		}
		beforeCalls, afterCalls := callInventory(g), callInventory(got[path])
		reportGraphStructure(g, got[path], stockIDs, b.bindings, missingBodyRoots, initializerGaps, &initializerSites)
		reportCallerReturns(g, got[path], stockIDs, b.bindings, callerReturns)
		if detailSites {
			reportBoundCallerFields(g, got[path], beforeKeys, afterKeys, callerFields, callerFieldSites)
		}
		gotRules := listenerRules(got[path])
		for name, id := range listenerRules(g) {
			actual, ok := gotRules[name]
			if !ok {
				listeners["missing "+name]++
			} else if id != actual {
				expected, actualName := stockIDs[eventSpace][id], b.bindings[eventSpace][actual]
				if expected == "" || expected != actualName {
					listeners["different "+name]++
				}
			}
		}
		for k, n := range beforeCalls {
			if n > afterCalls[k] {
				missingCalls[k] += n - afterCalls[k]
			}
		}
	}
	missingProps := map[string]int{}
	missingWire := map[string]int{}
	wireStock, wireBoth := 0, 0
	for _, gid := range slices.Sorted(maps.Keys(stockManifest.GraphID2Path)) {
		path := stockManifest.GraphID2Path[gid]
		if got[sourcePath(path)] == nil {
			continue
		}
		a, okA := namedProps(stockManifest.ScriptDepend[gid].PartialPropItems, before)
		z, okZ := namedProps(b.manifest.ScriptDepend[gid].PartialPropItems, after)
		if !okA || !okZ {
			continue
		}
		for _, name := range a {
			sites := propertySites(stock[sourcePath(path)], before, name, b.editor)
			if len(sites) != 0 {
				wireStock++
				if len(propertySites(got[sourcePath(path)], after, name, b.editor)) != 0 {
					wireBoth++
				} else {
					missingWire[name]++
					t.Logf("missing property operand in wire: %s %s stock sites %v", sourcePath(path), name, sites)
				}
			}
			if !slices.Contains(z, name) {
				missingProps[name]++
				t.Logf("missing property edge: %s %s stock sites %v", sourcePath(path), name,
					sites)
			}
		}
	}
	t.Logf("diagnostic families: %v", mostFrequent(diagnostics, 10))
	if detailSites {
		for _, row := range mostFrequent(diagnostics, 12) {
			t.Logf("first %s sites: %v", row.name, samples[row.name])
		}
		for _, row := range mostFrequent(callerFields, 16) {
			t.Logf("bound caller difference: %s (%d) at %s", row.name, row.count, callerFieldSites[row.name])
		}
	}
	t.Logf("stock caller deficits in comparable graphs: %v", mostFrequent(missingCalls, 12))
	t.Logf("missing body roots in aligned caller trees: %v", mostFrequent(missingBodyRoots, 20))
	t.Logf("graph initializer differences by declared wire type and shape: %v", mostFrequent(initializerGaps, 20))
	if len(initializerSites) != 0 {
		t.Logf("first differing initializer declaration sites: %v", initializerSites)
	}
	t.Logf("caller return differences by opcode and type: %v", mostFrequent(callerReturns, 18))
	t.Logf("listener identity differences: %v", mostFrequent(listeners, 18))
	t.Logf("missing owner.property edges in comparable graphs: %v", mostFrequent(missingProps, 10))
	t.Logf("stock property edges also present in candidate wire: %d/%d gaps=%v", wireBoth, wireStock, mostFrequent(missingWire, 12))
	sections, identities := dependencyGapCounts(t, stockManifest, b.manifest, before, after, stockIDs, b.bindings)
	t.Logf("dependency sections differing by graph: %v", mostFrequent(sections, 10))
	for _, space := range []string{"component", "event", "enum"} {
		t.Logf("%s dependency differences by identity: %v", space, mostFrequent(identities[space], 12))
	}
	t.Logf("resource value deficit by enum ID: %v", mostFrequent(resourceGapCounts(stockManifest.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs), 20))
}

type callerSite struct {
	pos, name string
	op        uint64
}

func enclosingCallerSite(f *wire.Msg) callerSite {
	op, _ := wire.MsgVar(f, wire.FuncCallerFieldType)
	return callerSite{wire.MsgStr(f, wire.FuncCallerFieldID), wire.MsgStr(f, wire.FuncCallerFieldName), op}
}

func normalizedOperandID(ids bindings, space idSpace, id uint64) string {
	if name := ids[space][id]; name != "" {
		return name
	}
	return fmt.Sprintf("%d", int64(id))
}

// Count the first missing node of each body subtree. Children of an absent
// control block are downstream symptoms, even if they dominate opcode counts.
func reportGraphStructure(before, after *wire.Msg, beforeIDs, afterIDs bindings, roots, defaults map[string]int, initializerSites *[]string) {
	var countBodies func([]*wire.Msg, []*wire.Msg, bool)
	countBodies = func(from, to []*wire.Msg, countUnmatched bool) {
		sites := make(map[callerSite][]*wire.Msg, len(to))
		for _, f := range to {
			k := enclosingCallerSite(f)
			sites[k] = append(sites[k], f)
		}
		for _, f := range from {
			k := enclosingCallerSite(f)
			candidates := sites[k]
			if len(candidates) == 0 {
				if countUnmatched {
					roots[k.name]++
				}
				continue
			}
			sites[k] = candidates[1:]
			countBodies(wire.MsgList(f, wire.FuncCallerFieldSubCallerData),
				wire.MsgList(candidates[0], wire.FuncCallerFieldSubCallerData), true)
		}
	}
	countBodies(wire.MsgList(before, wire.GraphFieldFunctions), wire.MsgList(after, wire.GraphFieldFunctions), false)
	afterRules := map[string]*wire.Msg{}
	for _, rule := range wire.MsgList(after, wire.GraphFieldRules) {
		id, _ := wire.MsgVar(rule, wire.RuleFieldEventType)
		afterRules[normalizedOperandID(afterIDs, eventSpace, id)] = rule
	}
	for _, rule := range wire.MsgList(before, wire.GraphFieldRules) {
		id, _ := wire.MsgVar(rule, wire.RuleFieldEventType)
		if next := afterRules[normalizedOperandID(beforeIDs, eventSpace, id)]; next != nil {
			countBodies(wire.MsgList(rule, wire.RuleFieldCallerData), wire.MsgList(next, wire.RuleFieldCallerData), false)
		}
	}
	fields := map[string]*wire.Msg{}
	for _, f := range wire.MsgList(after, wire.GraphFieldVariables) {
		fields[wire.MsgStr(f, wire.VarDefFieldID)] = f
	}
	describe := func(v *wire.Msg) string {
		if v == nil {
			return "absent"
		}
		keys := make([]int, 0, len(v.V))
		for field := range v.V {
			keys = append(keys, field)
		}
		slices.Sort(keys)
		return fmt.Sprint(keys)
	}
	for _, f := range wire.MsgList(before, wire.GraphFieldVariables) {
		g := fields[wire.MsgStr(f, wire.VarDefFieldID)]
		if g == nil {
			continue
		}
		a, z := wire.MsgFirst(f, wire.VarDefFieldValue), wire.MsgFirst(g, wire.VarDefFieldValue)
		want, _ := (canonicalizer{ids: beforeIDs}).key(a, "VarValue", "")
		got, _ := (canonicalizer{ids: afterIDs}).key(z, "VarValue", "")
		if !bytes.Equal(want, got) {
			id, _ := wire.MsgVar(f, wire.VarDefFieldTypeID)
			defaults[fmt.Sprintf("%s stock=%s candidate=%s", normalizedOperandID(beforeIDs, typeSpace, id), describe(a), describe(z))]++
			if len(*initializerSites) < 12 {
				*initializerSites = append(*initializerSites, wire.MsgStr(f, wire.VarDefFieldID))
			}
		}
	}
}

func reportCallerReturns(before, after *wire.Msg, beforeIDs, afterIDs bindings, report map[string]int) {
	describe := func(f *wire.Msg, ids bindings) string {
		id, found := wire.MsgVar(f, wire.FuncCallerFieldReturnType)
		if !found {
			return "(absent)"
		}
		return normalizedOperandID(ids, typeSpace, id)
	}
	left, right := uniqueCallers(before), uniqueCallers(after)
	for site, a := range left {
		if b := right[site]; a != nil && b != nil {
			x, y := describe(a, beforeIDs), describe(b, afterIDs)
			if x != y {
				report[fmt.Sprintf("%d %s stock=%s candidate=%s", site.op, site.name, x, y)]++
			}
		}
	}
}

func uniqueCallers(graph *wire.Msg) map[callerSite]*wire.Msg {
	sites := map[callerSite]*wire.Msg{}
	_ = walkCallers(graph, "Graph", func(f *wire.Msg) error {
		key := enclosingCallerSite(f)
		if _, duplicate := sites[key]; duplicate {
			sites[key] = nil
		} else {
			sites[key] = f
		}
		return nil
	})
	return sites
}

// Report matched sites independently of the size of their child statement
// lists, so a repeated operand layout difference can be isolated.
func reportBoundCallerFields(stock, got *wire.Msg, before, after canonicalizer, counts map[string]int, examples map[string]string) {
	shallow := func(f *wire.Msg) *wire.Msg {
		v := maps.Clone(f.V)
		delete(v, wire.FuncCallerFieldSubCallerData)
		return &wire.Msg{V: v, U: f.U}
	}
	right := uniqueCallers(got)
	for site, f := range uniqueCallers(stock) {
		g := right[site]
		if f == nil || g == nil {
			continue
		}
		a, aErr := before.key(shallow(f), "FuncCaller", "")
		b, bErr := after.key(shallow(g), "FuncCaller", "")
		if aErr != nil || bErr != nil || bytes.Equal(a, b) {
			continue
		}
		kind := site.name + " " + firstCanonicalDifference(a, b, "FuncCaller")
		if site.op == opGetLocalVarByIndex || site.name == "Invoke SetLocalVarByIndex" {
			slot := func(m *wire.Msg) uint64 {
				id, _ := wire.MsgVar(wire.MsgFirst(m, wire.FuncCallerFieldParams), 5)
				return id
			}
			if x, y := slot(f), slot(g); x != y {
				kind += fmt.Sprintf(" (slot delta %+d)", int64(y)-int64(x))
			}
		}
		counts[kind]++
		if pos := examples[kind]; pos == "" || site.pos < pos {
			examples[kind] = site.pos
		}
	}
}

func listenerRules(g *wire.Msg) map[string]uint64 {
	out := map[string]uint64{}
	for _, r := range wire.MsgList(g, wire.GraphFieldRules) {
		call := wire.MsgFirst(r, wire.RuleFieldCallerData)
		name := wire.MsgStr(call, wire.FuncCallerFieldName)
		id, _ := wire.MsgVar(r, wire.RuleFieldEventType)
		out[name] = id
	}
	return out
}

func propertySites(graph *wire.Msg, deps dependencyIndex, property string, e *editorSnapshot) []string {
	roles := profileOperandRoles(e.profile)
	var sites []string
	_ = walkCallers(graph, "Graph", func(f *wire.Msg) error {
		name := strings.TrimPrefix(wire.MsgStr(f, wire.FuncCallerFieldName), "Invoke ")
		role, ok := roles[name]
		if !ok || role.Space != "prop" {
			return nil
		}
		args := wire.MsgList(f, wire.FuncCallerFieldParams)
		if role.Position >= len(args) {
			return nil
		}
		id, _ := wire.MsgVar(args[role.Position], wire.VarValueFieldInt64Value)
		p := deps.props[id]
		if p.ownerName+"."+p.name == property {
			pos := wire.MsgStr(f, wire.FuncCallerFieldID)
			last := strings.LastIndex(pos, ".fcg:")
			if last != -1 {
				pos = pos[last+len(".fcg:"):]
			}
			sites = append(sites, pos)
		}
		return nil
	})
	slices.Sort(sites)
	return slices.Compact(sites)
}

// Inspect the same canonical messages that the parity gate compared. A field
// group describes the first divergence in each graph, independent of raw IDs.
func firstCanonicalDifference(stock, candidate json.RawMessage, schema string) string {
	return canonicalDifference(stock, candidate, schema, false)
}

func canonicalDifference(stock, candidate json.RawMessage, schema string, locate bool) string {
	type canonicalMessage struct {
		Fields  map[int][]json.RawMessage
		Unknown []byte
	}
	var a, b canonicalMessage
	if json.Unmarshal(stock, &a) != nil || json.Unmarshal(candidate, &b) != nil {
		return schema + " invalid canonical form"
	}
	explain := func(reason string) string {
		if !locate || schema != "FuncCaller" {
			return reason
		}
		name := func(x canonicalMessage, field int) string {
			if vs := x.Fields[field]; len(vs) > 0 {
				var value string
				_ = json.Unmarshal(vs[0], &value)
				return value
			}
			return ""
		}
		return fmt.Sprintf("%s at %s (%s / %s)", reason, name(a, wire.FuncCallerFieldID),
			name(a, wire.FuncCallerFieldName), name(b, wire.FuncCallerFieldName))
	}
	var fieldIDs []int
	for id := range a.Fields {
		fieldIDs = append(fieldIDs, id)
	}
	for id := range b.Fields {
		if _, exists := a.Fields[id]; !exists {
			fieldIDs = append(fieldIDs, id)
		}
	}
	slices.Sort(fieldIDs)
	for _, id := range fieldIDs {
		x, y := a.Fields[id], b.Fields[id]
		field := fmt.Sprintf("%s.%d", schema, id)
		if len(x) != len(y) {
			return explain(field + " cardinality")
		}
		for i := range x {
			if bytes.Equal(x[i], y[i]) {
				continue
			}
			if sub := wire.Schemas[schema][id].Sub; sub != "" {
				return explain(canonicalDifference(x[i], y[i], sub, locate))
			}
			if locate && len(x[i]) <= 140 && len(y[i]) <= 140 {
				return explain(fmt.Sprintf("%s value (stock %s, emitter %s)", field, x[i], y[i]))
			}
			return explain(field + " value")
		}
	}
	return schema + " unknown wire data"
}

func dependencyGapCounts(t *testing.T, stock, candidate scriptManifest, before, after dependencyIndex, stockIDs, candidateIDs bindings) (map[string]int, map[string]map[string]int) {
	t.Helper()
	counts := map[string]int{}
	identities := map[string]map[string]int{"component": {}, "event": {}, "enum": {}}
	sites := 0
	rows := map[string]dependencyRow{}
	for id, row := range candidate.ScriptDepend {
		rows[sourcePath(generation.BlobSourcePath(id))] = row
	}
	for _, id := range slices.Sorted(maps.Keys(stock.ScriptDepend)) {
		want := stock.ScriptDepend[id]
		path := sourcePath(generation.BlobSourcePath(id))
		got, exists := rows[path]
		if !exists {
			counts["missing row"]++
		}
		delete(rows, path)
		a, aOK := canonicalDependencyRow(want, before, stockIDs)
		b, bOK := canonicalDependencyRow(got, after, candidateIDs)
		if !aOK || !bOK {
			counts["unproved identity"]++
			continue
		}
		for _, group := range []struct {
			name string
			a, b []string
		}{
			{"script", a.scripts, b.scripts}, {"component", a.componentTypes, b.componentTypes},
			{"owner.property", a.props, b.props}, {"enum", a.enums, b.enums}, {"event", a.events, b.events},
		} {
			if !slices.Equal(group.a, group.b) {
				counts[group.name]++
				if names := identities[group.name]; names != nil {
					for _, name := range group.a {
						if !slices.Contains(group.b, name) {
							names["missing "+name]++
							if sites < 20 {
								t.Logf("dependency site: %s missing %s %s", path, group.name, name)
								sites++
							}
						}
					}
					for _, name := range group.b {
						if !slices.Contains(group.a, name) {
							names["extra "+name]++
							if sites < 20 {
								t.Logf("dependency site: %s extra %s %s", path, group.name, name)
								sites++
							}
						}
					}
				}
			}
		}
	}
	counts["extra row"] = len(rows)
	return counts, identities
}

func resourceGapCounts(stock, candidate map[string]json.RawMessage) map[string]int {
	counts := map[string]int{}
	countMissing := func(side string, a, b map[string]json.RawMessage) {
		for id, raw := range a {
			want := elementValueKeys(raw)
			if want == nil {
				counts[side+" invalid enum "+id]++
				continue
			}
			got := elementValueKeys(b[id])
			if b[id] != nil && got == nil {
				counts["invalid comparison enum "+id]++
				continue
			}
			available := map[string]int{}
			for _, v := range got {
				available[v]++
			}
			for _, v := range want {
				if available[v] == 0 {
					counts[side+" enum "+id]++
				} else {
					available[v]--
				}
			}
		}
	}
	countMissing("missing", stock, candidate)
	countMissing("extra", candidate, stock)
	return counts
}

func callInventory(g *wire.Msg) map[string]int {
	counts := map[string]int{}
	var walk func(*wire.Msg, string)
	walk = func(m *wire.Msg, schema string) {
		if m == nil {
			return
		}
		if schema == "FuncCaller" {
			name := wire.MsgStr(m, wire.FuncCallerFieldName)
			if strings.HasPrefix(name, "Invoke ") {
				counts[name]++
			}
		}
		for n, vs := range m.V {
			spec := wire.Schemas[schema][n]
			for _, v := range vs {
				if sub, ok := v.(*wire.Msg); ok {
					walk(sub, spec.Sub)
				}
			}
		}
	}
	walk(g, "Graph")
	return counts
}
