package wrapper

import (
	"bytes"

	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A body edit may introduce a built-in overload not present in the old
// graph. Require an independent witness in the same compiler generation.
// A return of -2 is the compiler sentinel on void calls. Never use it as a scalar.
func builtinCall(ctx *generationContext, f *Msg) (uint64, string) {
	id, _ := msgVar(f, funcCallerFieldType)
	name := msgStr(f, funcCallerFieldName)
	if id == 0 || !ctx.reservedID(id) || !strings.HasPrefix(name, "Invoke ") || ctx.roleOf(f).Space != "" {
		return 0, ""
	}
	ret, _ := msgVar(f, funcCallerFieldReturnType)
	params := msgPacked(f, funcCallerFieldParamTypes)
	arity := len(msgList(f, funcCallerFieldParams))
	typeName := func(id uint64) string {
		if id == ^uint64(1) {
			return "void"
		}
		return ctx.scalarNames()[id]
	}
	result := typeName(ret)
	if result == "" {
		return 0, ""
	}
	resolved := make([]string, len(params))
	for i, p := range params {
		resolved[i] = typeName(p)
		if resolved[i] == "" {
			return 0, ""
		}
	}
	// A declaration and its emitted call are different pieces of evidence.
	// Keep both shapes: an object parameter can accept a string expression.
	var declarationKey string
	if c := processGeneration.Load(); c != nil {
		a, ok := c.registry.APIs[apiKey(id, strings.TrimPrefix(name, "Invoke "))]
		if !ok || a.Name == "" {
			return 0, ""
		}
		var matches []declaration
		for _, d := range a.Signatures {
			if len(d.Params) != arity {
				continue
			}
			if d.Return != "" && d.Return != result || d.Return == "" && result != "void" {
				continue
			}
			matches = append(matches, d)
		}
		if len(matches) != 1 {
			return 0, ""
		}
		declarationKey = jsonDigest(matches[0])
	}
	return id, fmt.Sprintf("%s|%s|%q|%d|%s", name, result, resolved, arity, declarationKey)
}

func seedBuiltinCalls(ch changedInfo, dir string, plan *remapPlan) error {
	ctx := processGeneration.Load()
	flat := plan.ids
	local := ch.bodyPairs["sigtype"]
	need := map[uint64]map[string]bool{}

	returns := map[uint64]map[uint64]bool{}
	scanGraphIDs(ctx, ch.isoG, nil, nil, nil, func(f *Msg) {
		id, s := builtinCall(ctx, f)
		if id == 0 {
			return
		}
		ret, _ := msgVar(f, funcCallerFieldReturnType)
		known := ctx != nil
		if ret == ^uint64(1) && !known {
			return
		}
		if known && ret != 0 && ctx.scalarNames()[ret] != "" && ch.bodyPairs["rtype"][ret] == 0 {
			if returns[id] == nil {
				returns[id] = map[uint64]bool{}
			}
			returns[id][ret] = true
		} else if local[id] != 0 {
			return
		}
		if v, ok := flat["sigtype"][id]; ok && v != id {
			return
		}
		if need[id] == nil {
			need[id] = map[string]bool{}
		}
		need[id][s] = true
	})
	if len(need) == 0 {
		return nil
	}
	m, err := loadManifest(filepath.Join(dir, scriptManifestName))
	if err != nil {
		return nil
	}
	names := map[string]bool{}
	for _, sigs := range need {
		for s := range sigs {
			names[strings.SplitN(s, "|", 2)[0]] = true
		}
	}
	for gid, rel := range graphID2Path(m) {
		if !strings.HasSuffix(rel, ".fcg") {
			continue
		}
		if !filepath.IsLocal(gid) || filepath.Base(gid) != gid {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(dir, gid))
		if err != nil {
			return nil
		}
		match := false
		for name := range names {
			if bytes.Contains(b, []byte(name)) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		g := decodeMsg(unwrapBlob(b), "Graph")
		if g == nil {
			return nil
		}
		scanGraphIDs(ctx, g, nil, nil, nil, func(f *Msg) {
			raw, _ := msgVar(f, funcCallerFieldType)
			if need[raw] == nil {
				return
			}
			id, s := builtinCall(ctx, f)
			if _, ok := need[id][s]; ok {
				need[id][s] = false
			}
		})
	}
	for id, sigs := range need {
		complete := true
		for _, missing := range sigs {
			if missing {
				complete = false
			}
		}
		for src, dst := range flat["sigtype"] {
			if src != id && dst == id {
				complete = false
			}
		}
		if complete {
			if val, ok := local[id]; ok && val != id {
				continue
			}
			for r := range returns[id] {
				if dst, ok := flat["rtype"][r]; ok && dst != r {
					continue
				}
				conflict := false
				for src, dst := range flat["rtype"] {
					if dst == r && src != r {
						conflict = true
					}
				}
				if conflict {
					continue
				}
				if _, ok := ch.bodyPairs["rtype"][r]; ok {
					continue
				}
				if err := plan.add("rtype", r, r, ch.rel+" builtin return witness"); err != nil {
					return err
				}
				if ch.bodyPairs["rtype"] == nil {
					ch.bodyPairs["rtype"] = map[uint64]uint64{}
				}
				ch.bodyPairs["rtype"][r] = r
			}
			if local == nil {
				local = map[uint64]uint64{}
				ch.bodyPairs["sigtype"] = local
			}
			if err := plan.add("sigtype", id, id, ch.rel+" builtin call witness"); err != nil {
				return err
			}
			local[id] = id
		}
	}
	return nil
}
