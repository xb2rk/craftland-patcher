package wrapper

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// refindex: reverse member-reference index over a compiled generation,
// built from the prev snapshot's blobs. Full-incremental serving
// (delete/rename members) is only safe when no UNCHANGED graph still
// references the deleted/renamed member — otherwise the served stale
// blob would pair with output that no longer defines the member.
//
// Evidence base (2026-12-12 probes): compiled graph blobs embed the
// defining member's position ID ("Assets/<path>.fcg:<line>:<col>") at
// every cross-graph reference site (verified on PVZ:
// Client_ZombieVisual's blob contains
// "Assets/Scripts/Data/Client_SpecialStudioData.fcg:75:7" for
// GetEffectKey). References may also hide in schema-less blob fields
// (Msg.U raw bytes), so collection scans every string value and raw
// field payload for the member-ID shape, not just known fields.

var memberIDPattern = regexp.MustCompile(`[A-Za-z0-9_./\-]+\.fcg:\d+:\d+`)

// Position IDs move even when the interface has exactly the same names.
// Use the compiler's actual IDs, never an estimated source-line offset.
type memberMove struct{ name, target string }

func recordMemberMoves(prev, next *Msg, moves map[string]memberMove) bool {
	for _, field := range []int{graphFieldFunctions, graphFieldVariables} {
		byKey := map[string]string{}
		for _, member := range msgList(next, field) {
			id := msgStr(member, 1)
			key := normMemberID(id) + "|" + msgStr(member, 2)
			if _, dup := byKey[key]; dup {
				return false
			}
			byKey[key] = id
		}
		for _, member := range msgList(prev, field) {
			id := msgStr(member, 1)
			to, ok := byKey[normMemberID(id)+"|"+msgStr(member, 2)]
			if !ok || id == to {
				continue
			}
			if id == "" || memberIDPattern.FindString(id) != id || memberIDPattern.FindString(to) != to {
				return false
			}
			if _, exists := moves[id]; exists {
				return false
			}
			move := memberMove{target: to}
			if field == graphFieldFunctions {
				move.name = msgStr(member, 2)
			}
			moves[id] = move
		}
	}
	return true
}

func moveCallerRefs(m *Msg, schema string, moves map[string]memberMove) (int, bool) {
	count := 0
	for field, values := range m.V {
		for i, v := range values {
			switch x := v.(type) {
			case *Msg:
				// Compiler v119 emits the function's position ID in the
				// third argument of "Invoke <name>". Never edit literals.
				if schema == "FuncCaller" && field == funcCallerFieldParams && i == 2 {
					if move, ok := moves[msgStr(x, varValueFieldStringValue)]; ok {
						if move.name == "" || msgStr(m, funcCallerFieldName) != "Invoke "+move.name || len(x.V[varValueFieldStringValue]) != 1 {
							return 0, false
						}
						x.V[varValueFieldStringValue][0] = move.target
						count++
					}
				}
				n, ok := moveCallerRefs(x, Schemas[schema][field].Sub, moves)
				if !ok {
					return 0, false
				}
				count += n
			}
		}
	}
	return count, true
}

// Only rewrite callers in the private merged copy. Any unmatched raw
// occurrence (including opaque fields or literals) blocks the merge.
func refreshCallers(dir string, paths map[string]string, changed map[string]bool, moves map[string]memberMove) (int, bool) {
	if len(moves) == 0 {
		return 0, true
	}
	total := 0
	prefixes := map[string]bool{}
	for id := range moves {
		prefixes[normMemberID(id)+":"] = true
	}
	for gid, rel := range paths {
		if !strings.HasSuffix(rel, ".fcg") || changed[gid] {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			return 0, false
		}
		path := filepath.Join(dir, gid)
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, false
		}
		found := false
		for prefix := range prefixes {
			if bytes.Contains(raw, []byte(prefix)) {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		expected := 0
		for id := range moves {
			expected += bytes.Count(raw, []byte(id))
		}
		if expected == 0 {
			continue
		}
		g := decodeMsg(unwrapBlob(raw), "Graph")
		n, ok := moveCallerRefs(g, "Graph", moves)
		if !ok || n != expected || hasUnknownFields(g) {
			return 0, false
		}
		if err := os.WriteFile(path, wrapBlob(encodeMsg(g, "Graph")), 0644); err != nil {
			return 0, false
		}
		total += n
	}
	return total, true
}

// collectMemberRefs returns every member-ID-shaped string embedded in
// the graph message tree (definition IDs of its own members plus
// references to other graphs' members).
func collectMemberRefs(g *Msg) map[string]bool {
	out := map[string]bool{}
	var walk func(m *Msg)
	scan := func(s string) {
		for _, id := range memberIDPattern.FindAllString(s, -1) {
			out[id] = true
		}
	}
	walk = func(m *Msg) {
		if m == nil {
			return
		}
		for _, vals := range m.V {
			for _, v := range vals {
				switch t := v.(type) {
				case string:
					scan(t)
				case *Msg:
					walk(t)
				}
			}
		}
		for _, u := range m.U {
			scan(string(u.Data))
		}
	}
	walk(g)
	return out
}

// buildMemberReferenceIndex maps raw member ID -> set of graph rel
// paths (slash form, no "./" prefix) whose prev blob references it.
// Graphs whose blob cannot be found/decoded are skipped (their
// references are then unknown — callers treat missing entries as
// "no references", which is only safe because blob-missing is
// already a hard fallback elsewhere in the merge gates).
func buildMemberReferenceIndex(compiledDir string, g2p map[string]string) map[string]map[string]bool {
	index := map[string]map[string]bool{}
	for _, rel := range g2p {
		p := findBlobKind(compiledDir, rel, false)
		if p == "" {
			continue
		}
		g := decodeMsg(unwrapBlob(readFileBytes(p)), "Graph")
		relSlash := strings.TrimPrefix(rel, "./")
		for rawID := range collectMemberRefs(g) {
			if index[rawID] == nil {
				index[rawID] = map[string]bool{}
			}
			index[rawID][relSlash] = true
		}
	}
	return index
}

// danglingDeltaRefs reports the first DELETED member (by raw ID)
// still referenced from a graph outside the changed set, as
// "<rawID> <- <referrerRel>", and counts external referrer graphs
// for renamed members.
//
// Renames are not blocked: differential probes (2026-12-13) proved
// referrer blobs embed the defining member's position ID verbatim
// and a rename changes only the carried name string — the ID (and
// therefore runtime resolution) is untouched. The count is recorded
// in shadow detail so live-trial data can confirm or refute this.
func danglingDeltaRefs(index map[string]map[string]bool, d interfaceDelta, changedRelSet map[string]bool) (string, bool, int) {
	blockedIDs := append(append([]string{}, d.deletedRawIDs...), d.driftedPrevRawIDs...)
	for _, rt := range d.retypes {
		blockedIDs = append(blockedIDs, rt.RawID)
	}
	for _, rawID := range blockedIDs {
		for referrer := range index[rawID] {
			if !changedRelSet[referrer] {
				return rawID + " <- " + referrer, true, 0
			}
		}
	}
	externalRenames := 0
	for _, rawID := range d.renamedRawIDs {
		for referrer := range index[rawID] {
			if !changedRelSet[referrer] {
				externalRenames++
			}
		}
	}
	return "", false, externalRenames
}
