// message.go: wire-codec aliases plus generic compiled-message
// accessors (accessors split from graphpair.go; mechanical move,
// bodies v1-verbatim).

package wrapper

import (
	"craftland/internal/compwire"
	"craftland/internal/pathutil"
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
	graphFieldID        = compwire.GraphFieldID
	graphFieldRules     = compwire.GraphFieldRules
	graphFieldVariables = compwire.GraphFieldVariables
	graphFieldFunctions = compwire.GraphFieldFunctions
	graphFieldName      = compwire.GraphFieldName
)

const (
	ruleFieldEventType  = compwire.RuleFieldEventType
	ruleFieldCallerData = compwire.RuleFieldCallerData
)

const (
	varDefFieldID     = compwire.VarDefFieldID
	varDefFieldName   = compwire.VarDefFieldName
	varDefFieldTypeID = compwire.VarDefFieldTypeID
	varDefFieldValue  = compwire.VarDefFieldValue
)

const (
	funcCallerFieldID            = compwire.FuncCallerFieldID
	funcCallerFieldName          = compwire.FuncCallerFieldName
	funcCallerFieldType          = compwire.FuncCallerFieldType
	funcCallerFieldParams        = compwire.FuncCallerFieldParams
	funcCallerFieldSubCallerData = compwire.FuncCallerFieldSubCallerData
	funcCallerFieldUseUpvalue    = compwire.FuncCallerFieldUseUpvalue
	funcCallerFieldParamTypes    = compwire.FuncCallerFieldParamTypes
	funcCallerFieldDefParamInfos = compwire.FuncCallerFieldDefParamInfos
	funcCallerFieldReturnType    = compwire.FuncCallerFieldReturnType
)

const (
	funcDefParamFieldIsUpvalue = compwire.FuncDefParamFieldIsUpvalue
	funcDefParamFieldType      = compwire.FuncDefParamFieldType
	funcDefParamFieldOutType   = compwire.FuncDefParamFieldOutType
)

const (
	varValueFieldListValue   = compwire.VarValueFieldListValue
	varValueFieldFuncValue   = compwire.VarValueFieldFuncValue
	varValueFieldIntValue    = compwire.VarValueFieldIntValue
	varValueFieldStringValue = compwire.VarValueFieldStringValue
	varValueFieldMapValue    = compwire.VarValueFieldMapValue
	varValueFieldIsInt64     = compwire.VarValueFieldIsInt64
	varValueFieldInt64Value  = compwire.VarValueFieldInt64Value
)

const (
	mapValueFieldKeys   = compwire.MapValueFieldKeys
	mapValueFieldValues = compwire.MapValueFieldValues
)

const (
	assemblyFieldCustomTypeMap   = compwire.AssemblyFieldCustomTypeMap
	assemblyFieldCustomEnumData  = compwire.AssemblyFieldCustomEnumData
	assemblyFieldCustomEventData = compwire.AssemblyFieldCustomEventData
)

const (
	typeTreeFieldTypeMap    = compwire.TypeTreeFieldTypeMap
	typeTreeFieldCmpProps   = compwire.TypeTreeFieldCmpProps
	typeTreeFieldComponents = compwire.TypeTreeFieldComponents
)

const (
	ugcTypeFieldBaseTypeIDs   = compwire.UgcTypeFieldBaseTypeIDs
	ugcTypeFieldAcceptTypeIDs = compwire.UgcTypeFieldAcceptTypeIDs
	ugcTypeFieldID            = compwire.UgcTypeFieldID
	ugcTypeFieldName          = compwire.UgcTypeFieldName
	ugcTypeFieldGenericsID    = compwire.UgcTypeFieldGenericsID
	ugcTypeFieldT0ID          = compwire.UgcTypeFieldT0ID
	ugcTypeFieldT1ID          = compwire.UgcTypeFieldT1ID
)

const (
	typePropFieldID   = compwire.TypePropFieldID
	typePropFieldType = compwire.TypePropFieldType
	typePropFieldName = compwire.TypePropFieldName
)

const (
	typeCompFieldID    = compwire.TypeCompFieldID
	typeCompFieldProps = compwire.TypeCompFieldProps
)

const (
	enumTypeFieldTypeID   = compwire.EnumTypeFieldTypeID
	enumTypeFieldItemData = compwire.EnumTypeFieldItemData
	enumTypeFieldName     = compwire.EnumTypeFieldName
)

const (
	enumItemFieldName  = compwire.EnumItemFieldName
	enumItemFieldValue = compwire.EnumItemFieldValue
)

const (
	customEventFieldID       = compwire.CustomEventFieldID
	customEventFieldName     = compwire.CustomEventFieldName
	customEventFieldArgsType = compwire.CustomEventFieldArgsType
)

const (
	customAPIFieldReturnType = compwire.CustomAPIFieldReturnType
)

const (
	customParamFieldType = compwire.CustomParamFieldType
)

// msgStr returns the first string value of field f, or empty when absent.
func msgStr(m *Msg, f int) string { return compwire.MsgStr(m, f) }

// msgVar returns the first varint value of field f.
func msgVar(m *Msg, f int) (uint64, bool) { return compwire.MsgVar(m, f) }

// msgList returns all message values of field f in order.
func msgList(m *Msg, f int) []*Msg { return compwire.MsgList(m, f) }

// msgFirst returns the first message value of field f, or nil.
func msgFirst(m *Msg, f int) *Msg { return compwire.MsgFirst(m, f) }

// msgPacked returns the packed varint list stored as field f, or nil.
func msgPacked(m *Msg, f int) []uint64 { return compwire.MsgPacked(m, f) }

// readFileBytes reads a whole file, returning nil on any error.
func readFileBytes(p string) []byte { return pathutil.ReadFileBytes(p) }
