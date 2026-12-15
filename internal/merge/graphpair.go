package merge

import (
	"strconv"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// graphpair: paired-walk ID mapping (CollectPairs) and iso->prev graph
// transform (TransformGraph) for merge-serve. Ported from
// wrapper/merge.go (v1) per docs/audits/v2-wrapper-design.md
// section 1.1 (graphpair.go); bodies are v1-verbatim (including the inline
// field-17 replication-space logic, kept identical to v1 rather than
// unified, so collect/transform stay symmetric by construction).
// ---------- paired walk: collect ID mappings iso -> prev ----------

type PairSpace map[uint64]map[uint64]bool

// CollectPairs walks iso/prev graph pairs recording generation-local ID mappings per space; conflicts are reported, not fatal.
func CollectPairs(ctx *generation.Context, isoG, prevG *compwire.Msg, mapsI generation.GenMaps, isoPropByID, isoEventByID map[uint64]string) (map[string]PairSpace, map[string]map[uint64]bool, []string) {
	return walkPairs(ctx, isoG, prevG, mapsI, isoPropByID, isoEventByID, nil)
}

// pairWalker carries the mutable state of a paired walk (CollectPairs).
type pairWalker struct {
	pairs        map[string]PairSpace
	prevVals     map[string]map[uint64]bool
	conflicts    []string
	evidence     FlatMaps
	observations *[]idObservation
	mapsI        generation.GenMaps
	isoPropByID  map[uint64]string
	isoEventByID map[uint64]string
	// Prev-generation indexes, present only on the WalkPairsFull path.
	// They enable canonical-subtree matching in pairSubs/collectRulePairs;
	// legacy CollectPairs callers (oracle/tests) keep positional pairing.
	mapsP           generation.GenMaps
	prevPropByID    map[uint64]string
	prevEventByID   map[uint64]string
	hasPrevMaps     bool
	ctx             *generation.Context
	isoEnumsByName  map[string]generation.EnumInfo
	prevEnumsByName map[string]generation.EnumInfo
	isoG, prevG     *compwire.Msg
	vi2, va2        map[string]*compwire.Msg
	fi2, fa2        map[string]*compwire.Msg
}

type rulePair struct{ iso, prev *compwire.Msg }

// A non-nil evidence map records only observed correspondences, including
// identities. A changed subcaller group contributes no positional evidence.
func walkPairs(ctx *generation.Context, isoG, prevG *compwire.Msg, mapsI generation.GenMaps, isoPropByID, isoEventByID map[uint64]string, evidence FlatMaps, observations ...*[]idObservation) (map[string]PairSpace, map[string]map[uint64]bool, []string) {
	return WalkPairsFull(ctx, isoG, prevG, mapsI, generation.GenMaps{}, isoPropByID, nil, isoEventByID, nil, false, evidence, observations...)
}

// WalkPairsFull is walkPairs with both generations' indexes attached.
// With hasPrev set, same-name subcaller/rule groups are matched by
// canonical subtree first; positional pairing survives only as the
// evidence-mode fallback for edited bodies (see pairSubs).
func WalkPairsFull(ctx *generation.Context, isoG, prevG *compwire.Msg, mapsI, mapsP generation.GenMaps, isoPropByID, prevPropByID, isoEventByID, prevEventByID map[uint64]string, hasPrev bool, evidence FlatMaps, observations ...*[]idObservation) (map[string]PairSpace, map[string]map[uint64]bool, []string) {
	w := &pairWalker{
		ctx:           ctx,
		pairs:         map[string]PairSpace{},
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
		if m, ok := generation.EnumIndexByName(mapsI); ok {
			w.isoEnumsByName = m
		}
		if m, ok := generation.EnumIndexByName(mapsP); ok {
			w.prevEnumsByName = m
		}
	}
	if len(observations) != 0 {
		w.observations = observations[0]
	}
	w.vi2, w.va2 = w.byID(isoG, compwire.GraphFieldVariables), w.byID(prevG, compwire.GraphFieldVariables)
	for k := range w.vi2 {
		if y, ok := w.va2[k]; ok {
			x := w.vi2[k]
			if a, ok1 := compwire.MsgVar(x, compwire.VarDefFieldTypeID); ok1 {
				if b, ok2 := compwire.MsgVar(y, compwire.VarDefFieldTypeID); ok2 {
					w.addPair("vartype", a, b, "Var "+k+"/TypeID")
				}
			}
			en := ""
			if a, ok1 := compwire.MsgVar(x, compwire.VarDefFieldTypeID); ok1 {
				en = w.mapsI.TypeByID[a]
			}
			if a, b := compwire.MsgFirst(x, compwire.VarDefFieldValue), compwire.MsgFirst(y, compwire.VarDefFieldValue); a != nil && b != nil {
				w.walkVV(a, b, "Var.Value", en)
			}
		}
	}
	w.fi2, w.fa2 = w.byID(isoG, compwire.GraphFieldFunctions), w.byID(prevG, compwire.GraphFieldFunctions)
	for k := range w.fi2 {
		if y, ok := w.fa2[k]; ok {
			w.walkFunc(w.fi2[k], y, "Func "+k, true)
		}
	}
	// Rename pass (full-incremental): members unmatched by normalized
	// key whose raw position ID exists exactly once on both sides
	// pair by raw ID (a rename changes the name half of the key only;
	// REA/probes prove raw position IDs survive renames).
	w.pairRenamed(compwire.GraphFieldVariables, true)
	w.pairRenamed(compwire.GraphFieldFunctions, false)
	rpairs := w.collectRulePairs()
	for _, pr := range rpairs {
		x, y := pr.iso, pr.prev
		if a, ok1 := compwire.MsgVar(x, compwire.RuleFieldEventType); ok1 {
			if b, ok2 := compwire.MsgVar(y, compwire.RuleFieldEventType); ok2 {
				w.addPair("event", a, b, "Rule.EventType")
			}
		}
		if a, b := compwire.MsgFirst(x, compwire.RuleFieldCallerData), compwire.MsgFirst(y, compwire.RuleFieldCallerData); a != nil && b != nil {
			w.walkFunc(a, b, "Rule.Caller", false)
		}
	}
	// injectivity check: two iso values must not map to same prev value
	for space, m := range w.pairs {
		rev := map[uint64]uint64{}
		for iv, fvs := range m {
			for fv := range fvs {
				if prev, exists := rev[fv]; exists && prev != iv {
					w.conflicts = append(w.conflicts, space+" prev value "+generation.U64s(fv)+" claimed by multiple iso values")
				}
				rev[fv] = iv
			}
		}
	}
	return w.pairs, w.prevVals, w.conflicts
}

func (w *pairWalker) addPair(space string, iv, fv uint64, path string) {
	w.addPairObs(space, iv, fv, path, false)
}

// addPairObs is addPair with the typed declared flag for sigtype
// observations (see idObservation.declared).
func (w *pairWalker) addPairObs(space string, iv, fv uint64, path string, declared bool) {
	if w.observations != nil {
		*w.observations = append(*w.observations, idObservation{space: space, from: iv, to: fv, field: path, declared: declared})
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
		m = PairSpace{}
		w.pairs[space] = m
	}
	if m[iv] == nil {
		m[iv] = map[uint64]bool{}
	}
	m[iv][fv] = true
	if len(m[iv]) > 1 {
		w.conflicts = append(w.conflicts, path+" "+space+" iso="+generation.U64s(iv)+" maps to multiple prev values")
	}
}

func (w *pairWalker) walkVV(vi, vf *compwire.Msg, path, enumName string) {
	if vi == nil || vf == nil {
		return
	}
	if enumName != "" {
		for i, x := range vi.V[compwire.VarValueFieldIntValue] {
			if i < len(vf.V[compwire.VarValueFieldIntValue]) {
				if xv, ok1 := x.(uint64); ok1 {
					if yv, ok2 := vf.V[compwire.VarValueFieldIntValue][i].(uint64); ok2 {
						w.addPair("enum:"+enumName, xv, yv, path+"/IntValue")
					}
				}
			}
		}
	}
	for _, pr := range generation.ZipMsgPairs(compwire.MsgList(vi, compwire.VarValueFieldListValue), compwire.MsgList(vf, compwire.VarValueFieldListValue)) {
		w.walkVV(pr[0], pr[1], path+"/ListValue", enumName)
	}
	if a, b := compwire.MsgFirst(vi, compwire.VarValueFieldFuncValue), compwire.MsgFirst(vf, compwire.VarValueFieldFuncValue); a != nil && b != nil {
		w.walkFunc(a, b, path+"/FuncValue", false)
	}
	if a, b := compwire.MsgFirst(vi, compwire.VarValueFieldMapValue), compwire.MsgFirst(vf, compwire.VarValueFieldMapValue); a != nil && b != nil {
		ak, av := generation.VvMapParts(a)
		bk, bv := generation.VvMapParts(b)
		for _, pr := range generation.ZipMsgPairs(ak, bk) {
			w.walkVV(pr[0], pr[1], path+"/MapKeys", enumName)
		}
		for _, pr := range generation.ZipMsgPairs(av, bv) {
			w.walkVV(pr[0], pr[1], path+"/MapValues", enumName)
		}
	}
}

func (w *pairWalker) pairField17IDs(vi, vf *compwire.Msg, path, space string, isoIndex map[uint64]string) {
	if vi == nil || vf == nil {
		return
	}
	for i, x := range vi.V[compwire.VarValueFieldInt64Value] {
		if i < len(vf.V[compwire.VarValueFieldInt64Value]) {
			if xv, ok1 := x.(uint64); ok1 {
				if _, known := isoIndex[xv]; known {
					if yv, ok2 := vf.V[compwire.VarValueFieldInt64Value][i].(uint64); ok2 {
						w.addPair(space, xv, yv, path+"/Field17ID")
					}
				}
			}
		}
	}
	for _, pr := range generation.ZipMsgPairs(compwire.MsgList(vi, compwire.VarValueFieldListValue), compwire.MsgList(vf, compwire.VarValueFieldListValue)) {
		w.pairField17IDs(pr[0], pr[1], path+"/ListValue", space, isoIndex)
	}
	if a, b := compwire.MsgFirst(vi, compwire.VarValueFieldMapValue), compwire.MsgFirst(vf, compwire.VarValueFieldMapValue); a != nil && b != nil {
		ak, av := generation.VvMapParts(a)
		bk, bv := generation.VvMapParts(b)
		for _, pr := range generation.ZipMsgPairs(ak, bk) {
			w.pairField17IDs(pr[0], pr[1], path+"/MapKeys", space, isoIndex)
		}
		for _, pr := range generation.ZipMsgPairs(av, bv) {
			w.pairField17IDs(pr[0], pr[1], path+"/MapValues", space, isoIndex)
		}
	}
}

// walkFunc walks one caller pair. declared is true only when fi/ff
// are a declared graph member function (top-level member or renamed
// member), marking its own Type observation as the func-point type;
// every nested context (Sub, FuncValue, Rule.Caller) passes false.
func (w *pairWalker) walkFunc(fi, ff *compwire.Msg, path string, declared bool) {
	if fi == nil || ff == nil {
		return
	}
	// A parameter at the same index may now invoke a different
	// function. It cannot witness a signature translation.
	if compwire.MsgStr(fi, compwire.FuncCallerFieldName) != compwire.MsgStr(ff, compwire.FuncCallerFieldName) {
		return
	}
	if a, ok1 := compwire.MsgVar(fi, compwire.FuncCallerFieldType); ok1 {
		if b, ok2 := compwire.MsgVar(ff, compwire.FuncCallerFieldType); ok2 {
			w.addPairObs("sigtype", a, b, path+"/Type", declared)
		}
	}
	if a, ok1 := compwire.MsgVar(fi, compwire.FuncCallerFieldReturnType); ok1 {
		if b, ok2 := compwire.MsgVar(ff, compwire.FuncCallerFieldReturnType); ok2 {
			w.addPair("rtype", a, b, path+"/ReturnType")
		}
	}
	for i, x := range compwire.MsgPacked(fi, compwire.FuncCallerFieldParamTypes) {
		if ylist := compwire.MsgPacked(ff, compwire.FuncCallerFieldParamTypes); i < len(ylist) {
			w.addPair("defparam", x, ylist[i], path+"/ParamTypes/"+strconv.Itoa(i))
		}
	}
	for i, x := range compwire.MsgList(fi, compwire.FuncCallerFieldDefParamInfos) {
		if i >= len(compwire.MsgList(ff, compwire.FuncCallerFieldDefParamInfos)) {
			break
		}
		y := compwire.MsgList(ff, compwire.FuncCallerFieldDefParamInfos)[i]
		if a, ok1 := compwire.MsgVar(x, compwire.FuncDefParamFieldType); ok1 {
			if b, ok2 := compwire.MsgVar(y, compwire.FuncDefParamFieldType); ok2 {
				w.addPair("defparam", a, b, path+"/DefParam.Type/"+strconv.Itoa(i))
			}
		}
		if a, ok1 := compwire.MsgVar(x, compwire.FuncDefParamFieldOutType); ok1 {
			if b, ok2 := compwire.MsgVar(y, compwire.FuncDefParamFieldOutType); ok2 {
				w.addPair("defparam", a, b, path+"/DefParam.OutType/"+strconv.Itoa(i))
			}
		}
	}
	pts := compwire.MsgPacked(fi, compwire.FuncCallerFieldParamTypes)
	for i, x := range compwire.MsgList(fi, compwire.FuncCallerFieldParams) {
		if i >= len(compwire.MsgList(ff, compwire.FuncCallerFieldParams)) {
			break
		}
		en := ""
		if i < len(pts) {
			en = w.mapsI.TypeByID[pts[i]]
		} else if i < len(compwire.MsgList(fi, compwire.FuncCallerFieldDefParamInfos)) {
			if dt, ok := compwire.MsgVar(compwire.MsgList(fi, compwire.FuncCallerFieldDefParamInfos)[i], compwire.FuncDefParamFieldType); ok {
				en = w.mapsI.TypeByID[dt]
			}
		}
		w.walkVV(x, compwire.MsgList(ff, compwire.FuncCallerFieldParams)[i], path+"/Params", en)
		if replSpace := w.ctx.OperandSpace(fi, i); replSpace == "prop" {
			w.pairField17IDs(x, compwire.MsgList(ff, compwire.FuncCallerFieldParams)[i], path+"/Params", "prop", w.isoPropByID)
		} else if replSpace == "event" {
			w.pairField17IDs(x, compwire.MsgList(ff, compwire.FuncCallerFieldParams)[i], path+"/Params", "event", w.isoEventByID)
		}
	}
	w.pairSubs(compwire.MsgList(fi, compwire.FuncCallerFieldSubCallerData), compwire.MsgList(ff, compwire.FuncCallerFieldSubCallerData), path)
}

func (w *pairWalker) pairSubs(listI, listF []*compwire.Msg, path string) {
	groupOf := func(list []*compwire.Msg) map[string][]*compwire.Msg {
		groups := map[string][]*compwire.Msg{}
		for _, e := range list {
			nm := compwire.MsgStr(e, compwire.FuncCallerFieldName)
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
				w.walkFunc(listI2[idx], listF2[idx], path+"/Sub", false)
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
			w.walkFunc(listI2[pr[0]], listF2[pr[1]], path+"/Sub", false)
		}
		if w.evidence != nil {
			// Body-edit evidence mode: edited bodies have no canonical
			// counterpart; relative order within the remainder is the
			// only admissible witness, and the remap plan's declaration
			// checks arbitrate the harvested pairs.
			for k := range remI {
				w.walkFunc(listI2[remI[k]], listF2[remF[k]], path+"/Sub", false)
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
func (w *pairWalker) matchKey(f *compwire.Msg, iso bool) string {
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

func (w *pairWalker) byID(dec *compwire.Msg, field int) map[string]*compwire.Msg {
	out := map[string]*compwire.Msg{}
	for _, e := range compwire.MsgList(dec, field) {
		if id := compwire.MsgStr(e, 1); id != "" {
			k := normMemberID(id) + "|" + compwire.MsgStr(e, 2)
			if _, dup := out[k]; dup {
				w.conflicts = append(w.conflicts, "duplicate normalized member key "+k)
			}
			out[k] = e
		}
	}
	return out
}

func (w *pairWalker) pairRenamed(field int, walkVars bool) {
	prevByRaw := map[string]*compwire.Msg{}
	prevRawCount := map[string]int{}
	for _, e := range compwire.MsgList(w.prevG, field) {
		r := compwire.MsgStr(e, 1)
		prevByRaw[r] = e
		prevRawCount[r]++
	}
	isoRawCount := map[string]int{}
	for _, e := range compwire.MsgList(w.isoG, field) {
		isoRawCount[compwire.MsgStr(e, 1)]++
	}
	for _, x := range compwire.MsgList(w.isoG, field) {
		key := normMemberID(compwire.MsgStr(x, 1)) + "|" + compwire.MsgStr(x, 2)
		matchedMap := w.va2
		if !walkVars {
			matchedMap = w.fa2
		}
		if _, matched := matchedMap[key]; matched {
			continue
		}
		raw := compwire.MsgStr(x, 1)
		y, ok := prevByRaw[raw]
		if !ok || prevRawCount[raw] != 1 || isoRawCount[raw] != 1 {
			continue
		}
		prevKey := normMemberID(raw) + "|" + compwire.MsgStr(y, 2)
		matchedPrevMap := w.vi2
		if !walkVars {
			matchedPrevMap = w.fi2
		}
		if _, matchedPrev := matchedPrevMap[prevKey]; matchedPrev {
			continue
		}
		if walkVars {
			if a, ok1 := compwire.MsgVar(x, compwire.VarDefFieldTypeID); ok1 {
				if b, ok2 := compwire.MsgVar(y, compwire.VarDefFieldTypeID); ok2 {
					w.addPair("vartype", a, b, "Var.TypeID")
				}
			}
			en := ""
			if a, ok1 := compwire.MsgVar(x, compwire.VarDefFieldTypeID); ok1 {
				en = w.mapsI.TypeByID[a]
			}
			if a, b := compwire.MsgFirst(x, compwire.VarDefFieldValue), compwire.MsgFirst(y, compwire.VarDefFieldValue); a != nil && b != nil {
				w.walkVV(a, b, "Var.Value", en)
			}
		} else {
			w.walkFunc(x, y, "Func", true)
		}
	}
}

func (w *pairWalker) collectRulePairs() []rulePair {
	var rpairs []rulePair
	ruleCaller := func(r *compwire.Msg) (string, string) {
		if c := compwire.MsgFirst(r, compwire.RuleFieldCallerData); c != nil {
			return compwire.MsgStr(c, compwire.FuncCallerFieldID), compwire.MsgStr(c, compwire.FuncCallerFieldName)
		}
		return "", ""
	}
	normKey := func(r *compwire.Msg) string {
		id, nm := ruleCaller(r)
		return normMemberID(id) + "|" + nm
	}
	isoRules := compwire.MsgList(w.isoG, compwire.GraphFieldRules)
	prevRules := compwire.MsgList(w.prevG, compwire.GraphFieldRules)
	byNormI := map[string]*compwire.Msg{}
	byNormF := map[string]*compwire.Msg{}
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
		groupOf := func(list []*compwire.Msg) map[string][]*compwire.Msg {
			groups := map[string][]*compwire.Msg{}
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
			ruleKey := func(r *compwire.Msg, iso bool) string {
				c := compwire.MsgFirst(r, compwire.RuleFieldCallerData)
				if c == nil {
					return ""
				}
				evName := ""
				if id, ok := compwire.MsgVar(r, compwire.RuleFieldEventType); ok {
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
