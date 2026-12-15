package merge

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"craftland/internal/compwire"
	"craftland/internal/generation"
	"craftland/internal/pathutil"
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
// (compwire.Msg.U raw bytes), so collection scans every string value and raw
// field payload for the member-ID shape, not just known fields.

var memberIDPattern = regexp.MustCompile(`[A-Za-z0-9_./\-]+\.fcg:\d+:\d+`)

// Position IDs move even when the interface has exactly the same names.
// Use the compiler's actual IDs, never an estimated source-line offset.
type memberMove struct{ name, target string }

func recordMemberMoves(prev, next *compwire.Msg, moves map[string]memberMove) bool {
	for _, field := range []int{compwire.GraphFieldFunctions, compwire.GraphFieldVariables} {
		byKey := map[string]string{}
		for _, member := range compwire.MsgList(next, field) {
			id := compwire.MsgStr(member, 1)
			key := normMemberID(id) + "|" + compwire.MsgStr(member, 2)
			if _, dup := byKey[key]; dup {
				return false
			}
			byKey[key] = id
		}
		for _, member := range compwire.MsgList(prev, field) {
			id := compwire.MsgStr(member, 1)
			to, ok := byKey[normMemberID(id)+"|"+compwire.MsgStr(member, 2)]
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
			if field == compwire.GraphFieldFunctions {
				move.name = compwire.MsgStr(member, 2)
			}
			moves[id] = move
		}
	}
	return true
}

func moveCallerRefs(m *compwire.Msg, schema string, moves map[string]memberMove) (int, bool) {
	count := 0
	for field, values := range m.V {
		for i, v := range values {
			switch x := v.(type) {
			case *compwire.Msg:
				// Compiler v119 emits the function's position ID in the
				// third argument of "Invoke <name>". Never edit literals.
				if schema == "FuncCaller" && field == compwire.FuncCallerFieldParams && i == 2 {
					if move, ok := moves[compwire.MsgStr(x, compwire.VarValueFieldStringValue)]; ok {
						if move.name == "" || compwire.MsgStr(m, compwire.FuncCallerFieldName) != "Invoke "+move.name || len(x.V[compwire.VarValueFieldStringValue]) != 1 {
							return 0, false
						}
						x.V[compwire.VarValueFieldStringValue][0] = move.target
						count++
					}
				}
				n, ok := moveCallerRefs(x, compwire.Schemas[schema][field].Sub, moves)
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
func refreshCallers(dir string, paths map[string]string, changed map[string]bool, moves map[string]memberMove, files map[string][]byte) (int, bool) {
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
		g := compwire.DecodeMsg(compwire.UnwrapBlob(raw), "Graph")
		n, ok := moveCallerRefs(g, "Graph", moves)
		if !ok || n != expected || generation.HasUnknownFields(g) {
			return 0, false
		}
		files[gid] = compwire.WrapBlob(compwire.EncodeMsg(g, "Graph"))
		total += n
	}
	return total, true
}

// collectMemberRefs returns every member-ID-shaped string embedded in
// the graph message tree (definition IDs of its own members plus
// references to other graphs' members).
func collectMemberRefs(g *compwire.Msg) map[string]bool {
	out := map[string]bool{}
	var walk func(m *compwire.Msg)
	scan := func(s string) {
		for _, id := range memberIDPattern.FindAllString(s, -1) {
			out[id] = true
		}
	}
	walk = func(m *compwire.Msg) {
		if m == nil {
			return
		}
		for _, vals := range m.V {
			for _, v := range vals {
				switch t := v.(type) {
				case string:
					scan(t)
				case *compwire.Msg:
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
		p := generation.FindBlobKind(compiledDir, rel, false)
		if p == "" {
			continue
		}
		g := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(p)), "Graph")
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
