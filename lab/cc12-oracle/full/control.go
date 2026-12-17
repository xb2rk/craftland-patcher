package main

import (
	"strconv"

	"craftland/lab/cc12-oracle/full/wire"
)

type controlKind uint8

const (
	branchControl controlKind = iota + 1
	whileControl
	indexControl
	rangeControl
)

type branchSyntax struct {
	condition, block *gnode
	pos              string
}

type controlSyntax struct {
	kind  controlKind
	pos   string
	arms  []branchSyntax
	args  []*gnode
	names []*gnode
	body  *gnode
}

type controlIR struct {
	kind   controlKind
	pos    string
	values []typedOperand
	arms   []branchSyntax
	vars   []valueSymbol
	body   *gnode
}

func (c *graphCtx) controlAST(n *gnode) (controlSyntax, bool) {
	s := controlSyntax{pos: c.pos(tokAt(n))}
	switch n.Rule {
	case "ifStmt":
		s.kind = branchControl
		for _, branch := range n.Children {
			switch branch.Rule {
			case "elseIfBranchStmt":
				branch = findChild(branch, "ifBranchStmt")
				fallthrough
			case "ifBranchStmt":
				p := findChild(findChild(branch, "expressionStmt"), "expression")
				s.arms = append(s.arms, branchSyntax{p, findChild(branch, "codeBlock"), c.pos(tokAt(p))})
			case "elseBranchStmt":
				s.arms = append(s.arms, branchSyntax{nil, findChild(branch, "codeBlock"), c.pos(tokAt(branch))})
			}
		}
		return s, len(s.arms) != 0 && s.arms[0].condition != nil
	case "whileStmt":
		s.kind = whileControl
		s.args = findChildren(findChild(n, "expressionStmt"), "expression")
	case "forStmt":
		f := findChild(findChild(n, "forExpressionStmt"), "forExpression")
		clause := findChild(f, "forClause")
		if clause != nil {
			s.kind = indexControl
		} else {
			s.kind = rangeControl
			clause = findChild(f, "rangeClause")
		}
		s.args = findChildren(clause, "expression")
		s.names = findChildren(clause, "qualifiedIdent")
	}
	s.body = findChild(n, "codeBlock")
	return s, s.body != nil && len(s.args) > 0
}

func (c *graphCtx) controlStmt(n *gnode) *wire.Msg {
	s, ok := c.controlAST(n)
	if !ok {
		c.unres("control-syntax:" + n.Rule)
		return nil
	}
	ir, ok := c.bindControl(s)
	if !ok {
		c.unres("control-binding:" + n.Rule)
		return nil
	}
	return c.lowerControl(ir)
}

func (c *graphCtx) bindControl(s controlSyntax) (controlIR, bool) {
	ir := controlIR{kind: s.kind, pos: s.pos, arms: s.arms, body: s.body}
	read := func(n *gnode, typ string) bool {
		v, ok := c.bindOperand(n)
		if !ok || (typ != "" && v.typ != typ) {
			return false
		}
		ir.values = append(ir.values, v)
		return true
	}
	addVar := func(q *gnode, typ string) {
		ir.vars = append(ir.vars, valueSymbol{kind: localSlot, name: identOf(q), typ: typ, position: c.pos(tokAt(q))})
	}
	switch s.kind {
	case branchControl:
		for _, arm := range s.arms {
			if arm.block == nil {
				return ir, false
			}
			if arm.condition == nil {
				ir.values = append(ir.values, typedOperand{literal: "true", typ: "bool"})
			} else if !read(arm.condition, "bool") {
				return ir, false
			}
		}
	case whileControl:
		if len(s.args) != 1 || !read(s.args[0], "bool") {
			return ir, false
		}
	case indexControl:
		if len(s.names) != 1 || (len(s.args) != 2 && len(s.args) != 3) {
			return ir, false
		}
		for _, arg := range s.args {
			if !read(arg, "int") {
				return ir, false
			}
		}
		if len(s.args) == 2 {
			a, ae := strconv.ParseInt(literalOnly(s.args[0]), 10, 64)
			b, be := strconv.ParseInt(literalOnly(s.args[1]), 10, 64)
			if ae != nil || be != nil {
				return ir, false
			}
			step := int64(1)
			if a > b {
				step = -1
			}
			ir.values = append(ir.values, typedOperand{literal: strconv.FormatInt(step, 10), typ: "int"})
		}
		addVar(s.names[0], "int")
	case rangeControl:
		if len(s.names) != 2 || len(s.args) != 1 {
			return ir, false
		}
		typ := c.resultType(s.args[0])
		_, key, element, ok := collectionTypes(typ)
		if !ok || !read(s.args[0], "") {
			return ir, false
		}
		addVar(s.names[0], key)
		addVar(s.names[1], element)
	default:
		return ir, false
	}
	return ir, true
}

func (c *graphCtx) lowerControl(ir controlIR) *wire.Msg {
	var values []*wire.Msg
	for _, op := range ir.values {
		v := c.lowerOperand(op)
		if v == nil {
			c.unres("control-operand:" + ir.pos)
			return nil
		}
		values = append(values, v)
	}
	if ir.kind == branchControl {
		bodies := make([]*wire.Msg, 0, len(ir.arms))
		for _, arm := range ir.arms {
			bodies = append(bodies, caller(arm.pos, "CodeBlock", opCodeBlock, []*wire.Msg{listVal(nil)}, c.blockStatements(arm.block)))
		}
		return statementCaller(ir.pos, "Invoke ProcessCtlIf", opProcessCtlIf, values, bodies)
	}
	parent, slot := c.scope, c.nextSlot
	c.scope = newValueScope(parent)
	c.loopDepth++
	defer func() {
		c.loopDepth--
		c.scope, c.nextSlot = parent, slot
	}()
	var operands []*wire.Msg
	for _, v := range ir.vars {
		c.declareSlot(v.name, v.typ, v.position)
		operands = append(operands, strVal(v.position))
	}
	operands = append(operands, values...)
	body := c.blockStatements(ir.body)
	switch ir.kind {
	case whileControl:
		return statementCaller(ir.pos, "Invoke ProcessCtlWhile", opProcessCtlWhile, operands, body)
	case indexControl:
		return statementCaller(ir.pos, "Invoke ProcessCtlForIndex", opProcessCtlForIndex, operands, body)
	case rangeControl:
		return statementCaller(ir.pos, "Invoke ProcessCtlForLoopRange", opProcessCtlForRange, operands, body)
	}
	return nil
}

func statementCaller(pos, name string, op uint64, ops, body []*wire.Msg) *wire.Msg {
	m := caller(pos, name, op, ops, body)
	m.V[wire.FuncCallerFieldReturnType] = v64(retSub)
	return m
}

const (
	opProcessCtlForIndex uint64 = 1002
	opProcessCtlBreak    uint64 = 1004
	opProcessCtlContinue uint64 = 1005
	opProcessCtlWhile    uint64 = 1007
	opProcessCtlForRange uint64 = 1020
)
