package strutil

import (
	"reflect"
	"testing"
)

func TestFirstLine(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"no newline", "no newline"},
		{"line\nrest", "line"},
		{"trailing\n", "trailing"},
		{"\nsecond", ""},
		{"a\n\nb", "a"},
	}
	for _, c := range cases {
		if got := FirstLine(c.in); got != c.want {
			t.Errorf("FirstLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSortedKeys(t *testing.T) {
	if got := SortedKeys(map[string]int(nil)); got == nil || len(got) != 0 {
		t.Errorf("SortedKeys(nil) = %v, want non-nil empty slice", got)
	}
	if got := SortedKeys(map[string]int{}); got == nil || len(got) != 0 {
		t.Errorf("SortedKeys(empty) = %v, want non-nil empty slice", got)
	}
	gotInts := SortedKeys(map[string]int{"b": 2, "a": 1, "c": 3})
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(gotInts, want) {
		t.Errorf("SortedKeys(int map) = %v, want %v", gotInts, want)
	}
	gotBools := SortedKeys(map[string]bool{"z": true, "m": false})
	if want := []string{"m", "z"}; !reflect.DeepEqual(gotBools, want) {
		t.Errorf("SortedKeys(bool map) = %v, want %v", gotBools, want)
	}
}
