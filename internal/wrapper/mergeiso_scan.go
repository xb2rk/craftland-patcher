package wrapper

import (
	"strings"
)

// collectGraphSpaceIDs gathers generation-local ID values used by a graph
// per position space, for seeding identity/name maps when transforming a
// newly added graph that has no previous counterpart.
func collectGraphSpaceIDs(g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string) {
	scanGraphIDs(g, sets, isoPropByID, isoEventByID, nil)
}

// A missing signature may use identity only when the same Invoke name
// has exactly that one ID in both graphs. The merge also checks flat.
func invokeIDs(g *Msg) map[string]uint64 {
	ids := map[string]uint64{}
	scanGraphIDs(g, nil, nil, nil, func(f *Msg) {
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

func scanGraphIDs(g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string, visit func(*Msg)) {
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
	var walkVV func(v *Msg)
	var walkFunc func(f *Msg)
	walkVV = func(v *Msg) {
		if v == nil {
			return
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			walkVV(x)
		}
		for _, x := range msgList(v, varValueFieldFuncValue) {
			walkFunc(x)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				walkVV(x)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				walkVV(x)
			}
		}
	}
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
	walkFunc = func(f *Msg) {
		if f == nil {
			return
		}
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
		rs := replSpaceOfFunc(f)
		if rs == "prop" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "prop", isoPropByID)
			}
		} else if rs == "event" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "event", isoEventByID)
			}
		}
		for _, p2 := range msgList(f, funcCallerFieldParams) {
			walkVV(p2)
		}
		for _, s2 := range msgList(f, funcCallerFieldSubCallerData) {
			walkFunc(s2)
		}
	}
	for _, r := range msgList(g, graphFieldRules) {
		addAll("event", r, ruleFieldEventType)
		if c := msgFirst(r, ruleFieldCallerData); c != nil {
			walkFunc(c)
		}
	}
	for _, v := range msgList(g, graphFieldVariables) {
		addAll("vartype", v, varDefFieldTypeID)
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			walkVV(fv)
		}
	}
	for _, f := range msgList(g, graphFieldFunctions) {
		walkFunc(f)
	}
}

// addedTypeSeeds computes iso->prev seeds for custom type IDs used by
// a newly added graph (no prev counterpart to pair against):
//   - stable-registry IDs (< 100000, or negative sentinels) seed identity;
//   - named custom IDs (>= 100000) seed by resolved name — identity
//     seeding would silently alias a different prev type when the
//     numbering drifted between generations;
//   - unnamed custom IDs seed nothing: if the number is already
//     claimed in prev space that is a hard conflict, otherwise the
//     transform reports the ID unmapped and the caller falls back
//     (fail-closed rather than allocating a guessed prev number).
//
// The second result reports a hard conflict.
func addedTypeSeeds(ids map[uint64]bool, isoTypeByID map[uint64]string, prevTypeByName map[string]uint64, prevTypeAmbiguous bool, prevSpaceVals map[uint64]bool) (map[uint64]uint64, bool) {
	seeds := map[uint64]uint64{}
	for id := range ids {
		switch {
		case id < 100000 || int64(id) < 0:
			seeds[id] = id
		default:
			if nm, ok := isoTypeByID[id]; ok {
				if prevTypeAmbiguous {
					return nil, true
				}
				if pid, ok2 := prevTypeByName[nm]; ok2 {
					seeds[id] = pid
				}
				// Named but absent in prev: leave unseeded so the
				// transform reports it unmapped (fallback), rather
				// than keeping an iso number that may mean a
				// different type in prev space.
			} else if prevSpaceVals[id] {
				return nil, true
			}
		}
	}
	return seeds, false
}
