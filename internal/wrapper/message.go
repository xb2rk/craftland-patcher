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
