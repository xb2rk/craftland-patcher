package wrapper

import (
	"craftland/internal/generation"
	"fmt"
	"strings"
)

// validatePairSpaces applies the per-space pair gates over the
// accumulated global pairs (stable registries identity-only, custom
// IDs same-name, sigtype positional allowance, retype exemption). A
// non-empty return is a terminal verdict; detail is populated as before.
func (idx *mergeIndexes) validatePairSpaces(changed []changedInfo, globalPairs map[string]map[uint64]map[uint64]bool, detail map[string]any) string {
	// Per-space pair gates. The double-compile experiment proved the small
	// registries (VarDef.TypeID, DefParam types, Func.Type, and the small
	// ranges of ReturnType/EventType) are stable across generations, so a
	// non-identity pair there means the declaration itself changed.
	// Custom (>= 100000) type IDs drift per generation and must keep the
	// same resolved name — that allowance historically covered only
	// rtype/event, but unnamed logic types also appear as VarDef.TypeID
	// (vartype), Func.Type (sigtype) and DefParam types (defparam) on
	// real projects (parallel-iso A/B rejected 3/3 there). Apply the
	// rtype rule to all type spaces: both sides >= 100000 with matching
	// resolved names (or both unnamed, positional pairing as evidence)
	// is accepted; a name asymmetry or a small-registry change is not.
	// Retype pairs (vartype only): same member, type changed to a
	// different NAMED type. Exempt from the stable-registry identity
	// rule; flat seeding below remaps the iso type ID to the prev
	// ID of the NEW type name instead of the positional prev ID.
	retypePairs := map[string]bool{}
	for _, ch := range changed {
		for _, rt := range ch.delta.retypes {
			retypePairs[rt.Kind+"/"+generation.U64s(rt.IsoTypeID)+"/"+generation.U64s(rt.PrevTypeID)] = true
		}
	}
	for _, sp := range []string{"sigtype", "vartype", "defparam"} {
		for iv, fvs := range globalPairs[sp] {
			for fv := range fvs {
				ni, okI := idx.iso.types.TypeByID[iv]
				np, okP := idx.prev.types.TypeByID[fv]
				if retypePairs[sp+"/"+generation.U64s(iv)+"/"+generation.U64s(fv)] {
					_, namedI := typeNameOf(idx.ctx, idx.iso.types, iv)
					_, namedP := typeNameOf(idx.ctx, idx.prev.types, fv)
					if !(namedI && namedP) {
						detail["pairMismatch"] = fmt.Sprintf("%s retype iso %d -> prev %d (unnamed side)", sp, iv, fv)
						return verdictFallbackPairNameMismatch
					}
					continue
				}
				// Sigtype IDs live in their own generation-allocated
				// numbering (measured: same signature shape is 95 in
				// one generation, 1011/1069 in another; never in
				// TypeByID). Identity is therefore the wrong test:
				// both-sides-unnamed pairs pass on positional pairing
				// evidence, mirroring the rtype unnamed allowance —
				// shape changes are still caught by the defparam and
				// rtype gates plus classified retypes above.
				if sp == "sigtype" {
					_, okI := idx.iso.types.TypeByID[iv]
					_, okP := idx.prev.types.TypeByID[fv]
					// No unpinned relaxation: production always pins a generation
					// before merging, and an unpinned caller must fail the
					// positional allowance rather than bypass it.
					if !okI && !okP && !idx.ctx.ProtectedID(iv) && !idx.ctx.ProtectedID(fv) {
						continue
					}
				}
				switch {
				case idx.ctx.ProtectedID(iv) || idx.ctx.ProtectedID(fv):
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d -> prev %d (stable registry)", sp, iv, fv)
					return verdictFallbackPairUnstable
				case okI && okP && ni != np:
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d (%s) -> prev %d (%s)", sp, iv, ni, fv, np)
					return verdictFallbackPairNameMismatch
				case okI != okP:
					detail["pairMismatch"] = fmt.Sprintf("%s iso %d (%s) -> prev %d (%s)", sp, iv, ni, fv, np)
					return verdictFallbackPairNameMismatch
				}
				// Both unnamed (>= 100000, no TypeMap entry on either
				// side): positional pairing is the only evidence,
				// mirroring the rtype handling below.
			}
		}
	}
	for iv, fvs := range globalPairs["rtype"] {
		for fv := range fvs {
			if retypePairs["rtype/"+generation.U64s(iv)+"/"+generation.U64s(fv)] {
				if _, namedI := typeNameOf(idx.ctx, idx.iso.types, iv); namedI {
					if _, namedP := typeNameOf(idx.ctx, idx.prev.types, fv); namedP {
						continue
					}
				}
			}
			ni, okI := idx.iso.types.TypeByID[iv]
			np, okP := idx.prev.types.TypeByID[fv]
			if idx.ctx.ProtectedID(iv) || idx.ctx.ProtectedID(fv) {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d -> prev %d (stable registry)", iv, fv)
				return verdictFallbackPairUnstable
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			// Both names unknown: compiler/library-generated type IDs have no
			// assembly definition; positional pairing is the only evidence.
		}
	}
	for iv, fvs := range globalPairs["event"] {
		for fv := range fvs {
			ni, okI := idx.iso.events[iv]
			np, okP := idx.prev.events[fv]
			if idx.ctx.ProtectedID(iv) || idx.ctx.ProtectedID(fv) {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d -> prev %d (stable registry)", iv, fv)
				return verdictFallbackPairUnstable
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
		}
	}
	for sp, m := range globalPairs {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		ename := strings.TrimPrefix(sp, "enum:")
		ei, okI := idx.iso.enums[ename]
		ep, okP := idx.prev.enums[ename]
		if !okI || !okP {
			return verdictFallbackEnumMissing
		}
		for iv, fvs := range m {
			itemI, iok := ei.Rev[iv]
			for fv := range fvs {
				itemP, pok := ep.Rev[fv]
				if !iok || !pok || itemI != itemP {
					detail["pairMismatch"] = fmt.Sprintf("enum %s iso %d (%s) -> prev %d (%s)", ename, iv, itemI, fv, itemP)
					return verdictFallbackEnumPairMismatch
				}
			}
		}
	}
	for iv, fvs := range globalPairs["prop"] {
		for fv := range fvs {
			ni, okI := idx.iso.props[iv]
			np, okP := idx.prev.props[fv]
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return verdictFallbackPairNameMismatch
			}
		}
	}
	return ""
}
