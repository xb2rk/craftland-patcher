package wrapper

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Signature candidates retain declaration ownership and overloads. IDs
// alias across APIs, so neither the numeric ID nor the name is unique.
type declaration struct {
	Owner, Name string
	Params      []string
	Return      string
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

var funcDeclaration = regexp.MustCompile(`^func[ \t]+([A-Za-z_]\w*)[ \t]*\(([^()]*)\)[ \t]*([^{};]*)$`)

// Read plain library declarations conservatively. A nested generic comma
// is not a parameter separator. Do not infer IDs from declaration order.
func declarations(owner string, data []byte) map[string][]declaration {
	out := map[string][]declaration{}
	text := stripComments(string(data))
	for _, line := range strings.Split(text, "\n") {
		m := funcDeclaration.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		d := declaration{Owner: owner, Name: m[1], Return: strings.Join(strings.Fields(m[3]), "")}
		args := strings.TrimSpace(m[2])
		depth, start := 0, 0
		valid := true
		if args != "" {
			for i, c := range args + "," {
				switch c {
				case '<':
					depth++
				case '>':
					depth--
				case ',':
					if depth != 0 {
						continue
					}
					fields := strings.Fields(args[start:i])
					if len(fields) < 2 {
						valid = false
						break
					}
					d.Params = append(d.Params, strings.Join(fields[1:], ""))
					start = i + 1
				}
				if depth < 0 {
					valid = false
				}
			}
		}
		if valid && depth == 0 {
			out[d.Name] = append(out[d.Name], d)
		}
	}
	return out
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

func scalarNames() map[uint64]string {
	if c := processGeneration.Load(); c != nil {
		return c.registry.Types
	}
	return builtinScalarTypeNames
}
func currentRoles() map[string]operandRole {
	if c := processGeneration.Load(); c != nil {
		return c.registry.Roles
	}
	return profiles[0].Roles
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
	floor := profiles[0].Floor
	if c := processGeneration.Load(); c != nil {
		floor = c.profile.Floor
	}
	return id < floor
}
func stableOperand(space string, id uint64) bool {
	if int64(id) < 0 || id == 0 {
		return true
	}
	c := processGeneration.Load()
	if c == nil {
		return reserved(id)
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
	return reserved(id)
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
