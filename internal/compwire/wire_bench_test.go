package compwire_test

import (
	"testing"

	"craftland/internal/compwire"
)

func benchGraphMsg() *compwire.Msg {
	return &compwire.Msg{V: map[int][]any{
		1: {"./Assets/Scripts/A.fcg"},
		5: {"GraphA"},
		3: {&compwire.Msg{V: map[int][]any{
			1: {"fakevar_regID"},
			2: {"regID"},
			3: {uint64(5)},
			4: {&compwire.Msg{V: map[int][]any{5: {uint64(42)}, 7: {"reg-1"}}}},
		}}},
	}}
}

func BenchmarkEncodeDecodeGraph(b *testing.B) {
	g := benchGraphMsg()
	data := compwire.EncodeMsg(g, "Graph")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = compwire.DecodeMsg(compwire.EncodeMsg(g, "Graph"), "Graph")
	}
	_ = data
}

func BenchmarkParseEncodeFields(b *testing.B) {
	fields := []compwire.RawField{
		{Num: 1, Wire: 2, Data: []byte("./Assets/Scripts/SomeLongGraphPath.fcg")},
		{Num: 3, Wire: 0, Var: 123456},
		{Num: 5, Wire: 2, Data: []byte("GraphNameWithSomeLength")},
		{Num: 9, Wire: 5, Data: []byte{1, 2, 3, 4}},
	}
	data := compwire.EncodeFields(fields)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parsed := compwire.ParseFields(data)
		_ = compwire.EncodeFields(parsed)
	}
}
