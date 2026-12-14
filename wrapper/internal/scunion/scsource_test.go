package main

import "testing"

func TestExtractSourceSCEntries(t *testing.T) {
	src := "import \"StdLibrary.fcc\" as StdLib\nconst a = \"OR1;\"\n// comment \"nope\"\nconst b = 'x'\nconst c = \"say \\\"hi\\\" ok\"\nstatic graph G {\nfunc F() {\n x = \"inner\"\n}\nY string = \"outer\"\n}\n"
	got := extractSourceSCEntries([]byte(src), "./Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg")
	if len(got) != 3 {
		t.Fatalf("want 3 entries, got %d: %+v", len(got), got)
	}
	if got[0].Input != "OR1;" || got[0].Position != "Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg:2:10" {
		t.Fatalf("entry0 wrong: %+v", got[0])
	}
	if got[1].Input != "say \"hi\" ok" || got[1].Position != "Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg:5:10" {
		t.Fatalf("entry1 wrong: %+v", got[1])
	}
	if got[2].Input != "outer" || got[2].Position != "Assets/Scripts/Utils/OnlineRewardSaveCodec.fcg:10:11" {
		t.Fatalf("entry2 wrong: %+v", got[2])
	}
}
