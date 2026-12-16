package merge

import (
	"fmt"
	"sort"
	"strings"

	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// canon: canonical-form comparators for stub-vs-iso comparison —
// ReprVarLocal/reprValsLocal, resolveTypeID, canonVarValueStr,
// canonFuncStr, CanonGraphStr and replSpaceOfFunc. Ported from
// wrapper/stubshadow.go (v1) per
// docs/audits/v2-wrapper-design.md section 1.1 (stub.go canon role);
// mechanically split out of stubserve.go, bodies v1-verbatim.

// ReprVarLocal renders a varint field for canonical comparison (dash when absent).
func ReprVarLocal(m *compwire.Msg, f int) string {
	if v, ok := compwire.MsgVar(m, f); ok {
		return generation.U64s(v)
	}
	return "-"
}

// reprValsLocal renders a field occurrence list for canonical comparison.
func reprValsLocal(vals []any) string {
	parts := make([]string, 0, len(vals))
	for _, x := range vals {
		switch t := x.(type) {
		case uint64:
			parts = append(parts, generation.U64s(t))
		case string:
			parts = append(parts, fmt.Sprintf("%q", t))
		case []uint64:
			sub := make([]string, len(t))
			for i, v := range t {
				sub[i] = generation.U64s(v)
			}
			parts = append(parts, "["+strings.Join(sub, ",")+"]")
		case []byte:
			parts = append(parts, fmt.Sprintf("%d:%x", len(t), t))
		default:
			parts = append(parts, "?")
		}
	}
	return strings.Join(parts, ",")
}

// resolveTypeIDTr is resolveTypeID with an optional cross-generation
// translation for unnamed IDs: when the ID has no TypeMap name in this
// generation but the pair correspondence (iso -> prev, from
// CollectPairs) knows its counterpart, render the counterpart number.
// This is what makes canonical comparison generation-neutral for
// unnamed logic types (>= 100000) whose allocation drifts per
// generation — the parallel-iso oracle renders the iso side through
// it (paralleliso.go), everything else passes nil.
func resolveTypeIDTr(maps generation.GenMaps, id uint64, tr map[uint64]uint64) string {
	if n, ok := maps.TypeByID[id]; ok {
		return n
	}
	if tr != nil {
		if pid, ok := tr[id]; ok {
			return fmt.Sprintf("#%d", pid)
		}
	}
	return fmt.Sprintf("#%d", id)
}

// canonVarValueStr renders a VarValue in name space (IDs resolved) for cross-generation comparison.
func canonVarValueStr(genCtx *generation.Context, v *compwire.Msg, maps generation.GenMaps, enumsByName map[string]generation.EnumInfo, propNames, eventNames map[uint64]string, enumCtx, replSpace string, typeTr map[uint64]uint64) string {
	if v == nil {
		return "nil"
	}
	nums := make([]int, 0, len(v.V))
	for n := range v.V {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	parts := []string{}
	for _, num := range nums {
		vals := v.V[num]
		name := ""
		if spec, ok := compwire.Schemas["VarValue"][num]; ok {
			name = spec.Name
		} else {
			name = fmt.Sprintf("f%d", num)
		}
		switch num {
		case compwire.VarValueFieldIntValue:
			if enumCtx != "" {
				if ei, ok := enumsByName[enumCtx]; ok {
					items := make([]string, 0, len(vals))
					for _, x := range vals {
						if u, ok2 := x.(uint64); ok2 {
							if item, ok3 := ei.Rev[u]; ok3 {
								items = append(items, item)
							} else {
								items = append(items, "#"+generation.U64s(u))
							}
						}
					}
					parts = append(parts, name+"="+strings.Join(items, ","))
					continue
				}
			}
			parts = append(parts, name+"="+reprValsLocal(vals))
		case compwire.VarValueFieldInt64Value:
			items := make([]string, 0, len(vals))
			for _, x := range vals {
				u, ok := x.(uint64)
				if !ok {
					items = append(items, "?")
					continue
				}
				if replSpace == "prop" {
					if n2, exists := propNames[u]; exists {
						items = append(items, n2)
					} else {
						items = append(items, "#"+generation.U64s(u))
					}
				} else if replSpace == "event" {
					if n2, exists := eventNames[u]; exists {
						items = append(items, n2)
					} else {
						items = append(items, "#"+generation.U64s(u))
					}
				} else {
					items = append(items, generation.U64s(u))
				}
			}
			parts = append(parts, name+"="+strings.Join(items, ","))
		case compwire.VarValueFieldListValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*compwire.Msg); ok {
					sub = append(sub, canonVarValueStr(genCtx, sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace, typeTr))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case compwire.VarValueFieldFuncValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*compwire.Msg); ok {
					sub = append(sub, canonFuncStr(genCtx, sm, maps, enumsByName, propNames, eventNames, typeTr))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case compwire.VarValueFieldMapValue:
			var sub []string
			for _, x := range vals {
				mv, ok := x.(*compwire.Msg)
				if !ok || mv == nil {
					continue
				}
				var ks, vs []string
				mk, mvals := generation.VvMapParts(mv)
				for _, sm := range mk {
					ks = append(ks, canonVarValueStr(genCtx, sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace, typeTr))
				}
				for _, sm := range mvals {
					vs = append(vs, canonVarValueStr(genCtx, sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace, typeTr))
				}
				sub = append(sub, "K["+strings.Join(ks, ";")+"]V["+strings.Join(vs, ";")+"]")
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case compwire.VarValueFieldBigFloatValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*compwire.Msg); ok {
					sub = append(sub, "M"+ReprVarLocal(sm, compwire.BigFloatValueFieldMantissa)+"E"+ReprVarLocal(sm, compwire.BigFloatValueFieldExponent))
				} else {
					sub = append(sub, "?")
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		default:
			parts = append(parts, name+"="+reprValsLocal(vals))
		}
	}
	return strings.Join(parts, ";")
}

// canonFuncStr renders a FuncCaller canonically: normalised member IDs, resolved type names, recursed params.
func canonFuncStr(genCtx *generation.Context, f *compwire.Msg, maps generation.GenMaps, enumsByName map[string]generation.EnumInfo, propNames, eventNames map[uint64]string, typeTr map[uint64]uint64) string {

	defs := compwire.MsgList(f, compwire.FuncCallerFieldDefParamInfos)
	var defStrs []string
	for _, d := range defs {
		tn := "-"
		if v, ok := compwire.MsgVar(d, compwire.FuncDefParamFieldType); ok {
			tn = resolveTypeIDTr(maps, v, typeTr)
		}
		on := "-"
		if v, ok := compwire.MsgVar(d, compwire.FuncDefParamFieldOutType); ok {
			on = resolveTypeIDTr(maps, v, typeTr)
		}
		defStrs = append(defStrs, ReprVarLocal(d, compwire.FuncDefParamFieldIsUpvalue)+"|"+tn+"|"+on)
	}
	var params []string
	for i, p := range compwire.MsgList(f, compwire.FuncCallerFieldParams) {
		ctx := ""
		if i < len(defs) {
			if dt, ok := compwire.MsgVar(defs[i], compwire.FuncDefParamFieldType); ok {
				tn := resolveTypeIDTr(maps, dt, typeTr)
				if _, isEnum := enumsByName[tn]; isEnum {
					ctx = tn
				}
			}
		}
		params = append(params, canonVarValueStr(genCtx, p, maps, enumsByName, propNames, eventNames, ctx, genCtx.OperandSpace(f, i), typeTr))
	}
	var subs []string
	for _, s := range compwire.MsgList(f, compwire.FuncCallerFieldSubCallerData) {
		subs = append(subs, canonFuncStr(genCtx, s, maps, enumsByName, propNames, eventNames, typeTr))
	}
	typeName := "-"
	if v, ok := compwire.MsgVar(f, compwire.FuncCallerFieldType); ok {
		typeName = resolveTypeIDTr(maps, v, typeTr)
	}
	retName := "-"
	if v, ok := compwire.MsgVar(f, compwire.FuncCallerFieldReturnType); ok {
		retName = resolveTypeIDTr(maps, v, typeTr)
	}
	return fmt.Sprintf("F(%s|%s|T%s|R%s|U%s|D[%s]|P[%s]|S[%s])",
		normMemberID(compwire.MsgStr(f, compwire.FuncCallerFieldID)), compwire.MsgStr(f, compwire.FuncCallerFieldName), typeName, retName, ReprVarLocal(f, compwire.FuncCallerFieldUseUpvalue),
		strings.Join(defStrs, ","), strings.Join(params, ";"), strings.Join(subs, ";"))
}

// canonAdjustForDelta rewrites a prev-generation canonical form for
// comparison against an edited graph's canonical form: V/F lines of
// deleted members are dropped, renamed members' keys are rewritten
// old-name -> new-name (identity+type prefix comparison in
// canonPrevMembersPreserved then applies uniformly).
func canonAdjustForDelta(prevCanon string, d interfaceDelta) string {
	if len(d.deletedKeys) == 0 && len(d.renames) == 0 && len(d.retypes) == 0 {
		return prevCanon
	}
	deleted := map[string]bool{}
	for _, k := range d.deletedKeys {
		deleted[k] = true
	}
	renameNew := map[string]string{}
	for _, r := range d.renames {
		renameNew[normMemberID(r.RawID)+"|"+r.OldName] = normMemberID(r.RawID) + "|" + r.NewName
	}
	retypeNew := map[string]string{}
	funcRetypes := map[string][]interfaceRetype{}
	for _, rt := range d.retypes {
		if rt.Kind == "vartype" {
			retypeNew[rt.Key] = rt.NewTypeRendered
		} else {
			funcRetypes[rt.Key] = append(funcRetypes[rt.Key], rt)
		}
	}
	var out []string
	for _, l := range strings.Split(prevCanon, "\n") {
		if strings.HasPrefix(l, "V ") || strings.HasPrefix(l, "F ") {
			rest := l[2:]
			if eq := strings.Index(rest, "="); eq >= 0 {
				key := rest[:eq]
				if deleted[key] {
					continue
				}
				if nk, ok := renameNew[key]; ok {
					l = l[:2] + nk + rest[eq:]
					rest = l[2:]
					eq = strings.Index(rest, "=")
				}
				if strings.HasPrefix(l, "V ") {
					if nt, ok := retypeNew[key]; ok {
						if eq >= 0 {
							after := rest[eq+1:]
							if eq2 := strings.Index(after, "="); eq2 >= 0 {
								l = l[:2] + key + "=" + nt + after[eq2:]
							}
						}
					}
				}
				if strings.HasPrefix(l, "F ") {
					if rts, ok := funcRetypes[key]; ok {
						l = rewriteFuncLineTypes(l, rts)
					}
				}
			}
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// rewriteFuncLineTypes rewrites the type segments (T/R/D) of one F
// canonical line for the given function retypes. Segments are located
// positionally (FuncStr shape F(id|name|T..|R..|U..|D[..]|P[..]|S[..]));
// type renderings contain no '|' so marker search is unambiguous.
func rewriteFuncLineTypes(l string, rts []interfaceRetype) string {
	eq := strings.Index(l, "=")
	if eq < 0 {
		return l
	}
	head, body := l[:eq+1], l[eq+1:]
	setSeg := func(marker, val string, from int) int {
		i := strings.Index(body[from:], marker)
		if i < 0 {
			return from
		}
		start := from + i + len(marker)
		j := strings.Index(body[start:], "|")
		if j < 0 {
			return from
		}
		body = body[:start] + val + body[start+j:]
		return start + len(val)
	}
	searchFrom := 0
	for _, rt := range rts {
		switch rt.Kind {
		case "sigtype":
			searchFrom = setSeg("|T", rt.NewTypeRendered, searchFrom)
		case "rtype":
			searchFrom = setSeg("|R", rt.NewTypeRendered, searchFrom)
		case "defparam":
			dStart := strings.Index(body, "|D[")
			if dStart < 0 {
				continue
			}
			contentStart := dStart + 3
			dEndRel := strings.Index(body[contentStart:], "]")
			if dEndRel < 0 {
				continue
			}
			entries := strings.Split(body[contentStart:contentStart+dEndRel], ",")
			if rt.ParamIndex < 0 || rt.ParamIndex >= len(entries) {
				continue
			}
			parts := strings.Split(entries[rt.ParamIndex], "|")
			idx := 1
			if rt.OutParam {
				idx = 2
			}
			if idx < len(parts) {
				parts[idx] = rt.NewTypeRendered
				entries[rt.ParamIndex] = strings.Join(parts, "|")
				body = body[:contentStart] + strings.Join(entries, ",") + body[contentStart+dEndRel:]
			}
		}
	}
	return head + body
}

// canonPrevMembersPreserved reports whether every pre-existing member
// of prevCanon survives in newCanon. Used by M2 append serving: after
// transforming an append-only graph into prev space, each old
// member's identity (key) and type must be intact — member VALUES may
// legitimately change (that is the edit being served), so V lines
// compare on the key+type prefix and F lines on the key alone. Rule
// lines are covered by the pair gates and skipped here.
func canonPrevMembersPreserved(prevCanon, newCanon string) bool {
	present := map[string]bool{}
	for _, l := range strings.Split(newCanon, "\n") {
		present[l] = true
	}
	hasPrefixLine := func(prefix string) bool {
		for l := range present {
			if l == prefix || strings.HasPrefix(l, prefix+"=") {
				return true
			}
		}
		return false
	}
	for _, l := range strings.Split(prevCanon, "\n") {
		switch {
		case l == "":
			continue
		case strings.HasPrefix(l, "G|"):
			if !present[l] {
				return false
			}
		case strings.HasPrefix(l, "V "):
			parts := strings.SplitN(l, "=", 3)
			if len(parts) < 2 || !hasPrefixLine(parts[0]+"="+parts[1]) {
				return false
			}
		case strings.HasPrefix(l, "F "):
			parts := strings.SplitN(l, "=", 2)
			if len(parts) < 2 || !hasPrefixLine(parts[0]) {
				return false
			}
		}
	}
	return true
}

// CanonGraphStr renders a whole graph canonically (sorted lines) for equality checks.
func CanonGraphStr(genCtx *generation.Context, g *compwire.Msg, maps generation.GenMaps, propNames, eventNames map[uint64]string) string {
	return CanonGraphStrTr(genCtx, g, maps, propNames, eventNames, nil)
}

// CanonGraphStrTr is CanonGraphStr with a cross-generation type-ID
// translation applied to unnamed type IDs (see resolveTypeIDTr). The
// parallel-iso oracle renders shard graphs through it so unnamed
// logic-type numbers compare in prev-generation space.
func CanonGraphStrTr(genCtx *generation.Context, g *compwire.Msg, maps generation.GenMaps, propNames, eventNames map[uint64]string, typeTr map[uint64]uint64) string {
	enumsByName, okE := generation.EnumIndexByName(maps)
	if !okE {
		enumsByName = map[string]generation.EnumInfo{}
	}
	varLines := map[string]string{}
	for _, v := range compwire.MsgList(g, compwire.GraphFieldVariables) {
		tn := "-"
		ctx := ""
		if tid, ok := compwire.MsgVar(v, compwire.VarDefFieldTypeID); ok {
			tn = resolveTypeIDTr(maps, tid, typeTr)
			if _, isEnum := enumsByName[tn]; isEnum {
				ctx = tn
			}
		}
		valStr := "none"
		if fv := compwire.MsgFirst(v, compwire.VarDefFieldValue); fv != nil {
			valStr = canonVarValueStr(genCtx, fv, maps, enumsByName, propNames, eventNames, ctx, "", typeTr)
		}
		key := normMemberID(compwire.MsgStr(v, compwire.VarDefFieldID)) + "|" + compwire.MsgStr(v, compwire.VarDefFieldName)
		varLines[key] = tn + "=" + valStr
	}
	funcLines := map[string]string{}
	for _, f := range compwire.MsgList(g, compwire.GraphFieldFunctions) {
		key := normMemberID(compwire.MsgStr(f, compwire.FuncCallerFieldID)) + "|" + compwire.MsgStr(f, compwire.FuncCallerFieldName)
		funcLines[key] = canonFuncStr(genCtx, f, maps, enumsByName, propNames, eventNames, typeTr)
	}
	var ruleLines []string
	for _, r := range compwire.MsgList(g, compwire.GraphFieldRules) {
		eid, _ := compwire.MsgVar(r, compwire.RuleFieldEventType)
		en := eventNames[eid]
		if en == "" {
			en = resolveTypeIDTr(maps, eid, typeTr)
		}
		cs := ""
		if caller := compwire.MsgFirst(r, compwire.RuleFieldCallerData); caller != nil {
			cs = canonFuncStr(genCtx, caller, maps, enumsByName, propNames, eventNames, typeTr)
		}
		ruleLines = append(ruleLines, en+"|"+cs)
	}
	sort.Strings(ruleLines)
	varLinesKeys := make([]string, 0, len(varLines))
	for k := range varLines {
		varLinesKeys = append(varLinesKeys, k)
	}
	sort.Strings(varLinesKeys)
	funcLinesKeys := make([]string, 0, len(funcLines))
	for k := range funcLines {
		funcLinesKeys = append(funcLinesKeys, k)
	}
	sort.Strings(funcLinesKeys)
	var sb strings.Builder
	sb.WriteString("G|" + compwire.MsgStr(g, compwire.GraphFieldName) + "\n")
	for _, k := range varLinesKeys {
		sb.WriteString("V " + k + "=" + varLines[k] + "\n")
	}
	for _, k := range funcLinesKeys {
		sb.WriteString("F " + k + "=" + funcLines[k] + "\n")
	}
	for _, l := range ruleLines {
		sb.WriteString("R " + l + "\n")
	}
	return sb.String()
}
