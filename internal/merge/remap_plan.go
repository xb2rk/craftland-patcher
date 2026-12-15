package merge

import (
	"fmt"
	"strings"
)

// Records source and destination in the same schema role. A target ID seen
// on its own is never identity evidence.
type idObservation struct {
	space string
	from  uint64
	to    uint64
	// field is the diagnostic path ("Func <key>/Type", nested paths
	// appended) kept for origins/error text and exact retype matching.
	field string
	// declared is true only for a sigtype observation on a declared
	// graph member's own Type field (the func-point type), as opposed
	// to call-site contexts (Params/Sub/FuncValue/Rule.Caller). It is
	// set by the walker at production time; it must NOT be re-derived
	// from field: real member keys embed slash-bearing source paths
	// ("Func ./Assets/Scripts/G.fcg|Foo/Type"), so any slash-counting
	// heuristic misclassifies them (the bug this field replaces).
	declared bool
}

type remapPlan struct {
	ids      FlatMaps
	byTarget FlatMaps
	sources  map[string]map[uint64]string
}

func (p *remapPlan) add(space string, from, to uint64, origin string) error {
	if p.ids[space] == nil {
		p.ids[space] = map[uint64]uint64{}
		p.byTarget[space] = map[uint64]uint64{}
		p.sources[space] = map[uint64]string{}
	}
	if prior, ok := p.ids[space][from]; ok && prior != to {
		return fmt.Errorf("%s %d: %d at %s conflicts with %d at %s", space, from, prior, p.sources[space][from], to, origin)
	}
	if prior, ok := p.byTarget[space][to]; ok && prior != from {
		return fmt.Errorf("%s target %d: %d at %s conflicts with %d at %s", space, to, prior, p.sources[space][prior], from, origin)
	}
	p.ids[space][from] = to
	p.byTarget[space][to] = from
	p.sources[space][from] = origin
	return nil
}

func (idx *mergeIndexes) buildRemapPlan(changed []changedInfo) (*remapPlan, error) {
	p := &remapPlan{FlatMaps{}, FlatMaps{}, map[string]map[uint64]string{}}
	for _, ch := range changed {
		for _, o := range ch.observations {
			to, origin := o.to, ch.rel+" "+o.field
			for _, rt := range ch.delta.retypes {
				if o.space == rt.Kind && o.from == rt.IsoTypeID && to == rt.PrevTypeID && retypeField(rt, o.field) {
					to = rt.NewTypePrevID
					origin += " (new declared type)"
					break
				}
			}
			// REA (GetIFuncCallerFuncTypeID): FuncCaller.Type at a call site
			// is never generation-allocated — builtin/process-control calls
			// take their API ID by name from BuiltinSymbol.json and project
			// calls take fixed caller-kind tags. Within one profile a
			// non-identity call-context pair is therefore always wrong
			// evidence (the slotIndex pollution class). Declared-function
			// Type fields ("Func <key>/Type") are func-point type IDs and
			// follow the retype/name rules below instead.
			if o.space == "sigtype" && o.from != to && !o.declared {
				return nil, fmt.Errorf("%s: sigtype %d -> %d is not identity; FuncCaller.Type is profile-stable", origin, o.from, to)
			}
			if !idx.sameDeclaration(o.space, o.from, to) {
				return nil, fmt.Errorf("%s: %s %d -> %d changes the declaration", origin, o.space, o.from, to)
			}
			if err := p.add(o.space, o.from, to, origin); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

// A name on either side is independent evidence. Anonymous types retain
// only the paired witness; no name is synthesized from their numeric value.
// Func-point types are keyed by their define name (REA: the compiler's
// type tree is name-keyed and redefinition is fatal), so declared sigtype
// observations resolve through TypeByID like other type spaces; call-site
// sigtype identity is enforced separately in buildRemapPlan.
func (idx *mergeIndexes) sameDeclaration(space string, from, to uint64) bool {
	decl := func(g generationIndex, id uint64) string {
		switch space {
		case "prop":
			return g.props[id]
		case "event":
			return g.events[id]
		case "vartype", "rtype", "defparam":
			if g.types.TypeByID[id] == "" {
				return g.resourceTypes[id]
			}
		}
		if enum, ok := strings.CutPrefix(space, "enum:"); ok {
			return g.enums[enum].Rev[id]
		}
		return g.types.TypeByID[id]
	}
	return decl(idx.iso, from) == decl(idx.prev, to)
}

func retypeField(rt interfaceRetype, path string) bool {
	switch rt.Kind {
	case "vartype":
		return path == "Var "+rt.Key+"/TypeID"
	case "sigtype":
		return path == "Func "+rt.Key+"/Type"
	case "rtype":
		return path == "Func "+rt.Key+"/ReturnType"
	case "defparam":
		index := fmt.Sprint(rt.ParamIndex)
		if rt.OutParam {
			return path == "Func "+rt.Key+"/DefParam.OutType/"+index
		}
		return path == "Func "+rt.Key+"/DefParam.Type/"+index || path == "Func "+rt.Key+"/ParamTypes/"+index
	}
	return false
}
