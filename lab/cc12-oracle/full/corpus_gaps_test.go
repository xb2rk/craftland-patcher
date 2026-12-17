package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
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

func reportCorpusGaps(t *testing.T, b *labBundle, stock, got map[string]*wire.Msg, stockManifest scriptManifest, before, after dependencyIndex, stockIDs bindings) {
	t.Helper()
	diagnostics := map[string]int{}
	for raw := range b.diagnostics {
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
	}
	missingCalls := map[string]int{}
	for path, g := range stock {
		if got[path] == nil {
			continue
		}
		a, b := callInventory(g), callInventory(got[path])
		for k, n := range a {
			if n > b[k] {
				missingCalls[k] += n - b[k]
			}
		}
	}
	missingProps := map[string]int{}
	for gid, path := range stockManifest.GraphID2Path {
		if got[sourcePath(path)] == nil {
			continue
		}
		a, okA := namedProps(stockManifest.ScriptDepend[gid].PartialPropItems, before)
		z, okZ := namedProps(b.manifest.ScriptDepend[gid].PartialPropItems, after)
		if !okA || !okZ {
			continue
		}
		for _, name := range a {
			if !slices.Contains(z, name) {
				missingProps[name]++
			}
		}
	}
	t.Logf("diagnostic families: %v", mostFrequent(diagnostics, 10))
	t.Logf("stock caller deficits in comparable graphs: %v", mostFrequent(missingCalls, 12))
	t.Logf("missing owner.property edges in comparable graphs: %v", mostFrequent(missingProps, 10))
	t.Logf("dependency sections differing by graph: %v", mostFrequent(dependencyGapCounts(stockManifest, b.manifest, before, after, stockIDs, b.bindings), 10))
	t.Logf("resource value deficit by enum ID: %v", mostFrequent(resourceGapCounts(stockManifest.ElementEnumValueIDs, b.manifest.ElementEnumValueIDs), 20))
}

// Inspect the same canonical messages that the parity gate compared. A field
// group describes the first divergence in each graph, independent of raw IDs.
func firstCanonicalDifference(stock, candidate json.RawMessage, schema string) string {
	type canonicalMessage struct {
		Fields  map[int][]json.RawMessage
		Unknown []byte
	}
	var a, b canonicalMessage
	if json.Unmarshal(stock, &a) != nil || json.Unmarshal(candidate, &b) != nil {
		return schema + " invalid canonical form"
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
			return field + " cardinality"
		}
		for i := range x {
			if bytes.Equal(x[i], y[i]) {
				continue
			}
			if sub := wire.Schemas[schema][id].Sub; sub != "" {
				return firstCanonicalDifference(x[i], y[i], sub)
			}
			return field + " value"
		}
	}
	return schema + " unknown wire data"
}

func dependencyGapCounts(stock, candidate scriptManifest, before, after dependencyIndex, stockIDs, candidateIDs bindings) map[string]int {
	counts := map[string]int{}
	rows := map[string]dependencyRow{}
	for id, row := range candidate.ScriptDepend {
		rows[sourcePath(generation.BlobSourcePath(id))] = row
	}
	for id, want := range stock.ScriptDepend {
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
			}
		}
	}
	counts["extra row"] = len(rows)
	return counts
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
