package main

import "testing"

func TestStripComments(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"line comment", "a // comment\nb", "a  \nb"},
		{"block comment keeps newline positions", "a/*one\ntwo*/b", "a     \n     b"},
		{"block comment inline", "a /*x*/ b", "a       b"},
		{"comment markers inside string kept", "\"// keep /* keep */\" x", "\"// keep /* keep */\" x"},
		{"unterminated block comment", "a /* x\ny", "a     \n "},
		{"line comment at EOF without newline", "a //x", "a  "},
		{"lone slash is not a comment", "a / b", "a / b"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripComments(tc.in); got != tc.want {
				t.Errorf("stripComments(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	// An escaped quote must not end the string literal, so comment
	// markers after it are still inside the string.
	q := string(rune(34))
	bs := string(rune(92))
	escaped := q + "a" + bs + q + " // keep" + q + " tail"
	if got := stripComments(escaped); got != escaped {
		t.Errorf("stripComments(%q) = %q, want unchanged", escaped, got)
	}
}
