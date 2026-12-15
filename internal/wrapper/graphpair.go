package wrapper

import (
	"strconv"
)

// graphpair: paired-walk ID mapping (collectPairs) and iso->prev graph
// transform (transformGraph) for merge-serve. Ported from
// wrapper/merge.go (v1) per docs/audits/v2-wrapper-design.md
// section 1.1 (graphpair.go); bodies are v1-verbatim (including the inline
// field-17 replication-space logic, kept identical to v1 rather than
// unified, so collect/transform stay symmetric by construction).
// ---------- paired walk: collect ID mappings iso -> prev ----------

type pairSpace map[uint64]map[uint64]bool

// collectPairs walks iso/prev graph pairs recording generation-local ID mappings per space; conflicts are reported, not fatal.
func collectPairs(isoG, prevG *Msg, mapsI GenMaps, isoPropByID, isoEventByID map[uint64]string) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	return walkPairs(isoG, prevG, mapsI, isoPropByID, isoEventByID, nil)
}

// pairWalker carries the mutable state of a paired walk (collectPairs).
type pairWalker struct {
	pairs        map[string]pairSpace
	prevVals     map[string]map[uint64]bool
	conflicts    []string
	evidence     flatMaps
	observations *[]idObservation
	mapsI        GenMaps
	isoPropByID  map[uint64]string
	isoEventByID map[uint64]string
	// Prev-generation indexes, present only on the walkPairsFull path.
	// They enable canonical-subtree matching in pairSubs/collectRulePairs;
	// legacy collectPairs callers (oracle/tests) keep positional pairing.
	mapsP           GenMaps
	prevPropByID    map[uint64]string
	prevEventByID   map[uint64]string
	hasPrevMaps     bool
	ctx             *generationContext
	isoEnumsByName  map[string]EnumInfo
	prevEnumsByName map[string]EnumInfo
	isoG, prevG     *Msg
	vi2, va2        map[string]*Msg
	fi2, fa2        map[string]*Msg
}

type rulePair struct{ iso, prev *Msg }

// A non-nil evidence map records only observed correspondences, including
// identities. A changed subcaller group contributes no positional evidence.
func walkPairs(isoG, prevG *Msg, mapsI GenMaps, isoPropByID, isoEventByID map[uint64]string, evidence flatMaps, observations ...*[]idObservation) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	return walkPairsFull(isoG, prevG, mapsI, GenMaps{}, isoPropByID, nil, isoEventByID, nil, false, evidence, observations...)
}

// walkPairsFull is walkPairs with both generations' indexes attached.
// With hasPrev set, same-name subcaller/rule groups are matched by
// canonical subtree first; positional pairing survives only as the
// evidence-mode fallback for edited bodies (see pairSubs).
func walkPairsFull(isoG, prevG *Msg, mapsI, mapsP GenMaps, isoPropByID, prevPropByID, isoEventByID, prevEventByID map[uint64]string, hasPrev bool, evidence flatMaps, observations ...*[]idObservation) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	w := &pairWalker{
		ctx:           processGeneration.Load(),
		pairs:         map[string]pairSpace{},
		prevVals:      map[string]map[uint64]bool{},
		evidence:      evidence,
		mapsI:         mapsI,
		isoPropByID:   isoPropByID,
		isoEventByID:  isoEventByID,
		mapsP:         mapsP,
		prevPropByID:  prevPropByID,
		prevEventByID: prevEventByID,
		hasPrevMaps:   hasPrev,
		isoG:          isoG,
		prevG:         prevG,
	}
	if hasPrev {
		if m, ok := enumIndexByName(mapsI); ok {
			w.isoEnumsByName = m
		}
		if m, ok := enumIndexByName(mapsP); ok {
			w.prevEnumsByName = m
		}
	}
	if len(observations) != 0 {
		w.observations = observations[0]
	}
	w.vi2, w.va2 = w.byID(isoG, graphFieldVariables), w.byID(prevG, graphFieldVariables)
	for k := range w.vi2 {
		if y, ok := w.va2[k]; ok {
			x := w.vi2[k]
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				if b, ok2 := msgVar(y, varDefFieldTypeID); ok2 {
					w.addPair("vartype", a, b, "Var "+k+"/TypeID")
				}
			}
			en := ""
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				en = w.mapsI.TypeByID[a]
			}
			if a, b := msgFirst(x, varDefFieldValue), msgFirst(y, varDefFieldValue); a != nil && b != nil {
				w.walkVV(a, b, "Var.Value", en)
			}
		}
	}
	w.fi2, w.fa2 = w.byID(isoG, graphFieldFunctions), w.byID(prevG, graphFieldFunctions)
	for k := range w.fi2 {
		if y, ok := w.fa2[k]; ok {
			w.walkFunc(w.fi2[k], y, "Func "+k)
		}
	}
	// Rename pass (full-incremental): members unmatched by normalized
	// key whose raw position ID exists exactly once on both sides
	// pair by raw ID (a rename changes the name half of the key only;
	// REA/probes prove raw position IDs survive renames).
	w.pairRenamed(graphFieldVariables, true)
	w.pairRenamed(graphFieldFunctions, false)
	rpairs := w.collectRulePairs()
	for _, pr := range rpairs {
		x, y := pr.iso, pr.prev
		if a, ok1 := msgVar(x, ruleFieldEventType); ok1 {
			if b, ok2 := msgVar(y, ruleFieldEventType); ok2 {
				w.addPair("event", a, b, "Rule.EventType")
			}
		}
		if a, b := msgFirst(x, ruleFieldCallerData), msgFirst(y, ruleFieldCallerData); a != nil && b != nil {
			w.walkFunc(a, b, "Rule.Caller")
		}
	}
	// injectivity check: two iso values must not map to same prev value
	for space, m := range w.pairs {
		rev := map[uint64]uint64{}
		for iv, fvs := range m {
			for fv := range fvs {
				if prev, exists := rev[fv]; exists && prev != iv {
					w.conflicts = append(w.conflicts, space+" prev value "+u64s(fv)+" claimed by multiple iso values")
				}
				rev[fv] = iv
			}
		}
	}
	return w.pairs, w.prevVals, w.conflicts
}

func (w *pairWalker) addPair(space string, iv, fv uint64, path string) {
	if w.observations != nil {
		*w.observations = append(*w.observations, idObservation{space, iv, fv, path})
	}
	if w.prevVals[space] == nil {
		w.prevVals[space] = map[uint64]bool{}
	}
	w.prevVals[space][fv] = true
	if w.evidence != nil {
		if w.evidence[space] == nil {
			w.evidence[space] = map[uint64]uint64{}
		}
		if old, ok := w.evidence[space][iv]; ok && old != fv {
			w.conflicts = append(w.conflicts, path+" inconsistent "+space+" mapping")
		}
		w.evidence[space][iv] = fv
	}
	if iv == fv {
		return
	}
	m := w.pairs[space]
	if m == nil {
		m = pairSpace{}
		w.pairs[space] = m
	}
	if m[iv] == nil {
		m[iv] = map[uint64]bool{}
	}
	m[iv][fv] = true
	if len(m[iv]) > 1 {
		w.conflicts = append(w.conflicts, path+" "+space+" iso="+u64s(iv)+" maps to multiple prev values")
	}
}

func (w *pairWalker) walkVV(vi, vf *Msg, path, enumName string) {
	if vi == nil || vf == nil {
		return
	}
	if enumName != "" {
		for i, x := range vi.V[varValueFieldIntValue] {
			if i < len(vf.V[varValueFieldIntValue]) {
				if xv, ok1 := x.(uint64); ok1 {
					if yv, ok2 := vf.V[varValueFieldIntValue][i].(uint64); ok2 {
						w.addPair("enum:"+enumName, xv, yv, path+"/IntValue")
					}
				}
			}
		}
	}
	for i := 0; i < len(msgList(vi, varValueFieldListValue)) && i < len(msgList(vf, varValueFieldListValue)); i++ {
		w.walkVV(msgList(vi, varValueFieldListValue)[i], msgList(vf, varValueFieldListValue)[i], path+"/ListValue", enumName)
	}
	if a, b := msgFirst(vi, varValueFieldFuncValue), msgFirst(vf, varValueFieldFuncValue); a != nil && b != nil {
		w.walkFunc(a, b, path+"/FuncValue")
	}
	if a, b := msgFirst(vi, varValueFieldMapValue), msgFirst(vf, varValueFieldMapValue); a != nil && b != nil {
		for i := 0; i < len(msgList(a, mapValueFieldKeys)) && i < len(msgList(b, mapValueFieldKeys)); i++ {
			w.walkVV(msgList(a, mapValueFieldKeys)[i], msgList(b, mapValueFieldKeys)[i], path+"/MapKeys", enumName)
		}
		for i := 0; i < len(msgList(a, mapValueFieldValues)) && i < len(msgList(b, mapValueFieldValues)); i++ {
			w.walkVV(msgList(a, mapValueFieldValues)[i], msgList(b, mapValueFieldValues)[i], path+"/MapValues", enumName)
		}
	}
}

func (w *pairWalker) pairField17IDs(vi, vf *Msg, path, space string, isoIndex map[uint64]string) {
	if vi == nil || vf == nil {
		return
	}
	for i, x := range vi.V[varValueFieldInt64Value] {
		if i < len(vf.V[varValueFieldInt64Value]) {
			if xv, ok1 := x.(uint64); ok1 {
				if _, known := isoIndex[xv]; known {
					if yv, ok2 := vf.V[varValueFieldInt64Value][i].(uint64); ok2 {
						w.addPair(space, xv, yv, path+"/Field17ID")
					}
				}
			}
		}
	}
	for i := 0; i < len(msgList(vi, varValueFieldListValue)) && i < len(msgList(vf, varValueFieldListValue)); i++ {
		w.pairField17IDs(msgList(vi, varValueFieldListValue)[i], msgList(vf, varValueFieldListValue)[i], path+"/ListValue", space, isoIndex)
	}
	if a, b := msgFirst(vi, varValueFieldMapValue), msgFirst(vf, varValueFieldMapValue); a != nil && b != nil {
		for i := 0; i < len(msgList(a, mapValueFieldKeys)) && i < len(msgList(b, mapValueFieldKeys)); i++ {
			w.pairField17IDs(msgList(a, mapValueFieldKeys)[i], msgList(b, mapValueFieldKeys)[i], path+"/MapKeys", space, isoIndex)
		}
		for i := 0; i < len(msgList(a, mapValueFieldValues)) && i < len(msgList(b, mapValueFieldValues)); i++ {
			w.pairField17IDs(msgList(a, mapValueFieldValues)[i], msgList(b, mapValueFieldValues)[i], path+"/MapValues", space, isoIndex)
		}
	}
}

func (w *pairWalker) walkFunc(fi, ff *Msg, path string) {
	if fi == nil || ff == nil {
		return
	}
	// A parameter at the same index may now invoke a different
	// function. It cannot witness a signature translation.
	if msgStr(fi, funcCallerFieldName) != msgStr(ff, funcCallerFieldName) {
		return
	}
	if a, ok1 := msgVar(fi, funcCallerFieldType); ok1 {
		if b, ok2 := msgVar(ff, funcCallerFieldType); ok2 {
			w.addPair("sigtype", a, b, path+"/Type")
		}
	}
	if a, ok1 := msgVar(fi, funcCallerFieldReturnType); ok1 {
		if b, ok2 := msgVar(ff, funcCallerFieldReturnType); ok2 {
			w.addPair("rtype", a, b, path+"/ReturnType")
		}
	}
	for i, x := range msgPacked(fi, funcCallerFieldParamTypes) {
		if ylist := msgPacked(ff, funcCallerFieldParamTypes); i < len(ylist) {
			w.addPair("defparam", x, ylist[i], path+"/ParamTypes/"+strconv.Itoa(i))
		}
	}
	for i, x := range msgList(fi, funcCallerFieldDefParamInfos) {
		if i >= len(msgList(ff, funcCallerFieldDefParamInfos)) {
			break
		}
		y := msgList(ff, funcCallerFieldDefParamInfos)[i]
		if a, ok1 := msgVar(x, funcDefParamFieldType); ok1 {
			if b, ok2 := msgVar(y, funcDefParamFieldType); ok2 {
				w.addPair("defparam", a, b, path+"/DefParam.Type/"+strconv.Itoa(i))
			}
		}
		if a, ok1 := msgVar(x, funcDefParamFieldOutType); ok1 {
			if b, ok2 := msgVar(y, funcDefParamFieldOutType); ok2 {
				w.addPair("defparam", a, b, path+"/DefParam.OutType/"+strconv.Itoa(i))
			}
		}
	}
	pts := msgPacked(fi, funcCallerFieldParamTypes)
	for i, x := range msgList(fi, funcCallerFieldParams) {
		if i >= len(msgList(ff, funcCallerFieldParams)) {
			break
		}
		en := ""
		if i < len(pts) {
			en = w.mapsI.TypeByID[pts[i]]
		} else if i < len(msgList(fi, funcCallerFieldDefParamInfos)) {
			if dt, ok := msgVar(msgList(fi, funcCallerFieldDefParamInfos)[i], funcDefParamFieldType); ok {
				en = w.mapsI.TypeByID[dt]
			}
		}
		w.walkVV(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", en)
		if replSpace := w.ctx.operandSpace(fi, i); replSpace == "prop" {
			w.pairField17IDs(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", "prop", w.isoPropByID)
		} else if replSpace == "event" {
			w.pairField17IDs(x, msgList(ff, funcCallerFieldParams)[i], path+"/Params", "event", w.isoEventByID)
		}
	}
	w.pairSubs(msgList(fi, funcCallerFieldSubCallerData), msgList(ff, funcCallerFieldSubCallerData), path)
}

func (w *pairWalker) pairSubs(listI, listF []*Msg, path string) {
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
			if w.evidence == nil {
				w.conflicts = append(w.conflicts, "subcaller group size mismatch for "+nm+" at "+path+" prev="+strconv.Itoa(len(listF2))+" iso="+strconv.Itoa(len(listI2)))
			}
			continue
		}
		if !w.hasPrevMaps {
			for idx := range listI2 {
				w.walkFunc(listI2[idx], listF2[idx], path+"/Sub")
			}
			continue
		}
		isoKeys := make([]string, len(listI2))
		for i, f := range listI2 {
			isoKeys[i] = w.matchKey(f, true)
		}
		prevKeys := make([]string, len(listF2))
		for i, f := range listF2 {
			prevKeys[i] = w.matchKey(f, false)
		}
		matched, remI, remF := canonicalMatchKeys(isoKeys, prevKeys)
		for _, pr := range matched {
			w.walkFunc(listI2[pr[0]], listF2[pr[1]], path+"/Sub")
		}
		if w.evidence != nil {
			// Body-edit evidence mode: edited bodies have no canonical
			// counterpart; relative order within the remainder is the
			// only admissible witness, and the remap plan's declaration
			// checks arbitrate the harvested pairs.
			for k := range remI {
				w.walkFunc(listI2[remI[k]], listF2[remF[k]], path+"/Sub")
			}
		} else if len(remI) > 0 {
			w.conflicts = append(w.conflicts, "subcaller canonical mismatch for "+nm+" at "+path+" unmatched="+strconv.Itoa(len(remI)))
		}
	}
}

// matchKey renders a caller in its own generation's name space for
// cross-generation subtree matching. Unnamed type IDs render as "#<n>"
// per generation, so they are stripped: identical bodies whose only
// difference is generation-local numbering still match, while literal
// or named-type differences keep keys distinct.
func (w *pairWalker) matchKey(f *Msg, iso bool) string {
	var s string
	if iso {
		s = canonFuncStr(w.ctx, f, w.mapsI, w.isoEnumsByName, w.isoPropByID, w.isoEventByID, nil)
	} else {
		s = canonFuncStr(w.ctx, f, w.mapsP, w.prevEnumsByName, w.prevPropByID, w.prevEventByID, nil)
	}
	return stripUnnamedIDs(s)
}

func stripUnnamedIDs(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '#' {
			b = append(b, '#')
			for i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
				i++
			}
			continue
		}
		b = append(b, s[i])
	}
	return string(b)
}

// canonicalMatchKeys pairs indices whose keys are equal and unique on
// both sides. Remainders keep their original relative order.
func canonicalMatchKeys(isoKeys, prevKeys []string) (matched [][2]int, remI, remF []int) {
	isoCount := map[string]int{}
	for _, k := range isoKeys {
		isoCount[k]++
	}
	prevCount := map[string]int{}
	prevIndex := map[string]int{}
	for j, k := range prevKeys {
		prevCount[k]++
		prevIndex[k] = j
	}
	usedF := map[int]bool{}
	for i, k := range isoKeys {
		j, ok := prevIndex[k]
		if !ok || isoCount[k] != 1 || prevCount[k] != 1 {
			remI = append(remI, i)
			continue
		}
		matched = append(matched, [2]int{i, j})
		usedF[j] = true
	}
	for j := range prevKeys {
		if !usedF[j] {
			remF = append(remF, j)
		}
	}
	return matched, remI, remF
}

func (w *pairWalker) byID(dec *Msg, field int) map[string]*Msg {
	out := map[string]*Msg{}
	for _, e := range msgList(dec, field) {
		if id := msgStr(e, 1); id != "" {
			k := normMemberID(id) + "|" + msgStr(e, 2)
			if _, dup := out[k]; dup {
				w.conflicts = append(w.conflicts, "duplicate normalized member key "+k)
			}
			out[k] = e
		}
	}
	return out
}

func (w *pairWalker) pairRenamed(field int, walkVars bool) {
	prevByRaw := map[string]*Msg{}
	prevRawCount := map[string]int{}
	for _, e := range msgList(w.prevG, field) {
		r := msgStr(e, 1)
		prevByRaw[r] = e
		prevRawCount[r]++
	}
	isoRawCount := map[string]int{}
	for _, e := range msgList(w.isoG, field) {
		isoRawCount[msgStr(e, 1)]++
	}
	for _, x := range msgList(w.isoG, field) {
		key := normMemberID(msgStr(x, 1)) + "|" + msgStr(x, 2)
		matchedMap := w.va2
		if !walkVars {
			matchedMap = w.fa2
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
		matchedPrevMap := w.vi2
		if !walkVars {
			matchedPrevMap = w.fi2
		}
		if _, matchedPrev := matchedPrevMap[prevKey]; matchedPrev {
			continue
		}
		if walkVars {
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				if b, ok2 := msgVar(y, varDefFieldTypeID); ok2 {
					w.addPair("vartype", a, b, "Var.TypeID")
				}
			}
			en := ""
			if a, ok1 := msgVar(x, varDefFieldTypeID); ok1 {
				en = w.mapsI.TypeByID[a]
			}
			if a, b := msgFirst(x, varDefFieldValue), msgFirst(y, varDefFieldValue); a != nil && b != nil {
				w.walkVV(a, b, "Var.Value", en)
			}
		} else {
			w.walkFunc(x, y, "Func")
		}
	}
}

func (w *pairWalker) collectRulePairs() []rulePair {
	var rpairs []rulePair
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
	isoRules := msgList(w.isoG, graphFieldRules)
	prevRules := msgList(w.prevG, graphFieldRules)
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
				w.conflicts = append(w.conflicts, "rule unmatched by normalized key "+normKey(r))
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
				w.conflicts = append(w.conflicts, "rule group size mismatch for "+nm)
				continue
			}
			if !w.hasPrevMaps {
				for idx := range listI {
					rpairs = append(rpairs, rulePair{listI[idx], listF[idx]})
				}
				continue
			}
			ruleKey := func(r *Msg, iso bool) string {
				c := msgFirst(r, ruleFieldCallerData)
				if c == nil {
					return ""
				}
				evName := ""
				if id, ok := msgVar(r, ruleFieldEventType); ok {
					if iso {
						evName = w.isoEventByID[id]
					} else {
						evName = w.prevEventByID[id]
					}
				}
				return evName + "|" + w.matchKey(c, iso)
			}
			isoKeys := make([]string, len(listI))
			for i, r := range listI {
				isoKeys[i] = ruleKey(r, true)
			}
			prevKeys := make([]string, len(listF))
			for i, r := range listF {
				prevKeys[i] = ruleKey(r, false)
			}
			matched, remI, remF := canonicalMatchKeys(isoKeys, prevKeys)
			for _, pr := range matched {
				rpairs = append(rpairs, rulePair{listI[pr[0]], listF[pr[1]]})
			}
			if w.evidence != nil {
				for k := range remI {
					rpairs = append(rpairs, rulePair{listI[remI[k]], listF[remF[k]]})
				}
			} else if len(remI) > 0 {
				w.conflicts = append(w.conflicts, "rule canonical mismatch for "+nm)
			}
		}
	}
	return rpairs
}
