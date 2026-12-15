package wrapper

import "craftland/internal/compwire"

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
