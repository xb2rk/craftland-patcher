package main

import "testing"

func TestNormMemberID(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Assets/Game/Main.fcg:OnStart:12:3", "Assets/Game/Main.fcg:OnStart"},
		{"./Assets/X.fcg:Foo:120:45", "./Assets/X.fcg:Foo"},
		{"C:/proj/Assets/X.fcg:Foo:7:9", "C:/proj/Assets/X.fcg:Foo"},
		{"Assets/X.fcg:Foo", "Assets/X.fcg:Foo"},
		{"Assets/X.fcg:Foo:12", "Assets/X.fcg:Foo:12"},
		{"Assets/X.fcg:Foo:abc:3", "Assets/X.fcg:Foo:abc:3"},
		{"Assets/X.fcg:Foo:12:abc", "Assets/X.fcg:Foo:12:abc"},
		{"Assets/X.fcg:Foo:12:", "Assets/X.fcg:Foo:12:"},
		{"Foo:", "Foo:"},
		{"a:1:2:3", "a:1"},
		{"", ""},
		{":12:3", ""},
		{"no-colons-at-all", "no-colons-at-all"},
	}
	for _, tc := range cases {
		if got := normMemberID(tc.in); got != tc.want {
			t.Errorf("normMemberID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
