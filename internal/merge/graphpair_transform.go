package merge

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
)

// graphpair_transform: iso->prev ID-space transform split from
// graphpair.go (mechanical move; bodies v1-verbatim). Owns FlatMaps
// and TransformGraph. Field-17 replication-space handling here is
// deliberately symmetric with CollectPairs in graphpair.go (see
// mergeiso.go header); do not unify the copies independently.
// Tests: graphpair_test.go.

// ---------- transform: apply iso->prev maps to decoded iso graph ----------

type FlatMaps map[string]map[uint64]uint64

// The canonical renderer has one translation table. Reject a number
// with different meanings across type spaces instead of picking one.
func (m FlatMaps) canonicalTypes() (map[uint64]uint64, bool) {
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
func (m FlatMaps) agreesWith(global FlatMaps) bool {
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
// unmapped IDs during one TransformGraph call.
// remapIDEntries copies vals, replacing each uint64 entry u with mp[u]
// when present. Entries that pass gate (always, when gate is nil) but
// have no mapping keep their value and are reported to unmapped as
// "<label> <id>"; gated-out and non-uint64 entries copy unchanged.
func remapIDEntries(vals []any, mp map[uint64]uint64, label string, gate func(uint64) bool, unmapped *[]string) []any {
	out := make([]any, len(vals))
	for i, x := range vals {
		u, ok := x.(uint64)
		if !ok {
			out[i] = x
			continue
		}
		out[i] = u
		if gate != nil && !gate(u) {
			continue
		}
		if mv, exists := mp[u]; exists {
			out[i] = mv
		} else {
			*unmapped = append(*unmapped, label+" "+generation.U64s(u))
		}
	}
	return out
}

// remapIDList is remapIDEntries for packed []uint64 ID lists.
func remapIDList(lst []uint64, mp map[uint64]uint64, label string, unmapped *[]string) []uint64 {
	out := make([]uint64, len(lst))
	for i, u := range lst {
		if mv, exists := mp[u]; exists {
			out[i] = mv
		} else {
			out[i] = u
			*unmapped = append(*unmapped, label+" "+generation.U64s(u))
		}
	}
	return out
}

type graphTransformer struct {
	ctx       *generation.Context
	flat      FlatMaps
	mapsI     generation.GenMaps
	propByID  map[uint64]string
	eventByID map[uint64]string
	tmSig     map[uint64]uint64
	tmRet     map[uint64]uint64
	tmDef     map[uint64]uint64
	tmVar     map[uint64]uint64
	tmEv      map[uint64]uint64
	unmapped  []string
}

func (t *graphTransformer) transformVV(v *compwire.Msg, enumName string, replSpace string) *compwire.Msg {
	if v == nil {
		return v
	}
	out := &compwire.Msg{V: map[int][]any{}, U: v.U}
	for num, vals := range v.V {
		switch num {
		case compwire.VarValueFieldIntValue:
			if enumName != "" {
				out.V[num] = remapIDEntries(vals, t.flat["enum:"+enumName], "enum:"+enumName, nil, &t.unmapped)
			} else {
				out.V[num] = vals
			}
		case compwire.VarValueFieldListValue:
			out.V[num] = generation.MapMsgEntries(vals, func(sub *compwire.Msg) *compwire.Msg { return t.transformVV(sub, enumName, replSpace) })
		case compwire.VarValueFieldFuncValue:
			out.V[num] = generation.MapMsgEntries(vals, t.transformFunc)
		case compwire.VarValueFieldMapValue:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if mv, ok := x.(*compwire.Msg); ok {
					nmv := &compwire.Msg{V: map[int][]any{}}
					for _, fld := range []int{compwire.MapValueFieldKeys, compwire.MapValueFieldValues} {
						lst := generation.MapMsgEntries(mv.V[fld], func(sub *compwire.Msg) *compwire.Msg { return t.transformVV(sub, enumName, replSpace) })
						if len(lst) > 0 {
							nmv.V[fld] = lst
						}
					}
					nv[i] = nmv
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case compwire.VarValueFieldInt64Value:
			switch replSpace {
			case "prop":
				out.V[num] = remapIDEntries(vals, t.flat["prop"], "prop", func(u uint64) bool { _, known := t.propByID[u]; return known }, &t.unmapped)
			case "event":
				out.V[num] = remapIDEntries(vals, t.flat["event"], "event", func(u uint64) bool { _, known := t.eventByID[u]; return known }, &t.unmapped)
			default:
				nv := make([]any, len(vals))
				copy(nv, vals)
				out.V[num] = nv
			}
		case compwire.VarValueFieldBigFloatValue:
			// Literal mantissa/exponent pair; no generation-local IDs
			// to remap. Deep-copy the sub-message so the transform
			// never aliases the iso message.
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sm, ok := x.(*compwire.Msg); ok {
					cp := &compwire.Msg{V: map[int][]any{}, U: sm.U}
					for fn, fv := range sm.V {
						cp.V[fn] = append([]any(nil), fv...)
					}
					nv[i] = cp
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

func (t *graphTransformer) transformFunc(f *compwire.Msg) *compwire.Msg {
	if f == nil {
		return f
	}
	out := &compwire.Msg{V: map[int][]any{}, U: f.U}
	for num, vals := range f.V {
		switch num {
		case compwire.FuncCallerFieldType:
			out.V[num] = remapIDEntries(vals, t.tmSig, "sigtype", nil, &t.unmapped)
		case compwire.FuncCallerFieldReturnType:
			out.V[num] = remapIDEntries(vals, t.tmRet, "rtype", nil, &t.unmapped)
		case compwire.FuncCallerFieldParamTypes:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if lst, ok := x.([]uint64); ok {
					nv[i] = remapIDList(lst, t.tmDef, "defparam", &t.unmapped)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case compwire.FuncCallerFieldDefParamInfos:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*compwire.Msg); ok {
					ns := &compwire.Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == compwire.FuncDefParamFieldType || fn2 == compwire.FuncDefParamFieldOutType {
							ns.V[fn2] = remapIDEntries(fvals, t.tmDef, "defparam", nil, &t.unmapped)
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
		case compwire.FuncCallerFieldSubCallerData:
			out.V[num] = generation.MapMsgEntries(vals, t.transformFunc)
		case compwire.FuncCallerFieldParams:
			pts := compwire.MsgPacked(f, compwire.FuncCallerFieldParamTypes)
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*compwire.Msg); ok {
					en := ""
					if i < len(pts) {
						en = t.mapsI.TypeByID[pts[i]]
					} else if i < len(compwire.MsgList(f, compwire.FuncCallerFieldDefParamInfos)) {
						if dt, ok := compwire.MsgVar(compwire.MsgList(f, compwire.FuncCallerFieldDefParamInfos)[i], compwire.FuncDefParamFieldType); ok {
							en = t.mapsI.TypeByID[dt]
						}
					}
					space := t.ctx.OperandSpace(f, i)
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

func (t *graphTransformer) transform(isoG *compwire.Msg) (*compwire.Msg, []string) {
	out := &compwire.Msg{V: map[int][]any{}, U: isoG.U}
	for num, vals := range isoG.V {
		switch num {
		case compwire.GraphFieldVariables:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*compwire.Msg); ok {
					ns := &compwire.Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == compwire.VarDefFieldTypeID {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := t.tmVar[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										t.unmapped = append(t.unmapped, "vartype "+generation.U64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == compwire.VarDefFieldValue {
							en := ""
							if tid, ok1 := compwire.MsgVar(sub, compwire.VarDefFieldTypeID); ok1 {
								en = t.mapsI.TypeByID[tid]
							}
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*compwire.Msg); ok2 {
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
		case compwire.GraphFieldFunctions:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*compwire.Msg); ok {
					nv[i] = t.transformFunc(sub)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case compwire.GraphFieldRules:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*compwire.Msg); ok {
					ns := &compwire.Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == compwire.RuleFieldEventType {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := t.tmEv[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										t.unmapped = append(t.unmapped, "eventtype "+generation.U64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == compwire.RuleFieldCallerData {
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*compwire.Msg); ok2 {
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

// TransformGraph rewrites an isolated-generation graph into the
// previous snapshot's ID space using flat (iso ID -> prev ID per
// position space). Field 17 is the subtle case: inside a
// ReplicationData call its values are component property IDs
// (space "prop"), inside DispatchEventToEntity/BroadcastCustomEvent
// they are custom event IDs (space "event"); in both cases only
// values known to the iso generation's index are remapped, all other
// field-17 values pass through unchanged. Anything that cannot be
// mapped is collected in the returned unmapped list (the caller then
// falls back to a full compile). Field numbers here mirror compwire.Schemas
// in internal/compwire and must change with the compiler protocol.
func TransformGraph(ctx *generation.Context, isoG *compwire.Msg, flat FlatMaps, mapsI generation.GenMaps, propByID, eventByID map[uint64]string) (*compwire.Msg, []string) {
	tr := &graphTransformer{
		ctx: ctx, flat: flat, mapsI: mapsI, propByID: propByID, eventByID: eventByID,
		tmSig: flat["sigtype"], tmRet: flat["rtype"], tmDef: flat["defparam"],
		tmVar: flat["vartype"], tmEv: flat["event"],
	}
	return tr.transform(isoG)
}
