// genmaps: per-generation type/enum identity maps split from graphpair.go (mechanical move; bodies v1-verbatim).

package wrapper

import (
	"os"
	"path/filepath"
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

// genMaps builds type/enum indexes for one compiled generation from its .fccb assemblies.
func genMaps(compiledDir string) GenMaps {
	gm := GenMaps{TypeByID: map[uint64]string{}, EnumByTID: map[uint64]EnumInfo{}}
	entries, err := os.ReadDir(compiledDir)
	if err != nil {
		return gm
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), extFCCB) {
			continue
		}
		asm := decodeMsg(unwrapBlob(readFileBytes(filepath.Join(compiledDir, e.Name()))), "Assembly")
		tt := msgFirst(asm, assemblyFieldCustomTypeMap)
		if tt != nil {
			for _, t := range msgList(tt, typeTreeFieldTypeMap) {
				if id, ok1 := msgVar(t, ugcTypeFieldID); ok1 {
					if nm := msgStr(t, ugcTypeFieldName); nm != "" {
						gm.TypeByID[id] = nm
					}
				}
			}
		}
		for _, en := range msgList(asm, assemblyFieldCustomEnumData) {
			tid, ok := msgVar(en, enumTypeFieldTypeID)
			if !ok {
				continue
			}
			rev := map[uint64]string{}
			for _, it := range msgList(en, enumTypeFieldItemData) {
				if vv := msgFirst(it, enumItemFieldValue); vv != nil {
					if iv, ok2 := msgVar(vv, varValueFieldIntValue); ok2 {
						rev[iv] = msgStr(it, enumItemFieldName)
					}
				}
			}
			gm.EnumByTID[tid] = EnumInfo{Name: msgStr(en, enumTypeFieldName), Rev: rev}
		}
	}
	return gm
}
