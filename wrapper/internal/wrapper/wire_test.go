package wrapper

import (
	"bytes"
	"reflect"
	"testing"
)

// Wire codec smoke tests for the ported v1 protocol layer: graph
// encode/decode round-trips and unknown-field preservation (the
// hasUnknownFields gate depends on the latter).

func TestWireGraphRoundTrip(t *testing.T) {
	g := &Msg{V: map[int][]any{
		1: {"./Assets/Scripts/A.fcg"},
		5: {"GraphA"},
		3: {&Msg{V: map[int][]any{
			1: {"fakevar_regID"},
			2: {"regID"},
			3: {uint64(5)},
			4: {&Msg{V: map[int][]any{5: {uint64(42)}, 7: {"reg-1"}}}},
		}}},
	}}
	b := wrapBlob(encodeMsg(g, "Graph"))
	g2 := decodeMsg(unwrapBlob(b), "Graph")
	if msgStr(g2, graphFieldID) != "./Assets/Scripts/A.fcg" {
		t.Fatalf("ID = %q", msgStr(g2, graphFieldID))
	}
	if msgStr(g2, graphFieldName) != "GraphA" {
		t.Fatalf("Name = %q", msgStr(g2, graphFieldName))
	}
	vars := msgList(g2, graphFieldVariables)
	if len(vars) != 1 {
		t.Fatalf("variables = %d, want 1", len(vars))
	}
	if id, ok := msgVar(vars[0], varDefFieldTypeID); !ok || id != 5 {
		t.Fatalf("var TypeID = %d ok=%v, want 5", id, ok)
	}
	if hasUnknownFields(g2) {
		t.Fatal("round-tripped schema graph must have no unknown fields")
	}
}

func TestWireUnknownFieldPreservedAndDetected(t *testing.T) {
	g := &Msg{V: map[int][]any{1: {"./x.fcg"}, 5: {"X"}}}
	raw := append(encodeMsg(g, "Graph"), encodeFields([]RawField{{Num: 99, Wire: 0, Var: 7}})...)
	g2 := decodeMsg(raw, "Graph")
	if !hasUnknownFields(g2) {
		t.Fatal("field 99 must land in Msg.U (hasUnknownFields)")
	}
	if len(g2.U) != 1 || g2.U[0].Num != 99 || g2.U[0].Var != 7 {
		t.Fatalf("unknown field not preserved verbatim: %+v", g2.U)
	}
	// Re-encode keeps the unknown field (verbatim re-emission).
	g3 := decodeMsg(encodeMsg(g2, "Graph"), "Graph")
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
	f.Add(encodeFields([]RawField{{Num: 1, Wire: 2, Data: []byte("hello")}, {Num: 5, Wire: 0, Var: 300}}))
	f.Add(encodeFields([]RawField{{Num: 9, Wire: 5, Data: []byte{1, 2, 3, 4}}, {Num: 10, Wire: 1, Data: []byte{5, 6, 7, 8, 9, 10, 11, 12}}}))
	f.Add([]byte{0xff, 0xff, 0x01, 0x08, 0x96, 0x01})
	f.Fuzz(func(t *testing.T, data []byte) {
		fields1 := parseFields(data)
		fields2 := parseFields(encodeFields(fields1))
		if len(fields1) != len(fields2) {
			t.Fatalf("field count changed: %d -> %d (input %x)", len(fields1), len(fields2), data)
		}
		for i := range fields1 {
			a, b := fields1[i], fields2[i]
			if a.Num != b.Num || a.Wire != b.Wire || a.Var != b.Var || !bytes.Equal(a.Data, b.Data) {
				t.Fatalf("field %d changed: %+v -> %+v (input %x)", i, a, b, data)
			}
		}
		// decodeMsg must never panic on arbitrary bytes for any schema.
		for schema := range Schemas {
			m := decodeMsg(data, schema)
			if m == nil {
				t.Fatalf("decodeMsg(%q) returned nil", schema)
			}
			_ = encodeMsg(m, schema)
		}
		if !reflect.DeepEqual(parseFields(encodeFields(fields1)), fields1) {
			t.Fatalf("round-trip not stable for %x", data)
		}
	})
}
