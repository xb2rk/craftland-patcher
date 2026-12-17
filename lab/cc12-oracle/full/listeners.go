package main

type listenerSignature struct {
	module string
	id     uint64
	params []Param
}

// Pin a listener to either a source event declaration or an unambiguous
// official declaration paired with the builtin numeric symbol mirror.
func (c *graphCtx) listenerID(qualifier, name string, params []Param) (uint64, bool) {
	if id, signature, ok := c.bindEvent(qualifier, name); ok {
		return id, sameParams(signature, params)
	}
	module := ""
	if qualifier != "" {
		fi := c.idx.Files[c.file]
		if fi == nil {
			return 0, false
		}
		for _, im := range fi.Imports {
			if im.Alias != qualifier {
				continue
			}
			if module != "" || im.Target != pathBase(im.Target) || manifestImportTarget(c.file, im.Target, c.idx) != "" {
				return 0, false
			}
			module = im.Target
		}
		if module == "" {
			return 0, false
		}
	}
	var id uint64
	for _, candidate := range c.bs.listeners[name] {
		if (module != "" && candidate.module != module) || !sameParams(candidate.params, params) {
			continue
		}
		if id != 0 && id != candidate.id {
			return 0, false
		}
		id = candidate.id
	}
	return id, id != 0
}
