package main

import (
	"strings"

	"craftland/lab/cc12-oracle/full/wire"
)

type collectionReadIR struct {
	family, typ, position string
	base, key             typedOperand
}

type collectionABI struct {
	library, read, write, erased string
}

var collectionAPIs = map[string]collectionABI{
	"List": {"List.fcc", "ListGetElement", "ListSetElement", "List<object>"},
	"Map":  {"Map.fcc", "MapGetValue", "SetElement", "Map<object, object>"},
}

func (c *graphCtx) bindCollectionRead(n *gnode) (collectionReadIR, bool) {
	if n == nil || n.Rule != "expression" || len(n.Children) != 2 || n.Children[1].Rule != "index" {
		return collectionReadIR{}, false
	}
	index := n.Children[1]
	base, ok := c.bindOperand(n.Children[0])
	if !ok {
		return collectionReadIR{}, false
	}
	family, keyType, valueType, ok := collectionTypes(base.typ)
	if !ok {
		return collectionReadIR{}, false
	}
	key, ok := c.bindOperand(findChild(index, "expression"))
	if !ok || !operandAssignable(keyType, key) {
		return collectionReadIR{}, false
	}
	return collectionReadIR{family, valueType, c.pos(tokAt(index)), base, key}, true
}

func (c *graphCtx) lowerCollectionRead(n collectionReadIR) *wire.Msg {
	spec := collectionAPIs[n.family]
	id := c.bs.APIsByFile[spec.library][spec.read]
	base, key := c.lowerOperand(n.base), c.lowerOperand(n.key)
	if id == 0 || base == nil || key == nil {
		c.unres("collection-read:" + n.family)
		return nil
	}
	return caller(n.position, "Invoke "+spec.read, id, []*wire.Msg{base, key}, nil)
}

func (c *graphCtx) lowerCollectionWrite(n collectionReadIR, pos string, v typedOperand, assignment string) *wire.Msg {
	// EnterVarModify checks arithmetic and bitwise types before lowering.
	// The stock indexed setter takes only the collection, key and value.
	compound, hasEquals := strings.CutSuffix(assignment, "=")
	op := binaryOperators[compound]
	allowed := assignment == "=" || hasEquals &&
		(op.op == opArithmetic && (n.typ == "int" || n.typ == "float") || op.op == opBitwiseCommon && n.typ == "int")
	if !operandAssignable(n.typ, v) || !allowed {
		c.unres("collection-write:" + n.family + ":" + assignment)
		return nil
	}
	spec := collectionAPIs[n.family]
	id := c.bs.APIsByFile[spec.library][spec.write]
	base, key, value := c.lowerOperand(n.base), c.lowerOperand(n.key), c.lowerOperand(v)
	if id == 0 || base == nil || key == nil || value == nil {
		c.unres("collection-write-abi:" + n.family)
		return nil
	}
	return statementCaller(pos, "Invoke "+spec.write, id, []*wire.Msg{base, key, value}, nil)
}

type mapEntry struct {
	key, value typedOperand
}

func (c *graphCtx) bindCollectionLiteral(expr *gnode, expected string) (typedOperand, bool) {
	if n := unwrapTo(expr, "mapV"); n != nil {
		typ := tokTextJoined(findChild(n, "mapT"))
		if typ == "" {
			typ = expected
		}
		family, keyType, valueType, ok := collectionTypes(typ)
		if !ok || family != "Map" {
			return typedOperand{}, false
		}
		out := typedOperand{typ: typ, entries: []mapEntry{}}
		for _, entry := range findChildren(findChild(n, "mapLiteralList"), "mapLiteralListItem") {
			operands := findChildren(entry, "expression")
			if len(operands) != 2 {
				return typedOperand{}, false
			}
			k, keyOK := c.bindExpectedOperand(operands[0], keyType)
			v, valueOK := c.bindExpectedOperand(operands[1], valueType)
			if !keyOK || !valueOK || !operandAssignable(keyType, k) || !operandAssignable(valueType, v) {
				return typedOperand{}, false
			}
			out.entries = append(out.entries, mapEntry{k, v})
		}
		return out, true
	}
	n := unwrapTo(expr, "listV")
	if n == nil {
		return typedOperand{}, false
	}
	typ := tokTextJoined(findChild(n, "listT"))
	items := findChildren(findChild(n, "literalList"), "expression")
	if typ == "" {
		typ = expected
		// Empty braces use the list grammar alternative even in Map context.
		if family, _, _, ok := collectionTypes(typ); ok && family == "Map" && len(items) == 0 {
			return typedOperand{typ: typ, entries: []mapEntry{}}, true
		}
	}
	family, _, element, ok := collectionTypes(typ)
	if !ok || family != "List" {
		return typedOperand{}, false
	}
	out := typedOperand{typ: typ, list: []typedOperand{}}
	for _, item := range items {
		v, ok := c.bindExpectedOperand(item, element)
		if !ok || !operandAssignable(element, v) {
			return typedOperand{}, false
		}
		out.list = append(out.list, v)
	}
	return out, true
}

func (c *graphCtx) lowerMap(entries []mapEntry) *wire.Msg {
	var keys, values []*wire.Msg
	for _, pair := range entries {
		k, v := c.lowerOperand(pair.key), c.lowerOperand(pair.value)
		if k == nil || v == nil {
			return nil
		}
		keys = append(keys, k)
		values = append(values, v)
	}
	return msg(map[int][]any{
		wire.VarValueFieldIsMap: v64(1),
		wire.VarValueFieldMapValue: sub(msg(map[int][]any{
			wire.MapValueFieldKeys: msgsToAny(keys), wire.MapValueFieldValues: msgsToAny(values),
		})),
	})
}

// A local setter retains both the numeric slot and the declaration's
// debug identity. Modes are the same as project-property setters.
func (c *graphCtx) lowerValueWrite(target valueSymbol, pos string, v typedOperand, assignment string) *wire.Msg {
	mode, ok := propertyAssignmentMode(target.typ, assignment)
	if !ok || !operandAssignable(target.typ, v) {
		c.unres("value-write:" + target.name + ":" + assignment)
		return nil
	}
	rhs := c.lowerOperand(v)
	if rhs == nil {
		return nil
	}
	if target.kind == localSlot {
		return statementCaller(pos, "Invoke SetLocalVarByIndex", 94, []*wire.Msg{
			intVal(int64(target.slot)), rhs, intVal(mode), strVal(target.position),
		}, nil)
	}
	return statementCaller(pos, "Invoke SetSelfGraphProperty", opSetSelfGraphProperty, []*wire.Msg{
		strVal(target.position), rhs, intVal(mode),
	}, nil)
}
