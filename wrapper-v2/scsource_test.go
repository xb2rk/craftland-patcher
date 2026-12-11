package main

import "testing"

func TestExtractSourceSCEntries(t *testing.T) {
	src := "import \"StdLibrary.fcc\" as StdLib\nconst a = \"OR1;\"\n// comment \"nope\"\nconst b = 'x'\nconst c = \"say \\\"hi\\\" ok\"\n"
	got := extractSourceSCEntries([]byte(src), "./Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg")
	if len(got) != 2 {
		t.Fatalf("want 2 entries, got %d: %+v", len(got), got)
	}
	if got[0].Input != "OR1;" || got[0].Position != "Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg:2:10" {
		t.Fatalf("entry0 wrong: %+v", got[0])
	}
	if got[1].Input != "say \"hi\" ok" || got[1].Position != "Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg:5:10" {
		t.Fatalf("entry1 wrong: %+v", got[1])
	}
}
