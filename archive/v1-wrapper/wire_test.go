package main

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

func assertMsgEqual(t *testing.T, path string, want, got *Msg) {
	t.Helper()
	if want == nil || got == nil {
		if want != got {
			t.Errorf("%s: nil mismatch want=%v got=%v", path, want, got)
		}
		return
	}
	if len(want.U) != len(got.U) {
		t.Errorf("%s: unknown fields len want %d got %d (%v)", path, len(want.U), len(got.U), got.U)
	} else {
		for i := range want.U {
			if want.U[i].Num != got.U[i].Num || want.U[i].Wire != got.U[i].Wire || want.U[i].Var != got.U[i].Var || !bytes.Equal(want.U[i].Data, got.U[i].Data) {
				t.Errorf("%s: unknown[%d] want %+v got %+v", path, i, want.U[i], got.U[i])
			}
		}
	}
	if len(want.V) != len(got.V) {
		t.Errorf("%s: field count want %d got %d (%v)", path, len(want.V), len(got.V), got.V)
		return
	}
	for num, wvals := range want.V {
		gvals, ok := got.V[num]
		if !ok {
			t.Errorf("%s: missing field %d", path, num)
			continue
		}
		if len(wvals) != len(gvals) {
			t.Errorf("%s.f%d: occurrences want %d got %d", path, num, len(wvals), len(gvals))
			continue
		}
		for i := range wvals {
			wp := fmt.Sprintf("%s.f%d[%d]", path, num, i)
			gp := gvals[i]
			switch w := wvals[i].(type) {
			case *Msg:
				g, ok := gp.(*Msg)
				if !ok {
					t.Errorf("%s: want *Msg got %T", wp, gp)
					continue
				}
				assertMsgEqual(t, wp, w, g)
			default:
				if !reflect.DeepEqual(wvals[i], gp) {
					t.Errorf("%s: want %#v (%T) got %#v (%T)", wp, wvals[i], wvals[i], gp, gp)
				}
			}
		}
	}
}

func TestWireRoundtrip(t *testing.T) {
	paramVV := &Msg{V: map[int][]any{
		5: {uint64(123)},
		6: {[]byte{0, 0, 0x80, 0x3f}},
		7: {"hi"},
		8: {[]byte{1, 2, 3, 4, 5, 6}},
	}}
	funcMsg := &Msg{V: map[int][]any{
		1: {"./Assets/X.fcg:OnStart:3:1"},
		2: {"OnStart"},
		3: {uint64(7)},
		4: {paramVV},
		7: {[]uint64{1, 200, 100000}},
		9: {uint64(0)},
	}}
	rule := &Msg{V: map[int][]any{
		1: {uint64(42)},
		2: {funcMsg},
	}}
	varDef := &Msg{V: map[int][]any{
		1: {"hpID"},
		2: {"hp"},
		3: {uint64(5)},
		4: {&Msg{V: map[int][]any{5: {uint64(9)}}}},
	}}
	graph := &Msg{
		V: map[int][]any{
			1: {"./Assets/X.fcg"},
			2: {rule},
			3: {varDef},
			5: {"XGraph"},
		},
		U: []RawField{{Num: 99, Wire: 0, Var: 777}},
	}

	encoded := encodeMsg(graph, "Graph")
	if len(encoded) == 0 {
		t.Fatal("encodeMsg produced no bytes")
	}
	decoded := decodeMsg(encoded, "Graph")
	assertMsgEqual(t, "Graph", graph, decoded)

	if msgStr(decoded, 1) != "./Assets/X.fcg" || msgStr(decoded, 5) != "XGraph" {
		t.Errorf("decoded Graph id/name = %q/%q", msgStr(decoded, 1), msgStr(decoded, 5))
	}

	if re := encodeMsg(decoded, "Graph"); !bytes.Equal(re, encoded) {
		t.Errorf("re-encode mismatch: first %x second %x", encoded, re)
	}

	if got := unwrapBlob(wrapBlob(encoded)); !bytes.Equal(got, encoded) {
		t.Errorf("wrap/unwrap blob mismatch")
	}
}

func TestWireEmptyMsg(t *testing.T) {
	encoded := encodeMsg(&Msg{V: map[int][]any{}}, "Graph")
	decoded := decodeMsg(encoded, "Graph")
	if len(decoded.V) != 0 || len(decoded.U) != 0 {
		t.Errorf("empty roundtrip decoded V=%v U=%v", decoded.V, decoded.U)
	}
}
