package compwire

// MsgStr returns the first string value of field f, or empty when absent.
func MsgStr(m *Msg, f int) string {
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

// MsgVar returns the first varint value of field f.
func MsgVar(m *Msg, f int) (uint64, bool) {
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

// MsgList returns all message values of field f in order.
func MsgList(m *Msg, f int) []*Msg {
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

// MsgFirst returns the first message value of field f, or nil.
func MsgFirst(m *Msg, f int) *Msg {
	l := MsgList(m, f)
	if len(l) > 0 {
		return l[0]
	}
	return nil
}

// Field numbers for the Assembly / TypeTree / UgcType / EnumType /
// EnumItem / VarValue schemas as parsed from .fccb assemblies.
// Schemas above is the source of truth; keep these in sync with it
// (wrapper/message.go and generation/genmaps.go consume them).
const (
	AssemblyFieldCustomTypeMap  = 1
	AssemblyFieldCustomEnumData = 2
	TypeTreeFieldTypeMap        = 1
	UgcTypeFieldID              = 4
	UgcTypeFieldName            = 5
	EnumTypeFieldTypeID         = 1
	EnumTypeFieldItemData       = 3
	EnumTypeFieldName           = 4
	EnumItemFieldName           = 1
	EnumItemFieldValue          = 2
	VarValueFieldIntValue       = 5
)
