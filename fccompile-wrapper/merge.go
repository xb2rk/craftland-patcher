package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---------- generation maps (type/enum identity per compiled generation) ----------

type EnumInfo struct {
	Name string
	Rev  map[uint64]string // enum int value -> item name
}

type GenMaps struct {
	TypeByID  map[uint64]string
	EnumByTID map[uint64]EnumInfo
}

func msgStr(m *Msg, f int) string {
	if m == nil {
		return ""
	}
	if vs := m.V[f]; len(vs) > 0 {
		if s, ok := vs[0].(string); ok {
			return s
		}
	}
	return ""
}

func msgVar(m *Msg, f int) (uint64, bool) {
	if m == nil {
		return 0, false
	}
	if vs := m.V[f]; len(vs) > 0 {
		if u, ok := vs[0].(uint64); ok {
			return u, true
		}
	}
	return 0, false
}

func msgList(m *Msg, f int) []*Msg {
	if m == nil {
		return nil
	}
	var out []*Msg
	for _, v := range m.V[f] {
		if sub, ok := v.(*Msg); ok {
			out = append(out, sub)
		}
	}
	return out
}

func msgFirst(m *Msg, f int) *Msg {
	l := msgList(m, f)
	if len(l) > 0 {
		return l[0]
	}
	return nil
}

func msgPacked(m *Msg, f int) []uint64 {
	if m == nil {
		return nil
	}
	if vs := m.V[f]; len(vs) > 0 {
		if p, ok := vs[0].([]uint64); ok {
			return p
		}
	}
	return nil
}

func genMaps(compiledDir string) GenMaps {
	gm := GenMaps{TypeByID: map[uint64]string{}, EnumByTID: map[uint64]EnumInfo{}}
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		return gm
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".fccb") {
			continue
		}
		asm := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(compiledDir, e.Name()))), "Assembly")
		tt := msgFirst(asm, 1)
		if tt != nil {
			for _, t := range msgList(tt, 1) {
				if id, ok1 := msgVar(t, 4); ok1 {
					if nm := msgStr(t, 5); nm != "" {
						gm.TypeByID[id] = nm
					}
				}
			}
		}
		for _, en := range msgList(asm, 2) {
			tid, ok := msgVar(en, 1)
			if !ok {
				continue
			}
			rev := map[uint64]string{}
			for _, it := range msgList(en, 3) {
				if vv := msgFirst(it, 2); vv != nil {
					if iv, ok2 := msgVar(vv, 5); ok2 {
						rev[iv] = msgStr(it, 1)
					}
				}
			}
			gm.EnumByTID[tid] = EnumInfo{Name: msgStr(en, 4), Rev: rev}
		}
	}
	return gm
}

func readFileBytes(p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return b
}

// ---------- paired walk: collect ID mappings iso -> prev ----------

type pairSpace map[uint64]map[uint64]bool

func collectPairs(isoG, prevG *Msg, mapsI GenMaps, isoPropByID, isoEventByID map[uint64]string) (map[string]pairSpace, map[string]map[uint64]bool, []string) {
	pairs := map[string]pairSpace{}
	prevVals := map[string]map[uint64]bool{}
	var conflicts []string
	addPair := func(space string, iv, fv uint64, path string) {
		if prevVals[space] == nil {
			prevVals[space] = map[uint64]bool{}
		}
		prevVals[space][fv] = true
		if iv == fv {
			return
		}
		m := pairs[space]
		if m == nil {
			m = pairSpace{}
			pairs[space] = m
		}
		if m[iv] == nil {
			m[iv] = map[uint64]bool{}
		}
		m[iv][fv] = true
		if len(m[iv]) > 1 {
			conflicts = append(conflicts, path+" "+space+" iso="+u64s(iv)+" maps to multiple prev values")
		}
	}
	var walkVV func(vi, vf *Msg, path, enumName string)
	var walkFunc func(fi, ff *Msg, path string)
	walkVV = func(vi, vf *Msg, path, enumName string) {
		if vi == nil || vf == nil {
			return
		}
		if enumName != "" {
			for i, x := range vi.V[5] {
				if i < len(vf.V[5]) {
					if xv, ok1 := x.(uint64); ok1 {
						if yv, ok2 := vf.V[5][i].(uint64); ok2 {
							addPair("enum:"+enumName, xv, yv, path+"/IntValue")
						}
					}
				}
			}
		}
		for i := 0; i < len(msgList(vi, 2)) && i < len(msgList(vf, 2)); i++ {
			walkVV(msgList(vi, 2)[i], msgList(vf, 2)[i], path+"/ListValue", enumName)
		}
		if a, b := msgFirst(vi, 3), msgFirst(vf, 3); a != nil && b != nil {
			walkFunc(a, b, path+"/FuncValue")
		}
		if a, b := msgFirst(vi, 14), msgFirst(vf, 14); a != nil && b != nil {
			for i := 0; i < len(msgList(a, 1)) && i < len(msgList(b, 1)); i++ {
				walkVV(msgList(a, 1)[i], msgList(b, 1)[i], path+"/MapKeys", enumName)
			}
			for i := 0; i < len(msgList(a, 2)) && i < len(msgList(b, 2)); i++ {
				walkVV(msgList(a, 2)[i], msgList(b, 2)[i], path+"/MapValues", enumName)
			}
		}
	}
	// pairField17IDs pairs VarValue field-17 values inside dispatch or
	// replication call params. Field 17 carries generation-local IDs in
	// int64 clothing depending on the calling API: component property IDs
	// for Get/SetReplicationData (space prop) and custom event IDs for
	// DispatchEventToEntity/BroadcastCustomEvent (space event). Only
	// values resolving in the iso generation's index are paired; other
	// field-17 values (int64 literals, local slot indices, sentinels)
	// pass through unchanged on both sides.
	var pairField17IDs func(vi, vf *Msg, path, space string, isoIndex map[uint64]string)
	pairField17IDs = func(vi, vf *Msg, path, space string, isoIndex map[uint64]string) {
		if vi == nil || vf == nil {
			return
		}
		for i, x := range vi.V[17] {
			if i < len(vf.V[17]) {
				if xv, ok1 := x.(uint64); ok1 {
					if _, known := isoIndex[xv]; known {
						if yv, ok2 := vf.V[17][i].(uint64); ok2 {
							addPair(space, xv, yv, path+"/Field17ID")
						}
					}
				}
			}
		}
		for i := 0; i < len(msgList(vi, 2)) && i < len(msgList(vf, 2)); i++ {
			pairField17IDs(msgList(vi, 2)[i], msgList(vf, 2)[i], path+"/ListValue", space, isoIndex)
		}
		if a, b := msgFirst(vi, 14), msgFirst(vf, 14); a != nil && b != nil {
			for i := 0; i < len(msgList(a, 1)) && i < len(msgList(b, 1)); i++ {
				pairField17IDs(msgList(a, 1)[i], msgList(b, 1)[i], path+"/MapKeys", space, isoIndex)
			}
			for i := 0; i < len(msgList(a, 2)) && i < len(msgList(b, 2)); i++ {
				pairField17IDs(msgList(a, 2)[i], msgList(b, 2)[i], path+"/MapValues", space, isoIndex)
			}
		}
	}
	walkFunc = func(fi, ff *Msg, path string) {
		if fi == nil || ff == nil {
			return
		}
		if a, ok1 := msgVar(fi, 3); ok1 {
			if b, ok2 := msgVar(ff, 3); ok2 {
				addPair("sigtype", a, b, path+"/Type")
			}
		}
		if a, ok1 := msgVar(fi, 9); ok1 {
			if b, ok2 := msgVar(ff, 9); ok2 {
				addPair("rtype", a, b, path+"/ReturnType")
			}
		}
		for i, x := range msgPacked(fi, 7) {
			if ylist := msgPacked(ff, 7); i < len(ylist) {
				addPair("defparam", x, ylist[i], path+"/ParamTypes")
			}
		}
		for i, x := range msgList(fi, 8) {
			if i >= len(msgList(ff, 8)) {
				break
			}
			y := msgList(ff, 8)[i]
			if a, ok1 := msgVar(x, 2); ok1 {
				if b, ok2 := msgVar(y, 2); ok2 {
					addPair("defparam", a, b, path+"/DefParam.Type")
				}
			}
			if a, ok1 := msgVar(x, 3); ok1 {
				if b, ok2 := msgVar(y, 3); ok2 {
					addPair("defparam", a, b, path+"/DefParam.OutType")
				}
			}
		}
		replSpace := ""
		if strings.Contains(msgStr(fi, 2), "ReplicationData") {
			replSpace = "prop"
		} else if strings.Contains(msgStr(fi, 2), "DispatchEventToEntity") || strings.Contains(msgStr(fi, 2), "BroadcastCustomEvent") {
			replSpace = "event"
		}
		pts := msgPacked(fi, 7)
		for i, x := range msgList(fi, 4) {
			if i >= len(msgList(ff, 4)) {
				break
			}
			en := ""
			if i < len(pts) {
				en = mapsI.TypeByID[pts[i]]
			} else if i < len(msgList(fi, 8)) {
				if dt, ok := msgVar(msgList(fi, 8)[i], 2); ok {
					en = mapsI.TypeByID[dt]
				}
			}
			walkVV(x, msgList(ff, 4)[i], path+"/Params", en)
			if replSpace == "prop" {
				pairField17IDs(x, msgList(ff, 4)[i], path+"/Params", "prop", isoPropByID)
			} else if replSpace == "event" {
				pairField17IDs(x, msgList(ff, 4)[i], path+"/Params", "event", isoEventByID)
			}
		}
		pairSubs := func(listI, listF []*Msg) {
			groupOf := func(list []*Msg) map[string][]*Msg {
				groups := map[string][]*Msg{}
				for _, e := range list {
					nm := msgStr(e, 2)
					groups[nm] = append(groups[nm], e)
				}
				return groups
			}
			gi, gf := groupOf(listI), groupOf(listF)
			for nm, listI2 := range gi {
				listF2, ok := gf[nm]
				if !ok || len(listF2) != len(listI2) {
					conflicts = append(conflicts, "subcaller group size mismatch for "+nm)
					continue
				}
				for idx := range listI2 {
					walkFunc(listI2[idx], listF2[idx], path+"/Sub")
				}
			}
		}
		pairSubs(msgList(fi, 5), msgList(ff, 5))
	}
	byID := func(dec *Msg, field int) map[string]*Msg {
		out := map[string]*Msg{}
		for _, e := range msgList(dec, field) {
			if id := msgStr(e, 1); id != "" {
				k := normMemberID(id) + "|" + msgStr(e, 2)
				if _, dup := out[k]; dup {
					conflicts = append(conflicts, "duplicate normalized member key "+k)
				}
				out[k] = e
			}
		}
		return out
	}
	vi2, va2 := byID(isoG, 3), byID(prevG, 3)
	for k := range vi2 {
		if y, ok := va2[k]; ok {
			x := vi2[k]
			if a, ok1 := msgVar(x, 3); ok1 {
				if b, ok2 := msgVar(y, 3); ok2 {
					addPair("vartype", a, b, "Var.TypeID")
				}
			}
			en := ""
			if a, ok1 := msgVar(x, 3); ok1 {
				en = mapsI.TypeByID[a]
			}
			if a, b := msgFirst(x, 4), msgFirst(y, 4); a != nil && b != nil {
				walkVV(a, b, "Var.Value", en)
			}
		}
	}
	fi2, fa2 := byID(isoG, 4), byID(prevG, 4)
	for k := range fi2 {
		if y, ok := fa2[k]; ok {
			walkFunc(fi2[k], y, "Func")
		}
	}
	type rulePair struct{ iso, prev *Msg }
	var rpairs []rulePair
	{
		ruleCaller := func(r *Msg) (string, string) {
			if c := msgFirst(r, 2); c != nil {
				return msgStr(c, 1), msgStr(c, 2)
			}
			return "", ""
		}
		normKey := func(r *Msg) string {
			id, nm := ruleCaller(r)
			return normMemberID(id) + "|" + nm
		}
		isoRules := msgList(isoG, 2)
		prevRules := msgList(prevG, 2)
		byNormI := map[string]*Msg{}
		byNormF := map[string]*Msg{}
		uniq := true
		for _, r := range isoRules {
			k := normKey(r)
			if _, dup := byNormI[k]; dup {
				uniq = false
			}
			byNormI[k] = r
		}
		for _, r := range prevRules {
			k := normKey(r)
			if _, dup := byNormF[k]; dup {
				uniq = false
			}
			byNormF[k] = r
		}
		if uniq {
			for _, r := range isoRules {
				y, ok := byNormF[normKey(r)]
				if !ok {
					conflicts = append(conflicts, "rule unmatched by normalized key "+normKey(r))
					continue
				}
				rpairs = append(rpairs, rulePair{r, y})
			}
		} else {
			groupOf := func(list []*Msg) map[string][]*Msg {
				groups := map[string][]*Msg{}
				for _, r := range list {
					_, nm := ruleCaller(r)
					groups[nm] = append(groups[nm], r)
				}
				return groups
			}
			gi, gf := groupOf(isoRules), groupOf(prevRules)
			for nm, listI := range gi {
				listF, ok := gf[nm]
				if !ok || len(listF) != len(listI) {
					conflicts = append(conflicts, "rule group size mismatch for "+nm)
					continue
				}
				for idx := range listI {
					rpairs = append(rpairs, rulePair{listI[idx], listF[idx]})
				}
			}
		}
	}
	for _, pr := range rpairs {
		x, y := pr.iso, pr.prev
		if a, ok1 := msgVar(x, 1); ok1 {
			if b, ok2 := msgVar(y, 1); ok2 {
				addPair("event", a, b, "Rule.EventType")
			}
		}
		if a, b := msgFirst(x, 2), msgFirst(y, 2); a != nil && b != nil {
			walkFunc(a, b, "Rule.Caller")
		}
	}
	// injectivity check: two iso values must not map to same prev value
	for space, m := range pairs {
		rev := map[uint64]uint64{}
		for iv, fvs := range m {
			for fv := range fvs {
				if prev, exists := rev[fv]; exists && prev != iv {
					conflicts = append(conflicts, space+" prev value "+u64s(fv)+" claimed by multiple iso values")
				}
				rev[fv] = iv
			}
		}
	}
	return pairs, prevVals, conflicts
}

// normMemberID strips the trailing :line:col position from a member ID
// so members can be matched across generations by path + name even when
// an edit shifts line numbers. IDs without a numeric :line:col suffix are
// returned unchanged.
func normMemberID(id string) string {
	i := strings.LastIndex(id, ":")
	if i < 0 || !isAllDigits(id[i+1:]) {
		return id
	}
	j := strings.LastIndex(id[:i], ":")
	if j < 0 || !isAllDigits(id[j+1:i]) {
		return id
	}
	return id[:j]
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func u64s(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// ---------- transform: apply iso->prev maps to decoded iso graph ----------

type flatMaps map[string]map[uint64]uint64

// transformGraph rewrites an isolated-generation graph into the
// previous snapshot's ID space using flat (iso ID -> prev ID per
// position space). Field 17 is the subtle case: inside a
// ReplicationData call its values are component property IDs
// (space "prop"), inside DispatchEventToEntity/BroadcastCustomEvent
// they are custom event IDs (space "event"); in both cases only
// values known to the iso generation's index are remapped, all other
// field-17 values pass through unchanged. Anything that cannot be
// mapped is collected in the returned unmapped list (the caller then
// falls back to a full compile). Field numbers here mirror Schemas
// in wire.go and must change with the compiler protocol.
func transformGraph(isoG *Msg, flat flatMaps, mapsI GenMaps, propByID, eventByID map[uint64]string) (*Msg, []string) {
	var unmapped []string
	tmSig := flat["sigtype"]
	tmRet := flat["rtype"]
	tmDef := flat["defparam"]
	tmVar := flat["vartype"]
	tmEv := flat["event"]
	var trVV func(v *Msg, enumName string, replSpace string) *Msg
	var trFunc func(f *Msg) *Msg
	trVV = func(v *Msg, enumName string, replSpace string) *Msg {
		if v == nil {
			return v
		}
		out := &Msg{V: map[int][]any{}, U: v.U}
		for num, vals := range v.V {
			switch num {
			case 5:
				if enumName != "" {
					mp := flat["enum:"+enumName]
					nv := make([]any, len(vals))
					for i, x := range vals {
						if u, ok := x.(uint64); ok {
							if mv, exists := mp[u]; exists {
								nv[i] = mv
							} else {
								nv[i] = u
								unmapped = append(unmapped, "enum:"+enumName+" "+u64s(u))
							}
						} else {
							nv[i] = x
						}
					}
					out.V[num] = nv
				} else {
					out.V[num] = vals
				}
			case 2:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if sub, ok := x.(*Msg); ok {
						nv[i] = trVV(sub, enumName, replSpace)
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 3:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if sub, ok := x.(*Msg); ok {
						nv[i] = trFunc(sub)
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 14:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if mv, ok := x.(*Msg); ok {
						nmv := &Msg{V: map[int][]any{}}
						for _, fld := range []int{1, 2} {
							var lst []any
							for _, e := range mv.V[fld] {
								if sub, ok2 := e.(*Msg); ok2 {
									lst = append(lst, trVV(sub, enumName, replSpace))
								} else {
									lst = append(lst, e)
								}
							}
							if lst != nil {
								nmv.V[fld] = lst
							}
						}
						nv[i] = nmv
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 17:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if u, ok := x.(uint64); ok {
						nv[i] = u
						if replSpace == "prop" {
							if _, known := propByID[u]; known {
								if mv, exists := flat["prop"][u]; exists {
									nv[i] = mv
								} else {
									unmapped = append(unmapped, "prop "+u64s(u))
								}
							}
						} else if replSpace == "event" {
							if _, known := eventByID[u]; known {
								if mv, exists := flat["event"][u]; exists {
									nv[i] = mv
								} else {
									unmapped = append(unmapped, "event "+u64s(u))
								}
							}
						}
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			default:
				out.V[num] = vals
			}
		}
		return out
	}
	trFunc = func(f *Msg) *Msg {
		if f == nil {
			return f
		}
		out := &Msg{V: map[int][]any{}, U: f.U}
		for num, vals := range f.V {
			switch num {
			case 3:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if u, ok := x.(uint64); ok {
						if mv, exists := tmSig[u]; exists {
							nv[i] = mv
						} else {
							nv[i] = u
							unmapped = append(unmapped, "sigtype "+u64s(u))
						}
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 9:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if u, ok := x.(uint64); ok {
						if mv, exists := tmRet[u]; exists {
							nv[i] = mv
						} else {
							nv[i] = u
							unmapped = append(unmapped, "rtype "+u64s(u))
						}
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 7:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if lst, ok := x.([]uint64); ok {
						nl := make([]uint64, len(lst))
						for j, u := range lst {
							if mv, exists := tmDef[u]; exists {
								nl[j] = mv
							} else {
								nl[j] = u
								unmapped = append(unmapped, "defparam "+u64s(u))
							}
						}
						nv[i] = nl
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 8:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if sub, ok := x.(*Msg); ok {
						ns := &Msg{V: map[int][]any{}, U: sub.U}
						for fn2, fvals := range sub.V {
							if fn2 == 2 || fn2 == 3 {
								nl := make([]any, len(fvals))
								for j, y := range fvals {
									if u, ok2 := y.(uint64); ok2 {
										if mv, exists := tmDef[u]; exists {
											nl[j] = mv
										} else {
											nl[j] = u
											unmapped = append(unmapped, "defparam "+u64s(u))
										}
									} else {
										nl[j] = y
									}
								}
								ns.V[fn2] = nl
							} else {
								ns.V[fn2] = fvals
							}
						}
						nv[i] = ns
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 5:
				nv := make([]any, len(vals))
				for i, x := range vals {
					if sub, ok := x.(*Msg); ok {
						nv[i] = trFunc(sub)
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			case 4:
				replSpace := ""
				if strings.Contains(msgStr(f, 2), "ReplicationData") {
					replSpace = "prop"
				} else if strings.Contains(msgStr(f, 2), "DispatchEventToEntity") || strings.Contains(msgStr(f, 2), "BroadcastCustomEvent") {
					replSpace = "event"
				}
				pts := msgPacked(f, 7)
				nv := make([]any, len(vals))
				for i, x := range vals {
					if sub, ok := x.(*Msg); ok {
						en := ""
						if i < len(pts) {
							en = mapsI.TypeByID[pts[i]]
						} else if i < len(msgList(f, 8)) {
							if dt, ok := msgVar(msgList(f, 8)[i], 2); ok {
								en = mapsI.TypeByID[dt]
							}
						}
						nv[i] = trVV(sub, en, replSpace)
					} else {
						nv[i] = x
					}
				}
				out.V[num] = nv
			default:
				out.V[num] = vals
			}
		}
		return out
	}
	out := &Msg{V: map[int][]any{}, U: isoG.U}
	for num, vals := range isoG.V {
		switch num {
		case 3:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					ns := &Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == 3 {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := tmVar[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										unmapped = append(unmapped, "vartype "+u64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == 4 {
							en := ""
							if tid, ok1 := msgVar(sub, 3); ok1 {
								en = mapsI.TypeByID[tid]
							}
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*Msg); ok2 {
									lst = append(lst, trVV(sub2, en, ""))
								} else {
									lst = append(lst, e)
								}
							}
							ns.V[fn2] = lst
						} else {
							ns.V[fn2] = fvals
						}
					}
					nv[i] = ns
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case 4:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					nv[i] = trFunc(sub)
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		case 2:
			nv := make([]any, len(vals))
			for i, x := range vals {
				if sub, ok := x.(*Msg); ok {
					ns := &Msg{V: map[int][]any{}, U: sub.U}
					for fn2, fvals := range sub.V {
						if fn2 == 1 {
							nl := make([]any, len(fvals))
							for j, y := range fvals {
								if u, ok2 := y.(uint64); ok2 {
									if mv, exists := tmEv[u]; exists {
										nl[j] = mv
									} else {
										nl[j] = u
										unmapped = append(unmapped, "eventtype "+u64s(u))
									}
								} else {
									nl[j] = y
								}
							}
							ns.V[fn2] = nl
						} else if fn2 == 2 {
							var lst []any
							for _, e := range fvals {
								if sub2, ok2 := e.(*Msg); ok2 {
									lst = append(lst, trFunc(sub2))
								} else {
									lst = append(lst, e)
								}
							}
							ns.V[fn2] = lst
						} else {
							ns.V[fn2] = fvals
						}
					}
					nv[i] = ns
				} else {
					nv[i] = x
				}
			}
			out.V[num] = nv
		default:
			out.V[num] = vals
		}
	}
	return out, unmapped
}

// interfaceSetsEqual checks top-level defined symbol ID sets match between generations.
func interfaceSetsEqual(a, b *Msg) bool {
	setOf := func(m *Msg, f int) map[string]bool {
		s := map[string]bool{}
		for _, e := range msgList(m, f) {
			s[normMemberID(msgStr(e, 1))+"|"+msgStr(e, 2)] = true
		}
		return s
	}
	for _, f := range []int{3, 4} {
		sa, sb := setOf(a, f), setOf(b, f)
		if len(sa) != len(sb) {
			return false
		}
		for k := range sa {
			if !sb[k] {
				return false
			}
		}
	}
	return msgStr(a, 1) == msgStr(b, 1) && msgStr(a, 5) == msgStr(b, 5)
}
