package wrapper

import "craftland/internal/generation"

import "testing"

func TestHitRejectsLegacyMergeBindingBeforeRestore(t *testing.T) {
	m := Meta{Version: pairedMergeMetaVersion - 1, Generation: &generation.Record{Parent: "previous"}}
	res := serveHit(&GateInput{Meta: m}, nil, nil)
	if res.Served || len(res.Reasons) != 1 || res.Reasons[0] != "hit:legacy-merge-binding" {
		t.Fatal(res)
	}
	m.Generation.Parent = ""
	if staleMergeBinding(m) {
		t.Fatal("full generation lost generation.Compatibility")
	}
	m.Generation.Parent = "previous"
	m.Version = pairedMergeMetaVersion
	if staleMergeBinding(m) {
		t.Fatal("new merge generation lost generation.Compatibility")
	}
}
