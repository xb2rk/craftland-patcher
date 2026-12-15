package wrapper

import "testing"

func TestHitRejectsLegacyMergeBindingBeforeRestore(t *testing.T) {
	m := Meta{Version: pairedMergeMetaVersion - 1, Generation: &generationRecord{Parent: "previous"}}
	res := serveHit(&GateInput{Meta: m}, nil, nil)
	if res.Served || len(res.Reasons) != 1 || res.Reasons[0] != "hit:legacy-merge-binding" {
		t.Fatal(res)
	}
	m.Generation.Parent = ""
	if staleMergeBinding(m) {
		t.Fatal("full generation lost compatibility")
	}
	m.Generation.Parent = "previous"
	m.Version = pairedMergeMetaVersion
	if staleMergeBinding(m) {
		t.Fatal("new merge generation lost compatibility")
	}
}
