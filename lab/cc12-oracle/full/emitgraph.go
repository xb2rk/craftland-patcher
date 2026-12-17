package main

// Phase 3 slice 3: graph (.fcg) emitter, canonical-equivalent level.
//
// Shape transcribed from stock dumps (TestPhase3DumpGraph):
//   - Graph{1: registrationID, 2: Rules, 3: Variables, 4: Functions,
//     5: Name, 6: declare}
//   - Variables: fieldDecls of the graph, in source order;
//     VarDef{1: "<display>:<line>:<col>" of the field name,
//     2: name, 3: typeID, 4: VarValue default}
//   - Functions: funcDecls; FuncCaller{1: "<display>:<line>:<col>" of the
//     func name token, 2: name, 3: 1011 (func-def caller type),
//     4: [params VarValue{1:IsList=1, 2: param position strings}],
//     5: subcaller statements, 8: DefParamInfos, 9: returnType|-1}
//   - Rules: eventDecls; Rule{1: eventTypeID, 2: FuncCaller like functions
//     but Type=1011 and no params field unless params exist}
//   - Statements lower to FuncCaller trees:
//     assignment to graph field -> Invoke SetSelfGraphProperty (2013)
//       params: [fieldPosString, valueCaller, IntValue(0)]  (stock shape
//       for literal RHS the value slot is a raw VarValue, for param RHS a
//       GetLocalVarByIndex caller, for field RHS a GetSelfGraphProperty)
//     local var decl -> Invoke DefLocalVar (2004)
//       params: [posString, valueCaller, Int64Value index]
//     return -> Invoke ProcessCtlReturn (1006), no params (value form
//       appears as a preceding expression statement in stock dumps and
//       is emitted by the expression statement path)
//     if -> Invoke ProcessCtlIf (1001): params [condFuncValue],
//       subcallers = [CodeBlock(then)]; else branch appends another
//       CodeBlock subcaller. Extra param {4:1} appears when an else
//       exists in some dumps; canonical comparator treats ProcessCtlIf
//       params beyond the condition as noise to be verified per-case.
//     bare call -> Invoke <name> with FuncCaller Type resolved from
//       the builtin/project API tables; local graph funcs use 1014,
//       builtin APIs use their BuiltinSymbol API ID when known.
//     expressions: binary op -> Invoke <OpName> caller wrapping operand
//       callers (Compare=1060, Arithmetic=1061, Not=1065, Minus via Sub
//       wrapping for the unary-minus literal case handled in literals).
//   - Param/local reads -> Invoke GetLocalVarByIndex (95):
//       params [IntValue(index), StringValue(paramPos)]
//   - Field reads -> Invoke GetSelfGraphProperty (2014):
//       params [fieldPosString] tutor verified from census name;
//       exact param shape confirmed against canon in tests.
//
// Unsupported operations generate diagnostics. The corpus report can
// inspect partial messages. The disk writer rejects incomplete emission.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	wire "craftland/lab/cc12-oracle/full/wire"
)

type graphCtx struct {
	alloc        *allocResult
	bs           *builtinSymbol
	idx          *ProjectIndex
	unresolved   map[string]bool
	file         string // slash rel path
	display      string // "./Assets/..."
	owner        string // enclosing graph name
	scope        *valueScope
	nextSlot     int
	loopDepth    int
	asyncContext bool
}

func (c *graphCtx) unres(what string) {
	if c.unresolved == nil {
		c.unresolved = map[string]bool{}
	}
	c.unresolved[c.file+":"+what] = true
}

func (c *graphCtx) pos(t *gnode) string {
	if t == nil {
		return c.display + ":1:1"
	}
	return fmt.Sprintf("%s:%d:%d", c.display, t.Line, t.Col)
}

func tokAt(n *gnode) *gnode {
	if n == nil {
		return nil
	}
	if n.Rule == "" {
		return n
	}
	for _, ch := range n.Children {
		if t := tokAt(ch); t != nil {
			return t
		}
	}
	return nil
}

func msg(fields map[int][]any) *wire.Msg { return &wire.Msg{V: fields} }
func v64(v uint64) []any                 { return []any{v} }
func s1(s string) []any                  { return []any{s} }
func sub(m *wire.Msg) []any {
	if m == nil {
		return nil
	}
	return []any{m}
}

func strVal(s string) *wire.Msg { return msg(map[int][]any{wire.VarValueFieldStringValue: s1(s)}) }
func intVal(n int64) *wire.Msg  { return msg(map[int][]any{wire.VarValueFieldIntValue: v64(uint64(n))}) }
func boolVal(b bool) *wire.Msg {
	v := uint64(0)
	if b {
		v = 1
	}
	return msg(map[int][]any{4: v64(v)})
}
func funcVal(caller *wire.Msg) *wire.Msg {
	return msg(map[int][]any{wire.VarValueFieldFuncValue: sub(caller)})
}
func listVal(items []*wire.Msg) *wire.Msg {
	m := msg(map[int][]any{1: v64(1)})
	if len(items) > 0 {
		m.V[wire.VarValueFieldListValue] = msgsToAny(items)
	}
	return m
}

// caller builds a FuncCaller Msg. params are VarValue messages; subs are
// nested FuncCallers (field 5).
func caller(idPos string, name string, typ uint64, params []*wire.Msg, subs []*wire.Msg) *wire.Msg {
	m := &wire.Msg{V: map[int][]any{
		wire.FuncCallerFieldID:   s1(idPos),
		wire.FuncCallerFieldName: s1(name),
		wire.FuncCallerFieldType: v64(typ),
	}}
	if len(params) > 0 {
		m.V[wire.FuncCallerFieldParams] = msgsToAny(params)
	}
	if len(subs) > 0 {
		m.V[wire.FuncCallerFieldSubCallerData] = msgsToAny(subs)
	}
	return m
}

const (
	opGetLocalVarByIndex   = 95
	opProcessCtlIf         = 1001
	opProcessCtlReturn     = 1006
	opCodeBlock            = 1011
	opInvokeLocalFunc      = 1014
	opDefLocalVar          = 2004
	opSetSelfGraphProperty = 2013
	opGetSelfGraphProperty = 2014
	opCompare              = 1060
	opArithmetic           = 1061
	opNot                  = 1065
	opBitwiseCommon        = 117
	retVoid                = uint64(18446744073709551615) // -1
	retSub                 = uint64(18446744073709551614) // -2 marker in dumps
)

// fieldByName returns the graph field Member with that name (for position).
func (c *graphCtx) fieldPos(name string) (string, *Member) {
	fi := c.idx.Files[c.file]
	if fi == nil {
		return "", nil
	}
	for di := range fi.Decls {
		d := &fi.Decls[di]
		if d.Kind != "graph" {
			continue
		}
		for mi := range d.Members {
			m := &d.Members[mi]
			if m.Kind == "field" && m.Name == name {
				return fmt.Sprintf("%s:%d:%d", c.display, m.Line, m.Col), m
			}
		}
	}
	return "", nil
}

// typeID mirrors emit.go resolveTypeText but as a method on graphCtx.
func (c *graphCtx) typeID(text string) uint64 {
	e := &emitCtx{alloc: c.alloc, idx: c.idx, bs: c.bs, unresolved: c.unresolved, file: c.file}
	id := e.typeIDOf(text)
	c.unresolved = e.unresolved
	return id
}

// Graph variables, function signatures and local slots erase the collection
// shape on the wire while the source binder retains the key/element types.
func (c *graphCtx) storageTypeID(typ string) uint64 {
	if id := c.alloc.elementStorage[typ]; id != 0 {
		return id
	}
	if family, _, _, ok := collectionTypes(typ); ok {
		resolver := emitCtx{alloc: c.alloc, idx: c.idx, bs: c.bs, unresolved: c.unresolved, file: c.file}
		return resolver.baseTypeIDOf(collectionAPIs[family].erased)
	}
	return c.typeID(typ)
}

// emitGraphFile builds the Graph Msg for one .fcg file.
// Returns nil when the file declares no graph.
func emitGraphFile(fi *FileIndex, root *gnode, alloc *allocResult, bs *builtinSymbol, idx *ProjectIndex, unresolved map[string]bool) *wire.Msg {
	var gd *Decl
	for i := range fi.Decls {
		if fi.Decls[i].Kind == "graph" {
			gd = &fi.Decls[i]
			break
		}
	}
	if gd == nil {
		return nil
	}
	c := &graphCtx{alloc: alloc, bs: bs, idx: idx, unresolved: unresolved, file: fi.Path, display: displayPath(fi.Path), owner: gd.Name}
	gid, err := candidateGraphID(fi.Path, alloc.editor)
	if err != nil {
		c.unres(err.Error())
		return nil
	}
	g := &wire.Msg{V: map[int][]any{
		wire.GraphFieldID:   s1(gid),
		wire.GraphFieldName: s1(gd.Name),
		6:                   v64(graphDeclareValue(fi, gd)),
	}}
	decl := findChild(findChild(root, "graphFile"), "graphDecl")
	vars := c.emitGraphFields(decl)
	if len(vars) > 0 {
		g.V[wire.GraphFieldVariables] = msgsToAny(vars)
	}
	// Functions and rules: walk the tree to find funcDecl/eventDecl nodes
	// in source order (index Members loses body subtrees, so re-walk root).
	var funcs, rules []*wire.Msg
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n == nil {
			return
		}
		switch n.Rule {
		case "funcDecl":
			if fc := c.emitFunc(n, false); fc != nil {
				funcs = append(funcs, fc)
			}
			return
		case "eventDecl":
			if r := c.emitEventRule(n); r != nil {
				rules = append(rules, r)
			}
			return
		case "codeBlock":
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	// find graphDecl subtree first
	walk(decl)
	if len(funcs) > 0 {
		g.V[wire.GraphFieldFunctions] = msgsToAny(funcs)
	}
	if len(rules) > 0 {
		g.V[wire.GraphFieldRules] = msgsToAny(rules)
	}
	return g
}

func (c *graphCtx) emitGraphFields(decl *gnode) []*wire.Msg {
	elements := findChild(findChild(decl, "graphBlock"), "graphElementList")
	var vars []*wire.Msg
	for _, prop := range findChildren(elements, "propertyDecl") {
		field := findChild(prop, "fieldDecl")
		m := memberFromField(field)
		init := findChild(field, "operand")
		if init == nil {
			init = findChild(field, "identLiteralValue")
		}
		var value *wire.Msg
		typ := m.TypeText
		if init != nil {
			op, ok := c.bindExpectedOperand(init, typ)
			if ok && typ == "" {
				typ = op.typ
			}
			if ok && operandAssignable(typ, op) && (op.enum != nil || op.list != nil || op.entries != nil || op.isNil) {
				value = c.lowerOperand(op)
			} else {
				value = literalVarValue(m.InitText, typ, c)
			}
		}
		pos := fmt.Sprintf("%s:%d:%d", c.display, m.Line, m.Col)
		vd := msg(map[int][]any{
			wire.VarDefFieldID: s1(pos), wire.VarDefFieldName: s1(m.Name),
		})
		if id := c.storageTypeID(typ); id != 0 {
			vd.V[wire.VarDefFieldTypeID] = v64(id)
		}
		if value != nil {
			vd.V[wire.VarDefFieldValue] = sub(value)
		}
		vars = append(vars, vd)
	}
	return vars
}

func graphRegistrationID(file string) string {
	// Stock GraphID is base64 of "./Assets/..." style path with the
	// namespace prefix. Canonical comparison keys graphs by path, so a
	// stable synthetic ID derived from the display path is sufficient
	// for this slice; manifest generation will adopt the stock formula.
	return "own://" + displayPath(file)
}

func candidateGraphID(file string, editor *editorSnapshot) (string, error) {
	if editor != nil {
		return editor.blobID(file)
	}
	return graphRegistrationID(file), nil
}

func graphDeclareValue(fi *FileIndex, gd *Decl) uint64 {
	// Bitfield verified against stock census (values {12,13,20,21}):
	// base 12 (client, non-static); +1 static; +8 server platform.
	v := uint64(12)
	if gd.IsStatic {
		v += 1
	}
	if gd.Platform == "server" {
		v += 8
	}
	return v
}

// emitFunc builds one FuncCaller for a funcDecl node.
func (c *graphCtx) emitFunc(fd *gnode, isRule bool) *wire.Msg {
	h := findChild(fd, "funcHeaderDecl")
	if h == nil {
		return nil
	}
	name := identOf(findChild(h, "qualifiedIdent"))
	nameTok := tokAt(findChild(h, "qualifiedIdent"))
	sig := findChild(h, "signature")
	params := paramsOf(sig)
	ret := ""
	if sig != nil {
		if r := findChild(sig, "result"); r != nil {
			if dt := findChild(r, "domainType"); dt != nil {
				ret = tokTextJoined(dt)
			}
		}
	}
	c.scope = newValueScope(nil)
	c.nextSlot = 0
	c.asyncContext = firstTok(h) != nil && firstTok(h).Tok == "async"
	fc := caller(c.pos(nameTok), name, opCodeBlock, nil, nil)
	c.lowerParams(fc, params)
	// return type: void functions carry -1 in dumps when they have no
	// result and are top-level funcs; subs carry -2. Top-level: -1 or result id.
	if ret == "" {
		fc.V[wire.FuncCallerFieldReturnType] = v64(retVoid)
	} else {
		if id := c.storageTypeID(ret); id != 0 {
			fc.V[wire.FuncCallerFieldReturnType] = v64(id)
		}
	}
	if cb := findChild(fd, "codeBlock"); cb != nil {
		fc.V[wire.FuncCallerFieldSubCallerData] = msgsToAny(c.blockStatements(cb))
	}
	return fc
}

func (c *graphCtx) emitEventRule(ed *gnode) *wire.Msg {
	hdr := findChild(ed, "eventListenHeaderDecl")
	if hdr == nil {
		hdr = findChild(ed, "eventHeaderDecl")
	}
	if hdr == nil {
		return nil
	}
	qs := findChildren(hdr, "qualifiedIdent")
	if len(qs) == 0 {
		return nil
	}
	name := identOf(qs[len(qs)-1])
	nameTok := tokAt(qs[len(qs)-1])
	owner := ""
	if len(qs) > 1 {
		owner = identOf(qs[0])
	}
	params := memberFromEvent(ed).Params
	evType, known := c.listenerID(owner, name, params)
	if !known {
		c.unres("event-type:" + name)
		return nil
	}
	c.scope = newValueScope(nil)
	c.nextSlot = 0
	c.asyncContext = false
	fc := caller(c.pos(nameTok), name, opCodeBlock, nil, nil)
	c.lowerParams(fc, params)
	if cb := findChild(ed, "codeBlock"); cb != nil {
		fc.V[wire.FuncCallerFieldSubCallerData] = msgsToAny(c.blockStatements(cb))
	}
	return &wire.Msg{V: map[int][]any{
		1: v64(evType),
		2: sub(fc),
	}}
}

func (c *graphCtx) lowerParams(fc *wire.Msg, params []Param) {
	var keys, defs []*wire.Msg
	for _, p := range params {
		pos := fmt.Sprintf("%s:%d:%d", c.display, p.Line, p.Col)
		c.declareSlot(p.Name, p.Type, pos)
		keys = append(keys, strVal(pos))
		tid := c.storageTypeID(p.Type)
		def := msg(map[int][]any{})
		if tid != 0 {
			def.V[wire.FuncDefParamFieldType] = v64(tid)
			def.V[wire.FuncDefParamFieldOutType] = v64(tid)
		}
		if p.IsOut {
			def.V[wire.FuncDefParamFieldIsUpvalue] = v64(1)
			def.V[wire.FuncDefParamFieldType] = v64(scalarString)
			fc.V[wire.FuncCallerFieldUseUpvalue] = v64(1)
		}
		defs = append(defs, def)
	}
	fc.V[wire.FuncCallerFieldParams] = sub(listVal(keys))
	if len(defs) != 0 {
		fc.V[wire.FuncCallerFieldDefParamInfos] = msgsToAny(defs)
	}
}

func sameParams(a, b []Param) bool {
	if len(a) != len(b) {
		return false
	}
	for i, p := range a {
		if p.Type != b[i].Type || p.IsOut != b[i].IsOut {
			return false
		}
	}
	return true
}

// blockStatements lowers a codeBlock's statementList to subcallers.
func (c *graphCtx) blockStatements(cb *gnode) []*wire.Msg {
	sl := findChild(cb, "statementList")
	if sl == nil {
		return nil
	}
	parent, slot := c.scope, c.nextSlot
	c.scope = newValueScope(parent)
	defer func() { c.scope, c.nextSlot = parent, slot }()
	var out []*wire.Msg
	for _, st := range findChildren(sl, "statement") {
		out = append(out, c.statement(st)...)
	}
	return out
}

func (c *graphCtx) statement(st *gnode) []*wire.Msg {
	for _, ch := range st.Children {
		switch ch.Rule {
		case "localVarDecl":
			return c.defLocal(ch)
		case "varModify":
			return c.assignField(ch)
		case "varSelfModify":
			return c.selfModify(ch)
		case "returnStmt":
			return c.retStmt(ch)
		case "ifStmt", "forStmt", "whileStmt":
			if fc := c.controlStmt(ch); fc != nil {
				return []*wire.Msg{fc}
			}
			return nil
		case "breakStmt", "continueStmt":
			if c.loopDepth == 0 {
				c.unres("jump-outside-loop:" + ch.Rule)
				return nil
			}
			if ch.Rule == "breakStmt" {
				return []*wire.Msg{statementCaller(c.pos(tokAt(ch)), "Invoke ProcessCtlBreak", opProcessCtlBreak, nil, nil)}
			}
			return []*wire.Msg{statementCaller(c.pos(tokAt(ch)), "Invoke ProcessCtlContinue", opProcessCtlContinue, nil, nil)}
		case "funcCallStatement":
			if fc := c.callStatement(ch); fc != nil {
				return []*wire.Msg{fc}
			}
		case "funcPointModify":
			c.unres("funcPointModify")
		}
	}
	return nil
}

func (c *graphCtx) defLocal(lv *gnode) []*wire.Msg {
	name := identOf(findChild(lv, "qualifiedIdent"))
	nameTok := tokAt(findChild(lv, "qualifiedIdent"))
	pos := c.pos(nameTok)
	typ := tokTextJoined(findChild(lv, "domainType"))
	params := []*wire.Msg{strVal(pos)}
	if ex := findChild(lv, "expression"); ex != nil {
		var v *wire.Msg
		if op, ok := c.bindExpectedOperand(ex, typ); ok {
			if typ == "" {
				typ = op.typ
			}
			v = c.lowerOperand(op)
		} else {
			v, _ = c.operandVal(ex)
		}
		if v != nil {
			params = append(params, v)
		}
	} else if af := findChild(lv, "anonFuncDecl"); af != nil {
		_ = af
		c.unres("def-local-anonfunc")
	} else if _, _, _, collection := collectionTypes(typ); collection {
		params = append(params, msg(map[int][]any{}))
	}
	if typ == "" {
		c.unres("local-type:" + name)
		return nil
	}
	c.declareSlot(name, typ, pos)
	tid := c.storageTypeID(typ)
	params = append(params, &wire.Msg{V: map[int][]any{
		wire.VarValueFieldIsInt64:    v64(1),
		wire.VarValueFieldInt64Value: v64(tid),
	}})
	fc := caller(pos, "Invoke DefLocalVar", opDefLocalVar, params, nil)
	fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
	return []*wire.Msg{fc}
}

func (c *graphCtx) assignField(vm *gnode) []*wire.Msg {
	kids := vm.Children
	if len(kids) < 3 {
		c.unres("assignment-syntax")
		return nil
	}
	return c.lowerAssignment(kids[0], kids[len(kids)-1], kids[1].Tok, false)
}

func (c *graphCtx) lowerAssignment(lhs, rhs *gnode, assignment string, unitStep bool) []*wire.Msg {
	pos := c.pos(tokAt(lhs))
	var typ string
	var lower func(typedOperand) *wire.Msg
	if index, ok := c.bindCollectionRead(lhs); ok {
		typ = index.typ
		lower = func(v typedOperand) *wire.Msg { return c.lowerCollectionWrite(index, pos, v, assignment) }
	} else if field, ok := c.bindGraphField(lhs); ok {
		typ = field.typ
		lower = func(v typedOperand) *wire.Msg { return c.lowerGraphFieldWrite(field, v, assignment) }
	} else if property, ok := c.bindProperty(lhs); ok {
		typ = property.typ
		lower = func(v typedOperand) *wire.Msg { return c.lowerPropertyWrite(property, v, assignment, pos) }
	} else if target, ok := c.value(bareValueName(lhs)); ok {
		typ = target.typ
		lower = func(v typedOperand) *wire.Msg { return c.lowerValueWrite(target, pos, v, assignment) }
	}
	value := typedOperand{typ: "int", literal: "1"}
	if !unitStep {
		var ok bool
		value, ok = c.bindExpectedOperand(rhs, typ)
		if !ok {
			c.unres("assignment-value:" + tokTextJoined(lhs))
			return nil
		}
	}
	if lower == nil {
		c.unres("assignment-target:" + tokTextJoined(lhs))
		return nil
	}
	out := lower(value)
	if out == nil {
		return nil
	}
	return []*wire.Msg{out}
}

// literalOnly returns the literal text when rhs is exactly a
// primaryExpr/basicLit (possibly parenthesised), else "".
func literalOnly(rhs *gnode) string {
	if rhs == nil {
		return ""
	}
	if rhs.Rule == "expression" {
		kids := rhs.Children
		if len(kids) == 1 {
			return literalOnly(kids[0])
		}
		if len(kids) >= 3 && kids[0].Tok == "(" && kids[len(kids)-1].Tok == ")" {
			for _, k := range kids {
				if k.Rule == "expression" {
					return literalOnly(k)
				}
			}
		}
		return ""
	}
	if rhs.Rule == "primaryExpr" {
		return literalOnly(findChild(rhs, "operand"))
	}
	if rhs.Rule == "operand" {
		if bl := findChild(rhs, "basicLit"); bl != nil {
			return tokTextJoined(bl)
		}
	}
	return ""
}

func (c *graphCtx) selfModify(n *gnode) []*wire.Msg {
	if len(n.Children) != 2 {
		c.unres("unit-assignment-syntax")
		return nil
	}
	switch n.Children[1].Tok {
	case "++":
		return c.lowerAssignment(n.Children[0], nil, "+=", true)
	case "--":
		return c.lowerAssignment(n.Children[0], nil, "-=", true)
	}
	c.unres("unit-assignment-syntax")
	return nil
}

func (c *graphCtx) retStmt(n *gnode) []*wire.Msg {
	value := msg(map[int][]any{})
	if expr := findChild(n, "expression"); expr != nil {
		v, _ := c.operandVal(expr)
		if v == nil {
			c.unres("return-value")
			return nil
		}
		value = v
	}
	return []*wire.Msg{caller(c.pos(tokAt(n)), "Invoke ProcessCtlReturn", opProcessCtlReturn, []*wire.Msg{value}, nil)}
}

func (c *graphCtx) callStatement(cs *gnode) *wire.Msg {
	// funcCallStatement: [(START|WAIT)] expression '(' args? ')'
	return c.exprAsCall(cs)
}

// ---- expressions ----

func nameOfExpr(e *gnode) string {
	if e == nil {
		return ""
	}
	if e.Rule == "expression" {
		for _, ch := range e.Children {
			if ch.Rule == "primaryExpr" {
				return nameOfExpr(ch)
			}
			if ch.Rule == "" && (ch.Tok == "!" || ch.Tok == "~" || ch.Tok == "+" || ch.Tok == "-") {
				continue
			}
		}
		// first child fallback
		if len(e.Children) > 0 {
			return nameOfExpr(e.Children[0])
		}
		return ""
	}
	if e.Rule == "primaryExpr" {
		return nameOfExpr(findChild(e, "operand"))
	}
	if e.Rule == "operand" {
		if q := findChild(e, "qualifiedIdent"); q != nil {
			return identOf(q)
		}
		if w := findChild(e, "tupleV"); w != nil {
			_ = w
		}
		return ""
	}
	if e.Rule == "qualifiedIdent" {
		return identOf(e)
	}
	return ""
}

// expr lowers an expression node to a FuncCaller (or nil for literals
// handled by callers). Literal nodes return a marker caller with Type 0
// so statement code can embed them via FuncValue uniformly; the literal
// cases that stock represents as raw VarValue are special-cased at the
// call sites (field assignment RHS, DefLocalVar value).
func (c *graphCtx) expr(e *gnode) *wire.Msg {
	if e == nil {
		return nil
	}
	if e.Rule != "expression" {
		return c.exprPrimary(e)
	}
	if p, ok := c.bindProperty(e); ok {
		return c.lowerPropertyRead(p)
	}
	kids := e.Children
	if len(kids) == 1 {
		return c.expr(kids[0])
	}
	// parenthesised
	if len(kids) >= 3 && kids[0].Tok == "(" && kids[len(kids)-1].Tok == ")" {
		for _, k := range kids {
			if k.Rule == "expression" {
				return c.expr(k)
			}
		}
	}
	if op, ok := c.bindOperator(e); ok && op.operator != nil {
		return c.lowerOperator(*op.operator)
	}

	for i := 1; i < len(kids); i++ {
		k := kids[i]
		switch k.Tok {
		case ".":
			return c.memberExpr(kids, i)
		case "(":
			return c.callExpr(kids, i)
		}
	}

	c.unres("expr-shape:" + tokTextJoined(e))
	return nil
}

// operand: raw literal VarValues stay raw (stock dumps), everything else
// wraps the lowered caller in FuncValue. The second return reports the
// literal case so callers that need a caller Msg can skip wrapping.
func (c *graphCtx) operandVal(e *gnode) (*wire.Msg, bool) {
	if e == nil {
		return nil, false
	}
	if value, ok := c.bindOperand(e); ok {
		return c.lowerOperand(value), value.literal != ""
	}
	if lv := literalOnly(e); lv != "" {
		return literalVarValue(lv, "", c), true
	}
	if v := c.expr(e); v != nil {
		return funcVal(v), false
	}
	return nil, false
}

func (c *graphCtx) exprPrimary(e *gnode) *wire.Msg {
	if e == nil {
		return nil
	}
	switch e.Rule {
	case "primaryExpr":
		return c.exprPrimary(findChild(e, "operand"))
	case "operand":
		if bl := findChild(e, "basicLit"); bl != nil {
			return c.literalCaller(bl)
		}
		if q := findChild(e, "qualifiedIdent"); q != nil {
			return c.nameRead(q)
		}
		if th := findChild(e, "typeofExpr"); th != nil {
			c.unres("typeof")
			return nil
		}
		for _, ch := range e.Children {
			if ch.Tok == "thisEntity" || ch.Tok == "globalEntity" {
				name := "Invoke ThisEntity"
				typ := uint64(10000)
				if ch.Tok == "globalEntity" {
					name = "Invoke GetGlobalEntity"
					typ = 10002
				}
				return caller(c.pos(ch), name, typ, nil, nil)
			}
		}
		c.unres("operand:" + tokTextJoined(e))
		return nil
	case "qualifiedIdent":
		return c.nameRead(e)
	case "expression":
		return c.expr(e)
	default:
		c.unres("primary:" + e.Rule)
		return nil
	}
}

// nameRead lowers a bare qualifiedIdent read: local -> GetLocalVarByIndex,
// graph field -> GetSelfGraphProperty, param -> index form.
func (c *graphCtx) nameRead(q *gnode) *wire.Msg {
	name := identOf(q)
	value, ok := c.value(name)
	if !ok {
		c.unres("name-read:" + name)
		return nil
	}
	return lowerRead(c.pos(tokAt(q)), value)
}

func lowerRead(pos string, value valueSymbol) *wire.Msg {
	if value.kind == localSlot {
		params := []*wire.Msg{intVal(int64(value.slot)), strVal(value.position)}
		return caller(pos, "Invoke GetLocalVarByIndex", opGetLocalVarByIndex, params, nil)
	}
	return caller(pos, "Invoke GetSelfGraphProperty", opGetSelfGraphProperty, []*wire.Msg{strVal(value.position)}, nil)
}

func (c *graphCtx) literalCaller(bl *gnode) *wire.Msg {
	// Literals as standalone expression statements are rare; stock
	// represents them as raw VarValue in operand slots. Return a
	// zero-type marker caller so callers embedding via FuncValue
	// still produce a comparable tree slot.
	pos := c.pos(tokAt(bl))
	return caller(pos, "Invoke Literal", 0, nil, nil)
}

func (c *graphCtx) memberExpr(kids []*gnode, dotIdx int) *wire.Msg {
	if dotIdx+2 < len(kids) && kids[dotIdx+2].Tok == "(" && kids[dotIdx+1].Rule == "qualifiedIdent" {
		if qualifier, receiver, ok := c.projectSelector(kids[0]); ok {
			return c.emitCall(callSyntax{name: identOf(kids[dotIdx+1]), qualifier: qualifier, position: c.pos(tokAt(kids[dotIdx+1])), builtinPosition: c.pos(tokAt(kids[0])), receiver: receiver}, kids[dotIdx+2:])
		}
	}
	c.unres("unbound-member:" + tokTextJoined(kids[0]))
	return nil
}

func (c *graphCtx) callExpr(kids []*gnode, parenIdx int) *wire.Msg {
	lhs := kids[0]
	if s, ok := c.callTarget(lhs); ok {
		return c.emitCall(s, kids[parenIdx:])
	}
	c.unres("unbound-call:" + tokTextJoined(lhs))
	return nil
}

func (c *graphCtx) callTarget(lhs *gnode) (callSyntax, bool) {
	if name := bareValueName(lhs); name != "" {
		return callSyntax{name: name, position: c.pos(tokAt(lhs))}, true
	}
	if lhs != nil && lhs.Rule == "expression" && len(lhs.Children) == 3 && lhs.Children[1].Tok == "." && lhs.Children[2].Rule == "qualifiedIdent" {
		if qualifier, receiver, ok := c.projectSelector(lhs.Children[0]); ok {
			return callSyntax{name: identOf(lhs.Children[2]), qualifier: qualifier, position: c.pos(tokAt(lhs.Children[2])), builtinPosition: c.pos(tokAt(lhs.Children[0])), receiver: receiver}, true
		}
	}
	toks := allChan0(lhs)
	if len(toks) == 3 && toks[1].Tok == "." {
		return callSyntax{name: toks[2].Tok, qualifier: toks[0].Tok, position: c.pos(toks[2]), builtinPosition: c.pos(toks[0])}, true
	}
	return callSyntax{}, false
}

func bareValueName(n *gnode) string {
	if q := tailIdent(n); q != nil && len(allChan0(n)) == 1 {
		return identOf(q)
	}
	return ""
}

func tailIdent(e *gnode) *gnode {
	if e == nil {
		return nil
	}
	if e.Rule == "qualifiedIdent" {
		return e
	}
	for i := len(e.Children) - 1; i >= 0; i-- {
		if t := tailIdent(e.Children[i]); t != nil {
			return t
		}
	}
	return nil
}

// emitCall builds an Invoke caller for `callee(args...)`.
// calleeExpr is the already-lowered receiver/name expression (may be nil
// for bare local calls like InitTextNode()).
func (c *graphCtx) emitCall(s callSyntax, rest []*gnode) *wire.Msg {
	collectCallArgs(&s, rest)
	ir, ok := c.bindCall(s)
	if !ok {
		c.unres("unbound-call:" + s.qualifier + "." + s.name)
		return nil
	}
	return c.lowerCall(ir)
}

func collectCallArgs(s *callSyntax, rest []*gnode) {
	for _, n := range rest {
		switch n.Rule {
		case "expression", "outVarArgExpr":
			s.args = append(s.args, n)
		}
	}
}

func (c *graphCtx) lowerOperand(op typedOperand) *wire.Msg {
	if op.componentView != 0 {
		if f := c.alloc.graphFacts(c.file); f != nil {
			f.components[op.componentView] = true
		}
	}
	switch {
	case op.outName != "":
		return strVal(op.position)
	case op.symbol.kind != 0:
		return funcVal(lowerRead(op.position, op.symbol))
	case op.property != nil:
		if lowered := c.lowerPropertyRead(*op.property); lowered != nil {
			return funcVal(lowered)
		}
	case op.graphField != nil:
		if lowered := c.lowerGraphField(*op.graphField); lowered != nil {
			return funcVal(lowered)
		}
	case op.collectionRead != nil:
		if lowered := c.lowerCollectionRead(*op.collectionRead); lowered != nil {
			return funcVal(lowered)
		}
	case op.isNil:
		return msg(map[int][]any{})
	case op.call != nil:
		if lowered := c.lowerCall(*op.call); lowered != nil {
			return funcVal(lowered)
		}
	case op.list != nil:
		items := make([]*wire.Msg, 0, len(op.list))
		for _, item := range op.list {
			v := c.lowerOperand(item)
			if v == nil {
				return nil
			}
			items = append(items, v)
		}
		return listVal(items)
	case op.entries != nil:
		return c.lowerMap(op.entries)
	case op.event != 0:
		return int64Val(op.event)
	case op.enum != nil:
		if op.enum.isString {
			return strVal(op.enum.str)
		}
		return intVal(op.enum.integer)
	case op.entity != "":
		return funcVal(c.runtimeEntity(op.entity, op.position))
	case op.operator != nil:
		if lowered := c.lowerOperator(*op.operator); lowered != nil {
			return funcVal(lowered)
		}
	default:
		return literalVarValue(op.literal, op.typ, c)
	}
	return nil
}

func (c *graphCtx) lowerCall(ir callIR) *wire.Msg {
	var args []*wire.Msg
	for _, op := range ir.operands {
		v := c.lowerOperand(op)
		if v == nil {
			c.unres("call-operand:" + ir.target.name)
			return nil
		}
		args = append(args, v)
	}
	f := ir.target
	var receiver *wire.Msg
	if f.graphID != "" {
		receiver = c.graphReceiver(ir.receiver, ir.position)
		if receiver == nil {
			return nil
		}
	}
	for _, op := range ir.operands {
		if op.outName != "" {
			c.declareSlot(op.outName, op.typ, op.position)
		}
	}
	if f.builtin {
		if ir.mode == callExpression {
			call := caller(ir.position, "Invoke "+f.name, f.apiID, args, nil)
			if id := c.storageTypeID(f.result); id != 0 {
				call.V[wire.FuncCallerFieldReturnType] = v64(id)
			}
			return call
		}
		return statementCaller(ir.position, "Invoke "+f.name, f.apiID, args, nil)
	}
	if f.graphID != "" {
		op := opInvokeGraphFunc
		if ir.mode == callStart {
			op = opStartGraphFunc
		}
		address := []*wire.Msg{receiver, strVal(f.graphID), strVal(f.position), listVal(args)}
		if ir.mode == callExpression {
			call := caller(ir.position, "Invoke "+f.name, op, address, nil)
			if id := c.storageTypeID(f.result); id != 0 {
				call.V[wire.FuncCallerFieldReturnType] = v64(id)
			}
			return call
		}
		return statementCaller(ir.position, "Invoke "+f.name, op, address, nil)
	}
	op := uint64(opInvokeLocalFunc)
	if ir.mode == callStart {
		op = opInvokeLocalFuncAsync
	}
	params := []*wire.Msg{strVal(f.position), listVal(args)}
	if ir.mode == callExpression {
		call := caller(ir.position, "Invoke "+f.name, op, params, nil)
		if id := c.storageTypeID(f.result); id != 0 {
			call.V[wire.FuncCallerFieldReturnType] = v64(id)
		}
		return call
	}
	return statementCaller(ir.position, "Invoke "+f.name, op, params, nil)
}

const opInvokeLocalFuncAsync uint64 = 1015

func (c *graphCtx) exprAsCall(cs *gnode) *wire.Msg {
	mode := callStatement
	var prefix *gnode
	for i, ch := range cs.Children {
		switch ch.Tok {
		case "start":
			// Local starts use the callee position.
			mode = callStart
		case "wait":
			mode, prefix = callWait, ch
		}
		if ch.Rule == "expression" && i+1 < len(cs.Children) && cs.Children[i+1].Tok == "(" {
			s, ok := c.callTarget(ch)
			if !ok {
				break
			}
			s.mode = mode
			collectCallArgs(&s, cs.Children[i+1:])
			if ir, ok := c.bindCall(s); ok {
				if ir.target.builtin && prefix != nil {
					ir.position = c.pos(prefix)
				}
				return c.lowerCall(ir)
			}
			c.unres("unbound-call-statement:" + s.qualifier + "." + s.name)
			return nil
		}
	}
	c.unres("call-statement")
	return nil
}

// literalVarValue converts literal text to a VarValue for field defaults
// (shared with emit.go defaults where shapes overlap).
func literalVarValue(text, typeText string, c *graphCtx) *wire.Msg {
	t := strings.TrimSpace(text)
	if t == "" {
		return nil
	}
	switch {
	case typeText == "Vector3" || strings.HasPrefix(t, "Vector3{"):
		if vals, ok := parseFloatList(t); ok && len(vals) == 3 {
			return vector3Value(vals[0], vals[1], vals[2])
		}
		c.unres("literal:" + t)
		return nil
	case typeText == "Vector2" || strings.HasPrefix(t, "Vector2{"):
		if vals, ok := parseFloatList(t); ok && len(vals) == 2 {
			return vector2Value(vals[0], vals[1])
		}
		c.unres("literal:" + t)
		return nil
	case typeText == "bool" || t == "true" || t == "false":
		return boolVal(t == "true")
	case typeText == "float":
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			bits := float32bits(float32(f))
			b := []byte{byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24)}
			return &wire.Msg{V: map[int][]any{6: {b}}}
		}
	case typeText == "string" || strings.HasPrefix(t, "\""):
		return strValue(strings.Trim(t, "\"`"))
	default:
		if n, err := strconv.ParseInt(t, 0, 64); err == nil {
			return intValue(n)
		}
		if f, err := strconv.ParseFloat(t, 64); err == nil {
			bits := float32bits(float32(f))
			b := []byte{byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24)}
			return &wire.Msg{V: map[int][]any{6: {b}}}
		}
	}
	c.unres("literal:" + t)
	return nil
}

func float32bits(f float32) uint32 { return math.Float32bits(f) }

// parseFloatList extracts comma-separated floats inside {...}.
func parseFloatList(t string) ([]float64, bool) {
	i := strings.Index(t, "{")
	j := strings.LastIndex(t, "}")
	if i < 0 || j <= i {
		return nil, false
	}
	parts := strings.Split(t[i+1:j], ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, f)
	}
	return out, true
}

// vector payloads are opaque nested messages (VarValue fields 8/11)
// whose wire form is: for each nonzero float32 component, tag
// (field<<3|5) + 4-byte little-endian float. Zero components are
// omitted entirely — verified against stock dumps of {0,0,0} (empty),
// {1,1} Vector2, and nonzero Vector3 defaults.
func vectorPayload(vals []float64) []byte {
	var b []byte
	for i, f := range vals {
		if f == 0 {
			continue
		}
		bits := math.Float32bits(float32(f))
		b = append(b, byte((i+1)<<3|5), byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
	}
	return b
}

func vector3Value(x, y, z float64) *wire.Msg {
	return &wire.Msg{V: map[int][]any{8: {vectorPayload([]float64{x, y, z})}}}
}
func vector2Value(x, y float64) *wire.Msg {
	return &wire.Msg{V: map[int][]any{11: {vectorPayload([]float64{x, y})}}}
}

// emitGraphAssemblies is the driver used by the emit-graph command.
func runEmitGraph(projectRoot, builtinPath, outDir string, seed uint64) {
	idx, err := indexProject(projectRoot)
	if err != nil {
		panic(err)
	}
	bs, err := loadBuiltinSymbol(builtinPath)
	if err != nil {
		panic(err)
	}
	if err := loadCallables(filepath.Dir(builtinPath), bs); err != nil {
		panic(err)
	}
	alloc := allocate(idx, seed)
	unresolved := map[string]bool{}
	graphs := map[string][]byte{}
	names := map[string]bool{}
	for _, file := range idx.Order {
		if !strings.HasSuffix(file, ".fcg") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(projectRoot, filepath.FromSlash(file)))
		if err != nil {
			panic(err)
		}
		root, _, errors := parsePositioned(string(data))
		if errors != 0 {
			unresolved[file+":parse errors"] = true
			continue
		}
		gf := idx.Files[file]
		g := emitGraphFile(gf, root, alloc, bs, idx, unresolved)
		if g == nil {
			unresolved[file+":missing graph"] = true
			continue
		}
		name := strings.ReplaceAll(filepath.Base(file), ".fcg", "") + ".graph"
		key := strings.ToLower(name)
		if names[key] {
			unresolved[file+":output name collision:"+name] = true
			continue
		}
		data, err = encodeCandidate(g, "Graph")
		if err != nil {
			unresolved[file+":"+err.Error()] = true
			continue
		}
		names[key] = true
		graphs[name] = wire.WrapBlob(data)
	}
	var unres []string
	for u := range unresolved {
		unres = append(unres, u)
	}
	sort.Strings(unres)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if len(unres) != 0 {
		_ = enc.Encode(map[string]any{"files": 0, "unresolved": unres})
		os.Exit(1)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}
	for name, data := range graphs {
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0o644); err != nil {
			panic(err)
		}
	}
	_ = enc.Encode(map[string]any{"files": len(graphs)})
}
