package main

import "testing"

// Unit tests for the StringCollection union oracle (scunion.go):
// set-level enforcement of the sequential "literal set unchanged"
// contract across subset shard compiles.

func scTestPrev() []scEntry {
	return []scEntry{
		{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"},
		{Input: "a2", Position: "./Assets/Scripts/A.fcg:20:5"},
		{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"},
		{Input: "u1", Position: "./Assets/Scripts/U.fcg:3:9"},
		{Input: "c1", Position: "./Assets/Contracts/K.fcc:1:20"},
	}
}

func scTestStaged() []map[string]bool {
	return []map[string]bool{
		{"Assets/Scripts/A.fcg": true},
		{"Assets/Scripts/B.fcg": true},
	}
}

func TestParseStringCollectionReal(t *testing.T) {
	data := "{\"Collection\":[{\"Input\":\"hi\",\"Position\":\"./Assets/Scripts/X.fcg:29:56\"},{\"Input\":\"yo\",\"Position\":\"./Assets/Scripts/Y.fcg:1:2\"}]}"
	entries, fake, err := parseStringCollection([]byte(data))
	if err != nil {
		t.Fatalf("parse real: %v", err)
	}
	if fake {
		t.Fatal("real schema reported as fake")
	}
	want := []scEntry{
		{Input: "hi", Position: "./Assets/Scripts/X.fcg:29:56"},
		{Input: "yo", Position: "./Assets/Scripts/Y.fcg:1:2"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %v, want %v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Fatalf("entries[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestParseStringCollectionFake(t *testing.T) {
	entries, fake, err := parseStringCollection([]byte("{\"strings\":[\"a\",\"b\"]}"))
	if err != nil {
		t.Fatalf("parse fake: %v", err)
	}
	if !fake {
		t.Fatal("fake schema not detected")
	}
	want := []scEntry{{Input: "a", Position: ""}, {Input: "b", Position: ""}}
	if len(entries) != len(want) {
		t.Fatalf("entries = %v, want %v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Fatalf("entries[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestParseStringCollectionErrors(t *testing.T) {
	for _, data := range []string{
		"not json",
		"{}",
		"{\"Collection\":123}",
		"{\"strings\":123}",
	} {
		if _, _, err := parseStringCollection([]byte(data)); err == nil {
			t.Fatalf("parseStringCollection(%q) succeeded, want error", data)
		}
	}
}

func TestSCNormalization(t *testing.T) {
	if got := normalizeSCFile("./Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("normalizeSCFile = %q", got)
	}
	if got := normalizeSCFile("Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("normalizeSCFile plain = %q", got)
	}
	if got := scFileOfPosition("./Assets/Scripts/X.fcg:29:56"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("scFileOfPosition = %q", got)
	}
	if got := scFileOfPosition("Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("scFileOfPosition no suffix = %q", got)
	}
	// Non-numeric suffix parts are not a line:col suffix: kept whole.
	if got := scFileOfPosition("./Assets/X.fcg:abc:def"); got != "Assets/X.fcg:abc:def" {
		t.Fatalf("scFileOfPosition non-numeric = %q", got)
	}
	a := scEntry{Input: "x", Position: "./Assets/Scripts/X.fcg:29:56"}
	b := scEntry{Input: "x", Position: "Assets/Scripts/X.fcg:29:56"}
	if scKey(a) != scKey(b) {
		t.Fatalf("scKey differs on ./ prefix: %q vs %q", scKey(a), scKey(b))
	}
	c := scEntry{Input: "x", Position: "./Assets/Scripts/X.fcg:30:56"}
	if scKey(a) == scKey(c) {
		t.Fatal("scKey ignores line shift")
	}
}

// (a) Prev split across two shards plus entries for files staged in
// no shard (unchanged graph U, contract K) reproduces prev exactly.
func TestSCUnionRealSplitOK(t *testing.T) {
	prev := scTestPrev()
	shards := [][]scEntry{
		{
			{Input: "a2", Position: "./Assets/Scripts/A.fcg:20:5"},
			{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"},
			{Input: "c1", Position: "./Assets/Contracts/K.fcc:1:20"},
		},
		{
			{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"},
			{Input: "c1", Position: "./Assets/Contracts/K.fcc:1:20"},
		},
	}
	bad, reason, _ := scUnionCheck(prev, false, shards, scTestStaged())
	if bad != -1 || reason != "" {
		t.Fatalf("scUnionCheck = (%d, %q), want (-1, \"\")", bad, reason)
	}
}

// (b) A shard introducing a literal not in prev fails subset at
// that shard's index.
func TestSCUnionSubsetNewLiteral(t *testing.T) {
	prev := scTestPrev()
	shards := [][]scEntry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"}},
		{
			{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"},
			{Input: "new", Position: "./Assets/Scripts/B.fcg:9:1"},
		},
	}
	bad, reason, _ := scUnionCheck(prev, false, shards, scTestStaged())
	if bad != 1 || reason != "subset" {
		t.Fatalf("scUnionCheck = (%d, %q), want (1, \"subset\")", bad, reason)
	}
}

// (c) A literal dropped from a staged (changed) file passes subset
// but fails union reconstruction.
func TestSCUnionMissingStagedLiteral(t *testing.T) {
	prev := scTestPrev()
	shards := [][]scEntry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"}}, // a2 dropped
		{{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"}},
	}
	bad, reason, _ := scUnionCheck(prev, false, shards, scTestStaged())
	if bad != -1 || reason != "union" {
		t.Fatalf("scUnionCheck = (%d, %q), want (-1, \"union\")", bad, reason)
	}
}

// (d) A line-shifted position is a different key: subset failure.
func TestSCUnionLineShiftedSubset(t *testing.T) {
	prev := scTestPrev()
	shards := [][]scEntry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:11:5"}}, // was 10:5
		{{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"}},
	}
	bad, reason, _ := scUnionCheck(prev, false, shards, scTestStaged())
	if bad != 0 || reason != "subset" {
		t.Fatalf("scUnionCheck = (%d, %q), want (0, \"subset\")", bad, reason)
	}
}

// (e) Fake schema: union of shard inputs must equal prev inputs.
func TestSCUnionFake(t *testing.T) {
	prev := []scEntry{{Input: "x"}, {Input: "y"}}
	equal := [][]scEntry{{{Input: "x"}}, {{Input: "y"}, {Input: "x"}}}
	if bad, reason, _ := scUnionCheck(prev, true, equal, nil); bad != -1 || reason != "" {
		t.Fatalf("fake equal: (%d, %q), want (-1, \"\")", bad, reason)
	}
	missing := [][]scEntry{{{Input: "x"}}}
	if bad, reason, _ := scUnionCheck(prev, true, missing, nil); bad != -1 || reason != "union" {
		t.Fatalf("fake missing: (%d, %q), want (-1, \"union\")", bad, reason)
	}
	extra := [][]scEntry{{{Input: "x"}, {Input: "y"}, {Input: "z"}}}
	if bad, reason, _ := scUnionCheck(prev, true, extra, nil); bad != -1 || reason != "union" {
		t.Fatalf("fake extra: (%d, %q), want (-1, \"union\")", bad, reason)
	}
}
