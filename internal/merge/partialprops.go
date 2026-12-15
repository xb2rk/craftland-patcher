package merge

import (
	"path/filepath"

	"craftland/internal/generation"
)

// Only prove identity here. A different ID would also require rewriting
// every graph operand, which a manifest-only proof cannot authorize.
func (r *manifestRemapper) stablePartial(owner uint64, ids []uint64) bool {
	ctx := r.genCtx
	if len(ids) == 0 || r.c.mapsI.TypeByID[owner] != "" || r.c.mapsP.TypeByID[owner] != "" {
		return false
	}
	if v, ok := r.c.flat["rtype"][owner]; ok && v != owner {
		return false
	}
	if !r.partialsLoaded {
		r.isoPartial = generation.ReadPartialFields(filepath.Join(filepath.Dir(r.c.isoCompiled), "Temp", "UGCLanguage", generation.EditorGenDirName))
		r.prevPartial = generation.ReadPartialFields(filepath.Join(filepath.Dir(r.c.prevCompiled), generation.EditorGenDirName))
		r.partialsLoaded = true
	}
	seen := map[uint64]bool{}
	for _, id := range ids {
		f, ok := r.isoPartial[id]
		if !ok || ctx.ReservedID(id) || seen[id] || f.Owner != owner || !ctx.OwnerMatches(owner, f.Component) || r.prevPartial[id] != f {
			return false
		}
		if r.idx.isoPropByID[id] != "" || r.idx.prevPropByID[id] != "" {
			return false
		}
		if v, ok := r.c.flat["prop"][id]; ok && v != id {
			return false
		}
		seen[id] = true
	}
	return true
}
