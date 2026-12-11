package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// merge: previous-space merge-serve orchestration — tryMergeServe
// (pre-gates P1-P10, stub attempt, isolated compile) and mergeFromIso
// (post gates, manifest rewrite). Ported from fccompile-wrapper/serve.go
// (v1) per docs/audits/v2-wrapper-design.md section 1.1 (mergeiso.go
// role; named merge.go here alongside graphpair.go/stubserve.go) and
// section 2.2 (P-MERGE-PRE / P-ISO / P-MERGE-POST). Gate order, verdict
// strings and detail-map fields are v1's exactly. Adaptations vs v1:
// the real compiler path is an explicit parameter (the single
// resolveRealExe result, design 1.3) instead of v1's realExePath()
// re-resolution; helpers v2 already owns (loadManifest, truncateStr,
// prepRoot/cleanRoot, copyTreeDir, registrationRemapPair,
// compilerHashOKForDir, regInputOK) are reused, not duplicated. Map
// iteration in the manifest phase intentionally keeps v1's order
// (design 2.3.1 sorting deferred: port, not redesign).

// manifestSD returns the ScriptDepend section of a manifest map, or nil.
func manifestSD(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	if v, ok := m["ScriptDepend"].(map[string]any); ok {
		return v
	}
	return nil
}

// graphID2Path inverts the manifest GraphID2Path section to gid -> path.
func graphID2Path(m map[string]any) map[string]string {
	out := map[string]string{}
	if raw, ok := m["GraphID2Path"].(map[string]any); ok {
		for k, v := range raw {
			if s, ok2 := v.(string); ok2 {
				out[k] = s
			}
		}
	}
	return out
}

// importedGIDs returns prev-manifest graph IDs that a (possibly new) source
// file imports, resolving import paths relative to the importing file.
func importedGIDs(cwd, rel string, path2gid map[string]string) []string {
	data, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	clean := stripComments(string(data))
	dir := ""
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		dir = rel[:i]
	}
	var out []string
	for _, line := range strings.Split(clean, nlStr) {
		t := strings.TrimLeft(line, string([]byte{32, 9, 13}))
		if !strings.HasPrefix(t, "import") {
			continue
		}
		rest := t[len("import"):]
		if rest != "" && !isSpaceByte(rest[0]) && rest[0] != 34 {
			continue
		}
		q1 := strings.IndexByte(rest, 34)
		if q1 < 0 {
			continue
		}
		rel2 := rest[q1+1:]
		q2 := strings.IndexByte(rel2, 34)
		if q2 < 0 {
			continue
		}
		imp := rel2[:q2]
		cand := imp
		if dir != "" {
			cand = dir + "/" + imp
		}
		var parts []string
		for _, seg := range strings.Split(cand, "/") {
			if seg == "." || seg == "" {
				continue
			}
			if seg == ".." {
				if len(parts) > 0 {
					parts = parts[:len(parts)-1]
				}
				continue
			}
			parts = append(parts, seg)
		}
		norm := strings.Join(parts, "/")
		if gid, ok := path2gid["./"+norm]; ok {
			out = append(out, gid)
		} else if gid, ok := path2gid[norm]; ok {
			out = append(out, gid)
		} else if gid, ok := path2gid["./"+assetsDirName+"/"+norm]; ok {
			out = append(out, gid)
		}
	}
	return out
}

// closureBFS returns the transitive closure of starts over the
// manifest's ScriptDepend[gid].Scripts edges (graph IDs this graph
// depends on). Unknown IDs (no ScriptDepend entry) are included as
// leaves. Despite the name the walk is stack-based DFS; only the
// resulting set is used, so traversal order does not matter.
func closureBFS(manifest map[string]any, starts []string) map[string]bool {
	sd := manifestSD(manifest)
	seen := map[string]bool{}
	stack := append([]string{}, starts...)
	for len(stack) > 0 {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[g] {
			continue
		}
		seen[g] = true
		entry, _ := sd[g].(map[string]any)
		if entry == nil {
			continue
		}
		if scripts, ok := entry["Scripts"].([]any); ok {
			for _, s := range scripts {
				if ss, ok2 := s.(string); ok2 && !seen[ss] {
					stack = append(stack, ss)
				}
			}
		}
	}
	return seen
}

// setsEqualAny compares two JSON arrays as sets; duplicates are NOT distinguished (see REFACTOR-NOTES).
func setsEqualAny(a, b any) bool {
	la, _ := a.([]any)
	lb, _ := b.([]any)
	if len(la) != len(lb) {
		return false
	}
	set := map[string]bool{}
	for _, x := range la {
		if s, ok := x.(string); ok {
			set[s] = true
		}
	}
	for _, x := range lb {
		if s, ok := x.(string); !ok || !set[s] {
			return false
		}
	}
	return true
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// findBlobKind locates a compiled blob by its decoded source path.
// assembly=true matches .fccb files, false matches graph blobs.
func findBlobKind(dir, rel string, assembly bool) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, extFCCB) != assembly {
			continue
		}
		s := strings.TrimSuffix(name, extFCCB)
		for len(s)%4 != 0 {
			s += "="
		}
		dec, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			continue
		}
		ds := string(dec)
		// Blob filenames carry a constant non-base64 prefix before the
		// base64-encoded path; anchor on the ./ component.
		if i := strings.Index(ds, "./"); i >= 0 {
			ds = ds[i:]
		}
		if ds == "./"+rel || ds == rel {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

// hasUnknownFields reports whether any decoded message in the tree carries schema-less fields.
func hasUnknownFields(m *Msg) bool {
	if m == nil {
		return false
	}
	if len(m.U) > 0 {
		return true
	}
	for _, vals := range m.V {
		for _, v := range vals {
			if sub, ok := v.(*Msg); ok && hasUnknownFields(sub) {
				return true
			}
		}
	}
	return false
}

// ---------- canonical assembly comparison (by names, ID-free) ----------

// enumIndexByName indexes one generation's enums by name. Duplicate
// enum names make the index unusable (ok=false): name-based pairing
// across generations would be ambiguous, so callers fall back.
func enumIndexByName(gm GenMaps) (map[string]EnumInfo, bool) {
	out := map[string]EnumInfo{}
	for _, info := range gm.EnumByTID {
		if _, exists := out[info.Name]; exists {
			return nil, false
		}
		out[info.Name] = info
	}
	return out, true
}

// propNameIndex maps component property IDs to Comp.Prop names for one
// compiled generation, resolved per assembly file (comp names from that
// file's TypeMap, prop names from its CmpProps, joined via TypeComp).
// Used for the paired-walk pair gates and the field-17 space check.
func propNameIndex(compiledDir string) map[uint64]string {
	out := map[uint64]string{}
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), extFCCB) {
			continue
		}
		asm := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(compiledDir, e.Name()))), "Assembly")
		tt := msgFirst(asm, assemblyFieldCustomTypeMap)
		if tt == nil {
			continue
		}
		props := map[uint64]string{}
		for _, pr := range msgList(tt, typeTreeFieldCmpProps) {
			if id, ok := msgVar(pr, typePropFieldID); ok {
				if nm := msgStr(pr, typePropFieldName); nm != "" {
					props[id] = nm
				}
			}
		}
		compName := map[uint64]string{}
		for _, t := range msgList(tt, typeTreeFieldTypeMap) {
			if id, ok := msgVar(t, ugcTypeFieldID); ok {
				if nm := msgStr(t, ugcTypeFieldName); nm != "" {
					compName[id] = nm
				}
			}
		}
		for _, c := range msgList(tt, typeTreeFieldComponents) {
			cid, ok := msgVar(c, typeCompFieldID)
			if !ok {
				continue
			}
			cn, exists := compName[cid]
			if !exists {
				cn = fmt.Sprintf("#%d", cid)
			}
			for _, pid := range msgPacked(c, typeCompFieldProps) {
				if pn, ok2 := props[pid]; ok2 {
					out[pid] = cn + "." + pn
				}
			}
		}
	}
	return out
}

// propIndexByID maps component property IDs to bare property names for
// one compiled generation. Used only for manifest PartialPropItems
// remapping, where the component part is carried by the map key.
func propIndexByID(compiledDir string) map[uint64]string {
	out := map[uint64]string{}
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), extFCCB) {
			continue
		}
		asm := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(compiledDir, e.Name()))), "Assembly")
		tt := msgFirst(asm, assemblyFieldCustomTypeMap)
		if tt == nil {
			continue
		}
		for _, pr := range msgList(tt, typeTreeFieldCmpProps) {
			if id, ok := msgVar(pr, typePropFieldID); ok {
				out[id] = msgStr(pr, typePropFieldName)
			}
		}
	}
	return out
}

// eventIndexByID maps custom event definition IDs to names for one
// compiled generation (from contract assemblies).
func eventIndexByID(compiledDir string) map[uint64]string {
	out := map[uint64]string{}
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), extFCCB) {
			continue
		}
		asm := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(compiledDir, e.Name()))), "Assembly")
		for _, ev := range msgList(asm, assemblyFieldCustomEventData) {
			if id, ok := msgVar(ev, customEventFieldID); ok {
				out[id] = msgStr(ev, customEventFieldName)
			}
		}
	}
	return out
}

// tryMergeServe attempts the previous-space incremental merge: the previous
// snapshot's compiled output is served byte-identical except for the graphs
// of modified files, which are recompiled in isolation and remapped from the
// isolated generation's ID space into the snapshot's ID space via paired
// walks. The caller restores the snapshot's editorGen so registration IDs
// stay in the same space. Any doubt -> fallback to a full compile.
func tryMergeServe(cwd string, vals map[string]string, hasFlags map[string]bool, outAbs, egenAbs, prevDir, realExe string, prevHashes, hashes map[string]string) (string, []byte, []byte, string, map[string]any) {
	detail := map[string]any{}
	modified, added, deleted := diffHashes(hashes, prevHashes)
	// Script .meta sidecars do not affect compiler output; ignore them
	// for merge eligibility (a .meta-only change falls back below).
	keepNonMeta := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, rel := range list {
			if strings.HasSuffix(strings.ToLower(rel), ".meta") {
				continue
			}
			out = append(out, rel)
		}
		return out
	}
	modified = keepNonMeta(modified)
	added = keepNonMeta(added)
	deleted = keepNonMeta(deleted)
	detail["changed"] = modified
	detail["added"] = added
	if !compilerHashOKForDir(prevDir, realExe) {
		return "", nil, nil, verdictFallbackCompilerChanged, detail
	}
	if !regInputOK(prevDir, cwd, egenAbs) {
		return "", nil, nil, verdictFallbackRegistrationChanged, detail
	}
	if len(deleted) > 0 {
		return "", nil, nil, verdictFallbackAddedDeleted, detail
	}
	for _, a := range added {
		if !strings.HasSuffix(a, ".fcg") {
			return "", nil, nil, verdictFallbackAddedContract, detail
		}
	}
	if len(modified) == 0 && len(added) == 0 {
		return "", nil, nil, verdictFallbackNoChange, detail
	}
	for _, c := range modified {
		if strings.HasSuffix(c, ".fcc") || strings.HasSuffix(c, ".fcgt") {
			continue
		}
		if !strings.HasSuffix(c, ".fcg") {
			return "", nil, nil, verdictFallbackContractOrDelete, detail
		}
	}
	// Contract files (.fcc/.fcgt): allow only edits that are no-ops after
	// comment stripping and whitespace normalization, recorded in the
	// snapshot at store time. Anything else must go through a full
	// compile because contract defaults are embedded into consumer
	// graphs at compile time.
	{
		prevNorm := loadContractNorm(prevDir)
		for _, rel := range modified {
			if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
				curHash := normalizedContractHash(cwd, rel)
				if curHash == "" || prevNorm[rel] != curHash {
					detail["contractFile"] = rel
					return "", nil, nil, verdictFallbackAssemblyChanged, detail
				}
			}
		}
	}
	if hasFlags["-m"] || hasFlags["-k"] || hasFlags["-beta"] || hasFlags["-c"] {
		return "", nil, nil, verdictFallbackSpecialMode, detail
	}
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	prevManifest, err := loadManifest(filepath.Join(prevCompiled, scriptManifestName))
	if err != nil {
		return "", nil, nil, verdictFallbackManifestLoad, detail
	}
	g2p := graphID2Path(prevManifest)
	path2gid := map[string]string{}
	for gid, p := range g2p {
		path2gid[p] = gid
	}
	changedGIDs := []string{}
	changedGIDSet := map[string]bool{}
	for _, rel := range modified {
		gid := path2gid["./"+rel]
		if gid == "" {
			if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
				continue
			}
			return "", nil, nil, verdictFallbackChangedNotInPrevManifest, detail
		}
		changedGIDs = append(changedGIDs, gid)
		changedGIDSet[gid] = true
	}
	seeds := append([]string{}, changedGIDs...)
	for _, rel := range added {
		seeds = append(seeds, importedGIDs(cwd, rel, path2gid)...)
	}
	closure := closureBFS(prevManifest, seeds)
	detail["closureGraphs"] = len(closure)
	cacheRoot := filepath.Dir(prevDir)
	if stubServeEnabled() {
		if mergedDirS, outS, errS, verdictS, okS := tryStubServeAttempt(cwd, vals, hasFlags, egenAbs, realExe, cacheRoot, closure, changedGIDSet, g2p, modified, changedGIDs, added, prevDir, prevManifest, detail); okS {
			return mergedDirS, outS, errS, verdictS, detail
		}
		if v, _ := detail["stubAttemptVerdict"].(string); v != "" {
			semantic := false
			switch v {
			case verdictFallbackInterfaceChanged, verdictFallbackUnknownField, verdictFallbackConflicts, verdictFallbackPairUnstable, verdictFallbackPairNameMismatch, verdictFallbackEnumMissing, verdictFallbackEnumPairMismatch, verdictFallbackUnmapped, verdictFallbackAssemblyChanged:
				semantic = true
			}
			if strings.HasPrefix(v, "fallback-manifest-") || strings.HasPrefix(v, "fallback-transform-") {
				semantic = true
			}
			if semantic {
				detail["stubSkipFullIso"] = true
				return "", nil, nil, v, detail
			}
		}
		if se, _ := detail["stubServeErr"].(string); se != "" {
			skip := strings.Contains(se, "does not exist")
			if !skip {
				for _, rel := range append(append([]string{}, modified...), added...) {
					if strings.Contains(se, rel) {
						skip = true
						break
					}
				}
			}
			if skip {
				detail["stubSkipFullIso"] = true
				return "", nil, nil, verdictFallbackIsolatedFailed, detail
			}
		}
	}
	ts := time.Now().UnixNano()
	isoDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-iso-%d-%d", os.Getppid(), ts))
	defer os.RemoveAll(isoDir)
	for gid := range closure {
		rel := g2p[gid]
		if rel == "" {
			continue
		}
		src := filepath.Join(cwd, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
		dst := filepath.Join(isoDir, filepath.FromSlash(strings.TrimPrefix(rel, "./")))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
	for _, rel := range added {
		src := filepath.Join(cwd, filepath.FromSlash(rel))
		dst := filepath.Join(isoDir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if data, err2 := os.ReadFile(src); err2 == nil {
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
			dst := filepath.Join(isoDir, rel)
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			if data, err2 := os.ReadFile(p); err2 == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
		return nil
	})
	// The compiler reads project-root inputs (Libraries, fcconfig.json) in a
	// full compile; mirror them into the isolated staging dir.
	_ = copyTreeDir(filepath.Join(cwd, librariesDirName), filepath.Join(isoDir, librariesDirName))
	if data, err2 := os.ReadFile(filepath.Join(cwd, fcConfigName)); err2 == nil {
		_ = os.WriteFile(filepath.Join(isoDir, fcConfigName), data, 0o644)
	}
	isoEgen := filepath.Join(isoDir, "Temp", "UGCLanguage", editorGenDirName)
	_ = copyTreeDir(egenAbs, isoEgen)
	created := prepRoot(isoDir, isoEgen)
	bnd := vals["-bnd"]
	if bnd == "" {
		bnd = defaultBoundary
	}
	isoArgs := []string{"-i", assetsDirName, "-o", compiledDirName, "-e", "Temp/UGCLanguage/" + editorGenDirName, "-s", "Temp/UGCLanguage/" + editorGenDirName + "/" + editorGenSymbolName, "-g", "-bnd", bnd}
	if hasFlags["-d"] {
		isoArgs = append(isoArgs, "-d")
	}
	t0 := time.Now()
	cmd := exec.Command(realExe, isoArgs...)
	cmd.Dir = isoDir
	var isoOut, isoErr bytes.Buffer
	cmd.Stdout = &isoOut
	cmd.Stderr = &isoErr
	runErr := cmd.Run()
	isoSec := time.Since(t0).Seconds()
	cleanRoot(created)
	detail["isoSec"] = round1(isoSec)
	if runErr != nil {
		detail["isoErr"] = truncateStr(isoErr.String()+isoOut.String(), 300)
		return "", nil, nil, verdictFallbackIsolatedFailed, detail
	}
	if os.Getenv(envStubShadow) == "1" {
		runStubShadow(cwd, vals, hasFlags, egenAbs, filepath.Join(isoDir, compiledDirName), realExe, cacheRoot, closure, changedGIDSet, g2p, modified, added, detail)
	}
	isoCompiled := filepath.Join(isoDir, compiledDirName)
	isoManifest, err2 := loadManifest(filepath.Join(isoCompiled, scriptManifestName))
	if err2 != nil {
		return "", nil, nil, verdictFallbackIsoManifestLoad, detail
	}
	if pb, err3 := os.ReadFile(filepath.Join(prevCompiled, stringCollectionName)); err3 == nil {
		ib, err4 := os.ReadFile(filepath.Join(isoCompiled, stringCollectionName))
		if err4 != nil || !bytes.Equal(ib, pb) {
			return "", nil, nil, verdictFallbackStringCollection, detail
		}
	}
	return mergeFromIso(isoCompiled, isoManifest, prevDir, egenAbs, prevManifest, g2p, changedGIDSet, modified, changedGIDs, added, cacheRoot, isoOut.Bytes(), isoErr.Bytes(), detail)
}

// collectGraphSpaceIDs gathers generation-local ID values used by a graph
// per position space, for seeding identity/name maps when transforming a
// newly added graph that has no previous counterpart.
func collectGraphSpaceIDs(g *Msg, sets map[string]map[uint64]bool, isoPropByID, isoEventByID map[uint64]string) {
	add := func(space string, id uint64) {
		if sets[space] == nil {
			sets[space] = map[uint64]bool{}
		}
		sets[space][id] = true
	}
	addAll := func(space string, m *Msg, field int) {
		for _, x := range m.V[field] {
			if u, ok := x.(uint64); ok {
				add(space, u)
			}
			if lst, ok := x.([]uint64); ok {
				for _, u := range lst {
					add(space, u)
				}
			}
		}
	}
	var walkVV func(v *Msg)
	var walkFunc func(f *Msg)
	walkVV = func(v *Msg) {
		if v == nil {
			return
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			walkVV(x)
		}
		for _, x := range msgList(v, varValueFieldFuncValue) {
			walkFunc(x)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				walkVV(x)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				walkVV(x)
			}
		}
	}
	var collect17 func(v *Msg, space string, idx map[uint64]string)
	collect17 = func(v *Msg, space string, idx map[uint64]string) {
		if v == nil {
			return
		}
		for _, x := range v.V[varValueFieldInt64Value] {
			if u, ok := x.(uint64); ok {
				if _, known := idx[u]; known {
					add(space, u)
				}
			}
		}
		for _, x := range msgList(v, varValueFieldListValue) {
			collect17(x, space, idx)
		}
		if mv := msgFirst(v, varValueFieldMapValue); mv != nil {
			for _, x := range msgList(mv, mapValueFieldKeys) {
				collect17(x, space, idx)
			}
			for _, x := range msgList(mv, mapValueFieldValues) {
				collect17(x, space, idx)
			}
		}
	}
	walkFunc = func(f *Msg) {
		if f == nil {
			return
		}
		addAll("sigtype", f, funcCallerFieldType)
		addAll("rtype", f, funcCallerFieldReturnType)
		for _, x := range msgPacked(f, funcCallerFieldParamTypes) {
			add("defparam", x)
		}
		for _, d := range msgList(f, funcCallerFieldDefParamInfos) {
			addAll("defparam", d, funcDefParamFieldType)
			addAll("defparam", d, funcDefParamFieldOutType)
		}
		rs := replSpaceOfFunc(f)
		if rs == "prop" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "prop", isoPropByID)
			}
		} else if rs == "event" {
			for _, p2 := range msgList(f, funcCallerFieldParams) {
				collect17(p2, "event", isoEventByID)
			}
		}
		for _, p2 := range msgList(f, funcCallerFieldParams) {
			walkVV(p2)
		}
		for _, s2 := range msgList(f, funcCallerFieldSubCallerData) {
			walkFunc(s2)
		}
	}
	for _, r := range msgList(g, graphFieldRules) {
		addAll("event", r, ruleFieldEventType)
		if c := msgFirst(r, ruleFieldCallerData); c != nil {
			walkFunc(c)
		}
	}
	for _, v := range msgList(g, graphFieldVariables) {
		addAll("vartype", v, varDefFieldTypeID)
		if fv := msgFirst(v, varDefFieldValue); fv != nil {
			walkVV(fv)
		}
	}
	for _, f := range msgList(g, graphFieldFunctions) {
		walkFunc(f)
	}
}

// mergeFromIso is the core prev-space merge: paired walks, gates, ID remapping and manifest rewrite; any doubt returns a fallback verdict.
func mergeFromIso(isoCompiled string, isoManifest map[string]any, prevDir string, egenAbs string, prevManifest map[string]any, g2p map[string]string, changedGIDSet map[string]bool, modified, changedGIDs, added []string, cacheRoot string, isoOut, isoErr []byte, detail map[string]any) (string, []byte, []byte, string, map[string]any) {
	prevCompiled := filepath.Join(prevDir, compiledDirName)
	oldRegID, newRegID, regRemap, regBlocked := registrationRemapPair(filepath.Join(prevDir, editorGenDirName), egenAbs)
	if regBlocked {
		return "", nil, nil, verdictFallbackRegistrationIDLength, detail
	}
	ts := time.Now().UnixNano()
	mergedDir := filepath.Join(cacheRoot, fmt.Sprintf("shadow-merged-%d-%d", os.Getppid(), ts))
	mapsI := genMaps(isoCompiled)
	mapsP := genMaps(prevCompiled)
	isoPropNames := propNameIndex(isoCompiled)
	prevPropNames := propNameIndex(prevCompiled)
	isoEventByID := eventIndexByID(isoCompiled)
	prevEventByID := eventIndexByID(prevCompiled)
	enumsI, enumsIOk := enumIndexByName(mapsI)
	enumsP, enumsPOk := enumIndexByName(mapsP)
	if !enumsIOk || !enumsPOk {
		return "", nil, nil, verdictFallbackEnumIndex, detail
	}
	// Paired walks over changed files: interface + assembly gates, ID pairs.
	globalPairs := map[string]map[uint64]map[uint64]bool{}
	globalPrevVals := map[string]map[uint64]bool{}
	type changedInfo struct {
		rel     string
		isoG    *Msg
		isoPath string
	}
	var changed []changedInfo
	for _, rel := range modified {
		if strings.HasSuffix(rel, ".fcc") || strings.HasSuffix(rel, ".fcgt") {
			// Already validated by the normalized-text gate in tryMergeServe:
			// semantically unchanged contracts keep the snapshot assembly.
			continue
		}
		pg := findBlobKind(isoCompiled, rel, false)
		pp := findBlobKind(prevCompiled, rel, false)
		if pg == "" || pp == "" {
			return "", nil, nil, verdictFallbackBlobMissing, detail
		}
		gi := decodeMsg(unwrapBlob(readFileBytes(pg)), "Graph")
		ga := decodeMsg(unwrapBlob(readFileBytes(pp)), "Graph")
		if !interfaceSetsEqual(gi, ga) {
			return "", nil, nil, verdictFallbackInterfaceChanged, detail
		}
		if hasUnknownFields(gi) {
			return "", nil, nil, verdictFallbackUnknownField, detail
		}
		pairs, prevVals, conflicts := collectPairs(gi, ga, mapsI, isoPropNames, isoEventByID)
		if len(conflicts) > 0 {
			detail["conflicts"] = truncateStr(fmt.Sprint(conflicts[:minInt(3, len(conflicts))]), 300)
			return "", nil, nil, verdictFallbackConflicts, detail
		}
		for sp, m := range pairs {
			if globalPairs[sp] == nil {
				globalPairs[sp] = map[uint64]map[uint64]bool{}
			}
			for iv, fvs := range m {
				if globalPairs[sp][iv] == nil {
					globalPairs[sp][iv] = map[uint64]bool{}
				}
				for fv := range fvs {
					globalPairs[sp][iv][fv] = true
				}
				if len(globalPairs[sp][iv]) > 1 {
					return "", nil, nil, verdictFallbackConflicts, detail
				}
			}
		}
		for sp, set := range prevVals {
			if globalPrevVals[sp] == nil {
				globalPrevVals[sp] = map[uint64]bool{}
			}
			for v := range set {
				globalPrevVals[sp][v] = true
			}
		}
		changed = append(changed, changedInfo{rel: rel, isoG: gi, isoPath: pg})
	}
	// Per-space pair gates. The double-compile experiment proved the small
	// registries (VarDef.TypeID, DefParam types, Func.Type, and the small
	// ranges of ReturnType/EventType) are stable across generations, so a
	// non-identity pair there means the declaration itself changed.
	// Custom (>= 100000) return/event type IDs drift per generation and
	// must keep the same resolved name.
	for _, sp := range []string{"sigtype", "vartype", "defparam"} {
		for iv, fvs := range globalPairs[sp] {
			for fv := range fvs {
				detail["pairMismatch"] = fmt.Sprintf("%s iso %d -> prev %d", sp, iv, fv)
				return "", nil, nil, verdictFallbackPairUnstable, detail
			}
		}
	}
	for iv, fvs := range globalPairs["rtype"] {
		for fv := range fvs {
			ni, okI := mapsI.TypeByID[iv]
			np, okP := mapsP.TypeByID[fv]
			if iv < 100000 || fv < 100000 {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d -> prev %d (stable registry)", iv, fv)
				return "", nil, nil, verdictFallbackPairUnstable, detail
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("rtype iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
			// Both names unknown: compiler/library-generated type IDs have no
			// assembly definition; positional pairing is the only evidence.
		}
	}
	for iv, fvs := range globalPairs["event"] {
		for fv := range fvs {
			ni, okI := isoEventByID[iv]
			np, okP := prevEventByID[fv]
			if iv < 100000 || fv < 100000 {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d -> prev %d (stable registry)", iv, fv)
				return "", nil, nil, verdictFallbackPairUnstable, detail
			}
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("event iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
		}
	}
	for sp, m := range globalPairs {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		ename := strings.TrimPrefix(sp, "enum:")
		ei, okI := enumsI[ename]
		ep, okP := enumsP[ename]
		if !okI || !okP {
			return "", nil, nil, verdictFallbackEnumMissing, detail
		}
		for iv, fvs := range m {
			itemI, iok := ei.Rev[iv]
			for fv := range fvs {
				itemP, pok := ep.Rev[fv]
				if !iok || !pok || itemI != itemP {
					detail["pairMismatch"] = fmt.Sprintf("enum %s iso %d (%s) -> prev %d (%s)", ename, iv, itemI, fv, itemP)
					return "", nil, nil, verdictFallbackEnumPairMismatch, detail
				}
			}
		}
	}
	for iv, fvs := range globalPairs["prop"] {
		for fv := range fvs {
			ni, okI := isoPropNames[iv]
			np, okP := prevPropNames[fv]
			if okI && okP && ni != np {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
			if okI != okP {
				detail["pairMismatch"] = fmt.Sprintf("prop iso %d (%s) -> prev %d (%s)", iv, ni, fv, np)
				return "", nil, nil, verdictFallbackPairNameMismatch, detail
			}
		}
	}
	// Per-space iso->prev maps for graph transforms. Spaces were validated
	// above (stable registries: identity only; custom return/event IDs:
	// same-name pairs). The same numeric ID in different spaces is fine
	// because transformGraph applies the map of the position's space.
	flat := flatMaps{}
	for _, sp := range []string{"sigtype", "vartype", "defparam", "rtype", "event", "prop"} {
		m := map[uint64]uint64{}
		for v := range globalPrevVals[sp] {
			m[v] = v
		}
		for iv, fvs := range globalPairs[sp] {
			for fv := range fvs {
				m[iv] = fv
			}
		}
		flat[sp] = m
	}
	for sp, set := range globalPrevVals {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		if flat[sp] == nil {
			flat[sp] = map[uint64]uint64{}
		}
		for v := range set {
			flat[sp][v] = v
		}
	}
	for sp, m := range globalPairs {
		if !strings.HasPrefix(sp, "enum:") {
			continue
		}
		if flat[sp] == nil {
			flat[sp] = map[uint64]uint64{}
		}
		for iv, fvs := range m {
			for fv := range fvs {
				flat[sp][iv] = fv
			}
		}
	}
	// Merged output starts from the previous snapshot byte-identical.
	if err := copyTreeDir(prevCompiled, mergedDir); err != nil {
		return "", nil, nil, verdictFallbackMergeCopy, detail
	}
	fail := func(verdict string) (string, []byte, []byte, string, map[string]any) {
		_ = os.RemoveAll(mergedDir)
		return "", nil, nil, verdict, detail
	}
	for _, ch := range changed {
		out, unmapped := transformGraph(ch.isoG, flat, mapsI, isoPropNames, isoEventByID)
		if len(unmapped) > 0 {
			detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:minInt(5, len(unmapped))], ";"), 300)
			return fail(verdictFallbackUnmapped)
		}
		pp := findBlobKind(prevCompiled, ch.rel, false)
		if pp == "" {
			return fail(verdictFallbackBlobMissing)
		}
		data := wrapBlob(encodeMsg(out, "Graph"))
		if err := os.WriteFile(filepath.Join(mergedDir, filepath.Base(pp)), data, 0o644); err != nil {
			return fail(verdictFallbackWriteBlob)
		}
	}
	if len(added) > 0 {
		prevTypeByName := map[string]uint64{}
		prevTypeAmbiguous := false
		for pid, nm := range mapsP.TypeByID {
			if existing, dup := prevTypeByName[nm]; dup && existing != pid {
				prevTypeAmbiguous = true
			}
			prevTypeByName[nm] = pid
		}
		prevEventByName := map[string]uint64{}
		prevEventAmbiguous := false
		for pid, nm := range prevEventByID {
			if existing, dup := prevEventByName[nm]; dup && existing != pid {
				prevEventAmbiguous = true
			}
			prevEventByName[nm] = pid
		}
		prevPropByName := map[string]uint64{}
		prevPropAmbiguous := false
		for pid, nm := range prevPropNames {
			if existing, dup := prevPropByName[nm]; dup && existing != pid {
				prevPropAmbiguous = true
			}
			prevPropByName[nm] = pid
		}
		addFlatSeed := func(space string, iv, fv uint64) bool {
			m := flat[space]
			if m == nil {
				m = map[uint64]uint64{}
				flat[space] = m
			}
			if existing, ok := m[iv]; ok && existing != fv {
				return false
			}
			m[iv] = fv
			return true
		}
		for _, rel := range added {
			pi := findBlobKind(isoCompiled, rel, false)
			if pi == "" {
				return fail(verdictFallbackBlobMissing)
			}
			gi := decodeMsg(unwrapBlob(readFileBytes(pi)), "Graph")
			if hasUnknownFields(gi) {
				return fail(verdictFallbackUnknownField)
			}
			sets := map[string]map[uint64]bool{}
			collectGraphSpaceIDs(gi, sets, isoPropNames, isoEventByID)
			conflict := false
			for _, sp := range []string{"sigtype", "vartype", "defparam"} {
				for id := range sets[sp] {
					if !addFlatSeed(sp, id, id) {
						conflict = true
					}
				}
			}
			for id := range sets["rtype"] {
				if id < 100000 || int64(id) < 0 {
					if !addFlatSeed("rtype", id, id) {
						conflict = true
					}
					continue
				}
			}
			if !prevTypeAmbiguous {
				for id := range sets["rtype"] {
					if nm, ok := mapsI.TypeByID[id]; ok {
						if pid, ok2 := prevTypeByName[nm]; ok2 {
							if !addFlatSeed("rtype", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			for id := range sets["event"] {
				if id < 100000 || int64(id) < 0 {
					if !addFlatSeed("event", id, id) {
						conflict = true
					}
					continue
				}
			}
			if !prevEventAmbiguous {
				for id := range sets["event"] {
					if nm, ok := isoEventByID[id]; ok {
						if pid, ok2 := prevEventByName[nm]; ok2 {
							if !addFlatSeed("event", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			if !prevPropAmbiguous {
				for id := range sets["prop"] {
					if nm, ok := isoPropNames[id]; ok {
						if pid, ok2 := prevPropByName[nm]; ok2 {
							if !addFlatSeed("prop", id, pid) {
								conflict = true
							}
						}
					}
				}
			}
			for _, info := range mapsI.EnumByTID {
				prevInfo, ok := enumsP[info.Name]
				if !ok {
					continue
				}
				prevByItem := map[string]uint64{}
				for pv, item := range prevInfo.Rev {
					prevByItem[item] = pv
				}
				sp := "enum:" + info.Name
				for v, item := range info.Rev {
					if pv, ok2 := prevByItem[item]; ok2 {
						if !addFlatSeed(sp, v, pv) {
							conflict = true
						}
					}
				}
			}
			if conflict {
				return fail(verdictFallbackConflicts)
			}
			out, unmapped := transformGraph(gi, flat, mapsI, isoPropNames, isoEventByID)
			if len(unmapped) > 0 {
				detail["unmappedSample"] = truncateStr(strings.Join(unmapped[:minInt(5, len(unmapped))], ";"), 300)
				return fail(verdictFallbackUnmapped)
			}
			data := wrapBlob(encodeMsg(out, "Graph"))
			if err := os.WriteFile(filepath.Join(mergedDir, filepath.Base(pi)), data, 0o644); err != nil {
				return fail(verdictFallbackWriteBlob)
			}
		}
	}
	prevNameToID := map[string]uint64{}
	prevNameAmbiguous := false
	for pid, nm := range mapsP.TypeByID {
		if existing, dup := prevNameToID[nm]; dup && existing != pid {
			prevNameAmbiguous = true
		}
		prevNameToID[nm] = pid
	}
	nameMapped := 0
	prevEventNameToID := map[string]uint64{}
	prevEventAmbiguous := false
	for pid, nm := range prevEventByID {
		if existing, dup := prevEventNameToID[nm]; dup && existing != pid {
			prevEventAmbiguous = true
		}
		prevEventNameToID[nm] = pid
	}
	isoPropByID := propIndexByID(isoCompiled)
	prevPropByID := propIndexByID(prevCompiled)
	prevPropNameToID := map[string]uint64{}
	prevPropAmbiguous := false
	for pid, nm := range prevPropByID {
		if existing, dup := prevPropNameToID[nm]; dup && existing != pid {
			prevPropAmbiguous = true
		}
		prevPropNameToID[nm] = pid
	}
	// Manifest: keep the snapshot's, except changed graphs' ScriptDepend
	// entries. Every ID-bearing field of those entries must remap from the
	// isolated generation into the snapshot generation and still describe
	// the same set of items; any doubt falls back to a full compile.
	manifestCopyBytes, errMC := json.Marshal(prevManifest)
	if errMC != nil {
		return fail(verdictFallbackManifestCopy)
	}
	var manifestCopy map[string]any
	if err2 := json.Unmarshal(manifestCopyBytes, &manifestCopy); err2 != nil {
		return fail(verdictFallbackManifestCopy)
	}
	g2pCopy, _ := manifestCopy["GraphID2Path"].(map[string]any)
	if g2pCopy == nil {
		g2pCopy = map[string]any{}
		manifestCopy["GraphID2Path"] = g2pCopy
	}
	prevSD := manifestSD(manifestCopy)
	isoSD := manifestSD(isoManifest)
	if prevSD == nil || isoSD == nil {
		return fail(verdictFallbackManifestShape)
	}
	remapTypeID := func(id uint64) (uint64, bool) {
		if mv, ok := flat["rtype"][id]; ok {
			return mv, true
		}
		nm, hasName := mapsI.TypeByID[id]
		pid, hasPrev := prevNameToID[nm]
		if prevNameAmbiguous || !hasName || !hasPrev {
			return 0, false
		}
		nameMapped++
		return pid, true
	}
	remapEventID := func(id uint64) (uint64, bool) {
		if mv, ok := flat["event"][id]; ok {
			return mv, true
		}
		nm, hasName := isoEventByID[id]
		pid, hasPrev := prevEventNameToID[nm]
		if prevEventAmbiguous || !hasName || !hasPrev {
			return 0, false
		}
		nameMapped++
		return pid, true
	}
	numList := func(v any) ([]uint64, bool) {
		if v == nil {
			return nil, true
		}
		list, ok := v.([]any)
		if !ok {
			return nil, false
		}
		out := make([]uint64, 0, len(list))
		for _, x := range list {
			f, ok := x.(float64)
			if !ok {
				return nil, false
			}
			out = append(out, uint64(f))
		}
		return out, true
	}
	sortedIDs := func(ids []uint64) string {
		cp := append([]uint64{}, ids...)
		sort.Slice(cp, func(a, b int) bool { return cp[a] < cp[b] })
		parts := make([]string, len(cp))
		for i, x := range cp {
			parts[i] = u64s(x)
		}
		return strings.Join(parts, ",")
	}
	remapItems := func(field string, entryP, entryI map[string]any, mode int) bool {
		prevIDs, ok1 := numList(entryP[field])
		isoIDs, ok2 := numList(entryI[field])
		if !ok1 || !ok2 {
			return false
		}
		mapped := make([]uint64, 0, len(isoIDs))
		for _, id := range isoIDs {
			var mv uint64
			var ok bool
			if mode == 0 {
				mv, ok = remapTypeID(id)
			} else {
				mv, ok = remapEventID(id)
			}
			if !ok {
				return false
			}
			mapped = append(mapped, mv)
		}
		if sortedIDs(mapped) != sortedIDs(prevIDs) {
			return false
		}
		if entryI[field] == nil {
			entryP[field] = nil
		} else {
			out := make([]any, 0, len(mapped))
			for _, mv := range mapped {
				out = append(out, float64(mv))
			}
			entryP[field] = out
		}
		return true
	}
	for gid := range changedGIDSet {
		entryP, hasP := prevSD[gid].(map[string]any)
		entryI, hasI := isoSD[gid].(map[string]any)
		if !hasP && !hasI {
			continue
		}
		if !hasP || !hasI {
			return fail(verdictFallbackManifestEntryMissing)
		}
		if !setsEqualAny(entryP["Scripts"], entryI["Scripts"]) {
			return fail(verdictFallbackManifestScripts)
		}
		if !remapItems("ComponentItems", entryP, entryI, 0) ||
			!remapItems("EnumItems", entryP, entryI, 0) ||
			!remapItems("EventItems", entryP, entryI, 1) {
			return fail(verdictFallbackManifestItemsChanged)
		}
		ppiP, _ := entryP["PartialPropItems"].(map[string]any)
		ppiI, _ := entryI["PartialPropItems"].(map[string]any)
		if len(ppiI) > 0 || len(ppiP) > 0 {
			mappedPPI := map[string]any{}
			okAll := true
			for kStr, vAny := range ppiI {
				kID, err := strconv.ParseUint(kStr, 10, 64)
				if err != nil {
					okAll = false
					break
				}
				mvKey, ok := remapTypeID(kID)
				if !ok {
					okAll = false
					break
				}
				propIDs, ok := numList(vAny)
				if !ok {
					okAll = false
					break
				}
				mappedProps := make([]uint64, 0, len(propIDs))
				for _, pid := range propIDs {
					nm, hasName := isoPropByID[pid]
					ppid, hasPrev := prevPropNameToID[nm]
					if prevPropAmbiguous || !hasName || !hasPrev {
						okAll = false
						break
					}
					mappedProps = append(mappedProps, ppid)
				}
				if !okAll {
					break
				}
				prevProps, ok := numList(ppiP[u64s(mvKey)])
				if !ok || sortedIDs(mappedProps) != sortedIDs(prevProps) {
					okAll = false
					break
				}
				out := make([]any, 0, len(mappedProps))
				for _, x := range mappedProps {
					out = append(out, float64(x))
				}
				mappedPPI[u64s(mvKey)] = out
			}
			if !okAll || len(mappedPPI) != len(ppiP) {
				return fail(verdictFallbackManifestItemsChanged)
			}
			entryP["PartialPropItems"] = mappedPPI
		}
	}
	if len(added) > 0 {
		addedGidSet := map[string]bool{}
		addedGids := map[string]string{}
		for _, rel := range added {
			pi := findBlobKind(isoCompiled, rel, false)
			if pi == "" {
				return fail(verdictFallbackManifestEntryMissing)
			}
			gid := filepath.Base(pi)
			addedGidSet[gid] = true
			addedGids[rel] = gid
		}
		contractGids := map[string]bool{}
		if entries, err := os.ReadDir(prevCompiled); err == nil {
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), extFCCB) {
					contractGids[strings.TrimSuffix(e.Name(), extFCCB)] = true
				}
			}
		}
		for _, rel := range added {
			gid := addedGids[rel]
			entryI, hasI := isoSD[gid].(map[string]any)
			if !hasI {
				return fail(verdictFallbackManifestEntryMissing)
			}
			newEntry := map[string]any{}
			for field, val := range entryI {
				switch field {
				case "Scripts":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					list, ok := val.([]any)
					if !ok {
						return fail(verdictFallbackManifestShape)
					}
					for _, s := range list {
						sg, ok := s.(string)
						if !ok {
							return fail(verdictFallbackManifestShape)
						}
						if _, exists := g2pCopy[sg]; !exists && !addedGidSet[sg] && !contractGids[sg] {
							return fail(verdictFallbackManifestScripts)
						}
					}
					newEntry[field] = val
				case "ComponentItems", "EnumItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := numList(val)
					if !ok {
						return fail(verdictFallbackManifestShape)
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := remapTypeID(id)
						if !ok {
							return fail(verdictFallbackManifestItemsChanged)
						}
						out = append(out, float64(mv))
					}
					newEntry[field] = out
				case "EventItems":
					if val == nil {
						newEntry[field] = nil
						continue
					}
					ids, ok := numList(val)
					if !ok {
						return fail(verdictFallbackManifestShape)
					}
					out := make([]any, 0, len(ids))
					for _, id := range ids {
						mv, ok := remapEventID(id)
						if !ok {
							return fail(verdictFallbackManifestItemsChanged)
						}
						out = append(out, float64(mv))
					}
					newEntry[field] = out
				case "PartialPropItems":
					ppiI, _ := val.(map[string]any)
					mappedPPI := map[string]any{}
					for kStr, vAny := range ppiI {
						kID, err := strconv.ParseUint(kStr, 10, 64)
						if err != nil {
							return fail(verdictFallbackManifestItemsChanged)
						}
						mvKey, ok := remapTypeID(kID)
						if !ok {
							return fail(verdictFallbackManifestItemsChanged)
						}
						propIDs, ok := numList(vAny)
						if !ok {
							return fail(verdictFallbackManifestShape)
						}
						outProps := make([]any, 0, len(propIDs))
						for _, pid := range propIDs {
							nm, hasName := isoPropByID[pid]
							ppid, hasPrev := prevPropNameToID[nm]
							if prevPropAmbiguous || !hasName || !hasPrev {
								return fail(verdictFallbackManifestItemsChanged)
							}
							outProps = append(outProps, float64(ppid))
						}
						mappedPPI[u64s(mvKey)] = outProps
					}
					newEntry[field] = mappedPPI
				default:
					return fail(verdictFallbackManifestShape)
				}
			}
			prevSD[gid] = newEntry
			g2pCopy[gid] = "./" + rel
		}
	}
	mergedManifestBytes, err3 := json.Marshal(manifestCopy)
	if err3 != nil {
		return fail(verdictFallbackManifestMarshal)
	}
	if err3 := os.WriteFile(filepath.Join(mergedDir, scriptManifestName), mergedManifestBytes, 0o644); err3 != nil {
		return fail(verdictFallbackManifestWrite)
	}
	pairInfo := map[string]any{}
	for sp, m := range globalPairs {
		pairInfo[sp] = len(m)
	}
	detail["pairs"] = pairInfo
	detail["componentNameMapped"] = nameMapped
	detail["transformed"] = len(changed) + len(added)
	if regRemap {
		n := remapIDInDir(mergedDir, oldRegID, newRegID)
		detail["regIDOld"] = oldRegID
		detail["regIDNew"] = newRegID
		detail["regIDRemappedFiles"] = n
	}
	return mergedDir, isoOut, isoErr, verdictPass, detail
}

// ---------- merge eligibility (v1 run() switch, pure) ----------

// mergeEligibility evaluates the v1 MERGE-eligibility switch (design
// 2.2 M1-M5) in order. On failure it returns the exact v1 reason
// (merge:*) and ok=false; ok=true means tryMergeServe may run.
func mergeEligibility(inv Invocation, in *GateInput, prevDir string, hasPrev, bad bool) (string, bool) {
	switch {
	case !hasPrev:
		return "merge:no-prev", false
	case bad:
		return "merge:symbol-bad-current", false
	case symbolBad(filepath.Join(prevDir, editorGenDirName)):
		return "merge:symbol-bad-prev", false
	default:
		fp := egenFingerprint(filepath.Join(prevDir, editorGenDirName))
		if fp == "" || fp != in.currentEgenFP() {
			return "merge:egen-fingerprint", false
		}
		if !regInputOK(prevDir, inv.Cwd, inv.EgenAbs) {
			return "merge:reggate", false
		}
	}
	return "", true
}

// ---------- contract normalization gate helpers (v1 main.go) ----------

// normalizedContractHash is the contract gate's hash: SHA-256 hex of the
// contract text after comment stripping and whitespace collapsing
// (strings.Fields join). Empty string means the file could not be read;
// callers must treat that as "changed", never as equal. A comment-only
// or whitespace-only edit to a .fcc/.fcgt contract hashes identically
// to the snapshot copy, which is what lets tryMergeServe keep serving
// the snapshot assembly for such edits.
func normalizedContractHash(cwd, rel string) string {
	data, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	normalized := strings.Join(strings.Fields(stripComments(string(data))), " ")
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// normalizedContractHashes maps every .fcc/.fcgt under Assets to its normalized-text hash for the contract gate.
func normalizedContractHashes(cwd string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(cwd, assetsDirName), func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".fcc") || strings.HasSuffix(low, ".fcgt") {
			rel, _ := filepath.Rel(cwd, p)
			rel = filepath.ToSlash(rel)
			if h := normalizedContractHash(cwd, rel); h != "" {
				out[rel] = h
			}
		}
		return nil
	})
	return out
}

// loadContractNorm loads contracts-normalized.json from a snapshot (empty map when absent).
func loadContractNorm(prevDir string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(prevDir, contractsNormalizedName))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

// diffHashes splits current vs previous input hashes into sorted modified/added/deleted lists.
func diffHashes(cur, prev map[string]string) (modified, added, deleted []string) {
	for k, v := range cur {
		if pv, ok := prev[k]; !ok {
			added = append(added, k)
		} else if pv != v {
			modified = append(modified, k)
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			deleted = append(deleted, k)
		}
	}
	sort.Strings(modified)
	sort.Strings(added)
	sort.Strings(deleted)
	return
}
