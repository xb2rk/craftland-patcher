// message.go: wire-codec aliases plus generic compiled-message
// accessors (accessors split from graphpair.go; mechanical move,
// bodies v1-verbatim).

package wrapper

import (
	"os"

	"craftland/internal/compwire"
)

// The wire codec lives in internal/compwire so the wrapper and the fake
// compiler share one Schemas table (previously copied by hand into
// cmd/fakefc). These aliases keep every existing call site unchanged.
type (
	Msg      = compwire.Msg
	RawField = compwire.RawField
	FKind    = compwire.FKind
	FSpec    = compwire.FSpec
)

const (
	KVar    = compwire.KVar
	KStr    = compwire.KStr
	KMsg    = compwire.KMsg
	KPacked = compwire.KPacked
	KFixed  = compwire.KFixed
	KOpaque = compwire.KOpaque
)

var Schemas = compwire.Schemas

var (
	decodeMsg    = compwire.DecodeMsg
	encodeMsg    = compwire.EncodeMsg
	unwrapBlob   = compwire.UnwrapBlob
	wrapBlob     = compwire.WrapBlob
	parseFields  = compwire.ParseFields
	encodeFields = compwire.EncodeFields
)

// Protobuf field numbers per message type, derived from the Schemas
// table in internal/compwire (Schemas there remains the source of truth
// for decoding; Msg and its accessors live in this file).
// These constants exist so that call sites in merge.go / serve.go /
// stubshadow.go read as names instead of bare numbers. If the compiler
// renumbers a field, Schemas and the matching constant here must be
// changed together; TestReplayCompilerSchema (replay_schema_test.go)
// checks the Schemas table against the descriptors embedded in the
// pinned compiler binary.
//
// Naming: <message>Field<FieldName as in Schemas>.

const (
	graphFieldID        = 1
	graphFieldRules     = 2
	graphFieldVariables = 3
	graphFieldFunctions = 4
	graphFieldName      = 5
)

const (
	ruleFieldEventType  = 1
	ruleFieldCallerData = 2
)

const (
	varDefFieldID     = 1
	varDefFieldName   = 2
	varDefFieldTypeID = 3
	varDefFieldValue  = 4
)

const (
	funcCallerFieldID            = 1
	funcCallerFieldName          = 2
	funcCallerFieldType          = 3
	funcCallerFieldParams        = 4
	funcCallerFieldSubCallerData = 5
	funcCallerFieldUseUpvalue    = 6
	funcCallerFieldParamTypes    = 7
	funcCallerFieldDefParamInfos = 8
	funcCallerFieldReturnType    = 9
)

const (
	funcDefParamFieldIsUpvalue = 1
	funcDefParamFieldType      = 2
	funcDefParamFieldOutType   = 3
)

const (
	varValueFieldListValue   = 2
	varValueFieldFuncValue   = 3
	varValueFieldIntValue    = 5
	varValueFieldStringValue = 7
	varValueFieldMapValue    = 14
	varValueFieldIsInt64     = 16
	varValueFieldInt64Value  = 17
)

const (
	mapValueFieldKeys   = 1
	mapValueFieldValues = 2
)

const (
	assemblyFieldCustomTypeMap   = 1
	assemblyFieldCustomEnumData  = 2
	assemblyFieldCustomEventData = 3
)

const (
	typeTreeFieldTypeMap    = 1
	typeTreeFieldCmpProps   = 2
	typeTreeFieldComponents = 3
)

const (
	ugcTypeFieldBaseTypeIDs   = 2
	ugcTypeFieldAcceptTypeIDs = 3
	ugcTypeFieldID            = 4
	ugcTypeFieldName          = 5
	ugcTypeFieldGenericsID    = 6
	ugcTypeFieldT0ID          = 7
	ugcTypeFieldT1ID          = 9
)

const (
	typePropFieldID   = 1
	typePropFieldType = 2
	typePropFieldName = 5
)

const (
	typeCompFieldID    = 1
	typeCompFieldProps = 2
)

const (
	enumTypeFieldTypeID   = 1
	enumTypeFieldItemData = 3
	enumTypeFieldName     = 4
)

const (
	enumItemFieldName  = 1
	enumItemFieldValue = 2
)

const (
	customEventFieldID       = 1
	customEventFieldName     = 2
	customEventFieldArgsType = 3
)

const (
	customAPIFieldReturnType = 5
)

const (
	customParamFieldType = 2
)

// msgStr returns the first string value of field f, or empty when absent.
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

// msgVar returns the first varint value of field f.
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

// msgList returns all message values of field f in order.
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

// msgFirst returns the first message value of field f, or nil.
func msgFirst(m *Msg, f int) *Msg {
	l := msgList(m, f)
	if len(l) > 0 {
		return l[0]
	}
	return nil
}

// msgPacked returns the packed varint list stored as field f, or nil.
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

// readFileBytes reads a whole file, returning nil on any error.
func readFileBytes(p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return b
}
