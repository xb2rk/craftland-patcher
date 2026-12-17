package main

import (
	"strconv"
	"strings"
)

type enumValue struct {
	name      string
	integer   int64
	str       string
	isString  bool
	localType uint64
}

func enumDecl(n *gnode) Decl {
	h := findChild(n, "defineEnumHeader")
	d := Decl{Kind: "enum", Name: domainTypeName(findChild(h, "domainType"))}
	for _, decorator := range findChildren(n, "decoratorForEnumDecl") {
		if element := findChild(decorator, "decoratorElementDecl"); element != nil {
			d.ElementType = tokTextJoined(findChild(element, "domainType"))
		}
	}
	blk := findChild(h, "enumBlock")
	if blk == nil {
		blk = findChild(n, "enumBlock")
	}
	var visit func(*gnode)
	visit = func(x *gnode) {
		if x == nil {
			return
		}
		if x.Rule == "enumStmt" {
			m := Member{Kind: "enum-member", Name: identOf(findChild(x, "qualifiedIdent"))}
			if lit := findChild(x, "basicLit"); lit != nil {
				m.SigHash = hashNode(lit)
				m.InitHash = m.SigHash
				m.InitText = tokTextJoined(lit)
			}
			d.Members = append(d.Members, m)
			return
		}
		for _, ch := range x.Children {
			visit(ch)
		}
	}
	visit(blk)
	return d
}

func enumValues(d Decl) ([]enumValue, uint64, bool) {
	kind := uint64(enumBaseInt)
	for _, m := range d.Members {
		if t := strings.TrimSpace(m.InitText); strings.HasPrefix(t, "\"") || strings.HasPrefix(t, "\x60") {
			kind = scalarString
			break
		}
	}
	var out []enumValue
	var next int64
	valid := true
	for _, m := range d.Members {
		t := strings.TrimSpace(m.InitText)
		value := enumValue{name: m.Name, isString: kind == scalarString}
		if value.isString {
			if t != "" {
				v, err := strconv.Unquote(t)
				if err != nil {
					valid = false
				}
				value.str = v
			}
		} else {
			if t != "" {
				v, err := strconv.ParseInt(t, 0, 64)
				if err != nil {
					valid = false
				} else {
					next = v
				}
			}
			value.integer = next
			next++
		}
		out = append(out, value)
	}
	return out, kind, valid
}

type builtinEnum struct {
	file string
	decl Decl
}

func (bs *builtinSymbol) builtinEnum(fi *FileIndex, typeName string) (builtinEnum, bool) {
	qualifier, name, qualified := strings.Cut(typeName, ".")
	if !qualified {
		name = qualifier
	}
	matches := bs.enumDecls[name]
	if len(matches) != 1 {
		return builtinEnum{}, false
	}
	if !qualified {
		return matches[0], true
	}
	if fi == nil {
		return builtinEnum{}, false
	}
	visible := 0
	for _, im := range fi.Imports {
		if im.Alias == qualifier && im.Target == matches[0].file && (im.Ident == "" || im.Ident == name) {
			visible++
		}
	}
	return matches[0], visible == 1
}

func (c *graphCtx) bindEnum(typeName, item string) (typedOperand, bool) {
	head, _, _ := strings.Cut(typeName, ".")
	if _, shadowed := c.value(head); shadowed {
		return typedOperand{}, false
	}
	d, ok := c.visibleDecl("enum", typeName)
	if !ok {
		match, visible := c.bs.builtinEnum(c.idx.Files[c.file], typeName)
		if !visible {
			return typedOperand{}, false
		}
		d = &match.decl
	}
	items, _, valid := enumValues(*d)
	if !valid {
		return typedOperand{}, false
	}
	var value *enumValue
	for i, v := range items {
		if v.name == item {
			if value != nil {
				return typedOperand{}, false
			}
			value = &items[i]
		}
	}
	if value == nil {
		return typedOperand{}, false
	}
	out := typedOperand{typ: d.Name, enum: value, enumLocal: c.alloc.Types[d.Name]}
	if d.ElementType != "" {
		out.elementEnum = out.enumLocal
		if out.elementEnum == 0 {
			out.elementEnum = c.bs.EnumsByName[d.Name]
		}
		if c.alloc.editor != nil && out.enumLocal == 0 && out.elementEnum != 0 {
			witness, ok := c.alloc.elements[d.Name+"."+item]
			if !ok {
				return typedOperand{}, false
			}
			out.enum = &witness
		}
	}
	c.alloc.recordEnum(c.file, out)
	return out, true
}
