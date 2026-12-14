package wrapper

import "testing"

func benchGraphMsg() *Msg {
	return &Msg{V: map[int][]any{
		1: {"./Assets/Scripts/A.fcg"},
		5: {"GraphA"},
		3: {&Msg{V: map[int][]any{
			1: {"fakevar_regID"},
			2: {"regID"},
			3: {uint64(5)},
			4: {&Msg{V: map[int][]any{5: {uint64(42)}, 7: {"reg-1"}}}},
		}}},
	}}
}

func BenchmarkEncodeDecodeGraph(b *testing.B) {
	g := benchGraphMsg()
	data := encodeMsg(g, "Graph")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = decodeMsg(encodeMsg(g, "Graph"), "Graph")
	}
	_ = data
}

func BenchmarkParseEncodeFields(b *testing.B) {
	fields := []RawField{
		{Num: 1, Wire: 2, Data: []byte("./Assets/Scripts/SomeLongGraphPath.fcg")},
		{Num: 3, Wire: 0, Var: 123456},
		{Num: 5, Wire: 2, Data: []byte("GraphNameWithSomeLength")},
		{Num: 9, Wire: 5, Data: []byte{1, 2, 3, 4}},
	}
	data := encodeFields(fields)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parsed := parseFields(data)
		_ = encodeFields(parsed)
	}
}
