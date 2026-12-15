// Ported from wrapper/schemas.go (v1) with attribution: this file is the
// compiler wire-protocol definition (Schemas/Msg codec). Body below is
// byte-identical to v1; change it only together with v1.

package wrapper

// Protobuf field numbers per message type, derived from the Schemas
// table in internal/compwire (Schemas there remains the source of truth for decoding; Msg and its accessors live in message.go).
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
