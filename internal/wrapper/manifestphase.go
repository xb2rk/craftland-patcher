// manifestphase: ScriptDepend manifest-rewrite phase of mergeFromIso,
// including resource-key enums emitted only in EditorGenSymbol.json.

package wrapper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Resource graph keys can be absent from the compiler TypeMap. Only
// empty EResKey declarations with a unique positive ID and name qualify.
func resourceKeyIDs(dir string) map[uint64]string {
	var doc struct {
		FileSpaces []struct {
			Path   string
			Symbol struct {
				Enums []struct {
					Name  string
					ID    int64
					Items []json.RawMessage
				}
			}
		}
	}
	if json.Unmarshal(readFileBytes(filepath.Join(dir, editorGenSymbolName)), &doc) != nil {
		return nil
	}
	ids := map[uint64]string{}
	names := map[string]int{}
	counts := map[uint64]int{}
	for _, fs := range doc.FileSpaces {
		for _, e := range fs.Symbol.Enums {
			if e.ID <= 0 {
				continue
			}
			id := uint64(e.ID)
			counts[id]++
			names[e.Name]++
			if fs.Path == "EditorGenLib.fcc" && strings.HasPrefix(e.Name, "EResKey") && len(e.Name) > len("EResKey") && e.Items != nil && len(e.Items) == 0 {
				ids[id] = e.Name
			}
		}
	}
	for id, name := range ids {
		if counts[id] != 1 || names[name] != 1 {
			delete(ids, id)
		}
	}
	return ids
}

// Accept only additional edges to existing, unchanged asset graphs.
// Keep the compiler's order and multiplicity. Never infer a new graph ID.
func appendedDependencies(gid string, before, after any, prev, iso map[string]any, changed map[string]bool) bool {
	a, okA := before.([]any)
	b, okB := after.([]any)
	if !okA || !okB || len(b) <= len(a) {
		return false
	}
	left := map[string]int{}
	for _, v := range a {
		s, ok := v.(string)
		if !ok || s == "" {
			return false
		}
		left[s]++
	}
	oldPaths, newPaths := graphID2Path(prev), graphID2Path(iso)
	added := map[string]bool{}
	for _, v := range b {
		s, ok := v.(string)
		if !ok {
			return false
		}
		if count, exists := left[s]; exists {
			if count == 0 {
				return false
			}
			left[s]--
			continue
		}
		p := oldPaths[s]
		if s == gid || changed[s] || !strings.HasPrefix(p, "./Assets/") || !strings.HasSuffix(p, ".fcg") || newPaths[s] != p || manifestSD(prev)[s] == nil || manifestSD(iso)[s] == nil {
			return false
		}
		if !added[s] {
			for dep := range closureBFS(prev, []string{s}) {
				if dep == gid || changed[dep] {
					return false
				}
			}
			added[s] = true
		}
	}
	for _, n := range left {
		if n != 0 {
			return false
		}
	}
	return len(added) > 0
}

// manifestPhaseCtx carries the mergeFromIso locals the manifest phase needs.
type manifestPhaseCtx struct {
	prevManifest  map[string]any
	isoManifest   map[string]any
	changedGIDSet map[string]bool
	added         []string
	isoCompiled   string
	prevCompiled  string
	mergedDir     string
	mapsI         GenMaps
	mapsP         GenMaps
	flat          flatMaps
	prevEventByID map[uint64]string
	isoEventByID  map[uint64]string
}

// run executes the manifest phase. It returns ("", nameMapped) on
// success or (verdict, nameMappedSoFar) on the first gate failure;
// the caller maps a non-empty verdict through its fail closure.
func (c *manifestPhaseCtx) run() (string, int) {
	idx := c.buildManifestIndexes()
	prevNameToID, prevNameAmbiguous := idx.prevNameToID, idx.prevNameAmbiguous
	prevEventNameToID, prevEventAmbiguous := idx.prevEventNameToID, idx.prevEventAmbiguous
	isoPropByID, prevPropByID := idx.isoPropByID, idx.prevPropByID
	prevPropNameToID, prevPropAmbiguous := idx.prevPropNameToID, idx.prevPropAmbiguous
	_ = prevPropByID
	nameMapped := 0
	// Manifest: keep the snapshot's, except changed graphs' ScriptDepend
	// entries. Every ID-bearing field of those entries must remap from the
	// isolated generation into the snapshot generation and still describe
	// the same set of items; any doubt falls back to a full compile.
	manifestCopyBytes, errMC := json.Marshal(c.prevManifest)
	if errMC != nil {
		return verdictFallbackManifestCopy, nameMapped
	}
	var manifestCopy map[string]any
	if err2 := json.Unmarshal(manifestCopyBytes, &manifestCopy); err2 != nil {
		return verdictFallbackManifestCopy, nameMapped
	}
	g2pCopy, _ := manifestCopy["GraphID2Path"].(map[string]any)
	if g2pCopy == nil {
		g2pCopy = map[string]any{}
		manifestCopy["GraphID2Path"] = g2pCopy
	}
	prevSD := manifestSD(manifestCopy)
	isoSD := manifestSD(c.isoManifest)
	if prevSD == nil || isoSD == nil {
		return verdictFallbackManifestShape, nameMapped
	}
	remapTypeID := func(id uint64) (uint64, bool) {
		if mv, ok := c.flat["rtype"][id]; ok {
			return mv, true
		}
		nm, hasName := c.mapsI.TypeByID[id]
		pid, hasPrev := prevNameToID[nm]
		if prevNameAmbiguous || !hasName || !hasPrev {
			return 0, false
		}
		nameMapped++
		return pid, true
	}
	remapEventID := func(id uint64) (uint64, bool) {
		if mv, ok := c.flat["event"][id]; ok {
			return mv, true
		}
		nm, hasName := c.isoEventByID[id]
		pid, hasPrev := prevEventNameToID[nm]
		if prevEventAmbiguous || !hasName || !hasPrev {
			return 0, false
		}
		nameMapped++
		return pid, true
	}
	numList := func(v any) ([]uint64, bool) {
		if v == nil {
			return nil, true
		}
		list, ok := v.([]any)
		if !ok {
			return nil, false
		}
		out := make([]uint64, 0, len(list))
		for _, x := range list {
			f, ok := x.(float64)
			if !ok {
				return nil, false
			}
			out = append(out, uint64(f))
		}
		return out, true
	}
	sortedIDs := func(ids []uint64) string {
		cp := append([]uint64{}, ids...)
		sort.Slice(cp, func(a, b int) bool { return cp[a] < cp[b] })
		parts := make([]string, len(cp))
		for i, x := range cp {
			parts[i] = u64s(x)
		}
		return strings.Join(parts, ",")
	}
	// Read staged symbols, never the mutable editor directory. Restrict
	// this fallback to unchanged IDs in existing dependency lists.
	var isoKeys, prevKeys map[uint64]string
	keysLoaded := false
	remapItems := func(field string, entryP, entryI map[string]any, mode int) bool {
		prevIDs, ok1 := numList(entryP[field])
		isoIDs, ok2 := numList(entryI[field])
		if !ok1 || !ok2 {
			return false
		}
		mapped := make([]uint64, 0, len(isoIDs))
		for _, id := range isoIDs {
			var mv uint64
			var ok bool
			if mode == 0 {
				mv, ok = remapTypeID(id)
				if !ok && c.mapsI.TypeByID[id] == "" && c.mapsP.TypeByID[id] == "" {
					if !keysLoaded {
						isoKeys = resourceKeyIDs(filepath.Join(filepath.Dir(c.isoCompiled), "Temp", "UGCLanguage", editorGenDirName))
						prevKeys = resourceKeyIDs(filepath.Join(filepath.Dir(c.prevCompiled), editorGenDirName))
						keysLoaded = true
					}
					if isoKeys[id] != "" && isoKeys[id] == prevKeys[id] {
						mv, ok = id, true
					}
				}
			} else {
				mv, ok = remapEventID(id)
			}
			if !ok {
				return false
			}
			mapped = append(mapped, mv)
		}
		if sortedIDs(mapped) != sortedIDs(prevIDs) {
			return false
		}
		if entryI[field] == nil {
			entryP[field] = nil
		} else {
			out := make([]any, 0, len(mapped))
			for _, mv := range mapped {
				out = append(out, float64(mv))
			}
			entryP[field] = out
		}
		return true
	}
	for gid := range c.changedGIDSet {
		entryP, hasP := prevSD[gid].(map[string]any)
		entryI, hasI := isoSD[gid].(map[string]any)
		if !hasP && !hasI {
			continue
		}
		if !hasP || !hasI {
			return verdictFallbackManifestEntryMissing, nameMapped
		}
		if !setsEqualAny(entryP["Scripts"], entryI["Scripts"]) {
			if len(c.added) > 0 || !appendedDependencies(gid, entryP["Scripts"], entryI["Scripts"], c.prevManifest, c.isoManifest, c.changedGIDSet) {
				return verdictFallbackManifestScripts, nameMapped
			}
			entryP["Scripts"] = entryI["Scripts"]
		}
		if !remapItems("ComponentItems", entryP, entryI, 0) ||
			!remapItems("EnumItems", entryP, entryI, 0) ||
			!remapItems("EventItems", entryP, entryI, 1) {
			return verdictFallbackManifestItemsChanged, nameMapped
		}
		ppiP, _ := entryP["PartialPropItems"].(map[string]any)
		ppiI, _ := entryI["PartialPropItems"].(map[string]any)
		if len(ppiI) > 0 || len(ppiP) > 0 {
			mappedPPI := map[string]any{}
			okAll := true
			for kStr, vAny := range ppiI {
				kID, err := strconv.ParseUint(kStr, 10, 64)
				if err != nil {
					okAll = false
					break
				}
				mvKey, ok := remapTypeID(kID)
				if !ok {
					okAll = false
					break
				}
				propIDs, ok := numList(vAny)
				if !ok {
					okAll = false
					break
				}
				mappedProps := make([]uint64, 0, len(propIDs))
				for _, pid := range propIDs {
					nm, hasName := isoPropByID[pid]
					ppid, hasPrev := prevPropNameToID[nm]
					if prevPropAmbiguous || !hasName || !hasPrev {
						okAll = false
						break
					}
					mappedProps = append(mappedProps, ppid)
				}
				if !okAll {
					break
				}
				prevProps, ok := numList(ppiP[u64s(mvKey)])
				if !ok || sortedIDs(mappedProps) != sortedIDs(prevProps) {
					okAll = false
					break
				}
				out := make([]any, 0, len(mappedProps))
				for _, x := range mappedProps {
					out = append(out, float64(x))
				}
				mappedPPI[u64s(mvKey)] = out
			}
			if !okAll || len(mappedPPI) != len(ppiP) {
				return verdictFallbackManifestItemsChanged, nameMapped
			}
			entryP["PartialPropItems"] = mappedPPI
		}
	}
	if len(c.added) > 0 {
		addedGidSet := map[string]bool{}
		addedGids := map[string]string{}
		for _, rel := range c.added {
			pi := findBlobKind(c.isoCompiled, rel, false)
			if pi == "" {
				return verdictFallbackManifestEntryMissing, nameMapped
			}
			gid := filepath.Base(pi)
			addedGidSet[gid] = true
			addedGids[rel] = gid
		}
		contractGids := map[string]bool{}
		if entries, err := os.ReadDir(c.prevCompiled); err == nil {
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), extFCCB) {
					contractGids[strings.TrimSuffix(e.Name(), extFCCB)] = true
				}
			}
		}
		for _, rel := range c.added {
			gid := addedGids[rel]
			entryI, hasI := isoSD[gid].(map[string]any)
			if !hasI {
				return verdictFallbackManifestEntryMissing, nameMapped
			}
			newEntry := map[string]any{}
			for field, val := range entryI {
				switch field {
				case "Scripts":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					list, ok := val.([]any)
					if !ok {
						return verdictFallbackManifestShape, nameMapped
					}
					for _, s := range list {
						sg, ok := s.(string)
						if !ok {
							return verdictFallbackManifestShape, nameMapped
						}
						if _, exists := g2pCopy[sg]; !exists && !addedGidSet[sg] && !contractGids[sg] {
							return verdictFallbackManifestScripts, nameMapped
						}
					}
					newEntry[field] = val
				case "ComponentItems", "EnumItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := numList(val)
					if !ok {
						return verdictFallbackManifestShape, nameMapped
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := remapTypeID(id)
						if !ok {
							return verdictFallbackManifestItemsChanged, nameMapped
						}
						out = append(out, float64(mv))
					}
					newEntry[field] = out
				case "EventItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := numList(val)
					if !ok {
						return verdictFallbackManifestShape, nameMapped
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := remapEventID(id)
						if !ok {
							return verdictFallbackManifestItemsChanged, nameMapped
						}
						out = append(out, float64(mv))
					}
					newEntry[field] = out
				case "PartialPropItems":
					ppiI, _ := val.(map[string]any)
					mappedPPI := map[string]any{}
					for kStr, vAny := range ppiI {
						kID, err := strconv.ParseUint(kStr, 10, 64)
						if err != nil {
							return verdictFallbackManifestItemsChanged, nameMapped
						}
						mvKey, ok := remapTypeID(kID)
						if !ok {
							return verdictFallbackManifestItemsChanged, nameMapped
						}
						propIDs, ok := numList(vAny)
						if !ok {
							return verdictFallbackManifestShape, nameMapped
						}
						outProps := make([]any, 0, len(propIDs))
						for _, pid := range propIDs {
							nm, hasName := isoPropByID[pid]
							ppid, hasPrev := prevPropNameToID[nm]
							if prevPropAmbiguous || !hasName || !hasPrev {
								return verdictFallbackManifestItemsChanged, nameMapped
							}
							outProps = append(outProps, float64(ppid))
						}
						mappedPPI[u64s(mvKey)] = outProps
					}
					newEntry[field] = mappedPPI
				default:
					return verdictFallbackManifestShape, nameMapped
				}
			}
			prevSD[gid] = newEntry
			g2pCopy[gid] = "./" + rel
		}
	}
	mergedManifestBytes, err3 := json.Marshal(manifestCopy)
	if err3 != nil {
		return verdictFallbackManifestMarshal, nameMapped
	}
	if err3 := os.WriteFile(filepath.Join(c.mergedDir, scriptManifestName), mergedManifestBytes, 0o644); err3 != nil {
		return verdictFallbackManifestWrite, nameMapped
	}
	return "", nameMapped
}

// manifestIndexes holds the name->ID indexes the manifest phase remaps by.
type manifestIndexes struct {
	prevNameToID       map[string]uint64
	prevNameAmbiguous  bool
	prevEventNameToID  map[string]uint64
	prevEventAmbiguous bool
	isoPropByID        map[uint64]string
	prevPropByID       map[uint64]string
	prevPropNameToID   map[string]uint64
	prevPropAmbiguous  bool
}

// buildManifestIndexes builds the prev-space name indexes (type, event,
// prop) and the iso/prev prop-by-ID maps the remapping closures use.
func (c *manifestPhaseCtx) buildManifestIndexes() manifestIndexes {
	var idx manifestIndexes
	idx.prevNameToID = map[string]uint64{}
	for pid, nm := range c.mapsP.TypeByID {
		if existing, dup := idx.prevNameToID[nm]; dup && existing != pid {
			idx.prevNameAmbiguous = true
		}
		idx.prevNameToID[nm] = pid
	}
	idx.prevEventNameToID = map[string]uint64{}
	for pid, nm := range c.prevEventByID {
		if existing, dup := idx.prevEventNameToID[nm]; dup && existing != pid {
			idx.prevEventAmbiguous = true
		}
		idx.prevEventNameToID[nm] = pid
	}
	idx.isoPropByID = propIndexByID(c.isoCompiled)
	idx.prevPropByID = propIndexByID(c.prevCompiled)
	idx.prevPropNameToID = map[string]uint64{}
	for pid, nm := range idx.prevPropByID {
		if existing, dup := idx.prevPropNameToID[nm]; dup && existing != pid {
			idx.prevPropAmbiguous = true
		}
		idx.prevPropNameToID[nm] = pid
	}
	return idx
}
