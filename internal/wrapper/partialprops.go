package wrapper

import (
	"encoding/json"
	"path/filepath"
)

// Partial fields on built-in components are declared in EditorGenLib, not
// necessarily in the assembly TypeMap. Bare names such as Arg0 are not unique.
type partialField struct {
	owner           uint64
	component, name string
}
type partialFields map[uint64]partialField

func readPartialFields(dir string) partialFields {
	var doc struct {
		FileSpaces []struct {
			Path   string
			Symbol struct {
				Components []struct {
					ID    uint64
					Name  string
					Props []struct {
						ID   uint64
						Name string
					}
				}
			}
		}
	}
	if json.Unmarshal(readFileBytes(filepath.Join(dir, editorGenSymbolName)), &doc) != nil {
		return nil
	}
	fields := partialFields{}
	owners := map[uint64]bool{}
	names := map[string]bool{}
	for _, file := range doc.FileSpaces {
		for _, c := range file.Symbol.Components {
			if owners[c.ID] || names[c.Name] {
				return nil
			}
			owners[c.ID], names[c.Name] = true, true
			seen := map[string]bool{}
			for _, p := range c.Props {
				if _, dup := fields[p.ID]; dup || seen[p.Name] || p.Name == "" || c.Name == "" {
					return nil
				}
				seen[p.Name] = true
				if file.Path != "EditorGenLib.fcc" {
					return nil
				}
				fields[p.ID] = partialField{c.ID, c.Name, p.Name}
			}
		}
	}
	return fields
}

// Only prove identity here. A different ID would also require rewriting
// every graph operand, which a manifest-only proof cannot authorize.
func (r *manifestRemapper) stablePartial(owner uint64, ids []uint64) bool {
	name, known := builtinScalarTypeNames[owner]
	if !known || name == "" || len(ids) == 0 || r.c.mapsI.TypeByID[owner] != "" || r.c.mapsP.TypeByID[owner] != "" {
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
		if !ok || id < 100000 || seen[id] || f.owner != owner || f.component != name || r.prevPartial[id] != f {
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
