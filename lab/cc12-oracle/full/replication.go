package main

import (
	"strings"

	"craftland/lab/cc12-oracle/full/wire"
)

// A source property reference names a component and a member. Its numeric
// operand comes only from this candidate's assembly allocation.
type propertyIR struct {
	component, member, typ, position string
	id                               uint64
	receiver                         typedOperand
}

// Bind declarations visible in this file. Reject duplicate allocation names
// even when only one duplicate is imported, since the allocator keys by name.
func (c *graphCtx) visibleDecl(kind, qualified string) (*Decl, bool) {
	qualifier, name, ok := strings.Cut(qualified, ".")
	if !ok {
		qualifier, name = "", qualifier
	}
	if name == "" || strings.Contains(name, ".") {
		return nil, false
	}
	visible := map[string]bool{}
	if qualifier == "" {
		visible[c.file] = true
	}
	fi := c.idx.Files[c.file]
	if fi == nil {
		return nil, false
	}
	for _, im := range fi.Imports {
		if qualifier != "" && im.Alias != qualifier {
			continue
		}
		if im.Ident != "" && im.Ident != name {
			continue
		}
		if target := resolveImportTarget(c.file, im.Target, c.idx); target != "" {
			visible[target] = true
		}
	}
	var matched *Decl
	declarations := 0
	for path, entry := range c.idx.Files {
		for i, d := range entry.Decls {
			if d.Kind != kind || d.Name != name {
				continue
			}
			declarations++
			if visible[path] {
				matched = &entry.Decls[i]
			}
		}
	}
	return matched, matched != nil && declarations == 1
}

func (c *graphCtx) bindProperty(expr *gnode) (propertyIR, bool) {
	if expr == nil || expr.Rule != "expression" || len(expr.Children) != 3 || expr.Children[1].Tok != "." {
		return propertyIR{}, false
	}
	sel, member := expr.Children[0], expr.Children[2]
	if len(sel.Children) != 4 || sel.Children[1].Tok != "<" || sel.Children[2].Rule != "domainType" || sel.Children[3].Tok != ">" || member.Rule != "qualifiedIdent" {
		return propertyIR{}, false
	}
	owner := tokTextJoined(sel.Children[2])
	d, local := c.visibleDecl("component", owner)
	host, ok := c.bindOperand(sel.Children[0])
	if !ok || !isEntity(host.typ) {
		return propertyIR{}, false
	}
	name := identOf(member)
	if !local {
		return c.bindEditorProperty(owner, name, c.pos(expr.Children[1]), host)
	}
	var typ string
	for _, field := range d.Members {
		if field.Kind == "field" && field.Name == name {
			if typ != "" {
				return propertyIR{}, false
			}
			typ = field.TypeText
		}
	}
	id := c.alloc.Props[d.Name+"."+name]
	if typ == "" || id == 0 {
		return propertyIR{}, false
	}
	c.recordBoundProperty(c.alloc.Types[d.Name], id)
	return propertyIR{component: d.Name, member: name, typ: typ, position: c.pos(expr.Children[1]), id: id, receiver: host}, true
}

func (c *graphCtx) bindEditorProperty(owner, name, pos string, host typedOperand) (propertyIR, bool) {
	e := c.alloc.editor
	if e == nil {
		return propertyIR{}, false
	}
	if alias, ident, ok := strings.Cut(owner, "."); ok {
		matched := false
		for _, im := range c.idx.Files[c.file].Imports {
			if im.Alias == alias {
				if matched || im.Target != editorGenLibrary {
					return propertyIR{}, false
				}
				matched = true
			}
		}
		if !matched {
			return propertyIR{}, false
		}
		owner = ident
	}
	// A same-named project declaration that failed scope/uniqueness
	// checks cannot be rescued by a similarly spelled editor symbol.
	if c.alloc.Types[owner] != 0 {
		return propertyIR{}, false
	}
	p, ok := e.findProp(owner, name)
	if !ok {
		return propertyIR{}, false
	}
	c.recordBoundProperty(p.owner, p.id)
	return propertyIR{component: p.component, member: p.name, typ: p.typ, position: pos, id: p.id, receiver: host}, true
}

func (c *graphCtx) recordBoundProperty(owner, id uint64) {
	if f := c.alloc.graphFacts(c.file); f != nil {
		f.properties[boundProperty{owner: owner, id: id}] = true
	}
}
func isEntity(typ string) bool {
	return typ == "entity" || (strings.HasPrefix(typ, "entity<") && strings.HasSuffix(typ, ">"))
}

func int64Val(id uint64) *wire.Msg {
	return msg(map[int][]any{wire.VarValueFieldIsInt64: v64(1), wire.VarValueFieldInt64Value: v64(id)})
}

func (c *graphCtx) lowerPropertyRead(p propertyIR) *wire.Msg {
	host := c.lowerOperand(p.receiver)
	id, ok := c.bs.uniqueAPI("GetReplicationData")
	if host == nil || !ok {
		c.unres("replication-read:" + p.component + "." + p.member)
		return nil
	}
	return caller(p.position, "Invoke GetReplicationData", id, []*wire.Msg{host, int64Val(p.id)}, nil)
}

func (c *graphCtx) lowerPropertyWrite(p propertyIR, read typedOperand, assignment, pos string) *wire.Msg {
	mode, allowed := propertyAssignmentMode(p.typ, assignment)
	if !allowed {
		c.unres("replication-assignment:" + assignment + ":" + p.component + "." + p.member)
		return nil
	}
	if !operandAssignable(p.typ, read) {
		c.unres("replication-value:" + p.component + "." + p.member)
		return nil
	}
	host, value := c.lowerOperand(p.receiver), c.lowerOperand(read)
	id, ok := c.bs.uniqueAPI("SetReplicationData")
	if host == nil || value == nil || !ok {
		c.unres("replication-write:" + p.component + "." + p.member)
		return nil
	}
	return statementCaller(pos, "Invoke SetReplicationData", id, []*wire.Msg{host, int64Val(p.id), value, intVal(mode)}, nil)
}

func (bs *builtinSymbol) uniqueAPI(name string) (uint64, bool) {
	var seen uint64
	for _, list := range bs.APIsByFile {
		if id := list[name]; id != 0 {
			if seen != 0 && seen != id {
				return 0, false
			}
			seen = id
		}
	}
	return seen, seen != 0
}

func (c *graphCtx) bindEvent(qualifier, name string) (uint64, []Param, bool) {
	qualified := name
	if qualifier == "" {
		if _, shadowed := c.value(name); shadowed {
			return 0, nil, false
		}
	} else {
		if _, shadowed := c.value(qualifier); shadowed {
			return 0, nil, false
		}
		qualified = qualifier + "." + name
	}
	if d, ok := c.visibleDecl("event", qualified); ok {
		id := c.alloc.Events[d.Name]
		return id, d.Params, id != 0
	}
	e := c.alloc.editor
	fi := c.idx.Files[c.file]
	if e == nil || fi == nil || qualifier == "" && c.alloc.Events[name] != 0 {
		return 0, nil, false
	}
	sig, found := e.events[name]
	if !found {
		return 0, nil, false
	}
	visible := 0
	for _, im := range fi.Imports {
		if im.Target == sig.module && (qualifier == "" || im.Alias == qualifier) && (im.Ident == "" || im.Ident == name) {
			visible++
		}
	}
	return sig.id, sig.params, visible == 1
}
