package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type storableKind uint8

const (
	localSlot storableKind = iota + 1
	graphField
)

// A resolved value has declaration identity, not just a spelling.
type valueSymbol struct {
	kind                       storableKind
	owner, name, typ, position string
	slot                       int
}

type valueScope struct {
	parent *valueScope
	values map[string]valueSymbol
}

func newValueScope(parent *valueScope) *valueScope {
	return &valueScope{parent, map[string]valueSymbol{}}
}

func (s *valueScope) find(name string) (valueSymbol, bool) {
	for at := s; at != nil; at = at.parent {
		if v, ok := at.values[name]; ok {
			return v, true
		}
	}
	return valueSymbol{}, false
}

func (c *graphCtx) declareSlot(name, typ, pos string) {
	if _, exists := c.scope.values[name]; exists || name == "" {
		c.unres("duplicate local:" + name)
		return
	}
	c.scope.values[name] = valueSymbol{kind: localSlot, owner: c.owner, name: name, typ: typ, position: pos, slot: c.nextSlot}
	c.nextSlot++
}

func (c *graphCtx) value(name string) (valueSymbol, bool) {
	if s, ok := c.scope.find(name); ok {
		return s, true
	}
	if pos, m := c.fieldPos(name); m != nil {
		return valueSymbol{kind: graphField, owner: c.owner, name: m.Name, typ: m.TypeText, position: pos}, true
	}
	return valueSymbol{}, false
}

// The call AST retains source syntax. Resolved targets and operand types
// travel through a separate IR record consumed by wire lowering.
type callSyntax struct {
	name, qualifier, position string
	builtinPosition           string
	args                      []*gnode
	mode                      callMode
	receiver                  *typedOperand
}

type callMode uint8

const (
	callExpression callMode = iota
	callStatement
	callStart
	callWait
)

type callable struct {
	file, owner, name, position, result string
	graphID                             string
	params                              []Param
	apiID                               uint64
	builtin                             bool
	async                               bool
}

type callIR struct {
	target   callable
	position string
	operands []typedOperand
	mode     callMode
	receiver *typedOperand
}

type typedOperand struct {
	typ, position  string
	symbol         valueSymbol
	literal        string
	list           []typedOperand
	entries        []mapEntry
	event          uint64
	eventParams    []Param
	outName        string
	enum           *enumValue
	enumLocal      uint64
	elementEnum    uint64
	property       *propertyIR
	graphField     *graphFieldIR
	collectionRead *collectionReadIR
	isNil          bool
	componentView  uint64
	call           *callIR
	operator       *operatorIR
	entity         string
}

// Read signatures from the same library files that contributed the API
// mirror. The mirror alone establishes an ID, never an overload signature.
func loadCallables(dir string, bs *builtinSymbol) error {
	bs.callables = map[string][]callable{}
	bs.enumDecls = map[string][]builtinEnum{}
	bs.libraries = map[string]bool{}
	bs.components = map[string]bool{}
	bs.listeners = map[string][]listenerSignature{}
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		file := filepath.Base(path)
		if strings.EqualFold(filepath.Ext(file), ".fcc") {
			bs.libraries[file] = true
		}
		apis := bs.APIsByFile[file]
		events := bs.EventsByFile[file]
		if (len(apis) == 0 && len(events) == 0) || !strings.EqualFold(filepath.Ext(file), ".fcc") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		root, _, errs := parsePositioned(string(data))
		if errs != 0 {
			return nil
		} // no signature witness from recovered trees
		h := findChild(findChild(root, "headerFile"), "headerDecl")
		for _, decl := range findChildren(h, "defineComponent") {
			header := findChild(decl, "defineComponentHeader")
			name := domainTypeName(findChild(findChild(header, "componentDecl"), "domainType"))
			if name != "" {
				bs.components[name] = true
			}
		}
		for _, decl := range findChildren(h, "defineEnum") {
			d := enumDecl(decl)
			bs.enumDecls[d.Name] = append(bs.enumDecls[d.Name], builtinEnum{file, d})
		}
		for _, decl := range findChildren(h, "defineEvent") {
			m := memberFromEvent(decl)
			if id := events[m.Name]; id != 0 {
				bs.listeners[m.Name] = append(bs.listeners[m.Name], listenerSignature{file, id, m.Params})
			}
		}
		for _, decl := range findChildren(h, "defineFunc") {
			m := memberFromFunc(decl)
			id, ok := apis[m.Name]
			if !ok {
				continue
			}
			bs.callables[m.Name] = append(bs.callables[m.Name], callable{
				file: file, owner: file, name: m.Name, params: m.Params, result: m.Result, apiID: id, builtin: true, async: m.IsAsync,
			})
		}
		return nil
	})
}

func (c *graphCtx) callCandidates(s callSyntax) []callable {
	fi := c.idx.Files[c.file]
	if fi == nil {
		return nil
	}
	if s.qualifier != "" {
		// A local or field shadows an import in value position. Receiver-style
		// dispatch needs instance type and method evidence, so leave it open.
		if _, shadow := c.value(s.qualifier); shadow && s.receiver == nil {
			return nil
		}
		if target, decl, gid, ok := c.graphImport(s.qualifier, s.receiver != nil); ok {
			var found []callable
			for _, m := range decl.Members {
				if m.Kind == "func" && m.Name == s.name {
					found = append(found, callable{file: target.Path, owner: decl.Name, name: m.Name, position: fmt.Sprintf("%s:%d:%d", displayPath(target.Path), m.Line, m.Col),
						params: m.Params, result: m.Result, async: m.IsAsync, graphID: gid})
				}
			}
			return found
		}
		if s.receiver != nil {
			return nil
		}
		var candidates []callable
		count := 0
		for _, im := range fi.Imports {
			if im.Alias != s.qualifier {
				continue
			}
			count++
			// Reuse the project index's import resolver. A project import
			// must not silently bind to a builtin with the same basename.
			if im.Target != pathBase(im.Target) || resolveImportTarget(c.file, im.Target, c.idx) != "" {
				continue
			}
			for _, b := range c.bs.callables[s.name] {
				if b.file == pathBase(im.Target) {
					candidates = append(candidates, b)
				}
			}
		}
		if count != 1 {
			return nil
		}
		return candidates
	}
	if _, shadowed := c.scope.find(s.name); shadowed {
		return nil
	}
	var local []callable
	for _, d := range fi.Decls {
		if d.Kind != "graph" {
			continue
		}
		for _, m := range d.Members {
			if m.Kind == "func" && m.Name == s.name {
				local = append(local, callable{file: c.file, owner: d.Name, name: m.Name,
					position: fmt.Sprintf("%s:%d:%d", c.display, m.Line, m.Col), params: m.Params, result: m.Result, async: m.IsAsync})
			}
		}
	}
	if len(local) != 0 {
		return local
	}
	return c.bs.callables[s.name]
}

func (c *graphCtx) operandType(expr *gnode) string {
	op, _ := c.bindOperand(expr)
	return op.typ
}

func (c *graphCtx) bindOperand(expr *gnode) (typedOperand, bool) {
	return c.bindExpectedOperand(expr, "")
}

func (c *graphCtx) bindExpectedOperand(expr *gnode, expected string) (typedOperand, bool) {
	tokens := allChan0(expr)
	if len(tokens) == 1 {
		raw := tokens[0].Tok
		pos := c.pos(tokens[0])
		if sym, ok := c.value(raw); ok {
			return typedOperand{typ: sym.typ, position: pos, symbol: sym}, sym.typ != ""
		}
		if raw == "thisEntity" || raw == "globalEntity" {
			return typedOperand{typ: "entity", position: pos, entity: raw}, true
		}
		if raw == "nil" {
			return typedOperand{typ: "nil", isNil: true, position: pos}, true
		}
		if typ := primitiveLiteralType(raw); typ != "" {
			return typedOperand{typ: typ, position: pos, literal: raw}, true
		}
		if id, params, ok := c.bindEvent("", raw); ok {
			return typedOperand{typ: "EventID", event: id, eventParams: params}, true
		}
		return typedOperand{}, false
	}
	if p, ok := c.bindProperty(expr); ok {
		return typedOperand{typ: p.typ, property: &p}, true
	}
	if p, ok := c.bindGraphField(expr); ok {
		return typedOperand{typ: p.typ, graphField: &p}, true
	}
	if ir, ok := c.bindCollectionRead(expr); ok {
		return typedOperand{typ: ir.typ, collectionRead: &ir}, true
	}
	if v, ok := c.bindComponentView(expr); ok {
		return v, true
	}
	if v, ok := c.bindEditorEnum(expr); ok {
		return v, true
	}
	if expr.Rule == "expression" && len(expr.Children) == 3 && expr.Children[1].Tok == "as" {
		if value, ok := c.bindOperand(expr.Children[0]); ok {
			target := tokTextJoined(expr.Children[2])
			if sameWireCast(value, target) {
				value.typ = target
				return value, true
			}
		}
		return typedOperand{}, false
	}
	if len(tokens) == 3 && tokens[1].Tok == "." {
		if id, params, ok := c.bindEvent(tokens[0].Tok, tokens[2].Tok); ok {
			return typedOperand{typ: "EventID", event: id, eventParams: params}, true
		}
		if v, ok := c.bindEnum(tokens[0].Tok, tokens[2].Tok); ok {
			return v, true
		}
	}
	if len(tokens) == 5 && tokens[1].Tok == "." && tokens[3].Tok == "." {
		if v, ok := c.bindEnum(tokens[0].Tok+"."+tokens[2].Tok, tokens[4].Tok); ok {
			return v, true
		}
	}
	if op, ok := c.bindCollectionLiteral(expr, expected); ok {
		return op, true
	}
	if op, ok := c.bindOperator(expr); ok {
		return op, true
	}
	if expr.Rule == "expression" && len(expr.Children) >= 3 && expr.Children[1].Tok == "(" {
		if s, ok := c.callTarget(expr.Children[0]); ok {
			collectCallArgs(&s, expr.Children[1:])
			if ir, ok := c.bindCall(s); ok {
				return typedOperand{typ: ir.target.result, call: &ir}, true
			}
		}
	}
	return typedOperand{}, false
}

// The reviewed compiler emits the original operand for these typed assertions.
// Literal conversions use a separate stock path and need their own witnesses.
func sameWireCast(value typedOperand, target string) bool {
	if value.typ == target {
		return true
	}
	if value.enum != nil {
		return enumAssignableTo(value, target)
	}
	if value.literal != "" {
		return false
	}
	switch target {
	case "int":
		return value.typ == "object" || value.typ == "float" || value.typ == "string"
	case "float":
		return value.typ == "int"
	case "string":
		return value.typ == "object"
	}
	return false
}

func unwrapTo(n *gnode, rule string) *gnode {
	for n != nil {
		if n.Rule == rule {
			return n
		}
		if len(n.Children) != 1 {
			break
		}
		n = n.Children[0]
	}
	return nil
}

func canAssign(want, actual string) bool {
	return actual != "" && (want == actual || want == "object" || (want == "entity" && isEntity(actual)))
}

func operandAssignable(want string, v typedOperand) bool {
	if canAssign(want, v.typ) {
		return true
	}
	if enumAssignableTo(v, want) {
		return true
	}
	_, _, _, collection := collectionTypes(want)
	return v.isNil && (isEntity(want) || collection)
}

func enumAssignableTo(value typedOperand, target string) bool {
	return value.enum != nil && (value.enum.isString && target == "string" || !value.enum.isString && target == "int")
}

func callArgumentAssignable(f callable, want string, value typedOperand) bool {
	if operandAssignable(want, value) {
		return true
	}
	family, key, element, ok := collectionTypes(want)
	actual, _, _, known := collectionTypes(value.typ)
	return f.builtin && ok && known && family == actual && element == "object" && (family == "List" || key == "object")
}

// The generic collection retains its element types in the binder, even
// when a FuncDefParam uses the erased collection type in the wire ABI.
func collectionTypes(typ string) (family, key, value string, ok bool) {
	family, args, found := strings.Cut(typ, "<")
	if !found || !strings.HasSuffix(args, ">") {
		return "", "", "", false
	}
	args = args[:len(args)-1]
	if family == "List" && args != "" {
		return family, "int", args, true
	}
	if family != "Map" {
		return "", "", "", false
	}
	depth := 0
	for i, r := range args {
		switch r {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 && i > 0 && i+1 < len(args) {
				return family, strings.TrimSpace(args[:i]), strings.TrimSpace(args[i+1:]), true
			}
		}
	}
	return "", "", "", false
}

func (c *graphCtx) resultType(expr *gnode) string {
	if v, ok := c.bindOperand(expr); ok {
		return v.typ
	}
	return ""
}

func primitiveLiteralType(s string) string {
	if s == "true" || s == "false" {
		return "bool"
	}
	if _, err := strconv.Unquote(s); err == nil && strings.HasPrefix(s, `"`) {
		return "string"
	}
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return "int"
	}
	if strings.ContainsAny(s, ".eE") {
		if _, err := strconv.ParseFloat(s, 32); err == nil {
			return "float"
		}
	}
	return ""
}

func (c *graphCtx) bindCall(s callSyntax) (callIR, bool) {
	ir := callIR{position: s.position, mode: s.mode, receiver: s.receiver}
	outNames := map[string]bool{}
	argsBound := true
	for _, arg := range s.args {
		if arg.Rule == "outVarArgExpr" {
			q := findChild(arg, "qualifiedIdent")
			name := identOf(q)
			if name == "" || outNames[name] || s.mode != callStatement || c.scope == nil {
				return callIR{}, false
			}
			if _, exists := c.scope.values[name]; exists {
				return callIR{}, false
			}
			outNames[name] = true
			ir.operands = append(ir.operands, typedOperand{outName: name, position: c.pos(tokAt(q))})
			continue
		}
		val, ok := c.bindOperand(arg)
		if !ok {
			argsBound = false
		}
		ir.operands = append(ir.operands, val)
	}
	if !argsBound {
		return callIR{}, false
	}
	found := false
	for _, f := range c.callCandidates(s) {
		if len(f.params) != len(ir.operands) ||
			(f.async != (s.mode == callStart || s.mode == callWait)) ||
			(s.mode == callStart && f.builtin) || (s.mode == callWait && !c.asyncContext) ||
			(s.mode == callExpression && f.result == "") {
			continue
		}
		match := true
		for i, p := range f.params {
			operation := ir.operands[i]
			if p.Type == "" || (operation.outName != "") != p.IsOut || (!p.IsOut && !callArgumentAssignable(f, p.Type, operation)) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if !eventPayloadMatches(f, ir.operands) {
			continue
		}
		if found {
			return callIR{}, false
		}
		ir.target, found = f, true
	}
	if found {
		for i := range ir.operands {
			if ir.operands[i].outName != "" {
				ir.operands[i].typ = ir.target.params[i].Type
			}
		}
		if ir.target.builtin && s.builtinPosition != "" {
			ir.position = s.builtinPosition
		}
	}
	return ir, found
}

// EventID alone does not prove that a dispatch carries the declared payload.
// Use the candidate declaration and the builtin's unique boxed-list parameter.
func eventPayloadMatches(f callable, operands []typedOperand) bool {
	var event *typedOperand
	payloadIndex := -1
	for i, p := range f.params {
		if p.Type == "EventID" {
			if event != nil || operands[i].event == 0 {
				return false
			}
			event = &operands[i]
		}
		if p.Type == "List<object>" {
			if payloadIndex != -1 {
				payloadIndex = -2
			} else {
				payloadIndex = i
			}
		}
	}
	if event == nil {
		return true
	}
	if !f.builtin || payloadIndex < 0 {
		return false
	}
	payload := operands[payloadIndex].list
	if payload == nil || len(payload) != len(event.eventParams) {
		return false
	}
	for i, p := range event.eventParams {
		if !canAssign(p.Type, payload[i].typ) {
			return false
		}
	}
	return true
}
