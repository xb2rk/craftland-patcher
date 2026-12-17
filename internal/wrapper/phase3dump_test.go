package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/pathutil"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Phase 3 assembly dump (lab, opt-in): print decoded structure of one
// .fccb for emitter schema verification. Env: FC_PHASE3_FCCB=<path>.
func TestPhase3DumpAssembly(t *testing.T) {
	p := os.Getenv("FC_PHASE3_FCCB")
	if p == "" {
		t.Skip("set FC_PHASE3_FCCB")
	}
	asm := compwire.DecodeMsg(compwire.UnwrapBlob(pathutil.ReadFileBytes(p)), "Assembly")
	if asm == nil {
		t.Fatal("decode failed")
	}
	tt := compwire.MsgFirst(asm, compwire.AssemblyFieldCustomTypeMap)
	fmt.Println("OriginalScriptPath:", compwire.MsgStr(asm, 5))
	if tt != nil {
		types := compwire.MsgList(tt, compwire.TypeTreeFieldTypeMap)
		fmt.Printf("TypeMap entries: %d\n", len(types))
		for i, ty := range types {
			if i >= 8 {
				break
			}
			id, _ := compwire.MsgVar(ty, compwire.UgcTypeFieldID)
			fmt.Printf(" type id=%d name=%q declare=%v base=%v accept=%v gen=%v t0=%v t1=%v attr=%v unknown=%d\n",
				id, compwire.MsgStr(ty, compwire.UgcTypeFieldName),
				mustVar(ty, 1), compwire.MsgPacked(ty, compwire.UgcTypeFieldBaseTypeIDs),
				compwire.MsgPacked(ty, compwire.UgcTypeFieldAcceptTypeIDs),
				mustVar(ty, compwire.UgcTypeFieldGenericsID), mustVar(ty, compwire.UgcTypeFieldT0ID),
				mustVar(ty, compwire.UgcTypeFieldT1ID), mustVar(ty, compwire.UgcTypeFieldT1ID+1), len(ty.U))
		}
		props := compwire.MsgList(tt, compwire.TypeTreeFieldCmpProps)
		fmt.Printf("CmpProps: %d\n", len(props))
		for i, pr := range props {
			if i >= 8 {
				break
			}
			id, _ := compwire.MsgVar(pr, compwire.TypePropFieldID)
			ty, _ := compwire.MsgVar(pr, compwire.TypePropFieldType)
			fmt.Printf(" prop id=%d type=%d name=%q hasDefault=%v unknown=%d fields=%v\n", id, ty, compwire.MsgStr(pr, compwire.TypePropFieldName), pr.V[3] != nil, len(pr.U), dumpMsgFields(pr))
		}
		comps := compwire.MsgList(tt, compwire.TypeTreeFieldComponents)
		fmt.Printf("Components: %d\n", len(comps))
		for i, c := range comps {
			if i >= 8 {
				break
			}
			id, _ := compwire.MsgVar(c, compwire.TypeCompFieldID)
			fmt.Printf(" comp id=%d props=%v addables=%v mutex=%v unknown=%d\n", id,
				compwire.MsgPacked(c, compwire.TypeCompFieldProps),
				compwire.MsgPacked(c, 3), compwire.MsgPacked(c, 4), len(c.U))
		}
	}
	enums := compwire.MsgList(asm, compwire.AssemblyFieldCustomEnumData)
	fmt.Printf("Enums: %d\n", len(enums))
	for i, en := range enums {
		if i >= 3 {
			break
		}
		tid, _ := compwire.MsgVar(en, compwire.EnumTypeFieldTypeID)
		itid, _ := compwire.MsgVar(en, 2)
		items := compwire.MsgList(en, compwire.EnumTypeFieldItemData)
		fmt.Printf(" enum tid=%d itemType=%d name=%q items=%d unknown=%d\n", tid, itid, compwire.MsgStr(en, compwire.EnumTypeFieldName), len(items), len(en.U))
		for j, it := range items {
			if j >= 4 {
				break
			}
			vv := compwire.MsgFirst(it, compwire.EnumItemFieldValue)
			iv, _ := compwire.MsgVar(vv, compwire.VarValueFieldIntValue)
			fmt.Printf("   item %q = %d\n", compwire.MsgStr(it, compwire.EnumItemFieldName), iv)
		}
	}
	events := compwire.MsgList(asm, compwire.AssemblyFieldCustomEventData)
	fmt.Printf("Events: %d\n", len(events))
	for i, ev := range events {
		if i >= 5 {
			break
		}
		id, _ := compwire.MsgVar(ev, compwire.CustomEventFieldID)
		fmt.Printf(" event id=%d name=%q argsType=%v argsName=%q attr=%v unknown=%d\n", id,
			compwire.MsgStr(ev, compwire.CustomEventFieldName),
			compwire.MsgPacked(ev, compwire.CustomEventFieldArgsType),
			compwire.MsgStr(ev, 5), mustVar(ev, 4), len(ev.U))
	}
	apis := compwire.MsgList(asm, 4)
	fmt.Printf("APIs: %d\n", len(apis))
	for i, a := range apis {
		if i >= 3 {
			break
		}
		id, _ := compwire.MsgVar(a, 2)
		rt, _ := compwire.MsgVar(a, compwire.CustomAPIFieldReturnType)
		fmt.Printf(" api id=%d name=%q attr=%v ret=%d args=%d unknown=%d\n", id, compwire.MsgStr(a, 3), mustVar(a, 1), rt, len(compwire.MsgList(a, 4)), len(a.U))
	}
	_ = sort.Strings
	_ = filepath.Separator
}

func dumpMsgFields(m *compwire.Msg) string {
	if m == nil {
		return "<nil>"
	}
	s := ""
	for f := 1; f <= 20; f++ {
		if vs := m.V[f]; len(vs) > 0 {
			s += fmt.Sprintf(" f%d=%v", f, vs)
		}
	}
	return s
}

func mustVar(m *compwire.Msg, f int) any {
	if v, ok := compwire.MsgVar(m, f); ok {
		return v
	}
	return nil
}
