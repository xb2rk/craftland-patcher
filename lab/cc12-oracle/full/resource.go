package main

import "strings"

// EditorGen binds a declared enum to either its mirrored values or its
// declaration values according to the paired symbol's ID space.
func (c *graphCtx) bindEditorEnum(expr *gnode) (typedOperand, bool) {
	e := c.alloc.editor
	if e == nil {
		return typedOperand{}, false
	}
	ts := allChan0(expr)
	if len(ts) != 3 && len(ts) != 5 {
		return typedOperand{}, false
	}
	var qualifier string
	if len(ts) == 5 {
		if ts[1].Tok != "." {
			return typedOperand{}, false
		}
		qualifier = ts[0].Tok
		ts = ts[2:]
	}
	if ts[1].Tok != "." {
		return typedOperand{}, false
	}
	owner, name := ts[0].Tok, ts[2].Tok
	if _, shadowed := c.value(owner); shadowed || c.alloc.Types[owner] != 0 {
		return typedOperand{}, false
	}
	if qualifier != "" {
		if _, shadowed := c.value(qualifier); shadowed {
			return typedOperand{}, false
		}
	}
	fi := c.idx.Files[c.file]
	if fi == nil {
		return typedOperand{}, false
	}
	visible := 0
	for _, im := range fi.Imports {
		if qualifier != "" && im.Alias != qualifier {
			continue
		}
		if im.Target == editorGenLibrary && (im.Ident == "" || im.Ident == owner) {
			visible++
		}
	}
	if visible != 1 {
		return typedOperand{}, false
	}
	v, ok := e.enums[owner][name]
	if !ok {
		return typedOperand{}, false
	}
	out := typedOperand{typ: owner, enum: &v}
	id := e.types[owner]
	if e.enumTypes[id] == owner {
		out.enumLocal = id
		c.alloc.recordEnum(c.file, out)
	}
	if e.resourceKeys[id] == owner {
		out.componentView = id
	}
	return out, true
}

func (c *graphCtx) bindComponentView(n *gnode) (typedOperand, bool) {
	if n == nil || n.Rule != "expression" || len(n.Children) != 4 {
		return typedOperand{}, false
	}
	k := n.Children
	if k[1].Tok != "<" || k[2].Rule != "domainType" || k[3].Tok != ">" {
		return typedOperand{}, false
	}
	text := tokTextJoined(k[2])
	host, ok := c.bindOperand(k[0])
	if !ok || !isEntity(host.typ) {
		return typedOperand{}, false
	}
	d, local := c.visibleDecl("component", text)
	var id uint64
	if local {
		id = c.alloc.Types[d.Name]
	} else if !strings.Contains(text, ".") && c.alloc.Types[text] == 0 {
		if c.alloc.editor != nil {
			id = c.alloc.editor.components[text]
		}
		if id == 0 && c.bs.components[text] {
			id = c.bs.TypesByName[text]
		}
	}
	if id == 0 {
		return typedOperand{}, false
	}
	host.typ = "entity<" + text + ">"
	host.componentView = id
	return host, true
}
