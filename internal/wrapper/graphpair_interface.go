package wrapper

import (
	"sort"
	"strconv"
	"strings"
)

// normMemberID strips the trailing :line:col position from a member ID
// so members can be matched across generations by path + name even when
// an edit shifts line numbers. IDs without a numeric :line:col suffix are
// returned unchanged.
func normMemberID(id string) string {
	i := strings.LastIndex(id, ":")
	if i < 0 || !isAllDigits(id[i+1:]) {
		return id
	}
	j := strings.LastIndex(id[:i], ":")
	if j < 0 || !isAllDigits(id[j+1:i]) {
		return id
	}
	return id[:j]
}

// isAllDigits reports whether s is non-empty ASCII digits only.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// u64s formats v in decimal.
func u64s(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// memberSet returns the normalized member keys (normID|name) of one
// top-level member list field (Variables or Functions) of a graph.
func memberSet(m *Msg, f int) map[string]bool {
	s := map[string]bool{}
	for _, e := range msgList(m, f) {
		s[normMemberID(msgStr(e, 1))+"|"+msgStr(e, 2)] = true
	}
	return s
}

// interfaceRename is one member whose raw position ID survived but
// whose name changed (rename edit kind). Drifted renames changed
// line position too (raw ID differs); RawID then holds the PREV
// raw ID (the one referrer blobs embed), Drifted marks the case.
type interfaceRename struct {
	RawID   string
	OldName string
	NewName string
	Drifted bool
}

// interfaceRetype is one member (same normalized key) whose named
// type changed between generations. Kind is the pair space the type
// ID lives in: "vartype" (VarDef.TypeID), "sigtype"
// (FuncCaller.Type), "rtype" (FuncCaller.ReturnType) or "defparam"
// (DefParamInfos Type/OutType at ParamIndex; OutParam distinguishes).
type interfaceRetype struct {
	Key             string
	RawID           string
	Kind            string
	ParamIndex      int
	OutParam        bool
	OldTypeName     string
	NewTypeName     string
	IsoTypeID       uint64
	PrevTypeID      uint64
	NewTypePrevID   uint64 // prev-space ID of the NEW type (flat override target)
	NewTypeRendered string // how canon renders that ID in prev space (name or "#id")
}

// builtinScalarTypeNames is generated into builtin_types.go by
// crafttool gen builtin-types from the editor's BuiltinSymbol.json
// (Components section, ID<100000). Cross-checked empirically:
// VarDef.TypeID values measured from real compiled blobs match the
// generated names for bool/int/float/string/Vector3/Number/int64/
// LocString/Quaternion/Vector2/entity (2026-12-13).

// typeNameOf resolves a type ID to its name in one generation:
// TypeByID first, then the builtin scalar table.
func typeNameOf(maps GenMaps, id uint64) (string, bool) {
	if n, ok := maps.TypeByID[id]; ok {
		return n, true
	}
	n, ok := builtinScalarTypeNames[id]
	return n, ok
}

// prevTypeIDForName finds the prev-space ID whose resolved name is
// name (TypeByID reverse, else builtin reverse). Zero when absent.
func prevTypeIDForName(maps GenMaps, name string) uint64 {
	for pid, nm := range maps.TypeByID {
		if nm == name {
			return pid
		}
	}
	for pid, nm := range builtinScalarTypeNames {
		if nm == name {
			return pid
		}
	}
	return 0
}

// interfaceDelta classifies the interface change between generations
// per Variables/Functions member sets, keyed three ways: normalized
// key (normID|name, the pairing identity), raw position ID
// (file:line:col, stable across renames), and raw-ID-only renames.
// Full-incremental serving (docs/RESEARCH-FULL-INCREMENTAL.md) gates
// on this classification plus the reverse reference index.
type interfaceDelta struct {
	appendedKeys  []string // normalized keys only in iso
	deletedKeys   []string // normalized keys only in prev
	deletedRawIDs []string // raw position IDs of deleted members
	renamedRawIDs []string // raw position IDs of renamed members (non-drifted)
	renames       []interfaceRename
	retypes       []interfaceRetype
	// driftedPrevRawIDs are the PREV raw IDs of drifted renames
	// (raw ID changed with the rename); reference-gated like deletes.
	driftedPrevRawIDs []string
}

func (d interfaceDelta) hasDeleteOrRename() bool {
	return len(d.deletedKeys) > 0 || len(d.renames) > 0 || len(d.retypes) > 0
}

func (d interfaceDelta) hasChanges() bool {
	return len(d.appendedKeys) > 0 || d.hasDeleteOrRename()
}

func computeInterfaceDelta(prev, iso *Msg, mapsI, mapsP GenMaps) interfaceDelta {
	d := interfaceDelta{}
	for _, f := range []int{graphFieldVariables, graphFieldFunctions} {
		prevByKey := map[string]*Msg{}
		prevByRaw := map[string]*Msg{}
		isoByKey := map[string]*Msg{}
		isoByRaw := map[string]*Msg{}
		for _, e := range msgList(prev, f) {
			prevByKey[normMemberID(msgStr(e, 1))+"|"+msgStr(e, 2)] = e
			prevByRaw[msgStr(e, 1)] = e
		}
		for _, e := range msgList(iso, f) {
			isoByKey[normMemberID(msgStr(e, 1))+"|"+msgStr(e, 2)] = e
			isoByRaw[msgStr(e, 1)] = e
		}
		renamedRaw := map[string]bool{}
		for raw, pm := range prevByRaw {
			if raw == "" {
				continue
			}
			im, ok := isoByRaw[raw]
			if !ok {
				continue
			}
			pn, in := msgStr(pm, 2), msgStr(im, 2)
			// A line insertion can put a different, still-existing member
			// at this raw position. Match surviving names before renames.
			if pn != in && isoByKey[normMemberID(raw)+"|"+pn] == nil && prevByKey[normMemberID(raw)+"|"+in] == nil {
				d.renames = append(d.renames, interfaceRename{RawID: raw, OldName: pn, NewName: in})
				d.renamedRawIDs = append(d.renamedRawIDs, raw)
				renamedRaw[raw] = true
			}
		}
		// Retype pass (variables only): same normalized key, both
		// type IDs named in their generations, names differ.
		if f == graphFieldVariables {
			for key, pm := range prevByKey {
				im, ok := isoByKey[key]
				if !ok {
					continue
				}
				ptid, pok := msgVar(pm, varDefFieldTypeID)
				itid, iok := msgVar(im, varDefFieldTypeID)
				if !pok || !iok || ptid == itid {
					continue
				}
				pn, pnOK := typeNameOf(mapsP, ptid)
				in, inOK := typeNameOf(mapsI, itid)
				if pnOK && inOK && pn != in {
					newPrevID := prevTypeIDForName(mapsP, in)
					if newPrevID == 0 {
						continue // new type not expressible in prev space: pair gate falls back
					}
					rendered := in
					if _, named := mapsP.TypeByID[newPrevID]; !named {
						rendered = "#" + u64s(newPrevID)
					}
					d.retypes = append(d.retypes, interfaceRetype{
						Key:             key,
						RawID:           msgStr(pm, 1),
						Kind:            "vartype",
						ParamIndex:      -1,
						OldTypeName:     pn,
						NewTypeName:     in,
						IsoTypeID:       itid,
						PrevTypeID:      ptid,
						NewTypePrevID:   newPrevID,
						NewTypeRendered: rendered,
					})
				}
			}
		}
		// Func-signature retype pass: same key, named type changes in
		// sigtype / rtype / defparam positions.
		if f == graphFieldFunctions {
			mkRetype := func(key, raw, kind string, paramIdx int, outParam bool, ptid, itid uint64) {
				pn, pnOK := typeNameOf(mapsP, ptid)
				in, inOK := typeNameOf(mapsI, itid)
				if !pnOK || !inOK || pn == in {
					return
				}
				newPrevID := prevTypeIDForName(mapsP, in)
				if newPrevID == 0 {
					return
				}
				rendered := in
				if _, named := mapsP.TypeByID[newPrevID]; !named {
					rendered = "#" + u64s(newPrevID)
				}
				d.retypes = append(d.retypes, interfaceRetype{
					Key:             key,
					RawID:           raw,
					Kind:            kind,
					ParamIndex:      paramIdx,
					OutParam:        outParam,
					OldTypeName:     pn,
					NewTypeName:     in,
					IsoTypeID:       itid,
					PrevTypeID:      ptid,
					NewTypePrevID:   newPrevID,
					NewTypeRendered: rendered,
				})
			}
			for key, pm := range prevByKey {
				im, ok := isoByKey[key]
				if !ok {
					continue
				}
				raw := msgStr(pm, 1)
				if ptid, pok := msgVar(pm, funcCallerFieldType); pok {
					if itid, iok := msgVar(im, funcCallerFieldType); iok && ptid != itid {
						mkRetype(key, raw, "sigtype", -1, false, ptid, itid)
					}
				}
				if ptid, pok := msgVar(pm, funcCallerFieldReturnType); pok {
					if itid, iok := msgVar(im, funcCallerFieldReturnType); iok && ptid != itid {
						mkRetype(key, raw, "rtype", -1, false, ptid, itid)
					}
				}
				pdefs := msgList(pm, funcCallerFieldDefParamInfos)
				idefs := msgList(im, funcCallerFieldDefParamInfos)
				for i := range pdefs {
					if i >= len(idefs) {
						break
					}
					for _, of := range []struct {
						field int
						out   bool
					}{{funcDefParamFieldType, false}, {funcDefParamFieldOutType, true}} {
						ptid, pok := msgVar(pdefs[i], of.field)
						if !pok {
							continue
						}
						if itid, iok := msgVar(idefs[i], of.field); iok && ptid != itid {
							mkRetype(key, raw, "defparam", i, of.out, ptid, itid)
						}
					}
				}
			}
		}
		var deletedHere, appendedHere []string
		for key, pm := range prevByKey {
			if _, ok := isoByKey[key]; ok {
				continue
			}
			raw := msgStr(pm, 1)
			if renamedRaw[raw] {
				continue
			}
			deletedHere = append(deletedHere, key)
			d.deletedKeys = append(d.deletedKeys, key)
			d.deletedRawIDs = append(d.deletedRawIDs, raw)
		}
		for key, im := range isoByKey {
			if _, ok := prevByKey[key]; ok {
				continue
			}
			if renamedRaw[msgStr(im, 1)] {
				continue
			}
			appendedHere = append(appendedHere, key)
			d.appendedKeys = append(d.appendedKeys, key)
		}
		// Drifted-rename pass (variables only): a deleted and an
		// appended member with the same named type, unique on both
		// sides within this graph, pair as a rename whose raw ID
		// drifted with line shifts. Ambiguity stays delete+append
		// (reference gate then decides, fail-closed).
		if f == graphFieldVariables && len(deletedHere) > 0 && len(appendedHere) > 0 {
			typeNameOf := func(m *Msg, byID map[uint64]string) string {
				tid, ok := msgVar(m, varDefFieldTypeID)
				if !ok {
					return ""
				}
				return byID[tid]
			}
			delByType := map[string][]string{}
			for _, k := range deletedHere {
				delByType[typeNameOf(prevByKey[k], mapsP.TypeByID)] = append(delByType[typeNameOf(prevByKey[k], mapsP.TypeByID)], k)
			}
			appByType := map[string][]string{}
			for _, k := range appendedHere {
				tn := typeNameOf(isoByKey[k], mapsI.TypeByID)
				appByType[tn] = append(appByType[tn], k)
			}
			pairedDel := map[string]bool{}
			pairedApp := map[string]bool{}
			for tn, dels := range delByType {
				apps := appByType[tn]
				if tn == "" || len(dels) != 1 || len(apps) != 1 {
					continue
				}
				dk, ak := dels[0], apps[0]
				pm := prevByKey[dk]
				d.renames = append(d.renames, interfaceRename{
					RawID:   msgStr(pm, 1),
					OldName: msgStr(pm, 2),
					NewName: msgStr(isoByKey[ak], 2),
					Drifted: true,
				})
				d.driftedPrevRawIDs = append(d.driftedPrevRawIDs, msgStr(pm, 1))
				pairedDel[dk] = true
				pairedApp[ak] = true
			}
			if len(pairedDel) > 0 {
				filter := func(in []string, paired map[string]bool) []string {
					out := in[:0]
					for _, k := range in {
						if !paired[k] {
							out = append(out, k)
						}
					}
					return out
				}
				d.deletedKeys = filter(d.deletedKeys, pairedDel)
				d.appendedKeys = filter(d.appendedKeys, pairedApp)
				pairedRaw := map[string]bool{}
				for _, raw := range d.driftedPrevRawIDs {
					pairedRaw[raw] = true
				}
				keptRaw := d.deletedRawIDs[:0]
				for _, raw := range d.deletedRawIDs {
					if !pairedRaw[raw] {
						keptRaw = append(keptRaw, raw)
					}
				}
				d.deletedRawIDs = keptRaw
			}
		}
	}
	sort.Strings(d.appendedKeys)
	sort.Strings(d.deletedKeys)
	sort.Strings(d.deletedRawIDs)
	sort.Strings(d.renamedRawIDs)
	sort.Strings(d.driftedPrevRawIDs)
	sort.Slice(d.renames, func(i, j int) bool { return d.renames[i].RawID < d.renames[j].RawID })
	sort.Slice(d.retypes, func(i, j int) bool { return d.retypes[i].Key < d.retypes[j].Key })
	return d
}

// interfaceSetsEqual checks top-level defined symbol ID sets match between generations.
func interfaceSetsEqual(a, b *Msg) bool {
	for _, f := range []int{graphFieldVariables, graphFieldFunctions} {
		sa, sb := memberSet(a, f), memberSet(b, f)
		if len(sa) != len(sb) {
			return false
		}
		for k := range sa {
			if !sb[k] {
				return false
			}
		}
	}
	return msgStr(a, graphFieldID) == msgStr(b, graphFieldID) && msgStr(a, graphFieldName) == msgStr(b, graphFieldName)
}

// interfaceAppendOnly reports whether prev's member sets are a strict
// subset of iso's in both Variables and Functions (same graph ID/name),
// i.e. the interface change is append-only. added counts the new member
// keys across both fields. REA (2026-12-12, docs/REA-2026-12-12.md) proved
// member identity is position-based (file:line:col) and pre-existing
// numeric IDs are seed-stable, which makes append a candidate for a
// future PASS path (M2) — but allocating prev-space IDs for the new
// members and resolving their types across generations is NOT
// implemented yet. Today this is classification-only observability: the
// merge gate still falls back, and the shadow detail records
// interfaceAppendOnly/interfaceAddedMembers so real-world frequency of
// the append case can be measured before committing to the serving path.
func interfaceAppendOnly(prev, iso *Msg) (appendOnly bool, added int) {
	if msgStr(prev, graphFieldID) != msgStr(iso, graphFieldID) ||
		msgStr(prev, graphFieldName) != msgStr(iso, graphFieldName) {
		return false, 0
	}
	for _, f := range []int{graphFieldVariables, graphFieldFunctions} {
		sp, si := memberSet(prev, f), memberSet(iso, f)
		for k := range sp {
			if !si[k] {
				return false, 0
			}
		}
		added += len(si) - len(sp)
	}
	return added > 0, added
}
