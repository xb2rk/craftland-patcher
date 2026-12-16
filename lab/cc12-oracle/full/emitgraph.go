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
// Anything outside this slice is reported in Diagnostics and emitted
// as an empty caller so canonical diffs stay localized and readable.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	wire "cc12full/wire"
)

type graphCtx struct {
	alloc      *allocResult
	bs         *builtinSymbol
	idx        *ProjectIndex
	unresolved map[string]bool
	file       string // slash rel path
	display    string // "./Assets/..."
	owner      string // enclosing graph name
	locals     map[string]int
	localPos   []string // param/local position strings by index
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
	opConnect              = 1069
	opSub                  = 1076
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
	e := &emitCtx{alloc: c.alloc, bs: c.bs, unresolved: c.unresolved, file: c.file}
	id := e.typeIDOf(text)
	c.unresolved = e.unresolved
	return id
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
	g := &wire.Msg{V: map[int][]any{
		wire.GraphFieldID:   s1(graphRegistrationID(fi.Path)),
		wire.GraphFieldName: s1(gd.Name),
		6:                   v64(graphDeclareValue(fi, gd)),
	}}
	// Variables from fields (source order preserved in Members).
	var vars []*wire.Msg
	for _, m := range gd.Members {
		if m.Kind != "field" {
			continue
		}
		pos := fmt.Sprintf("%s:%d:%d", c.display, m.Line, m.Col)
		vd := &wire.Msg{V: map[int][]any{
			wire.VarDefFieldID:     s1(pos),
			wire.VarDefFieldName:   s1(m.Name),
			wire.VarDefFieldTypeID: v64(c.typeID(m.TypeText)),
		}}
		if dv := literalVarValue(m.InitText, m.TypeText, c); dv != nil {
			vd.V[wire.VarDefFieldValue] = sub(dv)
		}
		vars = append(vars, vd)
	}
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
	if gdNode := findChild(root, "graphFile"); gdNode != nil {
		if decl := findChild(gdNode, "graphDecl"); decl != nil {
			walk(decl)
		}
	}
	if len(funcs) > 0 {
		g.V[wire.GraphFieldFunctions] = msgsToAny(funcs)
	}
	if len(rules) > 0 {
		g.V[wire.GraphFieldRules] = msgsToAny(rules)
	}
	return g
}

func graphRegistrationID(file string) string {
	// Stock GraphID is base64 of "./Assets/..." style path with the
	// namespace prefix. Canonical comparison keys graphs by path, so a
	// stable synthetic ID derived from the display path is sufficient
	// for this slice; manifest generation will adopt the stock formula.
	return "own://" + displayPath(file)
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
	c.locals = map[string]int{}
	c.localPos = nil
	var paramStrs []*wire.Msg
	for i, p := range params {
		c.locals[p.Name] = i
		pos := fmt.Sprintf("%s:%d:%d", c.display, p.Line, p.Col)
		c.localPos = append(c.localPos, pos)
		paramStrs = append(paramStrs, strVal(pos))
	}
	fc := caller(c.pos(nameTok), name, opCodeBlock, nil, nil)
	// Stock always writes the params list field for func/rule heads,
	// empty (IsList only) when there are no parameters.
	fc.V[wire.FuncCallerFieldParams] = sub(listVal(paramStrs))
	if len(params) > 0 {
		// DefParamInfos f8: {Type, OutType} per param (verified in dumps).
		var defs []*wire.Msg
		for _, p := range params {
			tid := c.typeID(p.Type)
			defs = append(defs, &wire.Msg{V: map[int][]any{
				2: v64(tid),
				3: v64(tid),
			}})
		}
		fc.V[wire.FuncCallerFieldDefParamInfos] = msgsToAny(defs)
	}
	// return type: void functions carry -1 in dumps when they have no
	// result and are top-level funcs; subs carry -2. Top-level: -1 or result id.
	if ret == "" {
		fc.V[wire.FuncCallerFieldReturnType] = v64(retVoid)
	} else {
		fc.V[wire.FuncCallerFieldReturnType] = v64(c.typeID(ret))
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
	// Event type: lifecycle names map to small constants in dumps
	// (OnAwake=3000, OnEnable=3007, OnDisable=3008); other event names
	// resolve through alloc.Events. Unknown -> diagnosed.
	evType, known := lifecycleEventTypes[name]
	if !known {
		if id, ok := c.alloc.Events[name]; ok {
			evType, known = id, true
		} else {
			c.unres("event-type:" + name)
			evType = 0
		}
	}
	_ = owner
	c.locals = map[string]int{}
	c.localPos = nil
	if p := findChild(hdr, "parameters"); p != nil {
		for _, pd := range findChildren(p, "parameterDecl") {
			if q := findChild(pd, "qualifiedIdent"); q != nil {
				c.locals[identOf(q)] = len(c.localPos)
				c.localPos = append(c.localPos, c.pos(tokAt(q)))
			}
		}
	}
	fc := caller(c.pos(nameTok), name, opCodeBlock, nil, nil)
	{
		var strs []*wire.Msg
		for _, s := range c.localPos {
			strs = append(strs, strVal(s))
		}
		fc.V[wire.FuncCallerFieldParams] = sub(listVal(strs))
	}
	fc.V[wire.FuncCallerFieldReturnType] = v64(retVoid)
	if cb := findChild(ed, "codeBlock"); cb != nil {
		fc.V[wire.FuncCallerFieldSubCallerData] = msgsToAny(c.blockStatements(cb))
	}
	return &wire.Msg{V: map[int][]any{
		1: v64(evType),
		2: sub(fc),
	}}
}

var lifecycleEventTypes = map[string]uint64{
	"OnAwake": 3000, "OnEnable": 3007, "OnDisable": 3008,
}

// blockStatements lowers a codeBlock's statementList to subcallers.
func (c *graphCtx) blockStatements(cb *gnode) []*wire.Msg {
	sl := findChild(cb, "statementList")
	if sl == nil {
		return nil
	}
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
		case "ifStmt":
			if fc := c.ifStmt(ch); fc != nil {
				return []*wire.Msg{fc}
			}
		case "forStmt":
			if fc := c.forStmt(ch); fc != nil {
				return []*wire.Msg{fc}
			}
		case "whileStmt":
			c.unres("whileStmt")
		case "breakStmt":
			return []*wire.Msg{caller(c.pos(tokAt(ch)), "Invoke ProcessCtlBreak", 1004, nil, nil)}
		case "continueStmt":
			return []*wire.Msg{caller(c.pos(tokAt(ch)), "Invoke ProcessCtlContinue", 1005, nil, nil)}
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
	idx := len(c.localPos)
	c.locals[name] = idx
	pos := c.pos(nameTok)
	c.localPos = append(c.localPos, pos)
	params := []*wire.Msg{strVal(pos)}
	if ex := findChild(lv, "expression"); ex != nil {
		if v, _ := c.operandVal(ex); v != nil {
			params = append(params, v)
		}
	} else if af := findChild(lv, "anonFuncDecl"); af != nil {
		_ = af
		c.unres("def-local-anonfunc")
	}
	params = append(params, &wire.Msg{V: map[int][]any{
		wire.VarValueFieldIsInt64:    v64(1),
		wire.VarValueFieldInt64Value: v64(uint64(idx)),
	}})
	fc := caller(pos, "Invoke DefLocalVar", opDefLocalVar, params, nil)
	fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
	return []*wire.Msg{fc}
}

func (c *graphCtx) assignField(vm *gnode) []*wire.Msg {
	// varModify: expression (ASSIGN|opAssign) expression
	kids := vm.Children
	if len(kids) < 3 {
		return nil
	}
	lhs, rhs := kids[0], kids[len(kids)-1]
	opTok := kids[1]
	if idx, ok := c.locals[nameOfExpr(lhs)]; ok {
		// local assignment -> SetLocalVarByIndex(94) [index, operand]
		_ = opTok
		params := []*wire.Msg{intVal(int64(idx))}
		if v, _ := c.operandVal(rhs); v != nil {
			params = append(params, v)
		}
		fc := caller(c.pos(tokAt(lhs)), "Invoke SetLocalVarByIndex", 94, params, nil)
		fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
		return []*wire.Msg{fc}
	}
	if pos, m := c.fieldPos(nameOfExpr(lhs)); m != nil {
		params := []*wire.Msg{strVal(pos)}
		if lv := literalOnly(rhs); lv != "" {
			// literal RHS: stock puts the raw VarValue in slot 2
			params = append(params, literalVarValue(lv, m.TypeText, c))
		} else if v, _ := c.operandVal(rhs); v != nil {
			params = append(params, v)
		}
		params = append(params, intVal(0))
		fc := caller(c.pos(tokAt(lhs)), "Invoke SetSelfGraphProperty", opSetSelfGraphProperty, params, nil)
		fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
		return []*wire.Msg{fc}
	}
	c.unres("assign-lhs:" + nameOfExpr(lhs))
	return nil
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

func (c *graphCtx) selfModify(vm *gnode) []*wire.Msg {
	// Stock verified shape for x++ on a graph field in dumps:
	// SetSelfGraphProperty(fieldPos, IntValue(1), IntValue(1)) — i.e.
	// the ++ is lowered to assigning the literal 1 pair, NOT x+1.
	// (Semantic oddity of the vendor lowering; mirrored faithfully.)
	kids := vm.Children
	if len(kids) < 2 {
		return nil
	}
	lhs := kids[0]
	name := nameOfExpr(lhs)
	delta := int64(1)
	if kids[1].Tok == "--" {
		delta = -1
	}
	if idx, ok := c.locals[name]; ok {
		op := "+"
		if delta < 0 {
			op = "-"
		}
		lhsVal, _ := c.operandVal(lhs)
		val := c.binaryCallerValsAt("Invoke Arithmetic", opArithmetic, c.pos(kids[1]), lhsVal, intVal(1), op)
		params := []*wire.Msg{intVal(int64(idx)), funcVal(val)}
		fc := caller(c.pos(tokAt(lhs)), "Invoke SetLocalVarByIndex", 94, params, nil)
		fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
		return []*wire.Msg{fc}
	}
	if pos, m := c.fieldPos(name); m != nil {
		_ = m
		params := []*wire.Msg{strVal(pos), intVal(delta), intVal(delta)}
		fc := caller(c.pos(tokAt(lhs)), "Invoke SetSelfGraphProperty", opSetSelfGraphProperty, params, nil)
		fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
		return []*wire.Msg{fc}
	}
	c.unres("selfmodify:" + name)
	return nil
}

func (c *graphCtx) retStmt(rs *gnode) []*wire.Msg {
	// Stock: expression statements before the return carry the value;
	// the return itself is an empty ProcessCtlReturn caller.
	var out []*wire.Msg
	if ex := findChild(rs, "expression"); ex != nil {
		if e := c.expr(ex); e != nil {
			// stock attaches the value via a preceding DefLocalVar-like
			// temps in some shapes; here emit the expression caller as a
			// statement so canonical diffs localize any mismatch.
			out = append(out, e)
		}
	}
	out = append(out, caller(c.pos(tokAt(rs)), "Invoke ProcessCtlReturn", opProcessCtlReturn, nil, nil))
	return out
}

func (c *graphCtx) ifStmt(is *gnode) *wire.Msg {
	branch := findChild(is, "ifBranchStmt")
	if branch == nil {
		return nil
	}
	var cond *wire.Msg
	if es := findChild(branch, "expressionStmt"); es != nil {
		if ex := findChild(es, "expression"); ex != nil {
			cond = c.expr(ex)
		} else {
			cond = c.expr(es)
		}
	}
	thenCB := findChild(branch, "codeBlock")
	subs := []*wire.Msg{c.codeBlockCallerAt(thenCB, is)}
	for _, eb := range findChildren(is, "elseIfBranchStmt") {
		// else-if modelled as a nested if inside an else CodeBlock in
		// stock dumps: append a synthetic CodeBlock wrapping the if.
		inner := &gnode{Rule: "ifStmt", Children: eb.Children}
		_ = inner
		c.unres("elseif")
	}
	if eb := findChild(is, "elseBranchStmt"); eb != nil {
		subs = append(subs, c.codeBlockCallerAt(findChild(eb, "codeBlock"), eb))
	}
	params := []*wire.Msg{}
	if cond != nil {
		params = append(params, funcVal(cond))
	}
	fc := caller(c.pos(tokAt(is)), "Invoke ProcessCtlIf", opProcessCtlIf, params, subs)
	fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
	return fc
}

// codeBlockCallerAt builds a CodeBlock subcaller. Stock positions the
// CodeBlock caller at its opening-brace token while the enclosing
// ProcessCtlIf/for caller sits at the control keyword (verified:
// ProcessCtlIf :120:4, CodeBlock :120:7, condition starts :120:21).
func (c *graphCtx) codeBlockCallerAt(cb *gnode, ctrl *gnode) *wire.Msg {
	if cb == nil {
		return caller("", "CodeBlock", opCodeBlock, nil, nil)
	}
	_ = ctrl
	pos := c.pos(tokAt(cb))
	fc := caller(pos, "CodeBlock", opCodeBlock, []*wire.Msg{listVal(nil)}, c.blockStatements(cb))
	return fc
}

func (c *graphCtx) codeBlockCaller(cb *gnode) *wire.Msg {
	return c.codeBlockCallerAt(cb, cb)
}

func (c *graphCtx) forStmt(fs *gnode) *wire.Msg {
	// Stock distinguishes ProcessCtlForIndex (1002) and
	// ProcessCtlForLoopRange (1020); slice emits ForIndex for the
	// counted form and diagnoses range form until verified.
	fes := findChild(fs, "forExpressionStmt")
	cb := findChild(fs, "codeBlock")
	if fes == nil {
		return nil
	}
	if fc := findChild(fes, "forClause"); fc != nil {
		qs := findChildren(fc, "qualifiedIdent")
		varName := ""
		if len(qs) > 0 {
			varName = identOf(qs[0])
		}
		// init expression = start; stock shape verified later against
		// canon (params carry startExpr & endExpr callers in order).
		exprs := findChildren(fc, "expression")
		params := []*wire.Msg{}
		for _, e := range exprs {
			if v := c.expr(e); v != nil {
				params = append(params, funcVal(v))
			}
		}
		_ = varName
		fc2 := caller(c.pos(tokAt(fs)), "Invoke ProcessCtlForIndex", 1002, params, []*wire.Msg{c.codeBlockCallerAt(cb, fs)})
		return fc2
	}
	c.unres("for-range")
	return nil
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
	// unary prefix
	if len(kids) >= 2 && kids[0].Rule == "" {
		op := kids[0].Tok
		if op == "!" || op == "~" || op == "+" || op == "-" {
			innerVal, _ := c.operandVal(kids[1])
			inner := c.expr(kids[1])
			if op == "!" {
				return c.unaryCallerVal("Invoke Not", opNot, inner, c.pos(tokAt(e)), innerVal)
			}
			if op == "-" {
				// stock: unary minus on literal folds into integer node;
				// on expressions it is Arithmetic with 0 - x in dumps we
				// approximate as Sub(1076) wrapping; verify vs canon.
				return c.unaryCallerVal("Invoke Sub", opSub, inner, c.pos(tokAt(e)), innerVal)
			}
			return inner
		}
	}
	// binary / postfix: find operator position
	for i := 1; i < len(kids); i++ {
		k := kids[i]
		if k.Rule == "" && k.Channel == 0 {
			op := k.Tok
			rest := kids[i+1:]
			leftNode := kids[0]
			rightNode := firstExpr(rest)
			leftVal, leftIsLit := c.operandVal(leftNode)
			rightVal, rightIsLit := c.operandVal(rightNode)
			_ = leftIsLit
			_ = rightIsLit
			switch op {
			case "==", "!=", "<", "<=", ">", ">=":
				return c.binaryCallerValsAt("Invoke Compare", opCompare, c.pos(k), leftVal, rightVal, op)
			case "+", "-", "*", "/", "%":
				return c.binaryCallerValsAt("Invoke Arithmetic", opArithmetic, c.pos(k), leftVal, rightVal, op)
			case "<<", ">>":
				return c.binaryCallerValsAt("Invoke BitwiseCommon", opBitwiseCommon, c.pos(k), leftVal, rightVal, op)
			case "&", "|", "^":
				return c.binaryCallerValsAt("Invoke BitwiseCommon", opBitwiseCommon, c.pos(k), leftVal, rightVal, op)
			case "&&", "||":
				// stock lowers logical ops via nested Compare/Connect in
				// dumps; Connect(1069) is the connective used in
				// canonical forms. Emit Connect with both operands.
				return c.binaryCallerValsAt("Invoke Connect", opConnect, c.pos(k), leftVal, rightVal, op)
			case ".":
				// member access / qualified call: handled by call path
				return c.memberExpr(kids, i)
			case "(":
				return c.callExpr(kids, i)
			case "[":
				c.unres("index-expr")
				return c.expr(leftNode)
			}
			if op == "as" {
				c.unres("as-cast")
				return c.expr(leftNode)
			}
		}
		if k.Rule == "index" {
			inner := findChild(k, "expression")
			_ = inner
			c.unres("index-expr")
			return c.expr(kids[0])
		}
	}
	c.unres("expr-shape:" + tokTextJoined(e))
	return nil
}

func firstExpr(nodes []*gnode) *gnode {
	for _, n := range nodes {
		if n.Rule == "expression" {
			return n
		}
	}
	if len(nodes) > 0 {
		return nodes[0]
	}
	return nil
}

// operandVal returns the VarValue to embed for an expression used as an
// operand: raw literal VarValues stay raw (stock dumps), everything else
// wraps the lowered caller in FuncValue. The second return reports the
// literal case so callers that need a caller Msg can skip wrapping.
func (c *graphCtx) operandVal(e *gnode) (*wire.Msg, bool) {
	if e == nil {
		return nil, false
	}
	if lv := literalOnly(e); lv != "" {
		return literalVarValue(lv, "", c), true
	}
	if v := c.expr(e); v != nil {
		return funcVal(v), false
	}
	return nil, false
}

func (c *graphCtx) unaryCaller(name string, typ uint64, inner *wire.Msg, pos string) *wire.Msg {
	return c.unaryCallerVal(name, typ, inner, pos, nil)
}

func (c *graphCtx) unaryCallerVal(name string, typ uint64, inner *wire.Msg, pos string, innerVal *wire.Msg) *wire.Msg {
	params := []*wire.Msg{}
	if innerVal != nil {
		params = append(params, innerVal)
	} else if inner != nil {
		params = append(params, funcVal(inner))
	}
	fc := caller(pos, name, typ, params, nil)
	return fc
}

func (c *graphCtx) binaryCaller(name string, typ uint64, left, right *wire.Msg, op string) *wire.Msg {
	return c.binaryCallerVals(name, typ, left, right, op, nil, nil)
}

// binaryCallerVals is binaryCaller with pre-lowered operand VarValues
// (raw literals stay raw; callers pass the result of operandVal).
func (c *graphCtx) binaryCallerVals(name string, typ uint64, left, right *wire.Msg, op string, leftVal, rightVal *wire.Msg) *wire.Msg {
	params := []*wire.Msg{}
	if leftVal != nil {
		params = append(params, leftVal)
	} else if left != nil {
		params = append(params, funcVal(left))
	}
	params = append(params, intVal(opCodeFor(op)))
	if rightVal != nil {
		params = append(params, rightVal)
	} else if right != nil {
		params = append(params, funcVal(right))
	}
	// Stock binary callers carry the operator position as their ID and
	// the result type in field 9 only for Compare (observed r=2);
	// Arithmetic/connective callers in dumps carry no return field.
	pos := ""
	if left != nil {
		pos = leftIDPos(left)
	}
	fc := caller(pos, name, typ, params, nil)
	_ = op
	return fc
}

// binaryCallerAt is binaryCaller with an explicit operator position.
func (c *graphCtx) binaryCallerAt(name string, typ uint64, pos string, left, right *wire.Msg, op string) *wire.Msg {
	fc := c.binaryCaller(name, typ, left, right, op)
	fc.V[wire.FuncCallerFieldID] = s1(pos)
	if name == "Invoke Compare" {
		fc.V[wire.FuncCallerFieldReturnType] = v64(2)
	}
	return fc
}

// binaryCallerValsAt is binaryCallerVals with an explicit operator
// position. Literal operands stay raw VarValues (already wrapped by
// operandVal); non-literal operands arrive as FuncValue VarValues.
func (c *graphCtx) binaryCallerValsAt(name string, typ uint64, pos string, leftVal, rightVal *wire.Msg, op string) *wire.Msg {
	fc := c.binaryCallerVals(name, typ, nil, nil, op, leftVal, rightVal)
	fc.V[wire.FuncCallerFieldID] = s1(pos)
	if name == "Invoke Compare" {
		fc.V[wire.FuncCallerFieldReturnType] = v64(2)
	}
	return fc
}

func leftIDPos(m *wire.Msg) string {
	if m == nil {
		return ""
	}
	if vs := m.V[wire.FuncCallerFieldID]; len(vs) > 0 {
		if s, ok := vs[0].(string); ok {
			return s
		}
	}
	return ""
}

// opCodeFor maps operator text to the small-int operand code stock
// stores between the two FuncValues (verified: Compare uses 5 for ==,
// 2 for <=; Arithmetic uses operator codes). Values are filled from
// canon comparisons; defaults keep shape correct for later tuning.
func opCodeFor(op string) int64 {
	switch op {
	case "==":
		return 5
	case "!=":
		return 4
	case "<":
		return 3
	case "<=":
		return 2
	case ">":
		return 1
	case ">=":
		return 0
	case "+":
		return 0
	case "-":
		return 1
	case "*":
		return 2
	case "/":
		return 3
	case "%":
		return 4
	default:
		return 0
	}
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
	pos := c.pos(tokAt(q))
	if idx, ok := c.locals[name]; ok {
		params := []*wire.Msg{intVal(int64(idx)), strVal(c.localPos[idx])}
		fc := caller(pos, "Invoke GetLocalVarByIndex", opGetLocalVarByIndex, params, nil)
		return fc
	}
	if fpos, m := c.fieldPos(name); m != nil {
		_ = m
		params := []*wire.Msg{strVal(fpos)}
		fc := caller(pos, "Invoke GetSelfGraphProperty", opGetSelfGraphProperty, params, nil)
		return fc
	}
	c.unres("name-read:" + name)
	// fallback: local index 0 shape keeps tree well-formed for diffing
	params := []*wire.Msg{intVal(0), strVal(pos)}
	return caller(pos, "Invoke GetLocalVarByIndex", opGetLocalVarByIndex, params, nil)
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
	// kids: [lhsExpr, '.', qualifiedIdent, ...]
	lhs := kids[0]
	rest := kids[dotIdx+1:]
	if len(rest) == 0 {
		return c.expr(lhs)
	}
	member := ""
	if q := findChild(rest[0], "qualifiedIdent"); q != nil {
		member = identOf(q)
	} else if rest[0].Rule == "qualifiedIdent" {
		member = identOf(rest[0])
	}
	// call continuation: lhs.member(args)
	for i := dotIdx + 1; i < len(kids); i++ {
		if kids[i].Tok == "(" {
			return c.emitCall(c.expr(lhs), member, kids[i:], lhs)
		}
	}
	// plain property read on an expression: GetSelfGraphProperty when
	// lhs is empty (graph field), else unresolved member-read.
	if _, m := c.fieldPos(member); m != nil {
		return c.nameRead(findChild(rest[0], "qualifiedIdent"))
	}
	c.unres("member-read:" + member)
	return c.expr(lhs)
}

func (c *graphCtx) callExpr(kids []*gnode, parenIdx int) *wire.Msg {
	lhs := kids[0]
	// callee name from lhs tail identifier
	name := ""
	if q := tailIdent(lhs); q != nil {
		name = identOf(q)
	}
	return c.emitCall(c.expr(lhs), name, kids[parenIdx:], lhs)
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
func (c *graphCtx) emitCall(calleeExpr *wire.Msg, name string, rest []*gnode, lhsNode *gnode) *wire.Msg {
	// rest starts at '(' ... ')'
	var argExprs []*gnode
	for _, n := range rest {
		if n.Rule == "expression" {
			argExprs = append(argExprs, n)
		}
		if n.Rule == "outVarArgExpr" {
			c.unres("out-arg")
		}
	}
	pos := c.pos(tokAt(lhsNode))
	params := []*wire.Msg{}
	if calleeExpr != nil {
		// method-style: receiver caller is first param in stock dumps
		// for entity calls; for graph-local calls it is absent.
		if isMethodCall(lhsNode) {
			params = append(params, funcVal(calleeExpr))
		}
	}
	for _, a := range argExprs {
		if v, _ := c.operandVal(a); v != nil {
			params = append(params, v)
		}
	}
	typ := c.callTypeOfOwner(name, callOwner(lhsNode))
	fc := caller(pos, "Invoke "+name, typ, params, nil)
	if typ == opInvokeLocalFunc {
		// Stock local-call shapes: params = [targetPosString,
		// IsListVarValue] and the caller carries returnType -2.
		// Our params currently hold only argument operands, so
		// rebuild: [targetPos, IsList, args...] with the target
		// position resolved from the callee declaration.
		tgtPos := c.localFuncPos(name)
		if tgtPos != "" {
			wrapped := []*wire.Msg{strVal(tgtPos), listVal(nil)}
			wrapped = append(wrapped, params...)
			fc.V[wire.FuncCallerFieldParams] = msgsToAny(wrapped)
		}
		fc.V[wire.FuncCallerFieldReturnType] = v64(retSub)
	}
	return fc
}

func (c *graphCtx) localFuncPos(name string) string {
	fi := c.idx.Files[c.file]
	if fi == nil {
		return ""
	}
	for _, d := range fi.Decls {
		if d.Kind != "graph" {
			continue
		}
		for _, m := range d.Members {
			if m.Name == name && m.Kind == "func" {
				return fmt.Sprintf("%s:%d:%d", c.display, m.Line, m.Col)
			}
		}
	}
	return ""
}

// callOwner returns the qualifier before the final member name in a
// dotted lhs ("" for bare calls).
func callOwner(lhs *gnode) string {
	var idents []string
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n == nil {
			return
		}
		if n.Rule == "qualifiedIdent" {
			idensAppend(&idents, identOf(n))
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(lhs)
	if len(idents) >= 2 {
		return idents[len(idents)-2]
	}
	return ""
}

func idensAppend(s *[]string, v string) {
	if v != "" {
		*s = append(*s, v)
	}
}

func isMethodCall(lhs *gnode) bool {
	// lhs contains a DOT before the final identifier
	found := false
	var walk func(n *gnode)
	walk = func(n *gnode) {
		if n == nil {
			return
		}
		if n.Rule == "" && n.Tok == "." {
			found = true
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(lhs)
	return found
}

func (c *graphCtx) callTypeOf(name string) uint64 { return c.callTypeOfOwner(name, "") }

func (c *graphCtx) callTypeOfOwner(name, owner string) uint64 {
	// Local graph functions use 1014 in dumps. Bare-name calls to this
	// graph's own funcs are 1014; qualified calls Owner.Func resolve
	// through the imported file that declares Owner.
	fi := c.idx.Files[c.file]
	if fi != nil {
		for _, d := range fi.Decls {
			if d.Kind == "graph" {
				for _, m := range d.Members {
					if m.Name == name && m.Kind == "func" {
						return opInvokeLocalFunc
					}
				}
			}
		}
	}
	// Builtin APIs by owner file stem, then by name anywhere.
	if owner != "" {
		for _, im := range fiImports(fi) {
			if im.Alias == owner {
				base := pathBase(im.Target)
				if byName, ok := c.bs.APIsByFile[base]; ok {
					if id, ok2 := byName[name]; ok2 {
						return id
					}
				}
			}
		}
	}
	// Unqualified builtin API (e.g. LogError, GetLocalPlayer): search
	// APIsByFile values for the name; first hit wins (IDs are stable
	// in BuiltinSymbol and name collisions are rare; duplicates are
	// recorded when the same name maps to different IDs).
	if id, ok := c.bs.APIsByName(name); ok {
		return id
	}
	if id, ok := c.bs.APIsByName(name); ok {
		return id
	}
	c.unres("call-type:" + name)
	return 1012
}

func fiImports(fi *FileIndex) []Import {
	if fi == nil {
		return nil
	}
	return fi.Imports
}

// exprAsCall handles funcCallStatement nodes (START/WAIT prefix or bare).
func (c *graphCtx) exprAsCall(cs *gnode) *wire.Msg {
	// Treat the whole node as an expression for lowering purposes.
	wrapped := &gnode{Rule: "expression", Children: cs.Children}
	v := c.expr(wrapped)
	if v != nil {
		return v
	}
	// fallback: first child expression
	for _, ch := range cs.Children {
		if ch.Rule == "expression" {
			return c.expr(ch)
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
	alloc := allocate(idx, seed)
	unresolved := map[string]bool{}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}
	written := 0
	for _, file := range idx.Order {
		if !strings.HasSuffix(file, ".fcg") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(projectRoot, filepath.FromSlash(file)))
		if err != nil {
			panic(err)
		}
		root, _, _ := parsePositioned(string(data))
		gf := idx.Files[file]
		g := emitGraphFile(gf, root, alloc, bs, idx, unresolved)
		if g == nil {
			continue
		}
		name := strings.ReplaceAll(filepath.Base(file), ".fcg", "") + ".graph"
		if err := os.WriteFile(filepath.Join(outDir, name), wire.WrapBlob(wire.EncodeMsg(g, "Graph")), 0o644); err != nil {
			panic(err)
		}
		written++
	}
	var unres []string
	for u := range unresolved {
		unres = append(unres, u)
	}
	sort.Strings(unres)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"files": written, "unresolved": unres})
}
