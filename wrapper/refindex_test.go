package main

import (
	"strings"
	"testing"
)

func deltaVar(id, name string) *Msg {
	return msgOf(map[int][]any{
		varDefFieldID:     {id},
		varDefFieldName:   {name},
		varDefFieldTypeID: {uint64(5)},
	})
}

func deltaFunc(id, name string) *Msg {
	return msgOf(map[int][]any{
		funcCallerFieldID:   {id},
		funcCallerFieldName: {name},
		funcCallerFieldType: {uint64(5)},
	})
}

func deltaGraph(vars, funcs []*Msg) *Msg {
	vv := make([]any, len(vars))
	for i, v := range vars {
		vv[i] = v
	}
	ff := make([]any, len(funcs))
	for i, f := range funcs {
		ff[i] = f
	}
	return msgOf(map[int][]any{
		graphFieldID:        {"g1"},
		graphFieldName:      {"G"},
		graphFieldVariables: vv,
		graphFieldFunctions: ff,
	})
}

func TestComputeInterfaceDelta(t *testing.T) {
	prev := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A"), deltaVar("Assets/G.fcg:5:2", "B")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo")},
	)
	iso := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A"), deltaVar("Assets/G.fcg:5:2", "Beta")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo"), deltaFunc("Assets/G.fcg:9:7", "Bar")},
	)
	d := computeInterfaceDelta(prev, iso)
	if len(d.appendedKeys) != 1 || !strings.HasSuffix(d.appendedKeys[0], "|Bar") {
		t.Fatalf("appended = %v, want [..|Bar]", d.appendedKeys)
	}
	if len(d.deletedKeys) != 0 || len(d.deletedRawIDs) != 0 {
		t.Fatalf("deleted = %v %v, want empty (rename is not delete)", d.deletedKeys, d.deletedRawIDs)
	}
	if len(d.renames) != 1 || d.renames[0].RawID != "Assets/G.fcg:5:2" || d.renames[0].OldName != "B" || d.renames[0].NewName != "Beta" {
		t.Fatalf("renames = %+v", d.renames)
	}
	if !d.hasDeleteOrRename() || !d.hasChanges() {
		t.Fatal("rename must count as change")
	}

	isoDel := deltaGraph(
		[]*Msg{deltaVar("Assets/G.fcg:4:2", "A")},
		[]*Msg{deltaFunc("Assets/G.fcg:7:7", "Foo")},
	)
	d2 := computeInterfaceDelta(prev, isoDel)
	if len(d2.deletedKeys) != 1 || !strings.HasSuffix(d2.deletedKeys[0], "|B") {
		t.Fatalf("deletedKeys = %v", d2.deletedKeys)
	}
	if len(d2.deletedRawIDs) != 1 || d2.deletedRawIDs[0] != "Assets/G.fcg:5:2" {
		t.Fatalf("deletedRawIDs = %v", d2.deletedRawIDs)
	}
	if len(d2.appendedKeys) != 0 || len(d2.renames) != 0 {
		t.Fatalf("delete-only delta polluted: %+v", d2)
	}

	d3 := computeInterfaceDelta(prev, prev)
	if d3.hasChanges() {
		t.Fatalf("identical graphs must have empty delta: %+v", d3)
	}
}

func TestCollectMemberRefsAndDanglingGate(t *testing.T) {
	const targetID = "Assets/G1.fcg:4:2"
	caller := msgOf(map[int][]any{
		funcCallerFieldID:   {targetID},
		funcCallerFieldName: {"Foo"},
		funcCallerFieldType: {uint64(5)},
	})
	g2 := msgOf(map[int][]any{
		graphFieldID:        {"g2"},
		graphFieldName:      {"G2"},
		graphFieldVariables: {msgOf(map[int][]any{varDefFieldID: {"Assets/G2.fcg:4:2"}, varDefFieldName: {"x"}})},
		graphFieldFunctions: {caller},
	})
	refs := collectMemberRefs(g2)
	if !refs[targetID] {
		t.Fatalf("refs must contain callee member ID %q, got %v", targetID, refs)
	}
	index := map[string]map[string]bool{
		targetID: {"Assets/G2.fcg": true, "Assets/G1.fcg": true},
	}
	delta := interfaceDelta{deletedRawIDs: []string{targetID}}
	if who, bad, _ := danglingDeltaRefs(index, delta, map[string]bool{"Assets/G1.fcg": true}); !bad || !strings.Contains(who, "G2") {
		t.Fatalf("unchanged referrer must block: who=%q bad=%v", who, bad)
	}
	if _, bad, _ := danglingDeltaRefs(index, delta, map[string]bool{"Assets/G1.fcg": true, "Assets/G2.fcg": true}); bad {
		t.Fatal("referrers inside the changed set must not block")
	}
	// Renames do not block (references are ID-addressed; the rename
	// preserves the position ID) but external referrers are counted.
	renameDelta := interfaceDelta{renamedRawIDs: []string{targetID}}
	_, bad, ext := danglingDeltaRefs(index, renameDelta, map[string]bool{"Assets/G1.fcg": true})
	if bad {
		t.Fatal("rename with external referrers must not block (ID-addressed refs)")
	}
	if ext != 1 {
		t.Fatalf("external rename referrers = %d, want 1 (G2)", ext)
	}
	if _, bad, ext := danglingDeltaRefs(index, renameDelta, map[string]bool{"Assets/G1.fcg": true, "Assets/G2.fcg": true}); bad || ext != 0 {
		t.Fatalf("rename with referrers only inside changed set: bad=%v ext=%d, want false/0", bad, ext)
	}
}

func TestCanonAdjustForDelta(t *testing.T) {
	prev := "G|G\nV Assets/G.fcg|A=#5=IntValue=1\nV Assets/G.fcg|B=#5=IntValue=2\nF Assets/G.fcg|Foo=F(x)\n"
	d := interfaceDelta{
		deletedKeys: []string{"Assets/G.fcg|B"},
		renames:     []interfaceRename{{RawID: "Assets/G.fcg:4:2", OldName: "A", NewName: "Alpha"}},
	}
	adjusted := canonAdjustForDelta(prev, d)
	if strings.Contains(adjusted, "|B=") {
		t.Fatalf("deleted member line must be dropped:\n%s", adjusted)
	}
	if !strings.Contains(adjusted, "V Assets/G.fcg|Alpha=#5=") {
		t.Fatalf("renamed member key must be rewritten:\n%s", adjusted)
	}
	if !strings.Contains(adjusted, "F Assets/G.fcg|Foo=") {
		t.Fatalf("untouched func line must survive:\n%s", adjusted)
	}
}
