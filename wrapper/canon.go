package main

import (
	"fmt"
	"sort"
	"strings"
)

// canon: canonical-form comparators for stub-vs-iso comparison —
// reprVarLocal/reprValsLocal, resolveTypeID, canonVarValueStr,
// canonFuncStr, canonGraphStr and replSpaceOfFunc. Ported from
// fccompile-wrapper/stubshadow.go (v1) per
// docs/audits/v2-wrapper-design.md section 1.1 (stub.go canon role);
// mechanically split out of stubserve.go, bodies v1-verbatim.
// replSpaceOfFunc is deliberately NOT unified with the inline
// field-17 replication-space copies in collectPairs/transformGraph
// (graphpair.go): the three copies are kept symmetric by construction
// and documented as such in the merge port.

// reprVarLocal renders a varint field for canonical comparison (dash when absent).
func reprVarLocal(m *Msg, f int) string {
	if v, ok := msgVar(m, f); ok {
		return u64s(v)
	}
	return "-"
}

// reprValsLocal renders a field occurrence list for canonical comparison.
func reprValsLocal(vals []any) string {
	parts := make([]string, 0, len(vals))
	for _, x := range vals {
		switch t := x.(type) {
		case uint64:
			parts = append(parts, u64s(t))
		case string:
			parts = append(parts, fmt.Sprintf("%q", t))
		case []uint64:
			sub := make([]string, len(t))
			for i, v := range t {
				sub[i] = u64s(v)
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

// resolveTypeID maps a type ID to its name in this generation, falling back to a hash-prefixed numeric form.
func resolveTypeID(maps GenMaps, id uint64) string {
	if n, ok := maps.TypeByID[id]; ok {
		return n
	}
	return fmt.Sprintf("#%d", id)
}

// canonVarValueStr renders a VarValue in name space (IDs resolved) for cross-generation comparison.
func canonVarValueStr(v *Msg, maps GenMaps, enumsByName map[string]EnumInfo, propNames, eventNames map[uint64]string, enumCtx, replSpace string) string {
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
		if spec, ok := Schemas["VarValue"][num]; ok {
			name = spec.Name
		} else {
			name = fmt.Sprintf("f%d", num)
		}
		switch num {
		case varValueFieldIntValue:
			if enumCtx != "" {
				if ei, ok := enumsByName[enumCtx]; ok {
					items := make([]string, 0, len(vals))
					for _, x := range vals {
						if u, ok2 := x.(uint64); ok2 {
							if item, ok3 := ei.Rev[u]; ok3 {
								items = append(items, item)
							} else {
								items = append(items, "#"+u64s(u))
							}
						}
					}
					parts = append(parts, name+"="+strings.Join(items, ","))
					continue
				}
			}
			parts = append(parts, name+"="+reprValsLocal(vals))
		case varValueFieldInt64Value:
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
						items = append(items, "#"+u64s(u))
					}
				} else if replSpace == "event" {
					if n2, exists := eventNames[u]; exists {
						items = append(items, n2)
					} else {
						items = append(items, "#"+u64s(u))
					}
				} else {
					items = append(items, u64s(u))
				}
			}
			parts = append(parts, name+"="+strings.Join(items, ","))
		case varValueFieldListValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*Msg); ok {
					sub = append(sub, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case varValueFieldFuncValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*Msg); ok {
					sub = append(sub, canonFuncStr(sm, maps, enumsByName, propNames, eventNames))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case varValueFieldMapValue:
			var sub []string
			for _, x := range vals {
				mv, ok := x.(*Msg)
				if !ok || mv == nil {
					continue
				}
				var ks, vs []string
				for _, e := range mv.V[mapValueFieldKeys] {
					if sm, ok2 := e.(*Msg); ok2 {
						ks = append(ks, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
					}
				}
				for _, e := range mv.V[mapValueFieldValues] {
					if sm, ok2 := e.(*Msg); ok2 {
						vs = append(vs, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
					}
				}
				sub = append(sub, "K["+strings.Join(ks, ";")+"]V["+strings.Join(vs, ";")+"]")
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		default:
			parts = append(parts, name+"="+reprValsLocal(vals))
		}
	}
	return strings.Join(parts, ";")
}

// replSpaceOfFunc reports the field-17 ID space of a call: prop, event, or empty for literal/slot values.
func replSpaceOfFunc(f *Msg) string {
	nm := msgStr(f, funcCallerFieldName)
	if strings.Contains(nm, "ReplicationData") {
		return "prop"
	}
	if strings.Contains(nm, "DispatchEventToEntity") || strings.Contains(nm, "BroadcastCustomEvent") {
		return "event"
	}
	return ""
}

// canonFuncStr renders a FuncCaller canonically: normalised member IDs, resolved type names, recursed params.
func canonFuncStr(f *Msg, maps GenMaps, enumsByName map[string]EnumInfo, propNames, eventNames map[uint64]string) string {
	replSpace := replSpaceOfFunc(f)
	defs := msgList(f, funcCallerFieldDefParamInfos)
	var defStrs []string
	for _, d := range defs {
		tn := "-"
		if v, ok := msgVar(d, funcDefParamFieldType); ok {
			tn = resolveTypeID(maps, v)
		}
		on := "-"
		if v, ok := msgVar(d, funcDefParamFieldOutType); ok {
			on = resolveTypeID(maps, v)
		}
		defStrs = append(defStrs, reprVarLocal(d, funcDefParamFieldIsUpvalue)+"|"+tn+"|"+on)
	}
	var params []string
	for i, p := range msgList(f, funcCallerFieldParams) {
		ctx := ""
		if i < len(defs) {
			if dt, ok := msgVar(defs[i], funcDefParamFieldType); ok {
				tn := resolveTypeID(maps, dt)
				if _, isEnum := enumsByName[tn]; isEnum {
					ctx = tn
				}
			}
		}
		params = append(params, canonVarValueStr(p, maps, enumsByName, propNames, eventNames, ctx, replSpace))
	}
	var subs []string
	for _, s := range msgList(f, funcCallerFieldSubCallerData) {
		subs = append(subs, canonFuncStr(s, maps, enumsByName, propNames, eventNames))
	}
	typeName := "-"
	if v, ok := msgVar(f, funcCallerFieldType); ok {
		typeName = resolveTypeID(maps, v)
	}
	retName := "-"
	if v, ok := msgVar(f, funcCallerFieldReturnType); ok {
		retName = resolveTypeID(maps, v)
	}
	return fmt.Sprintf("F(%s|%s|T%s|R%s|U%s|D[%s]|P[%s]|S[%s])",
		normMemberID(msgStr(f, funcCallerFieldID)), msgStr(f, funcCallerFieldName), typeName, retName, reprVarLocal(f, funcCallerFieldUseUpvalue),
		strings.Join(defStrs, ","), strings.Join(params, ";"), strings.Join(subs, ";"))
}

// canonGraphStr renders a whole graph canonically (sorted lines) for equality checks.
func canonGraphStr(g *Msg, maps GenMaps, propNames, eventNames map[uint64]string) string {
	enumsByName, okE := enumIndexByName(maps)
	if !okE {
		enumsByName = map[string]EnumInfo{}
	}
	varLines := map[string]string{}
	for _, v := range msgList(g, graphFieldVariables) {
		tn := "-"
		ctx := ""
		if tid, ok := msgVar(v, varDefFieldTypeID); ok {
			tn = resolveTypeID(maps, tid)
			if _, isEnum := enumsByName[tn]; isEnum {
				ctx = tn
			}
		}
		valStr := "none"
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			valStr = canonVarValueStr(fv, maps, enumsByName, propNames, eventNames, ctx, "")
		}
		key := normMemberID(msgStr(v, varDefFieldID)) + "|" + msgStr(v, varDefFieldName)
		varLines[key] = tn + "=" + valStr
	}
	funcLines := map[string]string{}
	for _, f := range msgList(g, graphFieldFunctions) {
		key := normMemberID(msgStr(f, funcCallerFieldID)) + "|" + msgStr(f, funcCallerFieldName)
		funcLines[key] = canonFuncStr(f, maps, enumsByName, propNames, eventNames)
	}
	var ruleLines []string
	for _, r := range msgList(g, graphFieldRules) {
		eid, _ := msgVar(r, ruleFieldEventType)
		en := eventNames[eid]
		if en == "" {
			en = resolveTypeID(maps, eid)
		}
		cs := ""
		if caller := msgFirst(r, ruleFieldCallerData); caller != nil {
			cs = canonFuncStr(caller, maps, enumsByName, propNames, eventNames)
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
	sb.WriteString("G|" + msgStr(g, graphFieldName) + nlStr)
	for _, k := range varLinesKeys {
		sb.WriteString("V " + k + "=" + varLines[k] + nlStr)
	}
	for _, k := range funcLinesKeys {
		sb.WriteString("F " + k + "=" + funcLines[k] + nlStr)
	}
	for _, l := range ruleLines {
		sb.WriteString("R " + l + nlStr)
	}
	return sb.String()
}
