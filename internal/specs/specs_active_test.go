package specs

import "testing"

func TestSelectActive(t *testing.T) {
	all := []*Spec{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	sel, skipped, err := SelectActive(all, []string{"c", "a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sel) != 2 || sel[0].ID != "c" || sel[1].ID != "a" {
		t.Fatalf("selected = %v", IDs(sel))
	}
	if len(skipped) != 1 || skipped[0] != "b" {
		t.Fatalf("skipped = %v", skipped)
	}
	if _, _, err := SelectActive(all, []string{"a", "a"}); err == nil {
		t.Fatal("duplicate selected id accepted")
	}
	if _, _, err := SelectActive(all, []string{"nope"}); err == nil {
		t.Fatal("unknown selected id accepted")
	}
}
