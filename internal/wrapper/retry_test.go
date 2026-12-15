package wrapper

import (
	"craftland/internal/merge"
	"craftland/internal/scunion"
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
		if got := merge.SameCollection(old, v.data); got != v.want {
			t.Fatal(got, v.want)
		}
	}
	if !merge.SkipLargeRetry(187, "stringcollection mismatch") || merge.SkipLargeRetry(2, "stringcollection mismatch") || merge.SkipLargeRetry(187, "missing method") {
		t.Fatal("retry gate")
	}
}
func TestPreflightCollection(t *testing.T) {
	d := t.TempDir()
	rel := "Assets/A.fcg"
	p := filepath.Join(d, rel)
	src := "const message = \"welcome\"\n"
	writeTestFile(t, p, src)
	entries := scunion.ExtractSource([]byte(src), rel)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	b, _ := json.Marshal(map[string]any{"Collection": entries})
	writeTestFile(t, filepath.Join(d, stringCollectionName), string(b))
	if merge.ChangedLiteralFile(d, d, []string{rel}) != "" {
		t.Fatal("same text rejected")
	}
	writeTestFile(t, p, "\n"+src)
	if merge.ChangedLiteralFile(d, d, []string{rel}) != rel {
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
	mode := merge.SameCollection(p, q)
	t.Log(mode)
	if mode != "reordered" {
		t.Fatal(mode)
	}
}
