package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"strings"
)

// collectGraphSpaceIDs gathers generation-local ID values used by a graph
// per position space, for seeding identity/name maps when transforming a
// newly added graph that has no previous counterpart.
func collectGraphSpaceIDs(ctx *generation.Context, g *compwire.Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string) {
	generation.ScanGraphIDs(ctx, g, sets, isoPropByID, isoEventByID, nil)
}

// A missing signature may use identity only when the same Invoke name
// has exactly that one ID in both graphs. The merge also checks flat.
func invokeIDs(ctx *generation.Context, g *compwire.Msg) map[string]uint64 {
	ids := map[string]uint64{}
	generation.ScanGraphIDs(ctx, g, nil, nil, nil, func(f *compwire.Msg) {
		name := compwire.MsgStr(f, compwire.FuncCallerFieldName)
		if !strings.HasPrefix(name, "Invoke ") {
			return
		}
		id, _ := compwire.MsgVar(f, compwire.FuncCallerFieldType)
		if old, ok := ids[name]; ok && old != id {
			id = 0
		}
		ids[name] = id
	})
	return ids
}
