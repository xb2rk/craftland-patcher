package merge

import (
	"craftland/internal/scunion"
	"craftland/internal/testsupport"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectionOrder(t *testing.T) {
	const a = `{"Input":"X","Position":"./Assets/A.fcg:1:2"}`
	const b = `{"Input":"Y","Position":"./Assets/B.fcg:3:4"}`
	list := func(x string) []byte { return []byte(`{"Collection":[` + x + `]}`) }
	old := list(a + "," + b + "," + b)
	for _, v := range []struct {
		data []byte
		want string
	}{
		{old, "exact"}, {list(b + "," + a + "," + b), "reordered"}, {list(b + "," + a), "different"}, {list(a + "," + a + "," + b), "different"},
		{list(a + "," + b + `,{"Input":"Y","Position":"./Assets/B.fcg:4:4"}`), "different"},
		{[]byte(`{"Collection":[],"V":2}`), "different"}, {[]byte("{"), "different"},
	} {
		if got := SameCollection(old, v.data); got != v.want {
			t.Fatal(got, v.want)
		}
	}
	if !SkipLargeRetry(187, "stringcollection mismatch") || SkipLargeRetry(2, "stringcollection mismatch") || SkipLargeRetry(187, "missing method") {
		t.Fatal("retry gate")
	}
}
func TestPreflightCollection(t *testing.T) {
	d := t.TempDir()
	rel := "Assets/A.fcg"
	p := filepath.Join(d, rel)
	src := "const message = \"welcome\"\n"
	testsupport.WriteTestFile(t, p, src)
	entries := scunion.ExtractSource([]byte(src), rel)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	b, _ := json.Marshal(map[string]any{"Collection": entries})
	testsupport.WriteTestFile(t, filepath.Join(d, "StringCollection.json"), string(b))
	if ChangedLiteralFile(d, d, []string{rel}) != "" {
		t.Fatal("same text rejected")
	}
	testsupport.WriteTestFile(t, p, "\n"+src)
	if ChangedLiteralFile(d, d, []string{rel}) != rel {
		t.Fatal("missed moved literal")
	}
}
func TestCollectionPairLocal(t *testing.T) {
	a, b := os.Getenv("FC_SC_A"), os.Getenv("FC_SC_B")
	if a == "" || b == "" {
		t.Skip("optional local pair")
	}
	p, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	q, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	mode := SameCollection(p, q)
	t.Log(mode)
	if mode != "reordered" {
		t.Fatal(mode)
	}
}
