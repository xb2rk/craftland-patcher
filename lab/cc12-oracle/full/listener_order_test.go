package main

import (
	"bytes"
	"testing"

	"craftland/lab/cc12-oracle/full/wire"
)

func TestCanonicalListenerOrder(t *testing.T) {
	rule := func(id uint64, name string) *wire.Msg {
		return msg(map[int][]any{
			wire.RuleFieldEventType:  v64(id),
			wire.RuleFieldCallerData: sub(caller("./Assets/Probe.fcg:2:4", name, opCodeBlock, nil, nil)),
		})
	}
	key := func(a, b *wire.Msg) []byte {
		t.Helper()
		graph := msg(map[int][]any{wire.GraphFieldRules: {a, b}})
		result, err := (canonicalizer{}).key(graph, "Graph", "")
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	a, b := rule(20, "OnStart"), rule(30, "OnStop")
	if !bytes.Equal(key(a, b), key(b, a)) {
		t.Fatal("reordering distinct events changed the graph")
	}
	if bytes.Equal(key(a, b), key(a, rule(30, "Mutated"))) {
		t.Fatal("event body change escaped the oracle")
	}
	same := rule(20, "OnAnotherStart")
	if bytes.Equal(key(a, same), key(same, a)) {
		t.Fatal("order of same-event rules was erased")
	}
}
