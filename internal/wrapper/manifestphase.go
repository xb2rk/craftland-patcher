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
	encoded       []byte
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
	r := &manifestRemapper{c: c, idx: idx, genCtx: processGeneration.Load()}
	// Manifest: keep the snapshot's, except changed graphs' ScriptDepend
	// entries. Every ID-bearing field of those entries must remap from the
	// isolated generation into the snapshot generation and still describe
	// the same set of items; any doubt falls back to a full compile.
	manifestCopyBytes, errMC := json.Marshal(r.c.prevManifest)
	if errMC != nil {
		return verdictFallbackManifestCopy, r.nameMapped
	}
	var manifestCopy map[string]any
	if err2 := json.Unmarshal(manifestCopyBytes, &manifestCopy); err2 != nil {
		return verdictFallbackManifestCopy, r.nameMapped
	}
	g2pCopy, _ := manifestCopy["GraphID2Path"].(map[string]any)
	if g2pCopy == nil {
		g2pCopy = map[string]any{}
		manifestCopy["GraphID2Path"] = g2pCopy
	}
	prevSD := manifestSD(manifestCopy)
	isoSD := manifestSD(r.c.isoManifest)
	if prevSD == nil || isoSD == nil {
		return verdictFallbackManifestShape, r.nameMapped
	}
	// Read staged symbols, never the mutable editor directory. Restrict
	// this fallback to unchanged IDs in existing dependency lists.
	for gid := range r.c.changedGIDSet {
		entryP, hasP := prevSD[gid].(map[string]any)
		entryI, hasI := isoSD[gid].(map[string]any)
		if !hasP && !hasI {
			continue
		}
		if !hasP || !hasI {
			return verdictFallbackManifestEntryMissing, r.nameMapped
		}
		if !setsEqualAny(entryP["Scripts"], entryI["Scripts"]) {
			if len(r.c.added) > 0 || !appendedDependencies(gid, entryP["Scripts"], entryI["Scripts"], r.c.prevManifest, r.c.isoManifest, r.c.changedGIDSet) {
				return verdictFallbackManifestScripts, r.nameMapped
			}
			entryP["Scripts"] = entryI["Scripts"]
		}
		if !r.remapItems("ComponentItems", entryP, entryI, 0) ||
			!r.remapItems("EnumItems", entryP, entryI, 0) ||
			!r.remapItems("EventItems", entryP, entryI, 1) {
			return verdictFallbackManifestItemsChanged, r.nameMapped
		}
		if !r.remapPartialPropItems(entryP, entryI) {
			return verdictFallbackManifestItemsChanged, r.nameMapped
		}
	}
	if len(r.c.added) > 0 {
		addedGidSet := map[string]bool{}
		addedGids := map[string]string{}
		for _, rel := range r.c.added {
			pi := findBlobKind(r.c.isoCompiled, rel, false)
			if pi == "" {
				return verdictFallbackManifestEntryMissing, r.nameMapped
			}
			gid := filepath.Base(pi)
			addedGidSet[gid] = true
			addedGids[rel] = gid
		}
		contractGids := map[string]bool{}
		if entries, err := os.ReadDir(r.c.prevCompiled); err == nil {
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), extFCCB) {
					contractGids[strings.TrimSuffix(e.Name(), extFCCB)] = true
				}
			}
		}
		for _, rel := range r.c.added {
			gid := addedGids[rel]
			entryI, hasI := isoSD[gid].(map[string]any)
			if !hasI {
				return verdictFallbackManifestEntryMissing, r.nameMapped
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
						return verdictFallbackManifestShape, r.nameMapped
					}
					for _, s := range list {
						sg, ok := s.(string)
						if !ok {
							return verdictFallbackManifestShape, r.nameMapped
						}
						if _, exists := g2pCopy[sg]; !exists && !addedGidSet[sg] && !contractGids[sg] {
							return verdictFallbackManifestScripts, r.nameMapped
						}
					}
					newEntry[field] = val
				case "ComponentItems", "EnumItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := r.numList(val)
					if !ok {
						return verdictFallbackManifestShape, r.nameMapped
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := r.remapTypeID(id)
						if !ok {
							return verdictFallbackManifestItemsChanged, r.nameMapped
						}
						out = append(out, float64(mv))
					}
					newEntry[field] = out
				case "EventItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := r.numList(val)
					if !ok {
						return verdictFallbackManifestShape, r.nameMapped
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := r.remapEventID(id)
						if !ok {
							return verdictFallbackManifestItemsChanged, r.nameMapped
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
							return verdictFallbackManifestItemsChanged, r.nameMapped
						}
						mvKey, ok := r.remapTypeID(kID)
						if !ok {
							return verdictFallbackManifestItemsChanged, r.nameMapped
						}
						propIDs, ok := r.numList(vAny)
						if !ok {
							return verdictFallbackManifestShape, r.nameMapped
						}
						outProps := make([]any, 0, len(propIDs))
						for _, pid := range propIDs {
							nm, hasName := r.idx.isoPropByID[pid]
							ppid, hasPrev := r.idx.prevPropNameToID[nm]
							if r.idx.prevPropAmbiguous || !hasName || !hasPrev {
								return verdictFallbackManifestItemsChanged, r.nameMapped
							}
							outProps = append(outProps, float64(ppid))
						}
						mappedPPI[u64s(mvKey)] = outProps
					}
					newEntry[field] = mappedPPI
				default:
					return verdictFallbackManifestShape, r.nameMapped
				}
			}
			prevSD[gid] = newEntry
			g2pCopy[gid] = "./" + rel
		}
	}
	mergedManifestBytes, err3 := json.Marshal(manifestCopy)
	if err3 != nil {
		return verdictFallbackManifestMarshal, r.nameMapped
	}
	c.encoded = mergedManifestBytes
	return "", r.nameMapped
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
	idx.isoPropByID = propNameIndex(c.isoCompiled)
	idx.prevPropByID = propNameIndex(c.prevCompiled)
	idx.prevPropNameToID = map[string]uint64{}
	for pid, nm := range idx.prevPropByID {
		if existing, dup := idx.prevPropNameToID[nm]; dup && existing != pid {
			idx.prevPropAmbiguous = true
		}
		idx.prevPropNameToID[nm] = pid
	}
	return idx
}

// manifestRemapper carries the name indexes and the nameMapped
// counter for the manifest phase remapping operations.
type manifestRemapper struct {
	c                       *manifestPhaseCtx
	idx                     manifestIndexes
	genCtx                  *generationContext
	nameMapped              int
	isoKeys                 map[uint64]string
	prevKeys                map[uint64]string
	prevKeyByName           map[string]uint64
	keyNameAmbiguous        bool
	keysLoaded              bool
	partialsLoaded          bool
	isoPartial, prevPartial partialFields
}

// genContext returns the explicitly threaded generation context,
// falling back to the process pin for direct constructions (tests).
func (r *manifestRemapper) genContext() *generationContext {
	if r.genCtx != nil {
		return r.genCtx
	}
	return processGeneration.Load()
}

func (r *manifestRemapper) remapTypeID(id uint64) (uint64, bool) {
	if mv, ok := r.c.flat["rtype"][id]; ok {
		return mv, true
	}
	nm, hasName := r.c.mapsI.TypeByID[id]
	if !hasName {
		// Volatile editor resource-key enums (EResKey*) have no assembly
		// TypeMap entry and the editor rerandomizes their IDs on every
		// symbol regeneration (REA regid-permutation §1.4), so numeric
		// equality across generations is never evidence. The unique
		// enum name is the stable identity; see remapResourceKeyID.
		if pid, ok := r.remapResourceKeyID(id); ok {
			return pid, true
		}
		return 0, false
	}
	pid, hasPrev := r.idx.prevNameToID[nm]
	if r.idx.prevNameAmbiguous || !hasPrev {
		return 0, false
	}
	r.nameMapped++
	return pid, true
}

// loadResourceKeys lazily reads both staged symbols' resource-key enums
// and inverts the prev side by enum name. resourceKeyIDs already drops
// IDs and names that are not unique within one generation; the inverse
// is rebuilt here with the same uniqueness rule.
func (r *manifestRemapper) loadResourceKeys() {
	if r.keysLoaded {
		return
	}
	r.isoKeys = resourceKeyIDs(filepath.Join(filepath.Dir(r.c.isoCompiled), "Temp", "UGCLanguage", editorGenDirName))
	r.prevKeys = resourceKeyIDs(filepath.Join(filepath.Dir(r.c.prevCompiled), editorGenDirName))
	r.prevKeyByName = map[string]uint64{}
	for id, name := range r.prevKeys {
		if old, dup := r.prevKeyByName[name]; dup && old != id {
			r.keyNameAmbiguous = true
		}
		r.prevKeyByName[name] = id
	}
	r.keysLoaded = true
}

// remapResourceKeyID maps a volatile resource-key enum ID from the iso
// generation to the prev generation by unique enum name. It refuses IDs
// that are declared types on either side, where name-based type remap
// (or its absence) is the only admissible evidence.
func (r *manifestRemapper) remapResourceKeyID(id uint64) (uint64, bool) {
	if r.c.mapsI.TypeByID[id] != "" || r.c.mapsP.TypeByID[id] != "" {
		return 0, false
	}
	r.loadResourceKeys()
	name := r.isoKeys[id]
	if name == "" || r.keyNameAmbiguous {
		return 0, false
	}
	pid, ok := r.prevKeyByName[name]
	return pid, ok
}

func (r *manifestRemapper) remapEventID(id uint64) (uint64, bool) {
	if mv, ok := r.c.flat["event"][id]; ok {
		return mv, true
	}
	nm, hasName := r.c.isoEventByID[id]
	pid, hasPrev := r.idx.prevEventNameToID[nm]
	if r.idx.prevEventAmbiguous || !hasName || !hasPrev {
		return 0, false
	}
	r.nameMapped++
	return pid, true
}

func (r *manifestRemapper) numList(v any) ([]uint64, bool) {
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
		if !ok || f < 0 || f > 1<<53-1 || f != float64(uint64(f)) {
			return nil, false
		}
		out = append(out, uint64(f))
	}
	return out, true
}

func (r *manifestRemapper) sortedIDs(ids []uint64) string {
	cp := append([]uint64{}, ids...)
	sort.Slice(cp, func(a, b int) bool { return cp[a] < cp[b] })
	parts := make([]string, len(cp))
	for i, x := range cp {
		parts[i] = u64s(x)
	}
	return strings.Join(parts, ",")
}

func (r *manifestRemapper) remapItems(field string, entryP, entryI map[string]any, mode int) bool {
	prevIDs, ok1 := r.numList(entryP[field])
	isoIDs, ok2 := r.numList(entryI[field])
	if !ok1 || !ok2 {
		return false
	}
	mapped := make([]uint64, 0, len(isoIDs))
	for _, id := range isoIDs {
		var mv uint64
		var ok bool
		if mode == 0 {
			// remapTypeID also resolves volatile resource-key enums by
			// unique enum name (remapResourceKeyID); a changed numeric
			// ID alone is never accepted as identity.
			mv, ok = r.remapTypeID(id)
		} else {
			mv, ok = r.remapEventID(id)
		}
		if !ok {
			return false
		}
		mapped = append(mapped, mv)
	}
	if r.sortedIDs(mapped) != r.sortedIDs(prevIDs) {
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

func (r *manifestRemapper) remapPartialPropItems(entryP, entryI map[string]any) bool {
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
			if r.genContext().reservedID(kID) && r.c.mapsI.TypeByID[kID] == "" && r.c.mapsP.TypeByID[kID] == "" {
				ids, ok := r.numList(vAny)
				old, valid := r.numList(ppiP[kStr])
				if !ok || !valid || u64s(kID) != kStr || !r.stablePartial(kID, ids) || r.sortedIDs(ids) != r.sortedIDs(old) {
					return false
				}
				mappedPPI[kStr] = vAny
				continue
			}
			mvKey, ok := r.remapTypeID(kID)
			if !ok {
				okAll = false
				break
			}
			propIDs, ok := r.numList(vAny)
			if !ok {
				okAll = false
				break
			}
			mappedProps := make([]uint64, 0, len(propIDs))
			for _, pid := range propIDs {
				nm, hasName := r.idx.isoPropByID[pid]
				ppid, hasPrev := r.idx.prevPropNameToID[nm]
				if r.idx.prevPropAmbiguous || !hasName || !hasPrev {
					okAll = false
					break
				}
				mappedProps = append(mappedProps, ppid)
			}
			if !okAll {
				break
			}
			prevProps, ok := r.numList(ppiP[u64s(mvKey)])
			if !ok || r.sortedIDs(mappedProps) != r.sortedIDs(prevProps) {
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
			return false
		}
		entryP["PartialPropItems"] = mappedPPI
	}
	return true
}
