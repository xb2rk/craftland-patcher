package scunion

import "testing"

// Unit tests for the StringCollection union oracle (scunion.go):
// set-level enforcement of the sequential "literal set unchanged"
// contract across subset shard compiles.

func scTestPrev() []Entry {
	return []Entry{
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
	entries, fake, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("parse real: %v", err)
	}
	if fake {
		t.Fatal("real schema reported as fake")
	}
	want := []Entry{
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
	entries, fake, err := Parse([]byte("{\"strings\":[\"a\",\"b\"]}"))
	if err != nil {
		t.Fatalf("parse fake: %v", err)
	}
	if !fake {
		t.Fatal("fake schema not detected")
	}
	want := []Entry{{Input: "a", Position: ""}, {Input: "b", Position: ""}}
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
		if _, _, err := Parse([]byte(data)); err == nil {
			t.Fatalf("Parse(%q) succeeded, want error", data)
		}
	}
}

func TestSCNormalization(t *testing.T) {
	if got := NormalizeFile("./Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("NormalizeFile = %q", got)
	}
	if got := NormalizeFile("Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("NormalizeFile plain = %q", got)
	}
	if got := FileOfPosition("./Assets/Scripts/X.fcg:29:56"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("FileOfPosition = %q", got)
	}
	if got := FileOfPosition("Assets/Scripts/X.fcg"); got != "Assets/Scripts/X.fcg" {
		t.Fatalf("FileOfPosition no suffix = %q", got)
	}
	// Non-numeric suffix parts are not a line:col suffix: kept whole.
	if got := FileOfPosition("./Assets/X.fcg:abc:def"); got != "Assets/X.fcg:abc:def" {
		t.Fatalf("FileOfPosition non-numeric = %q", got)
	}
	a := Entry{Input: "x", Position: "./Assets/Scripts/X.fcg:29:56"}
	b := Entry{Input: "x", Position: "Assets/Scripts/X.fcg:29:56"}
	if Key(a) != Key(b) {
		t.Fatalf("Key differs on ./ prefix: %q vs %q", Key(a), Key(b))
	}
	c := Entry{Input: "x", Position: "./Assets/Scripts/X.fcg:30:56"}
	if Key(a) == Key(c) {
		t.Fatal("Key ignores line shift")
	}
}

// (a) Prev split across two shards plus entries for files staged in
// no shard (unchanged graph U, contract K) reproduces prev exactly.
func TestSCUnionRealSplitOK(t *testing.T) {
	prev := scTestPrev()
	shards := [][]Entry{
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
	bad, reason, _ := UnionCheck(prev, false, shards, scTestStaged())
	if bad != -1 || reason != "" {
		t.Fatalf("UnionCheck = (%d, %q), want (-1, \"\")", bad, reason)
	}
}

// (b) A shard introducing a literal not in prev fails subset at
// that shard's index.
func TestSCUnionSubsetNewLiteral(t *testing.T) {
	prev := scTestPrev()
	shards := [][]Entry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"}},
		{
			{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"},
			{Input: "new", Position: "./Assets/Scripts/B.fcg:9:1"},
		},
	}
	bad, reason, _ := UnionCheck(prev, false, shards, scTestStaged())
	if bad != 1 || reason != "subset" {
		t.Fatalf("UnionCheck = (%d, %q), want (1, \"subset\")", bad, reason)
	}
}

// (c) A literal dropped from a staged (changed) file passes subset
// but fails union reconstruction.
func TestSCUnionMissingStagedLiteral(t *testing.T) {
	prev := scTestPrev()
	shards := [][]Entry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:10:5"}}, // a2 dropped
		{{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"}},
	}
	bad, reason, _ := UnionCheck(prev, false, shards, scTestStaged())
	if bad != -1 || reason != "union" {
		t.Fatalf("UnionCheck = (%d, %q), want (-1, \"union\")", bad, reason)
	}
}

// (d) A line-shifted position is a different key: subset failure.
func TestSCUnionLineShiftedSubset(t *testing.T) {
	prev := scTestPrev()
	shards := [][]Entry{
		{{Input: "a1", Position: "./Assets/Scripts/A.fcg:11:5"}}, // was 10:5
		{{Input: "b1", Position: "./Assets/Scripts/B.fcg:7:3"}},
	}
	bad, reason, _ := UnionCheck(prev, false, shards, scTestStaged())
	if bad != 0 || reason != "subset" {
		t.Fatalf("UnionCheck = (%d, %q), want (0, \"subset\")", bad, reason)
	}
}

// (e) Fake schema: union of shard inputs must equal prev inputs.
func TestSCUnionFake(t *testing.T) {
	prev := []Entry{{Input: "x"}, {Input: "y"}}
	equal := [][]Entry{{{Input: "x"}}, {{Input: "y"}, {Input: "x"}}}
	if bad, reason, _ := UnionCheck(prev, true, equal, nil); bad != -1 || reason != "" {
		t.Fatalf("fake equal: (%d, %q), want (-1, \"\")", bad, reason)
	}
	missing := [][]Entry{{{Input: "x"}}}
	if bad, reason, _ := UnionCheck(prev, true, missing, nil); bad != -1 || reason != "union" {
		t.Fatalf("fake missing: (%d, %q), want (-1, \"union\")", bad, reason)
	}
	extra := [][]Entry{{{Input: "x"}, {Input: "y"}, {Input: "z"}}}
	if bad, reason, _ := UnionCheck(prev, true, extra, nil); bad != -1 || reason != "union" {
		t.Fatalf("fake extra: (%d, %q), want (-1, \"union\")", bad, reason)
	}
}
