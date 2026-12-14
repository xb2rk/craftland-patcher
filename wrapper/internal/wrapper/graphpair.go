// graphpair: paired-walk ID mapping (collectPairs) and iso->prev graph
// transform (transformGraph) for merge-serve. Ported from
// wrapper/merge.go (v1) per docs/audits/v2-wrapper-design.md
// section 1.1 (graphpair.go); bodies are v1-verbatim (including the inline
// field-17 replication-space logic, kept identical to v1 rather than
// unified, so collect/transform stay symmetric by construction).

package wrapper

import (
	"sort"
	"strconv"
	"strings"
)

// ---------- paired walk: collect ID mappings iso -> prev ----------

type pairSpace map[uint64]map[uint64]bool

// collectPairs walks iso/prev graph pairs recording generation-local ID mappings per space; conflicts are reported, not fatal.
func collectPairs(isoG, prevG *Msg, mapsI GenMaps, isoPropByID, isoEventByID map[uint64]string) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	return walkPairs(isoG, prevG, mapsI, isoPropByID, isoEventByID, nil)
}

// A non-nil evidence map records only observed correspondences, including
// identities. A changed subcaller group contributes no positional evidence.
func walkPairs(isoG, prevG *Msg, mapsI GenMaps, isoPropByID, isoEventByID map[uint64]string, evidence flatMaps) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	pairs := map[string]pairSpace{}
	prevVals := map[string]map[uint64]bool{}
	var conflicts []string
	addPair := func(space string, iv, fv uint64, path string) {
		if prevVals[space] == nil {
			prevVals[space] = map[uint64]bool{}
		}
		prevVals[space][fv] = true
		if evidence != nil {
			if evidence[space] == nil {
				evidence[space] = map[uint64]uint64{}
			}
			if old, ok := evidence[space][iv]; ok && old != fv {
				conflicts = append(conflicts, path+" inconsistent "+space+" mapping")
			}
			evidence[space][iv] = fv
		}
		if iv == fv {
			return
		}
		m := pairs[space]
		if m == nil {
			m = pairSpace{}
			pairs[space] = m
		}
		if m[iv] == nil {
			m[iv] = map[uint64]bool{}
		}
		m[iv][fv] = true
		if len(m[iv]) > 1 {
			conflicts = append(conflicts, path+" "+space+" iso="+u64s(iv)+" maps to multiple prev values")
		}
	}
	var walkVV func(vi, vf *Msg, path, enumName string)
	var walkFunc func(fi, ff *Msg, path string)
	walkVV = func(vi, vf *Msg, path, enumName string) {
		if vi == nil || vf == nil {
			return
		}
		if enumName != "" {
			for i, x := range vi.V[varValueFieldIntValue] {
				if i < len(vf.V[varValueFieldIntValue]) {
					if xv, ok1 := x.(uint64); ok1 {
						if yv, ok2 := vf.V[varValueFieldIntValue][i].(uint64); ok2 {
							addPair("enum:"+enumName, xv, yv, path+"/IntValue")
						}
					}
				}
			}
		}
		for i := 0; i < len(msgList(vi, varValueFieldListValue)) && i < len(msgList(vf, varValueFieldListValue)); i++ {
			walkVV(msgList(vi, varValueFieldListValue)[i], msgList(vf, varValueFieldListValue)[i], path+"/ListValue", enumName)
		}
		if a, b := msgFirst(vi, varValueFieldFuncValue), msgFirst(vf, varValueFieldFuncValue); a != nil && b != nil {
			walkFunc(a, b, path+"/FuncValue")
		}
		if a, b := msgFirst(vi, varValueFieldMapValue), msgFirst(vf, varValueFieldMapValue); a != nil && b != nil {
			for i := 0; i < len(msgList(a, mapValueFieldKeys)) && i < len(msgList(b, mapValueFieldKeys)); i++ {
				walkVV(msgList(a, mapValueFieldKeys)[i], msgList(b, mapValueFieldKeys)[i], path+"/MapKeys", enumName)
			}
			for i := 0; i < len(msgList(a, mapValueFieldValues)) && i < len(msgList(b, mapValueFieldValues)); i++ {
				walkVV(msgList(a, mapValueFieldValues)[i], msgList(b, mapValueFieldValues)[i], path+"/MapValues", enumName)
			}
		}
	}
	// pairField17IDs pairs VarValue field-17 values inside dispatch or
	// replication call params. Field 17 carries generation-local IDs in
	// int64 clothing depending on the calling API: component property IDs
	// for Get/SetReplicationData (space prop) and custom event IDs for
	// DispatchEventToEntity/BroadcastCustomEvent (space event). Only
	// values resolving in the iso generation's index are paired; other
	// field-17 values (int64 literals, local slot indices, sentinels)
	// pass through unchanged on both sides.
	var pairField17IDs func(vi, vf *Msg, path, space string, isoIndex map[uint64]string)
	pairField17IDs = func(vi, vf *Msg, path, space string, isoIndex map[uint64]string) {
		if vi == nil || vf == nil {
			return
		}
		for i, x := range vi.V[varValueFieldInt64Value] {
			if i < len(vf.V[varValueFieldInt64Value]) {
				if xv, ok1 := x.(uint64); ok1 {
					if _, known := isoIndex[xv]; known {
						if yv, ok2 := vf.V[varValueFieldInt64Value][i].(uint64); ok2 {
							addPair(space, xv, yv, path+"/Field17ID")
						}
					}
				}
			}
		}
		for i := 0; i < len(msgList(vi, varValueFieldListValue)) && i < len(msgList(vf, varValueFieldListValue)); i++ {
			pairField17IDs(msgList(vi, varValueFieldListValue)[i], msgList(vf, varValueFieldListValue)[i], path+"/ListValue", space, isoIndex)
		}
		if a, b := msgFirst(vi, varValueFieldMapValue), msgFirst(vf, varValueFieldMapValue); a != nil && b != nil {
			for i := 0; i < len(msgList(a, mapValueFieldKeys)) && i < len(msgList(b, mapValueFieldKeys)); i++ {
				pairField17IDs(msgList(a, mapValueFieldKeys)[i], msgList(b, mapValueFieldKeys)[i], path+"/MapKeys", space, isoIndex)
			}
			for i := 0; i < len(msgList(a, mapValueFieldValues)) && i < len(msgList(b, mapValueFieldValues)); i++ {
				pairField17IDs(msgList(a, mapValueFieldValues)[i], msgList(b, mapValueFieldValues)[i], path+"/MapValues", space, isoIndex)
			}
		}
	}
	walkFunc = func(fi, ff *Msg, path string) {
		if fi == nil || ff == nil {
			return
		}
		// A parameter at the same index may now invoke a different
		// function. It cannot witness a signature translation.
		if evidence != nil && msgStr(fi, funcCallerFieldName) != msgStr(ff, funcCallerFieldName) {
			return
		}
		if a, ok1 := msgVar(fi, funcCallerFieldType); ok1 {
			if b, ok2 := msgVar(ff, funcCallerFieldType); ok2 {
				addPair("sigtype", a, b, path+"/Type")
			}
		}
		if a, ok1 := msgVar(fi, funcCallerFieldReturnType); ok1 {
			if b, ok2 := msgVar(ff, funcCallerFieldReturnType); ok2 {
				addPair("rtype", a, b, path+"/ReturnType")
			}
		}
		for i, x := range msgPacked(fi, funcCallerFieldParamTypes) {
			if ylist := msgPacked(ff, funcCallerFieldParamTypes); i < len(ylist) {
				addPair("defparam", x, ylist[i], path+"/ParamTypes")
			}
		}
		for i, x := range msgList(fi, funcCallerFieldDefParamInfos) {
			if i >= len(msgList(ff, funcCallerFieldDefParamInfos)) {
				break
			}
			y := msgList(ff, funcCallerFieldDefParamInfos)[i]
			if a, ok1 := msgVar(x, funcDefParamFieldType); ok1 {
				if b, ok2 := msgVar(y, funcDefParamFieldType); ok2 {
					addPair("defparam", a, b, path+"/DefParam.Type")
				}
			}
			if a, ok1 := msgVar(x, funcDefParamFieldOutType); ok1 {
				if b, ok2 := msgVar(y, funcDefParamFieldOutType); ok2 {
					addPair("defparam", a, b, path+"/DefParam.OutType")
				}
			}
		}
		replSpace := ""
		if strings.Contains(msgStr(fi, funcCallerFieldName), "ReplicationData") {
			replSpace = "prop"
		} else if strings.Contains(msgStr(fi, funcCallerFieldName), "DispatchEventToEntity") || strings.Contains(msgStr(fi, funcCallerFieldName), "BroadcastCustomEvent") {
			replSpace = "event"
		}
		pts := msgPacked(fi, funcCallerFieldParamTypes)
		for i, x := range msgList(fi, funcCallerFieldParams) {
			if i >= len(msgList(ff, funcCallerFieldParams)) {
				break
			}
			en := ""
			if i < len(pts) {
				en = mapsI.TypeByID[pts[i]]
			} else if i < len(msgList(fi, funcCallerFieldDefParamInfos)) {
				if dt, ok := msgVar(msgList(fi, funcCallerFieldDefParamInfos)[i], funcDefParamFieldType); ok {
					en = mapsI.TypeByID[dt]
				}
			}
			walkVV(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", en)
			if replSpace == "prop" {
				pairField17IDs(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", "prop", isoPropByID)
			} else if replSpace == "event" {
				pairField17IDs(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", "event", isoEventByID)
			}
		}
		pairSubs := func(listI, listF []*Msg) {
			groupOf := func(list []*Msg) map[string][]*Msg {
				groups := map[string][]*Msg{}
				for _, e := range list {
					nm := msgStr(e, funcCallerFieldName)
					groups[nm] = append(groups[nm], e)
				}
				return groups
			}
			gi, gf := groupOf(listI), groupOf(listF)
			for nm, listI2 := range gi {
				listF2, ok := gf[nm]
				if !ok || len(listF2) != len(listI2) {
					if evidence == nil {
						conflicts = append(conflicts, "subcaller group size mismatch for "+nm+" at "+path+" prev="+strconv.Itoa(len(listF2))+" iso="+strconv.Itoa(len(listI2)))
					}
					continue
				}
				for idx := range listI2 {
					walkFunc(listI2[idx], listF2[idx], path+"/Sub")
				}
			}
		}
		pairSubs(msgList(fi, funcCallerFieldSubCallerData), msgList(ff, funcCallerFieldSubCallerData))
	}
	byID := func(dec *Msg, field int) map[string]*Msg {
		out := map[string]*Msg{}
		for _, e := range msgList(dec, field) {
			if id := msgStr(e, 1); id != "" {
				k := normMemberID(id) + "|" + msgStr(e, 2)
				if _, dup := out[k]; dup {
					conflicts = append(conflicts, "duplicate normalized member key "+k)
				}
				out[k] = e
			}
		}
		return out
	}
	vi2, va2 := byID(isoG, graphFieldVariables), byID(prevG, graphFieldVariables)
	for k := range vi2 {
		if y, ok := va2[k]; ok {
			x := vi2[k]
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				if b, ok2 := msgVar(y, varDefFieldTypeID); ok2 {
					addPair("vartype", a, b, "Var.TypeID")
				}
			}
			en := ""
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				en = mapsI.TypeByID[a]
			}
			if a, b := msgFirst(x, varDefFieldValue), msgFirst(y, varDefFieldValue); a != nil && b != nil {
				walkVV(a, b, "Var.Value", en)
			}
		}
	}
	fi2, fa2 := byID(isoG, graphFieldFunctions), byID(prevG, graphFieldFunctions)
	for k := range fi2 {
		if y, ok := fa2[k]; ok {
			walkFunc(fi2[k], y, "Func")
		}
	}
	// Rename pass (full-incremental): members unmatched by normalized
	// key whose raw position ID exists exactly once on both sides
	// pair by raw ID (a rename changes the name half of the key only;
	// REA/probes prove raw position IDs survive renames).
	{
		pairRenamed := func(field int, walkVars bool) {
			prevByRaw := map[string]*Msg{}
			prevRawCount := map[string]int{}
			for _, e := range msgList(prevG, field) {
				r := msgStr(e, 1)
				prevByRaw[r] = e
				prevRawCount[r]++
			}
			isoRawCount := map[string]int{}
			for _, e := range msgList(isoG, field) {
				isoRawCount[msgStr(e, 1)]++
			}
			for _, x := range msgList(isoG, field) {
				key := normMemberID(msgStr(x, 1)) + "|" + msgStr(x, 2)
				matchedMap := va2
				if !walkVars {
					matchedMap = fa2
				}
				if _, matched := matchedMap[key]; matched {
					continue
				}
				raw := msgStr(x, 1)
				y, ok := prevByRaw[raw]
				if !ok || prevRawCount[raw] != 1 || isoRawCount[raw] != 1 {
					continue
				}
				prevKey := normMemberID(raw) + "|" + msgStr(y, 2)
				matchedPrevMap := vi2
				if !walkVars {
					matchedPrevMap = fi2
				}
				if _, matchedPrev := matchedPrevMap[prevKey]; matchedPrev {
					continue
				}
				if walkVars {
					if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
						if b, ok2 := msgVar(y, varDefFieldTypeID); ok2 {
							addPair("vartype", a, b, "Var.TypeID")
						}
					}
					en := ""
					if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
						en = mapsI.TypeByID[a]
					}
					if a, b := msgFirst(x, varDefFieldValue), msgFirst(y, varDefFieldValue); a != nil && b != nil {
						walkVV(a, b, "Var.Value", en)
					}
				} else {
					walkFunc(x, y, "Func")
				}
			}
		}
		pairRenamed(graphFieldVariables, true)
		pairRenamed(graphFieldFunctions, false)
	}
	type rulePair struct{ iso, prev *Msg }
	var rpairs []rulePair
	{
		ruleCaller := func(r *Msg) (string, string) {
			if c := msgFirst(r, ruleFieldCallerData); c != nil {
				return msgStr(c, funcCallerFieldID), msgStr(c, funcCallerFieldName)
			}
			return "", ""
		}
		normKey := func(r *Msg) string {
			id, nm := ruleCaller(r)
			return normMemberID(id) + "|" + nm
		}
		isoRules := msgList(isoG, graphFieldRules)
		prevRules := msgList(prevG, graphFieldRules)
		byNormI := map[string]*Msg{}
		byNormF := map[string]*Msg{}
		uniq := true
		for _, r := range isoRules {
			k := normKey(r)
			if _, dup := byNormI[k]; dup {
				uniq = false
			}
			byNormI[k] = r
		}
		for _, r := range prevRules {
			k := normKey(r)
			if _, dup := byNormF[k]; dup {
				uniq = false
			}
			byNormF[k] = r
		}
		if uniq {
			for _, r := range isoRules {
				y, ok := byNormF[normKey(r)]
				if !ok {
					conflicts = append(conflicts, "rule unmatched by normalized key "+normKey(r))
					continue
				}
				rpairs = append(rpairs, rulePair{r, y})
			}
		} else {
			groupOf := func(list []*Msg) map[string][]*Msg {
				groups := map[string][]*Msg{}
				for _, r := range list {
					_, nm := ruleCaller(r)
					groups[nm] = append(groups[nm], r)
				}
				return groups
			}
			gi, gf := groupOf(isoRules), groupOf(prevRules)
			for nm, listI := range gi {
				listF, ok := gf[nm]
				if !ok || len(listF) != len(listI) {
					conflicts = append(conflicts, "rule group size mismatch for "+nm)
					continue
				}
				for idx := range listI {
					rpairs = append(rpairs, rulePair{listI[idx], listF[idx]})
				}
			}
		}
	}
	for _, pr := range rpairs {
		x, y := pr.iso, pr.prev
		if a, ok1 := msgVar(x, ruleFieldEventType); ok1 {
			if b, ok2 := msgVar(y, ruleFieldEventType); ok2 {
				addPair("event", a, b, "Rule.EventType")
			}
		}
		if a, b := msgFirst(x, ruleFieldCallerData), msgFirst(y, ruleFieldCallerData); a != nil && b != nil {
			walkFunc(a, b, "Rule.Caller")
		}
	}
	// injectivity check: two iso values must not map to same prev value
	for space, m := range pairs {
		rev := map[uint64]uint64{}
		for iv, fvs := range m {
			for fv := range fvs {
				if prev, exists := rev[fv]; exists && prev != iv {
					conflicts = append(conflicts, space+" prev value "+u64s(fv)+" claimed by multiple iso values")
				}
				rev[fv] = iv
			}
		}
	}
	return pairs, prevVals, conflicts
}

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
// scripts/gen_builtin_types.py from the editor's BuiltinSymbol.json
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
