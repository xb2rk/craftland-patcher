package wrapper

import "strings"

// graphpair_transform: iso->prev ID-space transform split from
// graphpair.go (mechanical move; bodies v1-verbatim). Owns flatMaps
// and transformGraph. Field-17 replication-space handling here is
// deliberately symmetric with collectPairs in graphpair.go (see
// mergeiso.go header); do not unify the copies independently.
// Tests: graphpair_test.go.

// ---------- transform: apply iso->prev maps to decoded iso graph ----------

type flatMaps map[string]map[uint64]uint64

// The canonical renderer has one translation table. Reject a number
// with different meanings across type spaces instead of picking one.
func (m flatMaps) canonicalTypes() (map[uint64]uint64, bool) {
	tr := map[uint64]uint64{}
	for _, space := range []string{"sigtype", "rtype", "defparam", "vartype", "event"} {
		for from, to := range m[space] {
			if old, ok := tr[from]; ok && old != to {
				return nil, false
			}
			tr[from] = to
		}
	}
	return tr, true
}

// Check identities too: an observed A->A must not coexist with B->A.
func (m flatMaps) agreesWith(global flatMaps) bool {
	for space, ids := range m {
		seen := map[uint64]bool{}
		for from, to := range ids {
			if v, ok := global[space][from]; !ok || v != to || seen[to] {
				return false
			}
			seen[to] = true
		}
	}
	return true
}

// graphTransformer carries the flat iso->prev maps and accumulates
// unmapped IDs during one transformGraph call.
type graphTransformer struct {
	flat      flatMaps
	mapsI     GenMaps
	propByID  map[uint64]string
	eventByID map[uint64]string
	tmSig     map[uint64]uint64
	tmRet     map[uint64]uint64
	tmDef     map[uint64]uint64
	tmVar     map[uint64]uint64
	tmEv      map[uint64]uint64
	unmapped  []string
}

func (t *graphTransformer) transformVV(v *Msg, enumName string, replSpace string) *Msg {
	if v == nil {
		return v
	}
	out := &Msg{V: map[int][]any{}, U: v.U}
	for num, vals := range v.V {
		switch num {
		case varValueFieldIntValue:
			if enumName != "" {
				mp := t.flat["enum:"+enumName]
				nv := make([]any, len(vals))
				for i, x := range vals {
					if u, ok := x.(uint64); ok {
						if mv, exists := mp[u]; exists {
							nv[i] = mv
						} else {
							nv[i] = u
							t.unmapped = append(t.unmapped, "enum:"+enumName+" "+u64s(u))
						}
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			} else {
				out.V[num] = vals
			}
		case varValueFieldListValue:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					nv[i] = t.transformVV(sub, enumName, replSpace)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case varValueFieldFuncValue:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					nv[i] = t.transformFunc(sub)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case varValueFieldMapValue:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if mv, ok := x.(*Msg); ok {
					nmv := &Msg{V: map[int][]any{}}
					for _, fld := range []int{mapValueFieldKeys, mapValueFieldValues} {
						var lst []any
						for _, e := range mv.V[fld] {
							if sub, ok2 := e.(*Msg); ok2 {
								lst = append(lst, t.transformVV(sub, enumName, replSpace))
							} else {
								lst = append(lst, e)
							}
						}
						if lst != nil {
							nmv.V[fld] = lst
						}
					}
					nv[i] = nmv
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case varValueFieldInt64Value:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if u, ok := x.(uint64); ok {
					nv[i] = u
					if replSpace == "prop" {
						if _, known := t.propByID[u]; known {
							if mv, exists := t.flat["prop"][u]; exists {
								nv[i] = mv
							} else {
								t.unmapped = append(t.unmapped, "prop "+u64s(u))
							}
						}
					} else if replSpace == "event" {
						if _, known := t.eventByID[u]; known {
							if mv, exists := t.flat["event"][u]; exists {
								nv[i] = mv
							} else {
								t.unmapped = append(t.unmapped, "event "+u64s(u))
							}
						}
					}
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		default:
			out.V[num] = vals
		}
	}
	return out
}

func (t *graphTransformer) transformFunc(f *Msg) *Msg {
	if f == nil {
		return f
	}
	out := &Msg{V: map[int][]any{}, U: f.U}
	for num, vals := range f.V {
		switch num {
		case funcCallerFieldType:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if u, ok := x.(uint64); ok {
					if mv, exists := t.tmSig[u]; exists {
						nv[i] = mv
					} else {
						nv[i] = u
						t.unmapped = append(t.unmapped, "sigtype "+u64s(u))
					}
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case funcCallerFieldReturnType:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if u, ok := x.(uint64); ok {
					if mv, exists := t.tmRet[u]; exists {
						nv[i] = mv
					} else {
						nv[i] = u
						t.unmapped = append(t.unmapped, "rtype "+u64s(u))
					}
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case funcCallerFieldParamTypes:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if lst, ok := x.([]uint64); ok {
					nl := make([]uint64, len(lst))
					for j, u := range lst {
						if mv, exists := t.tmDef[u]; exists {
							nl[j] = mv
						} else {
							nl[j] = u
							t.unmapped = append(t.unmapped, "defparam "+u64s(u))
						}
					}
					nv[i] = nl
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case funcCallerFieldDefParamInfos:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					ns := &Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == funcDefParamFieldType || fn2 == funcDefParamFieldOutType {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := t.tmDef[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										t.unmapped = append(t.unmapped, "defparam "+u64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else {
							ns.V[fn2] = fvals
						}
					}
					nv[i] = ns
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case funcCallerFieldSubCallerData:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					nv[i] = t.transformFunc(sub)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case funcCallerFieldParams:
			replSpace := ""
			if strings.Contains(msgStr(f, funcCallerFieldName), "ReplicationData") {
				replSpace = "prop"
			} else if strings.Contains(msgStr(f, funcCallerFieldName), "DispatchEventToEntity") || strings.Contains(msgStr(f, funcCallerFieldName), "BroadcastCustomEvent") {
				replSpace = "event"
			}
			pts := msgPacked(f, funcCallerFieldParamTypes)
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					en := ""
					if i < len(pts) {
						en = t.mapsI.TypeByID[pts[i]]
					} else if i < len(msgList(f, funcCallerFieldDefParamInfos)) {
						if dt, ok := msgVar(msgList(f, funcCallerFieldDefParamInfos)[i], funcDefParamFieldType); ok {
							en = t.mapsI.TypeByID[dt]
						}
					}
					space := replSpace
					// Entity, property ID, then payload. An integer payload
					// can coincidentally equal another property ID.
					if space == "prop" && len(vals) >= 2 && i != 1 {
						space = ""
					}
					nv[i] = t.transformVV(sub, en, space)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		default:
			out.V[num] = vals
		}
	}
	return out
}

func (t *graphTransformer) transform(isoG *Msg) (*Msg, []string) {
	out := &Msg{V: map[int][]any{}, U: isoG.U}
	for num, vals := range isoG.V {
		switch num {
		case graphFieldVariables:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					ns := &Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == varDefFieldTypeID {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := t.tmVar[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										t.unmapped = append(t.unmapped, "vartype "+u64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == varDefFieldValue {
							en := ""
							if tid, ok1 := msgVar(sub, varDefFieldTypeID); ok1 {
								en = t.mapsI.TypeByID[tid]
							}
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*Msg); ok2 {
									lst = append(lst, t.transformVV(sub2, en, ""))
								} else {
									lst = append(lst, e)
								}
							}
							ns.V[fn2] = lst
						} else {
							ns.V[fn2] = fvals
						}
					}
					nv[i] = ns
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case graphFieldFunctions:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					nv[i] = t.transformFunc(sub)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case graphFieldRules:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					ns := &Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == ruleFieldEventType {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := t.tmEv[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										t.unmapped = append(t.unmapped, "eventtype "+u64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == ruleFieldCallerData {
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*Msg); ok2 {
									lst = append(lst, t.transformFunc(sub2))
								} else {
									lst = append(lst, e)
								}
							}
							ns.V[fn2] = lst
						} else {
							ns.V[fn2] = fvals
						}
					}
					nv[i] = ns
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		default:
			out.V[num] = vals
		}
	}
	return out, t.unmapped
}

// transformGraph rewrites an isolated-generation graph into the
// previous snapshot's ID space using flat (iso ID -> prev ID per
// position space). Field 17 is the subtle case: inside a
// ReplicationData call its values are component property IDs
// (space "prop"), inside DispatchEventToEntity/BroadcastCustomEvent
// they are custom event IDs (space "event"); in both cases only
// values known to the iso generation's index are remapped, all other
// field-17 values pass through unchanged. Anything that cannot be
// mapped is collected in the returned unmapped list (the caller then
// falls back to a full compile). Field numbers here mirror Schemas
// in wire.go and must change with the compiler protocol.
func transformGraph(isoG *Msg, flat flatMaps, mapsI GenMaps, propByID, eventByID map[uint64]string) (*Msg, []string) {
	tr := &graphTransformer{
		flat: flat, mapsI: mapsI, propByID: propByID, eventByID: eventByID,
		tmSig: flat["sigtype"], tmRet: flat["rtype"], tmDef: flat["defparam"],
		tmVar: flat["vartype"], tmEv: flat["event"],
	}
	return tr.transform(isoG)
}
