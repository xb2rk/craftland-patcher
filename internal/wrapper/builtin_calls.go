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
// Never synthesize a property, event, custom type or return-type mapping.
func builtinCall(f *Msg) (uint64, string) {
	id, _ := msgVar(f, funcCallerFieldType)
	name := msgStr(f, funcCallerFieldName)
	if id == 0 || id >= 100000 || !strings.HasPrefix(name, "Invoke ") || replSpaceOfFunc(f) != "" {
		return 0, ""
	}
	ret, _ := msgVar(f, funcCallerFieldReturnType)
	params := msgPacked(f, funcCallerFieldParamTypes)
	if ret >= 100000 {
		return 0, ""
	}
	for _, p := range params {
		if p >= 100000 {
			return 0, ""
		}
	}
	return id, fmt.Sprintf("%s|%d|%v|%d", name, ret, params, len(msgList(f, funcCallerFieldParams)))
}

func seedBuiltinCalls(ch changedInfo, dir string, flat flatMaps) {
	local := ch.bodyPairs["sigtype"]
	need := map[uint64]map[string]bool{}
	scanGraphIDs(ch.isoG, nil, nil, nil, func(f *Msg) {
		id, s := builtinCall(f)
		if id == 0 || local[id] != 0 {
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
		return
	}
	m, err := loadManifest(filepath.Join(dir, scriptManifestName))
	if err != nil {
		return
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
			return
		}
		b, err := os.ReadFile(filepath.Join(dir, gid))
		if err != nil {
			return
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
			return
		}
		scanGraphIDs(g, nil, nil, nil, func(f *Msg) {
			raw, _ := msgVar(f, funcCallerFieldType)
			if need[raw] == nil {
				return
			}
			id, s := builtinCall(f)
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
			if local == nil {
				local = map[uint64]uint64{}
				ch.bodyPairs["sigtype"] = local
			}
			if flat["sigtype"] == nil {
				flat["sigtype"] = map[uint64]uint64{}
			}
			local[id] = id
			flat["sigtype"][id] = id
		}
	}
}
