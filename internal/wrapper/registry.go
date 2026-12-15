package wrapper

import (
	"encoding/json"
	"fmt"

	"craftland/internal/gen"
	"slices"
	"strings"
)

// declaration is the shared declaration parser in internal/gen; the
// alias keeps harvest code readable while the parser stays testable
// against the shipped toolchain libraries.
type declaration = gen.Declaration

func declarations(owner string, data []byte) map[string][]declaration {
	return gen.Declarations(owner, data)
}

type apiEntry struct {
	ID          uint64
	Owner, Name string
	Signatures  []declaration
}
type semanticRegistry struct {
	Types, Events, Enums map[uint64]string
	TypeAliases          map[uint64][]string
	APIIDs               map[uint64]bool
	Properties           map[int64][]string
	APIs                 map[string]apiEntry
	Roles                map[string]operandRole
}

func apiKey(id uint64, name string) string { return u64s(id) + "|" + name }
func harvestRegistry(files map[string][]byte, mirror []byte, p compatibility) (semanticRegistry, error) {
	type symbol struct {
		ID   int64
		Name string
	}
	var doc struct {
		FileSpaces []struct {
			Path   string
			Symbol struct {
				Components []struct {
					ID    int64
					Name  string
					Props []symbol
				}
				Events, APIs, Enums []symbol
			}
		}
	}
	r := semanticRegistry{Enums: map[uint64]string{}, TypeAliases: map[uint64][]string{}, APIIDs: map[uint64]bool{}, Types: map[uint64]string{}, Events: map[uint64]string{}, Properties: map[int64][]string{}, APIs: map[string]apiEntry{}, Roles: map[string]operandRole{}}
	if err := json.Unmarshal(mirror, &doc); err != nil {
		return r, err
	}
	put := func(index map[uint64]string, id int64, name string) {
		if id < 0 || name == "" {
			return
		}
		k := uint64(id)
		if prev, ok := index[k]; ok && prev != name {
			name = ""
		}
		index[k] = name
	}
	for _, space := range doc.FileSpaces {
		owner := strings.ReplaceAll(space.Path, "\\", "/")
		decls := declarations(owner, files[owner])
		for _, v := range space.Symbol.Components {
			put(r.Types, v.ID, v.Name)
			if v.ID >= 0 && v.Name != "" {
				r.TypeAliases[uint64(v.ID)] = append(r.TypeAliases[uint64(v.ID)], v.Name)
			}
			for _, prop := range v.Props {
				r.Properties[prop.ID] = append(r.Properties[prop.ID], v.Name+"."+prop.Name)
			}
		}
		for _, e := range space.Symbol.Enums {
			put(r.Enums, e.ID, e.Name)
		}
		for _, e := range space.Symbol.Events {
			put(r.Events, e.ID, e.Name)
		}
		for _, a := range space.Symbol.APIs {
			if a.ID <= 0 || a.Name == "" {
				continue
			}
			r.APIIDs[uint64(a.ID)] = true
			key := apiKey(uint64(a.ID), a.Name)
			candidate := apiEntry{uint64(a.ID), owner, a.Name, decls[a.Name]}
			if old, dup := r.APIs[key]; dup && old.Owner != owner {
				candidate = apiEntry{}
			}
			r.APIs[key] = candidate
		}
	}
	for id, name := range r.Types {
		if name == "" {
			delete(r.Types, id)
		}
	}
	for _, a := range r.APIs {
		role, approved := p.Roles[a.Name]
		if !approved {
			continue
		}
		if role.Position < 0 {
			return r, fmt.Errorf("invalid operand position")
		}
		switch role.Space {
		case "event":
			if len(a.Signatures) == 0 {
				return r, fmt.Errorf("missing event declaration %s", a.Name)
			}
			for _, d := range a.Signatures {
				if role.Position >= len(d.Params) || d.Params[role.Position] != "EventID" {
					return r, fmt.Errorf("event signature drift %s", a.Name)
				}
			}
		case "prop": // dedicated compiler codegen, verified by the binding probe
		default:
			return r, fmt.Errorf("unsupported operand space")
		}
		r.Roles[a.Name] = role
	}
	if len(r.Roles) != len(p.Roles) || len(r.Types) == 0 || len(r.APIs) == 0 {
		return r, fmt.Errorf("incomplete builtin registry")
	}
	return r, nil
}

// scalarNames/currentRoles/reserved/stableOperand fail closed when no
// generation is pinned: production always pins via runProfiled (or
// passthroughs), so an unpinned caller gets no identity evidence rather
// than the reviewed profile's baked-in fallback tables. Tests that need
// registry semantics pin a fixture context explicitly (staging_test.go
// pinLegacyProfile, generation_test.go generationFixture).
func scalarNames() map[uint64]string {
	if c := processGeneration.Load(); c != nil {
		return c.registry.Types
	}
	return map[uint64]string{}
}
func currentRoles() map[string]operandRole {
	if c := processGeneration.Load(); c != nil {
		return c.registry.Roles
	}
	return map[string]operandRole{}
}
func roleOf(f *Msg) operandRole {
	name := strings.TrimPrefix(msgStr(f, funcCallerFieldName), "Invoke ")
	name = strings.TrimPrefix(name, "Entity.")
	return currentRoles()[name]
}
func operandSpace(f *Msg, i int) string {
	role := roleOf(f)
	if role.Position == i {
		return role.Space
	}
	return ""
}
func replSpaceOfFunc(f *Msg) string { return roleOf(f).Space }

// A registered compiler has a reserved domain below the allocator floor.
// The interval from the floor to UIDSeed may contain editor-owned partials
// that still require owner and manifest checks, never blanket identity.
func reserved(id uint64) bool {
	c := processGeneration.Load()
	if c == nil {
		return false
	}
	return id < c.profile.Floor
}
func stableOperand(space string, id uint64) bool {
	if int64(id) < 0 || id == 0 {
		return true
	}
	c := processGeneration.Load()
	if c == nil {
		return false
	}
	switch space {
	case "event":
		_, declared := c.registry.Events[id]
		return declared
	case "prop":
		return len(c.registry.Properties[int64(id)]) > 0
	case "sigtype":
		return c.registry.APIIDs[id]
	default:
		return len(c.registry.TypeAliases[id]) > 0 || c.registry.Enums[id] != ""
	}
}

// Editor symbols below the staged effective seed must not be translated
// between two different numbers by positional pairing.
func protectedID(id uint64) bool {
	if c := processGeneration.Load(); c != nil {
		return id < max(c.symbol.Seed, c.profile.Floor)
	}
	// Unpinned: protect everything (fail closed — positional pairs in
	// the stable range must not translate between different numbers).
	return true
}

// A declaration on both sides supplies the alias. A bare ID is never
// sufficient to pick one of multiple names for an owner.
func ownerMatches(owner uint64, name string) bool {
	if name == "" {
		return false
	}
	if c := processGeneration.Load(); c != nil {
		return slices.Contains(c.registry.TypeAliases[owner], name)
	}
	return scalarNames()[owner] == name
}
