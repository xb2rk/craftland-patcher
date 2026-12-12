package main

import (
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
