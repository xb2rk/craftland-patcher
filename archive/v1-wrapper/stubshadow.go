package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// reprVarLocal renders a varint field for canonical comparison (dash when absent).
func reprVarLocal(m *Msg, f int) string {
	if v, ok := msgVar(m, f); ok {
		return u64s(v)
	}
	return "-"
}

// reprValsLocal renders a field occurrence list for canonical comparison.
func reprValsLocal(vals []any) string {
	parts := make([]string, 0, len(vals))
	for _, x := range vals {
		switch t := x.(type) {
		case uint64:
			parts = append(parts, u64s(t))
		case string:
			parts = append(parts, fmt.Sprintf("%q", t))
		case []uint64:
			sub := make([]string, len(t))
			for i, v := range t {
				sub[i] = u64s(v)
			}
			parts = append(parts, "["+strings.Join(sub, ",")+"]")
		case []byte:
			parts = append(parts, fmt.Sprintf("%d:%x", len(t), t))
		default:
			parts = append(parts, "?")
		}
	}
	return strings.Join(parts, ",")
}

// resolveTypeID maps a type ID to its name in this generation, falling back to a hash-prefixed numeric form.
func resolveTypeID(maps GenMaps, id uint64) string {
	if n, ok := maps.TypeByID[id]; ok {
		return n
	}
	return fmt.Sprintf("#%d", id)
}

// canonVarValueStr renders a VarValue in name space (IDs resolved) for cross-generation comparison.
func canonVarValueStr(v *Msg, maps GenMaps, enumsByName map[string]EnumInfo, propNames, eventNames map[uint64]string, enumCtx, replSpace string) string {
	if v == nil {
		return "nil"
	}
	nums := make([]int, 0, len(v.V))
	for n := range v.V {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	parts := []string{}
	for _, num := range nums {
		vals := v.V[num]
		name := ""
		if spec, ok := Schemas["VarValue"][num]; ok {
			name = spec.Name
		} else {
			name = fmt.Sprintf("f%d", num)
		}
		switch num {
		case varValueFieldIntValue:
			if enumCtx != "" {
				if ei, ok := enumsByName[enumCtx]; ok {
					items := make([]string, 0, len(vals))
					for _, x := range vals {
						if u, ok2 := x.(uint64); ok2 {
							if item, ok3 := ei.Rev[u]; ok3 {
								items = append(items, item)
							} else {
								items = append(items, "#"+u64s(u))
							}
						}
					}
					parts = append(parts, name+"="+strings.Join(items, ","))
					continue
				}
			}
			parts = append(parts, name+"="+reprValsLocal(vals))
		case varValueFieldInt64Value:
			items := make([]string, 0, len(vals))
			for _, x := range vals {
				u, ok := x.(uint64)
				if !ok {
					items = append(items, "?")
					continue
				}
				if replSpace == "prop" {
					if n2, exists := propNames[u]; exists {
						items = append(items, n2)
					} else {
						items = append(items, "#"+u64s(u))
					}
				} else if replSpace == "event" {
					if n2, exists := eventNames[u]; exists {
						items = append(items, n2)
					} else {
						items = append(items, "#"+u64s(u))
					}
				} else {
					items = append(items, u64s(u))
				}
			}
			parts = append(parts, name+"="+strings.Join(items, ","))
		case varValueFieldListValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*Msg); ok {
					sub = append(sub, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case varValueFieldFuncValue:
			var sub []string
			for _, x := range vals {
				if sm, ok := x.(*Msg); ok {
					sub = append(sub, canonFuncStr(sm, maps, enumsByName, propNames, eventNames))
				}
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		case varValueFieldMapValue:
			var sub []string
			for _, x := range vals {
				mv, ok := x.(*Msg)
				if !ok || mv == nil {
					continue
				}
				var ks, vs []string
				for _, e := range mv.V[mapValueFieldKeys] {
					if sm, ok2 := e.(*Msg); ok2 {
						ks = append(ks, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
					}
				}
				for _, e := range mv.V[mapValueFieldValues] {
					if sm, ok2 := e.(*Msg); ok2 {
						vs = append(vs, canonVarValueStr(sm, maps, enumsByName, propNames, eventNames, enumCtx, replSpace))
					}
				}
				sub = append(sub, "K["+strings.Join(ks, ";")+"]V["+strings.Join(vs, ";")+"]")
			}
			parts = append(parts, name+"["+strings.Join(sub, ";")+"]")
		default:
			parts = append(parts, name+"="+reprValsLocal(vals))
		}
	}
	return strings.Join(parts, ";")
}

// replSpaceOfFunc reports the field-17 ID space of a call: prop, event, or empty for literal/slot values.
func replSpaceOfFunc(f *Msg) string {
	nm := msgStr(f, funcCallerFieldName)
	if strings.Contains(nm, "ReplicationData") {
		return "prop"
	}
	if strings.Contains(nm, "DispatchEventToEntity") || strings.Contains(nm, "BroadcastCustomEvent") {
		return "event"
	}
	return ""
}

// canonFuncStr renders a FuncCaller canonically: normalised member IDs, resolved type names, recursed params.
func canonFuncStr(f *Msg, maps GenMaps, enumsByName map[string]EnumInfo, propNames, eventNames map[uint64]string) string {
	replSpace := replSpaceOfFunc(f)
	defs := msgList(f, funcCallerFieldDefParamInfos)
	var defStrs []string
	for _, d := range defs {
		tn := "-"
		if v, ok := msgVar(d, funcDefParamFieldType); ok {
			tn = resolveTypeID(maps, v)
		}
		on := "-"
		if v, ok := msgVar(d, funcDefParamFieldOutType); ok {
			on = resolveTypeID(maps, v)
		}
		defStrs = append(defStrs, reprVarLocal(d, funcDefParamFieldIsUpvalue)+"|"+tn+"|"+on)
	}
	var params []string
	for i, p := range msgList(f, funcCallerFieldParams) {
		ctx := ""
		if i < len(defs) {
			if dt, ok := msgVar(defs[i], funcDefParamFieldType); ok {
				tn := resolveTypeID(maps, dt)
				if _, isEnum := enumsByName[tn]; isEnum {
					ctx = tn
				}
			}
		}
		params = append(params, canonVarValueStr(p, maps, enumsByName, propNames, eventNames, ctx, replSpace))
	}
	var subs []string
	for _, s := range msgList(f, funcCallerFieldSubCallerData) {
		subs = append(subs, canonFuncStr(s, maps, enumsByName, propNames, eventNames))
	}
	typeName := "-"
	if v, ok := msgVar(f, funcCallerFieldType); ok {
		typeName = resolveTypeID(maps, v)
	}
	retName := "-"
	if v, ok := msgVar(f, funcCallerFieldReturnType); ok {
		retName = resolveTypeID(maps, v)
	}
	return fmt.Sprintf("F(%s|%s|T%s|R%s|U%s|D[%s]|P[%s]|S[%s])",
		normMemberID(msgStr(f, funcCallerFieldID)), msgStr(f, funcCallerFieldName), typeName, retName, reprVarLocal(f, funcCallerFieldUseUpvalue),
		strings.Join(defStrs, ","), strings.Join(params, ";"), strings.Join(subs, ";"))
}

// canonGraphStr renders a whole graph canonically (sorted lines) for equality checks.
func canonGraphStr(g *Msg, maps GenMaps, propNames, eventNames map[uint64]string) string {
	enumsByName, okE := enumIndexByName(maps)
	if !okE {
		enumsByName = map[string]EnumInfo{}
	}
	varLines := map[string]string{}
	for _, v := range msgList(g, graphFieldVariables) {
		tn := "-"
		ctx := ""
		if tid, ok := msgVar(v, varDefFieldTypeID); ok {
			tn = resolveTypeID(maps, tid)
			if _, isEnum := enumsByName[tn]; isEnum {
				ctx = tn
			}
		}
		valStr := "none"
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			valStr = canonVarValueStr(fv, maps, enumsByName, propNames, eventNames, ctx, "")
		}
		key := normMemberID(msgStr(v, varDefFieldID)) + "|" + msgStr(v, varDefFieldName)
		varLines[key] = tn + "=" + valStr
	}
	funcLines := map[string]string{}
	for _, f := range msgList(g, graphFieldFunctions) {
		key := normMemberID(msgStr(f, funcCallerFieldID)) + "|" + msgStr(f, funcCallerFieldName)
		funcLines[key] = canonFuncStr(f, maps, enumsByName, propNames, eventNames)
	}
	var ruleLines []string
	for _, r := range msgList(g, graphFieldRules) {
		eid, _ := msgVar(r, ruleFieldEventType)
		en := eventNames[eid]
		if en == "" {
			en = resolveTypeID(maps, eid)
		}
		cs := ""
		if caller := msgFirst(r, ruleFieldCallerData); caller != nil {
			cs = canonFuncStr(caller, maps, enumsByName, propNames, eventNames)
		}
		ruleLines = append(ruleLines, en+"|"+cs)
	}
	sort.Strings(ruleLines)
	varLinesKeys := make([]string, 0, len(varLines))
	for k := range varLines {
		varLinesKeys = append(varLinesKeys, k)
	}
	sort.Strings(varLinesKeys)
	funcLinesKeys := make([]string, 0, len(funcLines))
	for k := range funcLines {
		funcLinesKeys = append(funcLinesKeys, k)
	}
	sort.Strings(funcLinesKeys)
	var sb strings.Builder
	sb.WriteString("G|" + msgStr(g, graphFieldName) + nlStr)
	for _, k := range varLinesKeys {
		sb.WriteString("V " + k + "=" + varLines[k] + nlStr)
	}
	for _, k := range funcLinesKeys {
		sb.WriteString("F " + k + "=" + funcLines[k] + nlStr)
	}
	for _, l := range ruleLines {
		sb.WriteString("R " + l + nlStr)
	}
	return sb.String()
}

// stageAndCompileStub stages an isolated compile where every dependency
// graph except the changed ones is replaced by a signature-only stub, then
// runs the real compiler. The caller owns stubDir cleanup. On compile
// failure the returned buffers hold compiler output and err is non-nil.
func stageAndCompileStub(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, added []string) (string, string, []byte, []byte, float64, error) {
	ts := time.Now().UnixNano()
	stubDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-stub-%d-%d", os.Getppid(), ts))
	enumTypes := scanEnumTypes([]string{filepath.Join(cwd, assetsDirName), egenAbs})
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		cleanRel := strings.TrimPrefix(rel, "./")
		src := filepath.Join(cwd, filepath.FromSlash(cleanRel))
		dst := filepath.Join(stubDir, filepath.FromSlash(cleanRel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		data, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		if changedGIDSet[gid] || !strings.HasSuffix(strings.ToLower(cleanRel), ".fcg") {
			_ = os.WriteFile(dst, data, 0o644)
		} else {
			_ = os.WriteFile(dst, []byte(makeStubGen(string(data), enumTypes)), 0o644)
		}
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(stubDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			dst := filepath.Join(stubDir, rel)
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			if data, err2 := os.ReadFile(p); err2 == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
		return nil
	})
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(stubDir, librariesDirName))
	if data, err := os.ReadFile(filepath.Join(cwd, fcConfigName)); err == nil {
		_ = os.WriteFile(filepath.Join(stubDir, fcConfigName), data, 0o644)
	}
	stubEgen := filepath.Join(stubDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(egenAbs, stubEgen)
	created := prepRoot(stubDir, stubEgen)
	defer cleanRoot(created)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	cmd := exec.Command(realExePath(), isoArgs...)
	cmd.Dir = stubDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	t0 := time.Now()
	runErr := cmd.Run()
	sec := time.Since(t0).Seconds()
	stubCompiled := filepath.Join(stubDir, compiledDirName)
	if runErr != nil {
		return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, runErr
	}
	return stubCompiled, stubDir, outBuf.Bytes(), errBuf.Bytes(), sec, nil
}

// runStubShadow is a shadow-only stub-slicing probe: it recompiles the
// changed graphs against signature-only stubs for every dependency and
// records timing plus a canonical equivalence verdict in detail. It never
// influences the served output and never updates the iso cost stats.
func runStubShadow(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, isoCompiledDir, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, added []string, detail map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			detail["stubErr"] = fmt.Sprintf("panic %v", r)
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, cacheRoot, closure, changedGIDSet, g2p, added)
	defer os.RemoveAll(stubDir)
	detail["stubSec"] = round1(stubSec)
	if runErr != nil {
		detail["stubExit"] = 1
		detail["stubErr"] = truncateStr(string(errBuf)+string(outBuf), 200)
		return
	}
	detail["stubExit"] = 0
	mapsI := genMaps(isoCompiledDir)
	mapsS := genMaps(stubCompiled)
	propI := propNameIndex(isoCompiledDir)
	propS := propNameIndex(stubCompiled)
	evI := eventIndexByID(isoCompiledDir)
	evS := eventIndexByID(stubCompiled)
	allEqual := true
	for _, rel := range append(append([]string{}, modified...), added...) {
		pi := findBlobKind(isoCompiledDir, rel, false)
		ps := findBlobKind(stubCompiled, rel, false)
		if pi == "" || ps == "" {
			allEqual = false
			detail["stubDiff"] = rel + " blob missing"
			break
		}
		gi := decodeMsg(unwrapBlob(readFileBytes(pi)), "Graph")
		gs := decodeMsg(unwrapBlob(readFileBytes(ps)), "Graph")
		ci := canonGraphStr(gi, mapsI, propI, evI)
		cs := canonGraphStr(gs, mapsS, propS, evS)
		if ci != cs {
			allEqual = false
			detail["stubDiff"] = rel + " canon mismatch"
			break
		}
	}
	detail["stubCanon"] = allEqual
}

// tryStubServeAttempt runs the stub-isolated compile as the primary iso
// source and feeds its output through the same merge gates as the full
// iso path. Any failure returns ok=false and the caller falls back to the
// full isolated compile. Stub samples never update the iso cost stats.
func tryStubServeAttempt(cwd string, vals map[string]string, hasFlags map[string]bool, egenAbs, cacheRoot string, closure, changedGIDSet map[string]bool, g2p map[string]string, modified, changedGIDs, added []string, prevDir string, prevManifest map[string]any, detail map[string]any) (mergedDir string, outB, errB []byte, verdict string, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			detail["stubServeErr"] = fmt.Sprintf("panic %v", r)
			mergedDir, outB, errB, verdict, ok = "", nil, nil, "", false
		}
	}()
	stubCompiled, stubDir, outBuf, errBuf, stubSec, runErr := stageAndCompileStub(cwd, vals, hasFlags, egenAbs, cacheRoot, closure, changedGIDSet, g2p, added)
	defer os.RemoveAll(stubDir)
	detail["stubSec"] = round1(stubSec)
	if runErr != nil {
		detail["stubServeErr"] = truncateStr(string(errBuf)+string(outBuf), 200)
		return "", nil, nil, "", false
	}
	isoManifestS, err2 := loadManifest(filepath.Join(stubCompiled, scriptManifestName))
	if err2 != nil {
		detail["stubServeErr"] = "stub manifest load failed"
		return "", nil, nil, "", false
	}
	if pb, err3 := os.ReadFile(filepath.Join(prevDir, compiledDirName, stringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(stubCompiled, stringCollectionName))
		if err4 != nil || !bytes.Equal(ib, pb) {
			detail["stubServeErr"] = "stringcollection mismatch"
			return "", nil, nil, "", false
		}
	}
	detail2 := make(map[string]any, len(detail))
	for k, v := range detail {
		detail2[k] = v
	}
	mDir, o3, e3, verdict3, _ := mergeFromIso(stubCompiled, isoManifestS, prevDir, egenAbs, prevManifest, g2p, changedGIDSet, modified, changedGIDs, added, cacheRoot, outBuf, errBuf, detail2)
	if mDir == "" {
		detail["stubAttemptVerdict"] = verdict3
		if us, ok := detail2["unmappedSample"]; ok {
			detail["stubUnmappedSample"] = us
		}
		if pm, ok := detail2["pairMismatch"]; ok {
			detail["stubPairMismatch"] = pm
		}
		return "", nil, nil, "", false
	}
	for k, v := range detail2 {
		detail[k] = v
	}
	detail["stubServe"] = true
	detail["stubSec"] = round1(stubSec)
	return mDir, o3, e3, verdict3, true
}

// stubServeEnabled reports whether the stub-isolated compile is the
// primary merge path. Enabled by default; set FCC_STUB_SERVE=0 to fall
// back to full isolated compiles only.
func stubServeEnabled() bool {
	return os.Getenv(envStubServe) != "0"
}
