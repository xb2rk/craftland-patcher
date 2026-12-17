package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"craftland/internal/generation"
	"craftland/lab/cc12-oracle/full/wire"
)

type enumProbe struct {
	typ, member string
	id          uint64
	storage     uint64
}

// Builtin element enums can map an implicit member to a predefined
// numeric asset ID. Declaration order is not sufficient evidence. Ask
// the reviewed stock compiler for a batch of independent literal sites.
func probeElements(idx *ProjectIndex, bs *builtinSymbol, e *editorSnapshot) (map[string]enumValue, error) {
	validIdent := regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")
	requests := map[string]enumProbe{}
	modules := map[string]bool{"StdLibrary.fcc": true}
	for _, fi := range idx.Files {
		for _, chain := range fi.RefChains {
			dot := strings.LastIndexByte(chain, '.')
			if dot < 1 || !validIdent.MatchString(chain[dot+1:]) {
				continue
			}
			def, ok := bs.builtinEnum(fi, chain[:dot])
			typ, member := def.decl.Name, chain[dot+1:]
			if !ok || !validIdent.MatchString(typ) || def.decl.ElementType == "" || bs.EnumsByName[typ] == 0 {
				continue
			}
			lib := def.file
			if !filepath.IsLocal(lib) || filepath.Base(lib) != lib || !validIdent.MatchString(strings.TrimSuffix(lib, ".fcc")) {
				continue
			}
			for _, field := range def.decl.Members {
				if field.Name != member {
					continue
				}
				requests[typ+"."+member] = enumProbe{typ, member, bs.EnumsByName[typ], bs.TypesByName[def.decl.ElementType]}
				modules[lib] = true
				break
			}
		}
	}
	if len(requests) == 0 {
		return nil, nil
	}
	root, err := os.MkdirTemp("", "fcg-element-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	eg := filepath.Join(root, "EditorGen")
	if err = os.MkdirAll(eg, 0700); err != nil {
		return nil, err
	}
	for name, digest := range e.files {
		data, err := os.ReadFile(filepath.Join(e.directory, name))
		if err != nil || digestHex(data) != digest {
			return nil, fmt.Errorf("EditorGen changed before probing %s", name)
		}
		if err = os.WriteFile(filepath.Join(eg, name), data, 0600); err != nil {
			return nil, err
		}
	}
	const source = "ElementWitness.fcg"
	if err = os.Mkdir(filepath.Join(root, "Assets"), 0700); err != nil {
		return nil, err
	}
	var code strings.Builder
	libs := sortedKeys(modules)
	for i, lib := range libs {
		fmt.Fprintf(&code, "import %q as Module%d\n", lib, i)
	}
	code.WriteString("static graph ElementWitness {\n  func Resolve() {\n")
	keys := make([]string, 0, len(requests))
	for k := range requests {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for i, k := range keys {
		p := requests[k]
		fmt.Fprintf(&code, "    var witness%d %s = %s.%s\n", i, p.typ, p.typ, p.member)
	}
	code.WriteString("  }\n}\n")
	if err = os.WriteFile(filepath.Join(root, "Assets", source), []byte(code.String()), 0600); err != nil {
		return nil, err
	}
	cmd := exec.Command(e.profile.Exe, "-i", "Assets", "-o", "compiled", "-e", "EditorGen", "-s", "EditorGen/"+generation.EditorGenSymbolName, "-g", "-bnd", "-----------boundary-----------")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("stock element probe: %w: %s", err, bytes.TrimSpace(out))
	}
	graphID, err := e.blobID(source)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "compiled", graphID))
	if err != nil {
		return nil, err
	}
	graph := wire.DecodeMsg(wire.UnwrapBlob(data), "Graph")
	fns := wire.MsgList(graph, wire.GraphFieldFunctions)
	if len(fns) != 1 || wire.MsgStr(fns[0], 2) != "Resolve" {
		return nil, fmt.Errorf("invalid element probe function")
	}
	ops := wire.MsgList(fns[0], wire.FuncCallerFieldSubCallerData)
	if len(ops) != len(keys) {
		return nil, fmt.Errorf("incomplete element probe: %d/%d", len(ops), len(keys))
	}
	out := map[string]enumValue{}
	for i, op := range ops {
		k := keys[i]
		params := wire.MsgList(op, wire.FuncCallerFieldParams)
		pos := fmt.Sprintf("./Assets/%s:%d:8", source, len(libs)+3+i)
		known, _ := wire.MsgVar(op, wire.FuncCallerFieldType)
		if known != opDefLocalVar || len(params) != 3 || wire.MsgStr(params[0], wire.VarValueFieldStringValue) != pos {
			return nil, fmt.Errorf("unexpected probe operand for %s", k)
		}
		tid, _ := wire.MsgVar(params[2], wire.VarValueFieldInt64Value)
		request := requests[k]
		if tid == 0 || (tid != request.id && tid != request.storage) {
			return nil, fmt.Errorf("wrong probe type %d for %s", tid, k)
		}
		if n, ok := wire.MsgVar(params[1], wire.VarValueFieldIntValue); ok {
			out[k] = enumValue{name: request.member, integer: int64(n), localType: tid}
		} else if len(params[1].V[wire.VarValueFieldStringValue]) == 1 {
			out[k] = enumValue{name: request.member, isString: true, str: wire.MsgStr(params[1], wire.VarValueFieldStringValue), localType: tid}
		} else {
			return nil, fmt.Errorf("unproved probe value for %s", k)
		}
	}
	return out, nil
}
