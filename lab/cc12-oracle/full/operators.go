package main

import "craftland/lab/cc12-oracle/full/wire"

type binaryOperator struct {
	op       uint64
	selector int64
}

type operatorIR struct {
	binary      binaryOperator
	pos         string
	left, right typedOperand
	not         bool
}

var binaryOperators = map[string]binaryOperator{
	"<":  {opCompare, 1},
	"<=": {opCompare, 2},
	">=": {opCompare, 3},
	">":  {opCompare, 4},
	"==": {opCompare, 5},
	"!=": {opCompare, 6},
	"&&": {opCompare, 7},
	"||": {opCompare, 8},
	"+":  {opArithmetic, 1},
	"-":  {opArithmetic, 2},
	"*":  {opArithmetic, 3},
	"/":  {opArithmetic, 4},
	"%":  {opArithmetic, 5},
	"&":  {opBitwiseCommon, 6},
	"|":  {opBitwiseCommon, 7},
	"^":  {opBitwiseCommon, 8},
	"<<": {opBitwiseCommon, 9},
	">>": {opBitwiseCommon, 10},
}

func (c *graphCtx) bindOperator(n *gnode) (typedOperand, bool) {
	if n == nil || n.Rule != "expression" {
		return typedOperand{}, false
	}
	k := n.Children
	if len(k) == 2 && k[0].Tok == "!" {
		v, ok := c.bindOperand(k[1])
		return typedOperand{typ: "bool", operator: &operatorIR{pos: c.pos(k[0]), left: v, not: true}}, ok && v.typ == "bool"
	}
	if len(k) != 3 {
		return typedOperand{}, false
	}
	if k[0].Tok == "(" && k[2].Tok == ")" {
		return c.bindOperand(k[1])
	}
	token := tokTextJoined(k[1])
	op, known := binaryOperators[token]
	if !known || k[0].Rule != "expression" || k[2].Rule != "expression" {
		return typedOperand{}, false
	}
	l, lOK := c.bindOperand(k[0])
	r, rOK := c.bindOperand(k[2])
	equality := token == "==" || token == "!="
	nilCmp := equality && ((l.isNil && operandAssignable(r.typ, l)) || (r.isNil && operandAssignable(l.typ, r)))
	enumCmp := equality && (enumAssignableTo(l, r.typ) || enumAssignableTo(r, l.typ))
	if !lOK || !rOK || (l.typ != r.typ && !nilCmp && !enumCmp) {
		return typedOperand{}, false
	}
	pos := c.pos(tokAt(k[1]))
	typ := l.typ
	switch op.op {
	case opBitwiseCommon:
		if typ != "int" {
			return typedOperand{}, false
		}
		pos = c.pos(tokAt(k[0]))
	case opArithmetic:
		if typ != "int" && typ != "float" {
			return typedOperand{}, false
		}
	case opCompare:
		if (token == "&&" || token == "||") && typ != "bool" {
			return typedOperand{}, false
		}
		typ = "bool"
	}
	return typedOperand{typ: typ, operator: &operatorIR{binary: op, pos: pos, left: l, right: r}}, true
}

func (c *graphCtx) lowerOperator(op operatorIR) *wire.Msg {
	l := c.lowerOperand(op.left)
	if op.not {
		if l == nil {
			return nil
		}
		f := caller(op.pos, "Invoke Not", opNot, []*wire.Msg{l}, nil)
		f.V[wire.FuncCallerFieldReturnType] = v64(scalarBool)
		return f
	}
	return c.lowerBinary(op.binary, op.pos, l, c.lowerOperand(op.right))
}

func (c *graphCtx) lowerBinary(op binaryOperator, pos string, left, right *wire.Msg) *wire.Msg {
	if left == nil || right == nil {
		c.unres("binary-operand:" + pos)
		return nil
	}
	var name string
	var ret uint64
	params := []*wire.Msg{left, intVal(op.selector), right}
	switch op.op {
	case opCompare:
		name, ret = "Invoke Compare", scalarBool
	case opArithmetic:
		name, ret = "Invoke Arithmetic", c.typeID("Number")
	case opBitwiseCommon:
		name, ret = "Invoke BitwiseCommon", scalarInt
		params = []*wire.Msg{left, right, intVal(op.selector)}
	default:
		return nil
	}
	f := caller(pos, name, op.op, params, nil)
	f.V[wire.FuncCallerFieldReturnType] = v64(ret)
	return f
}
