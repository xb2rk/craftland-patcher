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
