package main

import (
	"reflect"
	"testing"
)

func TestClosureBFS(t *testing.T) {
	manifest := map[string]any{
		"ScriptDepend": map[string]any{
			"A": map[string]any{"Scripts": []any{"B", "C"}},
			"B": map[string]any{"Scripts": []any{"C", "D"}},
			"C": map[string]any{"Scripts": []any{"A"}},
			"D": map[string]any{"Scripts": []any{}},
			"E": map[string]any{"Scripts": []any{"F", 42.0}},
			"F": map[string]any{"Scripts": []any{}},
		},
	}
	cases := []struct {
		name   string
		starts []string
		want   map[string]bool
	}{
		{"from A", []string{"A"}, map[string]bool{"A": true, "B": true, "C": true, "D": true}},
		{"from B reaches A via C cycle", []string{"B"}, map[string]bool{"A": true, "B": true, "C": true, "D": true}},
		{"unknown start is a leaf", []string{"Z"}, map[string]bool{"Z": true}},
		{"known plus unknown starts", []string{"A", "Z"}, map[string]bool{"A": true, "B": true, "C": true, "D": true, "Z": true}},
		{"non-string Scripts entries ignored", []string{"E"}, map[string]bool{"E": true, "F": true}},
		{"no starts", nil, map[string]bool{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := closureBFS(manifest, tc.starts); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("closureBFS(%v) = %v, want %v", tc.starts, got, tc.want)
			}
		})
	}

	if got := closureBFS(map[string]any{}, []string{"X"}); !reflect.DeepEqual(got, map[string]bool{"X": true}) {
		t.Errorf("empty manifest closure = %v, want {X}", got)
	}
	if got := closureBFS(nil, []string{"X"}); !reflect.DeepEqual(got, map[string]bool{"X": true}) {
		t.Errorf("nil manifest closure = %v, want {X}", got)
	}
}
