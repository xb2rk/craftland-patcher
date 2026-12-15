package wrapper

import (
	"bytes"
	"craftland/internal/compwire"
	"craftland/internal/generation"
	"reflect"
	"testing"
)

// Wire codec smoke tests for the ported v1 protocol layer: graph
// encode/decode round-trips and unknown-field preservation (the
// generation.HasUnknownFields gate depends on the latter).

func TestWireGraphRoundTrip(t *testing.T) {
	g := &compwire.Msg{V: map[int][]any{
		1: {"./Assets/Scripts/A.fcg"},
		5: {"GraphA"},
		3: {&compwire.Msg{V: map[int][]any{
			1: {"fakevar_regID"},
			2: {"regID"},
			3: {uint64(5)},
			4: {&compwire.Msg{V: map[int][]any{5: {uint64(42)}, 7: {"reg-1"}}}},
		}}},
	}}
	b := compwire.WrapBlob(compwire.EncodeMsg(g, "Graph"))
	g2 := compwire.DecodeMsg(compwire.UnwrapBlob(b), "Graph")
	if compwire.MsgStr(g2, compwire.GraphFieldID) != "./Assets/Scripts/A.fcg" {
		t.Fatalf("ID = %q", compwire.MsgStr(g2, compwire.GraphFieldID))
	}
	if compwire.MsgStr(g2, compwire.GraphFieldName) != "GraphA" {
		t.Fatalf("Name = %q", compwire.MsgStr(g2, compwire.GraphFieldName))
	}
	vars := compwire.MsgList(g2, compwire.GraphFieldVariables)
	if len(vars) != 1 {
		t.Fatalf("variables = %d, want 1", len(vars))
	}
	if id, ok := compwire.MsgVar(vars[0], compwire.VarDefFieldTypeID); !ok || id != 5 {
		t.Fatalf("var TypeID = %d ok=%v, want 5", id, ok)
	}
	if generation.HasUnknownFields(g2) {
		t.Fatal("round-tripped schema graph must have no unknown fields")
	}
}

func TestWireUnknownFieldPreservedAndDetected(t *testing.T) {
	g := &compwire.Msg{V: map[int][]any{1: {"./x.fcg"}, 5: {"X"}}}
	raw := append(compwire.EncodeMsg(g, "Graph"), compwire.EncodeFields([]compwire.RawField{{Num: 99, Wire: 0, Var: 7}})...)
	g2 := compwire.DecodeMsg(raw, "Graph")
	if !generation.HasUnknownFields(g2) {
		t.Fatal("field 99 must land in compwire.Msg.U (generation.HasUnknownFields)")
	}
	if len(g2.U) != 1 || g2.U[0].Num != 99 || g2.U[0].Var != 7 {
		t.Fatalf("unknown field not preserved verbatim: %+v", g2.U)
	}
	// Re-encode keeps the unknown field (verbatim re-emission).
	g3 := compwire.DecodeMsg(compwire.EncodeMsg(g2, "Graph"), "Graph")
	if len(g3.U) != 1 || g3.U[0].Num != 99 {
		t.Fatalf("unknown field lost on re-encode: %+v", g3.U)
	}
}

// FuzzWireRoundTrip pins the codec's core invariant on arbitrary bytes:
// parse -> encode -> parse yields the identical field list (parse stops
// at the first malformed field, so the property is over the accepted
// prefix). Seed corpus runs as unit tests under `go test`; fuzzing with
// -fuzz for a bounded duration is a manual audit step.
func FuzzWireRoundTrip(f *testing.F) {
	f.Add([]byte{})
	f.Add(compwire.EncodeFields([]compwire.RawField{{Num: 1, Wire: 2, Data: []byte("hello")}, {Num: 5, Wire: 0, Var: 300}}))
	f.Add(compwire.EncodeFields([]compwire.RawField{{Num: 9, Wire: 5, Data: []byte{1, 2, 3, 4}}, {Num: 10, Wire: 1, Data: []byte{5, 6, 7, 8, 9, 10, 11, 12}}}))
	f.Add([]byte{0xff, 0xff, 0x01, 0x08, 0x96, 0x01})
	f.Fuzz(func(t *testing.T, data []byte) {
		fields1 := compwire.ParseFields(data)
		fields2 := compwire.ParseFields(compwire.EncodeFields(fields1))
		if len(fields1) != len(fields2) {
			t.Fatalf("field count changed: %d -> %d (input %x)", len(fields1), len(fields2), data)
		}
		for i := range fields1 {
			a, b := fields1[i], fields2[i]
			if a.Num != b.Num || a.Wire != b.Wire || a.Var != b.Var || !bytes.Equal(a.Data, b.Data) {
				t.Fatalf("field %d changed: %+v -> %+v (input %x)", i, a, b, data)
			}
		}
		// compwire.DecodeMsg must never panic on arbitrary bytes for any schema.
		for schema := range compwire.Schemas {
			m := compwire.DecodeMsg(data, schema)
			if m == nil {
				t.Fatalf("compwire.DecodeMsg(%q) returned nil", schema)
			}
			_ = compwire.EncodeMsg(m, schema)
		}
		if !reflect.DeepEqual(compwire.ParseFields(compwire.EncodeFields(fields1)), fields1) {
			t.Fatalf("round-trip not stable for %x", data)
		}
	})
}
