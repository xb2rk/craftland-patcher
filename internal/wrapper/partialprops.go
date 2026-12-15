package wrapper

import (
	"path/filepath"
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
		r.isoPartial = readPartialFields(filepath.Join(filepath.Dir(r.c.isoCompiled), "Temp", "UGCLanguage", editorGenDirName))
		r.prevPartial = readPartialFields(filepath.Join(filepath.Dir(r.c.prevCompiled), editorGenDirName))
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
