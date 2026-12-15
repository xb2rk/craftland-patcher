package wrapper

import (
	"strings"
)

// collectGraphSpaceIDs gathers generation-local ID values used by a graph
// per position space, for seeding identity/name maps when transforming a
// newly added graph that has no previous counterpart.
func collectGraphSpaceIDs(ctx *generationContext, g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string) {
	scanGraphIDs(ctx, g, sets, isoPropByID, isoEventByID, nil)
}

// A missing signature may use identity only when the same Invoke name
// has exactly that one ID in both graphs. The merge also checks flat.
func invokeIDs(ctx *generationContext, g *Msg) map[string]uint64 {
	ids := map[string]uint64{}
	scanGraphIDs(ctx, g, nil, nil, nil, func(f *Msg) {
		name := msgStr(f, funcCallerFieldName)
		if !strings.HasPrefix(name, "Invoke ") {
			return
		}
		id, _ := msgVar(f, funcCallerFieldType)
		if old, ok := ids[name]; ok && old != id {
			id = 0
		}
		ids[name] = id
	})
	return ids
}

func scanGraphIDs(ctx *generationContext, g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string, visit func(*Msg)) {
	add := func(space string, id uint64) {
		if sets == nil {
			return
		}
		if sets[space] == nil {
			sets[space] = map[uint64]bool{}
		}
		sets[space][id] = true
	}
	addAll := func(space string, m *Msg, field int) {
		for _, x := range m.V[field] {
			if u, ok := x.(uint64); ok {
				add(space, u)
			}
			if lst, ok := x.([]uint64); ok {
				for _, u := range lst {
					add(space, u)
				}
			}
		}
	}
	// collect17 gathers scalar operands of one param position: it
	// recurses list/map children but deliberately not FuncValue —
	// nested callers collect their own params when the shared walker
	// reaches them.
	var collect17 func(v *Msg, space string, idx map[uint64]string)
	collect17 = func(v *Msg, space string, idx map[uint64]string) {
		if v == nil {
			return
		}
		for _, x := range v.V[varValueFieldInt64Value] {
			if u, ok := x.(uint64); ok {
				if _, known := idx[u]; known {
					add(space, u)
				}
			}
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			collect17(x, space, idx)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				collect17(x, space, idx)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				collect17(x, space, idx)
			}
		}
	}
	// collect runs pre-order per caller (graphwalk.go): the optional
	// visit hook first, then signature-space IDs, then per-position
	// scalar operands. Descent into params/subcallers is the walker's.
	collect := func(f *Msg, _ bool) error {
		if visit != nil {
			visit(f)
		}
		addAll("sigtype", f, funcCallerFieldType)
		addAll("rtype", f, funcCallerFieldReturnType)
		for _, x := range msgPacked(f, funcCallerFieldParamTypes) {
			add("defparam", x)
		}
		for _, d := range msgList(f, funcCallerFieldDefParamInfos) {
			addAll("defparam", d, funcDefParamFieldType)
			addAll("defparam", d, funcDefParamFieldOutType)
		}
		for i, p2 := range msgList(f, funcCallerFieldParams) {
			switch ctx.operandSpace(f, i) {
			case "prop":
				collect17(p2, "prop", isoPropByID)
			case "event":
				collect17(p2, "event", isoEventByID)
			}
		}
		return nil
	}
	for _, r := range msgList(g, graphFieldRules) {
		addAll("event", r, ruleFieldEventType)
		if c := msgFirst(r, ruleFieldCallerData); c != nil {
			_ = walkFuncTree(c, false, collect)
		}
	}
	for _, v := range msgList(g, graphFieldVariables) {
		addAll("vartype", v, varDefFieldTypeID)
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			_ = walkVVTree(fv, collect)
		}
	}
	for _, f := range msgList(g, graphFieldFunctions) {
		_ = walkFuncTree(f, false, collect)
	}
}
