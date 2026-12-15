package wrapper

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Volatile editor resource-key enums (EResKey*) receive a fresh random ID
// on every editor symbol regeneration (REA regid-permutation §1.4), while
// their names are derived from the resource graph and stay stable. A
// merge candidate is served against the live (new) symbol generation —
// the same anchor the Res graph ID remap already uses — so retained
// blobs and manifest rows must have their prev-generation EResKey IDs
// rewritten to the new generation by unique enum name. Compiler-generated
// IDs stay in prev space: they are self-contained in the retained
// assemblies and transformed changed graphs.
func volatileEnumPairs(prevEgenDir, newEgenDir string) map[uint64]uint64 {
	prev := resourceKeyIDs(prevEgenDir)
	next := resourceKeyIDs(newEgenDir)
	byName := map[string]uint64{}
	ambiguous := map[string]bool{}
	for id, name := range next {
		if old, dup := byName[name]; dup && old != id {
			ambiguous[name] = true
		}
		byName[name] = id
	}
	pairs := map[uint64]uint64{}
	for oldID, name := range prev {
		newID, ok := byName[name]
		if !ok || ambiguous[name] || newID == oldID {
			continue
		}
		pairs[oldID] = newID
	}
	return pairs
}

// volatileTypeFields lists, per schema, the numeric fields that carry a
// type/enum ID (as opposed to literals or member IDs). Only these fields
// may be rewritten by volatileEnumPairs; a gameplay literal that happens
// to equal an old EResKey ID must pass through untouched.
var volatileTypeFields = map[string]map[int]bool{
	"VarDef":       {varDefFieldTypeID: true},
	"FuncCaller":   {funcCallerFieldType: true, funcCallerFieldParamTypes: true, funcCallerFieldReturnType: true},
	"FuncDefParam": {funcDefParamFieldType: true, funcDefParamFieldOutType: true},
	"UgcType":      {ugcTypeFieldBaseTypeIDs: true, ugcTypeFieldAcceptTypeIDs: true, ugcTypeFieldID: true, ugcTypeFieldGenericsID: true, ugcTypeFieldT0ID: true, ugcTypeFieldT1ID: true},
	"TypeProp":     {typePropFieldType: true},
	"EnumType":     {enumTypeFieldTypeID: true},
	"CustomEvent":  {customEventFieldArgsType: true},
	"CustomAPI":    {customAPIFieldReturnType: true},
	"CustomParam":  {customParamFieldType: true},
}

// remapVolatileIDs rewrites prev-generation volatile enum IDs to their
// new-generation counterparts in type-bearing fields only. It reports
// whether any value changed; unchanged messages must be kept as their
// original bytes by the caller.
func remapVolatileIDs(m *Msg, schema string, pairs map[uint64]uint64) bool {
	if m == nil || len(pairs) == 0 {
		return false
	}
	changed := false
	roles := volatileTypeFields[schema]
	for num, vals := range m.V {
		spec := Schemas[schema][num]
		if roles[num] {
			for i, v := range vals {
				switch x := v.(type) {
				case uint64:
					if nv, ok := pairs[x]; ok {
						vals[i] = nv
						changed = true
					}
				case []uint64:
					for j, e := range x {
						if nv, ok := pairs[e]; ok {
							x[j] = nv
							changed = true
						}
					}
				}
			}
		}
		if spec.Sub == "" {
			continue
		}
		for _, v := range vals {
			if sub, ok := v.(*Msg); ok && remapVolatileIDs(sub, spec.Sub, pairs) {
				changed = true
			}
		}
	}
	return changed
}

// remapVolatileManifest rewrites prev-generation volatile IDs in the
// ScriptDepend ID lists of a merged manifest. Only ComponentItems and
// EnumItems carry enum/type IDs; PartialPropItems keys are component
// owners and values are property IDs, which stay in prev space.
func remapVolatileManifest(data []byte, pairs map[uint64]uint64) []byte {
	return remapVolatileManifestEntries(data, pairs, nil)
}

// remapVolatileManifestEntries rewrites prev-generation volatile IDs in
// ScriptDepend ID lists, skipping GIDs already rewritten by a shard
// merge (parallel union): applying the same pair map twice could
// re-remap a new ID that collides with another pair's prev ID.
func remapVolatileManifestEntries(data []byte, pairs map[uint64]uint64, skip map[string]bool) []byte {
	if len(pairs) == 0 {
		return data
	}
	var manifest map[string]any
	if json.Unmarshal(data, &manifest) != nil {
		return data
	}
	deps, _ := manifest["ScriptDepend"].(map[string]any)
	changed := false
	for gid, raw := range deps {
		if skip[gid] {
			continue
		}
		entry, _ := raw.(map[string]any)
		for _, field := range []string{"ComponentItems", "EnumItems"} {
			list, _ := entry[field].([]any)
			for i, v := range list {
				f, ok := v.(float64)
				if !ok || f < 0 || f != float64(uint64(f)) {
					continue
				}
				if nv, ok := pairs[uint64(f)]; ok {
					list[i] = float64(nv)
					changed = true
				}
			}
		}
	}
	if !changed {
		return data
	}
	out, err := json.Marshal(manifest)
	if err != nil {
		return data
	}
	return out
}

// volatileRemapDir applies volatileEnumPairs to every blob in a merged
// candidate directory and the manifest, updating planned bytes so the
// generation validator compares against exactly what was written.
// Graph blobs are identified through the candidate manifest; remaining
// .fccb payloads are assemblies. It returns (pairs applied, files
// changed). Unknown/undecodable blobs are left untouched.
// volatileNewSet is the set of new-generation volatile IDs a candidate
// may legitimately carry after volatileRemapDir ran. The generation
// validator accepts exactly these as resolved resource-key bindings.
func volatileNewSet(pairs map[uint64]uint64) map[uint64]bool {
	set := make(map[uint64]bool, len(pairs))
	for _, nw := range pairs {
		set[nw] = true
	}
	return set
}

func volatileRemapDir(dir string, prevEgenDir, newEgenDir string, files map[string][]byte) (map[uint64]uint64, int) {
	pairs := volatileEnumPairs(prevEgenDir, newEgenDir)
	if len(pairs) == 0 {
		return nil, 0
	}
	manifestBytes := readFileBytes(filepath.Join(dir, scriptManifestName))
	if rewritten := remapVolatileManifest(manifestBytes, pairs); string(rewritten) != string(manifestBytes) {
		files[scriptManifestName] = rewritten
		if err := os.WriteFile(filepath.Join(dir, scriptManifestName), rewritten, 0o644); err != nil {
			return pairs, 0
		}
	}
	graphs := map[string]bool{}
	if m, err := loadManifest(filepath.Join(dir, scriptManifestName)); err == nil {
		for gid := range graphID2Path(m) {
			graphs[gid] = true
		}
	}
	changedFiles := 0
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return pairs, 0
	}
	for _, entry := range dirEntries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == scriptManifestName {
			continue
		}
		schema := "Assembly"
		if graphs[name] {
			schema = "Graph"
		}
		data := readFileBytes(filepath.Join(dir, name))
		if len(data) == 0 {
			continue
		}
		msg := decodeMsg(unwrapBlob(data), schema)
		if msg == nil || !remapVolatileIDs(msg, schema, pairs) {
			continue
		}
		out := wrapBlob(encodeMsg(msg, schema))
		if err := os.WriteFile(filepath.Join(dir, name), out, 0o644); err == nil {
			files[name] = out
			changedFiles++
		}
	}
	return pairs, changedFiles
}
