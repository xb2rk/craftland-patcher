// wire.go: minimal protobuf encoder for fake-compiler blobs.
//
// Copied/adapted from fccompile-wrapper/wire.go + fccompile-wrapper/schemas.go
// (package main there, so it cannot be imported). The Schemas table below is
// verbatim; Msg/RawField/encodeMsg/wrapBlob keep the wrapper's semantics so
// wrapper decodeMsg(..., "Graph"/"Assembly") reads these blobs. The decoder
// half of wire.go is omitted (encoder only). Keep in sync manually: if the
// wrapper's Schemas change, mirror the change here.
package main

import (
	"bytes"
	"encoding/binary"
	"sort"
)

type RawField struct {
	Num  int
	Wire int
	Var  uint64
	Data []byte // wire2 payload or wire5/wire1 fixed bytes
}

func appendVarint(dst []byte, v uint64) []byte {
	var tmp [10]byte
	n := binary.PutUvarint(tmp[:], v)
	return append(dst, tmp[:n]...)
}

func encodeFields(fs []RawField) []byte {
	var out []byte
	for _, f := range fs {
		out = appendVarint(out, uint64(f.Num<<3|f.Wire))
		switch f.Wire {
		case 0:
			out = appendVarint(out, f.Var)
		case 2:
			out = appendVarint(out, uint64(len(f.Data)))
			out = append(out, f.Data...)
		case 5, 1:
			out = append(out, f.Data...)
		}
	}
	return out
}

type FKind int

const (
	KVar FKind = iota
	KStr
	KMsg
	KPacked
	KFixed
	KOpaque
)

type FSpec struct {
	Name string
	Kind FKind
	Sub  string
}

// Schemas mirrors the real compiler's protobuf field layout. Verbatim copy
// from fccompile-wrapper/wire.go (see header).
var Schemas = map[string]map[int]FSpec{
	"Graph": {
		1: {"ID", KStr, ""}, 2: {"Rules", KMsg, "Rule"}, 3: {"Variables", KMsg, "VarDef"},
		4: {"Functions", KMsg, "FuncCaller"}, 5: {"Name", KStr, ""}, 6: {"declare", KVar, ""},
	},
	"Rule": {
		1: {"EventType", KVar, ""}, 2: {"CallerData", KMsg, "FuncCaller"},
	},
	"VarDef": {
		1: {"ID", KStr, ""}, 2: {"Name", KStr, ""}, 3: {"TypeID", KVar, ""}, 4: {"Value", KMsg, "VarValue"},
	},
	"FuncCaller": {
		1: {"ID", KStr, ""}, 2: {"Name", KStr, ""}, 3: {"Type", KVar, ""}, 4: {"Params", KMsg, "VarValue"},
		5: {"SubCallerData", KMsg, "FuncCaller"}, 6: {"UseUpvalue", KVar, ""}, 7: {"ParamTypes", KPacked, ""},
		8: {"DefParamInfos", KMsg, "FuncDefParam"}, 9: {"ReturnType", KVar, ""},
	},
	"FuncDefParam": {
		1: {"IsUpvalue", KVar, ""}, 2: {"Type", KVar, ""}, 3: {"OutType", KVar, ""},
	},
	"VarValue": {
		1: {"IsList", KVar, ""}, 2: {"ListValue", KMsg, "VarValue"}, 3: {"FuncValue", KMsg, "FuncCaller"},
		4: {"BoolValue", KVar, ""}, 5: {"IntValue", KVar, ""}, 6: {"FloatValue", KFixed, ""},
		7: {"StringValue", KStr, ""}, 8: {"Vector3Value", KOpaque, ""}, 9: {"EntityRefValue", KStr, ""},
		10: {"QuaternionValue", KOpaque, ""}, 11: {"Vector2Value", KOpaque, ""}, 12: {"LocStringValue", KStr, ""},
		13: {"IsMap", KVar, ""}, 14: {"MapValue", KMsg, "MapValue"}, 15: {"IsFuncPoint", KVar, ""},
		16: {"IsInt64", KVar, ""}, 17: {"Int64Value", KVar, ""},
	},
	"MapValue": {
		1: {"Keys", KMsg, "VarValue"}, 2: {"Values", KMsg, "VarValue"},
	},
	"Assembly": {
		1: {"CustomTypeMap", KMsg, "TypeTree"}, 2: {"CustomEnumData", KMsg, "EnumType"},
		3: {"CustomEventData", KMsg, "CustomEvent"}, 4: {"CustomAPIData", KMsg, "CustomAPI"},
		5: {"OriginalScriptPath", KStr, ""},
	},
	"TypeTree": {
		1: {"TypeMap", KMsg, "UgcType"}, 2: {"CmpProps", KMsg, "TypeProp"}, 3: {"Components", KMsg, "TypeComp"},
	},
	"UgcType": {
		1: {"Declare", KVar, ""}, 2: {"BaseTypeIDs", KPacked, ""}, 3: {"AcceptTypeIDs", KPacked, ""},
		4: {"ID", KVar, ""}, 5: {"Name", KStr, ""}, 6: {"GenericsID", KVar, ""},
		7: {"T0ID", KVar, ""}, 8: {"Attributes", KVar, ""}, 9: {"T1ID", KVar, ""},
	},
	"TypeProp": {
		1: {"ID", KVar, ""}, 2: {"Type", KVar, ""}, 3: {"DefaultValue", KMsg, "VarValue"},
		4: {"Attributes", KVar, ""}, 5: {"Name", KStr, ""},
	},
	"TypeComp": {
		1: {"ID", KVar, ""}, 2: {"Props", KPacked, ""}, 3: {"Addables", KPacked, ""}, 4: {"MutuallyExclusives", KPacked, ""},
	},
	"EnumType": {
		1: {"TypeID", KVar, ""}, 2: {"ItemTypeID", KVar, ""}, 3: {"ItemData", KMsg, "EnumItem"}, 4: {"Name", KStr, ""},
	},
	"EnumItem": {
		1: {"Name", KStr, ""}, 2: {"Value", KMsg, "VarValue"},
	},
	"CustomEvent": {
		1: {"ID", KVar, ""}, 2: {"Name", KStr, ""}, 3: {"ArgsType", KPacked, ""}, 5: {"ArgsName", KStr, ""}, 4: {"Attribute", KVar, ""},
	},
	"CustomAPI": {
		1: {"Attribute", KVar, ""}, 2: {"ID", KVar, ""}, 3: {"Name", KStr, ""},
		4: {"Args", KMsg, "CustomParam"}, 5: {"ReturnType", KVar, ""},
	},
	"CustomParam": {
		1: {"IsOut", KVar, ""}, 2: {"Type", KVar, ""}, 3: {"Name", KStr, ""},
	},
}

type Msg struct {
	V map[int][]any
	U []RawField
}

// encodeMsg serialises a Msg using Schemas; unknown fields are re-emitted verbatim.
func encodeMsg(m *Msg, schema string) []byte {
	sch := Schemas[schema]
	type item struct {
		num  int
		wire int
		data []byte
	}
	var items []item
	nums := make([]int, 0, len(m.V))
	for n := range m.V {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, num := range nums {
		spec := sch[num]
		for _, v := range m.V[num] {
			var rf RawField
			switch spec.Kind {
			case KStr:
				s, _ := v.(string)
				rf = RawField{Num: num, Wire: 2, Data: []byte(s)}
			case KPacked:
				list, _ := v.([]uint64)
				var packed []byte
				for _, x := range list {
					packed = appendVarint(packed, x)
				}
				rf = RawField{Num: num, Wire: 2, Data: packed}
			case KMsg:
				if sub, ok := v.(*Msg); ok {
					rf = RawField{Num: num, Wire: 2, Data: encodeMsg(sub, spec.Sub)}
				} else if bs, ok := v.([]byte); ok {
					rf = RawField{Num: num, Wire: 2, Data: bs}
				} else if u, ok := v.(uint64); ok {
					rf = RawField{Num: num, Wire: 0, Var: u}
				}
			case KFixed:
				bs, _ := v.([]byte)
				rf = RawField{Num: num, Wire: 5, Data: bs}
			case KOpaque:
				switch t := v.(type) {
				case []byte:
					rf = RawField{Num: num, Wire: 2, Data: t}
				case uint64:
					rf = RawField{Num: num, Wire: 0, Var: t}
				default:
					continue
				}
			default:
				u, _ := v.(uint64)
				rf = RawField{Num: num, Wire: 0, Var: u}
			}
			items = append(items, item{rf.Num, rf.Wire, encodeFields([]RawField{rf})})
		}
	}
	for _, u := range m.U {
		items = append(items, item{u.Num, u.Wire, encodeFields([]RawField{u})})
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].num < items[b].num })
	var buf bytes.Buffer
	for _, it := range items {
		buf.Write(it.data)
	}
	return buf.Bytes()
}

// wrapBlob wraps a payload in the compiled-blob envelope (inverse of wrapper unwrapBlob).
func wrapBlob(inner []byte) []byte {
	return encodeFields([]RawField{{Num: 2, Wire: 2, Data: inner}})
}
